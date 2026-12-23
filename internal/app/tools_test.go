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

// TestToolsSidebarSwitchesTool clicks a tool in the sidebar list: the row must
// light up and the work area must show that tool's hint.
func TestToolsSidebarSwitchesTool(t *testing.T) {
	a := testApp()
	a.setActivity(activityTools)
	a.activeTool = toolJSON
	tt := ui.NewTester(a.view, 1120, 760)
	tt.Frame()
	if !tt.HasText("格式化、压缩、校验 JSON；空输入时只做校验。") {
		t.Fatalf("JSON hint missing: %q", tt.Texts())
	}
	if err := tt.Click("URL 编解码"); err != nil {
		t.Fatalf("switch tool: %v", err)
	}
	tt.Frame()
	if a.activeTool != toolURL {
		t.Fatalf("activeTool = %q, want url", a.activeTool)
	}
	if !tt.HasText("对 URL 参数值做百分号编码或解码。") {
		t.Errorf("url hint missing after click: %q", tt.Texts())
	}
	if err := tt.Click("SHA-256"); err != nil {
		t.Fatalf("switch to hash: %v", err)
	}
	tt.Frame()
	if a.activeTool != toolHash || !tt.HasText("计算文本的 SHA-256 摘要（小写十六进制）。") {
		t.Errorf("hash not shown: %q / %q", a.activeTool, tt.Texts())
	}
}

// TestToolsActionsShowResult clicks the action buttons: the output pane and
// the status line must follow, not just the plain fields.
func TestToolsActionsShowResult(t *testing.T) {
	a := testApp()
	a.setActivity(activityTools)
	a.activeTool = toolUUID
	tt := ui.NewTester(a.view, 1120, 760)
	tt.Frame()
	if err := tt.Click("生成 UUID"); err != nil {
		t.Fatalf("generate uuid: %v", err)
	}
	tt.Frame()
	out := a.toolOutputText()
	if out == "" || !tt.HasText("已生成 UUID") {
		t.Fatalf("status line missing: %q / %q", out, tt.Texts())
	}
	if !tt.HasText(out) {
		t.Errorf("output pane did not show %q: %q", out, tt.Texts())
	}

	// 清空: the pane must lose the value too.
	if err := tt.Click("清空工具"); err != nil {
		t.Fatalf("clear: %v", err)
	}
	tt.Frame()
	if msg, _ := a.toolStatus(); a.toolOutputText() != "" || msg != "" {
		t.Fatalf("clear left output %q / msg %q", a.toolOutputText(), msg)
	}
}

// TestToolsInputButtonUpdatesPane checks the buttons that write the input
// field (the JSON sample) reach the pane bound to it.
func TestToolsInputButtonUpdatesPane(t *testing.T) {
	a := testApp()
	a.setActivity(activityTools)
	a.activeTool = toolJSON
	tt := ui.NewTester(a.view, 1120, 760)
	tt.Frame()
	if err := tt.Click("粘贴 JSON 示例"); err != nil {
		t.Fatalf("sample: %v", err)
	}
	tt.Frame()
	if !strings.Contains(a.toolInputText(), `"items":[1,2,3]`) {
		t.Fatalf("input = %q", a.toolInputText())
	}
	if !tt.HasText(`{"name":"api-doc","version":"v1","items":[1,2,3]}`) {
		t.Errorf("input pane did not show the sample: %q", tt.Texts())
	}
	if err := tt.Click("格式化 JSON"); err != nil {
		t.Fatalf("format: %v", err)
	}
	tt.Frame()
	if a.toolOutputText() == "" || !tt.HasText("已格式化 JSON") {
		t.Fatalf("format result missing: %q / %q", a.toolOutputText(), tt.Texts())
	}
}

func TestJSONToolActions(t *testing.T) {
	a := testApp()
	a.setActivity(activityTools)
	a.activeTool = toolJSON
	a.setToolInput(`{"b":2,"a":1}`)
	a.formatToolJSON()
	if msg, isErr := a.toolStatus(); !strings.Contains(a.toolOutputText(), "\n  \"a\": 1") || isErr {
		t.Fatalf("format = %q / %q / %v", a.toolOutputText(), msg, isErr)
	}
	a.minifyToolJSON()
	if _, isErr := a.toolStatus(); a.toolOutputText() != `{"b":2,"a":1}` || isErr {
		t.Fatalf("minify = %q / %v", a.toolOutputText(), isErr)
	}
	a.setToolInput(`{`)
	a.validateToolJSON()
	if msg, isErr := a.toolStatus(); !isErr || msg == "" {
		t.Fatalf("invalid validate = %q / %v", msg, isErr)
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
	if msg, isErr := a.toolStatus(); isErr || len(a.toolOutputText()) != randomDefLen {
		t.Fatalf("output = %q / %q / %v", a.toolOutputText(), msg, isErr)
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
	if out := a.toolOutputText(); len(out) != randomDefLen+4 || strings.Trim(out, "0123456789") != "" {
		t.Fatalf("digits output = %q (len %d)", out, len(out))
	}
}
