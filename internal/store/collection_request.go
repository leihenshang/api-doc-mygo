package store

// 请求文件的新建、重命名、删除与移动。

import (
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"strings"

	"api-doc-mygo/internal/i18n"
	"gopkg.in/yaml.v3"
)

// The on-disk format lives in api-doc-go-share. internal/explorer adds the
// legacy defaults Mygo needs (notably `enabled` omitted meaning true) and owns
// file IO; the UI models below stay app-specific.
// WriteRequestName rewrites only the info.name line, keeping every other
// field (including ones this verification app does not model) untouched.
func WriteRequestName(path, name string) error {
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
	return errors.New(i18n.T("请求文件缺少 info.name"))
}

// CreateRequest writes a new request file into a folder ("" = collection
// root), choosing a non-colliding name. The caller reloads the collection.
func CreateRequest(c *collection, folder, name string) (*Request, error) {
	if c == nil || c.Dir == "" {
		return nil, errors.New(i18n.T("请先打开磁盘集合再新建请求"))
	}
	folder = strings.Trim(filepath.ToSlash(folder), "/")
	if folder != "" && FindFolder(c, folder) == nil {
		return nil, fmt.Errorf(i18n.T("分组 %q 不存在"), folder)
	}
	name = strings.TrimSpace(name)
	if name == "" {
		name = i18n.T("新建请求")
	}
	if err := ValidEntryName(name); err != nil {
		return nil, err
	}
	base := name
	for n := 2; ; n++ {
		id := name + ".yml"
		if folder != "" {
			id = folder + "/" + id
		}
		if _, err := os.Stat(filepath.Join(c.Dir, filepath.FromSlash(id))); os.IsNotExist(err) {
			r := NewRequest()
			r.ID = id
			r.UID = NewPackageUID("request")
			r.Name = name
			r.Folder = folder
			// A new request takes the next seq in its container, after any
			// folder or document already there; leaving it at 0 put every new
			// request above the folders.
			r.Seq = NextSeq(c, folder)
			SeedRequestDefaults(c, r)
			if err := SaveRequest(c, r); err != nil {
				return nil, err
			}
			return r, nil
		}
		name = fmt.Sprintf("%s-%d", base, n)
	}
}

// SeedRequestDefaults seeds a new request with the manifest's公共参数:
// default headers become visible rows and a default auth turns into
// "inherit", so the request follows the collection without copying secrets.
func SeedRequestDefaults(c *collection, r *Request) {
	if c == nil || r == nil {
		return
	}
	s := collectionScope(c)
	if len(s.Headers) > 0 {
		r.Headers = append(CloneKVs(s.Headers), r.Headers...)
	}
	if len(s.Params) > 0 {
		r.Params = append(CloneKVs(s.Params), r.Params...)
	}
	if s.Auth != nil && (r.AuthType == "" || r.AuthType == "none") {
		r.AuthType = "inherit"
		r.DefaultAuth = s.Auth
	}
	// Keep the collection-level variable snapshot in step with the scope settings
	// for requests built outside LoadCollection.
	if len(s.Vars) > 0 {
		r.CollectionVars = CloneKVs(s.Vars)
	}
}

// RenameRequestFile renames the request's YAML file in place and updates
// info.name. The caller reloads the collection afterwards.
func RenameRequestFile(c *collection, r *Request, newName string) error {
	if c == nil || c.Dir == "" || r == nil || r.ID == "" {
		return errors.New(i18n.T("临时请求不能重命名，请先另存为"))
	}
	newName = strings.TrimSpace(newName)
	if err := ValidEntryName(newName); err != nil {
		return err
	}
	oldID := r.ID
	oldPath := filepath.Join(c.Dir, filepath.FromSlash(r.ID))
	dir := filepath.ToSlash(filepath.Dir(filepath.FromSlash(r.ID)))
	newID := newName + ".yml"
	if dir != "." && dir != "" {
		newID = dir + "/" + newName + ".yml"
	}
	newPath := filepath.Join(c.Dir, filepath.FromSlash(newID))
	if newPath == oldPath {
		if err := WriteRequestName(oldPath, newName); err != nil {
			return err
		}
		r.Name = newName
		return nil
	}
	if _, err := os.Stat(newPath); err == nil {
		return fmt.Errorf(i18n.T("%q 已存在"), newName)
	}
	if err := os.Rename(oldPath, newPath); err != nil {
		return err
	}
	if err := WriteRequestName(newPath, newName); err != nil {
		_ = os.Rename(newPath, oldPath)
		return err
	}
	UpdateEditHistoryRel(c, oldID, newID, r.UID)
	r.Name, r.ID = newName, newID
	return nil
}

func DeleteRequestFile(c *collection, r *Request) error {
	if c == nil || c.Dir == "" || r == nil || r.ID == "" {
		return errors.New(i18n.T("临时请求没有可删除的文件"))
	}
	_, err := MoveToTrash(c, r.ID)
	if err == nil {
		InvalidateRequest(filepath.Join(c.Dir, filepath.FromSlash(r.ID)))
	}
	return err
}

// MoveRequestFile moves a request into another folder ("" is the collection
// root) without rewriting its YAML, so unknown fields and metadata survive.
// The caller reloads the collection after a successful move.
func MoveRequestFile(c *collection, r *Request, targetFolder string) (string, error) {
	if c == nil || c.Dir == "" || r == nil || r.ID == "" {
		return "", errors.New(i18n.T("临时请求不能移动，请先另存为"))
	}
	targetFolder = strings.Trim(filepath.ToSlash(targetFolder), "/")
	if targetFolder != "" && FindFolder(c, targetFolder) == nil {
		return "", fmt.Errorf(i18n.T("目标分组 %q 不存在"), targetFolder)
	}
	if targetFolder == strings.Trim(filepath.ToSlash(r.Folder), "/") {
		return r.ID, nil
	}
	name := filepath.Base(filepath.FromSlash(r.ID))
	newID := name
	if targetFolder != "" {
		newID = targetFolder + "/" + name
	}
	oldID := r.ID
	oldPath := filepath.Join(c.Dir, filepath.FromSlash(r.ID))
	newPath := filepath.Join(c.Dir, filepath.FromSlash(newID))
	if _, err := os.Stat(newPath); err == nil {
		return "", fmt.Errorf(i18n.T("目标分组已有同名文件 %q"), name)
	}
	if err := os.Rename(oldPath, newPath); err != nil {
		return "", err
	}
	UpdateEditHistoryRel(c, oldID, newID, r.UID)
	// 旧路径已不存在，新路径是本次新写的：两个缓存条目都不能再用。
	InvalidateRequest(oldPath)
	InvalidateRequest(newPath)
	r.ID = newID
	r.Folder = targetFolder
	return newID, nil
}

// MoveRequestBetweenCollections moves a request file from one collection to
// another, preserving its YAML and returning the destination-relative id.
func MoveRequestBetweenCollections(srcCol *collection, r *Request, dstCol *collection, targetFolder string) (string, error) {
	if srcCol == nil || dstCol == nil || srcCol.Dir == "" || dstCol.Dir == "" {
		return "", errors.New(i18n.T("跨根移动需要两个磁盘集合"))
	}
	if r == nil || r.ID == "" {
		return "", errors.New(i18n.T("临时请求不能移动，请先另存为"))
	}
	targetFolder = strings.Trim(filepath.ToSlash(targetFolder), "/")
	if targetFolder != "" {
		if _, err := EnsureFolderPath(dstCol, targetFolder); err != nil {
			return "", err
		}
	}
	name := filepath.Base(filepath.FromSlash(r.ID))
	newID := name
	if targetFolder != "" {
		newID = targetFolder + "/" + name
	}
	oldPath := filepath.Join(srcCol.Dir, filepath.FromSlash(r.ID))
	newPath := filepath.Join(dstCol.Dir, filepath.FromSlash(newID))
	if _, err := os.Stat(newPath); err == nil {
		return "", fmt.Errorf(i18n.T("目标分组已有同名文件 %q"), name)
	}
	if err := os.MkdirAll(filepath.Dir(newPath), 0o755); err != nil {
		return "", err
	}
	if err := os.Rename(oldPath, newPath); err != nil {
		return "", err
	}
	InvalidateRequest(oldPath)
	InvalidateRequest(newPath)
	r.ID = newID
	r.Folder = targetFolder
	return newID, nil
}
