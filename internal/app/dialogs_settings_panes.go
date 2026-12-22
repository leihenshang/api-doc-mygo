package app

// 设置弹窗的四个分区：外观、网络、本地、关于。MCP 有自己的面板（状态栏 MCP 入口），
// 同步属于每个集合（底栏总览 + 集合概览的「同步设置」），都不在这个窗里。

import (
	"api-doc-mygo/internal/channel"
	"api-doc-mygo/internal/settings"

	s "github.com/egoist/mygo/style"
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

func (a *app) settingsAppearance() {
	c := ui.Current()
	_ = c
	settingsStack(func() {
		settingsPage(T("外观"), T("语言、主题与显示比例"))

		settingsGroup(T("显示"), func() {
			settingsGrid(func() {
				settingsField(T("语言"), func() {
					lang := 0
					if langIsEN() {
						lang = 1
					}
					// Segmented is a selector, not an input: its selected state is the
					// contrast between the t.Surface track and the white selected chip.
					// Whitening the whole track makes both #ffffff and hides the choice.
					// TODO(mygo 1.0): Changed() is gone: .OnChange(fn) runs after the user changes the widget's value; ui.Watch or ui.Effect on its signal follow the app's writes too
					compactSegmented(&lang, "中文", "English").Label(T("语言")).OnChange(func() {
						if lang == 1 {
							a.setLanguage(langEN)
						} else {
							a.setLanguage(langZH)
						}

					})
				})
				settingsField(T("界面缩放"), func() {
					zoom := zoomLabel(a.zoom)
					// TODO(mygo 1.0): ui.Select takes a signal in 1.0, not a pointer: keep zoom in a *ui.Signal and pass it
					selectField(&zoom, zoomLabels).Style(s.Height(appControlHeight), s.FontSize(12), s.Background(s.Palette.Background), s.Width(s.Fill)).Label(T("界面缩放"))
					if zoom != zoomLabel(a.zoom) {
						a.zoom = zoomValue(zoom)
						a.remember()
						c.SetZoom(a.zoom)
					}
				})
			}, func() {
				settingsField(T("外观"), func() {
					mode := themeIndex(a.themeSource)
					// TODO(mygo 1.0): Changed() is gone: .OnChange(fn) runs after the user changes the widget's value; ui.Watch or ui.Effect on its signal follow the app's writes too
					compactSegmented(&mode, T("跟随系统"), T("浅色"), T("深色")).Label(T("外观")).OnChange(func() {
						a.applyThemeIndex(mode)

					})
				})
			})
		})

		settingsGroup(T("分栏与窗口"), func() {
			// The number takes a row of its own and the three switches the next:
			// side by side they read as one field beside two boxes, which is not
			// the group the design shows. The switches get no band or border —
			// the pale band belongs to the group title alone.
			settingsField(T("文档分屏比例"), func() {
				ui.Row().Style(s.Gap(6), s.Align(s.Center)).Children(func() {
					docSplit := float64(a.prefs.DocSplit)
					a.numberStepper("settings-docsplit", &docSplit, 10, 90, 1, func() {
						a.prefs.DocSplit = float32(docSplit)
						if tb := a.activeTab(); tb != nil && tb.isDoc() {
							a.docSplits[tb.Doc.ID] = float32(docSplit)
							if tb.Md != nil {
								tb.Md.splitPercent = float32(docSplit)
							}
						}
					})
					settingsUnits("%")
				})
			})
			settingsCheckRow(
				func() {
					// TODO(mygo 1.0): ui.Checkbox takes a signal in 1.0, not a pointer: keep a.prefs.StartWindowed in a *ui.Signal and pass it
					checkboxField(&a.prefs.StartWindowed, T("启动时窗口化"))
				},
				func() {
					// TODO(mygo 1.0): ui.Checkbox takes a signal in 1.0, not a pointer: keep a.prefs.CloseToTray in a *ui.Signal and pass it
					checkboxField(&a.prefs.CloseToTray, T("关闭到托盘"))
				},
				func() {
					// TODO(mygo 1.0): ui.Checkbox takes a signal in 1.0, not a pointer: keep a.lineNumbers in a *ui.Signal and pass it
					checkboxField(&a.lineNumbers, T("编辑器行号"))
				})
		})

		settingsGroup(T("文档与响应"), func() {
			// NumberInput is three independently bordered children in mygo, so it
			// is ~3 DIP taller than a Select and cannot be evened out by Height or
			// FontSize (verified). Keep the two-column grid but put the stepper in
			// the *second* row beside the muted status line rather than the first
			// row beside a drop-down: with no white input as a same-row reference
			// the height difference stops reading as a misalignment, and the page
			// keeps its height so nothing is pushed below the fold. Spec §3.6, A.
			settingsGrid(func() {
				settingsField(T("Markdown 默认模式"), func() {
					mdMode := a.prefs.MdEditorMode
					if mdMode == "" || mdMode == "rich" {
						mdMode = "preview"
					}
					// TODO(mygo 1.0): ui.Select takes a signal in 1.0, not a pointer: keep mdMode in a *ui.Signal and pass it
					selectField(&mdMode, []string{"source", "preview", "split"}).Style(s.Height(appControlHeight), s.FontSize(12), s.Background(s.Palette.Background), s.Width(s.Fill)).Label(T("Markdown 默认模式"))
					if mdMode != a.prefs.MdEditorMode {
						a.prefs.MdEditorMode = mdMode
						mdDefaultMode = mdModeFromName(mdMode)
					}
				})
				settingsField(T("响应读取上限"), func() {
					ui.Row().Style(s.Gap(6), s.Align(s.Center)).Children(func() {
						capMiB := float64(a.prefs.MaxResponseMB())
						a.numberStepper("settings-maxresponse", &capMiB, 1, 200, 1, func() {
							a.prefs.MaxResponseMiB = int(capMiB)
							setMaxResponseMiB(a.prefs.MaxResponseMiB)
						})
						settingsUnits("MB")
					})
				})
			}, func() {
				settingsField(T("PDF 导出字体（.ttf）"), func() {
					singleLineInput(&a.prefs.PDFFont).Placeholder(T("留空自动查找系统中文字体")).Style(s.Background(s.Palette.Background), s.Width(s.Fill)).Label(T("PDF 导出字体（.ttf）"))
				})
				// TODO(mygo 1.0): this if runs once, as the view is made: if it depends on state, use ui.Show, ui.For or ui.Dynamic
				if font, ferr := findPDFFont(a.prefs.PDFFont); ferr == nil {
					ui.Text(Tf("当前字体：%s", font)).Style(s.FontSize(11), s.TextColor(s.Palette.TextMuted)).Selectable()
				} else {
					ui.Text(ferr.Error()).Style(s.FontSize(11), s.TextColor(s.Palette.Danger))
				}
			})
		})
	})
}

func (a *app) settingsNetwork() {
	settingsStack(func() {
		settingsPage(T("网络"), T("代理、超时与客户端证书"))

		settingsGroup(T("连接"), func() {
			settingsGrid(func() {
				settingsField(T("默认超时"), func() {
					ui.Row().Style(s.Gap(6), s.Align(s.Center)).Children(func() {
						timeout := float64(a.prefs.TimeoutSec)
						a.numberStepper("settings-timeout", &timeout, 0, 300, 1, func() {
							a.prefs.TimeoutSec = int(timeout)
						})
						settingsUnits(T("秒"))
					})
				})
			}, func() {
				settingsField(T("代理"), func() {
					singleLineInput(&a.prefs.Proxy).Placeholder("http://127.0.0.1:7890").Style(s.Background(s.Palette.Background), s.Width(s.Fill)).Label(T("代理"))
				})
			})
		})

		settingsGroup(T("mTLS 与请求行为"), func() {
			settingsGrid(func() {
				settingsField(T("mTLS 证书"), func() {
					singleLineInput(&a.prefs.ClientCert).Placeholder(T("客户端证书路径")).Style(s.Background(s.Palette.Background), s.Width(s.Fill)).Label(T("mTLS 证书"))
				})
			}, func() {
				settingsField(T("mTLS 私钥"), func() {
					singleLineInput(&a.prefs.ClientKey).Placeholder(T("客户端私钥路径")).Style(s.Background(s.Palette.Background), s.Width(s.Fill)).Label(T("mTLS 私钥"))
				})
			})
			settingsGrid(func() {
				// TODO(mygo 1.0): ui.Checkbox takes a signal in 1.0, not a pointer: keep a.prefs.NoFollowRedirects in a *ui.Signal and pass it
				checkboxField(&a.prefs.NoFollowRedirects, T("不跟随重定向"))
				// TODO(mygo 1.0): ui.Checkbox takes a signal in 1.0, not a pointer: keep a.prefs.NoCookiePersist in a *ui.Signal and pass it
				checkboxField(&a.prefs.NoCookiePersist, T("不持久化 Cookie"))
			}, func() {
				// TODO(mygo 1.0): ui.Checkbox takes a signal in 1.0, not a pointer: keep a.prefs.InsecureSSL in a *ui.Signal and pass it
				checkboxField(&a.prefs.InsecureSSL, T("忽略证书校验"))
				// TODO(mygo 1.0): ui.Checkbox takes a signal in 1.0, not a pointer: keep a.prefs.NoSealSecrets in a *ui.Signal and pass it
				checkboxField(&a.prefs.NoSealSecrets, T("不加密敏感值"))
			})
			settingsNote(T("修改后点「保存」，新的发送任务会使用新的客户端。"))
		})
	})
}

func (a *app) settingsLocal() {
	settingsStack(func() {
		settingsPage(T("本地"), T("自动保存、集合与 Mock 服务"))

		settingsGroup(T("AI 提示信息"), func() {
			settingsField(T("复制提示信息模板"), func() {
				singleLineInput(&a.prefs.CopyPromptTemplate).
					Placeholder(settings.DefaultCopyPromptTemplate).
					Style(s.Background(s.Palette.Background), s.Width(s.Fill)).Label(T("复制提示信息模板"))
			})
			// 占位符是给用户看的清单，不是可翻译的句子片段：模板正文属于用户数据，
			// 只有这行说明走 T()。
			settingsNote(T("可用占位符：{id} {collection} {kind} {name}。留空使用默认句子。"))
		})

		settingsGroup(T("保存与集合"), func() {
			settingsGrid(func() {
				settingsField(T("自动保存"), func() {
					ui.Row().Style(s.Gap(8), s.Align(s.Center)).Children(func() {
						// The stored flag is the negative one, so the switch and
						// the hint both say what turning it on turns off: an
						// inverted local copy would make the switch disagree with
						// the word beside it.
						// TODO(mygo 1.0): ui.Switch takes a signal in 1.0, not a pointer: keep a.prefs.NoAutoSave in a *ui.Signal and pass it
						// TODO(mygo 1.0): ui.Switch takes a label in 1.0, as Checkbox does: switchField(on, "Label")
						switchField(&a.prefs.NoAutoSave).Label(T("关闭自动保存"))
						ui.Text(T("关闭自动保存")).Style(s.FontSize(11), s.TextColor(s.Palette.TextMuted))
					})
				})
				settingsField(T("默认集合根"), func() {
					singleLineInput(&a.prefs.CollectionRoot).Placeholder(T("新建集合默认根目录")).Style(s.Background(s.Palette.Background), s.Width(s.Fill)).Label(T("默认集合根"))
				})
			}, func() {
				settingsField(T("自动保存间隔"), func() {
					ui.Row().Style(s.Gap(6), s.Align(s.Center)).Children(func() {
						autoSave := float64(a.prefs.AutoSaveSec)
						a.numberStepper("settings-autosave", &autoSave, 1, 600, 1, func() {
							a.prefs.AutoSaveSec = int(autoSave)
						})
						settingsUnits(T("秒"))
					})
				})
				settingsField(T("集合排序模式"), func() {
					// The default for collections opened from now on. Each tree
					// also has its own toggle on the toolbar, which is the one
					// that changes what is already on screen; writing only this
					// preference used to look like a switch that did nothing.
					sortMode := float64(a.prefs.SortMode)
					a.numberStepper("settings-sortmode", &sortMode, 0, 2, 1, func() {
						a.prefs.SortMode = int(sortMode)
					})
				})
			})
		})

		settingsGroup(T("Mock 服务"), func() {
			settingsGrid(func() {
				settingsField(T("Mock 开关"), func() {
					ui.Row().Style(s.Gap(8), s.Align(s.Center)).Children(func() {
						// TODO(mygo 1.0): ui.Switch takes a signal in 1.0, not a pointer: keep a.prefs.MockEnabled in a *ui.Signal and pass it
						// TODO(mygo 1.0): ui.Switch takes a label in 1.0, as Checkbox does: switchField(on, "Label")
						switchField(&a.prefs.MockEnabled).Label(T("启动 Mock"))
						ui.Text(T("启动 Mock")).Style(s.FontSize(11), s.TextColor(s.Palette.TextMuted))
					})
				})
			}, func() {
				settingsField(T("Mock 地址"), func() {
					singleLineInput(&a.prefs.MockAddr).Placeholder(channel.DefaultMockAddr()).Style(s.Background(s.Palette.Background), s.Width(s.Fill)).Label(T("Mock 地址"))
				})
			})
			ui.Row().Style(s.Gap(8)).Children(func() {
				mock := T("启动 Mock")
				if a.mockOn {
					mock = T("停止 Mock")
				}
				controlButton(mock, mock).OnClick(func() {
					a.toggleMock()
				})
				tray := T("托盘：关")
				if a.tray != nil {
					tray = T("托盘：开")
				}
				controlButton(tray, T("切换托盘")).OnClick(func() {
					a.toggleTray()
				})
				// TODO(mygo 1.0): this handler changes a.shortcutsOpen, which the view now reads once: keep it in a signal (ui.NewSignal) and give the elements showing it the signal or a function
				controlButton(T("快捷键"), T("快捷键")).OnClick(func() {
					// Leaving for another dialog counts as closing without saving:
					// unsaved edits must not survive as the running config.
					a.closeSettings()
					a.shortcutsOpen = true
				})
			})
			ui.Textf(T("最近集合：%d 个 · 环境覆盖：%d 个 · Mock 目录：%d 个"),
				len(a.prefs.RecentCollections), len(a.prefs.Envs), len(a.prefs.MockDirs)).Style(s.FontSize(11), s.TextColor(s.Palette.TextMuted))
		})
	})
}

func (a *app) settingsAbout() {
	settingsStack(func() {
		settingsPage(T("关于"), T("版本、许可与配置位置"))

		ui.Row().Style(s.Gap(12), s.Align(s.Center), s.Padding(12, 14), s.Radius(appCardRadius), s.Background(s.Palette.
			Surface)).Children(func() {
			ui.Box().Style(s.Width(40), s.Height(40), s.Radius(appControlRadius), s.Background(s.Palette.Accent), s.Align(s.Center), s.Justify(s.Center)).Children(func() {
				ui.Text("AD").Style(s.FontSize(14), s.FontWeight(s.Bold), s.TextColor(s.Palette.AccentText))
			})
			ui.Column().Style(s.Gap(2)).Children(func() {
				ui.Text(appBrand+" "+appVersion).Style(s.FontSize(15), s.FontWeight(s.Bold))
				ui.Text(T("轻量的 API 文档与请求测试桌面客户端。")).Style(s.FontSize(11), s.TextColor(s.Palette.TextMuted))
			})
		})

		settingsGroup(T("信息"), func() {
			settingsInfoRow(T("仓库"), func() {
				ui.Row().Style(s.Gap(6), s.Align(s.Center)).Children(func() {
					ui.Icon(iconGitHub).Style(s.FontSize(13), s.TextColor(s.Palette.TextMuted), s.NoShrink(true))
					ui.Text(settingsRepoURL).Style(s.FontSize(11)).Selectable()
				})
			})
			settingsInfoRow(T("许可"), func() {
				ui.Text(T("THIRD_PARTY_NOTICES.md（第三方依赖、资源与发布许可）")).Style(s.FontSize(11)).Selectable()
			})
			settingsInfoRow(T("配置"), func() {
				ui.Text("~/.config/"+channel.AppDir()+"/settings.json").Style(s.FontSize(11), s.TextColor(s.Palette.TextMuted)).Selectable()
			})
			// Not every setting has a control. Saying which ones live only in the
			// file answers "where do I change this" instead of leaving the user
			// to search four panes and give up.
			settingsInfoRow(T("仅文件"), func() {
				ui.Text(T("最近集合、折叠分组、同步绑定字段不在此页，需要时直接改上面的 settings.json。")).
					Style(s.FontSize(11), s.TextColor(s.Palette.TextMuted))
			})
			ui.Row().Style(s.Gap(8)).Children(func() {
				controlButton(T("检查更新"), T("检查更新")).OnClick(func() {
					a.checkUpdates()
				})
			})
			// TODO(mygo 1.0): this if runs once, as the view is made: if it depends on state, use ui.Show, ui.For or ui.Dynamic
			if a.aboutStatus != "" {
				ui.Text(a.aboutStatus).Style(s.FontSize(11), s.TextColor(s.Palette.TextMuted))
			}
		})
	})
}

// settingsRepoURL is the project's real page. The about pane used to print a
// literal "https://github.com/owner/api-doc-go", which is a placeholder and
// 404s; the value lives here so it is changed in one place.
const settingsRepoURL = "https://github.com/leihenshang/api-doc-mygo"
