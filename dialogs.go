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
	a.requestSettingsDialog(c)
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

// settingsDialog is the six-area shell: appearance, network, local, sync,
// MCP and about. Every preference the desktop client stores is reachable here.
func (a *app) settingsDialog(c *ui.Context) {
	appModal(c, &a.settingsOpen, func() {
		t := c.Theme()
		ui.Text(c, T("设置")).Bold().FontSize(16)
		// A definite height, not a max: a max height does not stop flex content
		// from growing, so the dialog would still push its footer past the
		// window. The subtracted part is the title, the footer row and padding.
		_, winH := c.Size()
		bodyH := float32(0)
		if winH > 0 {
			bodyH = winH*0.88 - 120
		}
		ui.Row(c).Grow(1).MinHeight(0).Gap(12).Children(func() {
			ui.Column(c).Width(120).Gap(2).Children(func() {
				for i, label := range []string{T("外观"), T("网络"), T("本地"), T("同步"), "MCP", T("关于")} {
					i, label := i, label
					b := ui.ButtonBase(c).Label(T("设置分区：")+label).Height(appControlHeight).
						Padding(0, 8).Radius(appControlRadius).Gap(6)
					if a.settingsSection == i {
						b.Background(t.SurfaceHover)
					}
					b.Children(func() { ui.Text(c, label).FontSize(12) })
					if b.Clicked() {
						a.settingsSection = i
					}
				}
			})
			// MaxHeight, not Height: on a tall window a fixed height left the
			// dialog with a large empty band under the last setting.
			scroll := ui.Scroll(c).Grow(1).MinWidth(0).MinHeight(0)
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
		ui.Row(c).Gap(8).Justify(ui.End).Children(func() {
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
	})
}

func (a *app) settingsAppearance(c *ui.Context) {
	t := c.Theme()
	ui.Text(c, T("语言")).Bold().FontSize(12)
	lang := 0
	if uiLang == langEN {
		lang = 1
	}
	if ui.Segmented(c, &lang, "中文", "English").Label(T("语言")).Changed() {
		if lang == 1 {
			a.setLanguage(langEN)
		} else {
			a.setLanguage(langZH)
		}
	}
	ui.Text(c, T("外观")).Bold().FontSize(12)
	mode := themeIndex(a.themeSource)
	if ui.Segmented(c, &mode, T("跟随系统"), T("浅色"), T("深色")).Label(T("外观")).Changed() {
		a.applyThemeIndex(mode)
	}
	ui.Text(c, T("界面缩放")).Bold().FontSize(12)
	zoom := zoomLabel(a.zoom)
	ui.Select(c, &zoom, zoomLabels).Width(140).Label(T("界面缩放"))
	if zoom != zoomLabel(a.zoom) {
		a.zoom = zoomValue(zoom)
		a.remember()
		c.SetZoom(a.zoom)
	}
	ui.Text(c, T("分栏与窗口")).Bold().FontSize(12)
	if ui.Checkbox(c, &a.prefs.SplitSideBySide, T("左右分栏")).Label(T("左右分栏")).Changed() {
		a.applySplitSettings()
	}
	docSplit := float64(a.prefs.DocSplit)
	if ui.NumberInput(c, &docSplit, 10, 90, 1).Label(T("文档分屏比例")).Changed() {
		a.prefs.DocSplit = float32(docSplit)
		if tb := a.activeTab(); tb != nil && tb.isDoc() {
			a.docSplits[tb.Doc.ID] = float32(docSplit)
			if tb.Md != nil {
				tb.Md.splitPercent = float32(docSplit)
			}
		}
	}
	ui.Checkbox(c, &a.prefs.StartWindowed, T("启动时窗口化")).Label(T("启动时窗口化"))
	ui.Checkbox(c, &a.prefs.CloseToTray, T("关闭到托盘")).Label(T("关闭到托盘"))
	ui.Checkbox(c, &a.lineNumbers, T("编辑器行号")).Label(T("编辑器行号"))
	ui.Checkbox(c, &a.urlHighlight, T("地址栏变量高亮")).Label(T("地址栏变量高亮"))
	ui.Text(c, T("文档与响应")).Bold().FontSize(12)
	mdMode := a.prefs.MdEditorMode
	if mdMode == "" {
		mdMode = "rich"
	}
	ui.Select(c, &mdMode, []string{"rich", "source", "preview", "split"}).Width(140).Label(T("Markdown 默认模式"))
	if mdMode != a.prefs.MdEditorMode {
		a.prefs.MdEditorMode = mdMode
		mdDefaultMode = mdModeFromName(mdMode)
	}
	capMiB := float64(a.prefs.MaxResponseMB())
	if ui.NumberInput(c, &capMiB, 1, 200, 1).Label(T("响应读取上限（MB）")).Changed() {
		a.prefs.MaxResponseMiB = int(capMiB)
		setMaxResponseMiB(a.prefs.MaxResponseMiB)
	}
	ui.Text(c, T("两项都立即生效；默认模式只影响新打开的文档。")).FontSize(11).TextColor(t.TextMuted)
	ui.TextInput(c, &a.prefs.PDFFont).Placeholder(T("留空自动查找系统中文字体")).Width(360).Label(T("PDF 导出字体（.ttf）"))
	if font, ferr := findPDFFont(a.prefs.PDFFont); ferr == nil {
		ui.Text(c, Tf("当前字体：%s", font)).FontSize(11).TextColor(t.TextMuted).Selectable()
	} else {
		ui.Text(c, ferr.Error()).FontSize(11).TextColor(t.Danger)
	}
	ui.Text(c, T("顶栏")).Bold().FontSize(12)
	current := T("融合（-titlebar hidden）")
	if a.titlebarMode == "default" {
		current = T("系统标题栏（-titlebar default）")
	}
	ui.Text(c, T("当前：")+current).FontSize(12)
	ui.Text(c, T("运行中不能切换；用 -titlebar 参数启动另一种模式。")).FontSize(11).TextColor(t.TextMuted)
}

func (a *app) settingsNetwork(c *ui.Context) {
	t := c.Theme()
	ui.Text(c, T("网络")).Bold().FontSize(12)
	timeout := float64(a.prefs.TimeoutSec)
	if ui.NumberInput(c, &timeout, 0, 300, 1).Label(T("默认超时（秒）")).Changed() {
		a.prefs.TimeoutSec = int(timeout)
	}
	ui.TextInput(c, &a.prefs.Proxy).Placeholder("http://127.0.0.1:7890").Width(340).Label(T("代理"))
	ui.TextInput(c, &a.prefs.ClientCert).Placeholder(T("客户端证书路径")).Width(340).Label(T("mTLS 证书"))
	ui.TextInput(c, &a.prefs.ClientKey).Placeholder(T("客户端私钥路径")).Width(340).Label(T("mTLS 私钥"))
	ui.Checkbox(c, &a.prefs.NoFollowRedirects, T("不跟随重定向")).Label(T("不跟随重定向"))
	ui.Checkbox(c, &a.prefs.InsecureSSL, T("忽略证书校验")).Label(T("忽略证书校验"))
	ui.Checkbox(c, &a.prefs.NoCookiePersist, T("不持久化 Cookie")).Label(T("不持久化 Cookie"))
	ui.Checkbox(c, &a.prefs.NoSealSecrets, T("不加密敏感值")).Label(T("不加密敏感值"))
	ui.Text(c, T("修改后点「保存」，新的发送任务会使用新的客户端。")).FontSize(11).TextColor(t.TextMuted)
}

func (a *app) settingsLocal(c *ui.Context) {
	t := c.Theme()
	ui.Text(c, T("本地")).Bold().FontSize(12)
	ui.Checkbox(c, &a.prefs.NoAutoSave, T("关闭自动保存")).Label(T("关闭自动保存"))
	autoSave := float64(a.prefs.AutoSaveSec)
	if ui.NumberInput(c, &autoSave, 1, 600, 1).Label(T("自动保存间隔（秒）")).Changed() {
		a.prefs.AutoSaveSec = int(autoSave)
	}
	ui.TextInput(c, &a.prefs.CollectionRoot).Placeholder(T("新建集合默认根目录")).Width(340).Label(T("默认集合根"))
	sortMode := float64(a.prefs.SortMode)
	if ui.NumberInput(c, &sortMode, 0, 5, 1).Label(T("集合排序模式")).Changed() {
		a.prefs.SortMode = int(sortMode)
	}
	ui.Checkbox(c, &a.prefs.MockEnabled, T("启动 Mock")).Label(T("启动 Mock"))
	ui.TextInput(c, &a.prefs.MockAddr).Placeholder("127.0.0.1:2027").Width(220).Label(T("Mock 地址"))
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
}

func (a *app) settingsSync(c *ui.Context) {
	t := c.Theme()
	ui.Text(c, T("同步")).Bold().FontSize(12)
	ui.TextInput(c, &a.prefs.UpdateRepo).Placeholder("https://github.com/owner/repo").Width(420).Label(T("更新/同步仓库"))
	ui.TextInput(c, &a.prefs.LastCollection).Placeholder(T("上次打开的集合")).Width(420).Label(T("上次集合"))
	active := float64(a.prefs.ActiveCollection)
	if ui.NumberInput(c, &active, 0, 20, 1).Label(T("活动集合序号")).Changed() {
		a.prefs.ActiveCollection = int(active)
	}
	recent := strings.Join(a.prefs.RecentCollections, "; ")
	if ui.TextInput(c, &recent).Placeholder(T("集合路径，分号分隔")).Width(420).Label(T("最近集合")).Changed() {
		a.prefs.RecentCollections = splitList(recent)
	}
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
	ui.Text(c, T("同步面板也在状态栏「同步状态」；绑定信息写在各集合目录的 .sync.json。")).FontSize(11).TextColor(t.TextMuted)
}

func (a *app) settingsMCP(c *ui.Context) {
	t := c.Theme()
	ui.Text(c, "MCP").Bold().FontSize(12)
	ui.Checkbox(c, &a.prefs.MCPEnabled, T("启用 MCP")).Label(T("启用 MCP"))
	ui.TextInput(c, &a.prefs.MCPAddr).Placeholder("127.0.0.1:3010").Width(280).Label(T("MCP 地址"))
	ui.Checkbox(c, &a.prefs.MCPReadOnly, T("只读模式")).Label(T("MCP 只读模式"))
	ui.TextInput(c, &a.prefs.MCPToken).Placeholder(T("访问令牌")).Width(360).Label(T("MCP 令牌"))
	origins := strings.Join(a.prefs.MCPAllowOrigins, ", ")
	if ui.TextInput(c, &origins).Placeholder(T("允许来源，逗号分隔")).Width(360).Label(T("MCP 允许来源")).Changed() {
		a.prefs.MCPAllowOrigins = splitList(origins)
	}
	ui.Checkbox(c, &a.prefs.MCPConsentDisabled, T("关闭授权确认")).Label(T("关闭 MCP 授权确认"))
	groups := strings.Join(a.prefs.MCPGroups, ", ")
	if ui.TextInput(c, &groups).Placeholder(T("工具分组，逗号分隔")).Width(360).Label(T("MCP 分组")).Changed() {
		a.prefs.MCPGroups = splitList(groups)
	}
	allow := strings.Join(a.prefs.MCPAllow, ", ")
	if ui.TextInput(c, &allow).Placeholder(T("允许工具，逗号分隔")).Width(360).Label(T("MCP 允许工具")).Changed() {
		a.prefs.MCPAllow = splitList(allow)
	}
	ui.Text(c, T("工具服务本体在 O 系列接入；这里先保存设置。")).FontSize(11).TextColor(t.TextMuted)
}

func (a *app) settingsAbout(c *ui.Context) {
	t := c.Theme()
	ui.Text(c, T("关于")).Bold().FontSize(12)
	ui.Text(c, "api-doc-mygo "+appVersion).FontSize(13).Bold()
	ui.Text(c, T("MyGo 原生 UI 验证版；集合格式来自 api-doc-go-share。")).FontSize(12).TextColor(t.TextMuted)
	repo := a.prefs.UpdateRepo
	if repo == "" {
		repo = T("未配置（设置 → 同步 填写仓库地址）")
	}
	ui.Text(c, T("仓库：")+repo).FontSize(11).TextColor(t.TextMuted).Selectable()
	ui.Text(c, T("许可：THIRD_PARTY_NOTICES.md（第三方依赖、资源与发布许可）")).FontSize(11).TextColor(t.TextMuted)
	ui.Text(c, T("配置：settings.json（0600，原子写）；旧 session.json 仅迁移。")).FontSize(11).TextColor(t.TextMuted)
	if a.aboutStatus != "" {
		ui.Text(c, a.aboutStatus).FontSize(11).TextColor(t.TextMuted)
	}
	ui.Row(c).Gap(8).Children(func() {
		if ui.Button(c, T("检查更新")).Label(T("检查更新")).Clicked() {
			a.checkUpdates()
		}
		if a.updateURL != "" && ui.Button(c, T("打开发布页")).Label(T("打开发布页")).Clicked() {
			a.openReleasePage()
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

func (a *app) envDialog(c *ui.Context) {
	appModal(c, &a.envOpen, func() {
		t := c.Theme()
		col := a.currentCollection()
		if col == nil {
			ui.Text(c, T("请先打开集合。")).TextColor(t.TextMuted)
			return
		}
		ui.Text(c, T("环境与变量")).Bold().FontSize(16)
		ui.Text(c, T("发送前按顺序替换 {{变量}}：请求级变量优先，其次环境变量；敏感值写入 .secrets.yml。")).FontSize(11).TextColor(t.TextMuted)
		ui.Row(c).Gap(8).AlignItems(ui.Center).Children(func() {
			ui.Text(c, T("当前环境")).FontSize(12)
			name := a.envNames[col.Name]
			if name == "" && len(col.EnvOrder) > 0 {
				name = col.EnvOrder[0]
				a.envNames[col.Name] = name
			}
			if len(col.EnvOrder) > 0 {
				ui.Select(c, &name, col.EnvOrder).Width(180).Label(T("选择环境"))
				if name != a.envNames[col.Name] {
					a.envNames[col.Name] = name
					a.remember()
				}
			} else {
				ui.Text(c, T("（无环境）")).FontSize(12).TextColor(t.TextMuted)
			}
		})
		ui.Row(c).Gap(6).AlignItems(ui.Center).Children(func() {
			ui.TextInput(c, &a.envNewName).Placeholder(T("新环境名")).Width(160).Label(T("新环境名"))
			if ui.Button(c, T("新建环境")).Label(T("新建环境")).Clicked() {
				env, err := createEnvironment(col, a.envNewName)
				if err != nil {
					a.setStatus(err.Error(), true)
				} else {
					a.envNames[col.Name] = env.Name
					a.envNewName = ""
					a.remember()
					a.setStatus(T("已新建环境 ")+env.Name, false)
				}
			}
		})
		env := col.Envs[a.envNames[col.Name]]
		if env == nil {
			ui.Text(c, T("这个集合还没有环境；可在上方新建，或放 environments/dev.yml。")).TextColor(t.TextMuted)
			a.globalsSection(c, col)
			return
		}
		ui.Row(c).Gap(6).AlignItems(ui.Center).Children(func() {
			ui.TextInput(c, &a.envRenameName).Placeholder(env.Name).Width(160).Label(T("环境新名称"))
			if ui.Button(c, T("重命名环境")).Label(T("重命名当前环境")).Clicked() {
				old := env.Name
				if err := renameEnvironment(col, old, a.envRenameName); err != nil {
					a.setStatus(err.Error(), true)
				} else {
					a.envNames[col.Name] = a.envRenameName
					if a.envNames[col.Name] == "" {
						a.envNames[col.Name] = old
					}
					a.envRenameName = ""
					a.remember()
					a.setStatus(T("已重命名环境"), false)
				}
			}
			if ui.Button(c, T("删除环境")).Label(T("删除当前环境")).Clicked() {
				if err := deleteEnvironment(col, env.Name); err != nil {
					a.setStatus(err.Error(), true)
				} else {
					delete(a.envNames, col.Name)
					if len(col.EnvOrder) > 0 {
						a.envNames[col.Name] = col.EnvOrder[0]
					}
					a.remember()
					a.setStatus(T("已删除环境"), false)
				}
			}
		})
		ui.Row(c).Gap(6).AlignItems(ui.Center).Children(func() {
			ui.TextInput(c, &a.envDraftName).Placeholder(T("变量名")).Width(150).Label(T("新变量名"))
			ui.TextInput(c, &a.envDraftVal).Placeholder(T("值")).Width(220).Label(T("新变量值"))
			if ui.PrimaryButton(c, T("添加环境变量")).Label(T("添加环境变量")).Clicked() {
				name := strings.TrimSpace(a.envDraftName)
				if name == "" {
					a.setStatus(T("变量名不能为空"), true)
				} else {
					env.set(name, a.envDraftVal)
					a.envDraftName, a.envDraftVal = "", ""
					a.setStatus(T("已更新 ")+name, false)
				}
			}
		})
		if env.SecretsErr != "" {
			ui.Text(c, T("敏感值解密失败：")+env.SecretsErr).FontSize(11).TextColor(t.Danger)
		}
		ui.Checkbox(c, &a.envShowSecret, T("显示敏感值")).Label(T("显示敏感值"))
		ui.Row(c).Gap(6).PaddingX(4).Children(func() {
			for _, h := range []string{T("启用"), T("名称"), T("值"), T("敏感"), ""} {
				ui.Text(c, h).Grow(1).FontSize(11).TextColor(t.TextMuted)
			}
		})
		for i := range env.Vars {
			i := i
			ui.Row(c).Gap(6).AlignItems(ui.Center).Children(func() {
				ui.Checkbox(c, &env.Vars[i].Enabled, "").Label(fmt.Sprintf(T("环境变量启用 %d"), i+1)).Width(42)
				ui.TextInput(c, &env.Vars[i].Name).Grow(1).Label(fmt.Sprintf(T("环境变量名 %d"), i+1))
				if env.Vars[i].Secret && !a.envShowSecret {
					ui.Text(c, "••••••").Grow(2).FontSize(12).TextColor(t.TextMuted).Label(fmt.Sprintf(T("环境变量值 %d（已隐藏）"), i+1))
				} else {
					ui.TextInput(c, &env.Vars[i].Value).Grow(2).Label(fmt.Sprintf(T("环境变量值 %d"), i+1))
				}
				ui.Checkbox(c, &env.Vars[i].Secret, T("敏感")).Label(fmt.Sprintf(T("环境变量敏感 %d"), i+1))
				if i > 0 {
					if ui.Button(c, "↑").Label(fmt.Sprintf(T("上移环境变量 %d"), i+1)).Width(20).Clicked() {
						env.Vars[i-1], env.Vars[i] = env.Vars[i], env.Vars[i-1]
					}
				}
				if i < len(env.Vars)-1 {
					if ui.Button(c, "↓").Label(fmt.Sprintf(T("下移环境变量 %d"), i+1)).Width(20).Clicked() {
						env.Vars[i], env.Vars[i+1] = env.Vars[i+1], env.Vars[i]
					}
				}
				if iconbutton.Button(c, iconClose, fmt.Sprintf(T("删除环境变量 %d"), i+1)).Clicked() {
					env.remove(env.Vars[i].Name)
				}
			})
		}
		ui.Row(c).Gap(8).Children(func() {
			if ui.Button(c, T("+ 添加变量")).Label(T("添加空环境变量")).Clicked() {
				env.Vars = append(env.Vars, KV{Enabled: true})
			}
			if ui.PrimaryButton(c, T("保存环境")).Label(T("保存环境变量")).Clicked() {
				if err := saveEnvironment(col, env); err != nil {
					a.setStatus(err.Error(), true)
				} else {
					a.setStatus(T("已保存环境 ")+env.Name, false)
				}
			}
		})
		a.globalsSection(c, col)
		ui.Row(c).Gap(8).Justify(ui.End).Children(func() {
			if ui.Button(c, T("完成")).Label(T("完成")).Clicked() {
				a.envOpen = false
			}
		})
	})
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

// globalsSection renders the read-only global variable mirror. It is separate
// from the environment editor because a collection with no environments still
// has globals, and the early return used to hide them.
func (a *app) globalsSection(c *ui.Context, col *collection) {
	t := c.Theme()
	ui.Text(c, T("全局变量（只读镜像）")).Bold().FontSize(12).PaddingY(4)
	ui.Row(c).Gap(8).AlignItems(ui.Center).Children(func() {
		ui.Textf(c, T("来自集合根目录 globals.yml，共 %d 条；优先级低于环境与请求变量，界面不会写回。"), len(col.Globals)).
			FontSize(11).TextColor(t.TextMuted).Grow(1)
		if ui.Button(c, T("刷新")).Label(T("刷新全局变量")).Clicked() {
			if err := a.reloadGlobals(col); err != nil {
				a.setStatus(T("刷新全局变量失败：")+err.Error(), true)
			} else {
				a.setStatus(fmt.Sprintf(T("已刷新全局变量，共 %d 条"), len(col.Globals)), false)
			}
		}
	})
	for _, v := range col.Globals {
		ui.Row(c).Gap(8).Children(func() {
			ui.Text(c, v.Name).Width(160).FontSize(12)
			ui.Text(c, globalDisplayValue(v)).Grow(1).FontSize(12).TextColor(t.TextMuted).Selectable()
			if !v.Enabled {
				ui.Text(c, T("已停用")).FontSize(10.5).TextColor(t.TextMuted)
			}
		})
	}
}
