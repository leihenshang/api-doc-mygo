package app

import (
	"encoding/json"
	"net/http/httptest"
	"testing"

	"api-doc-mygo/internal/syncing"
)

func TestSyncExamplesPushPullAndDelete(t *testing.T) {
	t.Setenv("XDG_CONFIG_HOME", t.TempDir())
	srv := &syncServer{t: t}
	ts := httptest.NewServer(srv.handler())
	defer ts.Close()

	c := newImportCollection(t)
	created, err := createRequest(c, "", "List")
	if err != nil {
		t.Fatal(err)
	}
	c, err = loadCollection(c.Dir)
	if err != nil {
		t.Fatal(err)
	}
	r := findRequestByUID(c, created.UID)
	if r == nil {
		t.Fatal("created request not reloaded")
	}
	if _, err := saveResponseExample(c, r, "成功", "正常", &result{Status: 200, Body: `{"ok":true}`, ContentType: "application/json"}); err != nil {
		t.Fatal(err)
	}
	if _, err := saveResponseExample(c, r, "失败", "", &result{Status: 500, Body: `{"error":true}`, ContentType: "application/json"}); err != nil {
		t.Fatal(err)
	}
	examples := loadResponseExamples(c, r)
	examples[0].Seq = 7
	if err := writeResponseExample(c, r, examples[0]); err != nil {
		t.Fatal(err)
	}
	a := newApp([]*collection{c})
	bindTestRoot(t, a, c, ts.URL)

	if rep := a.runSync(c, false, true); rep.hasErrors() {
		t.Fatalf("push: %v", rep.Errors)
	}
	var exampleOps []syncing.Op
	for _, push := range srv.pushes {
		for _, op := range push.Ops {
			if op.Type == "example" {
				exampleOps = append(exampleOps, op)
			}
		}
	}
	if len(exampleOps) != 2 {
		t.Fatalf("example ops = %+v", exampleOps)
	}
	var sawSeq bool
	for _, op := range exampleOps {
		var p syncing.Payload
		if err := json.Unmarshal(op.Payload, &p); err != nil {
			t.Fatal(err)
		}
		if p.APIUID != r.UID || p.Sample == "" || p.Name == "" || p.Status == 0 {
			t.Errorf("example payload = %+v", p)
		}
		if p.Seq == 7 {
			sawSeq = true
		}
	}
	if !sawSeq {
		t.Errorf("example push lost seq: %+v", exampleOps)
	}

	// Removing a local example pushes a delete instead of leaving it on the
	// server forever.
	local := loadResponseExamples(c, r)
	if err := a.deleteResponseExampleForSync(c, r, local[0].UID); err != nil {
		t.Fatal(err)
	}
	if rep := a.runSync(c, false, true); rep.hasErrors() {
		t.Fatalf("push delete: %v", rep.Errors)
	}
	deleted := false
	for _, push := range srv.pushes {
		for _, op := range push.Ops {
			if op.Type == "example" && op.Op == "delete" && op.UID == local[0].UID {
				deleted = true
			}
		}
	}
	if !deleted {
		t.Error("local example deletion was not pushed")
	}

	remoteUID := "ex-remote"
	srv.cursor++
	srv.items = append(srv.items, syncing.Item{
		Type: "example", UID: remoteUID, Op: "upsert", ItemRev: srv.cursor,
		Payload: payloadJSON(t, syncing.Payload{APIUID: r.UID, Name: "远端示例", Sample: `{"remote":true}`, Status: 201, ContentType: "application/json", Seq: 9}),
	})
	if rep := a.runSync(c, true, false); rep.hasErrors() {
		t.Fatalf("pull: %v", rep.Errors)
	}
	found := findResponseExample(c, r, remoteUID)
	if found == nil || found.Name != "远端示例" || found.Status != 201 || found.Body != `{"remote":true}` || found.Seq != 9 {
		t.Fatalf("pulled example = %+v", found)
	}

	srv.cursor++
	srv.items = append(srv.items, syncing.Item{Type: "example", UID: remoteUID, Op: "delete", ItemRev: srv.cursor})
	if rep := a.runSync(c, true, false); rep.hasErrors() {
		t.Fatalf("pull delete: %v", rep.Errors)
	}
	if findResponseExample(c, r, remoteUID) != nil {
		t.Error("remote example was not deleted")
	}
}
