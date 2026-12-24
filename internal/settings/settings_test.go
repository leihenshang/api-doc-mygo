package settings

import (
	"api-doc-mygo/internal/channel"
	"os"
	"path/filepath"
	"reflect"
	"runtime"
	"testing"
)

// The 36 desktop fields are a floor, not a ceiling: this client adds its own
// preferences (response cap, default Markdown mode) that older builds ignore.
func TestSettingsKeepsDesktopFields(t *testing.T) {
	typ := reflect.TypeOf(Settings{})
	if got := typ.NumField() - 1; got < 36 {
		t.Fatalf("Settings has %d preference fields, want at least 36", got)
	}
	for _, name := range []string{"Theme", "TimeoutSec", "MCPAddr", "MockAddr", "UIScale"} {
		if _, ok := typ.FieldByName(name); !ok {
			t.Errorf("desktop field %q missing", name)
		}
	}
}

func TestMaxResponseMBClamps(t *testing.T) {
	cases := []struct{ in, want int }{{0, 1}, {-5, 1}, {1, 1}, {10, 10}, {200, 200}, {999, 200}}
	for _, c := range cases {
		if got := (Settings{MaxResponseMiB: c.in}).MaxResponseMB(); got != c.want {
			t.Errorf("MaxResponseMB(%d) = %d, want %d", c.in, got, c.want)
		}
	}
}

func TestSaveLoadRoundTripAllFields(t *testing.T) {
	path := filepath.Join(t.TempDir(), "api-doc-mygo", "settings.json")
	want := Settings{
		Version:            Version,
		Theme:              "dark",
		TimeoutSec:         42,
		NoFollowRedirects:  true,
		InsecureSSL:        true,
		UpdateRepo:         "https://example.test/repo",
		CloseToTray:        true,
		StartWindowed:      true,
		NoSealSecrets:      true,
		NoCookiePersist:    true,
		Proxy:              "http://127.0.0.1:7890",
		ClientCert:         "/tmp/client.crt",
		ClientKey:          "/tmp/client.key",
		NoAutoSave:         true,
		AutoSaveSec:        15,
		SplitSideBySide:    false,
		SidebarWidth:       190,
		RecentCollections:  []string{"/tmp/a", "/tmp/b"},
		DocSplit:           35,
		UIScale:            125,
		Envs:               map[string]string{"集合": "dev"},
		CollapsedFolders:   map[string]bool{"集合/用户": true},
		CollectionRoot:     "/tmp/collections",
		LastCollection:     "/tmp/a",
		LastCollections:    []Collection{{Dir: "/tmp/a", Env: "dev"}, {Dir: "/tmp/b"}},
		SortMode:           2,
		ActiveCollection:   1,
		MCPEnabled:         true,
		MCPAddr:            "127.0.0.1:3010",
		MCPToken:           "secret",
		MCPReadOnly:        true,
		MCPAllowOrigins:    []string{"http://localhost"},
		MCPConsentDisabled: true,
		MCPGroups:          []string{"read", "write"},
		MCPAllow:           []string{"demo"},
		MockDirs:           []string{"/tmp/mock"},
		MockEnabled:        true,
		MockAddr:           "127.0.0.1:2028",
		MaxResponseMiB:     25,
		MdEditorMode:       "preview",
		EditHistoryDays:    30,
	}
	if err := SaveTo(path, want); err != nil {
		t.Fatal(err)
	}
	got, ok, err := LoadFrom(path)
	if err != nil || !ok {
		t.Fatalf("LoadFrom = %+v, ok=%v, err=%v", got, ok, err)
	}
	if !reflect.DeepEqual(got, want) {
		t.Fatalf("round-trip mismatch:\n got %#v\nwant %#v", got, want)
	}
	info, err := os.Stat(path)
	if err != nil {
		t.Fatal(err)
	}
	// Windows has ACLs, not POSIX modes: a file written 0600 reads back as 0666
	// because Go's Mode only carries the read-only bit there. Enforcement is a
	// Unix guarantee, so it is asserted only where the platform has modes.
	if runtime.GOOS != "windows" && info.Mode().Perm() != 0o600 {
		t.Errorf("mode = %o, want 600", info.Mode().Perm())
	}
	entries, err := os.ReadDir(filepath.Dir(path))
	if err != nil {
		t.Fatal(err)
	}
	for _, e := range entries {
		if filepath.Ext(e.Name()) == ".tmp" {
			t.Errorf("temporary file left behind: %s", e.Name())
		}
	}
}

func TestLoadMissingUsesDefaults(t *testing.T) {
	got, ok, err := LoadFrom(filepath.Join(t.TempDir(), "missing.json"))
	if err != nil || ok {
		t.Fatalf("LoadFrom missing = ok %v, err %v", ok, err)
	}
	if got.UIScale != 125 || got.TimeoutSec != 20 || got.MockAddr == "" {
		t.Errorf("unexpected defaults: %+v", got)
	}
}

func TestDefaultStartsLocalServersOff(t *testing.T) {
	d := Default()
	if d.MockEnabled || d.MCPEnabled {
		t.Errorf("defaults should start with Mock/MCP off: mock=%v mcp=%v", d.MockEnabled, d.MCPEnabled)
	}
	if d.MockAddr != "127.0.0.1:2027" || d.MCPAddr != "127.0.0.1:3010" {
		t.Errorf("release defaults = %q / %q", d.MockAddr, d.MCPAddr)
	}
}

func TestSettingsPathFollowsChannel(t *testing.T) {
	channel.Detect("/opt/api-doc-mygo-dev/api-doc-mygo-dev")
	defer channel.Detect("api-doc-mygo")
	path, err := Path()
	if err != nil {
		t.Fatal(err)
	}
	if filepath.Base(filepath.Dir(path)) != "api-doc-mygo-dev" {
		t.Errorf("dev settings path = %q", path)
	}
	if d := Default(); d.MockAddr != "127.0.0.1:2028" || d.MCPAddr != "127.0.0.1:3011" {
		t.Errorf("dev defaults = %q / %q", d.MockAddr, d.MCPAddr)
	}
}

func TestVersionOneSettingsGetLocalServersOff(t *testing.T) {
	path := filepath.Join(t.TempDir(), "settings.json")
	old := `{"version":1,"uiScale":110,"mockEnabled":true,"mcpEnabled":true,"mockAddr":"127.0.0.1:2027","mcpAddr":"127.0.0.1:3010"}`
	if err := os.WriteFile(path, []byte(old), 0o600); err != nil {
		t.Fatal(err)
	}
	got, ok, err := LoadFrom(path)
	if err != nil || !ok {
		t.Fatalf("load: %v %v", ok, err)
	}
	if got.MockEnabled || got.MCPEnabled {
		t.Errorf("v1 migration left servers on: mock=%v mcp=%v", got.MockEnabled, got.MCPEnabled)
	}
	if got.Version != Version {
		t.Errorf("version = %d, want %d", got.Version, Version)
	}
	if got.UIScale != 125 {
		t.Errorf("uiScale = %d, want 125", got.UIScale)
	}
}

func TestVersionTwoKeepsServersAndRaisesOldDefaultScale(t *testing.T) {
	path := filepath.Join(t.TempDir(), "settings.json")
	old := `{"version":2,"uiScale":110,"mockEnabled":true,"mcpEnabled":true,"mockAddr":"127.0.0.1:2027","mcpAddr":"127.0.0.1:3010"}`
	if err := os.WriteFile(path, []byte(old), 0o600); err != nil {
		t.Fatal(err)
	}
	got, _, err := LoadFrom(path)
	if err != nil {
		t.Fatal(err)
	}
	if !got.MockEnabled || !got.MCPEnabled {
		t.Error("v2 opt-in servers were turned off again")
	}
	if got.UIScale != 125 || got.Version != Version {
		t.Errorf("scale/version = %d/%d", got.UIScale, got.Version)
	}
}
