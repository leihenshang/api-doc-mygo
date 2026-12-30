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

// exportFormat is one row of the export table: everything that differs
// between the formats — label, dialog hint and detail line, default file name
// suffix, whether the scope tree applies and how the files are written.
// Adding a format is one row; an id not in the table is reported as an error
// rather than silently exported as a markdown ZIP.
type exportFormat struct {
	id    string
	label string
	// suffix is appended to the safe collection name for the save dialog's
	// default name; the directory export picks its own destination instead.
	suffix string
	// raw marks a format that exports the whole collection: the scope
	// checkboxes do not apply and it chooses its own destination.
	raw bool
	// dirPicker asks for a directory instead of a file name.
	dirPicker bool
	// hint is the note under the picker; nil shows none. A function so the
	// translation follows the language the dialog is built in.
	hint func() string
	// detail draws the format's own state line under the hint (the PDF font
	// readout and why it cannot be used).
	detail func(a *app)
	// write does the export off the main thread and returns the path to show,
	// the page count for formats that report one, and any error.
	write func(j *exportJob) (target string, pages int, err error)
	// done formats the success message; nil uses the shared one.
	done func(target string, pages int) string
}

// exportJob is the snapshot an export writes from: the collection's name and
// directory (a shallow copy), the checked requests and documents, the chosen
// destination and the PDF font.
type exportJob struct {
	col  *collection
	reqs []*Request
	docs []*mdDoc
	path string
	font string
}

// exportRawHint describes the two whole-collection exports in the dialog.
func exportRawHint() string {
	return T("集合目录和集合 ZIP 导出整个集合，不使用上面的勾选范围；同步与密钥文件不会导出。")
}

// pdfExportDetail shows the font the PDF embeds, or why it cannot.
func pdfExportDetail(a *app) {
	if font, ferr := findPDFFont(a.prefs.PDFFont); ferr == nil {
		ui.Text(Tf("PDF 字体：%s", font)).Style(s.FontSize(11), s.TextColor(s.Palette.TextMuted), s.SingleLine(true))
	} else {
		ui.Text(ferr.Error()).Style(s.FontSize(11), s.TextColor(s.Palette.Danger))
	}
}

var exportFormats = []exportFormat{
	{
		id: fmtExportMarkdown, label: "Markdown", suffix: "-markdown.zip",
		write: func(j *exportJob) (string, int, error) {
			return j.path, 0, writeMarkdownZip(j.col, j.reqs, j.docs, j.path)
		},
	},
	{
		id: fmtExportHTML, label: "HTML", suffix: ".html",
		write: func(j *exportJob) (string, int, error) {
			htmlText := collectionHTMLExport(j.col.Name, j.col.Dir, j.reqs, j.docs)
			return j.path, 0, os.WriteFile(j.path, []byte(htmlText), 0o644)
		},
	},
	{
		id: fmtExportOpenAPI, label: "OpenAPI", suffix: "-openapi.json",
		write: func(j *exportJob) (string, int, error) {
			b, err := exportOpenAPIScope(j.col, j.reqs)
			if err != nil {
				return "", 0, err
			}
			return j.path, 0, os.WriteFile(j.path, b, 0o644)
		},
	},
	{
		id: fmtExportPDF, label: "PDF", suffix: ".pdf",
		detail: pdfExportDetail,
		write: func(j *exportJob) (string, int, error) {
			// Inline the documents' local images before laying out: the PDF is
			// written wherever the user picks, and relative collection paths
			// would otherwise not resolve from that folder.
			markdown := exportPDFScopeMarkdown(j.col, j.reqs, j.docs)
			pages, err := exportPDFFor(j.col, markdown, j.path, j.font)
			return j.path, pages, err
		},
		done: func(target string, pages int) string {
			return Tf("已导出 %s（%d 页）", redact.Path(target), pages)
		},
	},
	{
		id: fmtExportRawDir, label: "集合目录", raw: true, dirPicker: true,
		hint: exportRawHint,
		write: func(j *exportJob) (string, int, error) {
			target, err := exportRawDir(j.col, j.path)
			return target, 0, err
		},
	},
	{
		id: fmtExportRawZip, label: "集合 ZIP", raw: true, suffix: ".zip",
		hint: exportRawHint,
		write: func(j *exportJob) (string, int, error) {
			f, err := os.Create(j.path)
			if err != nil {
				return "", 0, err
			}
			exportErr := exportRawZip(j.col, f)
			closeErr := f.Close()
			if exportErr != nil {
				return "", 0, exportErr
			}
			return j.path, 0, closeErr
		},
	},
}

func exportFormatByID(id string) (*exportFormat, bool) {
	for i := range exportFormats {
		if exportFormats[i].id == id {
			return &exportFormats[i], true
		}
	}
	return nil, false
}

// labelText is the format's label in the current language. The two collection
// exports need a translation; product names read the same in both languages.
func (f *exportFormat) labelText() string {
	switch f.label {
	case "集合目录":
		return T("集合目录")
	case "集合 ZIP":
		return T("集合 ZIP")
	default:
		return f.label
	}
}

func exportFormatLabel(id string) string {
	if f, ok := exportFormatByID(id); ok {
		return f.labelText()
	}
	return "Markdown"
}

func exportFormatFromLabel(label string) string {
	for i := range exportFormats {
		if exportFormats[i].labelText() == label {
			return exportFormats[i].id
		}
	}
	return fmtExportMarkdown
}

func exportFormatLabels() []string {
	labels := make([]string, len(exportFormats))
	for i := range exportFormats {
		labels[i] = exportFormats[i].labelText()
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
	sz := c.Size().Peek()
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
				col = col.Style(s.Height(height))
			}
			col.Children(func() {
				// Compact by design: FillEqually shares the explicit width between
				// the two labels, AlignSelf(Start) keeps the dialog column from
				// stretching it back to the full body width.
				// The chip writes the mode on change and rebuilds the dialog: the
				// old shape compared a copy at build time, so picking 导出 never
				// switched anything.
				modeSig := a.ensureForms().ints.get("transfer-mode", mode)
				compactSegmentedSignal(modeSig, T("导入"), T("导出")).Label(T("导入导出模式"))
				// The chip writes its signal; the watch switches the mode and
				// rebuilds the dialog for it, once per real choice.
				watchAfterChange(modeSig.Get, func() int {
					if a.transferMode == transferExport {
						return 1
					}
					return 0
				}, func(v int) {
					if v == 0 {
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
					if col == nil {
						ui.Text(T("请先打开集合")).Style(s.TextColor(s.Palette.Danger))
						return
					}
					if a.transferMode == transferImport || a.transferMode == "" {
						if a.transferMode == "" {
							a.transferMode = transferImport
						}
						ui.Text(T("支持 Postman v2 JSON、OpenAPI 3 JSON/YAML；脚本与断言不导入，会在结果里提示。")).Style(s.FontSize(11), s.TextColor(s.Palette.TextMuted))
						dialogField(T("文件或目录"), func() {
							ui.Row().Style(s.Gap(8), s.Align(s.Center)).Children(func() {
								a.ensureForms().input("transfer-path", a.transferPath, func(v string) { a.transferPath = v }).
									Placeholder(T("通过右侧按钮选择文件或目录")).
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
							a.ensureForms().input("transfer-folder", a.transferFolder, func(v string) { a.transferFolder = v }).
								Placeholder(T("留空为集合根")).
								Style(s.Width(s.Fill)).Label(T("导入目标分组"))
						})
						opts := make([]string, len(importFormatOptions))
						for i, o := range importFormatOptions {
							opts[i] = T(o.label)
						}
						shown := importFormatLabel(a.importFormat)
						dialogField(T("导入格式"), func() {
							a.ensureForms().selectStr("import-format", shown, opts, func(v string) {
								a.importFormat = importFormatFromLabel(v)
							}).Style(s.Height(appControlHeight), s.Width(s.Fill)).Label(T("导入格式"))
						})
					} else {
						// Raw exports take the whole collection and ignore the scope
						// checkboxes (exportRawHint says so): hide the tree for them
						// instead of offering checkboxes that do nothing.
						rawFormat := a.transferFormat == fmtExportRawDir || a.transferFormat == fmtExportRawZip
						if !rawFormat {
							ui.Text(T("勾选导出范围；Markdown 按集合目录结构打成 ZIP；HTML/PDF 含请求、字段、文档；OpenAPI 为 3.0 JSON。")).Style(s.FontSize(11), s.TextColor(s.Palette.TextMuted))
							a.ensureExportSelection(a.currentCollection())
							a.exportScopeTree(a.currentCollection())
						}
						dialogField(T("导出格式"), func() {
							shown := exportFormatLabel(exportFormat)
							a.ensureForms().selectStr("export-format", shown, exportFormatLabels(), func(v string) {
								a.transferFormat = exportFormatFromLabel(v)
								// A raw export drops the scope tree, so the dialog
								// is drawn again for the chosen format.
								a.transferTouch()
							}).Style(s.Height(appControlHeight), s.Width(s.Fill)).Label(T("导出格式"))
						})
						a.transferFormat = exportFormat
						if f, ok := exportFormatByID(exportFormat); ok {
							if f.hint != nil {
								ui.Text(f.hint()).Style(s.FontSize(11), s.TextColor(s.Palette.TextMuted))
							}
							if f.detail != nil {
								f.detail(a)
							}
						}
					}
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

// transferAsync runs work off the main thread and its apply on it. work
// returns the main-thread step that shows the outcome (nil when there is
// nothing to show). With no window, as in headless tests, both run inline so a
// call still returns with the result in place. The queue is a single slot:
// one import or export at a time, separate from the shared jobs queue that
// streaming sends can hold.
func (a *app) transferAsync(work func() func()) {
	if a.win == nil {
		if apply := work(); apply != nil {
			apply()
		}
		return
	}
	a.transferJobs.Go(func() {
		apply := work()
		if apply != nil {
			a.win.Update(apply)
		}
	})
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
	// Snapshot the inputs on the main thread: the job below reads them while
	// the dialog's fields stay editable.
	folder := strings.Trim(strings.TrimSpace(a.transferFolder), "/")
	format := a.importFormat
	isDir := info.IsDir()
	// The importers write into the collection directory, and the Insomnia one
	// also records its imported environments in the collection's in-memory
	// map. The job runs off the main thread, so it writes a copy whose Envs
	// and EnvOrder belong to the job; the reload in apply reads the saved
	// environments back from disk.
	jobCol := *col
	jobCol.Envs = make(map[string]*environment, len(col.Envs))
	for name, env := range col.Envs {
		jobCol.Envs[name] = env
	}
	jobCol.EnvOrder = append([]string(nil), col.EnvOrder...)
	jobColPtr := &jobCol
	a.transferAsync(func() func() {
		var rep importReport
		var err error
		switch {
		case isDir:
			rep, err = importBruno(jobColPtr, folder, path)
		default:
			data, rerr := os.ReadFile(path)
			if rerr != nil {
				err = rerr
			} else {
				lower := strings.ToLower(path) + " " + strings.ToLower(string(data[:min(len(data), 512)]))
				switch {
				case format == fmtInsomnia || (format == fmtAuto && strings.Contains(lower, "insomnia")):
					rep, err = importInsomnia(jobColPtr, folder, data)
				case format == fmtBruno || (format == fmtAuto && strings.HasSuffix(strings.ToLower(path), ".bru")):
					r, perr := parseBru(data)
					if perr != nil {
						err = perr
					} else {
						r.Folder = folder
						if werr := writeImportedRequest(jobColPtr, r); werr != nil {
							err = werr
						} else {
							rep.Requests = 1
						}
					}
				case format == fmtOpenAPI || (format == fmtAuto && (strings.Contains(lower, "openapi") || strings.Contains(lower, "swagger"))):
					rep, err = importOpenAPI(jobColPtr, folder, data)
				default:
					rep, err = importPostman(jobColPtr, folder, data)
				}
			}
		}
		return func() {
			if err != nil {
				a.transferMsg = err.Error()
				return
			}
			// The collection is re-read on the main thread: the reload writes
			// the tree's model, which the UI reads while it draws.
			a.reloadCollection(col)
			a.transferMsg = fmt.Sprintf(T("已导入 %d 个请求"), rep.Requests)
			if len(rep.Warnings) > 0 {
				a.transferMsg += T("；") + strings.Join(rep.Warnings, T("；"))
			}
			a.setStatus(a.transferMsg, false)
		}
	})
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
	// The destination parent depends on the active collection, so resolve it
	// before the package unpacks in the background.
	parent := a.windowDir()
	a.transferAsync(func() func() {
		dest, err := importCollectionPackage(parent, src, "")
		if err != nil {
			return func() { a.transferMsg = err.Error() }
		}
		nc, lerr := loadCollection(dest)
		if lerr != nil {
			return func() { a.transferMsg = lerr.Error() }
		}
		return func() {
			a.adoptCollection(nc)
			a.openOverview()
			a.transferMsg = Tf("已导入集合包 %s", nc.Name)
			a.setStatus(a.transferMsg, false)
		}
	})
}

// windowDir is where an imported collection directory is created: beside the
// active collection when it is on disk, otherwise under the config directory.
func (a *app) windowDir() string {
	// 设置里的「默认集合根」是新导入集合的落点：配置了且目录存在时优先。
	// 空值或目录不存在时回落到旧行为（活跃集合旁边 / 配置目录 / 临时目录）。
	if root := strings.TrimSpace(a.prefs.CollectionRoot); root != "" {
		if st, err := os.Stat(root); err == nil && st.IsDir() {
			return root
		}
	}
	if col := a.currentCollection(); col != nil && col.Dir != "" {
		return filepath.Dir(col.Dir)
	}
	if dir, err := os.UserConfigDir(); err == nil {
		return dir
	}
	return os.TempDir()
}

func (a *app) runExport(col *collection, format string) {
	f, ok := exportFormatByID(format)
	if !ok {
		msg := T("不支持的导出格式：") + format
		a.transferMsg = msg
		a.setStatus(msg, true)
		return
	}
	// Raw exports take the whole collection; the scope checkboxes do not apply.
	var reqs []*Request
	var docs []*mdDoc
	if !f.raw {
		reqs, docs = a.selectedExport(col)
		if len(reqs) == 0 && len(docs) == 0 {
			a.transferMsg = T("没有勾选任何请求或文档")
			return
		}
	}
	path, ok := a.pickExportDest(f, col)
	if !ok {
		return
	}
	// Snapshot what the job reads: the selection slices, the collection's name
	// and directory (a shallow copy: exports only read them) and the PDF font.
	// The request and document models are read-only while the modal is up.
	colSnap := *col
	job := &exportJob{
		col:  &colSnap,
		reqs: append([]*Request(nil), reqs...),
		docs: append([]*mdDoc(nil), docs...),
		path: path,
		font: a.prefs.PDFFont,
	}
	a.transferAsync(func() func() {
		target, pages, err := f.write(job)
		if err != nil {
			return func() {
				a.transferMsg = redact.Error(err)
				a.setStatus(a.transferMsg, true)
			}
		}
		return func() {
			if f.done != nil {
				a.transferMsg = f.done(target, pages)
			} else {
				a.transferMsg = Tf("已导出 %s", redact.Path(target))
			}
			a.setStatus(a.transferMsg, false)
		}
	})
}

// pickExportDest asks for the destination on the main thread: a folder for the
// collection directory export, the save dialog for everything else. It
// reports false when the user cancelled or the picker failed, with the failure
// already in transferMsg.
func (a *app) pickExportDest(f *exportFormat, col *collection) (string, bool) {
	if f.dirPicker {
		paths, err := pickDirectory(a.win, T("选择导出位置"))
		if err != nil {
			a.transferMsg = redact.Error(err)
			return "", false
		}
		if len(paths) == 0 {
			return "", false
		}
		return paths[0], true
	}
	path, err := pickExportSave(safeFileName(col.Name) + f.suffix)
	if err != nil || path == "" {
		if err != nil {
			a.transferMsg = redact.Error(err)
		}
		return "", false
	}
	return path, true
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
