package video

import (
	"errors"
	"image"
	"io"
	"math"
	"os"
	"sort"
	"time"

	"lookingglass/internal/media"
	"lookingglass/internal/pixels"
	"lookingglass/internal/sound"
)

type Rect struct {
	X int `json:"x"`
	Y int `json:"y"`
	W int `json:"w"`
	H int `json:"h"`
}

type Span struct {
	From int64 `json:"from"`
	To   int64 `json:"to"`
}

type Edit struct {
	Keep    []Span  `json:"keep"`
	Crop    *Rect   `json:"crop"`
	MaxPx   int     `json:"maxPx"`
	Mute    bool    `json:"mute"`
	Volume  float64 `json:"volume"`
	Quality float64 `json:"quality"`
	FPS     int     `json:"fps"`
}

type Result struct {
	Width    int   `json:"width"`
	Height   int   `json:"height"`
	Duration int   `json:"duration"`
	Bytes    int64 `json:"bytes"`
}

var (
	ErrCanceled = errors.New("cancelado")
	ErrEmpty    = errors.New("o corte não deixou nenhum trecho do vídeo")
	ErrNoVideo  = errors.New("esse arquivo não tem uma faixa de vídeo que o Windows consiga ler")
)

type timeline struct {
	spans []Span
}

func newTimeline(keep []Span, total int64) timeline {
	var s []Span
	for _, k := range keep {
		k.From = max(k.From, 0)
		if total > 0 {
			k.To = min(k.To, total)
		}
		if k.To > k.From {
			s = append(s, k)
		}
	}
	if len(keep) == 0 {
		s = []Span{{0, math.MaxInt64 / 4}}
		if total > 0 {
			s[0].To = total
		}
	}
	sort.Slice(s, func(i, j int) bool { return s[i].From < s[j].From })
	var merged []Span
	for _, k := range s {
		if n := len(merged); n > 0 && k.From <= merged[n-1].To {
			merged[n-1].To = max(merged[n-1].To, k.To)
			continue
		}
		merged = append(merged, k)
	}
	return timeline{merged}
}

func (t timeline) length() int64 {
	var n int64
	for _, s := range t.spans {
		n += s.To - s.From
	}
	return n
}

func (t timeline) at(ms int64) (int64, bool) {
	var base int64
	for _, s := range t.spans {
		if ms < s.From {
			return 0, false
		}
		if ms < s.To {
			return base + ms - s.From, true
		}
		base += s.To - s.From
	}
	return 0, false
}

func even(v int) int { return max(2, v&^1) }

func geometry(info media.Info, e Edit) (image.Rectangle, int, int) {
	crop := image.Rect(0, 0, info.Width, info.Height)
	if c := e.Crop; c != nil && c.W > 0 && c.H > 0 {
		crop = image.Rect(c.X, c.Y, c.X+c.W, c.Y+c.H).Intersect(crop)
		if crop.Dx() < 16 || crop.Dy() < 16 {
			crop = image.Rect(0, 0, info.Width, info.Height)
		}
	}
	w, h := pixels.FitBox(crop.Dx(), crop.Dy(), e.MaxPx)
	return crop, even(w), even(h)
}

type framer struct {
	crop image.Rectangle
	w, h int
	src  *image.RGBA
	rz   *pixels.Resizer
}

func (f *framer) frame(p media.Packet) *image.RGBA {
	cw, ch := f.crop.Dx(), f.crop.Dy()
	if f.src == nil || f.src.Rect.Dx() != cw || f.src.Rect.Dy() != ch {
		f.src = image.NewRGBA(image.Rect(0, 0, cw, ch))
		f.rz = pixels.NewResizer(cw, ch, f.w, f.h)
	}
	for y := 0; y < ch; y++ {
		sy := min(y+f.crop.Min.Y, p.Height-1)
		x0 := min(f.crop.Min.X, p.Width)
		x1 := min(f.crop.Max.X, p.Width)
		copy(f.src.Pix[y*f.src.Stride:], p.Pix[(sy*p.Width+x0)*4:(sy*p.Width+x1)*4])
	}
	return f.rz.Apply(f.src)
}

func Frames(src string, e Edit, sink func(bgra []byte, w, h int, ms int) error, progress func(float64), stop func() bool) (int, int, int64, error) {
	var w, h int
	var end int64
	err := media.Run(func() error {
		r, err := media.Open(src, true, false)
		if err != nil {
			return err
		}
		defer r.Close()
		info := r.Info()
		if !info.Video {
			return ErrNoVideo
		}
		tl := newTimeline(e.Keep, info.Ms)
		total := tl.length()
		crop, fw, fh := geometry(info, e)
		w, h = fw, fh
		fr := &framer{crop: crop, w: fw, h: fh}
		step := int64(0)
		if e.FPS > 0 {
			step = int64(1000 / e.FPS)
		}
		last := int64(-1 << 40)
		count := 0
		for {
			if stop != nil && stop() {
				return ErrCanceled
			}
			p, err := r.Read()
			if err == io.EOF {
				break
			}
			if err != nil {
				return err
			}
			ms, ok := tl.at(p.At.Milliseconds())
			if !ok || ms-last < step {
				continue
			}
			last = ms
			img := fr.frame(p)
			if err := sink(img.Pix, fw, fh, int(ms)); err != nil {
				return err
			}
			end = ms
			count++
			if progress != nil && total > 0 {
				progress(math.Min(1, float64(ms)/float64(total)))
			}
		}
		if count == 0 {
			return ErrEmpty
		}
		end += max(step, 33)
		return nil
	})
	return w, h, end, err
}

func loadAudio(src string, tl timeline, e Edit, progress func(float64)) ([]int16, int, error) {
	r, err := media.Open(src, false, true)
	if err != nil {
		return nil, 0, nil
	}
	defer r.Close()
	info := r.Info()
	if !info.Audio {
		return nil, 0, nil
	}
	rate := info.Rate
	var data []float32
	for {
		p, err := r.Read()
		if err == io.EOF {
			break
		}
		if err != nil {
			return nil, 0, err
		}
		chunk := sound.Stereo(p.PCM, info.Channels)
		at := int(p.At.Seconds()*float64(rate)) * 2
		if at < len(data)-2*rate/50 || at < 0 {
			at = len(data)
		}
		if at > len(data) {
			data = append(data, make([]float32, at-len(data))...)
		}
		data = append(data[:at], chunk...)
		if progress != nil && info.Ms > 0 {
			progress(math.Min(1, p.At.Seconds()*1000/float64(info.Ms)))
		}
	}
	fade := rate / 100
	var out []float32
	for i, s := range tl.spans {
		a := int(s.From * int64(rate) / 1000)
		b := int(min(s.To, int64(len(data)/2)*1000/int64(rate)) * int64(rate) / 1000)
		if b <= a {
			continue
		}
		part := append([]float32(nil), data[a*2:b*2]...)
		n := len(part) / 2
		for k := 0; k < min(fade, n); k++ {
			g := float32(k) / float32(fade)
			if i > 0 {
				part[k*2] *= g
				part[k*2+1] *= g
			}
			if i < len(tl.spans)-1 {
				part[(n-1-k)*2] *= g
				part[(n-1-k)*2+1] *= g
			}
		}
		out = append(out, part...)
	}
	vol := e.Volume
	if vol <= 0 {
		vol = 1
	}
	if vol != 1 {
		for i := range out {
			out[i] *= float32(vol)
		}
	}
	if rate != 44100 && rate != 48000 {
		out, rate = sound.Resample(out, rate, 48000), 48000
	}
	return sound.PCM16(out), rate, nil
}

func Export(src, dst string, e Edit, progress func(float64), stop func() bool) (Result, error) {
	report := func(v float64) {
		if progress != nil {
			progress(math.Min(v, 1))
		}
	}
	var res Result
	err := media.Run(func() error {
		r, err := media.Open(src, true, false)
		if err != nil {
			return err
		}
		defer r.Close()
		info := r.Info()
		if !info.Video {
			return ErrNoVideo
		}
		tl := newTimeline(e.Keep, info.Ms)
		total := tl.length()
		if total <= 0 {
			return ErrEmpty
		}
		var pcm []int16
		rate := 0
		if !e.Mute {
			if pcm, rate, err = loadAudio(src, tl, e, func(v float64) { report(v * 0.15) }); err != nil {
				return err
			}
		}
		crop, w, h := geometry(info, e)
		fps := int(math.Round(info.FPS))
		if fps <= 0 || fps > 120 {
			fps = 30
		}
		q := e.Quality
		if q <= 0 {
			q = 0.12
		}
		o := media.Options{Video: &media.VideoSpec{Width: w, Height: h, FPS: fps, Bitrate: media.Bitrate(w, h, fps, q)}}
		if len(pcm) > 0 {
			o.Audio = &media.AudioSpec{Rate: rate, Channels: 2}
		}
		wr, err := media.Create(dst, o)
		if err != nil {
			return err
		}
		fr := &framer{crop: crop, w: w, h: h}
		nv := make([]byte, w*h*3/2)
		frameDur := time.Second / time.Duration(fps)
		audioAt := 0
		const chunk = 4096
		pushAudio := func(until time.Duration) error {
			limit := len(pcm)
			if until >= 0 {
				limit = min(len(pcm), int(until.Seconds()*float64(rate))*2)
			}
			for audioAt < limit {
				end := min(limit, audioAt+chunk*2)
				at := time.Duration(int64(audioAt/2) * int64(time.Second) / int64(rate))
				if err := wr.Audio(pcm[audioAt:end], at); err != nil {
					return err
				}
				audioAt = end
			}
			return nil
		}
		last := time.Duration(-1)
		wrote := 0
		for {
			if stop != nil && stop() {
				wr.Abort()
				return ErrCanceled
			}
			p, err := r.Read()
			if err == io.EOF {
				break
			}
			if err != nil {
				wr.Abort()
				return err
			}
			ms, ok := tl.at(p.At.Milliseconds())
			if !ok {
				continue
			}
			at := time.Duration(ms) * time.Millisecond
			if at <= last {
				continue
			}
			last = at
			img := fr.frame(p)
			NV12(img.Pix, w, h, img.Stride, nv)
			if err := wr.Video(nv, at, frameDur); err != nil {
				wr.Abort()
				return err
			}
			wrote++
			if err := pushAudio(at + 500*time.Millisecond); err != nil {
				wr.Abort()
				return err
			}
			report(0.15 + 0.85*float64(ms)/float64(total))
		}
		if wrote == 0 {
			wr.Abort()
			return ErrEmpty
		}
		if err := pushAudio(-1); err != nil {
			wr.Abort()
			return err
		}
		if err := wr.Close(); err != nil {
			return err
		}
		res = Result{Width: w, Height: h, Duration: int(last.Milliseconds()) + int(frameDur.Milliseconds())}
		return nil
	})
	if err != nil {
		return Result{}, err
	}
	if st, err := os.Stat(dst); err == nil {
		res.Bytes = st.Size()
	}
	report(1)
	return res, nil
}
