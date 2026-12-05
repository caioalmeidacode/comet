//go:build windows

package studio

import (
	"bytes"
	"encoding/binary"
	"errors"
	"image"
	"image/draw"
	_ "image/jpeg"
	"image/png"
	"os"
	"os/exec"
	"strings"
	"syscall"
	"time"
	"unsafe"

	"lookingglass/internal/events"
)

const (
	whKeyboardLL = 13
	llkhfAltDown = 0x20
	gaRoot       = 2
)

type kbdHook struct {
	vkCode    uint32
	scanCode  uint32
	flags     uint32
	time      uint32
	extraInfo uintptr
}

var (
	keyboardCB = syscall.NewCallback(keyboardProc)
	hookHandle uintptr
	printDown  bool
	pngFormat  uintptr
)

func canvasImage(c *canvas, r rect) *image.RGBA {
	img := image.NewRGBA(image.Rect(0, 0, int(r.w()), int(r.h())))
	src := c.pixels()
	stride := int(c.w) * 4
	for y := 0; y < int(r.h()); y++ {
		row := src[(int(r.top)+y)*stride+int(r.left)*4:]
		out := img.Pix[y*img.Stride:]
		for x := 0; x < int(r.w()); x++ {
			out[x*4], out[x*4+1], out[x*4+2], out[x*4+3] = row[x*4+2], row[x*4+1], row[x*4], 255
		}
	}
	return img
}

func deliverShot(img *image.RGBA) {
	cfg := Default.Store.Get()
	go func() {
		var parts []string
		if cfg.ShotClipboard {
			if err := clipboardImage(img, ""); err == nil {
				parts = append(parts, "copiado")
			}
		}
		if cfg.ShotSave || !cfg.ShotClipboard {
			if it, err := Default.saveShot(img); err != nil {
				notify("Falha ao salvar o print", err.Error())
			} else {
				parts = append(parts, it.Name)
				events.Default.Emit("shot", it)
			}
		}
		if len(parts) > 0 {
			notify("Print", strings.Join(parts, " · "))
		}
	}()
}

func StartShot(fromUI bool, mode string) error {
	res := make(chan error, 1)
	onUI(func() { res <- beginShot(fromUI, mode) })
	select {
	case err := <-res:
		return err
	case <-time.After(3 * time.Second):
		return errCaptureBusy
	}
}

func beginShot(fromUI bool, mode string) error {
	if sessionActive() || pickerActive() {
		return errCaptureBusy
	}
	if mode == "window" {
		shotForeground()
		return nil
	}
	minimized := false
	if fromUI {
		minimized = minimizeAppWindows()
	}
	wait := 60 * time.Millisecond
	if minimized {
		wait = 320 * time.Millisecond
	}
	go func() {
		time.Sleep(wait)
		onUI(func() {
			if mode != "screen" {
				openPicker(minimized, true)
				return
			}
			shotScreens()
			if minimized {
				restoreAppWindows()
			}
		})
	}()
	return nil
}

func shotScreens() {
	vs := virtualScreen()
	c := grabScreen(vs)
	if c == nil {
		notify("Looking Glass", "Não foi possível capturar a tela.")
		return
	}
	img := canvasImage(c, rect{0, 0, vs.w(), vs.h()})
	c.free()
	deliverShot(img)
}

func shotForeground() {
	hwnd, _, _ := procGetForegroundWindow.Call()
	if hwnd != 0 {
		hwnd, _, _ = procGetAncestor.Call(hwnd, gaRoot)
	}
	var r rect
	if hwnd == 0 || func() bool {
		res, _, _ := procDwmGetWindowAttribute.Call(hwnd, dwmwaExtendedFrameBounds, ptrOf(&r), unsafe.Sizeof(r))
		return res != 0
	}() {
		shotScreens()
		return
	}
	r = clip(r, virtualScreen())
	if r.w() < 2 || r.h() < 2 {
		shotScreens()
		return
	}
	c := grabScreen(r)
	if c == nil {
		return
	}
	img := canvasImage(c, rect{0, 0, r.w(), r.h()})
	c.free()
	deliverShot(img)
}

func dibBytes(img *image.RGBA) []byte {
	w, h := img.Rect.Dx(), img.Rect.Dy()
	out := make([]byte, 40+w*h*4)
	binary.LittleEndian.PutUint32(out[0:], 40)
	binary.LittleEndian.PutUint32(out[4:], uint32(w))
	binary.LittleEndian.PutUint32(out[8:], uint32(h))
	binary.LittleEndian.PutUint16(out[12:], 1)
	binary.LittleEndian.PutUint16(out[14:], 32)
	binary.LittleEndian.PutUint32(out[20:], uint32(w*h*4))
	for y := 0; y < h; y++ {
		src := img.Pix[(h-1-y)*img.Stride:]
		dst := out[40+y*w*4:]
		for x := 0; x < w; x++ {
			dst[x*4], dst[x*4+1], dst[x*4+2], dst[x*4+3] = src[x*4+2], src[x*4+1], src[x*4], src[x*4+3]
		}
	}
	return out
}

func globalBytes(data []byte) uintptr {
	mem, _, _ := procGlobalAlloc.Call(gmemMoveable, uintptr(len(data)))
	if mem == 0 {
		return 0
	}
	p, _, _ := procGlobalLock.Call(mem)
	copy(unsafe.Slice((*byte)(unsafe.Pointer(p)), len(data)), data)
	procGlobalUnlock.Call(mem)
	return mem
}

func dropBytes(path string) []byte {
	u, _ := syscall.UTF16FromString(path)
	data := make([]byte, 20+len(u)*2+2)
	binary.LittleEndian.PutUint32(data[0:], 20)
	binary.LittleEndian.PutUint32(data[16:], 1)
	for i, v := range u {
		binary.LittleEndian.PutUint16(data[20+i*2:], v)
	}
	return data
}

func setClipboard(entries map[uintptr][]byte) error {
	done := make(chan error, 1)
	onUI(func() {
		opened := false
		for i := 0; i < 10 && !opened; i++ {
			r, _, _ := procOpenClipboard.Call(mainHwnd)
			opened = r != 0
			if !opened {
				time.Sleep(20 * time.Millisecond)
			}
		}
		if !opened {
			done <- errors.New("a área de transferência está ocupada")
			return
		}
		procEmptyClipboard.Call()
		ok := false
		for format, data := range entries {
			if format == 0 {
				continue
			}
			mem := globalBytes(data)
			if mem == 0 {
				continue
			}
			if r, _, _ := procSetClipboardData.Call(format, mem); r == 0 {
				procGlobalFree.Call(mem)
				continue
			}
			ok = true
		}
		procCloseClipboard.Call()
		if !ok {
			done <- errors.New("o Windows recusou a cópia")
			return
		}
		done <- nil
	})
	select {
	case err := <-done:
		return err
	case <-time.After(5 * time.Second):
		return errors.New("tempo esgotado")
	}
}

func clipboardImage(img *image.RGBA, path string) error {
	if pngFormat == 0 {
		pngFormat, _, _ = procRegisterClipboardFormatW.Call(ptrOf(utf16Ptr("PNG")))
	}
	var buf bytes.Buffer
	(&png.Encoder{CompressionLevel: png.BestSpeed}).Encode(&buf, img)
	entries := map[uintptr][]byte{cfDIB: dibBytes(img), pngFormat: buf.Bytes()}
	if path != "" {
		entries[cfHDROP] = dropBytes(path)
	}
	return setClipboard(entries)
}

func CopyFileToClipboard(path string) error {
	if TypeOf(path) == "image" {
		if f, err := os.Open(path); err == nil {
			src, _, derr := image.Decode(f)
			f.Close()
			if derr == nil {
				img := image.NewRGBA(image.Rect(0, 0, src.Bounds().Dx(), src.Bounds().Dy()))
				draw.Draw(img, img.Rect, src, src.Bounds().Min, draw.Src)
				return clipboardImage(img, path)
			}
		}
	}
	return setClipboard(map[uintptr][]byte{cfHDROP: dropBytes(path)})
}

func keyboardProc(code, wParam, lParam uintptr) uintptr {
	if int32(code) == 0 && lParam != 0 {
		kb := (*kbdHook)(unsafe.Pointer(lParam))
		if kb.vkCode == vkSnapshot {
			switch wParam {
			case wmKeyDown, wmSysKeyDown:
				if !printDown {
					printDown = true
					mode := ""
					if kb.flags&llkhfAltDown != 0 {
						mode = "window"
					} else if s, _, _ := procGetAsyncKeyState.Call(vkControl); s&0x8000 != 0 {
						mode = "screen"
					}
					onUI(func() { beginShot(false, mode) })
				}
			default:
				printDown = false
			}
			return 1
		}
	}
	r, _, _ := procCallNextHookEx.Call(0, code, wParam, lParam)
	return r
}

func setPrintHook(on bool) {
	if on && hookHandle == 0 {
		hookHandle, _, _ = procSetWindowsHookExW.Call(whKeyboardLL, keyboardCB, moduleHandle(), 0)
		if hookHandle == 0 {
			notify("Print Screen indisponível", "O Windows não deixou o Looking Glass usar a tecla Print Screen.")
		}
	} else if !on && hookHandle != 0 {
		procUnhookWindowsHookEx.Call(hookHandle)
		hookHandle = 0
	}
}

func ApplySettings(s Settings) {
	onUI(func() { setPrintHook(s.PrintKey) })
}

func OpenPrintScreenSettings() {
	exec.Command("explorer", "ms-settings:easeofaccess-keyboard").Start()
}
