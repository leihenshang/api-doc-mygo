package app

import "github.com/egoist/mygo/ui"

// requestSettingsPane is the 设置 segment: what the ⋯ menu used to open in a
// dialog, now a page of the request itself, so a setting is read and changed
// next to the request it belongs to.
//
// Every control writes a field Request already has; nothing here is stored
// twice. nil means "follow the global setting", which is what the three-state
// selects spell out.
func (a *app) requestSettingsPane(c *ui.Context, tab *tab) {
	t := c.Theme()
	r := tab.Req
	ui.Column(c).Gap(0).Children(func() {
		ui.Text(c, T("未显式设置时跟随全局设置；保存后写入请求文件")).
			FontSize(11).TextColor(t.TextMuted).Padding(0, 2, 10, 2)
		ui.Column(c).Gap(11).Children(func() {
			formRow(c, T("超时"), func() {
				timeout := float64(r.TimeoutSec)
				a.numberStepper(c, "req-settings-timeout", &timeout, 0, 300, 1, func() {
					r.TimeoutSec = int(timeout)
					tab.Dirty = true
				})
				ui.Text(c, T("秒（0 = 跟随全局）")).FontSize(11).TextColor(t.TextMuted).Shrink(0)
			})
			formRow(c, T("跟随重定向"), func() {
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
					case T("跟随"):
						v := true
						r.FollowRedirects = &v
					case T("不跟随"):
						v := false
						r.FollowRedirects = &v
					default:
						r.FollowRedirects = nil
					}
					tab.Dirty = true
				}
			})
			formRow(c, T("最大重定向次数"), func() {
				maxR := float64(r.MaxRedirects)
				a.numberStepper(c, "req-settings-maxredirect", &maxR, 0, 50, 1, func() {
					r.MaxRedirects = int(maxR)
					tab.Dirty = true
				})
			})
			formRow(c, T("URL 编码"), func() {
				enc := T("跟随全局")
				if r.EncodeURL != nil {
					if *r.EncodeURL {
						enc = T("编码")
					} else {
						enc = T("不编码")
					}
				}
				var changed bool
				enc, changed = selectString(c, enc, []string{T("跟随全局"), T("编码"), T("不编码")}, T("URL 编码"))
				if changed {
					switch enc {
					case T("编码"):
						v := true
						r.EncodeURL = &v
					case T("不编码"):
						v := false
						r.EncodeURL = &v
					default:
						r.EncodeURL = nil
					}
					tab.Dirty = true
				}
			})
			formRow(c, T("证书校验"), func() {
				mode := T("跟随全局")
				if r.InsecureSSL != nil && *r.InsecureSSL {
					mode = T("忽略校验")
				}
				ui.Row(c).Gap(8).AlignItems(ui.Center).Children(func() {
					if picked, changed := selectString(c, mode, []string{T("跟随全局"), T("忽略校验")}, T("证书校验")); changed {
						if picked == T("忽略校验") {
							v := true
							r.InsecureSSL = &v
						} else {
							r.InsecureSSL = nil
						}
						tab.Dirty = true
					}
					global := T("校验")
					if a.prefs.InsecureSSL {
						global = T("忽略校验")
					}
					ui.Text(c, T("全局：")+global).FontSize(11).TextColor(t.TextMuted)
				})
			})
		})
		ui.Spacer(c).Height(14)
		readOnlyLine(c, T("生命周期"), lifecycleLine(r))
		if summary := respDocSummary(r.RespDoc); summary != "" {
			readOnlyLine(c, T("响应文档"), summary)
		} else {
			readOnlyLine(c, T("响应文档"), T("未设置"))
		}
	})
}

// readOnlyLine is one of the settings page's two mirror lines: a bold label and
// the value the server keeps, which the app shows but never writes.
func readOnlyLine(c *ui.Context, label, value string) {
	t := c.Theme()
	ui.Row(c).Gap(8).AlignItems(ui.Start).Padding(0, 2, 4, 2).Children(func() {
		ui.Text(c, label).FontSize(11).Bold().Width(104).Shrink(0)
		ui.Text(c, value).FontSize(11).TextColor(t.TextMuted).Grow(1).Selectable()
	})
}

// selectString renders a label + select and returns the selected value. The
// caller applies the returned value, so this stays a pure widget helper.
func selectString(c *ui.Context, value string, options []string, label string) (string, bool) {
	// 与步进器 / 输入框同高：MyGo 的 Select 走 Button 样式（上下 padding Space(1.5)
	// 加下拉箭头），默认比单行 TextInput 高约 6 DIP，不显式设高就会高低不齐。
	sel := ui.Select(c, &value, options).Width(160).Height(appControlHeight).Label(label)
	return value, sel.Changed()
}
