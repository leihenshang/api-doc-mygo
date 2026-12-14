package app

import (
	"path/filepath"
	"strings"
	"testing"

	"api-doc-mygo/internal/channel"

	"github.com/egoist/mygo/ui"
)

func TestDevChannelUsesSeparatePathsAndPorts(t *testing.T) {
	channel.Detect("/opt/api-doc-mygo-dev/api-doc-mygo-dev")
	defer channel.Detect("api-doc-mygo")
	a := newApp(nil)
	if a.prefs.MockAddr != "127.0.0.1:2028" {
		t.Errorf("dev mock addr = %q", a.prefs.MockAddr)
	}
	for name, fn := range map[string]func() (string, error){
		"session": sessionFile,
		"history": historyFile,
		"drafts":  draftDir,
	} {
		path, err := fn()
		if err != nil {
			t.Fatalf("%s: %v", name, err)
		}
		if !strings.Contains(path, string(filepath.Separator)+"api-doc-mygo-dev") {
			t.Errorf("%s path = %q, want dev dir", name, path)
		}
	}
	if got := a.mcpConfigPath(); !strings.Contains(got, string(filepath.Separator)+"api-doc-mygo-dev") {
		t.Errorf("mcp path = %q", got)
	}
	if got := a.mcpClientConfig(); !strings.Contains(got, `"api-doc-mygo-dev"`) {
		t.Errorf("mcp client config = %s", got)
	}
}

func TestDevVersionShownInBrand(t *testing.T) {
	t.Setenv("MYGO_ENV", "development")
	channel.Detect("api-doc-mygo")
	defer channel.Detect("api-doc-mygo")
	oldVersion := appVersion
	appVersion = channel.Version("0.1.1")
	defer func() { appVersion = oldVersion }()
	a := testApp()
	tt := ui.NewTester(a.view, 1120, 760)
	tt.Frame()
	if !tt.HasText("v0.1.1-dev") {
		t.Fatalf("dev version missing from brand: %q", tt.Texts())
	}
	if !tt.HasText("api-doc-mygo") {
		t.Fatal("brand name missing")
	}
}
