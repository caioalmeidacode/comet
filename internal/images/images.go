package images

import (
	"bytes"
	"errors"
	"image"
	"image/color"
	"image/draw"
	_ "image/gif"
	"image/jpeg"
	"image/png"
	"math"
	"os"
	"sort"

	"lookingglass/internal/pixels"
)

type Info struct {
	Width  int    `json:"width"`
	Height int    `json:"height"`
	Format string `json:"format"`
	Bytes  int64  `json:"bytes"`
}

type Options struct {
	MaxBytes int64         `json:"maxBytes"`
	MaxPx    int           `json:"maxPx"`
	Format   string        `json:"format"`
	Dither   float64       `json:"dither"`
	Progress func(float64) `json:"-"`
	Stop     func() bool   `json:"-"`
}

type Result struct {
	Width   int    `json:"width"`
	Height  int    `json:"height"`
	Bytes   int64  `json:"bytes"`
	Format  string `json:"format"`
	Quality int    `json:"quality"`
	Colors  int    `json:"colors"`
	Fits    bool   `json:"fits"`
	Kept    bool   `json:"kept"`
}

var (
	errFormat   = errors.New("formato de imagem não suportado (use PNG, JPEG ou GIF)")
	errCanceled = errors.New("cancelado")
)

func Inspect(path string) (Info, error) {
	f, err := os.Open(path)
	if err != nil {
		return Info{}, err
	}
	defer f.Close()
	cfg, format, err := image.DecodeConfig(f)
	if err != nil {
		return Info{}, errFormat
	}
	st, _ := f.Stat()
	return Info{Width: cfg.Width, Height: cfg.Height, Format: format, Bytes: st.Size()}, nil
}

type alphaKind int

const (
	opaque alphaKind = iota
	binaryAlpha
	partialAlpha
)

func load(path string) (*image.RGBA, string, []byte, error) {
	raw, err := os.ReadFile(path)
	if err != nil {
		return nil, "", nil, err
	}
	img, format, err := image.Decode(bytes.NewReader(raw))
	if err != nil {
		return nil, "", nil, errFormat
	}
	b := img.Bounds()
	rgba := image.NewRGBA(image.Rect(0, 0, b.Dx(), b.Dy()))
	draw.Draw(rgba, rgba.Rect, img, b.Min, draw.Src)
	return rgba, format, raw, nil
}

func classify(img *image.RGBA) alphaKind {
	k := opaque
	for i := 3; i < len(img.Pix); i += 4 {
		switch img.Pix[i] {
		case 255:
		case 0:
			k = binaryAlpha
		default:
			return partialAlpha
		}
	}
	return k
}

func flatten(img *image.RGBA) *image.RGBA {
	out := image.NewRGBA(img.Rect)
	for i := 0; i < len(img.Pix); i += 4 {
		a := 255 - uint16(img.Pix[i+3])
		out.Pix[i] = uint8(uint16(img.Pix[i]) + a)
		out.Pix[i+1] = uint8(uint16(img.Pix[i+1]) + a)
		out.Pix[i+2] = uint8(uint16(img.Pix[i+2]) + a)
		out.Pix[i+3] = 255
	}
	return out
}

func resize(img *image.RGBA, w, h int, alpha alphaKind) *image.RGBA {
	sw, sh := img.Rect.Dx(), img.Rect.Dy()
	if sw == w && sh == h {
		return img
	}
	rz := pixels.NewResizer(sw, sh, w, h)
	out := rz.Apply(img)
	if alpha == opaque {
		return out
	}
	mask := image.NewRGBA(img.Rect)
	for i := 3; i < len(img.Pix); i += 4 {
		a := img.Pix[i]
		mask.Pix[i-3], mask.Pix[i-2], mask.Pix[i-1] = a, a, a
	}
	m := rz.Apply(mask)
	for i := 0; i < len(out.Pix); i += 4 {
		a := m.Pix[i]
		if alpha == binaryAlpha {
			if a >= 128 {
				a = 255
			} else {
				a = 0
			}
		}
		out.Pix[i+3] = a
		for k := 0; k < 3; k++ {
			out.Pix[i+k] = min(out.Pix[i+k], a)
		}
		if a == 0 {
			out.Pix[i], out.Pix[i+1], out.Pix[i+2] = 0, 0, 0
		}
	}
	return out
}

func uniqueColors(img *image.RGBA, limit int) []color.RGBA {
	seen := map[uint32]struct{}{}
	for i := 0; i < len(img.Pix); i += 4 {
		k := uint32(img.Pix[i])<<24 | uint32(img.Pix[i+1])<<16 | uint32(img.Pix[i+2])<<8 | uint32(img.Pix[i+3])
		if _, ok := seen[k]; !ok {
			seen[k] = struct{}{}
			if len(seen) > limit {
				return nil
			}
		}
	}
	out := make([]color.RGBA, 0, len(seen))
	for k := range seen {
		out = append(out, color.RGBA{uint8(k >> 24), uint8(k >> 16), uint8(k >> 8), uint8(k)})
	}
	sort.Slice(out, func(i, j int) bool {
		a, b := out[i], out[j]
		return uint32(a.R)<<24|uint32(a.G)<<16|uint32(a.B)<<8|uint32(a.A) < uint32(b.R)<<24|uint32(b.G)<<16|uint32(b.B)<<8|uint32(b.A)
	})
	return out
}

func encodePNG(img image.Image) []byte {
	var buf bytes.Buffer
	enc := png.Encoder{CompressionLevel: png.BestCompression}
	enc.Encode(&buf, img)
	return buf.Bytes()
}

func lossless(img *image.RGBA) ([]byte, int) {
	if cols := uniqueColors(img, 256); cols != nil {
		pal := make(color.Palette, len(cols))
		idx := make(map[color.RGBA]uint8, len(cols))
		for i, c := range cols {
			pal[i] = c
			idx[c] = uint8(i)
		}
		p := image.NewPaletted(img.Rect, pal)
		for i, j := 0, 0; i < len(img.Pix); i, j = i+4, j+1 {
			p.Pix[j] = idx[color.RGBA{img.Pix[i], img.Pix[i+1], img.Pix[i+2], img.Pix[i+3]}]
		}
		return encodePNG(p), len(cols)
	}
	return encodePNG(img), 0
}

func quantize(img *image.RGBA, colors int, dither float64, alpha alphaKind) ([]byte, int) {
	hist := pixels.NewHistogram()
	for i := 0; i < len(img.Pix); i += 4 {
		if img.Pix[i+3] != 0 {
			hist.Add(pixels.RGB{R: img.Pix[i], G: img.Pix[i+1], B: img.Pix[i+2]}, 1)
		}
	}
	slots := colors
	if alpha == binaryAlpha {
		slots--
	}
	pal := pixels.BuildPalette(hist, slots)
	m := pixels.NewMapper(pal)
	cp := make(color.Palette, 0, len(pal)+1)
	for _, c := range pal {
		cp = append(cp, color.RGBA{c.R, c.G, c.B, 255})
	}
	clear := uint8(len(cp))
	if alpha == binaryAlpha {
		cp = append(cp, color.RGBA{})
	}
	w, h := img.Rect.Dx(), img.Rect.Dy()
	out := image.NewPaletted(img.Rect, cp)
	cur, next := make([]float32, (w+2)*3), make([]float32, (w+2)*3)
	s := float32(dither)
	for y := 0; y < h; y++ {
		cur, next = next, cur
		for k := range next {
			next[k] = 0
		}
		rtl := y%2 == 1
		for step := 0; step < w; step++ {
			x, dir := step, 1
			if rtl {
				x, dir = w-1-step, -1
			}
			o := y*img.Stride + x*4
			if img.Pix[o+3] == 0 {
				out.Pix[y*w+x] = clear
				continue
			}
			e := (x + 1) * 3
			r := float32(img.Pix[o]) + cur[e]
			g := float32(img.Pix[o+1]) + cur[e+1]
			b := float32(img.Pix[o+2]) + cur[e+2]
			ni := m.Nearest(pixels.RGB{R: pixels.ClampByte(r), G: pixels.ClampByte(g), B: pixels.ClampByte(b)})
			out.Pix[y*w+x] = ni
			if s > 0 {
				got := pal[ni]
				er, eg, eb := clampErr((r-float32(got.R))*s), clampErr((g-float32(got.G))*s), clampErr((b-float32(got.B))*s)
				spread := func(buf []float32, xx int, f float32) {
					k := (xx + 1) * 3
					if k >= 0 && k+2 < len(buf) {
						buf[k] += er * f
						buf[k+1] += eg * f
						buf[k+2] += eb * f
					}
				}
				spread(cur, x+dir, 7.0/16)
				spread(next, x-dir, 3.0/16)
				spread(next, x, 5.0/16)
				spread(next, x+dir, 1.0/16)
			}
		}
	}
	return encodePNG(out), len(cp)
}

func clampErr(v float32) float32 { return float32(math.Max(-48, math.Min(48, float64(v)))) }

func encodeJPEG(img *image.RGBA, q int) []byte {
	var buf bytes.Buffer
	jpeg.Encode(&buf, img, &jpeg.Options{Quality: q})
	return buf.Bytes()
}

func Optimize(srcPath, dstBase string, o Options) (Result, string, error) {
	img, format, raw, err := load(srcPath)
	if err != nil {
		return Result{}, "", err
	}
	report := func(v float64) {
		if o.Progress != nil {
			o.Progress(math.Min(v, 1))
		}
	}
	target := o.Format
	if target != "png" && target != "jpeg" {
		target = "png"
		if format == "jpeg" {
			target = "jpeg"
		}
	}
	alpha := classify(img)
	if target == "jpeg" && alpha != opaque {
		img, alpha = flatten(img), opaque
	}
	sw, sh := img.Rect.Dx(), img.Rect.Dy()
	w, h := pixels.FitBox(sw, sh, o.MaxPx)
	limit := float64(o.MaxBytes)
	fits := func(b []byte) bool { return o.MaxBytes <= 0 || float64(len(b)) <= limit }

	var best []byte
	res := Result{Format: target}
	tries := 0
	for round := 0; round < 14; round++ {
		if o.Stop != nil && o.Stop() {
			return Result{}, "", errCanceled
		}
		cur := resize(img, w, h, alpha)
		res.Width, res.Height = w, h
		var out []byte
		if target == "jpeg" {
			if o.MaxBytes <= 0 {
				out, res.Quality = encodeJPEG(cur, 88), 88
			} else {
				lo, hi := 35, 92
				for lo <= hi {
					q := (lo + hi + 1) / 2
					b := encodeJPEG(cur, q)
					tries++
					report(float64(tries) / 24)
					if fits(b) {
						out, res.Quality, lo = b, q, q+1
					} else {
						hi = q - 1
					}
				}
				if out == nil {
					out, res.Quality = encodeJPEG(cur, 35), 35
				}
			}
		} else {
			out, res.Colors = lossless(cur)
			tries++
			report(float64(tries) / 24)
			if !fits(out) && alpha != partialAlpha {
				for _, n := range []int{256, 128, 64} {
					b, cols := quantize(cur, n, o.Dither, alpha)
					tries++
					report(float64(tries) / 24)
					if len(b) < len(out) {
						out, res.Colors = b, cols
					}
					if fits(out) {
						break
					}
				}
			}
		}
		best = out
		if fits(out) || w <= 16 || h <= 16 {
			break
		}
		s := math.Sqrt(limit/float64(len(out))) * 0.95
		s = math.Min(s, 0.92)
		w, h = max(16, int(float64(w)*s)), max(16, int(float64(h)*s))
	}
	res.Fits = fits(best)
	ext := ".png"
	if target == "jpeg" {
		ext = ".jpg"
	}
	if res.Width == sw && res.Height == sh && format == target && len(raw) <= len(best) {
		best, res.Kept, res.Fits = raw, true, fits(raw)
	}
	res.Bytes = int64(len(best))
	dst := dstBase + ext
	if err := os.WriteFile(dst, best, 0o644); err != nil {
		return Result{}, "", err
	}
	report(1)
	return res, dst, nil
}
