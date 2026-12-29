package benchmark

import (
	"fmt"
	"io/fs"
	"net"
	"net/http"
	"os"
	"time"

	log "github.com/sirupsen/logrus"
	"github.com/skratchdot/open-golang/open"
)

const analysisAddress = "127.0.0.1:8007"

func analysisHandler(resultJSON string, frontend fs.FS) http.Handler {
	mux := http.NewServeMux()
	if frontend != nil {
		mux.Handle("GET /", http.FileServerFS(frontend))
	} else {
		mux.HandleFunc("GET /", func(w http.ResponseWriter, r *http.Request) {
			http.Redirect(w, r, "/api/data", http.StatusTemporaryRedirect)
		})
	}
	mux.HandleFunc("GET /api/data", func(w http.ResponseWriter, _ *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		w.Write([]byte(resultJSON))
	})
	return mux
}

func openAnalysis(resultJSON string, frontend fs.FS) error {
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
		Handler:           analysisHandler(resultJSON, frontend),
		ReadHeaderTimeout: 5 * time.Second,
	}
	return server.Serve(listener)
}
