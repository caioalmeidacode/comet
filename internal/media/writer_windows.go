//go:build windows

package media

import (
	"errors"
	"os"
	"path/filepath"
	"strings"
	"time"
	"unsafe"

	"lookingglass/internal/com"
)

type Writer struct {
	sw    uintptr
	path  string
	video int
	audio int
	frame int
	block int
	rate  int
}

func Create(path string, o Options) (*Writer, error) {
	w, err := create(path, o, true)
	if err != nil && o.Video != nil {
		w, err = create(path, o, false)
	}
	return w, err
}

func create(path string, o Options, hardware bool) (*Writer, error) {
	os.Remove(path)
	a, err := newAttributes()
	if err != nil {
		return nil, err
	}
	defer a.release()
	if hardware {
		a.u32(&rwHardware, 1)
	}
	if o.Live {
		a.u32(&swNoThrottle, 1)
	}
	mp3 := strings.EqualFold(filepath.Ext(path), ".mp3")
	if mp3 {
		a.guid(&transcodeContainer, &containerMP3)
	} else {
		a.guid(&transcodeContainer, &containerMPEG4)
	}
	var sw uintptr
	if err := com.Check("MFCreateSinkWriterFromURL", com.Proc(procMFCreateSinkWriterFromURL, uintptr(unsafe.Pointer(wide(path))), 0, uintptr(a), uintptr(unsafe.Pointer(&sw)))); err != nil {
		return nil, err
	}
	w := &Writer{sw: sw, path: path, video: -1, audio: -1}
	if o.Video != nil {
		if err := w.addVideo(*o.Video); err != nil {
			w.Abort()
			return nil, err
		}
	}
	if o.Audio != nil {
		if err := w.addAudio(*o.Audio, mp3); err != nil {
			w.Abort()
			return nil, err
		}
	}
	if err := com.Check("BeginWriting", com.Call(sw, 5)); err != nil {
		w.Abort()
		return nil, err
	}
	return w, nil
}

func colorTags(t attrs) {
	t.u32(&mtYUVMatrix, 1)
	t.u32(&mtNominalRange, 2)
	t.u32(&mtPrimaries, 2)
	t.u32(&mtTransfer, 5)
}

func (w *Writer) addVideo(v VideoSpec) error {
	if v.Width%2 != 0 || v.Height%2 != 0 || v.Width < 16 || v.Height < 16 {
		return errors.New("dimensões de vídeo inválidas")
	}
	out, err := newType(&typeVideo, &formatH264)
	if err != nil {
		return err
	}
	defer out.release()
	out.u32(&mtAvgBitrate, uint32(v.Bitrate))
	out.u32(&mtInterlace, 2)
	out.pair(&mtFrameSize, v.Width, v.Height)
	out.pair(&mtFrameRate, max(v.FPS, 1), 1)
	out.pair(&mtPixelAspect, 1, 1)
	out.u32(&mtProfile, 100)
	colorTags(out)
	var idx uint32
	if err := com.Check("AddStream (vídeo)", com.Call(w.sw, 3, uintptr(out), uintptr(unsafe.Pointer(&idx)))); err != nil {
		return err
	}
	in, err := newType(&typeVideo, &formatNV12)
	if err != nil {
		return err
	}
	defer in.release()
	in.u32(&mtInterlace, 2)
	in.pair(&mtFrameSize, v.Width, v.Height)
	in.pair(&mtFrameRate, max(v.FPS, 1), 1)
	in.pair(&mtPixelAspect, 1, 1)
	in.u32(&mtDefaultStride, uint32(v.Width))
	colorTags(in)
	if err := com.Check("SetInputMediaType (vídeo)", com.Call(w.sw, 4, uintptr(idx), uintptr(in), 0)); err != nil {
		return err
	}
	w.video, w.frame = int(idx), v.Width*v.Height*3/2
	return nil
}

func (w *Writer) addAudio(s AudioSpec, mp3 bool) error {
	sub, bytes := &formatAAC, uint32(24000)
	if mp3 {
		sub, bytes = &formatMP3, 40000
	}
	out, err := newType(&typeAudio, sub)
	if err != nil {
		return err
	}
	defer out.release()
	out.u32(&mtSampleRate, uint32(s.Rate))
	out.u32(&mtChannels, uint32(s.Channels))
	out.u32(&mtAvgBytes, bytes)
	if !mp3 {
		out.u32(&mtBitsPerSample, 16)
		out.u32(&mtAACPayload, 0)
		out.u32(&mtAACProfile, 0x29)
	}
	var idx uint32
	if err := com.Check("AddStream (áudio)", com.Call(w.sw, 3, uintptr(out), uintptr(unsafe.Pointer(&idx)))); err != nil {
		return err
	}
	in, err := newType(&typeAudio, &formatPCM)
	if err != nil {
		return err
	}
	defer in.release()
	in.u32(&mtSampleRate, uint32(s.Rate))
	in.u32(&mtChannels, uint32(s.Channels))
	in.u32(&mtBitsPerSample, 16)
	in.u32(&mtBlockAlign, uint32(s.Channels*2))
	in.u32(&mtAvgBytes, uint32(s.Rate*s.Channels*2))
	in.u32(&mtAllIndependent, 1)
	if err := com.Check("SetInputMediaType (áudio)", com.Call(w.sw, 4, uintptr(idx), uintptr(in), 0)); err != nil {
		return err
	}
	w.audio, w.block, w.rate = int(idx), s.Channels, s.Rate
	return nil
}

func (w *Writer) write(stream int, data unsafe.Pointer, n int, at, dur time.Duration) error {
	var buf uintptr
	if err := com.Check("MFCreateMemoryBuffer", com.Proc(procMFCreateMemoryBuffer, uintptr(n), uintptr(unsafe.Pointer(&buf)))); err != nil {
		return err
	}
	defer com.Release(buf)
	var p uintptr
	if err := com.Check("Lock", com.Call(buf, 3, uintptr(unsafe.Pointer(&p)), 0, 0)); err != nil {
		return err
	}
	copy(unsafe.Slice((*byte)(unsafe.Pointer(p)), n), unsafe.Slice((*byte)(data), n))
	com.Call(buf, 4)
	com.Call(buf, 6, uintptr(n))
	var s uintptr
	if err := com.Check("MFCreateSample", com.Proc(procMFCreateSample, uintptr(unsafe.Pointer(&s)))); err != nil {
		return err
	}
	defer com.Release(s)
	com.Call(s, 42, buf)
	com.Call(s, 36, uintptr(int64(at/100)))
	com.Call(s, 38, uintptr(int64(max(dur, 1)/100)))
	return com.Check("WriteSample", com.Call(w.sw, 6, uintptr(stream), s))
}

func (w *Writer) Video(nv12 []byte, at, dur time.Duration) error {
	if w.video < 0 || len(nv12) < w.frame {
		return errors.New("quadro de vídeo inválido")
	}
	return w.write(w.video, unsafe.Pointer(&nv12[0]), w.frame, at, dur)
}

func (w *Writer) Audio(pcm []int16, at time.Duration) error {
	if w.audio < 0 || len(pcm) < w.block {
		return nil
	}
	frames := len(pcm) / w.block
	dur := time.Duration(int64(frames) * int64(time.Second) / int64(w.rate))
	return w.write(w.audio, unsafe.Pointer(&pcm[0]), frames*w.block*2, at, dur)
}

func (w *Writer) Close() error {
	if w.sw == 0 {
		return nil
	}
	err := com.Check("Finalize", com.Call(w.sw, 11))
	com.Release(w.sw)
	w.sw = 0
	if err != nil {
		os.Remove(w.path)
	}
	return err
}

func (w *Writer) Abort() {
	if w.sw != 0 {
		com.Release(w.sw)
		w.sw = 0
	}
	os.Remove(w.path)
}
