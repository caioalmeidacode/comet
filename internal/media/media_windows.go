//go:build windows

package media

import (
	"errors"
	"fmt"
	"runtime"
	"sync"
	"syscall"
	"unsafe"

	"lookingglass/internal/com"
)

var (
	mfplat      = syscall.NewLazyDLL("mfplat.dll")
	mfreadwrite = syscall.NewLazyDLL("mfreadwrite.dll")

	procMFStartup                   = mfplat.NewProc("MFStartup")
	procMFCreateAttributes          = mfplat.NewProc("MFCreateAttributes")
	procMFCreateMediaType           = mfplat.NewProc("MFCreateMediaType")
	procMFCreateSample              = mfplat.NewProc("MFCreateSample")
	procMFCreateMemoryBuffer        = mfplat.NewProc("MFCreateMemoryBuffer")
	procMFCreateSinkWriterFromURL   = mfreadwrite.NewProc("MFCreateSinkWriterFromURL")
	procMFCreateSourceReaderFromURL = mfreadwrite.NewProc("MFCreateSourceReaderFromURL")
	startOnce                       sync.Once
	startErr                        error
)

var (
	mtMajorType        = com.NewGUID("48eba18e-f8c9-4687-bf11-0a74c9f96a8f")
	mtSubtype          = com.NewGUID("f7e34c9a-42e8-4714-b74b-cb29d72c35e5")
	mtAllIndependent   = com.NewGUID("c9173739-5e56-461c-b713-46fb995cb95f")
	mtChannels         = com.NewGUID("37e48bf5-645e-4c5b-89de-ada9e29b696a")
	mtSampleRate       = com.NewGUID("5faeeae7-0290-4c31-9e8a-c534f68d9dba")
	mtAvgBytes         = com.NewGUID("1aab75c8-cfef-451c-ab95-ac034b8e1731")
	mtBlockAlign       = com.NewGUID("322de230-9eeb-43bd-ab7a-ff412251541d")
	mtBitsPerSample    = com.NewGUID("f2deb57f-40fa-4764-aa33-ed4f2d1ff669")
	mtFrameSize        = com.NewGUID("1652c33d-d6b2-4012-b834-72030849a37d")
	mtFrameRate        = com.NewGUID("c459a2e8-3d2c-4e44-b132-fee5156c7bb0")
	mtPixelAspect      = com.NewGUID("c6376a1e-8d0a-4027-be45-6d9a0ad39bb6")
	mtInterlace        = com.NewGUID("e2724bb8-e676-4806-b4b2-a8d6efb44ccd")
	mtTransfer         = com.NewGUID("5fb0fce9-be5c-4935-a811-ec838f8eed93")
	mtPrimaries        = com.NewGUID("dbfbe4d7-0740-4ee0-8192-850ab0e21935")
	mtYUVMatrix        = com.NewGUID("3e23d450-2c75-4d25-a00e-b91670d12327")
	mtNominalRange     = com.NewGUID("c21b8ee5-b956-4071-8daf-325edf5cab11")
	mtMinAperture      = com.NewGUID("d7388766-18fe-48c6-a177-ee894867c8c4")
	mtAvgBitrate       = com.NewGUID("20332624-fb0d-4d9e-bd0d-cbf6786c102e")
	mtDefaultStride    = com.NewGUID("644b4e48-1e02-4516-b0eb-c01ca9d49ac6")
	mtProfile          = com.NewGUID("ad76a80b-2d5c-4e0b-b375-64e520137036")
	mtAACPayload       = com.NewGUID("bfbabe79-7434-4d1c-94f0-72a3b9e17188")
	mtAACProfile       = com.NewGUID("7632f0e6-9538-4d61-acda-ea29c8c14456")
	typeVideo          = com.NewGUID("73646976-0000-0010-8000-00AA00389B71")
	typeAudio          = com.NewGUID("73647561-0000-0010-8000-00AA00389B71")
	formatH264         = com.NewGUID("34363248-0000-0010-8000-00AA00389B71")
	formatNV12         = com.NewGUID("3231564E-0000-0010-8000-00AA00389B71")
	formatRGB32        = com.NewGUID("00000016-0000-0010-8000-00AA00389B71")
	formatPCM          = com.NewGUID("00000001-0000-0010-8000-00AA00389B71")
	formatAAC          = com.NewGUID("00001610-0000-0010-8000-00AA00389B71")
	formatMP3          = com.NewGUID("00000055-0000-0010-8000-00AA00389B71")
	rwHardware         = com.NewGUID("a634a91c-822b-41b9-a494-4de4643612b0")
	swNoThrottle       = com.NewGUID("08b845d8-2b74-4afe-9d53-be16d2d5ae4f")
	srVideoProcessing  = com.NewGUID("fb394f3d-ccf1-42ee-bbb3-f9b845d5681d")
	pdDuration         = com.NewGUID("6c990d33-bb8e-477a-8598-0d5d96fcd88a")
	transcodeContainer = com.NewGUID("150ff23f-4abc-478b-ac4f-e1916fba1cca")
	containerMPEG4     = com.NewGUID("dc6cd05d-b9d0-40ef-bd35-fa622c1ab28a")
	containerMP3       = com.NewGUID("e438b912-83f1-4de6-9e3a-9ffbc6dd24d1")
	iid2DBuffer        = com.NewGUID("7dc9d5f9-9ed9-44ec-9bbf-0600bb589fbb")
)

const (
	mfVersion        = 0x00020070
	streamFirstVideo = 0xFFFFFFFC
	streamFirstAudio = 0xFFFFFFFD
	streamAll        = 0xFFFFFFFE
	streamSource     = 0xFFFFFFFF
	flagError        = 0x1
	flagEnd          = 0x2
	flagTypeChanged  = 0x20
)

func startup() error {
	startOnce.Do(func() {
		if err := mfplat.Load(); err != nil {
			startErr = errors.New("o Media Foundation não está instalado neste Windows (edições N precisam do Media Feature Pack)")
			return
		}
		startErr = com.Check("MFStartup", com.Proc(procMFStartup, mfVersion, 0))
	})
	return startErr
}

func Run(fn func() error) error {
	done := make(chan error, 1)
	go func() {
		runtime.LockOSThread()
		defer runtime.UnlockOSThread()
		defer func() {
			if p := recover(); p != nil {
				done <- fmt.Errorf("falha interna de mídia: %v", p)
			}
		}()
		if com.Init() {
			defer com.Uninit()
		}
		if err := startup(); err != nil {
			done <- err
			return
		}
		done <- fn()
	}()
	return <-done
}

func wide(s string) *uint16 {
	p, _ := syscall.UTF16PtrFromString(s)
	return p
}

type attrs uintptr

func newAttributes() (attrs, error) {
	var a uintptr
	if err := com.Check("MFCreateAttributes", com.Proc(procMFCreateAttributes, uintptr(unsafe.Pointer(&a)), 4)); err != nil {
		return 0, err
	}
	return attrs(a), nil
}

func newType(major, sub *com.GUID) (attrs, error) {
	var t uintptr
	if err := com.Check("MFCreateMediaType", com.Proc(procMFCreateMediaType, uintptr(unsafe.Pointer(&t)))); err != nil {
		return 0, err
	}
	a := attrs(t)
	a.guid(&mtMajorType, major)
	a.guid(&mtSubtype, sub)
	return a, nil
}

func (a attrs) u32(key *com.GUID, v uint32) {
	com.Call(uintptr(a), 21, uintptr(unsafe.Pointer(key)), uintptr(v))
}

func (a attrs) u64(key *com.GUID, v uint64) {
	com.Call(uintptr(a), 22, uintptr(unsafe.Pointer(key)), uintptr(v))
}

func (a attrs) guid(key, v *com.GUID) {
	com.Call(uintptr(a), 24, uintptr(unsafe.Pointer(key)), uintptr(unsafe.Pointer(v)))
}

func (a attrs) pair(key *com.GUID, hi, lo int) { a.u64(key, uint64(uint32(hi))<<32|uint64(uint32(lo))) }

func (a attrs) getU32(key *com.GUID) (uint32, bool) {
	var v uint32
	return v, !com.Failed(com.Call(uintptr(a), 7, uintptr(unsafe.Pointer(key)), uintptr(unsafe.Pointer(&v))))
}

func (a attrs) getU64(key *com.GUID) (uint64, bool) {
	var v uint64
	return v, !com.Failed(com.Call(uintptr(a), 8, uintptr(unsafe.Pointer(key)), uintptr(unsafe.Pointer(&v))))
}

func (a attrs) getGUID(key *com.GUID) (com.GUID, bool) {
	var g com.GUID
	return g, !com.Failed(com.Call(uintptr(a), 10, uintptr(unsafe.Pointer(key)), uintptr(unsafe.Pointer(&g))))
}

func (a attrs) blob(key *com.GUID, out []byte) bool {
	var n uint32
	return !com.Failed(com.Call(uintptr(a), 15, uintptr(unsafe.Pointer(key)), uintptr(unsafe.Pointer(&out[0])), uintptr(len(out)), uintptr(unsafe.Pointer(&n)))) && int(n) == len(out)
}

func (a attrs) release() { com.Release(uintptr(a)) }
