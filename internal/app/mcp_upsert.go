package app

// MCP 的幂等导入：按「目录 + 方法 + URL」定位同一个接口。
//
// Agent 反复导入同一份接口清单是常态（改了描述再导一次），逐条 create 只会堆出
// 一串同 URL 的重复接口。upsert 让第二次导入变成更新；dryRun 让调用方先校验再落盘。

import (
	"net/url"
	"reflect"
	"sort"
	"strings"
)

// mcpImportLimit caps one import_requests call. A batch is a screenful of
// interfaces, not a whole API dump that blocks the tool call for minutes.
const mcpImportLimit = 200

// mcpUpsertAction is what one upsert did (or would do, for a dry run).
type mcpUpsertAction struct {
	Action string `json:"action"` // created | updated | unchanged
	ID     string `json:"id,omitempty"`
}

// mcpMatchRequests finds the requests that identify the same interface: same
// folder, same method, same URL — with the query string included.
//
// The query string has to be part of the identity: the editor stores params in
// their own table, so two interfaces on /tasks that differ only by
// ?action=list_network and ?action=list_equipment both have the bare URL in
// r.URL. Matching on the bare URL made the second upsert overwrite the first,
// silently losing an interface. A stored request is compared with its params
// merged in, so a hand-typed URL and a params row agree.
func mcpMatchRequests(c *collection, folder, method, wantURL string) []*Request {
	want := normMatchURL(wantURL)
	var out []*Request
	for _, r := range allRequests(c) {
		if strings.Trim(r.Folder, "/") != folder {
			continue
		}
		if strings.ToUpper(r.Method) != method {
			continue
		}
		got := r.URL
		if q := kvQuery(r.Params); q != "" {
			got = mergeQuery(r.URL, q)
		}
		if normMatchURL(got) != want {
			continue
		}
		out = append(out, r)
	}
	sort.SliceStable(out, func(i, j int) bool { return out[i].ID < out[j].ID })
	return out
}

// mergeQuery merges query into raw: a ? already present is kept and the
// caller's value wins on a duplicate key (the params table is the newer
// intent), replacing the old value instead of appending a second copy. A blind
// append doubled the key once the saved request already carried its params in
// the URL, which broke upsert matching.
func mergeQuery(raw, query string) string {
	if query == "" {
		return raw
	}
	u, err := url.Parse(strings.TrimSpace(raw))
	if err != nil {
		sep := "?"
		if strings.Contains(raw, "?") {
			sep = "&"
		}
		return raw + sep + query
	}
	added, err := url.ParseQuery(query)
	if err != nil {
		sep := "?"
		if strings.Contains(raw, "?") {
			sep = "&"
		}
		return raw + sep + query
	}
	base := u.Query()
	for k, vs := range added {
		base[k] = vs
	}
	u.RawQuery = base.Encode()
	return u.String()
}

// normMatchURL puts a URL in the form the comparison uses: no fragment, and the
// query parameters sorted, so the order the caller happened to write them in is
// not part of the identity.
func normMatchURL(raw string) string {
	u, err := url.Parse(strings.TrimSpace(raw))
	if err != nil {
		return strings.TrimSpace(raw)
	}
	u.Fragment = ""
	q := u.Query()
	u.RawQuery = q.Encode() // Encode sorts by key
	return u.String()
}

// kvQuery renders enabled params as a query string, skipping the editor's blank
// draft row and disabled entries, which are not part of the request's identity.
func kvQuery(params []KV) string {
	v := url.Values{}
	for _, p := range params {
		name := strings.TrimSpace(p.Name)
		if name == "" || !p.Enabled {
			continue
		}
		v.Set(name, p.Value)
	}
	return v.Encode()
}

// mcpUpsertOne creates or updates one request and reports what it did. It does
// not reload: the caller reloads once for the whole call, so a 50-item import
// does not rescan the tree 50 times.
func (a *app) mcpUpsertOne(c *collection, args map[string]any, dryRun bool) (mcpUpsertAction, error) {
	// Resolve a uid or a name to the real folder path. Writing the raw argument
	// created a directory named after the uid, which the tree then showed as a
	// machine-named group. An argument that matches no folder stays as-is: the
	// upsert creates it, which is how importing into a new group works.
	resolved, err := a.resolveArgsFolder(c, args)
	if err != nil {
		return mcpUpsertAction{}, err
	}
	args = resolved
	folder := strings.Trim(mcpArgString(args, "folder"), "/")
	method := strings.ToUpper(mcpArgString(args, "method"))
	if method == "" {
		method = "GET"
	}
	rawURL := mcpArgString(args, "url")
	if rawURL == "" {
		return mcpUpsertAction{}, errMissingArg(T("缺少 url：按「目录 + 方法 + URL」匹配接口"))
	}
	// The query string is part of the identity, and it arrives two ways: in the
	// URL, or in the params table. Merge the incoming params into the URL before
	// comparing, or two interfaces that differ only by ?action=… look identical.
	params, _ := args["params"]
	wantURL := rawURL
	if p := mcpKVs(params); len(p) > 0 {
		if q := kvQuery(p); q != "" {
			wantURL = mergeQuery(rawURL, q)
		}
	}
	matches := mcpMatchRequests(c, folder, method, wantURL)
	switch len(matches) {
	case 0:
		if dryRun {
			return mcpUpsertAction{Action: "created"}, nil
		}
		r := newRequest()
		// 预置的空行是编辑器草稿行，落盘就是垃圾数据（同 create_request）。
		r.Params, r.Headers, r.Vars = nil, nil, nil
		r.UID = newPackageUID("request")
		r.Name = "MCP Request"
		if err := applyRequestArgs(r, args); err != nil {
			return mcpUpsertAction{}, err
		}
		if r.Folder != "" {
			if _, err := ensureFolderPath(c, r.Folder); err != nil {
				return mcpUpsertAction{}, err
			}
		}
		if err := writeImportedRequest(c, r); err != nil {
			return mcpUpsertAction{}, err
		}
		// 让同一批里后面的条目能匹配到它：整棵树的重扫留到最后一次。
		if r.Folder != "" {
			ensureFolder(c, r.Folder)
		}
		attachRequest(c, r)
		return mcpUpsertAction{Action: "created", ID: r.ID}, nil
	case 1:
		r := matches[0]
		if dryRun {
			return mcpUpsertAction{Action: "updated", ID: r.ID}, nil
		}
		// Clone, not a struct copy: RespDoc, GRPC, headers and the other slices
		// are references, so `snap := *r` shared them with r and DeepEqual was
		// always true whenever applyRequestArgs edited in place. An import that
		// only changed the response was reported unchanged and never written.
		snap := r.Clone()
		// Edit a clone and only write it back to the shared request after the
		// save succeeds: a rejected save must not leave the tree holding fields
		// that never reached disk.
		draft := r.Clone()
		if err := applyRequestArgs(draft, args); err != nil {
			return mcpUpsertAction{}, err
		}
		if requestSame(snap, draft) {
			// 同一份内容再导一次不该产生写盘与同步噪声。
			return mcpUpsertAction{Action: "unchanged", ID: r.ID}, nil
		}
		if err := saveRequest(c, draft); err != nil {
			return mcpUpsertAction{}, mapSaveErr(err)
		}
		*r = *draft
		return mcpUpsertAction{Action: "updated", ID: r.ID}, nil
	default:
		ids := make([]string, 0, len(matches))
		for _, r := range matches {
			ids = append(ids, r.ID)
		}
		return mcpUpsertAction{}, errConflict(
			T("同一个「目录 + 方法 + URL」匹配到 %d 个请求，请先用 id 精确指定：%s"),
			len(matches), strings.Join(ids, "、"))
	}
}

// attachRequest puts a freshly written request into the in-memory tree so the
// rest of one batch can match it. The next reload replaces the whole tree.
func attachRequest(c *collection, r *Request) {
	if c == nil || r == nil {
		return
	}
	if r.Folder == "" {
		c.Requests = append(c.Requests, r)
		return
	}
	if f := findFolder(c, r.Folder); f != nil {
		f.Requests = append(f.Requests, r)
	}
}

// requestSame reports whether two requests carry the same content. It exists
// because DeepEqual treats a nil slice and an empty one as different, and the
// two sides disagree by construction: a request read from disk has nil slices
// where none were written, while applyRequestArgs builds empty ones. Comparing
// raw values reported "changed" on every repeat import.
func requestSame(a, b *Request) bool {
	if a == nil || b == nil {
		return a == b
	}
	ac, bc := a.Clone(), b.Clone()
	ac.Params, ac.Headers, ac.BodyForm, ac.Vars = nilIfEmpty(ac.Params), nilIfEmpty(ac.Headers), nilIfEmpty(ac.BodyForm), nilIfEmpty(ac.Vars)
	bc.Params, bc.Headers, bc.BodyForm, bc.Vars = nilIfEmpty(bc.Params), nilIfEmpty(bc.Headers), nilIfEmpty(bc.BodyForm), nilIfEmpty(bc.Vars)
	if len(ac.Fields) == 0 {
		ac.Fields = nil
	}
	if len(bc.Fields) == 0 {
		bc.Fields = nil
	}
	if len(ac.Assertions) == 0 {
		ac.Assertions = nil
	}
	if len(bc.Assertions) == 0 {
		bc.Assertions = nil
	}
	return reflect.DeepEqual(ac, bc)
}

func nilIfEmpty(kvs []KV) []KV {
	if len(kvs) == 0 {
		return nil
	}
	return kvs
}
