package main

import (
	"strings"

	"github.com/egoist/mygo"
	"github.com/egoist/mygo/ui"
)

func (a *app) openCodeGen(tab *tab) {
	if tab == nil || tab.Req == nil {
		return
	}
	a.codeLang = "curl"
	a.codeText = codeSnippet(tab.Req, a.codeLang)
	a.codeOpen = true
}

func (a *app) codeDialog(c *ui.Context) {
	appModal(c, &a.codeOpen, func() {
		ui.Text(c, T("代码生成")).Bold().FontSize(16)
		ui.Row(c).Gap(8).AlignItems(ui.Center).Children(func() {
			ui.Text(c, T("语言")).FontSize(12)
			langs := []string{"curl", "fetch", "axios", "go", "python"}
			lang := a.codeLang
			ui.Select(c, &lang, langs).Height(appControlHeight).Width(130).Label(T("代码语言"))
			if lang != a.codeLang {
				a.codeLang = lang
				if tb := a.activeTab(); tb != nil && tb.Req != nil {
					a.codeText = codeSnippet(tb.Req, lang)
				}
			}
		})
		ui.TextArea(c, &a.codeText).Fill().MinHeight(220).Font("monospace").Label(T("生成代码"))
		ui.Row(c).Gap(8).Justify(ui.End).Children(func() {
			if ui.Button(c, T("复制")).Label(T("复制生成代码")).Clicked() {
				mygo.Clipboard.WriteText(a.codeText)
				a.setStatus(T("已复制生成代码"), false)
			}
			if ui.PrimaryButton(c, T("完成")).Label(T("关闭代码生成")).Clicked() {
				a.codeOpen = false
			}
		})
	})
}

func (a *app) curlImportDialog(c *ui.Context) {
	appModal(c, &a.curlOpen, func() {
		t := c.Theme()
		ui.Text(c, T("从 cURL 导入")).Bold().FontSize(16)
		ui.Text(c, T("支持 -X、-H、-d/--data、--data-raw、-u 与 URL；导入到当前请求草稿。")).FontSize(11).TextColor(t.TextMuted)
		ui.TextArea(c, &a.curlText).Fill().MinHeight(160).Font("monospace").Label(T("cURL 命令"))
		ui.Row(c).Gap(8).Justify(ui.End).Children(func() {
			if ui.Button(c, T("取消")).Label(T("取消 cURL 导入")).Clicked() {
				a.curlOpen = false
			}
			if ui.PrimaryButton(c, T("导入")).Label(T("确认 cURL 导入")).Clicked() {
				r, err := parseCurlImport(strings.TrimSpace(a.curlText))
				if err != nil {
					a.setStatus(err.Error(), true)
					return
				}
				tb := a.activeTab()
				if tb == nil || tb.Req == nil {
					a.setStatus(T("请先打开一个请求"), true)
					return
				}
				r.ID, r.Name, r.Folder, r.Seq = tb.Req.ID, tb.Req.Name, tb.Req.Folder, tb.Req.Seq
				*tb.Req = *r
				tb.Dirty = true
				a.curlOpen = false
				a.setStatus(T("已从 cURL 导入"), false)
			}
		})
	})
}
