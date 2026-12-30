package Send

import (
	"crypto/rand"
	"fmt"
	"regexp"
	"strconv"
	"strings"
	"time"

	varx "github.com/leihenshang/api-doc-go-share/varx"
)

var VarPattern = regexp.MustCompile(`\{\{\s*([^{}]+?)\s*\}\}`)

// Resolve replaces {{var}} with values from the environment first, then
// request-level variables, mirroring the checklist's §1.4 substitution.
// Missing names are returned so the UI can point at exactly what is absent.
func Resolve(s string, env *environment, reqVars []KV) (string, []string) {
	return ResolveWithScopes(s, env, reqVars, nil, nil)
}

// ResolveWithScopes is the full scope chain: request > folder > collection >
// environment > built-ins > default value. Folder and collection are the
// scope settings' Vars; between them folder wins, and both win over the
// active environment. Missing names are deduplicated in encounter order.
//
// 解析与优先级统一委托共享库 varx：按 varx.Scope 投影四层变量后用 varx.Build
// 去重排序，再交给 varx.ResolveWithBuiltins 渲染（支持默认值、嵌套与环检测）。
func ResolveWithScopes(s string, env *environment, reqVars, folderVars, collectionVars []KV) (string, []string) {
	if s == "" {
		return "", nil
	}
	return buildResolveTable(env, reqVars, folderVars, collectionVars).Resolve(normalizePlaceholders(s))
}

// normalizePlaceholders 把占位符名字/默认值两侧空白去掉（沿用客户端既有语义，
// 如 `{{ missing : dev }}` → `{{missing:dev}}`），再交给共享 varx 渲染。
func normalizePlaceholders(s string) string {
	if !strings.Contains(s, "{{") {
		return s
	}
	return VarPattern.ReplaceAllStringFunc(s, func(match string) string {
		name, fallback, hasFallback := ParseVarExpression(match[2 : len(match)-2])
		if name == "" {
			return match
		}
		if hasFallback {
			return "{{" + name + ":" + fallback + "}}"
		}
		return "{{" + name + "}}"
	})
}

// clientEnvID 是投影环境变量时使用的占位环境 id：只要求非 0，且所有当前环境
// 变量都绑定同一个 id。
const clientEnvID uint64 = 1

// buildResolveTable 把客户端四层变量投影成共享 varx.Table：
// 请求(1) > 分组(10+Depth=0) > 集合(1000) > 环境(1001)。
func buildResolveTable(env *environment, reqVars, folderVars, collectionVars []KV) *varx.Table {
	vars := make([]varx.Var, 0, len(reqVars)+len(folderVars)+len(collectionVars))
	appendLayer := func(rows []KV, scope varx.Scope) {
		for _, v := range rows {
			if v.Name == "" {
				continue
			}
			vars = append(vars, varx.Var{Name: v.Name, Value: normalizePlaceholders(v.Value), Scope: scope, Enabled: v.Enabled})
		}
	}
	appendLayer(reqVars, varx.ScopeRequest)
	appendLayer(folderVars, varx.ScopeFolder)
	appendLayer(collectionVars, varx.ScopeCollection)

	// 环境层保持既有语义：同名多行时最后一个启用的生效；secret 值可能只存在
	// env.Secrets 里（磁盘上值列为空）。
	if env != nil {
		seen := map[string]bool{}
		for i := len(env.Vars) - 1; i >= 0; i-- {
			v := env.Vars[i]
			if v.Name == "" || !v.Enabled || seen[v.Name] {
				continue
			}
			value := v.Value
			if v.Secret && value == "" {
				if secret, ok := env.Secrets[v.Name]; ok {
					value = secret
				}
			}
			seen[v.Name] = true
			vars = append(vars, varx.Var{Name: v.Name, Value: normalizePlaceholders(value), Scope: varx.ScopeEnvironment, EnvID: clientEnvID, Enabled: true})
		}
	}

	// 内置变量的非 $ 别名（uuid / timestamp / isoTimestamp / randomInt）沿用历史
	// 行为：未定义同名普通变量时才生效，优先于默认值；只有真正未被任何层定义时
	// 才作为低优先级表项补入（与原来 env 之后、默认值之前的顺序一致）。
	defined := map[string]bool{}
	for _, v := range vars {
		if v.Enabled && v.Name != "" {
			defined[v.Name] = true
		}
	}
	for _, alias := range []string{"uuid", "timestamp", "isoTimestamp", "randomInt"} {
		if defined[alias] {
			continue
		}
		if val, ok := BuiltinVar(alias); ok {
			vars = append(vars, varx.Var{Name: alias, Value: val, Scope: varx.ScopeEnvironment, EnvID: clientEnvID, Enabled: true})
		}
	}
	return varx.Build(vars, clientEnvID)
}

// ResolveValue resolves variables recursively so an environment value may
// reference another one. Kept for callers that only need request/env layers.
func ResolveValue(s string, env *environment, reqVars []KV, seen map[string]bool, missing *[]string) string {
	out, miss := ResolveWithScopes(s, env, reqVars, nil, nil)
	if missing != nil {
		*missing = append(*missing, miss...)
	}
	return out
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
	return ResolveKVsWithScopes(in, env, reqVars, nil, nil)
}

// ResolveKVsWithScopes resolves every enabled row with the full scope chain
// (request > folder > collection > environment).
func ResolveKVsWithScopes(in []KV, env *environment, reqVars, folderVars, collectionVars []KV) []KV {
	out := make([]KV, 0, len(in))
	for _, k := range in {
		if !k.Enabled {
			continue
		}
		n, _ := ResolveWithScopes(k.Name, env, reqVars, folderVars, collectionVars)
		v, _ := ResolveWithScopes(k.Value, env, reqVars, folderVars, collectionVars)
		out = append(out, KV{Name: n, Value: v, Description: k.Description, Enabled: true, Type: k.Type})
	}
	return out
}

// ResolveForRequest resolves s with a request's scope layers: the request's
// own vars, then its folder vars, then the collection vars, then env.
func ResolveForRequest(s string, r *Request, env *environment, reqVars []KV) (string, []string) {
	if r == nil {
		return Resolve(s, env, reqVars)
	}
	return ResolveWithScopes(s, env, reqVars, r.FolderVars, r.CollectionVars)
}

// ResolveKVsForRequest is ResolveKVsWithScopes using a request's layers.
func ResolveKVsForRequest(in []KV, r *Request, env *environment, reqVars []KV) []KV {
	if r == nil {
		return ResolveKVsWithScopes(in, env, reqVars, nil, nil)
	}
	return ResolveKVsWithScopes(in, env, reqVars, r.FolderVars, r.CollectionVars)
}

// dedupeNames returns names in first-seen order without duplicates.
func dedupeNames(names []string) []string {
	seen := make(map[string]bool, len(names))
	out := make([]string, 0, len(names))
	for _, n := range names {
		if n == "" || seen[n] {
			continue
		}
		seen[n] = true
		out = append(out, n)
	}
	return out
}

// effectiveHeaderValues mirrors the send path's http.Header.Set order: the
// default headers are applied first, then the request's own, and a later
// enabled row with the same name replaces the earlier one. A placeholder in an
// overridden row never reaches the wire, so it must not be reported missing.
func effectiveHeaderValues(r *Request) []string {
	if r == nil {
		return nil
	}
	last := map[string]string{}
	order := make([]string, 0)
	for _, rows := range [][]KV{r.DefaultHeaders, r.Headers} {
		for _, row := range rows {
			if !row.Enabled || row.Name == "" {
				continue
			}
			if _, seen := last[row.Name]; !seen {
				order = append(order, row.Name)
			}
			last[row.Name] = row.Value
		}
	}
	out := make([]string, 0, len(order))
	for _, name := range order {
		out = append(out, name, last[name])
	}
	return out
}

// effectiveAuthTexts mirrors ApplyAuth: a request whose AuthType is set and is
// not "inherit" uses its own fields; otherwise the inherited DefaultAuth is
// used (when present).
func effectiveAuthTexts(r *Request) []string {
	if r == nil {
		return nil
	}
	if r.AuthType != "" && r.AuthType != "inherit" {
		return []string{r.AuthUser, r.AuthPass, r.AuthToken, r.AuthKey, r.AuthValue}
	}
	if d := r.DefaultAuth; d != nil {
		return []string{d.User, d.Pass, d.Token, d.Key, d.Value}
	}
	return nil
}

// missingFromRequestTexts collects undefined variable names referenced by the
// request's own non-URL texts: params, headers, body, form rows and auth.
// The URL is checked separately (its resolution needs to return the address);
// without this a placeholder in a header or body was silently sent as
// literal text while the UI had already marked it missing. Values that are
// overridden before reaching the wire (a same-name later header, an auth block
// the request does not use) are not reported.
func missingFromRequestTexts(r *Request, env *environment, reqVars []KV) []string {
	if r == nil {
		return nil
	}
	var texts []string
	// Params: mergeParams keeps every own row and every inherited row not
	// replaced by name; all of them reach the wire.
	for _, rows := range [][]KV{mergeParams(r.DefaultParams, r.Params), r.BodyForm} {
		for _, row := range rows {
			if !row.Enabled {
				continue
			}
			texts = append(texts, row.Name, row.Value)
		}
	}
	texts = append(texts, effectiveHeaderValues(r)...)
	if r.BodyType == "json" || r.BodyType == "text" || r.BodyType == "raw" {
		texts = append(texts, r.BodyRaw)
	}
	texts = append(texts, effectiveAuthTexts(r)...)
	var missing []string
	for _, text := range texts {
		if text == "" || !strings.Contains(text, "{{") {
			continue
		}
		if _, miss := ResolveForRequest(text, r, env, reqVars); len(miss) > 0 {
			missing = append(missing, miss...)
		}
	}
	return dedupeNames(missing)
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
