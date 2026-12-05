package sound

import (
	"bufio"
	"encoding/binary"
	"io"
	"math"
)

type Clip struct {
	Rate int
	Data []float32
}

func (c Clip) Frames() int { return len(c.Data) / 2 }

func Stereo(pcm []int16, channels int) []float32 {
	if channels < 1 {
		return nil
	}
	n := len(pcm) / channels
	out := make([]float32, n*2)
	for i := 0; i < n; i++ {
		l := float32(pcm[i*channels]) / 32768
		r := l
		if channels > 1 {
			r = float32(pcm[i*channels+1]) / 32768
		}
		out[i*2], out[i*2+1] = l, r
	}
	return out
}

func PCM16(data []float32) []int16 {
	out := make([]int16, len(data))
	for i, v := range data {
		s := math.Round(float64(v) * 32767)
		out[i] = int16(min(max(s, -32768), 32767))
	}
	return out
}

func WriteWAV(w io.Writer, c *Clip) error {
	bw := bufio.NewWriterSize(w, 1<<20)
	n := uint32(len(c.Data) * 2)
	hdr := make([]byte, 44)
	copy(hdr[0:], "RIFF")
	binary.LittleEndian.PutUint32(hdr[4:], 36+n)
	copy(hdr[8:], "WAVEfmt ")
	binary.LittleEndian.PutUint32(hdr[16:], 16)
	binary.LittleEndian.PutUint16(hdr[20:], 1)
	binary.LittleEndian.PutUint16(hdr[22:], 2)
	binary.LittleEndian.PutUint32(hdr[24:], uint32(c.Rate))
	binary.LittleEndian.PutUint32(hdr[28:], uint32(c.Rate*4))
	binary.LittleEndian.PutUint16(hdr[32:], 4)
	binary.LittleEndian.PutUint16(hdr[34:], 16)
	copy(hdr[36:], "data")
	binary.LittleEndian.PutUint32(hdr[40:], n)
	bw.Write(hdr)
	buf := make([]byte, 2)
	for _, s := range PCM16(c.Data) {
		binary.LittleEndian.PutUint16(buf, uint16(s))
		if _, err := bw.Write(buf); err != nil {
			return err
		}
	}
	return bw.Flush()
}

func sinc(x float64) float64 {
	if x == 0 {
		return 1
	}
	return math.Sin(math.Pi*x) / (math.Pi * x)
}

func Resample(data []float32, from, to int) []float32 {
	if from == to || from <= 0 || to <= 0 {
		return data
	}
	n := len(data) / 2
	m := int(int64(n) * int64(to) / int64(from))
	out := make([]float32, m*2)
	ratio := float64(from) / float64(to)
	cut := math.Min(1, 1/ratio) * 0.94
	const taps = 16
	for i := 0; i < m; i++ {
		pos := float64(i) * ratio
		c := int(math.Floor(pos))
		var l, r, wsum float64
		for k := c - taps + 1; k <= c+taps; k++ {
			if k < 0 || k >= n {
				continue
			}
			x := pos - float64(k)
			win := 0.5 + 0.5*math.Cos(math.Pi*x/float64(taps))
			w := cut * sinc(cut*x) * win
			l += float64(data[k*2]) * w
			r += float64(data[k*2+1]) * w
			wsum += w
		}
		if wsum != 0 {
			l, r = l/wsum, r/wsum
		}
		out[i*2], out[i*2+1] = float32(l), float32(r)
	}
	return out
}

type Mixer struct {
	base int64
	buf  []float32
}

func (m *Mixer) Add(at int64, data []float32) {
	if at < m.base {
		skip := (m.base - at) * 2
		if skip >= int64(len(data)) {
			return
		}
		data, at = data[skip:], m.base
	}
	off := int((at - m.base) * 2)
	if need := off + len(data); need > len(m.buf) {
		m.buf = append(m.buf, make([]float32, need-len(m.buf))...)
	}
	for i, v := range data {
		m.buf[off+i] += v
	}
}

func (m *Mixer) Take(upTo int64) []float32 {
	n := int((upTo - m.base) * 2)
	if n <= 0 {
		return nil
	}
	out := make([]float32, n)
	copy(out, m.buf)
	if n >= len(m.buf) {
		m.buf = m.buf[:0]
	} else {
		m.buf = append(m.buf[:0], m.buf[n:]...)
	}
	m.base = upTo
	return out
}
