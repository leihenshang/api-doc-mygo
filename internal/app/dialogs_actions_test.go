package app

import (
	"image/color"
	"math"
	"testing"

	"github.com/egoist/mygo"
	"github.com/egoist/mygo/ui"
)

// 本文件锁定「对话框两个出口都能用」与「字段同宽」——ui设计/01 §2.4、§7.1。
// 每个用例只做「打开 → 点一下 → 断言状态」，不碰业务写盘。

// TestDialogCloseCrossClosesTitledDialogs: 每个带标题栏的弹窗右上角都有 X，
// 且点它等于取消。弹窗的底栏按钮由各自的流程测试覆盖（另存为/重命名/新建文档）。
func TestDialogCloseCrossClosesTitledDialogs(t *testing.T) {
	cases := []struct {
		name   string
		open   func(a *app)
		isOpen func(a *app) bool
	}{
		{"rename", func(a *app) { a.renameOpen.Set(true); a.renameName, a.renameKind = "新名称", "req" },
			func(a *app) bool { return a.renameOpen.Get() }},
		{"new-doc", func(a *app) { a.newDocOpen.Set(true); a.newDocName = "新文档" },
			func(a *app) bool { return a.newDocOpen.Get() }},
		{"new-folder", func(a *app) { a.newFolderOpen.Set(true); a.newFolderName = "新分组" },
			func(a *app) bool { return a.newFolderOpen.Get() }},
		{"save-as", func(a *app) { a.saveAsOpen.Set(true); a.saveAsName = "副本" },
			func(a *app) bool { return a.saveAsOpen.Get() }},
		{"confirm", func(a *app) {
			a.confirmOpen.Set(true)
			a.confirmTitle, a.confirmText = "删除请求", "删除后移入回收站。"
		}, func(a *app) bool { return a.confirmOpen.Get() }},
		{"transfer", func(a *app) { a.transferOpen.Set(true); a.transferMode = transferImport },
			func(a *app) bool { return a.transferOpen.Get() }},
		{"share", func(a *app) { a.shareOpen.Set(true) },
			func(a *app) bool { return a.shareOpen.Get() }},
		{"sync", func(a *app) { a.syncOpen.Set(true) },
			func(a *app) bool { return a.syncOpen.Get() }},
		{"about", func(a *app) { a.aboutOpen.Set(true) },
			func(a *app) bool { return a.aboutOpen.Get() }},
		{"shortcuts", func(a *app) { a.shortcutsOpen.Set(true) },
			func(a *app) bool { return a.shortcutsOpen.Get() }},
		{"palette", func(a *app) { a.paletteOpen.Set(true) },
			func(a *app) bool { return a.paletteOpen.Get() }},
		{"trash", func(a *app) { a.trashOpen.Set(true) },
			func(a *app) bool { return a.trashOpen.Get() }},
		{"docgen", func(a *app) { a.docGenOpen.Set(true) },
			func(a *app) bool { return a.docGenOpen.Get() }},
		{"runner", func(a *app) { a.runnerOpen.Set(true) },
			func(a *app) bool { return a.runnerOpen.Get() }},
		{"bulk", func(a *app) { a.bulkOpen.Set(true); a.bulkTitle = "批量编辑" },
			func(a *app) bool { return a.bulkOpen.Get() }},
		{"cookie", func(a *app) { a.cookieOpen.Set(true) },
			func(a *app) bool { return a.cookieOpen.Get() }},
		{"mock-panel", func(a *app) { a.mockPanelOpen.Set(true) },
			func(a *app) bool { return a.mockPanelOpen.Get() }},
		{"sync-panel", func(a *app) { a.syncPanelOpen.Set(true) },
			func(a *app) bool { return a.syncPanelOpen.Get() }},
	}
	for _, tc := range cases {
		tc := tc
		t.Run(tc.name, func(t *testing.T) {
			a := testApp()
			a.settingsOpen.Set(false)
			tc.open(a)
			tt := ui.NewTester(a.view, 1120, 760)
			tt.Frame()
			if !tc.isOpen(a) {
				t.Fatalf("弹窗没有打开（夹具写错）")
			}
			if err := tt.Click("关闭对话框"); err != nil {
				t.Fatalf("找不到右上角关闭按钮：%v", err)
			}
			tt.Frame()
			if tc.isOpen(a) {
				t.Errorf("点了 X 之后弹窗仍然是打开的")
			}
		})
	}
}

// TestSettingsCloseCross: 设置页的 X 与底栏「完成」是两个出口，二者都能关窗。
func TestSettingsCloseCross(t *testing.T) {
	// Closing the dialog restores the appearance snapshot, which hands the
	// theme back to mygo: the real setter waits for the main loop, so the test
	// takes it over the way the other settings tests do.
	prev := setThemeSource
	setThemeSource = func(mygo.ThemeSource) {}
	t.Cleanup(func() { setThemeSource = prev })

	a := testApp()
	a.openSettings()
	tt := ui.NewTester(a.view, 1120, 760)
	tt.Frame()
	if err := tt.Click("关闭设置窗口"); err != nil {
		t.Fatalf("设置页没有关闭按钮：%v", err)
	}
	tt.Frame()
	if a.settingsOpen.Get() {
		t.Error("点了设置页的 X，窗口仍然打开")
	}
}

// TestDialogCloseCrossHasPressFeedback: X 不是一块死图——悬停底色变浅灰、
// 按下再深一档，字色也跟着加深。靠像素采样锁住，避免以后被某次
// Background(Transparent) 覆盖掉（这正是本轮之前的写法）。
func TestDialogCloseCrossHasPressFeedback(t *testing.T) {
	a := testApp()
	a.renameOpen.Set(true)
	a.renameName, a.renameKind = "获取用户列表", "req"
	tt := ui.NewTester(a.view, 1120, 760)
	tt.Frame()
	r, ok := tt.Find("关闭对话框")
	if !ok {
		t.Fatal("找不到关闭按钮")
	}
	// 采样点：按钮左缘内 3 DIP、垂直居中，避开 12 DIP 的叉形笔画。
	sx := int(math.Round(float64(r.X + 3)))
	sy := int(math.Round(float64(r.Y + r.H/2)))
	sample := func() color.RGBA {
		img := tt.Image()
		off := img.PixOffset(sx, sy)
		return color.RGBA{img.Pix[off], img.Pix[off+1], img.Pix[off+2], 255}
	}

	idle := sample()
	tt.MoveTo(ui.Point{X: r.X + r.W/2, Y: r.Y + r.H/2})
	tt.Frame()
	hover := sample()
	tt.Press(ui.Point{X: r.X + r.W/2, Y: r.Y + r.H/2}, 0)
	tt.Frame()
	press := sample()
	tt.Release(ui.Point{X: r.X + r.W/2, Y: r.Y + r.H/2})

	if idle == hover {
		t.Errorf("悬停没有反馈：底色仍是 %v", idle)
	}
	if hover == press {
		t.Errorf("按下没有更深的反馈：悬停与按下都是 %v", hover)
	}
}

// TestDialogFieldsShareOneColumn: 弹窗里所有单行控件同宽、同左边缘——
// 旧版 240/280/320 各自定宽，正是「输入框长度不一致」的来源。
func TestDialogFieldsShareOneColumn(t *testing.T) {
	cases := []struct {
		name  string
		open  func(a *app)
		names []string
	}{
		{"new-doc", func(a *app) { a.newDocOpen.Set(true); a.newDocName = "错误码" },
			[]string{"文档位置", "文档名称"}},
		{"save-as", func(a *app) { a.saveAsOpen.Set(true); a.saveAsName = "副本" },
			[]string{"目标集合", "目标分组", "另存为名称"}},
		{"transfer-import", func(a *app) {
			a.transferOpen.Set(true)
			a.transferMode, a.transferFolder = transferImport, "工具"
		}, []string{"导入目标分组", "导入格式"}},
	}
	for _, tc := range cases {
		tc := tc
		t.Run(tc.name, func(t *testing.T) {
			a := newApp([]*collection{testDiskCollection(t)})
			tc.open(a)
			tt := ui.NewTester(a.view, 1120, 760)
			tt.Frame()
			var first *struct{ x, w float32 }
			for _, name := range tc.names {
				el, ok := tt.Find(name)
				if !ok {
					t.Fatalf("字段 %q 不存在", name)
				}
				if first == nil {
					first = &struct{ x, w float32 }{el.X, el.W}
					continue
				}
				if d := el.X - first.x; d > 1 || d < -1 {
					t.Errorf("字段 %q 左边缘 %.1f，与首个字段 %.1f 不齐", name, el.X, first.x)
				}
				if d := el.W - first.w; d > 1 || d < -1 {
					t.Errorf("字段 %q 宽 %.1f，与首个字段 %.1f 不等宽", name, el.W, first.w)
				}
			}
		})
	}
}
