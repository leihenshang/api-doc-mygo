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
func appModal(c *ui.Context, open *bool, body func()) {
	ui.Modal(c, open, func() {
		ui.Column(c).Gap(10).MaxHeightPercent(88).Children(body)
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
		title := "新建分组"
		if a.newFolderParent != "" {
			title = "新建子分组：" + a.newFolderParent
		}
		ui.Text(c, title).Bold().FontSize(16)
		ui.Text(c, "会创建目录并写入 folder.yml（info.name / type / seq）。").FontSize(11).TextColor(t.TextMuted)
		in := ui.TextInput(c, &a.newFolderName).Placeholder("分组名").Width(360).AutoFocus().Label("分组名")
		if in.Submitted() {
			a.newFolderAt(a.newFolderParent)
		}
		ui.Row(c).Gap(8).Justify(ui.End).Children(func() {
			if ui.Button(c, "取消").Label("取消新建分组").Clicked() {
				a.newFolderOpen = false
			}
			if ui.PrimaryButton(c, "创建").Label("确认新建分组").Clicked() {
				a.newFolderAt(a.newFolderParent)
			}
		})
	})
}

// renameDialog renames the request or document picked from a tree row menu.
func (a *app) renameDialog(c *ui.Context) {
	appModal(c, &a.renameOpen, func() {
		t := c.Theme()
		title := "重命名请求"
		if a.renameKind == "doc" {
			title = "重命名文档"
		}
		ui.Text(c, title).Bold().FontSize(16)
		ui.Text(c, "名称会同时改动文件名与内容里的 name。").FontSize(11).TextColor(t.TextMuted)
		in := ui.TextInput(c, &a.renameName).Placeholder("新名称").Width(360).AutoFocus().Label("新名称")
		if in.Submitted() {
			a.applyRename()
		}
		ui.Row(c).Gap(8).Justify(ui.End).Children(func() {
			if ui.Button(c, "取消").Label("取消重命名").Clicked() {
				a.renameOpen = false
			}
			if ui.PrimaryButton(c, "重命名").Label("确认重命名").Clicked() {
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
				action = "删除"
			}
			if ui.Button(c, "取消").Label("取消" + action).Clicked() {
				a.confirmOpen, a.confirmRun, a.confirmOK = false, nil, ""
			}
			if ui.PrimaryButton(c, action).Label("确认" + action).Clicked() {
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
		ui.Text(c, "命令").Bold().FontSize(16)
		before := a.paletteQuery
		in := ui.TextInput(c, &a.paletteQuery).Placeholder("搜索请求、环境、命令").Width(420).AutoFocus().Label("命令搜索")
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
				ui.Text(c, "没有匹配项").FontSize(12).TextColor(t.TextMuted).Padding(8)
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
			ui.Text(c, "↑↓ 选择 · Enter 执行 · Esc 关闭").FontSize(11).TextColor(t.TextMuted).Grow(1)
			if ui.Button(c, "关闭").Label("关闭命令面板").Clicked() {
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
		ui.Text(c, "设置").Bold().FontSize(16)
		ui.Row(c).Grow(1).Gap(12).Children(func() {
			ui.Column(c).Width(120).Gap(2).Children(func() {
				for i, label := range []string{"外观", "网络", "本地", "同步", "MCP", "关于"} {
					i, label := i, label
					b := ui.ButtonBase(c).Label("设置分区："+label).Height(appControlHeight).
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
			ui.Scroll(c).Grow(1).MinWidth(0).Children(func() {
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
			if ui.Button(c, "保存").Label("保存设置").Clicked() {
				a.saveSettings()
				if client, err := newHTTPClient(a.prefs); err == nil {
					a.client = client
				}
				a.setStatus("设置已保存", false)
			}
			if ui.PrimaryButton(c, "完成").Label("关闭设置").Clicked() {
				a.settingsOpen = false
			}
		})
	})
}

func (a *app) settingsAppearance(c *ui.Context) {
	t := c.Theme()
	ui.Text(c, "外观").Bold().FontSize(12)
	mode := themeIndex(a.themeSource)
	if ui.Segmented(c, &mode, "跟随系统", "浅色", "深色").Label("外观").Changed() {
		a.applyThemeIndex(mode)
	}
	ui.Text(c, "界面缩放").Bold().FontSize(12)
	zoom := zoomLabel(a.zoom)
	ui.Select(c, &zoom, zoomLabels).Width(140).Label("界面缩放")
	if zoom != zoomLabel(a.zoom) {
		a.zoom = zoomValue(zoom)
		a.remember()
		c.SetZoom(a.zoom)
	}
	ui.Text(c, "分栏与窗口").Bold().FontSize(12)
	if ui.Checkbox(c, &a.prefs.SplitSideBySide, "左右分栏").Label("左右分栏").Changed() {
		a.applySplitSettings()
	}
	docSplit := float64(a.prefs.DocSplit)
	if ui.NumberInput(c, &docSplit, 10, 90, 1).Label("文档分屏比例").Changed() {
		a.prefs.DocSplit = float32(docSplit)
		if tb := a.activeTab(); tb != nil && tb.isDoc() {
			a.docSplits[tb.Doc.ID] = float32(docSplit)
			if tb.Md != nil {
				tb.Md.splitPercent = float32(docSplit)
			}
		}
	}
	ui.Checkbox(c, &a.prefs.StartWindowed, "启动时窗口化").Label("启动时窗口化")
	ui.Checkbox(c, &a.prefs.CloseToTray, "关闭到托盘").Label("关闭到托盘")
	ui.Checkbox(c, &a.lineNumbers, "编辑器行号").Label("编辑器行号")
	ui.Checkbox(c, &a.urlHighlight, "地址栏变量高亮").Label("地址栏变量高亮")
	ui.Text(c, "文档与响应").Bold().FontSize(12)
	mdMode := a.prefs.MdEditorMode
	if mdMode == "" {
		mdMode = "rich"
	}
	ui.Select(c, &mdMode, []string{"rich", "source", "preview", "split"}).Width(140).Label("Markdown 默认模式")
	if mdMode != a.prefs.MdEditorMode {
		a.prefs.MdEditorMode = mdMode
		mdDefaultMode = mdModeFromName(mdMode)
	}
	capMiB := float64(a.prefs.MaxResponseMB())
	if ui.NumberInput(c, &capMiB, 1, 200, 1).Label("响应读取上限（MB）").Changed() {
		a.prefs.MaxResponseMiB = int(capMiB)
		setMaxResponseMiB(a.prefs.MaxResponseMiB)
	}
	ui.Text(c, "两项都立即生效；默认模式只影响新打开的文档。").FontSize(11).TextColor(t.TextMuted)
	ui.Text(c, "顶栏").Bold().FontSize(12)
	current := "融合（-titlebar hidden）"
	if a.titlebarMode == "default" {
		current = "系统标题栏（-titlebar default）"
	}
	ui.Text(c, "当前："+current).FontSize(12)
	ui.Text(c, "运行中不能切换；用 -titlebar 参数启动另一种模式。").FontSize(11).TextColor(t.TextMuted)
}

func (a *app) settingsNetwork(c *ui.Context) {
	t := c.Theme()
	ui.Text(c, "网络").Bold().FontSize(12)
	timeout := float64(a.prefs.TimeoutSec)
	if ui.NumberInput(c, &timeout, 0, 300, 1).Label("默认超时（秒）").Changed() {
		a.prefs.TimeoutSec = int(timeout)
	}
	ui.TextInput(c, &a.prefs.Proxy).Placeholder("http://127.0.0.1:7890").Width(340).Label("代理")
	ui.TextInput(c, &a.prefs.ClientCert).Placeholder("客户端证书路径").Width(340).Label("mTLS 证书")
	ui.TextInput(c, &a.prefs.ClientKey).Placeholder("客户端私钥路径").Width(340).Label("mTLS 私钥")
	ui.Checkbox(c, &a.prefs.NoFollowRedirects, "不跟随重定向").Label("不跟随重定向")
	ui.Checkbox(c, &a.prefs.InsecureSSL, "忽略证书校验").Label("忽略证书校验")
	ui.Checkbox(c, &a.prefs.NoCookiePersist, "不持久化 Cookie").Label("不持久化 Cookie")
	ui.Checkbox(c, &a.prefs.NoSealSecrets, "不加密敏感值").Label("不加密敏感值")
	ui.Text(c, "修改后点「保存」，新的发送任务会使用新的客户端。").FontSize(11).TextColor(t.TextMuted)
}

func (a *app) settingsLocal(c *ui.Context) {
	t := c.Theme()
	ui.Text(c, "本地").Bold().FontSize(12)
	ui.Checkbox(c, &a.prefs.NoAutoSave, "关闭自动保存").Label("关闭自动保存")
	autoSave := float64(a.prefs.AutoSaveSec)
	if ui.NumberInput(c, &autoSave, 1, 600, 1).Label("自动保存间隔（秒）").Changed() {
		a.prefs.AutoSaveSec = int(autoSave)
	}
	ui.TextInput(c, &a.prefs.CollectionRoot).Placeholder("新建集合默认根目录").Width(340).Label("默认集合根")
	sortMode := float64(a.prefs.SortMode)
	if ui.NumberInput(c, &sortMode, 0, 5, 1).Label("集合排序模式").Changed() {
		a.prefs.SortMode = int(sortMode)
	}
	ui.Checkbox(c, &a.prefs.MockEnabled, "启动 Mock").Label("启动 Mock")
	ui.TextInput(c, &a.prefs.MockAddr).Placeholder("127.0.0.1:2027").Width(220).Label("Mock 地址")
	ui.Row(c).Gap(8).Children(func() {
		mock := "启动 Mock"
		if a.mockOn {
			mock = "停止 Mock"
		}
		if ui.Button(c, mock).Label(mock).Clicked() {
			a.toggleMock()
		}
		tray := "托盘：关"
		if a.tray != nil {
			tray = "托盘：开"
		}
		if ui.Button(c, tray).Label("切换托盘").Clicked() {
			a.toggleTray()
		}
		if ui.Button(c, "快捷键").Label("快捷键").Clicked() {
			a.settingsOpen = false
			a.shortcutsOpen = true
		}
	})
	ui.Textf(c, "最近集合：%d 个 · 环境覆盖：%d 个 · Mock 目录：%d 个",
		len(a.prefs.RecentCollections), len(a.prefs.Envs), len(a.prefs.MockDirs)).FontSize(11).TextColor(t.TextMuted)
}

func (a *app) settingsSync(c *ui.Context) {
	t := c.Theme()
	ui.Text(c, "同步").Bold().FontSize(12)
	ui.TextInput(c, &a.prefs.UpdateRepo).Placeholder("https://github.com/owner/repo").Width(420).Label("更新/同步仓库")
	ui.TextInput(c, &a.prefs.LastCollection).Placeholder("上次打开的集合").Width(420).Label("上次集合")
	active := float64(a.prefs.ActiveCollection)
	if ui.NumberInput(c, &active, 0, 20, 1).Label("活动集合序号").Changed() {
		a.prefs.ActiveCollection = int(active)
	}
	recent := strings.Join(a.prefs.RecentCollections, "; ")
	if ui.TextInput(c, &recent).Placeholder("集合路径，分号分隔").Width(420).Label("最近集合").Changed() {
		a.prefs.RecentCollections = splitList(recent)
	}
	col := a.currentCollection()
	if col != nil && col.Dir != "" {
		b := col.Binding
		if b.isBound() {
			ui.Textf(c, "当前根已绑定：项目 %d · %s（%s）", b.ProjectID, b.modeLabel(), b.ServerURL).FontSize(11).TextColor(t.TextMuted)
		} else {
			ui.Text(c, "当前根未绑定同步项目。").FontSize(11).TextColor(t.TextMuted)
		}
		ui.Row(c).Gap(8).Children(func() {
			if ui.Button(c, "打开同步面板").Label("打开同步面板").Clicked() {
				a.settingsOpen = false
				a.syncOpen = true
			}
			if ui.Button(c, "重建索引").Label("重建索引").Clicked() {
				a.rebuildIndex(col)
			}
		})
	}
	ui.Text(c, "同步面板也在状态栏「同步状态」；绑定信息写在各集合目录的 .sync.json。").FontSize(11).TextColor(t.TextMuted)
}

func (a *app) settingsMCP(c *ui.Context) {
	t := c.Theme()
	ui.Text(c, "MCP").Bold().FontSize(12)
	ui.Checkbox(c, &a.prefs.MCPEnabled, "启用 MCP").Label("启用 MCP")
	ui.TextInput(c, &a.prefs.MCPAddr).Placeholder("127.0.0.1:3010").Width(280).Label("MCP 地址")
	ui.Checkbox(c, &a.prefs.MCPReadOnly, "只读模式").Label("MCP 只读模式")
	ui.TextInput(c, &a.prefs.MCPToken).Placeholder("访问令牌").Width(360).Label("MCP 令牌")
	origins := strings.Join(a.prefs.MCPAllowOrigins, ", ")
	if ui.TextInput(c, &origins).Placeholder("允许来源，逗号分隔").Width(360).Label("MCP 允许来源").Changed() {
		a.prefs.MCPAllowOrigins = splitList(origins)
	}
	ui.Checkbox(c, &a.prefs.MCPConsentDisabled, "关闭授权确认").Label("关闭 MCP 授权确认")
	groups := strings.Join(a.prefs.MCPGroups, ", ")
	if ui.TextInput(c, &groups).Placeholder("工具分组，逗号分隔").Width(360).Label("MCP 分组").Changed() {
		a.prefs.MCPGroups = splitList(groups)
	}
	allow := strings.Join(a.prefs.MCPAllow, ", ")
	if ui.TextInput(c, &allow).Placeholder("允许工具，逗号分隔").Width(360).Label("MCP 允许工具").Changed() {
		a.prefs.MCPAllow = splitList(allow)
	}
	ui.Text(c, "工具服务本体在 O 系列接入；这里先保存设置。").FontSize(11).TextColor(t.TextMuted)
}

func (a *app) settingsAbout(c *ui.Context) {
	t := c.Theme()
	ui.Text(c, "关于").Bold().FontSize(12)
	ui.Text(c, "api-doc-mygo "+appVersion).FontSize(13).Bold()
	ui.Text(c, "MyGo 原生 UI 验证版；集合格式来自 api-doc-go-share。").FontSize(12).TextColor(t.TextMuted)
	repo := a.prefs.UpdateRepo
	if repo == "" {
		repo = "未配置（设置 → 同步 填写仓库地址）"
	}
	ui.Text(c, "仓库："+repo).FontSize(11).TextColor(t.TextMuted).Selectable()
	ui.Text(c, "许可：THIRD_PARTY_NOTICES.md（第三方依赖、资源与发布许可）").FontSize(11).TextColor(t.TextMuted)
	ui.Text(c, "配置：settings.json（0600，原子写）；旧 session.json 仅迁移。").FontSize(11).TextColor(t.TextMuted)
	if a.aboutStatus != "" {
		ui.Text(c, a.aboutStatus).FontSize(11).TextColor(t.TextMuted)
	}
	ui.Row(c).Gap(8).Children(func() {
		if ui.Button(c, "检查更新").Label("检查更新").Clicked() {
			a.checkUpdates()
		}
		if a.updateURL != "" && ui.Button(c, "打开发布页").Label("打开发布页").Clicked() {
			a.openReleasePage()
		}
		if ui.Button(c, "复制仓库").Label("复制仓库地址").Clicked() {
			mygo.Clipboard.WriteText(a.prefs.UpdateRepo)
			a.setStatus("已复制仓库地址", false)
		}
		if ui.Button(c, "复制许可路径").Label("复制许可路径").Clicked() {
			mygo.Clipboard.WriteText("THIRD_PARTY_NOTICES.md")
			a.setStatus("已复制许可路径", false)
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
			if ui.PrimaryButton(c, "知道了").Label("关闭占位面板").Clicked() {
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
			ui.Text(c, "请先打开集合。").TextColor(t.TextMuted)
			return
		}
		ui.Text(c, "环境与变量").Bold().FontSize(16)
		ui.Text(c, "发送前按顺序替换 {{变量}}：请求级变量优先，其次环境变量；敏感值写入 .secrets.yml。").FontSize(11).TextColor(t.TextMuted)
		ui.Row(c).Gap(8).AlignItems(ui.Center).Children(func() {
			ui.Text(c, "当前环境").FontSize(12)
			name := a.envNames[col.Name]
			if name == "" && len(col.EnvOrder) > 0 {
				name = col.EnvOrder[0]
				a.envNames[col.Name] = name
			}
			if len(col.EnvOrder) > 0 {
				ui.Select(c, &name, col.EnvOrder).Width(180).Label("选择环境")
				if name != a.envNames[col.Name] {
					a.envNames[col.Name] = name
					a.remember()
				}
			} else {
				ui.Text(c, "（无环境）").FontSize(12).TextColor(t.TextMuted)
			}
		})
		ui.Row(c).Gap(6).AlignItems(ui.Center).Children(func() {
			ui.TextInput(c, &a.envNewName).Placeholder("新环境名").Width(160).Label("新环境名")
			if ui.Button(c, "新建环境").Label("新建环境").Clicked() {
				env, err := createEnvironment(col, a.envNewName)
				if err != nil {
					a.setStatus(err.Error(), true)
				} else {
					a.envNames[col.Name] = env.Name
					a.envNewName = ""
					a.remember()
					a.setStatus("已新建环境 "+env.Name, false)
				}
			}
		})
		env := col.Envs[a.envNames[col.Name]]
		if env == nil {
			ui.Text(c, "这个集合还没有环境；可在上方新建，或放 environments/dev.yml。").TextColor(t.TextMuted)
			a.globalsSection(c, col)
			return
		}
		ui.Row(c).Gap(6).AlignItems(ui.Center).Children(func() {
			ui.TextInput(c, &a.envRenameName).Placeholder(env.Name).Width(160).Label("环境新名称")
			if ui.Button(c, "重命名环境").Label("重命名当前环境").Clicked() {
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
					a.setStatus("已重命名环境", false)
				}
			}
			if ui.Button(c, "删除环境").Label("删除当前环境").Clicked() {
				if err := deleteEnvironment(col, env.Name); err != nil {
					a.setStatus(err.Error(), true)
				} else {
					delete(a.envNames, col.Name)
					if len(col.EnvOrder) > 0 {
						a.envNames[col.Name] = col.EnvOrder[0]
					}
					a.remember()
					a.setStatus("已删除环境", false)
				}
			}
		})
		ui.Row(c).Gap(6).AlignItems(ui.Center).Children(func() {
			ui.TextInput(c, &a.envDraftName).Placeholder("变量名").Width(150).Label("新变量名")
			ui.TextInput(c, &a.envDraftVal).Placeholder("值").Width(220).Label("新变量值")
			if ui.PrimaryButton(c, "添加环境变量").Label("添加环境变量").Clicked() {
				name := strings.TrimSpace(a.envDraftName)
				if name == "" {
					a.setStatus("变量名不能为空", true)
				} else {
					env.set(name, a.envDraftVal)
					a.envDraftName, a.envDraftVal = "", ""
					a.setStatus("已更新 "+name, false)
				}
			}
		})
		if env.SecretsErr != "" {
			ui.Text(c, "敏感值解密失败："+env.SecretsErr).FontSize(11).TextColor(t.Danger)
		}
		ui.Checkbox(c, &a.envShowSecret, "显示敏感值").Label("显示敏感值")
		ui.Row(c).Gap(6).PaddingX(4).Children(func() {
			for _, h := range []string{"启用", "名称", "值", "敏感", ""} {
				ui.Text(c, h).Grow(1).FontSize(11).TextColor(t.TextMuted)
			}
		})
		for i := range env.Vars {
			i := i
			ui.Row(c).Gap(6).AlignItems(ui.Center).Children(func() {
				ui.Checkbox(c, &env.Vars[i].Enabled, "").Label(fmt.Sprintf("环境变量启用 %d", i+1)).Width(42)
				ui.TextInput(c, &env.Vars[i].Name).Grow(1).Label(fmt.Sprintf("环境变量名 %d", i+1))
				if env.Vars[i].Secret && !a.envShowSecret {
					ui.Text(c, "••••••").Grow(2).FontSize(12).TextColor(t.TextMuted).Label(fmt.Sprintf("环境变量值 %d（已隐藏）", i+1))
				} else {
					ui.TextInput(c, &env.Vars[i].Value).Grow(2).Label(fmt.Sprintf("环境变量值 %d", i+1))
				}
				ui.Checkbox(c, &env.Vars[i].Secret, "敏感").Label(fmt.Sprintf("环境变量敏感 %d", i+1))
				if i > 0 {
					if ui.Button(c, "↑").Label(fmt.Sprintf("上移环境变量 %d", i+1)).Width(20).Clicked() {
						env.Vars[i-1], env.Vars[i] = env.Vars[i], env.Vars[i-1]
					}
				}
				if i < len(env.Vars)-1 {
					if ui.Button(c, "↓").Label(fmt.Sprintf("下移环境变量 %d", i+1)).Width(20).Clicked() {
						env.Vars[i], env.Vars[i+1] = env.Vars[i+1], env.Vars[i]
					}
				}
				if iconbutton.Button(c, iconClose, fmt.Sprintf("删除环境变量 %d", i+1)).Clicked() {
					env.remove(env.Vars[i].Name)
				}
			})
		}
		ui.Row(c).Gap(8).Children(func() {
			if ui.Button(c, "+ 添加变量").Label("添加空环境变量").Clicked() {
				env.Vars = append(env.Vars, KV{Enabled: true})
			}
			if ui.PrimaryButton(c, "保存环境").Label("保存环境变量").Clicked() {
				if err := saveEnvironment(col, env); err != nil {
					a.setStatus(err.Error(), true)
				} else {
					a.setStatus("已保存环境 "+env.Name, false)
				}
			}
		})
		a.globalsSection(c, col)
		ui.Row(c).Gap(8).Justify(ui.End).Children(func() {
			if ui.Button(c, "完成").Label("完成").Clicked() {
				a.envOpen = false
			}
		})
	})
}

func (a *app) historyDialog(c *ui.Context) {
	appModal(c, &a.historyOpen, func() {
		t := c.Theme()
		ui.Text(c, "请求历史").Bold().FontSize(16)
		ui.Text(c, fmt.Sprintf("共 %d 条，最多保留 %d 条；JSONL 持久化，按根隔离。", len(a.history), historyLimit)).FontSize(11).TextColor(t.TextMuted)
		ui.Row(c).Gap(8).AlignItems(ui.Center).Children(func() {
			ui.TextInput(c, &a.historyFilter).Placeholder("过滤 URL / 方法 / 状态码").Width(300).Label("历史过滤")
			ui.Checkbox(c, &a.historyAllRoots, "显示全部根").Label("显示全部根")
			ui.Text(c, "范围："+a.historyRootLabel()).FontSize(11).TextColor(t.TextMuted)
			if ui.Button(c, "清空历史").Label("清空请求历史").Clicked() {
				a.clearHistory()
			}
		})
		rows := a.historyMatches(a.historyFilter)
		if a.historySelected >= len(rows) {
			a.historySelected = max(0, len(rows)-1)
		}
		ui.Row(c).Grow(1).Gap(10).Children(func() {
			ui.Scroll(c).Width(420).MinHeight(180).MaxHeight(360).Children(func() {
				if len(rows) == 0 {
					ui.Text(c, "没有匹配的记录。").TextColor(t.TextMuted)
				}
				for i, h := range rows {
					i, h := i, h
					b := ui.ButtonBase(c).Label(fmt.Sprintf("历史记录 %d", i+1)).FillWidth().Padding(4, 8).Radius(4)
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
				ui.Column(c).Grow(1).Gap(6).Children(func() {
					ui.Textf(c, "%s %s", h.Method, h.URL).Bold().Selectable()
					meta := h.summary() + " · " + h.At.Format("2006-01-02 15:04:05")
					if h.RootName != "" {
						meta = h.RootName + " · " + meta
					}
					ui.Text(c, meta).FontSize(11).TextColor(t.TextMuted)
					if h.ReqName != "" {
						ui.Text(c, "原请求："+h.ReqName).FontSize(11).TextColor(t.TextMuted)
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
						notes = append(notes, "已截断")
					}
					if h.Binary {
						notes = append(notes, "二进制（base64 预览）")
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
						ui.Textf(c, "响应头快照（%d）", len(h.Headers)).FontSize(10.5).TextColor(t.TextMuted)
						ui.Scroll(c).MaxHeight(80).Children(func() {
							for _, kv := range h.Headers {
								ui.Text(c, kv.Name+": "+kv.Value).Font("monospace").FontSize(10.5).SingleLine().TextColor(t.TextMuted).Selectable()
							}
						})
					}
					ui.Row(c).Gap(8).Children(func() {
						if h.ReqID != "" {
							if ui.Button(c, "定位原请求").Label("定位原请求").Clicked() {
								if !a.locateHistoryRequest(h) {
									a.setStatus("原请求已不存在，可改为从历史新建", true)
								}
							}
						}
						if ui.PrimaryButton(c, "回到请求").Label("从历史回到请求").Clicked() {
							a.reopenHistory(h)
						}
					})
				})
			}
		})
		ui.Row(c).Gap(8).Justify(ui.End).Children(func() {
			if ui.Button(c, "关闭").Label("关闭历史").Clicked() {
				a.historyOpen = false
			}
		})
	})
}

func (a *app) openCollectionDialog(c *ui.Context) {
	appModal(c, &a.newColOpen, func() {
		ui.Text(c, "打开集合目录").Bold().FontSize(16)
		ui.Text(c, "目录里必须有 opencollection.yml；支持多根同时打开。").FontSize(11).TextColor(c.Theme().TextMuted)
		ui.TextInput(c, &a.newColDir).Placeholder("/path/to/collection").Width(420).Label("集合目录")
		ui.Row(c).Gap(8).Children(func() {
			if ui.Button(c, "选择当前目录").Label("选择当前目录").Clicked() {
				if wd, err := os.Getwd(); err == nil {
					a.newColDir = wd
				}
			}
			if ui.Button(c, "浏览…").Label("浏览集合目录").Clicked() {
				// Fill the field from the system picker, so the user can still
				// review the path before opening it. Dialogs block, so it runs
				// off the UI goroutine; the result comes back via Update.
				win := a.win
				go func() {
					paths, err := pickDirectory(win, "选择集合目录")
					if err != nil {
						fail := func() { a.setStatus("选择目录失败："+err.Error(), true) }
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
			if ui.Button(c, "取消").Label("取消打开集合").Clicked() {
				a.newColOpen = false
			}
			if ui.PrimaryButton(c, "打开").Label("确认打开集合").Clicked() {
				a.addCollection(strings.TrimSpace(a.newColDir))
			}
		})
	})
}

func (a *app) saveAsDialog(c *ui.Context) {
	appModal(c, &a.saveAsOpen, func() {
		ui.Text(c, "另存为请求").Bold().FontSize(16)
		ui.TextInput(c, &a.saveAsName).Placeholder("请求名").Width(320).AutoFocus().Label("另存为名称")
		ui.Row(c).Gap(8).Justify(ui.End).Children(func() {
			if ui.Button(c, "取消").Label("取消另存为").Clicked() {
				a.saveAsOpen = false
			}
			if ui.PrimaryButton(c, "保存").Label("确认另存为").Clicked() {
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
		ui.Text(c, "新建 MD 文档").Bold().FontSize(16)
		ui.Text(c, "文档保存为集合内的 .md 文件，含 uid/name/seq frontmatter。").FontSize(11).TextColor(t.TextMuted)
		locs, folders := docLocations(a.currentCollection())
		if a.newDocLoc == "" {
			a.newDocLoc = locLabel(a.newDocFolder)
		}
		ui.Row(c).Gap(8).AlignItems(ui.Center).Children(func() {
			ui.Text(c, "位置").FontSize(12)
			ui.Select(c, &a.newDocLoc, locs).Width(240).Label("文档位置")
		})

		in := ui.TextInput(c, &a.newDocName).Placeholder("文档名").Width(320).AutoFocus().Label("文档名称")
		if in.Submitted() || ui.PrimaryButton(c, "创建并打开").Label("确认新建文档").Clicked() {
			idx := indexOf(locs, a.newDocLoc)
			folder := ""
			if idx >= 0 && idx < len(folders) {
				folder = folders[idx]
			}
			a.newDocAt(folder, a.newDocName)
		}
		ui.Row(c).Gap(8).Justify(ui.End).Children(func() {
			if ui.Button(c, "取消").Label("取消新建文档").Clicked() {
				a.newDocOpen = false
			}
		})
	})
}

func (a *app) findDialog(c *ui.Context) {
	appModal(c, &a.findOpen, func() {
		ui.Text(c, "查找响应正文").Bold().FontSize(16)
		in := ui.TextInput(c, &a.findText).Placeholder("文本").Width(320).AutoFocus().Label("查找内容")
		ui.Checkbox(c, &a.findCase, "区分大小写").Label("查找区分大小写")
		ui.Checkbox(c, &a.findRegex, "正则").Label("查找使用正则")
		text := a.responseSearchText()
		matches := findMatches(text, a.findText, a.findCase, a.findRegex)
		ui.Textf(c, "命中 %d 处", len(matches)).FontSize(11).TextColor(c.Theme().TextMuted)
		ui.Row(c).Gap(8).Children(func() {
			if ui.Button(c, "上一处").Label("查找上一处").Clicked() {
				a.findStep(-1, len(matches))
			}
			if ui.Button(c, "下一处").Label("查找下一处").Clicked() {
				a.findStep(1, len(matches))
			}
		})
		if in.Submitted() || ui.PrimaryButton(c, "完成").Label("完成查找").Clicked() {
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
			ui.Text(c, "基于 mygo 原生 UI（github.com/egoist/mygo）的 api-doc-go client 验证版。").FontSize(12)
			ui.Text(c, "覆盖：集合树 / 多根 / 过滤排序 / 请求九分段 / 变量替换 / 真实发送 / 断言 / 响应查看 / 历史 / 本地 Mock。").FontSize(12)
			repo := a.prefs.UpdateRepo
			if repo == "" {
				repo = "未配置（设置 → 同步）"
			}
			ui.Text(c, "仓库："+repo).FontSize(11).TextColor(t.TextMuted).Selectable()
			ui.Text(c, "许可：THIRD_PARTY_NOTICES.md").FontSize(11).TextColor(t.TextMuted)
			if a.aboutStatus != "" {
				ui.Text(c, a.aboutStatus).FontSize(11).TextColor(t.TextMuted)
			}
			ui.Row(c).Gap(8).Children(func() {
				if ui.Button(c, "检查更新").Label("检查更新").Clicked() {
					a.checkUpdates()
				}
				if ui.Button(c, "复制仓库").Label("复制仓库地址").Clicked() {
					mygo.Clipboard.WriteText(a.prefs.UpdateRepo)
					a.setStatus("已复制仓库地址", false)
				}
				if ui.Button(c, "复制许可路径").Label("复制许可路径").Clicked() {
					mygo.Clipboard.WriteText("THIRD_PARTY_NOTICES.md")
					a.setStatus("已复制许可路径", false)
				}
			})
			ui.Row(c).Gap(8).Justify(ui.End).Children(func() {
				if ui.Button(c, "关闭").Label("关闭关于").Clicked() {
					a.aboutOpen = false
				}
			})
		})
	})
}

func (a *app) shortcutsDialog(c *ui.Context) {
	appModal(c, &a.shortcutsOpen, func() {
		ui.Text(c, "快捷键").Bold().FontSize(16)
		for _, line := range []string{
			"Ctrl/Cmd+Shift+Enter — 发送请求",
			"Ctrl/Cmd+S — 保存当前请求或文档",
			"Ctrl/Cmd+K — 打开命令面板",
			"Ctrl/Cmd+F — 查找响应正文（按钮入口）",
			"Esc — 关闭弹窗",
		} {
			ui.Text(c, line).FontSize(12)
		}
		ui.Row(c).Gap(8).Justify(ui.End).Children(func() {
			if ui.Button(c, "关于").Label("关于").Clicked() {
				a.shortcutsOpen, a.aboutOpen = false, true
			}
			if ui.Button(c, "关闭").Label("关闭快捷键").Clicked() {
				a.shortcutsOpen = false
			}
		})
	})
}

func paletteGroup(cmd command) string {
	switch {
	case strings.HasPrefix(cmd.label, "打开文档："):
		return "文档"
	case strings.HasPrefix(cmd.label, "打开："):
		return "请求"
	default:
		return "命令"
	}
}

// docLocations returns the labels and folder values offered by the new-doc
// dialog. Folder "" means the collection's docs/ directory; "." is its root.
func docLocations(c *collection) ([]string, []string) {
	labels := []string{"docs/（默认）", "集合根"}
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
		return "docs/（默认）"
	case folder == ".":
		return "集合根"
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
	ui.Text(c, "全局变量（只读镜像）").Bold().FontSize(12).PaddingY(4)
	ui.Row(c).Gap(8).AlignItems(ui.Center).Children(func() {
		ui.Textf(c, "来自集合根目录 globals.yml，共 %d 条；优先级低于环境与请求变量，界面不会写回。", len(col.Globals)).
			FontSize(11).TextColor(t.TextMuted).Grow(1)
		if ui.Button(c, "刷新").Label("刷新全局变量").Clicked() {
			if err := a.reloadGlobals(col); err != nil {
				a.setStatus("刷新全局变量失败："+err.Error(), true)
			} else {
				a.setStatus(fmt.Sprintf("已刷新全局变量，共 %d 条", len(col.Globals)), false)
			}
		}
	})
	for _, v := range col.Globals {
		ui.Row(c).Gap(8).Children(func() {
			ui.Text(c, v.Name).Width(160).FontSize(12)
			ui.Text(c, globalDisplayValue(v)).Grow(1).FontSize(12).TextColor(t.TextMuted).Selectable()
			if !v.Enabled {
				ui.Text(c, "已停用").FontSize(10.5).TextColor(t.TextMuted)
			}
		})
	}
}
