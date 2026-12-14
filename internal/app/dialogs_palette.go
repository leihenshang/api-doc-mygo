package app

// 命令面板弹窗。

import (
	"fmt"

	"github.com/egoist/mygo/ui"
)

// paletteDialog is the top bar's search: commands and resources in one list,
// each with its own share of the rows. Enter runs the first match; clicking a
// row runs it too.
func (a *app) paletteDialog(c *ui.Context) {
	appModalAt(c, &a.paletteOpen, appDialogWide, T("命令"), func() {
		t := c.Theme()
		before := a.paletteQuery
		in := singleLineInput(c, &a.paletteQuery). // The placeholder promised environment search, but environments have never
			// been candidates here. Saying what the panel actually searches is
			// better than sending people after a result that cannot appear.
			Placeholder(T("搜索已打开集合的请求、文档与命令")).FillWidth().AutoFocus().Label(T("命令搜索"))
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
			// The list is capped, so say when there is more: a query that
			// matches 40 rows and silently shows 12 looks like it found 12.
			hint := T("↑↓ 选择 · Enter 执行 · Esc 关闭")
			if a.paletteTotal > len(actions) {
				hint = Tf("共 %d 条，显示前 %d 条 · ", a.paletteTotal, len(actions)) + hint
			}
			ui.Text(c, hint).FontSize(11).TextColor(t.TextMuted).Grow(1)
			if controlButton(c, T("关闭"), T("关闭命令面板")).Clicked() {
				a.paletteOpen = false
			}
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
