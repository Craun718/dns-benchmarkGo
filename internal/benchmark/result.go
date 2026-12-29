package benchmark

import (
	"encoding/json"
	"fmt"
	"os"
)

type LatencyStats struct {
	MinMs  float64 `json:"minMs"`
	MeanMs float64 `json:"meanMs"`
	StdMs  float64 `json:"stdMs"`
	MaxMs  float64 `json:"maxMs"`
	P99Ms  float64 `json:"p99Ms"`
	P95Ms  float64 `json:"p95Ms"`
	P90Ms  float64 `json:"p90Ms"`
	P75Ms  float64 `json:"p75Ms"`
	P50Ms  float64 `json:"p50Ms"`
}

type JsonResult struct {
	// 用到了的 dnspyre 输出 JSON 格式的字段结构体定义
	TotalRequests            int64            `json:"totalRequests"`
	TotalSuccessResponses    int64            `json:"totalSuccessResponses"`
	TotalNegativeResponses   int64            `json:"totalNegativeResponses"`
	TotalErrorResponses      int64            `json:"totalErrorResponses"`
	TotalIOErrors            int64            `json:"totalIOErrors"`
	TotalIDmismatch          int64            `json:"totalIDmismatch"` // dnspyre v3.4.1
	TotalTruncatedResponses  int64            `json:"totalTruncatedResponses"`
	ResponseRcodes           map[string]int64 `json:"responseRcodes,omitempty"`
	QuestionTypes            map[string]int64 `json:"questionTypes"`
	QueriesPerSecond         float64          `json:"queriesPerSecond"`
	BenchmarkDurationSeconds float64          `json:"benchmarkDurationSeconds"`
	LatencyStats             LatencyStats     `json:"latencyStats"`

	// add:地理信息
	IPAddress string      `json:"ip"`
	Geocode   string      `json:"geocode"`
	Score     ScoreResult `json:"score"`
}

// 自定义 BenchmarkResult 类型，用于 JSON 序列化
type BenchmarkResult map[string]JsonResult

func (b *BenchmarkResult) String() (string, error) {
	jsonData, err := json.Marshal(b)
	if err != nil {
		return "", err
	}
	return string(jsonData), nil
}

func ReadResult(path string) (string, error) {
	data, err := os.ReadFile(path)
	if err != nil {
		return "", fmt.Errorf("无法读取结果文件 %q: %w", path, err)
	}
	if err := ValidateResult(data, path); err != nil {
		return "", err
	}
	return string(data), nil
}

func ValidateResult(data []byte, path string) error {
	var results map[string]*JsonResult
	if err := json.Unmarshal(data, &results); err != nil {
		return fmt.Errorf("结果文件 %q 的 JSON 无效: %w", path, err)
	}
	if results == nil {
		return fmt.Errorf("结果文件 %q 必须包含以服务器地址为键的 JSON 对象", path)
	}
	for server, result := range results {
		if result == nil {
			return fmt.Errorf("结果文件 %q 中服务器 %q 的结果必须是 JSON 对象", path, server)
		}
	}
	return nil
}
