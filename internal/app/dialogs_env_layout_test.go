package app

// 环境变量弹窗的尺寸回归：弹窗要真的画到设计宽 900，否则右侧变量表分不到
// 宽度，「变量名」被压窄、「值」只剩一条缝。

import (
	"testing"

	"github.com/egoist/mygo/ui"
)

// envAccessNamed 按无障碍名字找一个有尺寸的元素，测试用它的 Bounds 量尺寸。
func envAccessNamed(tt *ui.Tester, role ui.AccessRole, name string) (ui.AccessInfo, bool) {
	for _, ai := range tt.AccessAll() {
		if ai.Offscreen || ai.Bounds.H <= 0 || ai.Bounds.W <= 0 {
			continue
		}
		if ai.Role == role && ai.Name == name {
			return ai, true
		}
	}
	return ui.AccessInfo{}, false
}

// TestEnvDialogWidthIsNotClamped 三档窗口下弹窗都要有设计的宽度：宽窗保持设计
// 列宽，最小窗口把左栏和变量名列收窄，值列仍要有十个字符以上的宽度 —— 用户
// 的截图正是这种窄窗，值列挤成几像素时整张表看不出能编辑。
func TestEnvDialogWidthIsNotClamped(t *testing.T) {
	for _, tc := range []struct {
		name      string
		w, h      int
		wantName  float32 // 变量名输入框的设计宽（布局单位），窄窗会收窄
		minValueW float32 // 值输入框至少这么宽
	}{
		{name: "min-window", w: 800, h: 520, wantName: envColCompact, minValueW: 110},
		{name: "desktop", w: 1180, h: 800, wantName: envColName, minValueW: 200},
		{name: "wide", w: 1440, h: 900, wantName: envColName, minValueW: 200},
	} {
		t.Run(tc.name, func(t *testing.T) {
			a := envUITestApp()
			tt := ui.NewTester(a.view, float32(tc.w), float32(tc.h))
			tt.Frame()

			// 标题是撑满内容区的单行文本，用它的宽度量弹窗的内容宽。
			title, ok := envAccessNamed(tt, ui.RoleText, "环境变量")
			if !ok {
				t.Fatalf("找不到「环境变量」标题")
			}
			wantContent := min(envDesignWidth, float32(tc.w)/a.zoom-32) * a.zoom
			// 标题自己留了两侧 18 的 padding 和一个关闭叉，差 100 以内算贴合。
			if title.Bounds.W < wantContent-100 {
				t.Errorf("弹窗内容宽 %.1f DIP，应约 %.1f（弹窗被 max width 夹住了？）", title.Bounds.W, wantContent)
			}

			// 变量名有设计的宽（窄窗按收窄后的宽），值列拿到剩余宽度。
			name, ok := envAccessNamed(tt, ui.RoleTextField, "环境变量名 1")
			if !ok {
				t.Fatalf("找不到「环境变量名 1」输入框")
			}
			// 变量名要正好落在声称的那一档：窄窗用收窄后的 140，宽窗用设计的
			// 180。只判下限的话，窄窗没切档（180 ≥ 140 也「通过」）这个测试就
			// 反向漏掉了它自己存在的理由。
			if want := tc.wantName * a.zoom; name.Bounds.W < want-2 || name.Bounds.W > want+2 {
				t.Errorf("变量名输入框宽 %.1f DIP，应约 %.1f（窄窗 %v 布局单位）", name.Bounds.W, want, tc.wantName)
			}
			// 变量名最窄也要有 140 布局单位，值列最窄要有 110 DIP。
			if name.Bounds.W < envColCompact*a.zoom-2 {
				t.Errorf("变量名输入框宽 %.1f DIP，不到 %.1f", name.Bounds.W, envColCompact*a.zoom)
			}
			val, ok := envAccessNamed(tt, ui.RoleTextField, "环境变量值 1")
			if !ok {
				t.Fatalf("找不到「环境变量值 1」输入框")
			}
			if val.Bounds.W < tc.minValueW {
				t.Errorf("值输入框宽 %.1f DIP，应至少 %.1f（被挤扁了）", val.Bounds.W, tc.minValueW)
			}

			// 表头「值」要看得见，并且对着值列。
			head, ok := envAccessNamed(tt, ui.RoleText, "值")
			if !ok || head.Bounds.W < 10 {
				t.Errorf("表头「值」没画出来：%+v", head.Bounds)
			} else if d := head.Bounds.X - val.Bounds.X; d < -1 || d > 1 {
				t.Errorf("表头「值」左边缘 %.1f 与值输入框 %.1f 没对齐", head.Bounds.X, val.Bounds.X)
			}

			// 谁都不能跑到窗口外面去：表格收窄之后也不能被裁切。
			for _, ai := range tt.AccessAll() {
				if ai.Offscreen || ai.Bounds.H <= 0 {
					continue
				}
				if ai.Bounds.X+ai.Bounds.W > float32(tc.w)+1 || ai.Bounds.Y+ai.Bounds.H > float32(tc.h)+1 {
					t.Errorf("%q 超出窗口：right=%.1f bottom=%.1f（窗口 %dx%d）",
						ai.Name, ai.Bounds.X+ai.Bounds.W, ai.Bounds.Y+ai.Bounds.H, tc.w, tc.h)
					break
				}
			}
			// 每行的删除叉是表格最右边的固定列，它被裁掉就说明行溢出了表格框。
			if del, ok := envAccessNamed(tt, ui.RoleButton, "删除环境变量 1"); !ok {
				t.Errorf("变量行的删除按钮没画出来")
			} else if del.Bounds.X+del.Bounds.W > val.Bounds.X+val.Bounds.W+200 {
				t.Errorf("变量行最右边的按钮跑到 %0.1f，表格被撑破了", del.Bounds.X+del.Bounds.W)
			}
			assertTesterClean(t, tt)
		})
	}
}

// envAssertTier 校验当前这一帧落在哪一档：变量名输入框该多宽、值列至少多宽，
// 以及没有任何元素跑到窗口外面。
func envAssertTier(t *testing.T, tt *ui.Tester, a *app, w, h int, wantName, minValueW float32) {
	t.Helper()
	name, ok := envAccessNamed(tt, ui.RoleTextField, "环境变量名 1")
	if !ok {
		t.Fatalf("%dx%d：找不到变量名输入框", w, h)
	}
	if want := wantName * a.zoom; name.Bounds.W < want-2 || name.Bounds.W > want+2 {
		t.Errorf("%dx%d：变量名输入框宽 %.1f DIP，应约 %.1f", w, h, name.Bounds.W, want)
	}
	val, ok := envAccessNamed(tt, ui.RoleTextField, "环境变量值 1")
	if !ok {
		t.Fatalf("%dx%d：找不到值输入框", w, h)
	}
	if val.Bounds.W < minValueW {
		t.Errorf("%dx%d：值输入框宽 %.1f DIP，应至少 %.1f", w, h, val.Bounds.W, minValueW)
	}
	for _, ai := range tt.AccessAll() {
		if ai.Offscreen || ai.Bounds.H <= 0 {
			continue
		}
		if ai.Bounds.X+ai.Bounds.W > float32(w)+1 || ai.Bounds.Y+ai.Bounds.H > float32(h)+1 {
			t.Errorf("%dx%d：%q 越界，right=%.1f bottom=%.1f",
				w, h, ai.Name, ai.Bounds.X+ai.Bounds.W, ai.Bounds.Y+ai.Bounds.H)
			break
		}
	}
}

// TestEnvDialogFollowsResize 弹窗开着改窗口大小：面板宽、正文高和列宽都要跟着
// 重算。它们是构建时读一次的尺寸，所以 1440 打开再缩到 800 时表格会被顶出窗口、
// 底栏的「保存」落到屏幕外，点都点不到。
func TestEnvDialogFollowsResize(t *testing.T) {
	a := envUITestApp()
	tt := ui.NewTester(a.view, 1440, 900)
	tt.Frame()
	envAssertTier(t, tt, a, 1440, 900, envColName, 200)

	tt.Resize(800, 520)
	tt.Frame()
	envAssertTier(t, tt, a, 800, 520, envColCompact, 110)
	// 底栏的「保存」得还在屏幕里、真的收得到点击。
	if err := tt.Click("保存"); err != nil {
		t.Errorf("缩到 800x520 之后底栏「保存」点不到：%v", err)
	}

	// 再放大回去，列宽要回到设计的那一档。
	tt.Resize(1440, 900)
	tt.Frame()
	envAssertTier(t, tt, a, 1440, 900, envColName, 200)
	assertTesterClean(t, tt)
}
