package scripts

import (
	"testing"
	"time"
)

func TestRunSetsVariablesAndReadsResponse(t *testing.T) {
	vars := map[string]string{"env": "e"}
	got, err := Run("bru.setVar('token', 'abc'); bru.setVar('env', 'x')", vars, nil, time.Second)
	if err != nil {
		t.Fatal(err)
	}
	if got["token"] != "abc" {
		t.Fatalf("vars = %+v", got)
	}
	var out map[string]string
	out, err = Run("bru.setVar('code', response.status); bru.setVar('name', response.json.name)", map[string]string{}, &Response{
		Status: 201, Body: `{"name":"demo"}`, JSON: DecodeJSON(`{"name":"demo"}`),
	}, time.Second)
	if err != nil {
		t.Fatal(err)
	}
	if out["code"] != "201" || out["name"] != "demo" {
		t.Fatalf("post vars = %+v", out)
	}
}

func TestRunTimeout(t *testing.T) {
	start := time.Now()
	if _, err := Run("while (true) {}", map[string]string{}, nil, 30*time.Millisecond); err == nil {
		t.Fatal("expected timeout")
	}
	if time.Since(start) > time.Second {
		t.Fatal("timeout did not interrupt")
	}
}

func TestEvalBool(t *testing.T) {
	ok, err := EvalBool("response.status === 200 && response.json.ok", Response{Status: 200, JSON: DecodeJSON(`{"ok":true}`)}, time.Second)
	if err != nil || !ok {
		t.Fatalf("EvalBool = %v, %v", ok, err)
	}
}
