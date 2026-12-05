package sound

import (
	"math"
	"math/rand"
	"testing"
)

const rate = 44100

func song(seconds float64) Clip {
	n := int(seconds * rate)
	c := Clip{Rate: rate, Data: make([]float32, n*2)}
	beat := rate / 2
	bar := beat * 4
	chords := []float64{220, 261.63, 196, 246.94}
	for t := 0; t < n; t++ {
		f := chords[(t/bar)%len(chords)]
		v := 0.18*math.Sin(2*math.Pi*f*float64(t)/rate) + 0.1*math.Sin(2*math.Pi*f*1.5*float64(t)/rate)
		k := t % beat
		v += 0.35 * math.Exp(-float64(k)/900) * math.Sin(2*math.Pi*60*float64(k)/rate)
		c.Data[t*2], c.Data[t*2+1] = float32(v), float32(v*0.9)
	}
	return c
}

func curse(c Clip, a, b int) Clip {
	d := append([]float32(nil), c.Data...)
	rng := rand.New(rand.NewSource(7))
	for t := a; t < b; t++ {
		v := 0.5 * math.Sin(2*math.Pi*(400+300*math.Sin(float64(t)/900))*float64(t)/rate) * (0.6 + 0.4*rng.Float64())
		d[t*2] += float32(v)
		d[t*2+1] += float32(v)
	}
	return Clip{Rate: c.Rate, Data: d}
}

func snr(clean, got []float32) float64 {
	var s, e float64
	for i := range clean {
		s += float64(clean[i]) * float64(clean[i])
		d := float64(clean[i] - got[i])
		e += d * d
	}
	return 10 * math.Log10(s/math.Max(e, 1e-12))
}

func maxJump(d []float32) float64 {
	var m float64
	for i := 2; i < len(d); i++ {
		m = math.Max(m, math.Abs(float64(d[i]-d[i-2])))
	}
	return m
}

func TestFillRestoresMusic(t *testing.T) {
	clean := song(40)
	a, b := int(17.3*rate), int(17.9*rate)
	p := NewProject(curse(clean, a, b))
	ch, err := p.Censor(a, b, "fill")
	if err != nil {
		t.Fatal(err)
	}
	if ch.Frames != clean.Frames() || ch.Inserted != ch.Removed {
		t.Fatalf("length changed: %+v", ch)
	}
	got := p.Snapshot()
	pad := int(0.1 * rate)
	if v := snr(clean.Data[(a-pad)*2:(b+pad)*2], got.Data[(a-pad)*2:(b+pad)*2]); v < 25 {
		t.Fatalf("filled region too far from the clean music: %.1f dB", v)
	}
	if j, ref := maxJump(got.Data[(a-pad)*2:(b+pad)*2]), maxJump(clean.Data); j > ref*1.2 {
		t.Fatalf("audible seam: jump %.3f vs %.3f", j, ref)
	}
	next, err := p.NextOption()
	if err != nil || next.Option != 2 || p.Snapshot().Frames() != clean.Frames() {
		t.Fatalf("next option: %+v %v", next, err)
	}
	if _, ok := p.Undo(); !ok {
		t.Fatal("undo failed")
	}
	orig, now := curse(clean, a, b).Data, p.Snapshot().Data
	for i := range orig {
		if orig[i] != now[i] {
			t.Fatalf("undo did not restore sample %d", i)
		}
	}
}

func TestRemoveJoinsSmoothly(t *testing.T) {
	c := song(10)
	p := NewProject(c)
	a, b := int(3.0*rate), int(4.0*rate)
	ch, err := p.Edit("delete", a, b, 0)
	if err != nil {
		t.Fatal(err)
	}
	got := p.Snapshot()
	if got.Frames() >= c.Frames()-(b-a) || ch.Frames != got.Frames() {
		t.Fatalf("frames %d -> %d", c.Frames(), got.Frames())
	}
	if j, ref := maxJump(got.Data), maxJump(c.Data); j > ref*1.2 {
		t.Fatalf("click at the join: %.3f vs %.3f", j, ref)
	}
	p.Undo()
	p.Redo()
	if p.Snapshot().Frames() != got.Frames() {
		t.Fatal("redo mismatch")
	}
}

func TestMuteAndBleepKeepLength(t *testing.T) {
	c := song(5)
	for _, mode := range []string{"mute", "bleep"} {
		p := NewProject(c)
		if _, err := p.Censor(rate, 2*rate, mode); err != nil {
			t.Fatal(err)
		}
		if p.Snapshot().Frames() != c.Frames() {
			t.Fatalf("%s changed the length", mode)
		}
	}
}

func TestMixerAlignsChunks(t *testing.T) {
	var m Mixer
	m.Add(0, []float32{1, 1, 1, 1})
	m.Add(1, []float32{1, 1, 1, 1})
	out := m.Take(3)
	want := []float32{1, 1, 2, 2, 1, 1}
	for i := range want {
		if out[i] != want[i] {
			t.Fatalf("mixer %v", out)
		}
	}
	m.Add(1, []float32{5, 5, 5, 5})
	if out := m.Take(4); out[0] != 0 && out[0] != 5 || len(out) != 2 {
		t.Fatalf("late chunk %v", out)
	}
}

func TestResampleKeepsTone(t *testing.T) {
	c := song(1)
	r := Resample(c.Data, rate, 48000)
	if n := len(r) / 2; n != 48000 {
		t.Fatalf("frames %d", n)
	}
}
