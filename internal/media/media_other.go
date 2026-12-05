//go:build !windows

package media

import "time"

type Writer struct{}

type Reader struct{}

func Run(fn func() error) error { return fn() }

func Create(string, Options) (*Writer, error) { return nil, ErrUnsupported }

func (w *Writer) Video([]byte, time.Duration, time.Duration) error { return ErrUnsupported }

func (w *Writer) Audio([]int16, time.Duration) error { return ErrUnsupported }

func (w *Writer) Close() error { return ErrUnsupported }

func (w *Writer) Abort() {}

func Open(string, bool, bool) (*Reader, error) { return nil, ErrUnsupported }

func Probe(string) (Info, error) { return Info{}, ErrUnsupported }

func (r *Reader) Info() Info { return Info{} }

func (r *Reader) Read() (Packet, error) { return Packet{}, ErrUnsupported }

func (r *Reader) Close() {}
