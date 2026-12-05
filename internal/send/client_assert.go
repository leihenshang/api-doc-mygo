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
	for _, a := range asserts {
		pass, detail := EvalAssertion(res, a.Expr)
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

func JsonAssertion(body, expr string) (bool, string) {
	var doc map[string]any
	if err := json.Unmarshal([]byte(body), &doc); err != nil {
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
	parts := strings.Split(strings.TrimSpace(path), ".")
	var cur any = doc
	for _, p := range parts {
		m, ok := cur.(map[string]any)
		if !ok {
			return false, fmt.Sprintf(i18n.T("字段 %s 不存在"), path)
		}
		cur, ok = m[p]
		if !ok {
			return false, fmt.Sprintf(i18n.T("字段 %s 不存在"), path)
		}
	}
	rhs = strings.Trim(strings.TrimSpace(rhs), `"'`)
	got := fmt.Sprint(cur)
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
