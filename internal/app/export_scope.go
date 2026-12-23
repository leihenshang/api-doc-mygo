package app

import (
	"sort"
	"strings"

	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
)

const exportIndent float32 = 18

func exportGroupDepth(group string) int {
	if group == "" {
		return 0
	}
	return strings.Count(group, "/") + 1
}

func exportGroupParent(group string) string {
	if i := strings.LastIndex(group, "/"); i >= 0 {
		return group[:i]
	}
	return ""
}

// exportGroupIn reports whether group is parent itself or one of its
// descendants. Parent checkboxes and collapse state cover the whole subtree.
func exportGroupIn(group, parent string) bool {
	return parent == "" || group == parent || strings.HasPrefix(group, parent+"/")
}

func (a *app) exportGroupIsOpen(group string) bool {
	if a.exportOpen == nil {
		return true
	}
	if v, ok := a.exportOpen[group]; ok {
		return v
	}
	return true
}

func (a *app) exportGroupVisible(group string) bool {
	if group == "" {
		return true
	}
	for parent := exportGroupParent(group); ; parent = exportGroupParent(parent) {
		if !a.exportGroupIsOpen(parent) {
			return false
		}
		if parent == "" {
			break
		}
	}
	return true
}

func exportGroupLabel(group string) string {
	if group == "" {
		return "root"
	}
	if i := strings.LastIndex(group, "/"); i >= 0 {
		return group[i+1:]
	}
	return group
}

func (a *app) exportGuides(depth int, open, hasChildren bool, height float32) {
	c := ui.Current()
	_ = c
	if depth <= 0 && !(open && hasChildren) {
		return
	}
	t := c.Theme()
	line := t.Border.Mix(t.TextMuted, 0.32)
	for i := 0; i < depth-1; i++ {
		x := 8 + exportIndent*float32(i)
		// TODO(mygo 1.0): .Background(line) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Background(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
		// TODO(mygo 1.0): .Left(x) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Left(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
		ui.Box().Style(s.Width(1), s.Height(s.Percent(100)), s.Background(line), s.Position(s.Absolute), s.Left(x), s.Top(0))
	}
	if depth > 0 {
		x := 8 + exportIndent*float32(depth-1)
		// TODO(mygo 1.0): .Background(line) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Background(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
		// TODO(mygo 1.0): .Left(x) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Left(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
		ui.Box().Style(s.Width(1), s.Height(s.Percent(50)), s.Background(line), s.Position(s.Absolute), s.Left(x), s.Top(0))
		// TODO(mygo 1.0): .Background(line) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Background(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
		// TODO(mygo 1.0): .Left(x) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Left(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
		ui.Box().Style(s.Width(exportIndent), s.Height(1), s.Background(line), s.Position(s.Absolute), s.Left(x), s.Top(height/2-0.5))
	}
	if open && hasChildren {
		x := 8 + exportIndent*float32(depth)
		// TODO(mygo 1.0): .Background(line) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Background(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
		ui.Box().Style(s.Width(1), s.Height(s.Percent(50)), s.Background(line), s.Position(s.Absolute), s.Left(x), s.Top(s.Percent(50)))
	}
}

func exportRequestKey(r *Request) string {
	if r == nil {
		return ""
	}
	return "req|" + r.ID
}

func exportDocKey(d *mdDoc) string {
	if d == nil {
		return ""
	}
	if d.Path != "" {
		return "doc|" + d.Path
	}
	return "doc|" + d.ID
}

// ensureExportSelection keeps selection state per collection. New requests
// default to selected, while explicit user choices are preserved.
func (a *app) ensureExportSelection(c *collection) {
	if c == nil {
		return
	}
	if a.exportSelected == nil || a.exportScope != c.Dir {
		a.exportSelected = map[string]bool{}
		a.exportScope = c.Dir
		a.exportSeeded = false
	}
	// Seeding is idempotent but walks the whole tree, and the export dialog
	// calls selectedExport on every frame. Once the keys are in, the walk finds
	// nothing new; it is redone when the collection reloads or the user opens
	// the dialog fresh (both clear the flag), not per frame.
	if a.exportSeeded {
		return
	}
	a.exportSeeded = true
	for _, r := range allRequests(c) {
		if key := exportRequestKey(r); key != "" {
			if _, ok := a.exportSelected[key]; !ok {
				a.exportSelected[key] = true
			}
		}
	}
	for _, d := range allDocs(c) {
		if key := exportDocKey(d); key != "" {
			if _, ok := a.exportSelected[key]; !ok {
				a.exportSelected[key] = true
			}
		}
	}
}

func (a *app) setAllExportSelected(c *collection, selected bool) {
	if c == nil {
		return
	}
	for _, r := range allRequests(c) {
		a.exportSelected[exportRequestKey(r)] = selected
	}
	for _, d := range allDocs(c) {
		a.exportSelected[exportDocKey(d)] = selected
	}
}

func (a *app) setExportGroupSelected(c *collection, group string, selected bool) {
	if c == nil {
		return
	}
	for _, r := range allRequests(c) {
		if exportGroupIn(strings.Trim(r.Folder, "/"), group) {
			a.exportSelected[exportRequestKey(r)] = selected
		}
	}
	for _, d := range allDocs(c) {
		if exportGroupIn(strings.Trim(d.Folder, "/"), group) {
			a.exportSelected[exportDocKey(d)] = selected
		}
	}
}

// exportGroupCounts returns how many items of one folder are selected.
func (a *app) exportGroupCounts(c *collection, group string) (selected, total int) {
	for _, r := range allRequests(c) {
		if !exportGroupIn(strings.Trim(r.Folder, "/"), group) {
			continue
		}
		total++
		if a.exportSelected[exportRequestKey(r)] {
			selected++
		}
	}
	for _, d := range allDocs(c) {
		if !exportGroupIn(strings.Trim(d.Folder, "/"), group) {
			continue
		}
		total++
		if a.exportSelected[exportDocKey(d)] {
			selected++
		}
	}
	return selected, total
}

// exportCheckState maps selected/total to the three-state check box.
func exportCheckState(selected, total int) ui.CheckState {
	switch {
	case total > 0 && selected == total:
		return ui.CheckOn
	case selected > 0:
		return ui.CheckMixed
	default:
		return ui.CheckOff
	}
}

func (a *app) selectedExport(c *collection) ([]*Request, []*mdDoc) {
	a.ensureExportSelection(c)
	var reqs []*Request
	for _, r := range allRequests(c) {
		if a.exportSelected[exportRequestKey(r)] {
			reqs = append(reqs, r)
		}
	}
	var docs []*mdDoc
	for _, d := range allDocs(c) {
		if a.exportSelected[exportDocKey(d)] {
			docs = append(docs, d)
		}
	}
	return reqs, docs
}

func exportGroupNames(c *collection) []string {
	set := map[string]bool{"": true}
	add := func(folder string) {
		folder = strings.Trim(folder, "/")
		for folder != "" {
			set[folder] = true
			folder = exportGroupParent(folder)
		}
	}
	for _, r := range allRequests(c) {
		add(r.Folder)
	}
	for _, d := range allDocs(c) {
		add(d.Folder)
	}
	out := make([]string, 0, len(set))
	for name := range set {
		out = append(out, name)
	}
	sort.Strings(out)
	return out
}

func (a *app) exportScopeTree(col *collection) {
	c := ui.Current()
	_ = c
	t := c.Theme()
	reqs, docs := a.selectedExport(col)
	allReq, allDoc := len(allRequests(col)), len(allDocs(col))
	ui.Row().Style(s.Gap(8), s.Align(s.Center)).Children(func() {
		total := allReq + allDoc
		state := exportCheckState(len(reqs)+len(docs), total)
		// TODO(mygo 1.0): ui.CheckboxState takes a signal in 1.0, not a pointer: keep state in a *ui.Signal and pass it
		cb := checkboxStateField(&state, T("全选")).Label(T("导出全选勾选")).Style(s.FontSize(11.5))
		// TODO(mygo 1.0): Changed() is gone: .OnChange(fn) runs after the user changes the widget's value; ui.Watch or ui.Effect on its signal follow the app's writes too
		cb.OnChange(func() {
			a.setAllExportSelected(col, state == ui.CheckOn)

		})
		ui.Textf(T("已选 %d/%d 个请求 · %d/%d 个文档"), len(reqs), allReq, len(docs), allDoc).Style(s.FontSize(11), s.TextColor(s.Palette.TextMuted), s.Grow(1))
	})
	ui.ScrollView().Style(s.Grow(1), s.MinHeight(160), s.BorderWidth(1), s.BorderColor(s.Palette.Border), s.Radius(t.Radius), s.Padding(6)).Children(func() {
		// TODO(mygo 1.0): this loop runs once, as the view is made: if it depends on state, use ui.Show, ui.For or ui.Dynamic
		for _, group := range exportGroupNames(col) {
			group := group
			if !a.exportGroupVisible(group) {
				continue
			}
			depth := exportGroupDepth(group)
			open := a.exportGroupIsOpen(group)
			selectedInGroup, totalInGroup := a.exportGroupCounts(col, group)
			state := exportCheckState(selectedInGroup, totalInGroup)
			hasChildren := totalInGroup > 0
			// TODO(mygo 1.0): .PaddingStart(8 + exportIndent*float32(depth)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.PaddingStart(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
			ui.Row().Style(s.Height(26), s.Gap(5), s.PaddingStart(8+exportIndent*float32(depth)), s.Align(s.Center)).Children(func() {
				a.exportGuides(depth, open, hasChildren, 26)
				if hasChildren {
					arrow := ui.Icon(iconChevron).Style(s.FontSize(10), s.TextColor(s.Palette.TextMuted), s.NoShrink(true))
					if open {
						// TODO(mygo 1.0): transforms are attributes in 1.0 (s.X, s.Y, s.Scale, s.Rotate…, or s.Pose(s.Transform{…})), animated with ui.Animate(…); ui.Transforms([]s.Transform{…}) composes them in the order given, as the calls did
						arrow.Style(s.Rotate(90))
					}
					toggleLabel := T("折叠导出分组 ") + group
					if !open {
						toggleLabel = T("展开导出分组 ") + group
					}
					arrow.Label(toggleLabel)
					arrow.Tooltip(toggleLabel)
					// TODO(mygo 1.0): this handler changes a.exportOpen, a.exportOpen[group], which the view now reads once: keep it in a signal (ui.NewSignal) and give the elements showing it the signal or a function
					arrow.OnClick(func() {
						if a.exportOpen == nil {
							a.exportOpen = map[string]bool{}
						}
						a.exportOpen[group] = !open
						// The rows under the group follow the fold: the dialog is
						// drawn again (its body is built once).
						a.transferTouch()
					})
				} else {
					ui.Box().Style(s.Width(10))
				}
				label := T("集合根")
				if group != "" {
					label = exportGroupLabel(group)
				}
				// TODO(mygo 1.0): ui.CheckboxState takes a signal in 1.0, not a pointer: keep state in a *ui.Signal and pass it
				cb := checkboxStateField(&state, label).Label(T("导出分组 ") + group).Style(s.FontSize(11.5))
				// TODO(mygo 1.0): .Bold is an attribute now: put s.FontWeight(s.Bold) in the element's Style, given a signal or a function of the state
				cb.Style(s.FontWeight(s.Bold))
				// TODO(mygo 1.0): Changed() is gone: .OnChange(fn) runs after the user changes the widget's value; ui.Watch or ui.Effect on its signal follow the app's writes too
				cb.OnChange(func() {
					a.setExportGroupSelected(col, group, state == ui.CheckOn)

				})
				ui.Textf("%d/%d", selectedInGroup, totalInGroup).Style(s.FontSize(10.5), s.TextColor(s.Palette.TextMuted))
			})
			if !open {
				continue
			}
			for _, r := range allRequests(col) {
				if strings.Trim(r.Folder, "/") != group {
					continue
				}
				key := exportRequestKey(r)
				on := a.exportSelected[key]
				// TODO(mygo 1.0): .PaddingStart(8 + exportIndent*float32(depth+1)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.PaddingStart(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
				ui.Row().Style(s.Height(24), s.Gap(5), s.PaddingStart(8+exportIndent*float32(depth+1)), s.Align(s.Center)).Children(func() {
					a.exportGuides(depth+1, false, false, 24)
					// TODO(mygo 1.0): ui.Checkbox takes a signal in 1.0, not a pointer: keep on in a *ui.Signal and pass it
					// TODO(mygo 1.0): Changed() is gone: .OnChange(fn) runs after the user changes the widget's value; ui.Watch or ui.Effect on its signal follow the app's writes too
					checkboxField(&on, "").Label(T("导出请求 ") + r.Name).OnChange(func() {
						a.exportSelected[key] = on

					})
					ui.Textf("%s %s", r.Method, r.Name).Style(s.FontSize(11), s.Grow(1), s.SingleLine(true))
				})
			}
			for _, d := range allDocs(col) {
				if strings.Trim(d.Folder, "/") != group {
					continue
				}
				key := exportDocKey(d)
				on := a.exportSelected[key]
				// TODO(mygo 1.0): .PaddingStart(8 + exportIndent*float32(depth+1)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.PaddingStart(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
				ui.Row().Style(s.Height(24), s.Gap(5), s.PaddingStart(8+exportIndent*float32(depth+1)), s.Align(s.Center)).Children(func() {
					a.exportGuides(depth+1, false, false, 24)
					// TODO(mygo 1.0): ui.Checkbox takes a signal in 1.0, not a pointer: keep on in a *ui.Signal and pass it
					// TODO(mygo 1.0): Changed() is gone: .OnChange(fn) runs after the user changes the widget's value; ui.Watch or ui.Effect on its signal follow the app's writes too
					checkboxField(&on, "").Label(T("导出文档 ") + d.Name).OnChange(func() {
						a.exportSelected[key] = on

					})
					ui.Text(T("文档 ")+d.Name).Style(s.FontSize(11), s.Grow(1), s.SingleLine(true))
				})
			}
		}
	})
}

// resetExportSelection forces the next ensureExportSelection to reseed. Called
// when the collection reloads, so requests created while the dialog is open
// still show up selected.
func (a *app) resetExportSelection() {
	a.exportSeeded = false
}
