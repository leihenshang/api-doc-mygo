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
	for _, want := range []string{"JSON 格式化", "URL 编解码", "Base64", "时间戳", "UUID", "SHA-256", "随机生成", "工具输入"} {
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
	a.setActivity(activityTools)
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

func TestRandomToolGeneratesByKindAndLength(t *testing.T) {
	digits, err := randomString(randomDigits, 32)
	if err != nil || len(digits) != 32 || strings.Trim(digits, "0123456789") != "" {
		t.Fatalf("digits = %q, %v", digits, err)
	}
	lower, _ := randomString(randomLower, 24)
	if len(lower) != 24 || strings.Trim(lower, "abcdefghijklmnopqrstuvwxyz") != "" {
		t.Errorf("lower = %q", lower)
	}
	upper, _ := randomString(randomUpper, 24)
	if len(upper) != 24 || strings.Trim(upper, "ABCDEFGHIJKLMNOPQRSTUVWXYZ") != "" {
		t.Errorf("upper = %q", upper)
	}
	letters, _ := randomString(randomLower+randomUpper, 24)
	if len(letters) != 24 || strings.ContainsAny(letters, "0123456789") {
		t.Errorf("letters = %q", letters)
	}
	hex, _ := randomString(randomHex, 24)
	if len(hex) != 24 || strings.Trim(hex, "0123456789abcdef") != "" {
		t.Errorf("hex = %q", hex)
	}
	mixed, _ := randomString(randomDigits+randomLower+randomUpper, 64)
	if len(mixed) != 64 || strings.Trim(mixed, randomDigits+randomLower+randomUpper) != "" {
		t.Fatalf("mixed = %q", mixed)
	}
	for i := 0; i < 20; i++ {
		v, err := generateRandomValue(randomTool{Kind: randomKindMixed, Len: 20})
		if err != nil || len(v) != 20 {
			t.Fatalf("generate %d = %q, %v", i, v, err)
		}
	}
	if _, err := randomString(randomDigits, 0); err == nil {
		t.Error("length 0 accepted")
	}
	if _, err := randomString(randomDigits, randomMaxLen+1); err == nil {
		t.Error("length over cap accepted")
	}
}

func TestRandomToolUI(t *testing.T) {
	a := testApp()
	a.setActivity(activityTools)
	a.activeTool = toolRandom
	tt := ui.NewTester(a.view, 1120, 760)
	tt.Frame()
	for _, want := range []string{"随机生成", "类型", "长度", "生成", "随机字符类型", "随机长度"} {
		if !tt.HasText(want) {
			t.Errorf("random tool missing %q: %q", want, tt.Texts())
		}
	}
	if err := tt.Click("生成随机值"); err != nil {
		t.Fatalf("generate: %v", err)
	}
	tt.Frame()
	if a.toolErr || len(a.toolOutput) != randomDefLen {
		t.Fatalf("output = %q / %q / %v", a.toolOutput, a.toolMsg, a.toolErr)
	}
	// 选类型并改长度：下拉点开选「数字」，步进器加 4。
	clickSelect(t, tt, "随机字符类型")
	tt.Frame()
	if err := tt.Click("数字"); err != nil {
		t.Fatalf("pick digits: %v", err)
	}
	tt.Frame()
	if a.randomTool.Kind != randomKindDigits {
		t.Fatalf("kind = %d, want digits", a.randomTool.Kind)
	}
	for i := 0; i < 4; i++ {
		if err := tt.Click("增加"); err != nil {
			t.Fatalf("increase %d: %v", i, err)
		}
		tt.Frame()
	}
	if err := tt.Click("生成随机值"); err != nil {
		t.Fatalf("generate again: %v", err)
	}
	tt.Frame()
	if len(a.toolOutput) != randomDefLen+4 || strings.Trim(a.toolOutput, "0123456789") != "" {
		t.Fatalf("digits output = %q (len %d)", a.toolOutput, len(a.toolOutput))
	}
}
