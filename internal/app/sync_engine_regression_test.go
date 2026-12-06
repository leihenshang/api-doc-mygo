package app

import (
	"encoding/json"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"api-doc-mygo/internal/syncing"
)

// TestSyncPushesGroupsBeforeRequests covers a collection with folders: the
// server rejects requests whose group_uid has no group yet, so the group op
// must be in the same push and come first.
func TestSyncPushesGroupsBeforeRequests(t *testing.T) {
	t.Setenv("XDG_CONFIG_HOME", t.TempDir())
	srv := &syncServer{t: t}
	ts := httptest.NewServer(srv.handler())
	defer ts.Close()

	dir := t.TempDir()
	writeFile(t, filepath.Join(dir, "opencollection.yml"), "opencollection: 1.0.0\ninfo:\n  name: 分组集合\n")
	writeFile(t, filepath.Join(dir, "团队", "folder.yml"), "info:\n  name: 团队\n  type: folder\nmeta:\n  uid: g-1\n")
	c, err := loadCollection(dir)
	if err != nil {
		t.Fatal(err)
	}
	r := &Request{ID: "团队/创建.yml", UID: "req-1", Name: "创建", Method: "GET", URL: "/x", Folder: "团队", Seq: 1}
	if err := saveRequest(c, r); err != nil {
		t.Fatal(err)
	}
	c, err = loadCollection(dir)
	if err != nil {
		t.Fatal(err)
	}
	for _, r := range allRequests(c) {
		t.Logf("loaded request %q folder=%q id=%q", r.Name, r.Folder, r.ID)
	}
	a := newApp([]*collection{c})
	bindTestRoot(t, a, c, ts.URL)

	if rep := a.runSync(c, false, true); rep.hasErrors() {
		t.Fatalf("push: %v", rep.Errors)
	}
	if len(srv.pushes) == 0 {
		t.Fatal("no push reached the server")
	}
	groupIdx, apiIdx := -1, -1
	pos := 0
	for _, push := range srv.pushes {
		for _, op := range push.Ops {
			switch op.Type {
			case "group":
				if groupIdx < 0 {
					groupIdx = pos
				}
			case "api":
				apiIdx = pos
				var p syncing.Payload
				if err := json.Unmarshal(op.Payload, &p); err != nil {
					t.Fatal(err)
				}
				if p.GroupUID != "g-1" {
					t.Errorf("api group_uid = %q, want g-1", p.GroupUID)
				}
			}
			pos++
		}
	}
	if groupIdx < 0 || apiIdx < 0 {
		t.Fatalf("pushes = %+v, want a group and an api", srv.pushes)
	}
	if groupIdx > apiIdx {
		t.Errorf("group pushed at %d after api at %d", groupIdx, apiIdx)
	}
}

// TestSyncOpIDChangesWithContent keeps the server's op_id idempotency from
// swallowing later edits: the same item must get a new op id when its content
// changed, and the same id when a retry sends the same content again.
func TestSyncOpIDChangesWithContent(t *testing.T) {
	t.Setenv("XDG_CONFIG_HOME", t.TempDir())
	srv := &syncServer{t: t}
	ts := httptest.NewServer(srv.handler())
	defer ts.Close()

	c := syncTestCollection(t)
	r := &Request{ID: "a.yml", UID: "req-1", Name: "A", Method: "GET", URL: "/one", Seq: 1}
	if err := saveRequest(c, r); err != nil {
		t.Fatal(err)
	}
	c.Requests = append(c.Requests, r)
	a := newApp([]*collection{c})
	bindTestRoot(t, a, c, ts.URL)

	if rep := a.runSync(c, false, true); rep.hasErrors() {
		t.Fatalf("first push: %v", rep.Errors)
	}
	first := apiOpID(t, srv.pushes[len(srv.pushes)-1])

	r.URL = "/two"
	if err := saveRequest(c, r); err != nil {
		t.Fatal(err)
	}
	if rep := a.runSync(c, false, true); rep.hasErrors() {
		t.Fatalf("second push: %v", rep.Errors)
	}
	second := apiOpID(t, srv.pushes[len(srv.pushes)-1])
	if first == second {
		t.Errorf("op id stayed %q after content changed; the server would treat it as a retry", first)
	}

	// A retry of the same content (binding not advanced) must reuse the id.
	r.URL = "/three"
	if err := saveRequest(c, r); err != nil {
		t.Fatal(err)
	}
	retryID := syncOpID("api", r.UID, syncRequestHash(r))
	if retryID == "" || retryID == second {
		t.Errorf("retry id = %q", retryID)
	}
}

// TestFieldMappingsFileIsNotRequest keeps the project dictionary out of the
// collection tree; it has no info block and used to load as a fake request
// named field_mappings and get pushed to the server.
func TestFieldMappingsFileIsNotRequest(t *testing.T) {
	dir := t.TempDir()
	writeFile(t, filepath.Join(dir, "opencollection.yml"), "opencollection: 1.0.0\ninfo:\n  name: 字典\n")
	if err := saveFieldMappings(dir, []fieldMapping{{UID: "fm-1", Field: "data.id", Type: "string"}}); err != nil {
		t.Fatal(err)
	}
	c, err := loadCollection(dir)
	if err != nil {
		t.Fatal(err)
	}
	for _, r := range allRequests(c) {
		if strings.EqualFold(r.Name, "field_mappings") {
			t.Fatalf("field_mappings.yml loaded as request %q", r.Name)
		}
	}
}

func apiOpID(t *testing.T, req syncing.PushReq) string {
	t.Helper()
	for _, op := range req.Ops {
		if op.Type == "api" {
			return op.OpID
		}
	}
	return ""
}

func writeFile(t *testing.T, path, content string) {
	t.Helper()
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(path, []byte(content), 0o644); err != nil {
		t.Fatal(err)
	}
}
