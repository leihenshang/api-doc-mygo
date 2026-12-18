package store

import (
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"regexp"
	"sort"

	"gopkg.in/yaml.v3"
	"strings"
	"time"

	"api-doc-mygo/internal/explorer"
	"api-doc-mygo/internal/i18n"
)

// ---- Insomnia export v4 ----

// Insomnia writes variables as {{ _.host }}; the collection format and the
// resolver use {{host}}. Without this rewrite an imported request keeps a
// template that never resolves.
var insomniaVarRE = regexp.MustCompile(`\{\{\s*_\.\s*([A-Za-z0-9_.-]+)\s*\}\}`)

func normalizeInsomniaVars(s string) string {
	return insomniaVarRE.ReplaceAllString(s, "{{$1}}")
}

func ImportInsomnia(c *collection, folder string, data []byte) (ImportReport, error) {
	var doc struct {
		Resources []struct {
			Type     string `json:"_type"`
			ID       string `json:"_id"`
			ParentID string `json:"parentId"`
			Name     string `json:"name"`
			Method   string `json:"method"`
			URL      string `json:"url"`
			Body     struct {
				MimeType string `json:"mimeType"`
				Text     string `json:"text"`
			} `json:"body"`
			Headers []struct {
				Name     string `json:"name"`
				Value    string `json:"value"`
				Disabled bool   `json:"disabled"`
			} `json:"headers"`
			Parameters []struct {
				Name     string `json:"name"`
				Value    string `json:"value"`
				Disabled bool   `json:"disabled"`
			} `json:"parameters"`
			Data map[string]any `json:"data"`
		} `json:"resources"`
	}
	if err := json.Unmarshal(data, &doc); err != nil {
		return ImportReport{}, fmt.Errorf(i18n.T("Insomnia 文件解析失败：%w"), err)
	}
	groups := map[string]string{}
	parents := map[string]string{}
	for _, r := range doc.Resources {
		if r.Type == "request_group" {
			groups[r.ID] = r.Name
			parents[r.ID] = r.ParentID
		}
	}
	// folderPath walks up to the root. Only the immediate parent's name was
	// used before, so a request two levels down landed in the inner group with
	// its ancestors gone.
	var folderPath func(id string) string
	folderPath = func(id string) string {
		if id == "" {
			return ""
		}
		name, ok := groups[id]
		if !ok {
			return ""
		}
		// The map is bounded by the file, but a malformed file can contain a
		// cycle; stop after a sane depth rather than recursing forever.
		var parts []string
		seen := map[string]bool{}
		for cur := id; cur != "" && len(parts) < 64 && !seen[cur]; {
			seen[cur] = true
			if n, ok := groups[cur]; ok {
				parts = append([]string{n}, parts...)
			}
			cur = parents[cur]
		}
		_ = name
		return strings.Join(parts, "/")
	}
	rep := ImportReport{}
	for _, item := range doc.Resources {
		if item.Type == "environment" {
			name := item.Name
			if name == "" {
				name = "insomnia-env"
			}
			env := &environment{Name: SafeFileName(name), Secrets: map[string]string{}}
			keys := make([]string, 0, len(item.Data))
			for k := range item.Data {
				keys = append(keys, k)
			}
			sort.Strings(keys)
			for _, k := range keys {
				env.Vars = append(env.Vars, KV{Name: k, Value: fmt.Sprint(item.Data[k]), Enabled: true})
			}
			// A same-named environment already in the collection was replaced
			// whole, with no warning: the user's edited variables vanished and
			// the list still showed one environment. Keep the old one under a
			// suffix instead.
			base := env.Name
			for n := 2; ; n++ {
				if _, exists := c.Envs[env.Name]; !exists {
					break
				}
				env.Name = fmt.Sprintf("%s-%d", base, n)
			}
			if env.Name != base {
				rep.Warnings = append(rep.Warnings,
					fmt.Sprintf(i18n.T("环境 %q 已存在，导入为 %q"), base, env.Name))
			}
			if err := SaveEnvironment(c, env); err != nil {
				rep.Warnings = append(rep.Warnings, err.Error())
			} else {
				c.Envs[env.Name] = env
				c.EnvOrder = append(c.EnvOrder, env.Name)
			}
			continue
		}
		if item.Type != "request" || item.URL == "" {
			continue
		}
		r := &Request{Name: item.Name, Method: strings.ToUpper(item.Method),
			URL: normalizeInsomniaVars(item.URL), BodyType: "none", AuthType: "none"}
		if r.Method == "" {
			r.Method = "GET"
		}
		for _, p := range item.Parameters {
			r.Params = append(r.Params, KV{Name: p.Name, Value: normalizeInsomniaVars(p.Value), Enabled: !p.Disabled})
		}
		for _, h := range item.Headers {
			r.Headers = append(r.Headers, KV{Name: h.Name, Value: normalizeInsomniaVars(h.Value), Enabled: !h.Disabled})
		}
		if item.Body.Text != "" {
			r.BodyRaw = normalizeInsomniaVars(item.Body.Text)
			r.BodyType = "raw"
			if strings.Contains(item.Body.MimeType, "json") {
				r.BodyType = "json"
			}
		}
		r.Folder = folder
		if path := folderPath(item.ParentID); path != "" {
			r.Folder = strings.Trim(folder+"/"+path, "/")
		}
		if err := WriteImportedRequest(c, r); err != nil {
			rep.Warnings = append(rep.Warnings, err.Error())
			continue
		}
		rep.Requests++
	}
	return rep, nil
}

// ---- Bruno .bru ----

// ParseBru parses the small block language Bruno uses. It is intentionally
// tolerant: unknown blocks are ignored, while ~-prefixed rows are disabled.
func ParseBru(data []byte) (*Request, error) {
	src := strings.ReplaceAll(string(data), "\r\n", "\n")
	r := &Request{BodyType: "none", AuthType: "none"}
	lines := strings.Split(src, "\n")
	for i := 0; i < len(lines); i++ {
		line := strings.TrimSpace(lines[i])
		if line == "" || strings.HasPrefix(line, "#") {
			continue
		}
		open := strings.Index(line, "{")
		if open < 0 || !strings.HasSuffix(line, "{") {
			continue
		}
		block := strings.TrimSpace(line[:open])
		var body []string
		depth := 1
		j := i + 1
		for ; j < len(lines); j++ {
			// Count first: the line that closes the block is not part of it.
			// Appending it first put an extra "}" at the end of every JSON body
			// imported from Bruno, which then failed JSON validation on send.
			next := depth + strings.Count(lines[j], "{") - strings.Count(lines[j], "}")
			if next <= 0 {
				break
			}
			depth = next
			body = append(body, lines[j])
		}
		i = j
		switch block {
		case "meta":
			for _, l := range body {
				if k, v, ok := BruKV(l); ok && k == "name" {
					r.Name = v
				}
			}
		case "get", "post", "put", "patch", "delete", "head", "options":
			r.Method = strings.ToUpper(block)
			for _, l := range body {
				k, v, ok := BruKV(l)
				if !ok {
					continue
				}
				switch k {
				case "url":
					r.URL = v
				case "body":
					r.BodyType = v
				case "auth":
					r.AuthType = v
				}
			}
		case "headers":
			for _, l := range body {
				if k, v, ok := BruKV(l); ok {
					disabled := strings.HasPrefix(k, "~")
					k = strings.TrimPrefix(k, "~")
					r.Headers = append(r.Headers, KV{Name: k, Value: v, Enabled: !disabled})
				}
			}
		case "params:query":
			for _, l := range body {
				if k, v, ok := BruKV(l); ok {
					disabled := strings.HasPrefix(k, "~")
					k = strings.TrimPrefix(k, "~")
					r.Params = append(r.Params, KV{Name: k, Value: v, Enabled: !disabled})
				}
			}
		case "body:json", "body:text", "body:xml", "body:sparql":
			r.BodyType = strings.TrimPrefix(block, "body:")
			if r.BodyType == "json" {
				r.BodyType = "json"
			}
			r.BodyRaw = strings.TrimSpace(strings.Join(body, "\n"))
		case "auth:bearer":
			r.AuthType = "bearer"
			for _, l := range body {
				if k, v, ok := BruKV(l); ok && k == "token" {
					r.AuthToken = v
				}
			}
		case "auth:basic":
			r.AuthType = "basic"
			for _, l := range body {
				if k, v, ok := BruKV(l); ok {
					if k == "username" {
						r.AuthUser = v
					}
					if k == "password" {
						r.AuthPass = v
					}
				}
			}
		case "vars:pre-request":
			for _, l := range body {
				if k, v, ok := BruKV(l); ok {
					r.Vars = append(r.Vars, KV{Name: k, Value: v, Enabled: true})
				}
			}
		}
	}
	if r.URL == "" {
		return nil, errors.New(i18n.T("没有找到 url"))
	}
	if r.Method == "" {
		r.Method = "GET"
	}
	return r, nil
}

func BruKV(line string) (string, string, bool) {
	line = strings.TrimSpace(line)
	if line == "" || strings.HasPrefix(line, "#") {
		return "", "", false
	}
	i := strings.Index(line, ":")
	if i <= 0 {
		return "", "", false
	}
	return strings.TrimSpace(line[:i]), strings.TrimSpace(line[i+1:]), true
}

func ImportBruno(c *collection, folder, path string) (ImportReport, error) {
	info, err := os.Stat(path)
	if err != nil {
		return ImportReport{}, err
	}
	rep := ImportReport{}
	if !info.IsDir() {
		data, err := os.ReadFile(path)
		if err != nil {
			return rep, err
		}
		r, err := ParseBru(data)
		if err != nil {
			return rep, err
		}
		r.Folder = folder
		if err := WriteImportedRequest(c, r); err != nil {
			return rep, err
		}
		rep.Requests++
		return rep, nil
	}
	err = filepath.Walk(path, func(p string, fi os.FileInfo, err error) error {
		if err != nil || fi.IsDir() || !strings.HasSuffix(strings.ToLower(p), ".bru") {
			return err
		}
		data, err := os.ReadFile(p)
		if err != nil {
			return nil
		}
		r, err := ParseBru(data)
		if err != nil {
			rep.Warnings = append(rep.Warnings, err.Error())
			return nil
		}
		rel, _ := filepath.Rel(path, filepath.Dir(p))
		sub := folder
		if rel != "." {
			sub = strings.Trim(folder+"/"+filepath.ToSlash(rel), "/")
		}
		r.Folder = sub
		if err := WriteImportedRequest(c, r); err != nil {
			rep.Warnings = append(rep.Warnings, err.Error())
		} else {
			rep.Requests++
		}
		return nil
	})
	return rep, err
}

// ---- OpenCollection package ----

func ImportCollectionPackage(parentDir, src, name string) (string, error) {
	info, err := os.Stat(src)
	if err != nil {
		return "", err
	}
	if strings.TrimSpace(name) == "" {
		name = strings.TrimSuffix(filepath.Base(src), filepath.Ext(src))
	}
	name = SafeFileName(name)
	if name == "" {
		name = "imported-collection"
	}
	dest := filepath.Join(parentDir, name)
	for i := 2; ; i++ {
		if _, err := os.Stat(dest); os.IsNotExist(err) {
			break
		}
		dest = filepath.Join(parentDir, fmt.Sprintf("%s-%d", name, i))
	}
	if info.IsDir() {
		if _, err := os.Stat(filepath.Join(src, "opencollection.yml")); err != nil {
			return "", errors.New(i18n.T("目录里没有 opencollection.yml"))
		}
		if err := copyCollectionDir(src, dest); err != nil {
			return "", err
		}
	} else {
		if strings.EqualFold(filepath.Ext(src), ".zip") {
			if err := importCollectionZip(src, dest); err != nil {
				return "", err
			}
		} else {
			data, err := os.ReadFile(src)
			if err != nil {
				return "", err
			}
			if err := ImportCollectionJSON(dest, name, data); err != nil {
				return "", err
			}
		}
	}
	if err := NormalizeImportedPackage(dest, name); err != nil {
		return "", err
	}
	return dest, nil
}

func NewPackageUID(prefix string) string {

	return fmt.Sprintf("%s-%d", prefix, time.Now().UnixNano())
}

// NormalizeImportedPackage gives every imported node a fresh UID and keeps
// Markdown documents in docs/. Copying keeps the original files readable even
// when the package came from another machine with conflicting UIDs.
func NormalizeImportedPackage(dest, name string) error {
	mf := &explorer.Manifest{OpenCollection: "1.0.0"}
	mf.Info.Name = name
	mf.Meta.UID = NewPackageUID("collection")
	if err := explorer.WriteManifest(filepath.Join(dest, "opencollection.yml"), mf, "1.0.0"); err != nil {
		return err
	}
	docsDir := filepath.Join(dest, "docs")
	if err := os.MkdirAll(docsDir, 0o755); err != nil {
		return err
	}
	err := filepath.Walk(dest, func(path string, info os.FileInfo, err error) error {
		if err != nil || info.IsDir() {
			return err
		}
		rel, _ := filepath.Rel(dest, path)
		if packageSkipNormalize(rel) {
			return nil
		}
		// baseName, not name: the enclosing parameter is the collection's name,
		// and shadowing it worked only because it had been consumed already.
		baseName := info.Name()
		lower := strings.ToLower(baseName)
		switch {
		case lower == "folder.yml":
			ff, err := explorer.ReadFolder(path)
			if err != nil {
				return err
			}
			ff.Meta.UID = NewPackageUID("folder")
			return explorer.WriteFolder(path, ff)
		case strings.HasSuffix(lower, ".yml") || strings.HasSuffix(lower, ".yaml"):
			rf, err := explorer.ReadRequest(path)
			if err != nil {
				return nil
			}
			rf.Meta.UID = NewPackageUID("request")
			return explorer.WriteRequest(path, rf)
		case strings.HasSuffix(lower, ".md") || strings.HasSuffix(lower, ".markdown"):
			// Only root-level documents are collected into docs/; a Markdown
			// file already inside a folder or docs/ is where the author put it.
			if strings.ContainsRune(filepath.ToSlash(rel), '/') {
				return nil
			}
			// baseName, not name: `name` is the collection's name, and using it
			// here moved every root-level .md to docs/<collection-name> with no
			// extension, where the loader never found it. The document was
			// silently lost.
			target := filepath.Join(docsDir, baseName)
			for i := 2; ; i++ {
				if _, err := os.Stat(target); os.IsNotExist(err) {
					break
				}
				target = filepath.Join(docsDir, fmt.Sprintf("%s-%d%s", strings.TrimSuffix(baseName, filepath.Ext(baseName)), i, filepath.Ext(baseName)))
			}
			data, err := os.ReadFile(path)
			if err != nil {
				return err
			}
			if err := os.WriteFile(target, data, info.Mode().Perm()); err != nil {
				return err
			}
			return os.Remove(path)
		}
		return nil
	})
	return err
}

// collectionPackageJSON is the portable JSON form accepted by the importer.
// It mirrors request files rather than depending on UI-only model fields.
type collectionPackageJSON struct {
	Info struct {
		Name string `json:"name"`
	} `json:"info"`
	Requests []struct {
		Folder   string `json:"folder"`
		Name     string `json:"name"`
		Method   string `json:"method"`
		URL      string `json:"url"`
		Summary  string `json:"summary"`
		Params   []KV   `json:"params"`
		Headers  []KV   `json:"headers"`
		BodyType string `json:"bodyType"`
		BodyRaw  string `json:"bodyRaw"`
		BodyForm []KV   `json:"bodyForm"`
		Vars     []KV   `json:"vars"`
		Docs     string `json:"docs"`
	} `json:"requests"`
	Docs []struct {
		Name    string `json:"name"`
		Folder  string `json:"folder"`
		Content string `json:"content"`
	} `json:"docs"`
}

func ImportCollectionJSON(dest, name string, data []byte) error {
	var pkg collectionPackageJSON
	if err := json.Unmarshal(data, &pkg); err != nil {
		return fmt.Errorf(i18n.T("集合包 JSON 解析失败：%w"), err)
	}
	if pkg.Info.Name != "" {
		name = pkg.Info.Name
	}
	if err := os.MkdirAll(dest, 0o755); err != nil {
		return err
	}
	c := &collection{Name: name, Dir: dest, Envs: map[string]*environment{}}
	for i, item := range pkg.Requests {
		r := &Request{
			Name: item.Name, Folder: strings.Trim(item.Folder, "/"), Method: strings.ToUpper(item.Method),
			URL: item.URL, Summary: item.Summary, Params: item.Params, Headers: item.Headers,
			BodyType: item.BodyType, BodyRaw: item.BodyRaw, BodyForm: item.BodyForm,
			Vars: item.Vars, Docs: item.Docs, Seq: i + 1, AuthType: "none",
		}
		if r.Method == "" {
			r.Method = "GET"
		}
		if r.BodyType == "" {
			r.BodyType = "none"
		}
		if err := WriteImportedRequest(c, r); err != nil {
			return err
		}
	}
	for i, d := range pkg.Docs {
		dir := dest
		if strings.TrimSpace(d.Folder) != "" {
			dir = filepath.Join(dest, filepath.FromSlash(strings.Trim(d.Folder, "/")))
		}
		dir = filepath.Join(dir, "docs")
		if err := os.MkdirAll(dir, 0o755); err != nil {
			return err
		}
		fileName := SafeFileName(d.Name)
		if fileName == "" {
			fileName = fmt.Sprintf("doc-%d", i+1)
		}
		if !strings.HasSuffix(strings.ToLower(fileName), ".md") {
			fileName += ".md"
		}
		// Marshal the frontmatter instead of pasting it. A name containing a
		// newline or a colon produced a broken header, and the document then
		// failed to load with no clue why.
		fm, err := yaml.Marshal(map[string]any{
			"uid":  NewPackageUID("doc"),
			"name": d.Name,
			"seq":  i + 1,
		})
		if err != nil {
			return err
		}
		content := "---\n" + string(fm) + "---\n\n" + d.Content + "\n"
		if err := os.WriteFile(filepath.Join(dir, fileName), []byte(content), 0o644); err != nil {
			return err
		}
	}
	return nil
}
