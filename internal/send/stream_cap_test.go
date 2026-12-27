package Send

import (
	"fmt"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
)

// A never-ending SSE stream stops at the shared response byte cap instead of
// growing the body forever, and the cutoff is not reported as a failure.
func TestSSEBodyIsCapped(t *testing.T) {
	old := MaxResponseBytes
	MaxResponseBytes = 64
	t.Cleanup(func() { MaxResponseBytes = old })

	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "text/event-stream")
		for i := 0; i < 500; i++ {
			if _, err := fmt.Fprintf(w, "data: %s\n\n", strings.Repeat("x", 20)); err != nil {
				return
			}
		}
	}))
	defer srv.Close()

	res := SendSSE(t.Context(), &Request{Method: "GET", URL: srv.URL}, nil, srv.Client(), nil)
	if res.Err != nil {
		t.Fatalf("截断不应成为请求错误：%v", res.Err)
	}
	if !res.Truncated {
		t.Fatal("超过上限应标记 Truncated")
	}
	if len(res.Body) == 0 || len(res.Body) > 64 {
		t.Errorf("body 长度 = %d，应在 1..64 之间", len(res.Body))
	}
	if res.Size != len(res.Body) {
		t.Errorf("Size = %d，与 body 长度 %d 不一致", res.Size, len(res.Body))
	}
}
