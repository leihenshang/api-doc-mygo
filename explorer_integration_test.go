package main

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestCollectionSavePreservesUnknownAndLegacyFields(t *testing.T) {
	dir := t.TempDir()
	manifest := "info:\n  name: 共享格式测试\nopencollection: 1.0.0\n"
	if err := os.WriteFile(filepath.Join(dir, "opencollection.yml"), []byte(manifest), 0o644); err != nil {
		t.Fatal(err)
	}
	request := `info:
  name: 用户列表
  type: http
  seq: 1
meta:
  uid: req-1
  base_rev: 9
summary: 查询用户
http:
  method: GET
  url: '{{host}}/users'
  params:
    - { name: page, value: "1" }
  headers:
    - { name: Accept, value: application/json, enabled: false }
vars:
  pre-request:
    - { name: token, value: abc }
script:
  pre: before()
  post: after()
assert:
  - { name: ok, expr: response.status === 200 }
custom_top: keep-me
docs: |-
  # 用户
`
	if err := os.WriteFile(filepath.Join(dir, "users.yml"), []byte(request), 0o644); err != nil {
		t.Fatal(err)
	}

	c, err := loadCollection(dir)
	if err != nil {
		t.Fatal(err)
	}
	if len(c.Requests) != 1 {
		t.Fatalf("requests = %d, want 1", len(c.Requests))
	}
	r := c.Requests[0]
	if len(r.Params) != 1 || !r.Params[0].Enabled {
		t.Errorf("omitted enabled should load as true: %+v", r.Params)
	}
	if len(r.Headers) != 1 || r.Headers[0].Enabled {
		t.Errorf("explicit enabled:false should stay false: %+v", r.Headers)
	}
	if len(r.Vars) != 1 || r.Vars[0].Name != "token" {
		t.Errorf("legacy vars not loaded: %+v", r.Vars)
	}
	if r.ScriptPre != "before()" || r.ScriptPost != "after()" {
		t.Errorf("legacy script not loaded: %q/%q", r.ScriptPre, r.ScriptPost)
	}
	if len(r.Assertions) != 1 || r.Assertions[0].Expr != "response.status === 200" {
		t.Errorf("legacy assert not loaded: %+v", r.Assertions)
	}

	r.Name = "用户列表-改名"
	if err := saveRequest(c, r); err != nil {
		t.Fatal(err)
	}
	b, err := os.ReadFile(filepath.Join(dir, "users.yml"))
	if err != nil {
		t.Fatal(err)
	}
	text := string(b)
	for _, want := range []string{"custom_top: keep-me", "uid: req-1", "before()", "after()", "token"} {
		if !strings.Contains(text, want) {
			t.Errorf("saved file lost %q:\n%s", want, text)
		}
	}
	c2, err := loadCollection(dir)
	if err != nil {
		t.Fatal(err)
	}
	if c2.Requests[0].Name != "用户列表-改名" {
		t.Errorf("name did not round-trip: %+v", c2.Requests[0])
	}
}
