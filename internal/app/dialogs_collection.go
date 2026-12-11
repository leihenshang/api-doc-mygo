package app

// 另存为、新建文档、查找、关于、快捷键弹窗。

import (
	"fmt"
	"strings"
	"time"

	"github.com/egoist/mygo"
	"github.com/egoist/mygo/ui"
)

// saveAsDialog names the request and picks where it lands. A scratch request
// has no collection of its own, so the dialog has to offer one: saving it into
// "whatever happens to be the current collection" failed outright when that
// collection was the built-in demo (no directory) and was invisible when it
// went to another collection's root.
func (a *app) saveAsDialog(c *ui.Context) {
	appModalAt(c, &a.saveAsOpen, appDialogNarrow, T("另存为请求"), func() {
		t := c.Theme()
		cols := a.diskCollections()
		if len(cols) == 0 {
			ui.Text(c, T("当前没有可写入的磁盘集合。先打开一个集合目录，再另存为。")).FontSize(11).TextColor(t.TextMuted)
			ui.Row(c).Gap(8).Justify(ui.End).Children(func() {
				if controlButton(c, T("取消"), T("取消另存为")).Clicked() {
					a.saveAsOpen = false
				}
				if controlPrimaryButton(c, T("打开集合目录"), T("打开集合目录后再另存为")).Clicked() {
					a.saveAsOpen = false
					a.chooseCollectionDir(c)
				}
			})
			return
		}

		// 集合：选项是名字，落盘用目录（名字可能重复）。
		colNames := make([]string, 0, len(cols))
		colDirs := make([]string, 0, len(cols))
		for _, col := range cols {
			colNames = append(colNames, col.Name)
			colDirs = append(colDirs, col.Dir)
		}
		curCol := a.saveAsCol
		colLabel := colNames[0]
		if i := indexOf(colDirs, curCol); i >= 0 {
			colLabel = colNames[i]
		}
		dialogField(c, T("集合"), func() {
			ui.Select(c, &colLabel, colNames).Height(appControlHeight).FillWidth().Label(T("目标集合"))
		})
		if i := indexOf(colNames, colLabel); i >= 0 && colDirs[i] != curCol {
			a.saveAsCol = colDirs[i]
			// 换集合后原分组多半不存在，回到根，避免写进新建的空目录。
			a.saveAsFolder = ""
		}

		// 分组：所选集合的分组树 + 根。
		target := a.collectionByDir(a.saveAsCol)
		folderLabels := []string{T("集合根")}
		folderPaths := []string{""}
		for _, p := range requestFolderPaths(target) {
			folderLabels = append(folderLabels, p+"/")
			folderPaths = append(folderPaths, p)
		}
		curFolder := locLabel(a.saveAsFolder)
		if a.saveAsFolder != "" && indexOf(folderPaths, a.saveAsFolder) < 0 {
			a.saveAsFolder = ""
			curFolder = locLabel("")
		}
		dialogField(c, T("分组"), func() {
			ui.Select(c, &curFolder, folderLabels).Height(appControlHeight).FillWidth().Label(T("目标分组"))
		})
		if i := indexOf(folderLabels, curFolder); i >= 0 {
			a.saveAsFolder = folderPaths[i]
		}

		dialogField(c, T("名称"), func() {
			in := singleLineInput(c, &a.saveAsName).Placeholder(T("请求名")).FillWidth().AutoFocus().Label(T("另存为名称"))
			if in.Submitted() {
				a.saveAs(a.saveAsName)
			}
		})
		if a.saveAsErr != "" {
			ui.Text(c, a.saveAsErr).FontSize(11).TextColor(t.Danger)
		}
		ui.Text(c, T("保存为集合内的 .yml 文件；同名会自动加序号。")).FontSize(11).TextColor(t.TextMuted)
		ui.Row(c).Gap(8).Justify(ui.End).Children(func() {
			if controlButton(c, T("取消"), T("取消另存为")).Clicked() {
				a.saveAsOpen = false
			}
			if controlPrimaryButton(c, T("保存"), T("确认另存为")).Clicked() {
				a.saveAs(a.saveAsName)
			}
		})
	})
}

// newDocDialog creates a markdown document and opens it in the editor. It is
// reached both from the toolbar and from the "+" on a tree node; the folder
// is pre-filled from the node that was clicked.
func (a *app) newDocDialog(c *ui.Context) {
	appModalAt(c, &a.newDocOpen, appDialogNarrow, T("新建 MD 文档"), func() {
		t := c.Theme()
		ui.Text(c, T("文档保存为集合内的 .md 文件，含 uid/name/seq frontmatter。")).FontSize(11).TextColor(t.TextMuted)
		locs, folders := docLocations(a.currentCollection())
		if a.newDocLoc == "" {
			a.newDocLoc = locLabel(a.newDocFolder)
		}
		dialogField(c, T("保存位置"), func() {
			ui.Select(c, &a.newDocLoc, locs).Height(appControlHeight).FillWidth().Label(T("文档位置"))
		})

		var in ui.Element
		dialogField(c, T("文档名"), func() {
			in = singleLineInput(c, &a.newDocName).Placeholder(T("文档名")).FillWidth().AutoFocus().Label(T("文档名称"))
		})
		submit := func() {
			// The dialog carries a folder path, but the Select shows labels.
			// Resolve the chosen label back to its path; if that ever fails
			// (stale label, renamed group), fall back to the folder the dialog
			// was opened for — never silently drop into docs/.
			folder := a.newDocFolder
			if idx := indexOf(locs, a.newDocLoc); idx >= 0 && idx < len(folders) {
				folder = folders[idx]
			}
			a.newDocAt(folder, a.newDocName)
		}
		if in.Submitted() {
			submit()
		}
		ui.Row(c).Gap(8).Justify(ui.End).Children(func() {
			if controlButton(c, T("取消"), T("取消新建文档")).Clicked() {
				a.newDocOpen = false
			}
			if controlPrimaryButton(c, T("创建并打开"), T("确认新建文档")).Clicked() {
				submit()
			}
		})
	})
}

// responseExampleDialog names a new saved response, or edits the name/note of
// one already stored. The body of the dialog is shared, so a rename cannot
// accidentally create a second copy.
func (a *app) responseExampleDialog(c *ui.Context) {
	title := T("存为响应示例")
	if a.exampleUID != "" {
		title = T("重命名响应示例")
	}
	appModalAt(c, &a.exampleOpen, appDialogNarrow, title, func() {
		t := c.Theme()
		ui.Text(c, T("示例保存在本集合的 examples 目录；名称在同一请求内唯一。")).FontSize(11).TextColor(t.TextMuted)
		in := singleLineInput(c, &a.exampleNameDraft).Placeholder(T("示例名称")).FillWidth().AutoFocus().Label(T("示例名称"))
		singleLineInput(c, &a.exampleNoteDraft).Placeholder(T("备注（可选）")).FillWidth().Label(T("示例备注"))
		if a.exampleErr != "" {
			ui.Text(c, a.exampleErr).FontSize(11).TextColor(t.Danger)
		}
		submit := func() {
			tab := a.activeRequestTab()
			if tab == nil || tab.Req == nil {
				a.exampleErr = T("当前没有可保存的请求")
				return
			}
			if a.exampleUID == "" {
				if tab.Res == nil {
					a.exampleErr = T("当前没有可保存的响应")
					return
				}
				ex, err := saveResponseExample(a.currentCollection(), tab.Req, a.exampleNameDraft, a.exampleNoteDraft, tab.Res)
				if err != nil {
					a.exampleErr = err.Error()
					return
				}
				tab.Req.Examples = append([]responseExample{ex}, tab.Req.Examples...)
				tab.exampleName, tab.exampleUID = ex.Name, ex.UID
			} else {
				if err := renameResponseExample(a.currentCollection(), tab.Req, a.exampleUID, a.exampleNameDraft, a.exampleNoteDraft); err != nil {
					a.exampleErr = err.Error()
					return
				}
				for i := range tab.Req.Examples {
					if tab.Req.Examples[i].UID == a.exampleUID {
						tab.Req.Examples[i].Name = strings.TrimSpace(a.exampleNameDraft)
						tab.Req.Examples[i].Note = strings.TrimSpace(a.exampleNoteDraft)
						break
					}
				}
				tab.exampleName = strings.TrimSpace(a.exampleNameDraft)
			}
			a.exampleOpen = false
			a.setStatus(T("已保存响应示例 ")+strings.TrimSpace(a.exampleNameDraft), false)
		}
		if in.Submitted() {
			submit()
		}
		ui.Row(c).Gap(8).Justify(ui.End).Children(func() {
			if controlButton(c, T("取消"), T("取消响应示例")).Clicked() {
				a.exampleOpen = false
			}
			if controlPrimaryButton(c, T("保存"), T("保存响应示例")).Clicked() {
				submit()
			}
		})
	})
}

func (a *app) openExampleDialog(uid string) {
	tab := a.activeRequestTab()
	if tab == nil || tab.Req == nil {
		return
	}
	a.exampleUID, a.exampleErr = uid, ""
	if uid == "" {
		name := T("响应示例")
		if tab.Res != nil {
			name = fmt.Sprintf("%d-%s", tab.Res.Status, time.Now().Format("20060102-150405"))
		}
		a.exampleNameDraft, a.exampleNoteDraft = name, ""
	} else {
		for _, ex := range tab.Req.Examples {
			if ex.UID == uid {
				a.exampleNameDraft, a.exampleNoteDraft = ex.Name, ex.Note
				break
			}
		}
	}
	a.exampleOpen = true
}

func (a *app) findDialog(c *ui.Context) {
	closeFind := func() {
		a.findOpen = false
		if tab := a.activeTab(); tab != nil {
			tab.RespSection = 0
		}
	}
	appModalAtClose(c, &a.findOpen, appDialogNarrow, T("查找响应"), func() {
		if tab := a.activeTab(); tab != nil {
			tab.RespSection = 0
		}
	}, func() {
		in := singleLineInput(c, &a.findText).Placeholder(T("文本")).FillWidth().AutoFocus().Label(T("查找内容"))
		scopes := []string{T("正文"), T("响应头"), T("全部")}
		scope := scopes[(a.findScope)%len(scopes)]
		// 范围与两个复选框同一行：三项都是「搜什么、怎么搜」的选项，竖排占三行没必要。
		ui.Row(c).Gap(10).AlignItems(ui.Center).Children(func() {
			ui.Select(c, &scope, scopes).Height(appControlHeight).Width(96).Shrink(0).Label(T("搜索范围"))
			ui.Checkbox(c, &a.findCase, T("区分大小写")).Label(T("查找区分大小写"))
			ui.Checkbox(c, &a.findRegex, T("正则")).Label(T("查找使用正则"))
		})
		if scope != scopes[a.findScope] {
			for i, s := range scopes {
				if s == scope {
					a.findScope = i
					// 搜响应头时把面板切到该分段，否则命中数在屏幕上无处可看。
					if tab := a.activeTab(); tab != nil && tab.Res != nil {
						if i == 1 {
							tab.RespSection = 1
						} else if i == 0 && tab.RespSection == 1 {
							tab.RespSection = 0
						}
					}
				}
			}
		}
		text := a.responseSearchText()
		matches := findMatches(text, a.findText, a.findCase, a.findRegex)
		ui.Textf(c, T("命中 %d 处"), len(matches)).FontSize(11).TextColor(c.Theme().TextMuted)
		// 上一处/下一处 are the actions; 关闭 is the exit, so it is a plain
		// button on the right, not a full-width accent one that outweighs the
		// two things the dialog is for.
		ui.Row(c).Gap(8).AlignItems(ui.Center).Children(func() {
			if controlButton(c, T("上一处"), T("查找上一处")).Clicked() {
				a.findStep(-1, len(matches))
			}
			if controlButton(c, T("下一处"), T("查找下一处")).Clicked() {
				a.findStep(1, len(matches))
			}
			ui.Spacer(c).Grow(1)
			if controlButton(c, T("关闭"), T("关闭查找")).Clicked() {
				closeFind()
			}
		})
		if in.Submitted() {
			closeFind()
		}
	})
}

func (a *app) aboutDialog(c *ui.Context) {
	appModalAt(c, &a.aboutOpen, appDialogMedium, T("关于"), func() {
		t := c.Theme()
		ui.Column(c).Gap(6).Children(func() {
			ui.Text(c, appBrand+" "+appVersion).Bold().FontSize(18)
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
				if controlButton(c, T("检查更新"), T("检查更新")).Clicked() {
					a.checkUpdates()
				}
				if controlButton(c, T("复制仓库"), T("复制仓库地址")).Clicked() {
					mygo.Clipboard.WriteText(a.prefs.UpdateRepo)
					a.setStatus(T("已复制仓库地址"), false)
				}
				if controlButton(c, T("复制许可路径"), T("复制许可路径")).Clicked() {
					mygo.Clipboard.WriteText("THIRD_PARTY_NOTICES.md")
					a.setStatus(T("已复制许可路径"), false)
				}
				// 关闭 shares the row with the actions instead of taking a line of
				// its own: the same "actions left, exit right" shape as 查找.
				ui.Spacer(c).Grow(1)
				if controlButton(c, T("关闭"), T("关闭关于")).Clicked() {
					a.aboutOpen = false
				}
			})
		})
	})
}

func (a *app) shortcutsDialog(c *ui.Context) {
	appModalAt(c, &a.shortcutsOpen, appDialogMedium, T("快捷键"), func() {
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
			if controlButton(c, T("关于"), T("关于")).Clicked() {
				a.shortcutsOpen, a.aboutOpen = false, true
			}
			if controlButton(c, T("关闭"), T("关闭快捷键")).Clicked() {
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
			// The label must come from locLabel(f.Path): the dialog selects by
			// label and maps back with indexOf, so using f.Name here would give
			// nested folders a label that cannot be resolved to their path.
			if f.Path != "docs" {
				labels = append(labels, locLabel(f.Path))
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
