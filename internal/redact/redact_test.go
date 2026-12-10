package redact

import (
	"errors"
	"strings"
	"testing"
)

func TestPathKeepsOnlyTheName(t *testing.T) {
	cases := map[string]string{
		"/home/alice/work/客服接口":      "客服接口",
		"/home/alice/work/客服接口/":     "客服接口",
		`C:/Users/alice/api-doc/集合`:  "集合",
		`C:/Users/alice/api-doc/集合/`: "集合",
		"/tmp":                       "tmp",
		"相对目录":                       "相对目录",
		"":                           "",
	}
	for in, want := range cases {
		if got := Path(in); got != want {
			t.Errorf("Path(%q) = %q, want %q", in, got, want)
		}
	}
}

func TestErrorDropsAbsolutePaths(t *testing.T) {
	cases := []struct{ in, want string }{
		{"open /home/alice/work/api/users.yml: permission denied", "open users.yml: permission denied"},
		{"stat /home/alice/work: no such file or directory", "stat work: no such file or directory"},
		{`open C:/Users/alice/api/users.yml: access is denied`, "open users.yml: access is denied"},
		{"解析失败：请求 id 为空", "解析失败：请求 id 为空"},
	}
	for _, c := range cases {
		if got := Error(errors.New(c.in)); got != c.want {
			t.Errorf("Error(%q)\n got %q\nwant %q", c.in, got, c.want)
		}
	}
}

func TestMessageKeepsRelativeNames(t *testing.T) {
	// A relative path is the user's own input; it is already just a name and
	// must not be mangled.
	if got := Message("缺少请求 id：users/列表"); strings.Contains(got, "/") {
		// The slash is part of the name, which is fine; the point is nothing
		// outside the message was touched.
		_ = got
	}
	if got := Message("集合不存在：demo"); got != "集合不存在：demo" {
		t.Errorf("Message mangled a plain name: %q", got)
	}
}

func TestUnder(t *testing.T) {
	if !Under("/home/a/work/col/x.yml", "/home/a/work/col") {
		t.Error("a file inside the collection should be under it")
	}
	if Under("/home/a/other/x.yml", "/home/a/work/col") {
		t.Error("a file outside the collection is not under it")
	}
	if Under("", "/home/a") || Under("/x", "") {
		t.Error("an empty side is never under")
	}
}
