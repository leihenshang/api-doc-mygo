package app

import (
	"strings"
	"testing"

	"github.com/egoist/mygo/ui"
)

func TestAboutDialogShowsUpdateAndLicense(t *testing.T) {
	a := testApp()
	a.prefs.UpdateRepo = "https://example.test/repo"
	a.aboutOpen.Set(true)
	tt := ui.NewTester(a.view, 1120, 760)
	if !tt.HasText("检查更新") || !tt.HasText("THIRD_PARTY_NOTICES.md") {
		t.Fatalf("about dialog missing update/license: %q", tt.Texts())
	}
	if err := tt.Click("检查更新"); err != nil {
		t.Fatal(err)
	}
	tt.Frame()
	if !strings.Contains(a.aboutStatus, "更新仓库不可用") {
		t.Fatalf("update status = %q", a.aboutStatus)
	}
}
