package main

import (
	"context"
	"net/http"
	"net/http/httptest"
	"testing"
)

func TestRequestRedirectSettings(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch r.URL.Path {
		case "/start":
			http.Redirect(w, r, "/middle", http.StatusFound)
		case "/middle":
			http.Redirect(w, r, "/end", http.StatusFound)
		default:
			w.WriteHeader(http.StatusOK)
		}
	}))
	defer srv.Close()

	no := false
	r := &Request{Method: "GET", URL: srv.URL + "/start", TimeoutSec: 5, FollowRedirects: &no}
	if res := send(context.Background(), r, nil, nil); res.Err != nil || res.Status != http.StatusFound {
		t.Fatalf("no-follow result = %+v", res)
	}
	yes := true
	r = &Request{Method: "GET", URL: srv.URL + "/start", TimeoutSec: 5, FollowRedirects: &yes}
	if res := send(context.Background(), r, nil, nil); res.Err != nil || res.Status != http.StatusOK {
		t.Fatalf("follow result = %+v", res)
	}
	r = &Request{Method: "GET", URL: srv.URL + "/start", TimeoutSec: 5, MaxRedirects: 1}
	if res := send(context.Background(), r, nil, nil); res.Err != nil || res.Status != http.StatusFound {
		t.Fatalf("max redirect result = %+v", res)
	}
}
