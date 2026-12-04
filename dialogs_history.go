package main

// 请求历史弹窗。

import (
	"fmt"
	"strings"

	"github.com/egoist/mygo/ui"
)

// appModal is the one shell every dialog uses. It bounds height so a footer
// stays reachable in an 800x520 window; ui.Modal keeps Escape and focus trap.
//
// The bound is in DIPs from the window size, not a percentage: the modal is
// laid out from its content, so a percentage resolves against an unknown
// parent and a tall dialog simply grows past the window, drawing its footer
// over the status bar. A concrete max height also makes the body's scroll area
// shrinkable, which is what keeps the buttons on screen.
func (a *app) historyDialog(c *ui.Context) {
	appModal(c, &a.historyOpen, func() {
		t := c.Theme()
		ui.Row(c).AlignItems(ui.Center).Children(func() {
			ui.Text(c, T("请求历史")).Bold().FontSize(16)
			ui.Spacer(c).Grow(1)
			// The clear button lives here, not in the filter row: in an 800-wide
			// window it overflowed that row and drew over the detail title.
			if ui.Button(c, T("清空历史")).Label(T("清空请求历史")).Clicked() {
				a.clearHistory()
			}
		})
		ui.Text(c, fmt.Sprintf(T("共 %d 条，最多保留 %d 条；JSONL 持久化，按根隔离。"), len(a.history), historyLimit)).FontSize(11).TextColor(t.TextMuted)
		winW, winH := c.Size()
		narrow := winW > 0 && winW < appNarrowWidth
		ui.Row(c).Gap(8).AlignItems(ui.Center).Children(func() {
			singleLineInput(c, &a.historyFilter).Placeholder(T("过滤 URL / 方法 / 状态码")).
				Width(300).Label(T("历史过滤"))
			ui.Checkbox(c, &a.historyAllRoots, T("显示全部根")).Label(T("显示全部根"))
			if !narrow {
				ui.Text(c, T("范围：")+a.historyRootLabel()).FontSize(11).TextColor(t.TextMuted).SingleLine()
			}
		})
		if narrow {
			ui.Text(c, T("范围：")+a.historyRootLabel()).FontSize(11).TextColor(t.TextMuted).SingleLine()
		}
		rows := a.historyMatches(a.historyFilter)
		if a.historySelected >= len(rows) {
			a.historySelected = max(0, len(rows)-1)
		}
		// One scroll area with a definite height: a max height does not stop flex
		// content from growing, so the dialog would push its close button past
		// the window. Everything below the filters scrolls together, which also
		// keeps the list and the detail from being laid out over each other.
		bodyH := float32(0)
		if winH > 0 {
			bodyH = winH*0.88 - 230
			if bodyH < 160 {
				bodyH = 160
			}
		}
		bodyScroll := ui.Scroll(c).Grow(1).MinHeight(0)
		if bodyH > 0 {
			bodyScroll = bodyScroll.Height(bodyH)
		}
		bodyScroll.Children(func() {
			ui.Row(c).MinHeight(0).Gap(10).AlignItems(ui.Start).Children(func() {
				// Both columns get the same definite height and start at the top:
				// with a max height and default centering, a three-row list
				// floated in the middle while the detail began at the top.
				listScroll := ui.Scroll(c).Width(420).MinHeight(120).AlignItems(ui.Start)
				if bodyH > 0 {
					listScroll = listScroll.Height(bodyH)
				} else {
					listScroll = listScroll.MaxHeight(360)
				}
				listScroll.Children(func() {
					if len(rows) == 0 {
						ui.Text(c, T("没有匹配的记录。")).TextColor(t.TextMuted)
					}
					for i, h := range rows {
						i, h := i, h
						b := ui.ButtonBase(c).Label(fmt.Sprintf(T("历史记录 %d"), i+1)).FillWidth().Padding(4, 8).Radius(4)
						if i == a.historySelected {
							b.Background(t.SurfaceHover)
						}
						b.Children(func() {
							ui.Row(c).Gap(8).AlignItems(ui.Center).Children(func() {
								ui.Text(c, h.Method).Width(52).FontSize(11).Bold()
								ui.Text(c, h.URL).Grow(1).FontSize(11).SingleLine()
								if h.RootName != "" {
									ui.Text(c, h.RootName).FontSize(10).TextColor(t.TextMuted).SingleLine()
								}
								ui.Text(c, h.summary()).FontSize(10.5).TextColor(statusColor(h.Status, h.Err != nil, t.Danger, t.Success, t.TextMuted))
							})
						})
						if b.Clicked() {
							a.historySelected = i
						}
					}
				})
				if len(rows) > 0 {
					h := rows[a.historySelected]
					// The detail column scrolls: body, headers and the action row add
					// up to more than a 520-high window can show, and a plain column
					// would grow the dialog past the window edge, cutting the close
					// button. MinWidth(0) lets it shrink below its content width.
					ui.Scroll(c).Grow(1).MinWidth(0).MinHeight(0).Children(func() {
						ui.Column(c).Gap(6).Children(func() {
							ui.Textf(c, "%s %s", h.Method, h.URL).Bold().Selectable()
							meta := h.summary() + " · " + h.At.Format("2006-01-02 15:04:05")
							if h.RootName != "" {
								meta = h.RootName + " · " + meta
							}
							ui.Text(c, meta).FontSize(11).TextColor(t.TextMuted)
							if h.ReqName != "" {
								ui.Text(c, T("原请求：")+h.ReqName).FontSize(11).TextColor(t.TextMuted)
							}
							var notes []string
							if h.ContentType != "" {
								notes = append(notes, h.ContentType)
							}
							if h.Proto != "" {
								notes = append(notes, h.Proto)
							}
							if h.TLS != "" {
								notes = append(notes, "TLS "+h.TLS)
							}
							if h.Truncated {
								notes = append(notes, T("已截断"))
							}
							if h.Binary {
								notes = append(notes, T("二进制（base64 预览）"))
							}
							if len(notes) > 0 {
								ui.Text(c, strings.Join(notes, " · ")).FontSize(10.5).TextColor(t.TextMuted)
							}
							if h.Err != nil {
								ui.Text(c, h.Err.Error()).TextColor(t.Danger).Selectable()
							} else {
								body := h.Body
								if len(body) > 2000 {
									body = body[:2000] + "\n…"
								}
								ui.Scroll(c).MinHeight(120).MaxHeight(220).Border(1, t.Border).Padding(6).Children(func() {
									ui.Text(c, body).Font("monospace").FontSize(11).Selectable()
								})
							}
							if len(h.Headers) > 0 {
								ui.Textf(c, T("响应头快照（%d）"), len(h.Headers)).FontSize(10.5).TextColor(t.TextMuted)
								ui.Scroll(c).MaxHeight(80).Children(func() {
									for _, kv := range h.Headers {
										ui.Text(c, kv.Name+": "+kv.Value).Font("monospace").FontSize(10.5).SingleLine().TextColor(t.TextMuted).Selectable()
									}
								})
							}
							ui.Row(c).Gap(8).Children(func() {
								if h.ReqID != "" {
									if ui.Button(c, T("定位原请求")).Label(T("定位原请求")).Clicked() {
										if !a.locateHistoryRequest(h) {
											a.setStatus(T("原请求已不存在，可改为从历史新建"), true)
										}
									}
								}
								if ui.PrimaryButton(c, T("回到请求")).Label(T("从历史回到请求")).Clicked() {
									a.reopenHistory(h)
								}
							})
						})
					})
				}
			})
		})
		ui.Row(c).Gap(8).Justify(ui.End).Children(func() {
			if ui.Button(c, T("关闭")).Label(T("关闭历史")).Clicked() {
				a.historyOpen = false
			}
		})
	})
}
