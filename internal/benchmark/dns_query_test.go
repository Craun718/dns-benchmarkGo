package benchmark

import (
	"context"
	"fmt"
	"os"
	"testing"
	"time"

	"github.com/miekg/dns"
	"github.com/tantalor93/dnspyre/v3/pkg/dnsbench"
)

const (
	testDNSServer = "223.5.5.5"
	testDomain    = "baidu.com"
)

// createTempDomainFile 创建只含指定域名的临时文件
func createTempDomainFile(t *testing.T, domain string) string {
	t.Helper()
	tmpFile, err := os.CreateTemp("", "dns_test_domains_*.txt")
	if err != nil {
		t.Fatalf("创建临时域名文件失败: %v", err)
	}
	if _, err := tmpFile.WriteString(domain + "\n"); err != nil {
		tmpFile.Close()
		os.Remove(tmpFile.Name())
		t.Fatalf("写入临时域名文件失败: %v", err)
	}
	tmpFile.Close()
	t.Cleanup(func() { os.Remove(tmpFile.Name()) })
	return tmpFile.Name()
}

// ============================================================
// Level 1: 原始 miekg/dns 库直接查询
// 验证最底层 DNS 通信是否正常
// ============================================================
func TestLevel1_RawDNSQuery(t *testing.T) {
	if testing.Short() {
		t.Skip("requires public DNS")
	}
	t.Logf("=== Level 1: 使用 miekg/dns 直接查询 %s -> %s ===", testDNSServer, testDomain)

	// 构造 DNS 请求
	msg := new(dns.Msg)
	msg.SetQuestion(dns.Fqdn(testDomain), dns.TypeA)
	msg.RecursionDesired = true

	// 创建 DNS 客户端
	client := &dns.Client{
		Timeout: 5 * time.Second,
	}

	// 发送查询
	resp, rtt, err := client.Exchange(msg, testDNSServer+":53")
	if err != nil {
		t.Fatalf("DNS 查询失败: %v", err)
	}

	t.Logf("查询耗时: %v", rtt)
	t.Logf("响应码: %s", dns.RcodeToString[resp.Rcode])
	t.Logf("Answer 数量: %d", len(resp.Answer))

	if resp.Rcode != dns.RcodeSuccess {
		t.Fatalf("响应码不是 NOERROR，而是 %s", dns.RcodeToString[resp.Rcode])
	}
	if len(resp.Answer) == 0 {
		t.Fatal("未获得任何 Answer 记录")
	}

	for i, rr := range resp.Answer {
		t.Logf("Answer[%d]: %s", i, rr.String())
	}
	t.Log("✅ Level 1 通过: miekg/dns 直接查询成功")
}

// ============================================================
// Level 2: dnsbench.Benchmark 最小配置 (Count 模式)
// 验证 dnspyre 库在最简配置下能否正常工作
// ============================================================
func TestLevel2_BenchmarkMinimal(t *testing.T) {
	if testing.Short() {
		t.Skip("requires public DNS")
	}
	t.Logf("=== Level 2: dnsbench.Benchmark 最小配置查询 %s -> %s ===", testDNSServer, testDomain)

	tmpFile := createTempDomainFile(t, testDomain)
	t.Logf("临时域名文件: %s", tmpFile)

	bench := &dnsbench.Benchmark{
		Server:         testDNSServer,
		Types:          []string{"A"},
		Count:          1,
		Concurrency:    1,
		Probability:    1,
		Queries:        []string{"@" + tmpFile},
		Silent:         true,
		JSON:           true,
		Recurse:        true,
		Edns0:          1232,
		RequestTimeout: 5 * time.Second,
		ConnectTimeout: 2 * time.Second,
		ReadTimeout:    3 * time.Second,
		WriteTimeout:   1 * time.Second,
	}

	ctx := context.Background()
	stats, err := bench.Run(ctx)
	if err != nil {
		t.Fatalf("Benchmark.Run() 失败: %v", err)
	}

	if len(stats) == 0 {
		t.Fatal("Benchmark.Run() 返回空 stats")
	}

	// 汇总所有 stats 的计数器
	var total, success, ioError, negative, errCount int64
	for _, s := range stats {
		if s.Counters != nil {
			total += s.Counters.Total
			success += s.Counters.Success
			ioError += s.Counters.IOError
			negative += s.Counters.Negative
			errCount += s.Counters.Error
		}
		// 打印错误详情
		for _, e := range s.Errors {
			t.Logf("  错误详情: %v (时间: %v)", e.Err, e.Start)
		}
	}

	t.Logf("统计: Total=%d, Success=%d, Negative=%d, IOError=%d, Error=%d",
		total, success, negative, ioError, errCount)

	if total == 0 {
		t.Fatal("总请求数为 0")
	}
	if ioError > 0 {
		t.Errorf("存在 %d 个 IO 错误", ioError)
	}
	if errCount > 0 {
		t.Errorf("存在 %d 个非 NOERROR/NXDOMAIN 响应", errCount)
	}
	if success == 0 && negative == 0 {
		t.Error("没有成功或 Negative 的响应")
	}
	if success > 0 {
		t.Log("✅ Level 2 通过: dnsbench.Benchmark 最小配置查询成功")
	} else {
		t.Logf("⚠️ Level 2 部分通过: 有 %d 个 Negative 响应但无 Success", negative)
	}
}

// ============================================================
// Level 3: dnsbench.Benchmark 完整配置 (Duration 模式)
// 与 runner.go 中 runDnspyre() 的配置一致，但缩短时间
// ============================================================
func TestLevel3_BenchmarkFullConfig(t *testing.T) {
	if testing.Short() {
		t.Skip("requires public DNS")
	}
	t.Logf("=== Level 3: dnsbench.Benchmark 完整配置 (Duration 模式) %s -> %s ===", testDNSServer, testDomain)

	tmpFile := createTempDomainFile(t, testDomain)

	bench := &dnsbench.Benchmark{
		Server:         testDNSServer,
		Types:          []string{"A"},
		Duration:       3 * time.Second,
		Concurrency:    1,
		Probability:    1.0,
		Queries:        []string{"@" + tmpFile},
		Count:          0, // Duration 模式
		Silent:         true,
		JSON:           true,
		Recurse:        true,
		Edns0:          1232,
		RequestTimeout: 5 * time.Second,
		ConnectTimeout: 1 * time.Second,
		ReadTimeout:    3 * time.Second,
		WriteTimeout:   1 * time.Second,
	}

	ctx := context.Background()
	benchStart := time.Now()
	stats, err := bench.Run(ctx)
	benchDuration := time.Since(benchStart)

	if err != nil {
		t.Fatalf("Benchmark.Run() 失败: %v", err)
	}

	t.Logf("基准测试耗时: %v", benchDuration)

	if len(stats) == 0 {
		t.Fatal("Benchmark.Run() 返回空 stats")
	}

	// 使用项目自带的结果转换函数
	result := convertDnspyreResult(stats, benchDuration)

	t.Logf("结果汇总:")
	t.Logf("  TotalRequests:         %d", result.TotalRequests)
	t.Logf("  TotalSuccessResponses: %d", result.TotalSuccessResponses)
	t.Logf("  TotalNegativeResponses:%d", result.TotalNegativeResponses)
	t.Logf("  TotalErrorResponses:   %d", result.TotalErrorResponses)
	t.Logf("  TotalIOErrors:         %d", result.TotalIOErrors)
	t.Logf("  QueriesPerSecond:      %.2f", result.QueriesPerSecond)
	t.Logf("  BenchmarkDuration:     %.2fs", result.BenchmarkDurationSeconds)
	if result.LatencyStats.MeanMs > 0 {
		t.Logf("  Latency Mean:          %.3fms", result.LatencyStats.MeanMs)
		t.Logf("  Latency P50:           %.3fms", result.LatencyStats.P50Ms)
		t.Logf("  Latency P95:           %.3fms", result.LatencyStats.P95Ms)
		t.Logf("  Latency P99:           %.3fms", result.LatencyStats.P99Ms)
	}

	if result.TotalRequests == 0 {
		t.Fatal("总请求数为 0")
	}
	if result.TotalSuccessResponses == 0 {
		t.Error("成功响应数为 0")
	}
	if result.TotalIOErrors > 0 {
		t.Logf("⚠️ 存在 %d 个 IO 错误 (少量 IO 错误属于正常网络波动)", result.TotalIOErrors)
	}
	if result.QueriesPerSecond <= 0 {
		t.Error("QPS <= 0")
	}

	t.Log("✅ Level 3 通过: Duration 模式完整配置查询成功")
}

// ============================================================
// Level 4: 完整 runDnspyre() 流程
// 包含 GeoIP 解析、DNS 查询、结果转换、评分
// ============================================================
func TestLevel4_RunDnspyre(t *testing.T) {
	if testing.Short() {
		t.Skip("requires public DNS")
	}
	t.Logf("=== Level 4: 完整 runDnspyre() 流程 %s -> %s ===", testDNSServer, testDomain)

	// 初始化 GeoIP 数据库
	geoDB, err := InitGeoDB()
	if err != nil {
		t.Fatalf("初始化 GeoIP 数据库失败: %v", err)
	}
	defer geoDB.Close()

	tmpFile := createTempDomainFile(t, testDomain)

	result := runDnspyre(geoDB, true, false, testDNSServer, tmpFile, 3, 1)

	t.Logf("结果汇总:")
	t.Logf("  IPAddress:             %s", result.IPAddress)
	t.Logf("  Geocode:               %s", result.Geocode)
	t.Logf("  TotalRequests:         %d", result.TotalRequests)
	t.Logf("  TotalSuccessResponses: %d", result.TotalSuccessResponses)
	t.Logf("  TotalNegativeResponses:%d", result.TotalNegativeResponses)
	t.Logf("  TotalErrorResponses:   %d", result.TotalErrorResponses)
	t.Logf("  TotalIOErrors:         %d", result.TotalIOErrors)
	t.Logf("  QueriesPerSecond:      %.2f", result.QueriesPerSecond)
	t.Logf("  BenchmarkDuration:     %.2fs", result.BenchmarkDurationSeconds)
	if result.LatencyStats.MeanMs > 0 {
		t.Logf("  Latency Mean:          %.3fms", result.LatencyStats.MeanMs)
		t.Logf("  Latency P50:           %.3fms", result.LatencyStats.P50Ms)
		t.Logf("  Latency P95:           %.3fms", result.LatencyStats.P95Ms)
	}
	t.Logf("  Score Total:           %.2f", result.Score.Total)
	t.Logf("  Score SuccessRate:     %.2f", result.Score.SuccessRate)
	t.Logf("  Score ErrorRate:       %.2f", result.Score.ErrorRate)
	t.Logf("  Score Latency:         %.2f", result.Score.Latency)
	t.Logf("  Score Qps:             %.2f", result.Score.Qps)

	// 验证结果
	if result.TotalRequests == 0 {
		t.Fatal("总请求数为 0 — runDnspyre 可能提前返回了空结果")
	}
	if result.IPAddress == "" {
		t.Error("IPAddress 为空")
	}
	if result.Geocode == "" {
		t.Error("Geocode 为空")
	}
	if result.TotalSuccessResponses == 0 {
		t.Error("成功响应数为 0")
	}
	if result.QueriesPerSecond <= 0 {
		t.Error("QPS <= 0")
	}
	if result.Score.Total <= 0 {
		t.Error("Score.Total <= 0")
	}

	fmt.Println()
	t.Log("✅ Level 4 通过: 完整 runDnspyre() 流程成功")
}
