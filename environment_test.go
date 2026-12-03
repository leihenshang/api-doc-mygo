package main

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestEnvironmentCRUDAndSecretRoundTrip(t *testing.T) {
	t.Setenv("XDG_CONFIG_HOME", t.TempDir())
	dir := t.TempDir()
	if err := os.WriteFile(filepath.Join(dir, "opencollection.yml"), []byte("opencollection: 1.0.0\ninfo:\n  name: env\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	envDir := filepath.Join(dir, "environments")
	if err := os.MkdirAll(envDir, 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(envDir, "dev.yml"), []byte(`info:
  name: dev
custom: keep-me
vars:
  - name: host
    value: old
    enabled: true
  - name: token
    value: ""
    enabled: true
    secret: true
`), 0o644); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(envDir, "dev.secrets.yml"), []byte("secrets:\n  token: secret-value\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	c, err := loadCollection(dir)
	if err != nil {
		t.Fatal(err)
	}
	env := c.Envs["dev"]
	if v, ok := env.value("token"); !ok || v != "secret-value" {
		t.Fatalf("token = %q,%v", v, ok)
	}
	env.Vars[0].Value = "new"
	if err := saveEnvironment(c, env); err != nil {
		t.Fatal(err)
	}
	main, _ := os.ReadFile(filepath.Join(envDir, "dev.yml"))
	if strings.Contains(string(main), "secret-value") {
		t.Errorf("secret leaked into main env: %s", main)
	}
	if !strings.Contains(string(main), "keep-me") {
		t.Errorf("unknown field lost: %s", main)
	}
	sec, _ := os.ReadFile(filepath.Join(envDir, "dev.secrets.yml"))
	if !strings.Contains(string(sec), "seal:v1:") || strings.Contains(string(sec), "secret-value") {
		t.Errorf("secret not sealed: %s", sec)
	}
	back, err := loadCollection(dir)
	if err != nil {
		t.Fatal(err)
	}
	if v, _ := back.Envs["dev"].value("host"); v != "new" {
		t.Errorf("host = %q", v)
	}
	if v, _ := back.Envs["dev"].value("token"); v != "secret-value" {
		t.Errorf("token after reload = %q", v)
	}

	qa, err := createEnvironment(c, "qa")
	if err != nil {
		t.Fatal(err)
	}
	if _, err := os.Stat(filepath.Join(envDir, "qa.yml")); err != nil {
		t.Fatal(err)
	}
	if err := renameEnvironment(c, qa.Name, "prod"); err != nil {
		t.Fatal(err)
	}
	if _, err := os.Stat(filepath.Join(envDir, "prod.yml")); err != nil {
		t.Fatal(err)
	}
	if err := deleteEnvironment(c, "prod"); err != nil {
		t.Fatal(err)
	}
	if _, err := os.Stat(filepath.Join(envDir, "prod.yml")); !os.IsNotExist(err) {
		t.Errorf("prod.yml still exists: %v", err)
	}
}
