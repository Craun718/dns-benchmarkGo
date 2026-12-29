package main

import (
	"bytes"
	"image/color"
	"strings"
	"testing"

	"github.com/NtskwK/dns-benchmarkGo/internal/benchmark"
	"github.com/egoist/mygo/ui"
)

func TestNativeViewOpensResultAndBenchmarksTab(t *testing.T) {
	var ready bytes.Buffer
	app := &Desktop{
		ready:    &ready,
		result:   `{"https://dns.example/dns-query":{"geocode":"US","score":{"total":92.5}},"historical.example":{}}`,
		progress: BenchmarkProgress{Status: "idle"},
	}
	view := ui.NewTester(app.view, 1000, 680)
	defer view.Close()

	if got := strings.TrimSpace(ready.String()); got != benchmark.DesktopReady {
		t.Fatalf("desktop readiness = %q", got)
	}
	for _, address := range []string{"https://dns.example/dns-query", "historical.example"} {
		if _, found := view.Find(address); !found {
			t.Fatalf("initial analysis is missing %q: %v", address, view.Texts())
		}
	}
	tab, start, progress := "Benchmark", "Run benchmark", "Benchmark progress"
	filter, score, latency := "Filters", "Total Score", "Average Latency"
	if _, found := view.Find(tab); !found {
		tab, start, progress = "压测", "开始压测", "压测进度"
		filter, score, latency = "筛选", "总分", "平均延迟"
	}
	bounds := func(label string) ui.Rect {
		t.Helper()
		r, found := view.Find(label)
		if !found {
			t.Fatalf("missing %q in %v", label, view.Texts())
		}
		return r
	}
	view.Frame()
	if left, right := bounds(filter), bounds(score); left.X >= right.X || left.Y > right.Y+10 {
		t.Fatalf("expected the filters left of the metric tabs, got %v and %v", left, right)
	}
	if first, second := bounds(score), bounds(latency); first.X >= second.X || first.Y != second.Y {
		t.Fatalf("expected metrics on the same tab strip, got %v and %v", first, second)
	}
	if err := view.Click(latency); err != nil {
		t.Fatal(err)
	}
	if _, found := view.Find("https://dns.example/dns-query"); !found {
		t.Fatal("switching metrics removed the chart address")
	}
	if err := view.Click(tab); err != nil {
		t.Fatal(err)
	}
	view.Frame()
	domainsLabel, durationLabel := "Domains per server", "Seconds per server"
	if _, found := view.Find(domainsLabel); !found {
		domainsLabel, durationLabel = "每台域名数", "每台时长（秒）"
	}
	if _, found := view.Find(domainsLabel); !found {
		t.Fatalf("default benchmark mode missing %q in %v", domainsLabel, view.Texts())
	}
	if _, found := view.Find(durationLabel); found {
		t.Fatalf("default benchmark mode unexpectedly showed %q", durationLabel)
	}
	if left, right := bounds(progress), bounds(start); left.X >= right.X || left.Y >= right.Y {
		t.Fatalf("expected progress at the upper left of the configuration, got %v and %v", left, right)
	}
	view.Resize(620, 800)
	view.Frame()
	if config, progress := bounds(start), bounds(progress); config.Y >= progress.Y {
		t.Fatalf("expected the narrow configuration above progress, got %v and %v", config, progress)
	}
}

func TestAnalysisRepaintsRetainedBarWhenScaleChanges(t *testing.T) {
	const result = `{
		"a.example":{"geocode":"US","queriesPerSecond":50,"latencyStats":{"meanMs":5}},
		"b.example":{"geocode":"US","queriesPerSecond":10,"latencyStats":{"meanMs":10}}
	}`

	barWidth := func(fromQPS bool) int {
		t.Helper()
		app := &Desktop{result: result}
		view := ui.NewTester(app.view, 1000, 680)
		defer view.Close()

		view.Frame()
		if fromQPS {
			if err := view.Click("QPS"); err != nil {
				t.Fatal(err)
			}
		}
		latency := "Average Latency"
		if _, found := view.Find(latency); !found {
			latency = "平均延迟"
		}
		if err := view.Click(latency); err != nil {
			t.Fatal(err)
		}
		view.Frame()

		label, found := view.Find("b.example")
		if !found {
			t.Fatal("b.example is missing from the latency chart")
		}
		screen := view.Image()
		width := 0
		for x := int(label.X + label.W); x < screen.Bounds().Max.X; x++ {
			pixel := screen.RGBAAt(x, int(label.Center().Y))
			if pixel == (color.RGBA{R: 77, G: 133, B: 202, A: 255}) ||
				pixel == (color.RGBA{R: 115, G: 168, B: 234, A: 255}) {
				width++
			}
		}
		return width
	}

	direct, switched := barWidth(false), barWidth(true)
	if direct == 0 || switched != direct {
		t.Fatalf("10 ms bar is %d px after switching from QPS, want %d px as in the direct latency view", switched, direct)
	}
}
