package sound

import (
	"errors"
	"fmt"
	"math"
	"sync"
)

type Change struct {
	Version  int    `json:"version"`
	Frames   int    `json:"frames"`
	At       int    `json:"at"`
	Removed  int    `json:"removed"`
	Inserted int    `json:"inserted"`
	Note     string `json:"note,omitempty"`
	Option   int    `json:"option,omitempty"`
	Options  int    `json:"options,omitempty"`
	Donor    int    `json:"donor"`
	Undo     bool   `json:"undo"`
	Redo     bool   `json:"redo"`
}

type splice struct {
	at  int
	old []float32
	new []float32
}

type fillState struct {
	a, b    int
	opts    []option
	idx     int
	version int
}

type Project struct {
	mu      sync.Mutex
	clip    Clip
	version int
	undo    []splice
	redo    []splice
	marks   []Span
	feat    *features
	fill    *fillState
}

const undoBudget = 160_000_000

var (
	ErrRange    = errors.New("selecione um trecho do áudio primeiro")
	ErrNoFill   = errors.New("não achei um trecho parecido na música para preencher; tente Remover, Silenciar ou Bipe")
	ErrNoOption = errors.New("faça um novo preenchimento primeiro")
)

func NewProject(c Clip) *Project { return &Project{clip: c, version: 1} }

func (p *Project) Snapshot() Clip {
	p.mu.Lock()
	defer p.mu.Unlock()
	return p.clip
}

func (p *Project) Version() int {
	p.mu.Lock()
	defer p.mu.Unlock()
	return p.version
}

func (p *Project) Read(from, to int) []float32 {
	p.mu.Lock()
	defer p.mu.Unlock()
	n := p.clip.Frames()
	from, to = min(max(from, 0), n), min(max(to, 0), n)
	if to < from {
		to = from
	}
	return append([]float32(nil), p.clip.Data[from*2:to*2]...)
}

func (p *Project) change(at, removed, inserted int) Change {
	return Change{Version: p.version, Frames: p.clip.Frames(), At: at, Removed: removed, Inserted: inserted, Donor: -1, Undo: len(p.undo) > 0, Redo: len(p.redo) > 0}
}

func (p *Project) replace(at, removed int, repl []float32) []float32 {
	d := p.clip.Data
	old := append([]float32(nil), d[at*2:(at+removed)*2]...)
	out := make([]float32, 0, len(d)-removed*2+len(repl))
	out = append(out, d[:at*2]...)
	out = append(out, repl...)
	out = append(out, d[(at+removed)*2:]...)
	p.clip.Data = out
	p.version++
	inserted := len(repl) / 2
	if p.feat != nil {
		if inserted == removed {
			p.feat.refresh(&p.clip, at, at+inserted)
		} else {
			p.feat = nil
		}
	}
	delta := inserted - removed
	for i, m := range p.marks {
		switch {
		case m.B <= at:
		case m.A >= at+removed:
			p.marks[i] = Span{m.A + delta, m.B + delta}
		case m.B > at+removed:
			p.marks[i] = Span{min(m.A, at), m.B + delta}
		default:
			p.marks[i] = Span{min(m.A, at), at + inserted}
		}
	}
	return old
}

func (p *Project) apply(at, removed int, repl []float32) Change {
	old := p.replace(at, removed, repl)
	p.undo = append(p.undo, splice{at, old, repl})
	p.redo = nil
	p.fill = nil
	total := 0
	for _, s := range p.undo {
		total += len(s.old) + len(s.new)
	}
	for total > undoBudget && len(p.undo) > 1 {
		total -= len(p.undo[0].old) + len(p.undo[0].new)
		p.undo = p.undo[1:]
	}
	return p.change(at, removed, len(repl)/2)
}

func (p *Project) Undo() (Change, bool) {
	p.mu.Lock()
	defer p.mu.Unlock()
	if len(p.undo) == 0 {
		return p.change(0, 0, 0), false
	}
	s := p.undo[len(p.undo)-1]
	p.undo = p.undo[:len(p.undo)-1]
	p.replace(s.at, len(s.new)/2, s.old)
	p.redo = append(p.redo, s)
	p.fill = nil
	return p.change(s.at, len(s.new)/2, len(s.old)/2), true
}

func (p *Project) Redo() (Change, bool) {
	p.mu.Lock()
	defer p.mu.Unlock()
	if len(p.redo) == 0 {
		return p.change(0, 0, 0), false
	}
	s := p.redo[len(p.redo)-1]
	p.redo = p.redo[:len(p.redo)-1]
	p.replace(s.at, len(s.old)/2, s.new)
	p.undo = append(p.undo, s)
	p.fill = nil
	return p.change(s.at, len(s.old)/2, len(s.new)/2), true
}

func (p *Project) check(a, b int) error {
	if a < 0 || b > p.clip.Frames() || b-a < 1 {
		return ErrRange
	}
	return nil
}

func clock(frames, rate int) string {
	s := frames / max(rate, 1)
	return fmt.Sprintf("%d:%02d", s/60, s%60)
}

func (p *Project) Censor(a, b int, mode string) (Change, error) {
	p.mu.Lock()
	defer p.mu.Unlock()
	if err := p.check(a, b); err != nil {
		return Change{}, err
	}
	switch mode {
	case "fill":
		return p.fill0(a, b)
	case "remove":
		return p.remove(a, b), nil
	case "mute":
		return p.mute(a, b, false), nil
	case "bleep":
		return p.mute(a, b, true), nil
	}
	return Change{}, errors.New("modo de censura desconhecido")
}

func (p *Project) fill0(a, b int) (Change, error) {
	if b-a > 30*p.clip.Rate {
		return Change{}, errors.New("selecione no máximo 30 segundos para preencher")
	}
	if p.feat == nil {
		p.feat = analyze(&p.clip)
	}
	opts := searchOptions(&p.clip, p.feat, a, b, p.marks)
	if len(opts) == 0 {
		return Change{}, ErrNoFill
	}
	ch := p.applyFill(a, b, opts, 0)
	p.marks = append(p.marks, Span{a, b})
	return ch, nil
}

func (p *Project) applyFill(a, b int, opts []option, idx int) Change {
	o := &opts[idx]
	o.offset = align(&p.clip, a, b, o.offset, p.feat.hop)
	repl := patch(&p.clip, a, b, o.offset)
	fade := (len(repl)/2 - (b - a)) / 2
	ch := p.apply(a-fade, b-a+2*fade, repl)
	p.fill = &fillState{a: a, b: b, opts: opts, idx: idx, version: p.version}
	ch.Option, ch.Options, ch.Donor = idx+1, len(opts), a+o.offset
	ch.Note = fmt.Sprintf("Preenchido com a música de %s (opção %d de %d)", clock(a+o.offset, p.clip.Rate), idx+1, len(opts))
	return ch
}

func (p *Project) NextOption() (Change, error) {
	p.mu.Lock()
	defer p.mu.Unlock()
	f := p.fill
	if f == nil || f.version != p.version || len(p.undo) == 0 {
		return Change{}, ErrNoOption
	}
	s := p.undo[len(p.undo)-1]
	p.undo = p.undo[:len(p.undo)-1]
	p.replace(s.at, len(s.new)/2, s.old)
	if p.feat == nil {
		p.feat = analyze(&p.clip)
	}
	ch := p.applyFill(f.a, f.b, f.opts, (f.idx+1)%len(f.opts))
	return ch, nil
}

func (p *Project) remove(a, b int) Change {
	c := &p.clip
	n := c.Frames()
	fade := min(int(0.02*float64(c.Rate)), a, n-b)
	if fade < 8 {
		return p.apply(a, b-a, nil)
	}
	win := int(0.015 * float64(c.Rate))
	best, bestScore := b, math.Inf(-1)
	for d := 0; d <= win && b+d+fade <= n; d++ {
		if s := correlate(c, a-fade, b+d, fade); s > bestScore {
			best, bestScore = b+d, s
		}
	}
	rho := correlate(c, a-fade, best, fade)
	repl := make([]float32, fade*2)
	for i := 0; i < fade; i++ {
		g0, g1 := fadeGains(float64(i)/float64(fade), rho)
		for ch := 0; ch < 2; ch++ {
			repl[i*2+ch] = float32(float64(c.Data[(a-fade+i)*2+ch])*g0 + float64(c.Data[(best+i)*2+ch])*g1)
		}
	}
	ch := p.apply(a-fade, best+fade-(a-fade), repl)
	ch.Note = fmt.Sprintf("Trecho removido (%.2f s)", float64(best-a+fade)/float64(c.Rate))
	return ch
}

func (p *Project) mute(a, b int, bleep bool) Change {
	c := &p.clip
	n := c.Frames()
	fade := min(int(0.015*float64(c.Rate)), a, n-b)
	ramp := max(1, int(0.004*float64(c.Rate)))
	repl := make([]float32, (b-a+2*fade)*2)
	for t := a - fade; t < b+fade; t++ {
		o := (t - (a - fade)) * 2
		for ch := 0; ch < 2; ch++ {
			var v float64
			switch {
			case t < a:
				v = float64(c.Data[t*2+ch]) * (0.5 + 0.5*math.Cos(math.Pi*float64(t-(a-fade))/float64(fade)))
			case t >= b:
				v = float64(c.Data[t*2+ch]) * (0.5 - 0.5*math.Cos(math.Pi*float64(t-b)/float64(fade)))
			case bleep:
				env := math.Min(1, math.Min(float64(t-a), float64(b-1-t))/float64(ramp))
				v = 0.28 * env * math.Sin(2*math.Pi*1000*float64(t-a)/float64(c.Rate))
			}
			repl[o+ch] = float32(v)
		}
	}
	ch := p.apply(a-fade, b-a+2*fade, repl)
	ch.Note = "Trecho silenciado"
	if bleep {
		ch.Note = "Bipe aplicado"
	}
	p.marks = append(p.marks, Span{a, b})
	return ch
}

func (p *Project) region(a, b int, fn func(t int, v float64) float64) Change {
	repl := make([]float32, (b-a)*2)
	for t := a; t < b; t++ {
		for ch := 0; ch < 2; ch++ {
			repl[(t-a)*2+ch] = float32(fn(t, float64(p.clip.Data[t*2+ch])))
		}
	}
	return p.apply(a, b-a, repl)
}

func (p *Project) Edit(op string, a, b int, value float64) (Change, error) {
	p.mu.Lock()
	defer p.mu.Unlock()
	if err := p.check(a, b); err != nil {
		return Change{}, err
	}
	n := float64(b - a)
	switch op {
	case "delete":
		return p.remove(a, b), nil
	case "keep":
		ramp := min(int(0.005*float64(p.clip.Rate)), (b-a)/2)
		repl := make([]float32, (b-a)*2)
		for t := a; t < b; t++ {
			g := 1.0
			if ramp > 0 {
				g = math.Min(1, math.Min(float64(t-a), float64(b-1-t))/float64(ramp))
			}
			for ch := 0; ch < 2; ch++ {
				repl[(t-a)*2+ch] = float32(float64(p.clip.Data[t*2+ch]) * g)
			}
		}
		ch := p.apply(0, p.clip.Frames(), repl)
		ch.Note = "Ficou só o trecho selecionado"
		return ch, nil
	case "fadein":
		return p.region(a, b, func(t int, v float64) float64 { return v * math.Pow(float64(t-a)/n, 2) }), nil
	case "fadeout":
		return p.region(a, b, func(t int, v float64) float64 { return v * math.Pow(float64(b-t)/n, 2) }), nil
	case "gain":
		g := math.Pow(10, math.Min(math.Max(value, -40), 24)/20)
		return p.region(a, b, func(_ int, v float64) float64 { return v * g }), nil
	case "normalize":
		var peak float64
		for i := a * 2; i < b*2; i++ {
			peak = math.Max(peak, math.Abs(float64(p.clip.Data[i])))
		}
		if peak < 1e-6 {
			return Change{}, errors.New("o trecho está em silêncio")
		}
		g := math.Pow(10, -1.0/20) / peak
		ch := p.region(a, b, func(_ int, v float64) float64 { return v * g })
		ch.Note = fmt.Sprintf("Volume ajustado em %+.1f dB", 20*math.Log10(g))
		return ch, nil
	}
	return Change{}, errors.New("operação desconhecida")
}
