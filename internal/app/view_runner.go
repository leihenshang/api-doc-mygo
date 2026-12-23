package app

import (
	"fmt"
	"os"
	"sort"
	"strings"

	"api-doc-mygo/internal/redact"

	"github.com/egoist/mygo"
	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
)

func (a *app) runnerDialog() {
	c := ui.Current()
	appModalAt(a.runnerOpen, appDialogWide, "Runner", func() {
		t := ui.Untrack(c.Theme)
		a.initRunnerSelection()
		ui.Textf(T("已选 %d / 共 %d 个请求；顺序执行，失败即停。"), len(a.runnerSelectedRequests()), len(a.runnerRequests())).Style(s.FontSize(11), s.TextColor(s.Palette.TextMuted))
		// The toolbar follows the run's state and the records: starting a run
		// swaps 运行 for 停止 and the progress line, and records arriving
		// enable 重跑失败项 / 导出 JUnit, all without the dialog being made again.
		ui.Dynamic(func() {
			run := a.runnerRun.Get()
			records := a.runnerRecords.Get()
			ui.Row().Style(s.Gap(8), s.Align(s.Center)).Children(func() {
				if run.Running {
					ui.Spinner()
					ui.Textf(T("执行中 %d / %d"), run.Done, run.Total).Style(s.FontSize(11), s.TextColor(s.Palette.TextMuted))
					controlButton(T("停止"), T("停止 Runner")).OnClick(func() {
						a.stopRunner()
					})
				} else {
					controlPrimaryButton(T("运行"), T("运行选中请求")).OnClick(func() {
						a.startRunner(false)
					})
					controlButton(T("重跑失败项"), T("重跑失败项")).Disabled(len(records) == 0).OnClick(func() {
						a.startRunner(true)
					})
					controlButton(T("导出 JUnit"), T("导出 JUnit")).Disabled(len(records) == 0).OnClick(func() {
						a.exportJUnit()
					})
				}
			})
		})
		ui.Dynamic(func() { a.runnerAssertSummary(t) })
		a.runnerTable(t)
		ui.Dynamic(func() { a.runnerFailures(t) })
		ui.Row().Style(s.Gap(8), s.Justify(s.End)).Children(func() {
			ui.Dynamic(func() {
				if a.runnerRun.Get().Stopped {
					ui.Text(T("已在失败项停止")).Style(s.FontSize(11), s.TextColor(s.Palette.Warning))
				}
			})
			controlButton(T("关闭"), T("关闭 Runner")).OnClick(func() {
				a.runnerOpen.Set(false)
			})
		})
	})
}

func (a *app) exportJUnit() {
	data, err := junitXML(a.runnerRecordList())
	if err != nil {
		a.setStatus(redact.Error(err), true)
		return
	}
	path, err := mygo.Dialog.Save(mygo.SaveDialogOptions{DefaultPath: "runner-junit.xml"})
	if err != nil || path == "" {
		if err != nil {
			a.setStatus(err.Error(), true)
		}
		return
	}
	if err := os.WriteFile(path, data, 0o644); err != nil {
		a.setStatus(err.Error(), true)
		return
	}
	a.setStatus(T("已导出 JUnit ")+redact.Path(path), false)
}

// runnerRow is one row of the Runner table: a request of the collection and,
// when the last run reached it, its record. key stays with the request, so a
// record landing makes that row anew while the other rows stay as they are.
type runnerRow struct {
	key string
	req *Request
	rec runnerRecord
	has bool
}

// runnerRows gathers the table's rows from the collection's requests and the
// records in their store. Scratch requests have no ID, so their record is
// matched by name (as rerunning the failed ones does).
func (a *app) runnerRows() []runnerRow {
	records := a.runnerRecords.Get()
	byID := make(map[string]runnerRecord, len(records))
	byName := map[string]runnerRecord{}
	for _, rec := range records {
		if rec.ReqID != "" {
			byID[rec.ReqID] = rec
			continue
		}
		byName[rec.Name] = rec
	}
	reqs := a.runnerRequests()
	rows := make([]runnerRow, 0, len(reqs))
	for i, r := range reqs {
		key := r.ID
		if key == "" {
			key = "scratch:" + r.Name
		}
		rec, has := byID[r.ID]
		if r.ID == "" {
			rec, has = byName[r.Name]
		}
		rows = append(rows, runnerRow{key: fmt.Sprintf("%d:%s", i, key), req: r, rec: rec, has: has})
	}
	return rows
}

// runnerTable is the run's table, built on the framework's ui.Table: header
// cells, virtualized keyed rows, the selection check box in the first column
// and each record's result and duration beside the request they belong to.
// Its items come from the app's store through runnerRows, so a record appended
// during a run redraws only its own row; the header and the rows already shown
// stay as they are.
func (a *app) runnerTable(t *ui.Theme) {
	c := ui.Current()
	reqs := a.runnerRequests()
	if len(reqs) == 0 {
		ui.Text(T("这个集合里没有请求；先在集合里新建请求，再回来批量运行。")).
			Style(s.FontSize(12), s.TextColor(t.TextMuted), s.Padding(12))
		return
	}
	cols := []ui.TableColumn{
		{Title: "", ID: "select", Width: 36, Fixed: true},
		{Title: T("方法"), ID: "method", Width: 60, Fixed: true},
		{Title: T("请求"), ID: "request"},
		{Title: T("结果"), ID: "result", Width: 170, Fixed: true},
		{Title: T("耗时"), ID: "time", Width: 72, Fixed: true},
	}
	table := ui.Table(func() []runnerRow { return a.runnerRows() },
		func(r runnerRow) string { return r.key }, cols,
		func(r runnerRow, col int) {
			switch col {
			case 0:
				a.runnerRowCheck(r)
			case 1:
				ui.Text(r.req.Method).Style(s.FontSize(10.5), s.FontWeight(s.Bold), s.TextColor(t.TextMuted), s.SingleLine(true))
			case 2:
				ui.Text(r.req.Name).Style(s.FontSize(12), s.SingleLine(true))
			case 3:
				runnerResultCell(t, r.rec, r.has)
			case 4:
				ui.Text(runnerDuration(r.rec, r.has)).Style(s.FontSize(10.5), s.TextColor(t.TextMuted), s.SingleLine(true))
			}
		}).RowHeight(34)
	// The header's first cell holds the select-all check box: the column's
	// title is empty, so the box is the whole header cell.
	table.HeaderCell(func(cell ui.Element, col int) {
		if col != 0 {
			return
		}
		all := a.runnerAllSelected()
		cell.Children(func() {
			a.ensureForms().checkbox("runner-all:"+a.runnerPanelKey(), all, "", func(v bool) {
				if v != a.runnerAllSelected() {
					a.runnerSelectAll(v)
				}
			}).Style(s.Padding(0)).Label(T("Runner 全选"))
		})
	})
	// The dialog's 88% cap leaves about 276 DIP for its chrome; the table
	// scrolls inside what this leaves rather than pushing 关闭 out at 520 tall.
	// Bound to the window height so shrinking an open dialog shrinks the table
	// instead of leaving its footer outside the resized card.
	size := c.Size()
	maxScroll := func() float32 {
		max := float32(360)
		if winH := size.Get().Height; winH > 0 {
			if v := winH*0.88 - 276; v < max {
				max = v
			}
		}
		if max < 140 {
			max = 140
		}
		return max
	}
	table.Style(s.Width(s.Fill), s.MinHeight(120), s.MaxHeight(maxScroll))
}

// runnerRowCheck is one row's selection check box: its state is the form cell
// kept for the request, and it is disabled while a run is in flight (a live
// binding, so the rows need not be made again when the run starts).
func (a *app) runnerRowCheck(r runnerRow) {
	on := a.runnerSelected[r.req.ID]
	a.ensureForms().checkbox("runner-row:"+a.runnerPanelKey()+":"+r.req.ID, on, "", func(v bool) {
		if v != a.runnerSelected[r.req.ID] {
			a.runnerSelected[r.req.ID] = v
		}
	}).Style(s.Padding(0)).Disabled(func() bool { return a.runnerRun.Get().Running }).
		Label(T("Runner 选择 ") + r.req.Name)
}

// runnerResultCell is a row's 结果 cell: an em dash before a run, the status
// and assertion tally after it, and the error in red when the request never
// completed.
func runnerResultCell(t *ui.Theme, rec runnerRecord, has bool) {
	if !has {
		ui.Text("—").Style(s.FontSize(10.5), s.TextColor(t.TextMuted))
		return
	}
	if rec.Err != nil {
		ui.Text(rec.Err.Error()).Style(s.FontSize(10.5), s.TextColor(t.Danger), s.SingleLine(true)).Tooltip(rec.Err.Error())
		return
	}
	label := fmt.Sprintf("%d · %d/%d", rec.Status, rec.Passed, rec.Passed+rec.Failed)
	col := t.Success
	if !rec.ok() {
		col = t.Danger
	}
	ui.Text(label).Style(s.FontSize(10.5), s.TextColor(col), s.SingleLine(true))
}

func runnerDuration(rec runnerRecord, has bool) string {
	if !has {
		return "—"
	}
	return fmt.Sprintf("%dms", rec.Duration.Milliseconds())
}

// runnerFailures lists the failure lines of the records that have any, under
// the table and in full width: the table's rows stay one line each, and the
// detail reads as the sentence it is. It follows the store, so lines appear
// when the failing record lands.
func (a *app) runnerFailures(t *ui.Theme) {
	wrote := false
	for _, rec := range a.runnerRecords.Get() {
		for _, f := range rec.Failures {
			if !wrote {
				ui.Spacer().Style(s.Height(2))
				wrote = true
			}
			ui.Text("✗ "+f).Style(s.FontSize(10.5), s.TextColor(t.Danger), s.PaddingStart(8))
		}
	}
}

func (a *app) runnerAllSelected() bool {
	reqs := a.runnerRequests()
	if len(reqs) == 0 {
		return false
	}
	for _, r := range reqs {
		if !a.runnerSelected[r.ID] {
			return false
		}
	}
	return true
}

func (a *app) runnerSelectAll(on bool) {
	for _, r := range a.runnerRequests() {
		a.runnerSelected[r.ID] = on
	}
}

// runnerAssertSummary is the run's assertion verdict in two lines: the tally,
// then the assertions that failed most often. The table answers "which request
// failed"; this answers "which assertion keeps failing", which is the question
// a batch run is actually for. It reads the records' store, so it follows a
// run in flight.
func (a *app) runnerAssertSummary(t *ui.Theme) {
	type row struct {
		name  string
		count int
	}
	counts := map[string]int{}
	total, passed := 0, 0
	for _, rec := range a.runnerRecords.Get() {
		for _, o := range rec.Assertions {
			total++
			if o.Pass {
				passed++
				continue
			}
			name := o.Name
			if name == "" {
				name = o.Expr
			}
			counts[name]++
		}
	}
	if total == 0 {
		return
	}
	var top []row
	for name, n := range counts {
		top = append(top, row{name, n})
	}
	sort.Slice(top, func(i, j int) bool {
		if top[i].count != top[j].count {
			return top[i].count > top[j].count
		}
		return top[i].name < top[j].name
	})
	if len(top) > 3 {
		top = top[:3]
	}

	ui.Row().Style(s.Gap(10), s.Align(s.Center), s.Padding(4, 0, 4, 0)).Children(func() {
		ui.Text(T("断言汇总")).Style(s.FontSize(11.5), s.FontWeight(s.Bold), s.TextColor(t.TextMuted))
		statusPill(t, fmt.Sprintf(T("%d / %d 通过"), passed, total), map[bool]s.Color{
			true: t.Success, false: t.Danger,
		}[passed == total])
		if len(top) == 0 {
			ui.Text(T("所有断言都通过。")).Style(s.FontSize(11), s.TextColor(t.TextMuted), s.Grow(1))
			return
		}
		parts := make([]string, 0, len(top))
		for _, r := range top {
			parts = append(parts, fmt.Sprintf("%s ×%d", r.name, r.count))
		}
		ui.Text(T("失败最多：")+strings.Join(parts, " · ")).Style(s.FontSize(11), s.TextColor(t.Danger), s.Grow(1), s.MinWidth(0), s.SingleLine(true)).
			Tooltip(strings.Join(parts, "\n"))
	})
}
