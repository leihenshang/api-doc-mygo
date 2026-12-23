package app

import (
	"strconv"
	"strings"
	"time"

	"api-doc-mygo/internal/iconbutton"

	"github.com/egoist/mygo"
	s "github.com/egoist/mygo/style"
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
func (a *app) activityBar() ui.Element {
	// The chosen item's accent and the sync badge follow signals: the rail is
	// built once, like the rest of the view, so an ordinary bool read here
	// would never change again.
	active := func(which int) func() bool {
		return func() bool { return a.activitySignal().Get() == which }
	}
	return ui.Column().Style(s.Background(s.Palette.Background), s.BorderColor(s.Palette.
		Border), s.Align(s.Center), s.Padding(6, 0), s.Gap(4), s.BorderWidth(0, 1, 0, 0)).Children(func() {
		// Switching activities swaps the whole sidebar and work area, which
		// rebuild from the app's revision: the handlers bump it.
		a.activityAction(iconbutton.Folder, T("集合"), active(activityCollection), func() {
			a.setActivity(activityCollection)
		})
		a.activityAction(iconbutton.Code, T("工具"), active(activityTools), func() {
			a.setActivity(activityTools)
			if a.activeTool == "" {
				a.activeTool = toolJSON
			}
			a.uiBump()
		})
		a.activityActionBadge(iconbutton.Layers, T("同步管理"), active(activitySync), func() int {
			return a.syncBadgeSignal().Get()
		}, func() {
			a.setActivity(activitySync)
		})
	})
}

// activitySignal mirrors a.activity for the rail's chosen item. Each button
// draws its own accent from this signal, so the highlight moves on a click
// without rebuilding the rail.
func (a *app) activitySignal() *ui.Signal[int] {
	if a.activitySig == nil {
		a.activitySig = ui.NewSignal(a.activity)
	}
	return a.activitySig
}

// setActivity switches the activity and tells the rail, which repaints the
// chosen item and the sidebar and work area that follow.
func (a *app) setActivity(v int) {
	a.activity = v
	a.activitySignal().Set(v)
	a.uiBump()
}

// syncBadgeSignal is the number on the sync icon: the newer-server items of
// every bound, enabled collection. syncUIBump refreshes it.
func (a *app) syncBadgeSignal() *ui.Signal[int] {
	if a.syncBadge == nil {
		a.syncBadge = ui.NewSignal(0)
	}
	return a.syncBadge
}

func (a *app) activityAction(icon *ui.SVG, label string, active func() bool, run func()) {
	a.activityActionBadge(icon, label, active, nil, run)
}

func (a *app) activityActionBadge(icon *ui.SVG, label string, active func() bool, badge func() int, run func()) {
	isActive := func() bool { return active != nil && active() }
	b := ui.ButtonBase().Label(label).Tooltip(label).Style(s.Width(34), s.Height(32), s.Padding(0), s.Radius(6), s.NoShrink(true),
		s.When(isActive, s.Background(s.Palette.SurfacePressed), s.BorderWidth(0, 0, 0, 2), s.BorderColor(s.Palette.Accent)),
		s.When(func() bool { return !isActive() }, s.Background(s.Palette.SurfaceHover)))
	b.Children(func() {
		ui.Icon(icon).Style(s.FontSize(18), s.TextColor(func() s.Color {
			if isActive() {
				return s.Palette.Accent
			}
			return s.Palette.TextMuted
		}))
		// The count is drawn while it is above zero and goes with it, so the
		// badge appears and disappears as the server has news.
		ui.Show(func() bool { return badge != nil && badge() > 0 }, func() {
			ui.Row().Style(s.Position(s.Absolute), s.Right(1), s.Top(1), s.Height(14), s.Padding(0, 4), s.Radius(7), s.Background(s.Palette.
				Danger), s.BorderWidth(1), s.BorderColor(s.Palette.
				Background), s.Align(s.Center)).
				Label(func() string { return T("更新 ") + badgeText(badge()) }).
				Tooltip(Tf("服务器有 %d 项更新", badge())).Children(func() {
				ui.Text(func() string { return badgeText(badge()) }).Style(s.FontSize(9), s.FontWeight(600), s.TextColor(s.Palette.AccentText), s.SingleLine(true))
			})
		})
	})
	b.OnClick(func() {
		if run != nil {
			run()
		}
	})
}

// badgeText is the number on a badge, capped so a huge count never widens the
// pill past the icon.
func badgeText(n int) string {
	if n > 99 {
		return "99+"
	}
	return strconv.Itoa(n)
}

// toolsSidebar lists the local utilities. It owns the same resizable column as
// the tree; tools are selected here, rendered in the main pane.
func (a *app) toolsSidebar() ui.Element {
	return ui.Column().Style(s.Background(s.Palette.Background)).Children(func() {
		ui.Row().Style(s.Height(30), s.Padding(0, 9), s.Align(s.Center)).Children(func() {
			ui.Text(T("工具")).Style(s.FontSize(11), s.FontWeight(500), s.TextColor(s.Palette.Text))
		})
		ui.ScrollView().Style(s.Grow(1), s.Padding(4, 4, 10, 4)).Children(func() {
			for _, id := range toolIDs() {
				active := id == a.activeTool
				b := ui.ButtonBase().Label(toolLabel(id)).Style(s.Width(s.Fill), s.Height(28), s.Padding(0, 6), s.Radius(5), s.Gap(6), s.Justify(s.Start))
				if active {
					b.Style(s.Background(s.Palette.SurfacePressed))
				} else {
					b.Style(s.Hover(s.Background(s.Palette.SurfaceHover)))
				}
				b.Children(func() {
					col := s.Palette.TextMuted
					if active {
						col = s.Palette.Accent
					}
					ui.Icon(toolIcon(id)).Style(s.FontSize(14), s.TextColor(col), s.NoShrink(true))
					ui.Text(toolLabel(id)).Style(s.FontSize(11), s.TextColor(s.Palette.Text), s.SingleLine(true))
				})
				b.OnClick(func() {
					a.setActiveTool(id)
				})
			}
		})
	})
}

// toolStore is the tools page's own state: input, output and the status line
// as persistent signals kept with the form cells. They are the source the two
// text areas and the status line bind, so an action writes them and the page
// follows without being built again.
func (a *app) toolStore() *toolsState { return a.ensureForms().tool() }

// setActiveTool switches the utility shown in the work area. The sidebar row
// highlight and the work area are separate rebuild regions, and the panes'
// values are signals: the switch clears them and redraws the two regions.
func (a *app) setActiveTool(id string) {
	if a.activeTool == id {
		return
	}
	a.activeTool = id
	a.clearTool()
	a.bumpSidebar()
	a.bumpWorkspace()
}

// clearTool empties the input, output and status line of the tools page.
func (a *app) clearTool() {
	st := a.toolStore()
	st.input.Set("")
	st.output.Set("")
	st.msg.Set("")
	st.err.Set(false)
}

// setToolResult stores a result and shows it: the output pane follows the
// signal and the status line its message and whether it is an error.
func (a *app) setToolResult(out, msg string, isErr bool) {
	st := a.toolStore()
	st.output.Set(out)
	st.msg.Set(msg)
	st.err.Set(isErr)
}

// setToolInput replaces the input text (the sample button, the current-time
// button) and the pane bound to it follows.
func (a *app) setToolInput(v string) {
	a.toolStore().input.Set(v)
}

// toolInputText and toolOutputText read the tools page's values as they
// stand (untracked: for handlers and tests).
func (a *app) toolInputText() string  { return a.toolStore().input.Peek() }
func (a *app) toolOutputText() string { return a.toolStore().output.Peek() }

// toolStatus reads the status line's message and whether it is an error.
func (a *app) toolStatus() (string, bool) {
	st := a.toolStore()
	return st.msg.Peek(), st.err.Peek()
}

// toolWorkspace renders the selected utility: a title, its actions, then input
// and output side by side. Both text areas bind the page's signals directly, and
// the status line is a binding too, so no action has to rebuild the work area.
func (a *app) toolWorkspace() {
	id := a.activeTool
	if id == "" {
		id = toolJSON
		a.activeTool = id
	}
	st := a.toolStore()
	ui.Column().Style(s.Width(s.Fill), s.Height(s.Fill), s.MinHeight(0), s.Padding(16, 18), s.Gap(10)).Children(func() {
		ui.Row().Style(s.Align(s.Center), s.Gap(8)).Children(func() {
			ui.Icon(toolIcon(id)).Style(s.FontSize(18), s.TextColor(s.Palette.Accent), s.NoShrink(true))
			ui.Text(toolLabel(id)).Style(s.FontSize(16), s.FontWeight(500), s.TextColor(s.Palette.Text))
			ui.Box().Style(s.Height(18), s.Width(1), s.Background(s.Palette.Border))
			ui.Text(T("工具")).Style(s.FontSize(10), s.TextColor(s.Palette.TextMuted))
		})
		ui.Text(toolHint(id)).Style(s.FontSize(11), s.TextColor(s.Palette.TextMuted))
		if id == toolRandom {
			a.randomToolOptions()
		}
		ui.Row().Style(s.Gap(6), s.Align(s.Center)).Children(func() {
			a.toolActions(id)
		})
		ui.Row().Style(s.Width(s.Fill), s.Height(s.Fill), s.Grow(1), s.MinHeight(0), s.Gap(10)).Children(func() {
			ui.Column().Style(s.Width(s.Fill), s.Height(s.Fill), s.MinWidth(0), s.Gap(5)).Children(func() {
				ui.Text(T("输入")).Style(s.FontSize(10.5), s.TextColor(s.Palette.TextMuted))
				ui.TextArea(st.input).Placeholder(a.toolPlaceholder(id)).
					Style(s.Width(s.Fill), s.Height(s.Fill), s.MinHeight(0), s.Font("monospace")).
					Label(T("工具输入"))
			})
			ui.Column().Style(s.Width(s.Fill), s.Height(s.Fill), s.MinWidth(0), s.Gap(5)).Children(func() {
				ui.Text(T("结果")).Style(s.FontSize(10.5), s.TextColor(s.Palette.TextMuted))
				ui.TextArea(st.output).ReadOnly(true).Placeholder(T("结果会显示在这里")).
					Style(s.Width(s.Fill), s.Height(s.Fill), s.MinHeight(0), s.Font("monospace")).
					Label(T("工具结果"))
			})
		})
		// The status line follows the message and its error flag: it appears
		// and turns red through its bindings, not through a rebuilt page.
		ui.Show(func() bool { return st.msg.Get() != "" }, func() {
			ui.Text(func() string { return st.msg.Get() }).Style(s.FontSize(11), s.TextColor(func() s.Color {
				if st.err.Get() {
					return s.Palette.Danger
				}
				return s.Palette.TextMuted
			}), s.SingleLine(true)).Tooltip(func() string { return st.msg.Get() })
		})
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

func (a *app) toolActions(id string) {
	switch id {
	case toolJSON:
		controlPrimaryButton(T("格式化"), T("格式化 JSON")).OnClick(func() {
			a.formatToolJSON()
		})
		controlButton(T("压缩"), T("压缩 JSON")).OnClick(func() {
			a.minifyToolJSON()
		})
		controlButton(T("校验"), T("校验 JSON")).OnClick(func() {
			a.validateToolJSON()
		})
		controlButton(T("粘贴示例"), T("粘贴 JSON 示例")).OnClick(func() {
			st := a.toolStore()
			st.output.Set("")
			st.msg.Set("")
			st.err.Set(false)
			a.setToolInput(`{"name":"api-doc","version":"v1","items":[1,2,3]}`)
		})
	case toolURL, toolBase64:
		controlPrimaryButton(T("编码"), T("编码")).OnClick(func() {
			a.encodeTool()
		})
		controlButton(T("解码"), T("解码")).OnClick(func() {
			a.decodeTool()
		})
	case toolTimestamp:
		controlPrimaryButton(T("转换"), T("转换时间戳")).OnClick(func() {
			a.convertToolTimestamp()
		})
		controlButton(T("当前时间"), T("填入当前时间")).OnClick(func() {
			a.setToolInput(time.Now().Format(time.RFC3339))
			a.convertToolTimestamp()
		})
	case toolUUID:
		controlPrimaryButton(T("生成"), T("生成 UUID")).OnClick(func() {
			a.generateToolUUID()
		})
	case toolHash:
		controlPrimaryButton(T("计算"), T("计算 SHA-256")).OnClick(func() {
			a.hashToolInput()
		})
	case toolRandom:
		controlPrimaryButton(T("生成"), T("生成随机值")).OnClick(func() {
			a.generateToolRandom()
		})
	}
	controlButton(T("复制结果"), T("复制工具结果")).OnClick(func() {
		out := a.toolOutputText()
		if strings.TrimSpace(out) == "" {
			a.setToolResult(out, T("没有可复制的结果"), true)
		} else {
			mygo.Clipboard.WriteText(out)
			a.setToolResult(out, T("已复制结果"), false)
		}
	})
	controlButton(T("清空"), T("清空工具")).OnClick(func() {
		a.clearTool()
	})
}

func (a *app) formatToolJSON() {
	out, err := formatJSON(a.toolInputText())
	if err != nil {
		a.setToolResult("", T("JSON 无效：")+err.Error(), true)
		return
	}
	a.setToolResult(out, T("已格式化 JSON"), false)
}

func (a *app) minifyToolJSON() {
	out, err := minifyJSON(a.toolInputText())
	if err != nil {
		a.setToolResult("", err.Error(), true)
		return
	}
	a.setToolResult(out, T("已压缩 JSON"), false)
}

func (a *app) validateToolJSON() {
	if err := validateJSON(a.toolInputText()); err != nil {
		a.setToolResult("", err.Error(), true)
		return
	}
	a.setToolResult(T("JSON 有效"), T("JSON 校验通过"), false)
}

func (a *app) encodeTool() {
	switch a.activeTool {
	case toolURL:
		a.setToolResult(encodeURL(a.toolInputText()), T("已编码"), false)
	case toolBase64:
		a.setToolResult(encodeBase64(a.toolInputText()), T("已编码"), false)
	}
}

func (a *app) decodeTool() {
	var out string
	var err error
	switch a.activeTool {
	case toolURL:
		out, err = decodeURL(a.toolInputText())
	case toolBase64:
		out, err = decodeBase64(a.toolInputText())
	}
	if err != nil {
		a.setToolResult("", err.Error(), true)
		return
	}
	a.setToolResult(out, T("已解码"), false)
}

func (a *app) convertToolTimestamp() {
	out, err := convertTimestamp(a.toolInputText())
	if err != nil {
		a.setToolResult("", err.Error(), true)
		return
	}
	a.setToolResult(out, T("已转换时间"), false)
}

func (a *app) generateToolUUID() {
	out, err := newUUID()
	if err != nil {
		a.setToolResult("", err.Error(), true)
		return
	}
	a.setToolResult(out, T("已生成 UUID"), false)
}

func (a *app) hashToolInput() {
	if strings.TrimSpace(a.toolInputText()) == "" {
		a.setToolResult("", T("输入为空"), true)
		return
	}
	a.setToolResult(sha256Hex(a.toolInputText()), T("已计算 SHA-256"), false)
}
