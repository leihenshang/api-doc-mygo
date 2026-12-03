package explorer

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestDecodeRequestDefaultsEnabled(t *testing.T) {
	f, err := DecodeRequest([]byte(`info:
  name: 用户列表
  type: http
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
`))
	if err != nil {
		t.Fatal(err)
	}
	if len(f.HTTP.Params) != 1 || !f.HTTP.Params[0].Enabled {
		t.Errorf("missing enabled should default true: %+v", f.HTTP.Params)
	}
	if len(f.HTTP.Headers) != 1 || f.HTTP.Headers[0].Enabled {
		t.Errorf("explicit enabled:false must stay false: %+v", f.HTTP.Headers)
	}
	if _, ok := f.Extra["vars"]; !ok {
		t.Errorf("legacy vars should stay in Extra: %+v", f.Extra)
	}
}

func TestReadWriteRequestKeepsUnknownAndEnabled(t *testing.T) {
	path := filepath.Join(t.TempDir(), "req.yml")
	original := `info:
  name: 用户列表
  type: http
meta:
  uid: req-1
http:
  method: GET
  url: '{{host}}/users'
  params:
    - { name: page, value: "1" }
custom_top: keep-me
`
	if err := os.WriteFile(path, []byte(original), 0o644); err != nil {
		t.Fatal(err)
	}
	f, err := ReadRequest(path)
	if err != nil {
		t.Fatal(err)
	}
	if !f.HTTP.Params[0].Enabled {
		t.Fatal("enabled default was not applied")
	}
	f.HTTP.Method = "POST"
	if err := WriteRequest(path, f); err != nil {
		t.Fatal(err)
	}
	loaded, err := ReadRequest(path)
	if err != nil {
		t.Fatal(err)
	}
	if loaded.HTTP.Method != "POST" || loaded.Meta.UID != "req-1" {
		t.Errorf("round-trip lost known fields: %+v", loaded)
	}
	if _, ok := loaded.Extra["custom_top"]; !ok {
		t.Errorf("round-trip lost unknown field: %+v", loaded.Extra)
	}
	b, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(string(b), "custom_top: keep-me") {
		t.Errorf("unknown field missing from output:\n%s", b)
	}
}

func TestReadEnvDefaultsEnabled(t *testing.T) {
	path := filepath.Join(t.TempDir(), "dev.yml")
	if err := os.WriteFile(path, []byte(`info:
  name: dev
vars:
  - { name: host, value: http://127.0.0.1:2027 }
`), 0o644); err != nil {
		t.Fatal(err)
	}
	f, err := ReadEnv(path)
	if err != nil {
		t.Fatal(err)
	}
	if len(f.Vars) != 1 || !f.Vars[0].Enabled {
		t.Errorf("env var enabled default = %+v", f.Vars)
	}
}
