package main

import (
	"net/http"
	"net/url"
	"testing"
	"time"

	"api-doc-mygo/internal/settings"
)

func TestCookieJarPersistsAndMatches(t *testing.T) {
	t.Setenv("XDG_CONFIG_HOME", t.TempDir())
	j := newCookieJar(true)
	u, _ := url.Parse("https://api.example.com/v1/items")
	j.SetCookies(u, []*http.Cookie{{Name: "sid", Value: "abc", Path: "/", Secure: true, Expires: time.Now().Add(time.Hour)}})
	got := j.Cookies(u)
	if len(got) != 1 || got[0].Value != "abc" {
		t.Fatalf("cookies = %+v", got)
	}
	back := newCookieJar(true)
	if got := back.all(); len(got) != 1 || got[0].Name != "sid" {
		t.Fatalf("persisted = %+v", got)
	}
	back.clear()
	if len(newCookieJar(true).all()) != 0 {
		t.Error("clear was not persisted")
	}
}

func TestNewHTTPClientUsesCookieJar(t *testing.T) {
	t.Setenv("XDG_CONFIG_HOME", t.TempDir())
	client, err := newHTTPClient(settings.Default())
	if err != nil {
		t.Fatal(err)
	}
	if _, ok := client.Jar.(*cookieJar); !ok {
		t.Fatalf("jar = %T", client.Jar)
	}
}
