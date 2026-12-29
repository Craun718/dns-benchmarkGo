package main

import (
	"fmt"
	"slices"
	"strconv"
	"strings"
	"time"

	"github.com/NtskwK/dns-benchmarkGo/internal/benchmark"
	"github.com/egoist/mygo"
	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
	log "github.com/sirupsen/logrus"
)

type locale string

func (l locale) text(en, zh string) string {
	if l == "zh" {
		return zh
	}
	return en
}

var (
	canvasColor  = s.LightDark(s.Hex("#fefefe"), s.Hex("#232429"))
	toolbarColor = s.LightDark(s.Hex("#f7f7f8"), s.Hex("#2c2d33"))
	inputColor   = s.LightDark(s.Hex("#fff"), s.Hex("#34353d"))
	panelColor   = s.LightDark(s.Hex("#f3f3f5"), s.Hex("#292a30"))
	lineColor    = s.LightDark(s.Hex("#e5e5e7"), s.Hex("#3b3c40"))
	pickedColor  = s.LightDark(s.Hex("#e7e7eb"), s.Hex("#41424a"))
	hoverColor   = s.LightDark(s.Hex("#ebebee"), s.Hex("#3a3b43"))
	inkColor     = s.LightDark(s.Hex("#202127"), s.Hex("#f1f1f4"))
	mutedColor   = s.LightDark(s.Hex("#5e606b"), s.Hex("#b1b2bd"))
	accentColor  = s.LightDark(s.Hex("#0867d7"), s.Hex("#1965c0"))

	heading = s.Of(s.FontSize(15), s.FontWeight(s.Semibold))
	muted   = s.Of(s.FontSize(12), s.TextColor(mutedColor))
	fill    = s.Of(s.Grow(1), s.Height(0), s.MinHeight(0))
	oneLine = s.SingleLine(true)
	control = s.Of(s.Height(29), s.Padding(3, 9), s.Radius(6))
	input   = s.Of(control, s.Background(inputColor))
	quiet   = s.Of(control, s.Background(s.Transparent), s.BorderWidth(0),
		s.Hover(s.Background(hoverColor)))
	primary = s.Of(control, s.Background(accentColor), s.TextColor(s.Hex("#fff")))
)

func selectionStyle(selected func() bool) s.Attr {
	return s.Dynamic(func() s.Attr {
		if selected() {
			return s.Of(s.Background(pickedColor), s.TextColor(inkColor), s.FontWeight(s.Semibold),
				s.Hover(s.Background(pickedColor)))
		}
		return s.TextColor(mutedColor)
	})
}

type desktopView struct {
	desktop  *Desktop
	context  *ui.Context
	tab      *ui.Signal[string]
	lang     *ui.Signal[string]
	width    ui.Reader[ui.Size]
	logo     *ui.Bitmap
	dialog   *ui.Signal[bool]
	progress *ui.Signal[BenchmarkProgress]
	form     benchmarkForm
	analysis analysisView
	poll     func()
}

type benchmarkForm struct {
	source, servers, serverFile, domains     *ui.Signal[string]
	mode, count, duration, concurrency, workers *ui.Signal[string]
	ipv4, noAAAA                             *ui.Signal[bool]
}

func (d *Desktop) view() {
	lang := "en"
	if languages := mygo.App.PreferredLanguages(); len(languages) > 0 && strings.HasPrefix(strings.ToLower(languages[0]), "zh") {
		lang = "zh"
	}
	cfg := benchmark.DefaultConfig()
	rows, regions, err := decodeAnalysis(d.Result())
	if err != nil {
		log.WithError(err).Error("无法显示初始分析结果")
	}
	tab := "benchmark"
	if rows != nil {
		tab = "analysis"
	}
	v := &desktopView{
		desktop: d, context: ui.Current(), tab: ui.NewSignal(tab), lang: ui.NewSignal(lang),
		dialog: ui.NewSignal(false),
		progress: ui.NewSignalFunc(d.Progress(), func(a, b BenchmarkProgress) bool {
			return a.Status == b.Status && a.Error == b.Error && slices.Equal(a.Servers, b.Servers)
		}),
		form: benchmarkForm{
			source: ui.NewSignal("manual"), servers: ui.NewSignal(""), serverFile: ui.NewSignal(""),
			domains: ui.NewSignal(cfg.DomainsDataPath), mode: ui.NewSignal("count"),
			count: ui.NewSignal(strconv.Itoa(cfg.Count)), duration: ui.NewSignal(strconv.Itoa(benchmark.DefaultDuration)),
			concurrency: ui.NewSignal(strconv.Itoa(cfg.Concurrency)), workers: ui.NewSignal(strconv.Itoa(cfg.Workers)),
			ipv4: ui.NewSignal(cfg.PreferIPv4), noAAAA: ui.NewSignal(cfg.NoAAAARecord),
		},
		analysis: newAnalysisView(rows, regions),
	}

	v.logo, _ = ui.DecodeBitmap(appIcon)
	ui.OnCleanup(func() {
		if v.poll != nil {
			v.poll()
		}
	})
	ready := false
	ui.AfterFrame(func() {
		if !ready {
			ready = true
			if err := d.Ready(); err != nil {
				log.WithError(err).Warn("无法发送桌面启动确认")
			}
		}
	})

	root := ui.Column().Style(s.Width(s.Fill), s.Height(s.Fill), s.Background(canvasColor),
		s.FontSize(13), s.TextColor(inkColor))
	v.width = root.Size()
	root.Children(func() {
		ui.DynamicOn(v.lang.Get, func(language string) {
			l := locale(language)
			v.toolbar(l)
			ui.Show(func() bool { return v.tab.Get() == "benchmark" }, func() { v.benchmark(l) })
			ui.Show(func() bool { return v.tab.Get() == "analysis" }, func() { v.analysisPanel(l) })
		})
	})
}

func isRunning(status string) bool { return status == "running" || status == "cancelling" }

func (v *desktopView) busy() bool { return v.dialog.Get() || isRunning(v.progress.Get().Status) }

func (v *desktopView) withDialog(action func() error) {
	v.dialog.Set(true)
	defer v.dialog.Set(false)
	if err := action(); err != nil {
		v.context.Toast(err.Error())
	}
}

func (v *desktopView) showResult(result string) {
	if err := v.analysis.load(result); err != nil {
		v.context.Toast(err.Error())
		return
	}
	v.tab.Set("analysis")
}

func (v *desktopView) toolbar(l locale) {
	ui.Row().Style(s.Align(s.Center), s.Wrap(true), s.GapX(22), s.MinHeight(52), s.Dynamic(func() s.Attr {
		if v.isNarrow(680) {
			return s.GapX(12)
		}
		return s.GapX(22)
	}),
		s.Padding(0, 18), s.NoShrink(true), s.Background(toolbarColor),
		s.BorderColor(lineColor), s.BorderWidth(0, 0, 1, 0)).Children(func() {
		ui.Row().Style(s.Gap(10), s.Align(s.Center), s.Height(51)).Children(func() {
			if v.logo != nil {
				ui.Image(v.logo).Style(s.Width(32), s.Height(32))
			}
			ui.Text("DNS Benchmark").Style(s.FontWeight(s.Semibold), oneLine)
		})
		ui.Row().Style(s.Gap(3)).Children(func() {
			for _, tab := range []struct{ key, label string }{
				{"benchmark", l.text("Benchmark", "压测")}, {"analysis", l.text("Analysis", "分析")},
			} {
				ui.Button(tab.label).Style(quiet, selectionStyle(func() bool { return v.tab.Get() == tab.key })).
					Disabled(func() bool { return tab.key == "analysis" && !v.analysis.loaded.Get() }).
					OnClick(func() { v.tab.Set(tab.key) })
			}
		})
		ui.Row().Style(s.Align(s.Center), s.Gap(8), s.Padding(6, 0), s.Margin(0, 0, 0, s.AutoMargin)).Children(func() {
			ui.Button(l.text("Open JSON…", "打开 JSON…")).Style(quiet).Disabled(v.busy).OnClick(func() {
				v.withDialog(func() error {
					result, err := v.desktop.Import()
					if err == nil && result != "" {
						v.showResult(result)
					}
					return err
				})
			})
			ui.Button(l.text("Save JSON", "保存 JSON")).Style(quiet).Disabled(func() bool {
				return v.dialog.Get() || !v.analysis.loaded.Get()
			}).OnClick(func() { v.withDialog(v.desktop.Save) })
			ui.SelectNamed(v.lang, []string{"en", "zh"}, func(lang string) string {
				return locale(lang).text("English", "中文")
			}).Style(quiet, s.Width(72), s.MinWidth(0)).Label(l.text("Language", "语言"))
			dark := func() bool { return v.context.Theme().Dark }
			ui.Button(func() string {
				if dark() {
					return "☀"
				}
				return "☾"
			}).Style(quiet, s.Width(28), s.Padding(0), s.FontSize(16)).
				Label(l.text("Toggle theme", "切换主题")).Tooltip(l.text("Toggle theme", "切换主题")).
				OnClick(func() {
					if dark() {
						v.context.SetTheme(ui.LightTheme())
					} else {
						v.context.SetTheme(ui.DarkTheme())
					}
				})
		})
	})
}

func (v *desktopView) isNarrow(breakpoint float32) bool {
	width := v.width.Get().Width
	return width > 0 && width < breakpoint
}

func (v *desktopView) benchmark(l locale) {
	config := s.Of(s.Padding(22, 18), s.Gap(16), s.Background(panelColor), s.BorderColor(lineColor))
	ui.DynamicOn(func() bool { return !v.isNarrow(681) }, func(wide bool) {
		if !wide {
			ui.ScrollView().Style(fill).Children(func() {
				ui.Column().Style(config, s.BorderWidth(0, 0, 1, 0)).Children(func() { v.benchmarkForm(l) })
				ui.Column().Style(s.Height(380)).Children(func() { v.progressPanel(l) })
			})
			return
		}
		ui.Row().Style(fill, s.Align(s.Stretch)).Children(func() {
			ui.Column().Style(s.Grow(1), s.Width(0)).Children(func() { v.progressPanel(l) })
			ui.ScrollView().Style(config, s.Width(340), s.NoShrink(true), s.BorderWidth(0, 0, 0, 1)).
				Children(func() { v.benchmarkForm(l) })
		})
	})
}

func field(label string, build func()) {
	ui.Column().Style(s.Gap(7)).Children(func() {
		ui.Text(label).Style(s.FontWeight(s.Medium))
		build()
	})
}

func (v *desktopView) benchmarkForm(l locale) {
	f := &v.form
	ui.Column().Style(s.Gap(15)).Disabled(v.busy).Children(func() {
		source := l.text("Server source", "服务器来源")
		field(source, func() {
			ui.SelectNamed(f.source, []string{"manual", "file"}, func(key string) string {
				if key == "file" {
					return l.text("From file", "从文件读取")
				}
				return l.text("Enter servers", "手动输入")
			}).Style(input).Label(source)
		})
		ui.Show(func() bool { return f.source.Get() == "manual" }, func() {
			servers := l.text("Servers", "服务器地址")
			ui.Column().Style(s.Gap(6)).Children(func() {
				ui.Row().Style(s.Align(s.Center), s.Justify(s.SpaceBetween)).Children(func() {
					ui.Text(servers).Style(s.FontWeight(s.Medium))
					ui.Button(l.text("Add Built-in Servers", "添加内置服务器")).Style(input).OnClick(v.addBuiltin)
				})
				ui.TextArea(f.servers).Placeholder("1.1.1.1\n8.8.8.8").Label(servers).Style(s.Height(82), s.Background(inputColor), s.Font("monospace"), s.FontSize(12))
			})
		})
		ui.Show(func() bool { return f.source.Get() == "file" }, func() {
			v.filePicker(l, f.serverFile, "")
		})
		field(l.text("Domain list", "域名列表"), func() {
			v.filePicker(l, f.domains, l.text("Built-in domains", "内置域名"))
			ui.Show(func() bool { return f.domains.Get() != "@sampleDomains@" }, func() {
				ui.Button(l.text("Use built-in domains", "使用内置域名")).
					Style(quiet, s.AlignSelf(s.Start), s.Padding(0), s.Height(20), s.TextColor(accentColor)).OnClick(func() {
					f.domains.Set("@sampleDomains@")
				})
			})
		})
		mode := l.text("Test mode", "测试模式")
		field(mode, func() {
			ui.SelectNamed(f.mode, []string{"count", "duration"}, func(key string) string {
				if key == "duration" {
					return l.text("Fixed duration", "固定时长")
				}
				return l.text("Fixed domain count", "固定域名数")
			}).Style(input).Label(mode)
		})
		ui.Column().Style(s.Gap(6)).Children(func() {
			numberRow := func(label string, value *ui.Signal[string]) {
				ui.Row().Style(s.Align(s.Center), s.Justify(s.SpaceBetween)).Children(func() {
					ui.Text(label).Style(s.FontWeight(s.Medium), oneLine)
					ui.TextInput(value).Label(label).Style(control, s.Background(inputColor), s.Width(72), s.MinWidth(0))
				})
			}
			ui.Show(func() bool { return f.mode.Get() == "count" }, func() {
				numberRow(l.text("Domains per server", "每台域名数"), f.count)
			})
			ui.Show(func() bool { return f.mode.Get() == "duration" }, func() {
				numberRow(l.text("Seconds per server", "每台时长（秒）"), f.duration)
			})
			numberRow(l.text("Queries in parallel", "查询并发"), f.concurrency)
			numberRow(l.text("Servers in parallel", "服务器并发"), f.workers)
		})
		ui.Column().Style(s.Gap(9)).Children(func() {
			ui.Checkbox(f.ipv4, l.text("Prefer IPv4", "优先使用 IPv4"))
			ui.Checkbox(f.noAAAA, l.text("Skip AAAA queries", "跳过 AAAA 查询"))
		})
	})
	ui.Row().Style(s.Gap(8), s.Padding(12, 0, 0), s.MarginTop(3), s.BorderColor(lineColor), s.BorderWidth(1, 0, 0, 0)).Children(func() {
		ui.PrimaryButton(l.text("Run benchmark", "开始压测")).Style(primary).Disabled(v.busy).OnClick(func() { v.start(l) })
		ui.Show(func() bool { return isRunning(v.progress.Get().Status) }, func() {
			ui.Button(l.text("Cancel", "取消")).Style(control).Disabled(func() bool {
				return v.progress.Get().Status == "cancelling"
			}).OnClick(v.desktop.Cancel)
		})
	})
}

func (v *desktopView) filePicker(l locale, path *ui.Signal[string], placeholder string) {
	ui.Row().Style(s.Gap(8), s.Align(s.Center)).Children(func() {
		ui.Show(func() bool { return path.Get() != "" || placeholder != "" }, func() {
			ui.Text(func() string {
				if path.Get() == "" || path.Get() == "@sampleDomains@" {
					return placeholder
				}
				return path.Get()
			}).Style(oneLine, s.Width(0), s.Grow(1)).TooltipTruncated()
		})
		ui.Button(l.text("Choose file", "选择文件")).Style(input).OnClick(func() {
			v.withDialog(func() error {
				file, err := v.desktop.ChooseList()
				if err == nil && file != "" {
					path.Set(file)
				}
				return err
			})
		})
	})
}

func parseServers(value string) []string {
	var servers []string
	for _, server := range strings.FieldsFunc(value, func(r rune) bool { return r == ',' || r == '\r' || r == '\n' }) {
		if server = strings.TrimSpace(server); server != "" {
			servers = append(servers, server)
		}
	}
	return servers
}

func (v *desktopView) addBuiltin() {
	builtin, err := v.desktop.BuiltinServers()
	if err != nil {
		v.context.Toast(err.Error())
		return
	}
	text := v.form.servers.Get()
	seen := make(map[string]bool)
	for _, server := range parseServers(text) {
		seen[server] = true
	}
	var additions []string
	for _, server := range builtin {
		if !seen[server] {
			seen[server] = true
			additions = append(additions, server)
		}
	}
	if len(additions) > 0 {
		if text = strings.TrimRight(text, " \t\r\n"); text != "" {
			text += "\n"
		}
		v.form.servers.Set(text + strings.Join(additions, "\n"))
	}
}

func (v *desktopView) start(l locale) {
	f := &v.form
	cfg := benchmark.DefaultConfig()
	if f.source.Get() == "manual" {
		cfg.Servers = parseServers(f.servers.Get())
	} else {
		cfg.ServersDataPath = f.serverFile.Get()
	}
	if len(cfg.Servers) == 0 && cfg.ServersDataPath == "" {
		v.context.Toast(l.text("Enter DNS servers or choose a server list.", "请输入 DNS 服务器或选择服务器列表。"))
		return
	}
	inputs := []struct {
		value *ui.Signal[string]
		dest  *int
		label string
	}{
		{f.concurrency, &cfg.Concurrency, l.text("Query concurrency", "查询并发")},
		{f.workers, &cfg.Workers, l.text("Server workers", "服务器并发")},
	}
	if f.mode.Get() == "duration" {
		cfg.Count = 0
		inputs = append([]struct {
			value *ui.Signal[string]
			dest  *int
			label string
		}{{f.duration, &cfg.Duration, l.text("Duration", "每台时长")}}, inputs...)
	} else {
		cfg.Duration = 0
		inputs = append([]struct {
			value *ui.Signal[string]
			dest  *int
			label string
		}{{f.count, &cfg.Count, l.text("Domains per server", "每台域名数")}}, inputs...)
	}
	for _, input := range inputs {
		n, err := strconv.Atoi(strings.TrimSpace(input.value.Get()))
		if err != nil || n <= 0 {
			v.context.Toast(input.label + l.text(" must be a positive integer.", "必须为正整数。"))
			return
		}
		*input.dest = n
	}
	cfg.DomainsDataPath, cfg.PreferIPv4, cfg.NoAAAARecord = f.domains.Get(), f.ipv4.Get(), f.noAAAA.Get()
	if err := v.desktop.Start(cfg); err != nil {
		v.context.Toast(err.Error())
		return
	}
	v.refreshProgress()
}

func (v *desktopView) refreshProgress() {
	progress := v.desktop.Progress()
	v.progress.Set(progress)
	switch {
	case isRunning(progress.Status):
		v.poll = v.context.After(250*time.Millisecond, v.refreshProgress)
	case progress.Status == "completed":
		v.showResult(v.desktop.Result())
	case progress.Status == "failed":
		v.context.Toast(progress.Error)
	}
}

func (v *desktopView) progressPanel(l locale) {
	type row struct {
		index int
		ServerProgress
	}
	rows := ui.NewMemoFunc(func() []row {
		var rows []row
		for i, item := range v.progress.Get().Servers {
			if item.Server != "" {
				rows = append(rows, row{i, item})
			}
		}
		return rows
	}, slices.Equal[[]row])
	finished := ui.NewMemo(func() int {
		n := 0
		for _, item := range rows.Get() {
			if item.Status == "completed" || item.Status == "failed" {
				n++
			}
		}
		return n
	})
	ui.Row().Style(s.Align(s.Baseline), s.Justify(s.SpaceBetween), s.Padding(20, 24, 15)).
		Children(func() {
			ui.Text(l.text("Benchmark progress", "压测进度")).Style(heading)
			ui.Show(func() bool { return v.progress.Get().Status != "idle" }, func() {
				ui.Text(func() string {
					status := l.status(v.progress.Get().Status)
					if n := len(rows.Get()); n > 0 {
						return fmt.Sprintf("%s   %d / %d", status, finished.Get(), n)
					}
					return status
				}).Style(muted)
			})
		})
	ui.Show(func() bool { return len(rows.Get()) > 0 || isRunning(v.progress.Get().Status) }, func() {
		ui.ProgressBar(func() float64 {
			if n := len(rows.Get()); n > 0 {
				return float64(finished.Get()) / float64(n)
			}
			return -1
		}).Style(s.Height(4), s.Margin(0, 24, 14), s.TextColor(accentColor), s.Background(lineColor))
	})
	ui.Show(func() bool { return v.progress.Get().Error != "" }, func() {
		ui.Text(func() string { return v.progress.Get().Error }).
			Style(s.Padding(0, 24, 10), s.TextColor(s.Palette.Danger))
	})
	ui.Column().Style(fill, s.Margin(0, 16)).Children(func() {
		ui.Table(rows, func(r row) int { return r.index }, []ui.TableColumn{
			{Title: l.text("Servers", "服务器地址")},
			{Title: l.text("Status", "状态"), Width: 120, Fixed: true},
		}, func(r row, column int) {
			if column == 0 {
				ui.Text(r.Server).Style(oneLine, s.Font("monospace"), s.FontSize(12)).TooltipTruncated()
			} else {
				ui.Text(l.status(r.Status)).Style(oneLine)
			}
		}).Style(s.Dynamic(func() s.Attr {
			if v.progress.Get().Status == "idle" {
				return s.Height(36)
			}
			return fill
		}))
		ui.Show(func() bool { return v.progress.Get().Status == "idle" }, func() {
			ui.Text(l.text("No benchmark run yet", "尚未运行压测")).Style(muted, s.Padding(16, 8))
		})
	})
}

func (l locale) status(status string) string {
	switch status {
	case "queued":
		return l.text("Queued", "排队中")
	case "running":
		return l.text("Running", "运行中")
	case "cancelling":
		return l.text("Cancelling", "正在取消")
	case "cancelled":
		return l.text("Cancelled", "已取消")
	case "completed":
		return l.text("Completed", "已完成")
	case "failed":
		return l.text("Failed", "失败")
	default:
		return l.text("Ready to start", "尚未运行压测")
	}
}
