package main

import (
	"sort"
	"strings"

	"github.com/egoist/mygo/ui"
)

// tree shows every open collection root. Filtering keeps ancestors of a hit
// and opens those branches, as the checklist's search does.
func (a *app) tree(c *ui.Context) ui.Element {
	t := c.Theme()
	return ui.Column(c).Background(t.Surface).Children(func() {
		ui.Row(c).Padding(10, 12).Gap(6).AlignItems(ui.Center).Children(func() {
			ui.Text(c, "集合").Bold().Grow(1)
			// One "new document" entry for the whole tree instead of a row under
			// every node: the dialog lets you pick the target folder.
			if svgIconButton(c, iconPlus, "新建文档").Clicked() {
				a.newDocOpen = true
				a.newDocName = ""
				a.newDocFolder = ""
			}
			if svgIconButton(c, iconFolder, "打开集合").Clicked() {
				a.newColOpen = true
			}
		})
		ui.TextInput(c, &a.filter).Placeholder("过滤请求").Label("过滤请求").PaddingX(10).PaddingY(6)
		ui.Scroll(c).Grow(1).Padding(6, 8).Children(func() {
			if len(a.collections) == 0 {
				ui.Text(c, "没有打开的集合。点「打开集合」选一个含 opencollection.yml 的目录。").FontSize(11).TextColor(t.TextMuted).Padding(8)
				return
			}
			for _, col := range a.collections {
				colNode(c, col, a)
			}
		})
		if a.currentCollection() != nil {
			ui.Row(c).Padding(8, 12).Gap(4).Children(func() {
				if ui.Segmented(c, &a.currentCollection().SortMode, "顺序", "A→Z", "Z→A").Label("排序").Changed() {
					c.Invalidate()
				}
			})
		}
	})
}

func colNode(c *ui.Context, col *collection, a *app) {
	open := true
	ui.TreeItem(c.Key("col:"+col.Name), col.Name, &open, func() {
		for _, child := range col.Folders {
			folderNode(c, child, a)
		}
		for _, r := range sortedForTree(col.Requests, col.SortMode) {
			requestNode(c, r, a)
		}
		for _, d := range sortedDocsForTree(col.Docs, col.SortMode) {
			docNode(c, d, a)
		}
	}).Bold()
}

func folderNode(c *ui.Context, f *folder, a *app) {
	count := countMatches(f, a.filter)
	if a.filter != "" && count == 0 {
		return
	}
	open := f.Open || a.filter != ""
	ui.TreeItem(c.Key("folder:"+f.Path), fmtLabel(f.Name, count), &open, func() {
		for _, child := range f.Children {
			folderNode(c, child, a)
		}
		for _, r := range sortedForTree(f.Requests, sortModeOf(a)) {
			requestNode(c, r, a)
		}
		for _, d := range sortedDocsForTree(f.Docs, sortModeOf(a)) {
			docNode(c, d, a)
		}
	})
}

func requestNode(c *ui.Context, r *Request, a *app) {
	if !treeMatch(r, a.filter) {
		return
	}
	label := r.Name
	if a.filter != "" && r.Folder != "" {
		label = r.Folder + "/" + r.Name
	}
	item := ui.TreeItem(c.Key("req:"+r.ID), label, nil, nil)
	if item.Clicked() {
		a.openRequest(r)
	}
}

func docNode(c *ui.Context, d *mdDoc, a *app) {
	if a.filter != "" && !strings.Contains(strings.ToLower(d.Name), strings.ToLower(strings.TrimSpace(a.filter))) {
		return
	}
	// A plain "MD" prefix rather than a box glyph: uncommon symbols can fall
	// back to tofu on systems without the right font.
	item := ui.TreeItem(c.Key("doc:"+d.ID), "MD "+d.Name, nil, nil)
	if item.Clicked() {
		a.openDoc(d)
	}
}

func sortedDocsForTree(in []*mdDoc, mode int) []*mdDoc {
	out := append([]*mdDoc(nil), in...)
	switch mode {
	case 1:
		sort.SliceStable(out, func(i, j int) bool { return out[i].Name < out[j].Name })
	case 2:
		sort.SliceStable(out, func(i, j int) bool { return out[i].Name > out[j].Name })
	}
	return out
}

func sortModeOf(a *app) int {
	if c := a.currentCollection(); c != nil {
		return c.SortMode
	}
	return 0
}

func fmtLabel(name string, count int) string {
	if count > 0 {
		return name + " (" + itoa(count) + ")"
	}
	return name
}

func itoa(n int) string {
	if n == 0 {
		return "0"
	}
	neg := n < 0
	if neg {
		n = -n
	}
	var b []byte
	for n > 0 {
		b = append([]byte{byte('0' + n%10)}, b...)
		n /= 10
	}
	if neg {
		return "-" + string(b)
	}
	return string(b)
}

func countMatches(f *folder, filter string) int {
	n := 0
	for _, r := range f.Requests {
		if treeMatch(r, filter) {
			n++
		}
	}
	for _, child := range f.Children {
		n += countMatches(child, filter)
	}
	return n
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

func sortedForTree(in []*Request, mode int) []*Request {
	out := append([]*Request(nil), in...)
	switch mode {
	case 1:
		sort.SliceStable(out, func(i, j int) bool { return out[i].Name < out[j].Name })
	case 2:
		sort.SliceStable(out, func(i, j int) bool { return out[i].Name > out[j].Name })
	}
	return out
}
