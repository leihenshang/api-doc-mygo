package app

import (
	"fmt"
	"os"
	"path/filepath"
	"strings"

	"github.com/egoist/mygo"
	"github.com/egoist/mygo/ui"
)

// 导入格式用稳定的 id 存状态，界面按当前语言显示。把中文标签直接当值会在
// 切到英文后让下面的分支全部落空，所以显示与判定必须分开。
const (
	fmtAuto     = "auto"
	fmtPostman  = "postman"
	fmtInsomnia = "insomnia"
	fmtOpenAPI  = "openapi"
	fmtBruno    = "bruno"
	fmtPackage  = "package"

	transferImport = "import"
	transferExport = "export"
)

var importFormatOptions = []struct{ id, label string }{
	{fmtAuto, "自动识别"},
	{fmtPostman, "Postman"},
	{fmtInsomnia, "Insomnia"},
	{fmtOpenAPI, "OpenAPI"},
	{fmtBruno, "Bruno"},
	{fmtPackage, "集合包"},
}

func importFormatLabel(id string) string {
	for _, o := range importFormatOptions {
		if o.id == id {
			return T(o.label)
		}
	}
	return T("自动识别")
}

func importFormatFromLabel(label string) string {
	for _, o := range importFormatOptions {
		if T(o.label) == label {
			return o.id
		}
	}
	return fmtAuto
}

// pickImportFile is a variable so headless tests can answer without a native
// dialog. The import path is chosen, never typed: JSON/YAML/Bru files and
// collection directories come from the system picker.
var pickImportFile = func() (string, error) {
	paths, err := mygo.Dialog.Open(mygo.OpenDialogOptions{
		Title:   T("选择导入文件"),
		Filters: []mygo.FileFilter{{Name: T("API 文件"), Extensions: []string{"json", "yaml", "yml", "bru"}}},
	})
	if err != nil || len(paths) == 0 {
		return "", err
	}
	return paths[0], nil
}

func (a *app) chooseImportFile() {
	path, err := pickImportFile()
	if err != nil {
		a.transferMsg = err.Error()
		return
	}
	if path != "" {
		a.transferPath = path
		a.transferMsg = ""
	}
}

func (a *app) chooseImportDir() {
	paths, err := pickDirectory(a.win, T("选择导入目录"))
	if err != nil {
		a.transferMsg = err.Error()
		return
	}
	if len(paths) > 0 {
		a.transferPath = paths[0]
		a.transferMsg = ""
	}
}

// transferDialogHeight keeps the dialog at one size while the export tree
// folds: a shorter tree must scroll, not shrink the whole window. 560 DIP is
// larger than the old content-sized dialog but leaves room for the footer.
func transferDialogHeight(c *ui.Context) float32 {
	_, h := c.Size()
	max := float32(560)
	if h > 0 && h*0.88 < max {
		max = h * 0.88
	}
	// The shell's title bar and body padding live inside the same 88% budget,
	// so the export content has to give them back; without this the footer sat
	// below the window at 800x520.
	max -= appDialogTitleHeight + 2*appDialogBodyPadV
	if max < 320 {
		max = 320
	}
	return max
}

// openTransfer opens the import/export dialog in the requested mode. All
// visible entries (tree toolbar, collection menu, overview, palette) go
// through it so they cannot drift into different default modes.
func (a *app) openTransfer(mode string) {
	a.transferOpen = true
	if mode == transferExport {
		a.transferMode = transferExport
	} else {
		a.transferMode = transferImport
	}
	a.transferMsg = ""
}

func (a *app) transferDialog(c *ui.Context) {
	if !a.transferOpen {
		return
	}
	appModalAt(c, &a.transferOpen, appDialogWide, T("导入 / 导出"), func() {
		t := c.Theme()
		mode := 0
		if a.transferMode == transferExport {
			mode = 1
		}
		if mode == 0 {
			a.transferMode = transferImport
		} else {
			a.transferMode = transferExport
		}
		// Only the export tree needs a fixed height: its rows can fold, and the
		// dialog must not shrink when they do. Import stays content-sized.
		height := float32(0)
		if a.transferMode == transferExport {
			height = transferDialogHeight(c)
		}
		exportFormat := a.transferFormat
		if exportFormat == "" {
			exportFormat = "Markdown"
		}
		col := ui.Column(c).Gap(10)
		if height > 0 {
			col = col.Height(height)
		}
		col.Children(func() {
			// Compact by design: FillEqually shares the explicit width between
			// the two labels, AlignSelf(Start) keeps the dialog column from
			// stretching it back to the full body width.
			compactSegmented(c, &mode, T("导入"), T("导出")).Label(T("导入导出模式"))
			// Segmented mutates mode during this build; write it back so the
			// next frame opens the chosen tab. The height above was chosen for
			// the previous mode and settles on the next frame.
			if mode == 0 {
				a.transferMode = transferImport
			} else {
				a.transferMode = transferExport
			}
			// The content area takes the remaining height, so the tree grows
			// with the dialog and the footer stays pinned to the bottom.
			ui.Column(c).Grow(1).Gap(10).Children(func() {
				col := a.currentCollection()
				if col == nil {
					ui.Text(c, T("请先打开集合")).TextColor(t.Danger)
					return
				}
				if a.transferMode == transferImport || a.transferMode == "" {
					if a.transferMode == "" {
						a.transferMode = transferImport
					}
					ui.Text(c, T("支持 Postman v2 JSON、OpenAPI 3 JSON/YAML；脚本与断言不导入，会在结果里提示。")).FontSize(11).TextColor(t.TextMuted)
					dialogField(c, T("文件或目录"), func() {
						ui.Row(c).Gap(8).AlignItems(ui.Center).Children(func() {
							singleLineInput(c, &a.transferPath).Placeholder(T("通过右侧按钮选择文件或目录")).
								Grow(1).ReadOnly(true).Label(T("导入文件路径"))
							if controlButton(c, T("选择文件…"), T("选择导入文件")).Clicked() {
								a.chooseImportFile()
							}
							if controlButton(c, T("选择目录…"), T("选择导入目录")).Clicked() {
								a.chooseImportDir()
							}
						})
					})
					dialogField(c, T("目标分组"), func() {
						singleLineInput(c, &a.transferFolder).Placeholder(T("留空为集合根")).
							FillWidth().Label(T("导入目标分组"))
					})
					opts := make([]string, len(importFormatOptions))
					for i, o := range importFormatOptions {
						opts[i] = T(o.label)
					}
					shown := importFormatLabel(a.importFormat)
					dialogField(c, T("导入格式"), func() {
						if ui.Select(c, &shown, opts).Height(appControlHeight).FillWidth().Label(T("导入格式")).Changed() {
							a.importFormat = importFormatFromLabel(shown)
						}
					})
				} else {
					ui.Text(c, T("勾选导出范围；Markdown 按集合目录结构打成 ZIP；HTML/PDF 含请求、字段、文档；OpenAPI 为 3.0 JSON。")).FontSize(11).TextColor(t.TextMuted)
					a.ensureExportSelection(col)
					a.exportScopeTree(c, col)
					dialogField(c, T("导出格式"), func() {
						ui.Select(c, &exportFormat, []string{"Markdown", "HTML", "OpenAPI", "PDF"}).
							Height(appControlHeight).FillWidth().Label(T("导出格式"))
					})
					a.transferFormat = exportFormat
					if exportFormat == "PDF" {
						if font, ferr := findPDFFont(a.prefs.PDFFont); ferr == nil {
							ui.Text(c, Tf("PDF 字体：%s", font)).FontSize(11).TextColor(t.TextMuted).SingleLine()
						} else {
							ui.Text(c, ferr.Error()).FontSize(11).TextColor(t.Danger)
						}
					}
				}
				if a.transferMsg != "" {
					ui.Text(c, a.transferMsg).FontSize(11).TextColor(t.TextMuted).Selectable()
				}
			})
			// One action bar for both modes: cancel on the left, the mode's
			// submit on the right. The body no longer carries a button, so the
			// primary cannot sit in the middle of the form.
			ui.Row(c).Gap(8).Justify(ui.End).Children(func() {
				if controlButton(c, T("取消"), T("关闭导入导出")).Clicked() {
					a.transferOpen = false
				}
				if a.currentCollection() == nil {
					return
				}
				if a.transferMode == transferExport {
					if controlPrimaryButton(c, T("导出"), T("导出集合")).Clicked() {
						a.runExport(a.currentCollection(), exportFormat)
					}
					return
				}
				if controlPrimaryButton(c, T("开始导入"), T("开始导入文件")).Clicked() {
					a.runImport(a.currentCollection())
				}
			})
		})
	})
}

func (a *app) runImport(col *collection) {
	path := strings.TrimSpace(a.transferPath)
	if path == "" {
		a.transferMsg = T("请填写文件路径")
		return
	}
	folder := strings.Trim(strings.TrimSpace(a.transferFolder), "/")
	info, statErr := os.Stat(path)
	var rep importReport
	var err error
	switch {
	case statErr == nil && info.IsDir() && a.importFormat == fmtPackage:
		dest, ierr := importCollectionPackage(filepath.Dir(col.Dir), path, "")
		if ierr != nil {
			a.transferMsg = ierr.Error()
			return
		}
		if nc, lerr := loadCollection(dest); lerr == nil {
			a.collections = append(a.collections, nc)
			a.activeCol = len(a.collections) - 1
			a.transferMsg = Tf("已导入集合包 %s", dest)
			a.setStatus(a.transferMsg, false)
		}
		return
	case statErr == nil && info.IsDir():
		rep, err = importBruno(col, folder, path)
	case statErr == nil && a.importFormat == fmtPackage:
		dest, ierr := importCollectionPackage(filepath.Dir(col.Dir), path, "")
		if ierr != nil {
			a.transferMsg = ierr.Error()
			return
		}
		if nc, lerr := loadCollection(dest); lerr == nil {
			a.collections = append(a.collections, nc)
			a.activeCol = len(a.collections) - 1
			a.transferMsg = Tf("已导入集合包 %s", dest)
			a.setStatus(a.transferMsg, false)
		}
		return
	default:
		data, rerr := os.ReadFile(path)
		if rerr != nil {
			a.transferMsg = rerr.Error()
			return
		}
		lower := strings.ToLower(path) + " " + strings.ToLower(string(data[:min(len(data), 512)]))
		switch {
		case a.importFormat == fmtInsomnia || (a.importFormat == fmtAuto && strings.Contains(lower, "insomnia")):
			rep, err = importInsomnia(col, folder, data)
		case a.importFormat == fmtBruno || (a.importFormat == fmtAuto && strings.HasSuffix(strings.ToLower(path), ".bru")):
			r, perr := parseBru(data)
			if perr != nil {
				err = perr
			} else {
				r.Folder = folder
				if werr := writeImportedRequest(col, r); werr != nil {
					err = werr
				} else {
					rep.Requests = 1
				}
			}
		case a.importFormat == fmtOpenAPI || (a.importFormat == fmtAuto && (strings.Contains(lower, "openapi") || strings.Contains(lower, "swagger"))):
			rep, err = importOpenAPI(col, folder, data)
		default:
			rep, err = importPostman(col, folder, data)
		}
	}
	if err != nil {
		a.transferMsg = err.Error()
		return
	}
	a.reloadCollection(col)
	a.transferMsg = fmt.Sprintf(T("已导入 %d 个请求"), rep.Requests)
	if len(rep.Warnings) > 0 {
		a.transferMsg += T("；") + strings.Join(rep.Warnings, T("；"))
	}
	a.setStatus(a.transferMsg, false)
}

func (a *app) runExport(col *collection, format string) {
	reqs, docs := a.selectedExport(col)
	if len(reqs) == 0 && len(docs) == 0 {
		a.transferMsg = T("没有勾选任何请求或文档")
		return
	}
	var content []byte
	var markdown string
	var zipExport bool
	defaultName := safeFileName(col.Name)
	switch format {
	case "PDF":
		// PDF is laid out from the same Markdown the .md export writes, so the
		// two never disagree about what a collection contains.
		markdown = exportMarkdownScope(col, reqs, docs)
		defaultName += ".pdf"
	case "HTML":
		htmlText := collectionHTMLExport(col.Name, col.Dir, reqs, docs)
		content = []byte(htmlText)
		defaultName += ".html"
	case "OpenAPI":
		b, err := exportOpenAPIScope(col, reqs)
		if err != nil {
			a.transferMsg = err.Error()
			return
		}
		content = b
		defaultName += "-openapi.json"
	default:
		// Markdown keeps the collection's folder structure: a ZIP with one file
		// per request and the documents as they are, so the reader sees where
		// each endpoint lives instead of one long list.
		zipExport = true
		defaultName += "-markdown.zip"
	}
	path, err := mygo.Dialog.Save(mygo.SaveDialogOptions{DefaultPath: defaultName})
	if err != nil || path == "" {
		if err != nil {
			a.transferMsg = err.Error()
		}
		return
	}
	if format == "PDF" {
		pages, perr := exportPDF(markdown, path, a.prefs.PDFFont)
		if perr != nil {
			a.transferMsg = perr.Error()
			a.setStatus(perr.Error(), true)
			return
		}
		a.transferMsg = Tf("已导出 %s（%d 页）", path, pages)
		a.setStatus(a.transferMsg, false)
		return
	}
	if zipExport {
		if err := writeMarkdownZip(col, reqs, docs, path); err != nil {
			a.transferMsg = err.Error()
			a.setStatus(err.Error(), true)
			return
		}
		a.transferMsg = Tf("已导出 %s", path)
		a.setStatus(a.transferMsg, false)
		return
	}
	if err := os.WriteFile(path, content, 0o644); err != nil {
		a.transferMsg = err.Error()
		return
	}
	a.transferMsg = Tf("已导出 %s", path)
	a.setStatus(a.transferMsg, false)
}

// writeMarkdownZip streams the export straight to the chosen file so a large
// collection never sits in memory whole.
func writeMarkdownZip(col *collection, reqs []*Request, docs []*mdDoc, path string) error {
	f, err := os.Create(path)
	if err != nil {
		return err
	}
	defer f.Close()
	return exportMarkdownZip(col, reqs, docs, f)
}
