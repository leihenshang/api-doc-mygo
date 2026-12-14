package app

import (
	"api-doc-mygo/internal/channel"
	"fmt"
	"strings"
	"time"

	"api-doc-mygo/internal/mcp"
	"api-doc-mygo/internal/redact"

	"github.com/egoist/mygo"
	"github.com/egoist/mygo/ui"
)

// validPanel is the accepted -panel matrix. Unknown names are rejected before
// the window opens instead of silently starting on the normal workspace.
func validPanel(name string) bool {
	return name == "" || name == "mcp"
}

// mcpToolGroups are the four groups the server registers tools under. The panel
// shows them as check boxes, so a user picks from what exists instead of typing
// group names from memory; prefs.MCPGroups holds exactly these values.
var mcpToolGroups = []struct{ key, label string }{
	{"read", T("读取")},
	{"write", T("写入")},
	{"send", T("发送请求")},
}

// mcpGroupLabel names a group the way the panel does. Unknown values fall
// through unchanged: a group from a newer build should still be shown, not
// silently dropped.
func mcpGroupLabel(key string) string {
	for _, g := range mcpToolGroups {
		if g.key == key {
			return g.label
		}
	}
	return key
}

func sliceHas(list []string, want string) bool {
	for _, v := range list {
		if v == want {
			return true
		}
	}
	return false
}

func sliceWithout(list []string, drop string) []string {
	out := make([]string, 0, len(list))
	for _, v := range list {
		if v != drop {
			out = append(out, v)
		}
	}
	return out
}

// mcpPanel is the MCP control surface: one page of group cards, so the whole
// configuration is visible at once instead of behind five sub-tabs. Every
// control writes through on the spot — the panel has no Save button — and the
// audit sits as its own module under the settings, because it is a log that
// grows, not a knob.
func (a *app) mcpPanel(c *ui.Context) {
	if !a.panelOpen || a.panel != "mcp" {
		a.mcpConfirmDialog(c)
		return
	}
	mcpModal(c, &a.panelOpen, func() {
		a.mcpHeader(c)
		// The cap comes from the window, not from this context's own size: the
		// content zoom has already divided the layout, so the size has to be
		// multiplied back out. A percentage of the parent would be circular —
		// the panel would be sizing its scroll and the scroll its panel.
		bodyH := float32(600)
		tall := false
		if _, h := c.Size(); h > 0 {
			winH := h * a.zoom
			// The cap is worked out in window DIPs, then divided by the zoom:
			// MaxHeight is a layout number, and mrgo draws it zoom times larger,
			// so a cap left in window units makes the body 10% taller than the
			// modal it sits in — the last card then paints over the status bar.
			bodyH = max(320, (min(winH*0.92, 900)-70)/a.zoom)
			// A full-screen window has room for three audit rows under the
			// cards; a laptop one does not, and a taller table there would be
			// clipped by the panel's own scroll mid-row.
			tall = winH >= 1000
		}
		// One column, eight cards, top to bottom — the order mcp-settings.html
		// draws. Two columns read faster only if the eye stays inside a card;
		// here the pairs (服务 / 可访问的集合, 工具组 / 鉴权) belong to the same
		// task, and splitting them across columns made the reader jump.
		ui.Scroll(c).MaxHeight(bodyH).Padding(12, 14).Children(func() {
			ui.Column(c).Gap(10).Children(func() {
				mcpGroup(c, T("服务"), func() { a.mcpServiceGroup(c) })
				mcpGroup(c, T("启用的工具组"), func() { a.mcpGroupsGroup(c) })
				mcpGroup(c, T("风险操作前要求确认"), func() { a.mcpConsentGroup(c) })
				// Permanent trust only means something while a confirmation is
				// asked for; with it off the whole block would be a lie.
				if !a.prefs.MCPConsentDisabled {
					mcpGroupWith(c, T("永久信任的工具组"), func() {
						if controlButton(c, T("清空全部"), T("清空全部")).
							Disabled(len(a.prefs.MCPAlwaysGroups) == 0).Clicked() {
							a.prefs.MCPAlwaysGroups = nil
							a.mcpSave()
						}
					}, func() { a.mcpAlwaysGroup(c) })
				}
				mcpGroupWith(c, T("可访问的集合"), func() {
					allowed := 0
					for _, col := range a.collections {
						if a.mcpRootAllowed(col) {
							allowed++
						}
					}
					ui.Textf(c, T("已授权 %d 个"), allowed).FontSize(11).TextColor(c.Theme().TextMuted)
					if ui.Checkbox(c, &a.mcpWritable, T("允许写集合")).
						Disabled(a.prefs.MCPReadOnly).Label(T("允许写集合")).Changed() {
						a.mcpSave()
					}
				}, func() { a.mcpAllowGroup(c) })
				mcpGroup(c, T("鉴权"), func() { a.mcpAuthGroup(c) })
				mcpGroupWith(c, T("MCP 配置示例"), func() {
					if ui.Button(c, T("一键复制")).Label(T("复制 MCP 客户端配置")).Height(24).Clicked() {
						mygo.Clipboard.WriteText(a.mcpClientConfig())
						a.setStatus(T("已复制 MCP 客户端配置"), false)
					}
				}, func() { a.mcpExampleGroup(c) })
				// The log closes the page: it is the one card that grows, and a
				// reader who came for a setting never has to pass it.
				mcpGroupWith(c, T("调用审计"), func() { a.mcpAuditActions(c) }, func() { a.mcpAuditGroup(c, tall) })
			})
		})
	})
	a.mcpConfirmDialog(c)
}

// mcpHeader is the title band: name, running badge, status and the close
// cross. The service itself is switched on the 服务 card — one control, one
// meaning — so there is no second start/stop button up here.
func (a *app) mcpHeader(c *ui.Context) {
	t := c.Theme()
	// One row: the panel is already tall, and a second title line costs a
	// quarter of a card's height.
	ui.Row(c).Gap(8).AlignItems(ui.Center).Children(func() {
		ui.Text(c, T("MCP 服务")).Bold().FontSize(16).Shrink(0)
		mcpBadge(c, a.mcpOn)
		ui.Textf(c, "%s · %s", a.mcpStatus(), fmt.Sprintf(T("已注册工具 %d 个；只读模式会隐藏写工具。"), mcpToolCount)).
			FontSize(11).TextColor(t.TextMuted).Grow(1).MinWidth(0).SingleLine()
		// Flat, as the other dialogs' corner cross: the footer that used to
		// hold 取消 is gone, so this is the way out.
		if dialogCloseButton(c, T("关闭 MCP 设置")) {
			a.panelOpen = false
		}
	})
}

// mcpBadge is the running state as a chip: green when the listener is up, grey
// otherwise. A plain status sentence was easy to miss.
func mcpBadge(c *ui.Context, on bool) {
	t := c.Theme()
	col, bg := t.TextMuted, t.Surface
	label := T("已停止")
	if on {
		col, bg = t.Success, t.Success.Alpha(0.12)
		label = T("运行中")
	}
	ui.Row(c).Gap(5).Padding(2, 8).Radius(9).Background(bg).Shrink(0).Children(func() {
		ui.Box(c).Size(6, 6).Radius(3).Background(col)
		ui.Text(c, label).FontSize(10.5).TextColor(col)
	})
}

// mcpGroup is one card: a titled frame around a block of settings.
func mcpGroup(c *ui.Context, title string, body func()) {
	mcpGroupWith(c, title, nil, body)
}

// mcpGroupWith is mcpGroup with a control at the right of its title, as the
// collections and audit cards have.
func mcpGroupWith(c *ui.Context, title string, trailing func(), body func()) {
	t := c.Theme()
	ui.Column(c).Border(1, t.Border).Radius(10).Padding(6, 10).Children(func() {
		ui.Row(c).Gap(8).AlignItems(ui.Center).Children(func() {
			ui.Text(c, title).FontSize(12.5).Bold().Grow(1).Shrink(1)
			if trailing != nil {
				trailing()
			}
		})
		ui.Spacer(c).Height(6)
		body()
	})
}

// mcpRow is one label and its control, the label in a fixed column so the
// controls line up down a card.
func mcpRow(c *ui.Context, label string, body func()) {
	t := c.Theme()
	ui.Row(c).Gap(10).AlignItems(ui.Center).Padding(0, 0, 4, 0).Children(func() {
		ui.Text(c, label).Width(96).FontSize(11.5).TextColor(t.TextMuted).Shrink(0)
		body()
	})
}

func mcpHint(c *ui.Context, s string) {
	t := c.Theme()
	ui.Text(c, s).FontSize(11).TextColor(t.TextMuted).Padding(0, 2, 2, 0)
}

// mcpPill is a small coloured label, as the audit table uses for risk and
// result.
func mcpPill(c *ui.Context, label string, col ui.Color) {
	ui.Row(c).Shrink(0).Padding(1, 7).Radius(9).Background(col.Alpha(0.12)).Children(func() {
		ui.Text(c, label).FontSize(10).TextColor(col)
	})
}

func (a *app) mcpServiceGroup(c *ui.Context) {
	ui.Row(c).Gap(14).AlignItems(ui.Center).Children(func() {
		if ui.Checkbox(c, &a.prefs.MCPEnabled, T("启用内嵌 MCP 服务")).
			Label(T("启用内嵌 MCP 服务")).Changed() {
			// The box is the switch: ticking it starts the listener, clearing it
			// stops the listener. There is no second start button anywhere.
			a.mcpApply()
		}
		ui.Spacer(c).Grow(1)
		if ui.Checkbox(c, &a.prefs.MCPReadOnly, T("只读模式")).Label(T("只读模式")).Changed() {
			// Read-only wins over the collection write switch: leaving it on
			// would show a setting that the server ignores.
			if a.prefs.MCPReadOnly && a.mcpWritable {
				a.mcpWritable = false
			}
			a.mcpApply()
		}
	})
	ui.Spacer(c).Height(7)
	mcpRow(c, T("MCP 地址"), func() {
		// Committed on Enter or on leaving the field, not per keystroke: the
		// listener is rebuilt from this value, and restarting it on every typed
		// character would drop the port mid-address.
		if singleLineInput(c, &a.prefs.MCPAddr).Placeholder(channel.DefaultMCPAddr()).
			Font("monospace").FontSize(12).Grow(1).MinWidth(0).Label(T("MCP 地址")).
			Tooltip("host:port").Changed() {
			a.mcpApply()
		}
	})
	mcpHint(c, T("只读模式下所有集合都不可写，「允许写集合」会一并失效。"))
}

func (a *app) mcpGroupsGroup(c *ui.Context) {
	// An empty list means "every group", which is what the server does; the
	// panel used to read it as "none selected" and showed an unconfigured
	// server as fully off. How many groups are enabled is what the boxes show.
	all := len(a.prefs.MCPGroups) == 0
	ui.Row(c).Gap(18).AlignItems(ui.Center).Wrap().Children(func() {
		for _, g := range mcpToolGroups {
			g := g
			on := all || sliceHas(a.prefs.MCPGroups, g.key)
			if ui.Checkbox(c, &on, g.label).Label(g.label).Changed() {
				switch {
				case on:
					// Taking a box on with everything already on narrows the
					// list to just this one; otherwise it is added.
					if all {
						a.prefs.MCPGroups = []string{g.key}
					} else if !sliceHas(a.prefs.MCPGroups, g.key) {
						a.prefs.MCPGroups = append(a.prefs.MCPGroups, g.key)
					}
					a.mcpApply()
				case !on:
					// Turning one off starts from the full list when nothing was
					// configured, so the rest stay on.
					base := a.prefs.MCPGroups
					if all {
						base = make([]string, 0, len(mcpToolGroups))
						for _, x := range mcpToolGroups {
							base = append(base, x.key)
						}
					}
					if len(base) <= 1 {
						a.setStatus(T("至少保留一个工具组"), true)
						break
					}
					a.prefs.MCPGroups = sliceWithout(base, g.key)
					a.mcpApply()
				}
			}
		}
	})
	mcpHint(c, T("不用的组不注册，可缩小 AI 的工具列表。"))
}

func (a *app) mcpConsentGroup(c *ui.Context) {
	require := !a.prefs.MCPConsentDisabled
	if ui.Checkbox(c, &require, T("写操作或发送请求前弹窗确认")).
		Label(T("写操作或发送请求前弹窗确认")).Changed() {
		a.prefs.MCPConsentDisabled = !require
		a.mcpSave()
	}
	mcpHint(c, T("关闭后退回纯静态白名单（等同旧行为），请谨慎。"))
}

func (a *app) mcpAlwaysGroup(c *ui.Context) {
	t := c.Theme()
	if len(a.prefs.MCPAlwaysGroups) == 0 {
		ui.Text(c, T("暂无永久信任的工具组；风险调用时可在弹窗里选择「总是允许」。")).
			FontSize(11).TextColor(t.TextMuted).Padding(10, 8).Background(t.Surface).Radius(6)
		return
	}
	ui.Column(c).Border(1, t.Border).Radius(7).Children(func() {
		for i, g := range a.prefs.MCPAlwaysGroups {
			g := g
			last := i == len(a.prefs.MCPAlwaysGroups)-1
			row := ui.Row(c).Height(32).Padding(0, 10).Gap(8).AlignItems(ui.Center)
			if !last {
				row = row.BorderWidth(0, 0, 1, 0).BorderColor(t.Border)
			}
			if row.Hovered() {
				row.Background(t.Surface)
			}
			row.Children(func() {
				ui.Text(c, g).Font("monospace").FontSize(11.5).Width(120).Shrink(0)
				ui.Text(c, T("风险操作不再确认")).FontSize(11).TextColor(t.TextMuted).Grow(1).SingleLine()
				if ui.Button(c, T("移除")).Label(T("移除信任 ") + g).Height(24).Shrink(0).Clicked() {
					a.prefs.MCPAlwaysGroups = append(append([]string(nil), a.prefs.MCPAlwaysGroups[:i]...),
						a.prefs.MCPAlwaysGroups[i+1:]...)
					a.mcpSave()
				}
			})
		}
	})
	mcpHint(c, T("这些组的风险操作不再弹窗确认；其余组每次调用都会询问。"))
}

func (a *app) mcpAllowGroup(c *ui.Context) {
	t := c.Theme()
	if len(a.collections) == 0 {
		ui.Text(c, T("还没有打开的集合。")).FontSize(11).TextColor(t.TextMuted).Padding(10, 8)
		return
	}
	ui.Column(c).Border(1, t.Border).Radius(7).Children(func() {
		for i, col := range a.collections {
			col := col
			on := a.mcpRootAllowed(col)
			last := i == len(a.collections)-1
			row := ui.Row(c).Height(32).Padding(0, 10).Gap(8).AlignItems(ui.Center)
			if !last {
				row = row.BorderWidth(0, 0, 1, 0).BorderColor(t.Border)
			}
			if row.Hovered() {
				row.Background(t.Surface)
			}
			row.Children(func() {
				if ui.Checkbox(c, &on, "").Label(T("MCP 可见集合 ") + col.Name).Changed() {
					a.mcpSetRootAllowed(col, on)
				}
				ui.Textf(c, "%d. %s", i+1, col.Name).FontSize(12).Grow(1).SingleLine().Tooltip(redact.Path(col.Dir))
				// 只读开关只在「可以写」的前提下有意义：全局写入关掉时整列都不可写，
				// 再给每行一个开关只会让人以为还有别的路。
				if on && a.mcpWritable {
					ro := a.mcpCollectionReadOnly(col)
					if ui.Checkbox(c, &ro, T("只读")).Label(T("只读集合 ") + col.Name).Changed() {
						a.mcpSetRootReadOnly(col, ro)
					}
				}
				ui.Textf(c, T("%d 请求"), len(allRequests(col))).FontSize(11).TextColor(t.TextMuted).Shrink(0)
			})
		}
	})
	mcpHint(c, T("只勾选需要的集合；未勾选的集合对 MCP 不可见。"))
}

// mcpSetRootReadOnly marks one collection read-only for MCP. The list is stored
// in the config, so the rule survives a restart and applies to every client.
func (a *app) mcpSetRootReadOnly(col *collection, readOnly bool) {
	if col == nil {
		return
	}
	remove := func(values []string) []string {
		out := values[:0]
		for _, v := range values {
			if v == col.Name || (col.Dir != "" && v == col.Dir) {
				continue
			}
			out = append(out, v)
		}
		return out
	}
	a.mcpReadOnly = remove(a.mcpReadOnly)
	if readOnly {
		a.mcpReadOnly = append(a.mcpReadOnly, col.Name)
	}
	a.mcpSave()
}

// mcpNoRoots stands for "no collection at all". mcpRoots reads an empty list as
// "every opened root", so unticking the last collection needs a value that
// matches nothing — otherwise the box would spring back as soon as it was
// drawn again.
const mcpNoRoots = "<none>"

// mcpSetRootAllowed turns one collection on or off in the whitelist. An empty
// whitelist means "every opened root", so turning one off has to write the
// rest out first — otherwise the list would still mean all.
func (a *app) mcpSetRootAllowed(col *collection, allow bool) {
	if col == nil {
		return
	}
	if allow {
		a.mcpRoots = sliceWithout(a.mcpRoots, mcpNoRoots)
		if !sliceHas(a.mcpRoots, col.Name) {
			a.mcpRoots = append(a.mcpRoots, col.Name)
		}
		a.mcpSave()
		return
	}
	if len(a.mcpRoots) == 0 {
		for _, other := range a.collections {
			if other != col {
				a.mcpRoots = append(a.mcpRoots, other.Name)
			}
		}
	} else {
		a.mcpRoots = sliceWithout(a.mcpRoots, col.Name)
		if col.Dir != "" {
			a.mcpRoots = sliceWithout(a.mcpRoots, col.Dir)
		}
	}
	if len(a.mcpRoots) == 0 {
		a.mcpRoots = []string{mcpNoRoots}
	}
	a.mcpSave()
}

func (a *app) mcpAuthGroup(c *ui.Context) {
	mcpRow(c, T("访问令牌"), func() {
		singleLineInput(c, &a.prefs.MCPToken).Font("monospace").FontSize(11.5).
			Grow(1).MinWidth(0).ReadOnly(true).Label(T("访问令牌"))
		if ui.Button(c, T("重新生成")).Label(T("重新生成 MCP 令牌")).Height(28).Clicked() {
			a.newMCPToken()
			// The listener was built with the old token: it has to come back up
			// with the new one, or every client breaks against a 401.
			a.mcpApply()
			a.setStatus(T("已重新生成令牌，请同步更新 AI 工具的配置"), false)
		}
	})
	ui.Spacer(c).Height(7)
	mcpRow(c, T("浏览器来源"), func() {
		origins := strings.Join(a.prefs.MCPAllowOrigins, ", ")
		if singleLineInput(c, &origins).Placeholder(T("留空表示拒绝一切浏览器来源")).
			Font("monospace").FontSize(11.5).Grow(1).MinWidth(0).Label(T("浏览器来源")).Changed() {
			a.prefs.MCPAllowOrigins = splitList(origins)
			a.mcpApply()
		}
	})
	mcpHint(c, T("令牌用于外部 AI 工具鉴权；浏览器来源留空表示拒绝一切浏览器来源。"))
}

// mcpExampleGroup shows the whole client config, not a preview: the block is
// what a user copies by hand into their AI tool, and a cut mark made them open
// another window to read the url. The height comes from the text, so the card
// grows with the config instead of scrolling inside itself.
func (a *app) mcpExampleGroup(c *ui.Context) {
	t := c.Theme()
	ui.Box(c).FillWidth().Padding(8, 10).Background(t.Surface).Radius(7).Children(func() {
		ui.Text(c, a.mcpClientConfig()).Font("monospace").FontSize(10).Selectable()
	})
	mcpHint(c, T("配置 JSON 只保存集合白名单与写开关；Token 在 settings.json。"))
}

// mcpAuditActions is the audit card's header row: copy, export, clear.
func (a *app) mcpAuditActions(c *ui.Context) {
	if ui.Button(c, T("复制")).Label(T("复制 MCP 审计")).Height(24).Clicked() {
		text := ""
		if a.mcpSrv != nil {
			text = a.mcpSrv.Audit.Export()
		}
		mygo.Clipboard.WriteText(text)
		a.setStatus(T("已复制 MCP 审计"), false)
	}
	if ui.Button(c, T("导出")).Label(T("导出 MCP 审计到文件")).Height(24).Clicked() {
		path, err := a.exportMCPAudit()
		if err != nil {
			a.setStatus(T("导出审计失败：")+redact.Error(err), true)
		} else {
			a.setStatus(T("已导出审计：")+redact.Path(path), false)
		}
	}
	if ui.Button(c, T("清空")).Label(T("清空 MCP 审计")).Height(24).Clicked() {
		if a.mcpSrv != nil {
			a.mcpSrv.Audit.Clear()
		}
		a.setStatus(T("已清空 MCP 审计"), false)
	}
}

// mcpAuditRow is one audit line: time, tool, risk, result and duration, with the
// risk and the result as coloured labels so a scan finds the failures.
func (a *app) mcpAuditRow(c *ui.Context, e mcp.AuditEntry, last bool) {
	t := c.Theme()
	row := ui.Row(c).Height(32).Padding(0, 10).Gap(8).AlignItems(ui.Center)
	if !last {
		row = row.BorderWidth(0, 0, 1, 0).BorderColor(t.Border)
	}
	if row.Hovered() {
		row.Background(t.Surface)
	}
	row.Children(func() {
		ui.Text(c, e.Time.Format("15:04:05")).Width(76).Font("monospace").FontSize(11).
			TextColor(t.TextMuted).Shrink(0)
		// The error rides in the tool cell's tooltip: the result column is a
		// status pill, and a long message there would push the duration out.
		tip := e.Tool
		if e.Error != "" {
			tip += "\n" + e.Error
		}
		ui.Text(c, e.Tool).Grow(1).MinWidth(90).Font("monospace").FontSize(11).
			SingleLine().Tooltip(tip)
		ui.Row(c).Width(46).Shrink(0).Children(func() {
			mcpPill(c, mcpRiskLabel(a.mcpToolGroup(e.Tool)), mcpRiskColor(t, a.mcpToolGroup(e.Tool)))
		})
		ui.Row(c).Width(66).Shrink(0).Children(func() {
			label, col := mcpResultOf(e, t)
			mcpPill(c, label, col)
		})
		ui.Textf(c, "%dms", e.DurationMs).Width(46).Font("monospace").FontSize(11).
			TextColor(t.TextMuted).Shrink(0)
	})
}

// mcpRiskLabel says what a tool's group means for the reader. A group the app
// cannot resolve — the server is stopped, so the tool table is empty — reads as
// a dash instead of the tool's own name.
func mcpRiskLabel(group string) string {
	switch group {
	case "read":
		return T("只读")
	case "write", "send":
		return T("写操作")
	}
	return "—"
}

func mcpRiskColor(t *ui.Theme, group string) ui.Color {
	if group == "write" || group == "send" {
		return t.Warning
	}
	return t.TextMuted
}

// mcpResultOf names an audit line's outcome: refused calls are told apart from
// failures, because a confirmation the user declined is not an error.
func mcpResultOf(e mcp.AuditEntry, t *ui.Theme) (string, ui.Color) {
	if e.OK {
		return T("成功"), t.Success
	}
	lower := strings.ToLower(e.Error)
	if strings.Contains(lower, "拒绝") || strings.Contains(lower, "denied") || strings.Contains(lower, "declined") {
		return T("已拒绝"), t.Danger
	}
	return T("失败"), t.Danger
}

func (a *app) mcpAuditGroup(c *ui.Context, tall bool) {
	t := c.Theme()
	if a.mcpAuditLimit <= 0 {
		a.mcpAuditLimit = 20
	}
	all := a.mcpAuditEntries(a.mcpAuditLimit * 4)
	filter := strings.ToLower(strings.TrimSpace(a.mcpAuditFilter))
	entries := make([]mcp.AuditEntry, 0, a.mcpAuditLimit)
	for _, e := range all {
		if filter != "" &&
			!strings.Contains(strings.ToLower(e.Tool), filter) &&
			!strings.Contains(strings.ToLower(e.Error), filter) {
			continue
		}
		entries = append(entries, e)
		if len(entries) >= a.mcpAuditLimit {
			break
		}
	}
	ui.Row(c).Gap(8).AlignItems(ui.Center).Children(func() {
		singleLineInput(c, &a.mcpAuditFilter).Placeholder(T("按工具名或错误过滤")).
			FontSize(12).Grow(1).MinWidth(0).Label(T("审计过滤"))
		limit := fmt.Sprintf(T("%d 条"), a.mcpAuditLimit)
		limit, changed := selectString(c, limit, []string{T("20 条"), T("50 条"), T("100 条")}, T("审计条数"))
		if changed {
			switch limit {
			case T("50 条"):
				a.mcpAuditLimit = 50
			case T("100 条"):
				a.mcpAuditLimit = 100
			default:
				a.mcpAuditLimit = 20
			}
		}
	})
	ui.Spacer(c).Height(7)
	ui.Textf(c, T("显示 %d 条（参数中的 token/password/secret 已打码；文件超过 2 MB 自动轮转）"), len(entries)).
		FontSize(11).TextColor(t.TextMuted)
	ui.Spacer(c).Height(4)
	ui.Column(c).Border(1, t.Border).Radius(7).Children(func() {
		ui.Row(c).Height(30).Padding(0, 10).Gap(8).AlignItems(ui.Center).
			Background(t.Surface).BorderWidth(0, 0, 1, 0).BorderColor(t.Border).Children(func() {
			ui.Text(c, T("时间")).Width(76).FontSize(11).TextColor(t.TextMuted).Shrink(0)
			ui.Text(c, T("工具")).Grow(1).MinWidth(90).FontSize(11).TextColor(t.TextMuted).SingleLine()
			ui.Text(c, T("风险")).Width(46).FontSize(11).TextColor(t.TextMuted).Shrink(0)
			ui.Text(c, T("结果")).Width(66).FontSize(11).TextColor(t.TextMuted).Shrink(0)
			ui.Text(c, T("耗时")).Width(46).FontSize(11).TextColor(t.TextMuted).Shrink(0)
		})
		if len(entries) == 0 {
			ui.Text(c, T("暂无记录。")).FontSize(11).TextColor(t.TextMuted).Padding(10)
			return
		}
		tableH := float32(64) // two rows
		if tall {
			tableH = 96 // three rows
		}
		ui.Scroll(c).Height(tableH).Children(func() {
			for i, e := range entries {
				a.mcpAuditRow(c, e, i == len(entries)-1)
			}
		})
	})
}

// mcpSave writes the panel's state to disk. There is no Save button: every
// control calls this, so what the panel shows is what the files hold.
func (a *app) mcpSave() {
	a.saveMCPConfig()
	a.saveSettings()
}

// mcpApply is mcpSave for the settings the listener was built from: the server
// restarts so a token, group or address change is live at once, and clearing
// 启用内嵌 MCP 服务 stops it. Nothing here is deferred to a Save button.
func (a *app) mcpApply() {
	a.mcpSave()
	if a.prefs.MCPEnabled {
		a.restartMCP()
		return
	}
	if a.mcpSrv != nil {
		a.stopMCP()
	}
}

func (a *app) mcpToolNames() []string {
	if a.mcpSrv == nil {
		return nil
	}
	tools := a.mcpSrv.Tools()
	out := make([]string, 0, len(tools))
	for _, t := range tools {
		out = append(out, t.Name)
	}
	return out
}

func (a *app) mcpConfirmDialog(c *ui.Context) {
	if !a.mcpConfirmOpen {
		return
	}
	t := c.Theme()
	appModalAtClose(c, &a.mcpConfirmOpen, appDialogWide, T("MCP 写操作确认"), func() {
		// X is a rejection: the waiting tool call must not hang on a closed dialog.
		a.answerMCPConfirm(false)
	}, func() {
		ui.Text(c, T("工具：")+a.mcpConfirmTool).FontSize(12)
		ui.Text(c, a.mcpConfirmArgs).FontSize(10.5).Font("monospace").Selectable()
		left := int(time.Until(a.mcpConfirmDeadline).Seconds())
		if left < 0 {
			left = 0
		}
		group := a.mcpConfirmGroup
		if group == "" {
			group = a.mcpToolGroup(a.mcpConfirmTool)
		}
		ui.Textf(c, T("工具组：%s · %d 秒内未确认将自动拒绝。"), group, left).FontSize(11).TextColor(t.TextMuted)
		ui.Text(c, T("「15 分钟」只在本会话有效；「始终允许」写入设置，可在上方移除。")).FontSize(10.5).TextColor(t.TextMuted)
		ui.Row(c).Gap(8).Justify(ui.End).Children(func() {
			if controlButton(c, T("拒绝"), T("拒绝 MCP 写操作")).Clicked() {
				a.answerMCPConfirmWithScope(false, "")
			}
			if controlButton(c, T("允许一次"), T("仅本次允许 MCP 写操作")).Clicked() {
				a.answerMCPConfirmWithScope(true, "once")
			}
			if controlButton(c, T("15 分钟"), T("15 分钟内允许该工具组")).Clicked() {
				a.answerMCPConfirmWithScope(true, "15m")
			}
			if controlPrimaryButton(c, T("始终允许"), T("始终允许该工具组")).Clicked() {
				a.answerMCPConfirmWithScope(true, "always")
			}
		})
	})
}

// mcpModal is the MCP panel's shell. It is wider than appModal's 720 because
// eight group cards cost two columns to stay on one screen, and appModal is
// shared with the dialogs that must stay narrow.
func mcpModal(c *ui.Context, open *bool, body func()) {
	_, h := c.Size()
	m := ui.Modal(c, open, func() {
		ui.Column(c).Gap(10).Children(body)
	}).Width(900)
	if h > 0 {
		m = m.MaxHeight(min(h*0.92, 860))
	}
	_ = m
}
