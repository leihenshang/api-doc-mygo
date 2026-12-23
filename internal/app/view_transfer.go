package app

import (
	"fmt"
	"os"
	"path/filepath"
	"strings"

	"api-doc-mygo/internal/redact"

	"github.com/egoist/mygo"
	s "github.com/egoist/mygo/style"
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

	fmtExportMarkdown = "markdown"
	fmtExportHTML     = "html"
	fmtExportOpenAPI  = "openapi"
	fmtExportPDF      = "pdf"
	fmtExportRawDir   = "raw-dir"
	fmtExportRawZip   = "raw-zip"

	transferImport = "import"
	transferExport = "export"
)

var exportFormatOptions = []struct{ id, label string }{
	{fmtExportMarkdown, "Markdown"},
	{fmtExportHTML, "HTML"},
	{fmtExportOpenAPI, "OpenAPI"},
	{fmtExportPDF, "PDF"},
	{fmtExportRawDir, "集合目录"},
	{fmtExportRawZip, "集合 ZIP"},
}

func exportFormatText(label string) string {
	switch label {
	case "集合目录":
		return T("集合目录")
	case "集合 ZIP":
		return T("集合 ZIP")
	default:
		return label
	}
}

func exportFormatLabel(id string) string {
	for _, o := range exportFormatOptions {
		if o.id == id {
			return exportFormatText(o.label)
		}
	}
	return "Markdown"
}

func exportFormatFromLabel(label string) string {
	for _, o := range exportFormatOptions {
		if exportFormatText(o.label) == label {
			return o.id
		}
	}
	return fmtExportMarkdown
}

func exportFormatLabels() []string {
	labels := make([]string, len(exportFormatOptions))
	for i, o := range exportFormatOptions {
		labels[i] = exportFormatText(o.label)
	}
	return labels
}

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

// pickExportSave is a variable so headless tests can choose a destination
// without opening a native save dialog.
var pickExportSave = func(defaultName string) (string, error) {
	return mygo.Dialog.Save(mygo.SaveDialogOptions{DefaultPath: defaultName})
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
func transferDialogHeight() float32 {
	c := ui.Current()
	_ = c
	// TODO(mygo 1.0): c.Size() returns a ui.Reader[ui.Size] (.Get().Width, .Get().Height) in 1.0: read it with Get in a binding to follow it
	sz := c.Size().Get()
	_, h := sz.Width, sz.Height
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
	a.transferOpen.Set(true)
	if mode == transferExport {
		a.transferMode = transferExport
	} else {
		a.transferMode = transferImport
	}
	a.transferMsg = ""
}

func (a *app) transferDialog() {
	appModalAt(a.transferOpen, appDialogWide, T("导入 / 导出"), func() {
		// The dialog's body is made again when the mode chip is picked: import
		// and export are different controls, and the view around the dialog
		// runs once.
		ui.DynamicOn(a.transferRevision().Get, func(int) {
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
				height = transferDialogHeight()
			}
			exportFormat := a.transferFormat
			if exportFormat == "" {
				exportFormat = fmtExportMarkdown
			}
			col := ui.Column().Style(s.Gap(10))
			if height > 0 {
				// TODO(mygo 1.0): .Height is an attribute now: put s.Height(…) in the element's Style, given a signal or a function of the state
				col = col.Style(s.Height(height))
			}
			col.Children(func() {
				// Compact by design: FillEqually shares the explicit width between
				// the two labels, AlignSelf(Start) keeps the dialog column from
				// stretching it back to the full body width.
				// The chip writes the mode on change and rebuilds the dialog: the
				// old shape compared a copy at build time, so picking 导出 never
				// switched anything.
				compactSegmented(&mode, T("导入"), T("导出")).Label(T("导入导出模式")).OnChange(func() {
					if mode == 0 {
						a.transferMode = transferImport
					} else {
						a.transferMode = transferExport
					}
					a.transferTouch()
				})
				// The content area takes the remaining height, so the tree grows
				// with the dialog and the footer stays pinned to the bottom.
				ui.Column().Style(s.Grow(1), s.Gap(10)).Children(func() {
					col := a.currentCollection()
					// TODO(mygo 1.0): this if runs once, as the view is made: if it depends on state, use ui.Show, ui.For or ui.Dynamic
					if col == nil {
						ui.Text(T("请先打开集合")).Style(s.TextColor(s.Palette.Danger))
						return
					}
					// TODO(mygo 1.0): this if runs once, as the view is made: if it depends on state, use ui.Show, ui.For or ui.Dynamic
					if a.transferMode == transferImport || a.transferMode == "" {
						if a.transferMode == "" {
							a.transferMode = transferImport
						}
						ui.Text(T("支持 Postman v2 JSON、OpenAPI 3 JSON/YAML；脚本与断言不导入，会在结果里提示。")).Style(s.FontSize(11), s.TextColor(s.Palette.TextMuted))
						dialogField(T("文件或目录"), func() {
							ui.Row().Style(s.Gap(8), s.Align(s.Center)).Children(func() {
								singleLineInput(&a.transferPath).Placeholder(T("通过右侧按钮选择文件或目录")).
									Style(s.Grow(1)).ReadOnly(true).Label(T("导入文件路径"))
								controlButton(T("选择文件…"), T("选择导入文件")).OnClick(func() {
									a.chooseImportFile()
								})
								controlButton(T("选择目录…"), T("选择导入目录")).OnClick(func() {
									a.chooseImportDir()
								})
							})
						})
						dialogField(T("目标分组"), func() {
							singleLineInput(&a.transferFolder).Placeholder(T("留空为集合根")).
								Style(s.Width(s.Fill)).Label(T("导入目标分组"))
						})
						opts := make([]string, len(importFormatOptions))
						for i, o := range importFormatOptions {
							opts[i] = T(o.label)
						}
						shown := importFormatLabel(a.importFormat)
						dialogField(T("导入格式"), func() {
							selectField(&shown, opts).Style(s.Height(appControlHeight), s.Width(s.Fill)).Label(T("导入格式")).OnChange(func() {
								a.importFormat = importFormatFromLabel(shown)
							})
						})
					} else {
						ui.Text(T("勾选导出范围；Markdown 按集合目录结构打成 ZIP；HTML/PDF 含请求、字段、文档；OpenAPI 为 3.0 JSON。")).Style(s.FontSize(11), s.TextColor(s.Palette.TextMuted))
						a.ensureExportSelection(col)
						a.exportScopeTree(col)
						dialogField(T("导出格式"), func() {
							shown := exportFormatLabel(exportFormat)
							// TODO(mygo 1.0): ui.Select takes a signal in 1.0, not a pointer: keep shown in a *ui.Signal and pass it
							// TODO(mygo 1.0): Changed() is gone: .OnChange(fn) runs after the user changes the widget's value; ui.Watch or ui.Effect on its signal follow the app's writes too
							selectField(&shown, exportFormatLabels()).Style(s.Height(appControlHeight), s.Width(s.Fill)).Label(T("导出格式")).OnChange(func() {
								exportFormat = exportFormatFromLabel(shown)

							})
						})
						a.transferFormat = exportFormat
						if exportFormat == fmtExportRawDir || exportFormat == fmtExportRawZip {
							ui.Text(T("集合目录和集合 ZIP 导出整个集合，不使用上面的勾选范围；同步与密钥文件不会导出。")).Style(s.FontSize(11), s.TextColor(s.Palette.TextMuted))
						}
						if exportFormat == fmtExportPDF {
							if font, ferr := findPDFFont(a.prefs.PDFFont); ferr == nil {
								ui.Text(Tf("PDF 字体：%s", font)).Style(s.FontSize(11), s.TextColor(s.Palette.TextMuted), s.SingleLine(true))
							} else {
								ui.Text(ferr.Error()).Style(s.FontSize(11), s.TextColor(s.Palette.Danger))
							}
						}
					}
					// TODO(mygo 1.0): this if runs once, as the view is made: if it depends on state, use ui.Show, ui.For or ui.Dynamic
					if a.transferMsg != "" {
						ui.Text(a.transferMsg).Style(s.FontSize(11), s.TextColor(s.Palette.TextMuted)).Selectable()
					}
				})
				// One action bar for both modes: cancel on the left, the mode's
				// submit on the right. The body no longer carries a button, so the
				// primary cannot sit in the middle of the form.
				ui.Row().Style(s.Gap(8), s.Justify(s.End)).Children(func() {
					controlButton(T("取消"), T("关闭导入导出")).OnClick(func() {
						a.transferOpen.Set(false)
					})
					if a.currentCollection() == nil {
						return
					}
					if a.transferMode == transferExport {
						controlPrimaryButton(T("导出"), T("导出集合")).OnClick(func() {
							a.runExport(a.currentCollection(), exportFormat)
						})
						return
					}
					controlPrimaryButton(T("开始导入"), T("开始导入文件")).OnClick(func() {
						a.runImport(a.currentCollection())
					})
				})
			})
		})
	})
}

// transferRevision is the revision of the import/export dialog's body.
func (a *app) transferRevision() *ui.Signal[int] {
	if a.transferRev == nil {
		a.transferRev = ui.NewSignal(0)
	}
	return a.transferRev
}

// transferTouch rebuilds the dialog after its mode changed.
func (a *app) transferTouch() {
	sig := a.transferRevision()
	sig.Set(sig.Peek() + 1)
}

func (a *app) runImport(col *collection) {
	path := strings.TrimSpace(a.transferPath)
	if path == "" {
		a.transferMsg = T("请填写文件路径")
		return
	}
	info, statErr := os.Stat(path)
	if statErr != nil {
		a.transferMsg = statErr.Error()
		return
	}
	if a.wantsCollectionPackage(path) {
		a.importCollectionPackageAt(path)
		return
	}
	folder := strings.Trim(strings.TrimSpace(a.transferFolder), "/")
	var rep importReport
	var err error
	switch {
	case info.IsDir():
		rep, err = importBruno(col, folder, path)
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

// wantsCollectionPackage routes collection directories, collection ZIPs and
// explicit 集合包 choice to the package importer. Before this, 自动识别 sent an
// exported collection directory to the Bruno importer, which found no .bru
// files and reported "已导入 0 个请求".
func (a *app) wantsCollectionPackage(path string) bool {
	if a.importFormat == fmtPackage {
		return true
	}
	if a.importFormat != "" && a.importFormat != fmtAuto {
		return false
	}
	return isCollectionPackage(path)
}

// importCollectionPackageAt materializes the package as its own collection and
// opens it through the normal adoption path, so the root starts folded, its
// environment is registered and the tree refreshes. The message names the
// collection rather than the full path it lives at.
func (a *app) importCollectionPackageAt(src string) {
	dest, err := importCollectionPackage(a.windowDir(), src, "")
	if err != nil {
		a.transferMsg = err.Error()
		return
	}
	nc, err := loadCollection(dest)
	if err != nil {
		a.transferMsg = err.Error()
		return
	}
	a.adoptCollection(nc)
	a.openOverview()
	a.transferMsg = Tf("已导入集合包 %s", nc.Name)
	a.setStatus(a.transferMsg, false)
}

// windowDir is where an imported collection directory is created: beside the
// active collection when it is on disk, otherwise under the config directory.
func (a *app) windowDir() string {
	if col := a.currentCollection(); col != nil && col.Dir != "" {
		return filepath.Dir(col.Dir)
	}
	if dir, err := os.UserConfigDir(); err == nil {
		return dir
	}
	return os.TempDir()
}

func (a *app) runExport(col *collection, format string) {
	// Raw exports take the whole collection; the scope checkboxes do not apply.
	if format == fmtExportRawDir {
		a.exportRawCollectionDir(col)
		return
	}
	if format == fmtExportRawZip {
		a.exportRawCollectionZip(col)
		return
	}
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
	case fmtExportPDF:
		markdown = exportMarkdownScope(col, reqs, docs)
		defaultName += ".pdf"
	case fmtExportHTML:
		htmlText := collectionHTMLExport(col.Name, col.Dir, reqs, docs)
		content = []byte(htmlText)
		defaultName += ".html"
	case fmtExportOpenAPI:
		b, err := exportOpenAPIScope(col, reqs)
		if err != nil {
			a.transferMsg = err.Error()
			return
		}
		content = b
		defaultName += "-openapi.json"
	default:
		zipExport = true
		defaultName += "-markdown.zip"
	}
	path, err := pickExportSave(defaultName)
	if err != nil || path == "" {
		if err != nil {
			a.transferMsg = redact.Error(err)
		}
		return
	}
	if format == fmtExportPDF {
		pages, perr := exportPDF(markdown, path, a.prefs.PDFFont)
		if perr != nil {
			a.transferMsg = redact.Error(perr)
			a.setStatus(a.transferMsg, true)
			return
		}
		a.transferMsg = Tf("已导出 %s（%d 页）", redact.Path(path), pages)
		a.setStatus(a.transferMsg, false)
		return
	}
	if zipExport {
		if err := writeMarkdownZip(col, reqs, docs, path); err != nil {
			a.transferMsg = redact.Error(err)
			a.setStatus(a.transferMsg, true)
			return
		}
		a.transferMsg = Tf("已导出 %s", redact.Path(path))
		a.setStatus(a.transferMsg, false)
		return
	}
	if err := os.WriteFile(path, content, 0o644); err != nil {
		a.transferMsg = redact.Error(err)
		a.setStatus(a.transferMsg, true)
		return
	}
	a.transferMsg = Tf("已导出 %s", redact.Path(path))
	a.setStatus(a.transferMsg, false)
}

func (a *app) exportRawCollectionDir(col *collection) {
	paths, err := pickDirectory(a.win, T("选择导出位置"))
	if err != nil {
		a.transferMsg = redact.Error(err)
		return
	}
	if len(paths) == 0 {
		return
	}
	target, err := exportRawDir(col, paths[0])
	if err != nil {
		a.transferMsg = redact.Error(err)
		a.setStatus(a.transferMsg, true)
		return
	}
	a.transferMsg = Tf("已导出 %s", redact.Path(target))
	a.setStatus(a.transferMsg, false)
}

func (a *app) exportRawCollectionZip(col *collection) {
	path, err := pickExportSave(safeFileName(col.Name) + ".zip")
	if err != nil || path == "" {
		if err != nil {
			a.transferMsg = redact.Error(err)
		}
		return
	}
	f, err := os.Create(path)
	if err != nil {
		a.transferMsg = redact.Error(err)
		a.setStatus(a.transferMsg, true)
		return
	}
	exportErr := exportRawZip(col, f)
	closeErr := f.Close()
	if exportErr != nil {
		a.transferMsg = redact.Error(exportErr)
		a.setStatus(a.transferMsg, true)
		return
	}
	if closeErr != nil {
		a.transferMsg = redact.Error(closeErr)
		a.setStatus(a.transferMsg, true)
		return
	}
	a.transferMsg = Tf("已导出 %s", redact.Path(path))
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
