//go:build windows

package studio

import (
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"sync"
	"syscall"
	"time"
	"unsafe"
)

const (
	windowTitle  = "Comet"
	browserClass = "Chrome_WidgetWin_1"
)

var (
	instanceMutex  uintptr
	folderPictures = [16]byte{0x30, 0x81, 0xE2, 0x33, 0x1E, 0x4E, 0x76, 0x46, 0x83, 0x5A, 0x98, 0x39, 0x5C, 0x3B, 0xC3, 0xBB}
	findWindowCB   = syscall.NewCallback(findWindowProc)
	foundWindows   []uintptr
	findMu         sync.Mutex
	minimizedByUs  []uintptr
)

func knownFolder(id *[16]byte) string {
	var p uintptr
	if r, _, _ := procSHGetKnownFolderPath.Call(ptrOf(id), 0, 0, ptrOf(&p)); r == 0 && p != 0 {
		defer procCoTaskMemFree.Call(p)
		return syscall.UTF16ToString(unsafe.Slice((*uint16)(unsafe.Pointer(p)), 32768))
	}
	return ""
}

func defaultOutputDir() string {
	if p := knownFolder(&folderPictures); p != "" {
		return filepath.Join(p, "Comet")
	}
	return filepath.Join(os.Getenv("USERPROFILE"), "Pictures", "Comet")
}

func AcquireSingleInstance() bool {
	h, _, err := procCreateMutexW.Call(0, 0, ptrOf(utf16Ptr(`Local\CometApp`)))
	if h == 0 {
		return true
	}
	instanceMutex = h
	return err != syscall.Errno(errorAlreadyExists)
}

func hideConsole(cmd *exec.Cmd) {
	cmd.SysProcAttr = &syscall.SysProcAttr{CreationFlags: 0x08000000}
}

func OpenFolder(dir string) {
	exec.Command("explorer", dir).Start()
}

func RevealFile(path string) {
	cmd := exec.Command("explorer")
	cmd.SysProcAttr = &syscall.SysProcAttr{CmdLine: `explorer /select,"` + path + `"`}
	cmd.Start()
}

func ChooseFolder(initial string) (string, bool) {
	result := make(chan string, 1)
	go func() {
		runtime.LockOSThread()
		defer runtime.UnlockOSThread()
		procCoInitializeEx.Call(0, 0x2)
		owner := uintptr(0)
		if ws := appWindows(); len(ws) > 0 {
			owner = ws[0]
		}
		name := make([]uint16, 260)
		bi := browseInfoW{owner: owner, displayName: &name[0], title: utf16Ptr("Pasta onde os GIFs serão salvos"), flags: 0x1 | 0x40}
		pidl, _, _ := procSHBrowseForFolderW.Call(ptrOf(&bi))
		if pidl == 0 {
			result <- ""
			return
		}
		defer procCoTaskMemFree.Call(pidl)
		buf := make([]uint16, 32768)
		if r, _, _ := procSHGetPathFromIDListW.Call(pidl, ptrOf(&buf[0])); r == 0 {
			result <- ""
			return
		}
		result <- syscall.UTF16ToString(buf)
	}()
	dir := <-result
	return dir, dir != ""
}

func windowText(proc *syscall.LazyProc, hwnd uintptr) string {
	buf := make([]uint16, 256)
	n, _, _ := proc.Call(hwnd, ptrOf(&buf[0]), 256)
	return syscall.UTF16ToString(buf[:n])
}

func findWindowProc(hwnd, _ uintptr) uintptr {
	if v, _, _ := procIsWindowVisible.Call(hwnd); v == 0 {
		return 1
	}
	if windowText(procGetClassNameW, hwnd) == browserClass && windowText(procGetWindowTextW, hwnd) == windowTitle {
		foundWindows = append(foundWindows, hwnd)
	}
	return 1
}

func appWindows() []uintptr {
	findMu.Lock()
	defer findMu.Unlock()
	foundWindows = nil
	procEnumWindows.Call(findWindowCB, 0)
	return append([]uintptr(nil), foundWindows...)
}

func minimizeAppWindows() bool {
	ws := appWindows()
	minimizedByUs = nil
	for _, w := range ws {
		if ic, _, _ := procIsIconic.Call(w); ic == 0 {
			procShowWindow.Call(w, swMinimize)
			minimizedByUs = append(minimizedByUs, w)
		}
	}
	return len(minimizedByUs) > 0
}

func restoreAppWindows() {
	for _, w := range minimizedByUs {
		procShowWindow.Call(w, swRestore)
		procSetForegroundWindow.Call(w)
	}
	minimizedByUs = nil
}

func focusExisting() bool {
	ws := appWindows()
	if len(ws) == 0 {
		return false
	}
	if ic, _, _ := procIsIconic.Call(ws[0]); ic != 0 {
		procShowWindow.Call(ws[0], swRestore)
	}
	procSetForegroundWindow.Call(ws[0])
	return true
}

func findAppBrowser() string {
	var cands []string
	for _, env := range []string{"ProgramFiles(x86)", "ProgramFiles", "LocalAppData"} {
		if base := os.Getenv(env); base != "" {
			cands = append(cands, filepath.Join(base, "Microsoft", "Edge", "Application", "msedge.exe"))
		}
	}
	for _, env := range []string{"ProgramFiles", "ProgramFiles(x86)", "LocalAppData"} {
		if base := os.Getenv(env); base != "" {
			cands = append(cands,
				filepath.Join(base, "Google", "Chrome", "Application", "chrome.exe"),
				filepath.Join(base, "BraveSoftware", "Brave-Browser", "Application", "brave.exe"))
		}
	}
	for _, c := range cands {
		if _, err := os.Stat(c); err == nil {
			return c
		}
	}
	return ""
}

func OpenWindow(root, url string) {
	if focusExisting() {
		return
	}
	browser := findAppBrowser()
	if browser == "" {
		cmd := exec.Command("rundll32", "url.dll,FileProtocolHandler", url)
		hideConsole(cmd)
		cmd.Start()
		return
	}
	exec.Command(browser,
		"--app="+url,
		"--user-data-dir="+filepath.Join(root, "webview"),
		"--window-size=1240,840",
		"--no-first-run",
		"--no-default-browser-check",
		"--disable-features=Translate,msEdgeSidebarV2,msHubApps,msUndersideButton",
		"--disable-sync",
		"--disable-extensions",
	).Start()
	startWindowWatch()
}

var windowWatch sync.Once

func startWindowWatch() { windowWatch.Do(func() { go fixWindowIcons() }) }

func fixWindowIcons() {
	big := appIcon(metric(smCxIcon), metric(smCyIcon))
	small := appIcon(metric(smCxSmIcon), metric(smCySmIcon))
	for i := 0; ; i++ {
		for _, hwnd := range appWindows() {
			tagWindow(hwnd)
			if big == 0 {
				continue
			}
			if cur, _, _ := procSendMessageW.Call(hwnd, wmGetIcon, iconBig, 0); cur != big {
				procSendMessageW.Call(hwnd, wmSetIcon, iconBig, big)
				procSendMessageW.Call(hwnd, wmSetIcon, iconSmall, small)
			}
		}
		if i < 100 {
			time.Sleep(50 * time.Millisecond)
		} else {
			time.Sleep(time.Second)
		}
	}
}

func Fatal(msg string) {
	procMessageBoxW.Call(0, ptrOf(utf16Ptr(msg)), ptrOf(utf16Ptr("Comet")), 0x10)
	os.Exit(1)
}
