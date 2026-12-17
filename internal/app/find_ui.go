package app

import "github.com/egoist/mygo/ui"

// findBar is the response pane's inline find strip: the search field and its
// controls sit directly above the response body instead of in a separate
// modal. The strip takes two compact rows because the response pane can be
// ~390 DIP wide in the side-by-side split.
func (a *app) findBar(c *ui.Context) {
	t := c.Theme()
	ui.Column(c).Gap(6).PaddingY(4).Children(func() {
		if a.findText != a.findLastQuery {
			a.findIndex, a.findLastQuery = 0, a.findText
		}
		text := a.responseSearchText()
		matches := findMatches(text, a.findText, a.findCase, a.findRegex)
		ui.Row(c).Gap(8).AlignItems(ui.Center).Children(func() {
			ui.Icon(c, iconSearch).FontSize(13).TextColor(t.TextMuted).Shrink(0)
			in := singleLineInput(c, &a.findText).Placeholder(T("查找内容")).Grow(1).MinWidth(60).
				Label(T("查找内容"))
			if a.findFocus {
				in.Focus()
				a.findFocus = false
			}
			in.OnTextKey(func(k ui.TextKey) bool {
				if k.Key == ui.KeyEscape && k.Mods == 0 {
					a.findOpen = false
					return true
				}
				return false
			})
			ui.Textf(c, T("%d / %d"), map[bool]int{true: a.findIndex + 1, false: 0}[len(matches) > 0], len(matches)).
				FontSize(11).TextColor(t.TextMuted).Shrink(0)
			if iconbuttonGhost(c, iconClose, T("关闭查找"), T("关闭")).Clicked() {
				a.findOpen = false
			}
		})
		ui.Row(c).Gap(6).AlignItems(ui.Center).Children(func() {
			if findNavButton(c, T("上一处"), T("查找上一处")).Clicked() {
				a.findStep(-1, len(matches))
			}
			if findNavButton(c, T("下一处"), T("查找下一处")).Clicked() {
				a.findStep(1, len(matches))
			}
			scopes := []string{T("正文"), T("响应头"), T("全部")}
			scope := scopes[(a.findScope)%len(scopes)]
			ui.Select(c, &scope, scopes).Height(appControlHeight).Width(84).Shrink(0).Label(T("搜索范围"))
			if scope != scopes[a.findScope] {
				for i, s := range scopes {
					if s != scope {
						continue
					}
					a.findScope = i
					if tab := a.activeTab(); tab != nil && tab.Res != nil {
						if i == 1 {
							tab.RespSection = 1
						} else if i == 0 && tab.RespSection == 1 {
							tab.RespSection = 0
						}
					}
				}
			}
			ui.Checkbox(c, &a.findCase, T("区分大小写")).Label(T("查找区分大小写"))
			ui.Checkbox(c, &a.findRegex, T("正则")).Label(T("查找使用正则"))
		})
	})
}

// findNavButton is the compact previous/next action in the find strip: a
// full-height control button would push the range and check boxes off the
// narrow response pane.
func findNavButton(c *ui.Context, label, a11y string) ui.Element {
	t := c.Theme()
	b := ui.Button(c, label).Label(a11y).Height(24).Padding(0, 6).FontSize(11.5).Shrink(0)
	switch {
	case b.Pressed():
		b.Background(t.SurfacePressed)
	case b.Hovered():
		b.Background(t.SurfaceHover)
	}
	return b
}
