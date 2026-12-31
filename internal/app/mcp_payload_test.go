package app

import (
	"encoding/json"
	"testing"

	"api-doc-mygo/internal/mcp"
)

// Every MCP payload must use lower-case keys. Before this, KV rows carried the Go
// field names, so one get_request answer mixed `headers[].Name` with
// `response.fields[].name` and a client had to know which sub-object it was in.
func TestMCPPayloadKeysAreLowerCase(t *testing.T) {
	_, tools := mcpToolsFor(t)

	if _, err := mcpInvoke(t, tools, "create_request", map[string]any{
		"name": "键名", "method": "POST", "url": "http://example.test/x",
		"headers":    []any{map[string]any{"name": "X-Token", "value": "abc"}},
		"params":     []any{map[string]any{"name": "q", "value": "1"}},
		"bodyForm":   []any{map[string]any{"name": "f", "value": "2"}},
		"vars":       []any{map[string]any{"name": "v", "value": "3"}},
		"fields":     []any{map[string]any{"name": "id", "type": "string", "required": true}},
		"assertions": []any{map[string]any{"name": "状态", "expr": "response.status == 200"}},
		"response": map[string]any{
			"status":  200,
			"headers": []any{map[string]any{"name": "Content-Type", "value": "application/json"}},
			"fields":  []any{map[string]any{"name": "ok", "type": "bool"}},
		},
	}); err != nil {
		t.Fatalf("create_request: %v", err)
	}

	out, err := mcpInvoke(t, tools, "get_request", map[string]any{"id": "键名.yml"})
	if err != nil {
		t.Fatalf("get_request: %v", err)
	}
	var got map[string]any
	if err := json.Unmarshal([]byte(out), &got); err != nil {
		t.Fatalf("get_request is not JSON: %v", err)
	}

	// Walk every nested object and fail on any capitalised key. This catches a
	// struct that lost its json tags, which is how the inconsistency appeared.
	walkKeys(t, "request", got)
}

// walkKeys fails when an object key starts with an upper-case letter, and
// recurses into arrays so a row inside a table is checked too.
func walkKeys(t *testing.T, path string, v any) {
	t.Helper()
	switch node := v.(type) {
	case map[string]any:
		for k, child := range node {
			if k != "" && k[0] >= 'A' && k[0] <= 'Z' {
				t.Errorf("%s has an upper-case key %q; MCP payloads are lower-case", path, k)
			}
			walkKeys(t, path+"."+k, child)
		}
	case []any:
		for i, child := range node {
			walkKeys(t, path+"[]", child)
			_ = i
		}
	}
}

// A client that reads a request and writes it back must not lose the checks:
// assertions was returned by get_request but applyRequestArgs never read it, so
// every round trip silently dropped them.
func TestMCPAssertionsRoundTrip(t *testing.T) {
	_, tools := mcpToolsFor(t)

	if _, err := mcpInvoke(t, tools, "create_request", map[string]any{
		"name": "断言", "method": "GET", "url": "http://example.test/a",
		"assertions": []any{
			map[string]any{"name": "状态", "expr": "response.status == 200"},
			map[string]any{"expr": "response.body.id != ''"},
		},
	}); err != nil {
		t.Fatalf("create_request: %v", err)
	}

	out, err := mcpInvoke(t, tools, "get_request", map[string]any{"id": "断言.yml"})
	if err != nil {
		t.Fatalf("get_request: %v", err)
	}
	var got struct {
		Assertions []struct {
			Name string `json:"name"`
			Expr string `json:"expr"`
		} `json:"assertions"`
	}
	if err := json.Unmarshal([]byte(out), &got); err != nil {
		t.Fatal(err)
	}
	if len(got.Assertions) != 2 {
		t.Fatalf("assertions = %+v, want the two that were written", got.Assertions)
	}
	if got.Assertions[0].Expr != "response.status == 200" {
		t.Errorf("first assertion = %+v", got.Assertions[0])
	}
	// A row without a name keeps the expression as its label rather than being
	// dropped: the check matters, the label does not.
	if got.Assertions[1].Name != "response.body.id != ''" {
		t.Errorf("unnamed assertion lost its fallback name: %+v", got.Assertions[1])
	}
}

// The protocol layer must hand a client both forms: text for a client that only
// reads content, and structuredContent for one that reads fields.
func TestMCPStructuredContentOnSuccessAndFailure(t *testing.T) {
	a, tools := mcpContractApp(t, true)
	_ = a
	srv := mcp.NewServer()
	srv.Token = "t"
	srv.SetTools(tools)
	h := srv.Handler()

	call := func(name string, args map[string]any) map[string]any {
		t.Helper()
		payload, _ := json.Marshal(map[string]any{
			"jsonrpc": "2.0", "id": 1, "method": "tools/call",
			"params": map[string]any{"name": name, "arguments": args},
		})
		code, out := mcpPost(t, h, string(payload))
		if code != 200 {
			t.Fatalf("%s: HTTP %d", name, code)
		}
		res, _ := out["result"].(map[string]any)
		if res == nil {
			t.Fatalf("%s: no result: %+v", name, out)
		}
		return res
	}

	// Success: a JSON payload also arrives as structuredContent.
	res := call("list_collections", map[string]any{})
	if _, ok := res["content"].([]any); !ok {
		t.Fatalf("content missing: %+v", res)
	}
	if _, ok := res["structuredContent"].(map[string]any); !ok {
		t.Errorf("JSON list did not produce object structuredContent: %+v", res)
	}

	// Failure: the code travels with the message, and isError is set.
	res = call("get_request", map[string]any{"id": "no-such-id"})
	if res["isError"] != true {
		t.Fatalf("failure not marked isError: %+v", res)
	}
	sc, ok := res["structuredContent"].(map[string]any)
	if !ok {
		t.Fatalf("failure has no structuredContent: %+v", res)
	}
	if sc["code"] != mcp.CodeNotFound {
		t.Errorf("failure code = %v, want %s", sc["code"], mcp.CodeNotFound)
	}
	if sc["message"] == "" {
		t.Error("failure carries no message")
	}
}

// Codes must be stable values, not free text: these are the names clients
// branch on, so a rename is a breaking change and this table pins them.
func TestMCPErrorCodesAreStable(t *testing.T) {
	want := map[string]string{
		mcp.CodeNotFound:   "NOT_FOUND",
		mcp.CodeAmbiguous:  "AMBIGUOUS",
		mcp.CodeMissingArg: "MISSING_ARG",
		mcp.CodeInvalidArg: "INVALID_ARG",
		mcp.CodeReadOnly:   "READ_ONLY",
		mcp.CodeConflict:   "CONFLICT",
		mcp.CodeFailed:     "FAILED",
	}
	for got, expect := range want {
		if got != expect {
			t.Errorf("code %q, want %q", got, expect)
		}
	}
}
