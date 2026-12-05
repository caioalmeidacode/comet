package main

import (
	"bytes"
	"encoding/binary"
	"fmt"
	"image"
	"image/png"
	"math"
	"os"
	"strings"
)

type pt struct{ x, y float64 }

type layer struct {
	cover func(p pt) bool
	alpha func(p pt) float64
	gray  float64
}

const (
	cx, cy = 128.0, 134.0
	side   = 80.0
)

var (
	k     = side * math.Cos(math.Pi/6)
	top   = pt{cx, cy - side}
	ul    = pt{cx - k, cy - side/2}
	ur    = pt{cx + k, cy - side/2}
	mid   = pt{cx, cy}
	ll    = pt{cx - k, cy + side/2}
	lr    = pt{cx + k, cy + side/2}
	bot   = pt{cx, cy + side}
	faceT = []pt{top, ur, mid, ul}
	faceL = []pt{ul, mid, bot, ll}
	faceR = []pt{mid, ur, lr, bot}
	hull  = []pt{top, ur, lr, bot, ll, ul}
	glint = []pt{{40, 150}, {150, 40}, {176, 40}, {66, 150}}
	thin  = []pt{{78, 172}, {188, 62}, {196, 62}, {86, 172}}
)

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

func onPoly(p pt, poly []pt, w float64) bool {
	for i := range poly {
		if segDist(p, poly[i], poly[(i+1)%len(poly)]) <= w/2 {
			return true
		}
	}
	return false
}

func inset(poly []pt, f float64) []pt {
	var c pt
	for _, p := range poly {
		c.x += p.x / float64(len(poly))
		c.y += p.y / float64(len(poly))
	}
	out := make([]pt, len(poly))
	for i, p := range poly {
		out[i] = pt{c.x + (p.x-c.x)*(1-f), c.y + (p.y-c.y)*(1-f)}
	}
	return out
}

func flat(a float64) func(pt) float64 { return func(pt) float64 { return a } }

func ramp(a0, a1 float64, from, to pt) func(pt) float64 {
	dx, dy := to.x-from.x, to.y-from.y
	return func(p pt) float64 {
		t := math.Max(0, math.Min(1, ((p.x-from.x)*dx+(p.y-from.y)*dy)/(dx*dx+dy*dy)))
		return a0 + (a1-a0)*t
	}
}

func layers() []layer {
	inner := func(a, b pt) func(pt) bool { return func(p pt) bool { return segDist(p, a, b) <= 2 } }
	return []layer{
		{func(pt) bool { return true }, flat(1), 0.03},
		{func(p pt) bool { return p.x < 3.072 || p.y < 3.072 || p.x > 252.928 || p.y > 252.928 }, flat(0.12), 1},
		{func(p pt) bool { return inPoly(p, faceT) }, ramp(0.55, 0.22, ul, ur), 1},
		{func(p pt) bool { return inPoly(p, faceL) }, ramp(0.24, 0.1, ul, bot), 1},
		{func(p pt) bool { return inPoly(p, faceR) }, ramp(0.1, 0.03, mid, lr), 1},
		{func(p pt) bool { return onPoly(p, inset(faceT, 0.2), 2) }, flat(0.3), 1},
		{func(p pt) bool { return onPoly(p, inset(faceL, 0.2), 2) }, flat(0.22), 1},
		{func(p pt) bool { return onPoly(p, inset(faceR, 0.2), 2) }, flat(0.14), 1},
		{func(p pt) bool { return inPoly(p, hull) && inPoly(p, glint) }, flat(0.4), 1},
		{func(p pt) bool { return inPoly(p, hull) && inPoly(p, thin) }, flat(0.26), 1},
		{inner(mid, ul), flat(0.75), 1},
		{inner(mid, ur), flat(0.55), 1},
		{inner(mid, bot), flat(0.55), 1},
		{func(p pt) bool { return onPoly(p, hull, 7) }, flat(1), 1},
	}
}

func render(size int) *image.NRGBA {
	img := image.NewNRGBA(image.Rect(0, 0, size, size))
	ls := layers()
	const ss = 6
	scale := 256 / float64(size)
	for y := 0; y < size; y++ {
		for x := 0; x < size; x++ {
			var g, a float64
			for _, l := range ls {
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

func f(v float64) string {
	return strings.TrimRight(strings.TrimRight(fmt.Sprintf("%.2f", v), "0"), ".")
}

func points(poly []pt) string {
	var s []string
	for _, p := range poly {
		s = append(s, f(p.x)+","+f(p.y))
	}
	return strings.Join(s, " ")
}

func svg() string {
	var b strings.Builder
	grad := func(id string, a0, a1 float64, from, to pt) {
		fmt.Fprintf(&b, `<linearGradient id="%s" gradientUnits="userSpaceOnUse" x1="%s" y1="%s" x2="%s" y2="%s"><stop offset="0" stop-color="#fff" stop-opacity="%s"/><stop offset="1" stop-color="#fff" stop-opacity="%s"/></linearGradient>`,
			id, f(from.x), f(from.y), f(to.x), f(to.y), f(a0), f(a1))
	}
	b.WriteString(`<svg xmlns="http://www.w3.org/2000/svg" viewBox="0 0 256 256" width="256" height="256"><defs>`)
	grad("t", 0.55, 0.22, ul, ur)
	grad("l", 0.24, 0.1, ul, bot)
	grad("r", 0.1, 0.03, mid, lr)
	fmt.Fprintf(&b, `<clipPath id="c"><polygon points="%s"/></clipPath></defs>`, points(hull))
	b.WriteString(`<rect width="256" height="256" fill="#080808"/><rect x="1.536" y="1.536" width="252.928" height="252.928" fill="none" stroke="#fff" stroke-opacity="0.12" stroke-width="3.072"/>`)
	for _, face := range []struct {
		poly  []pt
		id    string
		inner float64
	}{{faceT, "t", 0.3}, {faceL, "l", 0.22}, {faceR, "r", 0.14}} {
		fmt.Fprintf(&b, `<polygon points="%s" fill="url(#%s)"/>`, points(face.poly), face.id)
		fmt.Fprintf(&b, `<polygon points="%s" fill="none" stroke="#fff" stroke-opacity="%s" stroke-width="2"/>`, points(inset(face.poly, 0.2)), f(face.inner))
	}
	fmt.Fprintf(&b, `<g clip-path="url(#c)"><polygon points="%s" fill="#fff" fill-opacity="0.4"/><polygon points="%s" fill="#fff" fill-opacity="0.26"/></g>`, points(glint), points(thin))
	for _, e := range []struct {
		to pt
		a  float64
	}{{ul, 0.75}, {ur, 0.55}, {bot, 0.55}} {
		fmt.Fprintf(&b, `<line x1="%s" y1="%s" x2="%s" y2="%s" stroke="#fff" stroke-opacity="%s" stroke-width="4" stroke-linecap="round"/>`, f(mid.x), f(mid.y), f(e.to.x), f(e.to.y), f(e.a))
	}
	fmt.Fprintf(&b, `<polygon points="%s" fill="none" stroke="#fff" stroke-width="7" stroke-linejoin="round"/></svg>`, points(hull))
	return b.String()
}

func must(err error) {
	if err != nil {
		fmt.Fprintln(os.Stderr, err)
		os.Exit(1)
	}
}

func main() {
	must(os.WriteFile("assets/icon.svg", []byte(svg()), 0o644))
	must(os.WriteFile("assets/lookingglass.ico", ico([]int{16, 20, 24, 32, 40, 48, 64, 96, 128, 256}), 0o644))
	must(os.WriteFile("web/img/favicon.ico", ico([]int{16, 24, 32, 48, 64}), 0o644))
	for _, s := range []int{16, 32, 48, 96, 256} {
		must(os.WriteFile(fmt.Sprintf("web/img/icon-%d.png", s), pngBytes(render(s)), 0o644))
	}
	fmt.Println("icon: assets/icon.svg, assets/lookingglass.ico, web/img")
}
