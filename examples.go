package main

import (
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"sort"
	"strings"
	"time"
)

// responseExample is one saved response. It lives under
// <collection>/examples/<request path>/<name>.json, next to the request file's
// logical path, so moving a request keeps its examples discoverable.
type responseExample struct {
	Name        string    `json:"name"`
	Status      int       `json:"status"`
	StatusText  string    `json:"statusText,omitempty"`
	ContentType string    `json:"contentType,omitempty"`
	Headers     []KV      `json:"headers,omitempty"`
	Body        string    `json:"body"`
	SavedAt     time.Time `json:"savedAt"`
}

func examplesDir(c *collection, r *Request) string {
	if c == nil || c.Dir == "" || r == nil || r.ID == "" {
		return ""
	}
	id := strings.TrimSuffix(filepath.ToSlash(r.ID), filepath.Ext(r.ID))
	return filepath.Join(c.Dir, "examples", filepath.FromSlash(id))
}

func loadResponseExamples(c *collection, r *Request) []responseExample {
	dir := examplesDir(c, r)
	if dir == "" {
		return nil
	}
	entries, err := os.ReadDir(dir)
	if err != nil {
		return nil
	}
	var out []responseExample
	for _, e := range entries {
		if e.IsDir() || !strings.HasSuffix(e.Name(), ".json") {
			continue
		}
		b, err := os.ReadFile(filepath.Join(dir, e.Name()))
		if err != nil {
			continue
		}
		var ex responseExample
		if json.Unmarshal(b, &ex) != nil {
			continue
		}
		if ex.Name == "" {
			ex.Name = strings.TrimSuffix(e.Name(), ".json")
		}
		out = append(out, ex)
	}
	sort.SliceStable(out, func(i, j int) bool { return out[i].SavedAt.After(out[j].SavedAt) })
	return out
}

func saveResponseExample(c *collection, r *Request, name string, res *result) (responseExample, error) {
	dir := examplesDir(c, r)
	if dir == "" {
		return responseExample{}, errors.New(T("临时请求没有示例目录，请先另存为"))
	}
	if res == nil {
		return responseExample{}, errors.New(T("当前没有可保存的响应"))
	}
	name = strings.TrimSpace(name)
	if name == "" {
		name = fmt.Sprintf("%d-%s", res.Status, time.Now().Format("20060102-150405"))
	}
	name = strings.NewReplacer("/", "-", "\\", "-", ":", "-").Replace(name)
	if err := os.MkdirAll(dir, 0o755); err != nil {
		return responseExample{}, err
	}
	ex := responseExample{
		Name: name, Status: res.Status, StatusText: res.StatusText,
		ContentType: res.ContentType, Body: res.Body, SavedAt: time.Now(),
	}
	for _, h := range res.Headers {
		if strings.EqualFold(h.Name, "Set-Cookie") {
			continue
		}
		ex.Headers = append(ex.Headers, h)
	}
	b, err := json.MarshalIndent(ex, "", "  ")
	if err != nil {
		return responseExample{}, err
	}
	path := filepath.Join(dir, name+".json")
	if err := os.WriteFile(path, b, 0o644); err != nil {
		return responseExample{}, err
	}
	return ex, nil
}

func deleteResponseExample(c *collection, r *Request, name string) error {
	dir := examplesDir(c, r)
	if dir == "" || strings.TrimSpace(name) == "" {
		return errors.New(T("没有可删除的示例"))
	}
	return os.Remove(filepath.Join(dir, name+".json"))
}

func (ex responseExample) result() *result {
	return &result{
		Status: ex.Status, StatusText: ex.StatusText, Body: ex.Body,
		Size: len(ex.Body), ContentType: ex.ContentType, Headers: ex.Headers,
	}
}
