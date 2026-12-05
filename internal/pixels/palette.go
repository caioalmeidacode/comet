package pixels

import (
	"sort"
)

type RGB struct{ R, G, B uint8 }

func (c RGB) key() uint32 { return uint32(c.R)<<16 | uint32(c.G)<<8 | uint32(c.B) }

func fromKey(k uint32) RGB { return RGB{uint8(k >> 16), uint8(k >> 8), uint8(k)} }

func dist(a, b RGB) int {
	dr, dg, db := int(a.R)-int(b.R), int(a.G)-int(b.G), int(a.B)-int(b.B)
	return 2*dr*dr + 4*dg*dg + 3*db*db
}

type Histogram struct {
	counts map[uint32]uint32
	total  uint64
}

func NewHistogram() *Histogram { return &Histogram{counts: map[uint32]uint32{}} }

func (h *Histogram) Add(c RGB, n uint32) {
	h.counts[c.key()] += n
	h.total += uint64(n)
}

type entry struct {
	c RGB
	n float64
}

const (
	protectShare = 0.004
	maxEntries   = 120000
	kmeansRounds = 5
)

func BuildPalette(h *Histogram, max int) []RGB {
	if max < 2 {
		max = 2
	}
	if len(h.counts) == 0 {
		return []RGB{{0, 0, 0}, {255, 255, 255}}
	}
	all := make([]entry, 0, len(h.counts))
	for k, n := range h.counts {
		all = append(all, entry{fromKey(k), float64(n)})
	}
	sort.Slice(all, func(i, j int) bool {
		if all[i].n != all[j].n {
			return all[i].n > all[j].n
		}
		return all[i].c.key() < all[j].c.key()
	})
	if len(all) <= max {
		out := make([]RGB, len(all))
		for i, e := range all {
			out[i] = e.c
		}
		return out
	}

	var fixed []RGB
	threshold := float64(h.total) * protectShare
	rest := all[:0:0]
	for _, e := range all {
		if e.n >= threshold && len(fixed) < max/2 {
			fixed = append(fixed, e.c)
		} else {
			rest = append(rest, e)
		}
	}
	rest = coarsen(rest)
	boxes := medianCut(rest, max-len(fixed))
	centers := make([]RGB, len(boxes))
	for i, b := range boxes {
		centers[i] = mean(b)
	}
	centers = refine(rest, fixed, centers)
	return append(fixed, centers...)
}

func coarsen(es []entry) []entry {
	if len(es) <= maxEntries {
		return es
	}
	type acc struct{ r, g, b, n float64 }
	buckets := map[uint32]*acc{}
	for _, e := range es {
		k := uint32(e.c.R>>2)<<12 | uint32(e.c.G>>2)<<6 | uint32(e.c.B>>2)
		a := buckets[k]
		if a == nil {
			a = &acc{}
			buckets[k] = a
		}
		a.r += float64(e.c.R) * e.n
		a.g += float64(e.c.G) * e.n
		a.b += float64(e.c.B) * e.n
		a.n += e.n
	}
	out := make([]entry, 0, len(buckets))
	for _, a := range buckets {
		out = append(out, entry{RGB{uint8(a.r/a.n + 0.5), uint8(a.g/a.n + 0.5), uint8(a.b/a.n + 0.5)}, a.n})
	}
	sort.Slice(out, func(i, j int) bool { return out[i].c.key() < out[j].c.key() })
	return out
}

func channel(c RGB, axis int) float64 {
	switch axis {
	case 0:
		return float64(c.R)
	case 1:
		return float64(c.G)
	}
	return float64(c.B)
}

var axisWeight = [3]float64{2, 4, 3}

type box struct {
	es    []entry
	axis  int
	score float64
}

func measure(es []entry) box {
	b := box{es: es}
	var n float64
	var sum, sq [3]float64
	for _, e := range es {
		for a := 0; a < 3; a++ {
			v := channel(e.c, a)
			sum[a] += v * e.n
			sq[a] += v * v * e.n
		}
		n += e.n
	}
	if n == 0 || len(es) < 2 {
		return b
	}
	for a := 0; a < 3; a++ {
		variance := (sq[a] - sum[a]*sum[a]/n) * axisWeight[a]
		if variance > b.score {
			b.score, b.axis = variance, a
		}
	}
	return b
}

func medianCut(es []entry, k int) [][]entry {
	if k <= 0 || len(es) == 0 {
		return nil
	}
	boxes := []box{measure(es)}
	for len(boxes) < k {
		best := -1
		for i, b := range boxes {
			if len(b.es) > 1 && (best < 0 || b.score > boxes[best].score) {
				best = i
			}
		}
		if best < 0 || boxes[best].score == 0 {
			break
		}
		b := boxes[best]
		sort.Slice(b.es, func(i, j int) bool { return channel(b.es[i].c, b.axis) < channel(b.es[j].c, b.axis) })
		var total, run float64
		for _, e := range b.es {
			total += e.n
		}
		cut := 1
		for i, e := range b.es {
			run += e.n
			if run >= total/2 {
				cut = i + 1
				break
			}
		}
		if cut >= len(b.es) {
			cut = len(b.es) - 1
		}
		boxes[best] = measure(b.es[:cut])
		boxes = append(boxes, measure(b.es[cut:]))
	}
	out := make([][]entry, len(boxes))
	for i, b := range boxes {
		out[i] = b.es
	}
	return out
}

func mean(es []entry) RGB {
	var r, g, b, n float64
	for _, e := range es {
		r += float64(e.c.R) * e.n
		g += float64(e.c.G) * e.n
		b += float64(e.c.B) * e.n
		n += e.n
	}
	if n == 0 {
		return RGB{}
	}
	return RGB{uint8(r/n + 0.5), uint8(g/n + 0.5), uint8(b/n + 0.5)}
}

func refine(es []entry, fixed, centers []RGB) []RGB {
	if len(centers) == 0 {
		return centers
	}
	all := append(append([]RGB{}, fixed...), centers...)
	nf := len(fixed)
	for round := 0; round < kmeansRounds; round++ {
		type acc struct{ r, g, b, n float64 }
		sums := make([]acc, len(centers))
		for _, e := range es {
			best, bd := 0, int(^uint(0)>>1)
			for i, c := range all {
				if d := dist(e.c, c); d < bd {
					best, bd = i, d
				}
			}
			if best < nf {
				continue
			}
			s := &sums[best-nf]
			s.r += float64(e.c.R) * e.n
			s.g += float64(e.c.G) * e.n
			s.b += float64(e.c.B) * e.n
			s.n += e.n
		}
		moved := false
		for i, s := range sums {
			if s.n == 0 {
				continue
			}
			c := RGB{uint8(s.r/s.n + 0.5), uint8(s.g/s.n + 0.5), uint8(s.b/s.n + 0.5)}
			if c != centers[i] {
				centers[i], all[nf+i] = c, c
				moved = true
			}
		}
		if !moved {
			break
		}
	}
	return centers
}

type Mapper struct {
	pal   []RGB
	cache map[uint32]uint8
}

func NewMapper(pal []RGB) *Mapper {
	m := &Mapper{pal: pal, cache: make(map[uint32]uint8, 1<<14)}
	for i, c := range pal {
		m.cache[c.key()] = uint8(i)
	}
	return m
}

func (m *Mapper) Nearest(c RGB) uint8 {
	k := c.key()
	if i, ok := m.cache[k]; ok {
		return i
	}
	best, bd := 0, int(^uint(0)>>1)
	for i, p := range m.pal {
		if d := dist(c, p); d < bd {
			best, bd = i, d
		}
	}
	if len(m.cache) > 1<<20 {
		m.cache = make(map[uint32]uint8, 1<<14)
		for i, c := range m.pal {
			m.cache[c.key()] = uint8(i)
		}
	}
	m.cache[k] = uint8(best)
	return uint8(best)
}
