package app

// 同步负载落地：把服务端的 group/api/doc 写到集合目录。分发在 applySyncItem，
// 每种实体一个 applySync*；变量与公共默认见 sync_payload_apply_vars.go，
// 拉取时判断本地是否有未推送的修改见 sync_payload_apply_keep.go。

import (
	"encoding/json"
	"fmt"
	"path/filepath"
	"strings"
	"time"

	"api-doc-mygo/internal/explorer"
	"api-doc-mygo/internal/syncing"
)

// osHostname is a variable so tests can pin the device name.
// applySyncItem dispatches one item. Unknown types are counted, not failed:
// a newer server may add entities this build ignores. The binding is what a
// pull needs to tell an untouched local file from one edited since the last
// push, so api and doc items get it.
func (a *app) applySyncItem(col *collection, it syncing.Item, rep *syncReport, b *syncBinding) error {
	switch it.Type {
	case syncing.TypeGroup:
		if it.Op == syncing.OpDelete || it.Deleted {
			return a.applySyncGroupDelete(col, it, rep)
		}
		if _, pending := a.pendingDeleteOf(col, it.UID); pending {
			rep.Skipped++
			return nil
		}
		return a.applySyncGroup(col, it)
	case syncing.TypeAPI:
		if it.Op == syncing.OpDelete || it.Deleted {
			return a.applySyncAPIDelete(col, it, rep)
		}
		if _, pending := a.pendingDeleteOf(col, it.UID); pending {
			// Deleted here and not yet confirmed: bringing it back would undo
			// the user's deletion, so the local intent stays in charge.
			rep.Skipped++
			return nil
		}
		return a.applySyncAPI(col, it, rep, b)
	case syncing.TypeDoc:
		if it.Op == syncing.OpDelete || it.Deleted {
			return a.applySyncDocDelete(col, it, rep)
		}
		if _, pending := a.pendingDeleteOf(col, it.UID); pending {
			rep.Skipped++
			return nil
		}
		return a.applySyncDoc(col, it, rep, b)
	case syncing.TypeVarEnv:
		return a.applySyncEnv(col, it, rep, b)
	case syncing.TypeVariable:
		return a.applySyncVariable(col, it, rep, b)
	case syncing.TypeDefaults:
		dp, err := payloadOf(it)
		if err != nil {
			return err
		}
		if err := a.applySyncDefaults(col, dp); err != nil {
			return err
		}
		rep.Applied++
		return nil
	case syncing.TypeExample:
		if it.Op == syncing.OpDelete || it.Deleted {
			return a.applySyncExampleDelete(col, it, rep, b)
		}
		return a.applySyncExample(col, it, rep)
	default:
		// doc assets are outside this build's sync scope.
		rep.Skipped++
		return nil
	}
}

func payloadOf(it syncing.Item) (syncing.Payload, error) {
	var p syncing.Payload
	if len(it.Payload) == 0 {
		return p, nil
	}
	err := json.Unmarshal(it.Payload, &p)
	return p, err
}

// applySyncGroup creates or updates a folder, addressed by uid so a rename or
// move on the server does not duplicate the tree locally.
func (a *app) applySyncGroup(col *collection, it syncing.Item) error {
	p, err := payloadOf(it)
	if err != nil {
		return err
	}
	title := strings.TrimSpace(p.Title)
	if title == "" {
		title = T("未命名分组")
	}
	if f := findFolderByUID(col, it.UID); f != nil {
		// Follow a rename and a parent change.
		if p.Title != "" && p.Title != f.Name {
			if _, err := renameFolder(col, f, p.Title); err == nil {
				a.reloadCollectionQuiet(col)
			}
		}
		return nil
	}
	parent := ""
	if p.PID != "" {
		if pf := findFolderByUID(col, p.PID); pf != nil {
			parent = pf.Path
		}
	}
	rel, err := createFolderForSync(col, parent, title)
	if err != nil {
		return err
	}
	// Stamp the server's uid onto the new folder.yml, so nested items that
	// reference it resolve on the next pass.
	path := filepath.Join(col.Dir, filepath.FromSlash(rel), "folder.yml")
	ff, err := explorer.ReadFolder(path)
	if err == nil {
		ff.Meta.UID = it.UID
		_ = explorer.WriteFolder(path, ff)
	}
	a.reloadCollectionQuiet(col)
	return nil
}

// applySyncGroupDelete removes an empty folder the server deleted. A folder
// that still holds requests, docs or child folders is kept with an error: only
// empty-folder deletions are propagated, and silently wiping local content
// from a pull would be worse than staying visibly out of sync.
func (a *app) applySyncGroupDelete(col *collection, it syncing.Item, rep *syncReport) error {
	f := findFolderByUID(col, it.UID)
	if f == nil {
		_ = a.dropPendingDelete(col, it.UID)
		rep.Skipped++
		return nil
	}
	if len(f.Requests) > 0 || len(f.Docs) > 0 || len(f.Children) > 0 {
		rep.Skipped++
		rep.Errors = append(rep.Errors, Tf("分组 %s 在服务器已删除但本地仍非空，已保留本地内容", f.Name))
		return nil
	}
	_ = a.dropPendingDelete(col, it.UID)
	if _, err := deleteFolder(col, f); err != nil {
		return err
	}
	rep.Deleted++
	a.reloadCollectionQuiet(col)
	return nil
}

// applySyncAPI creates or updates a request. Creation derives the file name
// from the server name; updates keep the local file (the path is the tree's
// identity) and only rewrite content.
//
// An update never overwrites edits this device has not pushed yet: those would
// vanish with no copy anywhere, because a pull is not a conflict. The local
// file stays, and the server's version is saved beside it for a manual merge.
func (a *app) applySyncAPI(col *collection, it syncing.Item, rep *syncReport, b *syncBinding) error {
	p, err := payloadOf(it)
	if err != nil {
		return err
	}
	if r := findRequestByUID(col, it.UID); r != nil {
		if !requestDiffers(r, p) {
			// The server version says nothing the local file does not already
			// have: rewriting it would only touch the mtime.
			return nil
		}
		if requestDirty(r, b) {
			return a.keepLocalRequest(col, r, p, b, rep, it.ItemRev)
		}
		if err := a.overwriteRequestFromPayload(col, r, p); err != nil {
			return err
		}
		a.saveBaseline(col, bindingSourceID(b), baselineSnapshot{
			Kind: syncing.TypeAPI, UID: r.UID, Name: r.Name, Payload: p, SavedAt: time.Now(),
		})
		rep.Applied++
		a.reloadCollectionQuiet(col)
		return nil
	}
	folder := ""
	if p.GroupUID != "" {
		if f := findFolderByUID(col, p.GroupUID); f != nil {
			folder = f.Path
		}
	}
	name := strings.TrimSpace(p.Name)
	if name == "" {
		name = T("未命名请求")
	}
	r, err := createRequest(col, folder, safeEntryName(name))
	if err != nil {
		return err
	}
	r.UID = it.UID
	if p.Method != "" {
		r.Method = strings.ToUpper(p.Method)
	}
	r.URL = p.URL
	applyLifecycle(r, p.ApiStatus, p.Version, p.DeprecatedAt)
	applyRequestExtra(r, p.Extra)
	if err := saveRequest(col, r); err != nil {
		return err
	}
	a.saveBaseline(col, bindingSourceID(b), baselineSnapshot{
		Kind: syncing.TypeAPI, UID: r.UID, Name: r.Name, Payload: p, SavedAt: time.Now(),
	})
	rep.Applied++
	a.reloadCollectionQuiet(col)
	return nil
}

// overwriteRequestFromPayload writes the server's fields into r and saves it. A
// pull does this to a file nobody edited here; the conflict panel does it when
// the user picks the server's side.
func (a *app) overwriteRequestFromPayload(col *collection, r *Request, p syncing.Payload) error {
	if r == nil {
		return nil
	}
	if p.Name != "" {
		r.Name = p.Name
	}
	if p.Method != "" {
		r.Method = strings.ToUpper(p.Method)
	}
	if p.URL != "" {
		r.URL = p.URL
	}
	// Lifecycle is server-owned: copy it down, never push it back.
	applyLifecycle(r, p.ApiStatus, p.Version, p.DeprecatedAt)
	applyRequestExtra(r, p.Extra)
	setEditHistorySource("同步")
	defer setEditHistorySource("")
	if err := saveRequest(col, r); err != nil {
		return fmt.Errorf("%s：%w", r.Name, err)
	}
	return nil
}

// overwriteDocFromPayload is overwriteRequestFromPayload for a document.
func (a *app) overwriteDocFromPayload(col *collection, d *mdDoc, p syncing.Payload) error {
	if d == nil {
		return nil
	}
	if p.Content != "" {
		d.Content = p.Content
	}
	if p.DocSeq != 0 {
		d.Seq = p.DocSeq
	}
	setEditHistorySource("同步")
	defer setEditHistorySource("")
	return saveDoc(col, d)
}

// applySyncAPIDelete removes a request the server deleted.
func (a *app) applySyncAPIDelete(col *collection, it syncing.Item, rep *syncReport) error {
	r := findRequestByUID(col, it.UID)
	if r == nil {
		// Both sides deleted it: nothing left to send, so drop the intent.
		_ = a.dropPendingDelete(col, it.UID)
		rep.Skipped++
		return nil
	}
	for _, ex := range loadResponseExamples(col, r) {
		_ = deleteResponseExample(col, r, ex.UID)
	}
	if err := deleteRequestFile(col, r); err != nil {
		return err
	}
	_ = a.dropPendingDelete(col, it.UID)
	rep.Deleted++
	a.reloadCollectionQuiet(col)
	return nil
}

// applySyncDoc creates or updates a markdown document. The uid is the
// document's ID (frontmatter uid), so the same rule applies as for requests:
// an update never overwrites local edits that were never pushed.
func (a *app) applySyncDoc(col *collection, it syncing.Item, rep *syncReport, b *syncBinding) error {
	p, err := payloadOf(it)
	if err != nil {
		return err
	}
	if d := findDocByUID(col, it.UID); d != nil {
		contentChanged := p.Content != "" && p.Content != d.Content
		seqChanged := p.DocSeq != 0 && p.DocSeq != d.Seq
		if !contentChanged && !seqChanged {
			return nil
		}
		if a.docDirty(col, d, b) {
			return a.keepLocalDoc(col, d, p, b, rep, it.ItemRev)
		}
		if err := a.overwriteDocFromPayload(col, d, p); err != nil {
			return err
		}
		a.saveBaseline(col, bindingSourceID(b), baselineSnapshot{
			Kind: syncing.TypeDoc, UID: d.ID, Name: d.Name, Payload: p, SavedAt: time.Now(),
		})
		rep.Applied++
		a.reloadCollectionQuiet(col)
		return nil
	}
	name := strings.TrimSpace(p.Title)
	if name == "" {
		name = T("未命名文档")
	}
	folder := ""
	if p.GroupUID != "" {
		if f := findFolderByUID(col, p.GroupUID); f != nil {
			folder = f.Path
		}
	}
	d, err := createDoc(col, folder, safeEntryName(name))
	if err != nil {
		return err
	}
	d.ID = it.UID
	d.Content = p.Content
	if p.DocSeq != 0 {
		d.Seq = p.DocSeq
	}
	if err := saveDoc(col, d); err != nil {
		return err
	}
	a.saveBaseline(col, bindingSourceID(b), baselineSnapshot{
		Kind: syncing.TypeDoc, UID: d.ID, Name: d.Name, Payload: p, SavedAt: time.Now(),
	})
	rep.Applied++
	a.reloadCollectionQuiet(col)
	return nil
}

func (a *app) applySyncDocDelete(col *collection, it syncing.Item, rep *syncReport) error {
	d := findDocByUID(col, it.UID)
	if d == nil {
		_ = a.dropPendingDelete(col, it.UID)
		rep.Skipped++
		return nil
	}
	if err := deleteDocFile(col, d); err != nil {
		return err
	}
	_ = a.dropPendingDelete(col, it.UID)
	rep.Deleted++
	a.reloadCollectionQuiet(col)
	return nil
}
