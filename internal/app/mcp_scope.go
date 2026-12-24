package app

// MCP 的「侧数据」范围：历史、Cookie 和审计这类不属于某个集合的文件，
// 怎么按已授权的集合收窄。与工具注册分开放，mcp_tools.go 才不至于撞上
// 900 行的约定上限。

import (
	"net/url"
	"strings"

	"api-doc-mygo/internal/redact"
)

// mcpHistoryRows is a.history narrowed to the collections the MCP whitelist
// allows. A row records the collection's directory name and a digest of the
// full path, so the whitelist can be matched against either. Rows with no
// root at all stay visible: their origin cannot be proven, and hiding them
// would look like lost data (the same rule the history pane follows).
func (a *app) mcpHistoryRows() []*result {
	out := make([]*result, 0, len(a.history))
	for _, h := range a.history {
		if h == nil {
			continue
		}
		if h.Root == "" || a.mcpHostAllowedByRoot(h.Root, h.RootKey) {
			out = append(out, h)
		}
	}
	return out
}

// mcpHostAllowedByRoot reports whether a history row's collection is on the
// MCP whitelist. The dir name and the path digest both have to be tried: the
// row stores only the last path element, and two collections can share it.
func (a *app) mcpHostAllowedByRoot(root, rootKey string) bool {
	for _, c := range a.collections {
		if c == nil || !a.mcpRootAllowed(c) {
			continue
		}
		if c.Name == root || (c.Dir != "" && redact.Path(c.Dir) == root) {
			// With a digest on both sides it settles it; a row from before the
			// digest existed falls back to the name.
			if rootKey != "" && scopeKey(c.Dir) != rootKey {
				continue
			}
			return true
		}
	}
	return false
}

// mcpAllowedHosts lists the host names of the URLs the authorized collections
// talk to. Cookie rows are keyed by domain, so this is what narrows the jar to
// the collections the client may see.
func (a *app) mcpAllowedHosts() map[string]bool {
	out := map[string]bool{}
	for _, c := range a.mcpCollections() {
		for _, r := range allRequests(c) {
			if r == nil {
				continue
			}
			if host := urlHost(r.URL); host != "" {
				out[host] = true
			}
		}
	}
	return out
}

// hostAllowed reports whether a cookie domain falls under one of the allowed
// hosts. A cookie with no domain is kept: it is not tied to a site.
func hostAllowed(domain string, hosts map[string]bool) bool {
	domain = strings.ToLower(strings.TrimPrefix(strings.TrimSpace(domain), "."))
	if domain == "" || len(hosts) == 0 {
		return domain == ""
	}
	for host := range hosts {
		if domain == host || strings.HasSuffix(host, "."+domain) || strings.HasSuffix(domain, "."+host) {
			return true
		}
	}
	return false
}

// urlHost is the lower-case host name of a URL, or "" when it has none.
func urlHost(raw string) string {
	u, err := url.Parse(strings.TrimSpace(raw))
	if err != nil {
		return ""
	}
	return strings.ToLower(u.Hostname())
}

// mcpTrashEntrySafe reports whether a trash entry argument names an entry
// inside the collection's .trash directory. Without this, ".." segments or an
// absolute path went straight to os.Stat; a file outside the collection that
// happened to have a matching .origin sidecar could be restored over.
func mcpTrashEntrySafe(entry string) bool {
	entry = strings.TrimSpace(entry)
	if entry == "" {
		return false
	}
	if strings.Contains(entry, `\`) || strings.HasPrefix(entry, "/") {
		return false
	}
	if len(entry) > 1 && entry[1] == ':' {
		return false
	}
	for _, seg := range strings.Split(entry, "/") {
		if seg == ".." || seg == "." {
			return false
		}
	}
	return strings.HasPrefix(entry, ".trash/")
}
