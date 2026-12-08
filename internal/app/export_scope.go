package app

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

func (a *app) setExportGroupSelected(c *collection, group string, selected bool) {
	if c == nil {
		return
	}
	for _, r := range allRequests(c) {
		if strings.Trim(r.Folder, "/") == group {
			a.exportSelected[exportRequestKey(r)] = selected
		}
	}
	for _, d := range allDocs(c) {
		if strings.Trim(d.Folder, "/") == group {
			a.exportSelected[exportDocKey(d)] = selected
		}
	}
}

// exportGroupCounts returns how many items of one folder are selected.
func (a *app) exportGroupCounts(c *collection, group string) (selected, total int) {
	for _, r := range allRequests(c) {
		if strings.Trim(r.Folder, "/") != group {
			continue
		}
		total++
		if a.exportSelected[exportRequestKey(r)] {
			selected++
		}
	}
	for _, d := range allDocs(c) {
		if strings.Trim(d.Folder, "/") != group {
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
	allReq, allDoc := len(allRequests(col)), len(allDocs(col))
	ui.Row(c).Gap(8).AlignItems(ui.Center).Children(func() {
		total := allReq + allDoc
		state := exportCheckState(len(reqs)+len(docs), total)
		cb := ui.CheckboxState(c, &state, T("全选")).Label(T("导出全选勾选")).FontSize(11.5)
		if cb.Changed() {
			a.setAllExportSelected(col, state == ui.CheckOn)
		}
		ui.Textf(c, T("已选 %d/%d 个请求 · %d/%d 个文档"), len(reqs), allReq, len(docs), allDoc).FontSize(11).TextColor(t.TextMuted).Grow(1)
	})
	ui.Scroll(c).MinHeight(120).MaxHeight(240).Border(1, t.Border).Radius(t.Radius).Padding(6).Children(func() {
		for _, group := range exportGroupNames(col) {
			group := group
			label := T("集合根")
			if group != "" {
				label = group
			}
			ui.Row(c).Gap(6).AlignItems(ui.Center).Children(func() {
				selectedInGroup, totalInGroup := a.exportGroupCounts(col, group)
				state := exportCheckState(selectedInGroup, totalInGroup)
				cb := ui.CheckboxState(c, &state, label).Label(T("导出分组 ") + label).FontSize(11.5)
				if cb.Changed() {
					a.setExportGroupSelected(col, group, state == ui.CheckOn)
				}
				ui.Textf(c, "%d/%d", selectedInGroup, totalInGroup).FontSize(10.5).TextColor(t.TextMuted)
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
