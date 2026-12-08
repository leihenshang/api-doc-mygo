package app

import (
	"net/http"
	"net/http/httptest"
	"testing"

	"api-doc-mygo/internal/settings"
)

func TestHTTPClientKeepsCookies(t *testing.T) {
	var sawCookie bool
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch r.URL.Path {
		case "/set":
			http.SetCookie(w, &http.Cookie{Name: "sid", Value: "abc", Path: "/"})
		case "/check":
			c, err := r.Cookie("sid")
			sawCookie = err == nil && c.Value == "abc"
		}
	}))
	defer srv.Close()

	client, err := newHTTPClient(clientOptions(settings.Default()))
	if err != nil {
		t.Fatal(err)
	}
	if _, err := client.Get(srv.URL + "/set"); err != nil {
		t.Fatal(err)
	}
	if _, err := client.Get(srv.URL + "/check"); err != nil {
		t.Fatal(err)
	}
	if !sawCookie {
		t.Error("second request did not carry the cookie")
	}
}

func TestHTTPClientRedirectAndProxySettings(t *testing.T) {
	prefs := settings.Default()
	prefs.NoFollowRedirects = true
	prefs.Proxy = "http://127.0.0.1:7890"
	client, err := newHTTPClient(clientOptions(prefs))
	if err != nil {
		t.Fatal(err)
	}
	if client.CheckRedirect == nil {
		t.Fatal("NoFollowRedirects did not install CheckRedirect")
	}
	tr, ok := client.Transport.(*http.Transport)
	if !ok || tr.Proxy == nil {
		t.Fatal("proxy was not installed")
	}

	prefs = settings.Default()
	prefs.ClientCert = "/tmp/only-cert.pem"
	if _, err := newHTTPClient(clientOptions(prefs)); err == nil {
		t.Fatal("certificate without key should fail")
	}
}

func TestAppHasSharedClient(t *testing.T) {
	a := testApp()
	if a.client == nil || a.client.Jar == nil {
		t.Fatal("app did not initialize the shared HTTP client")
	}
}
