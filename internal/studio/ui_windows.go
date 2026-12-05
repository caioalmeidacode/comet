//go:build windows

package studio

import (
	"errors"
	"os"
	"runtime"
	"sync"
	"sync/atomic"
	"syscall"
	"time"
	"unsafe"
)

const (
	HotkeyLabel  = "Ctrl+Shift+G"
	hotkeyID     = 1
	menuCapture  = 1
	menuOpen     = 2
	menuFolder   = 3
	menuQuit     = 4
	menuCancel   = 5
	menuShot     = 6
	vkG          = 0x47
	pingInterval = 2 * time.Second
	hangLimit    = 20 * time.Second
)

var (
	mainHwnd   uintptr
	uiCalls    = make(chan func(), 256)
	lastPong   atomic.Int64
	trayMu     sync.Mutex
	trayAdded  bool
	taskbarMsg uintptr
	openUI     func()
	quitApp    func()
	mainProcCB = syscall.NewCallback(mainWndProc)
)

func onUI(f func()) {
	select {
	case uiCalls <- f:
	default:
		return
	}
	if mainHwnd != 0 {
		procPostMessageW.Call(mainHwnd, wmCall, 0, 0)
	}
}

func guard(where string) {
	if r := recover(); r != nil {
		closeSession()
		notify("Looking Glass", "Algo deu errado em "+where+". A gravação foi encerrada com segurança.")
	}
}

func RunPlatform(open, quit func()) {
	openUI, quitApp = open, quit
	runtime.LockOSThread()
	procSetProcessDpiAwarenessCtx.Call(^uintptr(3))
	registerClass("LookingGlassMain", mainProcCB, 0)
	registerPickerClass()
	registerSessionClasses()
	mainHwnd, _, _ = procCreateWindowExW.Call(0, ptrOf(utf16Ptr("LookingGlassMain")), ptrOf(utf16Ptr("Looking Glass")), 0, 0, 0, 0, 0, 0, 0, moduleHandle(), 0)
	if mainHwnd == 0 {
		Fatal("Não foi possível iniciar a interface nativa do Looking Glass.")
	}
	taskbarMsg, _, _ = procRegisterWindowMessageW.Call(ptrOf(utf16Ptr("TaskbarCreated")))
	if r, _, _ := procRegisterHotKey.Call(mainHwnd, hotkeyID, modControl|modShift|modNoRepeat, vkG); r == 0 {
		notify("Atalho indisponível", HotkeyLabel+" já está em uso por outro programa. Use o botão Nova gravação.")
	}
	addTray()
	setPrintHook(Default.Store.Get().PrintKey)
	lastPong.Store(time.Now().UnixNano())
	go watchdog()
	procPostMessageW.Call(mainHwnd, wmCall, 0, 0)
	var m msgT
	for {
		r, _, _ := procGetMessageW.Call(ptrOf(&m), 0, 0, 0)
		if int32(r) <= 0 {
			return
		}
		procTranslateMessage.Call(ptrOf(&m))
		procDispatchMessageW.Call(ptrOf(&m))
	}
}

func watchdog() {
	for {
		time.Sleep(pingInterval)
		procPostMessageW.Call(mainHwnd, wmNull, 0, 0)
		onUI(func() { lastPong.Store(time.Now().UnixNano()) })
		if sessionActive() && time.Since(time.Unix(0, lastPong.Load())) > hangLimit {
			quitApp()
			os.Exit(3)
		}
	}
}

func drainUI() {
	for {
		select {
		case f := <-uiCalls:
			func() {
				defer guard("a interface")
				f()
			}()
		default:
			return
		}
	}
}

func mainWndProc(hwnd, msg, wParam, lParam uintptr) uintptr {
	switch {
	case msg == wmCall:
		drainUI()
		return 0
	case msg == wmHotkey && wParam == hotkeyID:
		hotkeyPressed()
		return 0
	case msg == wmTray:
		switch uint32(lParam) & 0xFFFF {
		case wmLButtonUp:
			go openUI()
		case wmRButtonUp, wmContextMenu:
			trayMenu(hwnd)
		}
		return 0
	case msg == taskbarMsg && taskbarMsg != 0:
		trayMu.Lock()
		trayAdded = false
		trayMu.Unlock()
		addTray()
		return 0
	}
	r, _, _ := procDefWindowProcW.Call(hwnd, msg, wParam, lParam)
	return r
}

func hotkeyPressed() {
	if s := currentSession(); s != nil {
		s.toggleRecord("")
		return
	}
	beginCapture(false)
}

var errCaptureBusy = errors.New("Já existe uma gravação em andamento.")

func StartCapture(fromUI bool) error {
	res := make(chan error, 1)
	onUI(func() { res <- beginCapture(fromUI) })
	select {
	case err := <-res:
		return err
	case <-time.After(3 * time.Second):
		return errCaptureBusy
	}
}

func beginCapture(fromUI bool) error {
	if sessionActive() || pickerActive() {
		return errCaptureBusy
	}
	delay := time.Duration(Default.Store.Get().Delay) * time.Second
	minimized := false
	if fromUI {
		minimized = minimizeAppWindows()
	}
	Default.setCapture(CaptureState{Phase: "picking"})
	go func() {
		time.Sleep(max(delay, 280*time.Millisecond))
		onUI(func() { openPicker(minimized, false) })
	}()
	return nil
}

func trayData() notifyIconData {
	d := notifyIconData{hWnd: mainHwnd, uID: 1, uCallbackMessage: wmTray}
	d.cbSize = uint32(unsafe.Sizeof(d))
	return d
}

func addTray() {
	trayMu.Lock()
	defer trayMu.Unlock()
	if trayAdded {
		return
	}
	d := trayData()
	d.uFlags = nifMessage | nifIcon | nifTip
	d.hIcon = appIcon(metric(smCxSmIcon), metric(smCySmIcon))
	copyUTF16(d.szTip[:], "Looking Glass — "+HotkeyLabel+" grava, Print Screen captura")
	if r, _, _ := procShellNotifyIconW.Call(nimAdd, ptrOf(&d)); r != 0 {
		trayAdded = true
	}
}

func removeTray() {
	trayMu.Lock()
	defer trayMu.Unlock()
	if trayAdded {
		d := trayData()
		procShellNotifyIconW.Call(nimDelete, ptrOf(&d))
		trayAdded = false
	}
}

func notify(title, text string) {
	onUI(func() {
		trayMu.Lock()
		defer trayMu.Unlock()
		if !trayAdded {
			return
		}
		d := trayData()
		d.uFlags = nifInfo
		d.dwInfoFlags = niifInfo
		copyUTF16(d.szInfoTitle[:], title)
		copyUTF16(d.szInfo[:], text)
		procShellNotifyIconW.Call(nimModify, ptrOf(&d))
	})
}

func trayMenu(hwnd uintptr) {
	m, _, _ := procCreatePopupMenu.Call()
	if m == 0 {
		return
	}
	defer procDestroyMenu.Call(m)
	busy := sessionActive()
	if busy {
		procAppendMenuW.Call(m, mfString, menuCancel, ptrOf(utf16Ptr("Cancelar gravação")))
	} else {
		procAppendMenuW.Call(m, mfString, menuCapture, ptrOf(utf16Ptr("Nova gravação\t"+HotkeyLabel)))
		procAppendMenuW.Call(m, mfString, menuShot, ptrOf(utf16Ptr("Print\tPrint Screen")))
	}
	procAppendMenuW.Call(m, mfString, menuOpen, ptrOf(utf16Ptr("Abrir Looking Glass")))
	procAppendMenuW.Call(m, mfString, menuFolder, ptrOf(utf16Ptr("Abrir pasta dos arquivos")))
	procAppendMenuW.Call(m, mfSeparator, 0, 0)
	procAppendMenuW.Call(m, mfString, menuQuit, ptrOf(utf16Ptr("Sair")))
	pt := cursorPos()
	procSetForegroundWindow.Call(hwnd)
	cmd, _, _ := procTrackPopupMenu.Call(m, tpmReturnCmd|tpmRightButton|tpmBottomAlign, uintptr(pt.x), uintptr(pt.y), 0, hwnd, 0)
	procPostMessageW.Call(hwnd, wmNull, 0, 0)
	switch cmd {
	case menuCapture:
		beginCapture(false)
	case menuCancel:
		closeSession()
	case menuShot:
		beginShot(false, "")
	case menuOpen:
		go openUI()
	case menuFolder:
		dir := Default.Store.Get().OutputDir
		os.MkdirAll(dir, 0o755)
		OpenFolder(dir)
	case menuQuit:
		setPrintHook(false)
		closeSession()
		removeTray()
		quitApp()
		os.Exit(0)
	}
}
