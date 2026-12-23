package app

import (
	"fmt"
	"os"
	"path/filepath"
	"runtime"
	"testing"

	"github.com/egoist/mygo/ui"
)

// 设置页四个分区的像素基线，补足 TestGoldenScreens 里只有一个 "settings"
// 场景（默认外观页）的盲区：其余三个分区从未被截图锁定，间距/裁剪/边框
// 退化不会被现有基线发现。MCP 与同步已不在设置窗内：前者在状态栏面板，
// 后者在集合概览的「同步设置」。
//
// 三模式：
//   SETTINGS_GOLDEN_UPDATE=1 go test ./internal/app -run TestSettingsSectionGolden
//       # 生成 16 张基线（4 分区 × 2 尺寸 × 明暗双主题）
//   SETTINGS_GOLDEN=1 go test ./internal/app -run TestSettingsSectionGolden
//       # 校验基线（实现落地后、CI 用）
//   默认跳过，不阻塞日常 go test
//
// 重要：首次生成基线前必须先让 SETTINGS_SPEC_ENFORCE=1 与
// SETTINGS_GEOMETRY_ENFORCE=1 全绿，否则会把错误布局锁进基线。现有
// golden_test.go 的注释也警告了这一点——基线只能防未来漂移，不能证明
// 当前实现符合设计。

var settingsGoldenSections = []struct {
	idx  int
	name string
}{
	{0, "appearance"},
	{1, "network"},
	{2, "local"},
	{3, "about"},
}

func TestSettingsSectionGolden(t *testing.T) {
	update := os.Getenv("SETTINGS_GOLDEN_UPDATE") != ""
	verify := os.Getenv("SETTINGS_GOLDEN") != ""
	if !update && !verify {
		t.Skip("设置页分区基线默认跳过；用 SETTINGS_GOLDEN_UPDATE=1 生成、SETTINGS_GOLDEN=1 校验")
	}
	if update && verify {
		t.Fatal("SETTINGS_GOLDEN_UPDATE 与 SETTINGS_GOLDEN 不能同时设置")
	}

	dir := filepath.Join("..", "..", "testdata", "golden")
	if update {
		if err := os.MkdirAll(dir, 0o755); err != nil {
			t.Fatal(err)
		}
	}

	for _, sec := range settingsGoldenSections {
		for _, size := range goldenSizes { // 复用 golden_test.go 的 800×520 / 1440×900
			for _, dark := range []bool{false, true} {
				sec, size, dark := sec, size, dark
				theme := "light"
				if dark {
					theme = "dark"
				}
				name := fmt.Sprintf("settings-%s-%s-%s", sec.name, size.name, theme)
				t.Run(name, func(t *testing.T) {
					a := testApp()
					a.settingsOpen.Set(true)
					a.setSettingsSection(sec.idx)
					tt := ui.NewTesterWith(a.view, float32(size.w), float32(size.h), ui.TesterOptions{Dark: dark})
					img := tt.Image()
					if img == nil {
						t.Fatal("no frame drawn")
					}
					if b := img.Bounds(); b.Dx() != size.w || b.Dy() != size.h {
						t.Fatalf("drew %dx%d, want %dx%d", b.Dx(), b.Dy(), size.w, size.h)
					}
					path := filepath.Join(dir, name+".png")
					if update {
						if err := writePNG(path, img); err != nil {
							t.Fatal(err)
						}
						return
					}
					want, err := readPNG(path)
					if err != nil {
						t.Fatalf("baseline missing (%v); run SETTINGS_GOLDEN_UPDATE=1 go test ./internal/app -run TestSettingsSectionGolden first", err)
					}
					if err := comparePNG(want, img, goldenToleranceFor(runtime.GOOS)); err != nil {
						t.Errorf("%s: %v", name, err)
					}
				})
			}
		}
	}
}
