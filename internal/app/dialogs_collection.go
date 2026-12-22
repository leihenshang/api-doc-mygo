package app

// 另存为、新建文档、查找、关于、快捷键弹窗。

import (
	"fmt"
	"strings"
	"time"

	"github.com/egoist/mygo"
	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
)

// saveAsDialog names the request and picks where it lands. A scratch request
// has no collection of its own, so the dialog has to offer one: saving it into
// "whatever happens to be the current collection" failed outright when that
// collection was the built-in demo (no directory) and was invisible when it
// went to another collection's root.
func (a *app) saveAsDialog() {
	appModalAt(&a.saveAsOpen, appDialogNarrow, T("另存为请求"), func() {
		a.saveAsTab = nil

		cols := a.diskCollections()
		// TODO(mygo 1.0): this if runs once, as the view is made: if it depends on state, use ui.Show, ui.For or ui.Dynamic
		if len(cols) == 0 {
			ui.Text(T("当前没有可写入的磁盘集合。先打开一个集合目录，再另存为。")).Style(s.FontSize(11), s.TextColor(s.Palette.TextMuted))
			ui.Row().Style(s.Gap(8), s.Justify(s.End)).Children(func() {
				// TODO(mygo 1.0): this handler changes a.saveAsOpen, which the view now reads once: keep it in a signal (ui.NewSignal) and give the elements showing it the signal or a function
				controlButton(T("取消"), T("取消另存为")).OnClick(func() {
					a.saveAsOpen = false
				})
				controlPrimaryButton(T("打开集合目录"), T("打开集合目录后再另存为")).OnClick(func() {
					a.saveAsOpen = false
					a.chooseCollectionDir()
				})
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
		dialogField(T("集合"), func() {
			// TODO(mygo 1.0): ui.Select takes a signal in 1.0, not a pointer: keep colLabel in a *ui.Signal and pass it
			selectField(&colLabel, colNames).Style(s.Height(appControlHeight), s.Width(s.Fill)).Label(T("目标集合"))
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
		dialogField(T("分组"), func() {
			// TODO(mygo 1.0): ui.Select takes a signal in 1.0, not a pointer: keep curFolder in a *ui.Signal and pass it
			selectField(&curFolder, folderLabels).Style(s.Height(appControlHeight), s.Width(s.Fill)).Label(T("目标分组"))
		})
		if i := indexOf(folderLabels, curFolder); i >= 0 {
			a.saveAsFolder = folderPaths[i]
		}

		dialogField(T("名称"), func() {
			in := singleLineInput(&a.saveAsName).Placeholder(T("请求名")).Style(s.Width(s.Fill)).AutoFocus().Label(T("另存为名称"))
			in.OnSubmit(func() {
				a.saveAs(a.saveAsName)
			})
		})
		// TODO(mygo 1.0): this if runs once, as the view is made: if it depends on state, use ui.Show, ui.For or ui.Dynamic
		if a.saveAsErr != "" {
			ui.Text(a.saveAsErr).Style(s.FontSize(11), s.TextColor(s.Palette.Danger))
		}
		ui.Text(T("保存为集合内的 .yml 文件；同名会自动加序号。")).Style(s.FontSize(11), s.TextColor(s.Palette.TextMuted))
		ui.Row().Style(s.Gap(8), s.Justify(s.End)).Children(func() {
			controlButton(T("取消"), T("取消另存为")).OnClick(func() {
				a.saveAsOpen = false
			})
			controlPrimaryButton(T("保存"), T("确认另存为")).OnClick(func() {
				a.saveAs(a.saveAsName)
			})
		})
	})
}

// newDocDialog creates a markdown document and opens it in the editor. It is
// reached both from the toolbar and from the "+" on a tree node; the folder
// is pre-filled from the node that was clicked.
func (a *app) newDocDialog() {
	appModalAt(&a.newDocOpen, appDialogNarrow, T("新建 MD 文档"), func() {
		ui.Text(T("文档保存为集合内的 .md 文件，含 uid/name/seq frontmatter。")).Style(s.FontSize(11), s.TextColor(s.Palette.TextMuted))
		locs, folders := docLocations(a.currentCollection())
		if a.newDocLoc == "" {
			a.newDocLoc = locLabel(a.newDocFolder)
		}
		dialogField(T("保存位置"), func() {
			// TODO(mygo 1.0): ui.Select takes a signal in 1.0, not a pointer: keep a.newDocLoc in a *ui.Signal and pass it
			selectField(&a.newDocLoc, locs).Style(s.Height(appControlHeight), s.Width(s.Fill)).Label(T("文档位置"))
		})

		var in *appInput
		dialogField(T("文档名"), func() {
			in = singleLineInput(&a.newDocName).Placeholder(T("文档名")).Style(s.Width(s.Fill)).AutoFocus().Label(T("文档名称"))
		})
		submit := func() {
			// The dialog carries a folder path, but the Select shows labels.
			// Resolve the chosen label back to its path; if that ever fails
			// (stale label, renamed group), fall back to the folder the dialog
			// was opened for — never silently drop into another folder.
			folder := a.newDocFolder
			if idx := indexOf(locs, a.newDocLoc); idx >= 0 && idx < len(folders) {
				folder = folders[idx]
			}
			a.newDocAt(folder, a.newDocName)
		}
		in.OnSubmit(func() {
			submit()
		})
		ui.Row().Style(s.Gap(8), s.Justify(s.End)).Children(func() {
			// TODO(mygo 1.0): this handler changes a.newDocOpen, which the view now reads once: keep it in a signal (ui.NewSignal) and give the elements showing it the signal or a function
			controlButton(T("取消"), T("取消新建文档")).OnClick(func() {
				a.newDocOpen = false
			})
			controlPrimaryButton(T("创建并打开"), T("确认新建文档")).OnClick(func() {
				submit()
			})
		})
	})
}

// responseExampleDialog names a new saved response, or edits the name/note of
// one already stored. The body of the dialog is shared, so a rename cannot
// accidentally create a second copy.
func (a *app) responseExampleDialog() {
	title := T("存为响应示例")
	if a.exampleUID != "" {
		title = T("重命名响应示例")
	}
	appModalAt(&a.exampleOpen, appDialogNarrow, title, func() {
		ui.Text(T("示例保存在本集合的 examples 目录；名称在同一请求内唯一。")).Style(s.FontSize(11), s.TextColor(s.Palette.TextMuted))
		in := singleLineInput(&a.exampleNameDraft).Placeholder(T("示例名称")).Style(s.Width(s.Fill)).AutoFocus().Label(T("示例名称"))
		singleLineInput(&a.exampleNoteDraft).Placeholder(T("备注（可选）")).Style(s.Width(s.Fill)).Label(T("示例备注"))
		// TODO(mygo 1.0): this if runs once, as the view is made: if it depends on state, use ui.Show, ui.For or ui.Dynamic
		if a.exampleErr != "" {
			ui.Text(a.exampleErr).Style(s.FontSize(11), s.TextColor(s.Palette.Danger))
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
		in.OnSubmit(func() {
			submit()
		})
		ui.Row().Style(s.Gap(8), s.Justify(s.End)).Children(func() {
			// TODO(mygo 1.0): this handler changes a.exampleOpen, which the view now reads once: keep it in a signal (ui.NewSignal) and give the elements showing it the signal or a function
			controlButton(T("取消"), T("取消响应示例")).OnClick(func() {
				a.exampleOpen = false
			})
			controlPrimaryButton(T("保存"), T("保存响应示例")).OnClick(func() {
				submit()
			})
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

func (a *app) aboutDialog() {
	appModalAt(&a.aboutOpen, appDialogMedium, T("关于"), func() {
		ui.Column().Style(s.Gap(6)).Children(func() {
			ui.Text(appBrand+" "+appVersion).Style(s.FontWeight(s.Bold), s.FontSize(18))
			ui.Text(T("基于 mygo 原生 UI（github.com/egoist/mygo）的 api-doc-go client 验证版。")).Style(s.FontSize(12))
			ui.Text(T("覆盖：集合树 / 多根 / 过滤排序 / 请求九分段 / 变量替换 / 真实发送 / 断言 / 响应查看 / 历史 / 本地 Mock。")).Style(s.FontSize(12))
			repo := a.prefs.UpdateRepo
			if repo == "" {
				repo = T("未配置（设置 → 同步）")
			}
			ui.Text(T("仓库：")+repo).Style(s.FontSize(11), s.TextColor(s.Palette.TextMuted)).Selectable()
			ui.Text(T("许可：THIRD_PARTY_NOTICES.md")).Style(s.FontSize(11), s.TextColor(s.Palette.TextMuted))
			// TODO(mygo 1.0): this if runs once, as the view is made: if it depends on state, use ui.Show, ui.For or ui.Dynamic
			if a.aboutStatus != "" {
				ui.Text(a.aboutStatus).Style(s.FontSize(11), s.TextColor(s.Palette.TextMuted))
			}
			ui.Row().Style(s.Gap(8)).Children(func() {
				controlButton(T("检查更新"), T("检查更新")).OnClick(func() {
					a.checkUpdates()
				})
				controlButton(T("复制仓库"), T("复制仓库地址")).OnClick(func() {
					mygo.Clipboard.WriteText(a.prefs.UpdateRepo)
					a.setStatus(T("已复制仓库地址"), false)
				})
				controlButton(T("复制许可路径"), T("复制许可路径")).OnClick(func() {
					mygo.Clipboard.WriteText("THIRD_PARTY_NOTICES.md")
					a.setStatus(T("已复制许可路径"), false)
				})
				// 关闭 shares the row with the actions instead of taking a line of
				// its own: the same "actions left, exit right" shape as 查找.
				ui.Spacer().Style(s.Grow(1))
				// TODO(mygo 1.0): this handler changes a.aboutOpen, which the view now reads once: keep it in a signal (ui.NewSignal) and give the elements showing it the signal or a function
				controlButton(T("关闭"), T("关闭关于")).OnClick(func() {
					a.aboutOpen = false
				})
			})
		})
	})
}

func (a *app) shortcutsDialog() {
	appModalAt(&a.shortcutsOpen, appDialogMedium, T("快捷键"), func() {
		// TODO(mygo 1.0): this loop runs once, as the view is made: if it depends on state, use ui.Show, ui.For or ui.Dynamic
		for _, line := range []string{
			T("Ctrl/Cmd+Shift+Enter — 发送请求"),
			T("Ctrl/Cmd+S — 保存当前请求或文档"),
			T("Ctrl/Cmd+K — 打开命令面板"),
			T("Ctrl/Cmd+F — 查找响应正文（按钮入口）"),
			T("Esc — 关闭弹窗"),
		} {
			ui.Text(line).Style(s.FontSize(12))
		}
		ui.Row().Style(s.Gap(8), s.Justify(s.End)).Children(func() {
			// TODO(mygo 1.0): this handler changes a.shortcutsOpen, a.aboutOpen, which the view now reads once: keep it in a signal (ui.NewSignal) and give the elements showing it the signal or a function
			controlButton(T("关于"), T("关于")).OnClick(func() {
				a.shortcutsOpen, a.aboutOpen = false, true
			})
			controlButton(T("关闭"), T("关闭快捷键")).OnClick(func() {
				a.shortcutsOpen = false
			})
		})
	})
}

// docLocations returns the labels and folder values offered by the new-doc
// dialog. Folder "" or "." is the collection root; every folder is listed
// once (docs is an ordinary folder now).
func docLocations(c *collection) ([]string, []string) {
	labels := []string{T("集合根")}
	folders := []string{""}
	if c != nil {
		var walk func(*folder)
		walk = func(f *folder) {
			// The label must come from locLabel(f.Path): the dialog selects by
			// label and maps back with indexOf, so using f.Name here would give
			// nested folders a label that cannot be resolved to their path.
			labels = append(labels, locLabel(f.Path))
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
	switch folder {
	case "", ".":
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
