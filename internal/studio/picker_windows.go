//go:build windows

package studio

import (
	"fmt"
	"image"
	"syscall"
	"unsafe"
)

type picker struct {
	hwnd       uintptr
	vs         rect
	full, dim  *canvas
	back       *canvas
	dragging   bool
	moved      bool
	start, cur point
	hover      rect
	hoverOK    bool
	windows    []rect
	monitors   []rect
	minimized  bool
	shot       bool
}

var (
	activePicker *picker
	pickerProcCB = syscall.NewCallback(pickerWndProc)
	enumWinCB    = syscall.NewCallback(enumWinProc)
	enumMonCB    = syscall.NewCallback(enumMonProc)
	enumTarget   *picker
)

func registerPickerClass() {
	registerClass("LookingGlassPicker", pickerProcCB, loadCursor(idcCross))
}

func pickerActive() bool { return activePicker != nil }

func grabScreen(r rect) *canvas {
	c := newCanvas(r.w(), r.h())
	if c == nil {
		return nil
	}
	screen, _, _ := procGetDC.Call(0)
	procBitBlt.Call(c.dc, 0, 0, uintptr(r.w()), uintptr(r.h()), screen, uintptr(r.left), uintptr(r.top), srcCopy|captureBlt)
	procReleaseDC.Call(0, screen)
	return c
}

func enumWinProc(hwnd, _ uintptr) uintptr {
	p := enumTarget
	if v, _, _ := procIsWindowVisible.Call(hwnd); v == 0 {
		return 1
	}
	if ic, _, _ := procIsIconic.Call(hwnd); ic != 0 {
		return 1
	}
	var pid uint32
	procGetWindowThreadProcessId.Call(hwnd, ptrOf(&pid))
	self, _, _ := procGetCurrentProcessId.Call()
	if uintptr(pid) == self {
		return 1
	}
	var cloaked uint32
	procDwmGetWindowAttribute.Call(hwnd, dwmwaCloaked, ptrOf(&cloaked), 4)
	if cloaked != 0 {
		return 1
	}
	buf := make([]uint16, 64)
	n, _, _ := procGetClassNameW.Call(hwnd, ptrOf(&buf[0]), 64)
	switch syscall.UTF16ToString(buf[:n]) {
	case "Progman", "WorkerW":
		return 1
	}
	var r rect
	if res, _, _ := procDwmGetWindowAttribute.Call(hwnd, dwmwaExtendedFrameBounds, ptrOf(&r), unsafe.Sizeof(r)); res != 0 {
		return 1
	}
	if r.w() < 40 || r.h() < 30 {
		return 1
	}
	p.windows = append(p.windows, r)
	return 1
}

func enumMonProc(hmon, hdc, rc, data uintptr) uintptr {
	r := *(*rect)(unsafe.Pointer(rc))
	enumTarget.monitors = append(enumTarget.monitors, r)
	return 1
}

func openPicker(minimized, shot bool) {
	if activePicker != nil {
		return
	}
	vs := virtualScreen()
	p := &picker{vs: vs, minimized: minimized, shot: shot}
	p.full = grabScreen(vs)
	if p.full == nil {
		if !shot {
			Default.setCapture(CaptureState{Phase: "idle"})
		}
		notify("Looking Glass", "Não foi possível capturar a tela.")
		return
	}
	p.dim = newCanvas(vs.w(), vs.h())
	p.back = newCanvas(vs.w(), vs.h())
	if p.dim == nil || p.back == nil {
		p.free()
		Default.setCapture(CaptureState{Phase: "idle"})
		notify("Looking Glass", "Memória insuficiente para a seleção.")
		return
	}
	src, dst := p.full.pixels(), p.dim.pixels()
	for i := 0; i < len(src); i += 4 {
		dst[i], dst[i+1], dst[i+2], dst[i+3] = uint8(uint16(src[i])*2/5), uint8(uint16(src[i+1])*2/5), uint8(uint16(src[i+2])*2/5), 255
	}
	enumTarget = p
	procEnumWindows.Call(enumWinCB, 0)
	user32.NewProc("EnumDisplayMonitors").Call(0, 0, enumMonCB, 0)
	enumTarget = nil
	p.cur = cursorPos()
	p.updateHover()
	p.hwnd = createWindow(wsExTopmost|wsExToolWindow, "LookingGlassPicker", vs.left, vs.top, vs.w(), vs.h())
	if p.hwnd == 0 {
		p.free()
		Default.setCapture(CaptureState{Phase: "idle"})
		return
	}
	activePicker = p
	excludeFromCapture(p.hwnd)
	procShowWindow.Call(p.hwnd, swShow)
	procSetForegroundWindow.Call(p.hwnd)
	procSetFocus.Call(p.hwnd)
}

func (p *picker) free() {
	p.full.free()
	p.dim.free()
	p.back.free()
}

func (p *picker) close(sel *rect) {
	if activePicker != p {
		return
	}
	activePicker = nil
	procReleaseCapture.Call()
	procDestroyWindow.Call(p.hwnd)
	if p.shot {
		var img *image.RGBA
		if sel != nil {
			img = canvasImage(p.full, p.local(*sel))
		}
		p.free()
		if p.minimized {
			restoreAppWindows()
		}
		if img != nil {
			deliverShot(img)
		}
		return
	}
	p.free()
	if sel == nil {
		Default.setCapture(CaptureState{Phase: "idle"})
		if p.minimized {
			restoreAppWindows()
		}
		return
	}
	openSession(*sel, p.minimized)
}

func contains(r rect, pt point) bool {
	return pt.x >= r.left && pt.x < r.right && pt.y >= r.top && pt.y < r.bottom
}

func clip(r, to rect) rect {
	return rect{max(r.left, to.left), max(r.top, to.top), min(r.right, to.right), min(r.bottom, to.bottom)}
}

func (p *picker) updateHover() {
	p.hoverOK = false
	for _, w := range p.windows {
		if contains(w, p.cur) {
			p.hover, p.hoverOK = clip(w, p.vs), true
			return
		}
	}
	for _, m := range p.monitors {
		if contains(m, p.cur) {
			p.hover, p.hoverOK = m, true
			return
		}
	}
}

func (p *picker) selection() (rect, bool) {
	if p.dragging && p.moved {
		r := rect{min(p.start.x, p.cur.x), min(p.start.y, p.cur.y), max(p.start.x, p.cur.x) + 1, max(p.start.y, p.cur.y) + 1}
		return clip(r, p.vs), true
	}
	if p.hoverOK {
		return p.hover, true
	}
	return rect{}, false
}

func (p *picker) local(r rect) rect {
	return rect{r.left - p.vs.left, r.top - p.vs.top, r.right - p.vs.left, r.bottom - p.vs.top}
}

func (p *picker) paint(hdc uintptr) {
	s := dpiScale()
	px := func(v float64) int32 { return int32(v * s) }
	b := p.back.dc
	blit(b, 0, 0, p.vs.w(), p.vs.h(), p.dim.dc, 0, 0)
	cur := point{p.cur.x - p.vs.left, p.cur.y - p.vs.top}
	sel, ok := p.selection()
	if ok {
		l := p.local(sel)
		blit(b, l.left, l.top, l.w(), l.h(), p.full.dc, l.left, l.top)
		frame(b, rect{l.left - 1, l.top - 1, l.right + 1, l.bottom + 1}, 1, rgbColor(0, 0, 0))
		frame(b, rect{l.left - 3, l.top - 3, l.right + 3, l.bottom + 3}, 2, rgbColor(255, 255, 255))
		label := fmt.Sprintf("%d × %d", sel.w(), sel.h())
		if !(p.dragging && p.moved) {
			if p.shot {
				label = "Clique para capturar esta área  ·  " + label
			} else {
				label = "Clique para gravar esta área  ·  " + label
			}
		}
		f := font(px(13), 600)
		tw := textWidth(b, label, f)
		lw, lh := tw+px(20), px(28)
		lx, ly := l.left, l.top-lh-px(10)
		if ly < 0 {
			ly = l.bottom + px(10)
		}
		if ly+lh > p.vs.h() {
			ly = l.top + px(10)
			lx = l.left + px(10)
		}
		lx = min(max(lx, 0), p.vs.w()-lw)
		roundBox(b, rect{lx, ly, lx + lw, ly + lh}, px(10), rgbColor(255, 255, 255), 0, false)
		drawText(b, label, rect{lx, ly, lx + lw, ly + lh}, f, rgbColor(0, 0, 0), dtCenter)
	}
	if !p.dragging {
		line(b, 0, cur.y, p.vs.w(), cur.y, rgbColor(110, 110, 110))
		line(b, cur.x, 0, cur.x, p.vs.h(), rgbColor(110, 110, 110))
	}
	hint := "Arraste para escolher a região  ·  clique numa janela ou tela para pegá-la inteira  ·  Esc cancela"
	if p.shot {
		hint = "Print  ·  arraste uma região ou clique numa janela ou tela  ·  Esc cancela"
	}
	f := font(px(14), 500)
	hw, hh := textWidth(b, hint, f)+px(32), px(38)
	mon := rect{0, 0, p.vs.w(), p.vs.h()}
	for _, m := range p.monitors {
		if contains(m, p.cur) {
			mon = p.local(m)
		}
	}
	hx, hy := mon.left+(mon.w()-hw)/2, mon.top+px(24)
	if ok && hy+hh > p.local(sel).top && p.local(sel).top < mon.top+px(80) {
		hy = mon.bottom - hh - px(24)
	}
	roundBox(b, rect{hx, hy, hx + hw, hy + hh}, px(14), rgbColor(14, 14, 14), rgbColor(60, 60, 60), true)
	drawText(b, hint, rect{hx, hy, hx + hw, hy + hh}, f, rgbColor(235, 235, 235), dtCenter)
	blit(hdc, 0, 0, p.vs.w(), p.vs.h(), b, 0, 0)
}

func pickerWndProc(hwnd, msg, wParam, lParam uintptr) (result uintptr) {
	defer guard("a seleção")
	p := activePicker
	if p == nil || p.hwnd != hwnd {
		r, _, _ := procDefWindowProcW.Call(hwnd, msg, wParam, lParam)
		return r
	}
	pt := func() point { return point{loword(lParam) + p.vs.left, hiword(lParam) + p.vs.top} }
	switch msg {
	case wmEraseBkgnd:
		return 1
	case wmPaint:
		var ps paintStruct
		hdc, _, _ := procBeginPaint.Call(hwnd, ptrOf(&ps))
		p.paint(hdc)
		procEndPaint.Call(hwnd, ptrOf(&ps))
		return 0
	case wmMouseMove:
		p.cur = pt()
		if p.dragging {
			dx, dy := p.cur.x-p.start.x, p.cur.y-p.start.y
			if dx*dx+dy*dy > 16 {
				p.moved = true
			}
		} else {
			p.updateHover()
		}
		procInvalidateRect.Call(hwnd, 0, 0)
		return 0
	case wmLButtonDown:
		p.start, p.cur, p.dragging, p.moved = pt(), pt(), true, false
		procSetCapture.Call(hwnd)
		return 0
	case wmLButtonUp:
		if !p.dragging {
			return 0
		}
		p.cur = pt()
		sel, ok := p.selection()
		p.dragging = false
		procReleaseCapture.Call()
		if ok && sel.w() >= 4 && sel.h() >= 4 {
			p.close(&sel)
			return 0
		}
		p.moved = false
		procInvalidateRect.Call(hwnd, 0, 0)
		return 0
	case wmRButtonDown:
		p.close(nil)
		return 0
	case wmKeyDown:
		if wParam == vkEscape {
			p.close(nil)
		}
		return 0
	}
	r, _, _ := procDefWindowProcW.Call(hwnd, msg, wParam, lParam)
	return r
}
