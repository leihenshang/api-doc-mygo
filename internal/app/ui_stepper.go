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

// signalStepper is one signal stepper's editable text: the buffer the field
// shows and the model value it was last formatted from. It is kept per key so
// a rebuild (another section, a rollback) neither loses a half-typed number
// nor shows a stale one: the buffer is reformatted only when the model moved.
type signalStepper struct {
	text     *ui.Signal[string]
	last     float64
	haveLast bool
}

// numberStepperSignal is numberStepper for a value the caller holds in a
// signal: the field binds the value's own buffer and the −/+ buttons disable
// themselves at the ends from the signal, so nothing is read once at build.
func (a *app) numberStepperSignal(key string, value *ui.Signal[float64], lo, hi, step float64, onChange func()) ui.Element {
	return a.numberStepperSignalNamed(key, value, lo, hi, step, onChange, T("增加"), T("减少"))
}

// numberStepperSignalNamed is numberStepperSignal with explicit accessible
// labels for the two buttons.
func (a *app) numberStepperSignalNamed(key string, value *ui.Signal[float64], lo, hi, step float64, onChange func(), plusLabel, minusLabel string) ui.Element {
	return a.numberStepperSignalAt(key, key, value, lo, hi, step, onChange, plusLabel, minusLabel)
}

// numberStepperSignalAt is numberStepperSignalNamed with the text buffer's
// state key separate from the field's accessible name: one app can show
// steppers for several tabs or collections whose labels are the same, and
// each needs its own half-typed buffer.
func (a *app) numberStepperSignalAt(stateKey, label string, value *ui.Signal[float64], lo, hi, step float64, onChange func(), plusLabel, minusLabel string) ui.Element {
	if a.numSigSteps == nil {
		a.numSigSteps = map[string]*signalStepper{}
	}
	st := a.numSigSteps[stateKey]
	if st == nil {
		st = &signalStepper{text: ui.NewSignal(formatNum(value.Peek(), step))}
		a.numSigSteps[stateKey] = st
	}
	// The buffer follows the model when it moves — a rollback, a seed for the
	// next open — and not when the user is mid-edit: the field's own text is
	// the buffer, so typing never goes through the model first.
	ui.WatchFunc(func() float64 { return value.Get() }, func(v, _ float64) {
		if !st.haveLast || st.last != v {
			st.last, st.haveLast = v, true
			st.text.Set(formatNum(v, step))
		}
	}, nil)
	commit := func(v float64) {
		v = clampNum(v, lo, hi, step)
		if v != value.Peek() {
			value.Set(v)
			if onChange != nil {
				onChange()
			}
		}
		st.text.Set(formatNum(v, step))
		st.last, st.haveLast = v, true
	}
	// The field writes the text buffer; this Watch parses a typed value and
	// commits it when it differs from the model. The model comparator is the
	// formatted current value, so a commit's own canonical text (and an
	// external sync that formatted the value into the buffer) is skipped
	// instead of committing again.
	watchAfterChange(st.text.Get, func() string { return formatNum(value.Peek(), step) }, func(s string) {
		v, err := strconv.ParseFloat(strings.TrimSpace(s), 64)
		if err != nil {
			return
		}
		if v == value.Peek() {
			// The same number typed in another spelling ("05" for 5): tidy
			// the text to the canonical format without calling onChange.
			st.text.Set(formatNum(v, step))
			return
		}
		commit(v)
	})
	return ui.Row().Style(style.Gap(4), style.Align(style.Center)).Children(func() {
		in := singleLineInputSignal(st.text).Style(style.Width(72)).Label(label)
		in.OnShortcut(0, ui.KeyUp, func() {
			commit(value.Peek() + step)
		})
		in.OnShortcut(0, ui.KeyDown, func() {
			commit(value.Peek() - step)
		})
		stepBtn := func(icon *ui.SVG, label string, delta float64) {
			b := ui.ButtonBase().Label(label).Style(style.Height(appControlHeight), style.Width(30), style.Padding(0), style.Background(style.Palette.
				Surface), style.BorderWidth(1), style.BorderColor(style.Palette.
				Border), style.Radius(appControlRadius))
			// The ends disable the button from the signal, so pressing + at the
			// top or − at the bottom reports Disabled rather than clamping.
			b.Disabled(func() bool {
				v := value.Get()
				return delta < 0 && v <= lo || delta > 0 && v >= hi
			})
			b.Children(func() {
				ui.Icon(icon).Style(style.FontSize(11))
			})
			b.OnClick(func() {
				commit(value.Peek() + delta)
			})
		}
		stepBtn(iconMinus, minusLabel, -step)
		stepBtn(iconPlus, plusLabel, step)
	})
}
