package app

import (
	"strings"

	s "github.com/egoist/mygo/style"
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

// urlVarLanguageFor colors variables that resolve in any scope as variables
// and the rest as invalid, so missing variables are red in the URL itself and
// the color agrees with what the hover card reports.
func (a *app) urlVarLanguageFor(tab *tab) *editor.Language {
	return &editor.Language{
		Name: "API URL",
		Tokenizer: editor.TokenizerFunc(func(line string, state uint64, tokens []editor.Token) ([]editor.Token, uint64) {
			pos := 0
			for _, m := range varPattern.FindAllStringSubmatchIndex(line, -1) {
				if m[0] > pos {
					tokens = append(tokens, editor.Token{End: m[0], Kind: editor.TokenText})
				}
				name, _, _ := parseVarExpression(strings.TrimSpace(line[m[2]:m[3]]))
				kind := editor.TokenVariable
				if _, ok := a.varValue(tab, name); !ok {
					kind = editor.TokenInvalid
				}
				tokens = append(tokens, editor.Token{End: m[1], Kind: kind})
				pos = m[1]
			}
			if pos < len(line) || len(tokens) == 0 {
				tokens = append(tokens, editor.Token{End: len(line), Kind: editor.TokenText})
			}
			return tokens, 0
		}),
	}
}

// applyLanguage rebuilds the tokenizer only when one of the variable scopes
// changes; resetting it every frame would throw away the editor's token cache.
func (h *urlHighlight) applyLanguage(a *app, tab *tab) {
	sig := a.varSignature(tab)
	if sig == h.langSig {
		return
	}
	h.langSig = sig
	h.state.Buffer.SetLanguage(a.urlVarLanguageFor(tab))
}

// refreshScopes redraws the {{var}} colors after the variable scopes changed
// outside the editor (an environment pick, a variable edit elsewhere). The URL
// field is built once per workspace, so its tokenizer and background ranges
// would otherwise keep the snapshot they were built with. It runs from the
// per-frame hook, and does nothing while the scopes are unchanged.
func (h *urlHighlight) refreshScopes(a *app, tab *tab) {
	if a.varSignature(tab) == h.langSig {
		return
	}
	h.applyLanguage(a, tab)
	h.applyTheme(a, tab)
}

// urlHighlight is the state behind the experimental URL field. The editor's
// buffer is the live text while the user types; Request.URL is updated on
// each frame. last tells an editor edit from a URL changed elsewhere.
type urlHighlight struct {
	state     *editor.State
	last      string
	langSig   string // environment snapshot the tokenizer was built for
	hoverText string // last hover shown; kept so tests can verify the interaction
}

// urlVarInfo is what a hover over {{name}} reports. Source names the layer
// that actually won, so an overlapping variable shows where its value came
// from instead of only the value.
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
		tab.setDirty(true)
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
func (h *urlHighlight) applyTheme(a *app, tab *tab) {
	c := ui.Current()
	t := ui.Untrack(c.Theme)
	// The editor theme holds concrete colors, so they are taken from the
	// window's theme rather than the palette: a themed editor painted with the
	// zero palette came out black in both appearances.
	th := editor.DefaultTheme(t)
	th.Background = t.Surface
	th.ActiveLine = s.Transparent
	th.Tokens[editor.TokenVariable] = editor.TokenStyle{Color: t.Accent, Bold: true}
	th.Tokens[editor.TokenInvalid] = editor.TokenStyle{Color: t.Danger, Bold: true}
	h.state.Theme = th
	h.state.TextBackgrounds = urlVarBackgrounds(a, tab, h.state.Buffer.String())
}

func urlVarBackgrounds(a *app, tab *tab, src string) []editor.TextBackground {
	c := ui.Current()
	t := ui.Untrack(c.Theme)
	var out []editor.TextBackground
	for _, m := range varPattern.FindAllStringSubmatchIndex(src, -1) {
		name, _, _ := parseVarExpression(strings.TrimSpace(src[m[2]:m[3]]))
		_, ok := a.varValue(tab, name)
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
		name, _, _ := parseVarExpression(strings.TrimSpace(src[m[2]:m[3]]))
		info := urlVarInfo{Start: m[0], End: m[1], Name: name}
		value, ok, source := a.varValueWithSource(tab, name)
		info.Value, info.OK, info.Source = value, ok, source
		return info, true
	}
	return urlVarInfo{}, false
}

func (h *urlHighlight) showVarHover(a *app, tab *tab, r editor.HoverRequest) {
	// The URL may have been set from outside the editor since the buffer was
	// last read (another tab action, a test): the hover asks about the URL the
	// request holds, so the buffer is brought in line first.
	h.sync(tab)
	info, ok := a.urlVarAt(tab, h.state.Buffer.String(), r.Offset)
	if !ok {
		h.hoverText = ""
		return
	}
	if info.OK {
		h.hoverText = Tf("来自 %s：%s", info.Source, info.Value)
	} else {
		h.hoverText = T("未匹配到变量")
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
	// Extend the replacement over a closing "}}" right after the caret: the
	// completion inserts the braces itself, so leaving the typed ones behind
	// duplicated them when completing inside an existing {{name}}.
	rng := urlCompletionRange(src, open, r.Offset)
	for i := range items {
		r := *rng
		items[i].Range = &r
	}
	h.state.ShowCompletions(open+2, items)
}

// urlCompletionRange is the byte range a variable completion replaces: from
// the typed name to the caret, extended over the rest of an already closed
// {{name}} when the caret sits inside it.
func urlCompletionRange(src string, open, caret int) *editor.Range {
	end := caret
	if i := strings.Index(src[caret:], "}}"); i >= 0 && !strings.ContainsAny(src[caret:caret+i], " \t\r\n{") {
		end = caret + i + 2
	}
	return &editor.Range{Start: open + 2, End: end}
}
