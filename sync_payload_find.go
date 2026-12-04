package main

// 同步时按 uid 查找请求、分组与文档，以及安全地建目录。

import (
	"strings"
)

// osHostname is a variable so tests can pin the device name.
// findRequestByUID resolves a request by its file uid.
func findRequestByUID(c *collection, uid string) *Request {
	if uid == "" {
		return nil
	}
	for _, r := range allRequests(c) {
		if r.UID == uid {
			return r
		}
	}
	return nil
}

// findFolderByUID resolves a folder by its folder.yml uid.
func findFolderByUID(c *collection, uid string) *folder {
	if c == nil || uid == "" {
		return nil
	}
	var walk func([]*folder) *folder
	walk = func(folders []*folder) *folder {
		for _, f := range folders {
			if f.UID == uid {
				return f
			}
			if found := walk(f.Children); found != nil {
				return found
			}
		}
		return nil
	}
	return walk(c.Folders)
}

// findDocByUID resolves a document by its frontmatter uid.
func findDocByUID(c *collection, uid string) *mdDoc {
	if c == nil || uid == "" {
		return nil
	}
	for _, d := range allDocs(c) {
		if d.ID == uid {
			return d
		}
	}
	return nil
}

// safeEntryName strips path separators and characters the filesystem refuses,
// so a server-provided name can be used as a file name.
func safeEntryName(name string) string {
	name = strings.TrimSpace(name)
	replacer := strings.NewReplacer("/", "-", "\\", "-", ":", "-", "*", "-", "?", "-", "\"", "-", "<", "-", ">", "-", "|", "-")
	name = replacer.Replace(name)
	name = strings.Trim(name, ". ")
	if name == "" {
		return T("未命名")
	}
	if len([]rune(name)) > 60 {
		name = string([]rune(name)[:60])
	}
	return name
}

// createFolderForSync wraps createFolder, tolerating an existing directory:
// two devices creating the same folder must not fail the whole pull.
func createFolderForSync(c *collection, parent, name string) (string, error) {
	rel, err := createFolder(c, parent, name)
	if err == nil {
		return rel, nil
	}
	rel = name
	if parent != "" {
		rel = parent + "/" + name
	}
	if findFolder(c, rel) != nil {
		return rel, nil
	}
	return "", err
}
