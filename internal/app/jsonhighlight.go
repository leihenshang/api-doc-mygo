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
	// version is the buffer version last compared with last. A frame whose
	// buffer has not changed skips reading the whole text out of the rope:
	// Buffer.String() copies the whole body, and this runs every frame.
	version uint64
	json    bool
	// dst and dirty are where the edited text belongs: the editor keeps the
	// text itself, so a per-frame hook copies an edit out to the request or
	// the sample it is bound to. Without it a typed body never reached the
	// request that is sent.
	dst   *string
	dirty *bool
	// onEdit runs when a typed edit reaches dst and marks the draft dirty, so
	// the owners can update their reactive dirty signal (tab.setDirty) rather
	// than flipping the plain Dirty field behind it.
	onEdit func()
	// pastePending marks a paste event until its edit has been copied out, so
	// onPaste sees the full resulting text and only fires for pastes.
	pastePending bool
	onPaste      func(text string)
}

func newJSONHighlight(text, label, placeholder string) *jsonHighlight {
	buf := editor.NewBuffer(text)
	buf.SetLanguage(jsonBodyLanguage)
	return &jsonHighlight{
		last:    text,
		version: buf.Version(),
		json:    true,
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
	if v := h.state.Buffer.Version(); v != h.version {
		h.version = v
		text := h.state.Buffer.String()
		if text != h.last {
			*dst = text
			*dirty = true
			if h.onEdit != nil {
				h.onEdit()
			}
			h.last = text
			return true
		}
		// The buffer was reset to exactly last by a load or an undo: the text
		// agrees with the field again, so fall through to the outside check.
	}
	if *dst != h.last {
		h.state.Buffer.Reset(*dst)
		h.version = h.state.Buffer.Version()
		h.last = *dst
		return true
	}
	return false
}

// bind says where the edited text goes: the field to write and the dirty flag
// to raise. view installs the per-frame copy that follows the editor's buffer.
func (h *jsonHighlight) bind(dst *string, dirty *bool) {
	h.dst, h.dirty = dst, dirty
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
	// The editor's height is a signal the box follows, so dragging the grip
	// below changes it live: 1.0 draws a view once, so a plain float read as
	// the box was made could only ever be its starting value. The field the
	// callers keep stays in step, so a reopened tab or a test reads it.
	hs := ui.NewSignal(*height)
	setHeight := func(v float32) {
		if v < jsonEditorMinHeight {
			v = jsonEditorMinHeight
		}
		if v > jsonEditorMaxHeight {
			v = jsonEditorMaxHeight
		}
		*height = v
		hs.Set(v)
	}
	if h.dst != nil {
		// The editor owns the text while it is being typed into; this copies an
		// edit out to the field after each frame, so what is sent, saved or
		// compared is what the user sees.
		ui.AfterFrame(func() {
			h.sync(h.dst, h.dirty)
			if h.pastePending {
				h.pastePending = false
				if h.onPaste != nil {
					h.onPaste(*h.dst)
				}
			}
		})
	}
	ui.Column().Style(mygostyle.Width(mygostyle.Fill), mygostyle.NoShrink(true)).Children(func() {
		// The 1 DIP padding keeps the editor's own background off the border,
		// so the rounded corners close instead of being painted over.
		ui.Box().Style(mygostyle.Width(mygostyle.Fill), mygostyle.Height(func() float32 { return hs.Get() }), mygostyle.Padding(1), mygostyle.BorderWidth(1), mygostyle.BorderColor(mygostyle.Palette.Border), mygostyle.Radius(appControlRadius)).Children(func() {
			editor.View(h.state).Style(mygostyle.Grow(1), mygostyle.Width(mygostyle.Fill))
		})
		// A standard bottom divider with a centered grip, like mygo's split
		// handles, rather than a short line pinned to one side.
		grip := ui.Row().Style(mygostyle.Width(mygostyle.Fill), mygostyle.Height(jsonEditorGripHeight), mygostyle.Cursor(mygostyle.CursorResizeNS), mygostyle.Justify(mygostyle.Center)).Role(ui.RoleSplitter).
			Label(T("拖动调整编辑器高度")).Tooltip(T("拖动调整编辑器高度"))
		// Dragging the grip sets the height: the press records where it began
		// and the height then held, and each move of that press adds how far
		// the pointer has gone down. 1.0 gives a press's moves to the element
		// that was pressed, with Kind PointerMove and Button 0.
		var dragStartY, dragStartH float32
		grip.OnPointer(func(ev ui.PointerEvent) {
			if ev.Button != 0 {
				return
			}
			switch ev.Kind {
			case ui.PointerPress:
				dragStartY, dragStartH = ev.Window.Y, hs.Peek()
			case ui.PointerMove:
				setHeight(dragStartH + (ev.Window.Y - dragStartY))
			}
		})
		// The grip lights up on hover: 1.0 draws that with the hover state of
		// the element itself instead of reading Hovered()/Pressed() per frame.
		grip.Children(func() {
			ui.Box().Style(mygostyle.Width(36), mygostyle.Height(3), mygostyle.Radius(2),
				mygostyle.Background(mygostyle.Palette.Border),
				mygostyle.Hover(mygostyle.Background(mygostyle.Palette.Accent)))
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
