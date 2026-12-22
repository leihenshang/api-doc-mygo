package app

import (
	"strings"

	"github.com/egoist/mygo"
	"github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
)

func (a *app) openCodeGen(tab *tab) {
	if tab == nil || tab.Req == nil {
		return
	}
	a.codeLang = "curl"
	a.codeText = codeSnippet(a.codeRequest(tab), a.codeLang)
	a.codeOpen = true
}

// codeRequest is the request with {{variables}} substituted, so the generated
// code can be run as-is. The dialog and the "导出 CURL" menu both go through
// it; reading tab.Req directly left placeholders such as {{baseUrl}} in the
// copied command.
func (a *app) codeRequest(tab *tab) *Request {
	if tab == nil {
		return nil
	}
	return a.codeRequestFor(tab.Req)
}

func (a *app) codeRequestFor(r *Request) *Request {
	if r == nil {
		return nil
	}
	var env *environment
	// A shared request is not part of any collection; resolving it against the
	// viewer's active environment could substitute unrelated values.
	if !r.ReadOnly {
		if idx := a.collectionOwning(r, nil); idx >= 0 && idx < len(a.collections) {
			env = a.envForCollection(a.collections[idx])
		} else {
			env = a.currentEnv()
		}
	}
	return resolveCodeRequest(r, env)
}

// resolveCodeRequest returns a copy whose URL, parameters, headers, body, form
// and auth carry their resolved values. Unresolved placeholders are left as
// written so the user can see which variable is missing.
func resolveCodeRequest(r *Request, env *environment) *Request {
	if r == nil {
		return nil
	}
	c := r.Clone()
	resolveOne := func(s string) string {
		out, _ := resolveWithScopes(s, env, c.Vars, c.FolderVars, c.CollectionVars, c.Globals)
		return out
	}
	c.URL = resolveOne(c.URL)
	c.Params = resolveKVsScopes(mergeCodeParams(c.DefaultParams, c.Params), env, c.Vars, c.FolderVars, c.CollectionVars, c.Globals)
	c.Headers = resolveKVsScopes(mergeCodeHeaders(c.DefaultHeaders, c.Headers), env, c.Vars, c.FolderVars, c.CollectionVars, c.Globals)
	c.BodyRaw = resolveOne(c.BodyRaw)
	c.BodyForm = resolveKVsScopes(c.BodyForm, env, c.Vars, c.FolderVars, c.CollectionVars, c.Globals)
	c.AuthUser, c.AuthPass = resolveOne(c.AuthUser), resolveOne(c.AuthPass)
	c.AuthToken, c.AuthKey, c.AuthValue = resolveOne(c.AuthToken), resolveOne(c.AuthKey), resolveOne(c.AuthValue)
	if c.DefaultAuth != nil {
		auth := *c.DefaultAuth
		auth.User, auth.Pass = resolveOne(auth.User), resolveOne(auth.Pass)
		auth.Token, auth.Key, auth.Value = resolveOne(auth.Token), resolveOne(auth.Key), resolveOne(auth.Value)
		c.DefaultAuth = &auth
	}
	return c
}

// mergeCodeParams layers request params over inherited ones the same way the
// send path does: an own row with the same name replaces the inherited one,
// and a disabled own row still suppresses it.
func mergeCodeParams(inherited, own []KV) []KV {
	ownNames := make(map[string]bool, len(own))
	for _, k := range own {
		ownNames[k.Name] = true
	}
	out := make([]KV, 0, len(inherited)+len(own))
	for _, k := range inherited {
		if !ownNames[k.Name] {
			out = append(out, k)
		}
	}
	return append(out, own...)
}

// mergeCodeHeaders resolves inherited and own headers separately, letting an
// own header replace the inherited one with the same name.
func mergeCodeHeaders(inherited, own []KV) []KV {
	out := make([]KV, 0, len(inherited)+len(own))
	index := make(map[string]int, len(own))
	for _, k := range own {
		if k.Name != "" {
			index[k.Name] = -1
		}
	}
	// Own rows keep their order; inherited rows come first unless replaced.
	for _, k := range inherited {
		if _, taken := index[k.Name]; taken {
			continue
		}
		out = append(out, k)
	}
	for _, k := range own {
		out = append(out, k)
	}
	return out
}

func (a *app) codeDialog() {
	appModalAt(&a.codeOpen, appDialogWide, T("代码生成"), func() {
		ui.Row().Style(style.Gap(8), style.Align(style.Center)).Children(func() {
			ui.Text(T("语言")).Style(style.FontSize(12))
			langs := []string{"curl", "fetch", "axios", "go", "python"}
			lang := a.codeLang
			// TODO(mygo 1.0): ui.Select takes a signal in 1.0, not a pointer: keep lang in a *ui.Signal and pass it
			selectField(&lang, langs).Style(style.Height(appControlHeight), style.Width(130)).Label(T("代码语言"))
			if lang != a.codeLang {
				a.codeLang = lang
				if tb := a.activeTab(); tb != nil && tb.Req != nil {
					a.codeText = codeSnippet(a.codeRequest(tb), lang)
				}
			}
		})
		// TODO(mygo 1.0): ui.TextArea takes a signal in 1.0, not a pointer: keep a.codeText in a *ui.Signal and pass it
		textAreaField(&a.codeText).Style(style.Width(style.Fill), style.Height(style.Fill), style.MinHeight(220), style.Font("monospace")).Label(T("生成代码"))
		ui.Row().Style(style.Gap(8), style.Justify(style.End)).Children(func() {
			controlButton(T("复制"), T("复制生成代码")).OnClick(func() {
				mygo.Clipboard.WriteText(a.codeText)
				a.setStatus(T("已复制生成代码"), false)
			})
			// TODO(mygo 1.0): this handler changes a.codeOpen, which the view now reads once: keep it in a signal (ui.NewSignal) and give the elements showing it the signal or a function
			controlPrimaryButton(T("完成"), T("关闭代码生成")).OnClick(func() {
				a.codeOpen = false
			})
		})
	})
}

func (a *app) curlImportDialog() {
	appModalAt(&a.curlOpen, appDialogWide, T("从 cURL 导入"), func() {
		ui.Text(T("支持 -X、-H、-d/--data、--data-raw、-u 与 URL；导入到当前请求草稿。")).Style(style.FontSize(11), style.TextColor(style.Palette.TextMuted))
		// TODO(mygo 1.0): ui.TextArea takes a signal in 1.0, not a pointer: keep a.curlText in a *ui.Signal and pass it
		textAreaField(&a.curlText).Style(style.Width(style.Fill), style.Height(style.Fill), style.MinHeight(160), style.Font("monospace")).Label(T("cURL 命令"))
		ui.Row().Style(style.Gap(8), style.Justify(style.End)).Children(func() {
			// TODO(mygo 1.0): this handler changes a.curlOpen, which the view now reads once: keep it in a signal (ui.NewSignal) and give the elements showing it the signal or a function
			controlButton(T("取消"), T("取消 cURL 导入")).OnClick(func() {
				a.curlOpen = false
			})
			// TODO(mygo 1.0): Clicked() is gone: run the code in .OnClick(func() { … }) (left as it is: the if has an init, an else, or leaves the function)
			controlPrimaryButton(T("导入"), T("确认 cURL 导入")).OnClick(func() {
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

			})
		})
	})
}
