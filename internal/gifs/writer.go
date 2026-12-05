package gifs

import (
	"bufio"
	"compress/lzw"
	"encoding/binary"
	"io"

	"lookingglass/internal/pixels"
)

type writer struct {
	w           *bufio.Writer
	width       int
	height      int
	bits        int
	transparent int
	err         error
}

type blockWriter struct {
	w   *bufio.Writer
	buf [256]byte
	n   int
}

func (b *blockWriter) Write(p []byte) (int, error) {
	total := len(p)
	for len(p) > 0 {
		k := copy(b.buf[1+b.n:256], p)
		b.n += k
		p = p[k:]
		if b.n == 255 {
			b.flush()
		}
	}
	return total, nil
}

func (b *blockWriter) flush() {
	if b.n == 0 {
		return
	}
	b.buf[0] = byte(b.n)
	b.w.Write(b.buf[:b.n+1])
	b.n = 0
}

func (b *blockWriter) Close() error {
	b.flush()
	return b.w.WriteByte(0)
}

func tableBits(n int) int {
	bits := 1
	for 1<<bits < n {
		bits++
	}
	return bits
}

func newWriter(w io.Writer, width, height int, pal []pixels.RGB) *writer {
	g := &writer{w: bufio.NewWriterSize(w, 1<<16), width: width, height: height, transparent: len(pal)}
	g.bits = tableBits(len(pal) + 1)
	g.w.WriteString("GIF89a")
	g.u16(width)
	g.u16(height)
	g.w.WriteByte(0xF0 | byte(g.bits-1))
	g.w.WriteByte(0)
	g.w.WriteByte(0)
	for i := 0; i < 1<<g.bits; i++ {
		var c pixels.RGB
		if i < len(pal) {
			c = pal[i]
		}
		g.w.Write([]byte{c.R, c.G, c.B})
	}
	g.w.Write([]byte{0x21, 0xFF, 0x0B})
	g.w.WriteString("NETSCAPE2.0")
	g.w.Write([]byte{0x03, 0x01, 0x00, 0x00, 0x00})
	return g
}

func (g *writer) u16(v int) {
	var b [2]byte
	binary.LittleEndian.PutUint16(b[:], uint16(v))
	g.w.Write(b[:])
}

func (g *writer) frame(x, y, w, h int, idx []byte, centis int) error {
	if g.err != nil {
		return g.err
	}
	g.w.Write([]byte{0x21, 0xF9, 0x04, 0x04 | 0x01})
	g.u16(centis)
	g.w.Write([]byte{byte(g.transparent), 0x00})
	g.w.WriteByte(0x2C)
	g.u16(x)
	g.u16(y)
	g.u16(w)
	g.u16(h)
	g.w.WriteByte(0)
	lit := max(g.bits, 2)
	g.w.WriteByte(byte(lit))
	bw := &blockWriter{w: g.w}
	lw := lzw.NewWriter(bw, lzw.LSB, lit)
	if _, err := lw.Write(idx); err != nil {
		g.err = err
		return err
	}
	if err := lw.Close(); err != nil {
		g.err = err
		return err
	}
	g.err = bw.Close()
	return g.err
}

func (g *writer) close() error {
	if g.err != nil {
		return g.err
	}
	g.w.WriteByte(0x3B)
	return g.w.Flush()
}
