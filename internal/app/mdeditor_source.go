// MD 文档编辑器：源码视图与工具栏的编辑辅助。分屏与预览的滚动同步在
// mdeditor_scroll.go，编辑器本体在 mdeditor.go。
package app

import (
	"strings"

	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
	"github.com/egoist/mygo/ui/editor"
)

// sourceToolbar inserts Markdown around the source selection. Every command
// is one buffer edit, so one undo reverts the whole insertion.
func (e *mdEditor) sourceToolbar() {
	button := func(text, label, tip string, run func()) {
		// Deliberately compact: the markdown toolbar is a strip of icon-sized
		// buttons inside a 30 DIP band, not a form row.
		ui.Button(text).Style(s.Padding(4, 9), s.MinWidth(30)).Label(label).Tooltip(tip).OnClick(func() {
			run()
		})
	}
	ui.Row().Style(s.Gap(4), s.Wrap(true), s.Align(s.Center)).Children(func() {
		button("B", T("源码加粗"), T("加粗选中文本"), func() { e.wrapSource("**", "**", T("粗体")) })
		button("I", T("源码斜体"), T("斜体选中文本"), func() { e.wrapSource("*", "*", T("斜体")) })
		button("</>", T("源码行内代码"), T("行内代码"), func() { e.wrapSource("`", "`", T("代码")) })
		button("{}", T("源码代码块"), T("代码块"), func() { e.wrapSource("```\n", "\n```", "code") })
		button(T("链接"), T("源码链接"), T("插入链接"), func() { e.insertLink() })
		button("❝", T("源码引用"), T("引用当前行"), func() { e.prefixSourceLines("> ") })
		button("•", T("源码列表"), T("无序列表"), func() { e.prefixSourceLines("- ") })
		button(T("表格"), T("源码表格"), T("插入表格"), func() { e.insertSource(T("| 列 1 | 列 2 |\n| --- | --- |\n|  |  |\n")) })
		ui.Spacer().Style(s.Grow(1))
		ui.Text(T("源码工具栏")).Style(s.FontSize(11), s.TextColor(s.Palette.TextMuted))
	})
}

func (e *mdEditor) sourceSelection() (int, int) {
	sel := e.code.Selection()
	start, end := sel.Start(), sel.End()
	if start == end {
		text := e.code.Buffer.String()
		lineStart := strings.LastIndexByte(text[:start], '\n') + 1
		lineEnd := strings.IndexByte(text[start:], '\n')
		if lineEnd < 0 {
			lineEnd = len(text)
		} else {
			lineEnd += start
		}
		return lineStart, lineEnd
	}
	return start, end
}

func (e *mdEditor) wrapSource(prefix, suffix, placeholder string) {
	start, end := e.sourceSelection()
	selected := e.code.Buffer.Slice(start, end)
	if selected == "" {
		selected = placeholder
	}
	e.replaceSource(start, end, prefix+selected+suffix)
}

func (e *mdEditor) insertLink() {
	start, end := e.sourceSelection()
	selected := e.code.Buffer.Slice(start, end)
	if selected == "" {
		selected = T("链接")
	}
	e.replaceSource(start, end, "["+selected+"](https://)")
}

func (e *mdEditor) prefixSourceLines(prefix string) {
	start, end := e.sourceSelection()
	selected := e.code.Buffer.Slice(start, end)
	lines := strings.Split(selected, "\n")
	for i := range lines {
		lines[i] = prefix + lines[i]
	}
	e.replaceSource(start, end, strings.Join(lines, "\n"))
}

func (e *mdEditor) insertSource(text string) {
	start := e.code.Selection().Head
	e.replaceSource(start, start, text)
}

func (e *mdEditor) replaceSource(start, end int, text string) {
	e.code.Buffer.Transact(func() {
		e.code.Buffer.Edit(editor.Edit{Start: start, End: end, Text: text})
	})
	e.code.SetSelections(editor.Selection{Anchor: start + len(text), Head: start + len(text)})
	e.source = e.code.Buffer.String()
	e.markEdited()
	e.status = T("源码已编辑")
}

// syncFromBuffer copies the buffer into e.source when it changed since the
// last sync, and records the edit. Callers run it after the source view has
// been drawn.
//
// The version is compared with syncedVersion, not with a value read before
// drawing: the editor applies a keystroke while the frame is built, so a
// same-frame comparison sees the new version on both sides and misses the edit.
// Across frames the previous value is older than the buffer, so the change
// shows up on the frame after the keystroke.
func (e *mdEditor) syncFromBuffer() {
	v := e.code.Buffer.Version()
	if v == e.syncedVersion {
		return
	}
	e.syncedVersion = v
	e.source = e.code.Buffer.String()
	e.markEdited()
}

// sourceView 是带 Markdown 语法高亮的源码编辑区，编辑后回写 source。
func (e *mdEditor) sourceView() {
	c := ui.Current()
	t := ui.Untrack(c.Theme)
	ui.Column().Style(s.Grow(1), s.MinHeight(0), s.BorderWidth(1), s.BorderColor(s.Palette.Border), s.Radius(t.Radius)).Children(func() {
		editor.View(e.code).Style(s.Grow(1), s.Width(s.Fill))
	})
	before := e.syncedVersion
	e.syncFromBuffer()
	if e.syncedVersion != before {
		e.status = T("源码已编辑，预览已同步")
	}
	// The buffer changes while the user types, without the view running again:
	// its version is read after each frame so an edit reaches the tab's unsaved
	// mark. Unchanged frames compare one number and write nothing.
	ui.AfterFrame(e.syncFromBuffer)
}
