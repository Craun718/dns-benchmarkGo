package benchmark

import (
	"fmt"
	"math"
	"os"
	"path/filepath"
	"strings"
	"time"

	"github.com/spf13/pflag"
)

// Config 结构体用于存储所有的配置选项
type Config struct {
	LogJSON         bool     // 日志格式
	LogLevel        string   // 日志级别
	PreferIPv4      bool     // 在DNS服务器的域名转换为IP地址过程中优先使用IPv4地址
	ServersDataPath string   // 要测试的服务器数据路径,必须是相对当前程序工作路径的文件路径,文件内部格式是一行一条
	DomainsDataPath string   // 要批量测试的域名列表文件路径，一行一条
	Count           int      // 每台服务器测试的域名数（默认 100；与 Duration 互斥）
	Duration        int      // 每个测试持续时间,单位秒（指定后切换为按时长模式）
	Concurrency     int      // 每个测试并发数
	NoAAAARecord    bool     // 每个测试不解析 AAAA 记录
	Servers         []string // 手动指定要测试的服务器,支持多个
	Workers         int      // 同一时间测试多少个 DNS 服务器
	OutputPath      string   // 输出结果的文件路径,必须是相对当前程序工作路径的文件路径
	// 功能参数
	InputResultJsonPath string // 输入结果 json 文件路径,必须是相对当前程序工作路径的文件路径
	FnGeo               string // 使用 GeoIP 数据库进行 IP 归属地查询
}

const (
	DefaultCount    = 100
	DefaultDuration = 10
)

func DefaultConfig() Config {
	return Config{
		LogLevel: "info", PreferIPv4: true, DomainsDataPath: "@sampleDomains@",
		Count: DefaultCount, Concurrency: 10, Workers: 20,
	}
}

func InitFlags(args []string) (Config, error) {
	cfg := DefaultConfig()
	flag := pflag.NewFlagSet("dns-benchmarkGo", pflag.ContinueOnError)
	flag.BoolVar(&cfg.LogJSON, "json", false, "\x1b[32m以json格式输出日志\x1b[0m\n")
	flag.StringVarP(&cfg.LogLevel, "level", "l", cfg.LogLevel, "\x1b[32m日志级别\n可选 debug,info,warn,error,fatal,panic\x1b[0m\n")
	flag.BoolVar(&cfg.PreferIPv4, "prefer-ipv4", cfg.PreferIPv4, "\x1b[32m在DNS服务器的域名转换为IP地址过程中优先使用IPv4地址\x1b[0m\n")
	flag.StringVarP(&cfg.ServersDataPath, "file", "f", "", "\x1b[32m要批量测试的服务器数据存储的文件路径\n必须是相对当前程序工作路径的文件路径\n文件内部格式是一行一条\x1b[0m\n")
	flag.StringSliceVarP(&cfg.Servers, "server", "s", []string{}, "\x1b[32m手动指定要测试的服务器,支持多个\x1b[0m\n")
	flag.StringVarP(&cfg.DomainsDataPath, "domains", "d", cfg.DomainsDataPath, "\x1b[32m要批量测试的域名数据存储的文件路径\n文件内部格式是一行一条\n不修改则使用内置的10000个热门域名\x1b[0m\n")
	flag.IntVarP(&cfg.Count, "count", "n", cfg.Count, "\x1b[32m每台服务器测试的域名数（默认模式，与 --duration 互斥）\x1b[0m\n")
	flag.IntVarP(&cfg.Duration, "duration", "t", cfg.Duration, "\x1b[32m每台服务器压测持续时间,单位秒（指定后切换为按时长模式）\x1b[0m\n")
	flag.IntVarP(&cfg.Concurrency, "concurrency", "c", cfg.Concurrency, "\x1b[32m每个测试并发数\x1b[0m\n")
	flag.IntVarP(&cfg.Workers, "worker", "w", cfg.Workers, "\x1b[32m同一时间测试多少个 DNS 服务器\x1b[0m\n")
	flag.BoolVar(&cfg.NoAAAARecord, "no-aaaa", false, "\x1b[32m每个测试不解析 AAAA 记录\x1b[0m\n")
	flag.StringVarP(&cfg.OutputPath, "output", "o", "", "\x1b[32m输出结果的文件路径\n必须是相对当前程序工作路径的文件路径\n不指定则输出到当前工作路径下的 dnspy_result_<当前时间>.json\x1b[0m\n")
	flag.StringVarP(&cfg.FnGeo, "geo", "g", "", "\x1b[32m独立功能: 使用 GeoIP 数据库进行 IP 或域名归属地查询\x1b[0m\n")
	flag.Bool("cli", false, "")
	_ = flag.MarkHidden("cli")
	// 使用说明
	flag.SetOutput(os.Stdout)
	flag.Usage = func() {
		fmt.Print(
			"dns-benchmarkGo\n\n" +
				"Homepage: https://github.com/NtskwK/dns-benchmarkGo\n\n" +
				"使用示例:\n\n" +
				"\x1b[33mdns-benchmarkGo\x1b[0m\n\n" +
				"\x1b[32m使用内置的世界所有域名直接启动测试\x1b[0m\n\n" +
				"\x1b[33mdns-benchmarkGo -s 114.114.114.114\x1b[0m\n\n" +
				"\x1b[32m测试单个服务器\x1b[0m\n\n" +
				"\x1b[33mdns-benchmarkGo dns-benchmarkGo_benchmark_2024-10-22-08-18.json\x1b[0m\n\n" +
				"\x1b[32m对测试结果进行可视化分析\x1b[0m\n\n" +
				"图形界面: dns-benchmarkGo-gui [result.json]\n\n" +
				"参数说明:\n")
		flag.PrintDefaults()
	}

	if err := flag.Parse(args); err != nil {
		return cfg, err
	}

	positionals := flag.Args()
	if len(positionals) > 0 {
		if len(positionals) != 1 || !strings.EqualFold(filepath.Ext(positionals[0]), ".json") {
			return cfg, fmt.Errorf("位置参数必须是单个 .json 结果文件")
		}
		for _, name := range []string{"server", "file", "domains", "count", "duration", "concurrency", "worker", "no-aaaa", "output", "prefer-ipv4", "geo"} {
			if flag.Changed(name) {
				return cfg, fmt.Errorf("打开结果文件时不能使用 --%s", name)
			}
		}
		cfg.InputResultJsonPath = positionals[0]
		return cfg, nil
	}
	if cfg.FnGeo != "" {
		return cfg, nil
	}
	countSet := flag.Changed("count")
	durationSet := flag.Changed("duration")
	if countSet && durationSet {
		return cfg, fmt.Errorf("--count (-n) 和 --duration (-t) 不能同时指定")
	}
	if durationSet {
		const maxDurationSeconds = int64(math.MaxInt64) / int64(time.Second)
		if cfg.Duration <= 0 || int64(cfg.Duration) > maxDurationSeconds {
			return cfg, fmt.Errorf("--duration (-t) 必须在 1 到 %d 秒之间", maxDurationSeconds)
		}
		cfg.Count = 0
	} else if countSet && cfg.Count <= 0 {
		return cfg, fmt.Errorf("--count (-n) 必须大于 0")
	}

	return cfg, cfg.ValidateBenchmark()
}

func (cfg Config) ValidateBenchmark() error {
	if cfg.Workers <= 0 {
		return fmt.Errorf("--worker (-w) 必须大于 0")
	}
	if cfg.Concurrency <= 0 || uint64(cfg.Concurrency) > math.MaxUint32 {
		return fmt.Errorf("--concurrency (-c) 必须在 1 到 %d 之间", uint64(math.MaxUint32))
	}
	if cfg.Count < 0 {
		return fmt.Errorf("--count (-n) 必须大于 0")
	}
	const maxDurationSeconds = int64(math.MaxInt64) / int64(time.Second)
	if cfg.Duration < 0 || int64(cfg.Duration) > maxDurationSeconds {
		return fmt.Errorf("--duration (-t) 必须在 1 到 %d 秒之间", maxDurationSeconds)
	}
	if cfg.Count > 0 && cfg.Duration > 0 {
		return fmt.Errorf("--count (-n) 和 --duration (-t) 不能同时指定")
	}
	if cfg.Count == 0 && cfg.Duration == 0 {
		return fmt.Errorf("必须指定 --count (-n) 或 --duration (-t)")
	}

	return nil
}
