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

// numberStepper 是 ui.NumberInput 的替身：把输入框与 −/+ 按钮拉到同一条高度线上。
//
// 为什么不用框架的 NumberInput：它内部是 Row(AlignItems:Center) 包着
// TextInput（上下 padding Space(1.5)）和两个 Button（上下 padding 只有 Space(1)），
// 三者各自高度、垂直居中；外部 .Height() 只能作用在那个 Row 上，压不到按钮，
// 于是输入框 34 DIP、按钮 30 DIP——看着就像没对齐。
//
// key 用于跨帧保存"正在输入"的文本：TextInput 需要一个稳定的 *string，
// 否则每帧重新赋值会把光标和未提交的输入冲掉。
func (a *app) numberStepper(key string, value *float64, lo, hi, step float64, onChange func()) ui.Element {
	return a.numberStepperNamed(key, value, lo, hi, step, onChange, T("增加"), T("减少"))
}

// numberStepperNamed is numberStepper with explicit accessible labels so a
// dialog can contain more than one stepper without ambiguous targets.
func (a *app) numberStepperNamed(key string, value *float64, lo, hi, step float64, onChange func(), plusLabel, minusLabel string) ui.Element {
	if a.numTexts == nil {
		a.numTexts = map[string]*string{}
	}
	text := a.numTexts[key]
	if text == nil {
		s := formatNum(*value, step)
		text = &s
		a.numTexts[key] = text
	}
	// Sync the buffer to the model only when the MODEL moved (switching request,
	// resetting defaults). Comparing against *value every frame instead would
	// wipe half-typed input: the caller re-reads the field each frame, so *value
	// is still the committed number while the user is mid-edit.
	if a.numLast == nil {
		a.numLast = map[string]float64{}
	}
	if last, seen := a.numLast[key]; !seen || last != *value {
		*text = formatNum(*value, step)
		a.numLast[key] = *value
	}
	commit := func(v float64) {
		v = clampNum(v, lo, hi, step)
		if v != *value {
			*value = v
			if onChange != nil {
				onChange()
			}
		}
		*text = formatNum(*value, step)
		a.numLast[key] = *value
	}
	return ui.Row().Style(style.Gap(4), style.Align(style.Center)).Children(func() {
		// Height comes from appControlPadY (see singleLineInput); the field keeps
		// the same frame as the two step buttons beside it.
		in := singleLineInput(text).Style(style.Width(72)).Label(key)
		in.OnChange(func() {
			if v, err := strconv.ParseFloat(strings.TrimSpace(*text), 64); err == nil {
				commit(v)
			}

		})
		in.OnShortcut(0, ui.KeyUp, func() {
			commit(*value + step)
		})
		in.OnShortcut(0, ui.KeyDown, func() {
			commit(*value - step)
		})
		// 用矢量图标而不是 "−" / "+" 字符：字体里 U+2212 比 "+" 细且短，
		// 两个按钮明明同宽（33 DIP），看起来却一大一小。同一个 stroke-width 的
		// 图标才有相同的视觉重量。
		stepBtn := func(icon *ui.SVG, label string, delta float64) {
			// ButtonBase 是裸容器：不自己补背景/边框/圆角，画出来就是几个浮在
			// 背景上的图标（ui.Button 之所以有框，是 styleButton 帮你套的）。
			b := ui.ButtonBase().Label(label).Style(style.Height(appControlHeight), style.Width(30), style.Padding(0), style.Background(style.Palette.
				Surface), style.BorderWidth(1), style.BorderColor(style.Palette.
				Border), style.Radius(appControlRadius))
			b.Disabled(delta < 0 && *value <= lo || delta > 0 && *value >= hi)
			b.Children(func() {
				ui.Icon(icon).Style(style.FontSize(11))
			})
			b.OnClick(func() {
				commit(*value + delta)
			})
		}
		stepBtn(iconMinus, minusLabel, -step)
		stepBtn(iconPlus, plusLabel, step)
	})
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
	if a.numSigSteps == nil {
		a.numSigSteps = map[string]*signalStepper{}
	}
	st := a.numSigSteps[key]
	if st == nil {
		st = &signalStepper{text: ui.NewSignal(formatNum(value.Peek(), step))}
		a.numSigSteps[key] = st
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
	return ui.Row().Style(style.Gap(4), style.Align(style.Center)).Children(func() {
		in := singleLineInputSignal(st.text).Style(style.Width(72)).Label(key)
		in.OnChange(func() {
			if v, err := strconv.ParseFloat(strings.TrimSpace(st.text.Get()), 64); err == nil {
				commit(v)
			}
		})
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
