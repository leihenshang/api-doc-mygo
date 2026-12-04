package main

import (
	"encoding/json"
	"strings"
)

// respDoc is the response-side documentation stored in a request file's
// top-level `respdoc` block. The shape and the camelCase keys match the
// desktop client (api-doc-go-client ResponseDoc), so both apps read and write
// the same bytes and the sync payload (retType/retParams/retSample/
// retContentType) stays consistent. Unknown keys are kept in raw and written
// back untouched: a newer client may add fields this build does not model.
type respDoc struct {
	Type        string      `json:"type,omitempty"` // JSON root type: object / array
	Params      []respParam `json:"params,omitempty"`
	Sample      string      `json:"sample,omitempty"`
	ContentType string      `json:"contentType,omitempty"` // json / text / xml / html / binary
	Status      int         `json:"status,omitempty"`
	Headers     []KV        `json:"headers,omitempty"`

	raw map[string]any
	// paramRaw keeps the params rows exactly as they were read (camelCase
	// keys, unknown keys and all). mygo does not edit response params, so the
	// original array is written back verbatim instead of re-encoding the rows
	// through a struct that would drop what it does not model.
	paramRaw []any
}

type respParam struct {
	FieldName   string `json:"fieldName"`
	Type        string `json:"type,omitempty"`
	Required    bool   `json:"required,omitempty"`
	Description string `json:"description,omitempty"`
	Example     string `json:"example,omitempty"`
}

// response content types, as the desktop client stores them in
// ResponseDoc.ContentType.
const (
	respTypeJSON   = "json"
	respTypeXML    = "xml"
	respTypeHTML   = "html"
	respTypeText   = "text"
	respTypeBinary = "binary"
)

func respTypeLabels() []string { return []string{"JSON", "XML", "HTML", T("文本"), T("二进制")} }

func respTypeFromName(name string) string {
	switch name {
	case "JSON":
		return respTypeJSON
	case "XML":
		return respTypeXML
	case "HTML":
		return respTypeHTML
	case "文本":
		return respTypeText
	case "二进制":
		return respTypeBinary
	}
	return ""
}

func respTypeName(kind string) string {
	switch kind {
	case respTypeJSON:
		return "JSON"
	case respTypeXML:
		return "XML"
	case respTypeHTML:
		return "HTML"
	case respTypeText:
		return T("文本")
	case respTypeBinary:
		return T("二进制")
	}
	return T("未设置")
}

// loadRespDoc reads the respdoc block from a request file's extras. A missing,
// empty or malformed block returns nil, and a block with only keys this build
// does not model is still kept, so another client's data is never dropped on
// the next save.
func loadRespDoc(extra map[string]any) *respDoc {
	v, ok := extra["respdoc"]
	if !ok || v == nil {
		return nil
	}
	b, err := json.Marshal(v)
	if err != nil {
		return nil
	}
	var d respDoc
	if err := json.Unmarshal(b, &d); err != nil {
		return nil
	}
	if m, ok := v.(map[string]any); ok {
		d.raw = m
		if list, ok := m["params"].([]any); ok {
			d.paramRaw = list
		}
	}
	if d.isEmpty() {
		return nil
	}
	return &d
}

func (d *respDoc) isEmpty() bool {
	if d == nil {
		return true
	}
	if d.Type != "" || d.Sample != "" || d.ContentType != "" || d.Status != 0 || len(d.Params) > 0 || len(d.Headers) > 0 {
		return false
	}
	return len(d.knownKeysOnly()) == 0
}

// knownKeysOnly reports the raw keys this build does not model; a block that
// holds only those is still worth keeping.
func (d *respDoc) knownKeysOnly() []string {
	var out []string
	for k := range d.raw {
		switch k {
		case "type", "params", "sample", "contentType", "status", "headers":
		default:
			out = append(out, k)
		}
	}
	return out
}

// toExtra renders the block for the request file, keeping unknown keys from
// the file it was loaded from.
func (d *respDoc) toExtra() map[string]any {
	out := map[string]any{}
	for k, v := range d.raw {
		out[k] = v
	}
	setOrDelete(out, "type", d.Type)
	switch {
	case len(d.Params) == 0:
		delete(out, "params")
	case len(d.paramRaw) == len(d.Params):
		out["params"] = d.paramRaw
	default:
		out["params"] = paramsToExtra(d.Params)
	}
	setOrDelete(out, "sample", d.Sample)
	setOrDelete(out, "contentType", d.ContentType)
	if d.Status != 0 {
		out["status"] = d.Status
	} else {
		delete(out, "status")
	}
	if len(d.Headers) > 0 {
		out["headers"] = headersToExtra(d.Headers)
	} else {
		delete(out, "headers")
	}
	return out
}

// paramsToExtra renders response fields with the desktop client's camelCase
// keys; it is only used when mygo itself built the rows.
func paramsToExtra(params []respParam) []map[string]any {
	out := make([]map[string]any, 0, len(params))
	for _, p := range params {
		m := map[string]any{"fieldName": p.FieldName}
		if p.Type != "" {
			m["type"] = p.Type
		}
		if p.Required {
			m["required"] = true
		}
		if p.Description != "" {
			m["description"] = p.Description
		}
		if p.Example != "" {
			m["example"] = p.Example
		}
		out = append(out, m)
	}
	return out
}

// headersToExtra renders the header snapshot with the client's key names.
func headersToExtra(headers []KV) []map[string]any {
	out := make([]map[string]any, 0, len(headers))
	for _, h := range headers {
		m := map[string]any{"name": h.Name, "value": h.Value, "enabled": h.Enabled}
		if h.Description != "" {
			m["description"] = h.Description
		}
		if h.Type != "" {
			m["type"] = h.Type
		}
		out = append(out, m)
	}
	return out
}

func setOrDelete(m map[string]any, key, value string) {
	if value == "" {
		delete(m, key)
		return
	}
	m[key] = value
}

// clone keeps a draft from writing through to the saved request before the
// user saves.
func (d *respDoc) clone() *respDoc {
	if d == nil {
		return nil
	}
	c := *d
	c.Params = append([]respParam(nil), d.Params...)
	c.Headers = append([]KV(nil), d.Headers...)
	c.paramRaw = append([]any(nil), d.paramRaw...)
	if d.raw != nil {
		c.raw = make(map[string]any, len(d.raw))
		for k, v := range d.raw {
			c.raw[k] = v
		}
	}
	return &c
}

// ensureRespDoc returns the request's block, creating it on first edit.
func (r *Request) ensureRespDoc() *respDoc {
	if r.RespDoc == nil {
		r.RespDoc = &respDoc{}
	}
	return r.RespDoc
}

// contentTypeHint is what the response badge shows: the actual response's
// media type wins, then the documented one.
func contentTypeHint(res *result, doc *respDoc) string {
	if res != nil && res.ContentType != "" {
		return mediaTypeLabel(res.ContentType)
	}
	if doc != nil && doc.ContentType != "" {
		return respTypeName(doc.ContentType)
	}
	return ""
}

// mediaTypeLabel shortens a Content-Type header to the label used by the badge.
func mediaTypeLabel(ct string) string {
	lower := strings.ToLower(ct)
	switch {
	case strings.Contains(lower, "json"):
		return "JSON"
	case strings.Contains(lower, "xml"):
		return "XML"
	case strings.Contains(lower, "html"):
		return "HTML"
	case ct == "":
		return ""
	case strings.Contains(lower, "text/"), strings.Contains(lower, "x-www-form-urlencoded"):
		return T("文本")
	}
	return T("二进制")
}

// inferRespDoc builds a response doc from a finished response: the content
// type, status and headers snapshot, and the body as the sample. Only the
// headers worth documenting are kept — Date/Server/Length change on every
// call and would make the file a diff noise generator.
func inferRespDoc(res *result) *respDoc {
	if res == nil {
		return nil
	}
	doc := &respDoc{
		Status: res.Status,
		Sample: res.Body,
	}
	switch {
	case res.Binary:
		doc.ContentType = respTypeBinary
	case strings.Contains(strings.ToLower(res.ContentType), "json"):
		doc.ContentType = respTypeJSON
	case strings.Contains(strings.ToLower(res.ContentType), "xml"):
		doc.ContentType = respTypeXML
	case strings.Contains(strings.ToLower(res.ContentType), "html"):
		doc.ContentType = respTypeHTML
	case res.ContentType != "":
		doc.ContentType = respTypeText
	}
	for _, h := range res.Headers {
		switch strings.ToLower(h.Name) {
		case "content-type", "date", "server", "content-length", "transfer-encoding", "connection", "keep-alive", "cache-control", "set-cookie":
			if strings.EqualFold(h.Name, "Content-Type") {
				doc.Headers = append(doc.Headers, h)
			}
			continue
		}
		if h.Name != "" {
			doc.Headers = append(doc.Headers, h)
		}
	}
	if doc.ContentType == respTypeJSON {
		doc.Type = jsonRootType(res.Body)
	}
	return doc
}

// jsonRootType names the JSON root container, as the desktop client stores it
// in ResponseDoc.Type.
func jsonRootType(body string) string {
	trimmed := strings.TrimSpace(body)
	if trimmed == "" {
		return ""
	}
	switch trimmed[0] {
	case '{':
		return "object"
	case '[':
		return "array"
	}
	return ""
}
