package app

// Regression checks for the shell sizing and icon work: narrow top bars keep
// the window buttons on screen, the env row's trash sits on the row's midline,
// dialog shells are not clamped to 560 and follow resizes, and the find field
// uses the shared control height.

import (
	"testing"

	"github.com/egoist/mygo/ui"
)

func mustAccess(t *testing.T, tt *ui.Tester, name string) ui.AccessInfo {
	t.Helper()
	ai, ok := tt.AccessNamed(name)
	if !ok {
		t.Fatalf("找不到元素 %q", name)
	}
	if ai.Offscreen || ai.Bounds.W <= 0 || ai.Bounds.H <= 0 {
		t.Fatalf("元素 %q 不可见：%+v", name, ai.Bounds)
	}
	return ai
}

func visibleDialog(t *testing.T, tt *ui.Tester) ui.Rect {
	t.Helper()
	for _, ai := range tt.AccessAll() {
		if ai.Offscreen || ai.Bounds.W <= 0 || ai.Bounds.H <= 0 || ai.Role != ui.RoleDialog {
			continue
		}
		return ai.Bounds
	}
	t.Fatal("找不到可见对话框")
	return ui.Rect{}
}

func assertWindowButtonsOnScreen(t *testing.T, tt *ui.Tester, w int, zoom float32) {
	t.Helper()
	for _, name := range []string{"最小化窗口", "最大化窗口", "关闭窗口"} {
		ai := mustAccess(t, tt, name)
		ub := ai.UnclippedBounds
		if ub.X < -0.5 || ub.X+ub.W > float32(w)+0.5 {
			t.Errorf("%s 越出窗口右缘：x=%.1f..%.1f（窗口宽 %d）", name, ub.X, ub.X+ub.W, w)
		}
		if ub.W < 30*zoom-1 {
			t.Errorf("%s 宽 %.1f，小于设计 %.1f", name, ub.W, 30*zoom)
		}
		if ai.Bounds.W < ub.W-1 {
			t.Errorf("%s 被窗口裁切：可见宽 %.1f < 原宽 %.1f", name, ai.Bounds.W, ub.W)
		}
		if ub.Y < -0.5 || ub.Y+ub.H > appToolbarHeight*zoom+0.5 {
			t.Errorf("%s 不在顶栏内：y=%.1f..%.1f（顶栏高 %.1f）", name, ub.Y, ub.Y+ub.H, appToolbarHeight*zoom)
		}
	}
	for _, name := range []string{"切换集合", "环境设置", "打开命令面板"} {
		mustAccess(t, tt, name)
	}
}

func TestNarrowTopbarWindowButtonsStayOnScreen(t *testing.T) {
	for _, size := range []struct {
		name string
		w, h int
	}{{"800", 800, 520}, {"900", 900, 520}, {"990", 990, 520}, {"1000", 1000, 520}} {
		t.Run(size.name, func(t *testing.T) {
			a := testApp()
			tt := ui.NewTester(a.view, float32(size.w), float32(size.h))
			tt.Frame()
			assertWindowButtonsOnScreen(t, tt, size.w, a.zoom)
			assertTesterClean(t, tt)
		})
	}

	t.Run("long collection and env names", func(t *testing.T) {
		a := testApp()
		col := a.collections[0]
		col.Name = "这是一个非常非常长的集合名称用于测试显示"
		envName := "env-with-a-rather-long-name"
		col.Envs[envName] = &environment{Name: envName}
		col.EnvOrder = append(col.EnvOrder, envName)
		a.setEnvSelected(col, envName)
		tt := ui.NewTester(a.view, 800, 520)
		tt.Frame()
		assertWindowButtonsOnScreen(t, tt, 800, a.zoom)
	})

	t.Run("wide sidebar", func(t *testing.T) {
		a := testApp()
		a.sidebarWidthSignal().Set(360)
		tt := ui.NewTester(a.view, 1000, 520)
		tt.Frame()
		assertWindowButtonsOnScreen(t, tt, 1000, a.zoom)
	})

	t.Run("window resize follows", func(t *testing.T) {
		a := testApp()
		tt := ui.NewTester(a.view, 1440, 900)
		tt.Frame()
		if _, ok := tt.AccessNamed("api-doc-mygo"); !ok {
			t.Fatal("宽窗顶栏应显示产品名")
		}
		tt.Resize(800, 520)
		tt.Frame()
		assertWindowButtonsOnScreen(t, tt, 800, a.zoom)
		tt.Resize(1440, 900)
		tt.Frame()
		assertWindowButtonsOnScreen(t, tt, 1440, a.zoom)
		if _, ok := tt.AccessNamed("api-doc-mygo"); !ok {
			t.Error("放大回宽窗后产品名没有恢复显示")
		}
		assertTesterClean(t, tt)
	})

	t.Run("default chip labels keep their full width", func(t *testing.T) {
		for _, zoom := range []float32{1.1, 1.25} {
			wide := testApp()
			wide.zoom = zoom
			ttw := ui.NewTester(wide.view, 1440, 900)
			ttw.Frame()
			narrow := testApp()
			narrow.zoom = zoom
			ttn := ui.NewTester(narrow.view, 800, 520)
			ttn.Frame()
			for _, name := range []string{"切换集合", "环境设置"} {
				w := mustAccess(t, ttw, name).Bounds.W
				n := mustAccess(t, ttn, name).Bounds.W
				if n < w-1 {
					t.Errorf("zoom %.2f 下 800 窗口的 %q 被压缩：%.1f < 1440 的 %.1f（默认名会被省略）", zoom, name, n, w)
				}
			}
			assertWindowButtonsOnScreen(t, ttn, 800, zoom)
		}
	})

	t.Run("150% zoom on the minimum window", func(t *testing.T) {
		a := testApp()
		a.zoom = 1.5
		tt := ui.NewTester(a.view, 800, 520)
		tt.Frame()
		assertWindowButtonsOnScreen(t, tt, 800, a.zoom)
		assertTesterClean(t, tt)
	})

	// Growing the window must not first shrink the default chip labels: the
	// brand mark returning at 150% zoom has to arrive with enough budget for
	// them, or the labels briefly ellipsize before recovering.
	t.Run("150% zoom default chips do not shrink while widening", func(t *testing.T) {
		var prev float32
		for i, w := range []int{800, 860, 885, 950, 960} {
			a := testApp()
			a.zoom = 1.5
			tt := ui.NewTester(a.view, float32(w), 520)
			tt.Frame()
			chip := mustAccess(t, tt, "切换集合")
			if i > 0 && chip.Bounds.W < prev-0.5 {
				t.Errorf("窗口从上一档加宽到 %d 时「切换集合」胶囊反而变窄：%.1f < %.1f", w, chip.Bounds.W, prev)
			}
			prev = chip.Bounds.W
			assertWindowButtonsOnScreen(t, tt, w, a.zoom)
		}
	})
}

func TestEnvDeleteButtonCenteredWithRow(t *testing.T) {
	for _, size := range []struct {
		name string
		w, h int
	}{{"compact", 800, 520}, {"wide", 1440, 900}} {
		t.Run(size.name, func(t *testing.T) {
			a := envUITestApp()
			tt := ui.NewTester(a.view, float32(size.w), float32(size.h))
			tt.Frame()
			row := mustAccess(t, tt, "环境：dev")
			del := mustAccess(t, tt, "删除环境 dev")
			rowMid := row.Bounds.Y + row.Bounds.H/2
			delMid := del.Bounds.Y + del.Bounds.H/2
			if d := delMid - rowMid; d > 1 || d < -1 {
				t.Errorf("删除按钮中心 %.1f 未与行中心 %.1f 对齐（差 %.1f DIP）", delMid, rowMid, d)
			}
			box := envDeleteBox * a.zoom
			if del.Bounds.W < box-0.5 || del.Bounds.H < box-0.5 {
				t.Errorf("删除按钮 %.1fx%.1f 小于设计 %.1fx%.1f", del.Bounds.W, del.Bounds.H, box, box)
			}
		})
	}
}

func openHistoryWithActions() *app {
	a := testApp()
	a.history = goldenHistory()
	a.history[0].ReqID = "req-1"
	a.historyOpen.Set(true)
	// Keep the batch row (the one with 定位原请求) selected regardless of the
	// default newest-first order.
	a.historySelectedKey = historyRowKey(a.history[0])
	return a
}

func assertHistoryActionsInside(t *testing.T, tt *ui.Tester, zoom float32, winW, winH int) {
	t.Helper()
	dialog := visibleDialog(t, tt)
	for _, name := range []string{"定位原请求", "对比上一条响应", "从历史回到请求"} {
		ai := mustAccess(t, tt, name)
		ub := ai.UnclippedBounds
		if ub.X+ub.W > dialog.X+dialog.W+1 {
			t.Errorf("%s 越出对话框右缘：右缘 %.1f > %.1f", name, ub.X+ub.W, dialog.X+dialog.W)
		}
		if ub.Y+ub.H > dialog.Y+dialog.H+1 {
			t.Errorf("%s 越出对话框底缘：底边 %.1f > %.1f", name, ub.Y+ub.H, dialog.Y+dialog.H)
		}
		if ub.X+ub.W > float32(winW)+1 || ub.Y+ub.H > float32(winH)+1 {
			t.Errorf("%s 越出窗口 %dx%d", name, winW, winH)
		}
	}
	_ = zoom
}

func TestDialogShellsKeepDesignWidthAndClampToWindow(t *testing.T) {
	// History: a 960-wide design that stays 960 at wide windows and fits
	// inside the 800 window; its detail actions stay inside the card.
	a := openHistoryWithActions()
	tt := ui.NewTester(a.view, 1440, 900)
	tt.Frame()
	wide := visibleDialog(t, tt)
	if wide.W < 1000 {
		t.Errorf("历史弹窗在 1440 宽窗仍被夹窄：宽 %.1f", wide.W)
	}
	assertHistoryActionsInside(t, tt, a.zoom, 1440, 900)

	tt.Resize(800, 520)
	tt.Frame()
	compact := visibleDialog(t, tt)
	if compact.W > 800 || compact.X < 0 || compact.Y+compact.H > 520.5 {
		t.Errorf("历史弹窗缩到 800x520 后越出窗口：%+v", compact)
	}
	for _, ai := range tt.AccessAll() {
		if ai.Role == ui.RoleDialog && !ai.Offscreen && ai.Bounds.W > 0 {
			if ub := ai.UnclippedBounds; ub.H > 520.5 || ub.W > 800.5 {
				t.Errorf("历史弹窗未裁切高度仍为 %.1fx%.1f，超过窗口 800x520", ub.W, ub.H)
			}
			break
		}
	}
	assertHistoryActionsInside(t, tt, a.zoom, 800, 520)

	tt.Resize(1440, 900)
	tt.Frame()
	if got := visibleDialog(t, tt); got.W < 1000 {
		t.Errorf("放大回 1440 后历史弹窗宽只 %.1f", got.W)
	}
	assertHistoryActionsInside(t, tt, a.zoom, 1440, 900)

	// Large UI zoom on the minimum window: the three actions wrap inside the
	// card rather than spilling past its right edge.
	for _, zoom := range []float32{1.25, 1.5} {
		a = openHistoryWithActions()
		a.zoom = zoom
		tt = ui.NewTester(a.view, 800, 520)
		tt.Frame()
		assertHistoryActionsInside(t, tt, zoom, 800, 520)
	}

	// appModalAtCloseT (import/export dialog): 720 design, not capped at 560.
	a = testApp()
	a.transferOpen.Set(true)
	tt = ui.NewTester(a.view, 1440, 900)
	tt.Frame()
	if d := visibleDialog(t, tt); d.W < 750 {
		t.Errorf("导入导出弹窗在 1440 宽窗仍被夹窄：宽 %.1f", d.W)
	}
	a = testApp()
	a.transferOpen.Set(true)
	tt = ui.NewTester(a.view, 800, 520)
	tt.Frame()
	if d := visibleDialog(t, tt); d.W > 800 || d.X < 0 {
		t.Errorf("导入导出弹窗在 800 宽窗越界：%+v", d)
	}

	// mcpModal: 900 design.
	a = testApp()
	a.panelOpen.Set(true)
	a.panel = "mcp"
	tt = ui.NewTester(a.view, 1440, 900)
	tt.Frame()
	if d := visibleDialog(t, tt); d.W < 950 {
		t.Errorf("MCP 面板在 1440 宽窗仍被夹窄：宽 %.1f", d.W)
	}
	a = testApp()
	a.panelOpen.Set(true)
	a.panel = "mcp"
	tt = ui.NewTester(a.view, 800, 520)
	tt.Frame()
	if d := visibleDialog(t, tt); d.W > 800 || d.X < 0 {
		t.Errorf("MCP 面板在 800 宽窗越界：%+v", d)
	}

	// Runner: shrinking the window with the dialog open must shrink its table
	// and keep 关闭 Runner inside the resized card.
	a = testApp()
	a.runnerOpen.Set(true)
	tt = ui.NewTester(a.view, 1440, 900)
	tt.Frame()
	tt.Resize(800, 520)
	tt.Frame()
	runnerDialog := visibleDialog(t, tt)
	closeBtn := mustAccess(t, tt, "关闭 Runner")
	if ub := closeBtn.UnclippedBounds; ub.Y+ub.H > runnerDialog.Y+runnerDialog.H+1 || ub.Y+ub.H > 520.5 {
		t.Errorf("Runner 缩到 800x520 后「关闭 Runner」掉出卡片或窗口：底边 %.1f，卡片底 %.1f", ub.Y+ub.H, runnerDialog.Y+runnerDialog.H)
	}
}

func TestFindFieldUsesControlHeight(t *testing.T) {
	a := testApp()
	a.openRequest(a.collections[0].Folders[0].Requests[1])
	if tb := a.activeTab(); tb != nil {
		tb.Res = goldenResult()
	}
	a.setFindOpen(true)
	a.setFindText("code")
	tt := ui.NewTester(a.view, 1440, 900)
	tt.Frame()
	in := mustAccess(t, tt, "查找内容")
	closeBtn := mustAccess(t, tt, "关闭查找")
	if want := appControlHeight * a.zoom; in.Bounds.H < want-1 || in.Bounds.H > want+1 {
		t.Errorf("查找输入框高 %.1f，应约 %.1f（统一单行控件高度）", in.Bounds.H, want)
	}
	inMid := in.Bounds.Y + in.Bounds.H/2
	btnMid := closeBtn.Bounds.Y + closeBtn.Bounds.H/2
	if d := inMid - btnMid; d > 1 || d < -1 {
		t.Errorf("查找输入框中心 %.1f 与关闭按钮中心 %.1f 未对齐", inMid, btnMid)
	}
}

func TestMockSettingsFooterStaysInsideDialog(t *testing.T) {
	assertFooter := func(t *testing.T, tt *ui.Tester) {
		t.Helper()
		dialog := visibleDialog(t, tt)
		for _, name := range []string{"打开 Mock 服务面板", "关闭集合 Mock 设置"} {
			btn := mustAccess(t, tt, name)
			if btn.Bounds.Y+btn.Bounds.H > dialog.Y+dialog.H+1 {
				t.Errorf("%s 底边 %.1f 超出卡片底边 %.1f", name, btn.Bounds.Y+btn.Bounds.H, dialog.Y+dialog.H)
			}
			if btn.Bounds.X+btn.Bounds.W > dialog.X+dialog.W+1 {
				t.Errorf("%s 右缘 %.1f 超出卡片右缘 %.1f", name, btn.Bounds.X+btn.Bounds.W, dialog.X+dialog.W)
			}
		}
	}
	for _, size := range []struct {
		name string
		w, h int
	}{{"compact", 800, 520}, {"wide", 1440, 900}} {
		t.Run(size.name, func(t *testing.T) {
			a := testApp()
			a.openMockSettings(a.collections[0])
			tt := ui.NewTester(a.view, float32(size.w), float32(size.h))
			tt.Frame()
			assertFooter(t, tt)
		})
	}
	t.Run("resize", func(t *testing.T) {
		a := testApp()
		a.openMockSettings(a.collections[0])
		tt := ui.NewTester(a.view, 1440, 900)
		tt.Frame()
		assertFooter(t, tt)
		tt.Resize(800, 520)
		tt.Frame()
		assertFooter(t, tt)
	})
}

func TestSettingsAppearanceFitsAtLargeZoom(t *testing.T) {
	for _, zoom := range []float32{1.1, 1.25, 1.5} {
		a := testApp()
		a.zoom = zoom
		a.openSettings()
		tt := ui.NewTester(a.view, 800, 520)
		tt.Frame()
		dialog := visibleDialog(t, tt)
		for _, name := range []string{"跟随系统", "浅色", "深色"} {
			ai := mustAccess(t, tt, name)
			if ai.Bounds.X+ai.Bounds.W > dialog.X+dialog.W+1 {
				t.Errorf("zoom %.2f 外观分段 %q 越出对话框：右缘 %.1f > %.1f", zoom, name, ai.Bounds.X+ai.Bounds.W, dialog.X+dialog.W)
			}
			// The three equal segments hold 89 layout DIP when the full-width
			// track fits; a truncated track fails back towards the old 60.
			if w := ai.Bounds.W / zoom; w < 82 {
				t.Errorf("zoom %.2f 外观分段 %q 宽只有 %.1f 布局 DIP（<82），文字会被截断", zoom, name, w)
			}
		}
	}
}
