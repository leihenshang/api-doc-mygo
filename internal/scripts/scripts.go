// Package scripts runs the small pre-request/post-response scripts of a
// request. goja gives users JavaScript semantics without executing a process.
package scripts

import (
	"encoding/json"
	"fmt"
	"time"

	"github.com/dop251/goja"
)

// Response is the read-only view exposed to post scripts and JS assertions.
type Response struct {
	Status  int
	Body    string
	JSON    any
	Headers map[string]string
}

// Run executes src with a bru.* helper object and returns the variables the
// script set. Callers seed vars with environment and request variables.
func Run(src string, vars map[string]string, resp *Response, timeout time.Duration) (map[string]string, error) {
	if vars == nil {
		vars = map[string]string{}
	}
	vm := goja.New()
	bru := vm.NewObject()
	_ = bru.Set("setVar", func(name string, value any) { vars[name] = fmt.Sprint(value) })
	_ = bru.Set("getVar", func(name string) string { return vars[name] })
	_ = bru.Set("setEnvVar", func(name string, value any) { vars[name] = fmt.Sprint(value) })
	_ = vm.Set("bru", bru)
	_ = vm.Set("console", map[string]any{
		"log": func(args ...any) {},
	})
	if resp != nil {
		_ = vm.Set("response", map[string]any{
			"status":  resp.Status,
			"body":    resp.Body,
			"json":    resp.JSON,
			"headers": resp.Headers,
		})
	}
	return vars, runWithTimeout(vm, src, timeout)
}

// EvalBool evaluates a JavaScript expression as a boolean, exposing the same
// response object as post scripts.
func EvalBool(expr string, resp Response, timeout time.Duration) (bool, error) {
	vm := goja.New()
	_ = vm.Set("response", map[string]any{
		"status":  resp.Status,
		"body":    resp.Body,
		"json":    resp.JSON,
		"headers": resp.Headers,
	})
	v, err := runValue(vm, "Boolean("+expr+")", timeout)
	if err != nil {
		return false, err
	}
	return v.ToBoolean(), nil
}

func runWithTimeout(vm *goja.Runtime, src string, timeout time.Duration) error {
	_, err := runValue(vm, src, timeout)
	return err
}

func runValue(vm *goja.Runtime, src string, timeout time.Duration) (goja.Value, error) {
	if timeout <= 0 {
		timeout = 5 * time.Second
	}
	timer := time.AfterFunc(timeout, func() { vm.Interrupt("script timeout") })
	defer timer.Stop()
	v, err := vm.RunString(src)
	if err != nil {
		return nil, fmt.Errorf("脚本执行失败：%w", err)
	}
	return v, nil
}

// DecodeJSON parses a response body for response.json. A non-JSON body is
// exposed as nil so scripts can still read response.body.
func DecodeJSON(body string) any {
	var v any
	if json.Unmarshal([]byte(body), &v) != nil {
		return nil
	}
	return v
}
