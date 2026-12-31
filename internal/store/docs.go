package store

import (
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"sort"
	"strings"
	"sync/atomic"

	"api-doc-mygo/internal/i18n"
	"gopkg.in/yaml.v3"
)

var docUIDSeq atomic.Uint64

// Markdown documents live in a collection as .md files with a small YAML
// frontmatter, the same shape api-doc-go uses:
//
//	---
//	uid: 0fd6ab88-...
//	name: 快速开始
//	seq: 1
//	---
//	# 正文
//
// A file without frontmatter is still a document; its uid falls back to the
// path relative to the collection root, and its name to the file name.

type docFrontmatter struct {
	UID  string `yaml:"uid"`
	Name string `yaml:"name"`
	Seq  int    `yaml:"seq"`
}

// SplitFrontmatter separates the YAML header from the body. It returns the
// raw header (without fences) and the body. A file with no closing fence is
// treated as pure body.
func SplitFrontmatter(src string) (head, body string, ok bool) {
	if !strings.HasPrefix(src, "---") {
		return "", src, false
	}
	// The opening fence is on its own line.
	nl := strings.IndexByte(src, '\n')
	if nl < 0 {
		return "", src, false
	}
	rest := src[nl+1:]
	idx := strings.Index(rest, "\n---")
	if idx < 0 {
		return "", src, false
	}
	// Accept the closing fence only at end of line.
	after := idx + len("\n---")
	if after < len(rest) && rest[after] != '\n' && rest[after] != '\r' {
		return "", src, false
	}
	head = rest[:idx]
	body = rest[after:]
	body = strings.TrimPrefix(body, "\r")
	body = strings.TrimPrefix(body, "\n")
	return head, body, true
}

// LoadDocFile reads one .md file as a document. Non-md files and folders
// return nil so callers can scan a directory uniformly.
func LoadDocFile(path, folderPath, root string) *mdDoc {
	name := filepath.Base(path)
	if !strings.HasSuffix(name, ".md") && !strings.HasSuffix(name, ".markdown") {
		return nil
	}
	b, err := os.ReadFile(path)
	if err != nil {
		return nil
	}
	src := string(b)
	d := &mdDoc{
		ID:       RelID(path, root),
		Name:     strings.TrimSuffix(name, filepath.Ext(name)),
		Folder:   folderPath,
		Path:     RelID(path, root),
		Content:  src,
		DiskHash: FileHash(b),
	}
	if head, body, ok := SplitFrontmatter(src); ok {
		var fm docFrontmatter
		if yaml.Unmarshal([]byte(head), &fm) == nil {
			if fm.UID != "" {
				d.ID = fm.UID
				d.UID = fm.UID
			}
			if fm.Name != "" {
				d.Name = fm.Name
			}
			d.Seq = fm.Seq
		}
		d.Content = body
	}
	return d
}

// LoadDocsIn scans a directory for .md documents. It is used for the
// collection root and ordinary folders.
func LoadDocsIn(dir, folderPath, root string) []*mdDoc {
	entries, err := os.ReadDir(dir)
	if err != nil {
		return nil
	}
	var out []*mdDoc
	for _, e := range entries {
		if e.IsDir() || strings.HasPrefix(e.Name(), ".") {
			continue
		}
		if d := LoadDocFile(filepath.Join(dir, e.Name()), folderPath, root); d != nil {
			out = append(out, d)
		}
	}
	sort.SliceStable(out, func(i, j int) bool {
		if out[i].Seq != out[j].Seq {
			return out[i].Seq < out[j].Seq
		}
		return out[i].Name < out[j].Name
	})
	return out
}

// docExtensions are the suffixes a document may be named with. Documents are
// always written as ".md", so a caller that passes "readme.md" must not end up
// with "readme.md.md" on disk.
var docExtensions = []string{".md", ".markdown"}

// TrimDocExt removes a trailing markdown extension from a user-entered
// document name. The name is a display name; the writer adds the extension.
func TrimDocExt(name string) string {
	name = strings.TrimSpace(name)
	for _, ext := range docExtensions {
		if len(name) >= len(ext) && strings.EqualFold(name[len(name)-len(ext):], ext) {
			return strings.TrimSpace(name[:len(name)-len(ext)])
		}
	}
	return name
}

// DocHasFrontmatter reports whether a .md file starts with the uid/name/seq
// header this client writes. It is what tells a document the app created from
// a repository README that merely happens to be called README.md.
func DocHasFrontmatter(path string) bool {
	b, err := os.ReadFile(path)
	if err != nil {
		return false
	}
	head, _, ok := SplitFrontmatter(string(b))
	if !ok {
		return false
	}
	for _, line := range strings.Split(head, "\n") {
		if strings.HasPrefix(strings.TrimSpace(line), "uid:") {
			return true
		}
	}
	return false
}

// CreateDoc writes a new, empty document into a collection and returns it.
// folder "" or "." means the collection root; any other value is an ordinary
// folder path (docs is no longer special).
func CreateDoc(c *collection, folder, name string) (*mdDoc, error) {
	if c == nil || c.Dir == "" {
		return nil, errors.New(i18n.T("请先打开一个磁盘集合再新建文档"))
	}
	name = TrimDocExt(name)
	if name == "" {
		return nil, errors.New(i18n.T("文档名不能为空"))
	}
	if strings.ContainsAny(name, `/\:*?"<>|`) {
		return nil, errors.New(i18n.T("文档名不能包含路径分隔符或特殊字符"))
	}

	base := c.Dir
	docFolder := strings.Trim(filepath.ToSlash(folder), "/")
	if docFolder == "." {
		docFolder = ""
	}
	if docFolder != "" {
		// A folder may not be in the in-memory tree yet (MCP can create a doc
		// in a group the next reload will discover), so do not require
		// FindFolder. But reject ".." segments: without them a caller could
		// escape the collection root through the path alone.
		for _, seg := range strings.Split(docFolder, "/") {
			if seg == ".." {
				return nil, fmt.Errorf(i18n.T("分组 %q 不存在"), folder)
			}
		}
		if _, err := EnsureFolderPath(c, docFolder); err != nil {
			return nil, err
		}
		base = filepath.Join(base, filepath.FromSlash(docFolder))
	}
	if err := os.MkdirAll(base, 0o755); err != nil {
		return nil, err
	}

	path := filepath.Join(base, SafeFileName(name)+".md")
	if _, err := os.Stat(path); err == nil {
		return nil, fmt.Errorf(i18n.T("文档 %q 已存在"), name)
	}

	// Same pool as folders and requests: the tree sorts all three together.
	seq := NextSeq(c, docFolder)
	uid := NewDocUID(name)
	d := &mdDoc{
		ID: uid, Name: name, Folder: docFolder,
		Path:    filepath.ToSlash(RelID(path, c.Dir)),
		Content: "# " + name + "\n\n",
		Seq:     seq,
	}
	if err := SaveDoc(c, d); err != nil {
		return nil, err
	}
	// Wire it into the in-memory tree so the tree shows it immediately.
	AttachDoc(c, d)
	return d, nil
}

// EnsureFolder returns the folder at path, creating the missing nodes in the
// in-memory tree. Nothing is written to disk: the caller already created the
// directory.
func EnsureFolder(c *collection, path string) *folder {
	if c == nil {
		return nil
	}
	path = strings.Trim(filepath.ToSlash(path), "/")
	if path == "" {
		return nil
	}
	if f := FindFolder(c, path); f != nil {
		return f
	}
	parts := strings.Split(path, "/")
	list := &c.Folders
	var cur *folder
	for i, name := range parts {
		var found *folder
		for _, f := range *list {
			if f.Name == name {
				found = f
				break
			}
		}
		if found == nil {
			found = &folder{Name: name, Path: strings.Join(parts[:i+1], "/")}
			*list = append(*list, found)
		}
		cur = found
		list = &found.Children
	}
	return cur
}

// SafeFileName keeps a user-entered name from escaping the collection dir.
func SafeFileName(name string) string {
	name = strings.TrimSpace(name)
	name = strings.ReplaceAll(name, "..", "_")
	// Path separators and the rest of the Windows-invalid set. A name that
	// came from an import or MCP can contain "/", which used to write the file
	// into a subdirectory instead of the collection root.
	name = strings.NewReplacer(
		"/", "_", "\\", "_", ":", "_", "*", "_", "?", "_", "\"", "_", "<", "_", ">", "_", "|", "_",
	).Replace(name)
	return name
}

// NewDocUID makes a stable-enough unique id without a uuid dependency.
func NewDocUID(name string) string {
	return fmt.Sprintf("doc-%d-%s", docUIDSeq.Add(1), ShortHash(name))
}

func ShortHash(s string) string {
	var h uint32 = 2166136261
	for i := 0; i < len(s); i++ {
		h ^= uint32(s[i])
		h *= 16777619
	}
	const hex = "0123456789abcdef"
	var b [8]byte
	for i := 7; i >= 0; i-- {
		b[i] = hex[h&0xf]
		h >>= 4
	}
	return string(b[:])
}

// SaveDoc writes a document back to its .md file, preserving frontmatter.
func SaveDoc(c *collection, d *mdDoc) error {
	if c == nil || c.Dir == "" || d == nil {
		return errors.New(i18n.T("文档没有关联的磁盘集合"))
	}
	rel := d.Path
	if rel == "" {
		rel = d.ID
		if !strings.HasSuffix(rel, ".md") {
			rel += ".md"
		}
	}
	path := filepath.Join(c.Dir, filepath.FromSlash(rel))
	if d.DiskHash != "" {
		if old, err := os.ReadFile(path); err == nil && FileHash(old) != d.DiskHash {
			return &ExternalModifiedError{Path: rel, CurrentVersion: docContentVersion(old)}
		}
	}
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		return err
	}
	var b strings.Builder
	b.WriteString("---\n")
	writeYAMLScalar(&b, "uid", d.ID)
	writeYAMLScalar(&b, "name", d.Name)
	fmt.Fprintf(&b, "seq: %d\n", d.Seq)
	b.WriteString("---\n")
	b.WriteString(d.Content)
	if !strings.HasSuffix(d.Content, "\n") {
		b.WriteString("\n")
	}
	old, _ := os.ReadFile(path)
	if err := writeCollectionFile(c.Dir, path, []byte(b.String()), 0o644); err != nil {
		return err
	}
	var written []byte
	if data, err := os.ReadFile(path); err == nil {
		d.DiskHash = FileHash(data)
		written = data
	}
	_ = RecordEditRevision(c, rel, d.UID, "doc", d.Name, currentEditHistorySource(), old, written)
	return nil
}

// AllDocs returns every document in a collection, root and folders alike.
func AllDocs(c *collection) []*mdDoc {
	if c == nil {
		return nil
	}
	out := append([]*mdDoc(nil), c.Docs...)
	var walk func(*folder)
	walk = func(f *folder) {
		if f == nil {
			return
		}
		out = append(out, f.Docs...)
		for _, ch := range f.Children {
			walk(ch)
		}
	}
	for _, f := range c.Folders {
		walk(f)
	}
	return out
}

// FindDoc resolves a document by uid or path across the collection.
func FindDoc(c *collection, id string) *mdDoc {
	for _, d := range AllDocs(c) {
		if d.ID == id || d.Path == id {
			return d
		}
	}
	return nil
}

// AttachDoc inserts a document into the in-memory tree at its folder.
func AttachDoc(c *collection, d *mdDoc) {
	if c == nil || d == nil {
		return
	}
	if d.Folder == "" {
		for _, existing := range c.Docs {
			if existing.ID == d.ID {
				return
			}
		}
		c.Docs = append(c.Docs, d)
		sort.SliceStable(c.Docs, func(i, j int) bool { return c.Docs[i].Name < c.Docs[j].Name })
		return
	}
	f := FindFolder(c, d.Folder)
	if f == nil {
		return
	}
	for _, existing := range f.Docs {
		if existing.ID == d.ID {
			return
		}
	}
	f.Docs = append(f.Docs, d)
	sort.SliceStable(f.Docs, func(i, j int) bool { return f.Docs[i].Name < f.Docs[j].Name })
}

func FindFolder(c *collection, path string) *folder {
	if c == nil {
		return nil
	}
	var walk func([]*folder, string) *folder
	walk = func(folders []*folder, want string) *folder {
		for _, f := range folders {
			if f.Path == want {
				return f
			}
			if got := walk(f.Children, want); got != nil {
				return got
			}
		}
		return nil
	}
	if path == "" {
		return nil
	}
	return walk(c.Folders, strings.Trim(path, "/"))
}

// DocRelPath returns the document's path relative to the collection root.
func DocRelPath(d *mdDoc) string {
	if d == nil {
		return ""
	}
	if d.Path != "" {
		return d.Path
	}
	if strings.HasSuffix(d.ID, ".md") {
		return d.ID
	}
	return ""
}

// RenameDocFile renames the .md file and writes the new name back into its
// frontmatter. The caller reloads the collection afterwards.
func RenameDocFile(c *collection, d *mdDoc, newName string) error {
	if c == nil || c.Dir == "" || d == nil {
		return errors.New(i18n.T("文档没有关联的磁盘集合"))
	}
	rel := DocRelPath(d)
	if rel == "" {
		return errors.New(i18n.T("找不到文档的磁盘路径"))
	}
	// The name is a display name: a user who types "说明.md" in the rename
	// dialog gets 说明.md, not 说明.md.md.
	newName = TrimDocExt(newName)
	if err := ValidEntryName(newName); err != nil {
		return err
	}
	oldPath := filepath.Join(c.Dir, filepath.FromSlash(rel))
	newPath := filepath.Join(filepath.Dir(oldPath), newName+".md")
	if newPath != oldPath {
		if _, err := os.Stat(newPath); err == nil {
			return fmt.Errorf(i18n.T("文档 %q 已存在"), newName)
		}
		if err := os.Rename(oldPath, newPath); err != nil {
			return err
		}
	}
	newRel := filepath.ToSlash(RelID(newPath, c.Dir))
	UpdateEditHistoryRel(c, rel, newRel, d.UID)
	d.Name = newName
	d.Path = newRel
	return SaveDoc(c, d)
}

func DeleteDocFile(c *collection, d *mdDoc) error {
	if c == nil || c.Dir == "" || d == nil {
		return errors.New(i18n.T("文档没有关联的磁盘集合"))
	}
	rel := DocRelPath(d)
	if rel == "" {
		return errors.New(i18n.T("找不到文档的磁盘路径"))
	}
	_, err := MoveToTrash(c, rel)
	return err
}

// MoveDocFile moves a document into another folder ("" is the collection
// root), keeping its UID and body. The caller reloads the collection.
func MoveDocFile(c *collection, d *mdDoc, targetFolder string) error {
	if c == nil || c.Dir == "" || d == nil {
		return errors.New(i18n.T("文档没有关联的磁盘集合"))
	}
	targetFolder = strings.Trim(filepath.ToSlash(targetFolder), "/")
	if targetFolder != "" {
		if _, err := EnsureFolderPath(c, targetFolder); err != nil {
			return err
		}
	}
	oldRel := DocRelPath(d)
	if oldRel == "" {
		return errors.New(i18n.T("找不到文档的磁盘路径"))
	}
	name := filepath.Base(filepath.FromSlash(oldRel))
	newRel := name
	if targetFolder != "" {
		newRel = targetFolder + "/" + name
	}
	if newRel == oldRel {
		return nil
	}
	oldPath := filepath.Join(c.Dir, filepath.FromSlash(oldRel))
	newPath := filepath.Join(c.Dir, filepath.FromSlash(newRel))
	if _, err := os.Stat(newPath); err == nil {
		return fmt.Errorf(i18n.T("目标分组已有同名文档 %q"), name)
	}
	if err := os.Rename(oldPath, newPath); err != nil {
		return err
	}
	UpdateEditHistoryRel(c, oldRel, newRel, d.UID)
	d.Path = newRel
	d.Folder = targetFolder
	return nil
}

// writeYAMLScalar writes one frontmatter key with a value quoted when YAML
// would otherwise misparse it (colons, leading symbols, newlines). The old
// string concatenation let a document name containing "\n" or ": " corrupt
// the header.
func writeYAMLScalar(b *strings.Builder, key, value string) {
	q := yamlScalar(value)
	b.WriteString(key + ": " + q + "\n")
}

func yamlScalar(s string) string {
	if s == "" {
		return `""`
	}
	// Reuse the YAML encoder so escaping matches the decoder exactly. A scalar
	// that encodes to one line can be written bare; anything multiline or
	// starting with a YAML indicator is quoted.
	var n yaml.Node
	n.SetString(s)
	out, err := yaml.Marshal(&n)
	if err != nil {
		return fmt.Sprintf("%q", s)
	}
	v := strings.TrimSpace(string(out))
	v = strings.TrimSuffix(v, "\n")
	if v == "" {
		return `""`
	}
	if strings.ContainsAny(v, "\n\r\t") || strings.HasPrefix(v, "- ") || strings.HasPrefix(v, "? ") || strings.HasPrefix(v, ": ") || strings.HasPrefix(v, "#") || strings.HasPrefix(v, "!") || strings.HasPrefix(v, "&") || strings.HasPrefix(v, "*") || strings.HasPrefix(v, "|") || strings.HasPrefix(v, ">") || strings.HasPrefix(v, "'") || strings.HasPrefix(v, `"`) || strings.HasPrefix(v, "@") || strings.HasPrefix(v, "`") || strings.HasPrefix(v, "{") || strings.HasPrefix(v, "[") || strings.HasPrefix(v, ",") || strings.HasPrefix(v, "%") {
		b, err := yaml.Marshal(s)
		if err == nil {
			return strings.TrimSuffix(string(b), "\n")
		}
	}
	return v
}

// MoveDocBetweenCollections moves a document file from one collection to
// another, returning the destination-relative path.
func MoveDocBetweenCollections(srcCol *collection, d *mdDoc, dstCol *collection, targetFolder string) (string, error) {
	if srcCol == nil || dstCol == nil || srcCol.Dir == "" || dstCol.Dir == "" {
		return "", errors.New(i18n.T("跨根移动需要两个磁盘集合"))
	}
	if d == nil {
		return "", errors.New(i18n.T("文档不存在"))
	}
	targetFolder = strings.Trim(filepath.ToSlash(targetFolder), "/")
	if targetFolder != "" {
		if _, err := EnsureFolderPath(dstCol, targetFolder); err != nil {
			return "", err
		}
	}
	oldRel := DocRelPath(d)
	if oldRel == "" {
		return "", errors.New(i18n.T("找不到文档的磁盘路径"))
	}
	name := filepath.Base(filepath.FromSlash(oldRel))
	newRel := name
	if targetFolder != "" {
		newRel = targetFolder + "/" + name
	}
	oldPath := filepath.Join(srcCol.Dir, filepath.FromSlash(oldRel))
	newPath := filepath.Join(dstCol.Dir, filepath.FromSlash(newRel))
	if _, err := os.Stat(newPath); err == nil {
		return "", fmt.Errorf(i18n.T("目标分组已有同名文档 %q"), name)
	}
	if err := os.MkdirAll(filepath.Dir(newPath), 0o755); err != nil {
		return "", err
	}
	if err := os.Rename(oldPath, newPath); err != nil {
		return "", err
	}
	d.Path = newRel
	d.Folder = targetFolder
	return newRel, nil
}
