package channel

import (
	"os"
	"runtime"
	"testing"
)

func TestDetectReleaseAndDev(t *testing.T) {
	defer Detect("api-doc-mygo")
	Detect("/opt/api-doc-mygo-dev/api-doc-mygo-dev")
	if !IsDev() || AppDir() != "api-doc-mygo-dev" || Brand() != "api-doc-mygo" {
		t.Fatalf("dev: %d %q %q", Current(), AppDir(), Brand())
	}
	if DefaultMockAddr() != "127.0.0.1:2028" || DefaultMCPAddr() != "127.0.0.1:3011" {
		t.Errorf("dev ports = %q / %q", DefaultMockAddr(), DefaultMCPAddr())
	}
	if got := Version("0.1.1"); got != "v0.1.1-dev" {
		t.Errorf("dev version = %q", got)
	}
	Detect("/opt/api-doc-mygo/api-doc-mygo")
	if IsDev() || AppDir() != "api-doc-mygo" {
		t.Fatalf("release: %d %q", Current(), AppDir())
	}
	if DefaultMockAddr() != "127.0.0.1:2027" || DefaultMCPAddr() != "127.0.0.1:3010" {
		t.Errorf("release ports = %q / %q", DefaultMockAddr(), DefaultMCPAddr())
	}
	if got := Version("v0.1.1"); got != "v0.1.1" {
		t.Errorf("release version = %q", got)
	}
}

func TestMygoDevEnvironmentSelectsDev(t *testing.T) {
	defer Detect("api-doc-mygo")
	t.Setenv("MYGO_ENV", "development")
	Detect("api-doc-mygo") // mygo dev's binary has no -dev suffix
	if !IsDev() || AppDir() != "api-doc-mygo-dev" {
		t.Fatalf("mygo dev: %d %q", Current(), AppDir())
	}
	if got := Version("0.1.1"); got != "v0.1.1-dev" {
		t.Errorf("version = %q", got)
	}
}

func TestChannelEnvOverride(t *testing.T) {
	defer Detect("api-doc-mygo")
	t.Setenv("API_DOC_MYGO_CHANNEL", "dev")
	Detect("anything")
	if !IsDev() {
		t.Fatal("env override did not select dev")
	}
	t.Setenv("API_DOC_MYGO_CHANNEL", "release")
	Detect("api-doc-mygo-dev")
	if IsDev() {
		t.Fatal("env override did not force release")
	}
}

// ConfigDir must honour XDG_CONFIG_HOME on every platform. On Windows
// os.UserConfigDir reads %AppData% and ignores it, which silently broke the
// isolation every test relies on (t.Setenv("XDG_CONFIG_HOME", t.TempDir())):
// those tests wrote to the developer's real settings, session and secrets.
func TestConfigDirHonoursXDGOnEveryPlatform(t *testing.T) {
	want := t.TempDir()
	t.Setenv("XDG_CONFIG_HOME", want)
	got, err := ConfigDir()
	if err != nil {
		t.Fatalf("ConfigDir: %v", err)
	}
	if got != want {
		t.Errorf("ConfigDir() = %q, want the XDG dir %q (GOOS=%s)", got, want, runtime.GOOS)
	}
}

// A relative XDG_CONFIG_HOME is not a config root: XDG specifies absolute paths,
// and resolving a relative one would put files somewhere neither the user nor a
// test expects. It falls back to the platform default instead.
func TestConfigDirIgnoresRelativeXDG(t *testing.T) {
	t.Setenv("XDG_CONFIG_HOME", "relative/dir")
	got, err := ConfigDir()
	if err != nil {
		t.Fatalf("ConfigDir: %v", err)
	}
	want, err := os.UserConfigDir()
	if err != nil {
		t.Skipf("no platform config dir: %v", err)
	}
	if got != want {
		t.Errorf("ConfigDir() = %q, want the platform default %q", got, want)
	}
}

// Unset, it is the platform default: %AppData% on Windows, ~/.config elsewhere.
func TestConfigDirFallsBackToPlatformDefault(t *testing.T) {
	t.Setenv("XDG_CONFIG_HOME", "")
	got, err := ConfigDir()
	if err != nil {
		t.Fatalf("ConfigDir: %v", err)
	}
	want, err := os.UserConfigDir()
	if err != nil {
		t.Skipf("no platform config dir: %v", err)
	}
	if got != want {
		t.Errorf("ConfigDir() = %q, want %q", got, want)
	}
}
