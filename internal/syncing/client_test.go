package syncing

import "testing"

// Both http and https are accepted: plain http is a user decision, not an error.
func TestValidateServerURLAllowsHTTPAndHTTPS(t *testing.T) {
	ok := map[string]string{
		"https://api.example.com":  "https://api.example.com",
		"http://api.example.com":   "http://api.example.com",
		"http://192.168.1.10:8080": "http://192.168.1.10:8080",
		"http://localhost:8080/":   "http://localhost:8080",
	}
	for in, want := range ok {
		got, err := ValidateServerURL(in)
		if err != nil {
			t.Errorf("%q should be accepted: %v", in, err)
			continue
		}
		if got != want {
			t.Errorf("%q: got %q want %q", in, got, want)
		}
	}
	for _, in := range []string{"", "ftp://api.example.com", "api.example.com", "https://"} {
		if _, err := ValidateServerURL(in); err == nil {
			t.Errorf("%q should be rejected", in)
		}
	}
}

func TestUsesPlainHTTP(t *testing.T) {
	cases := map[string]bool{
		"http://api.example.com":   true,
		"http://192.168.1.10:8080": true,
		"https://api.example.com":  false,
		"  HTTP://host  ":          true,
		"":                         false,
		"api.example.com":          false,
	}
	for in, want := range cases {
		if got := UsesPlainHTTP(in); got != want {
			t.Errorf("UsesPlainHTTP(%q) = %v, want %v", in, got, want)
		}
	}
}
