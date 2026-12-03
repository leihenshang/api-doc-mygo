package explorer

import (
	"os"
	"path/filepath"
	"regexp"
	"strings"
	"testing"

	"gopkg.in/yaml.v3"
)

var (
	nestedKeyRE = regexp.MustCompile(`(?m)^\s+future:`)
	topKeyRE    = regexp.MustCompile(`(?m)^top_future:`)
)

// Unknown keys nested inside blocks this build models must survive a rewrite.
// Top-level extras are handled by Extra; this covers http/info/body/inner maps.
func TestWriteRequestKeepsNestedUnknownFields(t *testing.T) {
	path := filepath.Join(t.TempDir(), "req.yml")
	original := `info:
  name: 用户列表
  type: http
  owner: platform-team
meta:
  uid: req-1
  future_rev: 42
http:
  method: GET
  url: '{{host}}/users'
  graphql:
    operation: Users
  body:
    type: json
    raw: '{}'
    schema_ref: '#/defs/User'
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
	// Simulate an edit: the name changes, everything else stays as typed.
	f.Info.Name = "用户列表 v2"
	f.HTTP.URL = "{{host}}/users?page=2"
	if err := WriteRequest(path, f); err != nil {
		t.Fatal(err)
	}
	b, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	out := string(b)
	for _, want := range []string{
		"用户列表 v2", "/users?page=2",
		"owner: platform-team", "future_rev: 42", "graphql:", "operation: Users",
		"schema_ref:", "custom_top: keep-me",
	} {
		if !strings.Contains(out, want) {
			t.Errorf("rewritten file lost %q:\n%s", want, out)
		}
	}
	// The edited values, not the old ones, win.
	back, err := ReadRequest(path)
	if err != nil {
		t.Fatal(err)
	}
	if back.Info.Name != "用户列表 v2" || back.HTTP.URL != "{{host}}/users?page=2" {
		t.Errorf("edit lost: %+v", back.Info)
	}
}

// Rewriting twice must not duplicate the preserved keys.
func TestMergeUnknownIsIdempotent(t *testing.T) {
	path := filepath.Join(t.TempDir(), "req.yml")
	original := "info:\n  name: a\n  type: http\nhttp:\n  method: GET\n  url: 'http://x'\n  future: 1\ntop_future: 2\n"
	if err := os.WriteFile(path, []byte(original), 0o644); err != nil {
		t.Fatal(err)
	}
	f, err := ReadRequest(path)
	if err != nil {
		t.Fatal(err)
	}
	for i := 0; i < 3; i++ {
		f.Info.Name = "a" + strings.Repeat("!", i)
		if err := WriteRequest(path, f); err != nil {
			t.Fatal(err)
		}
	}
	b, _ := os.ReadFile(path)
	if n := len(nestedKeyRE.FindAllString(string(b), -1)); n != 1 {
		t.Errorf("nested future appears %d times:\n%s", n, b)
	}
	if n := len(topKeyRE.FindAllString(string(b), -1)); n != 1 {
		t.Errorf("top future appears %d times:\n%s", n, b)
	}
	var doc yaml.Node
	if err := yaml.Unmarshal(b, &doc); err != nil {
		t.Fatalf("output is not valid YAML: %v\n%s", err, b)
	}
}

// A manifest without a version predates the field: it is 1.0.0. A newer major
// loads with a warning instead of being refused.
func TestManifestVersionCompat(t *testing.T) {
	cases := []struct {
		name    string
		yaml    string
		version string
		warn    bool
	}{
		{name: "missing", yaml: "info:\n  name: 老集合\n", version: "1.0.0"},
		{name: "current", yaml: "opencollection: 1.0.0\ninfo:\n  name: 当前\n", version: "1.0.0"},
		{name: "minor", yaml: "opencollection: 1.2.0\ninfo:\n  name: 次版本\n", version: "1.2.0"},
		{name: "future", yaml: "opencollection: 2.0.0\ninfo:\n  name: 未来\n", version: "2.0.0", warn: true},
		{name: "garbage", yaml: "opencollection: abc\ninfo:\n  name: 乱写\n", version: "abc"},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			path := filepath.Join(t.TempDir(), "opencollection.yml")
			if err := os.WriteFile(path, []byte(tc.yaml), 0o644); err != nil {
				t.Fatal(err)
			}
			m, err := ReadManifest(path)
			if err != nil {
				t.Fatal(err)
			}
			version, warning := CheckManifestVersion(m)
			if version != tc.version {
				t.Errorf("version = %q, want %q", version, tc.version)
			}
			if (warning != "") != tc.warn {
				t.Errorf("warning = %q, want warn=%v", warning, tc.warn)
			}
		})
	}
}

// A future-version manifest still round-trips its unknown fields.
func TestFutureManifestKeepsUnknownFields(t *testing.T) {
	path := filepath.Join(t.TempDir(), "opencollection.yml")
	original := "opencollection: 2.0.0\ninfo:\n  name: 未来\n  owner: web\npermissions: read-only\n"
	if err := os.WriteFile(path, []byte(original), 0o644); err != nil {
		t.Fatal(err)
	}
	m, err := ReadManifest(path)
	if err != nil {
		t.Fatal(err)
	}
	m.Info.Name = "未来（改名）"
	if err := WriteManifest(path, m, "2.0.0"); err != nil {
		t.Fatal(err)
	}
	raw, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	out := string(raw)
	if !strings.Contains(out, "owner: web") || !strings.Contains(out, "permissions: read-only") {
		t.Fatalf("manifest lost unknown fields:\n%s", out)
	}
}
