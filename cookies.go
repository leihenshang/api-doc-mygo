package main

import (
	"encoding/json"
	"net/http"
	"net/url"
	"os"
	"path/filepath"
	"sort"
	"strings"
	"sync"
	"time"
)

// cookieJar is a small persistent http.CookieJar. It stores cookies by
// domain/path/name and writes them to cookies.json unless the user turns
// persistence off.
type cookieJar struct {
	mu      sync.Mutex
	persist bool
	path    string
	items   map[string]*http.Cookie
}

func cookiesPath() (string, error) {
	dir, err := os.UserConfigDir()
	if err != nil {
		return "", err
	}
	return filepath.Join(dir, "api-doc-mygo", "cookies.json"), nil
}

func newCookieJar(persist bool) *cookieJar {
	j := &cookieJar{persist: persist, items: map[string]*http.Cookie{}}
	if !persist {
		return j
	}
	path, err := cookiesPath()
	if err != nil {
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
			j.items[cookieKey(c.Domain, c.Path, c.Name)] = c
		}
	}
	return j
}

func cookieKey(domain, path, name string) string {
	return domain + "|" + path + "|" + name
}

func (j *cookieJar) SetCookies(u *url.URL, cookies []*http.Cookie) {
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
		if copy.Path == "" {
			copy.Path = "/"
		}
		key := cookieKey(copy.Domain, copy.Path, copy.Name)
		if copy.MaxAge < 0 || (!copy.Expires.IsZero() && copy.Expires.Before(time.Now())) {
			delete(j.items, key)
			continue
		}
		j.items[key] = &copy
	}
	j.saveLocked()
}

func (j *cookieJar) Cookies(u *url.URL) []*http.Cookie {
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
		if !copyDomainMatch(host, c.Domain) || !strings.HasPrefix(path, c.Path) {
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

func copyDomainMatch(host, domain string) bool {
	domain = strings.TrimPrefix(strings.ToLower(domain), ".")
	return host == domain || strings.HasSuffix(host, "."+domain)
}

func (j *cookieJar) all() []*http.Cookie {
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

func (j *cookieJar) delete(domain, path, name string) {
	j.mu.Lock()
	defer j.mu.Unlock()
	delete(j.items, cookieKey(domain, path, name))
	j.saveLocked()
}

func (j *cookieJar) clear() {
	j.mu.Lock()
	defer j.mu.Unlock()
	j.items = map[string]*http.Cookie{}
	j.saveLocked()
}

func (j *cookieJar) saveLocked() {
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
