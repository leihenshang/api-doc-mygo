package app

import (
	"regexp"
	"strings"
	"testing"

	"github.com/egoist/mygo/ui"
)

func TestLocalToolConversions(t *testing.T) {
	out, err := minifyJSON(`{ "b": 2, "a": [1, 2] }`)
	if err != nil || out != `{"b":2,"a":[1,2]}` {
		t.Fatalf("minify = %q, %v", out, err)
	}
	if _, err := minifyJSON(`{`); err == nil {
		t.Fatal("invalid JSON accepted")
	}
	if err := validateJSON(`{"ok":true}`); err != nil {
		t.Fatal(err)
	}

	if got := encodeURL("a b/c"); got != "a+b%2Fc" {
		t.Errorf("url encode = %q", got)
	}
	if got, err := decodeURL("a+b%2Fc"); err != nil || got != "a b/c" {
		t.Errorf("url decode = %q, %v", got, err)
	}
	if got := encodeBase64("hello"); got != "aGVsbG8=" {
		t.Errorf("base64 encode = %q", got)
	}
	if got, err := decodeBase64("aGVsbG8"); err != nil || got != "hello" {
		t.Errorf("unpadded base64 decode = %q, %v", got, err)
	}
	if _, err := decodeBase64("!!!"); err == nil {
		t.Fatal("invalid base64 accepted")
	}

	if got, err := convertTimestamp("0"); err != nil || !strings.Contains(got, "Unix 秒：0") {
		t.Errorf("unix seconds = %q, %v", got, err)
	}
	if got, err := convertTimestamp("1735689600000"); err != nil || !strings.Contains(got, "2025-01-01") {
		t.Errorf("unix millis = %q, %v", got, err)
	}
	if got, err := convertTimestamp("2025-01-01T00:00:00+08:00"); err != nil || !strings.Contains(got, "Unix 毫秒：1735660800000") {
		t.Errorf("rfc3339 = %q, %v", got, err)
	}
	if _, err := convertTimestamp("yesterday"); err == nil {
		t.Fatal("invalid time accepted")
	}

	uuid, err := newUUID()
	if err != nil || !regexp.MustCompile(`^[0-9a-f]{8}-[0-9a-f]{4}-4[0-9a-f]{3}-[89ab][0-9a-f]{3}-[0-9a-f]{12}$`).MatchString(uuid) {
		t.Errorf("uuid = %q, %v", uuid, err)
	}
	if got := sha256Hex("hello"); got != "2cf24dba5fb0a30e26e83b2ac5b9e29e1b161e5c1fa7425e73043362938b9824" {
		t.Errorf("sha256 = %q", got)
	}
}

func TestActivityBarSwitchesToolsAndCollection(t *testing.T) {
	a := testApp()
	tt := ui.NewTester(a.view, 1120, 760)
	tt.Frame()
	if a.activity != activityCollection {
		t.Fatalf("activity = %d", a.activity)
	}
	if err := tt.Click("工具"); err != nil {
		t.Fatalf("open tools: %v", err)
	}
	tt.Frame()
	if a.activity != activityTools || a.activeTool != toolJSON {
		t.Fatalf("tools state = %d / %q", a.activity, a.activeTool)
	}
	for _, want := range []string{"JSON 格式化", "URL 编解码", "Base64", "时间戳", "UUID", "SHA-256", "工具输入"} {
		if !tt.HasText(want) {
			t.Errorf("tools page missing %q", want)
		}
	}
	if err := tt.Click("集合"); err != nil {
		t.Fatal(err)
	}
	tt.Frame()
	if a.activity != activityCollection {
		t.Errorf("did not return to collection: %d", a.activity)
	}
}

func TestJSONToolActions(t *testing.T) {
	a := testApp()
	a.activity = activityTools
	a.activeTool = toolJSON
	a.toolInput = `{"b":2,"a":1}`
	a.formatToolJSON()
	if !strings.Contains(a.toolOutput, "\n  \"a\": 1") || a.toolErr {
		t.Fatalf("format = %q / %v", a.toolOutput, a.toolErr)
	}
	a.minifyToolJSON()
	if a.toolOutput != `{"b":2,"a":1}` || a.toolErr {
		t.Fatalf("minify = %q / %v", a.toolOutput, a.toolErr)
	}
	a.toolInput = `{`
	a.validateToolJSON()
	if !a.toolErr || a.toolMsg == "" {
		t.Fatalf("invalid validate = %q / %v", a.toolMsg, a.toolErr)
	}
}
