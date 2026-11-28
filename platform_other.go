//go:build !windows

package main

import (
	"errors"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
)

const hotkeyLabel = "Ctrl+Shift+G"

var errNoCapture = errors.New("a gravação de tela só existe no Windows")

func defaultOutputDir() string {
	home, _ := os.UserHomeDir()
	return filepath.Join(home, "Pictures", "Cyclicus")
}

func acquireSingleInstance() bool                { return true }
func startCapture(bool) error                    { return errNoCapture }
func chooseFolder(initial string) (string, bool) { return "", false }
func copyFileToClipboard(string) error           { return errNoCapture }
func notify(title, text string)                  { fmt.Println(title + ": " + text) }

func opener() string {
	if runtime.GOOS == "darwin" {
		return "open"
	}
	return "xdg-open"
}

func openFolder(dir string)       { exec.Command(opener(), dir).Start() }
func revealFile(path string)      { openFolder(filepath.Dir(path)) }
func openWindow(root, url string) { exec.Command(opener(), url).Start() }

func fatal(msg string) {
	fmt.Fprintln(os.Stderr, msg)
	os.Exit(1)
}

func runPlatform(open, quit func()) {
	fmt.Println("Cyclicus rodando; a gravação de tela só existe no Windows.")
	select {}
}
