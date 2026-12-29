package main

import (
	"fmt"
	"net"
	"os"
	"os/exec"
	"path/filepath"
	"testing"
	"time"

	"github.com/miekg/dns"
)

func TestDesktopReadiness(t *testing.T) {
	if mode := os.Getenv("DNS_BENCHMARK_TEST_CHILD"); mode != "" {
		switch mode {
		case "ready":
			fmt.Println(desktopReady)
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

func TestDesktopCancellationAndRetry(t *testing.T) {
	conn, err := net.ListenPacket("udp4", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	defer conn.Close()
	queries := make(chan string, 1)
	ready := make(chan struct{})
	server := dns.Server{
		PacketConn:        conn,
		NotifyStartedFunc: func() { close(ready) },
		Handler: dns.HandlerFunc(func(w dns.ResponseWriter, request *dns.Msg) {
			name := request.Question[0].Name
			select {
			case queries <- name:
			default:
			}
			if name == "reply.test." {
				w.WriteMsg(new(dns.Msg).SetReply(request))
			}
		}),
	}
	serverDone := make(chan error, 1)
	go func() { serverDone <- server.ActivateAndServe() }()
	select {
	case <-ready:
	case err := <-serverDone:
		t.Fatal(err)
	}
	defer server.Shutdown()

	previous := `{"previous":{}}`
	app := Desktop{result: previous}
	defer app.stop()
	cfg := defaultConfig()
	cfg.Duration, cfg.Concurrency, cfg.Workers = 30, 1, 1
	cfg.Servers = []string{conn.LocalAddr().String(), "localhost"}
	cfg.DomainsDataPath = filepath.Join(t.TempDir(), "测试 domains.txt")
	writeTestFile(t, cfg.DomainsDataPath, "hold.test.\n")
	if err := app.Start(cfg); err != nil {
		t.Fatal(err)
	}
	if err := app.Start(cfg); err == nil {
		t.Fatal("accepted a second benchmark")
	}
	select {
	case <-queries:
	case <-time.After(8 * time.Second):
		t.Fatal("no in-flight DNS query")
	}
	if progress := app.Progress(); len(progress.Servers) != 2 || progress.Servers[0].Status != "running" || progress.Servers[1].Status != "queued" {
		t.Fatalf("unexpected progress: %+v", progress)
	}
	app.Cancel()
	waitForBenchmark(t, &app)
	if progress := app.Progress(); progress.Status != "cancelled" || progress.Servers[1].Status != "cancelled" {
		t.Fatalf("unexpected cancellation: %+v", progress)
	}
	if app.Result() != previous {
		t.Fatal("cancellation replaced the previous result")
	}

	cfg.Duration = 1
	cfg.Servers = cfg.Servers[:1]
	writeTestFile(t, cfg.DomainsDataPath, "reply.test.\n")
	if err := app.Start(cfg); err != nil {
		t.Fatal(err)
	}
	waitForBenchmark(t, &app)
	if progress := app.Progress(); progress.Status != "completed" {
		t.Fatalf("unexpected retry progress: %+v", progress)
	}
	if result := app.Result(); result == previous || validateResult([]byte(result), "test") != nil {
		t.Fatalf("unexpected retry result: %s", result)
	}
}

func waitForBenchmark(t *testing.T, app *Desktop) {
	t.Helper()
	app.mu.Lock()
	done := app.done
	app.mu.Unlock()
	if done == nil {
		return
	}
	select {
	case <-done:
	case <-time.After(8 * time.Second):
		t.Fatal("benchmark did not settle")
	}
}
