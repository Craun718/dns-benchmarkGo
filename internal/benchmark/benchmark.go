package benchmark

import (
	"context"
	"errors"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"strings"
	"sync"

	log "github.com/sirupsen/logrus"
)

func Benchmark(ctx context.Context, cfg Config, input io.Reader, progress func(index int, server, status string, total int)) (string, error) {
	if err := cfg.ValidateBenchmark(); err != nil {
		return "", err
	}
	if err := ctx.Err(); err != nil {
		return "", err
	}
	servers, err := LoadServers(cfg, input)
	if err != nil {
		return "", err
	}
	domains, err := loadDomains(cfg.DomainsDataPath)
	if err != nil {
		return "", err
	}

	tempDir, err := os.MkdirTemp("", "dnspy")
	if err != nil {
		return "", fmt.Errorf("无法创建临时目录: %w", err)
	}
	defer os.RemoveAll(tempDir)
	var domainsPath string
	var selectedDomains []string
	if cfg.Duration > 0 {
		domainsPath = filepath.Join(tempDir, "domains")
		if err := os.WriteFile(domainsPath, []byte(strings.Join(domains, "\n")+"\n"), 0600); err != nil {
			return "", fmt.Errorf("无法写入本次压测的域名列表: %w", err)
		}
	} else {
		selectedDomains = selectDomains(domains, cfg.Count, cfg.DomainsDataPath == "@sampleDomains@")
	}

	geoDB, err := InitGeoDB()
	if err != nil {
		return "", fmt.Errorf("无法打开 GeoIP 数据库: %w", err)
	}
	defer geoDB.Close()

	log.Infof("需要测试的服务器数量: %d", len(servers))
	results := make(BenchmarkResult, len(servers))
	var mu sync.Mutex
	var wg sync.WaitGroup
	if progress != nil {
		for index, server := range servers {
			progress(index, server, "queued", len(servers))
		}
	}
	semaphore := make(chan struct{}, min(cfg.Workers, len(servers)))
dispatch:
	for index, server := range servers {
		select {
		case semaphore <- struct{}{}:
		case <-ctx.Done():
			break dispatch
		}
		if ctx.Err() != nil {
			<-semaphore
			break
		}
		wg.Add(1)
		go func() {
			defer wg.Done()
			defer func() { <-semaphore }()
			if progress != nil {
				progress(index, server, "running", len(servers))
			}
			result := runDnspyreContext(ctx, geoDB, server, runOptions{
				preferIPv4:  cfg.PreferIPv4,
				noAAAA:      cfg.NoAAAARecord,
				domainsPath: domainsPath,
				domains:     selectedDomains,
				tempDir:     tempDir,
				duration:    cfg.Duration,
				concurrency: cfg.Concurrency,
			})
			status := "completed"
			switch {
			case ctx.Err() != nil:
				status = "cancelled"
			case result.Score.Total == 0:
				status = "failed"
			}
			mu.Lock()
			if results[server].TotalRequests == 0 || result.TotalRequests > 0 {
				results[server] = result
			}
			mu.Unlock()
			if progress != nil {
				progress(index, server, status, len(servers))
			}
		}()
	}
	wg.Wait()
	if err := ctx.Err(); err != nil {
		return "", err
	}
	var totalRequests int64
	for _, result := range results {
		totalRequests += result.TotalRequests
	}
	if totalRequests == 0 {
		return "", errors.New("压测未发出任何 DNS 查询")
	}

	resultJSON, err := results.String()
	if err != nil {
		return "", fmt.Errorf("无法编码压测结果: %w", err)
	}
	return resultJSON, nil
}
