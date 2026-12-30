package app

import (
	"api-doc-mygo/internal/mermaid"

	"github.com/egoist/mygo/ui/markdown"
)

// appMermaidOptions is reused by views outside mdEditor, such as the request
// docs preview.
var appMermaidOptions = mermaid.Options()

// mermaidOptionsForDocs returns a fresh Options with the app's Mermaid hooks;
// callers that add a per-view hook (LoadImage) use this instead of copying the
// shared appMermaidOptions value, whose sync.Map must not be copied.
func mermaidOptionsForDocs() *markdown.Options {
	return mermaid.Options()
}
