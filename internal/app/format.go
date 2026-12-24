package app

import (
	"bytes"
	"encoding/json"
	"encoding/xml"
	"errors"
	"fmt"
	"io"
	"strings"
)

// formatJSON re-indents JSON with two spaces. Empty input is an error so the
// caller can tell "nothing to format" from "already formatted".
func formatJSON(src string) (string, error) {
	trimmed := strings.TrimSpace(src)
	if trimmed == "" {
		return "", errors.New(T("内容为空，没有可格式化的 JSON"))
	}
	var buf bytes.Buffer
	if err := json.Indent(&buf, []byte(trimmed), "", "  "); err != nil {
		return "", fmt.Errorf(T("JSON 解析失败：%w"), err)
	}
	return buf.String(), nil
}

// formatXML re-indents XML. The decoder/encoder pair keeps the declaration and
// comments, and normalizes whitespace-only text nodes away.
func formatXML(src string) (string, error) {
	trimmed := strings.TrimSpace(src)
	if trimmed == "" {
		return "", errors.New(T("内容为空，没有可格式化的 XML"))
	}
	dec := xml.NewDecoder(strings.NewReader(trimmed))
	var buf bytes.Buffer
	enc := xml.NewEncoder(&buf)
	enc.Indent("", "  ")
	elements := 0
	for {
		tok, err := dec.Token()
		if err == io.EOF {
			break
		}
		if err != nil {
			return "", fmt.Errorf(T("XML 解析失败：%w"), err)
		}
		if _, ok := tok.(xml.StartElement); ok {
			elements++
		}
		if err := enc.EncodeToken(tok); err != nil {
			return "", fmt.Errorf(T("XML 解析失败：%w"), err)
		}
	}
	// A document without any element is plain text, not XML; refusing it keeps
	// the "非法内容提示" promise for arbitrary bodies.
	if elements == 0 {
		return "", errors.New(T("内容不是 XML：没有找到任何元素"))
	}
	if err := enc.Flush(); err != nil {
		return "", fmt.Errorf(T("XML 解析失败：%w"), err)
	}
	return buf.String(), nil
}

// formatBody formats by declared kind, or by sniffing when the kind is empty
// or generic (text/raw): JSON first, XML second.
func formatBody(src, kind string) (string, error) {
	switch strings.ToLower(strings.TrimSpace(kind)) {
	case "json":
		return formatJSON(src)
	case "xml", "html":
		if out, err := formatXML(src); err == nil {
			return out, nil
		}
		return formatJSON(src)
	}
	if out, err := formatJSON(src); err == nil {
		return out, nil
	}
	return formatXML(src)
}

// detectBodyType guesses the request body type from pasted text: a valid JSON
// object or array becomes json, anything else is plain text.
func detectBodyType(src string) string {
	trimmed := strings.TrimSpace(src)
	if trimmed == "" {
		return ""
	}
	if (trimmed[0] == '{' || trimmed[0] == '[') && json.Valid([]byte(trimmed)) {
		return "json"
	}
	return "text"
}

// sniffBodyKind guesses the formatter from the response content type so the
// response toolbar can offer one button instead of a menu.
func sniffBodyKind(contentType, body string) string {
	media := strings.ToLower(strings.TrimSpace(strings.Split(contentType, ";")[0]))
	switch {
	case strings.Contains(media, "json"):
		return "json"
	case strings.Contains(media, "xml"), strings.Contains(media, "html"):
		return "xml"
	}
	trimmed := strings.TrimSpace(body)
	if strings.HasPrefix(trimmed, "{") || strings.HasPrefix(trimmed, "[") {
		return "json"
	}
	if strings.HasPrefix(trimmed, "<") {
		return "xml"
	}
	return ""
}
