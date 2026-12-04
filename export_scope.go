package main

import (
	"fmt"
	"sort"
	"strings"

	"github.com/egoist/mygo/ui"
)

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
	}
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
	for _, r := range allRequests(c) {
		set[strings.Trim(r.Folder, "/")] = true
	}
	for _, d := range allDocs(c) {
		set[strings.Trim(d.Folder, "/")] = true
	}
	out := make([]string, 0, len(set))
	for name := range set {
		out = append(out, name)
	}
	sort.Strings(out)
	return out
}

func (a *app) exportScopeTree(c *ui.Context, col *collection) {
	t := c.Theme()
	reqs, docs := a.selectedExport(col)
	ui.Textf(c, T("已选 %d/%d 个请求 · %d/%d 个文档"), len(reqs), len(allRequests(col)), len(docs), len(allDocs(col))).FontSize(11).TextColor(t.TextMuted)
	ui.Row(c).Gap(8).AlignItems(ui.Center).Children(func() {
		if ui.Button(c, T("全选")).Label(T("导出全选")).Clicked() {
			a.setAllExportSelected(col, true)
		}
		if ui.Button(c, T("清空")).Label(T("导出清空")).Clicked() {
			a.setAllExportSelected(col, false)
		}
	})
	ui.Scroll(c).MinHeight(120).MaxHeight(240).Border(1, t.Border).Radius(t.Radius).Padding(6).Children(func() {
		for _, group := range exportGroupNames(col) {
			group := group
			label := T("集合根")
			if group != "" {
				label = group
			}
			ui.Row(c).Gap(6).AlignItems(ui.Center).Children(func() {
				ui.Text(c, label).Bold().FontSize(11).Grow(1)
				if ui.Button(c, T("分组全选")).Label(T("分组全选 ") + label).Clicked() {
					for _, r := range allRequests(col) {
						if strings.Trim(r.Folder, "/") == group {
							a.exportSelected[exportRequestKey(r)] = true
						}
					}
					for _, d := range allDocs(col) {
						if strings.Trim(d.Folder, "/") == group {
							a.exportSelected[exportDocKey(d)] = true
						}
					}
				}
				if ui.Button(c, T("分组清空")).Label(T("分组清空 ") + label).Clicked() {
					for _, r := range allRequests(col) {
						if strings.Trim(r.Folder, "/") == group {
							a.exportSelected[exportRequestKey(r)] = false
						}
					}
					for _, d := range allDocs(col) {
						if strings.Trim(d.Folder, "/") == group {
							a.exportSelected[exportDocKey(d)] = false
						}
					}
				}
			})
			for _, r := range allRequests(col) {
				if strings.Trim(r.Folder, "/") != group {
					continue
				}
				key := exportRequestKey(r)
				on := a.exportSelected[key]
				ui.Row(c).Gap(6).PaddingX(10).AlignItems(ui.Center).Children(func() {
					if ui.Checkbox(c, &on, "").Label(T("导出请求 ") + r.Name).Changed() {
						a.exportSelected[key] = on
					}
					ui.Text(c, fmt.Sprintf("%s %s", r.Method, r.Name)).FontSize(11).Grow(1)
				})
			}
			for _, d := range allDocs(col) {
				if strings.Trim(d.Folder, "/") != group {
					continue
				}
				key := exportDocKey(d)
				on := a.exportSelected[key]
				ui.Row(c).Gap(6).PaddingX(10).AlignItems(ui.Center).Children(func() {
					if ui.Checkbox(c, &on, "").Label(T("导出文档 ") + d.Name).Changed() {
						a.exportSelected[key] = on
					}
					ui.Text(c, T("文档 ")+d.Name).FontSize(11).Grow(1)
				})
			}
		}
	})
}
