package store

import (
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"sort"
	"strings"
	"time"

	"api-doc-mygo/internal/i18n"
)

const exampleDefaultFile = "default"

func ExamplesDir(c *collection, r *Request) string {
	if c == nil || c.Dir == "" || r == nil || r.ID == "" {
		return ""
	}
	id := strings.TrimSuffix(filepath.ToSlash(r.ID), filepath.Ext(r.ID))
	return filepath.Join(c.Dir, "examples", filepath.FromSlash(id))
}

func LoadResponseExamples(c *collection, r *Request) []responseExample {
	dir := ExamplesDir(c, r)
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
		path := filepath.Join(dir, e.Name())
		b, err := os.ReadFile(path)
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
		if ex.UID == "" {
			// Files written before examples had a UID keep working: mint one
			// and write it back so rename, default and sync stay stable.
			ex.UID = NewPackageUID("example")
			if data, err := json.MarshalIndent(ex, "", "  "); err == nil {
				_ = os.WriteFile(path, data, 0o644)
			}
		}
		out = append(out, ex)
	}
	sort.SliceStable(out, func(i, j int) bool { return out[i].SavedAt.After(out[j].SavedAt) })
	return out
}

func FindResponseExample(c *collection, r *Request, idOrName string) *responseExample {
	for _, ex := range LoadResponseExamples(c, r) {
		if ex.UID == idOrName || ex.Name == idOrName {
			ex := ex
			return &ex
		}
	}
	return nil
}

func ResponseExampleDefault(c *collection, r *Request) string {
	dir := ExamplesDir(c, r)
	if dir == "" {
		return ""
	}
	b, err := os.ReadFile(filepath.Join(dir, exampleDefaultFile))
	if err != nil {
		return ""
	}
	return strings.TrimSpace(string(b))
}

func SetResponseExampleDefault(c *collection, r *Request, uid string) error {
	dir := ExamplesDir(c, r)
	if dir == "" {
		return errors.New(i18n.T("临时请求没有示例目录，请先另存为"))
	}
	uid = strings.TrimSpace(uid)
	if uid == "" {
		err := os.Remove(filepath.Join(dir, exampleDefaultFile))
		if err != nil && !os.IsNotExist(err) {
			return err
		}
		return nil
	}
	if FindResponseExample(c, r, uid) == nil {
		return errors.New(i18n.T("示例不存在"))
	}
	if err := os.MkdirAll(dir, 0o755); err != nil {
		return err
	}
	return os.WriteFile(filepath.Join(dir, exampleDefaultFile), []byte(uid), 0o644)
}

func SaveResponseExample(c *collection, r *Request, name, note string, res *result) (responseExample, error) {
	dir := ExamplesDir(c, r)
	if dir == "" {
		return responseExample{}, errors.New(i18n.T("临时请求没有示例目录，请先另存为"))
	}
	if res == nil {
		return responseExample{}, errors.New(i18n.T("当前没有可保存的响应"))
	}
	existing := LoadResponseExamples(c, r)
	name = strings.TrimSpace(name)
	if name == "" {
		name = fmt.Sprintf("%d-%s", res.Status, time.Now().Format("20060102-150405"))
	}
	for _, ex := range existing {
		if strings.EqualFold(ex.Name, name) {
			return responseExample{}, fmt.Errorf(i18n.T("示例名称 %q 已存在"), name)
		}
	}
	if err := os.MkdirAll(dir, 0o755); err != nil {
		return responseExample{}, err
	}
	ex := responseExample{
		UID: NewPackageUID("example"), Name: name, Note: strings.TrimSpace(note),
		Status: res.Status, StatusText: res.StatusText, ContentType: res.ContentType,
		Body: res.Body, SavedAt: time.Now(),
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
	path := filepath.Join(dir, ex.UID+".json")
	if err := os.WriteFile(path, b, 0o644); err != nil {
		return responseExample{}, err
	}
	return ex, nil
}

func RenameResponseExample(c *collection, r *Request, uid, name, note string) error {
	name = strings.TrimSpace(name)
	if name == "" {
		return errors.New(i18n.T("示例名称不能为空"))
	}
	dir := ExamplesDir(c, r)
	if dir == "" {
		return errors.New(i18n.T("临时请求没有示例目录，请先另存为"))
	}
	for _, ex := range LoadResponseExamples(c, r) {
		if ex.UID != uid && strings.EqualFold(ex.Name, name) {
			return fmt.Errorf(i18n.T("示例名称 %q 已存在"), name)
		}
	}
	ex := FindResponseExample(c, r, uid)
	if ex == nil {
		return errors.New(i18n.T("示例不存在"))
	}
	ex.Name, ex.Note = name, strings.TrimSpace(note)
	b, err := json.MarshalIndent(ex, "", "  ")
	if err != nil {
		return err
	}
	path := filepath.Join(dir, uid+".json")
	if _, err := os.Stat(path); err != nil {
		// A migrated file keeps its old name; find the file carrying this UID.
		entries, rerr := os.ReadDir(dir)
		if rerr != nil {
			return rerr
		}
		found := ""
		for _, e := range entries {
			if e.IsDir() || !strings.HasSuffix(e.Name(), ".json") {
				continue
			}
			p := filepath.Join(dir, e.Name())
			var probe responseExample
			if data, err := os.ReadFile(p); err == nil && json.Unmarshal(data, &probe) == nil && probe.UID == uid {
				found = p
				break
			}
		}
		if found == "" {
			return errors.New(i18n.T("示例不存在"))
		}
		path = found
	}
	return os.WriteFile(path, b, 0o644)
}

func DeleteResponseExample(c *collection, r *Request, idOrName string) error {
	dir := ExamplesDir(c, r)
	if dir == "" || strings.TrimSpace(idOrName) == "" {
		return errors.New(i18n.T("没有可删除的示例"))
	}
	ex := FindResponseExample(c, r, idOrName)
	if ex == nil {
		return errors.New(i18n.T("示例不存在"))
	}
	entries, err := os.ReadDir(dir)
	if err != nil {
		return err
	}
	removed := ""
	for _, e := range entries {
		if e.IsDir() || !strings.HasSuffix(e.Name(), ".json") {
			continue
		}
		path := filepath.Join(dir, e.Name())
		var probe responseExample
		if data, err := os.ReadFile(path); err == nil && json.Unmarshal(data, &probe) == nil && probe.UID == ex.UID {
			if err := os.Remove(path); err != nil {
				return err
			}
			removed = path
			break
		}
	}
	if removed == "" {
		return errors.New(i18n.T("示例不存在"))
	}
	if ResponseExampleDefault(c, r) == ex.UID {
		_ = os.Remove(filepath.Join(dir, exampleDefaultFile))
	}
	return nil
}

// WriteResponseExample persists an example pulled from the server, keeping its
// UID. It overwrites the file that already carries that UID, including files
// written before examples used UID-based names.
func WriteResponseExample(c *collection, r *Request, ex responseExample) error {
	dir := ExamplesDir(c, r)
	if dir == "" {
		return errors.New(i18n.T("临时请求没有示例目录，请先另存为"))
	}
	if ex.UID == "" {
		ex.UID = NewPackageUID("example")
	}
	if err := os.MkdirAll(dir, 0o755); err != nil {
		return err
	}
	data, err := json.MarshalIndent(ex, "", "  ")
	if err != nil {
		return err
	}
	path := filepath.Join(dir, ex.UID+".json")
	entries, _ := os.ReadDir(dir)
	for _, e := range entries {
		if e.IsDir() || !strings.HasSuffix(e.Name(), ".json") {
			continue
		}
		p := filepath.Join(dir, e.Name())
		var probe responseExample
		if b, err := os.ReadFile(p); err == nil && json.Unmarshal(b, &probe) == nil && probe.UID == ex.UID {
			path = p
			break
		}
	}
	return os.WriteFile(path, data, 0o644)
}

func ExampleResult(ex responseExample) *result {
	return &result{
		Status: ex.Status, StatusText: ex.StatusText, Body: ex.Body,
		Size: len(ex.Body), ContentType: ex.ContentType, Headers: ex.Headers,
	}
}
