// Package fields derives the request/response field table from JSON.
package fields

import (
	"encoding/json"
	"fmt"
	"sort"
)

// Field describes one JSON field in a body or response.
//
// The json tags are lower-case to match the rest of the MCP payload: this
// struct is returned inside a request's `fields` and copied back by a client
// that edits the table.
type Field struct {
	Name        string `yaml:"name" json:"name"`
	Type        string `yaml:"type" json:"type"`
	Required    bool   `yaml:"required" json:"required"`
	Example     string `yaml:"example,omitempty" json:"example,omitempty"`
	Description string `yaml:"description,omitempty" json:"description,omitempty"`
}

// Derive flattens a JSON object into the field table the checklist calls
// 「从当前响应生成」 / 「从请求体生成」. Object keys are sorted, arrays take
// their first element, and nested paths use a.b / a[].c.
func Derive(raw string) ([]Field, error) {
	var v any
	if err := json.Unmarshal([]byte(raw), &v); err != nil {
		return nil, fmt.Errorf("不是合法 JSON：%w", err)
	}
	m, ok := v.(map[string]any)
	if !ok {
		return nil, fmt.Errorf("只有 JSON 对象能生成字段表")
	}
	var out []Field
	walk(m, "", &out)
	if len(out) == 0 {
		return nil, fmt.Errorf("对象里没有字段")
	}
	return out, nil
}

func walk(m map[string]any, prefix string, out *[]Field) {
	keys := make([]string, 0, len(m))
	for k := range m {
		keys = append(keys, k)
	}
	sort.Strings(keys)
	for _, k := range keys {
		path := k
		if prefix != "" {
			path = prefix + "." + k
		}
		v := m[k]
		switch x := v.(type) {
		case map[string]any:
			*out = append(*out, Field{Name: path, Type: "object", Required: true})
			walk(x, path, out)
		case []any:
			*out = append(*out, Field{Name: path, Type: "array", Required: true})
			if len(x) > 0 {
				if child, ok := x[0].(map[string]any); ok {
					walk(child, path+"[]", out)
				}
			}
		case string:
			*out = append(*out, Field{Name: path, Type: "string", Required: true, Example: x})
		case float64:
			*out = append(*out, Field{Name: path, Type: "number", Required: true, Example: fmt.Sprint(x)})
		case bool:
			*out = append(*out, Field{Name: path, Type: "boolean", Required: true, Example: fmt.Sprint(x)})
		case nil:
			*out = append(*out, Field{Name: path, Type: "null", Required: false})
		}
	}
}
