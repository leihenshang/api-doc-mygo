package main

// 设置弹窗：外壳、分区导航与六个分区。

import (
	"strings"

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
