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
	frontTL = pt{78, 30}
	frontTR = pt{200, 62}
	frontBR = pt{200, 204}
	frontBL = pt{78, 228}
	backTL  = pt{56, 42}
	backBL  = pt{56, 218}
	front   = []pt{frontTL, frontTR, frontBR, frontBL}
	side    = []pt{backTL, frontTL, frontBL, backBL}
	hull    = []pt{backTL, frontTL, frontTR, frontBR, frontBL, backBL}
	impact  = pt{0.6, 0.36}
	cracks  = []struct{ t, bend float64 }{{0.18, 0.04}, {0.78, -0.05}, {1.3, 0.03}, {1.78, -0.04}, {2.3, 0.05}, {2.72, -0.03}, {3.22, 0.04}, {3.72, -0.05}}
)

func lerp(a, b pt, t float64) pt { return pt{a.x + (b.x-a.x)*t, a.y + (b.y-a.y)*t} }

func onFront(u, v float64) pt { return lerp(lerp(frontTL, frontTR, u), lerp(frontBL, frontBR, u), v) }

func onGlass(p pt) pt { return onFront(0.13+p.x*0.74, 0.1+p.y*0.8) }

func edge(t float64) pt {
	switch {
	case t < 1:
		return pt{t, 0}
	case t < 2:
		return pt{1, t - 1}
	case t < 3:
		return pt{3 - t, 1}
	}
	return pt{0, 4 - t}
}

func crackPath(i int) []pt {
	c := cracks[i]
	end := edge(c.t)
	dx, dy := end.x-impact.x, end.y-impact.y
	nx, ny := -dy, dx
	out := []pt{impact}
	for k, f := range []float64{0.3, 0.62} {
		s := c.bend
		if k == 1 {
			s = -c.bend * 0.6
		}
		out = append(out, pt{impact.x + dx*f + nx*s, impact.y + dy*f + ny*s})
	}
	return append(out, end)
}

func toScreen(uv []pt) []pt {
	out := make([]pt, len(uv))
	for i, p := range uv {
		out[i] = onGlass(p)
	}
	return out
}

func shard(i int) []pt {
	a, b := crackPath(i), crackPath((i+1)%len(cracks))
	poly := append([]pt(nil), a...)
	t0, t1 := cracks[i].t, cracks[(i+1)%len(cracks)].t
	if t1 < t0 {
		t1 += 4
	}
	for c := math.Floor(t0) + 1; c < t1; c++ {
		poly = append(poly, edge(math.Mod(c, 4)))
	}
	for k := len(b) - 1; k >= 1; k-- {
		poly = append(poly, b[k])
	}
	return toScreen(poly)
}

func web() []pt {
	var ring []pt
	for i := range cracks {
		ring = append(ring, crackPath(i)[1])
	}
	return toScreen(ring)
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

func segDist(p, a, b pt) float64 {
	dx, dy := b.x-a.x, b.y-a.y
	t := math.Max(0, math.Min(1, ((p.x-a.x)*dx+(p.y-a.y)*dy)/(dx*dx+dy*dy)))
	return math.Hypot(p.x-a.x-t*dx, p.y-a.y-t*dy)
}

func onLine(p pt, line []pt, w float64, closed bool) bool {
	n := len(line) - 1
	if closed {
		n++
	}
	for i := 0; i < n; i++ {
		if segDist(p, line[i], line[(i+1)%len(line)]) <= w/2 {
			return true
		}
	}
	return false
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

func paints() []paint {
	glass := toScreen([]pt{{0, 0}, {1, 0}, {1, 1}, {0, 1}})
	bevel := []pt{onFront(0.065, 0.05), onFront(0.935, 0.05), onFront(0.935, 0.95), onFront(0.065, 0.95)}
	inGlass := func(p pt) bool { return inPoly(p, glass) }
	band := func(off, w float64) func(pt) bool {
		return func(p pt) bool {
			d := (p.x + p.y*0.7 - 230) / 1.22
			return inGlass(p) && d >= off && d <= off+w
		}
	}
	ps := []paint{
		{func(pt) bool { return true }, flat(1), 0.03},
		{func(p pt) bool { return p.x < 3.072 || p.y < 3.072 || p.x > 252.928 || p.y > 252.928 }, flat(0.12), 1},
		{func(p pt) bool { return inPoly(p, side) }, ramp(0.34, 0.14, backTL, backBL), 1},
		{func(p pt) bool { return inPoly(p, front) }, flat(1), 0},
		{func(p pt) bool { return inPoly(p, front) }, ramp(0.3, 0.08, frontTL, frontBR), 1},
		{func(p pt) bool { return onLine(p, bevel, 2, true) }, ramp(0.45, 0.15, frontTL, frontBR), 1},
		{func(p pt) bool { return inGlass(p) }, flat(1), 0.02},
		{func(p pt) bool { return inGlass(p) }, ramp(0.42, 0.06, glass[0], glass[2]), 1},
	}
	shades := []float64{0.16, 0, 0.09, 0.03, 0.2, 0, 0.12, 0.05}
	for i := range cracks {
		poly := shard(i)
		ps = append(ps, paint{func(p pt) bool { return inPoly(p, poly) }, flat(shades[i]), 1})
	}
	ps = append(ps,
		paint{band(-40, 14), flat(0.3), 1},
		paint{band(-20, 5), flat(0.22), 1},
	)
	for i := range cracks {
		line := toScreen(crackPath(i))
		ps = append(ps, paint{func(p pt) bool { return inGlass(p) && onLine(p, line, 2, false) }, flat(0.9), 1})
	}
	ring := web()
	center := onGlass(impact)
	ps = append(ps,
		paint{func(p pt) bool { return onLine(p, ring, 1.5, true) }, flat(0.7), 1},
		paint{func(p pt) bool { return math.Hypot(p.x-center.x, p.y-center.y) <= 4 }, flat(1), 1},
		paint{func(p pt) bool { return onLine(p, glass, 3.4, true) }, flat(1), 1},
		paint{func(p pt) bool { return segDist(p, frontTL, frontBL) <= 2.2 }, flat(0.85), 1},
		paint{func(p pt) bool { return onLine(p, hull, 6.5, true) }, flat(1), 1},
	)
	return ps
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
