package app

import (
	sendpkg "api-doc-mygo/internal/send"

	"context"
	"encoding/base64"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
)

func TestResponseConnectionAndTruncation(t *testing.T) {
	srv := httptest.NewTLSServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "text/plain")
		_, _ = w.Write([]byte(strings.Repeat("x", 1<<20+64)))
	}))
	defer srv.Close()

	r := &Request{Method: "GET", URL: srv.URL, TimeoutSec: 5}
	res := send(context.Background(), r, nil, srv.Client())
	if res.Err != nil {
		t.Fatal(res.Err)
	}
	if res.Proto == "" || res.Host == "" {
		t.Fatalf("connection metadata missing: %+v", res)
	}
	if res.TLS == "" {
		t.Error("TLS version missing for https response")
	}
	// Default cap is 10 MiB, so 1 MiB+64 arrives whole.
	if res.Truncated || res.Size != 1<<20+64 {
		t.Fatalf("truncation = %v size=%d", res.Truncated, res.Size)
	}
	if !strings.Contains(res.Connection(), res.Host) {
		t.Errorf("connection = %q", res.Connection())
	}
}

// The cap follows settings (maxResponseMiB) and still truncates at its floor.
func TestResponseTruncatesAtConfiguredCap(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "text/plain")
		_, _ = w.Write([]byte(strings.Repeat("y", 1<<20+64)))
	}))
	defer srv.Close()

	old := sendpkg.MaxResponseBytes
	setMaxResponseMiB(1)
	t.Cleanup(func() { sendpkg.MaxResponseBytes = old })

	res := send(context.Background(), &Request{Method: "GET", URL: srv.URL, TimeoutSec: 5}, nil, srv.Client())
	if res.Err != nil {
		t.Fatal(res.Err)
	}
	if !res.Truncated || res.Size != 1<<20 {
		t.Fatalf("truncation = %v size=%d, want true and %d", res.Truncated, res.Size, 1<<20)
	}
}

// Binary bodies keep their bytes for saving and are shown as base64.
func TestBinaryResponseKeepsRawBytes(t *testing.T) {
	payload := []byte{0x00, 0x01, 0x02, 0xff, 0xfe, 0x00}
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/octet-stream")
		_, _ = w.Write(payload)
	}))
	defer srv.Close()

	res := send(context.Background(), &Request{Method: "GET", URL: srv.URL, TimeoutSec: 5}, nil, srv.Client())
	if res.Err != nil {
		t.Fatal(res.Err)
	}
	if !res.Binary {
		t.Fatal("octet-stream response should be marked binary")
	}
	if string(res.Raw) != string(payload) {
		t.Errorf("raw bytes = %v, want %v", res.Raw, payload)
	}
	if res.Body == string(payload) {
		t.Error("body should be base64 for display, not raw bytes")
	}
	if decoded, err := base64.StdEncoding.DecodeString(res.Body); err != nil || string(decoded) != string(payload) {
		t.Errorf("base64 body = %q (err %v)", res.Body, err)
	}
}

func TestResponseFileDetection(t *testing.T) {
	res := &result{ContentType: "application/octet-stream", Headers: []KV{{Name: "Content-Disposition", Value: `attachment; filename="a.bin"`}}}
	if !responseLooksBinary(res) {
		t.Error("octet-stream should be a file response")
	}
	if got := responseFilename(res); got != "a.bin" {
		t.Errorf("filename = %q", got)
	}
	if responseLooksBinary(&result{ContentType: "application/json"}) {
		t.Error("json should not be a file response")
	}
}

func TestResponseStaysWithItsTab(t *testing.T) {
	a := testApp()
	first := a.collections[0].Requests[0]
	second := &Request{ID: "second.yml", Name: "second", Method: "GET", URL: "http://example.test"}
	a.openRequest(first)
	t1 := a.activeTab()
	t1.Res = &result{Status: 200, StatusText: "OK", Body: "first"}
	a.openRequest(second)
	t2 := a.activeTab()
	if t2.Res != nil {
		t.Fatal("new tab inherited another tab's response")
	}
	a.active = 0
	if a.activeTab().Res == nil || a.activeTab().Res.Body != "first" {
		t.Fatal("first tab lost its response")
	}
}
