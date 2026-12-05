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

func add(a, b pt) pt             { return pt{a.x + b.x, a.y + b.y} }
func mul(a pt, k float64) pt     { return pt{a.x * k, a.y * k} }
func lerp(a, b pt, t float64) pt { return add(a, mul(pt{b.x - a.x, b.y - a.y}, t)) }
func f(v float64) string         { return fmt.Sprintf("%.2f", v) }
func xy(p pt) string             { return f(p.x) + " " + f(p.y) }

var (
	planet = pt{150, 106}
	radius = 30.0
	back   = pt{-0.8, 0.6}
	across = pt{0.6, 0.8}
	tilt   = -37.0
	trail  = []pt{add(planet, mul(across, 26)), add(add(planet, mul(back, 158)), mul(across, 5)), add(add(planet, mul(back, 158)), mul(across, -5)), add(planet, mul(across, -26))}
	lines  = []struct{ off, from, to, alpha, width float64 }{{44, 34, 116, 0.62, 5.2}, {-44, 30, 98, 0.62, 5.2}, {66, 52, 104, 0.38, 4.4}, {-64, 50, 86, 0.38, 4.4}}
)

func line(i int) (pt, pt) {
	l := lines[i]
	base := add(planet, mul(across, l.off))
	return add(base, mul(back, l.from)), add(base, mul(back, l.to))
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

func onEllipse(p, c pt, rx, ry, rot, w float64) bool {
	s, co := math.Sincos(-rot * math.Pi / 180)
	dx, dy := p.x-c.x, p.y-c.y
	u, v := dx*co-dy*s, dx*s+dy*co
	k := math.Sqrt(u*u/(rx*rx) + v*v/(ry*ry))
	if k == 0 {
		return false
	}
	g := math.Hypot(u/(rx*rx), v/(ry*ry)) * k
	return math.Abs(k-1)/g*k <= w/2
}

type layer struct {
	cover func(pt) bool
	alpha func(pt) float64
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

func layers() []layer {
	tail := add(planet, mul(back, 158))
	var ls []layer
	ls = append(ls,
		layer{func(p pt) bool { return p.x < 3.072 || p.y < 3.072 || p.x > 252.928 || p.y > 252.928 }, flat(0.12), 1},
		layer{func(p pt) bool { return inPoly(p, trail) }, ramp(0.95, 0.04, planet, tail), 1},
	)
	for i := range lines {
		a, b := line(i)
		l := lines[i]
		ls = append(ls, layer{func(p pt) bool { return segDist(p, a, b) <= l.width/2 }, ramp(l.alpha, l.alpha*0.25, a, b), 1})
	}
	return append(ls,
		layer{func(p pt) bool { return math.Hypot(p.x-planet.x, p.y-planet.y) <= radius+9 }, flat(0.08), 1},
		layer{func(p pt) bool { return math.Hypot(p.x-planet.x, p.y-planet.y) <= radius }, flat(1), 1},
		layer{func(p pt) bool { return onEllipse(p, planet, radius*0.42, radius-1, tilt, 2.6) }, flat(0.32), 0},
		layer{func(p pt) bool { return onEllipse(p, planet, radius-1, radius*0.34, tilt, 2.6) }, flat(0.32), 0},
	)
}

func background(p pt) float64 {
	d := math.Hypot((p.x-128)/256, (p.y-89.6)/256) / 0.75
	t := math.Min(1, d)
	return (28*(1-t) + 5*t) / 255
}

func render(size int) *image.NRGBA {
	img := image.NewNRGBA(image.Rect(0, 0, size, size))
	ls := layers()
	const ss = 6
	scale := 256 / float64(size)
	for y := 0; y < size; y++ {
		for x := 0; x < size; x++ {
			var g float64
			for sy := 0; sy < ss; sy++ {
				for sx := 0; sx < ss; sx++ {
					p := pt{(float64(x) + (float64(sx)+0.5)/ss) * scale, (float64(y) + (float64(sy)+0.5)/ss) * scale}
					v := background(p)
					for _, l := range ls {
						if l.cover(p) {
							a := l.alpha(p)
							v = v*(1-a) + l.gray*a
						}
					}
					g += v
				}
			}
			c := uint8(math.Round(g / (ss * ss) * 255))
			o := img.PixOffset(x, y)
			img.Pix[o], img.Pix[o+1], img.Pix[o+2], img.Pix[o+3] = c, c, c, 255
		}
	}
	return img
}

func svg() string {
	var b strings.Builder
	tail := add(planet, mul(back, 158))
	b.WriteString(`<svg xmlns="http://www.w3.org/2000/svg" viewBox="0 0 256 256" width="256" height="256" shape-rendering="geometricPrecision">` + "\n")
	b.WriteString(`<defs><radialGradient id="g" cx="50%" cy="35%" r="75%"><stop offset="0" stop-color="#1c1c1c"/><stop offset="1" stop-color="#050505"/></radialGradient>` + "\n")
	fmt.Fprintf(&b, `<linearGradient id="t" gradientUnits="userSpaceOnUse" x1="%s" y1="%s" x2="%s" y2="%s"><stop offset="0" stop-color="#fff" stop-opacity="0.95"/><stop offset="1" stop-color="#fff" stop-opacity="0.04"/></linearGradient>`+"\n", f(planet.x), f(planet.y), f(tail.x), f(tail.y))
	for i := range lines {
		a, c := line(i)
		fmt.Fprintf(&b, `<linearGradient id="l%d" gradientUnits="userSpaceOnUse" x1="%s" y1="%s" x2="%s" y2="%s"><stop offset="0" stop-color="#fff" stop-opacity="%s"/><stop offset="1" stop-color="#fff" stop-opacity="%s"/></linearGradient>`+"\n", i, f(a.x), f(a.y), f(c.x), f(c.y), f(lines[i].alpha), f(lines[i].alpha*0.25))
	}
	b.WriteString(`<clipPath id="c"><rect x="1.536" y="1.536" width="252.928" height="252.928"/></clipPath></defs>` + "\n")
	b.WriteString(`<rect width="256" height="256" fill="url(#g)"/>` + "\n")
	b.WriteString(`<rect x="1.536" y="1.536" width="252.928" height="252.928" fill="none" stroke="#fff" stroke-opacity="0.12" stroke-width="3.072"/>` + "\n")
	b.WriteString(`<g clip-path="url(#c)">` + "\n")
	fmt.Fprintf(&b, `<path d="M%s L%s L%s L%s Z" fill="url(#t)"/>`+"\n", xy(trail[0]), xy(trail[1]), xy(trail[2]), xy(trail[3]))
	for i := range lines {
		a, c := line(i)
		fmt.Fprintf(&b, `<path d="M%s L%s" stroke="url(#l%d)" stroke-width="%s" stroke-linecap="round"/>`+"\n", xy(a), xy(c), i, f(lines[i].width))
	}
	fmt.Fprintf(&b, `<circle cx="%s" cy="%s" r="%s" fill="#fff" fill-opacity="0.08"/>`+"\n", f(planet.x), f(planet.y), f(radius+9))
	fmt.Fprintf(&b, `<circle cx="%s" cy="%s" r="%s" fill="#fff"/>`+"\n", f(planet.x), f(planet.y), f(radius))
	fmt.Fprintf(&b, `<g fill="none" stroke="#000" stroke-opacity="0.32" stroke-width="2.6"><ellipse cx="%[1]s" cy="%[2]s" rx="%[3]s" ry="%[4]s" transform="rotate(%[5]s %[1]s %[2]s)"/><ellipse cx="%[1]s" cy="%[2]s" rx="%[4]s" ry="%[6]s" transform="rotate(%[5]s %[1]s %[2]s)"/></g>`+"\n",
		f(planet.x), f(planet.y), f(radius*0.42), f(radius-1), f(tilt), f(radius*0.34))
	b.WriteString("</g></svg>\n")
	return b.String()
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
	os.Remove("assets/icon.png")
	must(os.WriteFile("assets/icon.svg", []byte(svg()), 0o644))
	must(os.WriteFile("assets/mercury.ico", ico([]int{16, 20, 24, 32, 40, 48, 64, 96, 128, 256}), 0o644))
	must(os.WriteFile("web/img/favicon.ico", ico([]int{16, 24, 32, 48, 64}), 0o644))
	for _, s := range []int{16, 32, 48, 96, 256} {
		must(os.WriteFile(fmt.Sprintf("web/img/icon-%d.png", s), pngBytes(render(s)), 0o644))
	}
	fmt.Println("icon: assets/icon.svg, assets/mercury.ico, web/img")
}
