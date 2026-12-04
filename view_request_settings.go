package main

import "github.com/egoist/mygo/ui"

func (a *app) requestSettingsDialog(c *ui.Context) {
	if !a.reqSettingsOpen {
		return
	}
	appModal(c, &a.reqSettingsOpen, func() {
		t := c.Theme()
		tb := a.activeTab()
		if tb == nil || tb.Req == nil {
			ui.Text(c, T("请先打开一个请求")).TextColor(t.TextMuted)
			return
		}
		r := tb.Req
		ui.Text(c, T("请求设置")).Bold().FontSize(16)
		ui.Text(c, T("未显式设置时跟随 settings.json；保存后写入请求文件。")).FontSize(11).TextColor(t.TextMuted)
		if summary := respDocSummary(r.RespDoc); summary != "" {
			ui.Text(c, T("响应文档：")+summary).FontSize(11).TextColor(t.TextMuted)
		}

		ui.Text(c, T("生命周期")).Bold().FontSize(12)
		ui.Text(c, lifecycleLine(r)).FontSize(11).TextColor(t.TextMuted).Selectable()

		ui.Text(c, T("超时（秒，0 = 跟随全局）")).Bold().FontSize(12)
		timeout := float64(r.TimeoutSec)
		if ui.NumberInput(c, &timeout, 0, 300, 1).Changed() {
			r.TimeoutSec = int(timeout)
			tb.Dirty = true
		}

		ui.Text(c, T("跟随重定向")).Bold().FontSize(12)
		follow := T("跟随全局")
		if r.FollowRedirects != nil {
			if *r.FollowRedirects {
				follow = T("跟随")
			} else {
				follow = T("不跟随")
			}
		}
		follow, changed := selectString(c, follow, []string{T("跟随全局"), T("跟随"), T("不跟随")}, T("跟随重定向"))
		if changed {
			switch follow {
			case "跟随":
				v := true
				r.FollowRedirects = &v
			case "不跟随":
				v := false
				r.FollowRedirects = &v
			default:
				r.FollowRedirects = nil
			}
			tb.Dirty = true
		}

		ui.Text(c, T("最大重定向次数")).Bold().FontSize(12)
		maxR := float64(r.MaxRedirects)
		if ui.NumberInput(c, &maxR, 0, 50, 1).Changed() {
			r.MaxRedirects = int(maxR)
			tb.Dirty = true
		}

		ui.Text(c, T("URL 编码")).Bold().FontSize(12)
		enc := T("跟随全局")
		if r.EncodeURL != nil {
			if *r.EncodeURL {
				enc = T("编码")
			} else {
				enc = T("不编码")
			}
		}
		enc, changed = selectString(c, enc, []string{T("跟随全局"), T("编码"), T("不编码")}, T("URL 编码"))
		if changed {
			switch enc {
			case "编码":
				v := true
				r.EncodeURL = &v
			case "不编码":
				v := false
				r.EncodeURL = &v
			default:
				r.EncodeURL = nil
			}
			tb.Dirty = true
		}

		ui.Checkbox(c, &r.InsecureSSL, T("忽略证书校验")).Label(T("请求忽略证书校验"))
		ui.Row(c).Gap(8).Justify(ui.End).Children(func() {
			if ui.PrimaryButton(c, T("完成")).Label(T("关闭请求设置")).Clicked() {
				a.reqSettingsOpen = false
			}
		})
	})
}

// selectString renders a label + select and returns the selected value. The
// caller applies the returned value, so this stays a pure widget helper.
func selectString(c *ui.Context, value string, options []string, label string) (string, bool) {
	sel := ui.Select(c, &value, options).Width(160).Label(label)
	return value, sel.Changed()
}
