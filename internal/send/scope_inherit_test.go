package Send

import (
	"context"
	"testing"
)

// Inherited scope params merge with the request's own (request wins by name),
// and inherited headers still apply beneath the request's.
func TestInheritedScopeParamsAndHeaders(t *testing.T) {
	srv, got := echoServer(t)
	defer srv.Close()

	r := &Request{
		Method: "GET", URL: srv.URL + "/x", TimeoutSec: 5,
		DefaultParams:  []KV{{Name: "page", Value: "1", Enabled: true}, {Name: "size", Value: "10", Enabled: true}},
		Params:         []KV{{Name: "page", Value: "2", Enabled: true}},
		DefaultHeaders: []KV{{Name: "X-Scope", Value: "yes", Enabled: true}},
		Headers:        []KV{{Name: "X-Own", Value: "1", Enabled: true}},
	}
	res := Send(context.Background(), r, nil, srv.Client())
	if res.Err != nil {
		t.Fatalf("send: %v", res.Err)
	}
	// Request's page=2 wins; inherited size=10 remains.
	if got.Query.Get("page") != "2" {
		t.Errorf("page = %q, want 2 (request overrides inherited)", got.Query.Get("page"))
	}
	if got.Query.Get("size") != "10" {
		t.Errorf("size = %q, want 10 (inherited param kept)", got.Query.Get("size"))
	}
	if got.Header.Get("X-Scope") != "yes" {
		t.Errorf("inherited header missing: %v", got.Header)
	}
	if got.Header.Get("X-Own") != "1" {
		t.Errorf("own header missing: %v", got.Header)
	}
}

// An inherited pre-script runs before the request's own, so a variable it sets
// is visible to the request's script and to the URL.
func TestInheritedPreScriptRuns(t *testing.T) {
	srv, got := echoServer(t)
	defer srv.Close()

	r := &Request{
		Method: "GET", URL: srv.URL + "/x?token={{scopeToken}}", TimeoutSec: 5,
		DefaultScriptPre: "bru.setVar('scopeToken', 'from-scope')",
	}
	res := Send(context.Background(), r, nil, srv.Client())
	if res.Err != nil {
		t.Fatalf("send: %v", res.Err)
	}
	if got.Query.Get("token") != "from-scope" {
		t.Errorf("token = %q, want from-scope (inherited pre-script)", got.Query.Get("token"))
	}
}
