package store

// 原始集合导出：按磁盘文件复制或打包，保留 YAML、文档和 assets 的原文。
// 导出的目录可以直接作为集合重新打开，不需要先导入转换。

import (
	"archive/zip"
	"fmt"
	"io"
	"io/fs"
	"os"
	"path/filepath"
	"strings"
	"time"

	"api-doc-mygo/internal/i18n"
)

type rawExportEntry struct {
	rel     string
	isDir   bool
	mode    fs.FileMode
	modTime time.Time
}

func rawExportSkipped(rel string, isDir bool) bool {
	name := rel
	if i := strings.LastIndexByte(rel, '/'); i >= 0 {
		name = rel[i+1:]
	}
	switch name {
	case ".sync.json", ".sync-deletes.json", ".sync.lock", ".sync-undo.json", ".DS_Store":
		return true
	}
	if strings.HasSuffix(name, ".secrets.yml") || strings.HasSuffix(name, ".local.yml") {
		return true
	}
	// .history 是集合内的本地副本目录，目录本身及其下的文件都不进导出包。
	if strings.HasPrefix(strings.ReplaceAll(rel, "\\", "/"), historyDirName+"/") {
		return true
	}
	// .mcp-batches 是文档导入批次记录，也属于集合内的本地状态。
	if strings.HasPrefix(strings.ReplaceAll(rel, "\\", "/"), ".mcp-batches/") {
		return true
	}
	// Legacy application-level global files are no longer part of a collection;
	// a copied or exported package must not carry them (or their old secrets).
	if !strings.Contains(strings.ReplaceAll(rel, "\\", "/"), "/") {
		if lower := strings.ToLower(name); lower == "globals.yml" || lower == "globals.yaml" {
			return true
		}
	}
	if isDir {
		switch name {
		case ".git", ".trash", ".conflicts", ".history", ".mcp-batches", "node_modules", "examples":
			return true
		}
	}
	return false
}

// Snapshot before creating the destination so a directory export cannot walk
// into the copy it is writing.
func rawExportEntries(c *collection) ([]rawExportEntry, error) {
	if c == nil || c.Dir == "" {
		return nil, fmt.Errorf("%s", i18n.T("集合没有可导出的目录"))
	}
	var entries []rawExportEntry
	err := filepath.WalkDir(c.Dir, func(p string, d fs.DirEntry, walkErr error) error {
		if walkErr != nil {
			return walkErr
		}
		rel, err := filepath.Rel(c.Dir, p)
		if err != nil {
			return err
		}
		if rel == "." {
			return nil
		}
		// A link can point outside the collection; copying it would either
		// leak another directory or create a broken entry in the archive.
		if d.Type()&os.ModeSymlink != 0 {
			if d.IsDir() {
				return filepath.SkipDir
			}
			return nil
		}
		rel = filepath.ToSlash(rel)
		if rel == ".." || strings.HasPrefix(rel, "../") {
			return fmt.Errorf("导出条目越出集合目录: %s", rel)
		}
		if rawExportSkipped(rel, d.IsDir()) {
			if d.IsDir() {
				return filepath.SkipDir
			}
			return nil
		}
		info, err := d.Info()
		if err != nil {
			return err
		}
		if info.IsDir() || info.Mode().IsRegular() {
			entries = append(entries, rawExportEntry{rel: rel, isDir: info.IsDir(), mode: info.Mode(), modTime: info.ModTime()})
		}
		return nil
	})
	return entries, err
}

// ExportRawZip writes the collection into w. Every entry starts with the
// collection name, so unpacking produces one directly usable collection.
func ExportRawZip(c *collection, w io.Writer) error {
	if c == nil || c.Dir == "" {
		return fmt.Errorf("%s", i18n.T("集合没有可导出的目录"))
	}
	entries, err := rawExportEntries(c)
	if err != nil {
		return err
	}
	root := zipDirName(c.Name)
	zw := zip.NewWriter(w)
	dir := &zip.FileHeader{Name: root + "/", Method: zip.Deflate}
	dir.SetMode(os.ModeDir | 0o755)
	if _, err := zw.CreateHeader(dir); err != nil {
		return err
	}
	for _, e := range entries {
		h := &zip.FileHeader{Name: root + "/" + e.rel, Method: zip.Deflate}
		h.SetModTime(e.modTime)
		if e.isDir {
			h.Name += "/"
			h.SetMode(os.ModeDir | e.mode.Perm())
		} else {
			h.SetMode(e.mode)
		}
		out, err := zw.CreateHeader(h)
		if err != nil {
			return err
		}
		if e.isDir {
			continue
		}
		if err := copyRawFileToWriter(filepath.Join(c.Dir, filepath.FromSlash(e.rel)), out); err != nil {
			return err
		}
	}
	return zw.Close()
}

// ExportRawDir copies the collection into parent/<collection name> and returns
// that directory. An existing target is never overwritten.
func ExportRawDir(c *collection, parent string) (string, error) {
	if c == nil || c.Dir == "" {
		return "", fmt.Errorf("%s", i18n.T("集合没有可导出的目录"))
	}
	parent, err := filepath.Abs(parent)
	if err != nil {
		return "", err
	}
	src, err := filepath.Abs(c.Dir)
	if err != nil {
		return "", err
	}
	name := zipDirName(c.Name)
	target := filepath.Join(parent, name)
	if rel, err := filepath.Rel(src, target); err == nil && rel != ".." && !strings.HasPrefix(rel, ".."+string(filepath.Separator)) {
		return "", fmt.Errorf("%s", i18n.T("导出目录不能放在集合里面"))
	}
	if _, err := os.Stat(target); err == nil {
		return "", fmt.Errorf("%s: %s", i18n.T("导出目录已存在"), name)
	} else if !os.IsNotExist(err) {
		return "", err
	}
	entries, err := rawExportEntries(c)
	if err != nil {
		return "", err
	}
	if err := os.MkdirAll(target, 0o755); err != nil {
		return "", err
	}
	for _, e := range entries {
		dst := filepath.Join(target, filepath.FromSlash(e.rel))
		inside, err := filepath.Rel(target, dst)
		if err != nil || inside == ".." || strings.HasPrefix(inside, ".."+string(filepath.Separator)) {
			return "", fmt.Errorf("导出条目越界: %s", e.rel)
		}
		if e.isDir {
			if err := os.MkdirAll(dst, e.mode.Perm()|0o700); err != nil {
				return "", err
			}
			continue
		}
		if err := os.MkdirAll(filepath.Dir(dst), 0o755); err != nil {
			return "", err
		}
		if err := copyRawFileToFile(filepath.Join(src, filepath.FromSlash(e.rel)), dst, e.mode.Perm()); err != nil {
			return "", err
		}
	}
	return target, nil
}

func copyRawFileToWriter(src string, dst io.Writer) error {
	in, err := os.Open(src)
	if err != nil {
		return err
	}
	_, copyErr := io.Copy(dst, in)
	closeErr := in.Close()
	if copyErr != nil {
		return copyErr
	}
	return closeErr
}

func copyRawFileToFile(src, dst string, perm fs.FileMode) error {
	out, err := os.OpenFile(dst, os.O_CREATE|os.O_EXCL|os.O_WRONLY, perm.Perm())
	if err != nil {
		return err
	}
	in, err := os.Open(src)
	if err != nil {
		closeErr := out.Close()
		if closeErr != nil {
			return fmt.Errorf("%v; %w", err, closeErr)
		}
		return err
	}
	_, copyErr := io.Copy(out, in)
	inErr := in.Close()
	outErr := out.Close()
	if copyErr != nil {
		return copyErr
	}
	if inErr != nil {
		return inErr
	}
	return outErr
}
