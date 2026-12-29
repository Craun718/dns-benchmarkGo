package main

import (
	"bufio"
	"context"
	"errors"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"strings"
	"time"

	"github.com/NtskwK/dns-benchmarkGo/utils"
	log "github.com/sirupsen/logrus"
	flag "github.com/spf13/pflag"
)

func main() {
	InitLog(false, "info")
	if err := run(os.Args[1:], os.Stdin); err != nil && !errors.Is(err, flag.ErrHelp) {
		if log.IsLevelEnabled(log.ErrorLevel) {
			log.WithError(err).Error("程序退出")
		} else {
			fmt.Fprintln(os.Stderr, err)
		}
		os.Exit(1)
	}
}

func run(args []string, input io.Reader) error {
	cfg, err := InitFlags(args)
	InitLog(cfg.LogJSON, cfg.LogLevel)
	if err != nil {
		return err
	}

	switch {
	case cfg.FnGeo != "":
		geoDB, err := InitGeoDB()
		if err != nil {
			return fmt.Errorf("无法打开 GeoIP 数据库: %w", err)
		}
		defer geoDB.Close()
		ip, country, err := CheckGeo(geoDB, cfg.FnGeo, cfg.PreferIPv4)
		if err != nil {
			return fmt.Errorf("GeoIP 查询失败: %w", err)
		}
		log.WithFields(log.Fields{"IP": ip, "Code": country}).Info("查询结果")
		return nil
	case cfg.InputResultJsonPath != "":
		result, err := readResult(cfg.InputResultJsonPath)
		if err != nil {
			return err
		}
		return openAnalysis(result)
	}

	answers := bufio.NewReader(input)
	result, err := runBenchmark(cfg, answers)
	if err != nil {
		return err
	}
	log.Info("是否使用默认浏览器打开可视化数据分析网站[Y/n]")
	var answer string
	fmt.Fscanln(answers, &answer)
	if strings.EqualFold(answer, "n") {
		return nil
	}
	return openAnalysis(result)
}

func runBenchmark(cfg Config, input io.Reader) (string, error) {
	started := time.Now()
	resultJSON, err := benchmark(context.Background(), cfg, input, nil)
	if err != nil {
		return "", err
	}
	path := cfg.OutputPath
	if path == "" {
		path = fmt.Sprintf("dnspy_result_%s.json", started.Local().Format("2006-01-02-15-04-05"))
	} else if filepath.Ext(path) != ".json" {
		path += ".json"
	}
	if err := writeResult(path, resultJSON); err != nil {
		return "", fmt.Errorf("无法写入结果文件 %q: %w", path, err)
	}
	log.WithField("输出文件", path).Info("测试结果已输出到文件")
	return resultJSON, nil
}

func loadServers(cfg Config, input io.Reader) ([]string, error) {
	path := cfg.ServersDataPath
	if path == "" && len(cfg.Servers) > 0 {
		return cfg.Servers, nil
	}
	if path == "" {
		if input == nil {
			return nil, errors.New("请指定 DNS 服务器或选择内置列表")
		}
		log.Info("是否使用内置的世界 DNS 服务器数据开始测试(服务器很多,需要测试一段时间)? [y/N]")
		var answer string
		fmt.Fscanln(input, &answer)
		if !strings.EqualFold(answer, "y") {
			return nil, errors.New("请用 -f 或 -s 指定 DNS 服务器")
		}
		path = "@sampleServers@"
	}
	var servers []string
	var err error
	if path == "@sampleServers@" {
		var data []byte
		data, err = GetSampleServersData()
		if err == nil {
			servers, err = utils.FormatListData(&data)
		}
	} else {
		servers, err = utils.FormatListFile(path)
	}
	if err != nil {
		return nil, fmt.Errorf("无法读取服务器列表 %q: %w", path, err)
	}
	if len(servers) == 0 {
		return nil, fmt.Errorf("服务器列表 %q 没有可用条目", path)
	}
	return servers, nil
}

func loadDomains(path string) ([]string, error) {
	var data []byte
	var err error
	if path == "@sampleDomains@" {
		data, err = GetDomainsData()
	} else {
		data, err = os.ReadFile(path)
	}
	if err != nil {
		return nil, fmt.Errorf("无法读取域名列表 %q: %w", path, err)
	}
	domains, err := utils.FormatListData(&data)
	if err != nil {
		return nil, fmt.Errorf("无法解析域名列表 %q: %w", path, err)
	}
	if len(domains) == 0 {
		return nil, fmt.Errorf("域名列表 %q 没有可用条目", path)
	}
	for i, domain := range domains {
		// dnspyre reads the snapshot with a Scanner using its default token limit.
		if len(domain) >= bufio.MaxScanTokenSize {
			return nil, fmt.Errorf("域名列表 %q 的第 %d 个条目过长", path, i+1)
		}
	}
	return domains, nil
}

func writeResult(path, result string) error {
	info, err := os.Stat(path)
	if err != nil && !errors.Is(err, os.ErrNotExist) {
		return err
	}

	file, err := os.CreateTemp(filepath.Dir(path), ".dnspy-result-*")
	if err != nil {
		return err
	}
	defer os.Remove(file.Name())
	defer file.Close()
	if _, err := file.WriteString(result); err != nil {
		return err
	}
	if info != nil && info.Mode().IsRegular() {
		if err := file.Chmod(info.Mode().Perm()); err != nil {
			return err
		}
	}
	if err := file.Sync(); err != nil {
		return err
	}
	if err := file.Close(); err != nil {
		return err
	}
	return os.Rename(file.Name(), path)
}
