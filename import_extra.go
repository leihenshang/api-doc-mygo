package main

import (
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"sort"
	"strings"
)

// ---- Insomnia export v4 ----

func importInsomnia(c *collection, folder string, data []byte) (importReport, error) {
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
		return importReport{}, fmt.Errorf("Insomnia 文件解析失败：%w", err)
	}
	groups := map[string]string{}
	for _, r := range doc.Resources {
		if r.Type == "request_group" {
			groups[r.ID] = r.Name
		}
	}
	rep := importReport{}
	for _, item := range doc.Resources {
		if item.Type == "environment" {
			name := item.Name
			if name == "" {
				name = "insomnia-env"
			}
			env := &environment{Name: safeFileName(name), Secrets: map[string]string{}}
			keys := make([]string, 0, len(item.Data))
			for k := range item.Data {
				keys = append(keys, k)
			}
			sort.Strings(keys)
			for _, k := range keys {
				env.Vars = append(env.Vars, KV{Name: k, Value: fmt.Sprint(item.Data[k]), Enabled: true})
			}
			if err := saveEnvironment(c, env); err != nil {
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
		r := &Request{Name: item.Name, Method: strings.ToUpper(item.Method), URL: item.URL, BodyType: "none", AuthType: "none"}
		if r.Method == "" {
			r.Method = "GET"
		}
		for _, p := range item.Parameters {
			r.Params = append(r.Params, KV{Name: p.Name, Value: p.Value, Enabled: !p.Disabled})
		}
		for _, h := range item.Headers {
			r.Headers = append(r.Headers, KV{Name: h.Name, Value: h.Value, Enabled: !h.Disabled})
		}
		if item.Body.Text != "" {
			r.BodyRaw = item.Body.Text
			r.BodyType = "raw"
			if strings.Contains(item.Body.MimeType, "json") {
				r.BodyType = "json"
			}
		}
		r.Folder = folder
		if parent := groups[item.ParentID]; parent != "" {
			r.Folder = strings.Trim(folder+"/"+safeFileName(parent), "/")
		}
		if err := writeImportedRequest(c, r); err != nil {
			rep.Warnings = append(rep.Warnings, err.Error())
			continue
		}
		rep.Requests++
	}
	return rep, nil
}

// ---- Bruno .bru ----

// parseBru parses the small block language Bruno uses. It is intentionally
// tolerant: unknown blocks are ignored, while ~-prefixed rows are disabled.
func parseBru(data []byte) (*Request, error) {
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
			body = append(body, lines[j])
			depth += strings.Count(lines[j], "{") - strings.Count(lines[j], "}")
			if depth <= 0 {
				break
			}
		}
		i = j
		switch block {
		case "meta":
			for _, l := range body {
				if k, v, ok := bruKV(l); ok && k == "name" {
					r.Name = v
				}
			}
		case "get", "post", "put", "patch", "delete", "head", "options":
			r.Method = strings.ToUpper(block)
			for _, l := range body {
				k, v, ok := bruKV(l)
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
				if k, v, ok := bruKV(l); ok {
					disabled := strings.HasPrefix(k, "~")
					k = strings.TrimPrefix(k, "~")
					r.Headers = append(r.Headers, KV{Name: k, Value: v, Enabled: !disabled})
				}
			}
		case "params:query":
			for _, l := range body {
				if k, v, ok := bruKV(l); ok {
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
				if k, v, ok := bruKV(l); ok && k == "token" {
					r.AuthToken = v
				}
			}
		case "auth:basic":
			r.AuthType = "basic"
			for _, l := range body {
				if k, v, ok := bruKV(l); ok {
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
				if k, v, ok := bruKV(l); ok {
					r.Vars = append(r.Vars, KV{Name: k, Value: v, Enabled: true})
				}
			}
		}
	}
	if r.URL == "" {
		return nil, fmt.Errorf("没有找到 url")
	}
	if r.Method == "" {
		r.Method = "GET"
	}
	return r, nil
}

func bruKV(line string) (string, string, bool) {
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

func importBruno(c *collection, folder, path string) (importReport, error) {
	info, err := os.Stat(path)
	if err != nil {
		return importReport{}, err
	}
	rep := importReport{}
	if !info.IsDir() {
		data, err := os.ReadFile(path)
		if err != nil {
			return rep, err
		}
		r, err := parseBru(data)
		if err != nil {
			return rep, err
		}
		r.Folder = folder
		if err := writeImportedRequest(c, r); err != nil {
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
		r, err := parseBru(data)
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
		if err := writeImportedRequest(c, r); err != nil {
			rep.Warnings = append(rep.Warnings, err.Error())
		} else {
			rep.Requests++
		}
		return nil
	})
	return rep, err
}

// ---- OpenCollection package ----

func importCollectionPackage(parentDir, srcDir, name string) (string, error) {
	info, err := os.Stat(filepath.Join(srcDir, "opencollection.yml"))
	if err != nil {
		return "", fmt.Errorf("目录里没有 opencollection.yml")
	}
	if !info.Mode().IsRegular() {
		return "", fmt.Errorf("opencollection.yml 不是文件")
	}
	if strings.TrimSpace(name) == "" {
		name = filepath.Base(srcDir)
	}
	name = safeFileName(name)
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
	if err := copyTree(srcDir, dest); err != nil {
		return "", err
	}
	return dest, nil
}
