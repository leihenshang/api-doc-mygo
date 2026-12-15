package store

import "testing"

// M9: SafeFileName must not leave path separators or Windows-invalid chars.
func TestSafeFileNameNoSeparators(t *testing.T) {
	cases := map[string]string{
		"a/b":   "a_b",
		`a\b`:   "a_b",
		"a:b":   "a_b",
		"a*b":   "a_b",
		"a?b":   "a_b",
		`a"b`:   "a_b",
		"a<b":   "a_b",
		"a>b":   "a_b",
		"a|b":   "a_b",
		"..bad": "_bad",
		"ok":    "ok",
	}
	for in, want := range cases {
		if got := SafeFileName(in); got != want {
			t.Errorf("SafeFileName(%q) = %q，应为 %q", in, got, want)
		}
	}
}
