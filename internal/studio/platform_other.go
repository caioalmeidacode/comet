//go:build !windows

package studio

import (
	"errors"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
)

const HotkeyLabel = "Ctrl+Shift+G"

var errNoCapture = errors.New("a captura de tela só existe no Windows")

func defaultOutputDir() string {
	home, _ := os.UserHomeDir()
	return filepath.Join(home, "Pictures", "Looking Glass")
}

func AcquireSingleInstance() bool { return true }

func StartCapture(bool) error { return errNoCapture }

func StartShot(bool, string) error { return errNoCapture }

func ApplySettings(Settings) {}

func OpenPrintScreenSettings() {}

func ChooseFolder(initial string) (string, bool) { return "", false }

func CopyFileToClipboard(string) error { return errNoCapture }

func notify(title, text string) { fmt.Println(title + ": " + text) }

func opener() string {
	if runtime.GOOS == "darwin" {
		return "open"
	}
	return "xdg-open"
}

func OpenFolder(dir string) { exec.Command(opener(), dir).Start() }

func RevealFile(path string) { OpenFolder(filepath.Dir(path)) }

func OpenWindow(root, url string) { exec.Command(opener(), url).Start() }

func Fatal(msg string) {
	fmt.Fprintln(os.Stderr, msg)
	os.Exit(1)
}

func RunPlatform(open, quit func()) {
	fmt.Println("Looking Glass rodando; a gravação de tela só existe no Windows.")
	select {}
}
