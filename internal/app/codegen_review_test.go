package app

// Regression tests for cURL generation and parsing:
// doc/api-doc-mygo优化记录/代码审核/20261214/导入导出代码审查.md (M1, M8).

import (
	"strings"
	"testing"
)

// M1: the generated command must carry the parameters, the auth and a form body.
func TestCURLCommandIncludesParamsAuthAndForm(t *testing.T) {
	r := &Request{
		Method: "GET", URL: "https://api.test/users",
		Params:   []KV{{Name: "page", Value: "2", Enabled: true}},
		Headers:  []KV{{Name: "X-A", Value: "1", Enabled: true}},
		AuthType: "bearer", AuthToken: "tok",
	}
	got := cURLCommand(r)
	if !strings.Contains(got, "page=2") {
		t.Errorf("参数丢了：%s", got)
	}
	if !strings.Contains(got, "Authorization: Bearer tok") {
		t.Errorf("认证丢了：%s", got)
	}

	form := &Request{
		Method: "POST", URL: "https://api.test/f", BodyType: "form",
		BodyForm: []KV{{Name: "a", Value: "1", Enabled: true}},
	}
	if g := cURLCommand(form); !strings.Contains(g, "--data-urlencode") || !strings.Contains(g, "a=1") {
		t.Errorf("form 体丢了：%s", g)
	}

	basic := &Request{Method: "GET", URL: "https://x", AuthType: "basic", AuthUser: "u", AuthPass: "p"}
	if g := cURLCommand(basic); !strings.Contains(g, "-u") || !strings.Contains(g, "u:p") {
		t.Errorf("basic 认证丢了：%s", g)
	}
}

// M8: the common flags a real curl command carries must not be swallowed.
func TestCURLImportCommonFlags(t *testing.T) {
	r, err := parseCurlImport(`curl 'https://api.test/x' -b 'sid=1' --data-urlencode 'a=b' -k`)
	if err != nil || r == nil {
		t.Fatalf("解析失败: %v", err)
	}
	foundCookie := false
	for _, h := range r.Headers {
		if h.Name == "Cookie" && h.Value == "sid=1" {
			foundCookie = true
		}
	}
	if !foundCookie {
		t.Errorf("-b 没转成 Cookie 头：%+v", r.Headers)
	}
	if r.BodyType != "form" || len(r.BodyForm) != 1 || r.BodyForm[0].Name != "a" {
		t.Errorf("--data-urlencode 没转成表单：type=%q form=%+v", r.BodyType, r.BodyForm)
	}
	if r.InsecureSSL == nil || !*r.InsecureSSL {
		t.Error("-k 没映射到 InsecureSSL")
	}
}
