package Send

import (
	"encoding/json"
	"net"
	"net/http"
	"net/url"
	"os"
	"path/filepath"
	"sort"
	"strings"
	"sync"
	"time"
)

// CookieJar is a small persistent http.CookieJar. It stores cookies by
// domain/path/name and writes them to cookies.json unless the user turns
// persistence off.
type CookieJar struct {
	mu      sync.Mutex
	persist bool
	path    string
	items   map[string]*http.Cookie
}

// NewCookieJar keeps cookies in memory, and on disk when persist is set: path
// is where, worked out by the caller so this package does not need to know the
// app's config directory.
// Persists reports whether cookies are written to disk. Read under the lock so
// a caller can observe the switch SetPersist makes.
func (j *CookieJar) Persists() bool {
	if j == nil {
		return false
	}
	j.mu.Lock()
	defer j.mu.Unlock()
	return j.persist
}

// SetPersist switches persistence at runtime.
//
// The settings dialog used to rebuild only the HTTP client, and clientOptions
// carries PersistCookies while the jar itself is created once at startup — so
// toggling "不持久化 Cookie" and pressing 保存 changed nothing until a restart.
// Switching in place also keeps the cookies already collected this session,
// which rebuilding the jar would drop.
func (j *CookieJar) SetPersist(persist bool, path string) {
	if j == nil {
		return
	}
	j.mu.Lock()
	j.persist = persist
	j.path = path
	j.mu.Unlock()
	if !persist && path != "" {
		// Leaving persistence on means the file on disk is now stale; remove it
		// so the next launch does not read back the cookies the user just asked
		// to stop saving.
		_ = os.Remove(path)
	}
}

func NewCookieJar(persist bool, path string) *CookieJar {
	j := &CookieJar{persist: persist, items: map[string]*http.Cookie{}}
	if !persist || path == "" {
		return j
	}
	j.path = path
	b, err := os.ReadFile(path)
	if err != nil {
		return j
	}
	var rows []*http.Cookie
	if json.Unmarshal(b, &rows) != nil {
		return j
	}
	for _, c := range rows {
		if c != nil && c.Name != "" {
			j.items[CookieKey(c.Domain, c.Path, c.Name)] = c
		}
	}
	return j
}

func CookieKey(domain, path, name string) string {
	return domain + "|" + path + "|" + name
}

func (j *CookieJar) SetCookies(u *url.URL, cookies []*http.Cookie) {
	j.mu.Lock()
	defer j.mu.Unlock()
	host := strings.ToLower(u.Hostname())
	for _, c := range cookies {
		if c == nil || c.Name == "" {
			continue
		}
		copy := *c
		if copy.Domain == "" {
			copy.Domain = host
		}
		copy.Domain = strings.TrimPrefix(strings.ToLower(copy.Domain), ".")
		if !CopyDomainMatch(host, copy.Domain) {
			continue
		}
		if copy.Path == "" {
			copy.Path = "/"
		}
		key := CookieKey(copy.Domain, copy.Path, copy.Name)
		if copy.MaxAge < 0 || (!copy.Expires.IsZero() && copy.Expires.Before(time.Now())) {
			delete(j.items, key)
			continue
		}
		j.items[key] = &copy
	}
	j.SaveLocked()
}

func (j *CookieJar) Cookies(u *url.URL) []*http.Cookie {
	j.mu.Lock()
	defer j.mu.Unlock()
	host := strings.ToLower(u.Hostname())
	path := u.Path
	if path == "" {
		path = "/"
	}
	secure := u.Scheme == "https"
	var out []*http.Cookie
	for _, c := range j.items {
		if !CopyDomainMatch(host, c.Domain) || !cookiePathMatch(path, c.Path) {
			continue
		}
		if c.Secure && !secure {
			continue
		}
		if !c.Expires.IsZero() && c.Expires.Before(time.Now()) {
			continue
		}
		out = append(out, c)
	}
	sort.Slice(out, func(i, k int) bool {
		if out[i].Path != out[k].Path {
			return len(out[i].Path) > len(out[k].Path)
		}
		return out[i].Name < out[k].Name
	})
	return out
}

func CopyDomainMatch(host, domain string) bool {
	if host == "" || domain == "" {
		return false
	}
	host = strings.ToLower(host)
	domain = strings.TrimPrefix(strings.ToLower(domain), ".")
	// An IP is one host, not a label suffix: 127.0.0.1 must not domain-match
	// 0.1, which plain suffix comparison would allow.
	if net.ParseIP(host) != nil || net.ParseIP(domain) != nil {
		return host == domain
	}
	return host == domain || strings.HasSuffix(host, "."+domain)
}

// cookiePathMatch keeps cookie paths on segment boundaries (RFC 6265 §5.1.4),
// so a cookie scoped to /api is not sent to /apiv2/list.
func cookiePathMatch(path, cookiePath string) bool {
	if cookiePath == "" {
		cookiePath = "/"
	}
	if path == cookiePath {
		return true
	}
	if !strings.HasPrefix(path, cookiePath) {
		return false
	}
	return strings.HasSuffix(cookiePath, "/") || path[len(cookiePath)] == '/'
}

// Count returns how many cookies are stored, without copying or sorting. The
// response pane asks for this every frame; All() allocates a slice and sorts
// it, which is wasted work when only the number is shown.
func (j *CookieJar) Count() int {
	j.mu.Lock()
	defer j.mu.Unlock()
	return len(j.items)
}

func (j *CookieJar) All() []*http.Cookie {
	j.mu.Lock()
	defer j.mu.Unlock()
	out := make([]*http.Cookie, 0, len(j.items))
	for _, c := range j.items {
		out = append(out, c)
	}
	sort.Slice(out, func(i, k int) bool {
		if out[i].Domain != out[k].Domain {
			return out[i].Domain < out[k].Domain
		}
		if out[i].Name != out[k].Name {
			return out[i].Name < out[k].Name
		}
		return out[i].Path < out[k].Path
	})
	return out
}

func (j *CookieJar) Delete(domain, path, name string) {
	j.mu.Lock()
	defer j.mu.Unlock()
	delete(j.items, CookieKey(domain, path, name))
	j.SaveLocked()
}

func (j *CookieJar) Clear() {
	j.mu.Lock()
	defer j.mu.Unlock()
	j.items = map[string]*http.Cookie{}
	j.SaveLocked()
}

func (j *CookieJar) SaveLocked() {
	if !j.persist || j.path == "" {
		return
	}
	rows := make([]*http.Cookie, 0, len(j.items))
	for _, c := range j.items {
		rows = append(rows, c)
	}
	b, err := json.MarshalIndent(rows, "", "  ")
	if err != nil {
		return
	}
	if os.MkdirAll(filepath.Dir(j.path), 0o700) != nil {
		return
	}
	tmp := j.path + ".tmp"
	if os.WriteFile(tmp, b, 0o600) == nil {
		_ = os.Rename(tmp, j.path)
	}
}
