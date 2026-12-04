package main

// 打开集合、另存为、新建文档、查找、关于、快捷键弹窗。

import (
	"os"
	"strings"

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
func (a *app) openCollectionDialog(c *ui.Context) {
	appModal(c, &a.newColOpen, func() {
		ui.Text(c, T("打开集合目录")).Bold().FontSize(16)
		ui.Text(c, T("目录里必须有 opencollection.yml；支持多根同时打开。")).FontSize(11).TextColor(c.Theme().TextMuted)
		singleLineInput(c, &a.newColDir).Placeholder("/path/to/collection").Width(420).Label(T("集合目录"))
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
		singleLineInput(c, &a.saveAsName).Placeholder(T("请求名")).Width(320).AutoFocus().Label(T("另存为名称"))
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
			ui.Select(c, &a.newDocLoc, locs).Height(appControlHeight).Width(240).Label(T("文档位置"))
		})

		in := singleLineInput(c, &a.newDocName).Placeholder(T("文档名")).Width(320).AutoFocus().Label(T("文档名称"))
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
		in := singleLineInput(c, &a.findText).Placeholder(T("文本")).Width(320).AutoFocus().Label(T("查找内容"))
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
