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

	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
)

// historyModal 是历史弹窗专用外壳：比共享的 appModal 宽 240 DIP。
// 高度上限的推导与 appModal 一致，不要改成百分比——见 appModal 的注释。
func historyModal(open *bool, body func()) {
	c := ui.Current()
	_ = c
	// TODO(mygo 1.0): c.Size() returns a ui.Reader[ui.Size] (.Get().Width, .Get().Height) in 1.0: read it with Get in a binding to follow it
	sz := c.Size().Get()
	_, h := sz.Width, sz.Height
	// TODO(mygo 1.0): ui.Modal is gone: use ui.Dialog(open, func(panel ui.Element) { … })
	ui.Dialog(dialogSignal(open), func(panel ui.Element) {
		panel.Style(s.Width(960), s.Gap(0))
		col := ui.Column().Style(s.Gap(0))
		if h > 0 {
			col = col.Style(s.MaxHeight(h * 0.88))
		} else {
			col = col.Style(s.MaxHeight(s.Percent(88)))
		}
		col.Children(body)
	})
}

func (a *app) historyDialog() {
	c := ui.Current()
	_ = c
	historyModal(&a.historyOpen, func() {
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

		a.historyHeader(t, len(rows))
		a.historyFilters(t)

		// TODO(mygo 1.0): c.Size() returns a ui.Reader[ui.Size] (.Get().Width, .Get().Height) in 1.0: read it with Get in a binding to follow it
		sz := c.Size().Get()
		winW, winH := sz.Width, sz.Height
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

		body := ui.Row().Style(s.Grow(1), s.MinHeight(0))
		if bodyH > 0 {
			// TODO(mygo 1.0): .Height is an attribute now: put s.Height(…) in the element's Style, given a signal or a function of the state
			body = body.Style(s.Height(bodyH))
		}

		body.Children(func() {
			a.historyList(t, rows)
			ui.Box().Style(s.Width(1), s.Height(s.Fill), s.Background(s.Palette.Border))
			a.historyDetail(t, rows, bodyH)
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
func (a *app) historyHeader(t *ui.Theme, n int) {
	ui.Row().Style(s.Height(historyHeaderH), s.Width(s.Fill), s.Padding(0, 16), s.Gap(8), s.Align(s.Center)).Children(func() {
		ui.Text(T("请求历史")).Style(s.FontWeight(s.Bold), s.FontSize(16))
		// TODO(mygo 1.0): .Background(t.Surface) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Background(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
		ui.Box().Style(s.Radius(100), s.Background(t.Surface), s.Padding(4, 8)).Children(func() {
			// TODO(mygo 1.0): .TextColor(t.TextMuted) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.TextColor(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
			ui.Textf(T("%d 条"), n).Style(s.FontSize(11), s.TextColor(t.TextMuted))
		})
		ui.Spacer().Style(s.Grow(1))
		// TODO(mygo 1.0): .TextColor(t.Danger) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.TextColor(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
		controlButton(T("清空历史"), T("清空请求历史")).Style(s.TextColor(t.Danger)).OnClick(func() {
			a.clearHistory()
		})
		dialogCloseButtonSized(T("关闭"), 28, func() {
			a.historyOpen = false
		})
	})
}

// historyFilters is the 54-high filter row: text search plus the collection
// scope dropdown. It replaces the old checkbox ("显示全部根"), which could only
// answer "all or current" and forced the common question — "what did I send from
// the other collection?" — into a toggle.
func (a *app) historyFilters(t *ui.Theme) {
	scopes := a.historyScopes()
	labels := historyScopeLabels(scopes)
	cur := labels[0]
	for i, sc := range scopes {
		if sc.Root == a.historyRootFilter {
			cur = labels[i]
			break
		}
	}
	ui.Row().Style(s.Height(historyFilterH), s.Width(s.Fill), s.Padding(0, 12), s.Gap(10), s.Align(s.Center)).Children(func() {
		// TODO(mygo 1.0): .Border(t.Border) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.BorderWidth(func() … {…}), s.BorderColor(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
		ui.Row().Style(s.Grow(1), s.Height(appControlHeight), s.BorderWidth(1), s.BorderColor(t.Border), s.Radius(appControlRadius), s.Padding(0, 8), s.Gap(6), s.Align(s.Center)).Children(func() {
			// TODO(mygo 1.0): .TextColor(t.TextMuted) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.TextColor(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
			ui.Icon(iconSearch).Style(s.FontSize(12), s.TextColor(t.TextMuted))
			// TODO(mygo 1.0): ui.TextInput takes a signal in 1.0, not a pointer: keep a.historyFilter in a *ui.Signal and pass it
			in := textInputField(&a.historyFilter).
				Placeholder(T("过滤 URL / 方法 / 状态码")).Style(s.BorderWidth(0), s.BorderColor(s.Transparent), s.Background(s.Transparent), s.FontSize(12)).
				Label(T("历史过滤"))
			// TODO(mygo 1.0): .MinWidth is an attribute now: put s.MinWidth(…) in the element's Style, given a signal or a function of the state
			// TODO(mygo 1.0): .Grow is an attribute now: put s.Grow(…) in the element's Style, given a signal or a function of the state
			in.Style(s.Grow(1)).Style(s.MinWidth(0))
		})
		// TODO(mygo 1.0): ui.Select takes a signal in 1.0, not a pointer: keep cur in a *ui.Signal and pass it
		sel := selectField(&cur, labels).Style(s.Width(164), s.Height(appControlHeight)).Label(T("集合范围"))
		// TODO(mygo 1.0): Changed() is gone: .OnChange(fn) runs after the user changes the widget's value; ui.Watch or ui.Effect on its signal follow the app's writes too
		sel.OnChange(func() {
			for i, lbl := range labels {
				if lbl == cur {
					a.historyRootFilter = scopes[i].Root
					break
				}
			}
			a.historySelected = 0

		})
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
func (a *app) historyList(t *ui.Theme, rows []*result) {
	// TODO(mygo 1.0): .Background(t.Surface) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Background(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
	scroll := ui.ScrollView().Style(s.Width(392), s.MinHeight(120), s.Height(s.Fill), s.Background(t.Surface), s.Align(s.Start))
	scroll.Children(func() {
		if len(rows) == 0 {
			// TODO(mygo 1.0): .TextColor(t.TextMuted) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.TextColor(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
			ui.Text(T("没有匹配的记录")).Style(s.FontSize(12), s.TextColor(t.TextMuted), s.Padding(32, 16))
			return
		}
		lastDay := ""
		for i, h := range rows {
			i, h := i, h
			// TODO(mygo 1.0): this if runs once, as the view is made: if it depends on state, use ui.Show, ui.For or ui.Dynamic
			if day := historyDayLabel(h.At); day != lastDay {
				lastDay = day
				ui.Row().Style(s.Height(34), s.Width(s.Fill), s.Padding(0, 12), s.Align(s.Center)).Children(func() {
					// TODO(mygo 1.0): .TextColor(t.TextMuted) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.TextColor(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
					ui.Text(day).Style(s.FontSize(11), s.TextColor(t.TextMuted))
				})
			}
			selected := i == a.historySelected
			row := ui.ButtonBase().Label(fmt.Sprintf(T("历史记录 %d"), i+1)).
				Style(s.Width(s.Fill), s.Height(72), s.Padding(12), s.Radius(0))
			if selected {
				// TODO(mygo 1.0): .Background is an attribute now: put s.Background(…) in the element's Style, given a signal or a function of the state
				row = row.Style(s.Background(t.Accent.Alpha(0.16)))
			}
			row.Children(func() {
				ui.Column().Style(s.Width(s.Fill), s.Gap(4)).Children(func() {
					// 主行：方法徽标 + 路径 + 状态码
					ui.Row().Style(s.Height(18), s.Width(s.Fill), s.Gap(6), s.Align(s.Center)).Children(func() {
						bg, fg := historyMethodColors(h.Method, selected, t)
						// Centre the label in the badge: a Box places its child at the
						// top-left, so "GET" sat against the corner and looked one
						// pixel high-next to the path on the same line.
						// TODO(mygo 1.0): .Background(bg) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Background(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
						ui.Box().Style(s.Width(40), s.Height(18), s.Radius(4), s.Background(bg), s.Justify(s.Center), s.Align(s.Center)).Children(func() {
							// 批量行没有 HTTP 方法，徽标写「批量」比一个 RUN 更好认。
							short := historyMethodShort(h.Method)
							if h.Batch() {
								short = T("批量")
							}
							// TODO(mygo 1.0): .TextColor(fg) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.TextColor(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
							ui.Text(short).Style(s.FontSize(10), s.FontWeight(s.Bold), s.TextColor(fg), s.Font("monospace"), s.SingleLine(true))
						})
						if h.Batch() {
							// 批量行没有单个状态码：用汇总代替路径与状态。
							// TODO(mygo 1.0): .TextColor(t.Text) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.TextColor(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
							ui.Text(h.Digest).Style(s.FontSize(12), s.TextColor(t.Text), s.Grow(1), s.MinWidth(0), s.SingleLine(true)).Tooltip(h.Digest)
						} else {
							// TODO(mygo 1.0): .TextColor(t.Text) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.TextColor(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
							ui.Text(historyPath(h.URL)).Style(s.Font("monospace"), s.FontSize(12.5), s.TextColor(t.Text), s.Grow(1), s.MinWidth(0), s.SingleLine(true))
							// TODO(mygo 1.0): .TextColor(statusColor(h.Status, h.Err != nil, t.Danger, t.Success, t.TextMuted)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.TextColor(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
							ui.Text(fmt.Sprint(h.Status)).Style(s.Font("monospace"), s.FontSize(11), s.FontWeight(s.Bold), s.TextColor(statusColor(h.Status, h.Err != nil, t.Danger, t.Success, t.TextMuted)))
						}
					})
					// 次行：集合 · 时间 / 耗时 · 大小
					ui.Row().Style(s.Height(18), s.Width(s.Fill), s.Gap(6), s.Align(s.Center)).Children(func() {
						meta := historyRowMeta(h)
						if h.Channel != "" {
							meta += " · " + h.Channel
						}
						// TODO(mygo 1.0): .TextColor(t.TextMuted) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.TextColor(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
						ui.Text(meta).Style(s.FontSize(11), s.TextColor(t.TextMuted), s.Grow(1), s.MinWidth(0), s.SingleLine(true))
						if h.Batch() {
							label := fmt.Sprintf(T("%d 通过 / %d 失败"), h.Passed, h.Failed)
							col := t.Success
							if h.Failed > 0 {
								col = t.Danger
							}
							// TODO(mygo 1.0): .TextColor(col) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.TextColor(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
							ui.Text(label).Style(s.FontSize(11), s.TextColor(col), s.SingleLine(true))
							return
						}
						// TODO(mygo 1.0): .TextColor(t.TextMuted) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.TextColor(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
						ui.Text(historyRowTiming(h)).Style(s.Font("monospace"), s.FontSize(11), s.TextColor(t.TextMuted), s.SingleLine(true))
					})
				})
			})
			// TODO(mygo 1.0): this handler changes a.historySelected, which the view now reads once: keep it in a signal (ui.NewSignal) and give the elements showing it the signal or a function
			row.OnClick(func() {
				a.historySelected = i
			})
		}
	})
}

// historyDetail draws the right column: status line, URL, meta, then the
// request info / body / headers sections and a bottom-pinned action row.
func (a *app) historyDetail(t *ui.Theme, rows []*result, paneH float32) {
	if len(rows) == 0 {
		ui.Column().Style(s.Grow(1), s.Align(s.Center), s.Justify(s.Center)).Children(func() {
			// TODO(mygo 1.0): .TextColor(t.TextMuted) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.TextColor(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
			ui.Text(T("暂无记录")).Style(s.FontSize(13), s.TextColor(t.TextMuted))
		})
		return
	}
	h := rows[a.historySelected]
	// Actions are a fixed footer of a height-bounded column: long details scroll
	// above them, and the footer can never be pushed past the card edge (where
	// it used to draw over the status bar).
	detail := ui.Column().Style(s.Grow(1), s.MinWidth(0), s.MinHeight(0))
	if paneH > 0 {
		// TODO(mygo 1.0): .Height is an attribute now: put s.Height(…) in the element's Style, given a signal or a function of the state
		detail = detail.Style(s.Height(paneH))
	}
	detail.Children(func() {
		ui.ScrollView().Style(s.Grow(1), s.MinWidth(0), s.MinHeight(0)).Children(func() {
			ui.Column().Style(s.Padding(24), s.Gap(18), s.Width(s.Fill)).Children(func() {
				a.historyDetailHead(t, h)
				a.historyDetailInfo(t, h)
				a.historyDetailURLs(t, h)
				a.historyDetailParams(t, h)
				a.historyDetailBody(t, h)
				a.historyDetailAssertions(t, h)
				a.historyDetailHeaders(t, h)
			})
		})
		// TODO(mygo 1.0): .Background(t.Border) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Background(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
		ui.Box().Style(s.Width(s.Fill), s.Height(1), s.Background(t.Border))
		ui.Row().Style(s.Width(s.Fill), s.Height(52), s.Padding(0, 24)).Children(func() {
			a.historyDetailActions(t, h)
		})
	})
}

func (a *app) historyDetailHead(t *ui.Theme, h *result) {
	ui.Column().Style(s.Gap(8), s.Width(s.Fill)).Children(func() {
		ui.Row().Style(s.Height(20), s.Width(s.Fill), s.Gap(8), s.Align(s.Center)).Children(func() {
			bg, fg := historyMethodColors(h.Method, true, t)
			// Row, not Box: a Box places the label at its top-left and ignores the
			// alignment props, so the method sat against the top edge of its chip.
			// TODO(mygo 1.0): .Background(bg) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Background(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
			ui.Row().Style(s.Height(20), s.Padding(0, 8), s.Radius(4), s.Background(bg), s.Justify(s.Center), s.Align(s.Center), s.NoShrink(true)).Children(func() {
				detailShort := historyMethodShort(h.Method)
				if h.Batch() {
					detailShort = T("批量")
				}
				// TODO(mygo 1.0): .TextColor(fg) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.TextColor(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
				ui.Text(detailShort).Style(s.Font("monospace"), s.FontSize(11), s.FontWeight(s.Bold), s.TextColor(fg))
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
			// TODO(mygo 1.0): .Background(pillBg) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Background(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
			ui.Box().Style(s.Radius(100), s.Padding(4, 8), s.Background(pillBg)).Children(func() {
				// TODO(mygo 1.0): .TextColor(pillFg) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.TextColor(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
				ui.Text(pillText).Style(s.Font("monospace"), s.FontSize(10.5), s.FontWeight(s.Bold), s.TextColor(pillFg))
			})
			ui.Spacer().Style(s.Grow(1))
			// TODO(mygo 1.0): .TextColor(t.TextMuted) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.TextColor(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
			ui.Text(h.At.Format("2006-01-02 15:04:05")).Style(s.Font("monospace"), s.FontSize(11), s.TextColor(t.TextMuted), s.SingleLine(true))
		})
		headline := h.URL
		if h.Batch() {
			headline = h.Digest
		}
		// TODO(mygo 1.0): .TextColor(t.Text) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.TextColor(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
		ui.Text(headline).Style(s.Font("monospace"), s.FontSize(13), s.TextColor(t.Text)).Selectable()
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
		// TODO(mygo 1.0): this if runs once, as the view is made: if it depends on state, use ui.Show, ui.For or ui.Dynamic
		if meta != "" {
			// TODO(mygo 1.0): .TextColor(t.TextMuted) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.TextColor(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
			ui.Text(meta).Style(s.Font("monospace"), s.FontSize(11), s.TextColor(t.TextMuted), s.SingleLine(true))
		}
	})
}

func (a *app) historyDetailInfo(t *ui.Theme, h *result) {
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
	ui.Column().Style(s.Gap(8), s.Width(s.Fill)).Children(func() {
		// TODO(mygo 1.0): .TextColor(t.TextMuted) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.TextColor(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
		ui.Text(T("请求信息")).Style(s.FontSize(11.5), s.FontWeight(s.Bold), s.TextColor(t.TextMuted))
		ui.Column().Style(s.Gap(6), s.Width(s.Fill)).Children(func() {
			if h.Batch() {
				// 批量记录没有单一请求：内容类型与绑定来源都不适用，
				// 汇总句已经作为标题显示，不必再重复一行。
				historyInfoRow(t, T("操作对象"), fmt.Sprintf(T("%d 个请求"), h.Passed+h.Failed), false)
			} else {
				historyInfoRow(t, T("请求名称"), name, false)
				historyInfoRow(t, T("内容类型"), ctype, true)
				historyInfoRow(t, T("请求来源"), source, false)
			}
			historyInfoRow(t, T("所属集合"), coll, false)
			// 谁 / 什么时候 / 通过什么方式 / 做了什么：At 已在头部，这里补其余四项。
			actor := h.Actor
			if actor == "" {
				actor = T("未记录来源")
			}
			historyInfoRow(t, T("操作者"), actor, false)
			historyInfoRow(t, T("方式"), firstNonEmpty(h.Channel, T("未记录")), false)
			historyInfoRow(t, T("操作"), firstNonEmpty(h.Action, T("未记录")), false)
			if h.Digest != "" && !h.Batch() {
				historyInfoRow(t, T("汇总"), h.Digest, false)
			}
		})
	})
}

func historyInfoRow(t *ui.Theme, label, value string, mono bool) {
	ui.Row().Style(s.Width(s.Fill), s.Gap(12), s.Align(s.Center)).Children(func() {
		// TODO(mygo 1.0): .TextColor(t.TextMuted) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.TextColor(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
		ui.Text(label).Style(s.FontSize(11.5), s.TextColor(t.TextMuted), s.Width(72))
		// Build the value node once. Creating it before the branch left a second
		// copy in the tree, so 内容类型 rendered its value twice.
		if mono {
			// TODO(mygo 1.0): .TextColor(t.TextMuted) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.TextColor(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
			ui.Text(value).Style(s.Font("monospace"), s.FontSize(12), s.TextColor(t.TextMuted), s.Grow(1), s.MinWidth(0), s.SingleLine(true))
		} else {
			// TODO(mygo 1.0): .TextColor(t.Text) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.TextColor(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
			ui.Text(value).Style(s.FontSize(12), s.TextColor(t.Text), s.Grow(1), s.MinWidth(0), s.SingleLine(true))
		}
	})
}

// historyDetailAssertions shows the assertion list of a recorded run. Rows
// written before Assertions existed only have the tally, so they get one note
// instead of an empty table.
func (a *app) historyDetailAssertions(t *ui.Theme, h *result) {
	if h.Batch() {
		return
	}
	total := h.Passed + h.Failed
	if total == 0 {
		return
	}
	ui.Column().Style(s.Gap(8), s.Width(s.Fill)).Children(func() {
		ui.Row().Style(s.Gap(8), s.Align(s.Center)).Children(func() {
			// TODO(mygo 1.0): .TextColor(t.TextMuted) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.TextColor(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
			ui.Text(T("断言")).Style(s.FontSize(11.5), s.FontWeight(s.Bold), s.TextColor(t.TextMuted))
			label := fmt.Sprintf(T("%d / %d 通过"), h.Passed, total)
			note := ""
			col := t.Success
			if h.Failed > 0 {
				col = t.Danger
			}
			if len(h.Assertions) == 0 {
				note = T("这条记录来自旧版本，只保留了通过数；重新发送后可看到逐条结果。")
			}
			// TODO(mygo 1.0): .TextColor(col) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.TextColor(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
			ui.Text(label).Style(s.FontSize(11), s.TextColor(col))
			if note != "" {
				// TODO(mygo 1.0): .TextColor(t.TextMuted) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.TextColor(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
				ui.Text(note).Style(s.FontSize(10.5), s.TextColor(t.TextMuted), s.Grow(1), s.MinWidth(0))
			}
		})
		// Only draw the table when the per-assertion list was recorded: with
		// just the tally, a row saying "没有断言失败" contradicts a non-zero
		// failure count.
		if len(h.Assertions) > 0 {
			assertTableRows(t, h.Assertions, nil, "")
		}
	})
}

func (a *app) historyDetailBody(t *ui.Theme, h *result) {
	// TODO(mygo 1.0): this if runs once, as the view is made: if it depends on state, use ui.Show, ui.For or ui.Dynamic
	if h.Err != nil {
		ui.Column().Style(s.Gap(8), s.Width(s.Fill)).Children(func() {
			// TODO(mygo 1.0): .TextColor(t.TextMuted) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.TextColor(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
			ui.Text(T("错误")).Style(s.FontSize(11.5), s.FontWeight(s.Bold), s.TextColor(t.TextMuted))
			// TODO(mygo 1.0): .Background(t.Surface) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Background(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
			// TODO(mygo 1.0): .Border(t.Border) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.BorderWidth(func() … {…}), s.BorderColor(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
			ui.Box().Style(s.Width(s.Fill), s.Background(t.Surface), s.BorderWidth(1), s.BorderColor(t.Border), s.Radius(8), s.Padding(12)).Children(func() {
				// TODO(mygo 1.0): .TextColor(t.Danger) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.TextColor(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
				ui.Text(h.Err.Error()).Style(s.Font("monospace"), s.FontSize(11), s.TextColor(t.Danger)).Selectable()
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
	ui.Column().Style(s.Gap(8), s.Width(s.Fill)).Children(func() {
		ui.Row().Style(s.Width(s.Fill), s.Gap(6), s.Align(s.Center)).Children(func() {
			// TODO(mygo 1.0): .TextColor(t.TextMuted) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.TextColor(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
			ui.Text(bodyLabel).Style(s.FontSize(11.5), s.FontWeight(s.Bold), s.TextColor(t.TextMuted))
			ui.Spacer().Style(s.Grow(1))
			// TODO(mygo 1.0): this if runs once, as the view is made: if it depends on state, use ui.Show, ui.For or ui.Dynamic
			if h.ContentType != "" && strings.Contains(h.ContentType, "json") {
				// TODO(mygo 1.0): .Background(t.Surface) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Background(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
				ui.Box().Style(s.Radius(4), s.Background(t.Surface), s.Padding(2, 4)).Children(func() {
					// TODO(mygo 1.0): .TextColor(t.TextMuted) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.TextColor(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
					ui.Text("JSON").Style(s.Font("monospace"), s.FontSize(9.5), s.TextColor(t.TextMuted))
				})
			}
		})
		// 代码块给固定上限：一条 2 MB 的响应不该把详情撑成无限长。
		// TODO(mygo 1.0): .Background(t.Surface) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Background(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
		// TODO(mygo 1.0): .Border(t.Border) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.BorderWidth(func() … {…}), s.BorderColor(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
		ui.ScrollView().Style(s.Width(s.Fill), s.MaxHeight(240), s.Background(t.Surface), s.BorderWidth(1), s.BorderColor(t.Border), s.Radius(8), s.Padding(12), s.Align(s.Start)).Children(func() {
			// TODO(mygo 1.0): .TextColor(t.TextMuted) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.TextColor(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
			ui.Text(body).Style(s.Font("monospace"), s.FontSize(11), s.TextColor(t.TextMuted)).Selectable()
		})
	})
}

func (a *app) historyDetailHeaders(t *ui.Theme, h *result) {
	if len(h.Headers) == 0 {
		return
	}
	ui.Column().Style(s.Gap(6), s.Width(s.Fill)).Children(func() {
		ui.Row().Style(s.Width(s.Fill), s.Gap(6), s.Align(s.Center)).Children(func() {
			// TODO(mygo 1.0): .TextColor(t.TextMuted) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.TextColor(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
			ui.Text(T("响应头")).Style(s.FontSize(11.5), s.FontWeight(s.Bold), s.TextColor(t.TextMuted))
			// TODO(mygo 1.0): .TextColor(t.Border) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.TextColor(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
			ui.Text(fmt.Sprint(len(h.Headers))).Style(s.Font("monospace"), s.FontSize(10.5), s.TextColor(t.Border))
		})
		// TODO(mygo 1.0): this loop runs once, as the view is made: if it depends on state, use ui.Show, ui.For or ui.Dynamic
		for _, kv := range h.Headers {
			kv := kv
			ui.Row().Style(s.Width(s.Fill), s.Gap(12)).Children(func() {
				// TODO(mygo 1.0): .TextColor(t.TextMuted) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.TextColor(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
				ui.Text(kv.Name).Style(s.Font("monospace"), s.FontSize(11), s.TextColor(t.TextMuted), s.Width(104), s.SingleLine(true))
				// TODO(mygo 1.0): .TextColor(t.TextMuted) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.TextColor(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
				ui.Text(kv.Value).Style(s.Font("monospace"), s.FontSize(11), s.TextColor(t.TextMuted), s.Grow(1), s.MinWidth(0), s.SingleLine(true)).Selectable()
			})
		}
	})
}

func (a *app) historyDetailActions(t *ui.Theme, h *result) {
	ui.Row().Style(s.Width(s.Fill), s.Height(32), s.Gap(8), s.Justify(s.End), s.Align(s.Center)).Children(func() {
		if h.ReqID != "" {
			controlButton(T("定位原请求"), T("定位原请求")).OnClick(func() {
				if !a.locateHistoryRequest(h) {
					a.setStatus(T("原请求已不存在，可改为从历史新建"), true)
				}
			})
		}
		prev := a.historyPrevious(h)
		controlButton(T("对比上一条"), T("对比上一条响应")).Disabled(prev == nil).OnClick(func() {
			a.openHistoryDiff(h)
		})
		controlPrimaryButton(T("回到请求"), T("从历史回到请求")).OnClick(func() {
			a.reopenHistory(h)
		})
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
func historyMethodColors(method string, solid bool, t *ui.Theme) (bg, fg s.Color) {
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
func (a *app) historyDiffDialog() {
	c := ui.Current()
	_ = c
	if !a.diffOpen {
		return
	}
	appModalAt(&a.diffOpen, appDialogWide, T("对比响应"), func() {
		t := c.Theme()
		from, to := a.diffFrom, a.diffTo
		// TODO(mygo 1.0): this if runs once, as the view is made: if it depends on state, use ui.Show, ui.For or ui.Dynamic
		if from == nil || to == nil {
			ui.Text(T("没有可对比的记录。")).Style(s.TextColor(s.Palette.TextMuted))
			ui.Row().Style(s.Gap(8), s.Justify(s.End)).Children(func() {
				// TODO(mygo 1.0): this handler changes a.diffOpen, which the view now reads once: keep it in a signal (ui.NewSignal) and give the elements showing it the signal or a function
				controlButton(T("关闭"), T("关闭对比")).OnClick(func() {
					a.diffOpen = false
				})
			})
			return
		}
		added, removed := diffStats(a.diffRows)
		ui.Row().Style(s.Gap(8), s.Align(s.Center)).Children(func() {
			ui.Textf("%s %s", to.Method, to.URL).Style(s.FontSize(11), s.Font("monospace"), s.TextColor(s.Palette.
				TextMuted), s.Grow(1), s.MinWidth(0), s.SingleLine(true))
			statusPill(t, fmt.Sprintf("+%d", added), s.Palette.Success)
			statusPill(t, fmt.Sprintf("−%d", removed), s.Palette.Danger)
		})
		ui.Row().Style(s.Gap(8), s.Align(s.Center)).Children(func() {
			ui.Text(T("上一条 ")+from.At.Format("01-02 15:04:05")+"  →  "+T("这一条 ")+to.At.Format("01-02 15:04:05")).
				Style(s.FontSize(10.5), s.Font("monospace"), s.TextColor(s.Palette.TextMuted))
		})
		// TODO(mygo 1.0): this if runs once, as the view is made: if it depends on state, use ui.Show, ui.For or ui.Dynamic
		if added == 0 && removed == 0 {
			ui.Text(T("两次响应的正文完全相同。")).Style(s.FontSize(11), s.TextColor(s.Palette.Success))
			ui.Row().Style(s.Gap(8), s.Justify(s.End)).Children(func() {
				controlButton(T("关闭"), T("关闭对比")).OnClick(func() {
					a.diffOpen = false
				})
			})
			return
		}
		// Hug short diffs: a five-line comparison used to sit in a 240 DIP box.
		ui.ScrollView().Style(s.Width(s.Fill), s.Height(s.Fill), s.MinHeight(96), s.MaxHeight(420), s.BorderWidth(1), s.BorderColor(s.Palette.Border), s.Radius(appControlRadius), s.Padding(8)).Children(func() {
			spans := make([]ui.Span, 0, len(a.diffRows))
			for _, row := range a.diffRows {
				sp := ui.Span{Style: s.Of(s.Font("monospace"), s.FontSize(11))}
				switch row.Kind {
				case diffDel:
					sp.Text = "− " + row.Text + "\n"
					sp.Style = s.Of(s.Font("monospace"), s.FontSize(11), s.TextColor(s.Palette.Danger), s.Background(s.Palette.Danger.Alpha(0.08)))
				case diffAdd:
					sp.Text = "+ " + row.Text + "\n"
					sp.Style = s.Of(s.Font("monospace"), s.FontSize(11), s.TextColor(s.Palette.Success), s.Background(s.Palette.Success.Alpha(0.08)))
				default:
					sp.Text = "  " + row.Text + "\n"
					sp.Style = s.Of(s.Font("monospace"), s.FontSize(11), s.TextColor(s.Palette.TextMuted))
				}
				spans = append(spans, sp)
			}
			ui.Spans(spans).Style(s.Font("monospace"), s.FontSize(11)).Selectable()
		})
		ui.Row().Style(s.Gap(8), s.Justify(s.End)).Children(func() {
			controlButton(T("关闭"), T("关闭对比")).OnClick(func() {
				a.diffOpen = false
			})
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
func (a *app) historyDetailParams(t *ui.Theme, h *result) {
	if h.Batch() || len(h.Params) == 0 {
		return
	}
	total := h.ParamsTotal
	if total < len(h.Params) {
		total = len(h.Params)
	}
	ui.Column().Style(s.Gap(8), s.Width(s.Fill)).Children(func() {
		ui.Row().Style(s.Width(s.Fill), s.Gap(8), s.Align(s.Center)).Children(func() {
			// TODO(mygo 1.0): .TextColor(t.TextMuted) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.TextColor(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
			ui.Text(T("请求参数")).Style(s.FontSize(11.5), s.FontWeight(s.Bold), s.TextColor(t.TextMuted))
			// TODO(mygo 1.0): .TextColor(t.TextMuted) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.TextColor(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
			ui.Textf(T("%d 项"), total).Style(s.FontSize(11), s.TextColor(t.TextMuted))
			// TODO(mygo 1.0): this if runs once, as the view is made: if it depends on state, use ui.Show, ui.For or ui.Dynamic
			if h.ParamsTrunc {
				// TODO(mygo 1.0): .TextColor(t.Warning) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.TextColor(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
				ui.Textf(T("参数过大，仅记录前 %d 项"), len(h.Params)).
					Style(s.FontSize(11), s.TextColor(t.Warning), s.SingleLine(true))
			}
		})
		// TODO(mygo 1.0): .Border(t.Border) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.BorderWidth(func() … {…}), s.BorderColor(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
		ui.Box().Style(s.Width(s.Fill), s.BorderWidth(1), s.BorderColor(t.Border), s.Radius(appControlRadius)).Children(func() {
			// TODO(mygo 1.0): .Background(t.Surface) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Background(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
			// TODO(mygo 1.0): .BorderColor(t.Border) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.BorderColor(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
			ui.Row().Style(s.Height(26), s.Width(s.Fill), s.Padding(0, 8), s.Gap(12), s.Align(s.Center), s.Background(t.Surface), s.BorderColor(t.Border), s.BorderWidth(0, 0, 1, 0)).Children(func() {
				// TODO(mygo 1.0): .TextColor(t.TextMuted) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.TextColor(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
				ui.Text(T("名称")).Style(s.Width(140), s.Shrink(1), s.FontSize(11), s.TextColor(t.TextMuted))
				// TODO(mygo 1.0): .TextColor(t.TextMuted) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.TextColor(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
				ui.Text(T("值")).Style(s.Grow(1), s.MinWidth(0), s.FontSize(11), s.TextColor(t.TextMuted))
			})
			// TODO(mygo 1.0): this loop runs once, as the view is made: if it depends on state, use ui.Show, ui.For or ui.Dynamic
			for i, p := range h.Params {
				p := p
				bg := t.Background
				if i%2 == 1 {
					bg = t.Surface
				}
				// TODO(mygo 1.0): .Background(bg) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Background(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
				ui.Row().Style(s.Height(24), s.Width(s.Fill), s.Padding(0, 8), s.Gap(12), s.Align(s.Center), s.Background(bg)).Children(func() {
					// TODO(mygo 1.0): .TextColor(t.Text) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.TextColor(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
					ui.Text(p.Name).Style(s.Width(140), s.Shrink(1), s.Font("monospace"), s.FontSize(11), s.TextColor(t.Text), s.SingleLine(true)).Tooltip(p.Name)
					// TODO(mygo 1.0): .TextColor(t.TextMuted) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.TextColor(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
					ui.Text(p.Value).Style(s.Grow(1), s.MinWidth(0), s.Font("monospace"), s.FontSize(11), s.TextColor(t.TextMuted), s.SingleLine(true)).Tooltip(p.Value)
				})
			}
		})
	})
}

// historyDetailURLs lists a batch record's addresses, one per line as recorded.
// Single sends already show their URL as the headline, so this is batch-only.
func (a *app) historyDetailURLs(t *ui.Theme, h *result) {
	if !h.Batch() || strings.TrimSpace(h.URL) == "" {
		return
	}
	lines := strings.Split(h.URL, "\n")
	ui.Column().Style(s.Gap(8), s.Width(s.Fill)).Children(func() {
		ui.Row().Style(s.Width(s.Fill), s.Gap(8), s.Align(s.Center)).Children(func() {
			// TODO(mygo 1.0): .TextColor(t.TextMuted) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.TextColor(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
			ui.Text(T("请求地址")).Style(s.FontSize(11.5), s.FontWeight(s.Bold), s.TextColor(t.TextMuted))
			// TODO(mygo 1.0): .TextColor(t.TextMuted) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.TextColor(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
			ui.Textf(T("%d 个"), countURLs(lines)).Style(s.FontSize(11), s.TextColor(t.TextMuted))
		})
		ui.Column().Style(s.Gap(2), s.Width(s.Fill)).Children(func() {
			// TODO(mygo 1.0): this loop runs once, as the view is made: if it depends on state, use ui.Show, ui.For or ui.Dynamic
			for _, line := range lines {
				line := line
				// TODO(mygo 1.0): .TextColor(t.Text) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.TextColor(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
				ui.Text(line).Style(s.Font("monospace"), s.FontSize(11), s.TextColor(t.Text)).
					Selectable()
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
