//go:build windows

package media

import (
	"encoding/binary"
	"errors"
	"io"
	"time"
	"unsafe"

	"comet/internal/com"
)

type Reader struct {
	sr       uintptr
	info     Info
	kinds    map[uint32]bool
	ended    map[uint32]bool
	selected int
	w, h     int
	stride   int
	cropX    int
	cropY    int
	cropW    int
	cropH    int
}

var errNoMedia = errors.New("nenhuma faixa de áudio ou vídeo legível nesse arquivo")

func Probe(path string) (Info, error) {
	var info Info
	err := Run(func() error {
		r, err := Open(path, true, true)
		if err != nil {
			return err
		}
		info = r.info
		r.Close()
		return nil
	})
	return info, err
}

func Open(path string, video, audio bool) (*Reader, error) {
	a, err := newAttributes()
	if err != nil {
		return nil, err
	}
	defer a.release()
	if video {
		a.u32(&srVideoProcessing, 1)
	}
	var sr uintptr
	if err := com.Check("MFCreateSourceReaderFromURL", com.Proc(procMFCreateSourceReaderFromURL, uintptr(unsafe.Pointer(wide(path))), uintptr(a), uintptr(unsafe.Pointer(&sr)))); err != nil {
		return nil, errors.New("o Windows não reconhece esse arquivo de mídia")
	}
	r := &Reader{sr: sr, kinds: map[uint32]bool{}, ended: map[uint32]bool{}}
	com.Call(sr, 4, streamAll, 0)
	if video && r.setupVideo() {
		r.info.Video = true
		r.selected++
	}
	if audio && r.setupAudio() {
		r.info.Audio = true
		r.selected++
	}
	if r.selected == 0 {
		r.Close()
		return nil, errNoMedia
	}
	var pv [24]byte
	if !com.Failed(com.Call(sr, 12, streamSource, uintptr(unsafe.Pointer(&pdDuration)), uintptr(unsafe.Pointer(&pv[0])))) {
		r.info.Duration = time.Duration(binary.LittleEndian.Uint64(pv[8:]) * 100)
		r.info.Ms = r.info.Duration.Milliseconds()
	}
	return r, nil
}

func (r *Reader) setupVideo() bool {
	if com.Failed(com.Call(r.sr, 4, streamFirstVideo, 1)) {
		return false
	}
	var native uintptr
	if !com.Failed(com.Call(r.sr, 5, streamFirstVideo, 0, uintptr(unsafe.Pointer(&native)))) {
		n := attrs(native)
		if v, ok := n.getU64(&mtFrameRate); ok && uint32(v) != 0 {
			r.info.FPS = float64(uint32(v>>32)) / float64(uint32(v))
		}
		var area [16]byte
		if n.blob(&mtMinAperture, area[:]) {
			r.cropX = int(int16(binary.LittleEndian.Uint16(area[2:])))
			r.cropY = int(int16(binary.LittleEndian.Uint16(area[6:])))
			r.cropW = int(int32(binary.LittleEndian.Uint32(area[8:])))
			r.cropH = int(int32(binary.LittleEndian.Uint32(area[12:])))
		}
		n.release()
	}
	t, err := newType(&typeVideo, &formatRGB32)
	if err != nil {
		return false
	}
	defer t.release()
	if com.Failed(com.Call(r.sr, 7, streamFirstVideo, 0, uintptr(t))) {
		com.Call(r.sr, 4, streamFirstVideo, 0)
		return false
	}
	if !r.readVideoType() {
		com.Call(r.sr, 4, streamFirstVideo, 0)
		return false
	}
	return true
}

func (r *Reader) readVideoType() bool {
	var cur uintptr
	if com.Failed(com.Call(r.sr, 6, streamFirstVideo, uintptr(unsafe.Pointer(&cur)))) {
		return false
	}
	c := attrs(cur)
	defer c.release()
	v, ok := c.getU64(&mtFrameSize)
	if !ok {
		return false
	}
	r.w, r.h = int(uint32(v>>32)), int(uint32(v))
	r.stride = r.w * 4
	if s, ok := c.getU32(&mtDefaultStride); ok && s != 0 {
		r.stride = int(int32(s))
	}
	if r.cropW <= 0 || r.cropH <= 0 || r.cropX < 0 || r.cropY < 0 || r.cropX+r.cropW > r.w || r.cropY+r.cropH > r.h {
		r.cropX, r.cropY, r.cropW, r.cropH = 0, 0, r.w, r.h
	}
	r.info.Width, r.info.Height = r.cropW, r.cropH
	return r.w > 0 && r.h > 0
}

func (r *Reader) setupAudio() bool {
	if com.Failed(com.Call(r.sr, 4, streamFirstAudio, 1)) {
		return false
	}
	t, err := newType(&typeAudio, &formatPCM)
	if err != nil {
		return false
	}
	defer t.release()
	t.u32(&mtBitsPerSample, 16)
	if com.Failed(com.Call(r.sr, 7, streamFirstAudio, 0, uintptr(t))) {
		com.Call(r.sr, 4, streamFirstAudio, 0)
		return false
	}
	var cur uintptr
	if com.Failed(com.Call(r.sr, 6, streamFirstAudio, uintptr(unsafe.Pointer(&cur)))) {
		return false
	}
	c := attrs(cur)
	defer c.release()
	rate, ok1 := c.getU32(&mtSampleRate)
	ch, ok2 := c.getU32(&mtChannels)
	bits, _ := c.getU32(&mtBitsPerSample)
	if !ok1 || !ok2 || rate == 0 || ch == 0 || bits != 16 {
		com.Call(r.sr, 4, streamFirstAudio, 0)
		return false
	}
	r.info.Rate, r.info.Channels = int(rate), int(ch)
	return true
}

func (r *Reader) Info() Info { return r.info }

func (r *Reader) isVideo(idx uint32) bool {
	if v, ok := r.kinds[idx]; ok {
		return v
	}
	var t uintptr
	video := false
	if !com.Failed(com.Call(r.sr, 6, uintptr(idx), uintptr(unsafe.Pointer(&t)))) {
		g, _ := attrs(t).getGUID(&mtMajorType)
		video = g == typeVideo
		com.Release(t)
	}
	r.kinds[idx] = video
	return video
}

func (r *Reader) Read() (Packet, error) {
	for {
		var idx, flags uint32
		var ts int64
		var s uintptr
		hr := com.Call(r.sr, 9, streamAll, 0, uintptr(unsafe.Pointer(&idx)), uintptr(unsafe.Pointer(&flags)), uintptr(unsafe.Pointer(&ts)), uintptr(unsafe.Pointer(&s)))
		if err := com.Check("ReadSample", hr); err != nil {
			return Packet{}, err
		}
		if flags&flagError != 0 {
			com.Release(s)
			return Packet{}, errors.New("erro ao decodificar a mídia")
		}
		video := r.isVideo(idx)
		if flags&flagTypeChanged != 0 && video {
			r.readVideoType()
		}
		if flags&flagEnd != 0 {
			r.ended[idx] = true
		}
		if s == 0 {
			if len(r.ended) >= r.selected {
				return Packet{}, io.EOF
			}
			continue
		}
		p, err := r.extract(s, video, time.Duration(ts*100))
		com.Release(s)
		if err != nil {
			return Packet{}, err
		}
		if p.Pix == nil && p.PCM == nil {
			continue
		}
		return p, nil
	}
}

func (r *Reader) extract(s uintptr, video bool, at time.Duration) (Packet, error) {
	var buf uintptr
	if err := com.Check("ConvertToContiguousBuffer", com.Call(s, 41, uintptr(unsafe.Pointer(&buf)))); err != nil {
		return Packet{}, err
	}
	defer com.Release(buf)
	if !video {
		var p uintptr
		var maxLen, n uint32
		if err := com.Check("Lock", com.Call(buf, 3, uintptr(unsafe.Pointer(&p)), uintptr(unsafe.Pointer(&maxLen)), uintptr(unsafe.Pointer(&n)))); err != nil {
			return Packet{}, err
		}
		pcm := make([]int16, n/2)
		if n >= 2 {
			copy(pcm, unsafe.Slice((*int16)(unsafe.Pointer(p)), n/2))
		}
		com.Call(buf, 4)
		return Packet{At: at, PCM: pcm}, nil
	}
	out := Packet{Video: true, At: at, Width: r.cropW, Height: r.cropH, Pix: make([]byte, r.cropW*r.cropH*4)}
	if b2, ok := com.Query(buf, &iid2DBuffer); ok {
		var scan uintptr
		var pitch int32
		hr := com.Call(b2, 3, uintptr(unsafe.Pointer(&scan)), uintptr(unsafe.Pointer(&pitch)))
		if !com.Failed(hr) {
			r.copyRows(out.Pix, scan, int(pitch), -1)
			com.Call(b2, 4)
		}
		com.Release(b2)
		if !com.Failed(hr) {
			return out, nil
		}
	}
	var p uintptr
	var maxLen, n uint32
	if err := com.Check("Lock", com.Call(buf, 3, uintptr(unsafe.Pointer(&p)), uintptr(unsafe.Pointer(&maxLen)), uintptr(unsafe.Pointer(&n)))); err != nil {
		return Packet{}, err
	}
	scan := p
	if r.stride < 0 {
		scan = p + uintptr((r.h-1)*-r.stride)
	}
	r.copyRows(out.Pix, scan, r.stride, int(n))
	com.Call(buf, 4)
	return out, nil
}

func (r *Reader) copyRows(dst []byte, scan uintptr, pitch, limit int) {
	abs := pitch
	if abs < 0 {
		abs = -abs
	}
	if abs < r.w*4 || (limit >= 0 && limit < abs*r.h) {
		return
	}
	row := r.cropW * 4
	for y := 0; y < r.cropH; y++ {
		addr := uintptr(int64(scan) + int64(y+r.cropY)*int64(pitch) + int64(r.cropX*4))
		line := dst[y*row : (y+1)*row]
		copy(line, unsafe.Slice((*byte)(unsafe.Pointer(addr)), row))
		for k := 3; k < row; k += 4 {
			line[k] = 255
		}
	}
}

func (r *Reader) Close() {
	if r.sr != 0 {
		com.Release(r.sr)
		r.sr = 0
	}
}
