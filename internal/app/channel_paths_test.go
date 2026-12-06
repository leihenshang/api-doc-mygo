package app

import (
	"path/filepath"
	"strings"
	"testing"

	"api-doc-mygo/internal/channel"
)

func TestDevChannelUsesSeparatePathsAndPorts(t *testing.T) {
	channel.Detect("/opt/api-doc-mygo-dev/api-doc-mygo-dev")
	defer channel.Detect("api-doc-mygo")
	a := newApp(nil)
	if a.mockAddr != "127.0.0.1:2028" {
		t.Errorf("dev mock addr = %q", a.mockAddr)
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
