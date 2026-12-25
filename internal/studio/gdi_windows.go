//go:build windows

package studio

import (
	"sync"
	"syscall"
	"unsafe"
)

type canvas struct {
	dc, bmp, old uintptr
	bits         unsafe.Pointer
	w, h         int32
}

func newCanvas(w, h int32) *canvas {
	dc, _, _ := procCreateCompatibleDC.Call(0)
	bi := bitmapInfoHeader{width: w, height: -h, planes: 1, bitCount: 32}
	bi.size = uint32(unsafe.Sizeof(bi))
	var bits unsafe.Pointer
	bmp, _, _ := procCreateDIBSection.Call(dc, ptrOf(&bi), 0, uintptr(unsafe.Pointer(&bits)), 0, 0)
	if bmp == 0 {
		procDeleteDC.Call(dc)
		return nil
	}
	old, _, _ := procSelectObject.Call(dc, bmp)
	return &canvas{dc: dc, bmp: bmp, old: old, bits: bits, w: w, h: h}
}

func (c *canvas) pixels() []byte {
	return unsafe.Slice((*byte)(c.bits), int(c.w)*int(c.h)*4)
}

func (c *canvas) free() {
	if c == nil {
		return
	}
	procSelectObject.Call(c.dc, c.old)
	procDeleteObject.Call(c.bmp)
	procDeleteDC.Call(c.dc)
}

func blit(dst uintptr, x, y, w, h int32, src uintptr, sx, sy int32) {
	procBitBlt.Call(dst, uintptr(x), uintptr(y), uintptr(w), uintptr(h), src, uintptr(sx), uintptr(sy), srcCopy)
}

var brushes = struct {
	sync.Mutex
	m map[uintptr]uintptr
}{m: map[uintptr]uintptr{}}

func brush(color uintptr) uintptr {
	brushes.Lock()
	defer brushes.Unlock()
	if b, ok := brushes.m[color]; ok {
		return b
	}
	b, _, _ := procCreateSolidBrush.Call(color)
	brushes.m[color] = b
	return b
}

func fill(dc uintptr, r rect, color uintptr) {
	procFillRect.Call(dc, ptrOf(&r), brush(color))
}

func frame(dc uintptr, r rect, t int32, color uintptr) {
	fill(dc, rect{r.left, r.top, r.right, r.top + t}, color)
	fill(dc, rect{r.left, r.bottom - t, r.right, r.bottom}, color)
	fill(dc, rect{r.left, r.top, r.left + t, r.bottom}, color)
	fill(dc, rect{r.right - t, r.top, r.right, r.bottom}, color)
}

var pens = struct {
	sync.Mutex
	m map[[2]uintptr]uintptr
}{m: map[[2]uintptr]uintptr{}}

func pen(color uintptr, width int32) uintptr {
	k := [2]uintptr{color, uintptr(width)}
	pens.Lock()
	defer pens.Unlock()
	if p, ok := pens.m[k]; ok {
		return p
	}
	p, _, _ := procCreatePen.Call(psSolid, uintptr(width), color)
	pens.m[k] = p
	return p
}

func chamfer(r rect, cut int32) [6]point {
	return [6]point{{r.left + cut, r.top}, {r.right, r.top}, {r.right, r.bottom - cut}, {r.right - cut, r.bottom}, {r.left, r.bottom}, {r.left, r.top + cut}}
}

func cutBox(dc uintptr, r rect, cut int32, fillColor, border uintptr, hasBorder bool) {
	b := brush(fillColor)
	p := pen(fillColor, 1)
	if hasBorder {
		p = pen(border, 1)
	}
	ob, _, _ := procSelectObject.Call(dc, b)
	op, _, _ := procSelectObject.Call(dc, p)
	corners := chamfer(rect{r.left, r.top, r.right - 1, r.bottom - 1}, cut)
	procPolygon.Call(dc, ptrOf(&corners[0]), uintptr(len(corners)))
	procSelectObject.Call(dc, ob)
	procSelectObject.Call(dc, op)
}

func disc(dc uintptr, cx, cy, rad int32, color uintptr) {
	ob, _, _ := procSelectObject.Call(dc, brush(color))
	op, _, _ := procSelectObject.Call(dc, pen(color, 1))
	procEllipse.Call(dc, uintptr(cx-rad), uintptr(cy-rad), uintptr(cx+rad), uintptr(cy+rad))
	procSelectObject.Call(dc, ob)
	procSelectObject.Call(dc, op)
}

var fonts = struct {
	sync.Mutex
	m map[[2]int32]uintptr
}{m: map[[2]int32]uintptr{}}

func font(px, weight int32) uintptr {
	k := [2]int32{px, weight}
	fonts.Lock()
	defer fonts.Unlock()
	if f, ok := fonts.m[k]; ok {
		return f
	}
	f, _, _ := procCreateFontW.Call(uintptr(-px), 0, 0, 0, uintptr(weight), 0, 0, 0, 1, 0, 0, 5, 0, ptrOf(utf16Ptr("Segoe UI")))
	fonts.m[k] = f
	return f
}

func textWidth(dc uintptr, s string, f uintptr) int32 {
	old, _, _ := procSelectObject.Call(dc, f)
	defer procSelectObject.Call(dc, old)
	u, _ := syscall.UTF16FromString(s)
	var sz struct{ cx, cy int32 }
	procGetTextExtentPoint.Call(dc, ptrOf(&u[0]), uintptr(len(u)-1), ptrOf(&sz))
	return sz.cx
}

func drawText(dc uintptr, s string, r rect, f uintptr, color uintptr, flags uintptr) {
	old, _, _ := procSelectObject.Call(dc, f)
	procSetBkMode.Call(dc, transparentBk)
	procSetTextColor.Call(dc, color)
	u, _ := syscall.UTF16FromString(s)
	procDrawTextW.Call(dc, ptrOf(&u[0]), uintptr(len(u)-1), ptrOf(&r), flags|dtSingleLine|dtNoPrefix|dtVCenter)
	procSelectObject.Call(dc, old)
}

func line(dc uintptr, x0, y0, x1, y1 int32, color uintptr) {
	op, _, _ := procSelectObject.Call(dc, pen(color, 1))
	procMoveToEx.Call(dc, uintptr(x0), uintptr(y0), 0)
	procLineTo.Call(dc, uintptr(x1), uintptr(y1))
	procSelectObject.Call(dc, op)
}
