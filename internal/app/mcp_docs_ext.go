package app

import (
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"os"
	"path"
	"path/filepath"
	"strings"
	"time"
	"unicode"

	"api-doc-mygo/internal/mcp"
)

// mcpDocImportLimit caps one import_docs call. A document carries its whole
// body, so the batch is smaller than import_requests' 200.
const mcpDocImportLimit = 100

// docVersion is a short fingerprint of the body, returned by list_docs and
// get_doc and accepted as expectedVersion by writes. It ignores the frontmatter
// so renaming or moving a document does not look like a content change.
func docVersion(content string) string {
	sum := sha256.Sum256([]byte(content))
	return hex.EncodeToString(sum[:8])
}

// docWordCount counts non-whitespace characters: one Chinese character counts
// as one, and spaces and line breaks are not counted.
func docWordCount(content string) int {
	n := 0
	for _, r := range content {
		if !unicode.IsSpace(r) {
			n++
		}
	}
	return n
}

// docUpdatedAt is the file's last modification time, or "" when it cannot be
// read. It is queried on demand so loading a collection does no extra stat.
func docUpdatedAt(c *collection, d *mdDoc) string {
	if c == nil || c.Dir == "" || d == nil || d.Path == "" {
		return ""
	}
	info, err := os.Stat(filepath.Join(c.Dir, filepath.FromSlash(d.Path)))
	if err != nil {
		return ""
	}
	return info.ModTime().Format(time.RFC3339)
}

// normalizeDocBody matches what SaveDoc writes: every document ends with a
// newline, so repeat imports compare equal to the reloaded content.
func normalizeDocBody(content string) string {
	if !strings.HasSuffix(content, "\n") {
		content += "\n"
	}
	return content
}

// mcpResolveDocFolder maps a folder argument to a collection-relative path:
// an existing folder is found by uid, path or unique name; anything else is
// taken as a path. With create=true missing directories are created on disk and
// in the tree.
func (a *app) mcpResolveDocFolder(c *collection, arg string, create bool) (string, error) {
	arg = strings.Trim(filepath.ToSlash(strings.TrimSpace(arg)), "/")
	if arg == "" || arg == "." {
		return "", nil
	}
	if f, err := a.mcpFolder(c, arg); err == nil {
		return f.Path, nil
	} else {
		var te *mcp.ToolError
		if errors.As(err, &te) && te.Code == mcp.CodeAmbiguous {
			return "", err
		}
	}
	if err := validateMCPDocFolderPath(arg); err != nil {
		return "", err
	}
	if create {
		if _, err := ensureFolderPath(c, arg); err != nil {
			return "", err
		}
	}
	return arg, nil
}

// mcpEnsureFolderPath resolves an existing folder or creates the full path.
func (a *app) mcpEnsureFolderPath(c *collection, arg string) (string, error) {
	return a.mcpResolveDocFolder(c, arg, true)
}

func validateMCPDocFolderPath(p string) error {
	for _, seg := range strings.Split(filepath.ToSlash(p), "/") {
		if seg == "" || seg == "." || seg == ".." {
			return errInvalidArg(T("分组路径不合法：%s"), p)
		}
		if err := validEntryName(seg); err != nil {
			return errInvalidArg("%s", err.Error())
		}
	}
	return nil
}

func sameDocFolder(a, b string) bool {
	return strings.Trim(filepath.ToSlash(a), "/") == strings.Trim(filepath.ToSlash(b), "/")
}

func docNameMatches(d *mdDoc, name string) bool {
	want := strings.TrimSpace(trimDocExt(name))
	if want == "" || d == nil {
		return false
	}
	return strings.TrimSpace(trimDocExt(d.Name)) == want
}

// docsInFolder lists the documents directly in one folder ("" is the root).
func docsInFolder(c *collection, folder string) []*mdDoc {
	if c == nil {
		return nil
	}
	folder = strings.Trim(filepath.ToSlash(folder), "/")
	var out []*mdDoc
	for _, d := range allDocs(c) {
		if strings.Trim(filepath.ToSlash(d.Folder), "/") == folder {
			out = append(out, d)
		}
	}
	return out
}

func findDocsByFolderName(c *collection, folder, name string) []*mdDoc {
	var out []*mdDoc
	for _, d := range docsInFolder(c, folder) {
		if docNameMatches(d, name) {
			out = append(out, d)
		}
	}
	return out
}

func findDocByPath(c *collection, rel string) *mdDoc {
	rel = strings.Trim(filepath.ToSlash(rel), "/")
	for _, d := range allDocs(c) {
		if strings.Trim(filepath.ToSlash(d.Path), "/") == rel {
			return d
		}
	}
	return nil
}

// saveDocContent writes new content and restores the in-memory value if the
// write is refused (for example when another program changed the file).
func (a *app) saveDocContent(c *collection, d *mdDoc, content string) error {
	old := d.Content
	d.Content = content
	if err := saveDoc(c, d); err != nil {
		d.Content = old
		return mapSaveErr(err)
	}
	return nil
}

func docVersionConflict(d *mdDoc) error {
	return errConflict(T("文档已被修改：当前版本 %s，请重新读取后再改"), docVersion(d.Content))
}

// validateDocName applies the same name rules as store.CreateDoc, so a dry run
// reports an invalid name as an error instead of "created".
func validateDocName(name string) error {
	name = trimDocExt(name)
	if strings.TrimSpace(name) == "" {
		return errMissingArg(T("缺少 name"))
	}
	if strings.ContainsAny(name, `/\:*?"<>|`) {
		return errInvalidArg("%s", T("文档名不能包含路径分隔符或特殊字符"))
	}
	return nil
}

type mcpDocUpsertResult struct {
	Action string `json:"action"` // created | updated | unchanged
	ID     string `json:"id,omitempty"`
	Path   string `json:"path,omitempty"`
}

// mcpDocUpsertOne creates or updates one document by folder + display name.
// Content that matches the stored body returns unchanged without writing.
func (a *app) mcpDocUpsertOne(c *collection, folderArg, name, content, expected string, dryRun bool) (mcpDocUpsertResult, error) {
	name = trimDocExt(name)
	if err := validateDocName(name); err != nil {
		return mcpDocUpsertResult{}, err
	}
	content = normalizeDocBody(content)
	folder, err := a.mcpResolveDocFolder(c, folderArg, false)
	if err != nil {
		return mcpDocUpsertResult{}, err
	}
	matches := findDocsByFolderName(c, folder, name)
	switch len(matches) {
	case 0:
		if dryRun {
			return mcpDocUpsertResult{Action: "created"}, nil
		}
		if _, err := a.mcpResolveDocFolder(c, folderArg, true); err != nil {
			return mcpDocUpsertResult{}, err
		}
		d, err := createDoc(c, folder, name)
		if err != nil {
			return mcpDocUpsertResult{}, err
		}
		if err := a.saveDocContent(c, d, content); err != nil {
			return mcpDocUpsertResult{}, err
		}
		return mcpDocUpsertResult{Action: "created", ID: d.ID, Path: d.Path}, nil
	case 1:
		d := matches[0]
		if expected != "" && docVersion(d.Content) != expected {
			return mcpDocUpsertResult{}, docVersionConflict(d)
		}
		if d.Content == content {
			return mcpDocUpsertResult{Action: "unchanged", ID: d.ID, Path: d.Path}, nil
		}
		if dryRun {
			return mcpDocUpsertResult{Action: "updated", ID: d.ID, Path: d.Path}, nil
		}
		if err := a.saveDocContent(c, d, content); err != nil {
			return mcpDocUpsertResult{}, err
		}
		return mcpDocUpsertResult{Action: "updated", ID: d.ID, Path: d.Path}, nil
	default:
		paths := make([]string, 0, len(matches))
		for _, d := range matches {
			paths = append(paths, d.Path)
		}
		return mcpDocUpsertResult{}, errConflict(
			T("目录 %q 下有多篇同名文档：%s"), folder, strings.Join(paths, "、"))
	}
}

// docImportEntry is one requested document in an import_docs / preview call.
type docImportEntry struct {
	index     int
	uid       string
	folderArg string
	name      string
	content   string
	expected  string
	err       error
}

type docImportItem struct {
	Index  int    `json:"index"`
	Action string `json:"action"`
	ID     string `json:"id,omitempty"`
	Path   string `json:"path,omitempty"`
	Error  string `json:"error,omitempty"`
}

type docMoveNote struct {
	doc        *mdDoc
	oldPath    string
	oldContent string
}

// parseDocImportEntries reads the docs array. A malformed row becomes an item
// error instead of aborting the whole batch, like import_requests.
func parseDocImportEntries(rows []map[string]any) []docImportEntry {
	entries := make([]docImportEntry, 0, len(rows))
	for i, row := range rows {
		e := docImportEntry{
			index:     i,
			uid:       mcpArgString(row, "uid"),
			folderArg: mcpArgString(row, "folder"),
			name:      mcpArgString(row, "name"),
			expected:  mcpArgString(row, "expectedVersion"),
		}
		if raw, ok := mcpLookup(row, "content"); !ok {
			e.err = errMissingArg(T("缺少 content"))
		} else if s, ok := raw.(string); ok {
			e.content = s
		} else {
			e.err = errInvalidArg("%s", T("content 必须是字符串"))
		}
		if e.err == nil && strings.TrimSpace(e.name) == "" {
			e.err = errMissingArg(T("缺少 name"))
		}
		if e.err == nil && e.uid != "" && strings.ContainsAny(e.uid, `/\`) {
			e.err = errInvalidArg(T("文档 uid 不能包含路径分隔符：%s"), e.uid)
		}
		if e.err == nil {
			e.err = validateDocName(e.name)
		}
		entries = append(entries, e)
	}
	return entries
}

// runDocImport plans and (unless dryRun) applies a batch of documents. The
// preview tool and import_docs share it so the listed actions match the write.
func (a *app) runDocImport(c *collection, entries []docImportEntry, deleteMissing bool, pruneFolderArg string, fixLinks, dryRun bool) (map[string]any, bool, error) {
	pruneFolder, err := a.mcpResolveDocFolder(c, pruneFolderArg, false)
	if err != nil {
		return nil, false, err
	}
	items := make([]docImportItem, 0, len(entries))
	deletedItems := make([]docImportItem, 0)
	changes := make([]docBatchItem, 0)
	kept := map[string]bool{}
	movedMap := map[string]string{}
	movedDocs := map[*mdDoc]bool{}
	pureMoves := make([]docMoveNote, 0)
	created, updated, unchanged, movedCount, deleted, failed := 0, 0, 0, 0, 0, 0

	itemFail := func(idx int, err error) {
		items = append(items, docImportItem{Index: idx, Action: "failed", Error: err.Error()})
		failed++
	}

	for _, e := range entries {
		if e.err != nil {
			// A malformed entry still names a document it meant to keep: protect
			// that document from deleteMissing instead of deleting it.
			if folder, ferr := a.mcpResolveDocFolder(c, e.folderArg, false); ferr == nil {
				if e.uid != "" {
					if d := findDocByUID(c, e.uid); d != nil {
						kept[d.ID] = true
					}
				}
				for _, m := range findDocsByFolderName(c, folder, e.name) {
					kept[m.ID] = true
				}
			}
			itemFail(e.index, e.err)
			continue
		}
		name := trimDocExt(e.name)
		content := normalizeDocBody(e.content)
		folder, err := a.mcpResolveDocFolder(c, e.folderArg, false)
		if err != nil {
			itemFail(e.index, err)
			continue
		}
		checkExpected := func(d *mdDoc) error {
			if e.expected != "" && docVersion(d.Content) != e.expected {
				return docVersionConflict(d)
			}
			return nil
		}
		// Find the target document: an explicit uid wins; otherwise the folder
		// + display name is the identity.
		var d *mdDoc
		if e.uid != "" {
			d = findDocByUID(c, e.uid)
		} else {
			matches := findDocsByFolderName(c, folder, name)
			switch len(matches) {
			case 0:
			case 1:
				d = matches[0]
			default:
				paths := make([]string, 0, len(matches))
				for _, m := range matches {
					paths = append(paths, m.Path)
				}
				itemFail(e.index, errConflict(T("目录 %q 下有多篇同名文档：%s"), folder, strings.Join(paths, "、")))
				continue
			}
		}
		if d != nil {
			kept[d.ID] = true
			if err := checkExpected(d); err != nil {
				itemFail(e.index, err)
				continue
			}
			if !sameDocFolder(d.Folder, folder) {
				// uid matched a document in another folder: move it there.
				newPath := path.Base(filepath.ToSlash(d.Path))
				if folder != "" {
					newPath = folder + "/" + newPath
				}
				if other := findDocByPath(c, newPath); other != nil && other != d {
					itemFail(e.index, errConflict(T("目标分组已有同名文件 %s"), newPath))
					continue
				}
				if dryRun {
					movedCount++
					items = append(items, docImportItem{Index: e.index, Action: "moved", ID: d.ID, Path: newPath})
					kept[d.ID] = true
					continue
				}
				oldPath := d.Path
				oldContent := d.Content
				if err := moveDocFile(c, d, folder); err != nil {
					itemFail(e.index, err)
					continue
				}
				contentChanged := d.Content != content
				if contentChanged {
					if err := a.saveDocContent(c, d, content); err != nil {
						itemFail(e.index, err)
						continue
					}
				}
				movedMap[oldPath] = d.Path
				movedDocs[d] = true
				if !contentChanged {
					pureMoves = append(pureMoves, docMoveNote{doc: d, oldPath: oldPath, oldContent: oldContent})
				}
				changes = append(changes, docBatchItem{
					Action: "moved", ID: d.ID, UID: d.UID, Name: d.Name, Path: d.Path,
					OldPath: oldPath, PrevContent: oldContent, PostVersion: docVersion(d.Content),
				})
				movedCount++
				items = append(items, docImportItem{Index: e.index, Action: "moved", ID: d.ID, Path: d.Path})
				continue
			}
			if d.Content == content {
				unchanged++
				items = append(items, docImportItem{Index: e.index, Action: "unchanged", ID: d.ID, Path: d.Path})
				continue
			}
			if dryRun {
				updated++
				items = append(items, docImportItem{Index: e.index, Action: "updated", ID: d.ID, Path: d.Path})
				continue
			}
			prev := d.Content
			if err := a.saveDocContent(c, d, content); err != nil {
				itemFail(e.index, err)
				continue
			}
			changes = append(changes, docBatchItem{
				Action: "updated", ID: d.ID, UID: d.UID, Name: d.Name, Path: d.Path,
				PrevContent: prev, PostVersion: docVersion(d.Content),
			})
			updated++
			items = append(items, docImportItem{Index: e.index, Action: "updated", ID: d.ID, Path: d.Path})
			continue
		}
		// No match: create a new document.
		if dryRun {
			created++
			items = append(items, docImportItem{Index: e.index, Action: "created"})
			continue
		}
		if _, err := a.mcpResolveDocFolder(c, e.folderArg, true); err != nil {
			itemFail(e.index, err)
			continue
		}
		nd, err := createDoc(c, folder, name)
		if err != nil {
			itemFail(e.index, err)
			continue
		}
		if e.uid != "" {
			nd.ID, nd.UID = e.uid, e.uid
		}
		if err := a.saveDocContent(c, nd, content); err != nil {
			itemFail(e.index, err)
			continue
		}
		kept[nd.ID] = true
		changes = append(changes, docBatchItem{
			Action: "created", ID: nd.ID, UID: nd.UID, Name: nd.Name, Path: nd.Path,
			PostVersion: docVersion(nd.Content),
		})
		created++
		items = append(items, docImportItem{Index: e.index, Action: "created", ID: nd.ID, Path: nd.Path})
	}

	// Fix relative links after moves. A moved document's own links follow the
	// new location; other documents' incoming links are updated only when
	// fixLinks is requested.
	if !dryRun && len(movedMap) > 0 {
		for _, pm := range pureMoves {
			next, changed := rewriteMovedDocLinks(c, pm.doc.Content, pm.oldPath, pm.doc.Path, movedMap)
			if !changed {
				continue
			}
			pm.doc.Content = next
			if err := saveDoc(c, pm.doc); err != nil {
				return nil, false, err
			}
		}
		if fixLinks {
			for _, other := range allDocs(c) {
				if other == nil || other.Path == "" || other.ReadOnly || movedDocs[other] {
					continue
				}
				next, changed := rewriteIncomingDocLinks(other.Content, other.Path, movedMap)
				if !changed {
					continue
				}
				other.Content = next
				if err := saveDoc(c, other); err != nil {
					return nil, false, err
				}
			}
		}
	}

	if deleteMissing {
		for _, d := range docsInFolder(c, pruneFolder) {
			if kept[d.ID] || d.ReadOnly {
				continue
			}
			if dryRun {
				deleted++
				deletedItems = append(deletedItems, docImportItem{Index: -1, Action: "deleted", ID: d.ID, Path: d.Path})
				continue
			}
			if err := a.recordPendingDelete(c, "doc", d.ID, d.Name); err != nil {
				itemFail(-1, err)
				continue
			}
			trashRel, err := moveToTrash(c, d.Path)
			if err != nil {
				_ = a.dropPendingDelete(c, d.ID)
				itemFail(-1, err)
				continue
			}
			changes = append(changes, docBatchItem{
				Action: "deleted", ID: d.ID, UID: d.UID, Name: d.Name, Path: d.Path, TrashEntry: trashRel,
			})
			deleted++
			deletedItems = append(deletedItems, docImportItem{Index: -1, Action: "deleted", ID: d.ID, Path: d.Path})
		}
	}

	batchID := ""
	if !dryRun && len(changes) > 0 {
		rec := docBatchRecord{ID: newDocBatchID(), At: time.Now(), Items: changes}
		if err := saveDocBatchRecord(c, rec); err != nil {
			return nil, false, err
		}
		batchID = rec.ID
	}
	out := map[string]any{
		"dryRun": dryRun, "created": created, "updated": updated, "unchanged": unchanged,
		"moved": movedCount, "deleted": deleted, "failed": failed, "items": items,
	}
	if len(deletedItems) > 0 {
		out["deletedItems"] = deletedItems
	}
	if batchID != "" {
		out["batch"] = batchID
	}
	changed := !dryRun && created+updated+movedCount+deleted > 0
	return out, changed, nil
}

// mcpDocImportRows parses and validates the shared docs argument.
func mcpDocImportRows(args map[string]any) ([]docImportEntry, error) {
	rows := mcpRows(args["docs"])
	if len(rows) == 0 {
		return nil, errMissingArg(T("缺少 docs：至少要有一条"))
	}
	if len(rows) > mcpDocImportLimit {
		return nil, errInvalidArg(T("一次最多导入 %d 篇文档，本次 %d 篇"), mcpDocImportLimit, len(rows))
	}
	return parseDocImportEntries(rows), nil
}
