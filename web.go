package benchmark

import (
	"embed"
	"encoding/json"
	"fmt"
	"io/fs"
	"net"
	"net/http"
	"os"
	"time"

	"github.com/NtskwK/dns-benchmarkGo/utils"
	log "github.com/sirupsen/logrus"
	"github.com/skratchdot/open-golang/open"
)

const analysisAddress = "127.0.0.1:8007"

//go:embed web/dist
var embeddedWeb embed.FS

var Frontend, _ = fs.Sub(embeddedWeb, "web/dist")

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
	var results map[string]*utils.JsonResult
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

func analysisHandler(resultJSON string) http.Handler {
	mux := http.NewServeMux()
	mux.Handle("GET /", http.FileServerFS(Frontend))
	mux.HandleFunc("GET /api/data", func(w http.ResponseWriter, _ *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		w.Write([]byte(resultJSON))
	})
	return mux
}

func openAnalysis(resultJSON string) error {
	listener, err := net.Listen("tcp4", analysisAddress)
	if err != nil {
		return fmt.Errorf("无法在 %s 启动分析面板: %w", analysisAddress, err)
	}
	url := "http://" + listener.Addr().String()
	log.WithField("URL", url).Info("打开数据分析面板")
	go func() {
		if err := open.Run(url); err != nil {
			fmt.Fprintf(os.Stderr, "无法打开默认浏览器，可手动访问 %s: %v\n", url, err)
		}
	}()
	server := &http.Server{
		Handler:           analysisHandler(resultJSON),
		ReadHeaderTimeout: 5 * time.Second,
	}
	return server.Serve(listener)
}
