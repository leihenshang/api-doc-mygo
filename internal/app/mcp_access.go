package app

// MCP 工具怎么找到它要操作的对象：集合（可能同名）、请求、文档，以及
// 「这个集合此刻能不能写」的两层判断。与工具注册分开放，mcp_tools.go 才不至于
// 撞上 900 行的约定上限。

import (
	"fmt"
	"path/filepath"
	"strings"

	"api-doc-mygo/internal/redact"
)

func (a *app) mcpCollection(name string) (*collection, error) {
	if name == "" {
		c := a.currentCollection()
		if c == nil {
			return nil, errNotFound(T("没有打开的集合"))
		}
		if !a.mcpRootAllowed(c) {
			return nil, errReadOnly(T("集合未授权：%s"), c.Name)
		}
		return c, nil
	}
	// 多个集合可能同名（或同名目录）：静默取第一个会让调用方改到别的集合上，
	// 所以先收集候选，出现多个就报错并要求用目录区分。
	var matches []*collection
	for _, c := range a.collections {
		// The uid is what a copied prompt carries, so it has to resolve here;
		// name and directory stay for callers that never saw a uid.
		if c.Name == name || c.Dir == name || filepath.Base(c.Dir) == name || (c.UID != "" && c.UID == name) {
			matches = append(matches, c)
		}
	}
	if len(matches) == 0 {
		return nil, errNotFound(fmt.Sprintf(T("集合不存在：%s"), name))
	}
	if len(matches) > 1 {
		// 不按「当前集合优先」猜：同一个名字在不同时刻可能落到不同集合上，
		// 调用方看到的将是随机的行为。要当前集合就别传 collection。
		// 这里只给出目录的末级名：这条错误会原样回给 MCP 客户端，
		// 完整路径会暴露用户机器上的目录结构。
		dirs := make([]string, 0, len(matches))
		for _, c := range matches {
			dirs = append(dirs, redact.Path(c.Dir))
		}
		return nil, errAmbiguous(T("集合名不唯一：%s 对应 %d 个集合，请用目录名指定：%s"),
			name, len(matches), strings.Join(dirs, "、"))
	}
	c := matches[0]
	if !a.mcpRootAllowed(c) {
		return nil, errReadOnly(T("集合未授权：%s"), name)
	}
	return c, nil
}

func (a *app) mcpRequest(c *collection, id string) (*Request, error) {
	if id == "" {
		return nil, errMissingArg(T("缺少请求 id"))
	}
	// Exact identifiers first, then a name only when it is unique — the same
	// rule mcpDoc and mcpFolder follow. Taking the first name match made
	// update_request edit whichever "同名" happened to come first in the walk.
	var named []*Request
	for _, r := range allRequests(c) {
		// UID matches first-class so a copied prompt keeps working after the
		// file is renamed. ID and path stay for existing callers.
		if r.ID == id || (r.UID != "" && r.UID == id) {
			return r, nil
		}
		if r.Name == id {
			named = append(named, r)
		}
	}
	switch len(named) {
	case 1:
		return named[0], nil
	case 0:
		return nil, errNotFound(fmt.Sprintf(T("请求不存在：%s"), id))
	default:
		ids := make([]string, 0, len(named))
		for _, r := range named {
			ids = append(ids, r.ID)
		}
		return nil, errConflict(T("请求名「%s」对应 %d 个请求，请用 id 指定：%s"),
			id, len(named), strings.Join(ids, "、"))
	}
}

// mcpFolder resolves a folder by uid or by its collection-relative path. There
// was no lookup at all before get_folder: folder actions took a path argument,
// which is fine for creating but useless for "find the folder this prompt
// names".
func (a *app) mcpFolder(c *collection, id string) (*folder, error) {
	if id == "" {
		return nil, errMissingArg(T("缺少分组 id"))
	}
	var named []*folder
	for _, f := range allFolders(c) {
		if f.Path == id || (f.UID != "" && f.UID == id) {
			return f, nil
		}
		if f.Name == id {
			named = append(named, f)
		}
	}
	switch len(named) {
	case 1:
		return named[0], nil
	case 0:
		return nil, errNotFound(fmt.Sprintf(T("分组不存在：%s"), id))
	default:
		paths := make([]string, 0, len(named))
		for _, f := range named {
			paths = append(paths, f.Path)
		}
		return nil, errAmbiguous(T("分组名不唯一：%s 对应 %d 个分组，请用路径指定：%s"),
			id, len(named), strings.Join(paths, "、"))
	}
}

// mcpFolderPath turns whatever the caller passed into a collection-relative
// path, which is what the store functions take.
//
// The store only knows paths, so a uid had to be resolved somewhere. Doing it
// here — rather than teaching every store function about uids — keeps one rule:
// a folder argument accepts a uid, a path or a unique name, everywhere.
//
// An empty argument means "the collection root" and stays empty: create_folder
// uses that for a top-level folder, and renaming or deleting the root is not a
// thing, so callers that need a real folder pass require=true.
func (a *app) mcpFolderPath(c *collection, arg string, require bool) (string, error) {
	arg = strings.Trim(strings.TrimSpace(arg), "/")
	if arg == "" {
		if require {
			return "", errMissingArg(T("缺少分组 id"))
		}
		return "", nil
	}
	f, err := a.mcpFolder(c, arg)
	if err != nil {
		return "", err
	}
	return f.Path, nil
}

func (a *app) mcpDoc(c *collection, id string) (*mdDoc, error) {
	if id == "" {
		return nil, errMissingArg(T("缺少文档 id"))
	}
	// 按名字兜底只在唯一时成立：两个分组各有一个「说明」时，静默取第一个
	// 会让 update_doc 改到另一篇文档上。
	var named []*mdDoc
	for _, d := range allDocs(c) {
		if d.ID == id || d.Path == id || (d.UID != "" && d.UID == id) {
			return d, nil
		}
		if d.Name == id {
			named = append(named, d)
		}
	}
	switch len(named) {
	case 1:
		return named[0], nil
	case 0:
		return nil, errNotFound(fmt.Sprintf(T("文档不存在：%s"), id))
	default:
		paths := make([]string, 0, len(named))
		for _, d := range named {
			paths = append(paths, d.Path)
		}
		return nil, errAmbiguous(T("文档名不唯一：%s 对应 %d 个文档，请用路径指定：%s"),
			id, len(named), strings.Join(paths, "、"))
	}
}

func (a *app) requireWritable() error {
	if !a.mcpWritable {
		return errReadOnly("%s", T("MCP 集合写入未启用"))
	}
	return nil
}

// mcpCollectionReadOnly reports whether c is marked read-only. An empty list
// means every accessible collection may be written.
func (a *app) mcpCollectionReadOnly(c *collection) bool {
	if c == nil || len(a.mcpReadOnly) == 0 {
		return false
	}
	for _, root := range a.mcpReadOnly {
		root = strings.TrimSpace(root)
		if root == "" {
			continue
		}
		if root == c.Name || root == c.Dir || (c.Dir != "" && filepath.Base(c.Dir) == root) {
			return true
		}
	}
	return false
}

// requireWritableCollection is the per-collection half of the write switch:
// the global one says "MCP may write at all", this one says "not this
// collection". It runs in the write(...) wrapper so no tool can forget it.
func (a *app) requireWritableCollection(args map[string]any) error {
	name := mcpArgString(args, "collection")
	c, err := a.mcpCollection(name)
	if err != nil {
		// 解析失败留给 Handler 报更贴合工具的错误（有些工具允许空集合）。
		return err
	}
	if a.mcpCollectionReadOnly(c) {
		return errReadOnly(T("集合 %s 被设为只读，MCP 不能写入"), c.Name)
	}
	// A collection opened from a read-only share link carries ReadOnly on the
	// collection, its requests and its docs. Writing it would rewrite the
	// share cache on disk, so the switch check has to cover it too.
	if c.ReadOnly {
		return errReadOnly("%s", T("该集合来自只读分享，不能修改"))
	}
	return nil
}

// requireWritableRequest refuses a write to a request that came from a
// read-only share link. The store's SaveRequest does not check the flag, so the
// guard lives here before any field is touched.
func requireWritableRequest(r *Request) error {
	if r != nil && r.ReadOnly {
		return errReadOnly("%s", T("该请求来自只读分享，不能修改"))
	}
	return nil
}

// requireWritableDoc is requireWritableRequest for a document.
func requireWritableDoc(d *mdDoc) error {
	if d != nil && d.ReadOnly {
		return errReadOnly("%s", T("该文档来自只读分享，不能修改"))
	}
	return nil
}
