package app

import (
	"fmt"
	"os"
	"path/filepath"
	"sort"
	"strings"
	"testing"

	"github.com/egoist/mygo/ui"
)

// 一键验收：把 P0（字段契约）、P1（几何契约）、P2（视觉契约：底色/白底/换行）
// 的差距汇总成一份报告，实现方改完后只需一个开关就能拿到"还差什么"的完整清单。
//
//	SETTINGS_ACCEPT=1 go test ./internal/app -run TestSettingsAcceptance -count=1 -v
//
// 像素基线不在此处校验（它需要人工确认过首版基线才有意义），由
// SETTINGS_GOLDEN=1 单独跑；本测试只在基线缺失时给出提示。
func TestSettingsAcceptance(t *testing.T) {
	if os.Getenv("SETTINGS_ACCEPT") == "" {
		t.Skip("一键验收默认跳过；用 SETTINGS_ACCEPT=1 go test ./internal/app -run TestSettingsAcceptance -v 启用")
	}

	var diffs []string

	// P0：字段语义契约（六区必现字段 + 删除项不复活）。
	{
		a := testApp()
		tt := ui.NewTester(a.view, 1120, 760)
		if err := tt.Click("设置"); err != nil {
			t.Fatalf("open settings: %v", err)
		}
		tt.Frame()
		for _, d := range collectSettingsSpecDiffs(tt) {
			diffs = append(diffs, "[语义] "+d)
		}
	}

	// P1：几何契约，两种桌面尺寸（小窗与双语由 verify-settings.sh 单独覆盖）。
	for _, size := range []struct {
		name string
		w, h int
	}{
		{"desktop", 1120, 760},
		{"wide", 1440, 900},
	} {
		a := testApp()
		tt := ui.NewTester(a.view, float32(size.w), float32(size.h))
		if err := tt.Click("设置"); err != nil {
			t.Fatalf("open settings at %s: %v", size.name, err)
		}
		tt.Frame()
		for _, d := range collectSettingsGeometryDiffs(tt, size.w, size.h) {
			diffs = append(diffs, fmt.Sprintf("[几何/%s] %s", size.name, d))
		}
	}

	// P2：视觉契约（底色/白底/换行），两种桌面尺寸。
	// 用独立 tester：collectSettingsVisualDiffs 会切分区并采样像素，需从干净状态开始。
	for _, size := range []struct {
		name string
		w, h int
	}{
		{"desktop", 1120, 760},
		{"wide", 1440, 900},
	} {
		a := testApp()
		tt := ui.NewTester(a.view, float32(size.w), float32(size.h))
		if err := tt.Click("设置"); err != nil {
			t.Fatalf("open settings at %s: %v", size.name, err)
		}
		tt.Frame()
		for _, d := range collectSettingsVisualDiffs(tt, size.w, size.h) {
			diffs = append(diffs, fmt.Sprintf("[视觉/%s] %s", size.name, d))
		}
	}

	// 像素基线存在性：缺失不算失败（首版需要人工确认），但明确提示下一步。
	probe := filepath.Join("..", "..", "testdata", "golden", "settings-appearance-compact-light.png")
	if _, err := os.Stat(probe); err != nil {
		t.Log("提示：像素基线尚未生成。先确认语义/几何全绿，再运行 " +
			"SETTINGS_GOLDEN_UPDATE=1 go test ./internal/app -run TestSettingsSectionGolden，人工看过 PNG 后提交。")
	}

	if len(diffs) == 0 {
		t.Log("设置页验收通过：字段契约、几何契约、视觉契约均无差距。")
		return
	}
	sort.Strings(diffs)
	var b strings.Builder
	b.WriteString(fmt.Sprintf("\n设置页验收未通过，共 %d 项差距：\n", len(diffs)))
	for _, d := range diffs {
		b.WriteString("  - " + d + "\n")
	}
	t.Error(b.String())
}
