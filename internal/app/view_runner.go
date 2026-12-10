package app

import (
	"fmt"
	"os"
	"sort"
	"strings"

	"api-doc-mygo/internal/redact"

	"github.com/egoist/mygo"
	"github.com/egoist/mygo/ui"
)

func (a *app) runnerDialog(c *ui.Context) {
	if !a.runnerOpen {
		return
	}
	appModalAt(c, &a.runnerOpen, appDialogWide, "Runner", func() {
		t := c.Theme()
		a.initRunnerSelection()
		ui.Textf(c, T("已选 %d / 共 %d 个请求；顺序执行，失败即停。"), len(a.runnerSelectedRequests()), len(a.runnerRequests())).FontSize(11).TextColor(t.TextMuted)
		ui.Row(c).Gap(8).AlignItems(ui.Center).Children(func() {
			if a.runnerRunning {
				ui.Spinner(c)
				ui.Textf(c, T("执行中 %d / %d"), a.runnerDone, a.runnerTotal).FontSize(11).TextColor(t.TextMuted)
				if controlButton(c, T("停止"), T("停止 Runner")).Clicked() {
					a.stopRunner()
				}
			} else {
				if controlPrimaryButton(c, T("运行"), T("运行选中请求")).Clicked() {
					a.startRunner(false)
				}
				if controlButton(c, T("重跑失败项"), T("重跑失败项")).Disabled(len(a.runnerRecords) == 0).Clicked() {
					a.startRunner(true)
				}
				if controlButton(c, T("导出 JUnit"), T("导出 JUnit")).Disabled(len(a.runnerRecords) == 0).Clicked() {
					a.exportJUnit()
				}
			}
		})
		a.runnerAssertSummary(c, t)
		a.runnerTable(c, t)
		ui.Row(c).Gap(8).Justify(ui.End).Children(func() {
			if a.runnerStopped {
				ui.Text(c, T("已在失败项停止")).FontSize(11).TextColor(t.Warning)
			}
			if controlButton(c, T("关闭"), T("关闭 Runner")).Clicked() {
				a.runnerOpen = false
			}
		})
	})
}

func (a *app) exportJUnit() {
	data, err := junitXML(a.runnerRecords)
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

// runnerTable is one table, not two columns. The panel used to keep the request
// list (380 wide) beside a results column, so half the card stayed empty until
// something ran, and each row repeated the name in both halves. The table puts
// selection, method, name, result and duration on one line, which is the shape
// the data already had.
func (a *app) runnerTable(c *ui.Context, t *ui.Theme) {
	reqs := a.runnerRequests()
	byID := map[string]runnerRecord{}
	for _, rec := range a.runnerRecords {
		byID[rec.ReqID] = rec
	}

	const (
		colCheck = float32(24)
		colMeth  = float32(52)
		colRes   = float32(150)
		colTime  = float32(64)
	)

	ui.Column(c).FillWidth().Border(1, t.Border).Radius(appControlRadius).Children(func() {
		// 表头：全选 + 四列
		ui.Row(c).Height(30).FillWidth().Padding(0, 8).Gap(8).AlignItems(ui.Center).
			Background(t.Surface).BorderWidth(0, 0, 1, 0).BorderColor(t.Border).Children(func() {
			all := a.runnerAllSelected()
			ui.Checkbox(c, &all, "").Padding(4).Width(colCheck).Label(T("Runner 全选")).Changed()
			if all != a.runnerAllSelected() {
				a.runnerSelectAll(all)
			}
			ui.Text(c, T("方法")).Width(colMeth).FontSize(11).TextColor(t.TextMuted)
			ui.Text(c, T("请求")).Grow(1).MinWidth(0).FontSize(11).TextColor(t.TextMuted)
			ui.Text(c, T("结果")).Width(colRes).FontSize(11).TextColor(t.TextMuted)
			ui.Text(c, T("耗时")).Width(colTime).FontSize(11).TextColor(t.TextMuted)
		})

		// The scroll gets what the dialog's 88% cap leaves after its chrome
		// (title, description, toolbar, summary, table header, footer, gaps and
		// padding — about 276 DIP). A fixed 200 pushed 关闭 outside the dialog at
		// 520 tall; Grow did not help because the column has no definite height.
		_, winH := c.Size()
		maxScroll := float32(360)
		if winH > 0 {
			if v := winH*0.88 - 276; v < maxScroll {
				maxScroll = v
			}
		}
		if maxScroll < 140 {
			maxScroll = 140
		}
		ui.Scroll(c).MinHeight(120).MaxHeight(maxScroll).Children(func() {
			if len(reqs) == 0 {
				ui.Text(c, T("这个集合里没有请求；先在集合里新建请求，再回来批量运行。")).
					FontSize(12).TextColor(t.TextMuted).Padding(12)
				return
			}
			for _, r := range reqs {
				r := r
				rec, has := byID[r.ID]
				ui.Row(c).Height(34).FillWidth().Padding(0, 8).Gap(8).AlignItems(ui.Center).
					BorderWidth(0, 0, 1, 0).BorderColor(t.Border.Alpha(0.6)).Children(func() {
					on := a.runnerSelected[r.ID]
					ui.Checkbox(c, &on, "").Padding(4).Width(colCheck).
						Disabled(a.runnerRunning).Label(T("Runner 选择 ") + r.Name).Changed()
					if on != a.runnerSelected[r.ID] {
						a.runnerSelected[r.ID] = on
					}
					ui.Text(c, r.Method).Width(colMeth).FontSize(10.5).Bold().
						TextColor(t.TextMuted).SingleLine()
					ui.Text(c, r.Name).Grow(1).MinWidth(0).FontSize(12).SingleLine()
					a.runnerResultCell(c, t, rec, has, colRes)
					ui.Text(c, runnerDuration(rec, has)).Width(colTime).FontSize(10.5).
						TextColor(t.TextMuted).SingleLine()
				})
				for _, f := range rec.Failures {
					ui.Text(c, "✗ "+f).FontSize(10.5).TextColor(t.Danger).PaddingStart(8 + colCheck + 8)
				}
			}
		})
	})
}

// runnerResultCell is the 结果 column: an em dash before a run, the status and
// assertion tally after it, and the error in red when the request never
// completed.
func (a *app) runnerResultCell(c *ui.Context, t *ui.Theme, rec runnerRecord, has bool, width float32) {
	if !has {
		ui.Text(c, "—").Width(width).FontSize(10.5).TextColor(t.TextMuted)
		return
	}
	if rec.Err != nil {
		ui.Text(c, rec.Err.Error()).Width(width).FontSize(10.5).TextColor(t.Danger).
			SingleLine().Tooltip(rec.Err.Error())
		return
	}
	label := fmt.Sprintf("%d · %d/%d", rec.Status, rec.Passed, rec.Passed+rec.Failed)
	col := t.Success
	if !rec.ok() {
		col = t.Danger
	}
	ui.Text(c, label).Width(width).FontSize(10.5).TextColor(col).SingleLine()
}

func runnerDuration(rec runnerRecord, has bool) string {
	if !has {
		return "—"
	}
	return fmt.Sprintf("%dms", rec.Duration.Milliseconds())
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
// a batch run is actually for.
func (a *app) runnerAssertSummary(c *ui.Context, t *ui.Theme) {
	type row struct {
		name  string
		count int
	}
	counts := map[string]int{}
	total, passed := 0, 0
	for _, rec := range a.runnerRecords {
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

	ui.Row(c).Gap(10).AlignItems(ui.Center).PaddingY(4).Children(func() {
		ui.Text(c, T("断言汇总")).FontSize(11.5).Bold().TextColor(t.TextMuted)
		statusPill(c, t, fmt.Sprintf(T("%d / %d 通过"), passed, total), map[bool]ui.Color{
			true: t.Success, false: t.Danger,
		}[passed == total])
		if len(top) == 0 {
			ui.Text(c, T("所有断言都通过。")).FontSize(11).TextColor(t.TextMuted).Grow(1)
			return
		}
		parts := make([]string, 0, len(top))
		for _, r := range top {
			parts = append(parts, fmt.Sprintf("%s ×%d", r.name, r.count))
		}
		ui.Text(c, T("失败最多：")+strings.Join(parts, " · ")).FontSize(11).
			TextColor(t.Danger).Grow(1).MinWidth(0).SingleLine().
			Tooltip(strings.Join(parts, "\n"))
	})
}
