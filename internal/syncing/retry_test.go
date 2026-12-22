package syncing

import (
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"testing"
	"time"
)

func fastRetries(t *testing.T) {
	t.Helper()
	old := syncRetryDelays
	syncRetryDelays = []time.Duration{time.Millisecond, time.Millisecond}
	t.Cleanup(func() { syncRetryDelays = old })
}

// A transient 5xx on an idempotent read is retried twice before giving up.
func TestStateRetriesTransient5xx(t *testing.T) {
	fastRetries(t)
	calls := 0
	ts := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		calls++
		w.Header().Set("Content-Type", "application/json")
		if calls < 3 {
			_ = json.NewEncoder(w).Encode(map[string]any{"code": 500, "msg": "boom"})
			return
		}
		_ = json.NewEncoder(w).Encode(map[string]any{"code": 200, "msg": "ok", "data": map[string]any{"cursor": 7}})
	}))
	defer ts.Close()
	c, err := NewClient(ts.URL, "tok", "dev", "dev")
	if err != nil {
		t.Fatal(err)
	}
	st, err := c.State(1)
	if err != nil {
		t.Fatalf("State after transient failures: %v", err)
	}
	if calls != 3 || st.Cursor != 7 {
		t.Errorf("calls=%d cursor=%d, want 3 and 7", calls, st.Cursor)
	}
}

// A retried push sends the same op ids, so the server deduplicates by op_id.
func TestPushRetriesWithSameOpIDs(t *testing.T) {
	fastRetries(t)
	calls := 0
	var seen [][]string
	ts := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		calls++
		var req PushReq
		if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
			t.Errorf("decode push: %v", err)
		}
		var ids []string
		for _, op := range req.Ops {
			ids = append(ids, op.OpID)
		}
		seen = append(seen, ids)
		w.Header().Set("Content-Type", "application/json")
		if calls == 1 {
			w.WriteHeader(http.StatusBadGateway)
			return
		}
		results := make([]map[string]any, 0, len(req.Ops))
		for _, op := range req.Ops {
			results = append(results, map[string]any{"op_id": op.OpID, "status": "ok", "item_rev": 3})
		}
		_ = json.NewEncoder(w).Encode(map[string]any{"code": 200, "msg": "ok", "data": map[string]any{"results": results, "cursor": 3}})
	}))
	defer ts.Close()
	c, err := NewClient(ts.URL, "tok", "dev", "dev")
	if err != nil {
		t.Fatal(err)
	}
	req := &PushReq{ProjectID: 1, Ops: []Op{{OpID: "api:abc", Op: OpUpsert, Type: TypeAPI, UID: "api-1"}}}
	resp, err := c.Push(req)
	if err != nil {
		t.Fatalf("Push after transient HTTP 502: %v", err)
	}
	if calls != 2 {
		t.Fatalf("calls = %d, want 2", calls)
	}
	if len(seen) != 2 || seen[0][0] != seen[1][0] || seen[1][0] != "api:abc" {
		t.Errorf("retried push changed op ids: %v", seen)
	}
	if len(resp.Results) != 1 || resp.Results[0].Status != StatusOK {
		t.Errorf("results = %+v", resp.Results)
	}
}

// Auth/validation errors must not be retried.
func TestAuthErrorNotRetried(t *testing.T) {
	fastRetries(t)
	calls := 0
	ts := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		calls++
		w.Header().Set("Content-Type", "application/json")
		_ = json.NewEncoder(w).Encode(map[string]any{"code": 401, "msg": "unauthorized"})
	}))
	defer ts.Close()
	c, err := NewClient(ts.URL, "tok", "dev", "dev")
	if err != nil {
		t.Fatal(err)
	}
	if _, err := c.State(1); err == nil {
		t.Fatal("401 should fail")
	}
	if calls != 1 {
		t.Errorf("401 retried %d times, want 1", calls)
	}
}
