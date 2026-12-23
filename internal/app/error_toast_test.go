package app

import (
	"strings"
	"testing"

	"github.com/egoist/mygo/ui"
)

// toastMentions reports whether any queued error toast contains want. Errors
// no longer live in a.status, so tests that used to read it check here.
func toastMentions(a *app, want string) bool {
	for _, t := range a.errToasts {
		if strings.Contains(t.Text, want) {
			return true
		}
	}
	return false
}

// A system-level failure has to reach the corner stack, and the bar must not
// carry the message: it is one line that the next status overwrites.
func TestErrorGoesToCornerNotStatusBar(t *testing.T) {
	a := testApp()
	a.setStatus("打开集合失败：权限不足", true)

	if len(a.errToasts) != 1 {
		t.Fatalf("error not queued as a toast: %+v", a.errToasts)
	}
	if a.errToasts[0].Text != "打开集合失败：权限不足" {
		t.Errorf("toast text = %q", a.errToasts[0].Text)
	}
	// The bar keeps a pointer to the problem, not the message itself.
	if a.status == "打开集合失败：权限不足" {
		t.Error("the bar still holds the error text; it belongs in the toast")
	}
	if !a.statusErr {
		t.Error("the bar should still mark that something failed")
	}
}

// A plain status (saved, opened) must not raise a toast: only failures do.
func TestSuccessStatusRaisesNoToast(t *testing.T) {
	a := testApp()
	a.setStatus("已保存", false)
	if len(a.errToasts) != 0 {
		t.Fatalf("a success queued a toast: %+v", a.errToasts)
	}
}

// Repeating the same failure must not stack duplicates: a retried action would
// otherwise fill the corner with the same line.
func TestRepeatedErrorDoesNotStack(t *testing.T) {
	a := testApp()
	for i := 0; i < 5; i++ {
		a.setStatus("导出失败：磁盘已满", true)
	}
	if len(a.errToasts) != 1 {
		t.Fatalf("duplicates stacked: %d entries", len(a.errToasts))
	}
}

// Distinct failures each get an entry, and the stack is bounded so a burst
// cannot cover the window.
func TestErrorStackIsBounded(t *testing.T) {
	a := testApp()
	for i := 0; i < errToastLimit+3; i++ {
		a.setStatus("失败 "+strings.Repeat("x", i+1), true)
	}
	if len(a.errToasts) != errToastLimit {
		t.Fatalf("stack = %d entries, want the limit %d", len(a.errToasts), errToastLimit)
	}
	// The newest is kept: it is the one the user is reacting to.
	want := "失败 " + strings.Repeat("x", errToastLimit+3)
	if a.errToasts[len(a.errToasts)-1].Text != want {
		t.Errorf("newest toast = %q, want %q", a.errToasts[len(a.errToasts)-1].Text, want)
	}
}

// Closing one message leaves the others alone.
func TestDismissingOneToastKeepsTheRest(t *testing.T) {
	a := testApp()
	a.setStatus("第一个失败", true)
	a.setStatus("第二个失败", true)
	a.setStatus("第三个失败", true)

	a.dismissErrorToast(1) // 第二个
	if len(a.errToasts) != 2 {
		t.Fatalf("stack = %d entries, want 2", len(a.errToasts))
	}
	if a.errToasts[0].Text != "第一个失败" || a.errToasts[1].Text != "第三个失败" {
		t.Errorf("dismissed the wrong entry: %+v", a.errToasts)
	}
	// Out-of-range indexes must be ignored rather than panic: a close handler
	// can fire one frame after the stack shrank.
	a.dismissErrorToast(9)
	a.dismissErrorToast(-1)
	if len(a.errToasts) != 2 {
		t.Errorf("out-of-range dismiss changed the stack: %d", len(a.errToasts))
	}
}

// The card is on screen in the lower-left corner, and its close button
// actually closes it.
func TestErrorToastRendersAndCloses(t *testing.T) {
	a := testApp()
	a.setStatus("打开集合失败：没有权限", true)

	tt := ui.NewTester(a.view, 1120, 760)
	tt.Frame()
	if !tt.HasText("操作失败") || !tt.HasText("打开集合失败：没有权限") {
		t.Fatalf("toast not drawn; texts=%q", tt.Texts())
	}
	// Lower-left: left of the middle, below the middle.
	r, ok := tt.Find("打开集合失败：没有权限")
	if !ok {
		t.Fatal("toast text not found")
	}
	if r.X > 1120/2 || r.Y < 760/2 {
		t.Errorf("toast at %v, want the bottom-left corner", r)
	}

	if err := tt.Click("关闭提示"); err != nil {
		t.Fatal(err)
	}
	if len(a.errToasts) != 0 {
		t.Errorf("close button left %d toasts", len(a.errToasts))
	}
	tt.Frame()
	if tt.HasText("打开集合失败：没有权限") {
		t.Error("dismissed toast is still drawn")
	}
}

// The message is selectable (drag / Cmd+C) and the card's copy button writes
// the whole text to the clipboard: sync errors are long and get pasted into a
// chat, and selecting a wrapped paragraph by hand is unreliable.
func TestErrorToastTextIsSelectableAndCopyable(t *testing.T) {
	a := testApp()
	const msg = "同步有问题：拉取 0 · 应用 0 · 错误：拉取失败：服务端返回 34"
	a.setStatus(msg, true)

	tt := ui.NewTester(a.view, 1120, 760)
	tt.Frame()
	if !tt.HasText(msg) {
		t.Fatalf("toast not drawn; texts=%q", tt.Texts())
	}
	r, ok := tt.Find(msg)
	if !ok {
		t.Fatal("toast text not found")
	}
	// Click into the message, select all of it and copy: it must be selectable
	// text, not a plain label.
	tt.ClickAt(ui.Point{X: r.X + r.W/2, Y: r.Y + r.H/2})
	tt.Key(ui.Cmd, ui.KeyA)
	tt.Key(ui.Cmd, ui.KeyC)
	if got := tt.Clipboard(); !strings.Contains(got, "服务端返回 34") {
		t.Errorf("select-all copy = %q, want the toast text", got)
	}

	// The dedicated copy button writes the full message and confirms it.
	var copied string
	orig := writeClipboard
	writeClipboard = func(s string) { copied = s }
	t.Cleanup(func() { writeClipboard = orig })
	if err := tt.Click("复制错误信息"); err != nil {
		t.Fatal(err)
	}
	if copied != msg {
		t.Errorf("copy button wrote %q, want %q", copied, msg)
	}
	if a.status != "已复制错误信息" {
		t.Errorf("status = %q, want the copy confirmation", a.status)
	}
}
