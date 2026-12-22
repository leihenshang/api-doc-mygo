package app

import (
	"fmt"
	"strings"

	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
)

// openBulkEdit prepares the key/value batch editor for one table. The design
// puts 批量编辑 above the parameter and header tables; editing twenty headers
// one row at a time is the thing it exists to avoid.
func (a *app) openBulkEdit(key string, rows *[]KV, title string) {
	a.bulkKey = key
	a.bulkTitle = title
	a.bulkText = kvToText(*rows)
	a.bulkOpen = true
}

// kvToText writes rows as "name: value" lines, the shape the editor parses
// back. Disabled rows are prefixed with "# ", so a round trip keeps them.
func kvToText(rows []KV) string {
	var b strings.Builder
	for _, row := range rows {
		if !row.Enabled {
			b.WriteString("# ")
		}
		b.WriteString(row.Name)
		if row.Value != "" {
			b.WriteString(": ")
			b.WriteString(row.Value)
		}
		b.WriteString("\n")
	}
	return b.String()
}

// textToKV parses the editor's lines: `name: value`, `name = value`, or a bare
// name with no value. A "# " prefix turns a row off, and blank lines and
// comments are dropped. A value may contain colons — a URL does — so only the
// first separator counts.
func textToKV(text string) []KV {
	var out []KV
	for _, line := range strings.Split(text, "\n") {
		line = strings.TrimRight(line, "\r")
		enabled := true
		trimmed := strings.TrimLeft(line, " \t")
		if strings.HasPrefix(trimmed, "#") {
			enabled = false
			trimmed = strings.TrimSpace(strings.TrimPrefix(trimmed, "#"))
		}
		if trimmed == "" {
			continue
		}
		name, value := trimmed, ""
		if i := strings.IndexAny(trimmed, ":="); i >= 0 {
			name = strings.TrimSpace(trimmed[:i])
			value = strings.TrimSpace(trimmed[i+1:])
		}
		if name == "" {
			continue
		}
		out = append(out, KV{Name: name, Value: value, Enabled: enabled})
	}
	return out
}

// bulkEditDialog is the batch editor: a text area of one row per line, applied
// to the table it was opened from.
func (a *app) bulkEditDialog() {
	if !a.bulkOpen {
		return
	}
	title := a.bulkTitle
	if title == "" {
		title = T("批量编辑")
	}
	appModalAt(&a.bulkOpen, appDialogWide, title, func() {
		ui.Text(T("每行一条：名称: 值；以 # 开头的行不启用。应用后整表替换。")).
			Style(s.FontSize(11), s.TextColor(s.Palette.TextMuted))
		// TODO(mygo 1.0): ui.TextArea takes a signal in 1.0, not a pointer: keep a.bulkText in a *ui.Signal and pass it
		textAreaField(&a.bulkText).
			Placeholder(T("token: {{token}}  ·  以 # 开头的行不启用")).Style(s.Width(s.Fill), s.Height(s.Fill), s.MinHeight(260), s.Font("monospace")).
			Label(T("批量编辑内容"))
		ui.Row().Style(s.Gap(8), s.Justify(s.End)).Children(func() {
			// TODO(mygo 1.0): this handler changes a.bulkOpen, which the view now reads once: keep it in a signal (ui.NewSignal) and give the elements showing it the signal or a function
			controlButton(T("取消"), T("取消批量编辑")).OnClick(func() {
				a.bulkOpen = false
			})
			controlPrimaryButton(T("应用"), T("应用批量编辑")).OnClick(func() {
				a.applyBulkEdit()
			})
		})
	})
}

// applyBulkEdit writes the parsed rows back into the table the editor was
// opened for, replacing it as the dialog promises.
func (a *app) applyBulkEdit() {
	tb := a.activeTab()
	if tb == nil || tb.Req == nil {
		a.bulkOpen = false
		return
	}
	rows := textToKV(a.bulkText)
	switch a.bulkKey {
	case "query":
		tb.Req.Params = rows
	case "header":
		tb.Req.Headers = rows
	case "var":
		tb.Req.Vars = rows
	case "form":
		tb.Req.BodyForm = rows
	case "respheader":
		if tb.Req.RespDoc != nil {
			tb.Req.RespDoc.Headers = rows
		}
	default:
		a.setStatus(fmt.Sprintf(T("未知的表格 %q"), a.bulkKey), true)
		a.bulkOpen = false
		return
	}
	tb.Dirty = true
	a.bulkOpen = false
	a.setStatus(fmt.Sprintf(T("已应用 %d 行"), len(rows)), false)
}
