package wasapi

import (
	"encoding/binary"
	"math"
)

const Rate = 48000

type Chunk struct {
	At   int64
	Data []float32
}

type format struct {
	float    bool
	bits     int
	channels int
	rate     int
}

type converter struct {
	f     format
	step  float64
	pos   float64
	prevL float32
	prevR float32
	ready bool
}

func newConverter(f format) *converter {
	return &converter{f: f, step: float64(f.rate) / Rate}
}

func (c *converter) sample(raw []byte, i int) float32 {
	switch {
	case c.f.float && c.f.bits == 32:
		return math.Float32frombits(binary.LittleEndian.Uint32(raw[i*4:]))
	case c.f.bits == 16:
		return float32(int16(binary.LittleEndian.Uint16(raw[i*2:]))) / 32768
	case c.f.bits == 24:
		v := int32(raw[i*3]) | int32(raw[i*3+1])<<8 | int32(int8(raw[i*3+2]))<<16
		return float32(v) / 8388608
	case c.f.bits == 32:
		return float32(int32(binary.LittleEndian.Uint32(raw[i*4:]))) / 2147483648
	}
	return 0
}

func (c *converter) convert(raw []byte, frames int) []float32 {
	stereo := make([]float32, frames*2)
	if raw != nil {
		ch := c.f.channels
		for i := 0; i < frames; i++ {
			l := c.sample(raw, i*ch)
			r := l
			if ch > 1 {
				r = c.sample(raw, i*ch+1)
			}
			stereo[i*2], stereo[i*2+1] = l, r
		}
	}
	if c.f.rate == Rate {
		return stereo
	}
	return c.resample(stereo, frames)
}

func (c *converter) resample(in []float32, frames int) []float32 {
	if !c.ready && frames > 0 {
		c.prevL, c.prevR, c.ready = in[0], in[1], true
	}
	out := make([]float32, 0, int(float64(frames)/c.step+2)*2)
	at := func(i int) (float32, float32) {
		if i < 0 {
			return c.prevL, c.prevR
		}
		return in[i*2], in[i*2+1]
	}
	for c.pos < float64(frames-1) {
		i := int(math.Floor(c.pos))
		t := float32(c.pos - float64(i))
		l0, r0 := at(i)
		l1, r1 := at(i + 1)
		out = append(out, l0+(l1-l0)*t, r0+(r1-r0)*t)
		c.pos += c.step
	}
	c.pos -= float64(frames)
	if frames > 0 {
		c.prevL, c.prevR = in[(frames-1)*2], in[(frames-1)*2+1]
	}
	return out
}
