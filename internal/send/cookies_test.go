package Send

import (
	"net/http"
	"net/url"
	"testing"
)

func cookieJarGet(t *testing.T, j *CookieJar, raw string) []*http.Cookie {
	t.Helper()
	u, err := url.Parse(raw)
	if err != nil {
		t.Fatal(err)
	}
	return j.Cookies(u)
}

func TestCookieJarRejectsForeignDomain(t *testing.T) {
	j := NewCookieJar(false, "")
	evil, _ := url.Parse("https://evil.test/login")
	j.SetCookies(evil, []*http.Cookie{{Name: "sid", Value: "injected", Domain: "victim.example", Path: "/"}})
	if got := cookieJarGet(t, j, "https://api.victim.example/me"); len(got) != 0 {
		t.Fatalf("foreign-domain cookie for %q leaked: %+v", "victim.example", got)
	}
}

func TestCookieJarAcceptsParentDomain(t *testing.T) {
	j := NewCookieJar(false, "")
	u, _ := url.Parse("https://api.example.com/")
	j.SetCookies(u, []*http.Cookie{{Name: "sid", Value: "ok", Domain: "example.com", Path: "/"}})
	for _, raw := range []string{"https://api.example.com/x", "https://other.example.com/y"} {
		if got := cookieJarGet(t, j, raw); len(got) != 1 || got[0].Value != "ok" {
			t.Errorf("%s got %+v", raw, got)
		}
	}
	if got := cookieJarGet(t, j, "https://notexample.com/"); len(got) != 0 {
		t.Errorf("suffix sibling got %+v", got)
	}
}

func TestCookieJarPathBoundary(t *testing.T) {
	j := NewCookieJar(false, "")
	u, _ := url.Parse("https://api.example.com/")
	j.SetCookies(u, []*http.Cookie{{Name: "p", Value: "1", Path: "/api"}})
	for _, raw := range []string{"https://api.example.com/api", "https://api.example.com/api/x"} {
		if got := cookieJarGet(t, j, raw); len(got) != 1 {
			t.Errorf("%s got %+v", raw, got)
		}
	}
	for _, raw := range []string{"https://api.example.com/apiv2/list", "https://api.example.com/"} {
		if got := cookieJarGet(t, j, raw); len(got) != 0 {
			t.Errorf("%s should not receive /api cookie: %+v", raw, got)
		}
	}
}

func TestCookieJarIPDomainIsExact(t *testing.T) {
	j := NewCookieJar(false, "")
	u, _ := url.Parse("http://127.0.0.1/")
	j.SetCookies(u, []*http.Cookie{{Name: "bad", Value: "x", Domain: "0.1", Path: "/"}})
	if got := cookieJarGet(t, j, "http://127.0.0.1/"); len(got) != 0 {
		t.Fatalf("suffix of an IP host accepted: %+v", got)
	}
	j.SetCookies(u, []*http.Cookie{{Name: "ok", Value: "y", Domain: "127.0.0.1", Path: "/"}})
	if got := cookieJarGet(t, j, "http://127.0.0.1/"); len(got) != 1 || got[0].Name != "ok" {
		t.Fatalf("exact IP domain rejected: %+v", got)
	}
}
