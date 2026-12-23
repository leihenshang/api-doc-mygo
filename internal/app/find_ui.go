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
		matches := findMatches(text, a.findText, a.findCase, a.findRegex)
		ui.Row().Style(style.Gap(8), style.Align(style.Center)).Children(func() {
			ui.Icon(iconSearch).Style(style.FontSize(13), style.TextColor(style.Palette.TextMuted), style.NoShrink(true))
			in := singleLineInput(&a.findText).Placeholder(T("查找内容")).Style(style.Grow(1), style.MinWidth(60)).
				Label(T("查找内容"))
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
			// TODO(mygo 1.0): this handler changes a.findOpen, which the view now reads once: keep it in a signal (ui.NewSignal) and give the elements showing it the signal or a function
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
			scopes := []string{T("正文"), T("响应头"), T("全部")}
			scope := scopes[(a.findScope)%len(scopes)]
			// The scope is written back on change: comparing a copy after the
			// call was a no-op, since the picker only changes it when the user
			// picks.
			selectField(&scope, scopes).Style(style.Height(appControlHeight), style.Width(84), style.NoShrink(true)).Label(T("搜索范围")).
				OnChange(func() {
					for i, s := range scopes {
						if s != scope {
							continue
						}
						a.setFindScope(i)
					}
				})
			// TODO(mygo 1.0): ui.Checkbox takes a signal in 1.0, not a pointer: keep a.findCase in a *ui.Signal and pass it
			checkboxField(&a.findCase, T("区分大小写")).Label(T("查找区分大小写"))
			// TODO(mygo 1.0): ui.Checkbox takes a signal in 1.0, not a pointer: keep a.findRegex in a *ui.Signal and pass it
			checkboxField(&a.findRegex, T("正则")).Label(T("查找使用正则"))
		})
	})
}

// findNavButton is the compact previous/next action in the find strip: a
// full-height control button would push the range and check boxes off the
// narrow response pane.
func findNavButton(label, a11y string) ui.Element {
	b := ui.Button(label).Label(a11y).Style(style.Height(24), style.Padding(0, 6), style.FontSize(11.5), style.NoShrink(true))
	// TODO(mygo 1.0): Pressed() is gone: style the press with s.Pressed(…), or use .OnPointer
	// TODO(mygo 1.0): Hovered() is gone: style the hover with s.Hover(…), or follow it with .OnHover(func(in bool) { … })
	b.Style(style.Pressed(style.Background(style.Palette.SurfacePressed)), style.Hover(style.Background(style.Palette.SurfaceHover)))
	return b
}

// findCounts is the position and total of the current search matches, for the
// counter in the strip: it reads the query and its options through their
// signals so the text follows them.
func (a *app) findCounts() (int, int) {
	a.findTextSignal().Get()
	matches := findMatches(a.responseSearchText(), a.findText, a.findCase, a.findRegex)
	if len(matches) == 0 {
		return 0, 0
	}
	i := a.findIndex
	if i >= len(matches) {
		i = len(matches) - 1
	}
	return i + 1, len(matches)
}

// setFindScope picks where the search looks (body, headers, everything) and
// moves the response to the matching segment: headers are shown when the
// search looks at them alone.
func (a *app) setFindScope(i int) {
	a.findScope = i
	if tab := a.activeTab(); tab != nil && tab.Res != nil {
		if i == 1 {
			tab.setRespSection(1)
		} else if i == 0 && tab.RespSection == 1 {
			tab.setRespSection(0)
		}
	}
}
