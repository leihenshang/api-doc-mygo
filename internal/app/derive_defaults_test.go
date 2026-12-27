package app

import (
	"os"
	"path/filepath"
	"testing"
)

// W14: the response can rebuild the response field table, and the overwrite is
// undoable.
func TestDeriveFieldsFromResponse(t *testing.T) {
	a := testApp()
	a.prefs.NoOverwriteConfirm = true // 直接测派生与撤销，绕过覆盖确认弹窗
	a.openRequest(a.collections[0].Requests[0])
	tab := a.activeTab()
	tab.Req.EnsureRespDoc().Params = []respParam{{FieldName: "old", Type: "string"}}
	tab.Res = &result{Status: 200, ContentType: "application/json", Body: `{"name":"x","age":18}`}

	a.deriveFieldsFromResponse(tab)
	params := tab.Req.EnsureRespDoc().Params
	if len(params) == 0 {
		t.Fatal("no fields derived")
	}
	if params[0].FieldName == "old" {
		t.Error("response field table was not overwritten")
	}
	if !tab.Dirty {
		t.Error("deriving fields should mark the tab dirty")
	}
	if len(tab.undo) == 0 {
		t.Fatal("derive should push an undo snapshot")
	}
	a.undoActive()
	params = tab.Req.EnsureRespDoc().Params
	if len(params) != 1 || params[0].FieldName != "old" {
		t.Errorf("undo did not restore the old response field table: %+v", params)
	}
}

// Binary responses have no field structure; the action must say so instead of
// writing garbage.
func TestDeriveFieldsRejectsBinary(t *testing.T) {
	a := testApp()
	a.openRequest(a.collections[0].Requests[0])
	tab := a.activeTab()
	tab.Req.EnsureRespDoc().Params = []respParam{{FieldName: "keep"}}
	tab.Res = &result{Status: 200, ContentType: "application/octet-stream", Body: "AAEC", Binary: true}

	a.deriveFieldsFromResponse(tab)
	params := tab.Req.EnsureRespDoc().Params
	if len(params) != 1 || params[0].FieldName != "keep" {
		t.Errorf("binary response changed the response field table: %+v", params)
	}
	if !a.statusErr {
		t.Error("binary response should set an error status")
	}
}

// P10: a new request file inherits the manifest defaults.
func TestNewRequestSeedsCollectionDefaults(t *testing.T) {
	dir := t.TempDir()
	manifest := `opencollection: 1.0.0
info:
  name: 默认集合
defaults:
  headers:
    - name: X-Env
      value: dev
      enabled: true
  auth:
    type: bearer
    token: "{{token}}"
`
	if err := os.WriteFile(filepath.Join(dir, "opencollection.yml"), []byte(manifest), 0o644); err != nil {
		t.Fatal(err)
	}
	c, err := loadCollection(dir)
	if err != nil {
		t.Fatal(err)
	}
	r, err := createRequest(c, "", "新请求")
	if err != nil {
		t.Fatal(err)
	}
	found := false
	for _, h := range r.Headers {
		if h.Name == "X-Env" && h.Value == "dev" {
			found = true
		}
	}
	if !found {
		t.Errorf("default header not seeded: %+v", r.Headers)
	}
	if r.AuthType != "inherit" {
		t.Errorf("auth type = %q, want inherit", r.AuthType)
	}

	// The seeded request must survive a save/load round-trip.
	back := loadRequestFile(filepath.Join(dir, "新请求.yml"), "", dir)
	if back == nil {
		t.Fatal("saved request could not be reloaded")
	}
	ok := false
	for _, h := range back.Headers {
		if h.Name == "X-Env" {
			ok = true
		}
	}
	if !ok {
		t.Errorf("default header lost on disk: %+v", back.Headers)
	}
}
