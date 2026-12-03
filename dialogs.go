package main

import (
	"fmt"
	"os"
	"strings"

	"api-doc-mygo/internal/iconbutton"

	"github.com/egoist/mygo/ui"
)

func (a *app) dialogs(c *ui.Context) {
	a.envDialog(c)
	a.historyDialog(c)
	a.openCollectionDialog(c)
	a.saveAsDialog(c)
	a.newDocDialog(c)
	a.newFolderDialog(c)
	a.renameDialog(c)
	a.confirmDialog(c)
	a.paletteDialog(c)
	a.settingsDialog(c)
	a.mcpPanel(c)
	a.findDialog(c)
	a.aboutDialog(c)
	a.shortcutsDialog(c)
}

// newFolderDialog creates a folder (and its folder.yml) from the tree menus.
func (a *app) newFolderDialog(c *ui.Context) {
	ui.Modal(c, &a.newFolderOpen, func() {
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
	ui.Modal(c, &a.renameOpen, func() {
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
	ui.Modal(c, &a.confirmOpen, func() {
		t := c.Theme()
		ui.Text(c, a.confirmTitle).Bold().FontSize(16)
		ui.Text(c, a.confirmText).FontSize(12).TextColor(t.TextMuted)
		ui.Row(c).Gap(8).Justify(ui.End).Children(func() {
			if ui.Button(c, "取消").Label("取消删除").Clicked() {
				a.confirmOpen, a.confirmRun = false, nil
			}
			if ui.PrimaryButton(c, "删除").Label("确认删除").Clicked() {
				run := a.confirmRun
				a.confirmOpen, a.confirmRun = false, nil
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
	ui.Modal(c, &a.paletteOpen, func() {
		t := c.Theme()
		ui.Text(c, "命令").Bold().FontSize(16)
		in := ui.TextInput(c, &a.paletteQuery).Placeholder("搜索请求、环境、命令").Width(420).AutoFocus().Label("命令搜索")
		actions := a.paletteCommands()
		ui.Scroll(c).MinHeight(120).MaxHeight(360).Children(func() {
			if len(actions) == 0 {
				ui.Text(c, "没有匹配项").FontSize(12).TextColor(t.TextMuted).Padding(8)
				return
			}
			for i, cmd := range actions {
				i, cmd := i, cmd
				c.Key(fmt.Sprintf("cmd-%d", i))
				row := ui.ButtonBase(c).Label(cmd.label).Padding(6, 8).Radius(t.Radius).FillWidth()
				if row.Hovered() {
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
		if in.Submitted() && len(actions) > 0 {
			a.runCommand(actions[0])
		}
		ui.Row(c).Gap(8).AlignItems(ui.Center).Children(func() {
			ui.Text(c, "Enter 执行第一项 · Esc 关闭").FontSize(11).TextColor(t.TextMuted).Grow(1)
			if ui.Button(c, "关闭").Label("关闭命令面板").Clicked() {
				a.paletteOpen = false
			}
		})
	})
}

// settingsDialog holds the appearance choice and the runtime behaviours. The
// title bar style itself is a launch flag: mygo fixes it when the window is
// created, so the dialog reports it instead of pretending to switch it.
func (a *app) settingsDialog(c *ui.Context) {
	ui.Modal(c, &a.settingsOpen, func() {
		t := c.Theme()
		ui.Text(c, "设置").Bold().FontSize(16)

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
		ui.Text(c, "缩放后按新尺寸重新排版，文字与图标保持清晰；比例会记住。").FontSize(11).TextColor(t.TextMuted)

		ui.Text(c, "顶栏").Bold().FontSize(12)
		current := "融合（-titlebar hidden）"
		if a.titlebarMode == "default" {
			current = "系统标题栏（-titlebar default）"
		}
		ui.Text(c, "当前："+current).FontSize(12)
		ui.Text(c, "运行中不能切换；用 -titlebar 参数启动另一种模式。").FontSize(11).TextColor(t.TextMuted)

		ui.Text(c, "行为").Bold().FontSize(12)
		ui.Checkbox(c, &a.urlHighlight, "地址栏变量高亮").Label("地址栏变量高亮")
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

		ui.Row(c).Gap(8).Justify(ui.End).Children(func() {
			if ui.PrimaryButton(c, "完成").Label("关闭设置").Clicked() {
				a.settingsOpen = false
			}
		})
	})
}

func (a *app) envDialog(c *ui.Context) {
	ui.Modal(c, &a.envOpen, func() {
		t := c.Theme()
		col := a.currentCollection()
		if col == nil || len(col.EnvOrder) == 0 {
			ui.Text(c, "这个集合没有环境。磁盘集合可放 environments/dev.yml。").TextColor(t.TextMuted)
			return
		}
		ui.Text(c, "环境与变量").Bold().FontSize(16)
		ui.Text(c, "发送前按顺序替换 {{变量}}：请求级变量优先，其次环境变量。").FontSize(11).TextColor(t.TextMuted)
		ui.Row(c).Gap(8).AlignItems(ui.Center).Children(func() {
			ui.Text(c, "当前环境").FontSize(12)
			name := a.envNames[col.Name]
			ui.Select(c, &name, col.EnvOrder).Width(180).Label("选择环境")
			if name != a.envNames[col.Name] {
				a.envNames[col.Name] = name
				a.remember()
			}
		})
		env := col.Envs[a.envNames[col.Name]]
		ui.Row(c).Gap(6).AlignItems(ui.Center).Children(func() {
			ui.TextInput(c, &a.envDraftName).Placeholder("变量名").Width(150).Label("新变量名")
			ui.TextInput(c, &a.envDraftVal).Placeholder("值").Width(220).Label("新变量值")
			if ui.PrimaryButton(c, "添加 / 更新").Label("添加环境变量").Clicked() {
				name := strings.TrimSpace(a.envDraftName)
				if name == "" {
					a.setStatus("变量名不能为空", true)
					return
				}
				env.set(name, a.envDraftVal)
				a.envDraftName, a.envDraftVal = "", ""
				a.setStatus("已更新 "+name, false)
			}
		})
		ui.Column(c).Gap(2).Children(func() {
			for _, v := range env.Vars {
				v := v
				ui.Row(c).Gap(6).AlignItems(ui.Center).Children(func() {
					ui.Text(c, v.Name).Width(140).FontSize(12)
					ui.Text(c, v.Value).Grow(1).FontSize(12).TextColor(t.TextMuted)
					if iconbutton.Button(c, iconClose, "删除变量 "+v.Name).Clicked() {
						env.remove(v.Name)
					}
				})
			}
		})
		ui.Row(c).Gap(8).Justify(ui.End).Children(func() {
			if ui.Button(c, "完成").Label("完成").Clicked() {
				a.envOpen = false
			}
		})
	})
}

func (a *app) historyDialog(c *ui.Context) {
	ui.Modal(c, &a.historyOpen, func() {
		ui.Text(c, "请求历史").Bold().FontSize(16)
		ui.Text(c, fmt.Sprintf("本次会话共 %d 条，最多保留 100 条。", len(a.history))).FontSize(11).TextColor(c.Theme().TextMuted)
		ui.Scroll(c).MinHeight(160).MaxHeight(340).Children(func() {
			if len(a.history) == 0 {
				ui.Text(c, "还没有发送记录。").TextColor(c.Theme().TextMuted)
			}
			for i, h := range a.history {
				i := i
				h := h
				ui.Row(c.Key(fmt.Sprintf("history-%d", i))).Gap(8).AlignItems(ui.Center).PaddingY(4).Children(func() {
					ui.Text(c, h.Method).Width(54).FontSize(11).Bold()
					ui.Text(c, h.URL).Grow(1).FontSize(11).SingleLine()
					ui.Text(c, h.summary()).FontSize(11).TextColor(statusColor(h.Status, h.Err != nil, c.Theme().Danger, c.Theme().Success, c.Theme().TextMuted))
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
	ui.Modal(c, &a.newColOpen, func() {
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
	ui.Modal(c, &a.saveAsOpen, func() {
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
	ui.Modal(c, &a.newDocOpen, func() {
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
	ui.Modal(c, &a.findOpen, func() {
		ui.Text(c, "查找响应正文").Bold().FontSize(16)
		in := ui.TextInput(c, &a.findText).Placeholder("文本").Width(320).AutoFocus().Label("查找内容")
		ui.Text(c, "命中数在「正文」页显示。").FontSize(11).TextColor(c.Theme().TextMuted)
		if in.Submitted() || ui.PrimaryButton(c, "完成").Label("完成查找").Clicked() {
			a.findOpen = false
			if tab := a.activeTab(); tab != nil {
				tab.RespSection = 0
			}
		}
	})
}

func (a *app) aboutDialog(c *ui.Context) {
	ui.Modal(c, &a.aboutOpen, func() {
		ui.Column(c).Gap(6).Children(func() {
			ui.Text(c, "api-doc-mygo").Bold().FontSize(18)
			ui.Text(c, "基于 mygo 原生 UI（github.com/egoist/mygo）的 api-doc-go client 验证版。").FontSize(12)
			ui.Text(c, "覆盖：集合树 / 多根 / 过滤排序 / 请求九分段 / 变量替换 / 真实发送 / 断言 / 响应查看 / 历史 / 本地 Mock。").FontSize(12)
			ui.Row(c).Gap(8).Justify(ui.End).Children(func() {
				if ui.Button(c, "关闭").Label("关闭关于").Clicked() {
					a.aboutOpen = false
				}
			})
		})
	})
}

func (a *app) shortcutsDialog(c *ui.Context) {
	ui.Modal(c, &a.shortcutsOpen, func() {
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
