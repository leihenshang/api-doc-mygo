package store

import (
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"sort"
	"strings"

	"api-doc-mygo/internal/i18n"
	"api-doc-mygo/internal/redact"
	"gopkg.in/yaml.v3"
)

type ImportReport struct {
	Requests int
	Warnings []string
}

// ---- Postman v2 ----

type postmanItem struct {
	Name    string              `json:"name"`
	Item    []postmanItem       `json:"item"`
	Request *postmanRequestData `json:"request"`
	Event   []postmanEvent      `json:"event"`
}

type postmanEvent struct {
	Listen string `json:"listen"`
	Script struct {
		Exec []string `json:"exec"`
	} `json:"script"`
}

func (i postmanItem) scripts() string {
	var b strings.Builder
	for _, e := range i.Event {
		for _, line := range e.Script.Exec {
			b.WriteString(line)
			b.WriteByte('\n')
		}
	}
	return b.String()
}

type postmanRequestData struct {
	Method string `json:"method"`
	URL    any    `json:"url"`
	Header []struct {
		Key      string `json:"key"`
		Value    string `json:"value"`
		Disabled bool   `json:"disabled"`
	} `json:"header"`
	Body struct {
		Mode       string `json:"mode"`
		Raw        string `json:"raw"`
		URLEncoded []struct {
			Key      string `json:"key"`
			Value    string `json:"value"`
			Disabled bool   `json:"disabled"`
		} `json:"urlencoded"`
		FormData []struct {
			Key      string `json:"key"`
			Value    string `json:"value"`
			Type     string `json:"type"`
			Disabled bool   `json:"disabled"`
		} `json:"formdata"`
	} `json:"body"`
	Auth *struct {
		Type   string          `json:"type"`
		Basic  []postmanAuthKV `json:"basic"`
		Bearer []postmanAuthKV `json:"bearer"`
	} `json:"auth"`
}

type postmanAuthKV struct {
	Key   string `json:"key"`
	Value string `json:"value"`
}

func ImportPostman(c *collection, folder string, data []byte) (ImportReport, error) {
	var doc struct {
		Item []postmanItem `json:"item"`
	}
	if err := json.Unmarshal(data, &doc); err != nil {
		return ImportReport{}, fmt.Errorf(i18n.T("Postman 文件解析失败：%w"), err)
	}
	rep := ImportReport{}
	var walk func([]postmanItem, string)
	walk = func(items []postmanItem, parent string) {
		for _, item := range items {
			if len(item.Item) > 0 {
				sub := parent
				if item.Name != "" {
					sub = strings.Trim(parent+"/"+SafeFileName(item.Name), "/")
				}
				walk(item.Item, sub)
				continue
			}
			if item.Request == nil {
				continue
			}
			r := PostmanRequest(item)
			if r == nil {
				continue
			}
			r.Folder = parent
			if err := WriteImportedRequest(c, r); err != nil {
				rep.Warnings = append(rep.Warnings, err.Error())
				continue
			}
			if item.scripts() != "" {
				rep.Warnings = append(rep.Warnings, "Postman 脚本未导入："+item.Name)
			}
			rep.Requests++
		}
	}
	walk(doc.Item, folder)
	return rep, nil
}

func PostmanRequest(item postmanItem) *Request {
	p := item.Request
	r := &Request{Name: item.Name, Method: strings.ToUpper(p.Method), BodyType: "none", AuthType: "none"}
	if r.Method == "" {
		r.Method = "GET"
	}
	switch u := p.URL.(type) {
	case string:
		r.URL = u
	case map[string]any:
		raw, _ := u["raw"].(string)
		r.URL = raw
		if qs, ok := u["query"].([]any); ok {
			for _, q := range qs {
				m, _ := q.(map[string]any)
				name, _ := m["key"].(string)
				value, _ := m["value"].(string)
				disabled, _ := m["disabled"].(bool)
				r.Params = append(r.Params, KV{Name: name, Value: value, Enabled: !disabled})
			}
		}
	}
	for _, h := range p.Header {
		r.Headers = append(r.Headers, KV{Name: h.Key, Value: h.Value, Enabled: !h.Disabled})
	}
	switch p.Body.Mode {
	case "raw":
		r.BodyType = "raw"
		r.BodyRaw = p.Body.Raw
		if strings.HasPrefix(strings.TrimSpace(r.BodyRaw), "{") {
			r.BodyType = "json"
		}
	case "urlencoded":
		r.BodyType = "form"
		for _, f := range p.Body.URLEncoded {
			r.BodyForm = append(r.BodyForm, KV{Name: f.Key, Value: f.Value, Enabled: !f.Disabled})
		}
	case "formdata":
		// Postman's form-data is a multipart body; the mode used to be dropped
		// entirely, so the request imported with no body at all. A file field
		// cannot be represented (the path lives outside the Postman file), so it
		// is skipped rather than written as a bogus text value.
		r.BodyType = "multipart"
		for _, f := range p.Body.FormData {
			if f.Type == "file" {
				continue
			}
			r.BodyForm = append(r.BodyForm, KV{Name: f.Key, Value: f.Value, Enabled: !f.Disabled})
		}
	}
	if p.Auth != nil {
		r.AuthType = strings.ToLower(p.Auth.Type)
		kv := p.Auth.Basic
		if r.AuthType == "bearer" {
			kv = p.Auth.Bearer
		}
		for _, a := range kv {
			switch a.Key {
			case "username":
				r.AuthUser = a.Value
			case "password":
				r.AuthPass = a.Value
			case "token":
				r.AuthToken = a.Value
			}
		}
	}
	if strings.TrimSpace(r.URL) == "" {
		return nil
	}
	return r
}

// ---- OpenAPI 3 ----

func ImportOpenAPI(c *collection, folder string, data []byte) (ImportReport, error) {
	var doc map[string]any
	if err := yaml.Unmarshal(data, &doc); err != nil {
		return ImportReport{}, fmt.Errorf(i18n.T("OpenAPI 解析失败：%w"), err)
	}
	base := ""
	if servers, ok := doc["servers"].([]any); ok && len(servers) > 0 {
		if m, ok := servers[0].(map[string]any); ok {
			base, _ = m["url"].(string)
		}
	}
	paths, _ := doc["paths"].(map[string]any)
	rep := ImportReport{}
	methods := map[string]bool{"get": true, "post": true, "put": true, "patch": true, "delete": true, "head": true, "options": true}
	keys := make([]string, 0, len(paths))
	for p := range paths {
		keys = append(keys, p)
	}
	sort.Strings(keys)
	for _, path := range keys {
		ops, _ := paths[path].(map[string]any)
		for method, raw := range ops {
			if !methods[strings.ToLower(method)] {
				continue
			}
			op, _ := raw.(map[string]any)
			name := strings.TrimSpace(fmt.Sprint(op["summary"]))
			if name == "" || name == "<nil>" {
				name = strings.TrimSpace(fmt.Sprint(op["operationId"]))
			}
			if name == "" || name == "<nil>" {
				name = strings.ToUpper(method) + " " + path
			}
			r := &Request{Name: name, Method: strings.ToUpper(method), URL: strings.TrimRight(base, "/") + path, BodyType: "none", AuthType: "none", Folder: folder}
			if params, ok := op["parameters"].([]any); ok {
				for _, p := range params {
					m, _ := p.(map[string]any)
					in, _ := m["in"].(string)
					nm, _ := m["name"].(string)
					example, _ := m["example"].(string)
					switch in {
					case "query":
						r.Params = append(r.Params, KV{Name: nm, Value: example, Enabled: true})
					case "header":
						r.Headers = append(r.Headers, KV{Name: nm, Value: example, Enabled: true})
					case "path":
						// Path parameters cannot go in a table: they are part of
						// the URL. Rewrite {id} to {{id}}, which the resolver
						// understands, and register the name so the value is
						// visible and editable in the variable panel. Leaving
						// {id} literal made every such request 404 on send.
						if nm != "" {
							r.URL = strings.ReplaceAll(r.URL, "{"+nm+"}", "{{"+nm+"}}")
							if example != "" {
								r.Params = append(r.Params, KV{Name: nm, Value: example, Enabled: true})
							}
						}
					case "cookie":
						// A cookie parameter is a Cookie header; keep it visible
						// rather than dropping it silently.
						if nm != "" {
							r.Headers = append(r.Headers, KV{Name: "Cookie", Value: nm + "=" + example, Enabled: true})
						}
					}
				}
			}
			if rb, ok := op["requestBody"].(map[string]any); ok {
				if content, ok := rb["content"].(map[string]any); ok {
					for _, media := range []string{"application/json", "application/x-www-form-urlencoded", "text/plain"} {
						if m, ok := content[media].(map[string]any); ok {
							// The example may sit on the media type, inside the
							// schema, or under examples.*.value — OpenAPI allows
							// all three and generators differ. Only the first was
							// read, so bodies built the other two ways imported
							// empty.
							if ex, ok := openAPIExample(m); ok {
								b, _ := json.Marshal(ex)
								r.BodyRaw = string(b)
								if media == "application/json" {
									r.BodyType = "json"
								} else {
									r.BodyType = "raw"
								}
								break
							}
						}
					}
				}
			}
			if err := WriteImportedRequest(c, r); err != nil {
				rep.Warnings = append(rep.Warnings, err.Error())
				continue
			}
			rep.Requests++
		}
	}
	if rep.Requests == 0 {
		rep.Warnings = append(rep.Warnings, "没有找到可导入的路径")
	}
	return rep, nil
}

func WriteImportedRequest(c *collection, r *Request) error {
	if c == nil || c.Dir == "" {
		return errors.New(i18n.T("请先打开磁盘集合"))
	}
	dir := c.Dir
	if r.Folder != "" {
		dir = filepath.Join(c.Dir, filepath.FromSlash(r.Folder))
	}
	// The folder comes from a text field and, for a machine-generated import,
	// from the source file. Nothing upstream checks it: SafeFileName only
	// guards the file name. Without this, folder "../../evil" wrote outside the
	// collection and reported success.
	// Clean first so "a/../b" inside the collection is allowed, then compare
	// the cleaned paths rather than the raw strings.
	cleanDir := filepath.Clean(dir)
	cleanRoot := filepath.Clean(c.Dir)
	if !redact.Under(cleanDir, cleanRoot) {
		return fmt.Errorf(i18n.T("分组路径必须位于集合目录内：%s"), r.Folder)
	}
	dir = cleanDir
	if err := os.MkdirAll(dir, 0o755); err != nil {
		return err
	}
	name := SafeFileName(r.Name)
	if name == "" {
		name = "imported"
	}
	id := name + ".yml"
	for i := 2; ; i++ {
		if _, err := os.Stat(filepath.Join(dir, id)); os.IsNotExist(err) {
			break
		}
		id = fmt.Sprintf("%s-%d.yml", name, i)
	}
	r.ID = id
	if r.Folder != "" {
		r.ID = strings.Trim(r.Folder, "/") + "/" + id
	}
	return SaveRequest(c, r)
}

// ---- Export ----

func ExportMarkdownCollection(c *collection) string {
	if c == nil {
		return ""
	}
	return ExportMarkdownScope(c, AllRequests(c), AllDocs(c))
}

// RequestMarkdown renders one request including its heading, as the collection
// export lists it. RequestBodyMarkdown has the same body without the heading,
// for the navigable HTML site where the pane header already names the request.
func RequestMarkdown(r *Request) string {
	return "## " + r.Method + " " + r.Name + "\n\n" + RequestBodyMarkdown(r)
}

// RequestBodyMarkdown renders a request's body without a heading: URL, summary,
// headers, body and fields, then the request's own docs.
func RequestBodyMarkdown(r *Request) string {
	s := requestBodyMarkdown(r)
	if s == "" {
		return ""
	}
	if r.Docs != "" {
		s += r.Docs + "\n\n"
	}
	return s
}

// requestBodyMarkdown is the part without the docs, so a caller that wants to
// present them differently (a fenced block in the ZIP export) does not include
// them twice.
func requestBodyMarkdown(r *Request) string {
	var b strings.Builder
	b.WriteString("`" + r.Method + " " + r.URL + "`\n\n")
	if r.Summary != "" {
		b.WriteString(r.Summary + "\n\n")
	}
	// Each table carries a title. The parameter and header tables used to start
	// straight with a bare "| Param | Value |" row, so a reader scrolling the
	// exported document could not tell which section the rows belonged to.
	writeMDTitleTable(&b, i18n.T("请求参数（Query）"), "Param", "Value", r.Params)
	if auth := authLabel(r); auth != "" {
		b.WriteString(i18n.T("认证：") + auth + "\n\n")
	}
	writeMDTitleTable(&b, i18n.T("请求头"), "Header", "Value", r.Headers)
	if r.BodyRaw != "" {
		lang := ""
		if r.BodyType == "json" {
			lang = "json"
		}
		b.WriteString("```" + lang + "\n" + r.BodyRaw + "\n```\n\n")
	}
	if len(r.Fields) > 0 {
		b.WriteString("**" + i18n.T("请求体字段") + "**\n\n")
		b.WriteString("| Field | Type | Required | Example |\n| --- | --- | --- | --- |\n")
		for _, f := range r.Fields {
			b.WriteString("| " + EscapeMD(f.Name) + " | " + EscapeMD(f.Type) + " | " + map[bool]string{true: "yes", false: "no"}[f.Required] + " | " + EscapeMD(f.Example) + " |\n")
		}
		b.WriteString("\n")
	}
	writeRespDocMarkdown(&b, r.RespDoc)
	return b.String()
}

// writeMDTitleTable writes one titled key/value table, skipping the whole
// section when every row is a blank or disabled draft.
func writeMDTitleTable(b *strings.Builder, title, keyHead, valHead string, rows []KV) {
	live := make([]KV, 0, len(rows))
	for _, row := range rows {
		if row.Enabled && row.Name != "" {
			live = append(live, row)
		}
	}
	if len(live) == 0 {
		return
	}
	b.WriteString("**" + title + "**\n\n")
	b.WriteString("| " + keyHead + " | " + valHead + " |\n| --- | --- |\n")
	for _, row := range live {
		b.WriteString("| " + EscapeMD(row.Name) + " | " + EscapeMD(row.Value) + " |\n")
	}
	b.WriteString("\n")
}

// writeRespDocMarkdown renders the response-side documentation (respdoc):
// status, content type and JSON root shape, the documented field table,
// response headers and the sample body. Without it a request exported as
// Markdown/HTML/PDF showed only how to call the endpoint and never what it
// returns; the desktop client publishes the same block.
func writeRespDocMarkdown(b *strings.Builder, d *respDoc) {
	if d == nil || d.IsEmpty() {
		return
	}
	b.WriteString("### " + i18n.T("响应") + "\n\n")
	if d.Status != 0 {
		b.WriteString(i18n.Tf("- 状态码：`%d`\n", d.Status))
	}
	if d.ContentType != "" {
		b.WriteString(i18n.Tf("- 内容类型：`%s`\n", d.ContentType))
	}
	if d.Type != "" {
		b.WriteString(i18n.Tf("- 返回结构：`%s`\n", d.Type))
	}
	b.WriteString("\n")
	var params []respParam
	for _, p := range d.Params {
		if p.FieldName != "" {
			params = append(params, p)
		}
	}
	if len(params) > 0 {
		b.WriteString("**" + i18n.T("响应字段") + "**\n\n")
		b.WriteString("| " + i18n.T("字段") + " | " + i18n.T("类型") + " | " + i18n.T("必填") + " | " + i18n.T("说明") + " | " + i18n.T("示例") + " |\n")
		b.WriteString("| --- | --- | --- | --- | --- |\n")
		for _, p := range params {
			b.WriteString("| " + EscapeMD(p.FieldName) + " | " + EscapeMD(p.Type) + " | " + map[bool]string{true: "yes", false: "no"}[p.Required] + " | " + EscapeMD(p.Description) + " | " + EscapeMD(p.Example) + " |\n")
		}
		b.WriteString("\n")
	}
	var headers []KV
	for _, h := range d.Headers {
		if h.Name != "" && h.Enabled {
			headers = append(headers, h)
		}
	}
	if len(headers) > 0 {
		b.WriteString("**" + i18n.T("响应头") + "**\n\n")
		b.WriteString("| Header | Value |\n| --- | --- |\n")
		for _, h := range headers {
			b.WriteString("| " + EscapeMD(h.Name) + " | " + EscapeMD(h.Value) + " |\n")
		}
		b.WriteString("\n")
	}
	if sample := strings.TrimSpace(d.Sample); sample != "" {
		lang := ""
		if d.ContentType == "json" || strings.Contains(strings.ToLower(d.ContentType), "json") {
			lang = "json"
		}
		b.WriteString("**" + i18n.T("响应示例") + "**\n\n```" + lang + "\n" + sample + "\n```\n\n")
	}
}

func ExportMarkdownScope(c *collection, reqs []*Request, docs []*mdDoc) string {
	if c == nil {
		return ""
	}
	var b strings.Builder
	b.WriteString("# " + c.Name + "\n\n")
	for _, r := range reqs {
		b.WriteString(RequestMarkdown(r))
		b.WriteString("\n")
	}
	for _, d := range docs {
		b.WriteString("## " + d.Name + "\n\n" + d.Content + "\n\n")
	}
	return b.String()
}

func EscapeMD(s string) string {
	return strings.ReplaceAll(strings.ReplaceAll(s, "|", `\|`), "\n", " ")
}

func ExportOpenAPI(c *collection) ([]byte, error) {
	if c == nil {
		return nil, errors.New(i18n.T("没有集合"))
	}
	return ExportOpenAPIScope(c, AllRequests(c))
}

func ExportOpenAPIScope(c *collection, reqs []*Request) ([]byte, error) {
	if c == nil {
		return nil, errors.New(i18n.T("没有集合"))
	}
	paths := map[string]any{}
	for _, r := range reqs {
		u := r.URL
		if i := strings.Index(u, "?"); i >= 0 {
			u = u[:i]
		}
		if i := strings.Index(u, "://"); i >= 0 {
			rest := u[i+3:]
			if j := strings.Index(rest, "/"); j >= 0 {
				u = rest[j:]
			}
		}
		// A variable host ("{{host}}/api/users") has no "://": the scheme strip
		// above leaves the whole URL as the path key, which OpenAPI rejects
		// (paths must start with "/"). Drop the leading variable segment so the
		// path key is the real path; a purely relative URL still starts with /.
		if !strings.HasPrefix(u, "/") {
			if i := strings.Index(u, "/"); i >= 0 {
				u = u[i:]
			} else if strings.HasPrefix(u, "{{") {
				// "{{base}}" alone has no path: skip rather than emit an
				// invalid key that is not a path.
				continue
			}
		}
		if u == "" {
			continue
		}
		op := map[string]any{"summary": r.Name, "responses": map[string]any{"200": map[string]any{"description": "OK"}}}
		// Disabled draft rows are skipped the same way the Markdown export
		// skips them: live query parameters are the ones that actually send.
		var ps []any
		for _, p := range r.Params {
			if p.Enabled && p.Name != "" {
				ps = append(ps, map[string]any{"name": p.Name, "in": "query", "schema": map[string]any{"type": "string"}})
			}
		}
		if len(ps) > 0 {
			op["parameters"] = ps
		}
		m := strings.ToLower(r.Method)
		if m == "" {
			m = "get"
		}
		// One OpenAPI path key holds one operation per method, but two requests
		// can share a path on different hosts (test vs prod) — and the host is
		// dropped above to build the key. Overwriting silently lost the first
		// one, so a multi-host collection exported an incomplete document that
		// looked complete. Disambiguate instead of dropping.
		key := u
		pm, _ := paths[key].(map[string]any)
		for n := 2; ; n++ {
			if pm == nil {
				pm = map[string]any{}
				paths[key] = pm
				break
			}
			if _, taken := pm[m]; !taken {
				break
			}
			key = fmt.Sprintf("%s~%d", u, n)
			pm, _ = paths[key].(map[string]any)
		}
		pm[m] = op
	}
	doc := map[string]any{
		"openapi": "3.0.0",
		"info":    map[string]any{"title": c.Name, "version": "1.0.0"},
		"paths":   paths,
	}
	return json.MarshalIndent(doc, "", "  ")
}

// authLabel names the authentication scheme for a document. Only the type is
// written: the token itself must not be copied into an exported document.
func authLabel(r *Request) string {
	t := r.AuthType
	if t == "" || t == "inherit" {
		if r.DefaultAuth == nil {
			return ""
		}
		t = r.DefaultAuth.Type
	}
	switch t {
	case "basic":
		return "Basic"
	case "bearer":
		return "Bearer"
	case "apikey":
		return "API Key"
	}
	return ""
}

// openAPIExample finds a request body sample, trying the three places OpenAPI
// puts one. Order matters: the media-type level is the most specific.
func openAPIExample(media map[string]any) (any, bool) {
	if ex, ok := media["example"]; ok {
		return ex, true
	}
	if schema, ok := media["schema"].(map[string]any); ok {
		if ex, ok := schema["example"]; ok {
			return ex, true
		}
	}
	if examples, ok := media["examples"].(map[string]any); ok {
		// Map iteration is random; sort so the same file always imports the
		// same sample.
		names := make([]string, 0, len(examples))
		for name := range examples {
			names = append(names, name)
		}
		sort.Strings(names)
		for _, name := range names {
			if ex, ok := examples[name].(map[string]any); ok {
				if v, ok := ex["value"]; ok {
					return v, true
				}
			}
		}
	}
	return nil, false
}
