package store

// 分组的新建、克隆、重命名、删除与跨集合移动。

import (
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"time"

	"api-doc-mygo/internal/explorer"
	"api-doc-mygo/internal/i18n"
)

// The on-disk format lives in api-doc-go-share. internal/explorer adds the
// legacy defaults Mygo needs (notably `enabled` omitted meaning true) and owns
// file IO; the UI models below stay app-specific.
// NextSeq returns the next info.seq for a new item inside one container. The
// tree sorts folders, requests and documents together by seq, so all three must
// draw from the same pool: counting only a folder's siblings gave every new
// request a seq of 1 while folders were already at 1, and equal seq falls back
// to name order, which is not the order the user created things in.
func NextSeq(c *collection, parent string) int {
	seq := 1
	take := func(n int) {
		if n >= seq {
			seq = n + 1
		}
	}
	var folders []*folder
	var reqs []*Request
	var docs []*mdDoc
	if parent == "" {
		if c == nil {
			return seq
		}
		folders, reqs, docs = c.Folders, c.Requests, c.Docs
	} else if f := FindFolder(c, parent); f != nil {
		folders, reqs, docs = f.Children, f.Requests, f.Docs
	}
	for _, f := range folders {
		take(f.Seq)
	}
	for _, r := range reqs {
		take(r.Seq)
	}
	for _, d := range docs {
		take(d.Seq)
	}
	return seq
}

// NextFolderSeq returns the next info.seq among a folder's siblings.
func NextFolderSeq(c *collection, parent string) int {
	seq := 1
	var siblings []*folder
	if parent == "" {
		siblings = c.Folders
	} else if f := FindFolder(c, parent); f != nil {
		siblings = f.Children
	}
	for _, f := range siblings {
		if f.Seq >= seq {
			seq = f.Seq + 1
		}
	}
	return seq
}

// CreateFolder makes a real folder with a folder.yml and returns its path
// relative to the collection root. The caller reloads the collection.
func CreateFolder(c *collection, parent, name string) (string, error) {
	if c == nil || c.Dir == "" {
		return "", errors.New(i18n.T("请先打开磁盘集合再新建分组"))
	}
	name = strings.TrimSpace(name)
	if err := ValidEntryName(name); err != nil {
		return "", err
	}
	parent = strings.Trim(filepath.ToSlash(parent), "/")
	rel := name
	if parent != "" {
		if FindFolder(c, parent) == nil {
			return "", fmt.Errorf(i18n.T("父分组 %q 不存在"), parent)
		}
		rel = parent + "/" + name
	}
	dir := filepath.Join(c.Dir, filepath.FromSlash(rel))
	if _, err := os.Stat(dir); err == nil {
		return "", fmt.Errorf(i18n.T("分组 %q 已存在"), name)
	}
	if err := os.MkdirAll(dir, 0o755); err != nil {
		return "", err
	}
	ff := &explorer.FolderFile{}
	ff.Info.Name = name
	ff.Info.Type = "folder"
	ff.Info.Seq = NextFolderSeq(c, parent)
	ff.Meta.UID = NewPackageUID("folder")
	if err := explorer.WriteFolder(filepath.Join(dir, "folder.yml"), ff); err != nil {
		return "", err
	}
	return rel, nil
}

// EnsureFolderPath creates every missing directory in a collection-relative
// path and gives each level a folder.yml with a uid, so imports and moves can
// take a full path without walking the tree first. An existing directory is
// reused; the empty path or "." is the collection root and returns nil.
func EnsureFolderPath(c *collection, path string) (*folder, error) {
	if c == nil || c.Dir == "" {
		return nil, errors.New(i18n.T("请先打开磁盘集合再新建分组"))
	}
	path = strings.Trim(filepath.ToSlash(strings.TrimSpace(path)), "/")
	if path == "" || path == "." {
		return nil, nil
	}
	cur := ""
	for _, seg := range strings.Split(path, "/") {
		if seg == "" || seg == "." || seg == ".." {
			return nil, fmt.Errorf(i18n.T("分组路径不合法：%s"), path)
		}
		if err := ValidEntryName(seg); err != nil {
			return nil, err
		}
		parent := cur
		if cur == "" {
			cur = seg
		} else {
			cur += "/" + seg
		}
		dir := filepath.Join(c.Dir, filepath.FromSlash(cur))
		if !pathUnderRoot(dir, c.Dir) {
			return nil, fmt.Errorf(i18n.T("分组路径不合法：%s"), path)
		}
		if info, err := os.Stat(dir); err == nil {
			if !info.IsDir() {
				return nil, fmt.Errorf(i18n.T("路径被文件占用：%s"), cur)
			}
		} else if os.IsNotExist(err) {
			if err := os.MkdirAll(dir, 0o755); err != nil {
				return nil, err
			}
		} else {
			return nil, err
		}
		f := EnsureFolder(c, cur)
		if f == nil {
			return nil, fmt.Errorf(i18n.T("无法创建分组：%s"), cur)
		}
		metaPath := filepath.Join(dir, "folder.yml")
		ff, rerr := explorer.ReadFolder(metaPath)
		if rerr != nil || ff.Meta.UID == "" {
			seq := f.Seq
			if seq <= 0 {
				seq = NextFolderSeq(c, parent)
			}
			if err := EnsureFolderMeta(dir, seg, seq); err != nil {
				return nil, err
			}
			ff, rerr = explorer.ReadFolder(metaPath)
		}
		if rerr == nil && ff != nil {
			if ff.Meta.UID != "" {
				f.UID = ff.Meta.UID
			}
			if ff.Info.Name != "" {
				f.Name = ff.Info.Name
			}
			if ff.Info.Seq > 0 {
				f.Seq = ff.Info.Seq
			}
		}
	}
	return FindFolder(c, path), nil
}

// pathUnderRoot reports whether target is inside root (or equal to it).
func pathUnderRoot(target, root string) bool {
	rel, err := filepath.Rel(filepath.Clean(root), filepath.Clean(target))
	if err != nil {
		return false
	}
	return rel != ".." && !strings.HasPrefix(rel, ".."+string(filepath.Separator)) && !filepath.IsAbs(rel)
}

// SetFolderSeq writes one folder's info.seq. Reordering the tree writes every
// sibling's new seq, and folders share the container with requests and
// documents, so leaving them out made a mixed drag look applied while the
// folder kept its old number and won the tie by name.
func SetFolderSeq(c *collection, f *folder, seq int) error {
	if c == nil || f == nil || c.Dir == "" {
		return fmt.Errorf("%s", i18n.T("没有集合"))
	}
	dir := filepath.Join(c.Dir, filepath.FromSlash(f.Path))
	file := filepath.Join(dir, "folder.yml")
	ff, err := explorer.ReadFolder(file)
	if err != nil {
		// A folder without folder.yml is legal (the name falls back to the
		// directory), so start from an empty one rather than fail the reorder.
		ff = &explorer.FolderFile{}
	}
	if ff.Info.Name == "" {
		ff.Info.Name = f.Name
	}
	ff.Info.Type = "folder"
	ff.Info.Seq = seq
	return explorer.WriteFolder(file, ff)
}

// CloneFolder deep-copies a folder, gives every copied folder/request/doc a
// fresh uid, and returns the new folder's collection-relative path.
func CloneFolder(c *collection, src *folder) (string, error) {
	if c == nil || c.Dir == "" || src == nil || src.Path == "" {
		return "", errors.New(i18n.T("没有可克隆的分组"))
	}
	parent := filepath.ToSlash(filepath.Dir(filepath.FromSlash(src.Path)))
	if parent == "." {
		parent = ""
	}
	base := src.Name + i18n.T(" 副本")
	name := base
	for n := 2; ; n++ {
		rel := name
		if parent != "" {
			rel = parent + "/" + name
		}
		if FindFolder(c, rel) == nil {
			break
		}
		name = fmt.Sprintf("%s-%d", base, n)
	}
	destRel := name
	if parent != "" {
		destRel = parent + "/" + name
	}
	srcDir := filepath.Join(c.Dir, filepath.FromSlash(src.Path))
	destDir := filepath.Join(c.Dir, filepath.FromSlash(destRel))
	if err := CopyTree(srcDir, destDir); err != nil {
		return "", err
	}
	if err := RewriteCloneUIDs(c, destRel, name); err != nil {
		_ = os.RemoveAll(destDir)
		return "", err
	}
	return destRel, nil
}

func CopyTree(src, dst string) error {
	return filepath.Walk(src, func(path string, info os.FileInfo, err error) error {
		if err != nil {
			return err
		}
		rel, err := filepath.Rel(src, path)
		if err != nil {
			return err
		}
		target := filepath.Join(dst, rel)
		if info.IsDir() {
			return os.MkdirAll(target, info.Mode().Perm())
		}
		b, err := os.ReadFile(path)
		if err != nil {
			return err
		}
		return os.WriteFile(target, b, info.Mode().Perm())
	})
}

func RewriteCloneUIDs(c *collection, rel, rootName string) error {
	rootDir := filepath.Join(c.Dir, filepath.FromSlash(rel))
	return filepath.Walk(rootDir, func(path string, info os.FileInfo, err error) error {
		if err != nil || info.IsDir() {
			return err
		}
		name := info.Name()
		switch {
		case name == "folder.yml":
			ff, err := explorer.ReadFolder(path)
			if err != nil {
				return err
			}
			ff.Meta.UID = fmt.Sprintf("folder-%d", time.Now().UnixNano())
			if filepath.Dir(path) == rootDir {
				ff.Info.Name = rootName
			}
			return explorer.WriteFolder(path, ff)
		case strings.HasSuffix(name, ".yml") || strings.HasSuffix(name, ".yaml"):
			rf, err := explorer.ReadRequest(path)
			if err != nil {
				return err
			}
			rf.Meta.UID = fmt.Sprintf("request-%d", time.Now().UnixNano())
			return explorer.WriteRequest(path, rf)
		case strings.HasSuffix(name, ".md") || strings.HasSuffix(name, ".markdown"):
			d := LoadDocFile(path, "", c.Dir)
			if d == nil {
				return nil
			}
			d.ID = NewDocUID(d.Name)
			return SaveDoc(c, d)
		}
		return nil
	})
}

// MoveFolderBetweenCollections moves a folder directory, preserving its
// contents, and returns the destination-relative path. Cross-device moves fall
// back to a copy followed by removal.
func MoveFolderBetweenCollections(srcCol *collection, srcRel string, dstCol *collection, targetParent string) (string, error) {
	if srcCol == nil || dstCol == nil || srcCol.Dir == "" || dstCol.Dir == "" {
		return "", errors.New(i18n.T("跨根移动需要两个磁盘集合"))
	}
	srcRel = strings.Trim(filepath.ToSlash(srcRel), "/")
	targetParent = strings.Trim(filepath.ToSlash(targetParent), "/")
	if srcRel == "" {
		return "", errors.New(i18n.T("不能移动集合根"))
	}
	if targetParent == srcRel || strings.HasPrefix(targetParent, srcRel+"/") {
		return "", errors.New(i18n.T("不能把分组移动到自身内部"))
	}
	if targetParent != "" && FindFolder(dstCol, targetParent) == nil {
		return "", fmt.Errorf(i18n.T("目标分组 %q 不存在"), targetParent)
	}
	name := filepath.Base(filepath.FromSlash(srcRel))
	destRel := name
	if targetParent != "" {
		destRel = targetParent + "/" + name
	}
	if srcCol == dstCol {
		if destRel == srcRel {
			return srcRel, nil
		}
		if strings.HasPrefix(destRel, srcRel+"/") {
			return "", errors.New(i18n.T("不能把分组移动到自身内部"))
		}
	}
	src := filepath.Join(srcCol.Dir, filepath.FromSlash(srcRel))
	dest := filepath.Join(dstCol.Dir, filepath.FromSlash(destRel))
	if _, err := os.Stat(dest); err == nil {
		return "", fmt.Errorf(i18n.T("目标位置已有同名分组 %q"), name)
	}
	if err := os.MkdirAll(filepath.Dir(dest), 0o755); err != nil {
		return "", err
	}
	if err := os.Rename(src, dest); err != nil {
		if err := CopyTree(src, dest); err != nil {
			return "", err
		}
		if err := os.RemoveAll(src); err != nil {
			return "", err
		}
	}
	return destRel, nil
}

// RenameFolder moves the directory and rewrites folder.yml info.name.
func RenameFolder(c *collection, f *folder, newName string) (string, error) {
	if c == nil || c.Dir == "" || f == nil || f.Path == "" {
		return "", errors.New(i18n.T("没有可重命名的分组"))
	}
	newName = strings.TrimSpace(newName)
	if err := ValidEntryName(newName); err != nil {
		return "", err
	}
	parent := filepath.ToSlash(filepath.Dir(filepath.FromSlash(f.Path)))
	if parent == "." {
		parent = ""
	}
	newRel := newName
	if parent != "" {
		newRel = parent + "/" + newName
	}
	if newRel == f.Path {
		return f.Path, nil
	}
	oldPath := filepath.Join(c.Dir, filepath.FromSlash(f.Path))
	newPath := filepath.Join(c.Dir, filepath.FromSlash(newRel))
	if _, err := os.Stat(newPath); err == nil {
		return "", fmt.Errorf(i18n.T("分组 %q 已存在"), newName)
	}
	if err := os.Rename(oldPath, newPath); err != nil {
		return "", err
	}
	ff, err := explorer.ReadFolder(filepath.Join(newPath, "folder.yml"))
	if err != nil {
		_ = os.Rename(newPath, oldPath)
		return "", err
	}
	ff.Info.Name = newName
	if err := explorer.WriteFolder(filepath.Join(newPath, "folder.yml"), ff); err != nil {
		_ = os.Rename(newPath, oldPath)
		return "", err
	}
	return newRel, nil
}

// DeleteFolder moves a folder into .trash.
func DeleteFolder(c *collection, f *folder) (string, error) {
	if f == nil || f.Path == "" {
		return "", errors.New(i18n.T("没有可删除的分组"))
	}
	return MoveToTrash(c, f.Path)
}
