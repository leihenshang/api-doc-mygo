package app

import "github.com/egoist/mygo/ui"

// randomOptions fills in the defaults for a zero-value selection, so a fresh
// app or a cleared state still generates the documented 16-character value.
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
func (a *app) randomToolOptions(c *ui.Context) {
	t := c.Theme()
	ui.Row(c).Gap(10).AlignItems(ui.Center).Children(func() {
		ui.Text(c, T("类型")).FontSize(11).TextColor(t.TextMuted)
		kinds := randomToolKinds()
		kind := kinds[a.randomOptions().Kind]
		if ui.Select(c, &kind, kinds).Height(appControlHeight).Width(120).Label(T("随机字符类型")).Changed() {
			for i, label := range kinds {
				if label == kind {
					a.randomTool.Kind = i
					break
				}
			}
		}
		ui.Text(c, T("长度")).FontSize(11).TextColor(t.TextMuted).PaddingStart(6)
		length := a.randomOptions().Len
		a.numberStepper(c, T("随机长度"), &length, 1, randomMaxLen, 1, func() {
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
