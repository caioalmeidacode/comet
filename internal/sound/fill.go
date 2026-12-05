package sound

import (
	"math"
	"runtime"
	"sort"
	"sync"
)

type features struct {
	hop   int
	size  int
	count int
	bands int
	v     []float32
}

const (
	bandCount   = 40
	contextSecs = 1.5
	fadeSecs    = 0.035
	alignSecs   = 0.02
	gapMargin   = 0.15
	maxOptions  = 8
)

func mono(c *Clip, i int) float64 { return 0.5 * float64(c.Data[i*2]+c.Data[i*2+1]) }

func analyze(c *Clip) *features {
	size := 1
	for size < int(float64(c.Rate)*0.043) {
		size <<= 1
	}
	hop := max(1, c.Rate/50)
	n := c.Frames()
	count := 0
	if n >= size {
		count = (n-size)/hop + 1
	}
	f := &features{hop: hop, size: size, count: count, bands: bandCount, v: make([]float32, count*bandCount)}
	f.update(c, 0, count)
	return f
}

func (f *features) refresh(c *Clip, from, to int) {
	f.update(c, max(0, (from-f.size)/f.hop), min(f.count, to/f.hop+1))
}

func (f *features) update(c *Clip, k0, k1 int) {
	if k1 <= k0 {
		return
	}
	lo, hi := 50.0, math.Min(16000, float64(c.Rate)/2*0.95)
	edges := make([]int, bandCount+1)
	for b := range edges {
		hz := lo * math.Pow(hi/lo, float64(b)/bandCount)
		edges[b] = min(f.size/2, max(1, int(hz*float64(f.size)/float64(c.Rate))))
	}
	for b := 1; b < len(edges); b++ {
		edges[b] = max(edges[b], edges[b-1]+1)
	}
	workers := min(runtime.NumCPU(), k1-k0)
	var wg sync.WaitGroup
	for w := 0; w < workers; w++ {
		wg.Add(1)
		go func(w int) {
			defer wg.Done()
			tr := newFFT(f.size)
			in, re, im, pw := make([]float64, f.size), make([]float64, f.size), make([]float64, f.size), make([]float64, f.size/2)
			for k := k0 + w; k < k1; k += workers {
				for i := range in {
					in[i] = mono(c, k*f.hop+i)
				}
				tr.power(in, re, im, pw)
				for b := 0; b < bandCount; b++ {
					var e float64
					for j := edges[b]; j < edges[b+1] && j < len(pw); j++ {
						e += pw[j]
					}
					f.v[k*bandCount+b] = float32(10 * math.Log10(e+1e-9))
				}
			}
		}(w)
	}
	wg.Wait()
}

type Span struct{ A, B int }

func overlaps(a0, a1, b0, b1 int) bool { return a0 < b1 && b0 < a1 }

type option struct {
	offset int
	score  float64
}

func searchOptions(c *Clip, f *features, a, b int, avoid []Span) []option {
	n := c.Frames()
	if f.count == 0 {
		return nil
	}
	ctx := max(4, int(contextSecs*float64(c.Rate))/f.hop)
	fade := int(fadeSecs * float64(c.Rate))
	margin := int(gapMargin * float64(c.Rate))
	beforeEnd := 0
	if a-fade-f.size >= 0 {
		beforeEnd = (a-fade-f.size)/f.hop + 1
	}
	beforeStart := max(0, beforeEnd-ctx)
	afterStart := (b + fade + f.hop - 1) / f.hop
	afterEnd := min(f.count, afterStart+ctx)
	if beforeEnd <= beforeStart && afterEnd <= afterStart {
		return nil
	}
	type frame struct {
		k int
		w float64
	}
	var ref []frame
	for k := beforeStart; k < beforeEnd; k++ {
		ref = append(ref, frame{k, 1 + 3*math.Exp(-float64(beforeEnd-1-k)/5)})
	}
	for k := afterStart; k < afterEnd; k++ {
		ref = append(ref, frame{k, 1 + 3*math.Exp(-float64(k-afterStart)/5)})
	}
	var wsum float64
	for _, r := range ref {
		wsum += r.w
	}
	minK, maxK := ref[0].k, ref[len(ref)-1].k
	var found []option
	var mu sync.Mutex
	var wg sync.WaitGroup
	workers := runtime.NumCPU()
	for w := 0; w < workers; w++ {
		wg.Add(1)
		go func(w int) {
			defer wg.Done()
			var local []option
			for d := -minK + w; d < f.count-maxK; d += workers {
				if d == 0 {
					continue
				}
				off := d * f.hop
				s0, s1 := a-fade+off, b+fade+off
				if s0 < 0 || s1 > n || overlaps(s0, s1, a-fade-margin, b+fade+margin) {
					continue
				}
				bad := false
				for _, sp := range avoid {
					if overlaps(s0, s1, sp.A, sp.B) {
						bad = true
						break
					}
				}
				if bad {
					continue
				}
				var sum float64
				for _, r := range ref {
					x := f.v[r.k*f.bands : (r.k+1)*f.bands]
					y := f.v[(r.k+d)*f.bands : (r.k+d+1)*f.bands]
					var e float64
					for i := range x {
						t := float64(x[i] - y[i])
						e += t * t
					}
					sum += e * r.w
				}
				local = append(local, option{off, sum / wsum / float64(f.bands)})
			}
			mu.Lock()
			found = append(found, local...)
			mu.Unlock()
		}(w)
	}
	wg.Wait()
	sort.Slice(found, func(i, j int) bool {
		if found[i].score != found[j].score {
			return found[i].score < found[j].score
		}
		return found[i].offset < found[j].offset
	})
	apart := (b - a) + int(0.5*float64(c.Rate))
	var out []option
	for _, o := range found {
		ok := true
		for _, p := range out {
			if abs(o.offset-p.offset) < apart {
				ok = false
				break
			}
		}
		if ok {
			out = append(out, o)
			if len(out) == maxOptions {
				break
			}
		}
	}
	return out
}

func abs(v int) int {
	if v < 0 {
		return -v
	}
	return v
}

func correlate(c *Clip, x0, y0, n int) float64 {
	var xy, xx, yy float64
	for i := 0; i < n; i++ {
		x, y := mono(c, x0+i), mono(c, y0+i)
		xy += x * y
		xx += x * x
		yy += y * y
	}
	if xx < 1e-12 || yy < 1e-12 {
		return 0
	}
	return xy / math.Sqrt(xx*yy)
}

func align(c *Clip, a, b, off, hop int) int {
	n := c.Frames()
	fade := int(fadeSecs * float64(c.Rate))
	win := int(alignSecs * float64(c.Rate))
	best, bestScore := off, math.Inf(-1)
	step := max(1, hop/256)
	try := func(o int) {
		if a-fade-win+o < 0 || b+fade+win+o > n || a-fade-win < 0 || b+fade+win > n {
			return
		}
		s := correlate(c, a-fade-win, a-fade-win+o, win+fade) + correlate(c, b, b+o, win+fade)
		if s > bestScore {
			best, bestScore = o, s
		}
	}
	for d := -hop; d <= hop; d += step {
		try(off + d)
	}
	coarse := best
	for d := -step; d <= step; d++ {
		try(coarse + d)
	}
	return best
}

func rms(c *Clip, from, to int) float64 {
	from, to = max(0, from), min(c.Frames(), to)
	if to <= from {
		return 0
	}
	var s float64
	for i := from * 2; i < to*2; i++ {
		s += float64(c.Data[i]) * float64(c.Data[i])
	}
	return math.Sqrt(s / float64((to-from)*2))
}

func fadeGains(u, rho float64) (float64, float64) {
	in := 0.5 - 0.5*math.Cos(math.Pi*u)
	out := 1 - in
	k := 1 / math.Sqrt(in*in+out*out+2*math.Max(0, rho)*in*out)
	return out * k, in * k
}

func patch(c *Clip, a, b, off int) []float32 {
	fade := min(int(fadeSecs*float64(c.Rate)), a, c.Frames()-b)
	span := int(0.5 * float64(c.Rate))
	level := 1.0
	if here, there := rms(c, a-span, a)+rms(c, b, b+span), rms(c, a-span+off, a+off)+rms(c, b+off, b+span+off); there > 1e-6 {
		level = math.Min(2, math.Max(0.5, here/there))
	}
	rhoIn, rhoOut := 0.0, 0.0
	if fade > 0 {
		rhoIn = correlate(c, a-fade, a-fade+off, fade)
		rhoOut = correlate(c, b, b+off, fade)
	}
	out := make([]float32, (b-a+2*fade)*2)
	for t := a - fade; t < b+fade; t++ {
		o := (t - (a - fade)) * 2
		for ch := 0; ch < 2; ch++ {
			orig := float64(c.Data[t*2+ch])
			donor := float64(c.Data[(t+off)*2+ch]) * level
			var v float64
			switch {
			case t < a:
				g0, g1 := fadeGains(float64(t-(a-fade))/float64(fade), rhoIn)
				v = orig*g0 + donor*g1
			case t >= b:
				g0, g1 := fadeGains(float64(t-b)/float64(fade), rhoOut)
				v = donor*g0 + orig*g1
			default:
				v = donor
			}
			out[o+ch] = float32(v)
		}
	}
	return out
}
