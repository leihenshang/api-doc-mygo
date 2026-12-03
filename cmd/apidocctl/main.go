// apidocctl is the headless companion for listing and running a collection.
// It intentionally depends only on the shared file format, not on the UI.
package main

import (
	"context"
	"encoding/json"
	"encoding/xml"
	"flag"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"os"
	"path/filepath"
	"regexp"
	"sort"
	"strings"
	"time"

	"api-doc-mygo/internal/explorer"
)

type requestDesc struct {
	Path string
	File *explorer.RequestFile
}

type runResult struct {
	Name     string `json:"name"`
	Method   string `json:"method"`
	URL      string `json:"url"`
	Status   int    `json:"status"`
	Duration int64  `json:"durationMs"`
	Error    string `json:"error,omitempty"`
	Passed   bool   `json:"passed"`
}

func main() {
	if len(os.Args) < 2 {
		usage()
		os.Exit(2)
	}
	switch os.Args[1] {
	case "list":
		os.Exit(cmdList(os.Args[2:]))
	case "run":
		os.Exit(cmdRun(os.Args[2:]))
	case "help", "-h", "--help":
		usage()
	default:
		fmt.Fprintf(os.Stderr, "unknown command %q\n", os.Args[1])
		usage()
		os.Exit(2)
	}
}

func usage() {
	fmt.Fprintln(os.Stderr, "usage: apidocctl <list|run> -collection DIR [flags]")
}

func scanRequests(root string) ([]requestDesc, error) {
	var out []requestDesc
	err := filepath.Walk(root, func(path string, info os.FileInfo, err error) error {
		if err != nil {
			return err
		}
		if info.IsDir() {
			name := info.Name()
			if path != root && (name == ".trash" || name == "environments" || name == "assets" || strings.HasPrefix(name, ".")) {
				return filepath.SkipDir
			}
			return nil
		}
		name := strings.ToLower(info.Name())
		if !strings.HasSuffix(name, ".yml") && !strings.HasSuffix(name, ".yaml") {
			return nil
		}
		if name == "opencollection.yml" || name == "folder.yml" || name == "globals.yml" || strings.Contains(name, ".secrets.") {
			return nil
		}
		f, err := explorer.ReadRequest(path)
		if err != nil {
			return nil
		}
		out = append(out, requestDesc{Path: path, File: f})
		return nil
	})
	sort.SliceStable(out, func(i, j int) bool { return out[i].File.Info.Seq < out[j].File.Info.Seq })
	return out, err
}

func cmdList(args []string) int {
	fs := flag.NewFlagSet("list", flag.ContinueOnError)
	collection := fs.String("collection", "", "collection directory")
	filter := fs.String("filter", "", "substring filter")
	noColor := fs.Bool("no-color", false, "disable color")
	if err := fs.Parse(args); err != nil {
		return 2
	}
	_ = noColor
	if *collection == "" {
		fmt.Fprintln(os.Stderr, "-collection is required")
		return 2
	}
	reqs, err := scanRequests(*collection)
	if err != nil {
		fmt.Fprintln(os.Stderr, err)
		return 2
	}
	n := 0
	for _, r := range reqs {
		label := r.File.Info.Name
		u := r.File.HTTP.URL
		if *filter != "" && !strings.Contains(strings.ToLower(label+" "+u), strings.ToLower(*filter)) {
			continue
		}
		fmt.Printf("%-6s %s\t%s\n", strings.ToUpper(r.File.HTTP.Method), label, u)
		n++
	}
	if n == 0 {
		return 1
	}
	return 0
}

func cmdRun(args []string) int {
	fs := flag.NewFlagSet("run", flag.ContinueOnError)
	collection := fs.String("collection", "", "collection directory")
	envName := fs.String("env", "", "environment name")
	filter := fs.String("filter", "", "substring filter")
	timeoutSec := fs.Int("timeout", 20, "per-request timeout seconds")
	retry := fs.Int("retry", 0, "retry failed requests")
	reporter := fs.String("reporter", "text", "text|json|junit")
	noColor := fs.Bool("no-color", false, "disable color")
	if err := fs.Parse(args); err != nil {
		return 2
	}
	_ = noColor
	if *collection == "" {
		fmt.Fprintln(os.Stderr, "-collection is required")
		return 2
	}
	reqs, err := scanRequests(*collection)
	if err != nil {
		fmt.Fprintln(os.Stderr, err)
		return 2
	}
	vars := map[string]string{}
	if *envName != "" {
		if env, err := loadEnv(*collection, *envName); err == nil {
			vars = env
		} else {
			fmt.Fprintln(os.Stderr, err)
			return 2
		}
	}
	client := &http.Client{Timeout: time.Duration(*timeoutSec) * time.Second}
	var results []runResult
	for _, r := range reqs {
		label := r.File.Info.Name
		u := r.File.HTTP.URL
		if *filter != "" && !strings.Contains(strings.ToLower(label+" "+u), strings.ToLower(*filter)) {
			continue
		}
		res := runOne(context.Background(), client, r, vars)
		for i := 0; i < *retry && !res.Passed; i++ {
			res = runOne(context.Background(), client, r, vars)
		}
		results = append(results, res)
	}
	switch *reporter {
	case "json":
		b, _ := json.MarshalIndent(results, "", "  ")
		fmt.Println(string(b))
	case "junit":
		b, _ := junit(results)
		fmt.Println(string(b))
	default:
		for _, r := range results {
			state := "PASS"
			if !r.Passed {
				state = "FAIL"
			}
			fmt.Printf("%s %-6s %-30s %d %dms", state, r.Method, r.Name, r.Status, r.Duration)
			if r.Error != "" {
				fmt.Printf(" %s", r.Error)
			}
			fmt.Println()
		}
	}
	for _, r := range results {
		if !r.Passed {
			return 1
		}
	}
	return 0
}

func loadEnv(root, name string) (map[string]string, error) {
	path := filepath.Join(root, "environments", name+".yml")
	env, err := explorer.ReadEnv(path)
	if err != nil {
		return nil, fmt.Errorf("读取环境 %s：%w", name, err)
	}
	out := map[string]string{}
	for _, v := range env.Vars {
		if v.Enabled {
			out[v.Name] = v.Value
		}
	}
	return out, nil
}

var varPattern = regexp.MustCompile(`\{\{\s*([^{}]+?)\s*\}\}`)

func expand(s string, vars map[string]string) string {
	return varPattern.ReplaceAllStringFunc(s, func(m string) string {
		name := strings.TrimSpace(m[2 : len(m)-2])
		name = strings.TrimPrefix(name, ".")
		name = strings.TrimPrefix(name, "_.")
		if v, ok := vars[name]; ok {
			return v
		}
		return m
	})
}

func runOne(ctx context.Context, client *http.Client, r requestDesc, vars map[string]string) runResult {
	f := r.File
	res := runResult{Name: f.Info.Name}
	if f.HTTP.URL == "" {
		res.Error = "not an HTTP request"
		return res
	}
	res.Method = strings.ToUpper(f.HTTP.Method)
	res.URL = expand(f.HTTP.URL, vars)
	u, err := url.Parse(res.URL)
	if err != nil {
		res.Error = err.Error()
		return res
	}
	q := u.Query()
	for _, p := range f.HTTP.Params {
		if p.Enabled {
			q.Add(p.Name, expand(p.Value, vars))
		}
	}
	u.RawQuery = q.Encode()
	var body io.Reader
	if f.HTTP.Body.Raw != "" {
		body = strings.NewReader(expand(f.HTTP.Body.Raw, vars))
	}
	req, err := http.NewRequestWithContext(ctx, res.Method, u.String(), body)
	if err != nil {
		res.Error = err.Error()
		return res
	}
	for _, h := range f.HTTP.Headers {
		if h.Enabled {
			req.Header.Set(h.Name, expand(h.Value, vars))
		}
	}
	if f.HTTP.Auth != nil {
		switch f.HTTP.Auth.Type {
		case "basic":
			req.SetBasicAuth(expand(f.HTTP.Auth.Username, vars), expand(f.HTTP.Auth.Password, vars))
		case "bearer":
			req.Header.Set("Authorization", "Bearer "+expand(f.HTTP.Auth.Token, vars))
		}
	}
	start := time.Now()
	resp, err := client.Do(req)
	res.Duration = time.Since(start).Milliseconds()
	if err != nil {
		res.Error = err.Error()
		return res
	}
	defer resp.Body.Close()
	res.Status = resp.StatusCode
	res.Passed = resp.StatusCode < 400
	if !res.Passed {
		res.Error = resp.Status
	}
	return res
}

type junitSuites struct {
	XMLName  xml.Name     `xml:"testsuites"`
	Tests    int          `xml:"tests,attr"`
	Failures int          `xml:"failures,attr"`
	Suites   []junitSuite `xml:"testsuite"`
}
type junitSuite struct {
	Name     string      `xml:"name,attr"`
	Tests    int         `xml:"tests,attr"`
	Failures int         `xml:"failures,attr"`
	Cases    []junitCase `xml:"testcase"`
}
type junitCase struct {
	Name    string        `xml:"name,attr"`
	Time    string        `xml:"time,attr"`
	Failure *junitFailure `xml:"failure,omitempty"`
}
type junitFailure struct {
	Message string `xml:"message,attr"`
	Text    string `xml:",chardata"`
}

func junit(results []runResult) ([]byte, error) {
	s := junitSuite{Name: "apidocctl"}
	for _, r := range results {
		c := junitCase{Name: r.Name, Time: fmt.Sprintf("%.3f", float64(r.Duration)/1000)}
		if !r.Passed {
			c.Failure = &junitFailure{Message: r.Error, Text: r.Error}
			s.Failures++
		}
		s.Cases = append(s.Cases, c)
	}
	s.Tests = len(s.Cases)
	return xml.MarshalIndent(junitSuites{Tests: s.Tests, Failures: s.Failures, Suites: []junitSuite{s}}, "", "  ")
}
