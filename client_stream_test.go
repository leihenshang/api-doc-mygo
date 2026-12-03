package main

import (
	"context"
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"
)

func TestSendWithStreamChunks(t *testing.T) {
	firstSent := make(chan struct{})
	release := make(chan struct{})
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "text/plain")
		_, _ = io.WriteString(w, "first\n")
		if f, ok := w.(http.Flusher); ok {
			f.Flush()
		}
		close(firstSent)
		<-release
		_, _ = io.WriteString(w, "second\n")
	}))
	defer srv.Close()

	r := &Request{Method: "GET", URL: srv.URL, BodyType: "none", TimeoutSec: 5}
	chunks := make(chan string, 4)
	done := make(chan *result, 1)
	go func() {
		done <- sendWithStream(context.Background(), r, nil, nil, func(b []byte) {
			chunks <- string(b)
		})
	}()

	select {
	case <-firstSent:
	case <-time.After(2 * time.Second):
		t.Fatal("server did not send the first chunk")
	}
	select {
	case got := <-chunks:
		if !strings.Contains(got, "first") {
			t.Fatalf("first callback = %q", got)
		}
	case <-time.After(2 * time.Second):
		t.Fatal("first chunk was not delivered before the response ended")
	}
	close(release)
	res := <-done
	if res.Err != nil || res.Status != 200 {
		t.Fatalf("result = %+v", res)
	}
	if !strings.Contains(res.Body, "first") || !strings.Contains(res.Body, "second") {
		t.Errorf("body = %q", res.Body)
	}
}
