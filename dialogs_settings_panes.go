package main

// 设置弹窗的六个分区：外观、网络、本地、同步、MCP、关于。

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
// iconGitHub is the mark in front of the repository row on the about page.
// mygo has no ui.SVG constructor: an icon is a parsed *ui.SVG drawn by ui.Icon,
// so the path is parsed once here instead of on every frame.
var iconGitHub = ui.MustParseSVG([]byte(`<svg viewBox="0 0 16 16"><path d="M8 0C3.58 0 0 3.58 0 8c0 3.54 2.29 6.53 5.47 7.59.4.07.55-.17.55-.38 0-.19-.01-.82-.01-1.49-2.01.37-2.53-.49-2.69-.94-.09-.23-.48-.94-.82-1.13-.28-.15-.68-.52-.01-.53.63-.01 1.08.58 1.23.82.72 1.21 1.87.87 2.33.66.07-.52.28-.87.51-1.07-1.78-.2-3.64-.89-3.64-3.95 0-.87.31-1.59.82-2.15-.08-.2-.36-1.02.08-2.12 0 0 .67-.21 2.2.82.64-.18 1.32-.27 2-.27s1.36.09 2 .27c1.53-1.04 2.2-.82 2.2-.82.44 1.1.16 1.92.08 2.12.51.56.82 1.27.82 2.15 0 3.07-1.87 3.75-3.65 3.95.29.25.54.73.54 1.48 0 1.07-.01 1.93-.01 2.2 0 .21.15.46.55.38A8.01 8.01 0 0 0 16 8c0-4.42-3.58-8-8-8z"/></svg>`))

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
