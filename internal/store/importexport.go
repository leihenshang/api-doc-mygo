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
					}
				}
			}
			if rb, ok := op["requestBody"].(map[string]any); ok {
				if content, ok := rb["content"].(map[string]any); ok {
					for _, media := range []string{"application/json", "application/x-www-form-urlencoded", "text/plain"} {
						if m, ok := content[media].(map[string]any); ok {
							if ex, ok := m["example"]; ok {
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
	if len(r.Headers) > 0 {
		b.WriteString("| Header | Value |\n| --- | --- |\n")
		for _, h := range r.Headers {
			if h.Enabled && h.Name != "" {
				b.WriteString("| " + EscapeMD(h.Name) + " | " + EscapeMD(h.Value) + " |\n")
			}
		}
		b.WriteString("\n")
	}
	if r.BodyRaw != "" {
		lang := ""
		if r.BodyType == "json" {
			lang = "json"
		}
		b.WriteString("```" + lang + "\n" + r.BodyRaw + "\n```\n\n")
	}
	if len(r.Fields) > 0 {
		b.WriteString("| Field | Type | Required | Example |\n| --- | --- | --- | --- |\n")
		for _, f := range r.Fields {
			b.WriteString("| " + EscapeMD(f.Name) + " | " + EscapeMD(f.Type) + " | " + map[bool]string{true: "yes", false: "no"}[f.Required] + " | " + EscapeMD(f.Example) + " |\n")
		}
		b.WriteString("\n")
	}
	return b.String()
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
		if u == "" {
			continue
		}
		op := map[string]any{"summary": r.Name, "responses": map[string]any{"200": map[string]any{"description": "OK"}}}
		if len(r.Params) > 0 {
			var ps []any
			for _, p := range r.Params {
				if p.Name != "" {
					ps = append(ps, map[string]any{"name": p.Name, "in": "query", "schema": map[string]any{"type": "string"}})
				}
			}
			op["parameters"] = ps
		}
		m := strings.ToLower(r.Method)
		if m == "" {
			m = "get"
		}
		pm, _ := paths[u].(map[string]any)
		if pm == nil {
			pm = map[string]any{}
			paths[u] = pm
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
