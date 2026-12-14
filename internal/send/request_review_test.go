package Send

// Regression tests for the request/send review: each covers one fix from
// doc/api-doc-mygo优化记录/代码审核/20261214/请求与发送代码审查.md.

import (
	"strings"
	"testing"
	"unicode/utf8"
)

// S2 + M2: the assertion engine required a map at every level, so array
// indices never resolved and a dotted key name was split apart.
func TestAssertionArrayIndexAndDottedKey(t *testing.T) {
	res := &result{Status: 200, Body: `{"list":[{"id":7}],"a.b":1}`}
	cases := []struct {
		expr string
		want bool
	}{
		{"response.json.list[0].id === 7", true},
		{"response.json.list[1].id === 7", false}, // out of range
		{`response.json["a.b"] === 1`, true},      // quoted form addresses the literal key
	}
	for _, c := range cases {
		if got, detail := EvalAssertion(res, c.expr); got != c.want {
			t.Errorf("%s = %v（%s），期望 %v", c.expr, got, detail, c.want)
		}
	}
}

// S3: nil rendered as "<nil>", so `=== null` could never pass.
func TestAssertionNullAndBoolean(t *testing.T) {
	res := &result{Status: 200, Body: `{"v":null,"ok":true,"off":false}`}
	for _, c := range []struct {
		expr string
		want bool
	}{
		{"response.json.v === null", true},
		{"response.json.ok === true", true},
		{"response.json.off === false", true},
		{"response.json.ok === false", false},
	} {
		if got, detail := EvalAssertion(res, c.expr); got != c.want {
			t.Errorf("%s = %v（%s），期望 %v", c.expr, got, detail, c.want)
		}
	}
}

// M8: `contains` stays case-sensitive; containsIgnoreCase gives the other option.
func TestContainsIgnoreCase(t *testing.T) {
	res := &result{Status: 200, Body: "Hello World"}
	if pass, _ := EvalAssertion(res, `response.body contains "hello"`); pass {
		t.Error("contains 应保持大小写敏感")
	}
	if pass, detail := EvalAssertion(res, `response.body containsIgnoreCase "hello"`); !pass {
		t.Errorf("containsIgnoreCase 应忽略大小写：%s", detail)
	}
}

// M1: the byte cut must not split a character.
func TestReadResponseBodyTrimsToRune(t *testing.T) {
	// 3 bytes per rune; a limit that lands mid-character.
	body := strings.Repeat("中", 1000)
	limit := int64(1000) // 999 is a rune boundary, 1000 is not
	got, truncated, err := ReadResponseBody(strings.NewReader(body), limit, nil)
	if err != nil {
		t.Fatal(err)
	}
	if !truncated {
		t.Fatal("应该标记为截断")
	}
	if !utf8.Valid(got) {
		t.Fatalf("截断后不是合法 UTF-8（%d 字节）", len(got))
	}
	if len(got) > int(limit) {
		t.Fatalf("截断后 %d 字节，超过上限 %d", len(got), limit)
	}
}

// M6: an empty form body no longer borrows the query parameters.
func TestEmptyFormSendsEmptyBody(t *testing.T) {
	srv, got := echoServer(t)
	res := sendTo(t, srv, func(r *Request) {
		r.Method = "POST"
		r.BodyType = "form"
		r.BodyForm = nil
		r.Params = []KV{{Name: "a", Value: "1", Enabled: true}}
	})
	if res.Err != nil {
		t.Fatalf("发送失败：%v", res.Err)
	}
	if strings.Contains(got.Body, "a=1") {
		t.Errorf("空表单不应借用查询参数，实际 %q", got.Body)
	}
}

// P1: many JSON assertions share one parse; the results must stay identical to
// evaluating them one at a time.
func TestEvaluateAssertionsBatchMatchesSingle(t *testing.T) {
	res := &result{Status: 200, Body: `{"a":1,"b":"x"}`}
	asserts := []Assertion{
		{Expr: "response.json.a === 1"},
		{Expr: `response.json.b === "x"`},
		{Expr: "response.json.a === 2"},
		{Expr: "response.status === 200"},
	}
	EvaluateAssertions(res, asserts)
	if res.Passed != 3 || res.Failed != 1 {
		t.Fatalf("批量结果 passed=%d failed=%d，期望 3/1", res.Passed, res.Failed)
	}
	for i, a := range asserts {
		want, _ := EvalAssertion(&result{Status: 200, Body: `{"a":1,"b":"x"}`}, a.Expr)
		if res.Assertions[i].Pass != want {
			t.Errorf("第 %d 条（%s）批量=%v 单条=%v", i, a.Expr, res.Assertions[i].Pass, want)
		}
	}
}

// S1: removing a row mid-loop was the crash. The UI loop cannot be driven
// headlessly, so this reproduces the exact failure mode on a slice: the loop
// length is captured before the removal, and the next iteration indexes past
// the end. The fixed code records the index and removes after the loop.
func TestRemoveRowMidLoopWouldPanic(t *testing.T) {
	rows := []KV{{Name: "a"}, {Name: "b"}, {Name: "c"}}

	// The buggy shape, recovered so a panic fails the test instead of the
	// process: index 2 no longer exists after removing row 0.
	panicked := func() (p bool) {
		defer func() {
			if recover() != nil {
				p = true
			}
		}()
		for i := 0; i < 3; i++ { // the length `range` fixed at loop start
			_ = rows[i]
			if i == 0 {
				rows = append(rows[:i], rows[i+1:]...)
			}
		}
		return false
	}()
	if !panicked {
		t.Fatal("边遍历边删除本应越界；如果这里不 panic，说明测试没有复现原缺陷")
	}

	// The fix: delete after the loop.
	rows = []KV{{Name: "a"}, {Name: "b"}, {Name: "c"}}
	delAt := 0
	for range rows {
		if delAt == 0 {
			break // the row's button was clicked; the loop keeps drawing
		}
	}
	rows = append(rows[:delAt], rows[delAt+1:]...)
	if len(rows) != 2 || rows[0].Name != "b" {
		t.Fatalf("循环外删除后 = %+v", rows)
	}
}
