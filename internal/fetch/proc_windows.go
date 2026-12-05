//go:build windows

package fetch

import (
	"os/exec"
	"syscall"
)

const (
	exeSuffix = ".exe"
	supported = true
)

func hide(cmd *exec.Cmd) {
	cmd.SysProcAttr = &syscall.SysProcAttr{CreationFlags: 0x08000000}
}
