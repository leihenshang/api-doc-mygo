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
	_ = c
	appModalAt(a.runnerOpen, appDialogWide, "Runner", func() {
		t := ui.Untrack(c.Theme)
		a.initRunnerSelection()
		ui.Textf(T("已选 %d / 共 %d 个请求；顺序执行，失败即停。"), len(a.runnerSelectedRequests()), len(a.runnerRequests())).Style(s.FontSize(11), s.TextColor(s.Palette.TextMuted))
		ui.Row().Style(s.Gap(8), s.Align(s.Center)).Children(func() {
			if a.runnerRunning {
				ui.Spinner()
				ui.Textf(T("执行中 %d / %d"), a.runnerDone, a.runnerTotal).Style(s.FontSize(11), s.TextColor(s.Palette.TextMuted))
				controlButton(T("停止"), T("停止 Runner")).OnClick(func() {
					a.stopRunner()
				})
			} else {
				controlPrimaryButton(T("运行"), T("运行选中请求")).OnClick(func() {
					a.startRunner(false)
				})
				controlButton(T("重跑失败项"), T("重跑失败项")).Disabled(len(a.runnerRecords) == 0).OnClick(func() {
					a.startRunner(true)
				})
				controlButton(T("导出 JUnit"), T("导出 JUnit")).Disabled(len(a.runnerRecords) == 0).OnClick(func() {
					a.exportJUnit()
				})
			}
		})
		a.runnerAssertSummary(t)
		a.runnerTable(t)
		ui.Row().Style(s.Gap(8), s.Justify(s.End)).Children(func() {
			if a.runnerStopped {
				ui.Text(T("已在失败项停止")).Style(s.FontSize(11), s.TextColor(s.Palette.Warning))
			}
			controlButton(T("关闭"), T("关闭 Runner")).OnClick(func() {
				a.runnerOpen.Set(false)
			})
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
func (a *app) runnerTable(t *ui.Theme) {
	c := ui.Current()
	_ = c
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

	ui.Column().Style(s.Width(s.Fill), s.BorderWidth(1), s.BorderColor(t.Border), s.Radius(appControlRadius)).Children(func() {
		// 表头：全选 + 四列
		ui.Row().Style(s.Height(30), s.Width(s.Fill), s.Padding(0, 8), s.Gap(8), s.Align(s.Center), s.Background(t.Surface), s.BorderColor(t.Border), s.BorderWidth(0, 0, 1, 0)).Children(func() {
			all := a.runnerAllSelected()
			a.ensureForms().checkbox("runner-all:"+a.runnerPanelKey(), all, "", func(v bool) {
				if v != a.runnerAllSelected() {
					a.runnerSelectAll(v)
				}
			}).Style(s.Padding(4), s.Width(colCheck)).Label(T("Runner 全选"))
			ui.Text(T("方法")).Style(s.Width(colMeth), s.FontSize(11), s.TextColor(t.TextMuted))
			ui.Text(T("请求")).Style(s.Grow(1), s.MinWidth(0), s.FontSize(11), s.TextColor(t.TextMuted))
			ui.Text(T("结果")).Style(s.Width(colRes), s.FontSize(11), s.TextColor(t.TextMuted))
			ui.Text(T("耗时")).Style(s.Width(colTime), s.FontSize(11), s.TextColor(t.TextMuted))
		})

		// The scroll gets what the dialog's 88% cap leaves after its chrome
		// (title, description, toolbar, summary, table header, footer, gaps and
		// padding — about 276 DIP). A fixed 200 pushed 关闭 outside the dialog at
		// 520 tall; Grow did not help because the column has no definite height.
		sz := c.Size().Peek()
		_, winH := sz.Width, sz.Height
		maxScroll := float32(360)
		if winH > 0 {
			if v := winH*0.88 - 276; v < maxScroll {
				maxScroll = v
			}
		}
		if maxScroll < 140 {
			maxScroll = 140
		}
		ui.ScrollView().Style(s.MinHeight(120), s.MaxHeight(maxScroll)).Children(func() {
			if len(reqs) == 0 {
				ui.Text(T("这个集合里没有请求；先在集合里新建请求，再回来批量运行。")).
					Style(s.FontSize(12), s.TextColor(t.TextMuted), s.Padding(12))
				return
			}
			for _, r := range reqs {
				r := r
				rec, has := byID[r.ID]
				ui.Row().Style(s.Height(34), s.Width(s.Fill), s.Padding(0, 8), s.Gap(8), s.Align(s.Center), s.BorderColor(t.Border.Alpha(0.6)), s.BorderWidth(0, 0, 1, 0)).Children(func() {
					on := a.runnerSelected[r.ID]
					a.ensureForms().checkbox("runner-row:"+a.runnerPanelKey()+":"+r.ID, on, "", func(v bool) {
						if v != a.runnerSelected[r.ID] {
							a.runnerSelected[r.ID] = v
						}
					}).Style(s.Padding(4), s.Width(colCheck)).
						Disabled(a.runnerRunning).Label(T("Runner 选择 ") + r.Name)
					ui.Text(r.Method).Style(s.Width(colMeth), s.FontSize(10.5), s.FontWeight(s.Bold), s.TextColor(t.TextMuted), s.SingleLine(true))
					ui.Text(r.Name).Style(s.Grow(1), s.MinWidth(0), s.FontSize(12), s.SingleLine(true))
					a.runnerResultCell(t, rec, has, colRes)
					ui.Text(runnerDuration(rec, has)).Style(s.Width(colTime), s.FontSize(10.5), s.TextColor(t.TextMuted), s.SingleLine(true))
				})
				for _, f := range rec.Failures {
					ui.Text("✗ "+f).Style(s.FontSize(10.5), s.TextColor(t.Danger), s.PaddingStart(8+colCheck+8))
				}
			}
		})
	})
}

// runnerResultCell is the 结果 column: an em dash before a run, the status and
// assertion tally after it, and the error in red when the request never
// completed.
func (a *app) runnerResultCell(t *ui.Theme, rec runnerRecord, has bool, width float32) {
	if !has {
		ui.Text("—").Style(s.Width(width), s.FontSize(10.5), s.TextColor(t.TextMuted))
		return
	}
	if rec.Err != nil {
		ui.Text(rec.Err.Error()).Style(s.Width(width), s.FontSize(10.5), s.TextColor(t.Danger), s.SingleLine(true)).Tooltip(rec.Err.Error())
		return
	}
	label := fmt.Sprintf("%d · %d/%d", rec.Status, rec.Passed, rec.Passed+rec.Failed)
	col := t.Success
	if !rec.ok() {
		col = t.Danger
	}
	ui.Text(label).Style(s.Width(width), s.FontSize(10.5), s.TextColor(col), s.SingleLine(true))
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
func (a *app) runnerAssertSummary(t *ui.Theme) {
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
