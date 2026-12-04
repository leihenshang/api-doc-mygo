package main

// 请求文件的新建、重命名、删除与移动。

import (
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"strings"

	"gopkg.in/yaml.v3"
)

// The on-disk format lives in api-doc-go-share. internal/explorer adds the
// legacy defaults Mygo needs (notably `enabled` omitted meaning true) and owns
// file IO; the UI models below stay app-specific.
// writeRequestName rewrites only the info.name line, keeping every other
// field (including ones this verification app does not model) untouched.
func writeRequestName(path, name string) error {
	b, err := os.ReadFile(path)
	if err != nil {
		return err
	}
	scalar, err := yaml.Marshal(name)
	if err != nil {
		return err
	}
	value := strings.TrimSpace(string(scalar))
	lines := strings.Split(string(b), "\n")
	inInfo := false
	for i, line := range lines {
		trimmed := strings.TrimSpace(line)
		if !inInfo {
			if trimmed == "info:" {
				inInfo = true
			}
			continue
		}
		// A line starting at column 0 ends the info block.
		if line != "" && line[0] != ' ' && line[0] != '\t' {
			break
		}
		if strings.HasPrefix(trimmed, "name:") {
			indent := line[:len(line)-len(strings.TrimLeft(line, " \t"))]
			lines[i] = indent + "name: " + value
			return os.WriteFile(path, []byte(strings.Join(lines, "\n")), 0o644)
		}
	}
	return errors.New(T("请求文件缺少 info.name"))
}

// createRequest writes a new request file into a folder ("" = collection
// root), choosing a non-colliding name. The caller reloads the collection.
func createRequest(c *collection, folder, name string) (*Request, error) {
	if c == nil || c.Dir == "" {
		return nil, errors.New(T("请先打开磁盘集合再新建请求"))
	}
	folder = strings.Trim(filepath.ToSlash(folder), "/")
	if folder != "" && findFolder(c, folder) == nil {
		return nil, fmt.Errorf(T("分组 %q 不存在"), folder)
	}
	name = strings.TrimSpace(name)
	if name == "" {
		name = T("新建请求")
	}
	if err := validEntryName(name); err != nil {
		return nil, err
	}
	base := name
	for n := 2; ; n++ {
		id := name + ".yml"
		if folder != "" {
			id = folder + "/" + id
		}
		if _, err := os.Stat(filepath.Join(c.Dir, filepath.FromSlash(id))); os.IsNotExist(err) {
			r := newRequest()
			r.ID = id
			r.UID = newPackageUID("request")
			r.Name = name
			r.Folder = folder
			seedRequestDefaults(c, r)
			if err := saveRequest(c, r); err != nil {
				return nil, err
			}
			return r, nil
		}
		name = fmt.Sprintf("%s-%d", base, n)
	}
}

// seedRequestDefaults seeds a new request with the manifest's公共参数:
// default headers become visible rows and a default auth turns into
// "inherit", so the request follows the collection without copying secrets.
func seedRequestDefaults(c *collection, r *Request) {
	if c == nil || r == nil {
		return
	}
	if len(c.DefaultHeaders) > 0 {
		r.Headers = append(cloneKVs(c.DefaultHeaders), r.Headers...)
	}
	if c.DefaultAuth != nil && (r.AuthType == "" || r.AuthType == "none") {
		r.AuthType = "inherit"
		r.DefaultAuth = c.DefaultAuth
	}
}

// renameRequestFile renames the request's YAML file in place and updates
// info.name. The caller reloads the collection afterwards.
func renameRequestFile(c *collection, r *Request, newName string) error {
	if c == nil || c.Dir == "" || r == nil || r.ID == "" {
		return errors.New(T("临时请求不能重命名，请先另存为"))
	}
	newName = strings.TrimSpace(newName)
	if err := validEntryName(newName); err != nil {
		return err
	}
	oldPath := filepath.Join(c.Dir, filepath.FromSlash(r.ID))
	dir := filepath.ToSlash(filepath.Dir(filepath.FromSlash(r.ID)))
	newID := newName + ".yml"
	if dir != "." && dir != "" {
		newID = dir + "/" + newName + ".yml"
	}
	newPath := filepath.Join(c.Dir, filepath.FromSlash(newID))
	if newPath == oldPath {
		if err := writeRequestName(oldPath, newName); err != nil {
			return err
		}
		r.Name = newName
		return nil
	}
	if _, err := os.Stat(newPath); err == nil {
		return fmt.Errorf(T("%q 已存在"), newName)
	}
	if err := os.Rename(oldPath, newPath); err != nil {
		return err
	}
	if err := writeRequestName(newPath, newName); err != nil {
		_ = os.Rename(newPath, oldPath)
		return err
	}
	r.Name, r.ID = newName, newID
	return nil
}

func deleteRequestFile(c *collection, r *Request) error {
	if c == nil || c.Dir == "" || r == nil || r.ID == "" {
		return errors.New(T("临时请求没有可删除的文件"))
	}
	_, err := moveToTrash(c, r.ID)
	return err
}

// moveRequestFile moves a request into another folder ("" is the collection
// root) without rewriting its YAML, so unknown fields and metadata survive.
// The caller reloads the collection after a successful move.
func moveRequestFile(c *collection, r *Request, targetFolder string) (string, error) {
	if c == nil || c.Dir == "" || r == nil || r.ID == "" {
		return "", errors.New(T("临时请求不能移动，请先另存为"))
	}
	targetFolder = strings.Trim(filepath.ToSlash(targetFolder), "/")
	if targetFolder != "" && findFolder(c, targetFolder) == nil {
		return "", fmt.Errorf(T("目标分组 %q 不存在"), targetFolder)
	}
	if targetFolder == strings.Trim(filepath.ToSlash(r.Folder), "/") {
		return r.ID, nil
	}
	name := filepath.Base(filepath.FromSlash(r.ID))
	newID := name
	if targetFolder != "" {
		newID = targetFolder + "/" + name
	}
	oldPath := filepath.Join(c.Dir, filepath.FromSlash(r.ID))
	newPath := filepath.Join(c.Dir, filepath.FromSlash(newID))
	if _, err := os.Stat(newPath); err == nil {
		return "", fmt.Errorf(T("目标分组已有同名文件 %q"), name)
	}
	if err := os.Rename(oldPath, newPath); err != nil {
		return "", err
	}
	r.ID = newID
	r.Folder = targetFolder
	return newID, nil
}
