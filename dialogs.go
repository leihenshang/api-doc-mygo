package main

import (
	"fmt"
	"os"
	"strings"

	"github.com/egoist/mygo/ui"
)

func (a *app) dialogs(c *ui.Context) {
	a.envDialog(c)
	a.historyDialog(c)
	a.openCollectionDialog(c)
	a.saveAsDialog(c)
	a.newDocDialog(c)
	a.findDialog(c)
	a.aboutDialog(c)
	a.shortcutsDialog(c)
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
					if svgIconButton(c, iconClose, "删除变量 "+v.Name).Clicked() {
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
		if ui.Button(c, "选择当前目录").Label("选择当前目录").Clicked() {
			if wd, err := os.Getwd(); err == nil {
				a.newColDir = wd
			}
		}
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
			"Ctrl/Cmd+F — 查找响应正文",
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
			labels = append(labels, f.Name+"/")
			folders = append(folders, f.Path)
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
