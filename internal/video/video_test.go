package video

import "testing"

func TestNV12Colors(t *testing.T) {
	w, h := 4, 2
	px := make([]byte, w*h*4)
	for i := 0; i < w*h; i++ {
		px[i*4], px[i*4+1], px[i*4+2], px[i*4+3] = 255, 255, 255, 255
	}
	dst := make([]byte, w*h*3/2)
	NV12(px, w, h, w*4, dst)
	if dst[0] != 235 || dst[w*h] < 126 || dst[w*h] > 129 {
		t.Fatalf("white -> %v", dst)
	}
	for i := range px {
		px[i] = 0
	}
	NV12(px, w, h, w*4, dst)
	if dst[0] != 16 || dst[w*h] != 128 || dst[w*h+1] != 128 {
		t.Fatalf("black -> %v", dst)
	}
}

func TestTimelineMapsKeptSpans(t *testing.T) {
	tl := newTimeline([]Span{{4000, 6000}, {0, 1000}, {5000, 7000}}, 10000)
	if tl.length() != 4000 {
		t.Fatalf("length %d", tl.length())
	}
	if v, ok := tl.at(500); !ok || v != 500 {
		t.Fatal(v, ok)
	}
	if _, ok := tl.at(2000); ok {
		t.Fatal("cut frame kept")
	}
	if v, ok := tl.at(4500); !ok || v != 1500 {
		t.Fatal(v, ok)
	}
	if tl := newTimeline([]Span{{100, 900}}, 0); tl.length() != 800 {
		t.Fatal("unknown duration dropped the span")
	}
}
