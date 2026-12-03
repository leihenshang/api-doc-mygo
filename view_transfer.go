package main

import (
	"fmt"
	"os"
	"path/filepath"
	"strings"

	"github.com/egoist/mygo"
	"github.com/egoist/mygo/ui"
)

func (a *app) transferDialog(c *ui.Context) {
	if !a.transferOpen {
		return
	}
	appModal(c, &a.transferOpen, func() {
		t := c.Theme()
		ui.Text(c, "导入 / 导出").Bold().FontSize(16)
		mode := 0
		if a.transferMode == "导出" {
			mode = 1
		}
		ui.Segmented(c, &mode, "导入", "导出").Label("导入导出模式")
		if mode == 0 {
			a.transferMode = "导入"
		} else {
			a.transferMode = "导出"
		}
		col := a.currentCollection()
		if col == nil {
			ui.Text(c, "请先打开集合").TextColor(t.Danger)
			return
		}
		if a.transferMode == "导入" || a.transferMode == "" {
			if a.transferMode == "" {
				a.transferMode = "导入"
			}
			ui.Text(c, "支持 Postman v2 JSON、OpenAPI 3 JSON/YAML；脚本与断言不导入，会在结果里提示。").FontSize(11).TextColor(t.TextMuted)
			ui.TextInput(c, &a.transferPath).Placeholder("Postman/Insomnia/OpenAPI/Bruno 文件或集合目录").Width(480).Label("导入文件路径")
			ui.TextInput(c, &a.transferFolder).Placeholder("目标分组（留空为集合根）").Width(280).Label("导入目标分组")
			format := a.importFormat
			if format == "" {
				format = "自动识别"
			}
			ui.Select(c, &format, []string{"自动识别", "Postman", "Insomnia", "OpenAPI", "Bruno", "集合包"}).Width(140).Label("导入格式")
			a.importFormat = format
			if ui.PrimaryButton(c, "开始导入").Label("开始导入文件").Clicked() {
				a.runImport(col)
			}
		} else {
			ui.Text(c, "勾选导出范围；Markdown/HTML 含请求、字段、文档；OpenAPI 为 3.0 JSON。").FontSize(11).TextColor(t.TextMuted)
			a.ensureExportSelection(col)
			a.exportScopeTree(c, col)
			format := a.transferFormat
			if format == "" {
				format = "Markdown"
			}
			ui.Select(c, &format, []string{"Markdown", "HTML", "OpenAPI"}).Width(150).Label("导出格式")
			a.transferFormat = format
			if ui.PrimaryButton(c, "导出…").Label("导出集合").Clicked() {
				a.runExport(col, format)
			}
		}
		if a.transferMsg != "" {
			ui.Text(c, a.transferMsg).FontSize(11).TextColor(t.TextMuted).Selectable()
		}
		ui.Row(c).Gap(8).Justify(ui.End).Children(func() {
			if ui.Button(c, "关闭").Label("关闭导入导出").Clicked() {
				a.transferOpen = false
			}
		})
	})
}

func (a *app) runImport(col *collection) {
	path := strings.TrimSpace(a.transferPath)
	if path == "" {
		a.transferMsg = "请填写文件路径"
		return
	}
	folder := strings.Trim(strings.TrimSpace(a.transferFolder), "/")
	info, statErr := os.Stat(path)
	var rep importReport
	var err error
	switch {
	case statErr == nil && info.IsDir() && a.importFormat == "集合包":
		dest, ierr := importCollectionPackage(filepath.Dir(col.Dir), path, "")
		if ierr != nil {
			a.transferMsg = ierr.Error()
			return
		}
		if nc, lerr := loadCollection(dest); lerr == nil {
			a.collections = append(a.collections, nc)
			a.activeCol = len(a.collections) - 1
			a.transferMsg = "已导入集合包 " + dest
			a.setStatus(a.transferMsg, false)
		}
		return
	case statErr == nil && info.IsDir():
		rep, err = importBruno(col, folder, path)
	case statErr == nil && a.importFormat == "集合包":
		dest, ierr := importCollectionPackage(filepath.Dir(col.Dir), path, "")
		if ierr != nil {
			a.transferMsg = ierr.Error()
			return
		}
		if nc, lerr := loadCollection(dest); lerr == nil {
			a.collections = append(a.collections, nc)
			a.activeCol = len(a.collections) - 1
			a.transferMsg = "已导入集合包 " + dest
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
		case a.importFormat == "Insomnia" || (a.importFormat == "自动识别" && strings.Contains(lower, "insomnia")):
			rep, err = importInsomnia(col, folder, data)
		case a.importFormat == "Bruno" || (a.importFormat == "自动识别" && strings.HasSuffix(strings.ToLower(path), ".bru")):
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
		case a.importFormat == "OpenAPI" || (a.importFormat == "自动识别" && (strings.Contains(lower, "openapi") || strings.Contains(lower, "swagger"))):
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
	a.transferMsg = fmt.Sprintf("已导入 %d 个请求", rep.Requests)
	if len(rep.Warnings) > 0 {
		a.transferMsg += "；" + strings.Join(rep.Warnings, "；")
	}
	a.setStatus(a.transferMsg, false)
}

func (a *app) runExport(col *collection, format string) {
	reqs, docs := a.selectedExport(col)
	if len(reqs) == 0 && len(docs) == 0 {
		a.transferMsg = "没有勾选任何请求或文档"
		return
	}
	var content []byte
	defaultName := safeFileName(col.Name)
	switch format {
	case "HTML":
		htmlText, _ := docExportHTML(col.Name, exportMarkdownScope(col, reqs, docs), col.Dir)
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
		content = []byte(exportMarkdownScope(col, reqs, docs))
		defaultName += ".md"
	}
	path, err := mygo.Dialog.Save(mygo.SaveDialogOptions{DefaultPath: defaultName})
	if err != nil || path == "" {
		if err != nil {
			a.transferMsg = err.Error()
		}
		return
	}
	if err := os.WriteFile(path, content, 0o644); err != nil {
		a.transferMsg = err.Error()
		return
	}
	a.transferMsg = "已导出 " + path
	a.setStatus(a.transferMsg, false)
}
