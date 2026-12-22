package app

import (
	"strconv"
	"strings"
	"time"

	"api-doc-mygo/internal/iconbutton"

	"github.com/egoist/mygo"
	"github.com/egoist/mygo/ui"
)

// iconHash is the only tool glyph the shared icon set does not have.
var iconHash = ui.MustParseSVG([]byte(`<svg xmlns="http://www.w3.org/2000/svg" viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="1.8" stroke-linecap="round"><path d="M10 3 8 21M16 3l-2 18M4 9h17M3 15h17"/></svg>`))

func toolIcon(id string) *ui.SVG {
	switch id {
	case toolJSON:
		return iconbutton.Format
	case toolURL:
		return iconbutton.Globe
	case toolBase64:
		return iconbutton.Code
	case toolTimestamp:
		return iconbutton.Clock
	case toolUUID:
		return iconbutton.Plus
	case toolHash:
		return iconHash
	case toolRandom:
		return iconShuffle
	default:
		return iconbutton.Code
	}
}

// activityBar is the fixed rail left of the tree: the view actions stay at the
// top, and the settings gear now lives in the top bar with the other app
// actions. The dialog itself is unchanged.
func (a *app) activityBar(c *ui.Context) ui.Element {
	t := c.Theme()
	return ui.Column(c).Background(t.Background).
		BorderWidth(0, 1, 0, 0).BorderColor(t.Border).
		AlignItems(ui.Center).Padding(6, 0).Gap(4).Children(func() {
		a.activityAction(c, iconbutton.Folder, T("集合"), a.activity == activityCollection, func() {
			a.activity = activityCollection
		})
		a.activityAction(c, iconbutton.Code, T("工具"), a.activity == activityTools, func() {
			a.activity = activityTools
			if a.activeTool == "" {
				a.activeTool = toolJSON
			}
		})
		a.activityActionBadge(c, iconbutton.Layers, T("同步管理"), a.activity == activitySync, a.syncPendingRemoteCount(), func() {
			a.activity = activitySync
		})
	})
}

func (a *app) activityAction(c *ui.Context, icon *ui.SVG, label string, active bool, run func()) {
	a.activityActionBadge(c, icon, label, active, 0, run)
}

func (a *app) activityActionBadge(c *ui.Context, icon *ui.SVG, label string, active bool, badge int, run func()) {
	t := c.Theme()
	color := t.TextMuted
	b := ui.ButtonBase(c).Label(label).Tooltip(label).Width(34).Height(32).Padding(0).Radius(6).Shrink(0)
	switch {
	case active:
		color = t.Accent
		b.Background(t.SurfacePressed).BorderWidth(0, 0, 0, 2).BorderColor(t.Accent)
	case b.Hovered():
		b.Background(t.SurfaceHover)
	}
	b.Children(func() {
		ui.Icon(c, icon).FontSize(18).TextColor(color)
		if badge > 0 {
			text := strconv.Itoa(badge)
			if badge > 99 {
				text = "99+"
			}
			ui.Row(c).Absolute().Right(1).Top(1).Height(14).Padding(0, 4).Radius(7).
				Background(t.Danger).Border(1, t.Background).Label(T("更新 ") + text).
				Tooltip(Tf("服务器有 %d 项更新", badge)).AlignItems(ui.Center).Children(func() {
				ui.Text(c, text).FontSize(9).FontWeight(600).TextColor(t.AccentText).SingleLine()
			})
		}
	})
	if b.Clicked() && run != nil {
		run()
	}
}

// toolsSidebar lists the local utilities. It owns the same resizable column as
// the tree; tools are selected here, rendered in the main pane.
func (a *app) toolsSidebar(c *ui.Context) ui.Element {
	t := c.Theme()
	return ui.Column(c).Background(t.Background).Children(func() {
		ui.Row(c).Height(30).Padding(0, 9).AlignItems(ui.Center).Children(func() {
			ui.Text(c, T("工具")).FontSize(11).FontWeight(500).TextColor(t.Text)
		})
		ui.Scroll(c).Grow(1).Padding(4, 4, 10, 4).Children(func() {
			for _, id := range toolIDs() {
				active := id == a.activeTool
				b := ui.ButtonBase(c).Label(toolLabel(id)).FillWidth().Height(28).Padding(0, 6).Radius(5).Gap(6).Justify(ui.Start)
				if active {
					b.Background(t.SurfacePressed)
				} else if b.Hovered() {
					b.Background(t.SurfaceHover)
				}
				b.Children(func() {
					col := t.TextMuted
					if active {
						col = t.Accent
					}
					ui.Icon(c, toolIcon(id)).FontSize(14).TextColor(col).Shrink(0)
					ui.Text(c, toolLabel(id)).FontSize(11).TextColor(t.Text).SingleLine()
				})
				if b.Clicked() {
					if a.activeTool != id {
						a.activeTool = id
						a.toolInput, a.toolOutput, a.toolMsg, a.toolErr = "", "", "", false
					}
				}
			}
		})
	})
}

// toolWorkspace renders the selected utility: a title, its actions, then input
// and output side by side.
func (a *app) toolWorkspace(c *ui.Context) {
	t := c.Theme()
	id := a.activeTool
	if id == "" {
		id = toolJSON
		a.activeTool = id
	}
	ui.Column(c).Fill().MinHeight(0).Padding(16, 18).Gap(10).Children(func() {
		ui.Row(c).AlignItems(ui.Center).Gap(8).Children(func() {
			ui.Icon(c, toolIcon(id)).FontSize(18).TextColor(t.Accent).Shrink(0)
			ui.Text(c, toolLabel(id)).FontSize(16).FontWeight(500).TextColor(t.Text)
			ui.Box(c).Height(18).Width(1).Background(t.Border)
			ui.Text(c, T("工具")).FontSize(10).TextColor(t.TextMuted)
		})
		ui.Text(c, toolHint(id)).FontSize(11).TextColor(t.TextMuted)
		if id == toolRandom {
			a.randomToolOptions(c)
		}
		ui.Row(c).Gap(6).AlignItems(ui.Center).Children(func() {
			a.toolActions(c, id)
		})
		ui.Row(c).Fill().Grow(1).MinHeight(0).Gap(10).Children(func() {
			ui.Column(c).Fill().MinWidth(0).Gap(5).Children(func() {
				ui.Text(c, T("输入")).FontSize(10.5).TextColor(t.TextMuted)
				ui.TextArea(c, &a.toolInput).Fill().MinHeight(0).Font("monospace").
					Placeholder(a.toolPlaceholder(id)).Label(T("工具输入"))
			})
			ui.Column(c).Fill().MinWidth(0).Gap(5).Children(func() {
				ui.Text(c, T("结果")).FontSize(10.5).TextColor(t.TextMuted)
				ui.TextArea(c, &a.toolOutput).Fill().MinHeight(0).Font("monospace").
					ReadOnly(true).Placeholder(T("结果会显示在这里")).Label(T("工具结果"))
			})
		})
		if a.toolMsg != "" {
			col := t.TextMuted
			if a.toolErr {
				col = t.Danger
			}
			ui.Text(c, a.toolMsg).FontSize(11).TextColor(col).SingleLine().Tooltip(a.toolMsg)
		}
	})
}

func (a *app) toolPlaceholder(id string) string {
	switch id {
	case toolJSON:
		return `{"name":"api-doc","version":"v1"}`
	case toolURL:
		return T("输入需要编码或解码的文本")
	case toolBase64:
		return T("输入文本或 Base64")
	case toolTimestamp:
		return "1735689600 / 2025-01-01T00:00:00+08:00"
	case toolUUID:
		return T("点「生成」创建 UUID v4")
	case toolHash:
		return T("输入要计算摘要的文本")
	case toolRandom:
		return T("点「生成」创建随机字符串或数字")
	default:
		return T("输入内容")
	}
}

func (a *app) toolActions(c *ui.Context, id string) {
	switch id {
	case toolJSON:
		if controlPrimaryButton(c, T("格式化"), T("格式化 JSON")).Clicked() {
			a.formatToolJSON()
		}
		if controlButton(c, T("压缩"), T("压缩 JSON")).Clicked() {
			a.minifyToolJSON()
		}
		if controlButton(c, T("校验"), T("校验 JSON")).Clicked() {
			a.validateToolJSON()
		}
		if controlButton(c, T("粘贴示例"), T("粘贴 JSON 示例")).Clicked() {
			a.toolInput = `{"name":"api-doc","version":"v1","items":[1,2,3]}`
			a.toolOutput, a.toolMsg, a.toolErr = "", "", false
		}
	case toolURL, toolBase64:
		if controlPrimaryButton(c, T("编码"), T("编码")).Clicked() {
			a.encodeTool()
		}
		if controlButton(c, T("解码"), T("解码")).Clicked() {
			a.decodeTool()
		}
	case toolTimestamp:
		if controlPrimaryButton(c, T("转换"), T("转换时间戳")).Clicked() {
			a.convertToolTimestamp()
		}
		if controlButton(c, T("当前时间"), T("填入当前时间")).Clicked() {
			a.toolInput = time.Now().Format(time.RFC3339)
			a.convertToolTimestamp()
		}
	case toolUUID:
		if controlPrimaryButton(c, T("生成"), T("生成 UUID")).Clicked() {
			a.generateToolUUID()
		}
	case toolHash:
		if controlPrimaryButton(c, T("计算"), T("计算 SHA-256")).Clicked() {
			a.hashToolInput()
		}
	case toolRandom:
		if controlPrimaryButton(c, T("生成"), T("生成随机值")).Clicked() {
			a.generateToolRandom()
		}
	}
	if controlButton(c, T("复制结果"), T("复制工具结果")).Clicked() {
		if strings.TrimSpace(a.toolOutput) == "" {
			a.toolMsg, a.toolErr = T("没有可复制的结果"), true
		} else {
			mygo.Clipboard.WriteText(a.toolOutput)
			a.toolMsg, a.toolErr = T("已复制结果"), false
		}
	}
	if controlButton(c, T("清空"), T("清空工具")).Clicked() {
		a.toolInput, a.toolOutput, a.toolMsg, a.toolErr = "", "", "", false
	}
}

func (a *app) formatToolJSON() {
	out, err := formatJSON(a.toolInput)
	if err != nil {
		a.toolOutput, a.toolMsg, a.toolErr = "", T("JSON 无效：")+err.Error(), true
		return
	}
	a.toolOutput, a.toolMsg, a.toolErr = out, T("已格式化 JSON"), false
}

func (a *app) minifyToolJSON() {
	out, err := minifyJSON(a.toolInput)
	if err != nil {
		a.toolOutput, a.toolMsg, a.toolErr = "", err.Error(), true
		return
	}
	a.toolOutput, a.toolMsg, a.toolErr = out, T("已压缩 JSON"), false
}

func (a *app) validateToolJSON() {
	if err := validateJSON(a.toolInput); err != nil {
		a.toolOutput, a.toolMsg, a.toolErr = "", err.Error(), true
		return
	}
	a.toolOutput, a.toolMsg, a.toolErr = T("JSON 有效"), T("JSON 校验通过"), false
}

func (a *app) encodeTool() {
	switch a.activeTool {
	case toolURL:
		a.toolOutput, a.toolMsg, a.toolErr = encodeURL(a.toolInput), T("已编码"), false
	case toolBase64:
		a.toolOutput, a.toolMsg, a.toolErr = encodeBase64(a.toolInput), T("已编码"), false
	}
}

func (a *app) decodeTool() {
	var out string
	var err error
	switch a.activeTool {
	case toolURL:
		out, err = decodeURL(a.toolInput)
	case toolBase64:
		out, err = decodeBase64(a.toolInput)
	}
	if err != nil {
		a.toolOutput, a.toolMsg, a.toolErr = "", err.Error(), true
		return
	}
	a.toolOutput, a.toolMsg, a.toolErr = out, T("已解码"), false
}

func (a *app) convertToolTimestamp() {
	out, err := convertTimestamp(a.toolInput)
	if err != nil {
		a.toolOutput, a.toolMsg, a.toolErr = "", err.Error(), true
		return
	}
	a.toolOutput, a.toolMsg, a.toolErr = out, T("已转换时间"), false
}

func (a *app) generateToolUUID() {
	out, err := newUUID()
	if err != nil {
		a.toolOutput, a.toolMsg, a.toolErr = "", err.Error(), true
		return
	}
	a.toolOutput, a.toolMsg, a.toolErr = out, T("已生成 UUID"), false
}

func (a *app) hashToolInput() {
	if strings.TrimSpace(a.toolInput) == "" {
		a.toolOutput, a.toolMsg, a.toolErr = "", T("输入为空"), true
		return
	}
	a.toolOutput, a.toolMsg, a.toolErr = sha256Hex(a.toolInput), T("已计算 SHA-256"), false
}
