package app

// 设置弹窗的四个分区：外观、网络、本地、关于。MCP 有自己的面板（状态栏 MCP 入口），
// 同步属于每个集合（底栏总览 + 集合概览的「同步设置」），都不在这个窗里。

import (
	"api-doc-mygo/internal/channel"
	"api-doc-mygo/internal/settings"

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
// settingsSectionLabels are the four areas, in the order a.settingsSection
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
					if langIsEN() {
						lang = 1
					}
					// Segmented is a selector, not an input: its selected state is the
					// contrast between the t.Surface track and the white selected chip.
					// Whitening the whole track makes both #ffffff and hides the choice.
					if compactSegmented(c, &lang, "中文", "English").Label(T("语言")).Changed() {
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
					if compactSegmented(c, &mode, T("跟随系统"), T("浅色"), T("深色")).Label(T("外观")).Changed() {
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
					a.numberStepper(c, "settings-docsplit", &docSplit, 10, 90, 1, func() {
						a.prefs.DocSplit = float32(docSplit)
						if tb := a.activeTab(); tb != nil && tb.isDoc() {
							a.docSplits[tb.Doc.ID] = float32(docSplit)
							if tb.Md != nil {
								tb.Md.splitPercent = float32(docSplit)
							}
						}
					})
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
					if mdMode == "" || mdMode == "rich" {
						mdMode = "preview"
					}
					ui.Select(c, &mdMode, []string{"source", "preview", "split"}).Height(appControlHeight).FontSize(12).Background(t.Background).FillWidth().Label(T("Markdown 默认模式"))
					if mdMode != a.prefs.MdEditorMode {
						a.prefs.MdEditorMode = mdMode
						mdDefaultMode = mdModeFromName(mdMode)
					}
				})
				settingsField(c, T("响应读取上限"), func() {
					ui.Row(c).Gap(6).AlignItems(ui.Center).Children(func() {
						capMiB := float64(a.prefs.MaxResponseMB())
						a.numberStepper(c, "settings-maxresponse", &capMiB, 1, 200, 1, func() {
							a.prefs.MaxResponseMiB = int(capMiB)
							setMaxResponseMiB(a.prefs.MaxResponseMiB)
						})
						settingsUnits(c, "MB")
					})
				})
			}, func() {
				settingsField(c, T("PDF 导出字体（.ttf）"), func() {
					singleLineInput(c, &a.prefs.PDFFont).Placeholder(T("留空自动查找系统中文字体")).Background(t.Background).FillWidth().Label(T("PDF 导出字体（.ttf）"))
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
						a.numberStepper(c, "settings-timeout", &timeout, 0, 300, 1, func() {
							a.prefs.TimeoutSec = int(timeout)
						})
						settingsUnits(c, T("秒"))
					})
				})
			}, func() {
				settingsField(c, T("代理"), func() {
					singleLineInput(c, &a.prefs.Proxy).Placeholder("http://127.0.0.1:7890").Background(t.Background).FillWidth().Label(T("代理"))
				})
			})
		})

		settingsGroup(c, T("mTLS 与请求行为"), func() {
			settingsGrid(c, func() {
				settingsField(c, T("mTLS 证书"), func() {
					singleLineInput(c, &a.prefs.ClientCert).Placeholder(T("客户端证书路径")).Background(t.Background).FillWidth().Label(T("mTLS 证书"))
				})
			}, func() {
				settingsField(c, T("mTLS 私钥"), func() {
					singleLineInput(c, &a.prefs.ClientKey).Placeholder(T("客户端私钥路径")).Background(t.Background).FillWidth().Label(T("mTLS 私钥"))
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

		settingsGroup(c, T("AI 提示信息"), func() {
			settingsField(c, T("复制提示信息模板"), func() {
				singleLineInput(c, &a.prefs.CopyPromptTemplate).
					Placeholder(settings.DefaultCopyPromptTemplate).
					Background(t.Background).FillWidth().Label(T("复制提示信息模板"))
			})
			// 占位符是给用户看的清单，不是可翻译的句子片段：模板正文属于用户数据，
			// 只有这行说明走 T()。
			settingsNote(c, T("可用占位符：{id} {collection} {kind} {name}。留空使用默认句子。"))
		})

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
					singleLineInput(c, &a.prefs.CollectionRoot).Placeholder(T("新建集合默认根目录")).Background(t.Background).FillWidth().Label(T("默认集合根"))
				})
			}, func() {
				settingsField(c, T("自动保存间隔"), func() {
					ui.Row(c).Gap(6).AlignItems(ui.Center).Children(func() {
						autoSave := float64(a.prefs.AutoSaveSec)
						a.numberStepper(c, "settings-autosave", &autoSave, 1, 600, 1, func() {
							a.prefs.AutoSaveSec = int(autoSave)
						})
						settingsUnits(c, T("秒"))
					})
				})
				settingsField(c, T("集合排序模式"), func() {
					// The default for collections opened from now on. Each tree
					// also has its own toggle on the toolbar, which is the one
					// that changes what is already on screen; writing only this
					// preference used to look like a switch that did nothing.
					sortMode := float64(a.prefs.SortMode)
					a.numberStepper(c, "settings-sortmode", &sortMode, 0, 2, 1, func() {
						a.prefs.SortMode = int(sortMode)
					})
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
					singleLineInput(c, &a.prefs.MockAddr).Placeholder(channel.DefaultMockAddr()).Background(t.Background).FillWidth().Label(T("Mock 地址"))
				})
			})
			ui.Row(c).Gap(8).Children(func() {
				mock := T("启动 Mock")
				if a.mockOn {
					mock = T("停止 Mock")
				}
				if controlButton(c, mock, mock).Clicked() {
					a.toggleMock()
				}
				tray := T("托盘：关")
				if a.tray != nil {
					tray = T("托盘：开")
				}
				if controlButton(c, tray, T("切换托盘")).Clicked() {
					a.toggleTray()
				}
				if controlButton(c, T("快捷键"), T("快捷键")).Clicked() {
					// Leaving for another dialog counts as closing without saving:
					// unsaved edits must not survive as the running config.
					a.closeSettings()
					a.shortcutsOpen = true
				}
			})
			ui.Textf(c, T("最近集合：%d 个 · 环境覆盖：%d 个 · Mock 目录：%d 个"),
				len(a.prefs.RecentCollections), len(a.prefs.Envs), len(a.prefs.MockDirs)).FontSize(11).TextColor(t.TextMuted)
		})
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
				ui.Text(c, appBrand+" "+appVersion).FontSize(15).Bold()
				ui.Text(c, T("轻量的 API 文档与请求测试桌面客户端。")).FontSize(11).TextColor(t.TextMuted)
			})
		})

		settingsGroup(c, T("信息"), func() {
			settingsInfoRow(c, T("仓库"), func() {
				ui.Row(c).Gap(6).AlignItems(ui.Center).Children(func() {
					ui.Icon(c, iconGitHub).FontSize(13).TextColor(t.TextMuted).Shrink(0)
					ui.Text(c, settingsRepoURL).FontSize(11).Selectable()
				})
			})
			settingsInfoRow(c, T("许可"), func() {
				ui.Text(c, T("THIRD_PARTY_NOTICES.md（第三方依赖、资源与发布许可）")).FontSize(11).Selectable()
			})
			settingsInfoRow(c, T("配置"), func() {
				ui.Text(c, "~/.config/"+channel.AppDir()+"/settings.json").FontSize(11).TextColor(t.TextMuted).Selectable()
			})
			// Not every setting has a control. Saying which ones live only in the
			// file answers "where do I change this" instead of leaving the user
			// to search four panes and give up.
			settingsInfoRow(c, T("仅文件"), func() {
				ui.Text(c, T("最近集合、折叠分组、同步绑定字段不在此页，需要时直接改上面的 settings.json。")).
					FontSize(11).TextColor(t.TextMuted)
			})
			ui.Row(c).Gap(8).Children(func() {
				if controlButton(c, T("检查更新"), T("检查更新")).Clicked() {
					a.checkUpdates()
				}
			})
			if a.aboutStatus != "" {
				ui.Text(c, a.aboutStatus).FontSize(11).TextColor(t.TextMuted)
			}
		})
	})
}

// settingsRepoURL is the project's real page. The about pane used to print a
// literal "https://github.com/owner/api-doc-go", which is a placeholder and
// 404s; the value lives here so it is changed in one place.
const settingsRepoURL = "https://github.com/leihenshang/api-doc-mygo"
