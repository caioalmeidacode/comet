package sound

import (
	"math"
	"math/bits"
)

type fft struct {
	n   int
	rev []int
	cos []float64
	sin []float64
	win []float64
}

func newFFT(n int) *fft {
	f := &fft{n: n, rev: make([]int, n), cos: make([]float64, n/2), sin: make([]float64, n/2), win: make([]float64, n)}
	shift := bits.LeadingZeros(uint(n)) + 1
	for i := range f.rev {
		f.rev[i] = int(bits.Reverse(uint(i)) >> shift)
	}
	for i := 0; i < n/2; i++ {
		a := -2 * math.Pi * float64(i) / float64(n)
		f.cos[i], f.sin[i] = math.Cos(a), math.Sin(a)
	}
	for i := range f.win {
		f.win[i] = 0.5 - 0.5*math.Cos(2*math.Pi*float64(i)/float64(n))
	}
	return f
}

func (f *fft) power(in []float64, re, im, out []float64) {
	for i, v := range in {
		j := f.rev[i]
		re[j], im[j] = v*f.win[i], 0
	}
	for size := 2; size <= f.n; size <<= 1 {
		half, step := size/2, f.n/size
		for start := 0; start < f.n; start += size {
			for k := 0; k < half; k++ {
				c, s := f.cos[k*step], f.sin[k*step]
				a, b := start+k, start+k+half
				tr := re[b]*c - im[b]*s
				ti := re[b]*s + im[b]*c
				re[b], im[b] = re[a]-tr, im[a]-ti
				re[a], im[a] = re[a]+tr, im[a]+ti
			}
		}
	}
	for i := range out {
		out[i] = re[i]*re[i] + im[i]*im[i]
	}
}
