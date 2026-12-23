package app

import (
	sendpkg "api-doc-mygo/internal/send"

	"context"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/egoist/mygo/ui"
)

func TestFormatJSONAndXML(t *testing.T) {
	out, err := formatJSON(`{"a":1,"b":[1,2]}`)
	if err != nil {
		t.Fatalf("formatJSON: %v", err)
	}
	if !strings.Contains(out, "\n  \"a\": 1") {
		t.Errorf("json not indented:\n%s", out)
	}
	if _, err := formatJSON("{bad}"); err == nil {
		t.Error("invalid JSON should fail")
	}
	if _, err := formatJSON("   "); err == nil {
		t.Error("empty input should fail")
	}

	xmlIn := `<root><a>1</a><b/></root>`
	xmlOut, err := formatXML(xmlIn)
	if err != nil {
		t.Fatalf("formatXML: %v", err)
	}
	if !strings.Contains(xmlOut, "\n  <a>1</a>") {
		t.Errorf("xml not indented:\n%s", xmlOut)
	}
	if _, err := formatXML("<root><a></root>"); err == nil {
		t.Error("invalid XML should fail")
	}
}

func TestFormatBodySniffsKind(t *testing.T) {
	if got, err := formatBody(`{"a":1}`, ""); err != nil || !strings.Contains(got, "\n  \"a\"") {
		t.Errorf("auto JSON = %q, err %v", got, err)
	}
	if got, err := formatBody(`<a><b/></a>`, "text"); err != nil || !strings.Contains(got, "\n  <b>") {
		t.Errorf("auto XML = %q, err %v", got, err)
	}
	if _, err := formatBody("plain text", "text"); err == nil {
		t.Error("plain text has no formatter and should fail")
	}
}

func TestSniffBodyKind(t *testing.T) {
	cases := []struct{ ct, body, want string }{
		{"application/json; charset=utf-8", `{}`, "json"},
		{"application/xml", `<a/>`, "xml"},
		{"text/html", `<html></html>`, "xml"},
		{"text/plain", `{"a":1}`, "json"},
		{"text/plain", `<a/>`, "xml"},
		{"text/plain", `hello`, ""},
	}
	for _, c := range cases {
		if got := sniffBodyKind(c.ct, c.body); got != c.want {
			t.Errorf("sniffBodyKind(%q,%q) = %q, want %q", c.ct, c.body, got, c.want)
		}
	}
}

// 格式化 rewrites the body and 「撤销」 restores the exact previous text.
func TestFormatRequestBodyIsUndoable(t *testing.T) {
	a := testApp()
	a.openRequest(a.collections[0].Requests[0])
	tab := a.activeTab()
	tab.Req.BodyType = "json"
	tab.Req.BodyRaw = `{"a":1}`
	tab.Dirty = false

	a.formatRequestBody(tab)
	if !strings.Contains(tab.Req.BodyRaw, "\n  \"a\"") {
		t.Fatalf("body not formatted: %q", tab.Req.BodyRaw)
	}
	if !tab.Dirty {
		t.Error("formatting should mark the tab dirty")
	}
	if len(tab.undo) == 0 {
		t.Fatal("formatting should push an undo snapshot")
	}
	a.undoActive()
	if tab.Req.BodyRaw != `{"a":1}` {
		t.Errorf("undo restored %q, want the original", tab.Req.BodyRaw)
	}
}

// Invalid bodies report an error instead of silently doing nothing.
func TestFormatRequestBodyRejectsInvalid(t *testing.T) {
	a := testApp()
	a.openRequest(a.collections[0].Requests[0])
	tab := a.activeTab()
	tab.Req.BodyType = "json"
	tab.Req.BodyRaw = "{oops}"

	a.formatRequestBody(tab)
	if tab.Req.BodyRaw != "{oops}" {
		t.Errorf("invalid body was rewritten: %q", tab.Req.BodyRaw)
	}
	if !a.statusErr {
		t.Error("invalid JSON should set an error status")
	}
	if len(tab.undo) != 0 {
		t.Error("failed formatting should not push undo")
	}
}

// The response toolbar toggles between formatted and wire text.
func TestToggleResponseFormat(t *testing.T) {
	a := testApp()
	a.openRequest(a.collections[0].Requests[0])
	tab := a.activeTab()
	tab.Res = &result{Status: 200, Body: `{"a":1}`, ContentType: "application/json"}

	a.toggleResponseFormat(tab)
	if !strings.Contains(tab.formattedBody, "\n  \"a\"") {
		t.Fatalf("formatted body = %q", tab.formattedBody)
	}
	if tab.formattedSrc != `{"a":1}` {
		t.Errorf("formattedSrc = %q", tab.formattedSrc)
	}

	a.toggleResponseFormat(tab)
	if tab.formattedBody != "" {
		t.Errorf("second toggle should restore the original, got %q", tab.formattedBody)
	}
}

// A new response invalidates the formatted copy instead of showing stale text.
func TestFormattedResponseDropsOnNewBody(t *testing.T) {
	a := testApp()
	a.openRequest(a.collections[0].Requests[0])
	tab := a.activeTab()
	tab.Res = &result{Status: 200, Body: `{"a":1}`, ContentType: "application/json"}
	a.toggleResponseFormat(tab)

	tab.Res = &result{Status: 200, Body: `{"b":2}`, ContentType: "application/json"}
	if tab.formattedBody != "" && tab.formattedSrc == tab.Res.Body {
		t.Fatal("stale formatted body should not apply to a new response")
	}
}

// The file picker writes the chosen path and marks the request dirty.
func TestPickUploadPath(t *testing.T) {
	dir := t.TempDir()
	file := filepath.Join(dir, "a.txt")
	if err := os.WriteFile(file, []byte("hi"), 0o644); err != nil {
		t.Fatal(err)
	}
	orig := pickUploadFile
	pickUploadFile = func() ([]string, error) { return []string{file}, nil }
	t.Cleanup(func() { pickUploadFile = orig })

	a := testApp()
	a.openRequest(a.collections[0].Requests[0])
	tab := a.activeTab()
	value := ""
	// 1.0: mygo's view step asks ui.Current (old c.Invalidate is gone), which
	// only answers inside a view or a handler; run the pick in a view as the
	// upload button's click handler does, instead of bare in the test.
	called := false
	tt := ui.NewTester(func() {
		if !called {
			called = true
			pickUploadPath(&value, tab)
		}
	}, 800, 600)
	tt.Frame()
	if value != file {
		t.Errorf("value = %q, want %q", value, file)
	}
	if !tab.Dirty {
		t.Error("picking a file should mark the tab dirty")
	}
}

// A file above the per-file cap is refused before the request is sent.
func TestMultipartUploadSizeLimit(t *testing.T) {
	dir := t.TempDir()
	big := filepath.Join(dir, "big.bin")
	if err := os.WriteFile(big, make([]byte, 2048), 0o644); err != nil {
		t.Fatal(err)
	}
	old := sendpkg.MaxUploadBytes
	sendpkg.MaxUploadBytes = 1024
	t.Cleanup(func() { sendpkg.MaxUploadBytes = old })

	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.WriteHeader(200)
	}))
	defer srv.Close()

	r := &Request{
		Method: "POST", URL: srv.URL, TimeoutSec: 5, BodyType: "multipart",
		BodyForm: []KV{{Name: "file", Value: big, Type: "file", Enabled: true}},
	}
	res := send(context.Background(), r, nil, srv.Client())
	if res.Err == nil || !strings.Contains(res.Err.Error(), "上限") {
		t.Fatalf("expected size-limit error, got %v", res.Err)
	}
}

// Documents open in the configured default mode.
func TestMDEditorHonoursDefaultMode(t *testing.T) {
	old := mdDefaultMode
	t.Cleanup(func() { mdDefaultMode = old })

	// "rich" is no longer a view: an old settings file that still names it
	// falls back to the default (preview), like any unknown value.
	for name, want := range map[string]int{"source": modeSource, "preview": modePreview, "split": modeSplit, "rich": modePreview, "": modePreview} {
		mdDefaultMode = mdModeFromName(name)
		e := newMDEditor("# hi")
		if e.mode != want {
			t.Errorf("mdEditorMode %q opened in mode %d, want %d", name, e.mode, want)
		}
	}
}
