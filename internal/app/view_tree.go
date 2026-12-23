package app

import (
	"sort"
	"strconv"
	"strings"
	"time"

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

func (a *app) tree() ui.Element {
	c := ui.Current()
	_ = c
	t := c.Theme()
	bg := s.Palette.Surface
	if t.Dark {
		// The reference sidebar uses the window background in dark mode; a
		// lighter Surface there would read as a raised panel.
		bg = s.Palette.Background
	}
	return ui.Column().Style(s.Background(bg)).Children(func() {
		a.treeToolbar()
		a.treeSearch()
		ui.ScrollView().Style(s.Grow(1), s.Padding(4, 0, 10, 0)).Children(func() {
			if len(a.collections) == 0 {
				emptyState(T("没有打开的集合"), T("点「打开集合」选一个目录；没有 opencollection.yml 的目录可以初始化成集合。"))
				return
			}
			// The rows follow the filter's own signal: a keystroke in the search
			// field rebuilds them, while the field itself stays mounted above.
			ui.DynamicOn(func() string { return a.filterSignal().Get() }, func(string) {
				tree := newCompatTree()
				tree.Root.Children(func() {
					// One match cache per build: the filter answer for a folder is
					// the same for every level above it in this frame.
					a.matchCache = map[*folder]bool{}
					for i, col := range a.collections {
						a.collectionNode(tree, col, i)
					}
				})
			})
		})
	})
}

// treeToolbar draws the icon actions and the sort toggle, as the reference
// does: no title text, just compact 24px icons above the search field.
func (a *app) treeToolbar() {
	c := ui.Current()
	_ = c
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
			// TODO(mygo 1.0): this handler changes col.SortMode, which the view now reads once: keep it in a signal (ui.NewSignal) and give the elements showing it the signal or a function
			treeIconButton(iconSort, T("排序：")+label).OnClick(func() {
				col.SortMode = (mode + 1) % 3
				// The tree is rebuilt from the revision, so the new order and
				// the button's own label both follow.
				a.uiBump()
			})
		}
	})
}

func (a *app) treeSearch() {
	c := ui.Current()
	_ = c
	ui.Row().Style(s.Padding(0, 10, 6, 10), s.Gap(4), s.Align(s.Center)).Children(func() {
		// Typing drives the filter's own signal, which the tree rows follow; the
		// field itself is not rebuilt, so the caret and the focus stay put.
		in := ui.TextInput(a.filterSignal())
		in.Placeholder(T("搜索请求…")).Label(T("过滤请求")).OnChange(func() {
			a.filter = a.filterSignal().Get()
		})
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
	// TODO(mygo 1.0): Pressed() is gone: style the press with s.Pressed(…), or use .OnPointer
	// TODO(mygo 1.0): Hovered() is gone: style the hover with s.Hover(…), or follow it with .OnHover(func(in bool) { … })
	b.Style(s.Pressed(s.Background(s.Palette.SurfacePressed)), s.Hover(s.Background(s.Palette.SurfaceHover)))
	b.Children(func() {
		ui.Icon(icon).Style(s.FontSize(13), s.TextColor(s.Palette.TextMuted))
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
	// TODO(mygo 1.0): .Background(fg.Alpha(0.12)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Background(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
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
	a.uiBump()
}

func (a *app) setBranchOpen(key string, open bool) {
	if a.treeOpen == nil {
		a.treeOpen = map[string]bool{}
	}
	a.treeOpen[key] = open
	// The tree is rebuilt from the revision: a collapsed branch has to be told.
	a.uiBump()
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

// requestMenuKey and docMenuKey name a request's and a document's "···" menu in
// app.treeMenuOpen. Roots and folders already carry a key and reuse it; these
// two row kinds have none, so they get their own prefix.
func requestMenuKey(r *Request) string { return "reqmenu:" + r.ID }

// pruneTreeMenuOpen drops keys whose row no longer exists. The map is written
// every frame and used to grow for the life of the session: a deleted,
// renamed or moved row left its key behind (always false, never removed).
// Called after anything that can make rows disappear.
func (a *app) pruneTreeMenuOpen() {
	if len(a.treeMenuOpen) == 0 {
		return
	}
	live := make(map[string]bool, len(a.treeMenuOpen))
	for _, col := range a.collections {
		live[collectionKey(col)] = true
		for _, f := range allFolders(col) {
			live[folderKey(col, f)] = true
		}
		for _, r := range allRequests(col) {
			live[requestMenuKey(r)] = true
		}
		for _, d := range allDocs(col) {
			live[docMenuKey(d)] = true
		}
	}
	for k := range a.treeMenuOpen {
		if !live[k] {
			delete(a.treeMenuOpen, k)
		}
	}
}

func docMenuKey(d *mdDoc) string { return "docmenu:" + d.Path }

// menuSignal is the popover-open signal of the row keyed key, made the first
// time the row asks for it. The menu's own signal is what ui.Popover follows,
// so the map holds signals rather than bools: the view runs once, and a bool
// copied out of the map could never close the menu again.
func (a *app) menuSignal(key string) *ui.Signal[bool] {
	if a.treeMenuOpen == nil {
		a.treeMenuOpen = map[string]*ui.Signal[bool]{}
	}
	sig := a.treeMenuOpen[key]
	if sig == nil {
		sig = ui.NewSignal(false)
		a.treeMenuOpen[key] = sig
	}
	return sig
}

// menuShown reports whether the row keyed key currently shows its "···" menu.
// Read it before the row's background is picked: the row stays lit while the
// menu is up even though the pointer has left it.
func (a *app) menuShown(key string) bool { return a.menuSignal(key).Peek() }

// treeMenuButton draws a row's "···" whose popover follows the row's own open
// signal.
func (a *app) treeMenuButton(label, key string, menu func(*ui.Menu)) ui.Element {
	return rowMoreButton(label, a.menuSignal(key), menu)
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

// TODO(mygo 1.0): *compatTreeItem is gone: ui.TreeBase(roots, key, children, row) is a Tree without its look
// treeRow styles a row like the reference: 30px for the collection root,
// 26px for entries, square corners and a 16px indent per level.
func (a *app) treeRow(item *compatTreeItem, depth int) ui.Element {
	h := float32(26)
	if depth == 0 {
		h = appTreeRowHeight
	}
	// TODO(mygo 1.0): .PaddingStart is an attribute now: put s.PaddingStart(…) in the element's Style, given a signal or a function of the state
	// TODO(mygo 1.0): .Padding is an attribute now: put s.Padding(…) in the element's Style, given a signal or a function of the state
	// TODO(mygo 1.0): .AlignItems is an attribute now: put s.Align(…) in the element's Style, given a signal or a function of the state
	// TODO(mygo 1.0): .Gap is an attribute now: put s.Gap(…) in the element's Style, given a signal or a function of the state
	// TODO(mygo 1.0): .Height is an attribute now: put s.Height(…) in the element's Style, given a signal or a function of the state
	return item.Row.Style(s.Height(h), s.Gap(3), s.Align(s.Center), s.Padding(0, 6), s.PaddingStart(8+16*float32(depth)))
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
		// TODO(mygo 1.0): .Left(x) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Left(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
		ui.Box().Style(s.Width(1), s.Height(s.Percent(100)), s.Background(s.Palette.Border), s.Position(s.Absolute), s.Left(x), s.Top(0))
	}
	x := float32(depth-1)*16 + 8
	h := float32(100)
	if last {
		h = 50
	}
	// TODO(mygo 1.0): .Left(x) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Left(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
	ui.Box().Style(s.Width(1), s.Height(s.Percent(h)), s.Background(s.Palette.Border), s.Position(s.Absolute), s.Left(x), s.Top(0))
	// TODO(mygo 1.0): .Left(x) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Left(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
	ui.Box().Style(s.Width(8), s.Height(1), s.Background(s.Palette.Border), s.Position(s.Absolute), s.Left(x), s.Top(height/2-0.5))
}

// rootGuide connects an expanded collection root to its first-level rows.
func (a *app) rootGuide() {
	ui.Box().Style(s.Width(1), s.Height(s.Percent(50)), s.Background(s.Palette.Border), s.Position(s.Absolute), s.Left(8), s.Top(s.Percent(50)))
}

func (a *app) branchArrow(key string, open *bool) {
	arrow := ui.Icon(iconChevron).Style(s.FontSize(11), s.TextColor(s.Palette.TextMuted), s.NoShrink(true))
	if *open {
		// TODO(mygo 1.0): transforms are attributes in 1.0 (s.X, s.Y, s.Scale, s.Rotate…, or s.Pose(s.Transform{…})), animated with ui.Animate(…); ui.Transforms([]s.Transform{…}) composes them in the order given, as the calls did
		arrow.Style(s.Rotate(90))
	}
	// TODO(mygo 1.0): this handler changes *open, which the view now reads once: keep it in a signal (ui.NewSignal) and give the elements showing it the signal or a function
	arrow.OnClick(func() {
		*open = !*open
		a.setBranchOpen(key, *open)
	})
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

// TODO(mygo 1.0): *compatTree is gone: ui.TreeBase(roots, key, children, row) is a Tree without its look
func (a *app) collectionNode(tree *compatTree, col *collection, idx int) {
	c := ui.Current()
	_ = c
	key := collectionKey(col)
	open := a.branchOpen(key)
	// TODO(mygo 1.0): c.Key is gone: give an element its key with .Key(k), and keyed rows with ui.For
	item := tree.Item(&open)
	row := a.treeRow(item, 0)
	row.Label(T("集合行 ") + col.Name)
	nameToggled := false
	// A collection is only lit while one of its own rows is the selected item:
	// the overview it opens is a tab like any other, so coming back to that tab
	// lights the root again, while clicking a request in another root leaves it
	// unlit. This is "selection", not "the root the window happens to point at".
	active := a.collectionSelected(col)
	menuOpen := a.menuShown(key)
	// Only sort the children when they will be drawn. A folded root has nothing
	// to render, and the guide line right below is guarded by the same two
	// conditions (open and non-empty), so leaving entries nil is enough.
	var entries []treeEntry
	if open || a.filter != "" {
		entries = a.visibleEntries(col, nil)
	}
	// 搜索时把有命中的分支自动展开：否则折叠状态下命中的请求全被藏在
	// 文件夹里，用户只看到一棵空树，以为没搜到。展开只是当帧的效果，
	// 不改 treeOpen，清空搜索后回到用户原来的折叠状态。
	if a.filter != "" && len(entries) > 0 {
		open = true
	}
	// TODO(mygo 1.0): Hovered() is gone: style the hover with s.Hover(…), or follow it with .OnHover(func(in bool) { … })
	switch {
	case active:
		// TODO(mygo 1.0): .Background is an attribute now: put s.Background(…) in the element's Style, given a signal or a function of the state
		row.Style(s.Background(s.Palette.Accent.Alpha(0.12)))
	case false || menuOpen:
		// TODO(mygo 1.0): .Background is an attribute now: put s.Background(…) in the element's Style, given a signal or a function of the state
		row.Style(s.Background(s.Palette.SurfaceHover))
	}
	row.ContextMenu(func(m *ui.Menu) { a.collectionMenu(m, col) })
	row.Children(func() {
		// TODO(mygo 1.0): this if runs once, as the view is made: if it depends on state, use ui.Show, ui.For or ui.Dynamic
		if active {
			ui.Box().Style(s.Width(2), s.Height(s.Percent(100)), s.Background(s.Palette.Accent), s.Position(s.Absolute), s.Left(0), s.Top(0))
		}
		if open && len(entries) > 0 {
			a.rootGuide()
		}
		a.branchArrow(key, &open)
		nameBtn := ui.ButtonBase().Label(T("集合名称 ")+col.Name).Style(s.Height(20), s.Padding(0, 2), s.Radius(0), s.NoShrink(true))
		// TODO(mygo 1.0): this handler changes nameToggled, which the view now reads once: keep it in a signal (ui.NewSignal) and give the elements showing it the signal or a function
		nameBtn.OnClick(func() {
			nameToggled = true
			open = !open
			a.setBranchOpen(key, open)
		})
		nameBtn.Children(func() {
			name := ui.Text(col.Name).Style(s.FontSize(12.5), s.SingleLine(true))
			switch {
			case active:
				// TODO(mygo 1.0): .TextColor is an attribute now: put s.TextColor(…) in the element's Style, given a signal or a function of the state
				name.Style(s.TextColor(s.Palette.Accent))
			case len(a.collections) > 1:
				// TODO(mygo 1.0): .TextColor is an attribute now: put s.TextColor(…) in the element's Style, given a signal or a function of the state
				name.Style(s.TextColor(s.Palette.TextMuted))
			}
		})
		if label, ro := a.syncBadgeFor(col); label != "" {
			syncBadgeChip(label, ro)
		}
		ui.Spacer().Style(s.Grow(1))
		more := a.treeMenuButton(T("集合菜单 ")+col.Name, key, func(m *ui.Menu) { a.collectionMenu(m, col) })
		// The gear right of "···" opens the collection's overview and selects
		// the root, the same thing clicking the row itself does.
		gear := rowGearButton(T("集合面板 ")+col.Name, func() {
			a.setActiveCollection(idx)
			a.openOverview()
		})
		hovered := ui.NewSignal(false)
		row.OnHover(func(in bool) { hovered.Set(in) })
		hideRowActions(rowActionVisible(row, hovered.Get, menuOpen, active, more, gear), more, gear)
	})
	// TODO(mygo 1.0): this handler changes open, which the view now reads once: keep it in a signal (ui.NewSignal) and give the elements showing it the signal or a function
	row.OnClick(func() {
		a.setActiveCollection(idx)
		// Clicking the row is the way to the collection's overview, exactly as
		// clicking a request row opens that request: the tab comes up and the
		// root is the selected item while it is showing.
		a.openOverview()
		// Startup folds every root, so a click on the row is the natural way
		// back in; the chevron still collapses. A name click already toggled
		// this branch, so do not let the parent row reopen it.
		if !nameToggled && !open {
			open = true
			a.setBranchOpen(key, true)
		}
	})
	// TODO(mygo 1.0): ui.Drop is gone: use el.OnDrop(func(v T, at ui.Point) { … })
	// TODO(mygo 1.0): this if runs once, as the view is made: if it depends on state, use ui.Show, ui.For or ui.Dynamic
	row.OnDrop(func(from treeDrag, at ui.Point) {
		a.moveTreeEntryTo(from, col, "")

	})
	if open {
		item.Group(func() {
			a.renderEntries(tree, col, nil, entries, 1, nil)
		})
	}
	// A root is a branch too: the same keyboard path must stick for it.
	a.commitBranchOpen(key, open)
}

// treeMaxDepth stops the recursive walk. A directory tree deep enough to reach
// it is a mistake or a hand-made layout, and drawing every level costs elements
// per level per frame; past this point the rows simply stop, which the user can
// see and fix by reorganizing.
const treeMaxDepth = 32

// TODO(mygo 1.0): *compatTree is gone: ui.TreeBase(roots, key, children, row) is a Tree without its look
func (a *app) renderEntries(tree *compatTree, col *collection, f *folder, entries []treeEntry, depth int, ancestry []bool) {
	if depth > treeMaxDepth {
		return
	}
	for i, e := range entries {
		last := i == len(entries)-1
		switch e.kind {
		case entryFolder:
			a.folderNode(tree, col, e.folder, depth, last, ancestry)
		case entryRequest:
			a.requestNode(tree, col, e.req, depth, last, ancestry)
		case entryDoc:
			a.docNode(tree, col, e.doc, depth, last, ancestry)
		}
	}
}

// TODO(mygo 1.0): *compatTree is gone: ui.TreeBase(roots, key, children, row) is a Tree without its look
func (a *app) folderNode(tree *compatTree, col *collection, f *folder, depth int, last bool, ancestry []bool) {
	c := ui.Current()
	_ = c
	key := folderKey(col, f)
	open := a.branchOpen(key)
	// TODO(mygo 1.0): c.Key is gone: give an element its key with .Key(k), and keyed rows with ui.For
	item := tree.Item(&open)
	row := a.treeRow(item, depth)
	row.Label(T("分组行 ") + f.Name)
	nameToggled := false
	selected := a.folderSelected(col, f)
	menuOpen := a.menuShown(key)
	// TODO(mygo 1.0): Hovered() is gone: style the hover with s.Hover(…), or follow it with .OnHover(func(in bool) { … })
	switch {
	case selected:
		// TODO(mygo 1.0): .Background is an attribute now: put s.Background(…) in the element's Style, given a signal or a function of the state
		row.Style(s.Background(s.Palette.Accent.Alpha(0.14)))
	case false || menuOpen:
		// TODO(mygo 1.0): .Background is an attribute now: put s.Background(…) in the element's Style, given a signal or a function of the state
		row.Style(s.Background(s.Palette.SurfaceHover))
	}
	row.Drag(treeDrag{kind: entryFolder, id: f.Path, col: col})
	row.ContextMenu(func(m *ui.Menu) { a.folderMenu(m, col, f) })
	row.Children(func() {
		a.guides(depth, last, ancestry, 26)
		a.branchArrow(key, &open)
		nameBtn := ui.ButtonBase().Label(T("分组名称 ")+f.Name).Style(s.Height(20), s.Padding(0, 2), s.Radius(0), s.NoShrink(true))
		// TODO(mygo 1.0): this handler changes nameToggled, open, which the view now reads once: keep it in a signal (ui.NewSignal) and give the elements showing it the signal or a function
		nameBtn.OnClick(func() {
			nameToggled = true
			open = !open
			a.setBranchOpen(key, open)
		})
		nameBtn.Children(func() {
			name := ui.Text(f.Name).Style(s.FontSize(12.5), s.SingleLine(true))
			if selected {
				// TODO(mygo 1.0): .FontWeight is an attribute now: put s.FontWeight(…) in the element's Style, given a signal or a function of the state
				name.Style(s.FontWeight(500))
			}
		})
		ui.Spacer().Style(s.Grow(1))
		// Both actions are drawn on every frame and only hidden, never removed:
		// the "···" owns the popover menu, and a node that vanished would take
		// its menu with it. hideRowActions keeps their 20px slot, so hovering a
		// row does not nudge its name sideways.
		more := a.treeMenuButton(T("分组菜单 ")+f.Name, key, func(m *ui.Menu) { a.folderMenu(m, col, f) })
		// The gear right of "···" opens the folder's settings in a tab and
		// selects the folder row.
		gear := rowGearButton(T("分组面板 ")+f.Name, func() { a.openFolderScope(f) })
		hovered := ui.NewSignal(false)
		row.OnHover(func(in bool) { hovered.Set(in) })
		hideRowActions(rowActionVisible(row, hovered.Get, menuOpen, selected, more, gear), more, gear)
	})
	row.OnDragOver(func(_ treeDrag, over bool) {
		if over {
			if a.dragHover(key) && !open {
				open = true
				a.setBranchOpen(key, true)
			}
			ui.Current().After(50*time.Millisecond, func() {})
		} else {
			a.dragLeave(key)
		}
	})
	// TODO(mygo 1.0): ui.Drop is gone: use el.OnDrop(func(v T, at ui.Point) { … })
	// TODO(mygo 1.0): this if runs once, as the view is made: if it depends on state, use ui.Show, ui.For or ui.Dynamic
	row.OnDrop(func(from treeDrag, at ui.Point) {
		// A folder dropped on a sibling folder (same parent) is a reorder;
		// dropping into the folder is a move. Both used to be the latter, so
		// folders could never be reordered.
		if from.kind == entryFolder && from.col == col && exportGroupParent(from.id) == exportGroupParent(f.Path) {
			a.reorderTreeEntry(from, treeDrag{kind: entryFolder, id: f.Path, folder: exportGroupParent(f.Path), col: col})
		} else {
			a.moveTreeEntryTo(from, col, f.Path)
		}

	})
	// TODO(mygo 1.0): Clicked() is gone: run the code in .OnClick(func() { … })
	row.OnClick(func() {
		if !nameToggled {
			open = !open
			a.setBranchOpen(key, open)
		}
	})
	// Build the child list once. A folder whose own name matches shows all of
	// its children, not only the ones whose names also match, so the match is
	// decided first and the list is built to suit — it used to build the
	// filtered list and then throw it away for the full one.
	q := strings.ToLower(strings.TrimSpace(a.filter))
	showAll := q != "" && strings.Contains(strings.ToLower(f.Name), q)
	var entries []treeEntry
	switch {
	case showAll:
		entries = a.treeEntries(col, f)
	default:
		entries = a.visibleEntries(col, f)
	}
	if !open {
		// 搜索命中这个分组内部时同样自动展开（同上：不改 treeOpen）。
		if a.filter == "" || len(entries) == 0 {
			return
		}
		open = true
	}
	next := make([]bool, 0, len(ancestry)+1)
	next = append(next, ancestry...)
	next = append(next, !last)
	item.Group(func() {
		a.renderEntries(tree, col, f, entries, depth+1, next)
	})
	// The framework may have set open through the keyboard or assistive
	// technology; store what it decided.
	a.commitBranchOpen(key, open)
}

// TODO(mygo 1.0): *compatTree is gone: ui.TreeBase(roots, key, children, row) is a Tree without its look
func (a *app) requestNode(tree *compatTree, col *collection, r *Request, depth int, last bool, ancestry []bool) {
	item := tree.Item(nil)
	row := a.treeRow(item, depth)
	row.Label(T("请求行 ") + r.Name)
	selected := a.selected == r.ID
	multi := a.selectedIDs[selectionKey(col, "req", r.ID)]
	menuOpen := a.menuShown(requestMenuKey(r))
	// TODO(mygo 1.0): Hovered() is gone: style the hover with s.Hover(…), or follow it with .OnHover(func(in bool) { … })
	switch {
	case selected || multi:
		// TODO(mygo 1.0): .Background is an attribute now: put s.Background(…) in the element's Style, given a signal or a function of the state
		row.Style(s.Background(s.Palette.Accent.Alpha(0.14)))
	case false || menuOpen:
		// TODO(mygo 1.0): .Background is an attribute now: put s.Background(…) in the element's Style, given a signal or a function of the state
		row.Style(s.Background(s.Palette.SurfaceHover))
	}
	row.Drag(treeDrag{kind: entryRequest, id: r.ID, folder: r.Folder, col: col})
	row.ContextMenu(func(m *ui.Menu) { a.requestMenu(m, col, r) })
	row.Children(func() {
		a.guides(depth, last, ancestry, 26)
		methodTag(r.Method, r.Kind)
		name := ui.Text(r.Name).Style(s.FontSize(12.5), s.SingleLine(true), s.Grow(1))
		if selected {
			// TODO(mygo 1.0): .FontWeight is an attribute now: put s.FontWeight(…) in the element's Style, given a signal or a function of the state
			name.Style(s.FontWeight(500))
		}
		lifecycleBadge(r)
		more := a.treeMenuButton(T("请求菜单 ")+r.Name, requestMenuKey(r), func(m *ui.Menu) { a.requestMenu(m, col, r) })
		hovered := ui.NewSignal(false)
		row.OnHover(func(in bool) { hovered.Set(in) })
		hideRowActions(rowActionVisible(row, hovered.Get, menuOpen, selected || multi, more), more)
	})
	// TODO(mygo 1.0): ui.Drop is gone: use el.OnDrop(func(v T, at ui.Point) { … })
	// TODO(mygo 1.0): this if runs once, as the view is made: if it depends on state, use ui.Show, ui.For or ui.Dynamic
	row.OnDrop(func(from treeDrag, at ui.Point) {
		a.reorderTreeEntry(from, treeDrag{kind: entryRequest, id: r.ID, folder: r.Folder, col: col})

	})
	// TODO(mygo 1.0): this handler changes a.selectedIDs, which the view now reads once: keep it in a signal (ui.NewSignal) and give the elements showing it the signal or a function
	row.OnClick(func() {
		// TODO(mygo 1.0): ClickModifiers is gone: in the element's .OnClick, ui.Current().Modifiers() returns the keys its click was made with
		mods := ui.Current().Modifiers()
		if mods&ui.Cmd != 0 || mods&ui.Shift != 0 {
			a.toggleSelected(col, "req", r.ID)
		} else {
			a.selectedIDs = map[string]bool{}
			a.openRequest(r)
		}
	})
}

// TODO(mygo 1.0): *compatTree is gone: ui.TreeBase(roots, key, children, row) is a Tree without its look
func (a *app) docNode(tree *compatTree, col *collection, d *mdDoc, depth int, last bool, ancestry []bool) {
	item := tree.Item(nil)
	row := a.treeRow(item, depth)
	row.Label(T("文档行 ") + d.Name)
	selected := a.selected == d.ID
	multi := a.selectedIDs[selectionKey(col, "doc", d.Path)]
	menuOpen := a.menuShown(docMenuKey(d))
	// TODO(mygo 1.0): Hovered() is gone: style the hover with s.Hover(…), or follow it with .OnHover(func(in bool) { … })
	switch {
	case selected || multi:
		// TODO(mygo 1.0): .Background is an attribute now: put s.Background(…) in the element's Style, given a signal or a function of the state
		row.Style(s.Background(s.Palette.Accent.Alpha(0.14)))
	case false || menuOpen:
		// TODO(mygo 1.0): .Background is an attribute now: put s.Background(…) in the element's Style, given a signal or a function of the state
		row.Style(s.Background(s.Palette.SurfaceHover))
	}
	row.Drag(treeDrag{kind: entryDoc, id: d.Path, folder: d.Folder, col: col})
	row.ContextMenu(func(m *ui.Menu) { a.docMenu(m, col, d) })
	row.Children(func() {
		a.guides(depth, last, ancestry, 26)
		docTag()
		name := ui.Text(d.Name).Style(s.FontSize(12.5), s.SingleLine(true), s.Grow(1))
		if selected {
			// TODO(mygo 1.0): .FontWeight is an attribute now: put s.FontWeight(…) in the element's Style, given a signal or a function of the state
			name.Style(s.FontWeight(500))
		}
		more := a.treeMenuButton(T("文档菜单 ")+d.Name, docMenuKey(d), func(m *ui.Menu) { a.docMenu(m, col, d) })
		hovered := ui.NewSignal(false)
		row.OnHover(func(in bool) { hovered.Set(in) })
		hideRowActions(rowActionVisible(row, hovered.Get, menuOpen, selected || multi, more), more)
	})
	// TODO(mygo 1.0): ui.Drop is gone: use el.OnDrop(func(v T, at ui.Point) { … })
	// TODO(mygo 1.0): this if runs once, as the view is made: if it depends on state, use ui.Show, ui.For or ui.Dynamic
	row.OnDrop(func(from treeDrag, at ui.Point) {
		a.reorderTreeEntry(from, treeDrag{kind: entryDoc, id: d.Path, folder: d.Folder, col: col})

	})
	// TODO(mygo 1.0): this handler changes a.selectedIDs, which the view now reads once: keep it in a signal (ui.NewSignal) and give the elements showing it the signal or a function
	row.OnClick(func() {
		// TODO(mygo 1.0): ClickModifiers is gone: in the element's .OnClick, ui.Current().Modifiers() returns the keys its click was made with
		mods := ui.Current().Modifiers()
		if mods&ui.Cmd != 0 || mods&ui.Shift != 0 {
			a.toggleSelected(col, "doc", d.Path)
		} else {
			a.selectedIDs = map[string]bool{}
			a.openDoc(d)
		}
	})
}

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
