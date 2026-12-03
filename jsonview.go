package main

import "api-doc-mygo/internal/jsonview"

// jsonDoc is the formatted response body kept on a tab. Parsing and coloring
// live in internal/jsonview; the tab only caches the last body.
type jsonDoc = jsonview.Doc

// jsonTokens returns the formatted body of tab, parsing it at most once per
// body; ok is false for non-JSON bodies, which the caller draws as plain text.
func (t *tab) jsonTokens(body string) (*jsonDoc, bool) {
	if t.jsonDoc != nil && t.jsonDoc.Body == body {
		return t.jsonDoc, len(t.jsonDoc.Tokens) > 0
	}
	doc, ok := jsonview.Parse(body)
	t.jsonDoc = doc
	return doc, ok
}
