package app

// 命令面板弹窗。

import (
	"fmt"

	"github.com/egoist/mygo/ui"
)

// appModal is the one shell every dialog uses. It bounds height so a footer
// stays reachable in an 800x520 window; ui.Modal keeps Escape and focus trap.
//
// The bound is in DIPs from the window size, not a percentage: the modal is
// laid out from its content, so a percentage resolves against an unknown
// parent and a tall dialog simply grows past the window, drawing its footer
// over the status bar. A concrete max height also makes the body's scroll area
// shrinkable, which is what keeps the buttons on screen.
// paletteDialog is the top bar's search: requests, documents and commands in
// one list. Enter runs the first match; clicking a row runs it too.
func (a *app) paletteDialog(c *ui.Context) {
	appModalAt(c, &a.paletteOpen, appDialogWide, T("命令"), func() {
		t := c.Theme()
		before := a.paletteQuery
		in := singleLineInput(c, &a.paletteQuery).Placeholder(T("搜索请求、环境、命令")).FillWidth().AutoFocus().Label(T("命令搜索"))
		if a.paletteQuery != before {
			a.paletteSelected = 0
		}
		actions := a.paletteCommands()
		if a.paletteSelected >= len(actions) {
			a.paletteSelected = max(0, len(actions)-1)
		}
		in.HandleInput(func(ev ui.InputEvent) bool {
			if ev.Kind != ui.InputKeyDown || ev.Mods != 0 {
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
		_, winH := c.Size()
		maxList := float32(460)
		if winH > 0 {
			if v := winH*0.88 - 120 - appDialogTitleHeight - 2*appDialogBodyPadV; v < maxList {
				maxList = v
			}
		}
		if maxList < 120 {
			maxList = 120
		}
		ui.Scroll(c).MinHeight(120).MaxHeight(maxList).Children(func() {
			if len(actions) == 0 {
				ui.Text(c, T("没有匹配项")).FontSize(12).TextColor(t.TextMuted).Padding(8)
				return
			}
			lastGroup := ""
			for i, cmd := range actions {
				i, cmd := i, cmd
				if group := paletteGroup(cmd); group != lastGroup {
					ui.Text(c, group).FontSize(10.5).TextColor(t.TextMuted).PaddingX(8).PaddingY(2)
					lastGroup = group
				}
				c.Key(fmt.Sprintf("cmd-%d", i))
				row := ui.ButtonBase(c).Label(cmd.label).Padding(6, 8).Radius(t.Radius).FillWidth()
				if i == a.paletteSelected || row.Hovered() {
					row.Background(t.SurfaceHover)
				}
				row.Children(func() {
					ui.Text(c, cmd.label).FontSize(12.5).Grow(1).SingleLine()
					if cmd.hint != "" {
						ui.Text(c, cmd.hint).FontSize(11).TextColor(t.TextMuted).Shrink(0).SingleLine()
					}
				})
				if row.Clicked() {
					a.runCommand(cmd)
				}
			}
			ui.Box(c).Height(6)
		})
		ui.Row(c).Gap(8).AlignItems(ui.Center).Children(func() {
			ui.Text(c, T("↑↓ 选择 · Enter 执行 · Esc 关闭")).FontSize(11).TextColor(t.TextMuted).Grow(1)
			if controlButton(c, T("关闭"), T("关闭命令面板")).Clicked() {
				a.paletteOpen = false
			}
		})
	})
}

func paletteGroup(cmd command) string {
	switch cmd.kind {
	case "doc":
		return T("文档")
	case "request":
		return T("请求")
	default:
		return T("命令")
	}
}
