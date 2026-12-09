package app

import (
	"fmt"
	"os"
	"strings"
	"time"

	"github.com/egoist/mygo"
	"github.com/egoist/mygo/ui"
)

// overviewIconCopy is the mark of the copy button beside the path line: mygo
// has no icon set for it here, so the shape is parsed once rather than per
// frame, as the other inline icons in this app are.
var overviewIconCopy = ui.MustParseSVG([]byte(`<svg viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="1.8" stroke-linecap="round" stroke-linejoin="round"><rect x="8" y="8" width="12" height="12" rx="2"/><path d="M16 8V5a2 2 0 0 0-2-2H5a2 2 0 0 0-2 2v9a2 2 0 0 0 2 2h3"/></svg>`))

// overviewIconRefresh is the reload mark of the page-head button.
var overviewIconRefresh = ui.MustParseSVG([]byte(`<svg viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="1.8" stroke-linecap="round" stroke-linejoin="round"><path d="M4 12a8 8 0 0 1 14-5M20 4v4h-4M20 12a8 8 0 0 1-14 5M4 20v-4h4"/></svg>`))

// overviewStats is what the collection holds, counted once per frame so the
// cards and any other reader cannot disagree (the page used to count the same
// numbers in three places, N1).
type overviewStats struct {
	cols, reqs, docs, envs int
}

func overviewStatsOf(a *app, col *collection) overviewStats {
	st := overviewStats{cols: len(a.collections)}
	if col != nil {
		st.reqs = len(allRequests(col))
		st.docs = len(allDocs(col))
		st.envs = len(col.EnvOrder)
	}
	return st
}

// overviewPane is the aggregate view behind the fixed leftmost tab. Counts
// come from the loaded collection tree, so they match the sidebar after a
// refresh instead of being cached UI numbers.
//
// The page reads top to bottom as one question: where am I (breadcrumb, name,
// path), how much is here (four cards), what can I do (actions), what is the
// state of its two moving parts (field map, sync), and what did I touch last.
func (a *app) overviewPane(c *ui.Context) {
	t := c.Theme()
	col := a.currentCollection()
	ui.Scroll(c).Fill().Padding(14, 20).Children(func() {
		if col == nil {
			ui.Text(c, T("还没有打开的集合")).FontSize(18).Bold()
			ui.Spacer(c).Height(12)
			a.overviewActions(c)
			return
		}
		st := overviewStatsOf(a, col)

		// Where am I: 工作区 / <collection>, then the name with its tag and the
		// path it lives at.
		ui.Row(c).Gap(6).AlignItems(ui.Center).Children(func() {
			ui.Text(c, T("工作区")).FontSize(11.5).TextColor(t.TextMuted)
			ui.Text(c, "/").FontSize(11.5).TextColor(t.Border)
			ui.Text(c, col.Name).FontSize(11.5).TextColor(t.TextMuted).SingleLine()
		})
		ui.Spacer(c).Height(8)
		ui.Row(c).Gap(12).AlignItems(ui.Start).Children(func() {
			ui.Column(c).Gap(3).Grow(1).MinWidth(0).Children(func() {
				ui.Row(c).Gap(8).AlignItems(ui.Center).Children(func() {
					// The name, not "概览": the tab already says 概览, and a
					// heading that repeats it reads as the top level.
					ui.Text(c, col.Name).FontSize(19).Bold().SingleLine()
					overviewTag(c, T("集合概览"), t.Accent, 0.12)
				})
				if col.Dir != "" {
					overviewPathLine(c, a, col)
				}
			})
			overviewHeadButton(c, overviewIconRefresh, T("刚刚刷新"), func() {
				a.reloadCollection(col)
			})
		})

		// How much is here: four cards, one count each, nothing repeated.
		ui.Spacer(c).Height(13)
		overviewStatCards(c, st)

		// What can I do.
		overviewSectionTitle(c, T("常用操作"))
		a.overviewActions(c)

		// The two moving parts of a collection root, side by side.
		ui.Spacer(c).Height(14)
		ui.Row(c).Gap(10).AlignItems(ui.Stretch).Children(func() {
			a.overviewFieldMapCard(c, col)
			a.overviewSyncCard(c, col)
		})

		// A format marker belongs to the collection, not to its sync state: it
		// used to sit under the sync card and read as a sync failure (N4).
		// "No markers" is the summary's way of saying there is nothing to show,
		// so it does not get a tag of its own.
		if meta := lifecycleSummary(col); meta != "" && meta != T("无生命周期标记") {
			ui.Spacer(c).Height(10)
			ui.Row(c).Gap(8).AlignItems(ui.Center).Children(func() {
				overviewTag(c, meta, t.TextMuted, 0.12)
			})
		}
		if col.VersionWarning != "" {
			ui.Spacer(c).Height(10)
			ui.Row(c).Gap(8).AlignItems(ui.Center).Padding(8, 10).
				Background(t.Danger.Alpha(0.08)).Border(1, t.Danger.Alpha(0.35)).Radius(appControlRadius).Children(func() {
				ui.Text(c, col.VersionWarning).FontSize(11).TextColor(t.Danger).Grow(1)
			})
		} else if col.Version != "" && col.Version != "1.0.0" {
			ui.Spacer(c).Height(10)
			ui.Text(c, T("集合格式版本 ")+col.Version).FontSize(10.5).TextColor(t.TextMuted)
		}

		// 集合级公共设置（参数 / 请求头 / 脚本 / 认证）：直接内嵌在本页，
		// 展开即改，保存后就地更新摘要，不再另开页签。
		overviewSectionTitle(c, T("集合设置"))
		a.overviewScopeSettings(c, col)

		// What did I touch last: the open tabs and the sent requests, which are
		// the only two records of use the client already keeps.
		overviewSectionTitle(c, T("最近使用"))
		if items := a.recentItems(); len(items) > 0 {
			overviewRecentList(c, items)
		} else {
			ui.Text(c, T("还没有打开或发送过的请求与文档。")).FontSize(11).TextColor(t.TextMuted)
		}
	})
}

// overviewTag draws the small rounded label the page uses for a level (集合概览)
// and for state (同步正常): a tint of the color behind text in that color.
func overviewTag(c *ui.Context, label string, col ui.Color, alpha float32) {
	ui.Row(c).Padding(1, 6).Radius(10).Background(col.Alpha(alpha)).Shrink(0).Children(func() {
		ui.Text(c, label).FontSize(10).TextColor(col)
	})
}

// overviewPathLine is the short path with a copy button. The tilde form keeps
// the line readable; the full path is in the tooltip and on the clipboard.
func overviewPathLine(c *ui.Context, a *app, col *collection) {
	t := c.Theme()
	ui.Row(c).Gap(6).AlignItems(ui.Center).Children(func() {
		ui.Text(c, pathShort(col.Dir)).FontSize(11).TextColor(t.TextMuted).SingleLine().Tooltip(col.Dir)
		b := ui.ButtonBase(c).Label(T("复制集合路径")).Width(20).Height(20).
			Radius(appControlRadius).Justify(ui.Center).Shrink(0)
		if b.Hovered() {
			b.Background(t.SurfaceHover)
		}
		b.Children(func() {
			ui.Icon(c, overviewIconCopy).FontSize(12).TextColor(t.TextMuted)
		})
		if b.Clicked() {
			mygo.Clipboard.WriteText(col.Dir)
			a.setStatus(T("已复制集合路径"), false)
		}
	})
}

// pathShort shortens a path under the home directory to ~/…, as the design
// shows it; anything else is left alone rather than guessed at.
func pathShort(dir string) string {
	if dir == "" {
		return ""
	}
	home, err := os.UserHomeDir()
	if err != nil || home == "" {
		return dir
	}
	if dir == home {
		return "~"
	}
	if strings.HasPrefix(dir, home+string(os.PathSeparator)) {
		return "~" + dir[len(home):]
	}
	return dir
}

// overviewSectionTitle is a section's heading: the 3 DIP accent bar that marks
// the level, 7 DIP above its content and 14 below the section before it.
func overviewSectionTitle(c *ui.Context, title string) {
	t := c.Theme()
	ui.Spacer(c).Height(14)
	ui.Row(c).Gap(7).AlignItems(ui.Center).Children(func() {
		ui.Box(c).Width(3).Height(13).Radius(2).Background(t.Accent)
		ui.Text(c, title).FontSize(13).Bold()
	})
	ui.Spacer(c).Height(7)
}

// overviewStatCards draws the four counters. Two per row in a narrow window:
// four of them need about 4*(120+10) DIPs, and below that the last one was
// drawn past the right edge.
func overviewStatCards(c *ui.Context, st overviewStats) {
	cards := []struct {
		label     string
		value     int
		hint, tip string
	}{
		{T("集合"), st.cols, T("已打开的根"), T("当前工作区打开的根集合数")},
		{T("请求"), st.reqs, T("当前集合"), T("当前集合内的请求数")},
		{T("文档"), st.docs, "Markdown", T("当前集合内的 Markdown 文档数")},
		{T("环境"), st.envs, T("变量集"), T("当前集合的环境变量集数")},
	}
	winW, _ := c.Size()
	step := len(cards)
	if winW > 0 && winW < appNarrowWidth {
		step = 2
	}
	for i := 0; i < len(cards); i += step {
		from, to := i, i+step
		if to > len(cards) {
			to = len(cards)
		}
		ui.Row(c).Gap(10).Children(func() {
			for _, card := range cards[from:to] {
				overviewCard(c, card.label, card.value, card.hint, card.tip)
			}
		})
	}
}

func overviewCard(c *ui.Context, label string, value int, hint, tip string) {
	t := c.Theme()
	ui.Column(c).Grow(1).MinWidth(120).MinHeight(76).Padding(10, 12).Gap(2).
		Background(t.Surface).Border(1, t.Border).Radius(appCardRadius).Tooltip(tip).Children(func() {
		ui.Text(c, label).FontSize(11).TextColor(t.TextMuted)
		ui.Textf(c, "%d", value).FontSize(24).Bold()
		ui.Text(c, hint).FontSize(10.5).TextColor(t.TextMuted).SingleLine()
	})
}

// overviewInfoCard is the shape both information cards share: a title, a
// paragraph, and a footer row that sits on the bottom edge whatever the
// paragraph's length, so the two cards read as one band.
func overviewInfoCard(c *ui.Context, title string, body, foot func()) {
	t := c.Theme()
	ui.Column(c).Grow(1).MinWidth(0).MinHeight(88).Padding(10, 12).Gap(6).
		Background(t.Surface).Border(1, t.Border).Radius(appCardRadius).Children(func() {
		ui.Text(c, title).FontSize(12).Bold()
		body()
		ui.Spacer(c).Grow(1)
		foot()
	})
}

// overviewHeadButton is the head's refresh action: a bordered chip whose label
// stays a text node. A Button's label is folded into the button's accessible
// name and its children are dropped from the tree, so the copy would not be
// readable as text; a clickable row keeps both.
func overviewHeadButton(c *ui.Context, icon *ui.SVG, label string, run func()) {
	t := c.Theme()
	b := ui.Row(c).Gap(6).AlignItems(ui.Center).Height(30).Padding(0, 12).Shrink(0).
		Radius(appControlRadius).Background(t.Surface).Border(1, t.Border)
	b.Children(func() {
		ui.Icon(c, icon).FontSize(12).TextColor(t.Text).Shrink(0)
		// The label takes the click too: a press lands on the innermost
		// clickable node, and without this the middle of the chip would do
		// nothing while its padding worked.
		ui.Text(c, label).FontSize(12).TextColor(t.Text).SingleLine().OnClick(run)
	})
	b.OnClick(run)
}

// overviewLink is the inline "查看文件格式" style action: underlined accent text
// with a click, no frame, so it reads as part of the sentence above it and
// still shows up as text rather than only as a button name.
func overviewLink(c *ui.Context, label string, run func()) {
	t := c.Theme()
	ui.Text(c, label).FontSize(11).TextColor(t.Accent).Underline().OnClick(run)
}

func (a *app) overviewFieldMapCard(c *ui.Context, col *collection) {
	t := c.Theme()
	overviewInfoCard(c, T("字段映射"), func() {
		ui.Textf(c, T("项目级字段字典，共 %d 条；在 field_mappings.yml 中维护，随集合同步。"), fieldMappingCount(col.Dir)).
			FontSize(11).TextColor(t.TextMuted)
		overviewLink(c, T("查看文件格式"), func() {
			a.openPlaceholder(T("字段映射文件格式"), T("field_mappings.yml 按「字段路径 → 类型与说明」逐行书写，例如 data.list[].id: string。文件随集合同步，服务端会按它校验返回字段。"))
		})
	}, func() {
		// A row, not the column's own child: a column stretches its children,
		// so a bare button here drew as wide as the card.
		ui.Row(c).Children(func() {
			if controlButton(c, T("打开字段映射"), T("概览打开字段映射")).Clicked() {
				a.openFieldMap()
			}
		})
	})
}

func (a *app) overviewSyncCard(c *ui.Context, col *collection) {
	t := c.Theme()
	bound := col.Binding.IsBound()
	overviewInfoCard(c, T("同步"), func() {
		ui.Text(c, a.overviewSyncLine(col)).FontSize(11).TextColor(t.TextMuted)
	}, func() {
		ui.Row(c).Gap(8).AlignItems(ui.Center).Wrap().Children(func() {
			label := T("绑定同步")
			if bound {
				label = T("立即同步")
			}
			if ui.Button(c, label).Height(appControlHeight).Clicked() {
				if bound {
					a.startSync(col, true, true)
				} else {
					a.syncOpen = true
				}
			}
			if bound {
				overviewTag(c, T("同步正常"), t.Success, 0.22)
			}
		})
	})
}

// overviewSyncLine summarizes the root's sync state for the overview card.
func (a *app) overviewSyncLine(col *collection) string {
	if col == nil || !col.Binding.IsBound() {
		return T("未绑定；绑定后在这里显示最近同步状态")
	}
	return fmt.Sprintf(T("已绑定项目 %d · %s；最近同步 %s"), col.Binding.ProjectID, col.Binding.ModeLabel(), col.Binding.LastSyncLabel())
}

func (a *app) overviewActions(c *ui.Context) {
	ui.Row(c).Gap(8).Wrap().Children(func() {
		if controlPrimaryButton(c, T("新建请求"), T("概览新建请求")).Clicked() {
			a.newScratch()
		}
		if controlButton(c, T("新建 gRPC 请求"), T("概览新建 gRPC 请求")).Clicked() {
			a.newScratchKind("grpc")
		}
		if controlButton(c, T("新建 WebSocket 请求"), T("概览新建 WebSocket 请求")).Clicked() {
			a.newScratchKind("websocket")
		}
		if controlButton(c, T("新建 SSE 请求"), T("概览新建 SSE 请求")).Clicked() {
			a.newScratchKind("sse")
		}
		if controlButton(c, T("新建文档"), T("概览新建文档")).Clicked() {
			a.newDocOpen = true
			a.newDocName = ""
			a.newDocFolder = ""
		}
		if controlButton(c, T("导入 / 导出"), T("概览导入导出")).Clicked() {
			a.openTransfer(transferImport)
		}
		if col := a.currentCollection(); col != nil && col.Dir != "" {
			if controlButton(c, T("刷新"), T("概览刷新集合")).Clicked() {
				a.reloadCollection(col)
			}
		}
		// Switching collections is the top bar chip's job, so this page no
		// longer offers a second, smaller way to open one (P1-9).
		if controlButton(c, T("Mock 设置"), T("概览 Mock 设置")).Clicked() {
			// 概览是「这个集合」的页面，点进去就该是它的 Mock 设置，
			// 而不是全局服务面板（那在底栏）。
			a.openMockSettings(a.currentCollection())
		}
		if controlButton(c, T("同步设置"), T("概览同步设置")).Clicked() {
			a.syncOpen = true
		}
	})
}

// overviewRecent is one row of the recent list: what kind of thing it is, its
// name, where it lives, when it was last touched, and how to reopen it.
type overviewRecent struct {
	kind  string
	name  string
	where string
	at    time.Time
	open  func()
}

// recentItems merges what is open with what was sent, deduped, newest first.
// It adds no state of its own: the tab strip already knows what is open and
// the send history what was sent, so a list built from them survives nothing
// and invents nothing (spec §3.5).
func (a *app) recentItems() []overviewRecent {
	const limit = 5
	out := make([]overviewRecent, 0, limit)
	seen := make(map[string]bool, limit)
	add := func(it overviewRecent) {
		key := it.kind + "\x00" + it.name + "\x00" + it.where
		if seen[key] || it.name == "" {
			return
		}
		seen[key] = true
		out = append(out, it)
	}

	// Sent requests, newest first: the history is appended in order.
	for i := len(a.history) - 1; i >= 0 && len(out) < limit; i-- {
		h := a.history[i]
		if h == nil {
			continue
		}
		name := h.ReqName
		if name == "" {
			name = h.URL
		}
		req := name
		add(overviewRecent{
			kind:  h.Method,
			name:  name,
			where: h.URL,
			at:    h.At,
			open:  func() { a.openRecentRequest(req) },
		})
	}

	// Open tabs come next: they are in use now even when never sent.
	for i := 0; i < len(a.tabs) && len(out) < limit; i++ {
		tb := a.tabs[i]
		if tb == nil {
			continue
		}
		idx := i
		switch {
		case tb.isDoc():
			add(overviewRecent{
				kind:  "MD",
				name:  tb.Doc.DisplayName(),
				where: tb.Doc.Path,
				at:    tb.lastEdit,
				open:  func() { a.active, a.overview = idx, false },
			})
		case tb.Req != nil:
			add(overviewRecent{
				kind:  tb.Req.Method,
				name:  tb.Req.Name,
				where: tb.Req.URL,
				at:    tb.lastEdit,
				open:  func() { a.active, a.overview = idx, false },
			})
		}
	}
	return out
}

// openRecentRequest opens the request a history row came from, by name in the
// current collection: the history keeps the name, not the pointer.
func (a *app) openRecentRequest(name string) {
	col := a.currentCollection()
	if col == nil {
		return
	}
	for _, r := range allRequests(col) {
		if r.Name == name {
			a.openRequest(r)
			return
		}
	}
}

// overviewRecentList draws the rows in one bordered container, a hairline
// between them, and nothing at all when there is nothing to list.
func overviewRecentList(c *ui.Context, items []overviewRecent) {
	t := c.Theme()
	ui.Column(c).FillWidth().Border(1, t.Border).Radius(appCardRadius).Clip().Children(func() {
		for i, it := range items {
			if i > 0 {
				ui.Box(c).FillWidth().Height(1).Background(t.Border)
			}
			overviewRecentRow(c, it)
		}
	})
}

func overviewRecentRow(c *ui.Context, it overviewRecent) {
	t := c.Theme()
	tint := t.Accent
	if it.kind == "MD" {
		tint = t.Success
	}
	b := ui.ButtonBase(c).Label(it.name).FillWidth().Padding(6, 12).Gap(10).
		Justify(ui.Start).AlignItems(ui.Center)
	if b.Hovered() {
		b.Background(t.SurfaceHover)
	}
	b.Children(func() {
		ui.Box(c).Size(28, 18).Radius(4).Background(tint.Alpha(0.12)).Center().Shrink(0).Children(func() {
			ui.Text(c, it.kind).FontSize(9).Bold().TextColor(tint).SingleLine()
		})
		ui.Text(c, it.name).FontSize(12).SingleLine().Shrink(1)
		ui.Text(c, it.where).FontSize(11).TextColor(t.TextMuted).SingleLine().Shrink(1)
		ui.Text(c, overviewAgo(it.at)).FontSize(11).TextColor(t.TextMuted).Grow(1).TextAlign(ui.End).SingleLine()
	})
	if b.Clicked() && it.open != nil {
		it.open()
	}
}

// overviewAgo says when something was last touched, in the shortest form that
// is still exact enough: minutes, hours, days, then the date.
func overviewAgo(at time.Time) string {
	if at.IsZero() {
		return T("已打开")
	}
	d := time.Since(at)
	switch {
	case d < time.Minute:
		return T("刚刚")
	case d < time.Hour:
		return Tf("%d 分钟前", int(d.Minutes()))
	case d < 24*time.Hour:
		return Tf("%d 小时前", int(d.Hours()))
	case d < 7*24*time.Hour:
		return Tf("%d 天前", int(d.Hours()/24))
	}
	return at.Format("01-02")
}

// overviewScopeSettings is the collection's public settings, inline on the
// overview page. It opens as a one-line summary and expands in place into the
// same editor the settings tab uses; saving writes through the shared
// ScopeState, so the summary, the tab (if one is open) and the collection all
// see one state. Nothing here opens a dialog or a second page.
func (a *app) overviewScopeSettings(c *ui.Context, col *collection) {
	t := c.Theme()
	s := a.collectionScopeState(col)
	if s == nil {
		return
	}
	// Expand by default when there is something to look at; a fresh collection
	// keeps the card compact until the user asks for it.
	key := "overview:scope:" + collectionKey(col)
	open := a.scopeExpanded[key]
	if _, seen := a.scopeExpanded[key]; !seen {
		open = scopeConfigured(s.Settings)
	}
	card := ui.Column(c).Gap(0).Padding(0).
		Background(t.Surface).Border(1, t.Border).Radius(appCardRadius)
	card.Children(func() {
		// Summary row: the disclosure, what is configured, and the save state.
		row := ui.ButtonBase(c).Label(T("展开集合设置")).FillWidth().Padding(10, 12).
			Gap(8).AlignItems(ui.Center).Radius(appCardRadius)
		if row.Hovered() && !open {
			row.Background(t.SurfaceHover)
		}
		row.Children(func() {
			arrow := ui.Icon(c, iconChevron).FontSize(10).TextColor(t.TextMuted).Shrink(0)
			if open {
				arrow.Rotate(90)
			}
			ui.Text(c, T("公共设置")).FontSize(12.5).FontWeight(500).Shrink(0)
			ui.Text(c, overviewScopeSummary(s.Settings)).FontSize(11.5).
				TextColor(t.TextMuted).Grow(1).SingleLine()
			if s.Dirty {
				ui.Text(c, T("未保存")).FontSize(10.5).TextColor(t.Accent).Shrink(0)
			}
		})
		if row.Clicked() {
			a.scopeExpanded[key] = !open
			c.Invalidate()
		}
		if !open {
			return
		}
		// The editor, in place. A hairline separates it from the summary so the
		// card still reads as one block with a body.
		ui.Box(c).Height(1).FillWidth().Background(t.Border)
		ui.Column(c).Gap(10).Padding(12, 14).Children(func() {
			a.scopeSettingsBody(c, s)
		})
	})
}

// scopeConfigured reports whether a scope block carries anything worth showing
// expanded by default.
func scopeConfigured(s *ScopeDefaults) bool {
	if s == nil {
		return false
	}
	return len(s.Params) > 0 || len(s.Headers) > 0 ||
		s.ScriptPre != "" || s.ScriptPost != "" || (s.Auth != nil && s.Auth.Type != "" && s.Auth.Type != "none")
}

// overviewScopeSummary is the one-line state of the collection's settings:
// counts, not prose, so it stays scannable next to the overview numbers.
func overviewScopeSummary(s *ScopeDefaults) string {
	if !scopeConfigured(s) {
		return T("未配置 · 参数 / 请求头 / 脚本 / 认证")
	}
	parts := []string{}
	if n := len(s.Params); n > 0 {
		parts = append(parts, Tf("参数 %d", n))
	}
	if n := len(s.Headers); n > 0 {
		parts = append(parts, Tf("请求头 %d", n))
	}
	if s.ScriptPre != "" || s.ScriptPost != "" {
		parts = append(parts, T("脚本"))
	}
	if s.Auth != nil && s.Auth.Type != "" && s.Auth.Type != "none" {
		parts = append(parts, T("认证 ")+s.Auth.Type)
	}
	out := ""
	for i, p := range parts {
		if i > 0 {
			out += " · "
		}
		out += p
	}
	return out
}
