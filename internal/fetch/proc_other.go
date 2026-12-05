//go:build !windows

package fetch

import "os/exec"

const (
	exeSuffix = ""
	supported = false
)

func hide(*exec.Cmd) {}
