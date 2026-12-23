package app

import (
	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
	// randomOptions fills in the defaults for a zero-value selection, so a fresh
	// app or a cleared state still generates the documented 16-character value.
)

func (a *app) randomOptions() randomTool {
	r := a.randomTool
	if r.Len < 1 {
		r.Len = randomDefLen
	}
	if r.Kind < 0 || r.Kind >= len(randomToolKinds()) {
		r.Kind = randomKindDigits
	}
	return r
}

// randomToolOptions draws the character-kind picker and the length stepper
// above the shared input/output panes.
func (a *app) randomToolOptions() {
	ui.Row().Style(s.Gap(10), s.Align(s.Center)).Children(func() {
		ui.Text(T("类型")).Style(s.FontSize(11), s.TextColor(s.Palette.TextMuted))
		kinds := randomToolKinds()
		kind := kinds[a.randomOptions().Kind]
		a.ensureForms().selectStr("random-kind", kind, kinds, func(v string) {
			for i, label := range kinds {
				if label == v {
					a.randomTool.Kind = i
					break
				}
			}
		}).Style(s.Height(appControlHeight), s.Width(120)).Label(T("随机字符类型"))
		ui.Text(T("长度")).Style(s.FontSize(11), s.TextColor(s.Palette.TextMuted), s.PaddingStart(6))
		length := float64(a.randomOptions().Len)
		f := a.ensureForms()
		lenSig := f.floats.get("random-len", length)
		a.numberStepperSignalAt("random-len", T("随机长度"), lenSig, 1, randomMaxLen, 1, func() {
			v := lenSig.Get()
			a.randomTool.Len = v
			f.floats.wrote("random-len", v)
		}, T("增加"), T("减少"))
	})
}

func (a *app) generateToolRandom() {
	out, err := generateRandomValue(a.randomOptions())
	if err != nil {
		a.toolOutput, a.toolMsg, a.toolErr = "", err.Error(), true
		return
	}
	a.toolOutput, a.toolMsg, a.toolErr = out, T("已生成随机值"), false
}
