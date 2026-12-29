package benchmark

import (
	"bufio"
	"errors"
	"fmt"
	"io"
	"io/fs"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"strings"
	"time"

	log "github.com/sirupsen/logrus"
)

const DesktopReady = "dns-benchmarkGo: desktop ready"

const DesktopInputFlag = "--desktop-stdin"

func viewAnalysis(result string, frontend fs.FS) error {
	if err := launchAnalysisDesktop(result); err != nil {
		log.WithError(err).Warn("桌面分析界面启动失败，使用浏览器")
		return openAnalysis(result, frontend)
	}
	return nil
}

func launchAnalysisDesktop(result string) error {
	executable, err := findDesktop()
	if err != nil {
		return err
	}
	cmd := exec.Command(executable, DesktopInputFlag)
	cmd.Stdin = strings.NewReader(result)
	cmd.Stderr = os.Stderr
	configureDesktopChild(cmd)
	return waitForDesktop(cmd, 30*time.Second)
}

func findDesktop() (string, error) {
	executable, err := os.Executable()
	if err != nil {
		return "", err
	}
	dir := filepath.Dir(executable)
	name := "dns-benchmarkGo-gui"
	platformName := runtime.GOOS
	if platformName == "darwin" {
		platformName = "macos"
	}
	platformBinary := name + "-" + platformName + "-" + runtime.GOARCH
	if runtime.GOOS == "windows" {
		name += ".exe"
		platformBinary += ".exe"
	}
	candidates := []string{filepath.Join(dir, name), filepath.Join(dir, platformBinary)}
	for _, candidate := range append(candidates, name, platformBinary) {
		if path, err := exec.LookPath(candidate); err == nil {
			return path, nil
		}
	}
	return "", fmt.Errorf("未找到图形界面程序 %s", name)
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
			if scanner.Text() == DesktopReady {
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
