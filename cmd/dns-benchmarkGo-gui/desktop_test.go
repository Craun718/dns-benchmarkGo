package main

import (
	"net"
	"os"
	"path/filepath"
	"testing"
	"time"

	"github.com/NtskwK/dns-benchmarkGo/internal/benchmark"
	"github.com/miekg/dns"
)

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
	cfg := benchmark.DefaultConfig()
	cfg.Count, cfg.Duration, cfg.Concurrency, cfg.Workers = 0, 30, 1, 1
	cfg.Servers = []string{conn.LocalAddr().String(), "localhost"}
	cfg.DomainsDataPath = filepath.Join(t.TempDir(), "测试 domains.txt")
	if err := os.WriteFile(cfg.DomainsDataPath, []byte("hold.test.\n"), 0600); err != nil {
		t.Fatal(err)
	}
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

	cfg.Count, cfg.Duration = 2, 0
	cfg.Servers = cfg.Servers[:1]
	if err := os.WriteFile(cfg.DomainsDataPath, []byte("reply.test.\n"), 0600); err != nil {
		t.Fatal(err)
	}
	if err := app.Start(cfg); err != nil {
		t.Fatal(err)
	}
	waitForBenchmark(t, &app)
	if progress := app.Progress(); progress.Status != "completed" {
		t.Fatalf("unexpected retry progress: %+v", progress)
	}
	if result := app.Result(); result == previous || benchmark.ValidateResult([]byte(result), "test") != nil {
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
