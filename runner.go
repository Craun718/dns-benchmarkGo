package benchmark

import (
	"context"
	"fmt"
	"math"
	"time"

	"github.com/NtskwK/dns-benchmarkGo/utils"
	"github.com/oschwald/geoip2-golang"
	log "github.com/sirupsen/logrus"
	"github.com/tantalor93/dnspyre/v3/pkg/dnsbench"
)

// 具体工作实现
func runDnspyre(geoDB *geoip2.Reader, preferIPv4 bool, noAAAA bool, server, domainsPath string, duration, concurrency int) utils.JsonResult {
	return runDnspyreContext(context.Background(), geoDB, preferIPv4, noAAAA, server, domainsPath, duration, concurrency)
}

func runDnspyreContext(ctx context.Context, geoDB *geoip2.Reader, preferIPv4 bool, noAAAA bool, server, domainsPath string, duration, concurrency int) utils.JsonResult {
	log.WithFields(log.Fields{
		"目标": server,
		"时间": fmt.Sprintf("%ds", duration),
		"并发": concurrency,
	}).Infof("\x1b[32m%s 开始测试\x1b[0m", server)
	target, err := parseDNSTarget(server)
	if err != nil {
		log.WithError(err).WithField("目标", server).Error("DNS 服务器地址无效")
		return utils.JsonResult{}
	}

	ip, geoCode, err := checkHostGeo(ctx, geoDB, target.host, preferIPv4)
	if err != nil {
		log.WithError(err).WithField("目标", server).Error("无法查询 DNS 服务器归属地")
		return utils.JsonResult{}
	}
	log.WithFields(log.Fields{
		"目标": server,
		"IP": ip,
		"代码": geoCode,
	}).Infof("\x1b[32m%s 成功解析\x1b[0m", server)

	// 运行 benchmark
	bench := newDNSBenchmark(target, domainsPath, noAAAA, duration, concurrency)
	benchStart := time.Now()
	if ctx.Err() != nil {
		return utils.JsonResult{}
	}
	stats, err := bench.Run(ctx)
	if ctx.Err() != nil {
		return utils.JsonResult{}
	}
	benchDuration := time.Since(benchStart)

	if err != nil {
		log.WithFields(log.Fields{
			"目标": server,
			"错误": err,
		}).Errorf("\x1b[31m%s 测试失败\x1b[0m", server)
		return utils.JsonResult{}
	}

	// 转换结果为 JSON 格式
	result := convertDnspyreResult(stats, benchDuration)

	// 添加地理信息
	result.Geocode = geoCode
	result.IPAddress = ip

	// 打分
	result.Score = utils.ScoreBenchmarkResult(result)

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
	queryTypes := []string{"A"}
	if !noAAAA {
		queryTypes = append(queryTypes, "AAAA")
	}
	return &dnsbench.Benchmark{
		Server:         target.address,
		DOT:            target.useTLS,
		Types:          queryTypes,
		Duration:       time.Duration(duration) * time.Second,
		Concurrency:    uint32(concurrency),
		Probability:    1.0,
		Queries:        []string{"@" + domainsPath},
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

// convertDnspyreResult 将 dnspyre 的 ResultStats 转换为 utils.JsonResult
func convertDnspyreResult(stats []*dnsbench.ResultStats, benchDuration time.Duration) utils.JsonResult {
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
	if len(stats) > 0 {
		mergedHist = stats[0]
		for i := 1; i < len(stats); i++ {
			if stats[i].Hist != nil && mergedHist.Hist != nil {
				mergedHist.Hist.Merge(stats[i].Hist)
			}
		}
	}

	// 构建结果
	result := utils.JsonResult{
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
		result.LatencyStats = utils.LatencyStats{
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
