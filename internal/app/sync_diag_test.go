package app

import (
	"archive/zip"
	"bytes"
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"api-doc-mygo/internal/syncing"
)

// zipEntries reads the bundle into a name → text map for assertions.
func zipEntries(t *testing.T, data []byte) map[string]string {
	t.Helper()
	zr, err := zip.NewReader(bytes.NewReader(data), int64(len(data)))
	if err != nil {
		t.Fatalf("bundle is not a zip: %v", err)
	}
	out := map[string]string{}
	for _, f := range zr.File {
		rc, err := f.Open()
		if err != nil {
			t.Fatal(err)
		}
		var buf bytes.Buffer
		if _, err := buf.ReadFrom(rc); err != nil {
			t.Fatal(err)
		}
		_ = rc.Close()
		out[f.Name] = buf.String()
	}
	return out
}

// The bundle carries the sync bookkeeping and conflict copies, and never the
// PAT: neither the sealed token from .sync.json nor a plaintext one embedded in
// a log line or a conflict copy.
func TestSyncDiagnosticsBundleRedactsCredentials(t *testing.T) {
	t.Setenv("XDG_CONFIG_HOME", t.TempDir())
	c := syncTestCollection(t)
	const plainPAT = "pat_0123456789abcdef0123456789abcdef"
	sealed, err := syncing.SealPAT(plainPAT, "")
	if err != nil {
		t.Fatal(err)
	}
	// A .sync.json as an older build could leave it: the sealed token plus a
	// stray plaintext key this build does not model.
	bindingJSON := `{
  "linked": true,
  "serverUrl": "https://sync.example.com",
  "projectId": 7,
  "mode": "manual",
  "cursor": 42,
  "tokenEnc": "` + sealed + `",
  "legacyToken": "` + plainPAT + `",
  "revs": {"api-1": 5},
  "pushed": {"api-1": "hash"}
}`
	if err := os.WriteFile(filepath.Join(c.Dir, syncBindingFile), []byte(bindingJSON), 0o644); err != nil {
		t.Fatal(err)
	}
	loaded, err := loadCollection(c.Dir)
	if err != nil {
		t.Fatal(err)
	}
	c = loaded
	a := newAppForTest(t, c)
	if !c.Binding.IsBound() {
		t.Fatalf("binding not loaded: %+v", c.Binding)
	}

	if err := a.recordPendingDelete(c, syncing.TypeAPI, "api-1", "用户列表"); err != nil {
		t.Fatal(err)
	}
	if err := a.recordOverwriteUndo(c, overwriteUndo{
		ID: "undo-1", Kind: syncing.TypeAPI, UID: "api-1", Name: "用户列表",
		PrevRev: 5, NewRev: 6, At: time.Now(),
		Payload: syncing.Payload{Name: "用户列表", URL: "https://api.example.com/business-url"},
	}); err != nil {
		t.Fatal(err)
	}
	// A conflict record plus the server copy beside it, both carrying a bearer
	// credential in free text.
	rec := conflictRecord{
		ID: "c-1", Kind: syncing.TypeAPI, UID: "api-1", Name: "用户列表",
		CreatedAt: time.Now(), Local: `{"headers":[{"name":"Authorization","value":"Bearer supersecrettokenvalue"}]}`,
		Server:    `{"name":"用户列表"}`,
		Payload:   syncing.Payload{Name: "用户列表", Extra: `{"headers":"[{\"name\":\"Authorization\",\"value\":\"Bearer supersecrettokenvalue\"}]"}`},
		ServerRev: 5,
	}
	if _, err := saveConflictRecord(c, rec); err != nil {
		t.Fatal(err)
	}
	conflictDir := conflictSourceDir(c, "")
	if err := os.WriteFile(filepath.Join(conflictDir, "api-1.server.md"),
		[]byte("curl -H 'Authorization: Bearer supersecrettokenvalue' https://api.example.com\n"), 0o644); err != nil {
		t.Fatal(err)
	}

	// A run log line with a PAT in it, as a failed request could produce.
	a.syncLogs = map[string][]string{
		mockRootKey(c): {"10:00:00  推送失败：401 " + plainPAT},
	}

	data, err := a.syncDiagnosticsZip(c)
	if err != nil {
		t.Fatalf("export: %v", err)
	}
	entries := zipEntries(t, data)
	for _, want := range []string{
		"manifest.json", "sync-binding.json", "sync-deletes.json", "sync-undo.json",
		"revs.json", "sync-log.txt", "conflicts-index.json",
	} {
		if _, ok := entries[want]; !ok {
			t.Errorf("bundle misses %s: %v", want, keysOfMap(entries))
		}
	}
	var conflictFiles int
	for name := range entries {
		if strings.HasPrefix(name, ".conflicts/") {
			conflictFiles++
		}
	}
	if conflictFiles < 2 {
		t.Errorf("conflict records and copies missing from the bundle: %v", keysOfMap(entries))
	}

	// Nothing in the bundle may leak a credential.
	for name, body := range entries {
		if strings.Contains(body, plainPAT) {
			t.Errorf("%s contains the plaintext PAT", name)
		}
		if strings.Contains(body, sealed) {
			t.Errorf("%s contains the sealed token", name)
		}
		if strings.Contains(body, "supersecrettokenvalue") {
			t.Errorf("%s contains a bearer credential", name)
		}
	}
	// What the bundle is for is still there: the binding shape, the deletion
	// intent and the revision bookkeeping.
	var binding map[string]any
	if err := json.Unmarshal([]byte(entries["sync-binding.json"]), &binding); err != nil {
		t.Fatalf("sync-binding.json is not JSON: %v", err)
	}
	if binding["projectId"] != float64(7) || binding["cursor"] != float64(42) {
		t.Errorf("binding sanitized too much: %v", binding)
	}
	// The credential fields keep their shape but not their value, so a
	// maintainer can see whether a token is stored without reading it.
	for _, key := range []string{"tokenEnc", "legacyToken"} {
		if binding[key] != "[REDACTED]" {
			t.Errorf("binding %s = %v, want [REDACTED]", key, binding[key])
		}
	}
	if !strings.Contains(entries["sync-deletes.json"], "api-1") {
		t.Errorf("pending delete missing from the bundle: %s", entries["sync-deletes.json"])
	}
	if strings.Contains(entries["sync-undo.json"], "business-url") {
		t.Errorf("undo record leaked the business payload: %s", entries["sync-undo.json"])
	}
	if !strings.Contains(entries["revs.json"], "api-1") {
		t.Errorf("revision summary missing: %s", entries["revs.json"])
	}
	if !strings.Contains(entries["manifest.json"], "generatedAt") {
		t.Errorf("manifest incomplete: %s", entries["manifest.json"])
	}
}

// A collection with nothing synced yet still produces a bundle: the manifest is
// what the maintainer reads first, so an empty collection must not fail.
func TestSyncDiagnosticsBundleForEmptyCollection(t *testing.T) {
	c := syncTestCollection(t)
	a := newAppForTest(t, c)
	data, err := a.syncDiagnosticsZip(c)
	if err != nil {
		t.Fatalf("export on an empty collection: %v", err)
	}
	entries := zipEntries(t, data)
	if _, ok := entries["manifest.json"]; !ok {
		t.Fatalf("manifest missing: %v", keysOfMap(entries))
	}
	if _, ok := entries["sync-binding.json"]; ok {
		t.Errorf("unbound collection should have no binding file in the bundle")
	}
}

// 冲突副本里的 {name, value} 头和 auth.value 都要脱敏：YAML 与 JSON 两条解析路径都不能漏。
func TestSyncDiagnosticsScrubsHeaderRowsAndAuthValues(t *testing.T) {
	c := syncTestCollection(t)
	a := newAppForTest(t, c)
	dir := conflictDir(c, "")
	if err := os.MkdirAll(dir, 0o755); err != nil {
		t.Fatal(err)
	}
	const headerKey = "sk-live-header-secret"
	const authValue = "sk-live-auth-secret"
	yamlCopy := "name: 用户列表\nmethod: GET\nheaders:\n  - name: X-Api-Key\n    value: " + headerKey +
		"\nauth:\n  type: apikey\n  key: X-Api-Key\n  value: " + authValue + "\n"
	if err := os.WriteFile(filepath.Join(dir, "api-1.20260101-000000.yml"), []byte(yamlCopy), 0o644); err != nil {
		t.Fatal(err)
	}
	jsonCopy := `{"name":"用户列表","headers":[{"name":"X-Api-Key","value":"` + headerKey +
		`"}],"auth":{"type":"apikey","value":"` + authValue + `"}}`
	if err := os.WriteFile(filepath.Join(dir, "api-2.20260101-000000.json"), []byte(jsonCopy), 0o644); err != nil {
		t.Fatal(err)
	}

	data, err := a.syncDiagnosticsZip(c)
	if err != nil {
		t.Fatalf("export: %v", err)
	}
	entries := zipEntries(t, data)
	sawYAML, sawJSON := false, false
	for name, body := range entries {
		if strings.Contains(body, headerKey) || strings.Contains(body, authValue) {
			t.Errorf("%s 泄露了冲突副本里的凭据：%s", name, body)
		}
		if strings.HasSuffix(name, ".yml") {
			sawYAML = true
		}
		if strings.HasSuffix(name, ".json") && strings.Contains(name, "api-2") {
			sawJSON = true
		}
	}
	if !sawYAML || !sawJSON {
		t.Errorf("诊断包缺少冲突副本：yaml=%v json=%v %v", sawYAML, sawJSON, keysOfMap(entries))
	}
}

func keysOfMap(m map[string]string) []string {
	out := make([]string, 0, len(m))
	for k := range m {
		out = append(out, k)
	}
	return out
}
