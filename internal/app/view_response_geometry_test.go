package app

// 响应区 P1 几何契约：状态行图标的排布、分段高度、表头与列的左右对齐、
// 键列宽度、以及内容不越出面板右缘。
// 三模式：RESP_GEOM_REPORT=1 / RESP_GEOM_ENFORCE=1 / 默认 skip。

import (
	"fmt"
	"os"
	"sort"
	"strings"
	"testing"

	"github.com/egoist/mygo/ui"
)

// respPaneLeft is where the response pane starts. Both panes have tables with
// the same column names (名称 / 值), so every lookup below has to be scoped or
// it measures the request table instead.
func respPaneLeft(tt *ui.Tester) float32 {
	if r, ok := respBox(tt, T("响应")); ok {
		return r.X - 8
	}
	return 0
}

// respBox finds the first node whose accessible name matches exactly.
func respBox(tt *ui.Tester, name string) (ui.Rect, bool) {
	return respBoxIn(tt, name, -1)
}

// respBoxIn finds the first match at or right of minX.
func respBoxIn(tt *ui.Tester, name string, minX float32) (ui.Rect, bool) {
	for _, ai := range tt.AccessAll() {
		if ai.Offscreen || ai.Bounds.H <= 0 {
			continue
		}
		if ai.Name == name && ai.Bounds.X >= minX {
			return ai.Bounds, true
		}
	}
	return ui.Rect{}, false
}

func collectRespGeomDiffs(t *testing.T, tt *ui.Tester, a *app, winW float32) []string {
	var diffs []string
	add := func(format string, args ...any) { diffs = append(diffs, fmt.Sprintf(format, args...)) }

	// ① 状态行的四个动作：同一行、等高 28、等距排列，且都留在面板内。
	var icons []ui.Rect
	for _, name := range []string{"复制响应正文", "查找响应", "格式化响应正文", "响应更多"} {
		if r, ok := respBox(tt, name); ok {
			icons = append(icons, r)
		} else {
			add("[状态行] 找不到 %q", name)
		}
	}
	if len(icons) == 4 {
		for i, r := range icons {
			// Height() 是内容高：请求 28 得到 30.8 的外框，与其它控件同高。
			if d := r.H - appControlFrame; d > 1 || d < -1 {
				add("[状态行] 第 %d 个动作高 %.1f，应约 %.1f", i+1, r.H, appControlFrame)
			}
			if d := r.Y - icons[0].Y; d > 0.7 || d < -0.7 {
				add("[状态行] 第 %d 个动作顶边 %.1f 与第一个 %.1f 不齐", i+1, r.Y, icons[0].Y)
			}
			if i > 0 {
				gap := r.X - (icons[i-1].X + icons[i-1].W)
				if gap < 7 || gap > 9 {
					add("[状态行] 第 %d 与第 %d 个动作间距 %.1f，应约 8（行的 Gap）", i, i+1, gap)
				}
			}
		}
	}

	// ② 分段标签与窗口标签条同一高度。
	for _, ai := range tt.AccessAll() {
		if ai.Offscreen || ai.Bounds.H <= 0 || !strings.HasPrefix(ai.Name, "响应分段：") {
			continue
		}
		if d := ai.Bounds.H - appTabFrame; d > ctrlHeightTol || d < -ctrlHeightTol {
			add("[分段] %q 高 %.1f，应约 %.1f", ai.Name, ai.Bounds.H, appTabFrame)
		}
	}

	// ③ 响应头：表头与内容列左缘对齐，键列宽等于 respKeyCol。
	a.activeTab().setRespSection(1)
	tt.Frame()
	const tol = 0.8
	left := respPaneLeft(tt)
	hName, okN := respBoxIn(tt, T("名称"), left)
	hValue, okV := respBoxIn(tt, T("值"), left)
	rKey, okK := respBoxIn(tt, "Content-Type", left)
	rVal, okRV := respBoxIn(tt, "application/json; charset=utf-8", left)
	switch {
	case !okN || !okV:
		add("[响应头] 找不到表头（名称 / 值）")
	case !okK || !okRV:
		add("[响应头] 找不到样例行（Content-Type / 其值）")
	default:
		if d := hName.X - rKey.X; d > tol || d < -tol {
			add("[响应头] 「名称」表头 X=%.1f 与行内键 X=%.1f 差 %.1f", hName.X, rKey.X, d)
		}
		if d := hValue.X - rVal.X; d > tol || d < -tol {
			add("[响应头] 「值」表头 X=%.1f 与行内值 X=%.1f 差 %.1f", hValue.X, rVal.X, d)
		}
		// 键列的请求宽是 respKeyCol，但 Width() 也按内容高语义放大 1.1，
		// 所以断言「值列紧跟在键列右侧、间距等于行的 Gap」而不是绝对宽度。
		if gap := rVal.X - (rKey.X + rKey.W); gap < 8 || gap > 16 {
			add("[响应头] 键列右缘到值列起点 %.1f，应约等于行的 Gap 12", gap)
		}
		if d := hName.W - rKey.W; d > 1.5 || d < -1.5 {
			add("[响应头] 「名称」表头宽 %.1f 与键列 %.1f 不一致", hName.W, rKey.W)
		}
	}

	// ④ Cookie：四列表头与内容对齐。
	a.activeTab().setRespSection(2)
	tt.Frame()
	left = respPaneLeft(tt)
	cName, c1 := respBoxIn(tt, T("名称"), left)
	cVal, c2 := respBoxIn(tt, T("值"), left)
	cDomain, c3 := respBoxIn(tt, T("域"), left)
	cPath, c4 := respBoxIn(tt, T("路径"), left)
	ck, c5 := respBoxIn(tt, "csrf_token", left)
	cv, c6 := respBoxIn(tt, "abc123", left)
	cc, c7 := respBoxIn(tt, "127.0.0.1", left)
	switch {
	case !c1 || !c2 || !c3 || !c4 || !c5 || !c6 || !c7:
		add("[Cookie] 表头或样例行缺失（表头 %v/%v/%v/%v，行 %v/%v/%v）", c1, c2, c3, c4, c5, c6, c7)
	default:
		for _, pair := range []struct {
			col string
			h   ui.Rect
			row ui.Rect
		}{
			{T("名称"), cName, ck}, {T("值"), cVal, cv}, {T("域"), cDomain, cc},
		} {
			if d := pair.h.X - pair.row.X; d > 3 || d < -3 {
				add("[Cookie] 列头 %q X=%.1f 与内容 X=%.1f 差 %.1f", pair.col, pair.h.X, pair.row.X, d)
			}
		}
		// 路径列头与内容都要落在删除按钮左侧，且按钮本身不能被挤出面板 ——
		// 被裁掉的节点会标记 Offscreen，所以这里不能只看可见节点。
		if xPath, okp := respBoxIn(tt, "/api", left); okp {
			if d := cPath.X - xPath.X; d > 1 || d < -1 {
				add("[Cookie] 「路径」表头 X=%.1f 与内容 X=%.1f 差 %.1f", cPath.X, xPath.X, d)
			}
		}
		xBtn, ok := respBox(tt, "删除 Cookie csrf_token")
		if ok && cPath.X+cPath.W > xBtn.X {
			add("[Cookie] 「路径」表头右缘 %.1f 压到删除按钮 %.1f", cPath.X+cPath.W, xBtn.X)
		}
		if ok && xBtn.X+xBtn.W > winW-4 {
			add("[Cookie] 删除按钮右缘 %.1f 越出面板 %.1f（列宽之和超了）", xBtn.X+xBtn.W, winW)
		}
		if !ok {
			add("[Cookie] 找不到删除按钮 —— 很可能被挤到面板外")
		}
	}

	return diffs
}

// TestResponseGeometry 校验响应区的几何契约。
func TestResponseGeometry(t *testing.T) {
	report := os.Getenv("RESP_GEOM_REPORT") != ""
	enforce := os.Getenv("RESP_GEOM_ENFORCE") != ""
	if !report && !enforce {
		t.Skip("响应区几何测试默认跳过；RESP_GEOM_REPORT=1 查看差距，RESP_GEOM_ENFORCE=1 启用门禁")
	}

	var diffs []string
	for _, size := range []struct {
		name string
		w, h int
	}{{"desktop", 1180, 800}, {"wide", 1440, 900}} {
		a, tt := respTestApp(t, 0, size.w, size.h)
		for _, d := range collectRespGeomDiffs(t, tt, a, float32(size.w)) {
			diffs = append(diffs, fmt.Sprintf("[%s] %s", size.name, d))
		}
	}
	if len(diffs) == 0 {
		return
	}
	sort.Strings(diffs)
	var b strings.Builder
	b.WriteString(fmt.Sprintf("\n响应区几何差距，共 %d 项：\n", len(diffs)))
	for _, d := range diffs {
		b.WriteString("  - " + d + "\n")
	}
	if report {
		t.Log(b.String())
		return
	}
	t.Error(b.String())
}
