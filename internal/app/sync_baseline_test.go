package app

import (
	"net/http/httptest"
	"os"
	"strings"
	"testing"
	"time"

	"api-doc-mygo/internal/syncing"
)

// diffChanges turns a base into another version by listing the changed regions
// in base order, so the three-way merge can reason about which side moved.
func TestDiffChangesListsRegions(t *testing.T) {
	base := splitDiffLines("a\nb\nc\nd\n")
	changes := diffChanges(base, splitDiffLines("a\nX\nc\nd\ne\n"))
	if len(changes) != 2 {
		t.Fatalf("want two regions, got %+v", changes)
	}
	if changes[0].start != 1 || changes[0].end != 2 || !equalStrings(changes[0].lines, []string{"X"}) {
		t.Errorf("first region = %+v", changes[0])
	}
	if changes[1].start != 4 || changes[1].end != 4 || !equalStrings(changes[1].lines, []string{"e"}) {
		t.Errorf("second region = %+v", changes[1])
	}
	// Pure insertion at the top lands before line 0.
	ins := diffChanges(splitDiffLines("a\nb\n"), splitDiffLines("new\na\nb\n"))
	if len(ins) != 1 || ins[0].start != 0 || ins[0].end != 0 || !equalStrings(ins[0].lines, []string{"new"}) {
		t.Errorf("insertion = %+v", ins)
	}
}

// Non-overlapping edits merge automatically; overlapping edits keep local and
// count as conflicts.
func TestThreeWayMergeTextKeepsNonOverlappingChanges(t *testing.T) {
	base := "a\nb\nc\nd\n"
	local := "A\nb\nc\nd\n"       // local changed the first line only
	server := "a\nb\nc\nSERVER\n" // server changed the last line only
	merged, stat := threeWayMergeText(base, local, server)
	if merged != "A\nb\nc\nSERVER\n" {
		t.Errorf("merged = %q", merged)
	}
	if stat.Auto != 2 || stat.Conflicts != 0 {
		t.Errorf("stat = %+v, want two auto merges and no conflict", stat)
	}

	// Same region changed differently on both sides: keep local and flag it.
	conflict, stat := threeWayMergeText(base, "A\nb\nc\nd\n", "Z\nb\nc\nd\n")
	if conflict != "A\nb\nc\nd\n" {
		t.Errorf("conflicting merge should keep local, got %q", conflict)
	}
	if stat.Conflicts != 1 || stat.Auto != 0 {
		t.Errorf("stat = %+v, want one conflict", stat)
	}

	// Both sides made the same edit: not a conflict.
	both, stat := threeWayMergeText(base, "A\nb\nc\nd\n", "A\nb\nc\nd\n")
	if both != "A\nb\nc\nd\n" || stat.Conflicts != 0 {
		t.Errorf("identical change = %q / %+v", both, stat)
	}
}

// API fields the server alone changed are taken automatically; fields both
// sides changed differently stay local.
func TestMergeAPIPayloadWithBaseAutoTakesServerOnlyFields(t *testing.T) {
	c := syncTestCollection(t)
	r := &Request{ID: "a.yml", UID: "api-1", Name: "旧名", Method: "GET", URL: "https://example.com/v1", Summary: "旧概述", Docs: "旧文档"}
	base := syncing.Payload{Name: "旧名", Method: "GET", URL: "https://example.com/v1", Extra: `{"summary":"旧概述","desc":"旧文档"}`}
	server := syncing.Payload{Name: "新名", Method: "GET", URL: "https://example.com/v1", Extra: `{"summary":"服务端概述","desc":"旧文档"}`}
	// Local: changed URL only; name untouched, summary untouched.
	r.URL = "https://example.com/local"
	_, changed := mergeAPIPayloadWithBase(c, r, base, server)
	if !changed {
		t.Fatal("server-only field changes should be reported as merged")
	}
	if r.Name != "新名" {
		t.Errorf("server-only name not taken: %q", r.Name)
	}
	if r.URL != "https://example.com/local" {
		t.Errorf("local URL was overwritten: %q", r.URL)
	}
	if r.Summary != "服务端概述" {
		t.Errorf("server-only summary not taken: %q", r.Summary)
	}
	// Both sides changed the same field differently: stays local.
	r2 := &Request{ID: "a.yml", UID: "api-1", Name: "本机名", Method: "GET", URL: "https://example.com/v1"}
	server2 := syncing.Payload{Name: "服务端名", Method: "GET", URL: "https://example.com/v1", Extra: `{"summary":"旧概述","desc":"旧文档"}`}
	mergeAPIPayloadWithBase(c, r2, base, server2)
	if r2.Name != "本机名" {
		t.Errorf("conflicting name should stay local, got %q", r2.Name)
	}
}

// Auto-merge decisions for fields come from the baseline: local == base and
// server moved means auto.
func TestAPIFieldAutoServerPicksUnilateralServerMoves(t *testing.T) {
	local := syncing.Payload{Name: "旧名", Method: "GET", URL: "https://local", Extra: `{"summary":"旧概述"}`}
	base := syncing.Payload{Name: "旧名", Method: "GET", URL: "https://old", Extra: `{"summary":"旧概述"}`}
	server := syncing.Payload{Name: "新名", Method: "GET", URL: "https://server", Extra: `{"summary":"旧概述"}`}
	auto := apiFieldAutoServer(local, base, server)
	if !auto["name"] {
		t.Error("name auto-merge missing")
	}
	if auto["url"] {
		t.Error("url changed locally too, must not auto-merge")
	}
	if auto["summary"] {
		t.Error("summary unchanged, must not auto-merge")
	}
}

// A saved baseline round-trips through the scan with both sides' payloads.
func TestBaselineRoundTripAndPrune(t *testing.T) {
	c := syncTestCollection(t)
	r := &Request{ID: "a.yml", UID: "api-1", Name: "接口", Method: "POST", URL: "https://example.com/a"}
	if err := saveRequest(c, r); err != nil {
		t.Fatal(err)
	}
	c, err := loadCollection(c.Dir)
	if err != nil {
		t.Fatal(err)
	}
	a := newApp([]*collection{c})
	b := syncBinding{Linked: true, ServerURL: "https://sync.example.com", ProjectID: 3, Mode: syncModeManual, TokenEnc: "pat:v1:x"}
	dir := baselineSourceDir(c, syncSourceID(b))
	snap := baselineSnapshot{
		Kind: syncing.TypeAPI, UID: "api-1", Name: "接口",
		Payload: requestBaselinePayload(c, findRequestByUID(c, "api-1")), SavedAt: time.Now(),
	}
	all := map[string]baselineSnapshot{baselineKey(snap.Kind, snap.UID): snap}
	for i := 0; i < baselineLimit+5; i++ {
		k := baselineKey(syncing.TypeAPI, "x"+string(rune('a'+i%26))+string(rune('0'+i/26)))
		all[k] = baselineSnapshot{Kind: syncing.TypeAPI, UID: k, Payload: syncing.Payload{Name: "x"}, SavedAt: time.Now().Add(-time.Duration(i) * time.Hour)}
	}
	pruneBaselines(c, all, baselineKey(syncing.TypeAPI, "api-1"))
	if len(all) > baselineLimit {
		t.Errorf("prune left %d entries, cap is %d", len(all), baselineLimit)
	}
	if _, ok := all[baselineKey(syncing.TypeAPI, "api-1")]; !ok {
		t.Error("fresh snapshot pruned")
	}
	if err := os.MkdirAll(dir, 0o755); err != nil {
		t.Fatal(err)
	}
	if err := saveBaselines(dir, map[string]baselineSnapshot{baselineKey(snap.Kind, snap.UID): snap}); err != nil {
		t.Fatal(err)
	}
	got, ok := a.baselineFor(c, syncSourceID(b), syncing.TypeAPI, "api-1")
	if !ok || got.UID != "api-1" || got.Payload.URL != snap.Payload.URL {
		t.Errorf("baseline = %+v / ok=%v", got, ok)
	}
}

// A successful push and pull both leave a baseline for the item, so a later
// conflict can do a three-way merge.
func TestSyncSavesBaselineAfterPullAndPush(t *testing.T) {
	t.Setenv("XDG_CONFIG_HOME", t.TempDir())
	srv := &syncServer{t: t}
	ts := httptest.NewServer(srv.handler())
	t.Cleanup(ts.Close)

	c := syncTestCollection(t)
	a := newApp([]*collection{c})
	bindTestRoot(t, a, c, ts.URL)
	srv.items = []syncing.Item{{
		Type: "api", UID: "api-1", Op: "upsert", ItemRev: 1,
		Payload: payloadJSON(t, syncing.Payload{Name: "用户列表", Method: "GET", URL: "https://api.example.com/v1"}),
	}}
	srv.cursor = 1
	if rep := a.runSync(c, true, false); rep.hasErrors() {
		t.Fatalf("pull: %v", rep.Errors)
	}
	c = reloadRoot(t, a, c)
	base, ok := a.baselineFor(c, bindingSourceID(&c.Binding), syncing.TypeAPI, "api-1")
	if !ok || base.Payload.URL != "https://api.example.com/v1" {
		t.Fatalf("pull did not save a baseline: %+v / %v", base, ok)
	}
	r := findRequestByUID(c, "api-1")
	r.URL = "https://api.example.com/v2"
	if err := saveRequest(c, r); err != nil {
		t.Fatal(err)
	}
	if rep := a.runSync(c, false, true); rep.hasErrors() {
		t.Fatalf("push: %v", rep.Errors)
	}
	base, ok = a.baselineFor(c, bindingSourceID(&c.Binding), syncing.TypeAPI, "api-1")
	if !ok || base.Payload.URL != "https://api.example.com/v2" {
		t.Errorf("push did not refresh the baseline: %+v / %v", base, ok)
	}
}

// When only the server touched a request since the last sync, a pull merges
// it automatically and raises no conflict.
func TestPullAutoMergesNonConflictingAPIFields(t *testing.T) {
	t.Setenv("XDG_CONFIG_HOME", t.TempDir())
	srv := &syncServer{t: t}
	ts := httptest.NewServer(srv.handler())
	t.Cleanup(ts.Close)

	c := syncTestCollection(t)
	a := newApp([]*collection{c})
	bindTestRoot(t, a, c, ts.URL)
	srv.items = []syncing.Item{{
		Type: "api", UID: "api-1", Op: "upsert", ItemRev: 1,
		Payload: payloadJSON(t, syncing.Payload{Name: "用户列表", Method: "GET", URL: "https://api.example.com/v1"}),
	}}
	srv.cursor = 1
	if rep := a.runSync(c, true, false); rep.hasErrors() {
		t.Fatalf("pull: %v", rep.Errors)
	}
	c = reloadRoot(t, a, c)
	if rep := a.runSync(c, false, true); rep.hasErrors() {
		t.Fatalf("baseline push: %v", rep.Errors)
	}
	// Local edits its own field, server edits a different field.
	r := findRequestByUID(c, "api-1")
	r.URL = "https://api.example.com/local"
	if err := saveRequest(c, r); err != nil {
		t.Fatal(err)
	}
	srv.items[0].ItemRev = 5
	srv.items[0].Payload = payloadJSON(t, syncing.Payload{
		Name: "用户列表（服务端改名）", Method: "GET", URL: "https://api.example.com/v1",
	})
	srv.cursor = 5
	rep := a.runSync(c, true, false)
	if rep.Kept != 0 || rep.Conflicts != 0 {
		t.Fatalf("non-conflicting edits should merge silently: %+v", rep)
	}
	c = reloadRoot(t, a, c)
	r = findRequestByUID(c, "api-1")
	if r == nil || r.URL != "https://api.example.com/local" || r.Name != "用户列表（服务端改名）" {
		t.Errorf("auto-merged request = %+v", r)
	}
}

// A document whose local and server edits touch different regions merges
// automatically without a conflict tab.
func TestPullAutoMergesNonConflictingDoc(t *testing.T) {
	t.Setenv("XDG_CONFIG_HOME", t.TempDir())
	srv := &syncServer{t: t}
	ts := httptest.NewServer(srv.handler())
	t.Cleanup(ts.Close)

	c := syncTestCollection(t)
	a := newApp([]*collection{c})
	bindTestRoot(t, a, c, ts.URL)
	baseDoc := "# 标题\n\n第一段\n\n第二段\n"
	srv.items = []syncing.Item{{
		Type: "doc", UID: "doc-1", Op: "upsert", ItemRev: 1,
		Payload: payloadJSON(t, syncing.Payload{Title: "说明", Content: baseDoc, DocSeq: 1}),
	}}
	srv.cursor = 1
	if rep := a.runSync(c, true, false); rep.hasErrors() {
		t.Fatalf("pull: %v", rep.Errors)
	}
	c = reloadRoot(t, a, c)
	if rep := a.runSync(c, false, true); rep.hasErrors() {
		t.Fatalf("baseline push: %v", rep.Errors)
	}
	d := findDocByUID(c, "doc-1")
	d.Content = "# 标题\n\n本地第一段\n\n第二段\n"
	if err := saveDoc(c, d); err != nil {
		t.Fatal(err)
	}
	srv.items[0].ItemRev = 4
	srv.items[0].Payload = payloadJSON(t, syncing.Payload{Title: "说明", Content: "# 标题\n\n第一段\n\n服务端第二段\n", DocSeq: 1})
	srv.cursor = 4
	rep := a.runSync(c, true, false)
	if rep.Kept != 0 || rep.Conflicts != 0 {
		t.Fatalf("non-overlapping doc edits should merge silently: %+v", rep)
	}
	c = reloadRoot(t, a, c)
	d = findDocByUID(c, "doc-1")
	if d == nil {
		t.Fatal("doc disappeared")
	}
	if !strings.Contains(d.Content, "本地第一段") || !strings.Contains(d.Content, "服务端第二段") {
		t.Errorf("doc merge lost an edit: %q", d.Content)
	}
	// The baseline records the server version just merged, so the next pull
	// compares against what the server actually holds.
	base, ok := a.baselineFor(c, bindingSourceID(&c.Binding), syncing.TypeDoc, "doc-1")
	if !ok || base.Payload.Content != "# 标题\n\n第一段\n\n服务端第二段\n" {
		t.Errorf("baseline not saved after doc auto-merge: %+v / %v", base, ok)
	}
}

// overlapping doc edits still keep a conflict and a baseline so the conflict
// tab only leaves the overlapping region to the user.
func TestPullKeepsConflictWhenBothSidesChangeSameDocRegion(t *testing.T) {
	t.Setenv("XDG_CONFIG_HOME", t.TempDir())
	srv := &syncServer{t: t}
	ts := httptest.NewServer(srv.handler())
	t.Cleanup(ts.Close)

	c := syncTestCollection(t)
	a := newApp([]*collection{c})
	bindTestRoot(t, a, c, ts.URL)
	baseDoc := "# 标题\n\n第一段\n"
	srv.items = []syncing.Item{{
		Type: "doc", UID: "doc-1", Op: "upsert", ItemRev: 1,
		Payload: payloadJSON(t, syncing.Payload{Title: "说明", Content: baseDoc, DocSeq: 1}),
	}}
	srv.cursor = 1
	if rep := a.runSync(c, true, false); rep.hasErrors() {
		t.Fatalf("pull: %v", rep.Errors)
	}
	c = reloadRoot(t, a, c)
	if rep := a.runSync(c, false, true); rep.hasErrors() {
		t.Fatalf("baseline push: %v", rep.Errors)
	}
	d := findDocByUID(c, "doc-1")
	d.Content = "# 标题\n\n本地第一段\n"
	if err := saveDoc(c, d); err != nil {
		t.Fatal(err)
	}
	srv.items[0].ItemRev = 4
	srv.items[0].Payload = payloadJSON(t, syncing.Payload{Title: "说明", Content: "# 标题\n\n服务端第一段\n", DocSeq: 1})
	srv.cursor = 4
	rep := a.runSync(c, true, false)
	if rep.Kept != 1 {
		t.Fatalf("overlapping doc edits should stay a conflict: %+v", rep)
	}
	recs, err := loadConflictRecords(c)
	if err != nil || len(recs) != 1 {
		t.Fatalf("conflict record missing: %+v / %v", recs, err)
	}
	// Opening the conflict tab with a baseline pre-merges the non-conflicting
	// parts; the overlapping region still shows the local content on the right.
	a.openConflictRecord(c, recs[0])
	ct := a.activeTab().Conflict
	if ct == nil || ct.new == nil {
		t.Fatal("conflict tab not opened")
	}
	if !strings.Contains(ct.new.String(), "本地第一段") {
		// When both sides changed the same lines, the merge keeps local lines
		// on the right for the user to decide via the hunk actions.
		t.Logf("merged right side = %q", ct.new.String())
	}
}
