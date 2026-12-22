package store

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	"api-doc-mygo/internal/explorer"
)

// A request with an illegal method or body type must not reach the disk.
func TestValidateRequestFormatRejectsBadEnumsAndControlChars(t *testing.T) {
	ok := &Request{Name: "登录", Method: "GET", URL: "https://example.com", Kind: "http", BodyType: "none", AuthType: "none"}
	if err := ValidateRequestFormat(ok); err != nil {
		t.Fatalf("valid request rejected: %v", err)
	}
	cases := []struct {
		name string
		r    *Request
	}{
		{"method", &Request{Name: "x", Method: "FETCH", URL: "/x", Kind: "http"}},
		{"body type", &Request{Name: "x", Method: "POST", URL: "/x", Kind: "http", BodyType: "yaml"}},
		{"auth type", &Request{Name: "x", Method: "GET", URL: "/x", Kind: "http", AuthType: "digest"}},
		{"auth location", &Request{Name: "x", Method: "GET", URL: "/x", Kind: "http", AuthType: "apikey", AuthIn: "cookie"}},
		{"url newline", &Request{Name: "x", Method: "GET", URL: "https://x\nInjected: 1", Kind: "http"}},
		{"header value newline", &Request{Name: "x", Method: "GET", URL: "/x", Kind: "http",
			Headers: []KV{{KV: explorer.KV{Name: "X-Test", Value: "a\r\nX-Evil: 1"}}}}},
		{"null in body", &Request{Name: "x", Method: "POST", URL: "/x", Kind: "http", BodyType: "json", BodyRaw: "{\"a\":\"\x00\"}"}},
		{"bad json", &Request{Name: "x", Method: "POST", URL: "/x", Kind: "http", BodyType: "json", BodyRaw: `{"a":`}},
		{"bad kind", &Request{Name: "x", Method: "GET", URL: "/x", Kind: "ftp"}},
	}
	for _, tc := range cases {
		if err := ValidateRequestFormat(tc.r); err == nil {
			t.Errorf("%s: invalid request was accepted", tc.name)
		}
	}
}

// A valid gRPC request passes; a bad stream mode is rejected.
func TestValidateRequestFormatChecksGRPC(t *testing.T) {
	good := &Request{Name: "g", Kind: "grpc", GRPC: &grpcConfig{Target: "127.0.0.1:50051", Service: "demo.Greeter", Method: "SayHello", Stream: "unary"}}
	if err := ValidateRequestFormat(good); err != nil {
		t.Fatalf("valid gRPC rejected: %v", err)
	}
	bad := &Request{Name: "g", Kind: "grpc", GRPC: &grpcConfig{Target: "127.0.0.1:50051", Service: "demo.Greeter", Method: "SayHello", Stream: "duplex"}}
	if err := ValidateRequestFormat(bad); err == nil {
		t.Error("invalid gRPC stream type accepted")
	}
}

// Document format checks reject names with path separators and bodies with NUL.
func TestValidateDocFormat(t *testing.T) {
	if err := ValidateDocFormat(&mdDoc{Name: "说明", ID: "doc-1", Path: "说明.md", Content: "# 正文\n"}); err != nil {
		t.Fatalf("valid doc rejected: %v", err)
	}
	for _, d := range []*mdDoc{
		{Name: "a/b", ID: "d", Path: "a.md"},
		{Name: "说明", ID: "d", Path: "说明.md", Content: "bad\x00body"},
		{Name: "说明", ID: "d", Path: "说明.md", Seq: -1},
	} {
		if err := ValidateDocFormat(d); err == nil {
			t.Errorf("invalid doc accepted: %+v", d)
		}
	}
}

// The frontmatter writer quotes values that would otherwise corrupt the YAML
// header (a colon-space title or a leading dash), and LoadDocFile reads them
// back unchanged.
func TestSaveDocQuotesUnsafeFrontmatterName(t *testing.T) {
	dir := t.TempDir()
	if err := os.WriteFile(filepath.Join(dir, "opencollection.yml"), []byte("info:\n  name: 文档测试\nopencollection: 1.0.0\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	c, err := LoadCollection(dir)
	if err != nil {
		t.Fatal(err)
	}
	d := &mdDoc{ID: "doc-x", UID: "doc-x", Name: "标题: 含冒号", Path: "标题.md", Content: "# 正文\n"}
	if err := SaveDoc(c, d); err != nil {
		t.Fatalf("save: %v", err)
	}
	svc, err := os.ReadFile(filepath.Join(dir, "标题.md"))
	if err != nil {
		t.Fatal(err)
	}
	head, _, ok := SplitFrontmatter(string(svc))
	if !ok {
		t.Fatalf("frontmatter not recognized: %q", svc)
	}
	if strings.Contains(head, "\nname: 标题:") {
		t.Errorf("unsafe name was written raw:\n%s", head)
	}
	reloaded := LoadDocFile(filepath.Join(dir, "标题.md"), "", dir)
	if reloaded == nil || reloaded.Name != "标题: 含冒号" || reloaded.Content != "# 正文\n" {
		t.Errorf("reloaded doc = %+v", reloaded)
	}
}
