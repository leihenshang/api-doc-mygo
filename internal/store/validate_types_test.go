package store

import (
	"strings"
	"testing"

	"api-doc-mygo/internal/model"
)

// 合法取值只有 internal/model 一份清单，写盘校验必须认它里面的每一个值：
// 清单同时喂界面下拉与 MCP schema，校验只要漏一个，界面里能选的值就存不进去。
func TestValidateRequestAcceptsModelTypes(t *testing.T) {
	// 空串是契约里的合法空值（未填写或跟随默认），和清单值分开取值。
	withEmpty := func(values []string) []string { return append([]string{""}, values...) }

	for _, kind := range withEmpty(model.Kinds) {
		for _, method := range withEmpty(model.Methods) {
			for _, bodyType := range withEmpty(model.BodyTypes) {
				for _, authType := range withEmpty(model.AuthTypes) {
					for _, authIn := range withEmpty(model.AuthLocations) {
						r := &Request{Kind: kind, Method: method, BodyType: bodyType, AuthType: authType, AuthIn: authIn}
						if err := ValidateRequestFormat(r); err != nil {
							t.Fatalf("kind=%q method=%q bodyType=%q authType=%q authIn=%q 应合法：%v",
								kind, method, bodyType, authType, authIn, err)
						}
					}
				}
			}
		}
	}
}

// 清单之外的值一律拒绝，且错误信息带上那个值：写盘被拒时要看得出是哪个字段填错了。
func TestValidateRequestRejectsUnknownTypes(t *testing.T) {
	cases := []struct {
		name  string
		build func() *Request
		bad   string
	}{
		{"请求类型", func() *Request { return &Request{Kind: "ftp"} }, "ftp"},
		{"请求方法", func() *Request { return &Request{Kind: "http", Method: "FETCH"} }, "FETCH"},
		{"请求体类型", func() *Request { return &Request{Kind: "http", BodyType: "xml"} }, "xml"},
		{"认证类型", func() *Request { return &Request{Kind: "http", AuthType: "oauth2"} }, "oauth2"},
		{"认证位置", func() *Request { return &Request{Kind: "http", AuthIn: "cookie"} }, "cookie"},
	}
	for _, c := range cases {
		err := ValidateRequestFormat(c.build())
		if err == nil {
			t.Errorf("%s %q 应被拒绝", c.name, c.bad)
			continue
		}
		if !strings.Contains(err.Error(), c.bad) {
			t.Errorf("%s：错误信息 %q 没带上非法值 %q", c.name, err.Error(), c.bad)
		}
	}
}

// 空 kind 按 http 处理：老文件没有 kind 字段，这是它们的正常形态。
func TestValidateRequestEmptyKindIsHTTP(t *testing.T) {
	if err := ValidateRequestFormat(&Request{Method: "GET", BodyType: "json", BodyRaw: `{"a":1}`}); err != nil {
		t.Fatalf("空 kind 应视为 http：%v", err)
	}
}

// gRPC 请求不检查 HTTP 的那几项，所以非法方法不会挡住它；但 kind 本身仍受清单约束。
func TestValidateRequestGRPCSkipsHTTPFields(t *testing.T) {
	r := &Request{Kind: "grpc", Method: "NOT-A-METHOD", BodyType: "not-a-body-type", AuthType: "not-an-auth", AuthIn: "nowhere"}
	if err := ValidateRequestFormat(r); err != nil {
		t.Fatalf("gRPC 请求不该校验 HTTP 字段：%v", err)
	}
}
