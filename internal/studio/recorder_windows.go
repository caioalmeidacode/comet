//go:build windows

package studio

import (
	"errors"
	"runtime"
	"sync"
	"sync/atomic"
	"time"
	"unsafe"

	"lookingglass/internal/gifs"
)

type shot struct {
	buf []byte
	ts  int
}

type frameSink interface {
	Begin()
	Add(bgra []byte, ts int) error
	Finish(end int) error
	Remove()
}

type recorder struct {
	region rect
	outW   int32
	outH   int32
	sink   frameSink
	fps    int
	maxMs  int
	cursor bool
	queue  chan shot
	pool   sync.Pool
	quit   atomic.Bool
	paused atomic.Bool
	ms     atomic.Int64
	count  atomic.Int64
	ended  atomic.Bool
	done   chan struct{}
	err    error
	endMs  int
}

var hotspots = struct {
	sync.Mutex
	m map[uintptr]point
}{m: map[uintptr]point{}}

func cursorHotspot(h uintptr) point {
	hotspots.Lock()
	defer hotspots.Unlock()
	if p, ok := hotspots.m[h]; ok {
		return p
	}
	var ii iconInfo
	var p point
	if r, _, _ := procGetIconInfo.Call(h, ptrOf(&ii)); r != 0 {
		p = point{int32(ii.xHotspot), int32(ii.yHotspot)}
		if ii.hbmMask != 0 {
			procDeleteObject.Call(ii.hbmMask)
		}
		if ii.hbmColor != 0 {
			procDeleteObject.Call(ii.hbmColor)
		}
	}
	hotspots.m[h] = p
	return p
}

func startRecorder(region rect, outW, outH int32, sink frameSink, fps, maxMs int, cursor bool) (*recorder, error) {
	r := &recorder{region: region, outW: outW, outH: outH, sink: sink, fps: fps, maxMs: maxMs, cursor: cursor, queue: make(chan shot, 12), done: make(chan struct{})}
	size := int(outW) * int(outH) * 4
	r.pool.New = func() any { return make([]byte, size) }
	ready := make(chan error, 1)
	go r.loop(ready)
	if err := <-ready; err != nil {
		sink.Remove()
		return nil, err
	}
	return r, nil
}

func (r *recorder) loop(ready chan error) {
	runtime.LockOSThread()
	defer runtime.UnlockOSThread()
	writerDone := make(chan struct{})
	go func() {
		defer close(writerDone)
		for s := range r.queue {
			if err := r.sink.Add(s.buf, s.ts); err != nil && r.err == nil {
				r.err = err
			}
			r.pool.Put(s.buf)
		}
	}()
	defer func() {
		if p := recover(); p != nil && r.err == nil {
			r.err = errors.New("a captura parou inesperadamente")
		}
		close(r.queue)
		<-writerDone
		if err := r.sink.Finish(r.endMs); err != nil && r.err == nil {
			r.err = err
		}
		r.ended.Store(true)
		close(r.done)
	}()

	w, h := r.region.w(), r.region.h()
	c := newCanvas(w, h)
	if c == nil {
		ready <- errors.New("memória de vídeo insuficiente para essa região")
		return
	}
	defer c.free()
	out := c
	if r.outW != w || r.outH != h {
		if out = newCanvas(r.outW, r.outH); out == nil {
			ready <- errors.New("memória de vídeo insuficiente para essa região")
			return
		}
		defer out.free()
		procSetStretchBltMode.Call(out.dc, halftone)
		procSetBrushOrgEx.Call(out.dc, 0, 0, 0)
	}
	screen, _, _ := procGetDC.Call(0)
	defer procReleaseDC.Call(0, screen)
	ready <- nil

	step := time.Second / time.Duration(r.fps)
	r.sink.Begin()
	start := time.Now()
	var pausedFor time.Duration
	var pauseStart time.Time
	next := start
	ci := cursorInfo{}
	for !r.quit.Load() {
		if r.paused.Load() {
			if pauseStart.IsZero() {
				pauseStart = time.Now()
			}
			time.Sleep(20 * time.Millisecond)
			continue
		}
		if !pauseStart.IsZero() {
			pausedFor += time.Since(pauseStart)
			pauseStart = time.Time{}
			next = time.Now()
		}
		ts := int((time.Since(start) - pausedFor) / time.Millisecond)
		if ts >= r.maxMs {
			r.endMs = r.maxMs
			return
		}
		procBitBlt.Call(c.dc, 0, 0, uintptr(w), uintptr(h), screen, uintptr(r.region.left), uintptr(r.region.top), srcCopy|captureBlt)
		if r.cursor {
			ci.cbSize = uint32(unsafe.Sizeof(ci))
			if ok, _, _ := procGetCursorInfo.Call(ptrOf(&ci)); ok != 0 && ci.flags&cursorShowing != 0 && ci.hCursor != 0 {
				hs := cursorHotspot(ci.hCursor)
				x, y := ci.pt.x-r.region.left-hs.x, ci.pt.y-r.region.top-hs.y
				procDrawIconEx.Call(c.dc, uintptr(x), uintptr(y), ci.hCursor, 0, 0, 0, 0, diNormal)
			}
		}
		if out != c {
			procStretchBlt.Call(out.dc, 0, 0, uintptr(r.outW), uintptr(r.outH), c.dc, 0, 0, uintptr(w), uintptr(h), srcCopy)
		}
		buf := r.pool.Get().([]byte)
		copy(buf, out.pixels())
		select {
		case r.queue <- shot{buf, ts}:
			r.count.Add(1)
		default:
			r.pool.Put(buf)
		}
		r.ms.Store(int64(ts))
		next = next.Add(step)
		if d := time.Until(next); d > 0 {
			time.Sleep(d)
		} else {
			next = time.Now()
		}
	}
	r.endMs = int((time.Since(start) - pausedFor) / time.Millisecond)
}

func (r *recorder) elapsed() int { return int(r.ms.Load()) }

func (r *recorder) frames() int { return int(r.count.Load()) }

func (r *recorder) finished() bool { return r.ended.Load() }

func (r *recorder) setPaused(v bool) { r.paused.Store(v) }

func (r *recorder) stop() error {
	r.quit.Store(true)
	r.paused.Store(false)
	select {
	case <-r.done:
	case <-time.After(60 * time.Second):
		return errors.New("a captura não respondeu")
	}
	return r.err
}

type gifSink struct{ *gifs.Frames }

func (gifSink) Begin() {}
