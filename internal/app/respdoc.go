package app

import (
	"api-doc-mygo/internal/model"
	"encoding/json"
	"strings"
)

// respDoc is the response-side documentation stored in a request file's
// top-level `respdoc` block. The shape and the camelCase keys match the
// desktop client (api-doc-go-client ResponseDoc), so both apps read and write
// the same bytes and the sync payload (retType/retParams/retSample/
// retContentType) stays consistent. Unknown keys are kept in raw and written
// back untouched: a newer client may add fields this build does not model.
// response content types, as the desktop client stores them in
// ResponseDoc.ContentType.
const (
	respTypeJSON   = "json"
	respTypeXML    = "xml"
	respTypeHTML   = "html"
	respTypeText   = "text"
	respTypeBinary = "binary"
)

func loadRespDoc(extra map[string]any) *respDoc { return model.LoadRespDoc(extra) }

// respTypeKinds is the one ordered list behind every label lookup. Matching a
// picker's label back to a kind by comparing literal strings only worked in
// Chinese: under English the label is "Text", so picking it produced an empty
// ContentType, while JSON/XML/HTML survived only because they are not
// translated.
var respTypeKinds = []string{respTypeJSON, respTypeXML, respTypeHTML, respTypeText, respTypeBinary}

func respTypeLabels() []string {
	out := make([]string, len(respTypeKinds))
	for i, k := range respTypeKinds {
		out[i] = respTypeName(k)
	}
	return out
}

// respTypeFromName maps a picker label back to its kind by position, which is
// what the picker actually holds, instead of by translated text.
func respTypeFromName(name string) string {
	for i, k := range respTypeKinds {
		if respTypeName(k) == name || k == name {
			return respTypeKinds[i]
		}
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

// detectRespType guesses the documented response type from pasted response
// data: valid JSON objects/arrays become json, XML/HTML become xml/html and
// anything else is text.
func detectRespType(src string) string {
	trimmed := strings.TrimSpace(src)
	if trimmed == "" {
		return ""
	}
	if (trimmed[0] == '{' || trimmed[0] == '[') && json.Valid([]byte(trimmed)) {
		return respTypeJSON
	}
	if strings.HasPrefix(trimmed, "<") {
		lower := strings.ToLower(trimmed)
		if strings.HasPrefix(lower, "<!doctype html") || strings.HasPrefix(lower, "<html") {
			return respTypeHTML
		}
		if _, err := formatXML(trimmed); err == nil {
			return respTypeXML
		}
	}
	return respTypeText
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
