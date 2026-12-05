//go:build windows

package studio

import (
	"syscall"
	"unsafe"
)

var (
	user32   = syscall.NewLazyDLL("user32.dll")
	kernel32 = syscall.NewLazyDLL("kernel32.dll")
	gdi32    = syscall.NewLazyDLL("gdi32.dll")
	shell32  = syscall.NewLazyDLL("shell32.dll")
	ole32    = syscall.NewLazyDLL("ole32.dll")
	dwmapi   = syscall.NewLazyDLL("dwmapi.dll")

	procRegisterClassExW           = user32.NewProc("RegisterClassExW")
	procCreateWindowExW            = user32.NewProc("CreateWindowExW")
	procDestroyWindow              = user32.NewProc("DestroyWindow")
	procDefWindowProcW             = user32.NewProc("DefWindowProcW")
	procGetMessageW                = user32.NewProc("GetMessageW")
	procTranslateMessage           = user32.NewProc("TranslateMessage")
	procDispatchMessageW           = user32.NewProc("DispatchMessageW")
	procPostMessageW               = user32.NewProc("PostMessageW")
	procSendMessageW               = user32.NewProc("SendMessageW")
	procShowWindow                 = user32.NewProc("ShowWindow")
	procSetWindowPos               = user32.NewProc("SetWindowPos")
	procInvalidateRect             = user32.NewProc("InvalidateRect")
	procBeginPaint                 = user32.NewProc("BeginPaint")
	procEndPaint                   = user32.NewProc("EndPaint")
	procGetDC                      = user32.NewProc("GetDC")
	procReleaseDC                  = user32.NewProc("ReleaseDC")
	procSetCapture                 = user32.NewProc("SetCapture")
	procReleaseCapture             = user32.NewProc("ReleaseCapture")
	procSetForegroundWindow        = user32.NewProc("SetForegroundWindow")
	procSetFocus                   = user32.NewProc("SetFocus")
	procLoadCursorW                = user32.NewProc("LoadCursorW")
	procGetCursorPos               = user32.NewProc("GetCursorPos")
	procGetCursorInfo              = user32.NewProc("GetCursorInfo")
	procGetIconInfo                = user32.NewProc("GetIconInfo")
	procDrawIconEx                 = user32.NewProc("DrawIconEx")
	procGetSystemMetrics           = user32.NewProc("GetSystemMetrics")
	procSetWindowRgn               = user32.NewProc("SetWindowRgn")
	procSetLayeredWindowAttributes = user32.NewProc("SetLayeredWindowAttributes")
	procSetWindowDisplayAffinity   = user32.NewProc("SetWindowDisplayAffinity")
	procRegisterHotKey             = user32.NewProc("RegisterHotKey")
	procSetTimer                   = user32.NewProc("SetTimer")
	procKillTimer                  = user32.NewProc("KillTimer")
	procEnumWindows                = user32.NewProc("EnumWindows")
	procIsWindowVisible            = user32.NewProc("IsWindowVisible")
	procIsIconic                   = user32.NewProc("IsIconic")
	procGetWindowTextW             = user32.NewProc("GetWindowTextW")
	procGetClassNameW              = user32.NewProc("GetClassNameW")
	procGetWindowThreadProcessId   = user32.NewProc("GetWindowThreadProcessId")
	procTrackMouseEvent            = user32.NewProc("TrackMouseEvent")
	procCreatePopupMenu            = user32.NewProc("CreatePopupMenu")
	procAppendMenuW                = user32.NewProc("AppendMenuW")
	procTrackPopupMenu             = user32.NewProc("TrackPopupMenu")
	procDestroyMenu                = user32.NewProc("DestroyMenu")
	procLoadImageW                 = user32.NewProc("LoadImageW")
	procMessageBoxW                = user32.NewProc("MessageBoxW")
	procRegisterWindowMessageW     = user32.NewProc("RegisterWindowMessageW")
	procFillRect                   = user32.NewProc("FillRect")
	procDrawTextW                  = user32.NewProc("DrawTextW")
	procOpenClipboard              = user32.NewProc("OpenClipboard")
	procCloseClipboard             = user32.NewProc("CloseClipboard")
	procEmptyClipboard             = user32.NewProc("EmptyClipboard")
	procSetClipboardData           = user32.NewProc("SetClipboardData")
	procGetDpiForSystem            = user32.NewProc("GetDpiForSystem")
	procSetProcessDpiAwarenessCtx  = user32.NewProc("SetProcessDpiAwarenessContext")
	procSetWindowsHookExW          = user32.NewProc("SetWindowsHookExW")
	procUnhookWindowsHookEx        = user32.NewProc("UnhookWindowsHookEx")
	procCallNextHookEx             = user32.NewProc("CallNextHookEx")
	procGetAsyncKeyState           = user32.NewProc("GetAsyncKeyState")
	procGetForegroundWindow        = user32.NewProc("GetForegroundWindow")
	procRegisterClipboardFormatW   = user32.NewProc("RegisterClipboardFormatW")
	procGetAncestor                = user32.NewProc("GetAncestor")

	procGetModuleHandleW    = kernel32.NewProc("GetModuleHandleW")
	procCreateMutexW        = kernel32.NewProc("CreateMutexW")
	procGlobalAlloc         = kernel32.NewProc("GlobalAlloc")
	procGlobalLock          = kernel32.NewProc("GlobalLock")
	procGlobalUnlock        = kernel32.NewProc("GlobalUnlock")
	procGlobalFree          = kernel32.NewProc("GlobalFree")
	procGetCurrentProcessId = kernel32.NewProc("GetCurrentProcessId")

	procCreateCompatibleDC = gdi32.NewProc("CreateCompatibleDC")
	procDeleteDC           = gdi32.NewProc("DeleteDC")
	procCreateDIBSection   = gdi32.NewProc("CreateDIBSection")
	procSelectObject       = gdi32.NewProc("SelectObject")
	procDeleteObject       = gdi32.NewProc("DeleteObject")
	procBitBlt             = gdi32.NewProc("BitBlt")
	procStretchBlt         = gdi32.NewProc("StretchBlt")
	procSetStretchBltMode  = gdi32.NewProc("SetStretchBltMode")
	procSetBrushOrgEx      = gdi32.NewProc("SetBrushOrgEx")
	procCreateSolidBrush   = gdi32.NewProc("CreateSolidBrush")
	procCreatePen          = gdi32.NewProc("CreatePen")
	procCreateFontW        = gdi32.NewProc("CreateFontW")
	procSetBkMode          = gdi32.NewProc("SetBkMode")
	procSetTextColor       = gdi32.NewProc("SetTextColor")
	procRoundRect          = gdi32.NewProc("RoundRect")
	procMoveToEx           = gdi32.NewProc("MoveToEx")
	procLineTo             = gdi32.NewProc("LineTo")
	procEllipse            = gdi32.NewProc("Ellipse")
	procCreateRectRgn      = gdi32.NewProc("CreateRectRgn")
	procCreateRoundRectRgn = gdi32.NewProc("CreateRoundRectRgn")
	procCombineRgn         = gdi32.NewProc("CombineRgn")
	procGetTextExtentPoint = gdi32.NewProc("GetTextExtentPoint32W")

	procShellNotifyIconW      = shell32.NewProc("Shell_NotifyIconW")
	procSHGetKnownFolderPath  = shell32.NewProc("SHGetKnownFolderPath")
	procSHBrowseForFolderW    = shell32.NewProc("SHBrowseForFolderW")
	procSHGetPathFromIDListW  = shell32.NewProc("SHGetPathFromIDListW")
	procCoTaskMemFree         = ole32.NewProc("CoTaskMemFree")
	procCoInitializeEx        = ole32.NewProc("CoInitializeEx")
	procDwmGetWindowAttribute = dwmapi.NewProc("DwmGetWindowAttribute")
)

const (
	wsPopup         = 0x80000000
	wsExTopmost     = 0x00000008
	wsExToolWindow  = 0x00000080
	wsExLayered     = 0x00080000
	wsExTransparent = 0x00000020
	wsExNoActivate  = 0x08000000

	swShow        = 5
	swShowNA      = 8
	swMinimize    = 6
	swRestore     = 9
	hwndTopmost   = ^uintptr(0)
	swpNoActivate = 0x0010

	wmPaint       = 0x000F
	wmEraseBkgnd  = 0x0014
	wmKeyDown     = 0x0100
	wmKeyUp       = 0x0101
	wmSysKeyDown  = 0x0104
	wmSysKeyUp    = 0x0105
	wmTimer       = 0x0113
	wmMouseMove   = 0x0200
	wmLButtonDown = 0x0201
	wmLButtonUp   = 0x0202
	wmRButtonDown = 0x0204
	wmRButtonUp   = 0x0205
	wmMouseLeave  = 0x02A3
	wmNCHitTest   = 0x0084
	wmHotkey      = 0x0312
	wmContextMenu = 0x007B
	wmNull        = 0x0000
	wmApp         = 0x8000
	wmCall        = wmApp + 1
	wmTray        = wmApp + 2

	htCaption = 2
	htClient  = 1

	vkEscape   = 0x1B
	vkReturn   = 0x0D
	vkSpace    = 0x20
	vkSnapshot = 0x2C
	vkControl  = 0x11
	vkShift    = 0x10

	modControl  = 0x0002
	modShift    = 0x0004
	modNoRepeat = 0x4000

	halftone      = 4
	srcCopy       = 0x00CC0020
	captureBlt    = 0x40000000
	transparentBk = 1
	psSolid       = 0
	rgnDiff       = 4

	diNormal              = 0x0003
	cursorShowing         = 0x00000001
	wdaExcludeFromCapture = 0x00000011

	dtLeft       = 0x0000
	dtCenter     = 0x0001
	dtVCenter    = 0x0004
	dtSingleLine = 0x0020
	dtNoPrefix   = 0x0800

	smXVirtualScreen  = 76
	smYVirtualScreen  = 77
	smCxVirtualScreen = 78
	smCyVirtualScreen = 79
	smCxSmIcon        = 49
	smCySmIcon        = 50
	smCxIcon          = 11
	smCyIcon          = 12

	idcCross = 32515
	idcArrow = 32512

	nimAdd     = 0
	nimModify  = 1
	nimDelete  = 2
	nifMessage = 0x01
	nifIcon    = 0x02
	nifTip     = 0x04
	nifInfo    = 0x10
	niifInfo   = 0x01

	mfString       = 0x0000
	mfSeparator    = 0x0800
	tpmReturnCmd   = 0x0100
	tpmRightButton = 0x0002
	tpmBottomAlign = 0x0020

	imageIcon = 1
	lrShared  = 0x8000

	gmemMoveable = 0x0002
	cfHDROP      = 15
	cfDIB        = 8

	tmeLeave = 0x00000002

	dwmwaExtendedFrameBounds = 9
	dwmwaCloaked             = 14

	errorAlreadyExists = 183
	wmSetIcon          = 0x0080
	wmGetIcon          = 0x007F
	iconSmall          = 0
	iconBig            = 1
)

type msgT struct {
	hwnd     uintptr
	message  uint32
	wParam   uintptr
	lParam   uintptr
	time     uint32
	pt       point
	lPrivate uint32
}

type point struct{ x, y int32 }

type rect struct{ left, top, right, bottom int32 }

func (r rect) w() int32 { return r.right - r.left }

func (r rect) h() int32 { return r.bottom - r.top }

type wndClassExW struct {
	cbSize        uint32
	style         uint32
	lpfnWndProc   uintptr
	cbClsExtra    int32
	cbWndExtra    int32
	hInstance     uintptr
	hIcon         uintptr
	hCursor       uintptr
	hbrBackground uintptr
	lpszMenuName  *uint16
	lpszClassName *uint16
	hIconSm       uintptr
}

type paintStruct struct {
	hdc         uintptr
	erase       int32
	rcPaint     rect
	restore     int32
	incUpdate   int32
	rgbReserved [32]byte
}

type bitmapInfoHeader struct {
	size          uint32
	width         int32
	height        int32
	planes        uint16
	bitCount      uint16
	compression   uint32
	sizeImage     uint32
	xPelsPerMeter int32
	yPelsPerMeter int32
	clrUsed       uint32
	clrImportant  uint32
}

type cursorInfo struct {
	cbSize  uint32
	flags   uint32
	hCursor uintptr
	pt      point
}

type iconInfo struct {
	fIcon    int32
	xHotspot uint32
	yHotspot uint32
	hbmMask  uintptr
	hbmColor uintptr
}

type trackMouseEvent struct {
	cbSize    uint32
	flags     uint32
	hwnd      uintptr
	hoverTime uint32
}

type notifyIconData struct {
	cbSize           uint32
	hWnd             uintptr
	uID              uint32
	uFlags           uint32
	uCallbackMessage uint32
	hIcon            uintptr
	szTip            [128]uint16
	dwState          uint32
	dwStateMask      uint32
	szInfo           [256]uint16
	uVersion         uint32
	szInfoTitle      [64]uint16
	dwInfoFlags      uint32
	guidItem         [16]byte
	hBalloonIcon     uintptr
}

type browseInfoW struct {
	owner       uintptr
	root        uintptr
	displayName *uint16
	title       *uint16
	flags       uint32
	callback    uintptr
	lParam      uintptr
	image       int32
}

func ptrOf[T any](v *T) uintptr { return uintptr(unsafe.Pointer(v)) }

func utf16Ptr(s string) *uint16 {
	p, _ := syscall.UTF16PtrFromString(s)
	return p
}

func copyUTF16(dst []uint16, s string) {
	u, _ := syscall.UTF16FromString(s)
	if len(u) > len(dst) {
		u = append(u[:len(dst)-1], 0)
	}
	copy(dst, u)
}

func moduleHandle() uintptr {
	h, _, _ := procGetModuleHandleW.Call(0)
	return h
}

func metric(i uintptr) int32 {
	v, _, _ := procGetSystemMetrics.Call(i)
	return int32(v)
}

func rgbColor(r, g, b uint8) uintptr { return uintptr(r) | uintptr(g)<<8 | uintptr(b)<<16 }

func loword(v uintptr) int32 { return int32(int16(v & 0xFFFF)) }

func hiword(v uintptr) int32 { return int32(int16((v >> 16) & 0xFFFF)) }

func registerClass(name string, proc uintptr, cursor uintptr) {
	wc := wndClassExW{lpfnWndProc: proc, hInstance: moduleHandle(), lpszClassName: utf16Ptr(name), hCursor: cursor}
	wc.cbSize = uint32(unsafe.Sizeof(wc))
	procRegisterClassExW.Call(ptrOf(&wc))
}

func createWindow(exStyle uintptr, class string, x, y, w, h int32) uintptr {
	hwnd, _, _ := procCreateWindowExW.Call(exStyle, ptrOf(utf16Ptr(class)), ptrOf(utf16Ptr("Looking Glass")), wsPopup,
		uintptr(x), uintptr(y), uintptr(w), uintptr(h), 0, 0, moduleHandle(), 0)
	return hwnd
}

func loadCursor(id uintptr) uintptr {
	c, _, _ := procLoadCursorW.Call(0, id)
	return c
}

func appIcon(w, h int32) uintptr {
	ic, _, _ := procLoadImageW.Call(moduleHandle(), 1, imageIcon, uintptr(w), uintptr(h), lrShared)
	return ic
}

func cursorPos() point {
	var p point
	procGetCursorPos.Call(ptrOf(&p))
	return p
}

func virtualScreen() rect {
	x, y := metric(smXVirtualScreen), metric(smYVirtualScreen)
	return rect{x, y, x + metric(smCxVirtualScreen), y + metric(smCyVirtualScreen)}
}

func excludeFromCapture(hwnd uintptr) {
	procSetWindowDisplayAffinity.Call(hwnd, wdaExcludeFromCapture)
}

func dpiScale() float64 {
	d, _, _ := procGetDpiForSystem.Call()
	if d == 0 {
		return 1
	}
	return float64(d) / 96
}
