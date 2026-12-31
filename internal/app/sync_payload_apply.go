package app

// 同步负载落地：把服务端的 group/api/doc 写到集合目录。分发在 applySyncItem，
// 每种实体一个 applySync*；变量与公共默认见 sync_payload_apply_vars.go，
// 拉取时判断本地是否有未推送的修改见 sync_payload_apply_keep.go。

import (
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"strconv"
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
		return a.applySyncGroup(col, it, rep, b)
	case syncing.TypeAPI:
		if it.Op == syncing.OpDelete || it.Deleted {
			return a.applySyncAPIDelete(col, it, rep, b)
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
			return a.applySyncDocDelete(col, it, rep, b)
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
		return a.applySyncExample(col, it, rep, b)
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
func (a *app) applySyncGroup(col *collection, it syncing.Item, rep *syncReport, b *syncBinding) error {
	p, err := payloadOf(it)
	if err != nil {
		return err
	}
	title := strings.TrimSpace(p.Title)
	if title == "" {
		title = T("未命名分组")
	}
	parentUID := strings.TrimSpace(p.PID)
	if f := findFolderByUID(col, it.UID); f != nil {
		// Follow a rename and a parent change.
		if p.Title != "" && p.Title != f.Name {
			if _, err := renameFolder(col, f, p.Title); err == nil {
				// The directory name changed; items under it moved with it.
				a.reloadCollectionQuiet(col)
			}
		}
		// Resolve the parent by uid after a possible rename reload: the folder
		// pointer from before the move no longer names the current path.
		cur := findFolderByUID(col, it.UID)
		if cur == nil {
			return nil
		}
		parentPath := ""
		if parentUID != "" {
			if pf := findFolderByUID(col, parentUID); pf != nil {
				parentPath = pf.Path
			}
		}
		curParent := filepath.ToSlash(filepath.Dir(filepath.FromSlash(cur.Path)))
		if curParent == "." {
			curParent = ""
		}
		// A server-side parent change moves the directory under the new parent.
		// An unknown parent uid (parent group not yet pulled) leaves it where it is.
		parentKnown := parentUID == "" || findFolderByUID(col, parentUID) != nil
		if parentKnown && parentPath != curParent {
			if _, err := moveFolderBetweenCollections(col, cur.Path, col, parentPath); err == nil {
				a.reloadCollectionQuiet(col)
			}
		}
		if nf := findFolderByUID(col, it.UID); nf != nil && b != nil {
			recordGroupPushed(col, b, nf)
		}
		return nil
	}
	parent := ""
	if parentUID != "" {
		if pf := findFolderByUID(col, parentUID); pf != nil {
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
	// Patch the in-memory tree instead of reloading the whole collection per
	// row: a page of 200 pulled folders re-scanned every file 200 times, and
	// the cost grew with the square of the page. The end-of-page reload
	// (pullChanges/pullSnapshot) still reconciles the tree with disk.
	seq := 0
	if ff != nil {
		seq = ff.Info.Seq
	}
	attachFolderInMemory(col, parent, rel, title, it.UID, seq)
	if nf := findFolderByUID(col, it.UID); nf != nil && b != nil {
		recordGroupPushed(col, b, nf)
	}
	rep.Applied++
	return nil
}

// attachFolderInMemory adds a freshly created folder to the live tree so later
// rows in the same page resolve it (nested groups, group_uid for requests and
// docs) without a full re-scan.
func attachFolderInMemory(col *collection, parent, rel, name, uid string, seq int) {
	if col == nil || findFolderByUID(col, uid) != nil {
		return
	}
	nf := &folder{UID: uid, Name: name, Path: rel, Seq: seq}
	if parent == "" {
		col.Folders = append(col.Folders, nf)
		return
	}
	if pf := findFolder(col, parent); pf != nil {
		pf.Children = append(pf.Children, nf)
		return
	}
	col.Folders = append(col.Folders, nf)
}

// recordGroupPushed records a pulled folder in the push baseline (same hash
// shape as pushGroups): without it the first push after a pull re-sends every
// pulled group, and a device that only ever pulled cannot tell an untouched
// file from a local edit.
func recordGroupPushed(col *collection, b *syncBinding, f *folder) {
	if b == nil || f == nil || f.UID == "" {
		return
	}
	if b.Pushed == nil {
		b.Pushed = map[string]string{}
	}
	parent := ""
	if parentPath := filepath.ToSlash(filepath.Dir(filepath.FromSlash(f.Path))); parentPath != "." {
		parent = folderUIDForPath(col, parentPath)
	}
	b.Pushed["group:"+f.UID] = syncVarHash(f.UID, f.Name, f.Path, parent, strconv.Itoa(f.Seq))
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
		// The server omits group_uid when the item moved back to the root. A
		// payload that used to carry a group and no longer does is a move to
		// the root; move the local file too.
		if p.GroupUID == "" && r.Folder != "" {
			if base, ok := a.baselineFor(col, bindingSourceID(b), syncing.TypeAPI, r.UID); ok && base.Payload.GroupUID != "" {
				if newID, err := moveRequestFile(col, r, ""); err == nil {
					r.ID, r.Folder = newID, ""
				}
			}
		}
		if err := a.overwriteRequestFromPayload(col, r, p); err != nil {
			return err
		}
		// A pull brings the local file in line with the server, so the push
		// baseline must point at the new content: leaving no baseline made a
		// device that only ever pulled treat later local edits as untouched and
		// let the server overwrite them silently, and its next push re-sent
		// everything it had just pulled.
		if b != nil {
			if b.Pushed == nil {
				b.Pushed = map[string]string{}
			}
			b.Pushed[r.UID] = syncRequestHash(r)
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
	if b != nil {
		if b.Pushed == nil {
			b.Pushed = map[string]string{}
		}
		b.Pushed[r.UID] = syncRequestHash(r)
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
	if p.Name != "" && p.Name != r.Name {
		// A server-side rename renames the local file too so the tree label
		// and path stay in step; a name clash or invalid name keeps the path
		// and only updates the display name.
		if err := renameRequestFile(col, r, p.Name); err != nil {
			r.Name = p.Name
		}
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
	// A server-side move (另一台设备或 Web 换了所属分组) has to move the local
	// file too: the tree's folder membership comes from the file path, and
	// keeping the old path would show the request under the old group.
	if p.GroupUID != "" {
		if f := findFolderByUID(col, p.GroupUID); f != nil && f.Path != r.Folder {
			if newID, err := moveRequestFile(col, r, f.Path); err == nil {
				r.ID = newID
				r.Folder = f.Path
			}
		}
	} else if p.GroupUID == "" && p.Name != "" && r.Folder != "" {
		// The server says the request is ungrouped (no group_uid in the payload):
		// move it back to the collection root only when the payload explicitly
		// has no group and this is an update from a server that had one before;
		// leave local placement for partial payloads that simply omit it.
	}
	// A rename or move above rewrote the file on disk; the guard hash read at
	// load time no longer matches it, so refresh before the content save or
	// saveRequest rejects its own rename as an external edit.
	if b, err := os.ReadFile(filepath.Join(col.Dir, filepath.FromSlash(r.ID))); err == nil {
		r.DiskHash = fileHash(b)
	}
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
	title := strings.TrimSpace(p.Title)
	if title == "" {
		title = strings.TrimSpace(p.Name)
	}
	if title != "" && title != d.Name {
		// Rename the disk file so the tree label and path stay in step with
		// the server; a failure keeps the content update rather than drop it.
		if err := renameDocFile(col, d, title); err != nil {
			d.Name = title
		}
	}
	if p.GroupUID != "" {
		if f := findFolderByUID(col, p.GroupUID); f != nil && f.Path != d.Folder {
			if err := moveDocFile(col, d, f.Path); err == nil {
				d.Folder = f.Path
			}
		}
	}
	setEditHistorySource("同步")
	defer setEditHistorySource("")
	return saveDoc(col, d)
}

// findDocFolderUID returns the folder uid the document currently sits under.
func findDocFolderUID(col *collection, d *mdDoc) string {
	if d == nil || d.Folder == "" {
		return ""
	}
	return folderUIDForPath(col, d.Folder)
}

// applySyncAPIDelete removes a request the server deleted.
func (a *app) applySyncAPIDelete(col *collection, it syncing.Item, rep *syncReport, b *syncBinding) error {
	r := findRequestByUID(col, it.UID)
	if r == nil {
		// Both sides deleted it: nothing left to send, so drop the intent.
		_ = a.dropPendingDelete(col, it.UID)
		rep.Skipped++
		return nil
	}
	// A teammate deleted the item while this device has unpushed edits: a pull
	// must not silently destroy the edit. Keep the local file, record a delete
	// conflict so the user can choose to restore it (use mine) or drop it
	// (use server).
	if requestDirty(r, b) {
		return a.keepLocalOnServerDelete(col, r, nil, b, rep, syncing.TypeAPI)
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

// keepLocalOnServerDelete keeps a locally edited item the server deleted and
// records a conflict row so the choice is explicit (restore / accept delete).
func (a *app) keepLocalOnServerDelete(col *collection, r *Request, d *mdDoc, b *syncBinding, rep *syncReport, kind string) error {
	rep.Kept++
	cf := syncConflict{Kind: kind, Reason: T("服务器已删除，但本地有未推送的修改"), FromPull: true, ServerDeleted: true}
	if kind == syncing.TypeAPI {
		cf.UID, cf.Name = r.UID, conflictName(r.Name, r.UID)
		if payload, err := syncPayloadFor(col, r); err == nil {
			cf.Local = prettyJSON(payload)
		}
	} else {
		cf.UID, cf.Name = d.ID, conflictName(d.Name, d.ID)
		cf.Local = d.Content
	}
	a.persistConflictRecord(col, &cf, bindingSourceID(b))
	rep.Errors = append(rep.Errors, Tf("服务器已删除 %s，但本地有未推送的修改，已保留本地并等待你选择", cf.Name))
	recordConflict(rep, cf)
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
		title := strings.TrimSpace(p.Title)
		if title == "" {
			title = strings.TrimSpace(p.Name)
		}
		contentChanged := p.Content != "" && p.Content != d.Content
		seqChanged := p.DocSeq != 0 && p.DocSeq != d.Seq
		titleChanged := title != "" && title != d.Name
		groupChanged := p.GroupUID != "" && findDocFolderUID(col, d) != p.GroupUID
		if !contentChanged && !seqChanged && !titleChanged && !groupChanged {
			return nil
		}
		if a.docDirty(col, d, b) {
			return a.keepLocalDoc(col, d, p, b, rep, it.ItemRev)
		}
		if p.GroupUID == "" && d.Folder != "" {
			if base, ok := a.baselineFor(col, bindingSourceID(b), syncing.TypeDoc, d.ID); ok && base.Payload.GroupUID != "" {
				if err := moveDocFile(col, d, ""); err == nil {
					d.Folder = ""
				}
			}
		}
		if err := a.overwriteDocFromPayload(col, d, p); err != nil {
			return err
		}
		if b != nil {
			if b.Pushed == nil {
				b.Pushed = map[string]string{}
			}
			b.Pushed["doc:"+d.ID] = syncVarHash(d.ID, d.Content, strconv.Itoa(d.Seq), d.Name, folderUIDForPath(col, d.Folder))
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
	if b != nil {
		if b.Pushed == nil {
			b.Pushed = map[string]string{}
		}
		b.Pushed["doc:"+d.ID] = syncVarHash(d.ID, d.Content, strconv.Itoa(d.Seq), d.Name, folderUIDForPath(col, d.Folder))
	}
	a.saveBaseline(col, bindingSourceID(b), baselineSnapshot{
		Kind: syncing.TypeDoc, UID: d.ID, Name: d.Name, Payload: p, SavedAt: time.Now(),
	})
	rep.Applied++
	a.reloadCollectionQuiet(col)
	return nil
}

func (a *app) applySyncDocDelete(col *collection, it syncing.Item, rep *syncReport, b *syncBinding) error {
	d := findDocByUID(col, it.UID)
	if d == nil {
		_ = a.dropPendingDelete(col, it.UID)
		rep.Skipped++
		return nil
	}
	if a.docDirty(col, d, b) {
		return a.keepLocalOnServerDelete(col, nil, d, b, rep, syncing.TypeDoc)
	}
	if err := deleteDocFile(col, d); err != nil {
		return err
	}
	_ = a.dropPendingDelete(col, it.UID)
	rep.Deleted++
	a.reloadCollectionQuiet(col)
	return nil
}
