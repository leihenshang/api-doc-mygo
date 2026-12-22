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
		// TODO(mygo 1.0): ui.Select takes a signal in 1.0, not a pointer: keep kind in a *ui.Signal and pass it
		// TODO(mygo 1.0): Changed() is gone: .OnChange(fn) runs after the user changes the widget's value; ui.Watch or ui.Effect on its signal follow the app's writes too
		// TODO(mygo 1.0): this if runs once, as the view is made: if it depends on state, use ui.Show, ui.For or ui.Dynamic
		selectField(&kind, kinds).Style(s.Height(appControlHeight), s.Width(120)).Label(T("随机字符类型")).OnChange(func() {
			for i, label := range kinds {
				if label == kind {
					a.randomTool.Kind = i
					break
				}
			}

		})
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
