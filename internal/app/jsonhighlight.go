package app

import (
	"strings"

	"api-doc-mygo/internal/jsonview"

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

func (h *jsonHighlight) view(c *ui.Context, minHeight float32) {
	t := c.Theme()
	ui.Box(c).Fill().MinHeight(minHeight).Border(1, t.Border).Radius(appControlRadius).Children(func() {
		editor.View(c, h.state).Grow(1).FillWidth()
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
