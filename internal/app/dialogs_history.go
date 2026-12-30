package app

// 请求历史弹窗：弹窗外壳、左列按日分组的记录列表，以及左右两列共用的
// 展示小工具（方法徽标配色、路径、耗时、大小）。
//
// 两栏结构需要更宽的弹窗，所以这里用 historyModal 而不是共享的 appModal
// （720 宽会把详情挤到换行，见 06-请求历史 规格 §0 第 1 行）。右列的记录
// 详情见 dialogs_history_detail.go，两条记录的行级对比见 dialogs_history_diff.go。

import (
	"fmt"
	"sort"
	"strings"
	"time"

	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
)

// historyModal 是历史弹窗专用外壳：比共享的 appModal 宽 240 DIP。
// 高度上限的推导与 appModal 一致，不要改成百分比——见 appModal 的注释。
func historyModal(open *ui.Signal[bool], body func()) {
	c := ui.Current()
	size := c.Size()
	ui.Dialog(open, func(panel ui.Element) {
		width := func() float32 { return dialogPanelWidth(960, size.Get().Width) }
		panel.Style(s.Width(width), s.Gap(0))
		col := ui.Column().Style(s.Gap(0),
			s.MaxHeight(func() float32 { return dialogMaxHeight(size.Get().Height) }))
		col.Children(body)
	})
}

// historyListWidth keeps the detail pane readable when the dialog is clamped
// to a narrow window: the list gives up width before the detail's controls
// spill past the card edge. 392 is the design's list width at 960.
func historyListWidth(panelW float32) float32 {
	if panelW <= 0 {
		panelW = 960
	}
	w := panelW * 0.42
	if w > 392 {
		w = 392
	}
	// Keep the detail pane at least 240 DIP; the list gives up width before
	// the detail's action row spills past the card under a large UI zoom.
	if maxList := panelW - 240; w > maxList {
		w = maxList
	}
	if w < 120 {
		w = 120
	}
	return w
}

// historyBodyHeight is the list/detail row's height for a window: the modal's
// 88% ceiling less the fixed header bands and chrome, floored at 200. A window
// whose size is not known yet falls back to a concrete height, since Height(0)
// collapses the row rather than leaving it auto-sized.
func historyBodyHeight(winH float32) float32 {
	if winH <= 0 {
		return 560
	}
	h := winH*0.88 - (historyHeaderH + historyFilterH + historyChromeH)
	if h < 200 {
		h = 200
	}
	return h
}

// historyRows returns the filtered rows and keeps the selection on the same
// record rather than the same index: filtering moves rows, and the detail pane
// would otherwise switch to another request.
func (a *app) historyRows() []*result {
	rows := a.historyMatches(a.historyFilter)
	// 默认倒序（最新在前）；切换正序时按时间升序，同时间的记录保持原有相对顺序。
	asc := a.historyOrderSignal().Peek() == 1
	sort.SliceStable(rows, func(i, j int) bool {
		if asc {
			return rows[i].At.Before(rows[j].At)
		}
		return rows[i].At.After(rows[j].At)
	})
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
	return rows
}

func (a *app) historyDialog() {
	c := ui.Current()
	historyModal(a.historyOpen, func() {
		t := ui.Untrack(c.Theme)
		// Header and body follow selection/filter changes. The filter row stays
		// outside the dynamic part so its input is not rebuilt while typing.
		ui.DynamicOn(a.historyRevSignal().Get, func(int) {
			a.historyHeader(t, len(a.historyRows()))
		})
		a.historyFilters(t)

		size := c.Size()
		listW := func() float32 {
			return historyListWidth(dialogPanelWidth(960, size.Get().Width))
		}
		bodyH := func() float32 { return historyBodyHeight(size.Get().Height) }

		body := ui.Row().Style(s.Grow(1), s.MinHeight(0), s.Height(bodyH))

		body.Children(func() {
			ui.DynamicOn(a.historyRevSignal().Get, func(int) {
				rows := a.historyRows()
				a.historyList(t, rows, listW)
				ui.Box().Style(s.Width(1), s.Height(s.Fill), s.Background(s.Palette.Border))
				a.historyDetail(t, rows, bodyH)
			})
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
		ui.Box().Style(s.Radius(100), s.Background(t.Surface), s.Padding(4, 8)).Children(func() {
			ui.Textf(T("%d 条"), n).Style(s.FontSize(11), s.TextColor(t.TextMuted))
		})
		ui.Spacer().Style(s.Grow(1))
		controlButton(T("清空历史"), T("清空请求历史")).Style(s.TextColor(t.Danger)).OnClick(func() {
			a.clearHistory()
		})
		dialogCloseButtonSized(T("关闭"), 28, func() {
			a.historyOpen.Set(false)
		})
	})
}

// historyOrderSignal is the sort order the icon button toggles: 0 倒序 (newest
// first, default), 1 正序. Selection stays on the same record through
// historySelectedKey.
func (a *app) historyOrderSignal() *ui.Signal[int] {
	if a.historyOrderSig == nil {
		a.historyOrderSig = ui.NewSignal(0)
	}
	return a.historyOrderSig
}

// historyFilters is the 54-high filter row: text search, collection scope and
// the order toggle. The scope dropdown replaces the old checkbox ("显示全部根"),
// which could only answer "all or current" and forced the common question —
// "what did I send from the other collection?" — into a toggle.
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
		ui.Row().Style(s.Grow(1), s.Height(appControlHeight), s.BorderWidth(1), s.BorderColor(t.Border), s.Radius(appControlRadius), s.Padding(0, 8), s.Gap(6), s.Align(s.Center)).Children(func() {
			ui.Icon(iconSearch).Style(s.FontSize(12), s.TextColor(t.TextMuted))
			ui.TextInput(a.historyFilterSignal()).
				Placeholder(T("过滤 URL / 方法 / 状态码")).Style(s.BorderWidth(0), s.BorderColor(s.Transparent), s.Background(s.Transparent), s.FontSize(12), s.Grow(1), s.MinWidth(0)).
				Label(T("历史过滤"))
			// The field writes its signal; the watch carries the edit into the
			// filter field and rebuilds the list (a synced filter matches the
			// model and is skipped).
			watchAfterChange(a.historyFilterSignal().Get, func() string { return a.historyFilter }, a.setHistoryFilter)
		})
		// The picker binds the app's persistent form signal and applies the
		// choice in its own handler: the old local copy was compared at build
		// time, so picking another collection range did nothing.
		a.ensureForms().selectStr("history-scope", cur, labels, func(v string) {
			for i, lbl := range labels {
				if v == lbl {
					a.historyRootFilter = scopes[i].Root
					break
				}
			}
			a.historySelected = 0
			a.historySelectedKey = ""
			a.touchHistory()
		}).Style(s.Width(164), s.Height(appControlHeight)).Label(T("集合范围"))
		orderToggleButton(a.historyOrderSignal(), T("切换历史排序"), a.touchHistory)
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

// historyItem is one row of the history list: the row's stable key, its
// position in the filtered list, the entry, the day header it starts (if any),
// and whether it is the selected row. Changing selected or day changes the
// item, so ui.List replaces only that row.
type historyItem struct {
	key      string
	index    int
	day      string
	entry    *result
	selected bool
}

// historyList draws the left column: day headers plus one 72-high row per entry.
func (a *app) historyList(t *ui.Theme, rows []*result, listW func() float32) {
	if len(rows) == 0 {
		ui.Column().Style(s.Width(listW), s.MinHeight(120), s.Height(s.Fill), s.Background(t.Surface)).Children(func() {
			ui.Text(T("没有匹配的记录")).Style(s.FontSize(12), s.TextColor(t.TextMuted), s.Padding(32, 16))
		})
		return
	}
	items := make([]historyItem, len(rows))
	lastDay := ""
	for i, h := range rows {
		day := ""
		if d := historyDayLabel(h.At); d != lastDay {
			lastDay = d
			day = d
		}
		items[i] = historyItem{key: historyRowKey(h), index: i, day: day, entry: h, selected: i == a.historySelected}
	}
	list := ui.List(items, func(it historyItem) string { return it.key }, func(it historyItem, _ ui.ListRow) {
		i, h := it.index, it.entry
		if it.day != "" {
			day := it.day
			ui.Row().Style(s.Height(34), s.Width(s.Fill), s.Padding(0, 12), s.Align(s.Center)).Children(func() {
				ui.Text(day).Style(s.FontSize(11), s.TextColor(t.TextMuted))
			})
		}
		selected := it.selected
		row := ui.ButtonBase().Label(fmt.Sprintf(T("历史记录 %d"), i+1)).
			Style(s.Width(s.Fill), s.Height(72), s.Padding(12), s.Radius(0))
		if selected {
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
					ui.Box().Style(s.Width(40), s.Height(18), s.Radius(4), s.Background(bg), s.Justify(s.Center), s.Align(s.Center)).Children(func() {
						// 批量行没有 HTTP 方法，徽标写「批量」比一个 RUN 更好认。
						short := historyMethodShort(h.Method)
						if h.Batch() {
							short = T("批量")
						}
						ui.Text(short).Style(s.FontSize(10), s.FontWeight(s.Bold), s.TextColor(fg), s.Font("monospace"), s.SingleLine(true))
					})
					if h.Batch() {
						// 批量行没有单个状态码：用汇总代替路径与状态。
						ui.Text(h.Digest).Style(s.FontSize(12), s.TextColor(t.Text), s.Grow(1), s.MinWidth(0), s.SingleLine(true)).Tooltip(h.Digest)
					} else {
						ui.Text(historyPath(h.URL)).Style(s.Font("monospace"), s.FontSize(12.5), s.TextColor(t.Text), s.Grow(1), s.MinWidth(0), s.SingleLine(true))
						ui.Text(fmt.Sprint(h.Status)).Style(s.Font("monospace"), s.FontSize(11), s.FontWeight(s.Bold), s.TextColor(statusColor(h.Status, h.Err != nil, t.Danger, t.Success, t.TextMuted)))
					}
				})
				// 次行：集合 · 时间 / 耗时 · 大小
				ui.Row().Style(s.Height(18), s.Width(s.Fill), s.Gap(6), s.Align(s.Center)).Children(func() {
					meta := historyRowMeta(h)
					if h.Channel != "" {
						meta += " · " + h.Channel
					}
					ui.Text(meta).Style(s.FontSize(11), s.TextColor(t.TextMuted), s.Grow(1), s.MinWidth(0), s.SingleLine(true))
					if h.Batch() {
						label := fmt.Sprintf(T("%d 通过 / %d 失败"), h.Passed, h.Failed)
						col := t.Success
						if h.Failed > 0 {
							col = t.Danger
						}
						ui.Text(label).Style(s.FontSize(11), s.TextColor(col), s.SingleLine(true))
						return
					}
					ui.Text(historyRowTiming(h)).Style(s.Font("monospace"), s.FontSize(11), s.TextColor(t.TextMuted), s.SingleLine(true))
				})
			})
		})
		row.OnClick(func() {
			a.historySelected = i
			a.historySelectedKey = historyRowKey(h)
			a.touchHistory()
		})
	})
	list.Style(s.Width(listW), s.MinHeight(120), s.Height(s.Fill), s.Background(t.Surface), s.Overflow(s.Scroll))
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

// historyRowKey identifies a history row for selection. Time plus URL is unique
// enough within one history (two requests to the same URL in the same
// nanosecond are not a case worth encoding), and it survives filtering.
func historyRowKey(r *result) string {
	if r == nil {
		return ""
	}
	return r.At.Format("2006-01-02T15:04:05.000000000") + "|" + r.Method + "|" + r.URL
}
