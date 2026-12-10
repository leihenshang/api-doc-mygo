package app

// 内置示例集合落地：首次启动把示例写进配置目录下的 demo-collection，之后从磁盘
// 加载。这样示例集合里的请求可以真正编辑并保存（方案 1），而不是只活在内存里。

import (
	"os"
	"path/filepath"

	"api-doc-mygo/internal/channel"
)

// demoCollectionDir is where the built-in demo is materialized: a folder under
// the user's config directory, per app.
func demoCollectionDir() (string, error) {
	cfg, err := channel.ConfigDir()
	if err != nil {
		return "", err
	}
	return filepath.Join(cfg, channel.AppDir(), "demo-collection"), nil
}

// ensureDemoCollection returns the editable demo collection. On first run it
// writes the in-memory demo to disk and reloads it; later runs load the saved
// copy so edits persist. If anything fails it falls back to the in-memory demo,
// keeping the "no collection is still usable" contract.
func ensureDemoCollection() *collection {
	dir, err := demoCollectionDir()
	if err != nil {
		return demoCollection()
	}
	if _, err := os.Stat(filepath.Join(dir, "opencollection.yml")); err == nil {
		if c, lerr := loadCollection(dir); lerr == nil {
			return c
		}
	}
	if err := materializeDemoCollection(dir); err != nil {
		return demoCollection()
	}
	if c, lerr := loadCollection(dir); lerr == nil {
		return c
	}
	return demoCollection()
}

// materializeDemoCollection writes the in-memory demo to dir. Request and
// folder paths come from the request IDs (canonical, language-independent), so
// the on-disk layout is stable whichever UI language built the seed.
func materializeDemoCollection(dir string) error {
	seed := demoCollection()
	seed.Dir = dir
	if err := initCollectionDir(dir, seed.Name); err != nil {
		return err
	}
	for _, env := range seed.Envs {
		if err := saveEnvironment(seed, env); err != nil {
			return err
		}
	}
	var writeFolder func(f *folder) error
	writeFolder = func(f *folder) error {
		rel := folderRelFromRequests(f)
		if rel == "" {
			rel = f.Path
		}
		if err := ensureFolderMeta(filepath.Join(dir, filepath.FromSlash(rel)), filepath.Base(rel), f.Seq); err != nil {
			return err
		}
		for _, r := range f.Requests {
			if err := os.MkdirAll(filepath.Join(dir, filepath.Dir(filepath.FromSlash(r.ID))), 0o755); err != nil {
				return err
			}
			if err := saveRequest(seed, r); err != nil {
				return err
			}
		}
		for _, child := range f.Children {
			if err := writeFolder(child); err != nil {
				return err
			}
		}
		return nil
	}
	for _, f := range seed.Folders {
		if err := writeFolder(f); err != nil {
			return err
		}
	}
	for _, r := range seed.Requests {
		if err := saveRequest(seed, r); err != nil {
			return err
		}
	}
	return nil
}

// folderRelFromRequests derives a folder's path from its first request's ID
// directory, so the folder.yml lands in the same directory as its requests.
func folderRelFromRequests(f *folder) string {
	if f == nil || len(f.Requests) == 0 {
		return ""
	}
	dir := filepath.ToSlash(filepath.Dir(filepath.FromSlash(f.Requests[0].ID)))
	if dir == "." {
		return ""
	}
	return dir
}
