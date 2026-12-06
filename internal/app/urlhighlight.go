package app

import (
	"fmt"
	"strings"

	"github.com/egoist/mygo/ui"
	"github.com/egoist/mygo/ui/editor"
)

// urlVarLanguage highlights {{var}} references inside an editable URL. mygo's
// code editor tokenizes visible lines and colors TokenVariable with the
// editor theme, so the URL field can keep a real caret, selection and IME
// while showing variables inline.
var urlVarLanguage = &editor.Language{
	Name: "API URL",
	Tokenizer: editor.TokenizerFunc(func(line string, state uint64, tokens []editor.Token) ([]editor.Token, uint64) {
		pos := 0
		for _, m := range varPattern.FindAllStringIndex(line, -1) {
			if m[0] > pos {
				tokens = append(tokens, editor.Token{End: m[0], Kind: editor.TokenText})
			}
			tokens = append(tokens, editor.Token{End: m[1], Kind: editor.TokenVariable})
			pos = m[1]
		}
		if pos < len(line) || len(tokens) == 0 {
			tokens = append(tokens, editor.Token{End: len(line), Kind: editor.TokenText})
		}
		return tokens, 0
	}),
}

// urlHighlight is the state behind the experimental URL field. The editor's
// buffer is the live text while the user types; Request.URL is updated on
// each frame. last tells an editor edit from a URL changed elsewhere.
type urlHighlight struct {
	state     *editor.State
	last      string
	hoverText string // last hover shown; kept so tests can verify the interaction
}

// urlVarInfo is what a hover over {{name}} reports.
type urlVarInfo struct {
	Start, End int
	Name       string
	Value      string
	Source     string
	OK         bool
}

func newURLHighlight(url string) *urlHighlight {
	buf := editor.NewBuffer(url)
	buf.SetLanguage(urlVarLanguage)
	return &urlHighlight{
		last: url,
		state: &editor.State{
			Buffer:         buf,
			LineNumbers:    editor.LineNumbersOff,
			NoScrollbars:   true,
			NoFolding:      true,
			NoActiveLine:   true,
			NoAutoClose:    true,
			NoIndentGuides: true,
			FitContent:     true,
			Placeholder:    "https://api.example.com/users",
			Label:          "请求地址",
		},
	}
}

// sync publishes whichever side changed: typing in the editor updates the
// request draft; a URL set by other code (load, save-as, test) resets the
// buffer. It returns true when something changed.
func (h *urlHighlight) sync(tab *tab) bool {
	text := h.state.Buffer.String()
	if text != h.last {
		tab.Req.URL = text
		tab.Dirty = true
		h.last = text
		return true
	}
	if tab.Req.URL != h.last {
		h.state.Buffer.Reset(tab.Req.URL)
		h.last = tab.Req.URL
		return true
	}
	return false
}

// applyTheme paints {{var}} tokens with the accent color and gives defined
// variables a soft accent background, undefined ones a soft danger one.
func (h *urlHighlight) applyTheme(c *ui.Context, a *app, tab *tab) {
	t := c.Theme()
	th := editor.DefaultTheme(t)
	th.Background = t.Surface
	th.ActiveLine = ui.Transparent
	th.Tokens[editor.TokenVariable] = editor.TokenStyle{Color: t.Accent, Bold: true}
	h.state.Theme = th
	h.state.TextBackgrounds = urlVarBackgrounds(c, a, tab, h.state.Buffer.String())
}

func urlVarBackgrounds(c *ui.Context, a *app, tab *tab, src string) []editor.TextBackground {
	t := c.Theme()
	var out []editor.TextBackground
	for _, m := range varPattern.FindAllStringSubmatchIndex(src, -1) {
		name := strings.TrimSpace(src[m[2]:m[3]])
		_, ok, _ := a.varValueWithSource(tab, name)
		color := t.Danger.Alpha(0.18)
		if ok {
			color = t.Accent.Alpha(0.18)
		}
		out = append(out, editor.TextBackground{Start: m[0], End: m[1], Color: color})
	}
	return out
}

// urlVarAt finds the {{var}} containing a byte offset. Offsets between
// variables deliberately return nothing so the editor hides the hover when
// the pointer moves off a token.
func (a *app) urlVarAt(tab *tab, src string, offset int) (urlVarInfo, bool) {
	for _, m := range varPattern.FindAllStringSubmatchIndex(src, -1) {
		if offset < m[0] || offset >= m[1] {
			continue
		}
		info := urlVarInfo{Start: m[0], End: m[1], Name: strings.TrimSpace(src[m[2]:m[3]])}
		value, ok, source := a.varValueWithSource(tab, info.Name)
		info.Value, info.OK, info.Source = value, ok, source
		return info, true
	}
	return urlVarInfo{}, false
}

func (h *urlHighlight) showVarHover(a *app, tab *tab, r editor.HoverRequest) {
	info, ok := a.urlVarAt(tab, h.state.Buffer.String(), r.Offset)
	if !ok {
		h.hoverText = ""
		return
	}
	if info.OK {
		h.hoverText = fmt.Sprintf(T("变量 {{%s}}\n来源：%s\n值：%s"), info.Name, info.Source, info.Value)
	} else {
		h.hoverText = fmt.Sprintf(T("变量 {{%s}}\n未定义：请求变量和当前环境中都没有找到"), info.Name)
	}
	h.state.ShowHover(info.Start, info.End, h.hoverText, nil)
}

// showCompletions offers variables after an unclosed {{ before the caret.
// Typing a name filters the list; Tab/Enter accepts the editor's selection.
func (h *urlHighlight) showCompletions(a *app, tab *tab, r editor.CompletionRequest) {
	src := h.state.Buffer.String()
	if r.Offset < 0 || r.Offset > len(src) {
		return
	}
	left := src[:r.Offset]
	open := strings.LastIndex(left, "{{")
	if open < 0 || strings.Contains(left[open+2:], "}}") {
		return
	}
	typed := left[open+2:]
	if strings.ContainsAny(typed, " \t\r\n") {
		return
	}
	items := a.urlCompletionItems(tab, typed)
	if len(items) == 0 {
		return
	}
	h.state.ShowCompletions(open+2, items)
}
