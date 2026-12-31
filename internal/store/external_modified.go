package store

import (
	"crypto/sha256"
	"encoding/hex"
	"fmt"

	"api-doc-mygo/internal/i18n"
)

// ExternalModifiedError is returned by SaveDoc/SaveRequest when the file on
// disk changed since it was loaded (another program, git, or a second window).
// It is a distinct type so callers can map it to CONFLICT and tell the client
// the current version instead of a generic FAILED.
type ExternalModifiedError struct {
	// Path is the collection-relative path of the file that changed.
	Path string
	// CurrentVersion is the content fingerprint of the on-disk body, matching
	// the document version the MCP tools report.
	CurrentVersion string
}

// Error keeps the original human message so existing callers that print the
// error text are unchanged.
func (e *ExternalModifiedError) Error() string {
	return fmt.Sprintf(i18n.T("文件已被其他程序修改，已拒绝覆盖：%s"), e.Path)
}

// docContentVersion is the same 16-hex fingerprint docVersion produces in the
// app layer: sha256 of the body with frontmatter stripped.
func docContentVersion(file []byte) string {
	src := string(file)
	_, body, ok := SplitFrontmatter(src)
	if !ok {
		body = src
	}
	sum := sha256.Sum256([]byte(body))
	return hex.EncodeToString(sum[:8])
}
