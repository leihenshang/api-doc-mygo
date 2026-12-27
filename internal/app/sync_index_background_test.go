package app

import (
	"net/http/httptest"
	"testing"
)

// startSync builds the uid index as part of the run rather than on the main
// thread. A headless run still finishes it before startSync returns, so the
// index is there for anything that reads it next.
func TestStartSyncBuildsIndexInRun(t *testing.T) {
	t.Setenv("XDG_CONFIG_HOME", t.TempDir())
	srv := &syncServer{t: t}
	ts := httptest.NewServer(srv.handler())
	defer ts.Close()

	c := syncTestCollection(t)
	if _, err := createRequest(c, "", "索引请求"); err != nil {
		t.Fatal(err)
	}
	c, err := loadCollection(c.Dir)
	if err != nil {
		t.Fatal(err)
	}
	a := newAppForTest(t, c)
	bindTestRoot(t, a, c, ts.URL)
	idx, err := a.indexFor(c)
	if err != nil {
		t.Fatal(err)
	}
	if n, _ := idx.Count(); n != 0 {
		t.Fatalf("fresh index has %d entries, want 0", n)
	}

	a.startSync(c, true, false)
	if n, _ := idx.Count(); n < 1 {
		t.Errorf("startSync did not build the index: %d entries", n)
	}
}
