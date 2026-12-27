package app

import (
	"testing"

	"api-doc-mygo/internal/jsonview"

	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
	"github.com/egoist/mygo/ui/editor"
)

func TestJSONHighlightUsesResponsePalette(t *testing.T) {
	for _, dark := range []bool{false, true} {
		h := newJSONHighlight(`{"name":"api"}`, "请求体内容", "")
		h.applyTheme(&ui.Theme{Dark: dark}, false)
		if h.state.Theme == nil {
			t.Fatalf("dark=%v: theme not applied", dark)
		}
		for _, c := range []struct {
			name string
			got  s.Color
			want s.Color
		}{
			{"key", h.state.Theme.Tokens[editor.TokenProperty].Color, jsonview.Color(jsonview.Key, dark)},
			{"string", h.state.Theme.Tokens[editor.TokenString].Color, jsonview.Color(jsonview.String, dark)},
			{"escape", h.state.Theme.Tokens[editor.TokenEscape].Color, jsonview.Color(jsonview.String, dark)},
			{"number", h.state.Theme.Tokens[editor.TokenNumber].Color, jsonview.Color(jsonview.Number, dark)},
			{"literal", h.state.Theme.Tokens[editor.TokenConstant].Color, jsonview.Color(jsonview.Literal, dark)},
			{"punctuation", h.state.Theme.Tokens[editor.TokenPunctuation].Color, jsonview.Color(jsonview.Punct, dark)},
			{"operator", h.state.Theme.Tokens[editor.TokenOperator].Color, jsonview.Color(jsonview.Punct, dark)},
		} {
			if c.got != c.want {
				t.Errorf("dark=%v %s color = %v, want %v", dark, c.name, c.got, c.want)
			}
		}
	}
}

func TestJSONHighlightSync(t *testing.T) {
	a := testApp()
	r := a.collections[0].Folders[0].Requests[0].Clone()
	tb := &tab{Req: r, Seq: 1}
	h := newJSONHighlight(r.BodyRaw, "请求体内容", "")

	tb.BodyHL = h
	h.state.Buffer.Set(`{"name":"typed","n":1}`)
	if !h.sync(&tb.Req.BodyRaw, &tb.Dirty) {
		t.Fatal("typing should be reported")
	}
	if tb.Req.BodyRaw != `{"name":"typed","n":1}` || !tb.Dirty {
		t.Errorf("body = %q dirty=%v", tb.Req.BodyRaw, tb.Dirty)
	}

	tb.Req.BodyRaw = `{"from":"outside"}`
	if !h.sync(&tb.Req.BodyRaw, &tb.Dirty) {
		t.Fatal("external body change should be reported")
	}
	if got := h.state.Buffer.String(); got != `{"from":"outside"}` {
		t.Errorf("buffer = %q after external change", got)
	}
}

// An editor on screen syncs every frame: with the buffer unchanged, sync must
// not turn the whole body into a string again.
func TestJSONHighlightSyncSkipsUnchangedBuffer(t *testing.T) {
	h := newJSONHighlight(`{"name":"api"}`, "请求体内容", "")
	dst := `{"name":"api"}`
	dirty := false
	if h.sync(&dst, &dirty) {
		t.Fatal("unchanged buffer reported a change")
	}
	if got := testing.AllocsPerRun(50, func() { h.sync(&dst, &dirty) }); got != 0 {
		t.Errorf("unchanged sync allocates %.1f times per call, want 0", got)
	}
	// A reset to the text the field already holds is not an edit.
	h.state.Buffer.Reset(`{"name":"api"}`)
	if h.sync(&dst, &dirty) {
		t.Error("reset to the same text reported a change")
	}
	// An edit made outside the buffer still resets it.
	dst = `{"from":"outside"}`
	if !h.sync(&dst, &dirty) || h.state.Buffer.String() != `{"from":"outside"}` {
		t.Error("external field change should reset the buffer")
	}
}

func TestJSONHighlightLanguageFollowsContentType(t *testing.T) {
	a := testApp()
	r := a.collections[0].Folders[0].Requests[0].Clone()
	tb := &tab{Req: r, Seq: 1}
	doc := tb.Req.EnsureRespDoc()
	doc.Sample = `{"code":0}`

	h := newJSONHighlight(doc.Sample, "响应数据", "")
	tb.RespSampleHL = h
	if !sampleIsJSON(doc) {
		t.Fatal("a JSON sample with no content type should be highlighted")
	}

	doc.ContentType = respTypeXML
	doc.Sample = `<root/>`
	if sampleIsJSON(doc) {
		t.Fatal("an XML sample should not use the JSON palette")
	}
	h.applyLanguage(sampleIsJSON(doc))
	if h.state.Buffer.Language() != nil {
		t.Error("XML sample should switch to plain text")
	}
	h.applyLanguage(true)
	if h.state.Buffer.Language() != jsonBodyLanguage {
		t.Error("JSON sample should switch to the JSON lexer")
	}

	// The body only gets JSON colors for the json type, never for form or raw.
	h.applyLanguage(r.BodyType == "json")
	if r.BodyType == "json" && h.state.Buffer.Language() != jsonBodyLanguage {
		t.Error("json body should use the JSON lexer")
	}
}

func TestBodyAndSampleEditorsAreInTheUI(t *testing.T) {
	a := testApp()
	r := a.collections[0].Folders[0].Requests[0].Clone()
	r.BodyType = "json"
	r.BodyRaw = `{"name":"api"}`
	r.EnsureRespDoc().Sample = `{"code":0}`
	a.openRequest(r)
	tt := ui.NewTester(a.view, 1120, 760)

	tb := a.activeTab()
	tb.setSection(1)
	tt.Frame()
	if tb.BodyHL == nil || tb.BodyHL.state.Buffer.String() != r.BodyRaw {
		t.Fatalf("request body editor missing or out of sync: %+v", tb.BodyHL)
	}
	if _, ok := tt.AccessNamed("请求体内容"); !ok {
		t.Fatal("请求体内容 editor not found")
	}

	tb.setSection(4)
	tt.Frame()
	if tb.RespSampleHL == nil || tb.RespSampleHL.state.Buffer.String() != r.EnsureRespDoc().Sample {
		t.Fatalf("response sample editor missing or out of sync: %+v", tb.RespSampleHL)
	}
	if _, ok := tt.AccessNamed("响应数据"); !ok {
		t.Fatal("响应数据 editor not found")
	}
}

// The grip under each editor is draggable: pulling it down grows the editor,
// the new height survives later frames, and the JSON stays intact.
func TestJSONEditorDragResizesHeight(t *testing.T) {
	for _, tc := range []struct {
		name    string
		section int
		height  func(*tab) *float32
	}{
		{"body", 1, func(tb *tab) *float32 { return &tb.bodyEditHeight }},
		{"sample", 4, func(tb *tab) *float32 { return &tb.sampleEditHeight }},
	} {
		t.Run(tc.name, func(t *testing.T) {
			a := testApp()
			r := a.collections[0].Folders[0].Requests[0].Clone()
			r.BodyType = "json"
			r.BodyRaw = `{"name":"api"}`
			r.EnsureRespDoc().Sample = `{"code":0}`
			a.openRequest(r)
			tt := ui.NewTester(a.view, 1120, 900)
			tb := a.activeTab()
			tb.setSection(tc.section)
			tt.Frame()

			grip, ok := tt.AccessNamed("拖动调整编辑器高度")
			if !ok {
				t.Fatal("resize grip not found")
			}
			x, y := grip.Bounds.X+grip.Bounds.W/2, grip.Bounds.Y+grip.Bounds.H/2
			tt.Press(ui.Point{X: x, Y: y}, 0)
			tt.MoveTo(ui.Point{X: x, Y: y + 90})
			tt.Release(ui.Point{X: x, Y: y + 90})
			tt.Frame()

			got := *tc.height(tb)
			if got <= jsonEditorDefaultHeight+20 {
				t.Errorf("drag did not grow the editor: height = %v, want > %v", got, jsonEditorDefaultHeight+20)
			}
			if got > jsonEditorMaxHeight {
				t.Errorf("height %v exceeds the %v cap", got, jsonEditorMaxHeight)
			}
			tt.Frame()
			if *tc.height(tb) != got {
				t.Errorf("height changed on a later frame: %v, want %v", *tc.height(tb), got)
			}
		})
	}
}
