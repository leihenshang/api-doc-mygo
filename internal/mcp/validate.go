package mcp

// Argument validation against the tool's InputSchema.
//
// The server does not implement the whole JSON Schema; it enforces the subset
// the tool schemas actually use: object root, `type`, `required`, `properties`,
// `items`, `enum` and `additionalProperties`. That is enough to stop the two
// silent failures that mislead a model: a misspelled key (e.g. `body` for
// `bodyRaw`) was ignored and reported `updated: true`, and an array argument
// passed as a string was treated as an empty list, wiping the existing rows.

import (
	"fmt"
	"strings"
)

// validateArgs checks args against schema. It returns a ToolError with code
// INVALID_ARG (or MISSING_ARG for an absent required key) describing the first
// problem, or nil when the arguments fit.
func validateArgs(schema map[string]any, args map[string]any) error {
	if len(schema) == 0 {
		return nil
	}
	if _, ok := schema["properties"]; !ok {
		return nil
	}
	return validateObject(schema, args, "")
}

// validateObject checks a map against an object schema. path prefixes nested
// errors with the property name (e.g. "headers[0].name").
func validateObject(schema map[string]any, args map[string]any, path string) error {
	props, _ := schema["properties"].(map[string]any)
	// required: a missing or nil key is an error.
	for _, name := range schemaRequired(schema) {
		v, ok := args[name]
		if !ok || v == nil {
			if path == "" {
				return toolErr(CodeMissingArg, "缺少必填参数 "+name)
			}
			return toolErr(CodeMissingArg, fmt.Sprintf("缺少必填参数 %s.%s", path, name))
		}
	}
	// additionalProperties: false rejects keys the schema does not name. The
	// default (absent) stays permissive for the many nested row schemas that
	// accept extra display fields.
	if ap, ok := schema["additionalProperties"].(bool); ok && !ap {
		// Case-insensitive match: mcpLookup accepts Go field names (Name/Value)
		// from a client that feeds a read structure back in.
		lower := make(map[string]struct{}, len(props))
		for name := range props {
			lower[strings.ToLower(name)] = struct{}{}
		}
		for key := range args {
			if _, declared := props[key]; declared {
				continue
			}
			if _, ci := lower[strings.ToLower(key)]; ci {
				continue
			}
			{
				hint := closestProperty(key, props)
				msg := fmt.Sprintf("未知参数 %s", key)
				if path != "" {
					msg = fmt.Sprintf("未知参数 %s.%s", path, key)
				}
				if hint != "" {
					msg += fmt.Sprintf("（是否想传 %s？）", hint)
				}
				return toolErr(CodeInvalidArg, msg)
			}
		}
	}
	for key, v := range args {
		if v == nil {
			continue
		}
		ps, ok := props[key].(map[string]any)
		if !ok {
			continue
		}
		p := key
		if path != "" {
			p = path + "." + key
		}
		if err := validateValue(ps, v, p); err != nil {
			return err
		}
	}
	return nil
}

// validateValue checks one value against its property schema.
func validateValue(ps map[string]any, v any, path string) error {
	if typ, _ := ps["type"].(string); typ != "" {
		if err := checkType(typ, v, path); err != nil {
			return err
		}
	}
	if enum, ok := stringEnum(ps); ok {
		s, _ := v.(string)
		found := false
		for _, e := range enum {
			if s == e {
				found = true
				break
			}
		}
		if !found {
			return toolErr(CodeInvalidArg, fmt.Sprintf("%s 取值必须是 %s 之一，当前为 %q", path, strings.Join(enum, " / "), s))
		}
	}
	switch typ, _ := ps["type"].(string); typ {
	case "object":
		if m, ok := v.(map[string]any); ok {
			return validateObject(ps, m, path)
		}
	case "array":
		items, _ := ps["items"].(map[string]any)
		rows, ok := asRows(v)
		if !ok {
			return nil
		}
		for i, row := range rows {
			itemPath := fmt.Sprintf("%s[%d]", path, i)
			if items == nil {
				continue
			}
			if err := validateValue(items, row, itemPath); err != nil {
				return err
			}
		}
	}
	return nil
}

// checkType reports a type mismatch. Numbers accept int/float/json.Number and
// numeric strings are rejected (except timeoutSec's own handler, which keeps a
// dedicated message).
func checkType(typ string, v any, path string) error {
	switch typ {
	case "string":
		if _, ok := v.(string); !ok {
			return toolErr(CodeInvalidArg, fmt.Sprintf("%s 必须是字符串，当前为 %T", path, v))
		}
	case "boolean":
		if _, ok := v.(bool); !ok {
			return toolErr(CodeInvalidArg, fmt.Sprintf("%s 必须是布尔值，当前为 %T", path, v))
		}
	case "number", "integer":
		if !isNumber(v) {
			return toolErr(CodeInvalidArg, fmt.Sprintf("%s 必须是数字，当前为 %T", path, v))
		}
	case "object":
		if _, ok := v.(map[string]any); !ok {
			return toolErr(CodeInvalidArg, fmt.Sprintf("%s 必须是对象，当前为 %T", path, v))
		}
	case "array":
		if _, ok := asRows(v); !ok {
			return toolErr(CodeInvalidArg, fmt.Sprintf("%s 必须是数组，当前为 %T", path, v))
		}
	}
	return nil
}

// asRows normalizes a JSON array or a typed slice to []any.
func asRows(v any) ([]any, bool) {
	if a, ok := v.([]any); ok {
		return a, true
	}
	if s, ok := v.([]map[string]any); ok {
		out := make([]any, len(s))
		for i, m := range s {
			out[i] = m
		}
		return out, true
	}
	return nil, false
}

// isNumber accepts the numeric types a JSON decode or an in-process caller can
// produce.
func isNumber(v any) bool {
	switch v.(type) {
	case float64, float32, int, int64, int32, uint, uint64:
		return true
	}
	return false
}

// schemaRequired reads `required`, which mcpSchema stores as []string and a
// map literal can store as []any.
func schemaRequired(schema map[string]any) []string {
	switch r := schema["required"].(type) {
	case []string:
		return r
	case []any:
		out := make([]string, 0, len(r))
		for _, v := range r {
			if s, ok := v.(string); ok {
				out = append(out, s)
			}
		}
		return out
	}
	return nil
}

// stringEnum reads `enum` as []string or []any.
func stringEnum(ps map[string]any) ([]string, bool) {
	switch e := ps["enum"].(type) {
	case []string:
		return e, len(e) > 0
	case []any:
		out := make([]string, 0, len(e))
		for _, v := range e {
			if s, ok := v.(string); ok {
				out = append(out, s)
			}
		}
		return out, len(out) > 0
	}
	return nil, false
}

// closestProperty suggests the declared property with the smallest edit
// distance when it is plausibly a typo (short key, distance <= 3). A property
// that starts with the given key (body → bodyRaw) wins over a merely similar
// one, so the hint names the field the caller most likely meant.
func closestProperty(key string, props map[string]any) string {
	lk := strings.ToLower(key)
	best, bestDist := "", 4
	bestPrefix := false
	for name := range props {
		ln := strings.ToLower(name)
		prefix := strings.HasPrefix(ln, lk) && len(ln) > len(lk)
		d := editDistance(lk, ln)
		// A prefix match beats a non-prefix one; within the same class the
		// smaller edit distance wins, so the result does not depend on map
		// iteration order (body → bodyRaw, not bodyForm).
		if prefix && (!bestPrefix || d < bestDist) {
			best, bestDist, bestPrefix = name, d, true
			continue
		}
		if !bestPrefix && !prefix && d < bestDist {
			best, bestDist = name, d
		}
	}
	return best
}

// editDistance is the Levenshtein distance between a and b.
func editDistance(a, b string) int {
	ar, br := []rune(a), []rune(b)
	prev := make([]int, len(br)+1)
	cur := make([]int, len(br)+1)
	for j := range prev {
		prev[j] = j
	}
	for i := 1; i <= len(ar); i++ {
		cur[0] = i
		for j := 1; j <= len(br); j++ {
			cost := 1
			if ar[i-1] == br[j-1] {
				cost = 0
			}
			cur[j] = min3(cur[j-1]+1, prev[j]+1, prev[j-1]+cost)
		}
		prev, cur = cur, prev
	}
	return prev[len(br)]
}

func min3(a, b, c int) int {
	if a < b {
		if a < c {
			return a
		}
		return c
	}
	if b < c {
		return b
	}
	return c
}
