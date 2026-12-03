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
			if e.Name() == "docs" {
				// api-doc-go keeps documents in docs/ by default.
				c.Docs = append(c.Docs, loadDocsIn(filepath.Join(abs, "docs"), "", abs)...)
				continue
			}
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
	if readYAML(filepath.Join(path, "folder.yml"), &ff) == nil && ff.Info.Name != "" {
		f.Name = ff.Info.Name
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
