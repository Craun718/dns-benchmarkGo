package benchmark

import (
	"fmt"
	"os"
	"os/exec"
	"testing"
	"time"
)

func TestDesktopReadiness(t *testing.T) {
	if mode := os.Getenv("DNS_BENCHMARK_TEST_CHILD"); mode != "" {
		switch mode {
		case "ready":
			fmt.Println(DesktopReady)
		case "timeout":
			time.Sleep(10 * time.Second)
		}
		return
	}
	for _, mode := range []string{"ready", "exit", "timeout"} {
		t.Run(mode, func(t *testing.T) {
			timeout := 10 * time.Second
			if mode == "timeout" {
				timeout = 100 * time.Millisecond
			}
			cmd := exec.Command(os.Args[0], "-test.run=^TestDesktopReadiness$")
			cmd.Env = append(os.Environ(), "DNS_BENCHMARK_TEST_CHILD="+mode)
			err := waitForDesktop(cmd, timeout)
			switch mode {
			case "ready":
				if err != nil {
					t.Fatal(err)
				}
			case "exit":
				if err == nil || err.Error() != "desktop exited before readiness" {
					t.Fatalf("unexpected exit result: %v", err)
				}
			case "timeout":
				if err == nil || err.Error() != "desktop readiness timed out" {
					t.Fatalf("unexpected timeout result: %v", err)
				}
			}
		})
	}
}
