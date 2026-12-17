package app

import (
	"api-doc-mygo/internal/jsonview"
	"api-doc-mygo/internal/xmlview"
)

// jsonDoc is the formatted response body kept on a tab. Parsing and coloring
// live in internal/jsonview; the tab only caches the last body.
type jsonDoc = jsonview.Doc

// jsonTokens returns the formatted body of tab, parsing it at most once per
// body; ok is false for non-JSON bodies, which the caller draws as plain text.
func (t *tab) jsonTokens(body string) (*jsonDoc, bool) {
	if t.jsonDoc != nil && t.jsonDoc.Body == body && t.jsonDoc.Depth == t.jsonTree.depth {
		return t.jsonDoc, t.jsonDoc.OK
	}
	doc, ok := jsonview.ParseDepth(body, t.jsonTree.depth)
	t.jsonDoc = doc
	return doc, ok
}

type xmlDoc = xmlview.Doc

func (t *tab) xmlTokens(body string) (*xmlDoc, bool) {
	if t.xmlDoc != nil && t.xmlDoc.Body == body && t.xmlDoc.Depth == t.jsonTree.depth {
		return t.xmlDoc, t.xmlDoc.OK
	}
	doc, ok := xmlview.ParseDepth(body, t.jsonTree.depth)
	t.xmlDoc = doc
	return doc, ok
}
