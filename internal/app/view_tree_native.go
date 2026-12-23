package app

import (
	"strings"

	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
)

const (
	treeNodeCollection = iota
	treeNodeFolder
	treeNodeRequest
	treeNodeDoc
)

// treeNode is one item of the native tree. key is its stable identity: branch
// keys use the same strings treeOpen stores, leaf keys add their parent's
// collection so two roots never collide.
type treeNode struct {
	kind     int
	key      string
	col      *collection
	colIdx   int
	folder   *folder
	req      *Request
	doc      *mdDoc
	depth    int
	last     bool
	ancestry []bool
}

func (n treeNode) label() string {
	switch n.kind {
	case treeNodeCollection:
		return T("集合行 ") + n.col.Name
	case treeNodeFolder:
		return T("分组行 ") + n.folder.Name
	case treeNodeRequest:
		return T("请求行 ") + n.req.Name
	case treeNodeDoc:
		return T("文档行 ") + n.doc.Name
	}
	return ""
}

func (a *app) tree() ui.Element {
	c := ui.Current()
	_ = c
	t := ui.Untrack(c.Theme)
	bg := s.Palette.Surface
	if t.Dark {
		// The reference sidebar uses the window background in dark mode; a
		// lighter Surface there would read as a raised panel.
		bg = s.Palette.Background
	}
	return ui.Column().Style(s.Background(bg)).Children(func() {
		a.treeToolbar()
		a.treeSearch()
		if len(a.collections) == 0 {
			ui.ScrollView().Style(s.Grow(1), s.Padding(4, 0, 10, 0)).Children(func() {
				emptyState(T("没有打开的集合"), T("点「打开集合」选一个目录；没有 opencollection.yml 的目录可以初始化成集合。"))
			})
			return
		}
		// The rows follow the filter's own signal: a keystroke in the search
		// field rebuilds them, while the field itself stays mounted above.
		ui.DynamicOn(func() string { return a.filterSignal().Get() }, func(string) {
			a.matchCache = map[*folder]bool{}
			a.matchCacheQ = ""
			roots := a.treeRoots()
			tree := ui.TreeBase(roots,
				func(n treeNode) string { return n.key },
				func(n treeNode) []treeNode { return a.treeChildren(n) },
				func(n treeNode, r ui.TreeRow) { a.treeNodeRow(n, r) })
			tree.RowLabel(func(n treeNode) string { return n.label() })
			tree.Expanded(a.treeExpandedSet())
			tree.Style(s.Grow(1), s.Width(s.Fill), s.MinHeight(0), s.Padding(4, 0, 10, 0))
		})
	})
}

func (a *app) treeRoots() []treeNode {
	out := make([]treeNode, 0, len(a.collections))
	for i, col := range a.collections {
		if col == nil {
			continue
		}
		out = append(out, treeNode{
			kind: treeNodeCollection, key: collectionKey(col), col: col, colIdx: i,
			last: i == len(a.collections)-1,
		})
	}
	return out
}

func (a *app) treeCollectionEntries(col *collection) []treeEntry {
	if col == nil {
		return nil
	}
	return a.visibleEntries(col, nil)
}

func (a *app) treeFolderEntries(col *collection, f *folder) []treeEntry {
	q := strings.ToLower(strings.TrimSpace(a.filter))
	if q != "" && strings.Contains(strings.ToLower(f.Name), q) {
		return a.treeEntries(col, f)
	}
	return a.visibleEntries(col, f)
}

func (a *app) treeChildren(n treeNode) []treeNode {
	if n.depth >= treeMaxDepth {
		return []treeNode{}
	}
	switch n.kind {
	case treeNodeCollection:
		entries := a.treeCollectionEntries(n.col)
		out := make([]treeNode, 0, len(entries))
		for i, e := range entries {
			out = append(out, treeNodeFromEntry(n.col, e, n.depth+1, i == len(entries)-1, nil))
		}
		return out
	case treeNodeFolder:
		entries := a.treeFolderEntries(n.col, n.folder)
		out := make([]treeNode, 0, len(entries))
		next := make([]bool, 0, len(n.ancestry)+1)
		next = append(next, n.ancestry...)
		next = append(next, !n.last)
		for i, e := range entries {
			out = append(out, treeNodeFromEntry(n.col, e, n.depth+1, i == len(entries)-1, next))
		}
		return out
	}
	return nil
}

func treeNodeFromEntry(col *collection, e treeEntry, depth int, last bool, ancestry []bool) treeNode {
	n := treeNode{col: col, depth: depth, last: last, ancestry: ancestry}
	switch e.kind {
	case entryFolder:
		n.kind = treeNodeFolder
		n.folder = e.folder
		n.key = folderKey(col, e.folder)
	case entryRequest:
		n.kind = treeNodeRequest
		n.req = e.req
		n.key = "request:" + collectionKey(col) + ":" + e.req.ID
		if e.req.ID == "" {
			n.key = "request:" + collectionKey(col) + ":" + e.req.Folder + "/" + e.req.Name
		}
	case entryDoc:
		n.kind = treeNodeDoc
		n.doc = e.doc
		n.key = "doc:" + collectionKey(col) + ":" + e.doc.Path
	}
	return n
}

// treeExpandedSet turns treeOpen into the set the native tree follows, and
// adds the temporary branches a search reveals without writing treeOpen.
func (a *app) treeExpandedSet() *ui.Set[string] {
	var keys []string
	add := func(k string) { keys = append(keys, k) }
	for _, col := range a.collections {
		if col == nil {
			continue
		}
		if a.branchOpen(collectionKey(col)) {
			add(collectionKey(col))
		}
		var walk func([]*folder)
		walk = func(fs []*folder) {
			for _, f := range fs {
				if a.branchOpen(folderKey(col, f)) {
					add(folderKey(col, f))
				}
				walk(f.Children)
			}
		}
		walk(col.Folders)
	}
	if a.filter != "" {
		for _, col := range a.collections {
			if col == nil {
				continue
			}
			if len(a.treeCollectionEntries(col)) > 0 {
				add(collectionKey(col))
			}
			var walk func([]*folder)
			walk = func(fs []*folder) {
				for _, f := range fs {
					if len(a.treeFolderEntries(col, f)) > 0 {
						add(folderKey(col, f))
					}
					walk(f.Children)
				}
			}
			walk(col.Folders)
		}
	}
	return ui.NewSet(keys...)
}

func (a *app) toggleTreeNode(key string, r ui.TreeRow) {
	open := r.Expanded()
	r.Toggle()
	if a.filter == "" {
		if a.treeOpen == nil {
			a.treeOpen = map[string]bool{}
		}
		a.treeOpen[key] = !open
	}
}

func (a *app) setTreeNodeOpen(key string, r ui.TreeRow, open bool) {
	if r.Expanded() == open {
		return
	}
	r.Toggle()
	if a.filter == "" {
		if a.treeOpen == nil {
			a.treeOpen = map[string]bool{}
		}
		a.treeOpen[key] = open
	}
}

func (a *app) treeBranchArrow(key string, r ui.TreeRow) ui.Element {
	arrow := ui.Icon(iconChevron).Style(s.FontSize(11), s.TextColor(s.Palette.TextMuted), s.NoShrink(true),
		s.Rotate(func() float32 {
			if r.Expanded() {
				return 90
			}
			return 0
		}))
	arrow.OnClick(func() { a.toggleTreeNode(key, r) })
	return arrow
}

func (a *app) treeRowFrame(depth int) ui.Element {
	h := float32(26)
	if depth == 0 {
		h = appTreeRowHeight
	}
	return ui.Row().Style(s.Width(s.Fill), s.Height(h), s.Gap(3), s.Align(s.Center), s.Padding(0, 6), s.PaddingStart(8+16*float32(depth)))
}

func (a *app) treeNodeRow(n treeNode, r ui.TreeRow) {
	switch n.kind {
	case treeNodeCollection:
		a.collectionRow(n, r)
	case treeNodeFolder:
		a.folderRow(n, r)
	case treeNodeRequest:
		a.requestRow(n, r)
	case treeNodeDoc:
		a.docRow(n, r)
	}
}

func (a *app) collectionRow(n treeNode, r ui.TreeRow) {
	col := n.col
	idx := n.colIdx
	key := n.key
	row := a.treeRowFrame(0)
	row.Label(n.label())
	nameToggled := false
	active := a.collectionSelected(col)
	menuOpen := a.menuShown(key)
	hasEntries := len(a.treeCollectionEntries(col)) > 0
	switch {
	case active:
		row.Style(s.Background(s.Palette.Accent.Alpha(0.12)))
	case menuOpen:
		row.Style(s.Background(s.Palette.SurfaceHover))
	}
	row.ContextMenu(func(m *ui.Menu) { a.collectionMenu(m, col) })
	row.Children(func() {
		if active {
			ui.Box().Style(s.Width(2), s.Height(s.Percent(100)), s.Background(s.Palette.Accent), s.Position(s.Absolute), s.Left(0), s.Top(0))
		}
		if hasEntries {
			ui.Show(func() bool { return r.Expanded() }, func() { a.rootGuide() })
		}
		a.treeBranchArrow(key, r)
		nameBtn := ui.ButtonBase().Label(T("集合名称 ")+col.Name).Style(s.Height(20), s.Padding(0, 2), s.Radius(0), s.NoShrink(true))
		nameBtn.OnClick(func() {
			nameToggled = true
			a.toggleTreeNode(key, r)
		})
		nameBtn.Children(func() {
			name := ui.Text(col.Name).Style(s.FontSize(12.5), s.SingleLine(true))
			switch {
			case active:
				name.Style(s.TextColor(s.Palette.Accent))
			case len(a.collections) > 1:
				name.Style(s.TextColor(s.Palette.TextMuted))
			}
		})
		if label, ro := a.syncBadgeFor(col); label != "" {
			syncBadgeChip(label, ro)
		}
		ui.Spacer().Style(s.Grow(1))
		more := a.treeMenuButton(T("集合菜单 ")+col.Name, key, func(m *ui.Menu) { a.collectionMenu(m, col) })
		gear := rowGearButton(T("集合面板 ")+col.Name, func() {
			a.setActiveCollection(idx)
			a.openOverview()
		})
		hovered := ui.NewSignal(false)
		row.OnHover(func(in bool) { hovered.Set(in) })
		hideRowActions(rowActionVisible(row, hovered.Get, menuOpen, active, more, gear), more, gear)
	})
	row.OnClick(func() {
		a.setActiveCollection(idx)
		a.openOverview()
		if !nameToggled {
			a.setTreeNodeOpen(key, r, true)
		}
	})
	row.OnDrop(func(from treeDrag, at ui.Point) {
		a.moveTreeEntryTo(from, col, "")
	})
}

func (a *app) folderRow(n treeNode, r ui.TreeRow) {
	col, f := n.col, n.folder
	key := n.key
	row := a.treeRowFrame(n.depth)
	row.Label(n.label())
	nameToggled := false
	selected := a.folderSelected(col, f)
	menuOpen := a.menuShown(key)
	switch {
	case selected:
		row.Style(s.Background(s.Palette.Accent.Alpha(0.14)))
	case menuOpen:
		row.Style(s.Background(s.Palette.SurfaceHover))
	}
	row.Drag(treeDrag{kind: entryFolder, id: f.Path, col: col})
	row.ContextMenu(func(m *ui.Menu) { a.folderMenu(m, col, f) })
	row.Children(func() {
		a.guides(n.depth, n.last, n.ancestry, 26)
		a.treeBranchArrow(key, r)
		nameBtn := ui.ButtonBase().Label(T("分组名称 ")+f.Name).Style(s.Height(20), s.Padding(0, 2), s.Radius(0), s.NoShrink(true))
		nameBtn.OnClick(func() {
			nameToggled = true
			a.toggleTreeNode(key, r)
		})
		nameBtn.Children(func() {
			name := ui.Text(f.Name).Style(s.FontSize(12.5), s.SingleLine(true))
			if selected {
				name.Style(s.FontWeight(500))
			}
		})
		ui.Spacer().Style(s.Grow(1))
		more := a.treeMenuButton(T("分组菜单 ")+f.Name, key, func(m *ui.Menu) { a.folderMenu(m, col, f) })
		gear := rowGearButton(T("分组面板 ")+f.Name, func() { a.openFolderScope(f) })
		hovered := ui.NewSignal(false)
		row.OnHover(func(in bool) { hovered.Set(in) })
		hideRowActions(rowActionVisible(row, hovered.Get, menuOpen, selected, more, gear), more, gear)
	})
	row.OnDragOver(func(_ treeDrag, over bool) {
		if over {
			if a.dragHover(key) && !r.Expanded() {
				a.setTreeNodeOpen(key, r, true)
			}
		} else {
			a.dragLeave(key)
		}
	})
	row.OnDrop(func(from treeDrag, at ui.Point) {
		if from.kind == entryFolder && from.col == col && exportGroupParent(from.id) == exportGroupParent(f.Path) {
			a.reorderTreeEntry(from, treeDrag{kind: entryFolder, id: f.Path, folder: exportGroupParent(f.Path), col: col})
		} else {
			a.moveTreeEntryTo(from, col, f.Path)
		}
	})
	row.OnClick(func() {
		if !nameToggled {
			a.toggleTreeNode(key, r)
		}
	})
}

func (a *app) requestRow(n treeNode, r ui.TreeRow) {
	col, req := n.col, n.req
	row := a.treeRowFrame(n.depth)
	row.Label(n.label())
	selected := a.selected == req.ID
	multi := a.selectedIDs[selectionKey(col, "req", req.ID)]
	menuOpen := a.menuShown(requestMenuKey(req))
	switch {
	case selected || multi:
		row.Style(s.Background(s.Palette.Accent.Alpha(0.14)))
	case menuOpen:
		row.Style(s.Background(s.Palette.SurfaceHover))
	}
	row.Drag(treeDrag{kind: entryRequest, id: req.ID, folder: req.Folder, col: col})
	row.ContextMenu(func(m *ui.Menu) { a.requestMenu(m, col, req) })
	row.Children(func() {
		a.guides(n.depth, n.last, n.ancestry, 26)
		methodTag(req.Method, req.Kind)
		name := ui.Text(req.Name).Style(s.FontSize(12.5), s.SingleLine(true), s.Grow(1))
		if selected {
			name.Style(s.FontWeight(500))
		}
		lifecycleBadge(req)
		more := a.treeMenuButton(T("请求菜单 ")+req.Name, requestMenuKey(req), func(m *ui.Menu) { a.requestMenu(m, col, req) })
		hovered := ui.NewSignal(false)
		row.OnHover(func(in bool) { hovered.Set(in) })
		hideRowActions(rowActionVisible(row, hovered.Get, menuOpen, selected || multi, more), more)
	})
	row.OnDrop(func(from treeDrag, at ui.Point) {
		a.reorderTreeEntry(from, treeDrag{kind: entryRequest, id: req.ID, folder: req.Folder, col: col})
	})
	row.OnClick(func() {
		mods := ui.Current().Modifiers()
		if mods&ui.Cmd != 0 || mods&ui.Shift != 0 {
			a.toggleSelected(col, "req", req.ID)
		} else {
			a.selectedIDs = map[string]bool{}
			a.openRequest(req)
		}
	})
}

func (a *app) docRow(n treeNode, r ui.TreeRow) {
	col, d := n.col, n.doc
	row := a.treeRowFrame(n.depth)
	row.Label(n.label())
	selected := a.selected == d.ID
	multi := a.selectedIDs[selectionKey(col, "doc", d.Path)]
	menuOpen := a.menuShown(docMenuKey(d))
	switch {
	case selected || multi:
		row.Style(s.Background(s.Palette.Accent.Alpha(0.14)))
	case menuOpen:
		row.Style(s.Background(s.Palette.SurfaceHover))
	}
	row.Drag(treeDrag{kind: entryDoc, id: d.Path, folder: d.Folder, col: col})
	row.ContextMenu(func(m *ui.Menu) { a.docMenu(m, col, d) })
	row.Children(func() {
		a.guides(n.depth, n.last, n.ancestry, 26)
		docTag()
		name := ui.Text(d.Name).Style(s.FontSize(12.5), s.SingleLine(true), s.Grow(1))
		if selected {
			name.Style(s.FontWeight(500))
		}
		more := a.treeMenuButton(T("文档菜单 ")+d.Name, docMenuKey(d), func(m *ui.Menu) { a.docMenu(m, col, d) })
		hovered := ui.NewSignal(false)
		row.OnHover(func(in bool) { hovered.Set(in) })
		hideRowActions(rowActionVisible(row, hovered.Get, menuOpen, selected || multi, more), more)
	})
	row.OnDrop(func(from treeDrag, at ui.Point) {
		a.reorderTreeEntry(from, treeDrag{kind: entryDoc, id: d.Path, folder: d.Folder, col: col})
	})
	row.OnClick(func() {
		mods := ui.Current().Modifiers()
		if mods&ui.Cmd != 0 || mods&ui.Shift != 0 {
			a.toggleSelected(col, "doc", d.Path)
		} else {
			a.selectedIDs = map[string]bool{}
			a.openDoc(d)
		}
	})
}
