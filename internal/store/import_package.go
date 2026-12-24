package store

// Collection package import helpers: recognize and copy an OpenCollection
// directory or its raw ZIP export, and unpack it without trusting entry paths.

import (
	"archive/zip"
	"fmt"
	"io"
	"io/fs"
	"os"
	"path"
	"path/filepath"
	"strings"

	"api-doc-mygo/internal/i18n"
	"api-doc-mygo/internal/redact"
)

const (
	maxPackageZipEntries = 10000
	maxPackageZipBytes   = 200 << 20
)

// IsCollectionPackage reports whether path is an OpenCollection directory or a
// raw collection ZIP containing opencollection.yml. The caller can route both
// to ImportCollectionPackage without guessing from the format picker.
func IsCollectionPackage(path string) bool {
	info, err := os.Stat(path)
	if err != nil {
		return false
	}
	if info.IsDir() {
		_, err := os.Stat(filepath.Join(path, "opencollection.yml"))
		return err == nil
	}
	zr, err := zip.OpenReader(path)
	if err != nil {
		return false
	}
	defer zr.Close()
	_, ok := zipManifestPrefix(&zr.Reader)
	return ok
}

// zipManifestPrefix finds the common top-level directory of a raw collection
// ZIP: entries are expected under one root folder (as ExportRawZip writes), or
// opencollection.yml can sit at the archive root.
func zipManifestPrefix(zr *zip.Reader) (prefix string, ok bool) {
	top := ""
	hasRootManifest := false
	hasNestedManifest := false
	for _, f := range zr.File {
		name := strings.TrimPrefix(strings.ReplaceAll(f.Name, "\\", "/"), "./")
		name = strings.TrimLeft(name, "/")
		if name == "" {
			continue
		}
		clean := path.Clean(name)
		if clean == "." || clean == ".." || strings.HasPrefix(clean, "../") {
			return "", false
		}
		if strings.EqualFold(clean, "opencollection.yml") {
			hasRootManifest = true
			continue
		}
		first := strings.SplitN(clean, "/", 2)[0]
		if top == "" {
			top = first
		} else if top != first {
			return "", false
		}
		if strings.EqualFold(clean, top+"/opencollection.yml") {
			hasNestedManifest = true
		}
	}
	if hasRootManifest {
		return "", true
	}
	if hasNestedManifest && top != "" {
		return top + "/", true
	}
	return "", false
}

// importCollectionZip extracts a raw collection ZIP into dest, keeping only
// entries under the common root (or the archive root when it carries the
// manifest itself).
func importCollectionZip(src, dest string) error {
	zr, err := zip.OpenReader(src)
	if err != nil {
		return fmt.Errorf(i18n.T("集合 ZIP 解析失败：%w"), err)
	}
	defer zr.Close()
	prefix, ok := zipManifestPrefix(&zr.Reader)
	if !ok {
		return fmt.Errorf("%s", i18n.T("目录里没有 opencollection.yml"))
	}
	if err := os.MkdirAll(dest, 0o755); err != nil {
		return err
	}
	var written int64
	entries := 0
	for _, f := range zr.File {
		name := strings.TrimPrefix(strings.ReplaceAll(f.Name, "\\", "/"), "./")
		name = strings.TrimLeft(name, "/")
		if name == "" || strings.HasSuffix(name, "/") {
			continue
		}
		if f.Mode()&os.ModeSymlink != 0 || !f.Mode().IsRegular() && f.Mode() != 0 {
			continue
		}
		entries++
		if entries > maxPackageZipEntries {
			return fmt.Errorf("%s", i18n.T("集合 ZIP 条目过多"))
		}
		rel := name
		if prefix != "" {
			if !strings.HasPrefix(rel, prefix) {
				continue
			}
			rel = strings.TrimPrefix(rel, prefix)
		}
		clean := path.Clean(rel)
		if clean == "." || clean == ".." || strings.HasPrefix(clean, "../") || strings.HasPrefix(clean, "/") {
			continue
		}
		relOS := filepath.FromSlash(clean)
		if strings.ContainsRune(relOS, ':') {
			continue
		}
		// Legacy application-level globals are not imported: the file is no
		// longer read by the loader and may hold old secret values.
		if !strings.Contains(clean, "/") {
			if lower := strings.ToLower(clean); lower == "globals.yml" || lower == "globals.yaml" {
				continue
			}
		}
		target := filepath.Join(dest, relOS)
		if !redact.Under(target, dest) {
			continue
		}
		if err := os.MkdirAll(filepath.Dir(target), 0o755); err != nil {
			return err
		}
		rc, err := f.Open()
		if err != nil {
			return err
		}
		out, err := os.OpenFile(target, os.O_CREATE|os.O_WRONLY|os.O_TRUNC, 0o644)
		if err != nil {
			rc.Close()
			return err
		}
		n, copyErr := io.Copy(out, io.LimitReader(rc, maxPackageZipBytes-written+1))
		closeErr := out.Close()
		rc.Close()
		if copyErr != nil {
			return copyErr
		}
		if closeErr != nil {
			return closeErr
		}
		written += n
		if written > maxPackageZipBytes {
			return fmt.Errorf("%s", i18n.T("集合 ZIP 解压后过大"))
		}
	}
	return nil
}

// copyCollectionDir copies a collection directory without its local state,
// sync metadata, secrets, trash or symlinks.
func copyCollectionDir(src, dest string) error {
	return filepath.WalkDir(src, func(p string, d fs.DirEntry, walkErr error) error {
		if walkErr != nil {
			return walkErr
		}
		rel, err := filepath.Rel(src, p)
		if err != nil {
			return err
		}
		if rel == "." {
			return os.MkdirAll(dest, 0o755)
		}
		if d.Type()&os.ModeSymlink != 0 {
			if d.IsDir() {
				return filepath.SkipDir
			}
			return nil
		}
		relSlash := filepath.ToSlash(rel)
		if rawExportSkipped(relSlash, d.IsDir()) {
			if d.IsDir() {
				return filepath.SkipDir
			}
			return nil
		}
		target := filepath.Join(dest, rel)
		if !redact.Under(target, dest) {
			return fmt.Errorf("导入条目越界: %s", relSlash)
		}
		if d.IsDir() {
			return os.MkdirAll(target, 0o755)
		}
		info, err := d.Info()
		if err != nil {
			return err
		}
		if !info.Mode().IsRegular() {
			return nil
		}
		b, err := os.ReadFile(p)
		if err != nil {
			return err
		}
		if err := os.MkdirAll(filepath.Dir(target), 0o755); err != nil {
			return err
		}
		return os.WriteFile(target, b, info.Mode().Perm())
	})
}

// packageSkipNormalize reports paths the normalizer must leave untouched: env
// variable files, legacy global files (ignored by the loader now), assets,
// trash and other non-collection state.
func packageSkipNormalize(rel string) bool {
	rel = strings.TrimPrefix(filepath.ToSlash(rel), "./")
	if rel == "" {
		return false
	}
	first := strings.SplitN(rel, "/", 2)[0]
	switch first {
	case "environments", "assets", "examples", "protos":
		return true
	}
	if strings.HasPrefix(first, ".") {
		return true
	}
	lower := strings.ToLower(filepath.Base(rel))
	switch lower {
	case "opencollection.yml", "opencollection.yaml", "field_mappings.yml":
		return true
	case "globals.yml", "globals.yaml":
		// Only a root-level legacy global file is ignored; a request that
		// happens to be named globals.yml inside a folder is a normal request
		// and must still be normalized with a fresh uid.
		return !strings.Contains(rel, "/")
	}
	return strings.Contains(lower, ".secrets.") || strings.HasSuffix(lower, ".local.yml")
}
