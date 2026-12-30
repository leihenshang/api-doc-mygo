package Send

// 断言求值：状态、JSON 路径、包含比较与数值比较。

import (
	"encoding/json"
	"fmt"
	"sort"
	"strconv"
	"strings"
	"time"

	"api-doc-mygo/internal/i18n"
	"api-doc-mygo/internal/scripts"
)

// EvaluateAssertions understands the expressions used by the demo
// collection: `response.status === 200`, `response.json.token != ""`,
// `response.body contains "x"` and `response.text contains "x"`.
func EvaluateAssertions(res *result, asserts []Assertion) {
	// Parse the response once for the whole set. Each JSON assertion used to
	// unmarshal the same body again — ten assertions meant ten parses of a body
	// that can be megabytes.
	var doc map[string]any
	var docErr error
	parsed := false
	for _, a := range asserts {
		var pass bool
		var detail string
		if strings.HasPrefix(strings.TrimSpace(a.Expr), "response.json.") {
			if !parsed {
				docErr = json.Unmarshal([]byte(res.Body), &doc)
				parsed = true
			}
			pass, detail = jsonAssertionWith(doc, docErr, strings.TrimPrefix(strings.TrimSpace(a.Expr), "response.json."))
		} else {
			pass, detail = EvalAssertion(res, a.Expr)
		}
		name := a.Name
		if name == "" {
			name = a.Expr
		}
		res.Assertions = append(res.Assertions, AssertionOutcome{
			Name: name, Expr: a.Expr, Detail: detail, Pass: pass,
		})
		if pass {
			res.Passed++
		} else {
			res.Failed++
			if len(res.Failures) < 5 {
				res.Failures = append(res.Failures, name+"："+detail)
			}
		}
	}
}

func EvalAssertion(res *result, expr string) (bool, string) {
	expr = strings.TrimSpace(expr)
	if expr == "" {
		return false, i18n.T("表达式为空")
	}
	if res.Err != nil {
		return false, res.Err.Error()
	}
	switch {
	case strings.HasPrefix(expr, "response.status"):
		return CompareNumbers(float64(res.Status), strings.TrimSpace(strings.TrimPrefix(expr, "response.status")))
	// Check the longer form first: "containsIgnoreCase" also starts with
	// "contains", so the plain branch would swallow it and compare the literal
	// "IgnoreCase …" text.
	case strings.HasPrefix(expr, "response.body containsIgnoreCase"),
		strings.HasPrefix(expr, "response.text containsIgnoreCase"):
		return ContainsIgnoreCaseAssertion(res.Body, expr)
	case strings.HasPrefix(expr, "response.body contains"), strings.HasPrefix(expr, "response.text contains"):
		return ContainsAssertion(res.Body, expr)
	case strings.HasPrefix(expr, "response.json."):
		return JsonAssertion(res.Body, strings.TrimPrefix(expr, "response.json."))
	default:
		pass, err := scripts.EvalBool(expr, scripts.Response{Status: res.Status, Body: res.Body, JSON: scripts.DecodeJSON(res.Body)}, 5*time.Second)
		if err != nil {
			return false, err.Error()
		}
		if !pass {
			return false, i18n.T("表达式结果为 false")
		}
		return true, ""
	}
}

func ContainsAssertion(body, expr string) (bool, string) {
	_, raw, ok := strings.Cut(expr, "contains")
	if !ok {
		return false, i18n.T("缺少 contains")
	}
	want := strings.Trim(strings.TrimSpace(raw), `"'`)
	if want == "" {
		return false, i18n.T("缺少比较值")
	}
	if strings.Contains(body, want) {
		return true, ""
	}
	return false, fmt.Sprintf(i18n.T("正文不含 %q"), want)
}

// ContainsIgnoreCaseAssertion is contains without case sensitivity. `contains`
// itself stays exact, because a user may need to assert the casing; this gives
// the other option without changing the existing meaning.
func ContainsIgnoreCaseAssertion(body, expr string) (bool, string) {
	_, raw, ok := strings.Cut(expr, "containsIgnoreCase")
	if !ok {
		return false, i18n.T("缺少 containsIgnoreCase")
	}
	want := strings.Trim(strings.TrimSpace(raw), `"'`)
	if want == "" {
		return false, i18n.T("缺少比较值")
	}
	if strings.Contains(strings.ToLower(body), strings.ToLower(want)) {
		return true, ""
	}
	return false, fmt.Sprintf(i18n.T("正文不含 %q（忽略大小写）"), want)
}

func JsonAssertion(body, expr string) (bool, string) {
	var doc map[string]any
	err := json.Unmarshal([]byte(body), &doc)
	return jsonAssertionWith(doc, err, expr)
}

// jsonAssertionWith evaluates one JSON assertion against an already-parsed
// document. EvaluateAssertions parses the body once and calls this per
// assertion; JsonAssertion is the single-expression entry for callers that
// have the raw body only.
func jsonAssertionWith(doc map[string]any, parseErr error, expr string) (bool, string) {
	if parseErr != nil {
		return false, i18n.T("响应不是 JSON 对象")
	}
	// Split on the first comparator, keeping the path intact.
	ops := []string{"===", "!==", "==", "!=", ">=", "<=", ">", "<"}
	var path, op, rhs string
	for _, candidate := range ops {
		if i := strings.Index(expr, candidate); i >= 0 {
			path, op, rhs = strings.TrimSpace(expr[:i]), candidate, strings.TrimSpace(expr[i+len(candidate):])
			break
		}
	}
	if op == "" {
		return false, i18n.T("缺少比较运算符")
	}
	parts := splitJSONPath(strings.TrimSpace(path))
	var cur any = doc
	for _, p := range parts {
		v, ok := jsonStep(cur, p)
		if !ok {
			return false, fmt.Sprintf(i18n.T("字段 %s 不存在"), path)
		}
		cur = v
	}
	rhs = strings.Trim(strings.TrimSpace(rhs), `"'`)
	got := jsonValueString(cur)
	leftNum, leftErr := strconv.ParseFloat(got, 64)
	_, rightErr := strconv.ParseFloat(rhs, 64)
	if leftErr == nil && rightErr == nil {
		return CompareNumbers(leftNum, op+" "+rhs)
	}
	equal := got == rhs
	switch op {
	case "===", "==":
		return equal, fmt.Sprintf(i18n.T("%s = %q，期望 %q"), path, got, rhs)
	case "!==", "!=":
		return !equal, fmt.Sprintf(i18n.T("%s = %q，不应等于 %q"), path, got, rhs)
	default:
		return false, "字符串仅支持 === / !=="
	}
}

// splitJSONPath turns "list[0].id" into ["list", "[0]", "id"]. Segments are
// names and indices; a name may itself contain dots only when written with a
// bracket quoted form ("a.b" stays one segment), which is what lets a key like
// "a.b" be addressed at all — splitting on every dot made it unfindable.
func splitJSONPath(path string) []string {
	var out []string
	var buf strings.Builder
	flush := func() {
		if buf.Len() > 0 {
			out = append(out, buf.String())
			buf.Reset()
		}
	}
	for i := 0; i < len(path); i++ {
		switch path[i] {
		case '.':
			flush()
		case '[':
			end := strings.IndexByte(path[i:], ']')
			if end < 0 {
				buf.WriteByte(path[i])
				continue
			}
			flush()
			out = append(out, path[i:i+end+1])
			i += end
		default:
			buf.WriteByte(path[i])
		}
	}
	flush()
	return out
}

// jsonStep walks one path segment: "[n]" indexes a slice, anything else names a
// map key. A bracket segment with a quoted key ("[\"a.b\"]") addresses a map
// entry whose name contains dots, which splitJSONPath keeps as one segment.
// A mismatch reports the same "not found" the caller already prints, which is
// honest — the path does not resolve either way.
func jsonStep(cur any, seg string) (any, bool) {
	if strings.HasPrefix(seg, "[") && strings.HasSuffix(seg, "]") {
		inner := strings.TrimSpace(seg[1 : len(seg)-1])
		if len(inner) >= 2 && (inner[0] == '"' || inner[0] == '\'') && inner[len(inner)-1] == inner[0] {
			key := inner[1 : len(inner)-1]
			m, ok := cur.(map[string]any)
			if !ok {
				return nil, false
			}
			v, ok := m[key]
			return v, ok
		}
		idx, err := strconv.Atoi(inner)
		if err != nil {
			return nil, false
		}
		list, ok := cur.([]any)
		if !ok || idx < 0 || idx >= len(list) {
			return nil, false
		}
		return list[idx], true
	}
	m, ok := cur.(map[string]any)
	if !ok {
		return nil, false
	}
	v, ok := m[seg]
	return v, ok
}

// jsonValueString renders a JSON value for comparison. fmt.Sprint(nil) is
// "<nil>", so a `=== null` assertion could never pass; nil now renders as
// "null", booleans as true/false, and numbers keep their precision.
func jsonValueString(v any) string {
	switch x := v.(type) {
	case nil:
		return "null"
	case bool:
		return strconv.FormatBool(x)
	case float64:
		return strconv.FormatFloat(x, 'f', -1, 64)
	case string:
		return x
	case json.Number:
		return x.String()
	}
	return fmt.Sprint(v)
}

func CompareNumbers(left float64, expr string) (bool, string) {
	ops := []string{"===", "!==", "==", "!=", ">=", "<=", ">", "<"}
	for _, op := range ops {
		if strings.HasPrefix(expr, op) {
			right, err := strconv.ParseFloat(strings.TrimSpace(strings.TrimPrefix(expr, op)), 64)
			if err != nil {
				return false, i18n.T("比较值不是数字")
			}
			var pass bool
			switch op {
			case "===", "==":
				pass = left == right
			case "!==", "!=":
				pass = left != right
			case ">=":
				pass = left >= right
			case "<=":
				pass = left <= right
			case ">":
				pass = left > right
			case "<":
				pass = left < right
			}
			return pass, fmt.Sprintf(i18n.T("实际 %v，期望 %s %v"), left, op, right)
		}
	}
	return false, i18n.T("不支持的比较运算符")
}

func KvsFromMap(vars map[string]string) []KV {
	names := make([]string, 0, len(vars))
	for name := range vars {
		names = append(names, name)
	}
	sort.Strings(names)
	out := make([]KV, 0, len(names))
	for _, name := range names {
		out = append(out, KV{Name: name, Value: vars[name], Enabled: true})
	}
	return out
}
