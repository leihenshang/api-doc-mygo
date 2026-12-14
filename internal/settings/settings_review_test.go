package settings

// Regression tests for the settings review: each covers one fix from
// doc/api-doc-mygo优化记录/代码审核/20261214/全局设置代码审查.md.

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func writeTemp(t *testing.T, body string) string {
	t.Helper()
	p := filepath.Join(t.TempDir(), "settings.json")
	if err := os.WriteFile(p, []byte(body), 0o600); err != nil {
		t.Fatal(err)
	}
	return p
}

// S2: a key this build does not model must survive a load/save round trip, or
// opening settings in the other channel silently erases the newer fields.
func TestUnknownKeysSurviveRoundTrip(t *testing.T) {
	p := writeTemp(t, `{"theme":"dark","futureField":"keep-me","anotherNew":42}`)
	s, ok, err := LoadFrom(p)
	if err != nil || !ok {
		t.Fatalf("读失败: ok=%v err=%v", ok, err)
	}
	if s.Theme != "dark" {
		t.Errorf("已知字段丢了：theme=%q", s.Theme)
	}
	if err := SaveTo(p, s); err != nil {
		t.Fatal(err)
	}
	b, err := os.ReadFile(p)
	if err != nil {
		t.Fatal(err)
	}
	got := string(b)
	for _, want := range []string{"futureField", "keep-me", "anotherNew", "42"} {
		if !strings.Contains(got, want) {
			t.Errorf("未知字段 %q 没有保留：\n%s", want, got)
		}
	}
	if !strings.Contains(got, `"theme": "dark"`) {
		t.Errorf("已知字段没有写回：\n%s", got)
	}
}

// A known key must win over a stale Extra value: the struct is the truth here,
// Extra only carries what this build cannot express.
func TestKnownKeyBeatsExtra(t *testing.T) {
	p := writeTemp(t, `{"theme":"dark","futureField":"x"}`)
	s, _, _ := LoadFrom(p)
	s.Theme = "light" // the user changed it
	s.Extra["theme"] = "should-not-win"
	if err := SaveTo(p, s); err != nil {
		t.Fatal(err)
	}
	b, _ := os.ReadFile(p)
	if !strings.Contains(string(b), `"theme": "light"`) {
		t.Errorf("已知字段应压过 Extra：\n%s", b)
	}
}

// M2/M3/M5: out-of-range numbers are corrected on read and again on write.
func TestOutOfRangeNumbersAreClamped(t *testing.T) {
	p := writeTemp(t, `{"timeoutSec":-10,"autoSaveSec":-1,"uiScale":0,"maxResponseMiB":999}`)
	s, _, err := LoadFrom(p)
	if err != nil {
		t.Fatal(err)
	}
	if s.TimeoutSec != Default().TimeoutSec {
		t.Errorf("timeoutSec = %d，应为默认 %d", s.TimeoutSec, Default().TimeoutSec)
	}
	if s.AutoSaveSec != Default().AutoSaveSec {
		t.Errorf("autoSaveSec = %d，应为默认 %d", s.AutoSaveSec, Default().AutoSaveSec)
	}
	if s.UIScale != Default().UIScale {
		t.Errorf("uiScale = %d，应为默认 %d", s.UIScale, Default().UIScale)
	}
	if s.MaxResponseMiB != MaxResponseMiBLimit {
		t.Errorf("maxResponseMiB = %d，应为 %d", s.MaxResponseMiB, MaxResponseMiBLimit)
	}

	// Write path: the file must not keep 999 either.
	if err := SaveTo(p, s); err != nil {
		t.Fatal(err)
	}
	b, _ := os.ReadFile(p)
	if strings.Contains(string(b), "999") {
		t.Errorf("越界值被写进了文件：\n%s", b)
	}
}

// M1: a corrupt file is moved aside, not silently replaced.
func TestCorruptFileIsBackedUp(t *testing.T) {
	dir := t.TempDir()
	p := filepath.Join(dir, "settings.json")
	const broken = `{"theme":`
	if err := os.WriteFile(p, []byte(broken), 0o600); err != nil {
		t.Fatal(err)
	}
	_, ok, err := LoadFrom(p)
	if ok || err == nil {
		t.Fatalf("损坏文件应返回失败：ok=%v err=%v", ok, err)
	}
	entries, readErr := os.ReadDir(dir)
	if readErr != nil {
		t.Fatal(readErr)
	}
	found := false
	for _, e := range entries {
		if strings.Contains(e.Name(), ".broken-") {
			found = true
			data, _ := os.ReadFile(filepath.Join(dir, e.Name()))
			if string(data) != broken {
				t.Errorf("备份内容不对：%q", data)
			}
		}
	}
	if !found {
		t.Fatalf("没有生成 .broken- 备份：%v", entries)
	}
	// The original name is freed, so the next save writes a fresh file
	// instead of overwriting the broken one.
	if _, statErr := os.Stat(p); !os.IsNotExist(statErr) {
		t.Errorf("原文件仍在：%v", statErr)
	}
}
