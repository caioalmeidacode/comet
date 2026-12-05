package images

import (
	"image"
	"image/png"
	"math"
	"os"
	"path/filepath"
	"testing"
)

func photo(t *testing.T, dir string, w, h int, holes bool) string {
	img := image.NewNRGBA(image.Rect(0, 0, w, h))
	for y := 0; y < h; y++ {
		for x := 0; x < w; x++ {
			p := img.PixOffset(x, y)
			v := math.Sin(float64(x)/17) * math.Cos(float64(y)/23)
			img.Pix[p] = uint8(128 + 100*v)
			img.Pix[p+1] = uint8(x * 255 / w)
			img.Pix[p+2] = uint8((x*y/7 + y) % 256)
			img.Pix[p+3] = 255
			if holes && (x/40+y/40)%2 == 0 {
				img.Pix[p+3] = 0
			}
		}
	}
	path := filepath.Join(dir, "in.png")
	f, _ := os.Create(path)
	png.Encode(f, img)
	f.Close()
	return path
}

func TestPNGFitsLimit(t *testing.T) {
	dir := t.TempDir()
	src := photo(t, dir, 900, 600, false)
	res, path, err := Optimize(src, filepath.Join(dir, "out"), Options{MaxBytes: 150_000, MaxPx: 800, Dither: 0.55})
	if err != nil {
		t.Fatal(err)
	}
	st, _ := os.Stat(path)
	if !res.Fits || st.Size() > 150_000 || res.Width > 800 {
		t.Fatalf("%+v size %d", res, st.Size())
	}
}

func TestJPEGAndAlpha(t *testing.T) {
	dir := t.TempDir()
	src := photo(t, dir, 640, 480, true)
	res, path, err := Optimize(src, filepath.Join(dir, "out"), Options{MaxBytes: 60_000, Format: "jpeg"})
	if err != nil || !res.Fits || filepath.Ext(path) != ".jpg" {
		t.Fatalf("%+v %v", res, err)
	}
	res, path, err = Optimize(src, filepath.Join(dir, "out2"), Options{MaxBytes: 80_000, MaxPx: 320})
	if err != nil || !res.Fits {
		t.Fatalf("%+v %v", res, err)
	}
	f, _ := os.Open(path)
	img, err := png.Decode(f)
	f.Close()
	if err != nil {
		t.Fatal(err)
	}
	if _, _, _, a := img.At(5, 5).RGBA(); a != 0 {
		t.Fatalf("transparency lost")
	}
}
