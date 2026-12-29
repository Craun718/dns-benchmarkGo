package main

import (
	"cmp"
	"encoding/json"
	"fmt"
	"math"
	"slices"
	"strings"

	"github.com/NtskwK/dns-benchmarkGo/internal/benchmark"
	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
)

type analysisView struct {
	loaded   *ui.Signal[bool]
	results  *ui.Signal[[]analysisResult]
	regions  *ui.Signal[[]string]
	selected *ui.Signal[[]string]
	search   *ui.Signal[string]
	protocol *ui.Signal[string]
	metric   *ui.Signal[string]
	folded   *ui.Signal[bool]
}

type analysisResult struct {
	address, region, protocol string
	data                      benchmark.JsonResult
}

type chartRow struct {
	address string
	value   float64
}

func newAnalysisView(rows []analysisResult, regions []string) analysisView {
	return analysisView{
		loaded: ui.NewSignal(rows != nil), results: ui.NewSignalFunc(rows, nil),
		regions:  ui.NewSignalFunc(regions, slices.Equal[[]string]),
		selected: ui.NewSignalFunc(slices.Clone(regions), slices.Equal[[]string]),
		search:   ui.NewSignal(""), protocol: ui.NewSignal("all"),
		metric: ui.NewSignal("score"), folded: ui.NewSignal(false),
	}
}

func decodeAnalysis(result string) ([]analysisResult, []string, error) {
	if result == "" {
		return nil, nil, nil
	}
	var data benchmark.BenchmarkResult
	if err := json.Unmarshal([]byte(result), &data); err != nil {
		return nil, nil, err
	}
	rows := make([]analysisResult, 0, len(data))
	regions := make(map[string]bool)
	for address, result := range data {
		region := strings.ToUpper(strings.TrimSpace(result.Geocode))
		if region == "" {
			region = "—"
		}
		regions[region] = true
		rows = append(rows, analysisResult{address, region, resultProtocol(address), result})
	}
	allRegions := make([]string, 0, len(regions))
	for region := range regions {
		allRegions = append(allRegions, region)
	}
	slices.Sort(allRegions)
	return rows, allRegions, nil
}

func (a *analysisView) load(result string) error {
	rows, regions, err := decodeAnalysis(result)
	if err != nil {
		return err
	}
	a.results.Set(rows)
	a.regions.Set(regions)
	a.selected.Set(slices.Clone(regions))
	a.search.Set("")
	a.loaded.Set(true)
	return nil
}

func resultProtocol(address string) string {
	address = strings.ToLower(address)
	switch {
	case strings.HasPrefix(address, "quic://"):
		return "DoQ"
	case strings.HasPrefix(address, "https://"), strings.HasPrefix(address, "http://"), strings.Contains(address, "/dns-query"):
		return "DoH"
	case strings.HasPrefix(address, "tls://"), strings.HasSuffix(address, ":853"):
		return "DoT"
	default:
		return "UDP"
	}
}

var regionGroups = map[string][]string{
	"asia":     strings.Fields("CN HK TW JP KR SG ID MY TH VN IN AU NZ BD AE"),
	"americas": strings.Fields("US CA BR MX AR CL"),
	"europe":   strings.Fields("EU DE FR GB IT ES NL SE CH PL RU CZ CY RO NO FI SI IE LV HU TR MD LU BG EE AT IL"),
	"china":    strings.Fields("CN HK TW MO"),
	"global":   strings.Fields("CDN CLOUDFLARE GOOGLE AKAMAI FASTLY"),
}

func (a *analysisView) selectGroup(group string) {
	regions := a.regions.Get()
	switch group {
	case "all":
		a.selected.Set(slices.Clone(regions))
	case "none":
		a.selected.Set(nil)
	default:
		matches := make([]string, 0, len(regions))
		for _, region := range regions {
			if slices.Contains(regionGroups[group], region) || slices.Contains(regionGroups["global"], region) {
				matches = append(matches, region)
			}
		}
		a.selected.Set(matches)
	}
}

func (a *analysisView) chartRows() []chartRow {
	metric, protocol := a.metric.Get(), a.protocol.Get()
	selected := make(map[string]bool)
	for _, region := range a.selected.Get() {
		selected[region] = true
	}
	rows := make([]chartRow, 0)
	for _, result := range a.results.Get() {
		if !selected[result.region] || (protocol != "all" && result.protocol != protocol) {
			continue
		}
		value := result.data.Score.Total
		switch metric {
		case "latency":
			value = result.data.LatencyStats.MeanMs
		case "success":
			value = result.data.Score.SuccessRate
		case "qps":
			value = result.data.QueriesPerSecond
		}
		rows = append(rows, chartRow{result.address, value})
	}
	slices.SortFunc(rows, func(a, b chartRow) int {
		if metric == "latency" {
			// Historical reports may have no latency measurement.
			if missing := cmp.Compare(missingLatency(a.value), missingLatency(b.value)); missing != 0 {
				return missing
			}
			if order := cmp.Compare(a.value, b.value); order != 0 {
				return order
			}
		} else if order := cmp.Compare(b.value, a.value); order != 0 {
			return order
		}
		return cmp.Compare(a.address, b.address)
	})
	return rows
}

func missingLatency(value float64) int {
	if value <= 0 {
		return 1
	}
	return 0
}

const resultsPerPage = 150

func (v *desktopView) analysisPanel(l locale) {
	a := &v.analysis
	rows := ui.NewMemoFunc(a.chartRows, nil)
	page := ui.NewSignal(0)
	scroll := ui.NewScrollState()
	ui.WatchFunc(rows.Get, func(_, _ []chartRow) { page.Set(0) }, nil)
	ui.ScrollView().Style(fill, s.Padding(16)).TrackScroll(scroll).Children(func() {
		ui.Row().Style(s.Align(s.Stretch), s.Gap(16), s.Dynamic(func() s.Attr {
			if v.isNarrow(768) {
				return s.Of(s.Direction(s.Vertical), s.Align(s.Stretch))
			}
			return s.Direction(s.Horizontal)
		})).Children(func() {
			v.analysisFilters(l)
			ui.Column().Style(s.Grow(1), s.MinWidth(0), s.Gap(8), s.Dynamic(func() s.Attr {
				if v.isNarrow(768) {
					return s.Width(s.Fill)
				}
				return s.Width(0)
			})).Children(func() {
				ui.Row().Style(s.AlignSelf(s.Start), s.Wrap(true), s.Gap(3), s.Padding(3, 5),
					s.Background(panelColor), s.BorderColor(lineColor), s.BorderWidth(1), s.Radius(8)).
					Children(func() {
						for _, key := range []string{"score", "latency", "success", "qps"} {
							ui.Button(l.metric(key)).Style(quiet, s.Height(34), s.Padding(4, 14), s.FontSize(14),
								s.Dynamic(func() s.Attr {
									if a.metric.Get() == key {
										return s.Of(s.Background(inputColor), s.TextColor(inkColor), s.BorderWidth(1), s.BorderColor(lineColor))
									}
									return s.TextColor(mutedColor)
								})).
								OnClick(func() { a.metric.Set(key) })
						}
					})
				ui.Show(func() bool { return len(rows.Get()) == 0 }, func() {
					ui.Text(func() string {
						if len(a.selected.Get()) == 0 {
							return l.text("No region selected", "未选择地区")
						}
						return l.text("No results match the selected filters.", "没有符合当前筛选条件的结果。")
					}).Style(s.Padding(32), s.TextAlign(s.Center))
				})
				ui.Show(func() bool { return len(rows.Get()) > 0 }, func() {
					v.analysisChart(l, rows, page)
				})
			})
		})
	})
	ui.Show(func() bool { return scroll.Y() > 0 }, func() {
		ui.Button("↑").Style(control, s.Position(s.Absolute), s.Right(16), s.Bottom(16), s.Width(34)).
			Label(l.text("Back to top", "回到顶部")).OnClick(func() { scroll.ScrollTo(0, 0) })
	})
}

func (v *desktopView) analysisChart(l locale, rows *ui.Memo[[]chartRow], page *ui.Signal[int]) {
	metric := v.analysis.metric
	pages := ui.NewMemo(func() int { return max(1, (len(rows.Get())+resultsPerPage-1)/resultsPerPage) })
	current := ui.NewMemo(func() int { return min(page.Get(), pages.Get()-1) })
	visible := ui.NewMemoFunc(func() []chartRow {
		items := rows.Get()
		start := current.Get() * resultsPerPage
		return items[start:min(start+resultsPerPage, len(items))]
	}, nil)
	scale := ui.NewMemo(func() chartScale {
		if key := metric.Get(); key == "score" || key == "success" {
			return chartScale{maximum: 100}
		}
		largest := 1.0
		for _, row := range visible.Get() {
			largest = max(largest, row.value)
		}
		return chartScale{maximum: largest, logarithmic: true}
	})
	labelWidth := s.Of(s.Width(s.Percent(34)), s.MaxWidth(200), s.NoShrink(true))
	ui.Column().Style(s.Grow(1), s.Padding(16, 12), s.Gap(22), s.MinHeight(245), s.Background(canvasColor),
		s.BorderColor(lineColor), s.BorderWidth(1), s.Radius(8)).Children(func() {
		ui.Row().Style(s.Wrap(true), s.Align(s.Center), s.Gap(8), s.Padding(0, 16)).Children(func() {
			ui.Text(func() string { return l.metricDescription(metric.Get()) }).Style(muted, s.FontSize(14), s.MinWidth(0))
			ui.Show(func() bool { return pages.Get() > 1 }, func() {
				ui.Row().Style(s.Align(s.Center), s.Gap(5)).Children(func() {
					ui.Text(func() string {
						return fmt.Sprintf(l.text("%d shown · %d total", "显示 %d 条 · 共 %d 条"), len(visible.Get()), len(rows.Get()))
					}).Style(muted)
					ui.Button("‹").Style(control).Label(l.text("Previous page", "上一页")).
						Disabled(func() bool { return current.Get() == 0 }).
						OnClick(func() { page.Set(current.Get() - 1) })
					ui.Text(func() string { return fmt.Sprintf("%d / %d", current.Get()+1, pages.Get()) }).Style(muted)
					ui.Button("›").Style(control).Label(l.text("Next page", "下一页")).
						Disabled(func() bool { return current.Get()+1 == pages.Get() }).
						OnClick(func() { page.Set(current.Get() + 1) })
				})
			})
		})
		ui.Column().Style(s.Grow(1), s.Padding(29, 30, 10, 0)).Children(func() {
			ui.For(visible, func(r chartRow) chartRow { return r }, func(r chartRow) {
				copyServer := func() { v.copyAddress(l, r.address) }
				ui.Row().Style(s.Align(s.Center), s.Gap(8), s.Grow(1), s.MinHeight(20)).Children(func() {
					ui.Button(r.address).Style(quiet, labelWidth, s.Height(20), s.Padding(0),
						s.Justify(s.End), s.FontSize(11), oneLine).Tooltip(r.address).OnClick(copyServer)
					bar := ui.Box().Style(s.Grow(1), s.AlignSelf(s.Stretch)).
						Draw(func(p *ui.Painter, rect ui.Rect) { scale.Get().drawBar(p, rect, r.value) }).
						Tooltip(func() string { return l.metric(metric.Get()) + " · " + metricValue(metric.Get(), r.value) }).
						OnClick(copyServer)
					// Draw does not track signal reads in its paint callback.
					ui.Watch(scale.Get, func(_, _ chartScale) { bar.Repaint() })
				})
			})
			ui.Row().Style(s.Gap(8)).Children(func() {
				ui.Box().Style(labelWidth)
				axis := ui.Box().Style(s.Grow(1), s.Height(23), s.BorderColor(lineColor), s.BorderWidth(1, 0, 0, 0))
				axis.Children(func() {
					for i := range 6 {
						ui.Text(func() string {
							value := scale.Get().tick(i)
							if metric.Get() == "latency" {
								return fmt.Sprintf("%.3g ms", value)
							}
							return fmt.Sprintf("%.3g", value)
						}).Style(muted, s.FontSize(10), oneLine, s.Width(46), s.TextAlign(s.Center),
							s.Position(s.Absolute), s.Top(5), s.Left(s.Percent(float32(i)*20)), s.MarginLeft(-23))
					}
				})
			})
		})
	})
}

type chartScale struct {
	maximum     float64
	logarithmic bool
}

func (scale chartScale) tick(i int) float64 {
	part := float64(i) / 5
	if scale.logarithmic {
		return math.Expm1(part * math.Log1p(scale.maximum))
	}
	return part * scale.maximum
}

func (scale chartScale) drawBar(p *ui.Painter, rect ui.Rect, value float64) {
	grid, bar := s.RGBA(34, 35, 40, .1), s.Hex("#4d85ca")
	if p.Theme().Dark {
		grid, bar = s.RGBA(255, 255, 255, .13), s.Hex("#73a8ea")
	}
	p.Line(rect.X, rect.Y, rect.X+rect.W, rect.Y, 1, grid)
	for i := range 6 {
		x := rect.X + float32(i)*rect.W/5
		p.Line(x, rect.Y, x, rect.Y+rect.H, 1, grid)
	}
	portion := value / scale.maximum
	if scale.logarithmic {
		portion = math.Log1p(max(0, value)) / math.Log1p(scale.maximum)
	}
	if width := rect.W * float32(min(1, portion)); width > 0 {
		height := min(60, rect.H*.75)
		p.Fill(ui.Rect{X: rect.X, Y: rect.Y + (rect.H-height)/2, W: width, H: height}, bar, 0)
	}
}

var searchIcon = ui.MustParseSVG([]byte(`<svg viewBox="0 0 24 24" xmlns="http://www.w3.org/2000/svg">
<circle cx="10" cy="10" r="6" fill="none" stroke="currentColor" stroke-width="3"/>
<path d="m15 15 6 6" stroke="currentColor" stroke-width="3" stroke-linecap="round"/>
</svg>`))

var chip = s.Of(control, s.Height(28), s.Padding(2, 12), s.FontSize(14), s.Radius(14), s.BorderWidth(0), s.Background(pickedColor))

func (v *desktopView) analysisFilters(l locale) {
	a := &v.analysis
	ui.Column().Style(s.NoShrink(true), s.AlignSelf(s.Start), s.Gap(0), s.Background(panelColor), s.BorderWidth(1),
		s.BorderColor(lineColor), s.Radius(8), s.Dynamic(func() s.Attr {
			if v.isNarrow(768) {
				return s.Width(s.Fill)
			}
			return s.Width(180)
		})).Children(func() {
		filters := l.text("Filters", "筛选")
		ui.ButtonBase().Style(quiet, heading, s.Direction(s.Horizontal), s.Align(s.Center),
			s.Height(52), s.Justify(s.SpaceBetween), s.Padding(8, 12)).
			Label(filters).OnClick(func() { a.folded.Set(!a.folded.Get()) }).
			Children(func() {
				ui.Row().Style(s.Gap(10), s.Align(s.Center)).Children(func() {
					ui.Icon(searchIcon).Style(s.Width(18), s.Height(18))
					ui.Text(filters).Style(s.FontSize(17))
				})
				ui.Text(func() string {
					if a.folded.Get() {
						return "▾"
					}
					return "▴"
				}).Style(muted)
			})
		ui.Show(func() bool { return !a.folded.Get() }, func() {
			ui.Column().Style(s.Padding(4, 8, 8), s.Gap(10)).Children(func() {
				ui.Text(l.text("Server type", "服务器类型")).Style(muted, s.FontSize(14))
				ui.Row().Style(s.Wrap(true), s.Gap(4)).Children(func() {
					for _, key := range []string{"all", "UDP", "DoH", "DoT", "DoQ"} {
						ui.Button(strings.ToUpper(key)).Style(chip, chipSelection(func() bool { return a.protocol.Get() == key })).
							OnClick(func() { a.protocol.Set(key) })
					}
				})
				ui.Text(l.text("Quick region filters", "快速筛选地区")).Style(muted, s.MarginTop(8), s.FontSize(14))
				ui.Row().Style(s.Wrap(true), s.Gap(4)).Children(func() {
					for _, group := range []struct{ key, title string }{
						{"asia", l.text("Asia Pacific", "亚太")}, {"americas", l.text("Americas", "美洲")},
						{"europe", l.text("Europe", "欧洲")}, {"china", l.text("China", "中国")}, {"global", "CDN"},
					} {
						ui.Button(group.title).Style(chip).OnClick(func() { a.selectGroup(group.key) })
					}
				})
				ui.Divider().Style(s.Background(lineColor), s.Margin(8, 0, 9))
				ui.Text(l.text("Select regions", "手动选择地区")).Style(muted, s.FontSize(14))
				search := l.text("Search regions", "搜索地区")
				ui.TextInput(a.search).Label(search).Placeholder(search).Style(control, s.Height(40), s.MinWidth(0), s.Radius(12))
				ui.Row().Style(s.Gap(4)).Children(func() {
					ui.PrimaryButton(l.text("Select all", "全选")).Style(primary, s.Grow(1), s.Padding(3, 5)).
						OnClick(func() { a.selectGroup("all") })
					ui.Button(l.text("Clear", "清除")).Style(quiet, s.Grow(1), s.Padding(3, 5)).
						OnClick(func() { a.selectGroup("none") })
				})
				ui.Divider().Style(s.Background(lineColor), s.Margin(8, 0, 9))
				regions := ui.NewMemoFunc(func() []string {
					query := strings.ToUpper(strings.TrimSpace(a.search.Get()))
					var matches []string
					for _, region := range a.regions.Get() {
						if strings.Contains(region, query) {
							matches = append(matches, region)
						}
					}
					return matches
				}, slices.Equal[[]string])
				ui.Row().Style(s.Wrap(true), s.Gap(4)).Children(func() {
					ui.For(regions, func(region string) string { return region }, func(region string) {
						ui.Button(region).Style(chip, chipSelection(func() bool { return slices.Contains(a.selected.Get(), region) })).
							OnClick(func() {
								next := slices.Clone(a.selected.Get())
								if i := slices.Index(next, region); i >= 0 {
									next = slices.Delete(next, i, i+1)
								} else {
									next = append(next, region)
								}
								a.selected.Set(next)
							})
					})
				})
			})
		})
	})
}

func chipSelection(selected func() bool) s.Attr {
	return s.Dynamic(func() s.Attr {
		if selected() {
			return s.Of(s.Background(accentColor), s.TextColor(s.Hex("#fff")))
		}
		return s.Background(pickedColor)
	})
}

func (l locale) metricDescription(key string) string {
	var description string
	switch key {
	case "latency":
		description = l.text("Lower average latency means faster responses.", "平均延迟越低，查询返回越快。")
	case "success":
		description = l.text("Success rate measures the share of successful queries.", "成功率越高，成功解析的查询越多。")
	case "qps":
		description = l.text("Higher queries per second means greater throughput.", "每秒查询数越高，查询吞吐量越大。")
	default:
		description = l.text("Higher total scores indicate better overall performance.", "总分越高，综合表现越好。")
	}
	return description + l.text(" Click a bar to copy the server address.", " 点击柱形图可复制服务器地址。")
}

func (v *desktopView) copyAddress(l locale, address string) {
	if err := v.desktop.Copy(address); err != nil {
		v.context.Toast(err.Error())
		return
	}
	v.context.Toast(l.text("Address copied", "已复制地址") + " · " + address)
}

func (l locale) metric(key string) string {
	switch key {
	case "latency":
		return l.text("Average Latency", "平均延迟")
	case "success":
		return l.text("Success Rate", "成功率")
	case "qps":
		return "QPS"
	default:
		return l.text("Total Score", "总分")
	}
}

func metricValue(metric string, value float64) string {
	switch metric {
	case "latency":
		if value <= 0 {
			return "—"
		}
		return fmt.Sprintf("%.2f ms", value)
	case "success":
		return fmt.Sprintf("%.2f%%", value)
	default:
		return fmt.Sprintf("%.2f", value)
	}
}
