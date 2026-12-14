package Send

import (
	"crypto/rand"
	"fmt"
	"regexp"
	"strconv"
	"strings"
	"time"
)

var VarPattern = regexp.MustCompile(`\{\{\s*([^{}]+?)\s*\}\}`)

// Resolve replaces {{var}} with values from the environment first, then
// request-level variables, mirroring the checklist's §1.4 substitution.
// Missing names are returned so the UI can point at exactly what is absent.
func Resolve(s string, env *environment, reqVars []KV) (string, []string) {
	return ResolveWith(s, env, reqVars, nil)
}

// ResolveWith resolves with a global-variable layer as well. Order is request
// variables, then environment, then globals, then built-ins: the narrowest
// scope wins, so a per-environment value still overrides a project default.
func ResolveWith(s string, env *environment, reqVars, globals []KV) (string, []string) {
	var missing []string
	out := resolveValueWith(s, env, reqVars, globals, map[string]bool{}, &missing)
	seen := map[string]bool{}
	uniq := missing[:0]
	for _, name := range missing {
		if !seen[name] {
			seen[name] = true
			uniq = append(uniq, name)
		}
	}
	return out, uniq
}

// ResolveValue resolves variables recursively so an environment value may
// reference another one. seen breaks cycles; a cyclic reference is reported as
// missing instead of recursing forever.
func ResolveValue(s string, env *environment, reqVars []KV, seen map[string]bool, missing *[]string) string {
	return resolveValueWith(s, env, reqVars, nil, seen, missing)
}

func resolveValueWith(s string, env *environment, reqVars, globals []KV, seen map[string]bool, missing *[]string) string {
	return VarPattern.ReplaceAllStringFunc(s, func(match string) string {
		name, fallback, hasFallback := ParseVarExpression(match[2 : len(match)-2])
		if name == "" {
			return match
		}
		if seen[name] {
			*missing = append(*missing, name+"（循环）")
			return match
		}
		raw, ok := "", false
		if v, found := RequestVar(reqVars, name); found {
			raw, ok = v, true
		} else if env != nil {
			if v, found := env.Value(name); found {
				raw, ok = v, true
			}
		}
		// Globals rank below the environment but above built-ins, and below
		// request variables (checked first above). They used to be missing from
		// this chain entirely, so a variable the hover hint showed as coming
		// from globals failed at send time with "缺少变量".
		if !ok && len(globals) > 0 {
			if v, found := RequestVar(globals, name); found {
				raw, ok = v, true
			}
		}
		if !ok {
			if v, found := BuiltinVar(name); found {
				raw, ok = v, true
			}
		}
		if !ok {
			if hasFallback {
				raw, ok = fallback, true
			}
		}
		if !ok {
			*missing = append(*missing, name)
			return match
		}
		next := make(map[string]bool, len(seen)+1)
		for k := range seen {
			next[k] = true
		}
		next[name] = true
		return resolveValueWith(raw, env, reqVars, globals, next, missing)
	})
}

// ParseVarExpression parses the inside of {{name}} or {{name:default}}.
// The fallback is only used when the name is not defined; an explicitly empty
// default still counts as provided and is not reported as missing.
func ParseVarExpression(expr string) (name, fallback string, hasFallback bool) {
	expr = strings.TrimSpace(expr)
	if i := strings.IndexByte(expr, ':'); i >= 0 {
		return strings.TrimSpace(expr[:i]), strings.TrimSpace(expr[i+1:]), true
	}
	return expr, "", false
}

func RequestVar(vars []KV, name string) (string, bool) {
	for _, v := range vars {
		if v.Enabled && v.Name == name {
			return v.Value, true
		}
	}
	return "", false
}

func ResolveKVs(in []KV, env *environment, reqVars []KV) []KV {
	return ResolveKVsWith(in, env, reqVars, nil)
}

// ResolveKVsWith is ResolveKVs plus the globals layer, for headers and
// parameters whose values may name a project-level variable.
func ResolveKVsWith(in []KV, env *environment, reqVars, globals []KV) []KV {
	out := make([]KV, 0, len(in))
	for _, k := range in {
		if !k.Enabled {
			continue
		}
		n, _ := ResolveWith(k.Name, env, reqVars, globals)
		v, _ := ResolveWith(k.Value, env, reqVars, globals)
		out = append(out, KV{Name: n, Value: v, Description: k.Description, Enabled: true, Type: k.Type})
	}
	return out
}

func BuiltinVar(name string) (string, bool) {
	switch name {
	case "$uuid", "uuid":
		var b [16]byte
		if _, err := rand.Read(b[:]); err != nil {
			return "", false
		}
		b[6] = (b[6] & 0x0f) | 0x40
		b[8] = (b[8] & 0x3f) | 0x80
		return fmt.Sprintf("%x-%x-%x-%x-%x", b[0:4], b[4:6], b[6:8], b[8:10], b[10:16]), true
	case "$timestamp", "timestamp":
		return strconv.FormatInt(time.Now().Unix(), 10), true
	case "$isoTimestamp", "isoTimestamp":
		return time.Now().UTC().Format(time.RFC3339), true
	case "$randomInt", "randomInt":
		var b [4]byte
		if _, err := rand.Read(b[:]); err != nil {
			return "0", true
		}
		n := int(b[0])<<24 | int(b[1])<<16 | int(b[2])<<8 | int(b[3])
		if n < 0 {
			n = -n
		}
		return strconv.Itoa(n % 1000000), true
	}
	return "", false
}
