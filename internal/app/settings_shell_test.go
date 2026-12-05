package app

import (
	"strings"
	"testing"

	"github.com/egoist/mygo/ui"
)

func TestSettingsSectionsSwitch(t *testing.T) {
	a := testApp()
	tt := ui.NewTester(a.view, 1120, 760)
	if err := tt.Click("设置"); err != nil {
		t.Fatal(err)
	}
	for _, section := range []struct {
		label string
		want  string
	}{
		{"设置分区：网络", "代理"},
		{"设置分区：本地", "关闭自动保存"},
		{"设置分区：关于", "api-doc-mygo"},
	} {
		if err := tt.Click(section.label); err != nil {
			t.Fatalf("click %s: %v", section.label, err)
		}
		tt.Frame()
		if !tt.HasText(section.want) {
			t.Errorf("%s does not show %q: %q", section.label, section.want, tt.Texts())
		}
	}
}

func TestSettingsSectionsWithoutSyncPage(t *testing.T) {
	a := testApp()
	tt := ui.NewTester(a.view, 1120, 760)
	if err := tt.Click("设置"); err != nil {
		t.Fatal(err)
	}
	// 同步不再有全局页：它属于每个集合（底栏总览 + 集合概览的「同步设置」）。
	for _, label := range []string{"外观", "网络", "本地", "关于"} {
		if _, ok := tt.Find("设置分区：" + label); !ok {
			t.Errorf("settings section %s missing", label)
		}
	}
	if _, ok := tt.Find("设置分区：同步"); ok {
		t.Error("全局设置里不该再有同步分区")
	}
	if err := tt.Click("设置分区：本地"); err != nil {
		t.Fatal(err)
	}
	tt.Frame()
	if !tt.HasText("最近集合") && !tt.HasText("上次集合") {
		t.Errorf("本地分区的字段不见了：%q", tt.Texts())
	}
}
func TestSplitSettingsApplyImmediately(t *testing.T) {
	a := testApp()
	r := a.collections[0].Requests[0]
	a.openRequest(r)
	a.prefs.SplitSideBySide = false
	a.applySplitSettings()
	if !a.splitVertical || !a.activeTab().splitVertical {
		t.Fatal("vertical preference did not apply")
	}
	a.prefs.SplitSideBySide = true
	a.applySplitSettings()
	if a.splitVertical || a.activeTab().splitVertical {
		t.Fatal("side-by-side preference did not apply")
	}
}

func TestAboutCheckUpdatesWithoutFeed(t *testing.T) {
	a := testApp()
	a.prefs.UpdateRepo = ""
	a.checkUpdates()
	if !strings.Contains(a.aboutStatus, "更新仓库不可用") {
		t.Fatalf("about status = %q", a.aboutStatus)
	}
}
