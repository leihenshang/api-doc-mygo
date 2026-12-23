package app

import (
	"strings"
	"testing"

	"github.com/egoist/mygo/ui"
)

func TestCurlRoundTrip(t *testing.T) {
	r := &Request{
		Method: "POST", URL: "https://example.test/users",
		Headers:  []KV{{Name: "Content-Type", Value: "application/json", Enabled: true}},
		BodyType: "json", BodyRaw: `{"name":"a"}`,
	}
	cmd := cURLCommand(r)
	if !strings.Contains(cmd, "curl -X POST") || !strings.Contains(cmd, "Content-Type: application/json") {
		t.Fatalf("curl = %s", cmd)
	}
	got, err := parseCurlImport(cmd)
	if err != nil {
		t.Fatal(err)
	}
	if got.Method != "POST" || got.URL != r.URL || got.BodyRaw != r.BodyRaw || len(got.Headers) != 1 {
		t.Fatalf("parsed = %+v", got)
	}
}

func TestCodeSnippetLanguages(t *testing.T) {
	r := &Request{Method: "GET", URL: "https://example.test", Headers: []KV{{Name: "X", Value: "1", Enabled: true}}}
	for _, lang := range []string{"curl", "fetch", "axios", "go", "python"} {
		if got := codeSnippet(r, lang); !strings.Contains(got, "example.test") {
			t.Errorf("%s snippet = %q", lang, got)
		}
	}
}

// A request exported as code must carry the actual variable values rather
// than the {{placeholders}}, and a query pair that is already in the URL must
// not be appended a second time by the parameter table.
func TestCurlCommandResolvesVariablesAndSkipsDuplicateQuery(t *testing.T) {
	env := &environment{Name: "dev", Vars: []KV{
		{Name: "baseUrl", Value: "https://10.0.0.70", Enabled: true},
		{Name: "ipAddress", Value: "10.0.0.2", Enabled: true},
		{Name: "ipamToken", Value: "tok-123", Enabled: true},
	}}
	r := &Request{
		Method: "GET",
		URL:    "{{baseUrl}}/ip?address={{ipAddress}}",
		Params: []KV{
			{Name: "address", Value: "{{ipAddress}}", Enabled: true},
			{Name: "page", Value: "2", Enabled: true},
		},
		Headers: []KV{{Name: "Authorization", Value: "{{ipamToken}}", Enabled: true}},
	}
	resolved := resolveCodeRequest(r, env)
	cmd := cURLCommand(resolved)
	if strings.Contains(cmd, "{{") {
		t.Fatalf("curl still carries placeholders: %s", cmd)
	}
	for _, want := range []string{
		"https://10.0.0.70/ip?address=10.0.0.2&page=2",
		"Authorization: tok-123",
	} {
		if !strings.Contains(cmd, want) {
			t.Errorf("curl lacks %q: %s", want, cmd)
		}
	}
	if strings.Count(cmd, "address=10.0.0.2") != 1 {
		t.Errorf("query parameter duplicated in curl: %s", cmd)
	}
}

// "导出 CURL" in the request menu opens the code dialog with curl selected,
// instead of copying silently, and the dialog text has the variables resolved.
func TestExportCurlOpensCodeDialogWithResolvedValues(t *testing.T) {
	c := testDiskCollection(t)
	c.Envs["dev"] = &environment{Name: "dev", Vars: []KV{
		{Name: "baseUrl", Value: "https://10.0.0.70", Enabled: true},
		{Name: "ipamToken", Value: "tok-123", Enabled: true},
	}}
	c.EnvOrder = []string{"dev"}
	r, err := createRequest(c, "", "导出")
	if err != nil {
		t.Fatal(err)
	}
	r.URL = "{{baseUrl}}/ip"
	r.Headers = []KV{{Name: "Authorization", Value: "{{ipamToken}}", Enabled: true}}
	a := newApp([]*collection{c})
	a.openRequest(r)
	tt := ui.NewTester(a.view, 1120, 760)
	tt.Frame()
	if err := tt.Click("请求更多"); err != nil {
		t.Fatal(err)
	}
	if err := chooseMenuItem(tt, T("导出 CURL")); err != nil {
		t.Fatal(err)
	}
	tt.Frame()
	if !a.codeOpen.Get() {
		t.Fatal("导出 CURL did not open the code dialog")
	}
	if a.codeLang != "curl" {
		t.Errorf("language = %q, want curl", a.codeLang)
	}
	if !strings.Contains(a.codeText, "https://10.0.0.70/ip") || !strings.Contains(a.codeText, "tok-123") {
		t.Errorf("generated code was not resolved: %s", a.codeText)
	}
	if strings.Contains(a.codeText, "{{") {
		t.Errorf("generated code still has placeholders: %s", a.codeText)
	}
}
