//go:build windows

package studio

import (
	"errors"
	"os"
	"sync"
	"time"

	"lookingglass/internal/media"
	"lookingglass/internal/sound"
	"lookingglass/internal/video"
	"lookingglass/internal/wasapi"
)

type vframe struct {
	nv12 []byte
	ts   int
}

type videoSink struct {
	path    string
	w, h    int
	fps     int
	frames  chan vframe
	pool    sync.Pool
	chunks  chan wasapi.Chunk
	caps    []*wasapi.Capture
	start   int64
	pmu     sync.Mutex
	pauses  [][2]int64
	pauseAt int64
	done    chan error
	end     int
	ended   bool
	audio   bool
	warning string
}

func videoSize(w, h int32) (int32, int32) {
	const maxW, maxH = 4096, 2304
	if w > maxW || h > maxH {
		s := min(float64(maxW)/float64(w), float64(maxH)/float64(h))
		w, h = int32(float64(w)*s), int32(float64(h)*s)
	}
	return max(16, w&^1), max(16, h&^1)
}

func newVideoSink(path string, w, h int32, fps int, quality float64, system, mic bool) (*videoSink, error) {
	s := &videoSink{path: path, w: int(w), h: int(h), fps: fps, frames: make(chan vframe, 8), chunks: make(chan wasapi.Chunk, 256), done: make(chan error, 1)}
	size := s.w * s.h * 3 / 2
	s.pool.New = func() any { return make([]byte, size) }
	var warns []string
	for _, src := range []struct {
		on       bool
		loopback bool
		label    string
	}{{system, true, "som do sistema"}, {mic, false, "microfone"}} {
		if !src.on {
			continue
		}
		c, err := wasapi.Start(src.loopback, s.chunks)
		if err != nil {
			warns = append(warns, src.label+": "+err.Error())
			continue
		}
		s.caps = append(s.caps, c)
	}
	if len(warns) > 0 {
		s.warning = "Gravando sem " + warns[0]
	}
	s.audio = len(s.caps) > 0
	ready := make(chan error, 1)
	go func() {
		s.done <- media.Run(func() error { return s.run(quality, ready) })
	}()
	if err := <-ready; err != nil {
		s.stopAudio()
		return nil, err
	}
	return s, nil
}

func (s *videoSink) stopAudio() {
	for _, c := range s.caps {
		c.Stop()
	}
	s.caps = nil
}

func (s *videoSink) timeline(at int64) (int64, bool) {
	s.pmu.Lock()
	defer s.pmu.Unlock()
	if s.start == 0 || (s.pauseAt != 0 && at >= s.pauseAt) {
		return 0, false
	}
	t := at - s.start
	for _, p := range s.pauses {
		switch {
		case at >= p[1]:
			t -= p[1] - p[0]
		case at >= p[0]:
			return 0, false
		}
	}
	if t < 0 {
		return 0, false
	}
	return t * wasapi.Rate / 10_000_000, true
}

func (s *videoSink) setPaused(v bool) {
	s.pmu.Lock()
	defer s.pmu.Unlock()
	now := wasapi.Now()
	if v && s.pauseAt == 0 {
		s.pauseAt = now
	} else if !v && s.pauseAt != 0 {
		s.pauses = append(s.pauses, [2]int64{s.pauseAt, now})
		s.pauseAt = 0
	}
}

func (s *videoSink) run(quality float64, ready chan<- error) error {
	o := media.Options{Video: &media.VideoSpec{Width: s.w, Height: s.h, FPS: s.fps, Bitrate: media.Bitrate(s.w, s.h, s.fps, quality)}, Live: true}
	if s.audio {
		o.Audio = &media.AudioSpec{Rate: wasapi.Rate, Channels: 2}
	}
	w, err := media.Create(s.path, o)
	if err != nil {
		ready <- err
		return err
	}
	ready <- nil
	var mix sound.Mixer
	var written int64
	var failed error
	flush := func(upTo int64) {
		if upTo <= written {
			return
		}
		data := mix.Take(upTo)
		at := time.Duration(written * int64(time.Second) / wasapi.Rate)
		written = upTo
		if failed == nil {
			failed = w.Audio(sound.PCM16(data), at)
		}
	}
	step := time.Second / time.Duration(max(s.fps, 1))
	tick := time.NewTicker(100 * time.Millisecond)
	defer tick.Stop()
	for {
		select {
		case f, ok := <-s.frames:
			if !ok {
				if s.audio {
					for drained := false; !drained; {
						select {
						case c := <-s.chunks:
							if i, ok := s.timeline(c.At); ok {
								mix.Add(i, c.Data)
							}
						default:
							drained = true
						}
					}
					flush(int64(s.end) * wasapi.Rate / 1000)
				}
				if failed != nil {
					w.Abort()
					return failed
				}
				return w.Close()
			}
			if failed == nil {
				failed = w.Video(f.nv12, time.Duration(f.ts)*time.Millisecond, step)
			}
			s.pool.Put(f.nv12)
		case c := <-s.chunks:
			if i, ok := s.timeline(c.At); ok {
				mix.Add(i, c.Data)
			}
		case <-tick.C:
			if s.audio {
				if now, ok := s.timeline(wasapi.Now()); ok {
					flush(now - wasapi.Rate*2/5)
				}
			}
		}
	}
}

func (s *videoSink) Begin() {
	s.pmu.Lock()
	s.start = wasapi.Now()
	s.pmu.Unlock()
}

func (s *videoSink) Add(bgra []byte, ts int) error {
	buf := s.pool.Get().([]byte)
	video.NV12(bgra, s.w, s.h, s.w*4, buf)
	s.frames <- vframe{buf, ts}
	return nil
}

func (s *videoSink) Finish(end int) error {
	if s.ended {
		return nil
	}
	s.ended = true
	s.end = end
	s.stopAudio()
	close(s.frames)
	select {
	case err := <-s.done:
		return err
	case <-time.After(45 * time.Second):
		return errors.New("o vídeo não terminou de ser gravado")
	}
}

func (s *videoSink) Remove() {
	s.Finish(s.end)
	os.Remove(s.path)
}
