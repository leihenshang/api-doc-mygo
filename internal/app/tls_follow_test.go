package app

import (
	"net/http"
	"net/http/httptest"
	"testing"

	"github.com/egoist/mygo/ui"
)

// A request with no explicit certificate choice follows the global setting.
func TestRequestInsecureSSLFollowsGlobal(t *testing.T) {
	srv := httptest.NewTLSServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		_, _ = w.Write([]byte(`{"ok":true}`))
	}))
	defer srv.Close()

	a := testApp()
	a.prefs.InsecureSSL = true
	cli, err := newHTTPClient(clientOptions(a.prefs))
	if err != nil {
		t.Fatal(err)
	}
	a.client = cli
	a.openRequest(a.collections[0].Requests[0])
	tab := a.activeTab()
	tab.Req.URL = srv.URL
	tab.Req.InsecureSSL = nil
	a.send()
	if tab.Res == nil || tab.Res.Err != nil || tab.Res.Status != http.StatusOK {
		t.Fatalf("global ignore-cert did not reach the request: %+v", tab.Res)
	}
}

// The request-level opt-in still works when the global setting is off.
func TestRequestInsecureSSLOverride(t *testing.T) {
	srv := httptest.NewTLSServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		_, _ = w.Write([]byte(`{"ok":true}`))
	}))
	defer srv.Close()

	a := testApp()
	a.prefs.InsecureSSL = false
	cli, err := newHTTPClient(clientOptions(a.prefs))
	if err != nil {
		t.Fatal(err)
	}
	a.client = cli
	a.openRequest(a.collections[0].Requests[0])
	tab := a.activeTab()
	tab.Req.URL = srv.URL
	v := true
	tab.Req.InsecureSSL = &v
	a.send()
	if tab.Res == nil || tab.Res.Err != nil || tab.Res.Status != http.StatusOK {
		t.Fatalf("request ignore-cert opt-in failed: %+v", tab.Res)
	}
}

// The request setting starts at 跟随全局 and shows the effective global value.
func TestRequestCertificateSettingDefaultsToGlobal(t *testing.T) {
	a := testApp()
	a.openRequest(a.collections[0].Requests[0])
	a.activeTab().setSection(9)
	tt := ui.NewTester(a.view, 1120, 760)
	tt.Frame()
	if !tt.HasText("跟随全局") || !tt.HasText("证书校验") {
		t.Fatalf("certificate setting missing: %q", tt.Texts())
	}
	if !tt.HasText("全局：校验") {
		t.Fatalf("global follow hint missing: %q", tt.Texts())
	}
	a.prefs.InsecureSSL = true
	tt.Frame()
	if !tt.HasText("全局：忽略校验") {
		t.Fatalf("global ignore hint missing: %q", tt.Texts())
	}
}
