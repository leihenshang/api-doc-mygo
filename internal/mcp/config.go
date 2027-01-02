package mcp

import (
	"encoding/json"
	"os"
	"path/filepath"
)

// Config is the JSON file the MCP panel edits. It intentionally excludes the
// token, which lives in settings.json.
type Config struct {
	Roots    []string `json:"roots"`
	Writable bool     `json:"writable"`
	// ReadOnly lists collections that stay read-only even when Writable is on.
	// Empty means every accessible collection may be written.
	ReadOnly []string `json:"readOnly,omitempty"`
}

func LoadConfig(path string) (Config, error) {
	b, err := os.ReadFile(path)
	if err != nil {
		return Config{}, err
	}
	var c Config
	return c, json.Unmarshal(b, &c)
}

func SaveConfig(path string, c Config) error {
	if err := os.MkdirAll(filepath.Dir(path), 0o700); err != nil {
		return err
	}
	b, err := json.MarshalIndent(c, "", "  ")
	if err != nil {
		return err
	}
	// Write a temporary file next to the target and rename it over: a crash
	// mid-write left an empty mcp.json, and an empty whitelist means "every
	// collection is visible" — the failure opened access instead of closing it.
	tmp, err := os.CreateTemp(filepath.Dir(path), "mcp-*.tmp")
	if err != nil {
		return err
	}
	name := tmp.Name()
	cleanup := func() {
		_ = tmp.Close()
		_ = os.Remove(name)
	}
	if _, err := tmp.Write(append(b, '\n')); err != nil {
		cleanup()
		return err
	}
	if err := tmp.Chmod(0o600); err != nil {
		cleanup()
		return err
	}
	if err := tmp.Close(); err != nil {
		_ = os.Remove(name)
		return err
	}
	if err := os.Rename(name, path); err != nil {
		_ = os.Remove(name)
		return err
	}
	return nil
}
