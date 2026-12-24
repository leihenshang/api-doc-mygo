// Package redact keeps the real filesystem layout out of everything an MCP
// client, an export or a log line can read.
//
// Collections live at directory paths the user chose, so those paths reveal
// account names, project layouts and sometimes client names. Nothing outside
// the process needs them: an agent addresses a collection by name, an export
// is a document, and a log line has to be diagnosable without them. The one
// exception is the in-app status text, which the user asked for by picking the
// directory and which never leaves the window.
package redact

import (
	"os"
	"path/filepath"
	"strings"
)

// Path replaces a filesystem path with the name of its last element, so
// "/home/alice/work/客服接口" becomes "客服接口". An empty path stays empty,
// and a path that is only separators becomes ".".
//
// This is what API responses, exports and audit records show: a reader who
// knows what they asked for recognises the collection, and nobody learns where
// on disk it sits.
func Path(p string) string {
	p = strings.TrimSpace(p)
	if p == "" {
		return ""
	}
	// filepath.Base handles both separators on Windows and "/" elsewhere; a
	// trailing separator is not a file name, so trim it first.
	p = strings.TrimRight(p, `/\`)
	if p == "" {
		return string(filepath.Separator)
	}
	return filepath.Base(p)
}

// PathOrDash is Path for a field that always shows something: an empty path
// reads as "-" rather than as a missing key.
func PathOrDash(p string) string {
	if s := Path(p); s != "" {
		return s
	}
	return "-"
}

// Error rewrites an error message so every absolute path it mentions is
// reduced to its last element. Errors travel to MCP clients, the status bar and
// the audit log, and an os error like
//
//	open /home/alice/work/api/users.yml: permission denied
//
// carries the whole layout. Only paths that look absolute are rewritten:
// relative names a user passed in are already just names.
func Error(err error) string {
	if err == nil {
		return ""
	}
	return Message(err.Error())
}

// Message is Error for a string that may embed paths.
func Message(s string) string {
	if s == "" {
		return s
	}
	var b strings.Builder
	b.Grow(len(s))
	for i := 0; i < len(s); {
		if !isPathStart(s, i) {
			b.WriteByte(s[i])
			i++
			continue
		}
		end := pathEnd(s, i)
		b.WriteString(Path(s[i:end]))
		i = end
	}
	return b.String()
}

// afterScheme reports whether the token ending at i is a URL scheme's colon,
// as in "http://host/path". A path-like run starts at the colon's slash; that
// is a URL, not a filesystem path, and rewriting it turned "http://x/y" into
// "http:y".
func afterScheme(s string, i int) bool {
	if i <= 0 || s[i-1] != ':' {
		return false
	}
	// Walk back over the scheme name; it is [A-Za-z][A-Za-z0-9+.-]*.
	j := i - 1
	for j > 0 {
		c := s[j-1]
		ok := c >= 'a' && c <= 'z' || c >= 'A' && c <= 'Z' || c >= '0' && c <= '9' ||
			c == '+' || c == '.' || c == '-'
		if !ok {
			break
		}
		j--
	}
	if j == i-1 {
		return false
	}
	first := s[j]
	if !(first >= 'a' && first <= 'z' || first >= 'A' && first <= 'Z') {
		return false
	}
	// "http://" and "https://" are the ones that appear; any scheme followed
	// by "//" is a URL and must survive untouched.
	return strings.HasPrefix(s[i:], "//")
}

// isPathStart reports whether a path begins at i: a drive letter or a
// separator that starts a token, not the middle of a word.
func isPathStart(s string, i int) bool {
	if i > 0 {
		switch s[i-1] {
		case ' ', '\t', '\n', '"', '\'', '(', '=', ':', ',':
		default:
			return false
		}
	}
	if afterScheme(s, i) {
		return false
	}
	if i+1 < len(s) && isDriveLetter(s[i]) && (s[i+1] == ':' || s[i+1] == '\\') {
		return true
	}
	return s[i] == '/'
}

// pathEnd returns where the path starting at i stops: at whitespace, or at a
// delimiter that cannot be part of a file name in a message.
func pathEnd(s string, i int) int {
	j := i
	for j < len(s) {
		c := s[j]
		if c == ' ' || c == '\t' || c == '\n' || c == '"' || c == '\'' ||
			c == ')' || c == '(' || c == ',' || c == ':' && j > i+1 ||
			c == ';' {
			break
		}
		j++
	}
	return j
}

func isDriveLetter(c byte) bool {
	return c >= 'A' && c <= 'Z' || c >= 'a' && c <= 'z'
}

// Home returns the user's home directory, or "" when it cannot be read. It is
// exported for callers that want to blank a home prefix before Path runs.
func Home() string {
	h, err := os.UserHomeDir()
	if err != nil {
		return ""
	}
	return h
}

// Under reports whether p is inside dir. Callers use it to decide whether a
// path may be shown at all: a path inside the collection the user opened is
// the user's own, while one elsewhere is not theirs to see.
func Under(p, dir string) bool {
	if p == "" || dir == "" {
		return false
	}
	rel, err := filepath.Rel(dir, p)
	if err != nil {
		return false
	}
	return rel != ".." && !strings.HasPrefix(rel, ".."+string(filepath.Separator))
}
