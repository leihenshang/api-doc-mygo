package app

import (
	"api-doc-mygo/internal/mermaid"

	"github.com/egoist/mygo/ui/markdown"
)

// appMermaidOptions is reused by views outside mdEditor, such as the request
// docs preview.
var appMermaidOptions = mermaid.Options()

// mermaidOptionsForDocs returns a fresh Options with the app's Mermaid hooks;
// callers that add a per-view hook (LoadImage) or hold a view of their own use
// this instead of sharing appMermaidOptions, whose image cache belongs to the
// views that already share it.
func mermaidOptionsForDocs() *markdown.Options {
	return mermaid.Options()
}
