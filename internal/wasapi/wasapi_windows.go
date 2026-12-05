//go:build windows

package wasapi

import (
	"encoding/binary"
	"errors"
	"runtime"
	"sync/atomic"
	"syscall"
	"time"
	"unsafe"

	"lookingglass/internal/com"
)

type Capture struct {
	stop atomic.Bool
	done chan struct{}
}

var (
	clsidEnumerator = com.NewGUID("bcde0395-e52f-467c-8e3d-c4579291692e")
	iidEnumerator   = com.NewGUID("a95664d2-9614-4f35-a746-de8db63617e6")
	iidAudioClient  = com.NewGUID("1cb9ad4c-dbfa-4c32-b178-c2f568a703b2")
	iidCapture      = com.NewGUID("c8adbd64-e71e-48a0-a4de-185c395cd317")

	kernel32     = syscall.NewLazyDLL("kernel32.dll")
	procQPC      = kernel32.NewProc("QueryPerformanceCounter")
	procQPF      = kernel32.NewProc("QueryPerformanceFrequency")
	qpcFrequency int64
)

const (
	flowRender      = 0
	flowCapture     = 1
	roleConsole     = 0
	clsctxAll       = 0x17
	flagLoopback    = 0x00020000
	flagAutoConvert = 0x80000000
	flagSRCQuality  = 0x08000000
	bufferSilent    = 0x2
	bufferBadClock  = 0x4
)

type waveFormat struct {
	tag        uint16
	channels   uint16
	rate       uint32
	avgBytes   uint32
	blockAlign uint16
	bits       uint16
	size       uint16
}

func Now() int64 {
	if qpcFrequency == 0 {
		procQPF.Call(uintptr(unsafe.Pointer(&qpcFrequency)))
		if qpcFrequency == 0 {
			qpcFrequency = 1
		}
	}
	var c int64
	procQPC.Call(uintptr(unsafe.Pointer(&c)))
	return c/qpcFrequency*10_000_000 + c%qpcFrequency*10_000_000/qpcFrequency
}

func Start(loopback bool, out chan<- Chunk) (*Capture, error) {
	c := &Capture{done: make(chan struct{})}
	ready := make(chan error, 1)
	go c.run(loopback, out, ready)
	if err := <-ready; err != nil {
		return nil, err
	}
	return c, nil
}

func (c *Capture) Stop() {
	c.stop.Store(true)
	select {
	case <-c.done:
	case <-time.After(3 * time.Second):
	}
}

func openClient(loopback bool) (uintptr, error) {
	en, err := com.Create(&clsidEnumerator, &iidEnumerator)
	if err != nil {
		return 0, err
	}
	defer com.Release(en)
	flow := uintptr(flowCapture)
	if loopback {
		flow = flowRender
	}
	var dev uintptr
	if err := com.Check("GetDefaultAudioEndpoint", com.Call(en, 4, flow, roleConsole, uintptr(unsafe.Pointer(&dev)))); err != nil {
		if loopback {
			return 0, errors.New("nenhuma saída de som ativa para capturar")
		}
		return 0, errors.New("nenhum microfone encontrado")
	}
	defer com.Release(dev)
	var client uintptr
	if err := com.Check("Activate", com.Call(dev, 3, uintptr(unsafe.Pointer(&iidAudioClient)), clsctxAll, 0, uintptr(unsafe.Pointer(&client)))); err != nil {
		return 0, err
	}
	return client, nil
}

func initialize(client uintptr, loopback bool) (format, error) {
	base := uintptr(0)
	if loopback {
		base = flagLoopback
	}
	want := waveFormat{tag: 3, channels: 2, rate: Rate, avgBytes: Rate * 8, blockAlign: 8, bits: 32}
	hr := com.Call(client, 3, 0, base|flagAutoConvert|flagSRCQuality, 2_000_000, 0, uintptr(unsafe.Pointer(&want)), 0)
	if !com.Failed(hr) {
		return format{float: true, bits: 32, channels: 2, rate: Rate}, nil
	}
	com.Release(client)
	return format{}, errRetry
}

var errRetry = errors.New("retry")

func mixFormat(client uintptr) (format, uintptr, error) {
	var p uintptr
	if err := com.Check("GetMixFormat", com.Call(client, 8, uintptr(unsafe.Pointer(&p)))); err != nil {
		return format{}, 0, err
	}
	b := unsafe.Slice((*byte)(unsafe.Pointer(p)), 18)
	f := format{channels: int(binary.LittleEndian.Uint16(b[2:])), rate: int(binary.LittleEndian.Uint32(b[4:])), bits: int(binary.LittleEndian.Uint16(b[14:]))}
	tag := binary.LittleEndian.Uint16(b[0:])
	if tag == 0xFFFE && binary.LittleEndian.Uint16(b[16:]) >= 22 {
		ext := unsafe.Slice((*byte)(unsafe.Pointer(p)), 40)
		tag = uint16(binary.LittleEndian.Uint32(ext[24:]))
	}
	f.float = tag == 3
	if f.channels < 1 || f.rate < 8000 || (f.bits != 16 && f.bits != 24 && f.bits != 32) {
		com.Free(p)
		return format{}, 0, errors.New("formato de áudio do dispositivo não suportado")
	}
	return f, p, nil
}

func (c *Capture) run(loopback bool, out chan<- Chunk, ready chan<- error) {
	runtime.LockOSThread()
	defer runtime.UnlockOSThread()
	defer close(c.done)
	if com.Init() {
		defer com.Uninit()
	}
	client, err := openClient(loopback)
	if err != nil {
		ready <- err
		return
	}
	f, err := initialize(client, loopback)
	if err == errRetry {
		if client, err = openClient(loopback); err != nil {
			ready <- err
			return
		}
		var p uintptr
		f, p, err = mixFormat(client)
		if err == nil {
			base := uintptr(0)
			if loopback {
				base = flagLoopback
			}
			err = com.Check("Initialize", com.Call(client, 3, 0, base, 2_000_000, 0, p, 0))
			com.Free(p)
		}
	}
	if err != nil {
		com.Release(client)
		ready <- err
		return
	}
	defer com.Release(client)
	var capture uintptr
	if err := com.Check("GetService", com.Call(client, 14, uintptr(unsafe.Pointer(&iidCapture)), uintptr(unsafe.Pointer(&capture)))); err != nil {
		ready <- err
		return
	}
	defer com.Release(capture)
	if err := com.Check("Start", com.Call(client, 10)); err != nil {
		ready <- err
		return
	}
	defer com.Call(client, 11)
	ready <- nil
	conv := newConverter(f)
	for !c.stop.Load() {
		time.Sleep(8 * time.Millisecond)
		for {
			var n uint32
			if com.Failed(com.Call(capture, 5, uintptr(unsafe.Pointer(&n)))) || n == 0 {
				break
			}
			var data uintptr
			var frames, flags uint32
			var pos, qpc uint64
			if com.Failed(com.Call(capture, 3, uintptr(unsafe.Pointer(&data)), uintptr(unsafe.Pointer(&frames)), uintptr(unsafe.Pointer(&flags)), uintptr(unsafe.Pointer(&pos)), uintptr(unsafe.Pointer(&qpc)))) {
				break
			}
			var raw []byte
			if flags&bufferSilent == 0 && data != 0 && frames > 0 {
				raw = unsafe.Slice((*byte)(unsafe.Pointer(data)), int(frames)*f.channels*f.bits/8)
			}
			samples := conv.convert(raw, int(frames))
			com.Call(capture, 4, uintptr(frames))
			at := int64(qpc)
			if flags&bufferBadClock != 0 || at == 0 {
				at = Now() - int64(frames)*10_000_000/int64(f.rate)
			}
			if len(samples) > 0 {
				select {
				case out <- Chunk{At: at, Data: samples}:
				default:
				}
			}
		}
	}
}
