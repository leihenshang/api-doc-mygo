package app

// 请求历史弹窗右列：选中记录的详情（状态行、URL、请求信息、参数、正文、
// 断言、响应头）与底部动作行。

import (
	"encoding/json"
	"fmt"
	"strings"

	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
)

// historyDetail draws the right column: status line, URL, meta, then the
// request info / body / headers sections and a bottom-pinned action row.
func (a *app) historyDetail(t *ui.Theme, rows []*result, paneH func() float32) {
	if len(rows) == 0 {
		ui.Column().Style(s.Grow(1), s.Align(s.Center), s.Justify(s.Center)).Children(func() {
			ui.Text(T("暂无记录")).Style(s.FontSize(13), s.TextColor(t.TextMuted))
		})
		return
	}
	h := rows[a.historySelected]
	// Actions are a fixed footer of a height-bounded column: long details scroll
	// above them, and the footer can never be pushed past the card edge (where
	// it used to draw over the status bar).
	detail := ui.Column().Style(s.Grow(1), s.MinWidth(0), s.MinHeight(0), s.Height(paneH))
	detail.Children(func() {
		ui.ScrollView().Style(s.Grow(1), s.MinWidth(0), s.MinHeight(0)).Children(func() {
			ui.Column().Style(s.Padding(24), s.Gap(18), s.Width(s.Fill)).Children(func() {
				a.historyDetailHead(t, h)
				a.historyDetailInfo(t, h)
				a.historyDetailURLs(t, h)
				a.historyDetailParams(t, h)
				a.historyDetailBody(t, h)
				a.historyDetailAssertions(t, h)
				a.historyDetailHeaders(t, h)
			})
		})
		ui.Box().Style(s.Width(s.Fill), s.Height(1), s.Background(t.Border))
		// The action row keeps its 52 DIP band when the buttons fit on one
		// line; at a large UI zoom on a narrow window they wrap inside it
		// rather than spilling past the card's right edge.
		ui.Row().Style(s.Width(s.Fill), s.MinHeight(52), s.Padding(8, 24), s.Align(s.Center)).Children(func() {
			a.historyDetailActions(t, h)
		})
	})
}

func (a *app) historyDetailHead(t *ui.Theme, h *result) {
	ui.Column().Style(s.Gap(8), s.Width(s.Fill)).Children(func() {
		ui.Row().Style(s.Height(20), s.Width(s.Fill), s.Gap(8), s.Align(s.Center)).Children(func() {
			bg, fg := historyMethodColors(h.Method, true, t)
			// Row, not Box: a Box places the label at its top-left and ignores the
			// alignment props, so the method sat against the top edge of its chip.
			ui.Row().Style(s.Height(20), s.Padding(0, 8), s.Radius(4), s.Background(bg), s.Justify(s.Center), s.Align(s.Center), s.NoShrink(true)).Children(func() {
				detailShort := historyMethodShort(h.Method)
				if h.Batch() {
					detailShort = T("批量")
				}
				ui.Text(detailShort).Style(s.Font("monospace"), s.FontSize(11), s.FontWeight(s.Bold), s.TextColor(fg))
			})
			ok := h.Err == nil && h.Status > 0 && h.Status < 400
			if h.Batch() {
				ok = h.Failed == 0 && h.Err == nil
			}
			pillBg := t.Success.Alpha(0.12)
			pillFg := t.Success
			if !ok {
				pillBg, pillFg = t.Danger.Alpha(0.12), t.Danger
			}
			pillText := strings.TrimSpace(fmt.Sprintf("%d %s", h.Status, h.StatusText))
			if h.Batch() {
				pillText = fmt.Sprintf(T("%d / %d 通过"), h.Passed, h.Passed+h.Failed)
			}
			ui.Box().Style(s.Radius(100), s.Padding(4, 8), s.Background(pillBg)).Children(func() {
				ui.Text(pillText).Style(s.Font("monospace"), s.FontSize(10.5), s.FontWeight(s.Bold), s.TextColor(pillFg))
			})
			ui.Spacer().Style(s.Grow(1))
			ui.Text(h.At.Format("2006-01-02 15:04:05")).Style(s.Font("monospace"), s.FontSize(11), s.TextColor(t.TextMuted), s.SingleLine(true))
		})
		headline := h.URL
		if h.Batch() {
			headline = h.Digest
		}
		ui.Text(headline).Style(s.Font("monospace"), s.FontSize(13), s.TextColor(t.Text)).Selectable()
		meta := historyRowTiming(h)
		if h.Batch() {
			// 标题里已经有总耗时与大小，再列一遍只会重复。
			meta = ""
		}
		if h.Proto != "" {
			meta += " · " + h.Proto
		}
		if h.TLS != "" {
			meta += " · TLS " + h.TLS
		}
		if meta != "" {
			ui.Text(meta).Style(s.Font("monospace"), s.FontSize(11), s.TextColor(t.TextMuted), s.SingleLine(true))
		}
	})
}

func (a *app) historyDetailInfo(t *ui.Theme, h *result) {
	name := h.ReqName
	if name == "" {
		name = T("临时请求")
	}
	coll := h.RootName
	if coll == "" {
		coll = "—"
	}
	ctype := h.ContentType
	if ctype == "" {
		ctype = "—"
	}
	source := T("直连发送 · 未绑定已保存的请求")
	if h.ReqID != "" {
		source = T("已保存的请求")
	}
	ui.Column().Style(s.Gap(8), s.Width(s.Fill)).Children(func() {
		ui.Text(T("请求信息")).Style(s.FontSize(11.5), s.FontWeight(s.Bold), s.TextColor(t.TextMuted))
		ui.Column().Style(s.Gap(6), s.Width(s.Fill)).Children(func() {
			if h.Batch() {
				// 批量记录没有单一请求：内容类型与绑定来源都不适用，
				// 汇总句已经作为标题显示，不必再重复一行。
				historyInfoRow(t, T("操作对象"), fmt.Sprintf(T("%d 个请求"), h.Passed+h.Failed), false)
			} else {
				historyInfoRow(t, T("请求名称"), name, false)
				historyInfoRow(t, T("内容类型"), ctype, true)
				historyInfoRow(t, T("请求来源"), source, false)
			}
			historyInfoRow(t, T("所属集合"), coll, false)
			// 谁 / 什么时候 / 通过什么方式 / 做了什么：At 已在头部，这里补其余四项。
			actor := h.Actor
			if actor == "" {
				actor = T("未记录来源")
			}
			historyInfoRow(t, T("操作者"), actor, false)
			historyInfoRow(t, T("方式"), firstNonEmpty(h.Channel, T("未记录")), false)
			historyInfoRow(t, T("操作"), firstNonEmpty(h.Action, T("未记录")), false)
			if h.Digest != "" && !h.Batch() {
				historyInfoRow(t, T("汇总"), h.Digest, false)
			}
		})
	})
}

func historyInfoRow(t *ui.Theme, label, value string, mono bool) {
	ui.Row().Style(s.Width(s.Fill), s.Gap(12), s.Align(s.Center)).Children(func() {
		ui.Text(label).Style(s.FontSize(11.5), s.TextColor(t.TextMuted), s.Width(72))
		// Build the value node once. Creating it before the branch left a second
		// copy in the tree, so 内容类型 rendered its value twice.
		if mono {
			ui.Text(value).Style(s.Font("monospace"), s.FontSize(12), s.TextColor(t.TextMuted), s.Grow(1), s.MinWidth(0), s.SingleLine(true))
		} else {
			ui.Text(value).Style(s.FontSize(12), s.TextColor(t.Text), s.Grow(1), s.MinWidth(0), s.SingleLine(true))
		}
	})
}

// historyDetailAssertions shows the assertion list of a recorded run. Rows
// written before Assertions existed only have the tally, so they get one note
// instead of an empty table.
func (a *app) historyDetailAssertions(t *ui.Theme, h *result) {
	if h.Batch() {
		return
	}
	total := h.Passed + h.Failed
	if total == 0 {
		return
	}
	ui.Column().Style(s.Gap(8), s.Width(s.Fill)).Children(func() {
		ui.Row().Style(s.Gap(8), s.Align(s.Center)).Children(func() {
			ui.Text(T("断言")).Style(s.FontSize(11.5), s.FontWeight(s.Bold), s.TextColor(t.TextMuted))
			label := fmt.Sprintf(T("%d / %d 通过"), h.Passed, total)
			note := ""
			col := t.Success
			if h.Failed > 0 {
				col = t.Danger
			}
			if len(h.Assertions) == 0 {
				note = T("这条记录来自旧版本，只保留了通过数；重新发送后可看到逐条结果。")
			}
			ui.Text(label).Style(s.FontSize(11), s.TextColor(col))
			if note != "" {
				ui.Text(note).Style(s.FontSize(10.5), s.TextColor(t.TextMuted), s.Grow(1), s.MinWidth(0))
			}
		})
		// Only draw the table when the per-assertion list was recorded: with
		// just the tally, a row saying "没有断言失败" contradicts a non-zero
		// failure count.
		if len(h.Assertions) > 0 {
			assertTableRows(t, h.Assertions, nil, "")
		}
	})
}

func (a *app) historyDetailBody(t *ui.Theme, h *result) {
	if h.Err != nil {
		ui.Column().Style(s.Gap(8), s.Width(s.Fill)).Children(func() {
			ui.Text(T("错误")).Style(s.FontSize(11.5), s.FontWeight(s.Bold), s.TextColor(t.TextMuted))
			ui.Box().Style(s.Width(s.Fill), s.Background(t.Surface), s.BorderWidth(1), s.BorderColor(t.Border), s.Radius(8), s.Padding(12)).Children(func() {
				ui.Text(h.Err.Error()).Style(s.Font("monospace"), s.FontSize(11), s.TextColor(t.Danger)).Selectable()
			})
		})
		return
	}
	body := historyPrettyJSON(h.Body)
	if strings.TrimSpace(body) == "" {
		return
	}
	bodyLabel := T("请求体")
	if h.Batch() {
		bodyLabel = T("逐条明细")
	}
	ui.Column().Style(s.Gap(8), s.Width(s.Fill)).Children(func() {
		ui.Row().Style(s.Width(s.Fill), s.Gap(6), s.Align(s.Center)).Children(func() {
			ui.Text(bodyLabel).Style(s.FontSize(11.5), s.FontWeight(s.Bold), s.TextColor(t.TextMuted))
			ui.Spacer().Style(s.Grow(1))
			if h.ContentType != "" && strings.Contains(h.ContentType, "json") {
				ui.Box().Style(s.Radius(4), s.Background(t.Surface), s.Padding(2, 4)).Children(func() {
					ui.Text("JSON").Style(s.Font("monospace"), s.FontSize(9.5), s.TextColor(t.TextMuted))
				})
			}
		})
		// 代码块给固定上限：一条 2 MB 的响应不该把详情撑成无限长。
		ui.ScrollView().Style(s.Width(s.Fill), s.MaxHeight(240), s.Background(t.Surface), s.BorderWidth(1), s.BorderColor(t.Border), s.Radius(8), s.Padding(12), s.Align(s.Start)).Children(func() {
			ui.Text(body).Style(s.Font("monospace"), s.FontSize(11), s.TextColor(t.TextMuted)).Selectable()
		})
	})
}

func (a *app) historyDetailHeaders(t *ui.Theme, h *result) {
	if len(h.Headers) == 0 {
		return
	}
	ui.Column().Style(s.Gap(6), s.Width(s.Fill)).Children(func() {
		ui.Row().Style(s.Width(s.Fill), s.Gap(6), s.Align(s.Center)).Children(func() {
			ui.Text(T("响应头")).Style(s.FontSize(11.5), s.FontWeight(s.Bold), s.TextColor(t.TextMuted))
			ui.Text(fmt.Sprint(len(h.Headers))).Style(s.Font("monospace"), s.FontSize(10.5), s.TextColor(t.Border))
		})
		for _, kv := range h.Headers {
			kv := kv
			ui.Row().Style(s.Width(s.Fill), s.Gap(12)).Children(func() {
				ui.Text(kv.Name).Style(s.Font("monospace"), s.FontSize(11), s.TextColor(t.TextMuted), s.Width(104), s.SingleLine(true))
				ui.Text(kv.Value).Style(s.Font("monospace"), s.FontSize(11), s.TextColor(t.TextMuted), s.Grow(1), s.MinWidth(0), s.SingleLine(true)).Selectable()
			})
		}
	})
}

func (a *app) historyDetailActions(t *ui.Theme, h *result) {
	ui.Row().Style(s.Width(s.Fill), s.Gap(8), s.Wrap(true), s.Justify(s.End), s.Align(s.Center)).Children(func() {
		if h.ReqID != "" {
			controlButton(T("定位原请求"), T("定位原请求")).OnClick(func() {
				if !a.locateHistoryRequest(h) {
					a.setStatus(T("原请求已不存在，可改为从历史新建"), true)
				}
			})
		}
		prev := a.historyPrevious(h)
		controlButton(T("对比上一条"), T("对比上一条响应")).Disabled(prev == nil).OnClick(func() {
			a.openHistoryDiff(h)
		})
		controlPrimaryButton(T("回到请求"), T("从历史回到请求")).OnClick(func() {
			a.reopenHistory(h)
		})
	})
}

// historyPrettyJSON indents a JSON body once for display. Anything that does not
// parse is shown verbatim: the body may be XML, form data or a partial payload.
func historyPrettyJSON(raw string) string {
	trimmed := strings.TrimSpace(raw)
	if trimmed == "" {
		return ""
	}
	if trimmed[0] != '{' && trimmed[0] != '[' {
		return raw
	}
	var buf any
	if json.Unmarshal([]byte(trimmed), &buf) != nil {
		return raw
	}
	out, err := json.MarshalIndent(buf, "", "  ")
	if err != nil {
		return raw
	}
	return string(out)
}

// firstNonEmpty returns the first non-empty string; history rows written by
// older versions have none of the provenance fields.
func firstNonEmpty(values ...string) string {
	for _, v := range values {
		if strings.TrimSpace(v) != "" {
			return v
		}
	}
	return ""
}

// historyDetailParams lists the query parameters as they were sent. Only single
// sends have them: a batch row has no one URL, so the section is skipped there.
//
// Two limits keep a huge parameter from wrecking the pane: values are one line
// with the full text in a tooltip, and the sender already capped the recorded
// list (200 rows / 64 KB) — the header says how many of the total are shown.
func (a *app) historyDetailParams(t *ui.Theme, h *result) {
	if h.Batch() || len(h.Params) == 0 {
		return
	}
	total := h.ParamsTotal
	if total < len(h.Params) {
		total = len(h.Params)
	}
	ui.Column().Style(s.Gap(8), s.Width(s.Fill)).Children(func() {
		ui.Row().Style(s.Width(s.Fill), s.Gap(8), s.Align(s.Center)).Children(func() {
			ui.Text(T("请求参数")).Style(s.FontSize(11.5), s.FontWeight(s.Bold), s.TextColor(t.TextMuted))
			ui.Textf(T("%d 项"), total).Style(s.FontSize(11), s.TextColor(t.TextMuted))
			if h.ParamsTrunc {
				ui.Textf(T("参数过大，仅记录前 %d 项"), len(h.Params)).
					Style(s.FontSize(11), s.TextColor(t.Warning), s.SingleLine(true))
			}
		})
		ui.Box().Style(s.Width(s.Fill), s.BorderWidth(1), s.BorderColor(t.Border), s.Radius(appControlRadius)).Children(func() {
			ui.Row().Style(s.Height(26), s.Width(s.Fill), s.Padding(0, 8), s.Gap(12), s.Align(s.Center), s.Background(t.Surface), s.BorderColor(t.Border), s.BorderWidth(0, 0, 1, 0)).Children(func() {
				ui.Text(T("名称")).Style(s.Width(140), s.Shrink(1), s.FontSize(11), s.TextColor(t.TextMuted))
				ui.Text(T("值")).Style(s.Grow(1), s.MinWidth(0), s.FontSize(11), s.TextColor(t.TextMuted))
			})
			for i, p := range h.Params {
				p := p
				bg := t.Background
				if i%2 == 1 {
					bg = t.Surface
				}
				ui.Row().Style(s.Height(24), s.Width(s.Fill), s.Padding(0, 8), s.Gap(12), s.Align(s.Center), s.Background(bg)).Children(func() {
					ui.Text(p.Name).Style(s.Width(140), s.Shrink(1), s.Font("monospace"), s.FontSize(11), s.TextColor(t.Text), s.SingleLine(true)).Tooltip(p.Name)
					ui.Text(p.Value).Style(s.Grow(1), s.MinWidth(0), s.Font("monospace"), s.FontSize(11), s.TextColor(t.TextMuted), s.SingleLine(true)).Tooltip(p.Value)
				})
			}
		})
	})
}

// historyDetailURLs lists a batch record's addresses, one per line as recorded.
// Single sends already show their URL as the headline, so this is batch-only.
func (a *app) historyDetailURLs(t *ui.Theme, h *result) {
	if !h.Batch() || strings.TrimSpace(h.URL) == "" {
		return
	}
	lines := strings.Split(h.URL, "\n")
	ui.Column().Style(s.Gap(8), s.Width(s.Fill)).Children(func() {
		ui.Row().Style(s.Width(s.Fill), s.Gap(8), s.Align(s.Center)).Children(func() {
			ui.Text(T("请求地址")).Style(s.FontSize(11.5), s.FontWeight(s.Bold), s.TextColor(t.TextMuted))
			ui.Textf(T("%d 个"), countURLs(lines)).Style(s.FontSize(11), s.TextColor(t.TextMuted))
		})
		ui.Column().Style(s.Gap(2), s.Width(s.Fill)).Children(func() {
			for _, line := range lines {
				line := line
				ui.Text(line).Style(s.Font("monospace"), s.FontSize(11), s.TextColor(t.Text)).
					Selectable()
			}
		})
	})
}

// countURLs counts real addresses, ignoring the "…（另有 N 个地址未记录）" tail.
func countURLs(lines []string) int {
	n := 0
	for _, l := range lines {
		// 只用「…（另有 N 个地址未记录）」这一行不是地址；模板地址（{{host}}）
		// 也算一条，不能靠 http:// 前缀判断。
		if l = strings.TrimSpace(l); l != "" && !strings.HasPrefix(l, "…") {
			n++
		}
	}
	return n
}
