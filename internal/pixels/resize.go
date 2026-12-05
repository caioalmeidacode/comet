package pixels

import (
	"image"
	"math"
	"runtime"
	"sync"
)

type weights struct {
	start []int
	w     [][]float32
}

func lanczos(x float64) float64 {
	if x == 0 {
		return 1
	}
	if x <= -3 || x >= 3 {
		return 0
	}
	px := math.Pi * x
	return 3 * math.Sin(px) * math.Sin(px/3) / (px * px)
}

func makeWeights(src, dst int) weights {
	scale := float64(src) / float64(dst)
	support := 3.0 * math.Max(scale, 1)
	ws := weights{start: make([]int, dst), w: make([][]float32, dst)}
	for i := 0; i < dst; i++ {
		center := (float64(i)+0.5)*scale - 0.5
		lo := int(math.Floor(center - support))
		hi := int(math.Ceil(center + support))
		lo, hi = max(lo, 0), min(hi, src-1)
		row := make([]float32, hi-lo+1)
		var sum float64
		for j := lo; j <= hi; j++ {
			v := lanczos((float64(j) - center) / math.Max(scale, 1))
			row[j-lo] = float32(v)
			sum += v
		}
		if sum != 0 {
			for k := range row {
				row[k] = float32(float64(row[k]) / sum)
			}
		}
		ws.start[i], ws.w[i] = lo, row
	}
	return ws
}

type Resizer struct {
	sw, sh, dw, dh int
	wx, wy         weights
	tmp            []float32
}

func NewResizer(sw, sh, dw, dh int) *Resizer {
	return &Resizer{sw: sw, sh: sh, dw: dw, dh: dh, wx: makeWeights(sw, dw), wy: makeWeights(sh, dh), tmp: make([]float32, dw*sh*3)}
}

func ClampByte(v float32) uint8 {
	if v <= 0 {
		return 0
	}
	if v >= 255 {
		return 255
	}
	return uint8(v + 0.5)
}

func ParallelRows(n int, fn func(y0, y1 int)) {
	workers := min(runtime.NumCPU(), max(1, n/16))
	var wg sync.WaitGroup
	chunk := (n + workers - 1) / workers
	for w := 0; w < workers; w++ {
		y0, y1 := w*chunk, min(n, (w+1)*chunk)
		if y0 >= y1 {
			break
		}
		wg.Add(1)
		go func() {
			defer wg.Done()
			fn(y0, y1)
		}()
	}
	wg.Wait()
}

func (r *Resizer) Apply(src *image.RGBA) *image.RGBA {
	if r.sw == r.dw && r.sh == r.dh {
		return src
	}
	ParallelRows(r.sh, func(ya, yb int) {
		for y := ya; y < yb; y++ {
			row := src.Pix[y*src.Stride:]
			for x := 0; x < r.dw; x++ {
				var cr, cg, cb float32
				s := r.wx.start[x]
				for k, w := range r.wx.w[x] {
					p := (s + k) * 4
					cr += float32(row[p]) * w
					cg += float32(row[p+1]) * w
					cb += float32(row[p+2]) * w
				}
				t := (y*r.dw + x) * 3
				r.tmp[t], r.tmp[t+1], r.tmp[t+2] = cr, cg, cb
			}
		}
	})
	dst := image.NewRGBA(image.Rect(0, 0, r.dw, r.dh))
	ParallelRows(r.dh, func(ya, yb int) {
		acc := make([]float32, r.dw*3)
		for y := ya; y < yb; y++ {
			for i := range acc {
				acc[i] = 0
			}
			s := r.wy.start[y]
			for k, w := range r.wy.w[y] {
				line := r.tmp[(s+k)*r.dw*3 : (s+k+1)*r.dw*3]
				for i, v := range line {
					acc[i] += v * w
				}
			}
			out := dst.Pix[y*dst.Stride:]
			for x := 0; x < r.dw; x++ {
				out[x*4], out[x*4+1], out[x*4+2], out[x*4+3] = ClampByte(acc[x*3]), ClampByte(acc[x*3+1]), ClampByte(acc[x*3+2]), 255
			}
		}
	})
	return dst
}

func FitBox(w, h, box int) (int, int) {
	if box <= 0 || (w <= box && h <= box) {
		return w, h
	}
	s := math.Min(float64(box)/float64(w), float64(box)/float64(h))
	return max(1, int(math.Round(float64(w)*s))), max(1, int(math.Round(float64(h)*s)))
}

func ScaleWidth(w, h, width int) (int, int) {
	if width >= w {
		return w, h
	}
	return width, max(1, int(math.Round(float64(h)*float64(width)/float64(w))))
}
