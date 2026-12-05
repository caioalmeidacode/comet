package gifs

import (
	"errors"
	"image"
	"io"
	"math"

	"lookingglass/internal/pixels"
)

type Source interface {
	Size() (int, int)
	Count() int
	Each(from, to int, fn func(i int, img *image.RGBA, ms int) error) error
	Delays() []int
}

type EncodeOptions struct {
	Width    int
	Colors   int
	Dither   float64
	Step     int
	From     int
	To       int
	Progress func(float64)
	Stop     func() bool
}

type EncodeResult struct {
	Width    int   `json:"width"`
	Height   int   `json:"height"`
	Frames   int   `json:"frames"`
	Duration int   `json:"duration"`
	Bytes    int64 `json:"bytes"`
	Colors   int   `json:"colors"`
}

var (
	errEmpty    = errors.New("nenhum quadro para gravar")
	errCanceled = errors.New("cancelado")
)

const paletteSamples = 3_000_000

type countingWriter struct {
	w io.Writer
	n int64
}

func (c *countingWriter) Write(p []byte) (int, error) {
	n, err := c.w.Write(p)
	c.n += int64(n)
	return n, err
}

func (o *EncodeOptions) normalize(src Source) {
	if o.Step < 1 {
		o.Step = 1
	}
	if o.To <= 0 || o.To > src.Count() {
		o.To = src.Count()
	}
	o.From = min(max(o.From, 0), o.To)
	o.Colors = min(max(o.Colors, 2), 255)
	o.Dither = math.Min(math.Max(o.Dither, 0), 1)
}

func groups(src Source, o EncodeOptions, fn func(rep *image.RGBA, ms int) error) error {
	var rep *image.RGBA
	ms := 0
	err := src.Each(o.From, o.To, func(i int, img *image.RGBA, d int) error {
		if o.Stop != nil && o.Stop() {
			return errCanceled
		}
		if (i-o.From)%o.Step == 0 {
			if rep != nil {
				if err := fn(rep, ms); err != nil {
					return err
				}
			}
			rep, ms = cloneRGBA(img), 0
		}
		ms += d
		return nil
	})
	if err != nil {
		return err
	}
	if rep != nil {
		return fn(rep, ms)
	}
	return nil
}

func cloneRGBA(img *image.RGBA) *image.RGBA {
	c := image.NewRGBA(img.Rect)
	copy(c.Pix, img.Pix)
	return c
}

func samePixel(a, b []byte, p int) bool {
	return a[p] == b[p] && a[p+1] == b[p+1] && a[p+2] == b[p+2]
}

func Encode(src Source, w io.Writer, o EncodeOptions) (EncodeResult, error) {
	o.normalize(src)
	sw, sh := src.Size()
	width := o.Width
	if width <= 0 {
		width = sw
	}
	dw, dh := pixels.ScaleWidth(sw, sh, width)
	rz := pixels.NewResizer(sw, sh, dw, dh)
	total := (o.To - o.From + o.Step - 1) / o.Step
	if total == 0 {
		return EncodeResult{}, errEmpty
	}
	report := func(v float64) {
		if o.Progress != nil {
			o.Progress(math.Min(v, 1))
		}
	}

	var cache []*image.RGBA
	useCache := (sw != dw || sh != dh) && int64(dw)*int64(dh)*4*int64(total) <= 384<<20
	resized := func(k int, rep *image.RGBA) *image.RGBA {
		if useCache && k < len(cache) {
			return cache[k]
		}
		img := rz.Apply(rep)
		if useCache {
			cache = append(cache, img)
		}
		return img
	}

	hist := pixels.NewHistogram()
	stride := max(1, dw*dh*total/paletteSamples)
	counter := 0
	var prev *image.RGBA
	done := 0
	err := groups(src, o, func(rep *image.RGBA, _ int) error {
		img := resized(done, rep)
		for p := 0; p < len(img.Pix); p += 4 {
			if prev != nil && samePixel(img.Pix, prev.Pix, p) {
				continue
			}
			counter++
			if counter%stride == 0 {
				hist.Add(pixels.RGB{R: img.Pix[p], G: img.Pix[p+1], B: img.Pix[p+2]}, 1)
			}
		}
		prev = img
		done++
		report(0.3 * float64(done) / float64(total))
		return nil
	})
	if err != nil {
		return EncodeResult{}, err
	}
	pal := pixels.BuildPalette(hist, o.Colors)
	m := pixels.NewMapper(pal)
	cw := &countingWriter{w: w}
	gw := newWriter(cw, dw, dh, pal)
	transparent := byte(len(pal))

	canvas := make([]int16, dw*dh)
	for i := range canvas {
		canvas[i] = -1
	}
	errCur := make([]float32, (dw+2)*3)
	errNext := make([]float32, (dw+2)*3)
	changed := make([]bool, dw*dh)
	prev = nil
	done = 0
	res := EncodeResult{Width: dw, Height: dh, Colors: len(pal)}

	type pending struct {
		x, y, w, h int
		idx        []byte
		ms         int
	}
	var pend *pending
	carry := 0.0
	flush := func() error {
		if pend == nil {
			return nil
		}
		exact := float64(pend.ms)/10 + carry
		cs := max(2, int(math.Round(exact)))
		carry = exact - float64(cs)
		res.Frames++
		res.Duration += pend.ms
		return gw.frame(pend.x, pend.y, pend.w, pend.h, pend.idx, cs)
	}

	err = groups(src, o, func(rep *image.RGBA, ms int) error {
		img := resized(done, rep)
		done++
		report(0.3 + 0.7*float64(done)/float64(total))
		x0, y0, x1, y1 := dw, dh, -1, -1
		for y := 0; y < dh; y++ {
			for x := 0; x < dw; x++ {
				i := y*dw + x
				c := prev == nil || !samePixel(img.Pix, prev.Pix, i*4)
				changed[i] = c
				if c {
					x0, y0, x1, y1 = min(x0, x), min(y0, y), max(x1, x), max(y1, y)
				}
			}
		}
		prev = img
		if x1 < 0 {
			if pend != nil {
				pend.ms += ms
			}
			return nil
		}
		bw, bh := x1-x0+1, y1-y0+1
		idx := make([]byte, bw*bh)
		visible := false
		for k := range errNext {
			errNext[k] = 0
		}
		for y := y0; y <= y1; y++ {
			errCur, errNext = errNext, errCur
			for k := range errNext {
				errNext[k] = 0
			}
			rtl := (y-y0)%2 == 1
			for step := 0; step < bw; step++ {
				x := x0 + step
				dir := 1
				if rtl {
					x, dir = x1-step, -1
				}
				i := y*dw + x
				o4 := i * 4
				e := (x + 1) * 3
				if !changed[i] {
					idx[(y-y0)*bw+(x-x0)] = transparent
					continue
				}
				r := float32(img.Pix[o4]) + errCur[e]
				g := float32(img.Pix[o4+1]) + errCur[e+1]
				b := float32(img.Pix[o4+2]) + errCur[e+2]
				want := pixels.RGB{R: pixels.ClampByte(r), G: pixels.ClampByte(g), B: pixels.ClampByte(b)}
				ni := m.Nearest(want)
				if o.Dither > 0 {
					got := pal[ni]
					s := float32(o.Dither)
					er := clampErr((r - float32(got.R)) * s)
					eg := clampErr((g - float32(got.G)) * s)
					eb := clampErr((b - float32(got.B)) * s)
					spread(errCur, errNext, x, dir, er, eg, eb)
				}
				out := transparent
				if canvas[i] != int16(ni) {
					canvas[i] = int16(ni)
					out = ni
					visible = true
				}
				idx[(y-y0)*bw+(x-x0)] = out
			}
		}
		if !visible {
			if pend != nil {
				pend.ms += ms
			}
			return nil
		}
		if err := flush(); err != nil {
			return err
		}
		pend = &pending{x0, y0, bw, bh, idx, ms}
		return nil
	})
	if err != nil {
		return EncodeResult{}, err
	}
	if err := flush(); err != nil {
		return EncodeResult{}, err
	}
	if res.Frames == 0 {
		return EncodeResult{}, errEmpty
	}
	if err := gw.close(); err != nil {
		return EncodeResult{}, err
	}
	res.Bytes = cw.n
	report(1)
	return res, nil
}

func clampErr(v float32) float32 {
	const lim = 48
	if v > lim {
		return lim
	}
	if v < -lim {
		return -lim
	}
	return v
}

func spread(cur, next []float32, x, dir int, er, eg, eb float32) {
	add := func(buf []float32, xx int, f float32) {
		k := (xx + 1) * 3
		if k < 0 || k+2 >= len(buf) {
			return
		}
		buf[k] += er * f
		buf[k+1] += eg * f
		buf[k+2] += eb * f
	}
	add(cur, x+dir, 7.0/16)
	add(next, x-dir, 3.0/16)
	add(next, x, 5.0/16)
	add(next, x+dir, 1.0/16)
}
