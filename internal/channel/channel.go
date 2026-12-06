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

func Brand() string { return AppDir() }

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
