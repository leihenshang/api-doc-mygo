package channel

import "testing"

func TestDetectReleaseAndDev(t *testing.T) {
	defer Detect("api-doc-mygo")
	Detect("/opt/api-doc-mygo-dev/api-doc-mygo-dev")
	if !IsDev() || AppDir() != "api-doc-mygo-dev" || Brand() != "api-doc-mygo-dev" {
		t.Fatalf("dev: %d %q %q", Current(), AppDir(), Brand())
	}
	if DefaultMockAddr() != "127.0.0.1:2028" || DefaultMCPAddr() != "127.0.0.1:3011" {
		t.Errorf("dev ports = %q / %q", DefaultMockAddr(), DefaultMCPAddr())
	}
	Detect("/opt/api-doc-mygo/api-doc-mygo")
	if IsDev() || AppDir() != "api-doc-mygo" {
		t.Fatalf("release: %d %q", Current(), AppDir())
	}
	if DefaultMockAddr() != "127.0.0.1:2027" || DefaultMCPAddr() != "127.0.0.1:3010" {
		t.Errorf("release ports = %q / %q", DefaultMockAddr(), DefaultMCPAddr())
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
