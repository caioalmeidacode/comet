//go:build !windows

package media

import (
	"encoding/binary"
	"errors"
	"io"
	"os"
	"path/filepath"
	"strings"
	"time"
)

type Writer struct{}

type Reader struct {
	info Info
	pcm  []int16
	at   int
}

func Run(fn func() error) error { return fn() }

func Create(string, Options) (*Writer, error) { return nil, ErrUnsupported }

func (w *Writer) Video([]byte, time.Duration, time.Duration) error { return ErrUnsupported }

func (w *Writer) Audio([]int16, time.Duration) error { return ErrUnsupported }

func (w *Writer) Close() error { return ErrUnsupported }

func (w *Writer) Abort() {}

func readWAV(path string) (*Reader, error) {
	b, err := os.ReadFile(path)
	if err != nil {
		return nil, err
	}
	if len(b) < 12 || string(b[0:4]) != "RIFF" || string(b[8:12]) != "WAVE" {
		return nil, ErrUnsupported
	}
	r := &Reader{}
	for p := 12; p+8 <= len(b); {
		id, n := string(b[p:p+4]), int(binary.LittleEndian.Uint32(b[p+4:]))
		body := b[p+8 : min(len(b), p+8+n)]
		switch id {
		case "fmt ":
			if len(body) < 16 || binary.LittleEndian.Uint16(body[0:]) != 1 || binary.LittleEndian.Uint16(body[14:]) != 16 {
				return nil, errors.New("só WAV PCM de 16 bits")
			}
			r.info.Channels, r.info.Rate = int(binary.LittleEndian.Uint16(body[2:])), int(binary.LittleEndian.Uint32(body[4:]))
		case "data":
			r.pcm = make([]int16, len(body)/2)
			for i := range r.pcm {
				r.pcm[i] = int16(binary.LittleEndian.Uint16(body[i*2:]))
			}
		}
		p += 8 + n + n%2
	}
	if r.info.Rate == 0 || r.info.Channels == 0 || r.pcm == nil {
		return nil, ErrUnsupported
	}
	r.info.Audio = true
	r.info.Duration = time.Duration(len(r.pcm)/r.info.Channels) * time.Second / time.Duration(r.info.Rate)
	r.info.Ms = r.info.Duration.Milliseconds()
	return r, nil
}

func Open(path string, video, audio bool) (*Reader, error) {
	if !audio || !strings.EqualFold(filepath.Ext(path), ".wav") {
		return nil, ErrUnsupported
	}
	return readWAV(path)
}

func Probe(path string) (Info, error) {
	r, err := Open(path, false, true)
	if err != nil {
		return Info{}, err
	}
	return r.info, nil
}

func (r *Reader) Info() Info { return r.info }

func (r *Reader) Read() (Packet, error) {
	if r.at >= len(r.pcm) {
		return Packet{}, io.EOF
	}
	n := min(len(r.pcm)-r.at, 4096*r.info.Channels)
	p := Packet{At: time.Duration(r.at/r.info.Channels) * time.Second / time.Duration(r.info.Rate), PCM: r.pcm[r.at : r.at+n]}
	r.at += n
	return p, nil
}

func (r *Reader) Close() {}
