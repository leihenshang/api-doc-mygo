package main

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
		{"设置分区：MCP", "MCP 地址"},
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

func TestSettingsSixSectionsAndSyncFields(t *testing.T) {
	a := testApp()
	tt := ui.NewTester(a.view, 1120, 760)
	if err := tt.Click("设置"); err != nil {
		t.Fatal(err)
	}
	for _, label := range []string{"外观", "网络", "本地", "同步", "MCP", "关于"} {
		if _, ok := tt.Find("设置分区：" + label); !ok {
			t.Errorf("settings section %s missing", label)
		}
	}
	if err := tt.Click("设置分区：同步"); err != nil {
		t.Fatal(err)
	}
	tt.Frame()
	if !tt.HasText("更新/同步仓库") || !tt.HasText("最近集合") {
		t.Errorf("sync section fields missing: %q", tt.Texts())
	}
	if err := tt.Click("设置分区：外观"); err != nil {
		t.Fatal(err)
	}
	tt.Frame()
	if !tt.HasText("编辑器行号") || !tt.HasText("文档分屏比例") {
		t.Errorf("appearance fields missing: %q", tt.Texts())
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
