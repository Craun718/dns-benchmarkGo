//go:build !windows

package benchmark

import "os/exec"

func configureDesktopChild(*exec.Cmd) {}
