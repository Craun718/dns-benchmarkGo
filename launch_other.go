//go:build !windows

package main

import "os/exec"

func launchedByExplorer() bool { return false }

func configureDesktopChild(*exec.Cmd) {}
