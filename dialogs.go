package main

import (
	"fmt"
	"os"
	"strings"

	"api-doc-mygo/internal/iconbutton"

	"github.com/egoist/mygo"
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
func appModal(c *ui.Context, open *bool, body func()) {
	_, h := c.Size()
	ui.Modal(c, open, func() {
		col := ui.Column(c).Gap(10)
		if h > 0 {
			col = col.MaxHeight(h * 0.88)
		} else {
			col = col.MaxHeightPercent(88)
		}
		col.Children(body)
	}).Width(720)
}

func (a *app) dialogs(c *ui.Context) {
	a.envDialog(c)
	a.fieldMapDialog(c)
	a.docGenDialog(c)
	a.mockPanel(c)
	a.historyDialog(c)
	a.trashDialog(c)
	a.cookieDialog(c)
	a.transferDialog(c)
	a.runnerDialog(c)
	a.openCollectionDialog(c)
	a.saveAsDialog(c)
	a.newDocDialog(c)
	a.newFolderDialog(c)
	a.renameDialog(c)
	a.confirmDialog(c)
	a.paletteDialog(c)
	a.settingsDialog(c)
	a.mcpPanel(c)
	a.placeholderDialog(c)
	a.syncDialog(c)
	a.shareDialog(c)
	a.codeDialog(c)
	a.curlImportDialog(c)
	a.bulkEditDialog(c)
	a.findDialog(c)
	a.aboutDialog(c)
	a.shortcutsDialog(c)
}

// newFolderDialog creates a folder (and its folder.yml) from the tree menus.
func (a *app) newFolderDialog(c *ui.Context) {
	appModal(c, &a.newFolderOpen, func() {
		t := c.Theme()
		title := T("新建分组")
		if a.newFolderParent != "" {
			title = T("新建子分组：") + a.newFolderParent
		}
		ui.Text(c, title).Bold().FontSize(16)
		ui.Text(c, T("会创建目录并写入 folder.yml（info.name / type / seq）。")).FontSize(11).TextColor(t.TextMuted)
		in := ui.TextInput(c, &a.newFolderName).Placeholder(T("分组名")).Width(360).AutoFocus().Label(T("分组名"))
		if in.Submitted() {
			a.newFolderAt(a.newFolderParent)
		}
		ui.Row(c).Gap(8).Justify(ui.End).Children(func() {
			if ui.Button(c, T("取消")).Label(T("取消新建分组")).Clicked() {
				a.newFolderOpen = false
			}
			if ui.PrimaryButton(c, T("创建")).Label(T("确认新建分组")).Clicked() {
				a.newFolderAt(a.newFolderParent)
			}
		})
	})
}

// renameDialog renames the request or document picked from a tree row menu.
func (a *app) renameDialog(c *ui.Context) {
	appModal(c, &a.renameOpen, func() {
		t := c.Theme()
		title := T("重命名请求")
		if a.renameKind == "doc" {
			title = T("重命名文档")
		}
		ui.Text(c, title).Bold().FontSize(16)
		ui.Text(c, T("名称会同时改动文件名与内容里的 name。")).FontSize(11).TextColor(t.TextMuted)
		in := ui.TextInput(c, &a.renameName).Placeholder(T("新名称")).Width(360).AutoFocus().Label(T("新名称"))
		if in.Submitted() {
			a.applyRename()
		}
		ui.Row(c).Gap(8).Justify(ui.End).Children(func() {
			if ui.Button(c, T("取消")).Label(T("取消重命名")).Clicked() {
				a.renameOpen = false
			}
			if ui.PrimaryButton(c, T("重命名")).Label(T("确认重命名")).Clicked() {
				a.applyRename()
			}
		})
	})
}

// confirmDialog is the delete confirmation shared by requests and documents.
func (a *app) confirmDialog(c *ui.Context) {
	appModal(c, &a.confirmOpen, func() {
		t := c.Theme()
		ui.Text(c, a.confirmTitle).Bold().FontSize(16)
		ui.Text(c, a.confirmText).FontSize(12).TextColor(t.TextMuted)
		ui.Row(c).Gap(8).Justify(ui.End).Children(func() {
			action := a.confirmOK
			if action == "" {
				action = T("删除")
			}
			if ui.Button(c, T("取消")).Label(T("取消") + action).Clicked() {
				a.confirmOpen, a.confirmRun, a.confirmOK = false, nil, ""
			}
			if ui.PrimaryButton(c, action).Label(T("确认") + action).Clicked() {
				run := a.confirmRun
				a.confirmOpen, a.confirmRun, a.confirmOK = false, nil, ""
				if run != nil {
					run()
				}
			}
		})
	})
}

// paletteDialog is the top bar's search: requests, documents and commands in
// one list. Enter runs the first match; clicking a row runs it too.
func (a *app) paletteDialog(c *ui.Context) {
	appModal(c, &a.paletteOpen, func() {
		t := c.Theme()
		ui.Text(c, T("命令")).Bold().FontSize(16)
		before := a.paletteQuery
		in := ui.TextInput(c, &a.paletteQuery).Placeholder(T("搜索请求、环境、命令")).Width(420).AutoFocus().Label(T("命令搜索"))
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
		ui.Scroll(c).MinHeight(120).MaxHeight(360).Children(func() {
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
		})
		ui.Row(c).Gap(8).AlignItems(ui.Center).Children(func() {
			ui.Text(c, T("↑↓ 选择 · Enter 执行 · Esc 关闭")).FontSize(11).TextColor(t.TextMuted).Grow(1)
			if ui.Button(c, T("关闭")).Label(T("关闭命令面板")).Clicked() {
				a.paletteOpen = false
			}
		})
	})
}

// settingsSectionLabels are the six areas, in the order a.settingsSection
// indexes them.
var settingsSectionLabels = []string{"外观", "网络", "本地", "同步", "MCP", "关于"}

// settingsNavIcons are the marks of the six navigation items, in the same order
// as settingsSectionLabels: the shapes the design draws, stroked in currentColor
// so they take the item's text color (accent text on the chosen chip).
var settingsNavIcons = []*ui.SVG{
	ui.MustParseSVG([]byte(`<svg viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="1.6" stroke-linecap="round" stroke-linejoin="round"><circle cx="12" cy="12" r="4"/><path d="M12 2v2M12 20v2M4.9 4.9l1.4 1.4M17.7 17.7l1.4 1.4M2 12h2M20 12h2M4.9 19.1l1.4-1.4M17.7 6.3l1.4-1.4"/></svg>`)),
	ui.MustParseSVG([]byte(`<svg viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="1.6" stroke-linecap="round" stroke-linejoin="round"><circle cx="12" cy="12" r="9"/><path d="M3 12h18M12 3c3 3 3 15 0 18M12 3c-3 3-3 15 0 18"/></svg>`)),
	ui.MustParseSVG([]byte(`<svg viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="1.6" stroke-linecap="round" stroke-linejoin="round"><rect x="3" y="4" width="18" height="16" rx="2"/><path d="M3 9h18M7 6.5h.01M10 6.5h.01"/></svg>`)),
	ui.MustParseSVG([]byte(`<svg viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="1.6" stroke-linecap="round" stroke-linejoin="round"><path d="M20 12a8 8 0 1 1-2.3-5.7M20 4v5h-5"/></svg>`)),
	ui.MustParseSVG([]byte(`<svg viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="1.6" stroke-linecap="round" stroke-linejoin="round"><rect x="3" y="5" width="18" height="14" rx="2"/><path d="M7 10h6M7 14h4"/></svg>`)),
	ui.MustParseSVG([]byte(`<svg viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="1.6" stroke-linecap="round" stroke-linejoin="round"><circle cx="12" cy="12" r="9"/><path d="M12 11v5M12 8h.01"/></svg>`)),
}

// iconGitHub is the mark in front of the repository row on the about page.
// mygo has no ui.SVG constructor: an icon is a parsed *ui.SVG drawn by ui.Icon,
// so the path is parsed once here instead of on every frame.
var iconGitHub = ui.MustParseSVG([]byte(`<svg viewBox="0 0 16 16"><path d="M8 0C3.58 0 0 3.58 0 8c0 3.54 2.29 6.53 5.47 7.59.4.07.55-.17.55-.38 0-.19-.01-.82-.01-1.49-2.01.37-2.53-.49-2.69-.94-.09-.23-.48-.94-.82-1.13-.28-.15-.68-.52-.01-.53.63-.01 1.08.58 1.23.82.72 1.21 1.87.87 2.33.66.07-.52.28-.87.51-1.07-1.78-.2-3.64-.89-3.64-3.95 0-.87.31-1.59.82-2.15-.08-.2-.36-1.02.08-2.12 0 0 .67-.21 2.2.82.64-.18 1.32-.27 2-.27s1.36.09 2 .27c1.53-1.04 2.2-.82 2.2-.82.44 1.1.16 1.92.08 2.12.51.56.82 1.27.82 2.15 0 3.07-1.87 3.75-3.65 3.95.29.25.54.73.54 1.48 0 1.07-.01 1.93-.01 2.2 0 .21.15.46.55.38A8.01 8.01 0 0 0 16 8c0-4.42-3.58-8-8-8z"/></svg>`))

// settingsDialog is the six-area shell: appearance, network, local, sync,
// MCP and about. Every preference the desktop client stores is reachable here.
//
// It is its own window, not appModal's: the design draws the settings dialog as
// a 960x760 landscape window with a 46 DIP title band, a 148 DIP navigation, a
// 54 DIP footer and a content area padded 16/20. appModal's 720 width is shared
// by every other dialog, and at 720 the same content reads as a tall strip.
//
// Three bands: a title alone (no rule, no close cross — ui.Modal owns
// dismissal), a body of a flat navigation column whose chosen item is the
// accent, a hairline, and the scrolling section, then a footer of just the two
// actions.
func (a *app) settingsDialog(c *ui.Context) {
	// The design measures this window's frame in the window's own DIPs. mygo
	// scales everything in the view by the app's content zoom, so the frame is
	// asked for in layout units — design size over the zoom — and lands on the
	// design's 960x760, 148 navigation and 16/20 padding at any zoom. The
	// section content is left unscaled, so the zoom still enlarges what the
	// reader reads.
	frame := func(v float32) float32 {
		if a.zoom <= 0 {
			return v
		}
		return v / a.zoom
	}
	ui.Modal(c, &a.settingsOpen, func() {
		t := c.Theme()
		// Title band with the "设置" heading centred across it.
		ui.Row(c).Height(frame(appSettingsTitleBar)).AlignItems(ui.Center).Children(func() {
			ui.Text(c, T("设置")).Bold().FontSize(appSettingsTitleSize)
		})
		ui.Row(c).Grow(1).MinHeight(0).AlignItems(ui.Stretch).Children(func() {
			// 148 DIP navigation: no background of its own, the chosen item is a
			// solid accent chip, and a hairline separates it from the content.
			ui.Column(c).Width(frame(148)).Padding(0, frame(8)).Gap(2).Children(func() {
				for i, label := range settingsSectionLabels {
					i, label := i, label
					// Left aligned, not the base's centered text: a menu reads
					// as a list.
					b := ui.ButtonBase(c).Label(T("设置分区：")+T(label)).Height(appControlHeight).
						Padding(0, frame(8)).Radius(appControlRadius).Gap(8).Justify(ui.Start)
					sel := a.settingsSection == i
					if sel {
						b.Background(t.Accent)
					}
					b.Children(func() {
						col := t.Text
						if sel {
							col = t.AccentText
						}
						ui.Icon(c, settingsNavIcons[i]).Size(frame(15), frame(15)).TextColor(col).Shrink(0)
						ui.Text(c, T(label)).FontSize(12.5).TextColor(col)
					})
					if b.Clicked() {
						a.settingsSection = i
					}
				}
			})
			ui.Box(c).Width(frame(1)).Background(t.Border)
			// The content is padded 16/20 and takes whatever the title band and
			// the footer leave — the panel now has no vertical padding and no
			// gaps, so those two bands are all it gives up. It is bounded rather
			// than given a height: with a bound the scroll cuts a section taller
			// than the window, while a height would stand a short section at the
			// top of a box sized by a formula.
			panelH := frame(760)
			if _, winH := c.Size(); winH > 0 {
				panelH = min(panelH, winH-t.Space(10))
			}
			bodyH := panelH - frame(appSettingsTitleBar) - frame(appSettingsFooter)
			scroll := ui.Scroll(c).Grow(1).MinWidth(0).MinHeight(0).Padding(frame(16), frame(20))
			if bodyH > 0 {
				scroll = scroll.MaxHeight(bodyH)
			}
			scroll.Children(func() {
				switch a.settingsSection {
				case 0:
					a.settingsAppearance(c)
				case 1:
					a.settingsNetwork(c)
				case 2:
					a.settingsLocal(c)
				case 3:
					a.settingsSync(c)
				case 4:
					a.settingsMCP(c)
				default:
					a.settingsAbout(c)
				}
			})
		})
		// 54 DIP footer: no rule, no status line, just the two actions.
		ui.Row(c).Height(frame(appSettingsFooter)).AlignItems(ui.Center).Justify(ui.End).Padding(0, frame(14)).Gap(8).Children(func() {
			if ui.Button(c, T("保存")).Label(T("保存设置")).Clicked() {
				a.saveSettings()
				if client, err := newHTTPClient(a.prefs); err == nil {
					a.client = client
				}
				a.setStatus(T("设置已保存"), false)
			}
			if ui.PrimaryButton(c, T("完成")).Label(T("关闭设置")).Clicked() {
				a.settingsOpen = false
			}
		})
	}).Width(frame(960)).Height(frame(760)).
		// The three bands are flush in the design: the title band, the body and
		// the footer each run edge to edge, with no gutter above or below and no
		// gap between them. mygo's modal pads 20 all round and spaces its
		// children 12; the horizontal 20 stays, because the content column is
		// measured from it, and the rest goes back to the bands.
		Padding(0, 20).Gap(0)
}

// settingsStack is a section's column: the page head and its groups, spaced the
// 14 DIP the design gives between them.
func settingsStack(c *ui.Context, body func()) {
	// 10 rather than 14: the title and footer bands grew, and the section has to
	// keep one screen at 1120x760. The tighter stack pays back ~12 DIP of that.
	ui.Column(c).Gap(10).Children(body)
}

// settingsPage is the section's head: a 16 DIP title over an 11.5 DIP muted
// subtitle, which is what tells the six areas apart at a glance.
func settingsPage(c *ui.Context, title, subtitle string) {
	t := c.Theme()
	ui.Column(c).Gap(2).Children(func() {
		ui.Text(c, title).FontSize(16).Bold()
		ui.Text(c, subtitle).FontSize(11.5).TextColor(t.TextMuted)
	})
}

// settingsGroupBg is the band behind a group title: the design's .group>h3 uses
// a pale blue-grey in the light theme and a deep one in the dark, so the band
// reads as a level rather than as a bright patch on a dark page. mygo has no
// token for it, which is why it is a function of the theme rather than a
// constant.
func settingsGroupBg(t *ui.Theme) ui.Color {
	if t.Dark {
		return ui.Hex("#242b3a")
	}
	return ui.Hex("#eef2f8")
}

// settingsGroup is one titled group: a pale band holding a 3x14 accent bar and
// a 14 DIP bold title, then the body 12 DIP below. The band is the level
// signal — a bare title with only the bar was rejected in the first round.
func settingsGroup(c *ui.Context, title string, body func()) {
	t := c.Theme()
	ui.Column(c).Gap(10).Children(func() {
		ui.Row(c).Gap(8).AlignItems(ui.Center).Padding(5, 10).Radius(appControlRadius).
			Background(settingsGroupBg(t)).Children(func() {
			ui.Box(c).Width(3).Height(14).Radius(2).Background(t.Accent)
			ui.Text(c, title).FontSize(14).Bold()
		})
		body()
	})
}

// settingsGrid lays two field columns side by side: mygo has no CSS grid, so two
// growing columns with MinWidth(0) stand in for it.
func settingsGrid(c *ui.Context, left, right func()) {
	ui.Row(c).Gap(18).AlignItems(ui.Start).Children(func() {
		ui.Column(c).Grow(1).MinWidth(0).Gap(10).Children(left)
		ui.Column(c).Grow(1).MinWidth(0).Gap(10).Children(right)
	})
}

// settingsField is one label and the control under it, 4 DIP apart. The label is
// small and muted so the values, not the labels, carry the page.
func settingsField(c *ui.Context, label string, ctl func()) {
	t := c.Theme()
	ui.Column(c).Gap(3).Children(func() {
		ui.Text(c, label).FontSize(11).TextColor(t.TextMuted)
		ctl()
	})
}

// settingsCheckRow puts check boxes side by side in one row: the design lists
// them two across, which is also what keeps the appearance section on one
// screen.
func settingsCheckRow(c *ui.Context, boxes ...func()) {
	ui.Row(c).Gap(10).Children(func() {
		for _, box := range boxes {
			ui.Column(c).Grow(1).MinWidth(0).Children(box)
		}
	})
}

// settingsNote is a muted help line under a group.
func settingsNote(c *ui.Context, s string) {
	ui.Text(c, s).FontSize(11).TextColor(c.Theme().TextMuted)
}

// settingsUnits puts a field's unit beside its stepper, as "20 秒" reads.
func settingsUnits(c *ui.Context, unit string) {
	if unit == "" {
		return
	}
	ui.Text(c, unit).FontSize(11).TextColor(c.Theme().TextMuted)
}

// settingsInfoRow is one key/value line of the about page: a 64 DIP muted key
// and whatever the value draws.
func settingsInfoRow(c *ui.Context, key string, value func()) {
	t := c.Theme()
	ui.Row(c).Gap(12).AlignItems(ui.Start).Children(func() {
		ui.Text(c, key).Width(64).Shrink(0).FontSize(11).TextColor(t.TextMuted)
		ui.Column(c).Grow(1).MinWidth(0).Children(value)
	})
}

func (a *app) settingsAppearance(c *ui.Context) {
	t := c.Theme()
	settingsStack(c, func() {
		settingsPage(c, T("外观"), T("语言、主题与显示比例"))

		settingsGroup(c, T("显示"), func() {
			settingsGrid(c, func() {
				settingsField(c, T("语言"), func() {
					lang := 0
					if uiLang == langEN {
						lang = 1
					}
					// Segmented is a selector, not an input: its selected state is the
					// contrast between the t.Surface track and the white selected chip.
					// Whitening the whole track makes both #ffffff and hides the choice.
					if ui.Segmented(c, &lang, "中文", "English").Label(T("语言")).Height(appControlHeight).FontSize(12).FillWidth().Changed() {
						if lang == 1 {
							a.setLanguage(langEN)
						} else {
							a.setLanguage(langZH)
						}
					}
				})
				settingsField(c, T("界面缩放"), func() {
					zoom := zoomLabel(a.zoom)
					ui.Select(c, &zoom, zoomLabels).Height(appControlHeight).FontSize(12).Background(t.Background).FillWidth().Label(T("界面缩放"))
					if zoom != zoomLabel(a.zoom) {
						a.zoom = zoomValue(zoom)
						a.remember()
						c.SetZoom(a.zoom)
					}
				})
			}, func() {
				settingsField(c, T("外观"), func() {
					mode := themeIndex(a.themeSource)
					if ui.Segmented(c, &mode, T("跟随系统"), T("浅色"), T("深色")).Label(T("外观")).Height(appControlHeight).FontSize(12).FillWidth().Changed() {
						a.applyThemeIndex(mode)
					}
				})
			})
		})

		settingsGroup(c, T("分栏与窗口"), func() {
			// The number takes a row of its own and the three switches the next:
			// side by side they read as one field beside two boxes, which is not
			// the group the design shows. The switches get no band or border —
			// the pale band belongs to the group title alone.
			settingsField(c, T("文档分屏比例"), func() {
				ui.Row(c).Gap(6).AlignItems(ui.Center).Children(func() {
					docSplit := float64(a.prefs.DocSplit)
					if ui.NumberInput(c, &docSplit, 10, 90, 1).Height(appControlHeight).FontSize(12).Label(T("文档分屏比例")).Changed() {
						a.prefs.DocSplit = float32(docSplit)
						if tb := a.activeTab(); tb != nil && tb.isDoc() {
							a.docSplits[tb.Doc.ID] = float32(docSplit)
							if tb.Md != nil {
								tb.Md.splitPercent = float32(docSplit)
							}
						}
					}
					settingsUnits(c, "%")
				})
			})
			settingsCheckRow(c,
				func() { ui.Checkbox(c, &a.prefs.StartWindowed, T("启动时窗口化")) },
				func() { ui.Checkbox(c, &a.prefs.CloseToTray, T("关闭到托盘")) },
				func() { ui.Checkbox(c, &a.lineNumbers, T("编辑器行号")) })
		})

		settingsGroup(c, T("文档与响应"), func() {
			// NumberInput is three independently bordered children in mygo, so it
			// is ~3 DIP taller than a Select and cannot be evened out by Height or
			// FontSize (verified). Keep the two-column grid but put the stepper in
			// the *second* row beside the muted status line rather than the first
			// row beside a drop-down: with no white input as a same-row reference
			// the height difference stops reading as a misalignment, and the page
			// keeps its height so nothing is pushed below the fold. Spec §3.6, A.
			settingsGrid(c, func() {
				settingsField(c, T("Markdown 默认模式"), func() {
					mdMode := a.prefs.MdEditorMode
					if mdMode == "" {
						mdMode = "rich"
					}
					ui.Select(c, &mdMode, []string{"rich", "source", "preview", "split"}).Height(appControlHeight).FontSize(12).Background(t.Background).FillWidth().Label(T("Markdown 默认模式"))
					if mdMode != a.prefs.MdEditorMode {
						a.prefs.MdEditorMode = mdMode
						mdDefaultMode = mdModeFromName(mdMode)
					}
				})
				settingsField(c, T("响应读取上限"), func() {
					ui.Row(c).Gap(6).AlignItems(ui.Center).Children(func() {
						capMiB := float64(a.prefs.MaxResponseMB())
						if ui.NumberInput(c, &capMiB, 1, 200, 1).Height(appControlHeight).FontSize(12).Label(T("响应读取上限")).Changed() {
							a.prefs.MaxResponseMiB = int(capMiB)
							setMaxResponseMiB(a.prefs.MaxResponseMiB)
						}
						settingsUnits(c, "MB")
					})
				})
			}, func() {
				settingsField(c, T("PDF 导出字体（.ttf）"), func() {
					ui.TextInput(c, &a.prefs.PDFFont).Placeholder(T("留空自动查找系统中文字体")).Height(appControlHeight).FontSize(12).Background(t.Background).FillWidth().Label(T("PDF 导出字体（.ttf）"))
				})
				if font, ferr := findPDFFont(a.prefs.PDFFont); ferr == nil {
					ui.Text(c, Tf("当前字体：%s", font)).FontSize(11).TextColor(t.TextMuted).Selectable()
				} else {
					ui.Text(c, ferr.Error()).FontSize(11).TextColor(t.Danger)
				}
			})
		})
	})
}

func (a *app) settingsNetwork(c *ui.Context) {
	t := c.Theme()
	settingsStack(c, func() {
		settingsPage(c, T("网络"), T("代理、超时与客户端证书"))

		settingsGroup(c, T("连接"), func() {
			settingsGrid(c, func() {
				settingsField(c, T("默认超时"), func() {
					ui.Row(c).Gap(6).AlignItems(ui.Center).Children(func() {
						timeout := float64(a.prefs.TimeoutSec)
						if ui.NumberInput(c, &timeout, 0, 300, 1).Height(appControlHeight).FontSize(12).Label(T("默认超时")).Changed() {
							a.prefs.TimeoutSec = int(timeout)
						}
						settingsUnits(c, T("秒"))
					})
				})
			}, func() {
				settingsField(c, T("代理"), func() {
					ui.TextInput(c, &a.prefs.Proxy).Placeholder("http://127.0.0.1:7890").Height(appControlHeight).FontSize(12).Background(t.Background).FillWidth().Label(T("代理"))
				})
			})
		})

		settingsGroup(c, T("mTLS 与请求行为"), func() {
			settingsGrid(c, func() {
				settingsField(c, T("mTLS 证书"), func() {
					ui.TextInput(c, &a.prefs.ClientCert).Placeholder(T("客户端证书路径")).Height(appControlHeight).FontSize(12).Background(t.Background).FillWidth().Label(T("mTLS 证书"))
				})
			}, func() {
				settingsField(c, T("mTLS 私钥"), func() {
					ui.TextInput(c, &a.prefs.ClientKey).Placeholder(T("客户端私钥路径")).Height(appControlHeight).FontSize(12).Background(t.Background).FillWidth().Label(T("mTLS 私钥"))
				})
			})
			settingsGrid(c, func() {
				ui.Checkbox(c, &a.prefs.NoFollowRedirects, T("不跟随重定向"))
				ui.Checkbox(c, &a.prefs.NoCookiePersist, T("不持久化 Cookie"))
			}, func() {
				ui.Checkbox(c, &a.prefs.InsecureSSL, T("忽略证书校验"))
				ui.Checkbox(c, &a.prefs.NoSealSecrets, T("不加密敏感值"))
			})
			settingsNote(c, T("修改后点「保存」，新的发送任务会使用新的客户端。"))
		})
	})
}

func (a *app) settingsLocal(c *ui.Context) {
	t := c.Theme()
	settingsStack(c, func() {
		settingsPage(c, T("本地"), T("自动保存、集合与 Mock 服务"))

		settingsGroup(c, T("保存与集合"), func() {
			settingsGrid(c, func() {
				settingsField(c, T("自动保存"), func() {
					ui.Row(c).Gap(8).AlignItems(ui.Center).Children(func() {
						// The stored flag is the negative one, so the switch and
						// the hint both say what turning it on turns off: an
						// inverted local copy would make the switch disagree with
						// the word beside it.
						ui.Switch(c, &a.prefs.NoAutoSave).Label(T("关闭自动保存"))
						ui.Text(c, T("关闭自动保存")).FontSize(11).TextColor(t.TextMuted)
					})
				})
				settingsField(c, T("默认集合根"), func() {
					ui.TextInput(c, &a.prefs.CollectionRoot).Placeholder(T("新建集合默认根目录")).Height(appControlHeight).FontSize(12).Background(t.Background).FillWidth().Label(T("默认集合根"))
				})
			}, func() {
				settingsField(c, T("自动保存间隔"), func() {
					ui.Row(c).Gap(6).AlignItems(ui.Center).Children(func() {
						autoSave := float64(a.prefs.AutoSaveSec)
						if ui.NumberInput(c, &autoSave, 1, 600, 1).Height(appControlHeight).FontSize(12).Label(T("自动保存间隔")).Changed() {
							a.prefs.AutoSaveSec = int(autoSave)
						}
						settingsUnits(c, T("秒"))
					})
				})
				settingsField(c, T("集合排序模式"), func() {
					sortMode := float64(a.prefs.SortMode)
					if ui.NumberInput(c, &sortMode, 0, 5, 1).Height(appControlHeight).FontSize(12).Label(T("集合排序模式")).Changed() {
						a.prefs.SortMode = int(sortMode)
					}
				})
			})
		})

		settingsGroup(c, T("Mock 服务"), func() {
			settingsGrid(c, func() {
				settingsField(c, T("Mock 开关"), func() {
					ui.Row(c).Gap(8).AlignItems(ui.Center).Children(func() {
						ui.Switch(c, &a.prefs.MockEnabled).Label(T("启动 Mock"))
						ui.Text(c, T("启动 Mock")).FontSize(11).TextColor(t.TextMuted)
					})
				})
			}, func() {
				settingsField(c, T("Mock 地址"), func() {
					ui.TextInput(c, &a.prefs.MockAddr).Placeholder("127.0.0.1:2027").Height(appControlHeight).FontSize(12).Background(t.Background).FillWidth().Label(T("Mock 地址"))
				})
			})
			ui.Row(c).Gap(8).Children(func() {
				mock := T("启动 Mock")
				if a.mockOn {
					mock = T("停止 Mock")
				}
				if ui.Button(c, mock).Label(mock).Clicked() {
					a.toggleMock()
				}
				tray := T("托盘：关")
				if a.tray != nil {
					tray = T("托盘：开")
				}
				if ui.Button(c, tray).Label(T("切换托盘")).Clicked() {
					a.toggleTray()
				}
				if ui.Button(c, T("快捷键")).Label(T("快捷键")).Clicked() {
					a.settingsOpen = false
					a.shortcutsOpen = true
				}
			})
			ui.Textf(c, T("最近集合：%d 个 · 环境覆盖：%d 个 · Mock 目录：%d 个"),
				len(a.prefs.RecentCollections), len(a.prefs.Envs), len(a.prefs.MockDirs)).FontSize(11).TextColor(t.TextMuted)
		})
	})
}

func (a *app) settingsSync(c *ui.Context) {
	t := c.Theme()
	settingsStack(c, func() {
		settingsPage(c, T("同步"), T("仓库、集合路径与索引"))

		settingsGroup(c, T("仓库与集合"), func() {
			// Paths get the whole width: half of it only shows a prefix of them.
			settingsField(c, T("更新/同步仓库"), func() {
				ui.TextInput(c, &a.prefs.UpdateRepo).Placeholder("https://github.com/owner/repo").Height(appControlHeight).FontSize(12).Background(t.Background).FillWidth().Label(T("更新/同步仓库"))
			})
			settingsGrid(c, func() {
				settingsField(c, T("上次集合"), func() {
					ui.TextInput(c, &a.prefs.LastCollection).Placeholder(T("上次打开的集合")).Height(appControlHeight).FontSize(12).Background(t.Background).FillWidth().Label(T("上次集合"))
				})
			}, func() {
				settingsField(c, T("活动集合序号"), func() {
					active := float64(a.prefs.ActiveCollection)
					if ui.NumberInput(c, &active, 0, 20, 1).Height(appControlHeight).FontSize(12).Label(T("活动集合序号")).Changed() {
						a.prefs.ActiveCollection = int(active)
					}
				})
			})
			settingsField(c, T("最近集合"), func() {
				recent := strings.Join(a.prefs.RecentCollections, "; ")
				if ui.TextInput(c, &recent).Placeholder(T("集合路径，分号分隔")).Height(appControlHeight).FontSize(12).Background(t.Background).FillWidth().Label(T("最近集合")).Changed() {
					a.prefs.RecentCollections = splitList(recent)
				}
			})
		})

		settingsGroup(c, T("绑定状态"), func() {
			col := a.currentCollection()
			if col != nil && col.Dir != "" {
				b := col.Binding
				if b.isBound() {
					ui.Textf(c, T("当前根已绑定：项目 %d · %s（%s）"), b.ProjectID, b.modeLabel(), b.ServerURL).FontSize(11).TextColor(t.TextMuted)
				} else {
					ui.Text(c, T("当前根未绑定同步项目。")).FontSize(11).TextColor(t.TextMuted)
				}
				ui.Row(c).Gap(8).Children(func() {
					if ui.Button(c, T("打开同步面板")).Label(T("打开同步面板")).Clicked() {
						a.settingsOpen = false
						a.syncOpen = true
					}
					if ui.Button(c, T("重建索引")).Label(T("重建索引")).Clicked() {
						a.rebuildIndex(col)
					}
				})
			}
			settingsNote(c, T("同步面板也在状态栏「同步状态」；绑定信息写在各集合目录的 .sync.json。"))
		})
	})
}

func (a *app) settingsMCP(c *ui.Context) {
	t := c.Theme()
	settingsStack(c, func() {
		settingsPage(c, "MCP", T("服务开关、访问控制与工具过滤"))

		settingsGroup(c, T("服务"), func() {
			settingsGrid(c, func() {
				settingsField(c, T("启用 MCP"), func() {
					ui.Row(c).Gap(8).AlignItems(ui.Center).Children(func() {
						ui.Switch(c, &a.prefs.MCPEnabled).Label(T("启用 MCP"))
						ui.Text(c, T("启用本地工具服务")).FontSize(11).TextColor(t.TextMuted)
					})
				})
			}, func() {
				settingsField(c, T("MCP 地址"), func() {
					ui.TextInput(c, &a.prefs.MCPAddr).Placeholder("127.0.0.1:3010").Height(appControlHeight).FontSize(12).Background(t.Background).FillWidth().Label(T("MCP 地址"))
				})
			})
			settingsGrid(c, func() {
				ui.Checkbox(c, &a.prefs.MCPReadOnly, T("只读模式"))
			}, func() {
				ui.Checkbox(c, &a.prefs.MCPConsentDisabled, T("关闭授权确认"))
			})
		})

		settingsGroup(c, T("令牌与访问"), func() {
			settingsGrid(c, func() {
				settingsField(c, T("MCP 令牌"), func() {
					ui.TextInput(c, &a.prefs.MCPToken).Placeholder(T("访问令牌")).Height(appControlHeight).FontSize(12).Background(t.Background).FillWidth().Label(T("MCP 令牌"))
				})
				settingsField(c, T("MCP 分组"), func() {
					groups := strings.Join(a.prefs.MCPGroups, ", ")
					if ui.TextInput(c, &groups).Placeholder(T("工具分组，逗号分隔")).Height(appControlHeight).FontSize(12).Background(t.Background).FillWidth().Label(T("MCP 分组")).Changed() {
						a.prefs.MCPGroups = splitList(groups)
					}
				})
			}, func() {
				settingsField(c, T("MCP 允许来源"), func() {
					origins := strings.Join(a.prefs.MCPAllowOrigins, ", ")
					if ui.TextInput(c, &origins).Placeholder(T("允许来源，逗号分隔")).Height(appControlHeight).FontSize(12).Background(t.Background).FillWidth().Label(T("MCP 允许来源")).Changed() {
						a.prefs.MCPAllowOrigins = splitList(origins)
					}
				})
				settingsField(c, T("MCP 允许工具"), func() {
					allow := strings.Join(a.prefs.MCPAllow, ", ")
					if ui.TextInput(c, &allow).Placeholder(T("允许工具，逗号分隔")).Height(appControlHeight).FontSize(12).Background(t.Background).FillWidth().Label(T("MCP 允许工具")).Changed() {
						a.prefs.MCPAllow = splitList(allow)
					}
				})
			})
		})
		settingsNote(c, T("工具服务本体在 O 系列接入；这里先保存设置。"))
	})
}

func (a *app) settingsAbout(c *ui.Context) {
	t := c.Theme()
	settingsStack(c, func() {
		settingsPage(c, T("关于"), T("版本、许可与配置位置"))

		ui.Row(c).Gap(12).AlignItems(ui.Center).Padding(12, 14).Radius(appCardRadius).
			Background(t.Surface).Children(func() {
			ui.Box(c).Size(40, 40).Radius(appControlRadius).Background(t.Accent).Center().Children(func() {
				ui.Text(c, "AD").FontSize(14).Bold().TextColor(t.AccentText)
			})
			ui.Column(c).Gap(2).Children(func() {
				ui.Text(c, "api-doc-mygo "+appVersion).FontSize(15).Bold()
				ui.Text(c, T("轻量的 API 文档与请求测试桌面客户端。")).FontSize(11).TextColor(t.TextMuted)
			})
		})

		settingsGroup(c, T("信息"), func() {
			settingsInfoRow(c, T("仓库"), func() {
				ui.Row(c).Gap(6).AlignItems(ui.Center).Children(func() {
					ui.Icon(c, iconGitHub).FontSize(13).TextColor(t.TextMuted).Shrink(0)
					ui.Text(c, "https://github.com/owner/api-doc-go").FontSize(11).Selectable()
				})
			})
			settingsInfoRow(c, T("许可"), func() {
				ui.Text(c, T("THIRD_PARTY_NOTICES.md（第三方依赖、资源与发布许可）")).FontSize(11).Selectable()
			})
			settingsInfoRow(c, T("配置"), func() {
				ui.Text(c, "~/.config/api-doc-mygo/settings.json").FontSize(11).TextColor(t.TextMuted).Selectable()
			})
			ui.Row(c).Gap(8).Children(func() {
				if ui.Button(c, T("检查更新")).Label(T("检查更新")).Clicked() {
					a.checkUpdates()
				}
			})
			if a.aboutStatus != "" {
				ui.Text(c, a.aboutStatus).FontSize(11).TextColor(t.TextMuted)
			}
		})
	})
}

func splitList(s string) []string {
	parts := strings.FieldsFunc(s, func(r rune) bool { return r == ',' || r == ';' || r == '\n' })
	out := make([]string, 0, len(parts))
	for _, p := range parts {
		if p = strings.TrimSpace(p); p != "" {
			out = append(out, p)
		}
	}
	return out
}

func (a *app) placeholderDialog(c *ui.Context) {
	appModal(c, &a.placeholderOpen, func() {
		t := c.Theme()
		ui.Text(c, a.placeholderTitle).Bold().FontSize(16)
		ui.Text(c, a.placeholderBody).FontSize(12).TextColor(t.TextMuted)
		ui.Row(c).Gap(8).Justify(ui.End).Children(func() {
			if ui.PrimaryButton(c, T("知道了")).Label(T("关闭占位面板")).Clicked() {
				a.placeholderOpen = false
			}
		})
	})
}

// The environment manager is the one dialog wider than appModal's 720: it sets a
// list of environments beside a five-column table of their variables, and that
// pair does not fit in 720. appModal is shared with the other dialogs, so this
// shell asks for its own width rather than widening all of them.
func envModal(c *ui.Context, open *bool, body func()) {
	_, h := c.Size()
	m := ui.Modal(c, open, func() {
		ui.Column(c).Gap(0).Children(body)
	}).Width(envDesignWidth)
	if h > 0 {
		m = m.MaxHeight(min(h*0.88, envDesignMaxHeight))
	}
	// The bands run edge to edge, as the design draws them: the list starts at
	// the dialog's side, and the title bar's rule and the footer's meet it. Each
	// band brings its own 18 DIP inset, as the design's rows do.
	m.Padding(0, 0).Gap(0)
}

const (
	envDesignWidth     float32 = 900
	envDesignHeight    float32 = 442 // 48 title + 342 body + 52 footer, as drawn
	envDesignMaxHeight float32 = 460
	envTitleHeight     float32 = 48
	envFooterHeight    float32 = 52
	envListWidth       float32 = 196
	envRowHeight       float32 = 34
	envHeadHeight      float32 = 30
	// The tail of a variable row: the two sort buttons and the delete cross.
	// They keep their room while hidden, so the columns do not shift under the
	// pointer as it crosses a row.
	envTailWidth float32 = 70
)

// envIconTrash marks an environment's delete button. It is parsed once, as the
// other inline icons of this app are.
var envIconTrash = ui.MustParseSVG([]byte(`<svg viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="1.8" stroke-linecap="round" stroke-linejoin="round"><path d="M4 7h16"/><path d="M9 7V5a1 1 0 0 1 1-1h4a1 1 0 0 1 1 1v2"/><path d="M6 7l1 12a2 2 0 0 0 2 2h6a2 2 0 0 0 2-2l1-12"/><path d="M10 11v6M14 11v6"/></svg>`))

func (a *app) envDialog(c *ui.Context) {
	envModal(c, &a.envOpen, func() {
		t := c.Theme()
		col := a.currentCollection()
		if col == nil {
			ui.Text(c, T("请先打开集合。")).TextColor(t.TextMuted)
			return
		}
		if a.envNames[col.Name] == "" && len(col.EnvOrder) > 0 {
			a.envNames[col.Name] = col.EnvOrder[0]
		}
		// A definite body height: the title bar and the footer keep their
		// places, and a long list or a long table scrolls inside rather than
		// pushing the footer past the window.
		panelH := envDesignHeight
		if _, winH := c.Size(); winH > 0 {
			panelH = min(panelH, winH*0.88)
		}
		bodyH := max(panelH-envTitleHeight-envFooterHeight, 180)
		a.envHeader(c)
		ui.Row(c).Height(bodyH).MinHeight(0).AlignItems(ui.Stretch).Children(func() {
			a.envList(c, col)
			a.envPane(c, col)
		})
		a.envFooter(c, col)
	})
}

// envHeader is the 48 DIP title bar: the title alone and the close cross. The
// title grows: its width is the content width, which is how the geometry check
// measures that the dialog is wide enough for two columns.
func (a *app) envHeader(c *ui.Context) {
	t := c.Theme()
	ui.Row(c).Height(envTitleHeight).Padding(0, 18).Gap(8).AlignItems(ui.Center).
		BorderWidth(0, 0, 1, 0).BorderColor(t.Border).Children(func() {
		ui.Text(c, T("环境变量")).FontSize(14.5).Bold().Grow(1)
		// Flat, as the design draws it: a cross in the corner, not a second
		// button competing with the footer.
		if iconbutton.Button(c, iconClose, T("关闭环境变量")).Width(24).Height(24).
			Background(ui.Transparent).Border(0, ui.Transparent).Clicked() {
			a.envOpen = false
		}
	})
}

// envList is the 196 DIP column of environments. The chosen one is the only
// tinted row: the accent at 12% says where the table on the right reads from.
func (a *app) envList(c *ui.Context, col *collection) {
	t := c.Theme()
	cur := a.envNames[col.Name]
	ui.Column(c).Width(envListWidth).Padding(10, 8).Gap(2).MinHeight(0).
		BorderWidth(0, 0, 0, 1).BorderColor(t.Border).Children(func() {
		ui.Scroll(c).Grow(1).MinHeight(0).Children(func() {
			for _, name := range col.EnvOrder {
				name := name
				sel := name == cur
				// Stretch, not Center: the button inside is as tall as the row, so
				// the whole row is one target, not a band of text with gaps above
				// and below it.
				row := ui.Row(c).Height(envRowHeight).Padding(0, 8).Gap(6).Radius(6).
					AlignItems(ui.Stretch)
				switch {
				case sel:
					row.Background(t.Accent.Alpha(0.12))
				case row.Hovered():
					row.Background(t.Surface)
				}
				row.Children(func() {
					// The row's name is the button's label, not its child text:
					// MyGo folds a button's texts into its name, and assistive
					// technology is told "环境：dev", which is how the list is
					// found.
					b := ui.ButtonBase(c).Label(T("环境：") + name).Grow(1).Justify(ui.Start).Gap(6)
					b.Children(func() {
						c2 := t.Text
						if sel {
							c2 = t.Accent
						}
						txt := ui.Text(c, name).FontSize(12.5).SingleLine().Grow(1).TextColor(c2).Tooltip(name)
						if sel {
							txt.Bold()
						}
					})
					if b.Clicked() {
						a.envNames[col.Name] = name
						a.remember()
					}
					del := ui.ButtonBase(c).Label(T("删除环境 ") + name).Width(20).Height(20).Radius(5).
						Justify(ui.Center).AlignItems(ui.Center)
					del.Children(func() {
						c2 := t.TextMuted
						if del.Hovered() {
							c2 = t.Danger
						}
						ui.Icon(c, envIconTrash).FontSize(12).TextColor(c2)
					})
					if del.Clicked() {
						a.envDelete(col, name)
					}
				})
			}
			ui.Spacer(c).Height(6)
			if a.envNewOpen {
				in := ui.TextInput(c, &a.envNewName).Height(appControlHeight).FontSize(12).
					Placeholder(T("环境名，回车创建")).Label(T("新建环境"))
				in.Grow(1)
				if in.Submitted() {
					a.envCreate(col)
				}
			} else {
				b := ui.ButtonBase(c).Label(T("新建环境")).Height(32).Radius(6).Gap(5).
					Justify(ui.Center).BorderWidth(1).BorderColor(t.Border)
				b.Children(func() {
					ui.Text(c, T("+ 新建环境")).FontSize(12).TextColor(t.TextMuted)
				})
				if b.Clicked() {
					a.envNewOpen = true
					a.envNewName = ""
				}
			}
		})
	})
}

// envPane is the editing side: the name, where the secrets go, the table of
// variables and the read-only mirror of the collection's globals.
func (a *app) envPane(c *ui.Context, col *collection) {
	t := c.Theme()
	env := col.Envs[a.envNames[col.Name]]
	// One scroll for the pane, not one for the table: the design stacks the name,
	// the hint, the table, the add link and the globals from the top, and the
	// pane scrolls as a whole when a table grows past it. A scrolling table with
	// the link below it left the link floating at the bottom of the empty space.
	ui.Scroll(c).Grow(1).MinWidth(0).MinHeight(0).Children(func() {
		ui.Column(c).Grow(1).Padding(14, 18).Gap(10).Children(func() {
			if env == nil {
				ui.Text(c, T("这个集合还没有环境；可在左侧新建，或放 environments/dev.yml。")).
					FontSize(12).TextColor(t.TextMuted)
				a.envGlobals(c, col)
				return
			}
			ui.Row(c).Gap(10).AlignItems(ui.Center).Children(func() {
				ui.Text(c, T("环境名")).FontSize(11).TextColor(t.TextMuted).Shrink(0)
				ui.TextInput(c, &env.Name).Width(280).Height(appControlHeight).FontSize(12).
					Label(T("环境名"))
				ui.Spacer(c).Grow(1)
				ui.Checkbox(c, &a.envShowSecret, T("显示敏感值")).Label(T("显示敏感值"))
			})
			ui.Text(c, T("敏感值的明文保存在 environments/<环境>.secrets.yml（已加入 .gitignore）")).
				FontSize(11).TextColor(t.TextMuted)
			if env.SecretsErr != "" {
				ui.Text(c, T("敏感值解密失败：")+env.SecretsErr).FontSize(11).TextColor(t.Danger)
			}
			a.envVarTable(c, env)
			ui.Row(c).Children(func() {
				add := ui.ButtonBase(c).Label(T("添加变量")).Height(22).Padding(0, 4).Radius(5)
				add.Children(func() {
					ui.Text(c, T("添加变量")).FontSize(12).TextColor(t.Accent)
				})
				if add.Hovered() {
					add.Background(t.Accent.Alpha(0.12))
				}
				if add.Clicked() {
					env.Vars = append(env.Vars, KV{Enabled: true})
				}
			})
			a.envGlobals(c, col)
		})
	})
}

// envVarTable is the variable table: a header band and one row per variable,
// framed as one box. The inputs inside carry no border until the pointer is on
// their row, which is what makes it read as a table rather than as a column of
// fields.
func (a *app) envVarTable(c *ui.Context, env *environment) {
	t := c.Theme()
	ui.Column(c).Border(1, t.Border).Radius(10).Clip().Children(func() {
		ui.Row(c).Height(envHeadHeight).Padding(0, 10).Gap(8).AlignItems(ui.Center).
			Background(t.Surface).BorderWidth(0, 0, 1, 0).BorderColor(t.Border).Children(func() {
			envHeadCell(c, T("启用"), 46, false, ui.Center)
			envHeadCell(c, T("变量名"), 180, false, ui.Start)
			envHeadCell(c, T("值"), 0, true, ui.Start)
			envHeadCell(c, T("敏感值"), 64, false, ui.Center)
			ui.Row(c).Width(envTailWidth)
		})
		if len(env.Vars) == 0 {
			ui.Text(c, T("这个环境还没有变量")).FontSize(11).TextColor(t.TextMuted).Padding(14, 10)
			return
		}
		for i := range env.Vars {
			i := i
			a.envVarRow(c, env, i)
		}
	})
}

// envHeadCell is one column title of the table.
func envHeadCell(c *ui.Context, label string, w float32, grow bool, align ui.Align) {
	t := c.Theme()
	cell := ui.Row(c).Justify(align).AlignItems(ui.Center)
	if grow {
		cell = cell.Grow(1).MinWidth(0)
	} else {
		cell = cell.Width(w)
	}
	cell.Children(func() {
		ui.Text(c, label).FontSize(11).TextColor(t.TextMuted).SingleLine()
	})
}

// envVarRow is one variable. Its fields look like cells while the pointer is
// elsewhere, and the row's own controls (order, delete) show on hover only.
func (a *app) envVarRow(c *ui.Context, env *environment, i int) {
	t := c.Theme()
	v := &env.Vars[i]
	row := ui.Row(c).Height(envRowHeight).Padding(0, 10).Gap(8).AlignItems(ui.Center)
	if i < len(env.Vars)-1 {
		row = row.BorderWidth(0, 0, 1, 0).BorderColor(t.Border)
	}
	hovered := row.Hovered()
	if hovered {
		row.Background(t.Surface)
	}
	row.Children(func() {
		ui.Row(c).Width(46).Justify(ui.Center).Children(func() {
			ui.Checkbox(c, &v.Enabled, "").Label(fmt.Sprintf(T("环境变量启用 %d"), i+1))
		})
		envCellField(c, &v.Name, fmt.Sprintf(T("环境变量名 %d"), i+1), 180, t)
		if v.Secret && !a.envShowSecret {
			ui.Text(c, "••••••").Grow(1).FontSize(12).TextColor(t.TextMuted).
				Label(fmt.Sprintf(T("环境变量值 %d（已隐藏）"), i+1))
		} else {
			envCellField(c, &v.Value, fmt.Sprintf(T("环境变量值 %d"), i+1), 0, t)
		}
		ui.Row(c).Width(64).Justify(ui.Center).Children(func() {
			ui.Checkbox(c, &v.Secret, "").Label(fmt.Sprintf(T("环境变量敏感 %d"), i+1))
		})
		ui.Row(c).Width(envTailWidth).Gap(4).AlignItems(ui.Center).Justify(ui.End).Children(func() {
			// Ordering is not in the design, but it must not be lost: it shows
			// with the pointer on the row, beside the delete cross.
			if i > 0 {
				up := envRowAction(c, iconChevron, fmt.Sprintf(T("上移环境变量 %d"), i+1), hovered, -90)
				if up.Clicked() {
					env.Vars[i-1], env.Vars[i] = env.Vars[i], env.Vars[i-1]
				}
			} else {
				ui.Box(c).Width(20)
			}
			if i < len(env.Vars)-1 {
				down := envRowAction(c, iconChevron, fmt.Sprintf(T("下移环境变量 %d"), i+1), hovered, 90)
				if down.Clicked() {
					env.Vars[i], env.Vars[i+1] = env.Vars[i+1], env.Vars[i]
				}
			} else {
				ui.Box(c).Width(20)
			}
			del := envRowAction(c, iconClose, fmt.Sprintf(T("删除环境变量 %d"), i+1), hovered, 0)
			if del.Clicked() {
				envDeleteVar(env, i)
			}
		})
	})
}

// envCellField is one text cell of a variable row: the box shows only on the
// row's hover, and the input's own border takes over on focus.
// envCellField is one cell of the variable table. It is drawn as a field at
// rest, not only while the row is hovered: a table of borderless inputs reads
// as plain text, and nothing then says the values can be edited.
func envCellField(c *ui.Context, value *string, label string, w float32, t *ui.Theme) {
	in := ui.TextInput(c, value).Height(appControlHeight).FontSize(12).
		Background(t.Background).Border(1.5, t.Border).Label(label)
	if w > 0 {
		in.Width(w)
	} else {
		in.Grow(1).MinWidth(0)
	}
}

// envRowAction is a row's icon button. It keeps its room and its place in the
// assistive tree while hidden, and takes no press until the pointer is on the
// row, so the row itself stays one target.
func envRowAction(c *ui.Context, icon *ui.SVG, label string, hovered bool, rotate float32) ui.Element {
	t := c.Theme()
	// Both are set every frame: an element keeps the opacity it was given, so
	// clearing it only while hidden would leave it invisible once the pointer
	// arrived.
	opacity := float32(0)
	if hovered {
		opacity = 1
	}
	b := ui.ButtonBase(c).Label(label).Width(20).Height(20).Radius(5).
		Justify(ui.Center).AlignItems(ui.Center).Opacity(opacity).IgnoreInput(!hovered)
	b.Children(func() {
		c2 := t.TextMuted
		if b.Hovered() {
			c2 = t.Text
		}
		ic := ui.Icon(c, icon).FontSize(11).TextColor(c2)
		if rotate != 0 {
			ic.Rotate(rotate)
		}
	})
	return b
}

// envDeleteVar drops the variable at i, and the secret of that name with it. The
// index, not the name: a row just added has no name yet.
func envDeleteVar(env *environment, i int) {
	if i < 0 || i >= len(env.Vars) {
		return
	}
	if name := env.Vars[i].Name; name != "" {
		delete(env.Secrets, name)
	}
	env.Vars = append(env.Vars[:i], env.Vars[i+1:]...)
}

// envGlobals is the read-only mirror as one line: the design gives it a rule
// above and a small refresh button, not a block of its own.
func (a *app) envGlobals(c *ui.Context, col *collection) {
	t := c.Theme()
	ui.Row(c).Gap(8).AlignItems(ui.Center).Padding(9, 0, 0, 0).
		BorderWidth(1, 0, 0, 0).BorderColor(t.Border).Children(func() {
		ui.Text(c, T("全局变量")).FontSize(11).Bold().Shrink(0)
		ui.Textf(c, T("来自集合根目录 globals.yml，共 %d 条；优先级低于环境与请求变量，界面不会写回。"), len(col.Globals)).
			FontSize(11).TextColor(t.TextMuted).Grow(1)
		if ui.Button(c, T("刷新")).Label(T("刷新全局变量")).Height(24).Clicked() {
			if err := a.reloadGlobals(col); err != nil {
				a.setStatus(T("刷新全局变量失败：")+err.Error(), true)
			} else {
				a.setStatus(fmt.Sprintf(T("已刷新全局变量，共 %d 条"), len(col.Globals)), false)
			}
		}
	})
}

func (a *app) envFooter(c *ui.Context, col *collection) {
	t := c.Theme()
	ui.Row(c).Height(envFooterHeight).Padding(0, 18).Gap(8).AlignItems(ui.Center).Justify(ui.End).
		BorderWidth(1, 0, 0, 0).BorderColor(t.Border).Children(func() {
		if ui.Button(c, T("取消")).Label(T("取消")).Clicked() {
			a.envNewOpen = false
			a.envOpen = false
		}
		// The label is "保存", not "保存环境变量": the dialog saves the one
		// environment it shows, and the shorter word is what the design puts
		// there.
		if ui.PrimaryButton(c, T("保存")).Label(T("保存")).Clicked() {
			a.envSave(col)
		}
	})
}

// envSave writes the environment being edited. A name typed into the name field
// renames the files first, so the variables land in the renamed environment
// rather than beside it.
func (a *app) envSave(col *collection) {
	key := a.envNames[col.Name]
	env := col.Envs[key]
	if env == nil {
		a.envOpen = false
		return
	}
	if env.Name != key {
		if err := renameEnvironment(col, key, env.Name); err != nil {
			a.setStatus(err.Error(), true)
			return
		}
		a.envNames[col.Name] = env.Name
	}
	if err := saveEnvironment(col, env); err != nil {
		a.setStatus(err.Error(), true)
		return
	}
	a.envNewOpen = false
	a.envOpen = false
	a.remember()
	a.setStatus(T("已保存环境 ")+env.Name, false)
}

// envCreate makes the environment named in the list's inline field.
func (a *app) envCreate(col *collection) {
	env, err := createEnvironment(col, a.envNewName)
	if err != nil {
		a.setStatus(err.Error(), true)
		return
	}
	a.envNames[col.Name] = env.Name
	a.envNewName = ""
	a.envNewOpen = false
	a.remember()
	a.setStatus(T("已新建环境 ")+env.Name, false)
}

// envDelete removes an environment, keeping the last one: a collection with no
// environment has nothing to send with, and the file it lives in is the only
// copy of its variables.
func (a *app) envDelete(col *collection, name string) {
	if len(col.EnvOrder) <= 1 {
		a.setStatus(T("至少保留一个环境"), true)
		return
	}
	if err := deleteEnvironment(col, name); err != nil {
		a.setStatus(err.Error(), true)
		return
	}
	if a.envNames[col.Name] == name {
		a.envNames[col.Name] = ""
		if len(col.EnvOrder) > 0 {
			a.envNames[col.Name] = col.EnvOrder[0]
		}
	}
	a.envNewOpen = false
	a.remember()
	a.setStatus(T("已删除环境 ")+name, false)
}

func (a *app) historyDialog(c *ui.Context) {
	appModal(c, &a.historyOpen, func() {
		t := c.Theme()
		ui.Row(c).AlignItems(ui.Center).Children(func() {
			ui.Text(c, T("请求历史")).Bold().FontSize(16)
			ui.Spacer(c).Grow(1)
			// The clear button lives here, not in the filter row: in an 800-wide
			// window it overflowed that row and drew over the detail title.
			if ui.Button(c, T("清空历史")).Label(T("清空请求历史")).Clicked() {
				a.clearHistory()
			}
		})
		ui.Text(c, fmt.Sprintf(T("共 %d 条，最多保留 %d 条；JSONL 持久化，按根隔离。"), len(a.history), historyLimit)).FontSize(11).TextColor(t.TextMuted)
		winW, winH := c.Size()
		narrow := winW > 0 && winW < appNarrowWidth
		ui.Row(c).Gap(8).AlignItems(ui.Center).Children(func() {
			ui.TextInput(c, &a.historyFilter).Placeholder(T("过滤 URL / 方法 / 状态码")).
				Width(300).Label(T("历史过滤"))
			ui.Checkbox(c, &a.historyAllRoots, T("显示全部根")).Label(T("显示全部根"))
			if !narrow {
				ui.Text(c, T("范围：")+a.historyRootLabel()).FontSize(11).TextColor(t.TextMuted).SingleLine()
			}
		})
		if narrow {
			ui.Text(c, T("范围：")+a.historyRootLabel()).FontSize(11).TextColor(t.TextMuted).SingleLine()
		}
		rows := a.historyMatches(a.historyFilter)
		if a.historySelected >= len(rows) {
			a.historySelected = max(0, len(rows)-1)
		}
		// One scroll area with a definite height: a max height does not stop flex
		// content from growing, so the dialog would push its close button past
		// the window. Everything below the filters scrolls together, which also
		// keeps the list and the detail from being laid out over each other.
		bodyH := float32(0)
		if winH > 0 {
			bodyH = winH*0.88 - 230
			if bodyH < 160 {
				bodyH = 160
			}
		}
		bodyScroll := ui.Scroll(c).Grow(1).MinHeight(0)
		if bodyH > 0 {
			bodyScroll = bodyScroll.Height(bodyH)
		}
		bodyScroll.Children(func() {
			ui.Row(c).MinHeight(0).Gap(10).AlignItems(ui.Start).Children(func() {
				// Both columns get the same definite height and start at the top:
				// with a max height and default centering, a three-row list
				// floated in the middle while the detail began at the top.
				listScroll := ui.Scroll(c).Width(420).MinHeight(120).AlignItems(ui.Start)
				if bodyH > 0 {
					listScroll = listScroll.Height(bodyH)
				} else {
					listScroll = listScroll.MaxHeight(360)
				}
				listScroll.Children(func() {
					if len(rows) == 0 {
						ui.Text(c, T("没有匹配的记录。")).TextColor(t.TextMuted)
					}
					for i, h := range rows {
						i, h := i, h
						b := ui.ButtonBase(c).Label(fmt.Sprintf(T("历史记录 %d"), i+1)).FillWidth().Padding(4, 8).Radius(4)
						if i == a.historySelected {
							b.Background(t.SurfaceHover)
						}
						b.Children(func() {
							ui.Row(c).Gap(8).AlignItems(ui.Center).Children(func() {
								ui.Text(c, h.Method).Width(52).FontSize(11).Bold()
								ui.Text(c, h.URL).Grow(1).FontSize(11).SingleLine()
								if h.RootName != "" {
									ui.Text(c, h.RootName).FontSize(10).TextColor(t.TextMuted).SingleLine()
								}
								ui.Text(c, h.summary()).FontSize(10.5).TextColor(statusColor(h.Status, h.Err != nil, t.Danger, t.Success, t.TextMuted))
							})
						})
						if b.Clicked() {
							a.historySelected = i
						}
					}
				})
				if len(rows) > 0 {
					h := rows[a.historySelected]
					// The detail column scrolls: body, headers and the action row add
					// up to more than a 520-high window can show, and a plain column
					// would grow the dialog past the window edge, cutting the close
					// button. MinWidth(0) lets it shrink below its content width.
					ui.Scroll(c).Grow(1).MinWidth(0).MinHeight(0).Children(func() {
						ui.Column(c).Gap(6).Children(func() {
							ui.Textf(c, "%s %s", h.Method, h.URL).Bold().Selectable()
							meta := h.summary() + " · " + h.At.Format("2006-01-02 15:04:05")
							if h.RootName != "" {
								meta = h.RootName + " · " + meta
							}
							ui.Text(c, meta).FontSize(11).TextColor(t.TextMuted)
							if h.ReqName != "" {
								ui.Text(c, T("原请求：")+h.ReqName).FontSize(11).TextColor(t.TextMuted)
							}
							var notes []string
							if h.ContentType != "" {
								notes = append(notes, h.ContentType)
							}
							if h.Proto != "" {
								notes = append(notes, h.Proto)
							}
							if h.TLS != "" {
								notes = append(notes, "TLS "+h.TLS)
							}
							if h.Truncated {
								notes = append(notes, T("已截断"))
							}
							if h.Binary {
								notes = append(notes, T("二进制（base64 预览）"))
							}
							if len(notes) > 0 {
								ui.Text(c, strings.Join(notes, " · ")).FontSize(10.5).TextColor(t.TextMuted)
							}
							if h.Err != nil {
								ui.Text(c, h.Err.Error()).TextColor(t.Danger).Selectable()
							} else {
								body := h.Body
								if len(body) > 2000 {
									body = body[:2000] + "\n…"
								}
								ui.Scroll(c).MinHeight(120).MaxHeight(220).Border(1, t.Border).Padding(6).Children(func() {
									ui.Text(c, body).Font("monospace").FontSize(11).Selectable()
								})
							}
							if len(h.Headers) > 0 {
								ui.Textf(c, T("响应头快照（%d）"), len(h.Headers)).FontSize(10.5).TextColor(t.TextMuted)
								ui.Scroll(c).MaxHeight(80).Children(func() {
									for _, kv := range h.Headers {
										ui.Text(c, kv.Name+": "+kv.Value).Font("monospace").FontSize(10.5).SingleLine().TextColor(t.TextMuted).Selectable()
									}
								})
							}
							ui.Row(c).Gap(8).Children(func() {
								if h.ReqID != "" {
									if ui.Button(c, T("定位原请求")).Label(T("定位原请求")).Clicked() {
										if !a.locateHistoryRequest(h) {
											a.setStatus(T("原请求已不存在，可改为从历史新建"), true)
										}
									}
								}
								if ui.PrimaryButton(c, T("回到请求")).Label(T("从历史回到请求")).Clicked() {
									a.reopenHistory(h)
								}
							})
						})
					})
				}
			})
		})
		ui.Row(c).Gap(8).Justify(ui.End).Children(func() {
			if ui.Button(c, T("关闭")).Label(T("关闭历史")).Clicked() {
				a.historyOpen = false
			}
		})
	})
}

func (a *app) openCollectionDialog(c *ui.Context) {
	appModal(c, &a.newColOpen, func() {
		ui.Text(c, T("打开集合目录")).Bold().FontSize(16)
		ui.Text(c, T("目录里必须有 opencollection.yml；支持多根同时打开。")).FontSize(11).TextColor(c.Theme().TextMuted)
		ui.TextInput(c, &a.newColDir).Placeholder("/path/to/collection").Width(420).Label(T("集合目录"))
		ui.Row(c).Gap(8).Children(func() {
			if ui.Button(c, T("选择当前目录")).Label(T("选择当前目录")).Clicked() {
				if wd, err := os.Getwd(); err == nil {
					a.newColDir = wd
				}
			}
			if ui.Button(c, T("浏览…")).Label(T("浏览集合目录")).Clicked() {
				// Fill the field from the system picker, so the user can still
				// review the path before opening it. Dialogs block, so it runs
				// off the UI goroutine; the result comes back via Update.
				win := a.win
				go func() {
					paths, err := pickDirectory(win, T("选择集合目录"))
					if err != nil {
						fail := func() { a.setStatus(T("选择目录失败：")+err.Error(), true) }
						if win != nil {
							win.Update(fail)
						} else {
							fail()
						}
						return
					}
					if len(paths) == 0 {
						return
					}
					apply := func() { a.newColDir = paths[0] }
					if win != nil {
						win.Update(apply)
					} else {
						apply()
					}
				}()
			}
		})
		ui.Row(c).Gap(8).Justify(ui.End).Children(func() {
			if ui.Button(c, T("取消")).Label(T("取消打开集合")).Clicked() {
				a.newColOpen = false
			}
			if ui.PrimaryButton(c, T("打开")).Label(T("确认打开集合")).Clicked() {
				a.addCollection(strings.TrimSpace(a.newColDir))
			}
		})
	})
}

func (a *app) saveAsDialog(c *ui.Context) {
	appModal(c, &a.saveAsOpen, func() {
		ui.Text(c, T("另存为请求")).Bold().FontSize(16)
		ui.TextInput(c, &a.saveAsName).Placeholder(T("请求名")).Width(320).AutoFocus().Label(T("另存为名称"))
		ui.Row(c).Gap(8).Justify(ui.End).Children(func() {
			if ui.Button(c, T("取消")).Label(T("取消另存为")).Clicked() {
				a.saveAsOpen = false
			}
			if ui.PrimaryButton(c, T("保存")).Label(T("确认另存为")).Clicked() {
				a.saveAs(a.saveAsName)
			}
		})
	})
}

// newDocDialog creates a markdown document and opens it in the editor. It is
// reached both from the toolbar and from the "+" on a tree node; the folder
// is pre-filled from the node that was clicked.
func (a *app) newDocDialog(c *ui.Context) {
	appModal(c, &a.newDocOpen, func() {
		t := c.Theme()
		ui.Text(c, T("新建 MD 文档")).Bold().FontSize(16)
		ui.Text(c, T("文档保存为集合内的 .md 文件，含 uid/name/seq frontmatter。")).FontSize(11).TextColor(t.TextMuted)
		locs, folders := docLocations(a.currentCollection())
		if a.newDocLoc == "" {
			a.newDocLoc = locLabel(a.newDocFolder)
		}
		ui.Row(c).Gap(8).AlignItems(ui.Center).Children(func() {
			ui.Text(c, T("位置")).FontSize(12)
			ui.Select(c, &a.newDocLoc, locs).Width(240).Label(T("文档位置"))
		})

		in := ui.TextInput(c, &a.newDocName).Placeholder(T("文档名")).Width(320).AutoFocus().Label(T("文档名称"))
		if in.Submitted() || ui.PrimaryButton(c, T("创建并打开")).Label(T("确认新建文档")).Clicked() {
			idx := indexOf(locs, a.newDocLoc)
			folder := ""
			if idx >= 0 && idx < len(folders) {
				folder = folders[idx]
			}
			a.newDocAt(folder, a.newDocName)
		}
		ui.Row(c).Gap(8).Justify(ui.End).Children(func() {
			if ui.Button(c, T("取消")).Label(T("取消新建文档")).Clicked() {
				a.newDocOpen = false
			}
		})
	})
}

func (a *app) findDialog(c *ui.Context) {
	appModal(c, &a.findOpen, func() {
		ui.Text(c, T("查找响应正文")).Bold().FontSize(16)
		in := ui.TextInput(c, &a.findText).Placeholder(T("文本")).Width(320).AutoFocus().Label(T("查找内容"))
		ui.Checkbox(c, &a.findCase, T("区分大小写")).Label(T("查找区分大小写"))
		ui.Checkbox(c, &a.findRegex, T("正则")).Label(T("查找使用正则"))
		text := a.responseSearchText()
		matches := findMatches(text, a.findText, a.findCase, a.findRegex)
		ui.Textf(c, T("命中 %d 处"), len(matches)).FontSize(11).TextColor(c.Theme().TextMuted)
		ui.Row(c).Gap(8).Children(func() {
			if ui.Button(c, T("上一处")).Label(T("查找上一处")).Clicked() {
				a.findStep(-1, len(matches))
			}
			if ui.Button(c, T("下一处")).Label(T("查找下一处")).Clicked() {
				a.findStep(1, len(matches))
			}
		})
		if in.Submitted() || ui.PrimaryButton(c, T("完成")).Label(T("完成查找")).Clicked() {
			a.findOpen = false
			if tab := a.activeTab(); tab != nil {
				tab.RespSection = 0
			}
		}
	})
}

func (a *app) aboutDialog(c *ui.Context) {
	appModal(c, &a.aboutOpen, func() {
		t := c.Theme()
		ui.Column(c).Gap(6).Children(func() {
			ui.Text(c, "api-doc-mygo "+appVersion).Bold().FontSize(18)
			ui.Text(c, T("基于 mygo 原生 UI（github.com/egoist/mygo）的 api-doc-go client 验证版。")).FontSize(12)
			ui.Text(c, T("覆盖：集合树 / 多根 / 过滤排序 / 请求九分段 / 变量替换 / 真实发送 / 断言 / 响应查看 / 历史 / 本地 Mock。")).FontSize(12)
			repo := a.prefs.UpdateRepo
			if repo == "" {
				repo = T("未配置（设置 → 同步）")
			}
			ui.Text(c, T("仓库：")+repo).FontSize(11).TextColor(t.TextMuted).Selectable()
			ui.Text(c, T("许可：THIRD_PARTY_NOTICES.md")).FontSize(11).TextColor(t.TextMuted)
			if a.aboutStatus != "" {
				ui.Text(c, a.aboutStatus).FontSize(11).TextColor(t.TextMuted)
			}
			ui.Row(c).Gap(8).Children(func() {
				if ui.Button(c, T("检查更新")).Label(T("检查更新")).Clicked() {
					a.checkUpdates()
				}
				if ui.Button(c, T("复制仓库")).Label(T("复制仓库地址")).Clicked() {
					mygo.Clipboard.WriteText(a.prefs.UpdateRepo)
					a.setStatus(T("已复制仓库地址"), false)
				}
				if ui.Button(c, T("复制许可路径")).Label(T("复制许可路径")).Clicked() {
					mygo.Clipboard.WriteText("THIRD_PARTY_NOTICES.md")
					a.setStatus(T("已复制许可路径"), false)
				}
			})
			ui.Row(c).Gap(8).Justify(ui.End).Children(func() {
				if ui.Button(c, T("关闭")).Label(T("关闭关于")).Clicked() {
					a.aboutOpen = false
				}
			})
		})
	})
}

func (a *app) shortcutsDialog(c *ui.Context) {
	appModal(c, &a.shortcutsOpen, func() {
		ui.Text(c, T("快捷键")).Bold().FontSize(16)
		for _, line := range []string{
			T("Ctrl/Cmd+Shift+Enter — 发送请求"),
			T("Ctrl/Cmd+S — 保存当前请求或文档"),
			T("Ctrl/Cmd+K — 打开命令面板"),
			T("Ctrl/Cmd+F — 查找响应正文（按钮入口）"),
			T("Esc — 关闭弹窗"),
		} {
			ui.Text(c, line).FontSize(12)
		}
		ui.Row(c).Gap(8).Justify(ui.End).Children(func() {
			if ui.Button(c, T("关于")).Label(T("关于")).Clicked() {
				a.shortcutsOpen, a.aboutOpen = false, true
			}
			if ui.Button(c, T("关闭")).Label(T("关闭快捷键")).Clicked() {
				a.shortcutsOpen = false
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

// docLocations returns the labels and folder values offered by the new-doc
// dialog. Folder "" means the collection's docs/ directory; "." is its root.
func docLocations(c *collection) ([]string, []string) {
	labels := []string{T("docs/（默认）"), T("集合根")}
	folders := []string{"", "."}
	if c != nil {
		var walk func(*folder)
		walk = func(f *folder) {
			// "" already means docs/, so do not list the docs folder twice.
			if f.Path != "docs" {
				labels = append(labels, f.Name+"/")
				folders = append(folders, f.Path)
			}
			for _, child := range f.Children {
				walk(child)
			}
		}
		for _, f := range c.Folders {
			walk(f)
		}
	}
	return labels, folders
}

func locLabel(folder string) string {
	switch {
	case folder == "":
		return T("docs/（默认）")
	case folder == ".":
		return T("集合根")
	default:
		return folder + "/"
	}
}

func indexOf(list []string, value string) int {
	for i, v := range list {
		if v == value {
			return i
		}
	}
	return -1
}
