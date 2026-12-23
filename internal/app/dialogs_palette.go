package app

// 命令面板弹窗。

import (
	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
)

// paletteDialog is the top bar's search: commands and resources in one list,
// each with its own share of the rows. Enter runs the first match; clicking a
// row runs it too.
func (a *app) paletteDialog() {
	c := ui.Current()
	_ = c
	appModalAt(a.paletteOpen, appDialogWide, T("命令"), func() {
		t := c.Theme()
		before := a.paletteQuery
		in := singleLineInput(&a.paletteQuery). // The placeholder promised environment search, but environments have never
			// been candidates here. Saying what the panel actually searches is
			// better than sending people after a result that cannot appear.
			Placeholder(T("搜索已打开集合的请求、文档与命令")).Style(s.Width(s.Fill)).AutoFocus().Label(T("命令搜索"))
		_ = before
		// The rows follow the query: typing in the field draws the matches as
		// they narrow, and the chosen row goes back to the first.
		in.OnChange(func() {
			a.paletteSelected = 0
			a.paletteQuerySignal().Set(a.paletteQuery)
		})
		actions := a.paletteCommands()
		if a.paletteSelected >= len(actions) {
			a.paletteSelected = max(0, len(actions)-1)
		}
		in.OnTextKey(func(ev ui.TextKey) bool {
			if ev.Mods != 0 {
				return false
			}
			list := a.paletteCommands()
			switch ev.Key {
			case ui.KeyDown:
				if len(list) > 0 {
					a.paletteSelected = (a.paletteSelected + 1) % len(list)
				}
				return true
			case ui.KeyUp:
				if len(list) > 0 {
					a.paletteSelected = (a.paletteSelected - 1 + len(list)) % len(list)
				}
				return true
			case ui.KeyEnter:
				if len(list) > 0 {
					a.runCommand(list[a.paletteSelected])
				}
				return true
			}
			return false
		})
		// 460 rather than 360: the command list is about 440 DIP tall, so the
		// old viewport cut the last row in half (8.8 DIP visible) even at 1440.
		// The budget has to give back the shell's title bar and body padding, or
		// the list pushes the footer past the dialog's 88% cap at 520 tall.
		// TODO(mygo 1.0): c.Size() returns a ui.Reader[ui.Size] (.Get().Width, .Get().Height) in 1.0: read it with Get in a binding to follow it
		sz := c.Size().Get()
		_, winH := sz.Width, sz.Height
		maxList := float32(460)
		if winH > 0 {
			if v := winH*0.88 - 120 - appDialogTitleHeight - 2*appDialogBodyPadV; v < maxList {
				maxList = v
			}
		}
		if maxList < 120 {
			maxList = 120
		}
		ui.DynamicOn(a.paletteQuerySignal().Get, func(string) {
			actions := a.paletteCommands()
			if a.paletteSelected >= len(actions) {
				a.paletteSelected = max(0, len(actions)-1)
			}
			ui.ScrollView().Style(s.MinHeight(120), s.MaxHeight(maxList)).Children(func() {
				// TODO(mygo 1.0): this if runs once, as the view is made: if it depends on state, use ui.Show, ui.For or ui.Dynamic
				if len(actions) == 0 {
					ui.Text(T("没有匹配项")).Style(s.FontSize(12), s.TextColor(s.Palette.TextMuted), s.Padding(8))
					return
				}
				lastGroup := ""
				// TODO(mygo 1.0): this loop runs once, as the view is made: if it depends on state, use ui.Show, ui.For or ui.Dynamic
				for i, cmd := range actions {
					i, cmd := i, cmd
					if group := paletteGroup(cmd); group != lastGroup {
						ui.Text(group).Style(s.FontSize(10.5), s.TextColor(s.Palette.TextMuted), s.Padding(2, 8, 2, 8))
						lastGroup = group
					}
					// TODO(mygo 1.0): c.Key is gone: give an element its key with .Key(k), and keyed rows with ui.For
					row := ui.ButtonBase().Label(cmd.label).Style(s.Padding(6, 8), s.Radius(t.Radius), s.Width(s.Fill))
					if i == a.paletteSelected {
						row.Style(s.Background(s.Palette.SurfaceHover))
					} else {
						row.Style(s.Hover(s.Background(s.Palette.SurfaceHover)))
					}
					row.Children(func() {
						ui.Text(cmd.label).Style(s.FontSize(12.5), s.Grow(1), s.SingleLine(true))
						if cmd.hint != "" {
							ui.Text(cmd.hint).Style(s.FontSize(11), s.TextColor(s.Palette.TextMuted), s.NoShrink(true), s.SingleLine(true))
						}
					})
					row.OnClick(func() {
						a.runCommand(cmd)
					})
				}
				ui.Box().Style(s.Height(6))
			})
		})
		ui.Row().Style(s.Gap(8), s.Align(s.Center)).Children(func() {
			// The list is capped, so say when there is more: a query that
			// matches 40 rows and silently shows 12 looks like it found 12.
			hint := T("↑↓ 选择 · Enter 执行 · Esc 关闭")
			if a.paletteTotal > len(actions) {
				hint = Tf("共 %d 条，显示前 %d 条 · ", a.paletteTotal, len(actions)) + hint
			}
			ui.Text(hint).Style(s.FontSize(11), s.TextColor(s.Palette.TextMuted), s.Grow(1))
			controlButton(T("关闭"), T("关闭命令面板")).OnClick(func() {
				a.paletteOpen.Set(false)
			})
		})
	})
}

func paletteGroup(cmd command) string {
	switch cmd.kind {
	case cmdKindDoc:
		return T("文档")
	case cmdKindRequest:
		return T("请求")
	default:
		return T("命令")
	}
}
