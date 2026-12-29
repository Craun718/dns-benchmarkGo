package main

//go:generate go run github.com/tc-hib/go-winres@v0.3.3 make --in packaging/winres.json --arch amd64,arm64 --out desktop

import (
	"bufio"
	"errors"
	"fmt"
	"io"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"strings"
	"time"

	log "github.com/sirupsen/logrus"
)

const desktopReady = "dns-benchmarkGo: desktop ready"

func launch(args []string) error {
	switch {
	case len(args) > 0 && args[0] == "--desktop-stdin":
		if len(args) != 1 {
			return errors.New("unexpected desktop child arguments")
		}
		data, err := io.ReadAll(os.Stdin)
		if err != nil {
			return err
		}
		if err := validateResult(data, "stdin"); err != nil {
			return err
		}
		return runDesktop(string(data), os.Stdout)
	case len(args) > 0 && args[0] == "--gui":
		if len(args) > 2 || (len(args) == 2 && !strings.EqualFold(filepath.Ext(args[1]), ".json")) {
			return errors.New("usage: dns-benchmarkGo --gui [result.json]")
		}
		var result string
		if len(args) == 2 {
			var err error
			result, err = readResult(args[1])
			if err != nil {
				return err
			}
		}
		return runDesktop(result, nil)
	case len(args) == 0 && ((runtime.GOOS == "darwin" && os.Getenv("DNS_BENCHMARK_GUI") == "1") || launchedByExplorer()):
		return runDesktop("", nil)
	default:
		return run(args, os.Stdin)
	}
}

func viewAnalysis(result string) error {
	if err := launchAnalysisDesktop(result); err != nil {
		log.WithError(err).Warn("桌面分析界面启动失败，使用浏览器")
		return openAnalysis(result)
	}
	return nil
}

func launchAnalysisDesktop(result string) error {
	executable, err := os.Executable()
	if err != nil {
		return err
	}
	cmd := exec.Command(executable, "--desktop-stdin")
	cmd.Stdin = strings.NewReader(result)
	cmd.Stderr = os.Stderr
	configureDesktopChild(cmd)
	return waitForDesktop(cmd, 30*time.Second)
}

func waitForDesktop(cmd *exec.Cmd, timeout time.Duration) error {
	output, err := cmd.StdoutPipe()
	if err != nil {
		return err
	}
	if err := cmd.Start(); err != nil {
		output.Close()
		return err
	}
	ready := make(chan struct{})
	done := make(chan error, 1)
	go func() {
		scanner := bufio.NewScanner(output)
		for scanner.Scan() {
			if scanner.Text() == desktopReady {
				close(ready)
				// Drain output for the rest of the desktop session.
				break
			}
		}
		io.Copy(io.Discard, output)
		done <- cmd.Wait()
	}()
	timer := time.NewTimer(timeout)
	defer timer.Stop()
	select {
	case <-ready:
		<-done
		return nil
	case err := <-done:
		select {
		case <-ready:
			return nil
		default:
		}
		if err != nil {
			return fmt.Errorf("desktop exited before readiness: %w", err)
		}
		return errors.New("desktop exited before readiness")
	case <-timer.C:
		select {
		case <-ready:
			<-done
			return nil
		default:
		}
		cmd.Process.Kill()
		<-done
		return errors.New("desktop readiness timed out")
	}
}
