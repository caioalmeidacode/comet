package main

import (
	"bytes"
	"encoding/binary"
	"fmt"
	"image"
	"image/png"
	"math"
	"os"
)

type pt struct{ x, y float64 }

var (
	canvasTL = pt{100, 34}
	canvasTR = pt{216, 46}
	canvasBR = pt{216, 178}
	canvasBL = pt{100, 190}
	canvas   = []pt{canvasTL, canvasTR, canvasBR, canvasBL}
	legs     = [][]pt{{{122, 186}, {108, 236}}, {{194, 180}, {210, 236}}, {{158, 182}, {158, 226}}}
	stroke   = []pt{{0.1, 0.78}, {0.32, 0.5}, {0.55, 0.62}, {0.8, 0.36}}
	sun      = pt{0.72, 0.24}
	soundbox = pt{70, 206}
)

func lerp(a, b pt, t float64) pt { return pt{a.x + (b.x-a.x)*t, a.y + (b.y-a.y)*t} }

func onCanvas(p pt) pt {
	return lerp(lerp(canvasTL, canvasTR, p.x), lerp(canvasBL, canvasBR, p.x), p.y)
}

func bezier(ps []pt, n int) []pt {
	out := make([]pt, 0, n+1)
	for i := 0; i <= n; i++ {
		t := float64(i) / float64(n)
		q := append([]pt(nil), ps...)
		for len(q) > 1 {
			for k := 0; k < len(q)-1; k++ {
				q[k] = lerp(q[k], q[k+1], t)
			}
			q = q[:len(q)-1]
		}
		out = append(out, q[0])
	}
	return out
}

func mirrorX(ps []pt, axis float64) []pt {
	out := make([]pt, len(ps))
	for i, p := range ps {
		out[i] = pt{2*axis - p.x, p.y}
	}
	return out
}

func inPoly(p pt, poly []pt) bool {
	in := false
	for i, j := 0, len(poly)-1; i < len(poly); j, i = i, i+1 {
		a, b := poly[i], poly[j]
		if (a.y > p.y) != (b.y > p.y) && p.x < (b.x-a.x)*(p.y-a.y)/(b.y-a.y)+a.x {
			in = !in
		}
	}
	return in
}

func segT(p, a, b pt) (float64, float64) {
	dx, dy := b.x-a.x, b.y-a.y
	t := math.Max(0, math.Min(1, ((p.x-a.x)*dx+(p.y-a.y)*dy)/(dx*dx+dy*dy)))
	return math.Hypot(p.x-a.x-t*dx, p.y-a.y-t*dy), t
}

func onLine(p pt, line []pt, w func(f float64) float64, closed bool) bool {
	n := len(line) - 1
	if closed {
		n++
	}
	for i := 0; i < n; i++ {
		d, t := segT(p, line[i], line[(i+1)%len(line)])
		if d <= w((float64(i)+t)/float64(n))/2 {
			return true
		}
	}
	return false
}

func width(v float64) func(float64) float64 { return func(float64) float64 { return v } }

func inOval(p, c pt, rx, ry float64) bool {
	dx, dy := (p.x-c.x)/rx, (p.y-c.y)/ry
	return dx*dx+dy*dy <= 1
}

type paint struct {
	cover func(p pt) bool
	alpha func(p pt) float64
	gray  float64
}

func flat(a float64) func(pt) float64 { return func(pt) float64 { return a } }

func ramp(a0, a1 float64, from, to pt) func(pt) float64 {
	dx, dy := to.x-from.x, to.y-from.y
	return func(p pt) float64 {
		t := math.Max(0, math.Min(1, ((p.x-from.x)*dx+(p.y-from.y)*dy)/(dx*dx+dy*dy)))
		return a0 + (a1-a0)*t
	}
}

type lyre struct {
	arms    [][]pt
	yoke    []pt
	strings [][]pt
}

func makeLyre() lyre {
	left := bezier([]pt{{56, 204}, {16, 178}, {28, 118}, {52, 102}, {28, 72}}, 40)
	l := lyre{arms: [][]pt{left, mirrorX(left, 70)}, yoke: []pt{{34, 100}, {106, 100}}}
	for _, x := range []float64{56, 63, 70, 77, 84} {
		l.strings = append(l.strings, []pt{{x, 102}, {x, 200}})
	}
	return l
}

func (l lyre) solid(p pt, grow float64) bool {
	for _, a := range l.arms {
		if onLine(p, a, func(f float64) float64 { return 7 + 4*(1-f) + 2*grow }, false) {
			return true
		}
		if e := a[len(a)-1]; math.Hypot(p.x-e.x, p.y-e.y) <= 6+grow {
			return true
		}
	}
	return onLine(p, l.yoke, width(6+2*grow), false) || inOval(p, soundbox, 26+grow, 15+grow)
}

func paints() []paint {
	ly := makeLyre()
	brushLine := bezier(stroke, 60)
	paint1 := make([]pt, len(brushLine))
	for i, q := range brushLine {
		paint1[i] = onCanvas(q)
	}
	tip := paint1[len(paint1)-1]
	dir := pt{0.62, 0.78}
	ferrule := []pt{{tip.x + dir.x*8, tip.y + dir.y*8}, {tip.x + dir.x*22, tip.y + dir.y*22}}
	handle := []pt{ferrule[1], {tip.x + dir.x*70, tip.y + dir.y*70}}
	sunC := onCanvas(sun)
	inCanvas := func(p pt) bool { return inPoly(p, canvas) }
	horizon := []pt{onCanvas(pt{0.08, 0.88}), onCanvas(pt{0.5, 0.86}), onCanvas(pt{0.66, 0.9})}
	ps := []paint{
		{func(pt) bool { return true }, flat(1), 0.03},
		{func(p pt) bool { return p.x < 3.072 || p.y < 3.072 || p.x > 252.928 || p.y > 252.928 }, flat(0.12), 1},
	}
	for _, leg := range legs {
		l := leg
		ps = append(ps, paint{func(p pt) bool { return onLine(p, l, width(5), false) }, flat(0.7), 1})
	}
	ps = append(ps,
		paint{func(p pt) bool { return onLine(p, canvas, width(10), true) || inCanvas(p) }, flat(1), 0.03},
		paint{inCanvas, ramp(0.3, 0.1, canvasTL, canvasBR), 1},
		paint{func(p pt) bool { return inCanvas(p) && math.Hypot(p.x-sunC.x, p.y-sunC.y) <= 12 }, flat(0.85), 1},
		paint{func(p pt) bool { return inCanvas(p) && onLine(p, horizon, width(3), false) }, flat(0.45), 1},
		paint{func(p pt) bool {
			return onLine(p, paint1, func(f float64) float64 { return 3 + 9*math.Sqrt(math.Sin(math.Pi*math.Min(1, f*1.08))) }, false)
		}, flat(0.95), 1},
		paint{func(p pt) bool { return onLine(p, canvas, width(4), true) }, flat(1), 1},
		paint{func(p pt) bool { return onLine(p, handle, width(13), false) || onLine(p, ferrule, width(13), false) }, flat(1), 0.03},
		paint{func(p pt) bool {
			return onLine(p, []pt{tip, ferrule[0]}, func(f float64) float64 { return 2 + 6*f }, false)
		}, flat(0.95), 1},
		paint{func(p pt) bool { return onLine(p, ferrule, width(7), false) }, flat(1), 1},
		paint{func(p pt) bool { return onLine(p, handle, func(f float64) float64 { return 5 - 1.5*f }, false) }, flat(0.75), 1},
		paint{func(p pt) bool { return ly.solid(p, 3) }, flat(1), 0.03},
		paint{func(p pt) bool { return inOval(p, soundbox, 26, 15) }, ramp(0.4, 0.12, pt{50, 192}, pt{90, 220}), 1},
		paint{func(p pt) bool { return inOval(p, soundbox, 26, 15) && !inOval(p, soundbox, 23.5, 12.5) }, flat(1), 1},
	)
	for _, s := range ly.strings {
		line := s
		ps = append(ps, paint{func(p pt) bool { return onLine(p, line, width(1.8), false) }, flat(0.85), 1})
	}
	return append(ps,
		paint{func(p pt) bool { return ly.solid(p, 0) && !inOval(p, soundbox, 26, 15) }, ramp(1, 0.75, pt{30, 70}, pt{110, 210}), 1},
		paint{func(p pt) bool { return math.Hypot(p.x-70, p.y-196) <= 4 }, flat(1), 1},
	)
}

func render(size int) *image.NRGBA {
	img := image.NewNRGBA(image.Rect(0, 0, size, size))
	ps := paints()
	const ss = 6
	scale := 256 / float64(size)
	for y := 0; y < size; y++ {
		for x := 0; x < size; x++ {
			var g, a float64
			for _, l := range ps {
				var cov float64
				for sy := 0; sy < ss; sy++ {
					for sx := 0; sx < ss; sx++ {
						p := pt{(float64(x) + (float64(sx)+0.5)/ss) * scale, (float64(y) + (float64(sy)+0.5)/ss) * scale}
						if l.cover(p) {
							cov += l.alpha(p)
						}
					}
				}
				cov /= ss * ss
				g = g*(1-cov) + l.gray*cov
				a = a*(1-cov) + cov
			}
			v := uint8(math.Round(g * 255))
			o := img.PixOffset(x, y)
			img.Pix[o], img.Pix[o+1], img.Pix[o+2], img.Pix[o+3] = v, v, v, uint8(math.Round(a*255))
		}
	}
	return img
}

func pngBytes(img image.Image) []byte {
	var b bytes.Buffer
	(&png.Encoder{CompressionLevel: png.BestCompression}).Encode(&b, img)
	return b.Bytes()
}

func ico(sizes []int) []byte {
	var head, body bytes.Buffer
	binary.Write(&head, binary.LittleEndian, []uint16{0, 1, uint16(len(sizes))})
	off := 6 + 16*len(sizes)
	for _, s := range sizes {
		data := pngBytes(render(s))
		dim := uint8(s)
		if s >= 256 {
			dim = 0
		}
		head.Write([]byte{dim, dim, 0, 0})
		binary.Write(&head, binary.LittleEndian, []uint16{1, 32})
		binary.Write(&head, binary.LittleEndian, []uint32{uint32(len(data)), uint32(off)})
		off += len(data)
		body.Write(data)
	}
	return append(head.Bytes(), body.Bytes()...)
}

func must(err error) {
	if err != nil {
		fmt.Fprintln(os.Stderr, err)
		os.Exit(1)
	}
}

func main() {
	must(os.WriteFile("assets/icon.png", pngBytes(render(512)), 0o644))
	must(os.WriteFile("assets/lookingglass.ico", ico([]int{16, 20, 24, 32, 40, 48, 64, 96, 128, 256}), 0o644))
	must(os.WriteFile("web/img/favicon.ico", ico([]int{16, 24, 32, 48, 64}), 0o644))
	for _, s := range []int{16, 32, 48, 96, 256} {
		must(os.WriteFile(fmt.Sprintf("web/img/icon-%d.png", s), pngBytes(render(s)), 0o644))
	}
	fmt.Println("icon: assets/icon.png, assets/lookingglass.ico, web/img")
}
