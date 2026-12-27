package app

// 请求历史的两条记录对比：找同 URL 的上一条记录，逐行比对正文。

import (
	"fmt"
	"strings"

	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
)

// historyPrevious finds the newest earlier record of the same URL: the pair a
// reader actually wants to compare (two sends of one request).
func (a *app) historyPrevious(h *result) *result {
	var best *result
	for _, r := range a.history {
		if r == h || r.URL == "" || r.URL != h.URL {
			continue
		}
		if !r.At.Before(h.At) {
			continue
		}
		if best == nil || r.At.After(best.At) {
			best = r
		}
	}
	return best
}

// diffBody is what gets compared: the body, or the error when the call never
// produced one.
func diffBody(r *result) string {
	if r == nil {
		return ""
	}
	if strings.TrimSpace(r.Body) == "" && r.Err != nil {
		return r.Err.Error()
	}
	return r.Body
}

func (a *app) openHistoryDiff(h *result) {
	prev := a.historyPrevious(h)
	if prev == nil {
		a.setStatus(T("没有可对比的更早记录（需要同一 URL 的前一次发送）"), true)
		return
	}
	a.diffFrom, a.diffTo = prev, h
	a.diffRows = lineDiff(diffBody(prev), diffBody(h))
	a.diffOpen.Set(true)
}

// historyDiffDialog shows the line diff between two recorded responses.
func (a *app) historyDiffDialog() {
	c := ui.Current()
	// The dialog's own signal decides whether it shows; the view runs once, so
	// an early return on the open flag here would build nothing at all.
	appModalAt(a.diffOpen, appDialogWide, T("对比响应"), func() {
		t := ui.Untrack(c.Theme)
		from, to := a.diffFrom, a.diffTo
		if from == nil || to == nil {
			ui.Text(T("没有可对比的记录。")).Style(s.TextColor(s.Palette.TextMuted))
			ui.Row().Style(s.Gap(8), s.Justify(s.End)).Children(func() {
				controlButton(T("关闭"), T("关闭对比")).OnClick(func() {
					a.diffOpen.Set(false)
				})
			})
			return
		}
		added, removed := diffStats(a.diffRows)
		ui.Row().Style(s.Gap(8), s.Align(s.Center)).Children(func() {
			ui.Textf("%s %s", to.Method, to.URL).Style(s.FontSize(11), s.Font("monospace"), s.TextColor(s.Palette.
				TextMuted), s.Grow(1), s.MinWidth(0), s.SingleLine(true))
			statusPill(t, fmt.Sprintf("+%d", added), s.Palette.Success)
			statusPill(t, fmt.Sprintf("−%d", removed), s.Palette.Danger)
		})
		ui.Row().Style(s.Gap(8), s.Align(s.Center)).Children(func() {
			ui.Text(T("上一条 ")+from.At.Format("01-02 15:04:05")+"  →  "+T("这一条 ")+to.At.Format("01-02 15:04:05")).
				Style(s.FontSize(10.5), s.Font("monospace"), s.TextColor(s.Palette.TextMuted))
		})
		if added == 0 && removed == 0 {
			ui.Text(T("两次响应的正文完全相同。")).Style(s.FontSize(11), s.TextColor(s.Palette.Success))
			ui.Row().Style(s.Gap(8), s.Justify(s.End)).Children(func() {
				controlButton(T("关闭"), T("关闭对比")).OnClick(func() {
					a.diffOpen.Set(false)
				})
			})
			return
		}
		// Hug short diffs: a five-line comparison used to sit in a 240 DIP box.
		ui.ScrollView().Style(s.Width(s.Fill), s.Height(s.Fill), s.MinHeight(96), s.MaxHeight(420), s.BorderWidth(1), s.BorderColor(s.Palette.Border), s.Radius(appControlRadius), s.Padding(8)).Children(func() {
			spans := make([]ui.Span, 0, len(a.diffRows))
			for _, row := range a.diffRows {
				sp := ui.Span{Style: s.Of(s.Font("monospace"), s.FontSize(11))}
				switch row.Kind {
				case diffDel:
					sp.Text = "− " + row.Text + "\n"
					sp.Style = s.Of(s.Font("monospace"), s.FontSize(11), s.TextColor(s.Palette.Danger), s.Background(s.Palette.Danger.Alpha(0.08)))
				case diffAdd:
					sp.Text = "+ " + row.Text + "\n"
					sp.Style = s.Of(s.Font("monospace"), s.FontSize(11), s.TextColor(s.Palette.Success), s.Background(s.Palette.Success.Alpha(0.08)))
				default:
					sp.Text = "  " + row.Text + "\n"
					sp.Style = s.Of(s.Font("monospace"), s.FontSize(11), s.TextColor(s.Palette.TextMuted))
				}
				spans = append(spans, sp)
			}
			ui.Spans(spans).Style(s.Font("monospace"), s.FontSize(11)).Selectable()
		})
		ui.Row().Style(s.Gap(8), s.Justify(s.End)).Children(func() {
			controlButton(T("关闭"), T("关闭对比")).OnClick(func() {
				a.diffOpen.Set(false)
			})
		})
	})
}
