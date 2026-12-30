package app

// 集合树的拖拽重排与跨集合移动。

import (
	"path/filepath"
	"strings"
	"time"
)

func (a *app) dragHover(key string) bool {
	now := time.Now()
	if a.dragHoverKey != key {
		a.dragHoverKey, a.dragHoverAt = key, now
	}
	return now.Sub(a.dragHoverAt) >= 600*time.Millisecond
}

func (a *app) dragLeave(key string) {
	if a.dragHoverKey == key {
		a.dragHoverKey = ""
	}
}

func (a *app) reorderTreeEntry(from, target treeDrag) {
	if from.folder != target.folder || from.id == target.id {
		return
	}
	c := a.dragSource(from)
	if c == nil || c.Dir == "" {
		return
	}
	// 名称排序（A→Z / Z→A）下顺序由名称决定，拖拽不会改变显示顺序；
	// 此时若仍按显示顺序重写 seq，切回「顺序」时顺序会被打乱且用户毫无感知。
	// 规范 C04 明确要求名称排序禁用拖拽。
	if normSortMode(c.SortMode) != 0 {
		return
	}
	f := findFolder(c, from.folder)
	entries := a.treeEntries(c, f)
	src, dst := -1, -1
	for i, e := range entries {
		if entryMatches(e, from.kind, from.id) {
			src = i
		}
		if entryMatches(e, target.kind, target.id) {
			dst = i
		}
	}
	if src < 0 || dst < 0 || src == dst {
		return
	}
	moved := entries[src]
	entries = append(entries[:src], entries[src+1:]...)
	// The item lands just after the target. The source is already gone, so the
	// target sits one slot earlier when it was below the source — which is
	// exactly dst in the shortened slice. Comparing src and dst here is not
	// needed; the old code subtracted one anyway and sent a one-step-down drag
	// back to the slot it started from.
	insert := dst
	if insert > len(entries) {
		insert = len(entries)
	}
	entries = append(entries, treeEntry{})
	copy(entries[insert+1:], entries[insert:])
	entries[insert] = moved

	// Apply every seq before touching the disk. A failure halfway through used
	// to leave the first items renumbered and the rest not, so memory and disk
	// disagreed and a reload could find duplicate seqs.
	// The entries are pointers into the live collection and their seq is already
	// updated, so the tree is correct without a reload. Reordering changes no
	// directory, which means a reload would re-scan every file to learn what is
	// already known — the old code did that on every drop.
	if err := a.applyTreeOrder(c, entries); err != nil {
		a.setStatus(err.Error(), true)
		a.reloadCollection(c)
		return
	}
	a.setStatus(T("已调整顺序"), false)
}

// entryMatches reports whether a tree entry is the one identified by kind+id.
func entryMatches(e treeEntry, kind int, id string) bool {
	if e.kind != kind {
		return false
	}
	switch {
	case e.req != nil:
		return e.req.ID == id
	case e.doc != nil:
		return e.doc.Path == id
	case e.folder != nil:
		return e.folder.Path == id
	}
	return false
}

// applyTreeOrder writes seq 1..n onto the entries in the order given, folders
// included: a mixed container keeps its order only if every kind gets a new
// number, because the sort compares seq across all three.
func (a *app) applyTreeOrder(c *collection, entries []treeEntry) error {
	for i, e := range entries {
		seq := i + 1
		switch {
		case e.req != nil:
			if e.req.Seq == seq {
				continue
			}
			e.req.Seq = seq
			if err := saveRequest(c, e.req); err != nil {
				return err
			}
		case e.doc != nil:
			if e.doc.Seq == seq {
				continue
			}
			e.doc.Seq = seq
			if err := saveDoc(c, e.doc); err != nil {
				return err
			}
		case e.folder != nil:
			if e.folder.Seq == seq {
				continue
			}
			if err := setFolderSeq(c, e.folder, seq); err != nil {
				return err
			}
			e.folder.Seq = seq
		}
	}
	return nil
}

func (a *app) moveTreeEntry(from treeDrag, target string) {
	a.moveTreeEntryTo(from, a.currentCollection(), target)
}

// dragSource resolves the collection a dragged row came from. The drag carries
// its collection; currentCollection() is only the fallback for a call that was
// built before the field existed (and for tests that drag within one root).
func (a *app) dragSource(from treeDrag) *collection {
	if from.col != nil {
		return from.col
	}
	return a.currentCollection()
}

func (a *app) moveTreeEntryTo(from treeDrag, targetCol *collection, target string) {
	srcCol := a.dragSource(from)
	if srcCol == nil || targetCol == nil || srcCol.Dir == "" {
		return
	}
	if from.kind == entryFolder {
		destRel, err := moveFolderBetweenCollections(srcCol, from.id, targetCol, target)
		if err != nil {
			a.setStatus(err.Error(), true)
			return
		}
		// A moved folder carries its documents' relative links with it: fix
		// them in the destination collection (and the source for same-root).
		// Rewrite relative links of every document the folder move carried (and
		// of documents in the destination that pointed into it). The moved files
		// are in the destination collection either way.
		if _, err := rewriteDocLinksOnDisk(targetCol.Dir, docsMovedUnderFolder(srcCol, from.id, destRel)); err != nil {
			a.setStatus(err.Error(), true)
			return
		}
		for _, tb := range a.tabs {
			if tb.Req != nil && strings.HasPrefix(tb.Req.ID, from.id+"/") {
				tb.Req.ID = destRel + strings.TrimPrefix(tb.Req.ID, from.id)
				tb.Req.Folder = strings.TrimPrefix(filepath.ToSlash(filepath.Dir(filepath.FromSlash(tb.Req.ID))), ".")
				if srcCol != targetCol {
					tb.Req.Root = targetCol.Dir
				}
			}
			if tb.Doc != nil && strings.HasPrefix(tb.Doc.Path, from.id+"/") {
				tb.Doc.Path = destRel + strings.TrimPrefix(tb.Doc.Path, from.id)
				// 文档仍在被移动的子树里：它的目录是「目标父分组 + 分组自身名」，
				// 而不是目标父分组本身。
				tb.Doc.Folder = strings.TrimPrefix(filepath.ToSlash(filepath.Dir(filepath.FromSlash(tb.Doc.Path))), ".")
				if srcCol != targetCol {
					tb.colDir = targetCol.Dir
				}
			}
		}
		if strings.HasPrefix(a.selected, from.id+"/") {
			a.selected = destRel + strings.TrimPrefix(a.selected, from.id)
		}
		targetIdx := -1
		for i, c := range a.collections {
			if c == targetCol {
				targetIdx = i
			}
		}
		a.reloadCollection(srcCol)
		if targetIdx >= 0 && targetIdx < len(a.collections) && a.collections[targetIdx] != srcCol {
			a.reloadCollection(a.collections[targetIdx])
		}
		a.setStatus(T("已移动分组到 ")+targetCol.Name, false)
		return
	}
	crossRoot := srcCol != targetCol
	var newID string
	switch from.kind {
	case entryRequest:
		r := findRequest(srcCol, from.id)
		if r == nil {
			return
		}
		var id string
		var err error
		if crossRoot {
			id, err = moveRequestBetweenCollections(srcCol, r, targetCol, target)
		} else {
			id, err = moveRequestFile(srcCol, r, target)
		}
		if err != nil {
			a.setStatus(err.Error(), true)
			return
		}
		newID = id
		for _, tb := range a.tabs {
			if tb.Req != nil && tb.Req.ID == from.id {
				tb.Req.ID, tb.Req.Folder = id, target
				tb.Req.Root = targetCol.Dir
			}
		}
		if a.selected == from.id {
			a.selected = id
		}
	case entryDoc:
		d := findDoc(srcCol, from.id)
		if d == nil {
			return
		}
		if crossRoot {
			newPath, err := moveDocBetweenCollections(srcCol, d, targetCol, target)
			if err != nil {
				a.setStatus(err.Error(), true)
				return
			}
			for _, tb := range a.tabs {
				if tb.Doc != nil && (tb.Doc.Path == from.id || tb.Doc.ID == d.ID) {
					tb.Doc.Path, tb.Doc.Folder = newPath, target
				}
			}
			newID = newPath
		} else {
			if _, err := a.moveDocWithLinkFix(srcCol, d, target, true); err != nil {
				a.setStatus(err.Error(), true)
				return
			}
			// The row is lit by comparing against d.ID (the frontmatter uid), so a
			// moved document keeps its highlight only if the selection is that id;
			// storing the new path left no row selected at all.
			newID = d.ID
			for _, tb := range a.tabs {
				if tb.Doc != nil && (tb.Doc.ID == from.id || tb.Doc.Path == from.id) {
					tb.Doc.Path, tb.Doc.Folder = d.Path, target
					// The move rewrote the document's relative links on disk; a
					// clean open tab must follow, or it would render and save
					// the stale pre-move content over the fixed file.
					if tb.Md != nil && !a.tabDirty(tb) && tb.Md.currentSource() != d.Content {
						a.applyDocToTab(srcCol, tb, d)
					}
				}
			}
		}
	default:
		return
	}
	a.reloadCollection(srcCol)
	if crossRoot {
		targetIdx := -1
		for i, c := range a.collections {
			if c == targetCol {
				targetIdx = i
			}
		}
		if targetIdx >= 0 && targetIdx < len(a.collections) {
			a.reloadCollection(a.collections[targetIdx])
		}
	}
	if !crossRoot && newID != "" {
		a.selected = newID
	}
	if target != "" {
		a.setStatus(T("已移动到 ")+targetCol.Name+"/"+target, false)
	} else {
		a.setStatus(T("已移动到 ")+targetCol.Name, false)
	}
}
