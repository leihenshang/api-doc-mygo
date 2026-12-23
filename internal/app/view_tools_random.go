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
		length := a.randomOptions().Len
		a.numberStepper(T("随机长度"), &length, 1, randomMaxLen, 1, func() {
			a.randomTool.Len = length
		})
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
