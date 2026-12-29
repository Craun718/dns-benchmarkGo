package benchmark

import (
	"encoding/json"
	"math"
	"net"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/HdrHistogram/hdrhistogram-go"
	"github.com/miekg/dns"
	"github.com/tantalor93/dnspyre/v3/pkg/dnsbench"
)

func TestInvalidBenchmarkKeepsResult(t *testing.T) {
	root := t.TempDir()
	resultPath := filepath.Join(root, "previous.json")
	previous := `{"old":{}}`
	writeTestFile(t, resultPath, previous)
	empty := filepath.Join(root, "empty.txt")
	comments := filepath.Join(root, "comments.txt")
	domains := filepath.Join(root, "domains.txt")
	writeTestFile(t, empty, "")
	writeTestFile(t, comments, "  # no usable entries\n\n")
	writeTestFile(t, domains, "example.test.\n")

	for _, tc := range []struct {
		name string
		args []string
		want string
	}{
		{"missing domains", []string{"-d", filepath.Join(root, "missing.txt")}, "missing.txt"},
		{"empty domains", []string{"-d", empty}, "empty.txt"},
		{"comments only", []string{"-d", comments}, "comments.txt"},
		{"directory as domains", []string{"-d", root}, "无法读取域名列表"},
		{"empty server file takes precedence", []string{"-f", empty}, "服务器列表"},
		{"negative workers", []string{"-w", "-1"}, "--worker"},
		{"zero workers", []string{"-w", "0"}, "--worker"},
		{"negative concurrency", []string{"-c", "-1"}, "--concurrency"},
		{"zero concurrency", []string{"-c", "0"}, "--concurrency"},
		{"concurrency overflow", []string{"-c", "4294967296"}, "--concurrency"},
		{"zero count", []string{"-n", "0"}, "--count"},
		{"negative count", []string{"-n", "-1"}, "--count"},
		{"count and duration conflict", []string{"-n", "10", "-t", "5"}, "不能同时指定"},
		{"zero duration", []string{"-t", "0"}, "--duration"},
		{"negative duration", []string{"-t", "-1"}, "--duration"},
		{"duration overflow", []string{"-t", "9223372037"}, "--duration"},
		{"zero attempted queries", []string{"-s", "[::1]:0", "-d", domains}, "未发出任何"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			args := append([]string{"-o", resultPath}, tc.args...)
			if !slices.Contains(tc.args, "-s") {
				args = append(args, "-s", "127.0.0.1")
			}
			if err := RunCLI(args, strings.NewReader("n\n")); err == nil || !strings.Contains(err.Error(), tc.want) {
				t.Fatalf("RunCLI(%v) = %v, want error containing %q", args, err, tc.want)
			}
			assertTestFile(t, resultPath, previous)
			assertNoResultTempFiles(t, root)
		})
	}
}

func TestWriteResultReplacesOnlyAfterWrite(t *testing.T) {
	root := t.TempDir()
	path := filepath.Join(root, "result.json")
	writeTestFile(t, path, `{"old":{}}`)
	if err := WriteResult(path, `{"new":{}}`); err != nil {
		t.Fatal(err)
	}
	assertTestFile(t, path, `{"new":{}}`)

	// An existing directory is an invalid replacement target on all supported platforms.
	blocked := filepath.Join(root, "blocked.json")
	if err := os.Mkdir(blocked, 0700); err != nil {
		t.Fatal(err)
	}
	marker := filepath.Join(blocked, "keep")
	writeTestFile(t, marker, "previous contents")
	if err := WriteResult(blocked, `{"new":{}}`); err == nil {
		t.Fatal("expected replacement to fail")
	}
	assertTestFile(t, marker, "previous contents")
	assertNoResultTempFiles(t, root)
}

func TestParseDNSTarget(t *testing.T) {
	for _, tc := range []struct {
		input, host, address string
		dot                  bool
	}{
		{" 127.0.0.1:5353 ", "127.0.0.1", "127.0.0.1:5353", false},
		{"::1", "::1", "::1", false},
		{"[::1]:5353", "::1", "[::1]:5353", false},
		{"localhost:5353", "localhost", "localhost:5353", false},
		{"https://[::1]:8443/custom?q=1", "::1", "https://[::1]:8443/custom?q=1", false},
		{"https://[::1]:8443?q=1", "::1", "https://[::1]:8443/dns-query?q=1", false},
		{"tls://[::1]", "::1", "::1", true},
		{"tls://dns.example:8853", "dns.example", "dns.example:8853", true},
		{"quic://[::1]:8853", "::1", "quic://[::1]:8853", false},
	} {
		t.Run(tc.input, func(t *testing.T) {
			target, err := parseDNSTarget(tc.input)
			if err != nil || target.host != tc.host {
				t.Fatalf("parseDNSTarget(%q) = %+v, %v, want host %q", tc.input, target, err, tc.host)
			}
			bench := newDNSBenchmark(target, "domains.txt", false, 1, 1)
			if bench.Server != tc.address || bench.DOT != tc.dot || bench.Probability != 1 {
				t.Fatalf("got Server=%q, DOT=%t, Probability=%g", bench.Server, bench.DOT, bench.Probability)
			}
		})
	}
}

func TestBenchmarkQueriesLoopback(t *testing.T) {
	for _, tc := range []struct{ network, address string }{
		{"udp4", "127.0.0.1:0"},
		{"udp6", "[::1]:0"},
	} {
		t.Run(tc.network, func(t *testing.T) {
			conn, err := net.ListenPacket(tc.network, tc.address)
			if err != nil && tc.network == "udp6" {
				t.Skipf("IPv6 loopback unavailable: %v", err)
			}
			if err != nil {
				t.Fatal(err)
			}
			defer conn.Close()

			var mu sync.Mutex
			var firstQueries []string
			server := &dns.Server{
				PacketConn: conn,
				Handler: dns.HandlerFunc(func(w dns.ResponseWriter, req *dns.Msg) {
					question := req.Question[0]
					mu.Lock()
					if len(firstQueries) < 3 {
						firstQueries = append(firstQueries, question.Name)
					}
					mu.Unlock()
					reply := new(dns.Msg).SetReply(req)
					reply.Answer = []dns.RR{&dns.A{
						Hdr: dns.RR_Header{Name: question.Name, Rrtype: dns.TypeA, Class: dns.ClassINET, Ttl: 60},
						A:   net.IPv4(192, 0, 2, 1),
					}}
					w.WriteMsg(reply)
				}),
			}
			ready := make(chan struct{})
			server.NotifyStartedFunc = func() { close(ready) }
			serverDone := make(chan error, 1)
			go func() { serverDone <- server.ActivateAndServe() }()
			select {
			case <-ready:
			case err := <-serverDone:
				t.Fatalf("local DNS server failed to start: %v", err)
			}
			defer server.Shutdown()

			dir := t.TempDir()
			domains := filepath.Join(dir, "domains.txt")
			results := filepath.Join(dir, "result.json")
			writeTestFile(t, domains, "# fixture\n first.test.\nsecond.test.\n")
			writeTestFile(t, results, `{"old":{}}`)
			address := conn.LocalAddr().String()

			// 默认按固定域名数（-n 3）模式：验证精确请求数和查询顺序
			args := []string{"-s", address, "-d", domains, "-o", results, "-n", "3", "-c", "2", "--no-aaaa"}
			if err := RunCLI(args, strings.NewReader("n\n")); err != nil {
				t.Fatal(err)
			}
			data, err := ReadResult(results)
			if err != nil {
				t.Fatal(err)
			}
			var got BenchmarkResult
			if err := json.Unmarshal([]byte(data), &got); err != nil {
				t.Fatal(err)
			}
			if len(got) != 1 || got[address].TotalRequests != 3 || got[address].TotalSuccessResponses != 3 {
				t.Fatalf("expected exactly 3 successful DNS queries under %q, got %+v", address, got)
			}
			mu.Lock()
			if len(firstQueries) != 3 || firstQueries[0] != "first.test." {
				mu.Unlock()
				t.Fatalf("unexpected count mode query sequence: %v", firstQueries)
			}
			firstQueries = nil
			mu.Unlock()

			// 固定时长（-t 1）模式：向后兼容验证
			args = []string{"-s", address, "-d", domains, "-o", results, "-t", "1", "-c", "1", "--no-aaaa"}
			if err := RunCLI(args, strings.NewReader("n\n")); err != nil {
				t.Fatal(err)
			}
			data, err = ReadResult(results)
			if err != nil {
				t.Fatal(err)
			}
			got = nil
			if err := json.Unmarshal([]byte(data), &got); err != nil {
				t.Fatal(err)
			}
			if len(got) != 1 || got[address].TotalSuccessResponses < 3 {
				t.Fatalf("expected successful DNS queries under original key %q, got %+v", address, got)
			}
			mu.Lock()
			defer mu.Unlock()
			if !slices.Equal(firstQueries, []string{"first.test.", "second.test.", "first.test."}) {
				t.Fatalf("unexpected query sequence: %v", firstQueries)
			}
			assertNoResultTempFiles(t, dir)
		})
	}
}

func TestSelectDomains(t *testing.T) {
	list := []string{"a.test.", "b.test.", "c.test.", "d.test.", "e.test.", "f.test."}
	if got := selectDomains(list, 3, false); !slices.Equal(got, []string{"a.test.", "b.test.", "c.test."}) {
		t.Fatalf("prefix select = %v", got)
	}
	if got := selectDomains(list, 3, true); !slices.Equal(got, []string{"a.test.", "c.test.", "e.test."}) {
		t.Fatalf("uniform select = %v", got)
	}
	if got := selectDomains(list[:2], 5, false); !slices.Equal(got, []string{"a.test.", "b.test.", "a.test.", "b.test.", "a.test."}) {
		t.Fatalf("cycle select = %v", got)
	}
}

func TestCountModeFailsFastOnUnresponsiveServer(t *testing.T) {
	conn, err := net.ListenPacket("udp4", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	defer conn.Close()

	var mu sync.Mutex
	received := 0
	server := &dns.Server{
		PacketConn: conn,
		Handler: dns.HandlerFunc(func(w dns.ResponseWriter, req *dns.Msg) {
			mu.Lock()
			received++
			mu.Unlock()
			// 故意不回复，模拟黑洞/不可达服务器
		}),
	}
	ready := make(chan struct{})
	server.NotifyStartedFunc = func() { close(ready) }
	go func() { _ = server.ActivateAndServe() }()
	<-ready
	defer server.Shutdown()

	dir := t.TempDir()
	domains := filepath.Join(dir, "domains.txt")
	results := filepath.Join(dir, "result.json")
	writeTestFile(t, domains, "one.test.\ntwo.test.\nthree.test.\nfour.test.\n")
	address := conn.LocalAddr().String()

	// 设 20 个域名，未响应服务器应在探活 2 次（A+AAAA）后短路返回，而不是发完 40 次
	args := []string{"-s", address, "-d", domains, "-o", results, "-n", "20", "-c", "4"}
	if err := RunCLI(args, strings.NewReader("n\n")); err != nil {
		t.Fatal(err)
	}
	data, err := ReadResult(results)
	if err != nil {
		t.Fatal(err)
	}
	var got BenchmarkResult
	if err := json.Unmarshal([]byte(data), &got); err != nil {
		t.Fatal(err)
	}
	if got[address].TotalRequests != 2 || got[address].TotalIOErrors != 2 || got[address].Score.Total != 0 {
		t.Fatalf("expected fail-fast with 2 IO errors and 0 score, got %+v", got[address])
	}
	mu.Lock()
	defer mu.Unlock()
	if received != 2 {
		t.Fatalf("expected 2 probe queries before fail-fast, received %d", received)
	}
}

func TestFractionalLatencyIsExportedAndScored(t *testing.T) {
	hist := hdrhistogram.New(1, int64(time.Second), 3)
	if err := hist.RecordValue(int64(800 * time.Microsecond)); err != nil {
		t.Fatal(err)
	}
	stats := &dnsbench.ResultStats{
		Counters: &dnsbench.Counters{Total: 1, Success: 1},
		Hist:     hist,
	}
	result := convertDnspyreResult([]*dnsbench.ResultStats{stats}, time.Second)
	result.Score = ScoreBenchmarkResult(result)
	data, err := json.Marshal(result)
	if err != nil {
		t.Fatal(err)
	}
	var exported JsonResult
	if err := json.Unmarshal(data, &exported); err != nil {
		t.Fatal(err)
	}
	if math.Abs(exported.LatencyStats.MeanMs-0.8) > 0.002 || exported.Score.Latency <= 0 {
		t.Fatalf("unexpected latency or score: %+v", exported)
	}
}

func TestAnalysisResult(t *testing.T) {
	dir := t.TempDir()
	path := filepath.Join(dir, "history.JSON")
	legacy := `{"old":{"latencyStats":{"meanMs":37},"unknownField":true}}`
	writeTestFile(t, path, legacy)
	cfg, err := InitFlags([]string{path})
	if err != nil || cfg.InputResultJsonPath != path {
		t.Fatalf("InitFlags = %+v, %v", cfg, err)
	}
	result, err := ReadResult(cfg.InputResultJsonPath)
	if err != nil {
		t.Fatal(err)
	}
	response := httptest.NewRecorder()
	analysisHandler(result, nil).ServeHTTP(response, httptest.NewRequest(http.MethodGet, "/api/data", nil))
	if response.Code != http.StatusOK || response.Body.String() != legacy {
		t.Fatalf("unexpected result response: %d %s", response.Code, response.Body.String())
	}
	for _, args := range [][]string{
		{path, "another.json"},
		{path, "-s", "127.0.0.1"},
		{path, "-g", "127.0.0.1"},
		{"not-a-json-file"},
	} {
		if err := RunCLI(args, strings.NewReader("")); err == nil {
			t.Errorf("RunCLI(%v) accepted invalid analysis arguments", args)
		}
	}
	if err := RunCLI([]string{filepath.Join(dir, "missing.json")}, strings.NewReader("")); err == nil {
		t.Error("run accepted a missing file")
	}
	for _, invalid := range []string{"{", "null", "[]", `{"old":null}`} {
		writeTestFile(t, path, invalid)
		if _, err := ReadResult(path); err == nil {
			t.Errorf("ReadResult accepted %q", invalid)
		}
	}
	host, _, err := net.SplitHostPort(analysisAddress)
	if err != nil || !net.ParseIP(host).IsLoopback() {
		t.Fatalf("analysis address is not loopback: %q", analysisAddress)
	}
}

func writeTestFile(t *testing.T, path, data string) {
	t.Helper()
	if err := os.WriteFile(path, []byte(data), 0600); err != nil {
		t.Fatal(err)
	}
}

func assertTestFile(t *testing.T, path, want string) {
	t.Helper()
	data, err := os.ReadFile(path)
	if err != nil || string(data) != want {
		t.Fatalf("%s = %q, %v; want %q", path, data, err, want)
	}
}

func assertNoResultTempFiles(t *testing.T, dir string) {
	t.Helper()
	files, err := filepath.Glob(filepath.Join(dir, ".dnspy-result-*"))
	if err != nil || len(files) != 0 {
		t.Fatalf("leftover result temp files: %v, %v", files, err)
	}
}
