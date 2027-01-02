package app

import (
	"os"
	"regexp"
	"testing"
)

// The version in the top bar and the About pane falls back to appVersion when
// mygo.App.Version() is empty, which is every development run. Nothing kept
// that fallback in step with CHANGELOG.md, so the window could claim an older
// version than the one the changelog says is released.
func TestAppVersionFallbackMatchesChangelog(t *testing.T) {
	data, err := os.ReadFile("../../CHANGELOG.md")
	if err != nil {
		t.Fatalf("read CHANGELOG.md: %v", err)
	}
	// The first "## x.y.z" heading is the latest released version; the
	// "## 未发布" section above it carries no number.
	m := regexp.MustCompile(`(?m)^## (\d+\.\d+\.\d+)`).FindSubmatch(data)
	if m == nil {
		t.Fatal("CHANGELOG.md has no released version heading")
	}
	if want := "v" + string(m[1]); appVersion != want {
		t.Errorf("appVersion fallback = %q, CHANGELOG latest release = %q", appVersion, want)
	}
}
