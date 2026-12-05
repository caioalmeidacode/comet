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

type vec struct{ x, y, z float64 }

func (a vec) dot(b vec) float64 { return a.x*b.x + a.y*b.y + a.z*b.z }

func (a vec) norm() vec {
	l := math.Sqrt(a.dot(a))
	return vec{a.x / l, a.y / l, a.z / l}
}

type crater struct{ lat, lon, size, depth float64 }

var (
	craters = []crater{
		{28, -28, 17, 1}, {-18, 12, 17, 0.9}, {42, 34, 9, 1}, {-44, -36, 12, 0.8}, {6, -54, 10, 0.9},
		{-6, 46, 13, 0.8}, {62, -4, 8, 0.7}, {12, 18, 6, 1}, {-30, 58, 8, 0.7}, {20, 64, 7, 0.8},
		{-58, 20, 9, 0.7}, {34, 2, 5, 1}, {-2, -18, 5, 0.9}, {-24, -62, 7, 0.7}, {52, -50, 7, 0.7},
		{-40, -8, 5, 0.9}, {0, 82, 10, 0.6}, {16, -80, 9, 0.6},
	}
	light  = vec{-0.72, 0.5, 0.42}.norm()
	center = 128.0
	radius = 84.0
	stars  = [][3]float64{{30, 36, 1.6}, {214, 28, 1.2}, {226, 92, 1.8}, {22, 160, 1.1}, {48, 226, 1.5}, {200, 222, 1.3}, {236, 180, 1}, {122, 18, 1}, {16, 98, 0.9}}
)

func dir(lat, lon float64) vec {
	la, lo := lat*math.Pi/180, lon*math.Pi/180
	return vec{math.Cos(la) * math.Sin(lo), math.Sin(la), math.Cos(la) * math.Cos(lo)}
}

func hash(x, y, z int) float64 {
	h := uint32(x*374761393 + y*668265263 + z*1274126177)
	h = (h ^ (h >> 13)) * 1274126177
	return float64(h^(h>>16)) / 4294967295
}

func noise(p vec) float64 {
	var s, amp, tot float64 = 0, 1, 0
	for o := 0; o < 4; o++ {
		f := math.Pow(2, float64(o)) * 3
		x, y, z := p.x*f, p.y*f, p.z*f
		ix, iy, iz := math.Floor(x), math.Floor(y), math.Floor(z)
		fx, fy, fz := x-ix, y-iy, z-iz
		fx, fy, fz = fx*fx*(3-2*fx), fy*fy*(3-2*fy), fz*fz*(3-2*fz)
		var v float64
		for c := 0; c < 8; c++ {
			dx, dy, dz := c&1, c>>1&1, c>>2&1
			w := (float64(dx)*fx + float64(1-dx)*(1-fx)) * (float64(dy)*fy + float64(1-dy)*(1-fy)) * (float64(dz)*fz + float64(1-dz)*(1-fz))
			v += w * hash(int(ix)+dx, int(iy)+dy, int(iz)+dz)
		}
		s += v * amp
		tot += amp
		amp *= 0.5
	}
	return s / tot
}

func height(n vec) float64 {
	var h float64
	for _, c := range craters {
		d := math.Acos(math.Max(-1, math.Min(1, n.dot(dir(c.lat, c.lon))))) * 180 / math.Pi
		t := d / c.size
		switch {
		case t < 1:
			h += c.depth * c.size * 0.0045 * (t*t - 1)
		case t < 1.45:
			h += c.depth * c.size * 0.0045 * 0.4 * math.Cos((t-1)/0.45*math.Pi/2)
		}
	}
	return h
}

func surface(x, y float64) (vec, bool) {
	u, v := (x-center)/radius, (center-y)/radius
	r := u*u + v*v
	if r > 1 {
		return vec{}, false
	}
	return vec{u, v, math.Sqrt(1 - r)}, true
}

func shade(x, y float64) (float64, bool) {
	n, ok := surface(x, y)
	if !ok {
		return 0, false
	}
	const e = 0.6
	hx := func(dx, dy float64) float64 {
		m, ok := surface(x+dx, y+dy)
		if !ok {
			return height(n)
		}
		return height(m)
	}
	gx := (hx(e, 0) - hx(-e, 0)) / (2 * e) * radius
	gy := (hx(0, -e) - hx(0, e)) / (2 * e) * radius
	p := vec{n.x - gx*0.9, n.y - gy*0.9, n.z}.norm()
	lambert := math.Max(0, p.dot(light))
	albedo := 0.72 + 0.32*noise(n)
	lit := math.Pow(lambert, 0.85) * albedo
	return math.Min(1, 0.035+lit*0.97), true
}

func render(size int) *image.NRGBA {
	img := image.NewNRGBA(image.Rect(0, 0, size, size))
	const ss = 4
	scale := 256 / float64(size)
	for py := 0; py < size; py++ {
		for px := 0; px < size; px++ {
			var g float64
			for sy := 0; sy < ss; sy++ {
				for sx := 0; sx < ss; sx++ {
					x, y := (float64(px)+(float64(sx)+0.5)/ss)*scale, (float64(py)+(float64(sy)+0.5)/ss)*scale
					dx, dy := (x-128)/256, (y-90)/256
					bg := 0.11 - 0.09*math.Min(1, math.Sqrt(dx*dx+dy*dy)/0.75)
					for _, s := range stars {
						if d := math.Hypot(x-s[0], y-s[1]); d < s[2]*2.2 {
							bg = math.Max(bg, math.Exp(-d*d/(s[2]*s[2]*0.8)))
						}
					}
					if x < 3.072 || y < 3.072 || x > 252.928 || y > 252.928 {
						bg = bg*0.88 + 0.12
					}
					v := bg
					if s, ok := shade(x, y); ok {
						v = s
						if r := math.Hypot(x-center, y-center); r > radius-2.2 {
							v = math.Max(v, 0.24*(1-(radius-r)/2.2))
						}
					}
					g += v
				}
			}
			c := uint8(math.Round(g / (ss * ss) * 255))
			o := img.PixOffset(px, py)
			img.Pix[o], img.Pix[o+1], img.Pix[o+2], img.Pix[o+3] = c, c, c, 255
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
	must(os.WriteFile("assets/mercury.ico", ico([]int{16, 20, 24, 32, 40, 48, 64, 96, 128, 256}), 0o644))
	must(os.WriteFile("web/img/favicon.ico", ico([]int{16, 24, 32, 48, 64}), 0o644))
	for _, s := range []int{16, 32, 48, 96, 256} {
		must(os.WriteFile(fmt.Sprintf("web/img/icon-%d.png", s), pngBytes(render(s)), 0o644))
	}
	fmt.Println("icon: assets/icon.png, assets/mercury.ico, web/img")
}
