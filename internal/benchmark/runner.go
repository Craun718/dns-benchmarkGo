package benchmark

import (
	"context"
	"fmt"
	"math"
	"os"
	"strings"
	"sync"
	"time"

	"github.com/oschwald/geoip2-golang"
	log "github.com/sirupsen/logrus"
	"github.com/tantalor93/dnspyre/v3/pkg/dnsbench"
)

type runOptions struct {
	preferIPv4  bool
	noAAAA      bool
	domainsPath string
	domains     []string
	tempDir     string
	duration    int
	concurrency int
}

// 具体工作实现
func runDnspyre(geoDB *geoip2.Reader, preferIPv4 bool, noAAAA bool, server, domainsPath string, duration, concurrency int) JsonResult {
	return runDnspyreContext(context.Background(), geoDB, server, runOptions{
		preferIPv4:  preferIPv4,
		noAAAA:      noAAAA,
		domainsPath: domainsPath,
		duration:    duration,
		concurrency: concurrency,
	})
}

func runDnspyreContext(ctx context.Context, geoDB *geoip2.Reader, server string, opts runOptions) JsonResult {
	fields := log.Fields{
		"目标": server,
		"并发": opts.concurrency,
	}
	if opts.duration > 0 {
		fields["时间"] = fmt.Sprintf("%ds", opts.duration)
	} else {
		fields["域名数"] = len(opts.domains)
	}
	log.WithFields(fields).Infof("\x1b[32m%s 开始测试\x1b[0m", server)
	target, err := parseDNSTarget(server)
	if err != nil {
		log.WithError(err).WithField("目标", server).Error("DNS 服务器地址无效")
		return JsonResult{}
	}

	ip, geoCode, err := checkHostGeo(ctx, geoDB, target.host, opts.preferIPv4)
	if err != nil {
		log.WithError(err).WithField("目标", server).Error("无法查询 DNS 服务器归属地")
		return JsonResult{}
	}
	log.WithFields(log.Fields{
		"目标": server,
		"IP": ip,
		"代码": geoCode,
	}).Infof("\x1b[32m%s 成功解析\x1b[0m", server)

	// 运行 benchmark
	benchStart := time.Now()
	if ctx.Err() != nil {
		return JsonResult{}
	}
	var stats []*dnsbench.ResultStats
	if opts.duration > 0 {
		bench := newDNSBenchmark(target, opts.domainsPath, opts.noAAAA, opts.duration, opts.concurrency)
		stats, err = bench.Run(ctx)
	} else {
		stats, err = runCountBenchmark(ctx, target, opts.domains, opts.tempDir, opts.noAAAA, opts.concurrency)
	}
	if ctx.Err() != nil {
		return JsonResult{}
	}
	benchDuration := time.Since(benchStart)

	if err != nil {
		log.WithFields(log.Fields{
			"目标": server,
			"错误": err,
		}).Errorf("\x1b[31m%s 测试失败\x1b[0m", server)
		return JsonResult{}
	}

	// 转换结果为 JSON 格式
	result := convertDnspyreResult(stats, benchDuration)

	// 添加地理信息
	result.Geocode = geoCode
	result.IPAddress = ip

	// 打分
	result.Score = ScoreBenchmarkResult(result)

	if result.Score.Total == 0 {
		log.WithFields(log.Fields{
			"目标": server,
			"错误": "无法连接服务器",
		}).Errorf("\x1b[31m%s 测试失败\x1b[0m", server)
	} else {
		log.WithFields(log.Fields{
			"目标":    server,
			"总分":    fmt.Sprintf("%.2f", result.Score.Total),
			"成功率得分": fmt.Sprintf("%.2f", result.Score.SuccessRate),
			"错误率得分": fmt.Sprintf("%.2f", result.Score.ErrorRate),
			"延迟得分":  fmt.Sprintf("%.2f", result.Score.Latency),
			"QPS得分": fmt.Sprintf("%.2f", result.Score.Qps),
		}).Infof("\x1b[32m%s 测试完成\x1b[0m", server)
	}
	return result
}

func newDNSBenchmark(target dnsTarget, domainsPath string, noAAAA bool, duration, concurrency int) *dnsbench.Benchmark {
	return newDNSBenchmarkWithQueries(target, []string{"@" + domainsPath}, noAAAA, duration, 0, concurrency)
}

func newDNSBenchmarkWithQueries(target dnsTarget, queries []string, noAAAA bool, duration int, count int64, concurrency int) *dnsbench.Benchmark {
	queryTypes := []string{"A"}
	if !noAAAA {
		queryTypes = append(queryTypes, "AAAA")
	}
	return &dnsbench.Benchmark{
		Server:         target.address,
		DOT:            target.useTLS,
		Types:          queryTypes,
		Duration:       time.Duration(duration) * time.Second,
		Count:          count,
		Concurrency:    uint32(concurrency),
		Probability:    1.0,
		Queries:        queries,
		Silent:         true,
		JSON:           true,
		Recurse:        true,
		Edns0:          1232,
		RequestTimeout: 5 * time.Second,
		ConnectTimeout: 1 * time.Second,
		ReadTimeout:    3 * time.Second,
		WriteTimeout:   1 * time.Second,
	}
}

func selectDomains(domains []string, count int, uniformSample bool) []string {
	if count <= 0 || len(domains) == 0 {
		return domains
	}
	selected := make([]string, count)
	switch {
	case len(domains) < count:
		for i := range count {
			selected[i] = domains[i%len(domains)]
		}
	case uniformSample && len(domains) > count:
		for i := range count {
			selected[i] = domains[i*len(domains)/count]
		}
	default:
		copy(selected, domains[:count])
	}
	return selected
}

func shardDomains(domains []string, shards int) [][]string {
	if len(domains) == 0 {
		return nil
	}
	if shards <= 1 {
		return [][]string{domains}
	}
	if shards > len(domains) {
		shards = len(domains)
	}
	result := make([][]string, shards)
	for i, domain := range domains {
		idx := i % shards
		result[idx] = append(result[idx], domain)
	}
	return result
}

func hasAnyDNSResponse(stats []*dnsbench.ResultStats) bool {
	for _, st := range stats {
		if st == nil || st.Counters == nil {
			continue
		}
		c := st.Counters
		if c.Success > 0 || c.Negative > 0 || c.Error > 0 || c.Truncated > 0 || c.IDmismatch > 0 {
			return true
		}
	}
	return false
}

func prepareShardQueries(domains []string, tempDir string) ([]string, func(), error) {
	needsFile := false
	for _, d := range domains {
		if strings.HasPrefix(d, "@") || strings.HasPrefix(d, "http://") || strings.HasPrefix(d, "https://") {
			needsFile = true
			break
		}
	}
	if !needsFile {
		return domains, func() {}, nil
	}
	file, err := os.CreateTemp(tempDir, "shard-*")
	if err != nil {
		return nil, func() {}, err
	}
	path := file.Name()
	cleanup := func() { _ = os.Remove(path) }
	if _, err := file.WriteString(strings.Join(domains, "\n") + "\n"); err != nil {
		file.Close()
		cleanup()
		return nil, func() {}, err
	}
	if err := file.Close(); err != nil {
		cleanup()
		return nil, func() {}, err
	}
	return []string{"@" + path}, cleanup, nil
}

func runSingleCountShard(ctx context.Context, target dnsTarget, domains []string, tempDir string, noAAAA bool) ([]*dnsbench.ResultStats, error) {
	queries, cleanup, err := prepareShardQueries(domains, tempDir)
	if err != nil {
		return nil, err
	}
	defer cleanup()
	bench := newDNSBenchmarkWithQueries(target, queries, noAAAA, 0, 1, 1)
	return bench.Run(ctx)
}

func runCountBenchmark(ctx context.Context, target dnsTarget, domains []string, tempDir string, noAAAA bool, concurrency int) ([]*dnsbench.ResultStats, error) {
	if len(domains) == 0 {
		return nil, nil
	}
	// 先探活第 1 个域名，避免不可达服务器在剩余分片上反复等待超时
	probeStats, err := runSingleCountShard(ctx, target, domains[:1], tempDir, noAAAA)
	if err != nil || ctx.Err() != nil {
		return nil, err
	}
	allStats := append([]*dnsbench.ResultStats(nil), probeStats...)
	nextIdx := 1
	if !hasAnyDNSResponse(probeStats) {
		if noAAAA && len(domains) > 1 {
			// noAAAA 下仅发了 1 个请求，补测第 2 个域名确认不是偶发丢包
			retryStats, err := runSingleCountShard(ctx, target, domains[1:2], tempDir, noAAAA)
			if err != nil || ctx.Err() != nil {
				return nil, err
			}
			allStats = append(allStats, retryStats...)
			nextIdx = 2
			if !hasAnyDNSResponse(retryStats) {
				return allStats, nil
			}
		} else {
			return allStats, nil
		}
	}

	remaining := domains[nextIdx:]
	if len(remaining) == 0 {
		return allStats, nil
	}
	shards := shardDomains(remaining, concurrency)
	shardResults := make([][]*dnsbench.ResultStats, len(shards))
	errs := make([]error, len(shards))
	var wg sync.WaitGroup
	for i, shard := range shards {
		wg.Add(1)
		go func(idx int, shardDomains []string) {
			defer wg.Done()
			shardResults[idx], errs[idx] = runSingleCountShard(ctx, target, shardDomains, tempDir, noAAAA)
		}(i, shard)
	}
	wg.Wait()
	if ctx.Err() != nil {
		return nil, ctx.Err()
	}
	for i, shardErr := range errs {
		if shardErr != nil {
			return nil, shardErr
		}
		allStats = append(allStats, shardResults[i]...)
	}
	return allStats, nil
}

// convertDnspyreResult 将 dnspyre 的 ResultStats 转换为 JsonResult
func convertDnspyreResult(stats []*dnsbench.ResultStats, benchDuration time.Duration) JsonResult {
	// 合并所有 stats
	var totalCounters dnsbench.Counters
	qtypeTotals := make(map[string]int64)

	// 合并计数器
	for _, stat := range stats {
		if stat.Counters != nil {
			totalCounters.Total += stat.Counters.Total
			totalCounters.IOError += stat.Counters.IOError
			totalCounters.Success += stat.Counters.Success
			totalCounters.Negative += stat.Counters.Negative
			totalCounters.Error += stat.Counters.Error
			totalCounters.IDmismatch += stat.Counters.IDmismatch
			totalCounters.Truncated += stat.Counters.Truncated
		}

		// 合并 query types
		for k, v := range stat.Qtypes {
			qtypeTotals[k] += v
		}
	}

	// 合并 histograms
	var mergedHist *dnsbench.ResultStats
	for _, stat := range stats {
		if stat == nil || stat.Hist == nil {
			continue
		}
		if mergedHist == nil {
			mergedHist = stat
			continue
		}
		mergedHist.Hist.Merge(stat.Hist)
	}

	// 构建结果
	result := JsonResult{
		TotalRequests:            totalCounters.Total,
		TotalSuccessResponses:    totalCounters.Success,
		TotalNegativeResponses:   totalCounters.Negative,
		TotalErrorResponses:      totalCounters.Error,
		TotalIOErrors:            totalCounters.IOError,
		TotalIDmismatch:          totalCounters.IDmismatch,
		TotalTruncatedResponses:  totalCounters.Truncated,
		QuestionTypes:            qtypeTotals,
		BenchmarkDurationSeconds: roundDuration(benchDuration).Seconds(),
	}
	if benchDuration > 0 {
		result.QueriesPerSecond = math.Round(float64(totalCounters.Total)/benchDuration.Seconds()*100) / 100
	}

	// 添加延迟统计
	if mergedHist != nil && mergedHist.Hist != nil {
		hist := mergedHist.Hist
		const nanosPerMs = float64(time.Millisecond)
		result.LatencyStats = LatencyStats{
			MinMs:  float64(hist.Min()) / nanosPerMs,
			MeanMs: hist.Mean() / nanosPerMs,
			StdMs:  hist.StdDev() / nanosPerMs,
			MaxMs:  float64(hist.Max()) / nanosPerMs,
			P99Ms:  float64(hist.ValueAtQuantile(99)) / nanosPerMs,
			P95Ms:  float64(hist.ValueAtQuantile(95)) / nanosPerMs,
			P90Ms:  float64(hist.ValueAtQuantile(90)) / nanosPerMs,
			P75Ms:  float64(hist.ValueAtQuantile(75)) / nanosPerMs,
			P50Ms:  float64(hist.ValueAtQuantile(50)) / nanosPerMs,
		}
	}

	return result
}

// roundDuration 将 duration 四舍五入
func roundDuration(duration time.Duration) time.Duration {
	switch {
	case duration > time.Second:
		return duration.Round(10 * time.Millisecond)
	case duration > time.Millisecond:
		return duration.Round(time.Millisecond / 10)
	case duration > time.Microsecond:
		return duration.Round(time.Microsecond / 10)
	default:
		return duration
	}
}
