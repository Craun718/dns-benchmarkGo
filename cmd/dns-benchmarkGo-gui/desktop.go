package main

import (
	"context"
	_ "embed"
	"errors"
	"fmt"
	"io"
	"path/filepath"
	"runtime"
	"strings"
	"sync"

	"github.com/NtskwK/dns-benchmarkGo"
	"github.com/egoist/mygo"
	"github.com/egoist/mygo/transfer"
	log "github.com/sirupsen/logrus"
)

//go:embed icon.png
var appIcon []byte

type ServerProgress struct {
	Server string `json:"server"`
	Status string `json:"status"`
}

type BenchmarkProgress struct {
	Status  string           `json:"status"`
	Error   string           `json:"error,omitempty"`
	Servers []ServerProgress `json:"servers"`
}

type Desktop struct {
	mu       sync.Mutex
	progress BenchmarkProgress
	result   string
	cancel   context.CancelFunc
	done     chan struct{}
	ready    io.Writer
	window   *mygo.Window
	closing  bool
}

func runDesktop(result string, ready io.Writer) error {
	app := &Desktop{result: result, ready: ready, progress: BenchmarkProgress{Status: "idle"}}
	defer app.stop()
	mygo.SetFrontend(benchmark.Frontend)
	mygo.Bind(app)
	mygo.App.SetName("DNS Benchmark")
	mygo.App.WhenReady(func() {
		app.window = mygo.NewWindow(mygo.WindowOptions{Title: "DNS Benchmark", URL: "/", Width: 1000, Height: 680})
		var err error
		if runtime.GOOS == "darwin" {
			err = mygo.App.Dock.SetIcon(appIcon)
		} else {
			err = app.window.SetIcon(appIcon)
		}
		if err != nil {
			log.WithError(err).Warn("无法设置应用图标")
		}
	})
	mygo.App.OnWillQuit(func(*mygo.QuitEvent) { app.beginShutdown() })
	return mygo.App.Run()
}

func (d *Desktop) Ready() error {
	d.mu.Lock()
	defer d.mu.Unlock()
	if d.ready == nil {
		return nil
	}
	_, err := fmt.Fprintln(d.ready, benchmark.DesktopReady)
	d.ready = nil
	return err
}

func (d *Desktop) Defaults() benchmark.Config { return benchmark.DefaultConfig() }

func (d *Desktop) Start(cfg benchmark.Config) error {
	if err := cfg.ValidateBenchmark(); err != nil {
		return err
	}
	d.mu.Lock()
	defer d.mu.Unlock()
	if d.closing {
		return errors.New("the desktop window is closing")
	}
	if d.done != nil {
		return errors.New("a benchmark is already running")
	}
	ctx, cancel := context.WithCancel(context.Background())
	d.cancel = cancel
	d.done = make(chan struct{})
	d.progress = BenchmarkProgress{Status: "running"}
	go d.run(ctx, cancel, cfg)
	return nil
}

func (d *Desktop) run(ctx context.Context, cancel context.CancelFunc, cfg benchmark.Config) {
	defer cancel()
	result, err := benchmark.Benchmark(ctx, cfg, nil, func(index int, server, status string, total int) {
		d.mu.Lock()
		defer d.mu.Unlock()
		if d.progress.Servers == nil {
			d.progress.Servers = make([]ServerProgress, total)
		}
		d.progress.Servers[index] = ServerProgress{Server: server, Status: status}
	})
	d.mu.Lock()
	defer d.mu.Unlock()
	switch {
	case ctx.Err() != nil:
		d.progress.Status = "cancelled"
		for i := range d.progress.Servers {
			if d.progress.Servers[i].Status == "queued" {
				d.progress.Servers[i].Status = "cancelled"
			}
		}
	case err != nil:
		d.progress.Status = "failed"
		d.progress.Error = err.Error()
	default:
		d.result = result
		d.progress.Status = "completed"
	}
	close(d.done)
	d.done = nil
}

func (d *Desktop) Progress() BenchmarkProgress {
	d.mu.Lock()
	defer d.mu.Unlock()
	progress := d.progress
	progress.Servers = append([]ServerProgress(nil), progress.Servers...)
	return progress
}

func (d *Desktop) Cancel() {
	d.mu.Lock()
	defer d.mu.Unlock()
	if d.done != nil {
		d.progress.Status = "cancelling"
		d.cancel()
	}
}

func (d *Desktop) beginShutdown() chan struct{} {
	d.mu.Lock()
	defer d.mu.Unlock()
	d.closing = true
	done := d.done
	if done != nil {
		d.cancel()
	}
	return done
}

func (d *Desktop) stop() {
	if done := d.beginShutdown(); done != nil {
		<-done
	}
}

func (d *Desktop) Result() string {
	d.mu.Lock()
	defer d.mu.Unlock()
	return d.result
}

func (d *Desktop) ChooseList() (string, error) {
	return d.pickFile(nil)
}

func (d *Desktop) BuiltinServers() ([]string, error) {
	return benchmark.LoadServers(benchmark.Config{ServersDataPath: "@sampleServers@"}, nil)
}

var jsonFilter = []mygo.FileFilter{{Name: "JSON", Extensions: []string{"json"}}}

func (d *Desktop) Import() (string, error) {
	path, err := d.pickFile(jsonFilter)
	if err != nil || path == "" {
		return "", err
	}
	result, err := benchmark.ReadResult(path)
	if err != nil {
		return "", err
	}
	d.mu.Lock()
	defer d.mu.Unlock()
	if d.done != nil {
		return "", errors.New("a benchmark is already running")
	}
	d.result = result
	return result, nil
}

func (d *Desktop) Save() error {
	result := d.Result()
	if result == "" {
		return errors.New("no benchmark result to save")
	}
	path, err := mygo.Dialog.Save(mygo.SaveDialogOptions{
		Parent: d.window, DefaultPath: "dnspy_result.json", Filters: jsonFilter,
	})
	if err != nil || path == "" {
		return err
	}
	if !strings.EqualFold(filepath.Ext(path), ".json") {
		path += ".json"
	}
	return benchmark.WriteResult(path, result)
}

func (d *Desktop) Copy(text string) error {
	return mygo.Clipboard.Write(transfer.TextData(text))
}

func (d *Desktop) pickFile(filters []mygo.FileFilter) (string, error) {
	paths, err := mygo.Dialog.Open(mygo.OpenDialogOptions{Parent: d.window, Filters: filters})
	if err != nil || len(paths) == 0 {
		return "", err
	}
	return paths[0], nil
}
