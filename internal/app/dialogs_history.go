package app

// 请求历史弹窗：左列按日分组的记录，右列选中记录的详情。
//
// 两栏结构需要更宽的弹窗，所以这里用 historyModal 而不是共享的 appModal
// （720 宽会把详情挤到换行，见 06-请求历史 规格 §0 第 1 行）。

import (
	"encoding/json"
	"fmt"
	"strings"
	"time"

	"github.com/egoist/mygo/ui"
)

// historyModal 是历史弹窗专用外壳：比共享的 appModal 宽 240 DIP。
// 高度上限的推导与 appModal 一致，不要改成百分比——见 appModal 的注释。
func historyModal(c *ui.Context, open *bool, body func()) {
	_, h := c.Size()
	ui.Modal(c, open, func() {
		col := ui.Column(c).Gap(0)
		if h > 0 {
			col = col.MaxHeight(h * 0.88)
		} else {
			col = col.MaxHeightPercent(88)
		}
		col.Children(body)
	}).Width(960)
}

func (a *app) historyDialog(c *ui.Context) {
	historyModal(c, &a.historyOpen, func() {
		t := c.Theme()
		rows := a.historyMatches(a.historyFilter)
		// Keep the highlight on the same record, not the same index. Filtering
		// shrank the list and the index was clamped in place, so the detail pane
		// quietly switched to a different request than the one the user had
		// selected — with no hint that it had moved.
		if key := a.historySelectedKey; key != "" {
			for i, r := range rows {
				if historyRowKey(r) == key {
					a.historySelected = i
					a.historySelectedKey = historyRowKey(r)
					break
				}
			}
		}
		if a.historySelected >= len(rows) {
			a.historySelected = max(0, len(rows)-1)
		}
		if a.historySelected < 0 {
			a.historySelected = 0
		}
		if a.historySelected < len(rows) {
			a.historySelectedKey = historyRowKey(rows[a.historySelected])
		}

		a.historyHeader(c, t, len(rows))
		a.historyFilters(c, t)

		winW, winH := c.Size()
		bodyH := float32(0)
		if winH > 0 {
			// The two fixed bands plus the modal's own vertical padding. Written
			// as constants: the bare 122 did not match 56+54, and nobody could
			// tell whether the extra 12 was intentional or drift.
			bodyH = winH*0.88 - (historyHeaderH + historyFilterH + historyChromeH)
			if bodyH < 200 {
				bodyH = 200
			}
		}
		_ = winW

		body := ui.Row(c).Grow(1).MinHeight(0)
		if bodyH > 0 {
			body = body.Height(bodyH)
		}

		body.Children(func() {
			a.historyList(c, t, rows)
			ui.Box(c).Width(1).FillHeight().Background(t.Border)
			a.historyDetail(c, t, rows, bodyH)
		})
	})
}

// The dialog's fixed vertical bands, named so the body height is arithmetic on
// the same numbers the bands are drawn with.
const (
	historyHeaderH = 56 // title bar
	historyFilterH = 54 // filter row
	// historyChromeH is the modal's remaining vertical padding — the 12 DIP the
	// old literal carried on top of the two bands.
	historyChromeH = 12
)

// historyHeader is the title bar: title, count pill, clear, close.
// The count replaced the old "共 N 条…" explainer line, which spent a whole
// row on implementation details (JSONL, 300-row cap) nobody acted on.
func (a *app) historyHeader(c *ui.Context, t *ui.Theme, n int) {
	ui.Row(c).Height(historyHeaderH).FillWidth().Padding(0, 16).Gap(8).AlignItems(ui.Center).Children(func() {
		ui.Text(c, T("请求历史")).Bold().FontSize(16)
		ui.Box(c).Radius(100).Background(t.Surface).Padding(4, 8).Children(func() {
			ui.Text(c, fmt.Sprintf(T("%d 条"), n)).FontSize(11).TextColor(t.TextMuted)
		})
		ui.Spacer(c).Grow(1)
		if controlButton(c, T("清空历史"), T("清空请求历史")).TextColor(t.Danger).Clicked() {
			a.clearHistory()
		}
		if dialogCloseButtonSized(c, T("关闭"), 28) {
			a.historyOpen = false
		}
	})
}

// historyFilters is the 54-high filter row: text search plus the collection
// scope dropdown. It replaces the old checkbox ("显示全部根"), which could only
// answer "all or current" and forced the common question — "what did I send from
// the other collection?" — into a toggle.
func (a *app) historyFilters(c *ui.Context, t *ui.Theme) {
	scopes := a.historyScopes()
	labels := historyScopeLabels(scopes)
	cur := labels[0]
	for i, sc := range scopes {
		if sc.Root == a.historyRootFilter {
			cur = labels[i]
			break
		}
	}
	ui.Row(c).Height(historyFilterH).FillWidth().Padding(0, 12).Gap(10).AlignItems(ui.Center).Children(func() {
		ui.Row(c).Grow(1).Height(appControlHeight).Border(1, t.Border).Radius(appControlRadius).
			Padding(0, 8).Gap(6).AlignItems(ui.Center).Children(func() {
			ui.Icon(c, iconSearch).FontSize(12).TextColor(t.TextMuted)
			in := ui.TextInput(c, &a.historyFilter).
				Border(0, ui.Color{}).Background(ui.Transparent).FontSize(12).
				Placeholder(T("过滤 URL / 方法 / 状态码")).Label(T("历史过滤"))
			in.Grow(1).MinWidth(0)
		})
		sel := ui.Select(c, &cur, labels).Width(164).Height(appControlHeight).Label(T("集合范围"))
		if sel.Changed() {
			for i, lbl := range labels {
				if lbl == cur {
					a.historyRootFilter = scopes[i].Root
					break
				}
			}
			a.historySelected = 0
		}
	})
}

// historyScopeLabels makes each dropdown label unique. Two collections can share
// a display name while living in different folders, and a Select keyed by string
// would collapse them into one entry.
func historyScopeLabels(scopes []historyScope) []string {
	labels := make([]string, len(scopes))
	seen := map[string]int{}
	for i, sc := range scopes {
		lbl := sc.Name
		if n := seen[sc.Name]; n > 0 {
			lbl = fmt.Sprintf("%s (%d)", sc.Name, n+1)
		}
		seen[sc.Name]++
		labels[i] = lbl
	}
	return labels
}

// historyList draws the left column: day headers plus one 72-high row per entry.
func (a *app) historyList(c *ui.Context, t *ui.Theme, rows []*result) {
	scroll := ui.Scroll(c).Width(392).MinHeight(120).FillHeight().Background(t.Surface).AlignItems(ui.Start)
	scroll.Children(func() {
		if len(rows) == 0 {
			ui.Text(c, T("没有匹配的记录")).FontSize(12).TextColor(t.TextMuted).Padding(32, 16)
			return
		}
		lastDay := ""
		for i, h := range rows {
			i, h := i, h
			if day := historyDayLabel(h.At); day != lastDay {
				lastDay = day
				ui.Row(c).Height(34).FillWidth().Padding(0, 12).AlignItems(ui.Center).Children(func() {
					ui.Text(c, day).FontSize(11).TextColor(t.TextMuted)
				})
			}
			selected := i == a.historySelected
			row := ui.ButtonBase(c).Label(fmt.Sprintf(T("历史记录 %d"), i+1)).
				FillWidth().Height(72).Padding(12).Radius(0)
			if selected {
				row = row.Background(t.Accent.Alpha(0.16))
			}
			row.Children(func() {
				ui.Column(c).FillWidth().Gap(4).Children(func() {
					// 主行：方法徽标 + 路径 + 状态码
					ui.Row(c).Height(18).FillWidth().Gap(6).AlignItems(ui.Center).Children(func() {
						bg, fg := historyMethodColors(h.Method, selected, t)
						// Centre the label in the badge: a Box places its child at the
						// top-left, so "GET" sat against the corner and looked one
						// pixel high-next to the path on the same line.
						ui.Box(c).Width(40).Height(18).Radius(4).Background(bg).
							Justify(ui.Center).AlignItems(ui.Center).Children(func() {
							// 批量行没有 HTTP 方法，徽标写「批量」比一个 RUN 更好认。
							short := historyMethodShort(h.Method)
							if h.Batch() {
								short = T("批量")
							}
							ui.Text(c, short).FontSize(10).Bold().
								TextColor(fg).Font("monospace").SingleLine()
						})
						if h.Batch() {
							// 批量行没有单个状态码：用汇总代替路径与状态。
							ui.Text(c, h.Digest).FontSize(12).TextColor(t.Text).
								Grow(1).MinWidth(0).SingleLine().Tooltip(h.Digest)
						} else {
							ui.Text(c, historyPath(h.URL)).Font("monospace").FontSize(12.5).
								TextColor(t.Text).Grow(1).MinWidth(0).SingleLine()
							ui.Text(c, fmt.Sprint(h.Status)).Font("monospace").FontSize(11).Bold().
								TextColor(statusColor(h.Status, h.Err != nil, t.Danger, t.Success, t.TextMuted))
						}
					})
					// 次行：集合 · 时间 / 耗时 · 大小
					ui.Row(c).Height(18).FillWidth().Gap(6).AlignItems(ui.Center).Children(func() {
						meta := historyRowMeta(h)
						if h.Channel != "" {
							meta += " · " + h.Channel
						}
						ui.Text(c, meta).FontSize(11).TextColor(t.TextMuted).
							Grow(1).MinWidth(0).SingleLine()
						if h.Batch() {
							label := fmt.Sprintf(T("%d 通过 / %d 失败"), h.Passed, h.Failed)
							col := t.Success
							if h.Failed > 0 {
								col = t.Danger
							}
							ui.Text(c, label).FontSize(11).TextColor(col).SingleLine()
							return
						}
						ui.Text(c, historyRowTiming(h)).Font("monospace").FontSize(11).
							TextColor(t.TextMuted).SingleLine()
					})
				})
			})
			if row.Clicked() {
				a.historySelected = i
			}
		}
	})
}

// historyDetail draws the right column: status line, URL, meta, then the
// request info / body / headers sections and a bottom-pinned action row.
func (a *app) historyDetail(c *ui.Context, t *ui.Theme, rows []*result, paneH float32) {
	if len(rows) == 0 {
		ui.Column(c).Grow(1).AlignItems(ui.Center).Justify(ui.Center).Children(func() {
			ui.Text(c, T("暂无记录")).FontSize(13).TextColor(t.TextMuted)
		})
		return
	}
	h := rows[a.historySelected]
	// Actions are a fixed footer of a height-bounded column: long details scroll
	// above them, and the footer can never be pushed past the card edge (where
	// it used to draw over the status bar).
	detail := ui.Column(c).Grow(1).MinWidth(0).MinHeight(0)
	if paneH > 0 {
		detail = detail.Height(paneH)
	}
	detail.Children(func() {
		ui.Scroll(c).Grow(1).MinWidth(0).MinHeight(0).Children(func() {
			ui.Column(c).Padding(24).Gap(18).FillWidth().Children(func() {
				a.historyDetailHead(c, t, h)
				a.historyDetailInfo(c, t, h)
				a.historyDetailURLs(c, t, h)
				a.historyDetailParams(c, t, h)
				a.historyDetailBody(c, t, h)
				a.historyDetailAssertions(c, t, h)
				a.historyDetailHeaders(c, t, h)
			})
		})
		ui.Box(c).FillWidth().Height(1).Background(t.Border)
		ui.Row(c).FillWidth().Height(52).Padding(0, 24).Children(func() {
			a.historyDetailActions(c, t, h)
		})
	})
}

func (a *app) historyDetailHead(c *ui.Context, t *ui.Theme, h *result) {
	ui.Column(c).Gap(8).FillWidth().Children(func() {
		ui.Row(c).Height(20).FillWidth().Gap(8).AlignItems(ui.Center).Children(func() {
			bg, fg := historyMethodColors(h.Method, true, t)
			// Row, not Box: a Box places the label at its top-left and ignores the
			// alignment props, so the method sat against the top edge of its chip.
			ui.Row(c).Height(20).Padding(0, 8).Radius(4).Background(bg).
				Justify(ui.Center).AlignItems(ui.Center).Shrink(0).Children(func() {
				detailShort := historyMethodShort(h.Method)
				if h.Batch() {
					detailShort = T("批量")
				}
				ui.Text(c, detailShort).Font("monospace").FontSize(11).Bold().TextColor(fg)
			})
			ok := h.Err == nil && h.Status > 0 && h.Status < 400
			if h.Batch() {
				ok = h.Failed == 0 && h.Err == nil
			}
			pillBg := t.Success.Alpha(0.12)
			pillFg := t.Success
			if !ok {
				pillBg, pillFg = t.Danger.Alpha(0.12), t.Danger
			}
			pillText := strings.TrimSpace(fmt.Sprintf("%d %s", h.Status, h.StatusText))
			if h.Batch() {
				pillText = fmt.Sprintf(T("%d / %d 通过"), h.Passed, h.Passed+h.Failed)
			}
			ui.Box(c).Radius(100).Padding(4, 8).Background(pillBg).Children(func() {
				ui.Text(c, pillText).Font("monospace").FontSize(10.5).Bold().TextColor(pillFg)
			})
			ui.Spacer(c).Grow(1)
			ui.Text(c, h.At.Format("2006-01-02 15:04:05")).Font("monospace").FontSize(11).
				TextColor(t.TextMuted).SingleLine()
		})
		headline := h.URL
		if h.Batch() {
			headline = h.Digest
		}
		ui.Text(c, headline).Font("monospace").FontSize(13).TextColor(t.Text).Wrap().Selectable()
		meta := historyRowTiming(h)
		if h.Batch() {
			// 标题里已经有总耗时与大小，再列一遍只会重复。
			meta = ""
		}
		if h.Proto != "" {
			meta += " · " + h.Proto
		}
		if h.TLS != "" {
			meta += " · TLS " + h.TLS
		}
		if meta != "" {
			ui.Text(c, meta).Font("monospace").FontSize(11).TextColor(t.TextMuted).SingleLine()
		}
	})
}

func (a *app) historyDetailInfo(c *ui.Context, t *ui.Theme, h *result) {
	name := h.ReqName
	if name == "" {
		name = T("临时请求")
	}
	coll := h.RootName
	if coll == "" {
		coll = "—"
	}
	ctype := h.ContentType
	if ctype == "" {
		ctype = "—"
	}
	source := T("直连发送 · 未绑定已保存的请求")
	if h.ReqID != "" {
		source = T("已保存的请求")
	}
	ui.Column(c).Gap(8).FillWidth().Children(func() {
		ui.Text(c, T("请求信息")).FontSize(11.5).Bold().TextColor(t.TextMuted)
		ui.Column(c).Gap(6).FillWidth().Children(func() {
			if h.Batch() {
				// 批量记录没有单一请求：内容类型与绑定来源都不适用，
				// 汇总句已经作为标题显示，不必再重复一行。
				historyInfoRow(c, t, T("操作对象"), fmt.Sprintf(T("%d 个请求"), h.Passed+h.Failed), false)
			} else {
				historyInfoRow(c, t, T("请求名称"), name, false)
				historyInfoRow(c, t, T("内容类型"), ctype, true)
				historyInfoRow(c, t, T("请求来源"), source, false)
			}
			historyInfoRow(c, t, T("所属集合"), coll, false)
			// 谁 / 什么时候 / 通过什么方式 / 做了什么：At 已在头部，这里补其余四项。
			actor := h.Actor
			if actor == "" {
				actor = T("未记录来源")
			}
			historyInfoRow(c, t, T("操作者"), actor, false)
			historyInfoRow(c, t, T("方式"), firstNonEmpty(h.Channel, T("未记录")), false)
			historyInfoRow(c, t, T("操作"), firstNonEmpty(h.Action, T("未记录")), false)
			if h.Digest != "" && !h.Batch() {
				historyInfoRow(c, t, T("汇总"), h.Digest, false)
			}
		})
	})
}

func historyInfoRow(c *ui.Context, t *ui.Theme, label, value string, mono bool) {
	ui.Row(c).FillWidth().Gap(12).AlignItems(ui.Center).Children(func() {
		ui.Text(c, label).FontSize(11.5).TextColor(t.TextMuted).Width(72)
		// Build the value node once. Creating it before the branch left a second
		// copy in the tree, so 内容类型 rendered its value twice.
		if mono {
			ui.Text(c, value).Font("monospace").FontSize(12).TextColor(t.TextMuted).
				Grow(1).MinWidth(0).SingleLine()
		} else {
			ui.Text(c, value).FontSize(12).TextColor(t.Text).Grow(1).MinWidth(0).SingleLine()
		}
	})
}

// historyDetailAssertions shows the assertion list of a recorded run. Rows
// written before Assertions existed only have the tally, so they get one note
// instead of an empty table.
func (a *app) historyDetailAssertions(c *ui.Context, t *ui.Theme, h *result) {
	if h.Batch() {
		return
	}
	total := h.Passed + h.Failed
	if total == 0 {
		return
	}
	ui.Column(c).Gap(8).FillWidth().Children(func() {
		ui.Row(c).Gap(8).AlignItems(ui.Center).Children(func() {
			ui.Text(c, T("断言")).FontSize(11.5).Bold().TextColor(t.TextMuted)
			label := fmt.Sprintf(T("%d / %d 通过"), h.Passed, total)
			note := ""
			col := t.Success
			if h.Failed > 0 {
				col = t.Danger
			}
			if len(h.Assertions) == 0 {
				note = T("这条记录来自旧版本，只保留了通过数；重新发送后可看到逐条结果。")
			}
			ui.Text(c, label).FontSize(11).TextColor(col)
			if note != "" {
				ui.Text(c, note).FontSize(10.5).TextColor(t.TextMuted).Grow(1).MinWidth(0)
			}
		})
		// Only draw the table when the per-assertion list was recorded: with
		// just the tally, a row saying "没有断言失败" contradicts a non-zero
		// failure count.
		if len(h.Assertions) > 0 {
			assertTableRows(c, t, h.Assertions, nil, "")
		}
	})
}

func (a *app) historyDetailBody(c *ui.Context, t *ui.Theme, h *result) {
	if h.Err != nil {
		ui.Column(c).Gap(8).FillWidth().Children(func() {
			ui.Text(c, T("错误")).FontSize(11.5).Bold().TextColor(t.TextMuted)
			ui.Box(c).FillWidth().Background(t.Surface).Border(1, t.Border).Radius(8).
				Padding(12).Children(func() {
				ui.Text(c, h.Err.Error()).Font("monospace").FontSize(11).TextColor(t.Danger).Selectable()
			})
		})
		return
	}
	body := historyPrettyJSON(h.Body)
	if strings.TrimSpace(body) == "" {
		return
	}
	bodyLabel := T("请求体")
	if h.Batch() {
		bodyLabel = T("逐条明细")
	}
	ui.Column(c).Gap(8).FillWidth().Children(func() {
		ui.Row(c).FillWidth().Gap(6).AlignItems(ui.Center).Children(func() {
			ui.Text(c, bodyLabel).FontSize(11.5).Bold().TextColor(t.TextMuted)
			ui.Spacer(c).Grow(1)
			if h.ContentType != "" && strings.Contains(h.ContentType, "json") {
				ui.Box(c).Radius(4).Background(t.Surface).Padding(2, 4).Children(func() {
					ui.Text(c, "JSON").Font("monospace").FontSize(9.5).TextColor(t.TextMuted)
				})
			}
		})
		// 代码块给固定上限：一条 2 MB 的响应不该把详情撑成无限长。
		ui.Scroll(c).FillWidth().MaxHeight(240).Background(t.Surface).
			Border(1, t.Border).Radius(8).Padding(12).AlignItems(ui.Start).Children(func() {
			ui.Text(c, body).Font("monospace").FontSize(11).TextColor(t.TextMuted).Selectable()
		})
	})
}

func (a *app) historyDetailHeaders(c *ui.Context, t *ui.Theme, h *result) {
	if len(h.Headers) == 0 {
		return
	}
	ui.Column(c).Gap(6).FillWidth().Children(func() {
		ui.Row(c).FillWidth().Gap(6).AlignItems(ui.Center).Children(func() {
			ui.Text(c, T("响应头")).FontSize(11.5).Bold().TextColor(t.TextMuted)
			ui.Text(c, fmt.Sprint(len(h.Headers))).Font("monospace").FontSize(10.5).TextColor(t.Border)
		})
		for _, kv := range h.Headers {
			kv := kv
			ui.Row(c).FillWidth().Gap(12).Children(func() {
				ui.Text(c, kv.Name).Font("monospace").FontSize(11).TextColor(t.TextMuted).Width(104).SingleLine()
				ui.Text(c, kv.Value).Font("monospace").FontSize(11).TextColor(t.TextMuted).
					Grow(1).MinWidth(0).SingleLine().Selectable()
			})
		}
	})
}

func (a *app) historyDetailActions(c *ui.Context, t *ui.Theme, h *result) {
	ui.Row(c).FillWidth().Height(32).Gap(8).Justify(ui.End).AlignItems(ui.Center).Children(func() {
		if h.ReqID != "" {
			if controlButton(c, T("定位原请求"), T("定位原请求")).Clicked() {
				if !a.locateHistoryRequest(h) {
					a.setStatus(T("原请求已不存在，可改为从历史新建"), true)
				}
			}
		}
		prev := a.historyPrevious(h)
		if controlButton(c, T("对比上一条"), T("对比上一条响应")).Disabled(prev == nil).Clicked() {
			a.openHistoryDiff(h)
		}
		if controlPrimaryButton(c, T("回到请求"), T("从历史回到请求")).Clicked() {
			a.reopenHistory(h)
		}
	})
}

// ---- 展示用的小工具 ----

// historyMethodShort keeps the badge 40 wide: DELETE would overflow it.
func historyMethodShort(method string) string {
	m := strings.ToUpper(strings.TrimSpace(method))
	if m == "DELETE" {
		return "DEL"
	}
	if m == "" {
		return "GET"
	}
	return m
}

// historyMethodColors returns the badge fill/text. The selected row inverts the
// GET badge to solid accent, which is what makes the selection read as selected
// even before the row tint is noticed.
func historyMethodColors(method string, solid bool, t *ui.Theme) (bg, fg ui.Color) {
	switch strings.ToUpper(strings.TrimSpace(method)) {
	case "POST":
		bg, fg = t.Success.Alpha(0.12), t.Success
	case "PUT", "PATCH":
		bg, fg = t.Warning.Alpha(0.14), t.Warning
	case "DELETE", "DEL":
		bg, fg = t.Danger.Alpha(0.12), t.Danger
	default:
		bg, fg = t.Accent.Alpha(0.12), t.Accent
	}
	if solid && strings.EqualFold(strings.TrimSpace(method), "GET") {
		bg, fg = t.Accent, t.Background
	}
	return bg, fg
}

// historyPath drops scheme and host: the list column is 392 wide and the host is
// identical for almost every row, so it only pushed the interesting part out.
func historyPath(raw string) string {
	if i := strings.Index(raw, "://"); i >= 0 {
		rest := raw[i+3:]
		if j := strings.IndexByte(rest, '/'); j >= 0 {
			return rest[j:]
		}
		return "/"
	}
	return raw
}

// historyDayLabel buckets rows by day. Two buckets match the design: today and
// everything older; showing a date per row would fight the row's second line.
func historyDayLabel(at time.Time) string {
	if at.IsZero() {
		return T("更早")
	}
	y, m, d := at.Date()
	ny, nm, nd := time.Now().Date()
	if y == ny && m == nm && d == nd {
		return T("今天")
	}
	return T("更早")
}

// historyRowMeta is the second line's left half: collection and clock time.
func historyRowMeta(h *result) string {
	clock := h.At.Format("15:04:05")
	if historyDayLabel(h.At) != T("今天") && !h.At.IsZero() {
		clock = h.At.Format("01-02 15:04")
	}
	if h.RootName == "" {
		return clock
	}
	return h.RootName + " · " + clock
}

// historyRowTiming is the second line's right half.
func historyRowTiming(h *result) string {
	dur := historyDuration(h.Duration)
	if h.Err != nil {
		return dur
	}
	return dur + " · " + formatBytes(h.Size)
}

// historyDuration reads slow calls in seconds: "3.2 s" is easier to size up
// than "3200 ms".
func historyDuration(d time.Duration) string {
	if d >= time.Second {
		return fmt.Sprintf("%.1f s", d.Seconds())
	}
	return fmt.Sprintf("%d ms", d.Milliseconds())
}

// historyPrettyJSON indents a JSON body once for display. Anything that does not
// parse is shown verbatim: the body may be XML, form data or a partial payload.
func historyPrettyJSON(raw string) string {
	trimmed := strings.TrimSpace(raw)
	if trimmed == "" {
		return ""
	}
	if trimmed[0] != '{' && trimmed[0] != '[' {
		return raw
	}
	var buf any
	if json.Unmarshal([]byte(trimmed), &buf) != nil {
		return raw
	}
	out, err := json.MarshalIndent(buf, "", "  ")
	if err != nil {
		return raw
	}
	return string(out)
}

// historyPrevious finds the newest earlier record of the same URL: the pair a
// reader actually wants to compare (two sends of one request).
func (a *app) historyPrevious(h *result) *result {
	var best *result
	for _, r := range a.history {
		if r == h || r.URL == "" || r.URL != h.URL {
			continue
		}
		if !r.At.Before(h.At) {
			continue
		}
		if best == nil || r.At.After(best.At) {
			best = r
		}
	}
	return best
}

// diffBody is what gets compared: the body, or the error when the call never
// produced one.
func diffBody(r *result) string {
	if r == nil {
		return ""
	}
	if strings.TrimSpace(r.Body) == "" && r.Err != nil {
		return r.Err.Error()
	}
	return r.Body
}

func (a *app) openHistoryDiff(h *result) {
	prev := a.historyPrevious(h)
	if prev == nil {
		a.setStatus(T("没有可对比的更早记录（需要同一 URL 的前一次发送）"), true)
		return
	}
	a.diffFrom, a.diffTo = prev, h
	a.diffRows = lineDiff(diffBody(prev), diffBody(h))
	a.diffOpen = true
}

// historyDiffDialog shows the line diff between two recorded responses.
func (a *app) historyDiffDialog(c *ui.Context) {
	if !a.diffOpen {
		return
	}
	appModalAt(c, &a.diffOpen, appDialogWide, T("对比响应"), func() {
		t := c.Theme()
		from, to := a.diffFrom, a.diffTo
		if from == nil || to == nil {
			ui.Text(c, T("没有可对比的记录。")).TextColor(t.TextMuted)
			ui.Row(c).Gap(8).Justify(ui.End).Children(func() {
				if controlButton(c, T("关闭"), T("关闭对比")).Clicked() {
					a.diffOpen = false
				}
			})
			return
		}
		added, removed := diffStats(a.diffRows)
		ui.Row(c).Gap(8).AlignItems(ui.Center).Children(func() {
			ui.Text(c, fmt.Sprintf("%s %s", to.Method, to.URL)).FontSize(11).
				Font("monospace").TextColor(t.TextMuted).Grow(1).MinWidth(0).SingleLine()
			statusPill(c, t, fmt.Sprintf("+%d", added), t.Success)
			statusPill(c, t, fmt.Sprintf("−%d", removed), t.Danger)
		})
		ui.Row(c).Gap(8).AlignItems(ui.Center).Children(func() {
			ui.Text(c, T("上一条 ")+from.At.Format("01-02 15:04:05")+"  →  "+T("这一条 ")+to.At.Format("01-02 15:04:05")).
				FontSize(10.5).Font("monospace").TextColor(t.TextMuted)
		})
		if added == 0 && removed == 0 {
			ui.Text(c, T("两次响应的正文完全相同。")).FontSize(11).TextColor(t.Success)
			ui.Row(c).Gap(8).Justify(ui.End).Children(func() {
				if controlButton(c, T("关闭"), T("关闭对比")).Clicked() {
					a.diffOpen = false
				}
			})
			return
		}
		// Hug short diffs: a five-line comparison used to sit in a 240 DIP box.
		ui.Scroll(c).Fill().MinHeight(96).MaxHeight(420).Border(1, t.Border).
			Radius(appControlRadius).Padding(8).Children(func() {
			spans := make([]ui.Span, 0, len(a.diffRows))
			for _, row := range a.diffRows {
				sp := ui.Span{Font: "monospace", Size: 11}
				switch row.Kind {
				case diffDel:
					sp.Text = "− " + row.Text + "\n"
					sp.Color = t.Danger
					sp.Background = t.Danger.Alpha(0.08)
				case diffAdd:
					sp.Text = "+ " + row.Text + "\n"
					sp.Color = t.Success
					sp.Background = t.Success.Alpha(0.08)
				default:
					sp.Text = "  " + row.Text + "\n"
					sp.Color = t.TextMuted
					// A zero Span.Background is not "no background": it lets the
					// previous span's tint run on, so unchanged lines turned pink.
					sp.Background = ui.Transparent
				}
				spans = append(spans, sp)
			}
			ui.RichText(c, spans...).Font("monospace").FontSize(11).Selectable()
		})
		ui.Row(c).Gap(8).Justify(ui.End).Children(func() {
			if controlButton(c, T("关闭"), T("关闭对比")).Clicked() {
				a.diffOpen = false
			}
		})
	})
}

// firstNonEmpty returns the first non-empty string; history rows written by
// older versions have none of the provenance fields.
func firstNonEmpty(values ...string) string {
	for _, v := range values {
		if strings.TrimSpace(v) != "" {
			return v
		}
	}
	return ""
}

// historyDetailParams lists the query parameters as they were sent. Only single
// sends have them: a batch row has no one URL, so the section is skipped there.
//
// Two limits keep a huge parameter from wrecking the pane: values are one line
// with the full text in a tooltip, and the sender already capped the recorded
// list (200 rows / 64 KB) — the header says how many of the total are shown.
func (a *app) historyDetailParams(c *ui.Context, t *ui.Theme, h *result) {
	if h.Batch() || len(h.Params) == 0 {
		return
	}
	total := h.ParamsTotal
	if total < len(h.Params) {
		total = len(h.Params)
	}
	ui.Column(c).Gap(8).FillWidth().Children(func() {
		ui.Row(c).FillWidth().Gap(8).AlignItems(ui.Center).Children(func() {
			ui.Text(c, T("请求参数")).FontSize(11.5).Bold().TextColor(t.TextMuted)
			ui.Text(c, fmt.Sprintf(T("%d 项"), total)).FontSize(11).TextColor(t.TextMuted)
			if h.ParamsTrunc {
				ui.Text(c, fmt.Sprintf(T("参数过大，仅记录前 %d 项"), len(h.Params))).
					FontSize(11).TextColor(t.Warning).SingleLine()
			}
		})
		ui.Box(c).FillWidth().Border(1, t.Border).Radius(appControlRadius).Children(func() {
			ui.Row(c).Height(26).FillWidth().Padding(0, 8).Gap(12).AlignItems(ui.Center).
				Background(t.Surface).BorderWidth(0, 0, 1, 0).BorderColor(t.Border).Children(func() {
				ui.Text(c, T("名称")).Width(140).Shrink(1).FontSize(11).TextColor(t.TextMuted)
				ui.Text(c, T("值")).Grow(1).MinWidth(0).FontSize(11).TextColor(t.TextMuted)
			})
			for i, p := range h.Params {
				p := p
				bg := t.Background
				if i%2 == 1 {
					bg = t.Surface
				}
				ui.Row(c).Height(24).FillWidth().Padding(0, 8).Gap(12).AlignItems(ui.Center).
					Background(bg).Children(func() {
					ui.Text(c, p.Name).Width(140).Shrink(1).Font("monospace").FontSize(11).
						TextColor(t.Text).SingleLine().Tooltip(p.Name)
					ui.Text(c, p.Value).Grow(1).MinWidth(0).Font("monospace").FontSize(11).
						TextColor(t.TextMuted).SingleLine().Tooltip(p.Value)
				})
			}
		})
	})
}

// historyDetailURLs lists a batch record's addresses, one per line as recorded.
// Single sends already show their URL as the headline, so this is batch-only.
func (a *app) historyDetailURLs(c *ui.Context, t *ui.Theme, h *result) {
	if !h.Batch() || strings.TrimSpace(h.URL) == "" {
		return
	}
	lines := strings.Split(h.URL, "\n")
	ui.Column(c).Gap(8).FillWidth().Children(func() {
		ui.Row(c).FillWidth().Gap(8).AlignItems(ui.Center).Children(func() {
			ui.Text(c, T("请求地址")).FontSize(11.5).Bold().TextColor(t.TextMuted)
			ui.Text(c, fmt.Sprintf(T("%d 个"), countURLs(lines))).FontSize(11).TextColor(t.TextMuted)
		})
		ui.Column(c).Gap(2).FillWidth().Children(func() {
			for _, line := range lines {
				line := line
				ui.Text(c, line).Font("monospace").FontSize(11).TextColor(t.Text).
					Wrap().Selectable()
			}
		})
	})
}

// countURLs counts real addresses, ignoring the "…（另有 N 个地址未记录）" tail.
func countURLs(lines []string) int {
	n := 0
	for _, l := range lines {
		// 只用「…（另有 N 个地址未记录）」这一行不是地址；模板地址（{{host}}）
		// 也算一条，不能靠 http:// 前缀判断。
		if l = strings.TrimSpace(l); l != "" && !strings.HasPrefix(l, "…") {
			n++
		}
	}
	return n
}

// historyRowKey identifies a history row for selection. Time plus URL is unique
// enough within one history (two requests to the same URL in the same
// nanosecond are not a case worth encoding), and it survives filtering.
func historyRowKey(r *result) string {
	if r == nil {
		return ""
	}
	return r.At.Format("2006-01-02T15:04:05.000000000") + "|" + r.Method + "|" + r.URL
}
