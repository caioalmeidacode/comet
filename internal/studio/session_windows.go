//go:build windows

package studio

import (
	"fmt"
	"image"
	"path/filepath"
	"syscall"
	"time"
)

type button struct {
	id      string
	label   string
	primary bool
	r       rect
}

type captureSession struct {
	region    rect
	border    uintptr
	bar       uintptr
	phase     string
	rec       *recorder
	buttons   []button
	status    string
	hover     int
	pulse     bool
	minimized bool
	w, h      int32
	tracking  bool
}

var (
	active       *captureSession
	borderProcCB = syscall.NewCallback(borderWndProc)
	barProcCB    = syscall.NewCallback(barWndProc)
)

func registerSessionClasses() {
	registerClass("PersephoneBorder", borderProcCB, loadCursor(idcArrow))
	registerClass("PersephoneBar", barProcCB, loadCursor(idcArrow))
}

func sessionActive() bool { return active != nil }

func currentSession() *captureSession { return active }

func borderWidth() int32 { return max(2, int32(3*dpiScale())) }

func openSession(region rect, minimized bool) {
	s := &captureSession{region: region, phase: "ready", hover: -1, minimized: minimized}
	t := borderWidth()
	outer := rect{region.left - t, region.top - t, region.right + t, region.bottom + t}
	s.border = createWindow(wsExTopmost|wsExToolWindow|wsExLayered|wsExTransparent|wsExNoActivate, "PersephoneBorder", outer.left, outer.top, outer.w(), outer.h())
	procSetLayeredWindowAttributes.Call(s.border, 0, 255, 2)
	o, _, _ := procCreateRectRgn.Call(0, 0, uintptr(outer.w()), uintptr(outer.h()))
	in, _, _ := procCreateRectRgn.Call(uintptr(t), uintptr(t), uintptr(t+region.w()), uintptr(t+region.h()))
	procCombineRgn.Call(o, o, in, rgnDiff)
	procDeleteObject.Call(in)
	procSetWindowRgn.Call(s.border, o, 1)
	excludeFromCapture(s.border)
	s.bar = createWindow(wsExTopmost|wsExToolWindow, "PersephoneBar", 0, 0, 10, 10)
	excludeFromCapture(s.bar)
	active = s
	s.layout()
	procShowWindow.Call(s.border, swShowNA)
	procShowWindow.Call(s.bar, swShow)
	procSetForegroundWindow.Call(s.bar)
	procSetTimer.Call(s.bar, 1, 250, 0)
	Default.setCapture(CaptureState{Phase: "ready", Width: int(region.w()), Height: int(region.h())})
}

func (s *captureSession) px(v float64) int32 { return int32(v * dpiScale()) }

func clock(ms int) string {
	sec := ms / 1000
	return fmt.Sprintf("%02d:%02d", sec/60, sec%60)
}

func (s *captureSession) layout() {
	switch s.phase {
	case "ready":
		s.buttons = []button{{id: "rec", label: "●  Gravar", primary: true}, {id: "png", label: "PNG"}, {id: "redo", label: "Refazer"}, {id: "close", label: "✕"}}
		s.status = fmt.Sprintf("%d × %d", s.region.w(), s.region.h())
	case "recording", "paused":
		pause := "Pausar"
		if s.phase == "paused" {
			pause = "Continuar"
		}
		s.buttons = []button{{id: "rec", label: "■  Parar", primary: true}, {id: "pause", label: pause}, {id: "close", label: "✕"}}
		if s.rec != nil {
			s.status = clock(s.rec.elapsed()) + "  ·  " + fmt.Sprint(s.rec.frames()) + " quadros"
			if s.phase == "paused" {
				s.status = "Pausado  ·  " + clock(s.rec.elapsed())
			}
		}
	default:
		s.buttons = nil
	}
	dc, _, _ := procGetDC.Call(s.bar)
	f := font(s.px(13), 600)
	pad, gap, bh := s.px(8), s.px(6), s.px(32)
	x := pad
	for i := range s.buttons {
		b := &s.buttons[i]
		w := textWidth(dc, b.label, f) + s.px(26)
		if b.id == "close" {
			x += s.statusWidth(dc) + gap*2
			w = bh
		}
		b.r = rect{x, pad, x + w, pad + bh}
		x += w + gap
	}
	if len(s.buttons) == 0 {
		x = pad + s.statusWidth(dc) + gap*2
	}
	procReleaseDC.Call(s.bar, dc)
	s.w, s.h = x-gap+pad, bh+pad*2
	if len(s.buttons) == 0 {
		s.w = x + pad
	}
	s.place()
	procInvalidateRect.Call(s.bar, 0, 0)
}

func (s *captureSession) statusWidth(dc uintptr) int32 {
	return max(textWidth(dc, s.status, font(s.px(13), 500)), s.px(90)) + s.px(16)
}

func (s *captureSession) place() {
	vs := virtualScreen()
	r := s.region
	gap := borderWidth() + s.px(10)
	x := min(max(r.right-s.w, vs.left), vs.right-s.w)
	y := r.bottom + gap
	if y+s.h > vs.bottom {
		y = r.top - gap - s.h
	}
	if y < vs.top {
		y = r.bottom - s.h - s.px(16)
		x = min(max(r.right-s.w-s.px(16), vs.left), vs.right-s.w)
	}
	procSetWindowPos.Call(s.bar, hwndTopmost, uintptr(x), uintptr(y), uintptr(s.w), uintptr(s.h), swpNoActivate)
	rgn, _, _ := procCreateRoundRectRgn.Call(0, 0, uintptr(s.w+1), uintptr(s.h+1), uintptr(s.px(16)), uintptr(s.px(16)))
	procSetWindowRgn.Call(s.bar, rgn, 1)
}

func (s *captureSession) paint(hdc uintptr) {
	c := newCanvas(s.w, s.h)
	if c == nil {
		return
	}
	defer c.free()
	dc := c.dc
	fill(dc, rect{0, 0, s.w, s.h}, rgbColor(11, 11, 11))
	roundBox(dc, rect{0, 0, s.w, s.h}, s.px(16), rgbColor(11, 11, 11), rgbColor(48, 48, 48), true)
	f := font(s.px(13), 600)
	for i, b := range s.buttons {
		bg, fg := rgbColor(28, 28, 28), rgbColor(242, 242, 242)
		if b.primary {
			bg, fg = rgbColor(255, 255, 255), rgbColor(0, 0, 0)
			if i == s.hover {
				bg = rgbColor(225, 225, 225)
			}
		} else if i == s.hover {
			bg = rgbColor(48, 48, 48)
		}
		roundBox(dc, b.r, s.px(10), bg, 0, false)
		drawText(dc, b.label, b.r, f, fg, dtCenter)
	}
	sx := s.px(8)
	for _, b := range s.buttons {
		if b.id != "close" {
			sx = b.r.right + s.px(10)
		}
	}
	sr := rect{sx, 0, s.w - s.px(8), s.h}
	if len(s.buttons) > 0 && s.buttons[len(s.buttons)-1].id == "close" {
		sr.right = s.buttons[len(s.buttons)-1].r.left - s.px(6)
	}
	if s.phase == "recording" {
		cx, cy := sx+s.px(4), s.h/2
		col := rgbColor(255, 255, 255)
		if !s.pulse {
			col = rgbColor(90, 90, 90)
		}
		disc(dc, cx, cy, s.px(4), col)
		sr.left += s.px(14)
	}
	drawText(dc, s.status, sr, font(s.px(13), 500), rgbColor(170, 170, 170), dtLeft)
	blit(hdc, 0, 0, s.w, s.h, dc, 0, 0)
}

func (s *captureSession) setPhase(p string) {
	s.phase = p
	s.layout()
	procInvalidateRect.Call(s.border, 0, 0)
	st := CaptureState{Phase: p, Width: int(s.region.w()), Height: int(s.region.h())}
	if s.rec != nil {
		st.Elapsed, st.Frames = s.rec.elapsed(), s.rec.frames()
	}
	Default.setCapture(st)
}

func (s *captureSession) toggleRecord() {
	switch s.phase {
	case "ready":
		cfg := Default.Store.Get()
		path := filepath.Join(Default.TempDir(), "rec-"+RandomID()+".bin")
		rec, err := startRecorder(s.region, path, cfg.FPS, cfg.MaxSeconds*1000, cfg.Cursor)
		if err != nil {
			notify("Não foi possível gravar", err.Error())
			closeSession()
			return
		}
		s.rec = rec
		s.setPhase("recording")
	case "recording", "paused":
		s.finish()
	}
}

func (s *captureSession) finish() {
	rec := s.rec
	s.setPhase("encoding")
	s.status = "Finalizando…"
	s.layout()
	go func() {
		store, err := rec.stop()
		if err == nil && store.Count() < 2 {
			err = fmt.Errorf("gravação curta demais")
		}
		if err != nil {
			store.Remove()
			onUI(func() {
				notify("Gravação descartada", err.Error())
				closeSession()
			})
			return
		}
		it, err := Default.saveRecording(store, func(v float64) {
			onUI(func() {
				if active == s {
					s.status = fmt.Sprintf("Gerando GIF  %d%%", int(v*100))
					s.layout()
					st := Default.Capture()
					st.Progress = v
					Default.setCapture(st)
				}
			})
		})
		store.Remove()
		onUI(func() {
			if err != nil {
				notify("Falha ao gerar o GIF", err.Error())
				closeSession()
				return
			}
			notify("GIF salvo", fmt.Sprintf("%s · %s", it.Name, humanBytes(it.Bytes)))
			if active == s {
				s.status = "Salvo  ·  " + humanBytes(it.Bytes)
				s.layout()
			}
			time.AfterFunc(900*time.Millisecond, func() {
				onUI(func() {
					if active == s {
						closeSession()
					}
				})
			})
		})
	}()
}

func (s *captureSession) togglePause() {
	if s.rec == nil {
		return
	}
	if s.phase == "recording" {
		s.rec.setPaused(true)
		s.setPhase("paused")
	} else if s.phase == "paused" {
		s.rec.setPaused(false)
		s.setPhase("recording")
	}
}

func (s *captureSession) savePNG() {
	c := grabScreen(s.region)
	if c == nil {
		notify("Persephone", "Não foi possível capturar a região.")
		return
	}
	img := image.NewRGBA(image.Rect(0, 0, int(s.region.w()), int(s.region.h())))
	src := c.pixels()
	for i := 0; i < len(src); i += 4 {
		img.Pix[i], img.Pix[i+1], img.Pix[i+2], img.Pix[i+3] = src[i+2], src[i+1], src[i], 255
	}
	c.free()
	it, err := Default.savePNG(img)
	if err != nil {
		notify("Falha ao salvar o PNG", err.Error())
	} else {
		notify("PNG salvo", it.Name)
	}
	closeSession()
}

func (s *captureSession) click(id string) {
	switch id {
	case "rec":
		s.toggleRecord()
	case "pause":
		s.togglePause()
	case "png":
		s.savePNG()
	case "redo":
		minimized := s.minimized
		s.minimized = false
		closeSession()
		Default.setCapture(CaptureState{Phase: "picking"})
		time.AfterFunc(150*time.Millisecond, func() { onUI(func() { openPicker(minimized) }) })
	case "close":
		closeSession()
	}
}

func closeSession() {
	s := active
	if s == nil {
		return
	}
	active = nil
	if s.rec != nil && s.phase != "encoding" {
		go func() {
			if store, _ := s.rec.stop(); store != nil {
				store.Remove()
			}
		}()
	}
	procKillTimer.Call(s.bar, 1)
	procDestroyWindow.Call(s.bar)
	procDestroyWindow.Call(s.border)
	if s.minimized {
		restoreAppWindows()
	}
	Default.setCapture(CaptureState{Phase: "idle"})
}

func (s *captureSession) tick() {
	if s.rec == nil || (s.phase != "recording" && s.phase != "paused") {
		return
	}
	if s.rec.finished() {
		s.finish()
		return
	}
	s.pulse = !s.pulse
	s.layout()
	procInvalidateRect.Call(s.border, 0, 0)
	Default.setCapture(CaptureState{Phase: s.phase, Elapsed: s.rec.elapsed(), Frames: s.rec.frames(), Width: int(s.region.w()), Height: int(s.region.h())})
}

func borderWndProc(hwnd, msg, wParam, lParam uintptr) uintptr {
	defer guard("a borda")
	if msg == wmPaint {
		var ps paintStruct
		hdc, _, _ := procBeginPaint.Call(hwnd, ptrOf(&ps))
		col := rgbColor(255, 255, 255)
		if s := active; s != nil && s.border == hwnd {
			switch {
			case s.phase == "recording" && !s.pulse:
				col = rgbColor(150, 150, 150)
			case s.phase == "paused", s.phase == "encoding":
				col = rgbColor(90, 90, 90)
			}
		}
		fill(hdc, rect{0, 0, 30000, 30000}, col)
		procEndPaint.Call(hwnd, ptrOf(&ps))
		return 0
	}
	if msg == wmNCHitTest {
		return ^uintptr(0)
	}
	r, _, _ := procDefWindowProcW.Call(hwnd, msg, wParam, lParam)
	return r
}

func (s *captureSession) buttonAt(x, y int32) int {
	for i, b := range s.buttons {
		if contains(b.r, point{x, y}) {
			return i
		}
	}
	return -1
}

func barWndProc(hwnd, msg, wParam, lParam uintptr) uintptr {
	defer guard("a barra de gravação")
	s := active
	if s == nil || s.bar != hwnd {
		r, _, _ := procDefWindowProcW.Call(hwnd, msg, wParam, lParam)
		return r
	}
	switch msg {
	case wmEraseBkgnd:
		return 1
	case wmPaint:
		var ps paintStruct
		hdc, _, _ := procBeginPaint.Call(hwnd, ptrOf(&ps))
		s.paint(hdc)
		procEndPaint.Call(hwnd, ptrOf(&ps))
		return 0
	case wmNCHitTest:
		var wr rect
		user32.NewProc("GetWindowRect").Call(hwnd, ptrOf(&wr))
		x, y := loword(lParam)-wr.left, hiword(lParam)-wr.top
		if s.buttonAt(x, y) >= 0 {
			return htClient
		}
		return htCaption
	case wmMouseMove:
		if !s.tracking {
			tme := trackMouseEvent{flags: tmeLeave, hwnd: hwnd}
			tme.cbSize = uint32(24)
			procTrackMouseEvent.Call(ptrOf(&tme))
			s.tracking = true
		}
		if h := s.buttonAt(loword(lParam), hiword(lParam)); h != s.hover {
			s.hover = h
			procInvalidateRect.Call(hwnd, 0, 0)
		}
		return 0
	case wmMouseLeave, 0x02A2:
		s.tracking = false
		if s.hover != -1 {
			s.hover = -1
			procInvalidateRect.Call(hwnd, 0, 0)
		}
		return 0
	case wmLButtonUp:
		if i := s.buttonAt(loword(lParam), hiword(lParam)); i >= 0 {
			s.click(s.buttons[i].id)
		}
		return 0
	case wmKeyDown:
		switch wParam {
		case vkEscape:
			closeSession()
		case vkReturn, vkSpace:
			s.toggleRecord()
		}
		return 0
	case wmTimer:
		s.tick()
		return 0
	}
	r, _, _ := procDefWindowProcW.Call(hwnd, msg, wParam, lParam)
	return r
}

func humanBytes(b int64) string {
	switch {
	case b >= 1<<20:
		return fmt.Sprintf("%.1f MB", float64(b)/(1<<20))
	case b >= 1<<10:
		return fmt.Sprintf("%d KB", b>>10)
	}
	return fmt.Sprintf("%d B", b)
}
