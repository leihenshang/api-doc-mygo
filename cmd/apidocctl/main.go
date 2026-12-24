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
	Body     string `json:"body,omitempty"`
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
	case "init":
		os.Exit(cmdInit(os.Args[2:]))
	case "list":
		os.Exit(cmdList(os.Args[2:]))
	case "run":
		os.Exit(cmdRun(os.Args[2:]))
	case "send":
		os.Exit(cmdSend(os.Args[2:]))
	case "help", "-h", "--help":
		usage()
	default:
		fmt.Fprintf(os.Stderr, "unknown command %q\n", os.Args[1])
		usage()
		os.Exit(2)
	}
}

func usage() {
	fmt.Fprintln(os.Stderr, "usage: apidocctl <init|list|run|send> [flags]")
	fmt.Fprintln(os.Stderr, "  init -dir DIR [-name NAME]        创建最小集合（清单/环境/示例请求）")
	fmt.Fprintln(os.Stderr, "  list -collection DIR [-filter S]  列出请求")
	fmt.Fprintln(os.Stderr, "  send -collection DIR -request R   发送一个请求并打印响应")
	fmt.Fprintln(os.Stderr, "  run  -collection DIR [-env E]     顺序执行并汇总")
}

// cmdInit creates the smallest collection that opens in the app: a manifest,
// one environment and one request. Exit codes match the other subcommands:
// 0 success, 1 the target already exists, 2 bad usage.
func cmdInit(args []string) int {
	fs := flag.NewFlagSet("init", flag.ContinueOnError)
	dir := fs.String("dir", "", "要创建的集合目录")
	name := fs.String("name", "", "集合名称，默认取目录名")
	if err := fs.Parse(args); err != nil {
		return 2
	}
	if *dir == "" {
		fmt.Fprintln(os.Stderr, "-dir is required")
		return 2
	}
	abs, err := filepath.Abs(*dir)
	if err != nil {
		fmt.Fprintln(os.Stderr, err)
		return 2
	}
	manifest := filepath.Join(abs, "opencollection.yml")
	if _, err := os.Stat(manifest); err == nil {
		fmt.Fprintf(os.Stderr, "集合已存在：%s\n", abs)
		return 1
	}
	collName := *name
	if collName == "" {
		collName = filepath.Base(abs)
	}
	if err := os.MkdirAll(filepath.Join(abs, "environments"), 0o755); err != nil {
		fmt.Fprintln(os.Stderr, err)
		return 2
	}
	write := func(rel, body string) error {
		return os.WriteFile(filepath.Join(abs, filepath.FromSlash(rel)), []byte(body), 0o644)
	}
	if err := write("opencollection.yml", fmt.Sprintf("opencollection: 1.0.0\ninfo:\n  name: %s\n", collName)); err != nil {
		fmt.Fprintln(os.Stderr, err)
		return 2
	}
	if err := write("environments/dev.yml", "info:\n  name: dev\nvars:\n  - name: host\n    value: http://127.0.0.1:2027\n    enabled: true\n"); err != nil {
		fmt.Fprintln(os.Stderr, err)
		return 2
	}
	if err := write("示例请求.yml", "info:\n  name: 示例请求\n  type: http\n  seq: 1\nhttp:\n  method: GET\n  url: '{{host}}/echo'\n  params:\n    - name: source\n      value: apidocctl\n      enabled: true\n"); err != nil {
		fmt.Fprintln(os.Stderr, err)
		return 2
	}
	fmt.Println(abs)
	return 0
}

// cmdSend sends exactly one request, prints the response and maps the outcome
// to an exit code so a script can branch on it: 0 ok, 1 HTTP error, 2 usage.
func cmdSend(args []string) int {
	fs := flag.NewFlagSet("send", flag.ContinueOnError)
	collection := fs.String("collection", "", "collection directory")
	want := fs.String("request", "", "request name or relative path")
	envName := fs.String("env", "", "environment name")
	timeoutSec := fs.Int("timeout", 20, "timeout seconds")
	showBody := fs.Bool("body", true, "print the response body")
	if err := fs.Parse(args); err != nil {
		return 2
	}
	if *collection == "" || *want == "" {
		fmt.Fprintln(os.Stderr, "-collection and -request are required")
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
	var hit *requestDesc
	for i := range reqs {
		rel, _ := filepath.Rel(*collection, reqs[i].Path)
		rel = filepath.ToSlash(rel)
		if reqs[i].File.Info.Name == *want || rel == *want || strings.TrimSuffix(filepath.Base(rel), filepath.Ext(rel)) == *want {
			hit = &reqs[i]
			break
		}
	}
	if hit == nil {
		fmt.Fprintf(os.Stderr, "找不到请求：%s\n", *want)
		return 1
	}
	client := &http.Client{Timeout: time.Duration(*timeoutSec) * time.Second}
	res := sendOne(context.Background(), client, *hit, vars, *showBody)
	if res.Error != "" {
		fmt.Fprintf(os.Stderr, "%s %s: %s\n", res.Method, res.URL, res.Error)
	}
	fmt.Printf("%d %dms\n", res.Status, res.Duration)
	if *showBody && res.Body != "" {
		fmt.Println(res.Body)
	}
	if res.Status == 0 || res.Status >= 400 {
		return 1
	}
	return 0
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
		if name == "opencollection.yml" || name == "folder.yml" || name == "globals.yml" || name == "globals.yaml" || strings.Contains(name, ".secrets.") {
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
		res := runOne(context.Background(), client, r, vars, false)
		for i := 0; i < *retry && !res.Passed; i++ {
			res = runOne(context.Background(), client, r, vars, false)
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

// sendOne is runOne with the response body captured, used by `send`. One
// request is made: sending twice to read the body would double the side
// effects of a POST.
func sendOne(ctx context.Context, client *http.Client, r requestDesc, vars map[string]string, wantBody bool) runResult {
	return runOne(ctx, client, r, vars, wantBody)
}

func runOne(ctx context.Context, client *http.Client, r requestDesc, vars map[string]string, wantBody bool) runResult {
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
		if p.Enabled && p.Name != "" {
			// Skip a row the address bar already carries with the same value:
			// the editor keeps the two in sync, so adding blindly sent
			// ?a=1&a=1 where the app sent ?a=1. Same rule as the SSE path.
			if vals, ok := q[p.Name]; ok && containsString(vals, expand(p.Value, vars)) {
				continue
			}
			q.Add(p.Name, expand(p.Value, vars))
		}
	}
	// An apikey auth injects here; only basic/bearer were handled, so CLI runs
	// of apikey-protected endpoints came back 401 while the app worked.
	apiKeyInQuery := ""
	if f.HTTP.Auth != nil && f.HTTP.Auth.Type == "apikey" && strings.EqualFold(f.HTTP.Auth.In, "query") {
		apiKeyInQuery = expand(f.HTTP.Auth.Key, vars)
		if apiKeyInQuery != "" {
			q.Set(apiKeyInQuery, expand(f.HTTP.Auth.Value, vars))
		}
	}
	u.RawQuery = q.Encode()
	var body io.Reader
	switch {
	case len(f.HTTP.Body.Form) > 0:
		// The form table is what the app sends; only Raw was read before, so a
		// form body went out empty and the endpoint answered 400.
		form := url.Values{}
		for _, kv := range f.HTTP.Body.Form {
			if kv.Enabled && kv.Name != "" {
				form.Add(kv.Name, expand(kv.Value, vars))
			}
		}
		body = strings.NewReader(form.Encode())
	case f.HTTP.Body.Raw != "":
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
	if len(f.HTTP.Body.Form) > 0 && req.Header.Get("Content-Type") == "" {
		req.Header.Set("Content-Type", "application/x-www-form-urlencoded")
	}
	if f.HTTP.Auth != nil {
		switch f.HTTP.Auth.Type {
		case "basic":
			req.SetBasicAuth(expand(f.HTTP.Auth.Username, vars), expand(f.HTTP.Auth.Password, vars))
		case "bearer":
			req.Header.Set("Authorization", "Bearer "+expand(f.HTTP.Auth.Token, vars))
		case "apikey":
			key := expand(f.HTTP.Auth.Key, vars)
			if key != "" && !strings.EqualFold(f.HTTP.Auth.In, "query") {
				req.Header.Set(key, expand(f.HTTP.Auth.Value, vars))
			}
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
	if wantBody {
		b, _ := io.ReadAll(io.LimitReader(resp.Body, 1<<20))
		res.Body = string(b)
	}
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

// containsString reports whether vals has s, used by the parameter de-dupe.
func containsString(vals []string, s string) bool {
	for _, v := range vals {
		if v == s {
			return true
		}
	}
	return false
}
