package app

import (
	"math"
	"strconv"
	"strings"

	"github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
)

// numDecimals 返回 step 需要的小数位数：step=1 → 0，step=0.5 → 1。
func numDecimals(step float64) int {
	if s := strconv.FormatFloat(step, 'f', -1, 64); strings.Contains(s, ".") {
		return len(s) - strings.IndexByte(s, '.') - 1
	}
	return 0
}

func formatNum(v, step float64) string {
	return strconv.FormatFloat(v, 'f', numDecimals(step), 64)
}

// clampNum 先按 step 的小数位数取整，再夹到 [lo, hi]。
func clampNum(v, lo, hi, step float64) float64 {
	p := math.Pow(10, float64(numDecimals(step)))
	v = math.Round(v*p) / p
	if v < lo {
		v = lo
	}
	if v > hi {
		v = hi
	}
	return v
}

// numberStepperSignal is a number input bound to a signal the caller owns:
// the field writes the value the user steps or types, and the −/+ buttons
// disable themselves at the ends from the signal, so nothing is read once at
// build.
func (a *app) numberStepperSignal(key string, value *ui.Signal[float64], lo, hi, step float64, onChange func()) ui.Element {
	return a.numberStepperSignalNamed(key, value, lo, hi, step, onChange, T("增加"), T("减少"))
}

// numberStepperSignalNamed is numberStepperSignal with explicit accessible
// labels for the two buttons.
func (a *app) numberStepperSignalNamed(key string, value *ui.Signal[float64], lo, hi, step float64, onChange func(), plusLabel, minusLabel string) ui.Element {
	return a.numberStepperSignalAt(key, value, lo, hi, step, onChange, plusLabel, minusLabel)
}

// numberStepperSignalAt is numberStepperSignalNamed with the field's
// accessible name separate from the caller's label: one app can show steppers
// for several tabs or collections whose labels are the same.
//
// The control is mygo's NumberInput: it binds the value's own signal (typing
// and stepping both write it), and its Input/Decrease/Increase parts are
// styled to the app's control height, so the field and the two buttons sit on
// the same frame as every other single-line control.
func (a *app) numberStepperSignalAt(label string, value *ui.Signal[float64], lo, hi, step float64, onChange func(), plusLabel, minusLabel string) ui.Element {
	n := ui.NumberInput(value, lo, hi, step).Label(label)
	// Input() and the two buttons are separate nodes in mygo; each needs the
	// app's frame, or the buttons draw at the widget's own 14 DIP text size.
	n.Input().Style(style.Height(appControlHeight), style.Padding(0, appControlPadX), style.FontSize(12), style.Width(72))
	stepBtnStyle := style.Of(style.Height(appControlHeight), style.Width(30), style.Padding(0),
		style.Background(style.Palette.Surface), style.BorderWidth(1), style.BorderColor(style.Palette.Border), style.Radius(appControlRadius))
	n.Decrease().Label(minusLabel).Style(stepBtnStyle)
	n.Increase().Label(plusLabel).Style(stepBtnStyle)
	// A user edit (typing or a button) runs onChange; a value the app set
	// from outside — a rollback, a seed, a load — does not, which is what
	// keeps the model's side effects from firing for a mirrored write.
	if onChange != nil {
		n.OnChange(onChange)
	}
	return n.Element
}
