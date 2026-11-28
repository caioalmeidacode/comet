package main

import (
	"bytes"
	"image"
	"image/gif"
	"math"
	"testing"
)

type memSource struct {
	frames []*image.RGBA
	ms     []int
}

func (m *memSource) Size() (int, int) { b := m.frames[0].Rect; return b.Dx(), b.Dy() }
func (m *memSource) Count() int       { return len(m.frames) }
func (m *memSource) Delays() []int    { return m.ms }
func (m *memSource) Each(from, to int, fn func(int, *image.RGBA, int) error) error {
	for i := from; i < to; i++ {
		if err := fn(i, m.frames[i], m.ms[i]); err != nil {
			return err
		}
	}
	return nil
}

func synthetic(n, w, h int, gradient bool) *memSource {
	m := &memSource{}
	for f := 0; f < n; f++ {
		img := image.NewRGBA(image.Rect(0, 0, w, h))
		for y := 0; y < h; y++ {
			for x := 0; x < w; x++ {
				p := img.PixOffset(x, y)
				r, g, b := uint8(30), uint8(32), uint8(38)
				if gradient {
					r, g, b = uint8(x*255/w), uint8(y*255/h), uint8(96+(x+y)*96/(w+h))
				}
				if y > 20 && y < 24 && x > 10 && x < w-10 {
					r, g, b = 240, 240, 240
				}
				sx := 10 + f*4
				if x >= sx && x < sx+30 && y >= 40 && y < 70 {
					r, g, b = 232, 69, 60
				}
				img.Pix[p], img.Pix[p+1], img.Pix[p+2], img.Pix[p+3] = r, g, b, 255
			}
		}
		m.frames = append(m.frames, img)
		m.ms = append(m.ms, 33)
	}
	m.frames = append(m.frames, m.frames[n-1], m.frames[n-1])
	m.ms = append(m.ms, 33, 33)
	return m
}

func decodeComposite(t *testing.T, data []byte) ([]*image.RGBA, []int) {
	g, err := gif.DecodeAll(bytes.NewReader(data))
	if err != nil {
		t.Fatal(err)
	}
	src := &gifSource{g: g, w: g.Config.Width, h: g.Config.Height}
	for _, d := range g.Delay {
		src.delays = append(src.delays, d*10)
	}
	var out []*image.RGBA
	src.Each(0, len(g.Image), func(_ int, img *image.RGBA, _ int) error { out = append(out, cloneRGBA(img)); return nil })
	return out, g.Delay
}

func psnr(a, b *image.RGBA) float64 {
	var se float64
	n := 0
	for p := 0; p < len(a.Pix); p += 4 {
		for c := 0; c < 3; c++ {
			d := float64(a.Pix[p+c]) - float64(b.Pix[p+c])
			se += d * d
			n++
		}
	}
	if se == 0 {
		return math.Inf(1)
	}
	return 10 * math.Log10(255*255/(se/float64(n)))
}

func TestFlatContentIsLossless(t *testing.T) {
	src := synthetic(20, 200, 100, false)
	var buf bytes.Buffer
	res, err := encodeGIF(src, &buf, EncodeOptions{Colors: 255, Dither: 0.8})
	if err != nil {
		t.Fatal(err)
	}
	frames, delays := decodeComposite(t, buf.Bytes())
	if res.Frames != 20 || len(frames) != 20 {
		t.Fatalf("expected the static tail merged into 20 frames, got %d/%d", res.Frames, len(frames))
	}
	for i, f := range frames {
		if p := psnr(f, src.frames[i]); !math.IsInf(p, 1) {
			t.Fatalf("frame %d not lossless: %.1f dB", i, p)
		}
	}
	total := 0
	for _, d := range delays {
		total += d
	}
	if total < 70 || total > 74 {
		t.Fatalf("timing drifted: %d cs for 22 frames of 33 ms", total)
	}
	t.Logf("flat: %d bytes, %d colors", res.Bytes, res.Colors)
}

func TestGradientQualityAndStability(t *testing.T) {
	src := synthetic(12, 240, 120, true)
	var buf bytes.Buffer
	res, err := encodeGIF(src, &buf, EncodeOptions{Colors: 255, Dither: 0.8})
	if err != nil {
		t.Fatal(err)
	}
	frames, _ := decodeComposite(t, buf.Bytes())
	worst := math.Inf(1)
	for i, f := range frames {
		worst = math.Min(worst, psnr(f, src.frames[i]))
	}
	if worst < 33 {
		t.Fatalf("gradient quality too low: %.1f dB", worst)
	}
	still := 0
	for p := 0; p < len(frames[0].Pix); p += 4 {
		if p/4%240 > 200 && samePixel(frames[3].Pix, frames[4].Pix, p) {
			still++
		}
	}
	if still == 0 {
		t.Fatal("static area changed between frames")
	}
	var pal bytes.Buffer
	if _, err := encodeGIF(src, &pal, EncodeOptions{Colors: 32, Dither: 0, Width: 120}); err != nil {
		t.Fatal(err)
	}
	t.Logf("gradient: %.1f dB worst, %d bytes; 32 colors half size: %d bytes", worst, res.Bytes, pal.Len())
}

func TestFrameStoreRoundTrip(t *testing.T) {
	src := synthetic(6, 64, 80, true)
	fs, err := newFrameStore(t.TempDir()+"/f.bin", 64, 80)
	if err != nil {
		t.Fatal(err)
	}
	for i, f := range src.frames {
		bgra := make([]byte, len(f.Pix))
		for p := 0; p < len(f.Pix); p += 4 {
			bgra[p], bgra[p+1], bgra[p+2], bgra[p+3] = f.Pix[p+2], f.Pix[p+1], f.Pix[p], 0
		}
		fs.add(bgra, i*40)
	}
	fs.finish(8 * 40)
	if fs.Count() != 6 {
		t.Fatalf("expected duplicate frames dropped, got %d", fs.Count())
	}
	i := 0
	fs.Each(0, fs.Count(), func(k int, img *image.RGBA, ms int) error {
		if !math.IsInf(psnr(img, src.frames[k]), 1) {
			t.Fatalf("frame %d differs", k)
		}
		if k == 5 && ms != 120 {
			t.Fatalf("last frame should hold until the end: %d", ms)
		}
		i++
		return nil
	})
	if i != 6 {
		t.Fatal("not all frames read")
	}
}

func TestOptimizeFitsLimits(t *testing.T) {
	src := synthetic(60, 900, 500, true)
	dst := t.TempDir() + "/out.gif"
	res, err := optimize(src, dst, OptimizeOptions{MaxBytes: 400_000, MaxPx: 850, Dither: 0.6})
	if err != nil {
		t.Fatal(err)
	}
	if !res.Fits || res.Bytes > 400_000 || res.Width > 850 || res.Height > 850 {
		t.Fatalf("limits not met: %+v", res)
	}
	if from, to := trimRange([]int{100, 100, 100, 100, 100}, 150, 350); from != 1 || to != 4 {
		t.Fatalf("trim %d %d", from, to)
	}
	t.Logf("optimized: %dx%d, %d frames, step %d, %d colors, %d bytes", res.Width, res.Height, res.Frames, res.Step, res.Colors, res.Bytes)
}
