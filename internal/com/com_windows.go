//go:build windows

package com

import (
	"encoding/hex"
	"fmt"
	"strings"
	"syscall"
	"unsafe"
)

type GUID struct {
	Data1 uint32
	Data2 uint16
	Data3 uint16
	Data4 [8]byte
}

func NewGUID(s string) GUID {
	b, err := hex.DecodeString(strings.ReplaceAll(strings.Trim(s, "{}"), "-", ""))
	if err != nil || len(b) != 16 {
		panic("com: bad guid " + s)
	}
	g := GUID{Data1: uint32(b[0])<<24 | uint32(b[1])<<16 | uint32(b[2])<<8 | uint32(b[3]), Data2: uint16(b[4])<<8 | uint16(b[5]), Data3: uint16(b[6])<<8 | uint16(b[7])}
	copy(g.Data4[:], b[8:])
	return g
}

var (
	ole32                = syscall.NewLazyDLL("ole32.dll")
	procCoInitializeEx   = ole32.NewProc("CoInitializeEx")
	procCoUninitialize   = ole32.NewProc("CoUninitialize")
	procCoCreateInstance = ole32.NewProc("CoCreateInstance")
	procCoTaskMemFree    = ole32.NewProc("CoTaskMemFree")
)

const (
	clsctxAll       = 0x17
	rpcChangedMode  = 0x80010106
	coinitMultiThrd = 0x0
)

type Error struct {
	Op string
	HR uint32
}

func (e *Error) Error() string { return fmt.Sprintf("%s falhou (0x%08X)", e.Op, e.HR) }

func Failed(hr uint32) bool { return int32(hr) < 0 }

func Check(op string, hr uint32) error {
	if Failed(hr) {
		return &Error{Op: op, HR: hr}
	}
	return nil
}

func Init() bool {
	hr := Proc(procCoInitializeEx, 0, coinitMultiThrd)
	return !Failed(hr) || hr == rpcChangedMode
}

func Uninit() { Proc(procCoUninitialize) }

//go:uintptrescapes
func Proc(p *syscall.LazyProc, args ...uintptr) uint32 {
	r, _, _ := p.Call(args...)
	return uint32(r)
}

//go:uintptrescapes
func Call(obj uintptr, method int, args ...uintptr) uint32 {
	vtbl := *(*uintptr)(unsafe.Pointer(obj))
	fn := *(*uintptr)(unsafe.Pointer(vtbl + uintptr(method)*unsafe.Sizeof(uintptr(0))))
	all := make([]uintptr, 0, len(args)+1)
	all = append(all, obj)
	all = append(all, args...)
	r, _, _ := syscall.SyscallN(fn, all...)
	return uint32(r)
}

func Release(obj uintptr) {
	if obj != 0 {
		Call(obj, 2)
	}
}

func Query(obj uintptr, iid *GUID) (uintptr, bool) {
	var out uintptr
	hr := Call(obj, 0, uintptr(unsafe.Pointer(iid)), uintptr(unsafe.Pointer(&out)))
	return out, !Failed(hr) && out != 0
}

func Create(clsid, iid *GUID) (uintptr, error) {
	var out uintptr
	hr := Proc(procCoCreateInstance, uintptr(unsafe.Pointer(clsid)), 0, clsctxAll, uintptr(unsafe.Pointer(iid)), uintptr(unsafe.Pointer(&out)))
	if err := Check("CoCreateInstance", hr); err != nil {
		return 0, err
	}
	return out, nil
}

func Free(p uintptr) {
	if p != 0 {
		Proc(procCoTaskMemFree, p)
	}
}
