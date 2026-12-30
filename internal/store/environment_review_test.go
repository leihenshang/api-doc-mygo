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

// 变量名校验：占位符语法不认识的名字（空格、数字开头、中文）保存时拒绝，
// 否则界面显示「已解析」、发送却原样发出 {{name}}。
func TestSaveEnvironmentRejectsUnresolvableVarName(t *testing.T) {
	c := newEnvCollection(t)
	for _, name := range []string{"bad name", "1abc", "中文", "$dollar", "a:b"} {
		env := &environment{Name: "dev", Secrets: map[string]string{}}
		env.Vars = []KV{{Name: name, Value: "x", Enabled: true}}
		if err := SaveEnvironment(c, env); err == nil {
			t.Errorf("变量名 %q 应被拒绝", name)
		}
	}
	// 合法名字（字母/下划线开头，后缀可含点与连字符）。
	for _, name := range []string{"host", "_x", "a.b", "a-b", "A1"} {
		if err := ValidVarName(name); err != nil {
			t.Errorf("%q 应被接受：%v", name, err)
		}
	}
	// 空白草稿行不报错（界面允许空行占位）。
	if err := ValidVarName(""); err != nil {
		t.Errorf("空草稿行不应报错：%v", err)
	}
}

// 「不加密敏感值」策略开启时，保存写明文到主文件、删除密文文件；关闭恢复加密。
func TestSaveEnvironmentHonorsSealPolicy(t *testing.T) {
	c := newEnvCollection(t)
	env := &environment{Name: "dev", Secrets: map[string]string{}}
	env.Vars = []KV{{Name: "tok", Value: "s3cret", Secret: true, Enabled: true}}
	SetSealSecrets(false)
	defer SetSealSecrets(true)
	if err := SaveEnvironment(c, env); err != nil {
		t.Fatal(err)
	}
	main, _ := os.ReadFile(filepath.Join(c.Dir, "environments", "dev.yml"))
	if !strings.Contains(string(main), "s3cret") {
		t.Errorf("不加密时明文未写入主文件：%s", main)
	}
	if _, err := os.Stat(filepath.Join(c.Dir, "environments", "dev.secrets.yml")); !os.IsNotExist(err) {
		t.Errorf("不加密时不应有密文文件：%v", err)
	}
	if err := SaveEnvironment(c, env); err != nil {
		t.Fatal(err)
	}
	SetSealSecrets(true)
	env.Vars[0].Value = "s3cret"
	if err := SaveEnvironment(c, env); err != nil {
		t.Fatal(err)
	}
	main, _ = os.ReadFile(filepath.Join(c.Dir, "environments", "dev.yml"))
	if strings.Contains(string(main), "s3cret") {
		t.Errorf("恢复加密后主文件仍有明文：%s", main)
	}
	sec, err := os.ReadFile(filepath.Join(c.Dir, "environments", "dev.secrets.yml"))
	if err != nil || !strings.Contains(string(sec), "seal:v1:") {
		t.Errorf("恢复加密后密文文件 = %q err=%v", sec, err)
	}
}
