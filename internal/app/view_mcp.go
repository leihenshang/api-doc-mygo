package app

import (
	"api-doc-mygo/internal/channel"
	"fmt"
	"slices"
	"strings"

	"api-doc-mygo/internal/mcp"
	"api-doc-mygo/internal/redact"

	"github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
)

// validPanel is the accepted -panel matrix. Unknown names are rejected before
// the window opens instead of silently starting on the normal workspace.
func validPanel(name string) bool {
	return name == "" || name == "mcp"
}

// mcpToolGroups are the groups the server registers tools under (read / write /
// send). The panel shows them as check boxes, so a user picks from what exists
// instead of typing group names from memory; prefs.MCPGroups holds exactly
// these values.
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

// mcpPanel is the MCP control surface: a 设置 tab of group cards and a 历史 tab
// with the call audit. Every control writes through on the spot — the panel
// has no Save button — and the tab choice lives on the app so switching back
// and forth keeps both views in place.
func (a *app) mcpPanel() {
	c := ui.Current()
	mcpModal(a.panelOpen, func() {
		ui.DynamicOn(a.mcpPanelRevSignal().Get, func(int) { a.mcpHeader() })
		a.mcpTabs()
		// The cap comes from the window, not from this context's own size: the
		// content zoom has already divided the layout, so the size has to be
		// multiplied back out. A percentage of the parent would be circular —
		// the panel would be sizing its scroll and the scroll its panel.
		bodyH := float32(600)
		tall := false
		if sz := c.Size().Peek(); sz.Height > 0 {
			h := sz.Height
			winH := h * a.zoom
			// The cap is worked out in window DIPs, then divided by the zoom:
			// MaxHeight is a layout number, and mrgo draws it zoom times larger,
			// so a cap left in window units makes the body 10% taller than the
			// modal it sits in — the last card then paints over the status bar.
			bodyH = max(320, (min(winH*0.92, 900)-70-mcpTabsReserve)/a.zoom)
			// A full-screen window has room for three audit rows under the
			// cards; a laptop one does not, and a taller table there would be
			// clipped by the panel's own scroll mid-row.
			tall = winH >= 1000
		}
		ui.DynamicOn(a.mcpTabSignal().Get, func(tab int) {
			// Height, not MaxHeight: switching between 设置 and 历史 must not change
			// the panel's height, or the dialog bounces when the tab or order flips.
			ui.ScrollView().Style(style.Height(bodyH), style.Padding(12, 14)).Children(func() {
				if tab == 1 {
					mcpGroupWith(T("调用审计"), func() { a.mcpAuditActions() }, func() { a.mcpAuditGroup(tall) })
					return
				}
				// One column, top to bottom — the order mcp-settings.html draws.
				// Two columns read faster only if the eye stays inside a card;
				// here the pairs (服务 / 可访问的集合, 工具组 / 鉴权) belong to the
				// same task, and splitting them across columns made the reader jump.
				// The cards read plain model fields to decide what to show (a
				// card that should not be there, a child box that only exists
				// while writable, a count, a list). Rebuilding on the panel's
				// revision is what makes those follow a click instead of needing
				// a reopen.
				ui.DynamicOn(a.mcpPanelRevSignal().Get, func(int) {
					ui.Column().Style(style.Gap(10)).Children(func() {
						mcpGroup(T("服务"), func() { a.mcpServiceGroup() })
						mcpGroup(T("启用的工具组"), func() { a.mcpGroupsGroup() })
						mcpGroup(T("风险操作前要求确认"), func() { a.mcpConsentGroup() })
						// Permanent trust only means something while a confirmation is
						// asked for; with it off the whole block would be a lie.
						ui.Show(func() bool { return !a.prefs.MCPConsentDisabled }, func() {
							mcpGroupWith(T("永久信任的工具组"), func() {
								controlButton(T("清空全部"), T("清空全部")).
									Disabled(func() bool { return len(a.prefs.MCPAlwaysGroups) == 0 }).
									OnClick(func() {
										a.prefs.MCPAlwaysGroups = nil
										a.mcpSave()
									})
							}, func() { a.mcpAlwaysGroup() })
						})
						mcpGroupWith(T("可访问的集合"), func() {
							allowed := 0
							for _, col := range a.collections {
								if a.mcpRootAllowed(col) {
									allowed++
								}
							}
							ui.Textf(T("已授权 %d 个"), allowed).Style(style.FontSize(11), style.TextColor(style.Palette.TextMuted))
							// The box binds the app's persistent form signal; a change
							// writes mcpWritable (what mcpSave stores) and saves.
							a.ensureForms().checkbox("mcp-writable", a.mcpWritable, T("允许写集合"), func(v bool) {
								// The box is disabled while read-only, but a function
								// driven Disabled can lag a frame behind a same-tick
								// click; refuse here too rather than let the click
								// switch writes on behind the read-only switch.
								if a.prefs.MCPReadOnly {
									a.ensureForms().bools.wrote("mcp-writable", false)
									a.ensureForms().bools.sync("mcp-writable", false)
									return
								}
								a.mcpWritable = v
								a.mcpSave()
								a.bumpMCPPanel()
							}).Disabled(func() bool { return a.prefs.MCPReadOnly }).Label(T("允许写集合"))
						}, func() { a.mcpAllowGroup() })
						mcpGroup(T("鉴权"), func() { a.mcpAuthGroup() })
						mcpGroupWith(T("MCP 配置示例"), func() {
							ui.Button(T("一键复制")).Label(T("复制 MCP 客户端配置")).Style(style.Height(24)).OnClick(func() {
								writeClipboard(a.mcpClientConfig())
								a.setStatus(T("已复制 MCP 客户端配置"), false)
							})
						}, func() { a.mcpExampleGroup() })
					})
				})
			})
		})
	})
	a.mcpConfirmDialog()
}

// mcpTabHeight is the tab row's height and mcpTabsReserve is what it plus the
// modal's column gap take from the body cap above.
const (
	mcpTabHeight   float32 = 34
	mcpTabsReserve float32 = 44
)

// mcpTabs is the 设置 / 历史 switch above the panel body.
func (a *app) mcpTabs() {
	tab := a.mcpTabSignal()
	ui.Row().Style(style.Gap(2), style.Padding(0, 12), style.Height(mcpTabHeight), style.Align(style.Center),
		style.BorderColor(style.Palette.Border), style.BorderWidth(0, 0, 1, 0)).Children(func() {
		for i, label := range []string{T("设置"), T("历史")} {
			i, label := i, label
			sectionTab(sectionTabOpts{
				label:    label,
				a11y:     T("MCP 标签：") + label,
				selected: func() bool { return tab.Get() == i },
				onPick:   func() { tab.Set(i) },
			})
		}
	})
}

// mcpTabSignal is the chosen tab: 0 设置 (default), 1 历史.
func (a *app) mcpTabSignal() *ui.Signal[int] {
	if a.mcpTabSig == nil {
		a.mcpTabSig = ui.NewSignal(0)
	}
	return a.mcpTabSig
}

// mcpPanelRevSignal is the panel's rebuild counter. Everything the panel shows
// comes from plain model fields, and a control that changes them could not
// repaint what depends on them; the panel follows this instead.
func (a *app) mcpPanelRevSignal() *ui.Signal[int] {
	if a.mcpPanelRev == nil {
		a.mcpPanelRev = ui.NewSignal(0)
	}
	return a.mcpPanelRev
}

// bumpMCPPanel rebuilds the panel body after a control changed the model. It
// is a no-op before the panel was ever built, and the next build seeds from
// the fields as they stand.
func (a *app) bumpMCPPanel() {
	sig := a.mcpPanelRev
	if sig == nil {
		return
	}
	sig.Set(sig.Peek() + 1)
}

// mcpAuditRevSignal is the audit list's rebuild counter. The filter box and
// the row limit are model fields, so the list and its count follow this.
func (a *app) mcpAuditRevSignal() *ui.Signal[int] {
	if a.mcpAuditRev == nil {
		a.mcpAuditRev = ui.NewSignal(0)
	}
	return a.mcpAuditRev
}

func (a *app) bumpMCPAudit() {
	sig := a.mcpAuditRev
	if sig == nil {
		return
	}
	sig.Set(sig.Peek() + 1)
}

// mcpAuditOrderSignal is the audit list's sort direction: 0 倒序 (newest first,
// default), 1 正序. The icon button in the audit toolbar flips it.
func (a *app) mcpAuditOrderSignal() *ui.Signal[int] {
	if a.mcpAuditOrderSig == nil {
		a.mcpAuditOrderSig = ui.NewSignal(0)
	}
	return a.mcpAuditOrderSig
}

// mcpHeader is the title band: name, running badge, status and the close
// cross. The service itself is switched on the 服务 card — one control, one
// meaning — so there is no second start/stop button up here.
func (a *app) mcpHeader() {
	// One row: the panel is already tall, and a second title line costs a
	// quarter of a card's height.
	ui.Row().Style(style.Gap(8), style.Align(style.Center)).Children(func() {
		ui.Text(T("MCP 服务")).Style(style.FontWeight(style.Bold), style.FontSize(16), style.NoShrink(true))
		mcpBadge(a.mcpOn)
		// While stopped there is no registry to ask, so the constant stands in;
		// while running the count is the visible one, which is what read-only
		// mode reduces, and saying the total there read as "all tools are usable now".
		summary := fmt.Sprintf(T("已注册工具 %d 个；只读模式会隐藏写工具。"), mcpToolCount)
		if a.mcpSrv != nil {
			summary = fmt.Sprintf(T("当前可见工具 %d 个（共 %d 个）；只读模式会隐藏写工具。"), len(a.mcpSrv.Tools()), mcpToolCount)
		}
		ui.Textf("%s · %s", a.mcpStatus(), summary).
			Style(style.FontSize(11), style.TextColor(style.Palette.TextMuted), style.Grow(1), style.MinWidth(0), style.SingleLine(true))
		// Flat, as the other dialogs' corner cross: the footer that used to
		// hold 取消 is gone, so this is the way out.
		dialogCloseButton(T("关闭 MCP 设置"), func() {
			a.panelOpen.Set(false)
		})
	})
}

// mcpBadge is the running state as a chip: green when the listener is up, grey
// otherwise. A plain status sentence was easy to miss.
func mcpBadge(on bool) {
	col, bg := style.Palette.TextMuted, style.Palette.Surface
	label := T("已停止")
	if on {
		col, bg = style.Palette.Success, style.Palette.Success.Alpha(0.12)
		label = T("运行中")
	}
	ui.Row().Style(style.Gap(5), style.Padding(2, 8), style.Radius(9), style.Background(bg), style.NoShrink(true)).Children(func() {
		ui.Box().Style(style.Width(6), style.Height(6), style.Radius(3), style.Background(col))
		ui.Text(label).Style(style.FontSize(10.5), style.TextColor(col))
	})
}

// mcpGroup is one card: a titled frame around a block of settings.
func mcpGroup(title string, body func()) {
	mcpGroupWith(title, nil, body)
}

// mcpGroupWith is mcpGroup with a control at the right of its title, as the
// collections and audit cards have.
func mcpGroupWith(title string, trailing func(), body func()) {
	ui.Column().Style(style.BorderWidth(1), style.BorderColor(style.Palette.Border), style.Radius(10), style.Padding(6, 10)).Children(func() {
		ui.Row().Style(style.Gap(8), style.Align(style.Center)).Children(func() {
			ui.Text(title).Style(style.FontSize(12.5), style.FontWeight(style.Bold), style.Grow(1), style.Shrink(1))
			if trailing != nil {
				trailing()
			}
		})
		ui.Spacer().Style(style.Height(6))
		body()
	})
}

// mcpRow is one label and its control, the label in a fixed column so the
// controls line up down a card.
func mcpRow(label string, body func()) {
	ui.Row().Style(style.Gap(10), style.Align(style.Center), style.Padding(0, 0, 4, 0)).Children(func() {
		ui.Text(label).Style(style.Width(96), style.FontSize(11.5), style.TextColor(style.Palette.TextMuted), style.NoShrink(true))
		body()
	})
}

// mcpHint is the muted help line under a group's controls. The top padding
// keeps it clear of the row above instead of touching its bottom edge.
func mcpHint(s string) {
	ui.Text(s).Style(style.FontSize(11), style.TextColor(style.Palette.TextMuted), style.Padding(8, 2, 2, 0))
}

// mcpPill is a small coloured label, as the audit table uses for risk and
// result.
func mcpPill(label string, col style.Color) {
	ui.Badge(label).Style(style.Padding(1, 7), style.Radius(9), style.Background(col.Alpha(0.12)), style.TextColor(col), style.FontSize(12))
}

func (a *app) mcpServiceGroup() {
	ui.Row().Style(style.Gap(14), style.Align(style.Center)).Children(func() {
		// The box is the switch: ticking it starts the listener, clearing it
		// stops the listener. There is no second start button anywhere. It
		// binds the app form's signal and writes the prefs field on change.
		a.ensureForms().checkbox("mcp-enabled", a.prefs.MCPEnabled, T("启用内嵌 MCP 服务"), func(v bool) {
			a.prefs.MCPEnabled = v
			a.mcpApply()
			a.bumpMCPPanel()
		}).Label(T("启用内嵌 MCP 服务"))
		ui.Spacer().Style(style.Grow(1))
		a.ensureForms().checkbox("mcp-readonly", a.prefs.MCPReadOnly, T("只读模式"), func(v bool) {
			a.prefs.MCPReadOnly = v
			// Read-only wins over the collection write switch: leaving it on
			// would show a setting that the server ignores.
			if v {
				if a.mcpWritable {
					a.mcpWritable = false
				}
				a.ensureForms().bools.wrote("mcp-writable", false)
				a.ensureForms().bools.sync("mcp-writable", false)
			}
			a.mcpApply()
			a.bumpMCPPanel()
		}).Label(T("只读模式"))
	})
	ui.Spacer().Style(style.Height(7))
	mcpRow(T("MCP 地址"), func() {
		// Committed on Enter or on leaving the field, not per keystroke: the
		// listener is rebuilt from this value, and restarting it on every typed
		// character would drop the port mid-address.
		// Editing the address applies it (the listener is rebuilt from it);
		// the input's own change binding calls set, so the apply rides here
		// rather than a second OnChange callback.
		a.ensureForms().input("mcp-addr", a.prefs.MCPAddr, func(v string) {
			a.prefs.MCPAddr = v
			a.mcpApply()
		}).
			Placeholder(channel.DefaultMCPAddr()).
			Style(style.Font("monospace"), style.FontSize(12), style.Grow(1), style.MinWidth(0)).Label(T("MCP 地址")).
			Tooltip("host:port")
	})
	mcpHint(T("只读模式下所有集合都不可写，「允许写集合」会一并失效。"))
}

func (a *app) mcpGroupsGroup() {
	// An empty list means "every group", which is what the server does; the
	// panel used to read it as "none selected" and showed an unconfigured
	// server as fully off. How many groups are enabled is what the boxes show.
	all := len(a.prefs.MCPGroups) == 0
	env := a.ensureForms()
	ui.Row().Style(style.Gap(18), style.Align(style.Center), style.Wrap(true)).Children(func() {
		for _, g := range mcpToolGroups {
			g := g
			on := all || sliceHas(a.prefs.MCPGroups, g.key)
			env.checkbox("mcp-group:"+g.key, on, g.label, func(v bool) {
				// Re-read "all" every time: the snapshot taken when the card was
				// built is stale after the first click, and a stale true made
				// re-ticking a box drop every other group.
				all := len(a.prefs.MCPGroups) == 0
				switch {
				case v:
					// Taking a box on with everything already on narrows the
					// list to just this one; otherwise it is added.
					if all {
						a.prefs.MCPGroups = []string{g.key}
					} else if !sliceHas(a.prefs.MCPGroups, g.key) {
						a.prefs.MCPGroups = append(a.prefs.MCPGroups, g.key)
					}
					a.mcpApply()
				case !v:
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
						// The box was ticked on the screen: put it back, since
						// the model kept the group on.
						env.bools.wrote("mcp-group:"+g.key, true)
						env.bools.sync("mcp-group:"+g.key, true)
						break
					}
					a.prefs.MCPGroups = sliceWithout(base, g.key)
					a.mcpApply()
				}
				a.bumpMCPPanel()
			}).Label(g.label)
		}
	})
	mcpHint(T("不用的组不注册，可缩小 AI 的工具列表。"))
}

func (a *app) mcpConsentGroup() {
	require := !a.prefs.MCPConsentDisabled
	a.ensureForms().checkbox("mcp-require-confirm", require, T("写操作或发送请求前弹窗确认"), func(v bool) {
		a.prefs.MCPConsentDisabled = !v
		a.mcpSave()
		a.bumpMCPPanel()
	}).Label(T("写操作或发送请求前弹窗确认"))
	mcpHint(T("关闭后退回纯静态白名单（等同旧行为），请谨慎。"))
}

func (a *app) mcpAlwaysGroup() {
	if len(a.prefs.MCPAlwaysGroups) == 0 {
		ui.Text(T("暂无永久信任的工具组；风险调用时可在弹窗里选择「总是允许」。")).
			Style(style.FontSize(11), style.TextColor(style.Palette.TextMuted), style.Padding(10, 8), style.Background(style.Palette.Surface), style.Radius(6))
		return
	}
	ui.Column().Style(style.BorderWidth(1), style.BorderColor(style.Palette.Border), style.Radius(7)).Children(func() {
		for _, g := range a.prefs.MCPAlwaysGroups {
			g := g
			last := g == a.prefs.MCPAlwaysGroups[len(a.prefs.MCPAlwaysGroups)-1]
			row := ui.Row().Style(style.Height(32), style.Padding(0, 10), style.Gap(8), style.Align(style.Center), style.Hover(style.Background(style.Palette.Surface)))
			if !last {
				row = row.Style(style.BorderWidth(0, 0, 1, 0)).Style(style.BorderColor(style.Palette.Border))
			}
			row.Children(func() {
				ui.Text(g).Style(style.Font("monospace"), style.FontSize(11.5), style.Width(120), style.NoShrink(true))
				ui.Text(T("风险操作不再确认")).Style(style.FontSize(11), style.TextColor(style.Palette.TextMuted), style.Grow(1), style.SingleLine(true))
				ui.Button(T("移除")).Label(T("移除信任 ")+g).Style(style.Height(24), style.NoShrink(true)).OnClick(func() {
					// Delete by value, not by the index the row was built with:
					// the closure outlives a rebuild and a stale index removed
					// the wrong row.
					a.prefs.MCPAlwaysGroups = sliceWithout(a.prefs.MCPAlwaysGroups, g)
					a.mcpSave()
					a.bumpMCPPanel()
				})
			})
		}
	})
	mcpHint(T("这些组的风险操作不再弹窗确认；其余组每次调用都会询问。"))
}

func (a *app) mcpAllowGroup() {
	if len(a.collections) == 0 {
		ui.Text(T("还没有打开的集合。")).Style(style.FontSize(11), style.TextColor(style.Palette.TextMuted), style.Padding(10, 8))
		return
	}
	// 无外框的字段列表：复选框、集合名、只读开关与请求数各占固定列，行间不画
	// 线也能对齐；底部留出间隔再放说明文案。
	ui.Column().Style(style.Gap(2)).Children(func() {
		for i, col := range a.collections {
			col := col
			on := a.mcpRootAllowed(col)
			row := ui.Row().Style(style.Height(32), style.Padding(0, 2), style.Gap(8), style.Align(style.Center), style.Hover(style.Background(style.Palette.Surface)))
			row.Children(func() {
				a.ensureForms().checkbox("mcp-root-allow:"+collectionKey(col), on, "", func(v bool) {
					a.mcpSetRootAllowed(col, v)
					a.bumpMCPPanel()
				}).Label(T("MCP 可见集合 ") + col.Name)
				ui.Textf("%d. %s", i+1, col.Name).Style(style.FontSize(12), style.Grow(1), style.MinWidth(0), style.SingleLine(true)).Tooltip(redact.Path(col.Dir))
				// 固定列宽：只读开关只在「可以写」的前提下有意义，未显示时也留出
				// 空槽，右侧请求数列才能逐行对齐。
				ui.Row().Style(style.Width(84), style.NoShrink(true), style.Align(style.Center)).Children(func() {
					if on && a.mcpWritable {
						ro := a.mcpCollectionReadOnly(col)
						a.ensureForms().checkbox("mcp-root-readonly:"+collectionKey(col), ro, T("只读"), func(v bool) {
							a.mcpSetRootReadOnly(col, v)
						}).Label(T("只读集合 ") + col.Name)
					}
				})
				ui.Row().Style(style.Width(56), style.NoShrink(true), style.Justify(style.End)).Children(func() {
					ui.Textf(T("%d 请求"), len(allRequests(col))).Style(style.FontSize(11), style.TextColor(style.Palette.TextMuted), style.NoShrink(true), style.SingleLine(true))
				})
			})
		}
	})
	mcpHint(T("只勾选需要的集合；未勾选的集合对 MCP 不可见。"))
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

func (a *app) mcpAuthGroup() {
	mcpRow(T("访问令牌"), func() {
		a.ensureForms().input("mcp-token", a.prefs.MCPToken, func(v string) { a.prefs.MCPToken = v }).
			Style(style.Font("monospace"), style.FontSize(11.5), style.Grow(1), style.MinWidth(0)).ReadOnly(true).Label(T("访问令牌"))
		ui.Button(T("重新生成")).Label(T("重新生成 MCP 令牌")).Style(style.Height(28)).OnClick(func() {
			token := a.newMCPToken()
			// The token field and the config example are built from the model,
			// so the new value has to be pushed into the field's signal and the
			// panel rebuilt; otherwise both kept showing the old token.
			a.ensureForms().strs.sync("mcp-token", token)
			// The listener was built with the old token: it has to come back up
			// with the new one, or every client breaks against a 401.
			a.mcpApply()
			a.setStatus(T("已重新生成令牌，请同步更新 AI 工具的配置"), false)
			a.bumpMCPPanel()
		})
	})
	ui.Spacer().Style(style.Height(7))
	mcpRow(T("浏览器来源"), func() {
		origins := strings.Join(a.prefs.MCPAllowOrigins, ", ")
		// Applying rides in the input's set callback, like the address field:
		// a real edit publishes the origins and rebuilds the listener; a
		// mirrored write (the form's own sync) does not call set.
		a.ensureForms().input("mcp-origins", origins, func(v string) {
			a.prefs.MCPAllowOrigins = splitList(v)
			a.mcpApply()
		}).Placeholder(T("留空表示拒绝一切浏览器来源")).
			Style(style.Font("monospace"), style.FontSize(11.5), style.Grow(1), style.MinWidth(0)).Label(T("浏览器来源"))
	})
	mcpHint(T("令牌用于外部 AI 工具鉴权；浏览器来源留空表示拒绝一切浏览器来源。"))
}

// mcpExampleGroup shows the whole client config, not a preview: the block is
// what a user copies by hand into their AI tool, and a cut mark made them open
// another window to read the url. The height comes from the text, so the card
// grows with the config instead of scrolling inside itself.
func (a *app) mcpExampleGroup() {
	ui.Box().Style(style.Width(style.Fill), style.Padding(8, 10), style.Background(style.Palette.Surface), style.Radius(7)).Children(func() {
		ui.Text(a.mcpClientConfig()).Style(style.Font("monospace"), style.FontSize(10)).Selectable()
	})
	mcpHint(T("配置 JSON 只保存集合白名单与写开关；Token 在 settings.json。"))
}

// mcpAuditActions is the audit card's header row: copy, export, clear.
func (a *app) mcpAuditActions() {
	ui.Button(T("复制")).Label(T("复制 MCP 审计")).Style(style.Height(24)).OnClick(func() {
		text := ""
		if a.mcpSrv != nil {
			text = a.mcpSrv.Audit.Export()
		}
		writeClipboard(text)
		a.setStatus(T("已复制 MCP 审计"), false)
	})
	ui.Button(T("导出")).Label(T("导出 MCP 审计到文件")).Style(style.Height(24)).OnClick(func() {
		path, err := a.exportMCPAudit()
		if err != nil {
			a.setStatus(T("导出审计失败：")+redact.Error(err), true)
		} else {
			a.setStatus(T("已导出审计：")+redact.Path(path), false)
		}
	})
	ui.Button(T("清空")).Label(T("清空 MCP 审计")).Style(style.Height(24)).OnClick(func() {
		if a.mcpSrv != nil {
			a.mcpSrv.Audit.Clear()
		}
		a.setStatus(T("已清空 MCP 审计"), false)
		a.bumpMCPAudit()
	})
}

// mcpAuditRow is one audit line: time, tool, risk, result and duration, with the
// risk and the result as coloured labels so a scan finds the failures.
func (a *app) mcpAuditRow(e mcp.AuditEntry, last bool) {
	c := ui.Current()
	t := ui.Untrack(c.Theme)
	row := ui.Row().Style(style.Height(32), style.Padding(0, 10), style.Gap(8), style.Align(style.Center), style.Hover(style.Background(style.Palette.Surface)))
	if !last {
		row = row.Style(style.BorderWidth(0, 0, 1, 0)).Style(style.BorderColor(style.Palette.Border))
	}
	row.Children(func() {
		ui.Text(e.Time.Format("15:04:05")).Style(style.Width(76), style.Font("monospace"), style.FontSize(11), style.TextColor(style.Palette.
			TextMuted), style.NoShrink(true))
		// The error rides in the tool cell's tooltip: the result column is a
		// status pill, and a long message there would push the duration out.
		tip := e.Tool
		if e.Error != "" {
			tip += "\n" + e.Error
		}
		ui.Text(e.Tool).Style(style.Grow(1), style.MinWidth(90), style.Font("monospace"), style.FontSize(11), style.SingleLine(true)).Tooltip(tip)
		ui.Row().Style(style.Width(46), style.NoShrink(true)).Children(func() {
			mcpPill(mcpRiskLabel(a.mcpToolGroup(e.Tool)), mcpRiskColor(t, a.mcpToolGroup(e.Tool)))
		})
		ui.Row().Style(style.Width(66), style.NoShrink(true)).Children(func() {
			label, col := mcpResultOf(e, t)
			mcpPill(label, col)
		})
		ui.Textf("%dms", e.DurationMs).Style(style.Width(46), style.Font("monospace"), style.FontSize(11), style.TextColor(style.Palette.
			TextMuted), style.NoShrink(true))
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

func mcpRiskColor(t *ui.Theme, group string) style.Color {
	if group == "write" || group == "send" {
		return t.Warning
	}
	return t.TextMuted
}

// mcpResultOf names an audit line's outcome: refused calls are told apart from
// failures, because a confirmation the user declined is not an error.
func mcpResultOf(e mcp.AuditEntry, t *ui.Theme) (string, style.Color) {
	if e.OK {
		return T("成功"), t.Success
	}
	lower := strings.ToLower(e.Error)
	if strings.Contains(lower, "拒绝") || strings.Contains(lower, "denied") || strings.Contains(lower, "declined") {
		return T("已拒绝"), t.Danger
	}
	return T("失败"), t.Danger
}

func (a *app) mcpAuditGroup(tall bool) {
	if a.mcpAuditLimit <= 0 {
		a.mcpAuditLimit = 20
	}
	ui.Row().Style(style.Gap(8), style.Align(style.Center)).Children(func() {
		f := a.ensureForms()
		f.input("mcp-audit-filter", a.mcpAuditFilter, func(v string) {
			a.mcpAuditFilter = v
			a.bumpMCPAudit()
		}).
			Placeholder(T("按工具名或错误过滤")).
			Style(style.FontSize(12), style.Grow(1), style.MinWidth(0)).Label(T("审计过滤"))
		limit := fmt.Sprintf(T("%d 条"), a.mcpAuditLimit)
		f.selectStr("mcp-audit-limit", limit, []string{T("20 条"), T("50 条"), T("100 条")}, func(v string) {
			switch v {
			case T("50 条"):
				a.mcpAuditLimit = 50
			case T("100 条"):
				a.mcpAuditLimit = 100
			default:
				a.mcpAuditLimit = 20
			}
			f.strs.sync("mcp-audit-limit", v)
			a.bumpMCPAudit()
		}).Style(style.Width(160), style.Height(appControlHeight)).Label(T("审计条数"))
		orderToggleButton(a.mcpAuditOrderSignal(), T("切换历史排序"), a.bumpMCPAudit)
	})
	ui.Spacer().Style(style.Height(7))
	// The count, the empty state and the rows all come from the log, which is
	// not a signal: the list follows the audit revision so a clear, a filter
	// keystroke or a new row limit shows up without reopening the panel.
	ui.DynamicOn(a.mcpAuditRevSignal().Get, func(int) {
		a.mcpAuditList(tall)
	})
}

// mcpAuditList renders the audit table for the current filter and limit.
func (a *app) mcpAuditList(tall bool) {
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
	if a.mcpAuditOrderSignal().Peek() == 1 {
		slices.Reverse(entries)
	}
	ui.Textf(T("显示 %d 条（参数中的 token/password/secret 已打码；文件超过 2 MB 自动轮转）"), len(entries)).
		Style(style.FontSize(11), style.TextColor(style.Palette.TextMuted))
	ui.Spacer().Style(style.Height(4))
	ui.Column().Style(style.BorderWidth(1), style.BorderColor(style.Palette.Border), style.Radius(7)).Children(func() {
		ui.Row().Style(style.Height(30), style.Padding(0, 10), style.Gap(8), style.Align(style.Center), style.Background(style.Palette.
			Surface), style.BorderColor(style.Palette.
			Border), style.BorderWidth(0, 0, 1, 0)).Children(func() {
			ui.Text(T("时间")).Style(style.Width(76), style.FontSize(11), style.TextColor(style.Palette.TextMuted), style.NoShrink(true))
			ui.Text(T("工具")).Style(style.Grow(1), style.MinWidth(90), style.FontSize(11), style.TextColor(style.Palette.TextMuted), style.SingleLine(true))
			ui.Text(T("风险")).Style(style.Width(46), style.FontSize(11), style.TextColor(style.Palette.TextMuted), style.NoShrink(true))
			ui.Text(T("结果")).Style(style.Width(66), style.FontSize(11), style.TextColor(style.Palette.TextMuted), style.NoShrink(true))
			ui.Text(T("耗时")).Style(style.Width(46), style.FontSize(11), style.TextColor(style.Palette.TextMuted), style.NoShrink(true))
		})
		if len(entries) == 0 {
			ui.Text(T("暂无记录。")).Style(style.FontSize(11), style.TextColor(style.Palette.TextMuted), style.Padding(10))
			return
		}
		tableH := float32(64) // two rows
		if tall {
			tableH = 96 // three rows
		}
		type auditItem struct {
			key   string
			entry mcp.AuditEntry
			last  bool
		}
		items := make([]auditItem, len(entries))
		for i, e := range entries {
			items[i] = auditItem{
				key:   fmt.Sprintf("%d|%s|%d|%d", e.Time.UnixNano(), e.Tool, e.DurationMs, i),
				entry: e,
				last:  i == len(entries)-1,
			}
		}
		list := ui.List(items, func(it auditItem) string { return it.key }, func(it auditItem, _ ui.ListRow) {
			a.mcpAuditRow(it.entry, it.last)
		})
		list.Style(style.Height(tableH), style.Width(style.Fill), style.Overflow(style.Scroll))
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

func (a *app) mcpConfirmDialog() {
	appModalAtClose(a.mcpConfirmOpen, appDialogWide, T("MCP 写操作确认"), func() {
		// X is a rejection: the waiting tool call must not hang on a closed dialog.
		a.answerMCPConfirm(false)
	}, func() {
		ui.Text(T("工具：") + a.mcpConfirmTool).Style(style.FontSize(12))
		ui.Text(a.mcpConfirmArgs).Style(style.FontSize(10.5), style.Font("monospace")).Selectable()
		group := a.mcpConfirmGroup
		if group == "" {
			group = a.mcpToolGroup(a.mcpConfirmTool)
		}
		// The seconds left are not shown: the deadline is a plain time field and
		// a number read when the dialog was built never moved, so it read as a
		// countdown that had stopped. A fixed sentence tells the user the same
		// thing without the lie.
		ui.Textf(T("工具组：%s · %d 秒内未确认将自动拒绝。"), group, mcpConfirmTimeoutSeconds).
			Style(style.FontSize(11), style.TextColor(style.Palette.TextMuted))
		ui.Text(T("「15 分钟」只在本会话有效；「始终允许」写入设置，可在上方移除。")).Style(style.FontSize(10.5), style.TextColor(style.Palette.TextMuted))
		ui.Row().Style(style.Gap(8), style.Justify(style.End)).Children(func() {
			controlButton(T("拒绝"), T("拒绝 MCP 写操作")).OnClick(func() {
				a.answerMCPConfirmWithScope(false, "")
			})
			controlButton(T("允许一次"), T("仅本次允许 MCP 写操作")).OnClick(func() {
				a.answerMCPConfirmWithScope(true, "once")
			})
			controlButton(T("15 分钟"), T("15 分钟内允许该工具组")).OnClick(func() {
				a.answerMCPConfirmWithScope(true, "15m")
			})
			controlPrimaryButton(T("始终允许"), T("始终允许该工具组")).OnClick(func() {
				a.answerMCPConfirmWithScope(true, "always")
			})
		})
	})
}

// mcpModal is the MCP panel's shell. It is wider than appModal's 720 because
// eight group cards cost two columns to stay on one screen, and appModal is
// shared with the dialogs that must stay narrow.
func mcpModal(open *ui.Signal[bool], body func()) {
	size := ui.Current().Size()
	ui.Dialog(open, func(panel ui.Element) {
		width := func() float32 { return dialogPanelWidth(900, size.Get().Width) }
		panel.Style(style.Width(width))
		panel.Style(style.MaxHeight(func() float32 {
			h := size.Get().Height
			if h <= 0 {
				return 860
			}
			return min(h*0.92, 860)
		}))
		ui.Column().Style(style.Gap(10)).Children(body)
	})
}
