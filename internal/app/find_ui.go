package app

import (
	"github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
	// findBar is the response pane's inline find strip: the search field and its
	// controls sit directly above the response body instead of in a separate
	// modal. The strip takes two compact rows because the response pane can be
	// ~390 DIP wide in the side-by-side split.
)

func (a *app) findBar() {
	ui.Column().Style(style.Gap(6), style.Padding(4, 0, 4, 0)).Children(func() {
		if a.findText != a.findLastQuery {
			a.findIndex, a.findLastQuery = 0, a.findText
		}
		text := a.responseSearchText()
		matches := findMatches(text, a.findText, a.findCase.Peek(), a.findRegex.Peek())
		ui.Row().Style(style.Gap(8), style.Align(style.Center)).Children(func() {
			ui.Icon(iconSearch).Style(style.FontSize(13), style.TextColor(style.Palette.TextMuted), style.NoShrink(true))
			// The same single-line frame as every form field, so the find
			// input keeps the app control height instead of the raw
			// TextInput's slightly taller frame.
			in := singleLineInputSignal(a.findTextSignal())
			in.Placeholder(T("查找内容")).Label(T("查找内容"))
			in.Style(style.Grow(1), style.MinWidth(60))
			// Ctrl+F asks for the caret in the field: in a view that is
			// AutoFocus, since Focus only gives it once and returns nothing.
			// The flag is cleared after the strip is up, so a later open asks
			// again.
			if a.findFocus {
				in.AutoFocus()
				ui.AfterFrame(func() { a.findFocus = false })
			}
			in.OnTextKey(func(k ui.TextKey) bool {
				if k.Key == ui.KeyEscape && k.Mods == 0 {
					a.setFindOpen(false)
					return true
				}
				return false
			})
			// The count follows the search: the text is a binding, so typing in
			// the field or stepping through matches updates it without the strip
			// being made again (and the field keeps the caret).
			ui.Text(func() string {
				idx, total := a.findCounts()
				return Tf("%d / %d", idx, total)
			}).Style(style.FontSize(11), style.TextColor(style.Palette.TextMuted), style.NoShrink(true))
			iconbuttonGhost(iconClose, T("关闭查找"), T("关闭")).OnClick(func() {
				a.setFindOpen(false)
			})
		})
		ui.Row().Style(style.Gap(6), style.Align(style.Center)).Children(func() {
			findNavButton(T("上一处"), T("查找上一处")).OnClick(func() {
				a.findStep(-1, len(matches))
			})
			findNavButton(T("下一处"), T("查找下一处")).OnClick(func() {
				a.findStep(1, len(matches))
			})
			// The scope picker holds the scope's key rather than its localized
			// name, so the value stays put as the language changes; choosing
			// another shows the headers segment when the search looks at them
			// alone.
			ui.SelectNamed(&a.findScope, []string{findScopeBody, findScopeHeaders, findScopeAll}, func(k string) string {
				switch k {
				case findScopeHeaders:
					return T("响应头")
				case findScopeAll:
					return T("全部")
				}
				return T("正文")
			}).Style(style.Height(appControlHeight), style.Width(84), style.NoShrink(true)).Label(T("搜索范围"))
			// The check boxes bind the options' signals directly: a tick marks
			// and counts the hits again (the pane and the count follow them).
			ui.Checkbox(&a.findCase, T("区分大小写")).Label(T("查找区分大小写"))
			ui.Checkbox(&a.findRegex, T("正则")).Label(T("查找使用正则"))
		})
	})
}

// findNavButton is the compact previous/next action in the find strip: a
// full-height control button would push the range and check boxes off the
// narrow response pane.
func findNavButton(label, a11y string) ui.Element {
	b := ui.Button(label).Label(a11y).Style(style.Height(24), style.Padding(0, 6), style.FontSize(11.5), style.NoShrink(true))
	b.Style(style.Pressed(style.Background(style.Palette.SurfacePressed)), style.Hover(style.Background(style.Palette.SurfaceHover)))
	return b
}

// findCounts is the position and total of the current search matches, for the
// counter in the strip: it reads the query and its options through their
// signals so the text follows them.
func (a *app) findCounts() (int, int) {
	a.findTextSignal().Get()
	a.findIndexSignal().Get()
	a.findCase.Get()
	a.findRegex.Get()
	matches := findMatches(a.responseSearchText(), a.findText, a.findCase.Peek(), a.findRegex.Peek())
	if len(matches) == 0 {
		return 0, 0
	}
	i := a.findIndex
	if i >= len(matches) {
		i = len(matches) - 1
	}
	return i + 1, len(matches)
}

// setFindScope picks where the search looks (0 body, 1 headers, 2 everything)
// and moves the response to the matching segment.
func (a *app) setFindScope(i int) {
	key := findScopeBody
	switch i {
	case 1:
		key = findScopeHeaders
	case 2:
		key = findScopeAll
	}
	if a.findScope.Peek() != key {
		// The watch on the scope (responsePane) moves the response to the
		// headers segment when the search looks at them alone; this setter only
		// writes the choice, so an external call moves it once.
		a.findScope.Set(key)
	}
}

// findScopeChanged shows the response headers when the search looks at them
// alone, and goes back to the body when it stops: the headers segment is what
// the scope's matches are on.
func (a *app) findScopeChanged(key string) {
	tab := a.activeTab()
	if tab == nil || tab.Res == nil {
		return
	}
	if key == findScopeHeaders {
		tab.setRespSection(1)
	} else if key == findScopeBody && tab.RespSection == 1 {
		tab.setRespSection(0)
	}
}
