package app

import (
	"image/color"
	"math"
	"testing"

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
		{"rename", func(a *app) { a.renameOpen, a.renameName, a.renameKind = true, "新名称", "req" },
			func(a *app) bool { return a.renameOpen }},
		{"new-doc", func(a *app) { a.newDocOpen, a.newDocName = true, "新文档" },
			func(a *app) bool { return a.newDocOpen }},
		{"new-folder", func(a *app) { a.newFolderOpen, a.newFolderName = true, "新分组" },
			func(a *app) bool { return a.newFolderOpen }},
		{"save-as", func(a *app) { a.saveAsOpen, a.saveAsName = true, "副本" },
			func(a *app) bool { return a.saveAsOpen }},
		{"confirm", func(a *app) {
			a.confirmOpen, a.confirmTitle, a.confirmText = true, "删除请求", "删除后移入回收站。"
		}, func(a *app) bool { return a.confirmOpen }},
		{"transfer", func(a *app) { a.transferOpen, a.transferMode = true, transferImport },
			func(a *app) bool { return a.transferOpen }},
		{"share", func(a *app) { a.shareOpen = true },
			func(a *app) bool { return a.shareOpen }},
		{"sync", func(a *app) { a.syncOpen = true },
			func(a *app) bool { return a.syncOpen }},
		{"find", func(a *app) { a.findOpen, a.findText = true, "code" },
			func(a *app) bool { return a.findOpen }},
		{"about", func(a *app) { a.aboutOpen = true },
			func(a *app) bool { return a.aboutOpen }},
		{"shortcuts", func(a *app) { a.shortcutsOpen = true },
			func(a *app) bool { return a.shortcutsOpen }},
		{"palette", func(a *app) { a.paletteOpen = true },
			func(a *app) bool { return a.paletteOpen }},
		{"trash", func(a *app) { a.trashOpen = true },
			func(a *app) bool { return a.trashOpen }},
		{"docgen", func(a *app) { a.docGenOpen = true },
			func(a *app) bool { return a.docGenOpen }},
		{"runner", func(a *app) { a.runnerOpen = true },
			func(a *app) bool { return a.runnerOpen }},
		{"bulk", func(a *app) { a.bulkOpen, a.bulkTitle = true, "批量编辑" },
			func(a *app) bool { return a.bulkOpen }},
		{"cookie", func(a *app) { a.cookieOpen = true },
			func(a *app) bool { return a.cookieOpen }},
		{"fieldmap", func(a *app) { a.fieldMapOpen = true },
			func(a *app) bool { return a.fieldMapOpen }},
		{"mock-panel", func(a *app) { a.mockPanelOpen = true },
			func(a *app) bool { return a.mockPanelOpen }},
		{"sync-panel", func(a *app) { a.syncPanelOpen = true },
			func(a *app) bool { return a.syncPanelOpen }},
	}
	for _, tc := range cases {
		tc := tc
		t.Run(tc.name, func(t *testing.T) {
			a := testApp()
			a.settingsOpen = false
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
	a := testApp()
	a.settingsOpen = true
	tt := ui.NewTester(a.view, 1120, 760)
	tt.Frame()
	if err := tt.Click("关闭设置窗口"); err != nil {
		t.Fatalf("设置页没有关闭按钮：%v", err)
	}
	tt.Frame()
	if a.settingsOpen {
		t.Error("点了设置页的 X，窗口仍然打开")
	}
}

// TestDialogCloseCrossHasPressFeedback: X 不是一块死图——悬停底色变浅灰、
// 按下再深一档，字色也跟着加深。靠像素采样锁住，避免以后被某次
// Background(Transparent) 覆盖掉（这正是本轮之前的写法）。
func TestDialogCloseCrossHasPressFeedback(t *testing.T) {
	a := testApp()
	a.renameOpen, a.renameName, a.renameKind = true, "获取用户列表", "req"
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
	tt.Move(r.X+r.W/2, r.Y+r.H/2)
	tt.Frame()
	hover := sample()
	tt.Press(r.X+r.W/2, r.Y+r.H/2)
	tt.Frame()
	press := sample()
	tt.Release(r.X+r.W/2, r.Y+r.H/2)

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
		{"new-doc", func(a *app) { a.newDocOpen, a.newDocName = true, "错误码" },
			[]string{"文档位置", "文档名称"}},
		{"save-as", func(a *app) { a.saveAsOpen, a.saveAsName = true, "副本" },
			[]string{"目标集合", "目标分组", "另存为名称"}},
		{"transfer-import", func(a *app) {
			a.transferOpen, a.transferMode, a.transferFolder = true, transferImport, "工具"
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
