package main

import (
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
