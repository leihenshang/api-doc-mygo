package main

// 集合树的拖拽重排与跨集合移动。

import (
	"path/filepath"
	"strings"
	"time"
)

// openPath is a variable so tests can observe the target without launching a
// file manager.
// branchArrow draws the chevron, rotated when open, and toggles the branch.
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
	c := a.currentCollection()
	if c == nil || c.Dir == "" {
		return
	}
	f := findFolder(c, from.folder)
	entries := a.treeEntries(c, f)
	src, dst := -1, -1
	for i, e := range entries {
		if e.kind == from.kind && (e.req != nil && e.req.ID == from.id || e.doc != nil && e.doc.Path == from.id) {
			src = i
		}
		if e.kind == target.kind && (e.req != nil && e.req.ID == target.id || e.doc != nil && e.doc.Path == target.id) {
			dst = i
		}
	}
	if src < 0 || dst < 0 || src == dst {
		return
	}
	moved := entries[src]
	entries = append(entries[:src], entries[src+1:]...)
	if src < dst {
		dst--
	}
	entries = append(entries, treeEntry{})
	copy(entries[dst+1:], entries[dst:])
	entries[dst] = moved
	for i, e := range entries {
		seq := i + 1
		switch {
		case e.req != nil:
			e.req.Seq = seq
			if err := saveRequest(c, e.req); err != nil {
				a.setStatus(err.Error(), true)
				return
			}
		case e.doc != nil:
			e.doc.Seq = seq
			if err := saveDoc(c, e.doc); err != nil {
				a.setStatus(err.Error(), true)
				return
			}
		}
	}
	a.reloadCollection(c)
	a.setStatus(T("已调整顺序"), false)
}

func (a *app) moveTreeEntry(from treeDrag, target string) {
	a.moveTreeEntryTo(from, a.currentCollection(), target)
}

func (a *app) moveTreeEntryTo(from treeDrag, targetCol *collection, target string) {
	srcCol := a.currentCollection()
	if srcCol == nil || targetCol == nil || srcCol.Dir == "" {
		return
	}
	if from.kind == entryFolder {
		destRel, err := moveFolderBetweenCollections(srcCol, from.id, targetCol, target)
		if err != nil {
			a.setStatus(err.Error(), true)
			return
		}
		for _, tb := range a.tabs {
			if tb.Req != nil && strings.HasPrefix(tb.Req.ID, from.id+"/") {
				tb.Req.ID = destRel + strings.TrimPrefix(tb.Req.ID, from.id)
				tb.Req.Folder = strings.TrimPrefix(filepath.ToSlash(filepath.Dir(filepath.FromSlash(tb.Req.ID))), ".")
			}
			if tb.Doc != nil && strings.HasPrefix(tb.Doc.Path, from.id+"/") {
				tb.Doc.Path = destRel + strings.TrimPrefix(tb.Doc.Path, from.id)
				tb.Doc.Folder = target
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
	var newID string
	switch from.kind {
	case entryRequest:
		r := findRequest(srcCol, from.id)
		if r == nil {
			return
		}
		id, err := moveRequestFile(srcCol, r, target)
		if err != nil {
			a.setStatus(err.Error(), true)
			return
		}
		newID = id
		for _, tb := range a.tabs {
			if tb.Req != nil && tb.Req.ID == from.id {
				tb.Req.ID, tb.Req.Folder = id, target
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
		if err := moveDocFile(srcCol, d, target); err != nil {
			a.setStatus(err.Error(), true)
			return
		}
		newID = d.Path
		for _, tb := range a.tabs {
			if tb.Doc != nil && tb.Doc.ID == from.id {
				tb.Doc.Path, tb.Doc.Folder = d.Path, target
			}
		}
	default:
		return
	}
	a.reloadCollection(srcCol)
	if newID != "" {
		a.selected = newID
	}
	a.setStatus(T("已移动到 ")+target, false)
}
