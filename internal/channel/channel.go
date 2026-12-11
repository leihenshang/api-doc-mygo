// Package channel keeps the release and development builds apart at runtime.
// The packaged dev binary is named api-doc-mygo-dev, which is enough to pick a
// different config directory, product name and default ports. API_DOC_MYGO_CHANNEL
// overrides detection for `go run` and tests.
package channel

import (
	"os"
	"path/filepath"
	"strings"
)

type Kind int

const (
	Release Kind = iota
	Dev
)

var current = Release

// Detect switches the process channel from the executable name or the
// API_DOC_MYGO_CHANNEL=dev|release override. Call it once, early in main,
// before settings or session files are resolved.
func Detect(argv0 string) {
	switch strings.ToLower(strings.TrimSpace(os.Getenv("API_DOC_MYGO_CHANNEL"))) {
	case "dev":
		current = Dev
		return
	case "release", "prod", "production":
		current = Release
		return
	}
	// `mygo dev` exports MYGO_ENV=development for the app it launches, even
	// though that binary is still named api-doc-mygo. Treat it as dev so the
	// dev config and ports are used automatically.
	if strings.EqualFold(strings.TrimSpace(os.Getenv("MYGO_ENV")), "development") {
		current = Dev
		return
	}
	name := strings.TrimSuffix(strings.ToLower(filepath.Base(argv0)), ".exe")
	if strings.HasSuffix(name, "-dev") {
		current = Dev
		return
	}
	current = Release
}

func Current() Kind { return current }

func IsDev() bool { return current == Dev }

// AppDir is the directory under the user config root. Release keeps the
// historical name so existing settings, sessions and cookies survive.
func AppDir() string {
	if IsDev() {
		return "api-doc-mygo-dev"
	}
	return "api-doc-mygo"
}

// ConfigDir is the user config root the app writes under, before AppDir is
// joined onto it (so settings live at ConfigDir()/AppDir()/settings.json).
//
// It is os.UserConfigDir — %AppData% on Windows, ~/.config on Linux and macOS —
// with one addition: XDG_CONFIG_HOME wins when set, on every platform. That is
// what os.UserConfigDir already does on Linux, but not on Windows, and the
// difference is a real hazard rather than a nicety:
//
//   - Tests and the dev server isolate themselves by setting XDG_CONFIG_HOME to
//     a temp dir (t.Setenv("XDG_CONFIG_HOME", t.TempDir())). On Windows that
//     variable was ignored, so those tests read and wrote the developer's real
//     settings.json, session and secrets.key instead of a sandbox. A test that
//     happens to assert on the contents then both fails and mutates real data.
//   - A user who sets XDG_CONFIG_HOME expects it to be honoured, and it is the
//     one knob that works the same way on both platforms.
//
// An empty or relative value is ignored: XDG requires an absolute path, and
// quietly resolving a relative one would put config somewhere surprising.
func ConfigDir() (string, error) {
	if xdg := os.Getenv("XDG_CONFIG_HOME"); xdg != "" {
		if filepath.IsAbs(xdg) {
			return xdg, nil
		}
		// A relative XDG_CONFIG_HOME is not a config root. os.UserConfigDir()
		// would happily return it as-is on Unix, so hide it for the fallback.
		old, had := os.LookupEnv("XDG_CONFIG_HOME")
		_ = os.Unsetenv("XDG_CONFIG_HOME")
		defer func() {
			if had {
				_ = os.Setenv("XDG_CONFIG_HOME", old)
			} else {
				_ = os.Unsetenv("XDG_CONFIG_HOME")
			}
		}()
	}
	return os.UserConfigDir()
}

// Brand is the product name shown in the window. It stays stable between
// channels; the version carries the -dev marker and InstanceID keeps the
// config, tray and single-instance identities apart.
func Brand() string { return "api-doc-mygo" }

func InstanceID() string { return AppDir() }

// Version normalizes a packaged version and appends -dev on the development
// channel, e.g. v0.1.1 -> v0.1.1-dev.
func Version(v string) string {
	v = strings.TrimPrefix(strings.TrimSpace(v), "v")
	if v == "" {
		return ""
	}
	if IsDev() && !strings.HasSuffix(strings.ToLower(v), "-dev") {
		v += "-dev"
	}
	return "v" + v
}

func DefaultMockAddr() string {
	if IsDev() {
		return "127.0.0.1:2028"
	}
	return "127.0.0.1:2027"
}

func DefaultMCPAddr() string {
	if IsDev() {
		return "127.0.0.1:3011"
	}
	return "127.0.0.1:3010"
}

func DefaultMCPConfigKey() string {
	if IsDev() {
		return "api-doc-mygo-dev"
	}
	return "api-doc-mygo"
}
