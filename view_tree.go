package main

import (
	"os"
	"path/filepath"
	"sort"
	"strings"
	"time"

	"github.com/egoist/mygo"
	"github.com/egoist/mygo/ui"
)

// openPath is a variable so tests can observe the target without launching a
// file manager.
var openPath = mygo.Shell.OpenPath

// Tree rows are drawn as a custom row: a look-alike of ui.TreeItem with the
// method badge, per-row actions and indent guides a plain TreeItem cannot
// hold. TreeBase keeps the tree's keys, focus and roles while leaving the row
// content to us.

const (
	entryFolder = iota
	entryRequest
	entryDoc
)

// treeEntry is one child of a container, whichever kind it is. Requests,
// documents and folders are sorted together by info.seq (the desktop
// client's order) so the tree reads the same as the Wails version.
type treeDrag struct {
	kind   int
	id     string
	folder string
}

type treeEntry struct {
	kind   int
	folder *folder
	req    *Request
	doc    *mdDoc
	seq    int
	name   string
}

func (a *app) tree(c *ui.Context) ui.Element {
	t := c.Theme()
	bg := t.Surface
	if t.Dark {
		// The reference sidebar uses the window background in dark mode; a
		// lighter Surface there would read as a raised panel.
		bg = t.Background
	}
	return ui.Column(c).Background(bg).Children(func() {
		a.treeToolbar(c)
		a.treeSearch(c)
		ui.Scroll(c).Grow(1).Padding(4, 0, 10, 0).Children(func() {
			if len(a.collections) == 0 {
				emptyState(c, T("没有打开的集合"), T("点「打开集合」选一个含 opencollection.yml 的目录。"))
				return
			}
			tree := ui.TreeBase(c)
			tree.Root.Children(func() {
				for i, col := range a.collections {
					a.collectionNode(c, tree, col, i)
				}
			})
		})
	})
}

// treeToolbar draws the icon actions and the sort toggle, as the reference
// does: no title text, just compact 24px icons above the search field.
func (a *app) treeToolbar(c *ui.Context) {
	ui.Row(c).Padding(6, 8, 0, 8).Gap(2).AlignItems(ui.Center).Children(func() {
		if treeIconButton(c, iconPlus, "新建文档").Clicked() {
			a.newDocOpen = true
			a.newDocName = ""
			a.newDocFolder = ""
		}
		if treeIconButton(c, iconFolder, "手动输入集合路径").Clicked() {
			a.newColOpen = true
			if a.newColDir == "" {
				a.newColDir, _ = os.Getwd()
			}
		}
		if len(a.selectedIDs) > 0 {
			if treeIconButton(c, iconClose, "删除所选").Clicked() {
				a.confirmDeleteSelected()
			}
		}
		ui.Spacer(c).Grow(1)
		if col := a.currentCollection(); col != nil {
			label := []string{T("顺序"), "A→Z", "Z→A"}[col.SortMode%3]
			if treeIconButton(c, iconSort, "排序："+label).Clicked() {
				col.SortMode = (col.SortMode + 1) % 3
				c.Invalidate()
			}
		}
	})
}

func (a *app) treeSearch(c *ui.Context) {
	ui.Row(c).PaddingX(10).PaddingBottom(6).Gap(4).AlignItems(ui.Center).Children(func() {
		ui.TextInput(c, &a.filter).Placeholder(T("搜索请求…")).Label(T("过滤请求")).Grow(1).Height(appControlHeight).FontSize(12.5)
		if a.filter != "" {
			if treeIconButton(c, iconClose, "清空过滤").Clicked() {
				a.filter = ""
				c.Invalidate()
			}
		}
	})
}

// treeIconButton is the borderless 24px action the reference uses in the
// sidebar toolbar: a hover chip only, no permanent outline.
func treeIconButton(c *ui.Context, icon *ui.SVG, label string) ui.Element {
	t := c.Theme()
	b := ui.ButtonBase(c).Label(label).Width(24).Height(24).Padding(3).Radius(5).Shrink(0)
	switch {
	case b.Pressed():
		b.Background(t.SurfacePressed)
	case b.Hovered():
		b.Background(t.SurfaceHover)
	}
	b.Children(func() {
		ui.Icon(c, icon).FontSize(13).TextColor(t.TextMuted)
	})
	return b
}

// syncBadgeChip is the small pill next to a synced root: accent for a cloud
// root, muted for a read-only mirror. Local roots show nothing at all.
func syncBadgeChip(c *ui.Context, label string, readOnly bool) {
	t := c.Theme()
	fg := t.Accent
	if readOnly {
		fg = t.TextMuted
	}
	ui.Row(c).Shrink(0).Padding(0, 5).Background(fg.Alpha(0.12)).Radius(3).Children(func() {
		ui.Text(c, label).FontSize(9.5).TextColor(fg).SingleLine()
	})
}

func collectionKey(col *collection) string {
	if col == nil {
		return ""
	}
	if col.Dir == "" {
		return "col:" + col.Name
	}
	return "col:" + col.Dir
}

func folderKey(col *collection, f *folder) string {
	root := ""
	if col != nil {
		if col.Dir != "" {
			root = col.Dir
		} else {
			root = col.Name
		}
	}
	return "folder:" + root + ":" + f.Path
}

// branchOpen reads a branch's open state; a branch the user never touched
// starts open, matching the old TreeItem behavior.
func (a *app) branchOpen(key string) bool {
	if v, ok := a.treeOpen[key]; ok {
		return v
	}
	return true
}

// collapseAtStartup folds every root and folder before the first frame. The
// open state is session-only (treeOpen is never written to the session file),
// so a relaunch always starts folded; expanding is a deliberate act.
func (a *app) collapseAtStartup() {
	a.treeOpen = map[string]bool{}
	for _, col := range a.collections {
		a.treeOpen[collectionKey(col)] = false
		var walk func([]*folder)
		walk = func(folders []*folder) {
			for _, f := range folders {
				a.treeOpen[folderKey(col, f)] = false
				walk(f.Children)
			}
		}
		walk(col.Folders)
	}
}

func (a *app) setBranchOpen(key string, open bool) {
	if a.treeOpen == nil {
		a.treeOpen = map[string]bool{}
	}
	a.treeOpen[key] = open
}

// treeRow styles a row like the reference: 30px for the collection root,
// 26px for entries, square corners and a 16px indent per level.
func (a *app) treeRow(c *ui.Context, item ui.TreeItemParts, depth int) ui.Element {
	h := float32(26)
	if depth == 0 {
		h = appTreeRowHeight
	}
	return item.Row.Height(h).Gap(3).AlignItems(ui.Center).
		Padding(0, 6).
		PaddingStart(8 + 16*float32(depth))
}

// guides draws the indent guide lines behind a row: one vertical line per
// ancestor that still has following siblings, the row's own ├/└ and the
// short stub pointing at the content. They are absolute so they never affect
// layout or hit testing.
func (a *app) guides(c *ui.Context, depth int, last bool, ancestry []bool, height float32) {
	if depth <= 0 {
		return
	}
	t := c.Theme()
	for i, cont := range ancestry {
		if !cont {
			continue
		}
		x := float32(i+1)*16 + 8
		ui.Box(c).Width(1).HeightPercent(100).Background(t.Border).Absolute().Left(x).Top(0)
	}
	x := float32(depth-1)*16 + 8
	h := float32(100)
	if last {
		h = 50
	}
	ui.Box(c).Width(1).HeightPercent(h).Background(t.Border).Absolute().Left(x).Top(0)
	ui.Box(c).Width(8).Height(1).Background(t.Border).Absolute().Left(x).Top(height/2 - 0.5)
}

// rootGuide connects an expanded collection root to its first-level rows.
func (a *app) rootGuide(c *ui.Context) {
	t := c.Theme()
	ui.Box(c).Width(1).HeightPercent(50).Background(t.Border).Absolute().Left(8).TopPercent(50)
}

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

func (a *app) branchArrow(c *ui.Context, key string, open *bool) {
	t := c.Theme()
	arrow := ui.Icon(c, iconChevron).FontSize(11).TextColor(t.TextMuted).Shrink(0)
	if *open {
		arrow.Rotate(90)
	}
	if arrow.Clicked() {
		*open = !*open
		a.setBranchOpen(key, *open)
	}
}

// methodColor maps a method to the desktop client's method palette, paired
// for light and dark. RGB avoids parsing hex strings on every frame.
func methodColor(method string, dark bool) ui.Color {
	switch strings.ToUpper(strings.TrimSpace(method)) {
	case "GET":
		if dark {
			return ui.RGB(0x36, 0xad, 0x6a)
		}
		return ui.RGB(0x18, 0xa0, 0x58)
	case "POST":
		if dark {
			return ui.RGB(0x40, 0x98, 0xfc)
		}
		return ui.RGB(0x20, 0x80, 0xf0)
	case "PUT":
		if dark {
			return ui.RGB(0xf2, 0xc9, 0x7d)
		}
		return ui.RGB(0xf0, 0xa0, 0x20)
	case "DELETE":
		if dark {
			return ui.RGB(0xe8, 0x80, 0x80)
		}
		return ui.RGB(0xd0, 0x30, 0x50)
	case "PATCH":
		if dark {
			return ui.RGB(0xb9, 0x8a, 0xff)
		}
		return ui.RGB(0x8a, 0x2b, 0xe2)
	case "GRPC":
		if dark {
			return ui.RGB(0x48, 0xc2, 0xd6)
		}
		return ui.RGB(0x0e, 0x94, 0xa8)
	}
	return ui.RGB(0x8a, 0x91, 0x99)
}

// methodTag is the fixed column the method and the MD badge share, so request
// and document names line up in the tree.
func methodTag(c *ui.Context, method string, kind ...string) {
	if len(kind) > 0 && kind[0] == "grpc" {
		ui.Text(c, "GRPC").FontSize(12.5).FontWeight(500).MinWidth(34).SingleLine().TextColor(ui.RGB(0x7c, 0x3a, 0xed))
		return
	}
	if len(kind) > 0 && kind[0] == "sse" {
		ui.Text(c, "SSE").FontSize(12.5).FontWeight(500).MinWidth(34).SingleLine().TextColor(ui.RGB(0x0e, 0x74, 0x90))
		return
	}
	if len(kind) > 0 && kind[0] == "websocket" {
		ui.Text(c, "WS").FontSize(12.5).FontWeight(500).MinWidth(34).SingleLine().TextColor(ui.RGB(0x0f, 0x76, 0x6e))
		return
	}
	m := strings.ToUpper(strings.TrimSpace(method))
	if m == "" {
		m = "GET"
	}
	ui.Text(c, m).FontSize(12.5).MinWidth(34).SingleLine().TextColor(methodColor(m, c.Theme().Dark))
}

func docTag(c *ui.Context) {
	ui.Text(c, "MD").FontSize(12.5).FontWeight(500).MinWidth(34).TextColor(ui.RGB(0x00, 0x78, 0xd4))
}

// rowMoreButton is the compact "···" that opens a row's menu. It has no border
// or permanent background: it sits in the row and shows a chip while hovered.
func rowMoreButton(c *ui.Context, label string, menu func(*ui.Menu)) {
	t := c.Theme()
	b := ui.ButtonBase(c).Label(label).Width(20).Height(20).Padding(1).Radius(t.Radius).Shrink(0)
	switch {
	case b.Pressed():
		b.Background(t.SurfacePressed)
	case b.Hovered():
		b.Background(t.SurfaceHover)
	}
	b.Children(func() {
		ui.Icon(c, iconMore).FontSize(11).TextColor(t.TextMuted)
	})
	b.PopoverMenuButton(menu)
}

// treeEntries returns a container's children sorted together: info.seq first
// (the client's order), then name; the sort toggle overrides it with A→Z or
// Z→A.
func (a *app) treeEntries(col *collection, f *folder) []treeEntry {
	var folders []*folder
	var requests []*Request
	var docs []*mdDoc
	if f == nil {
		if col == nil {
			return nil
		}
		folders, requests, docs = col.Folders, col.Requests, col.Docs
	} else {
		folders, requests, docs = f.Children, f.Requests, f.Docs
	}
	out := make([]treeEntry, 0, len(folders)+len(requests)+len(docs))
	for _, x := range folders {
		out = append(out, treeEntry{kind: entryFolder, folder: x, seq: x.Seq, name: x.Name})
	}
	for _, x := range requests {
		out = append(out, treeEntry{kind: entryRequest, req: x, seq: x.Seq, name: x.Name})
	}
	for _, x := range docs {
		out = append(out, treeEntry{kind: entryDoc, doc: x, seq: x.Seq, name: x.Name})
	}
	mode := 0
	if col != nil {
		mode = col.SortMode
	}
	sort.SliceStable(out, func(i, j int) bool {
		left, right := strings.ToLower(out[i].name), strings.ToLower(out[j].name)
		switch mode {
		case 1:
			return left < right
		case 2:
			return left > right
		}
		if out[i].seq != out[j].seq {
			return out[i].seq < out[j].seq
		}
		return left < right
	})
	return out
}

// visibleEntries filters the children by the search box. A folder stays when
// its own name or anything below it matches, so ancestors are never lost.
func (a *app) visibleEntries(col *collection, f *folder) []treeEntry {
	entries := a.treeEntries(col, f)
	q := strings.ToLower(strings.TrimSpace(a.filter))
	if q == "" {
		return entries
	}
	out := make([]treeEntry, 0, len(entries))
	for _, e := range entries {
		if a.entryMatches(e, q) {
			out = append(out, e)
		}
	}
	return out
}

func (a *app) entryMatches(e treeEntry, q string) bool {
	switch e.kind {
	case entryFolder:
		return strings.Contains(strings.ToLower(e.folder.Name), q) || folderMatches(e.folder, q)
	case entryRequest:
		return treeMatch(e.req, q)
	case entryDoc:
		return strings.Contains(strings.ToLower(e.doc.Name), q)
	}
	return false
}

func folderMatches(f *folder, q string) bool {
	for _, r := range f.Requests {
		if treeMatch(r, q) {
			return true
		}
	}
	for _, d := range f.Docs {
		if strings.Contains(strings.ToLower(d.Name), q) {
			return true
		}
	}
	for _, child := range f.Children {
		if strings.Contains(strings.ToLower(child.Name), q) || folderMatches(child, q) {
			return true
		}
	}
	return false
}

func (a *app) collectionNode(c *ui.Context, tree ui.TreeParts, col *collection, idx int) {
	t := c.Theme()
	key := collectionKey(col)
	open := a.branchOpen(key)
	c.Key(key)
	item := tree.Item(&open)
	row := a.treeRow(c, item, 0)
	row.Label(T("集合行 ") + col.Name)
	nameToggled := false
	active := a.currentCollection() == col
	entries := a.visibleEntries(col, nil)
	switch {
	case active:
		row.Background(t.Accent.Alpha(0.12))
	case row.Hovered():
		row.Background(t.SurfaceHover)
	}
	row.ContextMenu(func(m *ui.Menu) { a.collectionMenu(m, col) })
	row.Children(func() {
		if active {
			ui.Box(c).Width(2).HeightPercent(100).Background(t.Accent).Absolute().Left(0).Top(0)
		}
		if open && len(entries) > 0 {
			a.rootGuide(c)
		}
		a.branchArrow(c, key, &open)
		nameBtn := ui.ButtonBase(c).Label(T("集合名称 ")+col.Name).Height(20).Padding(0, 2).Radius(0).Shrink(0)
		if nameBtn.Clicked() {
			nameToggled = true
			open = !open
			a.setBranchOpen(key, open)
		}
		nameBtn.Children(func() {
			name := ui.Text(c, col.Name).FontSize(12.5).SingleLine().Tooltip(col.Name)
			switch {
			case active:
				name.TextColor(t.Accent)
			case len(a.collections) > 1:
				name.TextColor(t.TextMuted)
			}
		})
		if label, ro := syncBadge(col); label != "" {
			syncBadgeChip(c, label, ro)
		}
		ui.Spacer(c).Grow(1)
		rowMoreButton(c, T("集合菜单 ")+col.Name, func(m *ui.Menu) { a.collectionMenu(m, col) })
	})
	if row.Clicked() {
		a.setActiveCollection(idx)
		// Startup folds every root, so a click on the row is the natural way
		// back in; the chevron still collapses. A name click already toggled
		// this branch, so do not let the parent row reopen it.
		if !nameToggled && !open {
			open = true
			a.setBranchOpen(key, true)
		}
	}
	if from, ok := ui.Drop[treeDrag](row); ok {
		a.moveTreeEntryTo(from, col, "")
	}
	if open {
		item.Group(func() {
			a.renderEntries(c, tree, col, nil, entries, 1, nil)
		})
	}
}

func (a *app) renderEntries(c *ui.Context, tree ui.TreeParts, col *collection, f *folder, entries []treeEntry, depth int, ancestry []bool) {
	for i, e := range entries {
		last := i == len(entries)-1
		switch e.kind {
		case entryFolder:
			a.folderNode(c, tree, col, e.folder, depth, last, ancestry)
		case entryRequest:
			a.requestNode(c, tree, col, e.req, depth, last, ancestry)
		case entryDoc:
			a.docNode(c, tree, col, e.doc, depth, last, ancestry)
		}
	}
}

func (a *app) folderNode(c *ui.Context, tree ui.TreeParts, col *collection, f *folder, depth int, last bool, ancestry []bool) {
	t := c.Theme()
	key := folderKey(col, f)
	open := a.branchOpen(key)
	c.Key(key)
	item := tree.Item(&open)
	row := a.treeRow(c, item, depth)
	row.Label(T("分组行 ") + f.Name)
	nameToggled := false
	if row.Hovered() {
		row.Background(t.SurfaceHover)
	}
	row.Drag(treeDrag{kind: entryFolder, id: f.Path})
	row.ContextMenu(func(m *ui.Menu) { a.folderMenu(m, col, f) })
	row.Children(func() {
		a.guides(c, depth, last, ancestry, 26)
		a.branchArrow(c, key, &open)
		nameBtn := ui.ButtonBase(c).Label(T("分组名称 ")+f.Name).Height(20).Padding(0, 2).Radius(0).Shrink(0)
		if nameBtn.Clicked() {
			nameToggled = true
			open = !open
			a.setBranchOpen(key, open)
		}
		nameBtn.Children(func() {
			ui.Text(c, f.Name).FontSize(12.5).SingleLine().Tooltip(f.Name)
		})
		ui.Spacer(c).Grow(1)
		if row.Hovered() {
			rowMoreButton(c, T("分组菜单 ")+f.Name, func(m *ui.Menu) { a.folderMenu(m, col, f) })
		}
	})
	if _, over := ui.DragOver[treeDrag](row); over {
		if a.dragHover(key) && !open {
			open = true
			a.setBranchOpen(key, true)
		}
		c.After(50 * time.Millisecond)
	} else {
		a.dragLeave(key)
	}
	if from, ok := ui.Drop[treeDrag](row); ok {
		a.moveTreeEntryTo(from, col, f.Path)
	}
	if row.Clicked() && !nameToggled {
		open = !open
		a.setBranchOpen(key, open)
	}
	if !open {
		return
	}
	entries := a.visibleEntries(col, f)
	// A folder whose own name matches shows all of its children, not just the
	// ones whose names also match.
	if q := strings.ToLower(strings.TrimSpace(a.filter)); q != "" && strings.Contains(strings.ToLower(f.Name), q) {
		entries = a.treeEntries(col, f)
	}
	next := make([]bool, 0, len(ancestry)+1)
	next = append(next, ancestry...)
	next = append(next, !last)
	item.Group(func() {
		a.renderEntries(c, tree, col, f, entries, depth+1, next)
	})
}

func (a *app) requestNode(c *ui.Context, tree ui.TreeParts, col *collection, r *Request, depth int, last bool, ancestry []bool) {
	t := c.Theme()
	item := tree.Item(nil)
	row := a.treeRow(c, item, depth)
	row.Label(T("请求行 ") + r.Name)
	selected := a.selected == r.ID
	multi := a.selectedIDs["req|"+r.ID]
	switch {
	case selected || multi:
		row.Background(t.Accent.Alpha(0.14))
	case row.Hovered():
		row.Background(t.SurfaceHover)
	}
	row.Drag(treeDrag{kind: entryRequest, id: r.ID, folder: r.Folder})
	row.ContextMenu(func(m *ui.Menu) { a.requestMenu(m, r) })
	row.Children(func() {
		a.guides(c, depth, last, ancestry, 26)
		methodTag(c, r.Method, r.Kind)
		name := ui.Text(c, r.Name).FontSize(12.5).SingleLine().Tooltip(r.Name).Grow(1)
		if selected {
			name.FontWeight(500)
		}
		lifecycleBadge(c, r)
		if selected || row.Hovered() {
			rowMoreButton(c, T("请求菜单 ")+r.Name, func(m *ui.Menu) { a.requestMenu(m, r) })
		}
	})
	if from, ok := ui.Drop[treeDrag](row); ok {
		a.reorderTreeEntry(from, treeDrag{kind: entryRequest, id: r.ID, folder: r.Folder})
	}
	if row.Clicked() {
		mods := row.ClickModifiers()
		if mods&ui.Cmd != 0 || mods&ui.Shift != 0 {
			a.toggleSelected("req", r.ID)
		} else {
			a.selectedIDs = map[string]bool{}
			a.openRequest(r)
		}
	}
}

func (a *app) docNode(c *ui.Context, tree ui.TreeParts, col *collection, d *mdDoc, depth int, last bool, ancestry []bool) {
	t := c.Theme()
	item := tree.Item(nil)
	row := a.treeRow(c, item, depth)
	row.Label(T("文档行 ") + d.Name)
	selected := a.selected == d.ID
	multi := a.selectedIDs["doc|"+d.Path]
	switch {
	case selected || multi:
		row.Background(t.Accent.Alpha(0.14))
	case row.Hovered():
		row.Background(t.SurfaceHover)
	}
	row.Drag(treeDrag{kind: entryDoc, id: d.Path, folder: d.Folder})
	row.ContextMenu(func(m *ui.Menu) { a.docMenu(m, d) })
	row.Children(func() {
		a.guides(c, depth, last, ancestry, 26)
		docTag(c)
		name := ui.Text(c, d.Name).FontSize(12.5).SingleLine().Tooltip(d.Name).Grow(1)
		if selected {
			name.FontWeight(500)
		}
		if selected || row.Hovered() {
			rowMoreButton(c, T("文档菜单 ")+d.Name, func(m *ui.Menu) { a.docMenu(m, d) })
		}
	})
	if from, ok := ui.Drop[treeDrag](row); ok {
		a.reorderTreeEntry(from, treeDrag{kind: entryDoc, id: d.Path, folder: d.Folder})
	}
	if row.Clicked() {
		mods := row.ClickModifiers()
		if mods&ui.Cmd != 0 || mods&ui.Shift != 0 {
			a.toggleSelected("doc", d.Path)
		} else {
			a.selectedIDs = map[string]bool{}
			a.openDoc(d)
		}
	}
}

// collectionMenu is shared by the row's right-click and its ··· button, so
// both offer exactly the same actions.
func (a *app) collectionMenu(m *ui.Menu, col *collection) {
	if m.Item(T("新建请求")).Chosen() {
		a.newScratch()
	}
	if m.Item(T("新建 MD 文档")).Chosen() {
		a.newDocOpen = true
		a.newDocName = ""
		a.newDocFolder = ""
	}
	if m.Item(T("新建分组")).Chosen() {
		a.newFolderOpen = true
		a.newFolderName = ""
		a.newFolderParent = ""
	}
	m.Separator()
	if m.Item(T("刷新集合")).Chosen() {
		a.reloadCollection(col)
	}
	if m.Item(T("展开全部")).Chosen() {
		a.expandAll()
	}
	if m.Item(T("折叠全部")).Chosen() {
		a.collapseAll()
	}
	if m.Item(T("在文件管理器中打开")).Chosen() && col.Dir != "" {
		if err := openPath(col.Dir); err != nil {
			a.setStatus(err.Error(), true)
		}
	}
	m.Separator()
	if m.Item(T("关闭集合")).Disabled(len(a.collections) <= 1).Chosen() {
		a.askCloseCollection(col)
	}
}

func (a *app) folderMenu(m *ui.Menu, col *collection, f *folder) {
	if m.Item(T("新建子分组")).Chosen() {
		a.newFolderOpen = true
		a.newFolderName = ""
		a.newFolderParent = f.Path
	}
	if m.Item(T("在此新建请求")).Chosen() {
		a.newRequestInFolder(f.Path)
	}
	if m.Item(T("在此新建 MD 文档")).Chosen() {
		a.newDocOpen = true
		a.newDocName = ""
		a.newDocFolder = f.Path
	}
	if m.Item(T("在文件管理器中打开")).Chosen() && col.Dir != "" {
		if err := openPath(col.Dir + "/" + f.Path); err != nil {
			a.setStatus(err.Error(), true)
		}
	}
	if m.Item(T("克隆分组")).Chosen() {
		a.cloneFolderAt(f)
	}
	if m.Item(T("重命名分组…")).Chosen() {
		a.openRenameFolder(f)
	}
	if m.Item(T("删除分组…")).Chosen() {
		a.confirmDeleteFolder(f)
	}
	m.Separator()
	if m.Item(T("刷新集合")).Chosen() {
		a.reloadCollection(col)
	}
}

func (a *app) requestMenu(m *ui.Menu, r *Request) {
	if m.Item(T("打开")).Chosen() {
		a.openRequest(r)
	}
	if m.Item(T("复制 URL")).Chosen() {
		mygo.Clipboard.WriteText(r.URL)
		a.setStatus(T("已复制 URL"), false)
	}
	if r.ID != "" && m.Item(T("在文件管理器中打开")).Chosen() {
		a.openContainingDir(r.ID)
	}
	m.Separator()
	if m.Item(T("重命名…")).Chosen() {
		a.openRenameRequest(r)
	}
	// Save As used to sit in the request's URL row; the design keeps only the
	// save icon there, so the copy-with-another-name lives here, where a
	// request is managed.
	if m.Item(T("另存为…")).Chosen() {
		if tb := a.activeTab(); tb == nil || tb.Req != r {
			a.openRequest(r)
		}
		a.saveAsName = r.Name
		a.saveAsOpen = true
	}
	if m.Item(T("删除…")).Chosen() {
		a.confirmDeleteRequest(r)
	}
}

func (a *app) docMenu(m *ui.Menu, d *mdDoc) {
	if m.Item(T("打开")).Chosen() {
		a.openDoc(d)
	}
	if m.Item(T("复制路径")).Chosen() {
		mygo.Clipboard.WriteText(d.Path)
		a.setStatus(T("已复制文档路径 ")+d.Path, false)
	}
	if d.Path != "" && m.Item(T("在文件管理器中打开")).Chosen() {
		a.openContainingDir(d.Path)
	}
	m.Separator()
	if m.Item(T("重命名…")).Chosen() {
		a.openRenameDoc(d)
	}
	if m.Item(T("删除…")).Chosen() {
		a.confirmDeleteDoc(d)
	}
}

func (a *app) expandAll() {
	a.treeOpen = map[string]bool{}
	a.setStatus(T("已展开全部分组"), false)
}

func (a *app) collapseAll() {
	if a.treeOpen == nil {
		a.treeOpen = map[string]bool{}
	}
	for _, col := range a.collections {
		var walk func([]*folder)
		walk = func(folders []*folder) {
			for _, f := range folders {
				a.treeOpen[folderKey(col, f)] = false
				walk(f.Children)
			}
		}
		walk(col.Folders)
	}
	a.setStatus(T("已折叠全部分组"), false)
}

func (a *app) reloadCollection(col *collection) {
	if col.Dir == "" {
		a.setStatus(T("内置示例集合没有可刷新的目录"), true)
		return
	}
	nc, err := loadCollection(col.Dir)
	if err != nil {
		a.setStatus(err.Error(), true)
		return
	}
	for i, existing := range a.collections {
		if existing == col {
			a.collections[i] = nc
			break
		}
	}
	a.syncMockRoutes()
	a.setStatus(T("已刷新集合 ")+nc.Name, false)
}

func (a *app) askCloseCollection(col *collection) {
	if len(a.collections) <= 1 {
		a.setStatus(T("至少保留一个集合"), true)
		return
	}
	a.confirmTitle = T("关闭集合")
	a.confirmText = T("关闭「") + col.Name + T("」只会从工作区移除，不会删除磁盘文件。")
	a.confirmOK = T("关闭集合")
	a.confirmRun = func() { a.closeCollection(col) }
	a.confirmOpen = true
}

func (a *app) closeCollection(col *collection) {
	if len(a.collections) <= 1 {
		a.setStatus(T("至少保留一个集合"), true)
		return
	}
	a.saveRootUI()
	for i, existing := range a.collections {
		if existing == col {
			a.collections = append(a.collections[:i], a.collections[i+1:]...)
			delete(a.envNames, col.Name)
			// Closing the root of an open share ends the session with it; the
			// pane would otherwise draw a collection that is no longer listed.
			if a.share != nil && a.share.Col == col {
				a.share = nil
			}
			if a.activeCol > i {
				a.activeCol--
			}
			if a.activeCol >= len(a.collections) {
				a.activeCol = len(a.collections) - 1
			}
			if a.activeCol < 0 {
				a.activeCol = 0
			}
			a.restoreRootUI()
			a.remember()
			a.setStatus(T("已关闭集合 ")+col.Name, false)
			return
		}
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

func (a *app) toggleSelected(kind, id string) {
	if a.selectedIDs == nil {
		a.selectedIDs = map[string]bool{}
	}
	key := kind + "|" + id
	if a.selectedIDs[key] {
		delete(a.selectedIDs, key)
	} else {
		a.selectedIDs[key] = true
	}
}

func (a *app) confirmDeleteSelected() {
	if len(a.selectedIDs) == 0 {
		return
	}
	n := len(a.selectedIDs)
	a.confirmTitle = T("删除所选")
	a.confirmText = T("将把选中的 ") + itoa(n) + T(" 项移动到 .trash，可从回收站恢复。")
	a.confirmOK = T("删除所选")
	a.confirmRun = a.deleteSelected
	a.confirmOpen = true
}

func (a *app) deleteSelected() {
	c := a.currentCollection()
	if c == nil {
		return
	}
	keys := make([]string, 0, len(a.selectedIDs))
	for k := range a.selectedIDs {
		keys = append(keys, k)
	}
	for _, key := range keys {
		parts := strings.SplitN(key, "|", 2)
		if len(parts) != 2 {
			continue
		}
		switch parts[0] {
		case "req":
			if r := findRequest(c, parts[1]); r != nil {
				if err := deleteRequestFile(c, r); err != nil {
					a.setStatus(err.Error(), true)
					return
				}
			}
		case "doc":
			if d := findDoc(c, parts[1]); d != nil {
				if err := deleteDocFile(c, d); err != nil {
					a.setStatus(err.Error(), true)
					return
				}
			}
		}
	}
	a.dropTabs(func(t *tab) bool {
		if t.Req != nil {
			return !a.selectedIDs["req|"+t.Req.ID]
		}
		if t.Doc != nil {
			return !a.selectedIDs["doc|"+t.Doc.Path]
		}
		return true
	})
	a.selectedIDs = map[string]bool{}
	a.reloadCollection(c)
	a.setStatus(T("已移动所选到回收站"), false)
}

func itoa(n int) string {
	if n == 0 {
		return "0"
	}
	var b [20]byte
	i := len(b)
	for n > 0 {
		i--
		b[i] = byte('0' + n%10)
		n /= 10
	}
	return string(b[i:])
}

func (a *app) cloneFolderAt(f *folder) {
	c := a.currentCollection()
	if c == nil || c.Dir == "" {
		a.setStatus(T("请先打开磁盘集合再克隆分组"), true)
		return
	}
	rel, err := cloneFolder(c, f)
	if err != nil {
		a.setStatus(err.Error(), true)
		return
	}
	a.reloadCollection(c)
	a.setStatus(T("已克隆分组到 ")+rel, false)
}

func (a *app) newRequestInFolder(folder string) {
	c := a.currentCollection()
	if c == nil || c.Dir == "" {
		a.setStatus(T("请先打开磁盘集合再新建请求"), true)
		return
	}
	r, err := createRequest(c, folder, T("新建请求"))
	if err != nil {
		a.setStatus(err.Error(), true)
		return
	}
	a.reloadCollection(c)
	nc := a.currentCollection()
	if nc != nil {
		if found := findRequest(nc, r.ID); found != nil {
			a.openRequest(found)
		}
	}
	a.setStatus(T("已新建请求 ")+r.Name, false)
}

func (a *app) openContainingDir(rel string) {
	c := a.currentCollection()
	if c == nil || c.Dir == "" {
		a.setStatus(T("内置示例集合没有所在目录"), true)
		return
	}
	path := filepath.Dir(filepath.Join(c.Dir, filepath.FromSlash(rel)))
	if err := openPath(path); err != nil {
		a.setStatus(T("打开目录失败：")+err.Error(), true)
	}
}

// pickDirectory is a variable so tests can answer without a native dialog.
var pickDirectory = func(parent *mygo.Window, title string) ([]string, error) {
	return mygo.Dialog.Open(mygo.OpenDialogOptions{
		Title:     title,
		Directory: true,
		Parent:    parent,
	})
}

// chooseCollectionDir opens the system's directory picker. Dialogs block, so
// it runs on its own goroutine; Context.Invalidate may be called from any.
func (a *app) chooseCollectionDir(c *ui.Context) {
	choose := func() {
		paths, err := pickDirectory(a.win, T("选择集合目录"))
		if err != nil {
			a.setStatus(T("选择目录失败：")+err.Error(), true)
			return
		}
		if len(paths) == 0 {
			return
		}
		a.addCollection(paths[0])
		if c != nil {
			c.Invalidate()
		}
	}
	// Without a window (headless tests) there is no dialog to block, and
	// running inline keeps the state change observable without a race.
	if a.win == nil {
		choose()
		return
	}
	go choose()
}

func treeMatch(r *Request, filter string) bool {
	if filter == "" {
		return true
	}
	q := strings.ToLower(strings.TrimSpace(filter))
	return strings.Contains(strings.ToLower(r.Name), q) ||
		strings.Contains(strings.ToLower(r.URL), q) ||
		strings.Contains(strings.ToLower(r.Folder), q) ||
		strings.Contains(strings.ToLower(r.Method), q)
}
