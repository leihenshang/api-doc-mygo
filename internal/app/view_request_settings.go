package app

import (
	"fmt"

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
				f := tab.ensureForms()
				timeoutSig := f.floats.get("req-settings-timeout", float64(r.TimeoutSec))
				a.numberStepperSignalAt(tab.formStateKey("req-settings-timeout"), "req-settings-timeout", timeoutSig, 0, 300, 1, func() {
					v := timeoutSig.Get()
					tab.Req.TimeoutSec = int(v)
					f.floats.wrote("req-settings-timeout", v)
					tab.setDirty(true)
				}, T("增加"), T("减少"))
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
				// The picker binds the tab's persistent form signal and writes
				// the request's three-state field on change.
				tab.ensureForms().selectStr("req-follow", follow, []string{T("跟随全局"), T("跟随"), T("不跟随")}, func(v string) {
					cur := tab.Req
					switch v {
					case T("跟随"):
						t := true
						cur.FollowRedirects = &t
					case T("不跟随"):
						t := false
						cur.FollowRedirects = &t
					default:
						cur.FollowRedirects = nil
					}
					tab.setDirty(true)
				}).Style(s.Width(160), s.Height(appControlHeight)).Label(T("跟随重定向"))
			})
			formRow(T("最大重定向次数"), func() {
				f := tab.ensureForms()
				maxRSig := f.floats.get("req-settings-maxredirect", float64(r.MaxRedirects))
				a.numberStepperSignalAt(tab.formStateKey("req-settings-maxredirect"), "req-settings-maxredirect", maxRSig, 0, 50, 1, func() {
					v := maxRSig.Get()
					tab.Req.MaxRedirects = int(v)
					f.floats.wrote("req-settings-maxredirect", v)
					tab.setDirty(true)
				}, T("增加"), T("减少"))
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
				tab.ensureForms().selectStr("req-encode", enc, []string{T("跟随全局"), T("编码"), T("不编码")}, func(v string) {
					cur := tab.Req
					switch v {
					case T("编码"):
						t := true
						cur.EncodeURL = &t
					case T("不编码"):
						t := false
						cur.EncodeURL = &t
					default:
						cur.EncodeURL = nil
					}
					tab.setDirty(true)
				}).Style(s.Width(160), s.Height(appControlHeight)).Label(T("URL 编码"))
			})
			formRow(T("证书校验"), func() {
				mode := T("跟随全局")
				if r.InsecureSSL != nil && *r.InsecureSSL {
					mode = T("忽略校验")
				}
				ui.Row().Style(s.Gap(8), s.Align(s.Center)).Children(func() {
					tab.ensureForms().selectStr("req-insecure", mode, []string{T("跟随全局"), T("忽略校验")}, func(v string) {
						cur := tab.Req
						if v == T("忽略校验") {
							t := true
							cur.InsecureSSL = &t
						} else {
							cur.InsecureSSL = nil
						}
						tab.setDirty(true)
					}).Style(s.Width(160), s.Height(appControlHeight)).Label(T("证书校验"))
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

// formStateKey names one tab's stepper buffer for a field the app's stepper
// state map shares between tabs: the pointer keeps two tabs from typing over
// each other's half-entered number.
func (t *tab) formStateKey(name string) string {
	return fmt.Sprintf("%s@%p", name, t)
}

// syncRequestSettingsForm mirrors the request's numeric settings into this
// pane's signals: an undo/redo swaps the request, and the steppers show the
// swapped values at once.
func (t *tab) syncRequestSettingsForm() {
	if t.forms == nil || t.Req == nil {
		return
	}
	t.forms.floats.sync("req-settings-timeout", float64(t.Req.TimeoutSec))
	t.forms.floats.sync("req-settings-maxredirect", float64(t.Req.MaxRedirects))
}
