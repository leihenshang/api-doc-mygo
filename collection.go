package main

import (
	"fmt"
	"os"
	"path/filepath"
	"sort"
	"strings"

	"gopkg.in/yaml.v3"
)

// file shapes mirror opencollection.yml / folder.yml / request .yml /
// environments/*.yml of api-doc-go. Keeping them here (rather than depending
// on api-doc-go-share) makes this verification app a standalone module: it
// reads exactly the on-disk format without pulling in the desktop app.

type manifestFile struct {
	Info struct {
		Name string `yaml:"name"`
	} `yaml:"info"`
	Version string `yaml:"opencollection"`
}

type folderFile struct {
	Info struct {
		Name string `yaml:"name"`
		Type string `yaml:"type"`
		Seq  int    `yaml:"seq"`
	} `yaml:"info"`
}

type kvFile struct {
	Name        string `yaml:"name"`
	Value       string `yaml:"value"`
	Description string `yaml:"description"`
	Enabled     *bool  `yaml:"enabled"`
}

type fieldFile struct {
	Name        string `yaml:"name"`
	Type        string `yaml:"type"`
	Required    bool   `yaml:"required"`
	Example     string `yaml:"example"`
	Description string `yaml:"description"`
}

type assertFile struct {
	Name string `yaml:"name"`
	Expr string `yaml:"expr"`
}

type requestFile struct {
	Info struct {
		Name string `yaml:"name"`
		Type string `yaml:"type"`
		Seq  int    `yaml:"seq"`
	} `yaml:"info"`
	Summary string `yaml:"summary"`
	HTTP    struct {
		Method  string   `yaml:"method"`
		URL     string   `yaml:"url"`
		Params  []kvFile `yaml:"params"`
		Headers []kvFile `yaml:"headers"`
		Body    struct {
			Type   string      `yaml:"type"`
			Raw    string      `yaml:"raw"`
			Fields []fieldFile `yaml:"fields"`
		} `yaml:"body"`
	} `yaml:"http"`
	Auth struct {
		Type  string `yaml:"type"`
		User  string `yaml:"username"`
		Pass  string `yaml:"password"`
		Token string `yaml:"token"`
		Key   string `yaml:"key"`
		Value string `yaml:"value"`
		In    string `yaml:"in"`
	} `yaml:"auth"`
	Vars struct {
		Pre []kvFile `yaml:"pre-request"`
	} `yaml:"vars"`
	Script struct {
		Pre  string `yaml:"pre"`
		Post string `yaml:"post"`
	} `yaml:"script"`
	Assert   []assertFile `yaml:"assert"`
	Docs     string       `yaml:"docs"`
	Settings struct {
		Timeout     int  `yaml:"timeout"`
		InsecureSSL bool `yaml:"insecureSsl"`
	} `yaml:"settings"`
}

type envFile struct {
	Info struct {
		Name string `yaml:"name"`
	} `yaml:"info"`
	Vars []kvFile `yaml:"vars"`
}

type secretsFile struct {
	Secrets map[string]string `yaml:"secrets"`
}

func readYAML(path string, out any) error {
	b, err := os.ReadFile(path)
	if err != nil {
		return err
	}
	return yaml.Unmarshal(b, out)
}

func enabled(v *bool) bool { return v == nil || *v }

func toKVs(in []kvFile) []KV {
	out := make([]KV, 0, len(in))
	for _, k := range in {
		out = append(out, KV{Name: k.Name, Value: k.Value, Description: k.Description, Enabled: enabled(k.Enabled)})
	}
	return out
}

func toFields(in []fieldFile) []Field {
	out := make([]Field, 0, len(in))
	for _, f := range in {
		out = append(out, Field{Name: f.Name, Type: f.Type, Required: f.Required, Example: f.Example, Description: f.Description})
	}
	return out
}

// loadCollection reads one collection root. A missing manifest is reported
// so callers can tell a bad directory from an empty one.
func loadCollection(dir string) (*collection, error) {
	abs, err := filepath.Abs(dir)
	if err != nil {
		return nil, err
	}
	manifest := filepath.Join(abs, "opencollection.yml")
	if _, err := os.Stat(manifest); err != nil {
		return nil, fmt.Errorf("%s: %w（目录需要 opencollection.yml）", dir, err)
	}
	var mf manifestFile
	if err := readYAML(manifest, &mf); err != nil {
		return nil, fmt.Errorf("读 opencollection.yml: %w", err)
	}
	name := mf.Info.Name
	if name == "" {
		name = filepath.Base(abs)
	}
	c := &collection{Name: name, Dir: abs, Envs: map[string]*environment{}}

	// Envs first: a request's {{vars}} can refer to them.
	envDir := filepath.Join(abs, "environments")
	if entries, err := os.ReadDir(envDir); err == nil {
		for _, e := range entries {
			n := e.Name()
			if e.IsDir() || !strings.HasSuffix(n, ".yml") || strings.HasSuffix(n, ".secrets.yml") {
				continue
			}
			envName := strings.TrimSuffix(n, ".yml")
			var ef envFile
			if err := readYAML(filepath.Join(envDir, n), &ef); err != nil {
				continue
			}
			env := &environment{Name: envName, Vars: toKVs(ef.Vars)}
			var sf secretsFile
			if readYAML(filepath.Join(envDir, envName+".secrets.yml"), &sf) == nil {
				for k, v := range sf.Secrets {
					env.set(k, v)
				}
			}
			c.Envs[envName] = env
			c.EnvOrder = append(c.EnvOrder, envName)
		}
		sort.Strings(c.EnvOrder)
	}

	// Requests at the root.
	entries, err := os.ReadDir(abs)
	if err != nil {
		return nil, err
	}
	root := &folder{Name: name, Path: "", Open: true}
	for _, e := range entries {
		if e.IsDir() {
			if e.Name() == "environments" || strings.HasPrefix(e.Name(), ".") || e.Name() == "assets" {
				continue
			}
			// docs/ is an ordinary folder in the tree, as in the desktop client.
			root.Children = append(root.Children, loadFolder(abs, e.Name(), ""))
			continue
		}
		// A .md at the collection root is a document; other .yml are requests.
		if strings.HasSuffix(e.Name(), ".md") || strings.HasSuffix(e.Name(), ".markdown") {
			if d := loadDocFile(filepath.Join(abs, e.Name()), "", abs); d != nil {
				c.Docs = append(c.Docs, d)
			}
			continue
		}
		if r := loadRequestFile(filepath.Join(abs, e.Name()), "", abs); r != nil {
			c.Requests = append(c.Requests, r)
		}
	}
	c.Docs = sortDocs(c.Docs)
	c.Folders = root.Children
	return c, nil
}

func sortDocs(in []*mdDoc) []*mdDoc {
	out := append([]*mdDoc(nil), in...)
	sort.SliceStable(out, func(i, j int) bool {
		if out[i].Seq != out[j].Seq {
			return out[i].Seq < out[j].Seq
		}
		return out[i].Name < out[j].Name
	})
	return out
}

func loadFolder(base, name, prefix string) *folder {
	path := filepath.Join(base, name)
	full := name
	if prefix != "" {
		full = prefix + "/" + name
	}
	f := &folder{Name: name, Path: full, Open: true}
	var ff folderFile
	if readYAML(filepath.Join(path, "folder.yml"), &ff) == nil {
		if ff.Info.Name != "" {
			f.Name = ff.Info.Name
		}
		f.Seq = ff.Info.Seq
	}
	entries, err := os.ReadDir(path)
	if err != nil {
		return f
	}
	for _, e := range entries {
		if e.IsDir() {
			if strings.HasPrefix(e.Name(), ".") || e.Name() == "assets" {
				continue
			}
			f.Children = append(f.Children, loadFolder(base, e.Name(), full))
			continue
		}
		if strings.HasSuffix(e.Name(), ".md") || strings.HasSuffix(e.Name(), ".markdown") {
			if d := loadDocFile(filepath.Join(path, e.Name()), full, base); d != nil {
				f.Docs = append(f.Docs, d)
			}
			continue
		}
		if r := loadRequestFile(filepath.Join(path, e.Name()), full, base); r != nil {
			f.Requests = append(f.Requests, r)
		}
	}
	f.Docs = sortDocs(f.Docs)
	return f
}

func loadRequestFile(path, folderPath, root string) *Request {
	name := filepath.Base(path)
	if name == "folder.yml" || name == "opencollection.yml" || !strings.HasSuffix(name, ".yml") && !strings.HasSuffix(name, ".yaml") {
		return nil
	}
	var rf requestFile
	if err := readYAML(path, &rf); err != nil {
		return nil
	}
	if rf.Info.Type != "" && rf.Info.Type != "http" {
		return nil
	}
	r := &Request{
		ID:          relID(path, root),
		Name:        rf.Info.Name,
		Folder:      folderPath,
		Seq:         rf.Info.Seq,
		Method:      strings.ToUpper(rf.HTTP.Method),
		URL:         rf.HTTP.URL,
		Summary:     rf.Summary,
		Params:      toKVs(rf.HTTP.Params),
		Headers:     toKVs(rf.HTTP.Headers),
		BodyType:    rf.HTTP.Body.Type,
		BodyRaw:     rf.HTTP.Body.Raw,
		Fields:      toFields(rf.HTTP.Body.Fields),
		Vars:        toKVs(rf.Vars.Pre),
		ScriptPre:   rf.Script.Pre,
		ScriptPost:  rf.Script.Post,
		Docs:        rf.Docs,
		AuthType:    rf.Auth.Type,
		AuthUser:    rf.Auth.User,
		AuthPass:    rf.Auth.Pass,
		AuthToken:   rf.Auth.Token,
		TimeoutSec:  rf.Settings.Timeout,
		InsecureSSL: rf.Settings.InsecureSSL,
	}
	if r.Name == "" {
		r.Name = strings.TrimSuffix(name, filepath.Ext(name))
	}
	if r.Method == "" {
		r.Method = "GET"
	}
	if r.BodyType == "" {
		r.BodyType = "none"
	}
	if r.AuthType == "" {
		r.AuthType = "none"
	}
	if r.TimeoutSec <= 0 {
		r.TimeoutSec = 20
	}
	for _, a := range rf.Assert {
		r.Assertions = append(r.Assertions, Assertion{Name: a.Name, Expr: a.Expr})
	}
	return r
}

func relID(path, root string) string {
	rel, err := filepath.Rel(root, path)
	if err != nil {
		return path
	}
	return filepath.ToSlash(rel)
}

// saveRequest writes an edited request back to its YAML file. The format is
// deliberately the same shape loadRequestFile reads.
func saveRequest(c *collection, r *Request) error {
	if c == nil || c.Dir == "" || r.ID == "" {
		return fmt.Errorf("临时请求只能「另存为」，不能保存到集合")
	}
	path := filepath.Join(c.Dir, filepath.FromSlash(r.ID))
	rf := requestFile{}
	rf.Info.Name = r.Name
	rf.Info.Type = "http"
	rf.Summary = r.Summary
	rf.HTTP.Method = r.Method
	rf.HTTP.URL = r.URL
	rf.HTTP.Params = fromKVs(r.Params)
	rf.HTTP.Headers = fromKVs(r.Headers)
	rf.HTTP.Body.Type = r.BodyType
	rf.HTTP.Body.Raw = r.BodyRaw
	rf.HTTP.Body.Fields = fromFields(r.Fields)
	rf.Auth.Type = r.AuthType
	rf.Auth.User = r.AuthUser
	rf.Auth.Pass = r.AuthPass
	rf.Auth.Token = r.AuthToken
	rf.Vars.Pre = fromKVs(r.Vars)
	rf.Script.Pre = r.ScriptPre
	rf.Script.Post = r.ScriptPost
	for _, a := range r.Assertions {
		rf.Assert = append(rf.Assert, assertFile{Name: a.Name, Expr: a.Expr})
	}
	rf.Docs = r.Docs
	rf.Settings.Timeout = r.TimeoutSec
	rf.Settings.InsecureSSL = r.InsecureSSL
	b, err := yaml.Marshal(rf)
	if err != nil {
		return err
	}
	return os.WriteFile(path, b, 0o644)
}

func fromKVs(in []KV) []kvFile {
	out := make([]kvFile, 0, len(in))
	for _, k := range in {
		v := k.Enabled
		out = append(out, kvFile{Name: k.Name, Value: k.Value, Description: k.Description, Enabled: &v})
	}
	return out
}

func fromFields(in []Field) []fieldFile {
	out := make([]fieldFile, 0, len(in))
	for _, f := range in {
		out = append(out, fieldFile{Name: f.Name, Type: f.Type, Required: f.Required, Example: f.Example, Description: f.Description})
	}
	return out
}

// validEntryName rejects names that would escape their folder or break the
// collection layout. It is shared by request and document renaming.
func validEntryName(name string) error {
	name = strings.TrimSpace(name)
	if name == "" {
		return fmt.Errorf("名称不能为空")
	}
	if name == "." || name == ".." {
		return fmt.Errorf("名称不合法")
	}
	if strings.ContainsAny(name, `/\:*?"<>|`) {
		return fmt.Errorf("名称不能包含路径分隔符或特殊字符")
	}
	if strings.ContainsAny(name, "\r\n\t") {
		return fmt.Errorf("名称不能包含换行或制表符")
	}
	return nil
}

// findRequest resolves a request by its ID (path relative to the collection
// root) across the tree.
func findRequest(c *collection, id string) *Request {
	if c == nil || id == "" {
		return nil
	}
	for _, r := range c.Requests {
		if r.ID == id {
			return r
		}
	}
	var walk func([]*folder) *Request
	walk = func(folders []*folder) *Request {
		for _, f := range folders {
			for _, r := range f.Requests {
				if r.ID == id {
					return r
				}
			}
			if got := walk(f.Children); got != nil {
				return got
			}
		}
		return nil
	}
	return walk(c.Folders)
}

// allRequests returns every request in a collection, root and folders alike.
func allRequests(c *collection) []*Request {
	if c == nil {
		return nil
	}
	out := append([]*Request(nil), c.Requests...)
	var walk func([]*folder)
	walk = func(folders []*folder) {
		for _, f := range folders {
			out = append(out, f.Requests...)
			walk(f.Children)
		}
	}
	walk(c.Folders)
	return out
}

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
	return fmt.Errorf("请求文件缺少 info.name")
}

// renameRequestFile renames the request's YAML file in place and updates
// info.name. The caller reloads the collection afterwards.
func renameRequestFile(c *collection, r *Request, newName string) error {
	if c == nil || c.Dir == "" || r == nil || r.ID == "" {
		return fmt.Errorf("临时请求不能重命名，请先另存为")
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
		return fmt.Errorf("%q 已存在", newName)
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
		return fmt.Errorf("临时请求没有可删除的文件")
	}
	return os.Remove(filepath.Join(c.Dir, filepath.FromSlash(r.ID)))
}

// nextFolderSeq returns the next info.seq among a folder's siblings.
func nextFolderSeq(c *collection, parent string) int {
	seq := 1
	var siblings []*folder
	if parent == "" {
		siblings = c.Folders
	} else if f := findFolder(c, parent); f != nil {
		siblings = f.Children
	}
	for _, f := range siblings {
		if f.Seq >= seq {
			seq = f.Seq + 1
		}
	}
	return seq
}

// createFolder makes a real folder with a folder.yml and returns its path
// relative to the collection root. The caller reloads the collection.
func createFolder(c *collection, parent, name string) (string, error) {
	if c == nil || c.Dir == "" {
		return "", fmt.Errorf("请先打开磁盘集合再新建分组")
	}
	name = strings.TrimSpace(name)
	if err := validEntryName(name); err != nil {
		return "", err
	}
	parent = strings.Trim(filepath.ToSlash(parent), "/")
	rel := name
	if parent != "" {
		if findFolder(c, parent) == nil {
			return "", fmt.Errorf("父分组 %q 不存在", parent)
		}
		rel = parent + "/" + name
	}
	dir := filepath.Join(c.Dir, filepath.FromSlash(rel))
	if _, err := os.Stat(dir); err == nil {
		return "", fmt.Errorf("分组 %q 已存在", name)
	}
	if err := os.MkdirAll(dir, 0o755); err != nil {
		return "", err
	}
	ff := folderFile{}
	ff.Info.Name = name
	ff.Info.Type = "folder"
	ff.Info.Seq = nextFolderSeq(c, parent)
	b, err := yaml.Marshal(ff)
	if err != nil {
		return "", err
	}
	if err := os.WriteFile(filepath.Join(dir, "folder.yml"), b, 0o644); err != nil {
		return "", err
	}
	return rel, nil
}
