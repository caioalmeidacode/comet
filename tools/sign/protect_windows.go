package main

import (
	"syscall"
	"unsafe"
)

const uiForbidden = 0x1

type blob struct {
	size uint32
	data *byte
}

var (
	crypt32     = syscall.NewLazyDLL("crypt32.dll")
	kernel32    = syscall.NewLazyDLL("kernel32.dll")
	protectData = crypt32.NewProc("CryptProtectData")
	revealData  = crypt32.NewProc("CryptUnprotectData")
	localFree   = kernel32.NewProc("LocalFree")
)

func protect(plain []byte) ([]byte, error) { return dataProtection(protectData, plain) }

func unprotect(sealed []byte) ([]byte, error) { return dataProtection(revealData, sealed) }

func dataProtection(proc *syscall.LazyProc, in []byte) ([]byte, error) {
	if len(in) == 0 {
		return nil, syscall.EINVAL
	}
	source, result := blob{uint32(len(in)), &in[0]}, blob{}
	ok, _, err := proc.Call(uintptr(unsafe.Pointer(&source)), 0, 0, 0, 0, uiForbidden, uintptr(unsafe.Pointer(&result)))
	if ok == 0 {
		return nil, err
	}
	defer localFree.Call(uintptr(unsafe.Pointer(result.data)))
	return append([]byte{}, unsafe.Slice(result.data, result.size)...), nil
}
