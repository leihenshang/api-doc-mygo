package app

import (
	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
	// requestSettingsPane is the 设置 segment: what the ⋯ menu used to open in a
	// dialog, now a page of the request itself, so a setting is read and changed
	// next to the request it belongs to.
	//
	// Every control writes a field Request already has; nothing here is stored
	// twice. nil means "follow the global setting", which is what the three-state
	// selects spell out.
)

func (a *app) requestSettingsPane(tab *tab) {
	r := tab.Req
	ui.Column().Style(s.Gap(0)).Children(func() {
		ui.Text(T("未显式设置时跟随全局设置；保存后写入请求文件")).
			Style(s.FontSize(11), s.TextColor(s.Palette.TextMuted), s.Padding(0, 2, 10, 2))
		ui.Column().Style(s.Gap(11)).Children(func() {
			formRow(T("超时"), func() {
				timeout := float64(r.TimeoutSec)
				a.numberStepper("req-settings-timeout", &timeout, 0, 300, 1, func() {
					r.TimeoutSec = int(timeout)
					tab.Dirty = true
				})
				ui.Text(T("秒（0 = 跟随全局）")).Style(s.FontSize(11), s.TextColor(s.Palette.TextMuted), s.NoShrink(true))
			})
			formRow(T("跟随重定向"), func() {
				follow := T("跟随全局")
				if r.FollowRedirects != nil {
					if *r.FollowRedirects {
						follow = T("跟随")
					} else {
						follow = T("不跟随")
					}
				}
				follow, changed := selectString(follow, []string{T("跟随全局"), T("跟随"), T("不跟随")}, T("跟随重定向"))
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
			formRow(T("最大重定向次数"), func() {
				maxR := float64(r.MaxRedirects)
				a.numberStepper("req-settings-maxredirect", &maxR, 0, 50, 1, func() {
					r.MaxRedirects = int(maxR)
					tab.Dirty = true
				})
			})
			formRow(T("URL 编码"), func() {
				enc := T("跟随全局")
				if r.EncodeURL != nil {
					if *r.EncodeURL {
						enc = T("编码")
					} else {
						enc = T("不编码")
					}
				}
				var changed bool
				enc, changed = selectString(enc, []string{T("跟随全局"), T("编码"), T("不编码")}, T("URL 编码"))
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
			formRow(T("证书校验"), func() {
				mode := T("跟随全局")
				if r.InsecureSSL != nil && *r.InsecureSSL {
					mode = T("忽略校验")
				}
				ui.Row().Style(s.Gap(8), s.Align(s.Center)).Children(func() {
					if picked, changed := selectString(mode, []string{T("跟随全局"), T("忽略校验")}, T("证书校验")); changed {
						if picked == T("忽略校验") {
							v := true
							r.InsecureSSL = &v
						} else {
							r.InsecureSSL = nil
						}
						tab.Dirty = true
					}
					// The hint names the global switch, which can be changed from
					// the settings dialog while this pane is up: the text is a
					// binding that follows the switch.
					ui.Text(func() string {
						a.insecureSignal().Get()
						global := T("校验")
						if a.prefs.InsecureSSL {
							global = T("忽略校验")
						}
						return T("全局：") + global
					}).Style(s.FontSize(11), s.TextColor(s.Palette.TextMuted))
				})
			})
		})
	})
}

// selectString renders a label + select and returns the selected value. The
// caller applies the returned value, so this stays a pure widget helper.
func selectString(value string, options []string, label string) (string, bool) {
	// 与步进器 / 输入框同高：MyGo 的 Select 走 Button 样式（上下 padding Space(1.5)
	// 加下拉箭头），默认比单行 TextInput 高约 6 DIP，不显式设高就会高低不齐。
	// TODO(mygo 1.0): ui.Select takes a signal in 1.0, not a pointer: keep value in a *ui.Signal and pass it
	selectField(&value, options).Style(s.Width(160), s.Height(appControlHeight)).Label(label)
	return value, false
}
