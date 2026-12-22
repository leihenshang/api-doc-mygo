package app

import (
	"fmt"
	"os"
	"strings"
	"time"

	"github.com/egoist/mygo"
	"github.com/egoist/mygo/style"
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
func (a *app) overviewPane() {
	col := a.currentCollection()
	ui.ScrollView().Style(style.Width(style.Fill), style.Height(style.Fill), style.Padding(14, 20)).Children(func() {
		// TODO(mygo 1.0): this if runs once, as the view is made: if it depends on state, use ui.Show, ui.For or ui.Dynamic
		if col == nil {
			ui.Text(T("还没有打开的集合")).Style(style.FontSize(18), style.FontWeight(style.Bold))
			ui.Spacer().Style(style.Height(12))
			a.overviewActions()
			return
		}
		st := overviewStatsOf(a, col)

		// Where am I: 工作区 / <collection>, then the name with its tag and the
		// path it lives at.
		ui.Row().Style(style.Gap(6), style.Align(style.Center)).Children(func() {
			ui.Text(T("工作区")).Style(style.FontSize(11.5), style.TextColor(style.Palette.TextMuted))
			ui.Text("/").Style(style.FontSize(11.5), style.TextColor(style.Palette.Border))
			ui.Text(col.Name).Style(style.FontSize(11.5), style.TextColor(style.Palette.TextMuted), style.SingleLine(true))
		})
		ui.Spacer().Style(style.Height(8))
		ui.Row().Style(style.Gap(12), style.Align(style.Start)).Children(func() {
			ui.Column().Style(style.Gap(3), style.Grow(1), style.MinWidth(0)).Children(func() {
				ui.Row().Style(style.Gap(8), style.Align(style.Center)).Children(func() {
					// The name, not "概览": the tab already says 概览, and a
					// heading that repeats it reads as the top level.
					ui.Text(col.Name).Style(style.FontSize(19), style.FontWeight(style.Bold), style.SingleLine(true))
					overviewTag(T("集合概览"), style.Palette.Accent, 0.12)
				})
				if col.Dir != "" {
					overviewPathLine(a, col)
				}
			})
			overviewHeadButton(overviewIconRefresh, T("刚刚刷新"), func() {
				a.reloadCollection(col)
			})
		})

		// How much is here: four cards, one count each, nothing repeated.
		ui.Spacer().Style(style.Height(13))
		overviewStatCards(st)

		// What can I do.
		overviewSectionTitle(T("常用操作"))
		a.overviewActions()

		// Sync is the collection's moving part; render it full width now that the
		// field dictionary card is gone.
		ui.Spacer().Style(style.Height(14))
		a.overviewSyncCard(col)

		// A format marker belongs to the collection, not to its sync state: it
		// used to sit under the sync card and read as a sync failure (N4).
		// "No markers" is the summary's way of saying there is nothing to show,
		// so it does not get a tag of its own.
		// TODO(mygo 1.0): this if runs once, as the view is made: if it depends on state, use ui.Show, ui.For or ui.Dynamic
		if meta := lifecycleSummary(col); meta != "" && meta != T("无生命周期标记") {
			ui.Spacer().Style(style.Height(10))
			ui.Row().Style(style.Gap(8), style.Align(style.Center)).Children(func() {
				overviewTag(meta, style.Palette.TextMuted, 0.12)
			})
		}
		// TODO(mygo 1.0): this if runs once, as the view is made: if it depends on state, use ui.Show, ui.For or ui.Dynamic
		if col.VersionWarning != "" {
			ui.Spacer().Style(style.Height(10))
			// TODO(mygo 1.0): .Background(style.Palette.Danger.Alpha(0.08)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Background(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
			// TODO(mygo 1.0): .Border(style.Palette.Danger.Alpha(0.35)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.BorderWidth(func() … {…}), s.BorderColor(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
			ui.Row().Style(style.Gap(8), style.Align(style.Center), style.Padding(8, 10), style.Background(style.Palette.
				Danger.Alpha(0.08)), style.BorderWidth(1), style.BorderColor(style.Palette.
				Danger.Alpha(0.35)), style.Radius(appControlRadius)).Children(func() {
				ui.Text(col.VersionWarning).Style(style.FontSize(11), style.TextColor(style.Palette.Danger), style.Grow(1))
			})
		} else if col.Version != "" && col.Version != "1.0.0" {
			ui.Spacer().Style(style.Height(10))
			ui.Text(T("集合格式版本 ")+col.Version).Style(style.FontSize(10.5), style.TextColor(style.Palette.TextMuted))
		}

		// 集合级公共设置（参数 / 请求头 / 脚本 / 认证）：直接内嵌在本页，
		// 展开即改，保存后就地更新摘要，不再另开页签。
		overviewSectionTitle(T("集合设置"))
		a.overviewScopeSettings(col)

		// What did I touch last: the open tabs and the sent requests, which are
		// the only two records of use the client already keeps.
		overviewSectionTitle(T("最近使用"))
		// TODO(mygo 1.0): this if runs once, as the view is made: if it depends on state, use ui.Show, ui.For or ui.Dynamic
		if items := a.recentItems(); len(items) > 0 {
			overviewRecentList(items)
		} else {
			ui.Text(T("还没有打开或发送过的请求与文档。")).Style(style.FontSize(11), style.TextColor(style.Palette.TextMuted))
		}
	})
}

// overviewTag draws the small rounded label the page uses for a level (集合概览)
// and for state (同步正常): a tint of the color behind text in that color.
func overviewTag(label string, col style.Color, alpha float32) {
	// TODO(mygo 1.0): .Background(col.Alpha(alpha)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Background(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
	ui.Row().Style(style.Padding(1, 6), style.Radius(10), style.Background(col.Alpha(alpha)), style.NoShrink(true)).Children(func() {
		ui.Text(label).Style(style.FontSize(10), style.TextColor(col))
	})
}

// overviewPathLine is the short path with a copy button. The tilde form keeps
// the line readable; the full path is in the tooltip and on the clipboard.
func overviewPathLine(a *app, col *collection) {
	ui.Row().Style(style.Gap(6), style.Align(style.Center)).Children(func() {
		ui.Text(pathShort(col.Dir)).Style(style.FontSize(11), style.TextColor(style.Palette.TextMuted), style.SingleLine(true)).Tooltip(col.Dir)
		b := ui.ButtonBase().Label(T("复制集合路径")).Style(style.Width(20), style.Height(20), style.Radius(appControlRadius), style.Justify(style.Center), style.NoShrink(true))
		// TODO(mygo 1.0): Hovered() is gone: style the hover with s.Hover(…), or follow it with .OnHover(func(in bool) { … })
		if false {
			// TODO(mygo 1.0): .Background is an attribute now: put s.Background(…) in the element's Style, given a signal or a function of the state
			b.Style(style.Background(style.Palette.SurfaceHover))
		}
		b.Children(func() {
			ui.Icon(overviewIconCopy).Style(style.FontSize(12), style.TextColor(style.Palette.TextMuted))
		})
		b.OnClick(func() {
			mygo.Clipboard.WriteText(col.Dir)
			a.setStatus(T("已复制集合路径"), false)
		})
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
func overviewSectionTitle(title string) {
	ui.Spacer().Style(style.Height(14))
	ui.Row().Style(style.Gap(7), style.Align(style.Center)).Children(func() {
		ui.Box().Style(style.Width(3), style.Height(13), style.Radius(2), style.Background(style.Palette.Accent))
		ui.Text(title).Style(style.FontSize(13), style.FontWeight(style.Bold))
	})
	ui.Spacer().Style(style.Height(7))
}

// overviewStatCards draws the four counters. Two per row in a narrow window:
// four of them need about 4*(120+10) DIPs, and below that the last one was
// drawn past the right edge.
func overviewStatCards(st overviewStats) {
	c := ui.Current()
	_ = c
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
	// TODO(mygo 1.0): c.Size() returns a ui.Reader[ui.Size] (.Get().Width, .Get().Height) in 1.0: read it with Get in a binding to follow it
	sz := c.Size().Get()
	winW, _ := sz.Width, sz.Height
	step := len(cards)
	if winW > 0 && winW < appNarrowWidth {
		step = 2
	}
	// TODO(mygo 1.0): this loop runs once, as the view is made: if it depends on state, use ui.Show, ui.For or ui.Dynamic
	for i := 0; i < len(cards); i += step {
		from, to := i, i+step
		if to > len(cards) {
			to = len(cards)
		}
		ui.Row().Style(style.Gap(10)).Children(func() {
			for _, card := range cards[from:to] {
				overviewCard(card.label, card.value, card.hint, card.tip)
			}
		})
	}
}

func overviewCard(label string, value int, hint, tip string) {
	ui.Column().Style(style.Grow(1), style.MinWidth(120), style.MinHeight(76), style.Padding(10, 12), style.Gap(2), style.Background(style.Palette.
		Surface), style.BorderWidth(1), style.BorderColor(style.Palette.
		Border), style.Radius(appCardRadius)).Tooltip(tip).Children(func() {
		ui.Text(label).Style(style.FontSize(11), style.TextColor(style.Palette.TextMuted))
		ui.Textf("%d", value).Style(style.FontSize(24), style.FontWeight(style.Bold))
		ui.Text(hint).Style(style.FontSize(10.5), style.TextColor(style.Palette.TextMuted), style.SingleLine(true))
	})
}

// overviewInfoCard is the shape both information cards share: a title, a
// paragraph, and a footer row that sits on the bottom edge whatever the
// paragraph's length, so the two cards read as one band.
func overviewInfoCard(title string, body, foot func()) {
	ui.Column().Style(style.Grow(1), style.MinWidth(0), style.MinHeight(88), style.Padding(10, 12), style.Gap(6), style.Background(style.Palette.
		Surface), style.BorderWidth(1), style.BorderColor(style.Palette.
		Border), style.Radius(appCardRadius)).Children(func() {
		ui.Text(title).Style(style.FontSize(12), style.FontWeight(style.Bold))
		body()
		ui.Spacer().Style(style.Grow(1))
		foot()
	})
}

// overviewHeadButton is the head's refresh action: a bordered chip whose label
// stays a text node. A Button's label is folded into the button's accessible
// name and its children are dropped from the tree, so the copy would not be
// readable as text; a clickable row keeps both.
func overviewHeadButton(icon *ui.SVG, label string, run func()) {
	b := ui.Row().Style(style.Gap(6), style.Align(style.Center), style.Height(30), style.Padding(0, 12), style.NoShrink(true), style.Radius(appControlRadius), style.Background(style.Palette.
		Surface), style.BorderWidth(1), style.BorderColor(style.Palette.
		Border))
	b.Children(func() {
		ui.Icon(icon).Style(style.FontSize(12), style.TextColor(style.Palette.Text), style.NoShrink(true))
		// The label takes the click too: a press lands on the innermost
		// clickable node, and without this the middle of the chip would do
		// nothing while its padding worked.
		ui.Text(label).Style(style.FontSize(12), style.TextColor(style.Palette.Text), style.SingleLine(true)).OnClick(run)
	})
	b.OnClick(run)
}

// overviewLink is the inline "查看文件格式" style action: underlined accent text
// with a click, no frame, so it reads as part of the sentence above it and
// still shows up as text rather than only as a button name.
func overviewLink(label string, run func()) {
	ui.Text(label).Style(style.FontSize(11), style.TextColor(style.Palette.Accent), style.Underline(true)).OnClick(run)
}

func (a *app) overviewSyncCard(col *collection) {
	bound := col.Binding.IsBound()
	overviewInfoCard(T("同步"), func() {
		ui.Text(a.overviewSyncLine(col)).Style(style.FontSize(11), style.TextColor(style.Palette.TextMuted))
	}, func() {
		ui.Row().Style(style.Gap(8), style.Align(style.Center), style.Wrap(true)).Children(func() {
			label := T("绑定同步")
			if bound {
				label = T("立即同步")
			}
			ui.Button(label).Style(style.Height(appControlHeight)).OnClick(func() {
				if bound {
					a.startSync(col, true, true)
				} else {
					a.openSyncDialog(col.Dir)
				}
			})
			if bound {
				overviewTag(T("同步正常"), style.Palette.Success, 0.22)
			}
		})
	})
}

// overviewSyncLine summarizes the root's sync state for the overview card.
func (a *app) overviewSyncLine(col *collection) string {
	if col == nil || !col.Binding.IsBound() {
		return T("未绑定；绑定后在这里显示最近同步状态")
	}
	line := fmt.Sprintf(T("已绑定项目 %d；最近同步 %s"), col.Binding.ProjectID, col.Binding.LastSyncLabel())
	if a.syncHasRemoteUpdate(col) {
		line += T("；服务器有更新")
	}
	return line
}

func (a *app) overviewActions() {
	ui.Row().Style(style.Gap(8), style.Wrap(true)).Children(func() {
		controlPrimaryButton(T("新建请求"), T("概览新建请求")).OnClick(func() {
			a.newScratch()
		})
		controlButton(T("新建 gRPC 请求"), T("概览新建 gRPC 请求")).OnClick(func() {
			a.newScratchKind("grpc")
		})
		controlButton(T("新建 WebSocket 请求"), T("概览新建 WebSocket 请求")).OnClick(func() {
			a.newScratchKind("websocket")
		})
		controlButton(T("新建 SSE 请求"), T("概览新建 SSE 请求")).OnClick(func() {
			a.newScratchKind("sse")
		})
		controlButton(T("新建文档"), T("概览新建文档")).OnClick(func() {
			a.openNewDoc("")
		})
		controlButton(T("导入 / 导出"), T("概览导入导出")).OnClick(func() {
			a.openTransfer(transferImport)
		})
		if col := a.currentCollection(); col != nil && col.Dir != "" {
			controlButton(T("刷新"), T("概览刷新集合")).OnClick(func() {
				a.reloadCollection(col)
			})
		}
		// Switching collections is the top bar chip's job, so this page no
		// longer offers a second, smaller way to open one (P1-9).
		controlButton(T("Mock 设置"), T("概览 Mock 设置")).OnClick(func() {
			// 概览是「这个集合」的页面，点进去就该是它的 Mock 设置，
			// 而不是全局服务面板（那在底栏）。
			a.openMockSettings(a.currentCollection())
		})
		controlButton(T("同步设置"), T("概览同步设置")).OnClick(func() {
			a.openSyncDialog("")
		})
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
func overviewRecentList(items []overviewRecent) {
	ui.Column().Style(style.Width(style.Fill), style.BorderWidth(1), style.BorderColor(style.Palette.Border), style.Radius(appCardRadius), style.Overflow(style.Clip)).Children(func() {
		for i, it := range items {
			if i > 0 {
				ui.Box().Style(style.Width(style.Fill), style.Height(1), style.Background(style.Palette.Border))
			}
			overviewRecentRow(it)
		}
	})
}

func overviewRecentRow(it overviewRecent) {
	tint := style.Palette.Accent
	if it.kind == "MD" {
		tint = style.Palette.Success
	}
	b := ui.ButtonBase().Label(it.name).Style(style.Width(style.Fill), style.Padding(6, 12), style.Gap(10), style.Justify(style.Start), style.Align(style.Center))
	// TODO(mygo 1.0): Hovered() is gone: style the hover with s.Hover(…), or follow it with .OnHover(func(in bool) { … })
	if false {
		// TODO(mygo 1.0): .Background is an attribute now: put s.Background(…) in the element's Style, given a signal or a function of the state
		b.Style(style.Background(style.Palette.SurfaceHover))
	}
	b.Children(func() {
		// TODO(mygo 1.0): .Background(tint.Alpha(0.12)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Background(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
		ui.Box().Style(style.Width(28), style.Height(18), style.Radius(4), style.Background(tint.Alpha(0.12)), style.Align(style.Center), style.Justify(style.Center), style.NoShrink(true)).Children(func() {
			ui.Text(it.kind).Style(style.FontSize(9), style.FontWeight(style.Bold), style.TextColor(tint), style.SingleLine(true))
		})
		ui.Text(it.name).Style(style.FontSize(12), style.SingleLine(true), style.Shrink(1))
		ui.Text(it.where).Style(style.FontSize(11), style.TextColor(style.Palette.TextMuted), style.SingleLine(true), style.Shrink(1))
		ui.Text(overviewAgo(it.at)).Style(style.FontSize(11), style.TextColor(style.Palette.TextMuted), style.Grow(1), style.TextAlign(style.End), style.SingleLine(true))
	})
	// TODO(mygo 1.0): Clicked() is gone: run the code in .OnClick(func() { … })
	b.OnClick(func() {
		if it.open != nil {
			it.open()
		}
	})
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
func (a *app) overviewScopeSettings(col *collection) {
	c := ui.Current()
	_ = c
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
	card := ui.Column().Style(style.Gap(0), style.Padding(0), style.Background(style.Palette.
		Surface), style.BorderWidth(1), style.BorderColor(style.Palette.
		Border), style.Radius(appCardRadius))
	card.Children(func() {
		// Summary row: the disclosure, what is configured, and the save state.
		row := ui.ButtonBase().Label(T("展开集合设置")).Style(style.Width(style.Fill), style.Padding(10, 12), style.Gap(8), style.Align(style.Center), style.Radius(appCardRadius))
		// TODO(mygo 1.0): Hovered() is gone: style the hover with s.Hover(…), or follow it with .OnHover(func(in bool) { … })
		if false && !open {
			// TODO(mygo 1.0): .Background is an attribute now: put s.Background(…) in the element's Style, given a signal or a function of the state
			row.Style(style.Background(style.Palette.SurfaceHover))
		}
		row.Children(func() {
			arrow := ui.Icon(iconChevron).Style(style.FontSize(10), style.TextColor(style.Palette.TextMuted), style.NoShrink(true))
			if open {
				// TODO(mygo 1.0): transforms are attributes in 1.0 (s.X, s.Y, s.Scale, s.Rotate…, or s.Pose(s.Transform{…})), animated with ui.Animate(…); ui.Transforms([]s.Transform{…}) composes them in the order given, as the calls did
				arrow.Style(style.Rotate(90))
			}
			ui.Text(T("公共设置")).Style(style.FontSize(12.5), style.FontWeight(500), style.NoShrink(true))
			ui.Text(overviewScopeSummary(s.Settings)).Style(style.FontSize(11.5), style.TextColor(style.Palette.
				TextMuted), style.Grow(1), style.SingleLine(true))
			// TODO(mygo 1.0): this if runs once, as the view is made: if it depends on state, use ui.Show, ui.For or ui.Dynamic
			if s.Dirty {
				ui.Text(T("未保存")).Style(style.FontSize(10.5), style.TextColor(style.Palette.Accent), style.NoShrink(true))
			}
		})
		// TODO(mygo 1.0): this handler changes a.scopeExpanded[key], which the view now reads once: keep it in a signal (ui.NewSignal) and give the elements showing it the signal or a function
		row.OnClick(func() {
			a.scopeExpanded[key] = !open
			// TODO(mygo 1.0): c.Invalidate is gone: change a signal, and what reads it updates (from a goroutine, in c.Post)
		})
		if !open {
			return
		}
		// The editor, in place. A hairline separates it from the summary so the
		// card still reads as one block with a body.
		ui.Box().Style(style.Height(1), style.Width(style.Fill), style.Background(style.Palette.Border))
		ui.Column().Style(style.Gap(10), style.Padding(12, 14)).Children(func() {
			a.scopeSettingsBody(s)
		})
	})
}

// scopeConfigured reports whether a scope block carries anything worth showing
// expanded by default.
func scopeConfigured(s *ScopeDefaults) bool {
	if s == nil {
		return false
	}
	return len(s.Params) > 0 || len(s.Headers) > 0 || len(s.Vars) > 0 ||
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
	if n := len(s.Vars); n > 0 {
		parts = append(parts, Tf("变量 %d", n))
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
