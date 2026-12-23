package app

import (
	"sort"
	"strconv"
	"strings"

	"github.com/egoist/mygo"
	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
)

// openPath is a variable so tests can observe the target without launching a
// file manager.
var openPath = mygo.Shell.OpenPath

const (
	entryFolder = iota
	entryRequest
	entryDoc
)

// treeEntry is one child of a container, whichever kind it is. Requests,
// documents and folders are sorted together by info.seq (the desktop
// client's order).
// treeDrag is what a row carries while being dragged. col is the collection the
// row belongs to: the tree draws every root at once, so the source of a drag is
// not necessarily the active one and reading currentCollection() would move a
// same-named file in the wrong root.
type treeDrag struct {
	kind   int
	id     string
	folder string
	col    *collection
}

type treeEntry struct {
	kind   int
	folder *folder
	req    *Request
	doc    *mdDoc
	seq    int
	name   string
	// lower is name lowercased once, when the entry is built. The comparison
	// runs O(n log n) times per container and used to call strings.ToLower on
	// both sides every time.
	lower string
}

// treeToolbar draws the icon actions and the sort toggle, as the reference
// does: no title text, just compact 24px icons above the search field.
func (a *app) treeToolbar() {
	ui.Row().Style(s.Padding(6, 8, 0, 8), s.Gap(2), s.Align(s.Center)).Children(func() {
		treeIconButton(iconPlus, T("新建文档")).OnClick(func() {
			a.openNewDoc("")
		})
		// Straight to the system picker: the directory dialog that used to sit
		// in between only restated what the picker already asks.
		treeIconButton(iconFolder, T("打开集合目录")).OnClick(func() {
			a.chooseCollectionDir()
		})
		if a.currentCollection() != nil {
			treeIconButton(iconTransfer, T("导入 / 导出")).OnClick(func() {
				a.openTransfer(transferImport)
			})
		}
		if len(a.selectedIDs) > 0 {
			treeIconButton(iconTrash, T("删除所选")).OnClick(func() {
				a.confirmDeleteSelected()
			})
		}
		ui.Spacer().Style(s.Grow(1))
		if col := a.currentCollection(); col != nil {
			mode := normSortMode(col.SortMode)
			label := []string{T("顺序"), "A→Z", "Z→A"}[mode]
			treeIconButton(iconSort, T("排序：")+label).OnClick(func() {
				col.SortMode = (mode + 1) % 3
				// The tree is rebuilt from the sidebar's revision, so the new
				// order and the button's own label both follow.
				a.bumpSidebar()
			})
		}
	})
}

func (a *app) treeSearch() {
	ui.Row().Style(s.Padding(0, 10, 6, 10), s.Gap(4), s.Align(s.Center)).Children(func() {
		// Typing drives the filter's own signal, which the tree rows follow; the
		// field itself is not rebuilt, so the caret and the focus stay put.
		in := ui.TextInput(a.filterSignal())
		in.Placeholder(T("搜索请求…")).Label(T("过滤请求"))
		// The field writes its signal, which the rows follow; the watch keeps
		// the filter field and the rest of the app in step (a synced filter
		// matches the model and is skipped).
		watchAfterChange(a.filterSignal().Get, func() string { return a.filter }, a.setFilter)
		in.Style(s.Grow(1), s.FontSize(12.5))
		// The clear button is shown while the filter is set, so it follows the
		// signal rather than the once-read field.
		ui.Show(func() bool { return a.filterSignal().Get() != "" }, func() {
			treeIconButton(iconClose, T("清空过滤")).OnClick(func() {
				a.setFilter("")
			})
		})
	})
}

// treeIconButton is the borderless 24px action the reference uses in the
// sidebar toolbar: a hover chip only, no permanent outline.
func treeIconButton(icon *ui.SVG, label string) ui.Element {
	b := ui.ButtonBase().Label(label).Style(s.Width(24), s.Height(24), s.Padding(3), s.Radius(5), s.NoShrink(true)).Tooltip(label)
	b.Style(s.Pressed(s.Background(s.Palette.SurfacePressed)), s.Hover(s.Background(s.Palette.SurfaceHover)))
	b.Children(func() {
		ui.Icon(icon).Style(s.FontSize(17), s.TextColor(s.Palette.TextMuted))
	})
	return b
}

// syncBadgeChip is the small pill next to a synced root: accent for a cloud
// root, muted for a read-only mirror. Local roots show nothing at all.
func syncBadgeChip(label string, readOnly bool) {
	fg := s.Palette.Accent
	if readOnly {
		fg = s.Palette.TextMuted
	}
	ui.Row().Style(s.NoShrink(true), s.Padding(0, 5), s.Background(fg.Alpha(0.12)), s.Radius(3)).Children(func() {
		ui.Text(label).Style(s.FontSize(9.5), s.TextColor(fg), s.SingleLine(true))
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
	// Called after the window is up (a reset, a test), the tree is told: the
	// folded state lives in this map, and the rows were built from the old one.
	a.bumpSidebar()
}

func (a *app) setBranchOpen(key string, open bool) {
	if a.treeOpen == nil {
		a.treeOpen = map[string]bool{}
	}
	a.treeOpen[key] = open
	// The tree is rebuilt from the sidebar's revision: a collapsed branch has
	// to be told. Only the sidebar changes, so the work area is left alone.
	a.bumpSidebar()
}

// commitBranchOpen writes back a branch state the tree changed on its own.
//
// The framework's Left/Right (and assistive technology) set the *bool passed to
// tree.Item directly; the app passed a variable read from treeOpen at the top
// of the frame, so the change vanished on the next rebuild. Comparing after the
// build and storing the difference is what makes a keyboard collapse stick.
func (a *app) commitBranchOpen(key string, want bool) {
	// While searching, an expanded branch is a per-frame effect of the filter
	// (see the auto-expand above): writing it back would make the search change
	// the user's collapse state, which they never asked for.
	if a.filter != "" {
		return
	}
	if a.branchOpen(key) != want {
		a.setBranchOpen(key, want)
	}
}

// rowActionVisible is the one visibility rule all four row kinds follow: a
// row's "···" and gear show while the row or the button itself is hovered or
// focused, while the row is selected, or while its menu is open.
//
// It answers a function of the state rather than a bool: 1.0 draws a view once,
// so the row's hover has to reach the buttons as a signal — a bool read as the
// row was made could only ever say "hidden".
func rowActionVisible(row ui.Element, hovered func() bool, menuOpen, selected bool, acts ...ui.Element) func() bool {
	return func() bool {
		if menuOpen || selected || (hovered != nil && hovered()) || row.Focused() {
			return true
		}
		for _, e := range acts {
			if e.Focused() {
				return true
			}
		}
		return false
	}
}

// hideRowActions takes actions out of sight but leaves them in the layout: the
// row keeps its 20px slot so the name never jumps sideways, and the nodes stay
// alive because the "···" owns its popover menu. IgnoreInput keeps a click on
// the invisible chip from opening a menu nobody asked for. Both the opacity and
// the press follow the visibility function, so hovering a row really brings
// its buttons in and lets them be pressed.
func hideRowActions(visible func() bool, acts ...ui.Element) {
	for _, e := range acts {
		e.Style(ui.LiveOpacity(func() float32 {
			if visible() {
				return 1
			}
			return 0
		})).IgnoreInput(func() bool { return !visible() })
	}
}

// guides draws the indent guide lines behind a row: one vertical line per
// ancestor that still has following siblings, the row's own ├/└ and the
// short stub pointing at the content. They are absolute so they never affect
// layout or hit testing.
func (a *app) guides(depth int, last bool, ancestry []bool, height float32) {
	if depth <= 0 {
		return
	}

	for i, cont := range ancestry {
		if !cont {
			continue
		}
		x := float32(i+1)*16 + 8
		ui.Box().Style(s.Width(1), s.Height(s.Percent(100)), s.Background(s.Palette.Border), s.Position(s.Absolute), s.Left(x), s.Top(0))
	}
	x := float32(depth-1)*16 + 8
	h := float32(100)
	if last {
		h = 50
	}
	ui.Box().Style(s.Width(1), s.Height(s.Percent(h)), s.Background(s.Palette.Border), s.Position(s.Absolute), s.Left(x), s.Top(0))
	ui.Box().Style(s.Width(8), s.Height(1), s.Background(s.Palette.Border), s.Position(s.Absolute), s.Left(x), s.Top(height/2-0.5))
}

// rootGuide connects an expanded collection root to its first-level rows.
func (a *app) rootGuide() {
	ui.Box().Style(s.Width(1), s.Height(s.Percent(50)), s.Background(s.Palette.Border), s.Position(s.Absolute), s.Left(8), s.Top(s.Percent(50)))
}

// itoa keeps the call sites short; the standard library does the work (the
// hand-written loop this used to be was longer and no faster).
func itoa(n int) string { return strconv.Itoa(n) }

// normSortMode keeps the three sort modes in range. The label table and the
// sort switch must read the same value: taking the label at %3 while sorting on
// the raw number showed "A→Z" for a mode that sorted by seq.
func normSortMode(m int) int {
	if m < 0 || m > 2 {
		return 0
	}
	return m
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
		out = append(out, treeEntry{kind: entryFolder, folder: x, seq: x.Seq, name: x.Name, lower: strings.ToLower(x.Name)})
	}
	for _, x := range requests {
		out = append(out, treeEntry{kind: entryRequest, req: x, seq: x.Seq, name: x.Name, lower: strings.ToLower(x.Name)})
	}
	for _, x := range docs {
		out = append(out, treeEntry{kind: entryDoc, doc: x, seq: x.Seq, name: x.Name, lower: strings.ToLower(x.Name)})
	}
	mode := 0
	if col != nil {
		mode = normSortMode(col.SortMode)
	}
	sort.SliceStable(out, func(i, j int) bool {
		switch mode {
		case 1:
			return out[i].lower < out[j].lower
		case 2:
			return out[i].lower > out[j].lower
		}
		if out[i].seq != out[j].seq {
			return out[i].seq < out[j].seq
		}
		return out[i].lower < out[j].lower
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
		return strings.Contains(e.lower, q) || a.folderMatches(e.folder, q)
	case entryRequest:
		return treeMatch(e.req, q)
	case entryDoc:
		return strings.Contains(e.lower, q)
	}
	return false
}

// folderMatches reports whether anything inside the folder matches. The answer
// is memoized per build: without it the same subtree was walked again at every
// level above it, so a ten-deep tree visited each leaf about ten times on every
// keystroke.
func (a *app) folderMatches(f *folder, q string) bool {
	if f == nil {
		return false
	}
	// The cache is keyed by filter text too, so switching the search or a test
	// calling with another query cannot read an answer meant for the old one.
	if a.matchCache == nil || a.matchCacheQ != q {
		a.matchCache = map[*folder]bool{}
		a.matchCacheQ = q
	}
	if hit, ok := a.matchCache[f]; ok {
		return hit
	}
	// Reserve the slot before recursing: a malformed tree with a cycle would
	// otherwise recurse forever, and the false is overwritten below when there
	// really is a match.
	a.matchCache[f] = false
	hit := false
	for _, r := range f.Requests {
		if treeMatch(r, q) {
			hit = true
			break
		}
	}
	if !hit {
		for _, d := range f.Docs {
			if strings.Contains(strings.ToLower(d.Name), q) {
				hit = true
				break
			}
		}
	}
	if !hit {
		for _, child := range f.Children {
			if strings.Contains(strings.ToLower(child.Name), q) || a.folderMatches(child, q) {
				hit = true
				break
			}
		}
	}
	a.matchCache[f] = hit
	return hit
}

// collectionSelected reports whether the collection's own row is the selected
// item. A collection is a row like any other: it is lit while its overview or
// its settings tab is what the window shows, and clicking a request, document or
// folder inside it hands the selection over to that row. The root a tab happens
// to live in is not selection, and owning the selected request does not light
// the parent — the tree shows exactly one selected row at a time.
func (a *app) collectionSelected(col *collection) bool {
	if col == nil || a.selected == "" {
		return false
	}
	return a.selected == overviewSelection(col)
}

// folderSelected reports whether the folder's own row is the selected item,
// which is the case while its settings tab is active.
func (a *app) folderSelected(col *collection, f *folder) bool {
	if col == nil || f == nil || a.selected == "" {
		return false
	}
	return a.selected == folderSelection(collectionKey(col), f.Path)
}

// treeMaxDepth stops the recursive walk. A directory tree deep enough to reach
// it is a mistake or a hand-made layout, and drawing every level costs elements
// per level per frame; past this point the rows simply stop, which the user can
// see and fix by reorganizing.
const treeMaxDepth = 32

// pickDirectory is a variable so tests can answer without a native dialog.
var pickDirectory = func(parent *mygo.Window, title string) ([]string, error) {
	return mygo.Dialog.Open(mygo.OpenDialogOptions{
		Title:     title,
		Directory: true,
		Parent:    parent,
	})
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

// syncBadgeFor is the tree chip for a root: the binding's own label, but
// 「同步已暂停」 when the bottom-bar overview turned this collection off.
// Showing 自动 for a paused root would claim it is still syncing.
func (a *app) syncBadgeFor(col *collection) (string, bool) {
	label, ro := syncBadge(col)
	if label != "" && col != nil && col.Binding.IsBound() && !a.syncRootEnabled(col) {
		return T("同步已暂停"), true
	}
	if label != "" && col != nil && col.Binding.IsBound() && a.syncRootEnabled(col) && a.syncHasRemoteUpdate(col) {
		label += " · " + T("有更新")
	}
	return label, ro
}
