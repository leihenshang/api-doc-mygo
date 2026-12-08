package app

// MCP 的幂等导入：按「目录 + 方法 + URL」定位同一个接口。
//
// Agent 反复导入同一份接口清单是常态（改了描述再导一次），逐条 create 只会堆出
// 一串同 URL 的重复接口。upsert 让第二次导入变成更新；dryRun 让调用方先校验再落盘。

import (
	"errors"
	"fmt"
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
// folder, same method, same URL. The match is exact on purpose — a fuzzy one
// would silently rewrite a neighbouring interface.
func mcpMatchRequests(c *collection, folder, method, url string) []*Request {
	var out []*Request
	for _, r := range allRequests(c) {
		if strings.Trim(r.Folder, "/") != folder {
			continue
		}
		if strings.ToUpper(r.Method) != method {
			continue
		}
		if r.URL != url {
			continue
		}
		out = append(out, r)
	}
	sort.SliceStable(out, func(i, j int) bool { return out[i].ID < out[j].ID })
	return out
}

// mcpUpsertOne creates or updates one request and reports what it did. It does
// not reload: the caller reloads once for the whole call, so a 50-item import
// does not rescan the tree 50 times.
func (a *app) mcpUpsertOne(c *collection, args map[string]any, dryRun bool) (mcpUpsertAction, error) {
	folder := strings.Trim(mcpArgString(args, "folder"), "/")
	method := strings.ToUpper(mcpArgString(args, "method"))
	if method == "" {
		method = "GET"
	}
	url := mcpArgString(args, "url")
	if url == "" {
		return mcpUpsertAction{}, errors.New(T("缺少 url：按「目录 + 方法 + URL」匹配接口"))
	}
	matches := mcpMatchRequests(c, folder, method, url)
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
		applyRequestArgs(r, args)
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
		snap := *r
		applyRequestArgs(r, args)
		if reflect.DeepEqual(snap, *r) {
			// 同一份内容再导一次不该产生写盘与同步噪声。
			return mcpUpsertAction{Action: "unchanged", ID: r.ID}, nil
		}
		if err := saveRequest(c, r); err != nil {
			return mcpUpsertAction{}, err
		}
		return mcpUpsertAction{Action: "updated", ID: r.ID}, nil
	default:
		ids := make([]string, 0, len(matches))
		for _, r := range matches {
			ids = append(ids, r.ID)
		}
		return mcpUpsertAction{}, fmt.Errorf(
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
