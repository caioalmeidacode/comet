package main

import (
	"bufio"
	"bytes"
	"compress/flate"
	"encoding/binary"
	"errors"
	"image"
	"io"
	"os"
	"sync"
)

type frameStore struct {
	path   string
	w, h   int
	mu     sync.Mutex
	f      *os.File
	bw     *bufio.Writer
	prev   []byte
	stamps []int
	end    int
	err    error
	buf    bytes.Buffer
	zw     *flate.Writer
}

func newFrameStore(path string, w, h int) (*frameStore, error) {
	f, err := os.Create(path)
	if err != nil {
		return nil, err
	}
	zw, _ := flate.NewWriter(nil, flate.BestSpeed)
	return &frameStore{path: path, w: w, h: h, f: f, bw: bufio.NewWriterSize(f, 1<<20), zw: zw}, nil
}

func (s *frameStore) changedRect(bgra []byte) (int, int, int, int, bool) {
	if s.prev == nil {
		return 0, 0, s.w, s.h, true
	}
	stride := s.w * 4
	y0, y1 := -1, -1
	for y := 0; y < s.h; y++ {
		if !bytes.Equal(bgra[y*stride:(y+1)*stride], s.prev[y*stride:(y+1)*stride]) {
			if y0 < 0 {
				y0 = y
			}
			y1 = y
		}
	}
	if y0 < 0 {
		return 0, 0, 0, 0, false
	}
	x0, x1 := s.w, -1
	for y := y0; y <= y1; y++ {
		row, old := bgra[y*stride:(y+1)*stride], s.prev[y*stride:(y+1)*stride]
		for x := 0; x < x0; x++ {
			p := x * 4
			if row[p] != old[p] || row[p+1] != old[p+1] || row[p+2] != old[p+2] {
				x0 = x
				break
			}
		}
		for x := s.w - 1; x > x1; x-- {
			p := x * 4
			if row[p] != old[p] || row[p+1] != old[p+1] || row[p+2] != old[p+2] {
				x1 = x
				break
			}
		}
	}
	return x0, y0, x1 - x0 + 1, y1 - y0 + 1, true
}

func (s *frameStore) add(bgra []byte, ts int) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.err != nil {
		return s.err
	}
	x, y, w, h, ok := s.changedRect(bgra)
	if !ok {
		return nil
	}
	s.buf.Reset()
	s.zw.Reset(&s.buf)
	line := make([]byte, w*4)
	for yy := y; yy < y+h; yy++ {
		src := bgra[(yy*s.w+x)*4 : (yy*s.w+x+w)*4]
		for k := 0; k < len(src); k += 4 {
			line[k], line[k+1], line[k+2], line[k+3] = src[k+2], src[k+1], src[k], 255
		}
		s.zw.Write(line)
	}
	s.zw.Close()
	var hdr [24]byte
	for i, v := range []int{ts, x, y, w, h, s.buf.Len()} {
		binary.LittleEndian.PutUint32(hdr[i*4:], uint32(v))
	}
	s.bw.Write(hdr[:])
	if _, err := s.bw.Write(s.buf.Bytes()); err != nil {
		s.err = err
		return err
	}
	if s.prev == nil {
		s.prev = make([]byte, len(bgra))
	}
	copy(s.prev, bgra)
	s.stamps = append(s.stamps, ts)
	return nil
}

func (s *frameStore) finish(end int) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.end = end
	s.prev = nil
	if s.bw != nil {
		if err := s.bw.Flush(); err != nil && s.err == nil {
			s.err = err
		}
		s.f.Close()
		s.bw = nil
	}
	return s.err
}

func (s *frameStore) remove() {
	s.finish(s.end)
	os.Remove(s.path)
}

func (s *frameStore) Size() (int, int) { return s.w, s.h }

func (s *frameStore) Count() int {
	s.mu.Lock()
	defer s.mu.Unlock()
	return len(s.stamps)
}

func (s *frameStore) Duration() int {
	s.mu.Lock()
	defer s.mu.Unlock()
	if len(s.stamps) == 0 {
		return 0
	}
	return s.end - s.stamps[0]
}

func (s *frameStore) Delays() []int {
	out := make([]int, len(s.stamps))
	for i := range out {
		out[i] = s.delay(i)
	}
	return out
}

func (s *frameStore) delay(i int) int {
	if i+1 < len(s.stamps) {
		return max(1, s.stamps[i+1]-s.stamps[i])
	}
	return max(20, s.end-s.stamps[i])
}

var errCorrupt = errors.New("quadros da gravação corrompidos")

func (s *frameStore) Each(from, to int, fn func(i int, img *image.RGBA, ms int) error) error {
	f, err := os.Open(s.path)
	if err != nil {
		return err
	}
	defer f.Close()
	r := bufio.NewReaderSize(f, 1<<20)
	canvas := image.NewRGBA(image.Rect(0, 0, s.w, s.h))
	fillOpaque(canvas, canvas.Rect)
	var hdr [24]byte
	comp := []byte{}
	for i := 0; i < to && i < len(s.stamps); i++ {
		if _, err := io.ReadFull(r, hdr[:]); err != nil {
			return errCorrupt
		}
		v := func(k int) int { return int(binary.LittleEndian.Uint32(hdr[k*4:])) }
		x, y, w, h, n := v(1), v(2), v(3), v(4), v(5)
		if x+w > s.w || y+h > s.h {
			return errCorrupt
		}
		if cap(comp) < n {
			comp = make([]byte, n)
		}
		comp = comp[:n]
		if _, err := io.ReadFull(r, comp); err != nil {
			return errCorrupt
		}
		zr := flate.NewReader(bytes.NewReader(comp))
		for yy := y; yy < y+h; yy++ {
			if _, err := io.ReadFull(zr, canvas.Pix[yy*canvas.Stride+x*4:yy*canvas.Stride+(x+w)*4]); err != nil {
				zr.Close()
				return errCorrupt
			}
		}
		zr.Close()
		if i >= from {
			if err := fn(i, canvas, s.delay(i)); err != nil {
				return err
			}
		}
	}
	return nil
}
