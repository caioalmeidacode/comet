package main

import (
	"bytes"
	"encoding/binary"
	"fmt"
	"image"
	"image/color"
	"image/png"
	"math"
	"os"
	"strings"
)

type pt struct{ x, y float64 }

type layer struct {
	cover func(x, y float64) bool
	c     color.NRGBA
}

var (
	bodyC  = pt{128, 150}
	bodyR  = 86.0
	stroke = 9.0
	crown  = []pt{{98, 82}, {100, 40}, {114, 58}, {128, 30}, {142, 58}, {156, 40}, {158, 82}}
	seedC  = pt{128, 154}
	seedR  = 44.0
	seedA  = []float64{0.95, 0.78, 0.6, 0.45, 0.34, 0.26}
)

func white(a float64) color.NRGBA { return color.NRGBA{255, 255, 255, uint8(math.Round(a * 255))} }

func segDist(p, a, b pt) float64 {
	dx, dy := b.x-a.x, b.y-a.y
	t := math.Max(0, math.Min(1, ((p.x-a.x)*dx+(p.y-a.y)*dy)/(dx*dx+dy*dy)))
	return math.Hypot(p.x-a.x-t*dx, p.y-a.y-t*dy)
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

func polyStroke(p pt, poly []pt, w float64) bool {
	for i := range poly {
		if segDist(p, poly[i], poly[(i+1)%len(poly)]) <= w/2 {
			return true
		}
	}
	return false
}

func seed(i int) (pt, float64) {
	a := -math.Pi/2 + float64(i)*math.Pi/3
	return pt{seedC.x + seedR*math.Cos(a), seedC.y + seedR*math.Sin(a)}, a
}

func inSeed(p pt, i int, grow float64) bool {
	c, a := seed(i)
	dx, dy := p.x-c.x, p.y-c.y
	u := dx*math.Cos(a) + dy*math.Sin(a)
	v := -dx*math.Sin(a) + dy*math.Cos(a)
	rx, ry := 19+grow, 13+grow
	if u < 0 {
		rx = 14 + grow
	}
	return (u*u)/(rx*rx)+(v*v)/(ry*ry) <= 1
}

func layers() []layer {
	ls := []layer{
		{func(x, y float64) bool { return true }, color.NRGBA{8, 8, 8, 255}},
		{func(x, y float64) bool { return x < 3.072 || y < 3.072 || x > 252.928 || y > 252.928 }, white(0.12)},
		{func(x, y float64) bool { return inPoly(pt{x, y}, crown) }, color.NRGBA{10, 10, 10, 255}},
		{func(x, y float64) bool { return polyStroke(pt{x, y}, crown, stroke) }, white(1)},
		{func(x, y float64) bool { return math.Hypot(x-bodyC.x, y-bodyC.y) <= bodyR }, color.NRGBA{12, 12, 12, 255}},
		{func(x, y float64) bool { return math.Abs(math.Hypot(x-bodyC.x, y-bodyC.y)-bodyR) <= stroke/2 }, white(1)},
	}
	for i := range seedA {
		k := i
		ls = append(ls,
			layer{func(x, y float64) bool { return inSeed(pt{x, y}, k, 0) }, white(seedA[k] * 0.92)},
			layer{func(x, y float64) bool { return inSeed(pt{x, y}, k, 2.2) && !inSeed(pt{x, y}, k, -2.2) }, white(0.35 + seedA[k]*0.65)},
		)
	}
	return ls
}

func over(dst [4]float64, c color.NRGBA, cov float64) [4]float64 {
	a := float64(c.A) / 255 * cov
	for k, v := range []uint8{c.R, c.G, c.B} {
		dst[k] = dst[k]*(1-a) + float64(v)/255*a
	}
	dst[3] = dst[3]*(1-a) + a
	return dst
}

func render(size int) *image.NRGBA {
	img := image.NewNRGBA(image.Rect(0, 0, size, size))
	ls := layers()
	const ss = 6
	scale := 256 / float64(size)
	for y := 0; y < size; y++ {
		for x := 0; x < size; x++ {
			var px [4]float64
			for _, l := range ls {
				hits := 0
				for sy := 0; sy < ss; sy++ {
					for sx := 0; sx < ss; sx++ {
						if l.cover((float64(x)+(float64(sx)+0.5)/ss)*scale, (float64(y)+(float64(sy)+0.5)/ss)*scale) {
							hits++
						}
					}
				}
				if hits > 0 {
					px = over(px, l.c, float64(hits)/ss/ss)
				}
			}
			o := img.PixOffset(x, y)
			img.Pix[o], img.Pix[o+1], img.Pix[o+2], img.Pix[o+3] = uint8(px[0]*255+0.5), uint8(px[1]*255+0.5), uint8(px[2]*255+0.5), uint8(px[3]*255+0.5)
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

func svg() string {
	var b strings.Builder
	f := func(v float64) string { return strings.TrimRight(strings.TrimRight(fmt.Sprintf("%.2f", v), "0"), ".") }
	b.WriteString(`<svg xmlns="http://www.w3.org/2000/svg" viewBox="0 0 256 256" width="256" height="256">`)
	b.WriteString(`<rect width="256" height="256" fill="#080808"/><rect x="1.536" y="1.536" width="252.928" height="252.928" fill="none" stroke="#fff" stroke-opacity="0.12" stroke-width="3.072"/>`)
	var pts []string
	for _, p := range crown {
		pts = append(pts, f(p.x)+","+f(p.y))
	}
	fmt.Fprintf(&b, `<polygon points="%s" fill="#0a0a0a" stroke="#fff" stroke-width="%s" stroke-linejoin="round"/>`, strings.Join(pts, " "), f(stroke))
	fmt.Fprintf(&b, `<circle cx="%s" cy="%s" r="%s" fill="#0c0c0c" stroke="#fff" stroke-width="%s"/>`, f(bodyC.x), f(bodyC.y), f(bodyR), f(stroke))
	for i, a := range seedA {
		c, ang := seed(i)
		fmt.Fprintf(&b, `<g transform="translate(%s %s) rotate(%s)"><path d="M19 0A19 13 0 0 1 0 13A14 13 0 0 1 -14 0A14 13 0 0 1 0 -13A19 13 0 0 1 19 0Z" fill="#fff" fill-opacity="%s" stroke="#fff" stroke-opacity="%s" stroke-width="4.4"/></g>`,
			f(c.x), f(c.y), f(ang*180/math.Pi), f(a*0.92), f(0.35+a*0.65))
	}
	b.WriteString(`</svg>`)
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
	must(os.WriteFile("assets/persephone.ico", ico([]int{16, 20, 24, 32, 40, 48, 64, 96, 128, 256}), 0o644))
	must(os.WriteFile("web/img/favicon.ico", ico([]int{16, 24, 32, 48, 64}), 0o644))
	for _, s := range []int{16, 32, 48, 96, 256} {
		must(os.WriteFile(fmt.Sprintf("web/img/icon-%d.png", s), pngBytes(render(s)), 0o644))
	}
	fmt.Println("icon: assets/icon.svg, assets/persephone.ico, web/img")
}
