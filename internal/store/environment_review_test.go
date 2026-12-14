package store

// Regression tests for the environment review: each covers one fix from
// doc/api-doc-mygo优化记录/代码审核/20261214/环境变量代码审查.md.

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func newEnvCollection(t *testing.T) *collection {
	t.Helper()
	dir := t.TempDir()
	manifest := filepath.Join(dir, "opencollection.yml")
	if err := os.WriteFile(manifest, []byte("info:\n  name: 环境测试\nopencollection: 1.0.0\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	c, err := LoadCollection(dir)
	if err != nil {
		t.Fatal(err)
	}
	return c
}

// M2: a name with surrounding spaces must not become a file name with them.
func TestSaveEnvironmentTrimsName(t *testing.T) {
	c := newEnvCollection(t)
	if err := SaveEnvironment(c, &environment{Name: "  spaced  ", Secrets: map[string]string{}}); err != nil {
		t.Fatal(err)
	}
	entries, err := os.ReadDir(filepath.Join(c.Dir, "environments"))
	if err != nil {
		t.Fatal(err)
	}
	for _, e := range entries {
		if strings.Contains(e.Name(), "  ") {
			t.Fatalf("文件名带空格：%q", e.Name())
		}
	}
	if _, err := os.Stat(filepath.Join(c.Dir, "environments", "spaced.yml")); err != nil {
		t.Fatalf("规整后的文件不存在：%v", err)
	}
}

// M3: creating "DEV" then "dev" silently overwrote the first on a
// case-insensitive filesystem.
func TestCreateEnvironmentRejectsCaseTwins(t *testing.T) {
	c := newEnvCollection(t)
	if _, err := CreateEnvironment(c, "DEV"); err != nil {
		t.Fatal(err)
	}
	if _, err := CreateEnvironment(c, "dev"); err == nil {
		t.Fatal("大小写不同的同名环境应当被拒绝")
	}
	if len(c.EnvOrder) != 1 {
		t.Errorf("EnvOrder = %v，应只有一个", c.EnvOrder)
	}
}

// O3: "." / ".." and a name ending in .secrets must be refused.
func TestValidEnvNameRejectsReserved(t *testing.T) {
	for _, name := range []string{".", "..", "x.secrets", "X.Secrets"} {
		if err := ValidEnvName(name); err == nil {
			t.Errorf("%q 应被拒绝", name)
		}
	}
	for _, name := range []string{"dev", "生产环境", "staging-2"} {
		if err := ValidEnvName(name); err != nil {
			t.Errorf("%q 应被接受：%v", name, err)
		}
	}
}

// M4: after deleting a secret variable and saving, its ciphertext must be gone
// and the remaining one must survive a reload.
func TestSaveEnvironmentDropsDeletedSecrets(t *testing.T) {
	c := newEnvCollection(t)
	env := &environment{Name: "prod", Secrets: map[string]string{}}
	env.Vars = []KV{
		{Name: "a", Value: "secret-a", Secret: true, Enabled: true},
		{Name: "b", Value: "secret-b", Secret: true, Enabled: true},
	}
	if err := SaveEnvironment(c, env); err != nil {
		t.Fatal(err)
	}

	// Reload, so the plaintext lives only in Secrets (as a real session does).
	c2, err := LoadCollection(c.Dir)
	if err != nil {
		t.Fatal(err)
	}
	loaded := c2.Envs["prod"]
	if loaded == nil {
		t.Fatal("环境没有加载回来")
	}
	if v, ok := loaded.Value("b"); !ok || v != "secret-b" {
		t.Fatalf("重载后 b = %q ok=%v", v, ok)
	}

	// Drop the first variable and save again.
	loaded.Remove("a")
	if err := SaveEnvironment(c2, loaded); err != nil {
		t.Fatal(err)
	}

	c3, err := LoadCollection(c.Dir)
	if err != nil {
		t.Fatal(err)
	}
	final := c3.Envs["prod"]
	if _, ok := final.Value("a"); ok {
		t.Error("已删除的变量 a 仍在")
	}
	if v, ok := final.Value("b"); !ok || v != "secret-b" {
		t.Errorf("仍在用的 b 被写丢：%q ok=%v", v, ok)
	}
}
