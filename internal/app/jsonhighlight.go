package app

import (
	"strings"

	"api-doc-mygo/internal/jsonview"

	mygostyle "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
	"github.com/egoist/mygo/ui/editor"
)

// jsonBodyLanguage borrows mygo's JSON lexer for token boundaries. The theme
// below paints those tokens with jsonview's palette, the same one the response
// pane uses, so an editable body reads like the JSON beside it.
var jsonBodyLanguage = editor.LanguageNamed("json")

// jsonHighlight is the editor state behind one editable JSON field. Typing
// updates the draft; changes made elsewhere (load, format, undo) reset the
// buffer instead of marking the draft dirty again.
type jsonHighlight struct {
	state *editor.State
	last  string
	json  bool
}

func newJSONHighlight(text, label, placeholder string) *jsonHighlight {
	buf := editor.NewBuffer(text)
	buf.SetLanguage(jsonBodyLanguage)
	return &jsonHighlight{
		last: text,
		json: true,
		state: &editor.State{
			Buffer:         buf,
			LineNumbers:    editor.LineNumbersOff,
			NoFolding:      true,
			NoActiveLine:   true,
			NoAutoClose:    true,
			NoIndentGuides: true,
			Placeholder:    placeholder,
			Label:          label,
		},
	}
}

func (h *jsonHighlight) sync(dst *string, dirty *bool) bool {
	text := h.state.Buffer.String()
	if text != h.last {
		*dst = text
		*dirty = true
		h.last = text
		return true
	}
	if *dst != h.last {
		h.state.Buffer.Reset(*dst)
		h.last = *dst
		return true
	}
	return false
}

// applyLanguage swaps the lexer without touching the buffer, so pasting the
// first brace of a body keeps the caret where the user left it.
func (h *jsonHighlight) applyLanguage(json bool) {
	if h.json == json {
		return
	}
	h.json = json
	lang := jsonBodyLanguage
	if !json {
		lang = nil
	}
	h.state.Buffer.SetLanguage(lang)
}

func (h *jsonHighlight) applyTheme(t *ui.Theme, lineNumbers bool) {
	if lineNumbers {
		h.state.LineNumbers = editor.LineNumbersOn
	} else {
		h.state.LineNumbers = editor.LineNumbersOff
	}
	th := editor.DefaultTheme(t)
	dark := t.Dark
	style := func(k editor.TokenKind, kind jsonview.Kind) {
		th.Tokens[k] = editor.TokenStyle{Color: jsonview.Color(kind, dark)}
	}
	style(editor.TokenProperty, jsonview.Key)
	style(editor.TokenString, jsonview.String)
	// jsonview keeps escapes inside their string; the editor splits them out.
	th.Tokens[editor.TokenEscape] = editor.TokenStyle{Color: jsonview.Color(jsonview.String, dark)}
	style(editor.TokenNumber, jsonview.Number)
	style(editor.TokenConstant, jsonview.Literal)
	style(editor.TokenOperator, jsonview.Punct)
	style(editor.TokenPunctuation, jsonview.Punct)
	h.state.Theme = th
}

const (
	jsonEditorMinHeight     float32 = 160
	jsonEditorMaxHeight     float32 = 1200
	jsonEditorDefaultHeight float32 = 360 // large enough for a real JSON body without dragging
	jsonEditorGripHeight    float32 = 10
)

// view draws the editor and a grip on its bottom edge. The height is kept by
// the caller per tab: dragging the grip changes the value in place, and the
// next frame gives the editor that height without disturbing its text.
func (h *jsonHighlight) view(height *float32) {
	if *height <= 0 {
		*height = jsonEditorDefaultHeight
	}
	ui.Column().Style(mygostyle.Width(mygostyle.Fill), mygostyle.NoShrink(true)).Children(func() {
		// The 1 DIP padding keeps the editor's own background off the border,
		// so the rounded corners close instead of being painted over.
		// TODO(mygo 1.0): .Height(*height) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Height(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
		ui.Box().Style(mygostyle.Width(mygostyle.Fill), mygostyle.Height(*height), mygostyle.Padding(1), mygostyle.BorderWidth(1), mygostyle.BorderColor(mygostyle.Palette.Border), mygostyle.Radius(appControlRadius)).Children(func() {
			editor.View(h.state).Style(mygostyle.Grow(1), mygostyle.Width(mygostyle.Fill))
		})
		// A standard bottom divider with a centered grip, like mygo's split
		// handles, rather than a short line pinned to one side.
		grip := ui.Row().Style(mygostyle.Width(mygostyle.Fill), mygostyle.Height(jsonEditorGripHeight), mygostyle.Cursor(mygostyle.CursorResizeNS), mygostyle.Justify(mygostyle.Center)).Role(ui.RoleSplitter).
			Label(T("拖动调整编辑器高度")).Tooltip(T("拖动调整编辑器高度"))
		// TODO(mygo 1.0): Dragged is gone: .OnPointer gets the moves of a press on the element (Kind ui.PointerMove, X and Y in its box) wherever the pointer goes; .Draggable(offset, ui.DraggableOptions{…}) moves it with a *ui.Signal[ui.Point]
		grip.OnPointer(func(ev ui.PointerEvent) {
			if ev.Kind == ui.PointerMove && ev.Button == 0 {
				_ = ev
			}
		})
		// TODO(mygo 1.0): Hovered() is gone: style the hover with s.Hover(…), or follow it with .OnHover(func(in bool) { … })
		// TODO(mygo 1.0): Pressed() is gone: style the press with s.Pressed(…), or use .OnPointer
		active := false || false
		grip.Children(func() {
			col := mygostyle.Palette.Border
			if active {
				col = mygostyle.Palette.Accent
			}
			w := float32(24)
			if active {
				w = 36
			}
			ui.Box().Style(mygostyle.Width(w), mygostyle.Height(3), mygostyle.Radius(2), mygostyle.Background(col))
		})
	})
}

// sampleIsJSON picks the sample editor's language. An explicit type wins;
// an unset one follows the first character so typing a JSON body colors it
// from the first brace without swapping the editor widget under the caret.
func sampleIsJSON(doc *respDoc) bool {
	if doc.ContentType != "" {
		return doc.ContentType == respTypeJSON
	}
	s := strings.TrimSpace(doc.Sample)
	return strings.HasPrefix(s, "{") || strings.HasPrefix(s, "[")
}
