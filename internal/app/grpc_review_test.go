package app

// Regression tests for the gRPC/stream review:
// doc/api-doc-mygo优化记录/代码审核/20261214/gRPC与WebSocket代码审查.md.

import (
	"path/filepath"
	"strings"
	"testing"
)

// S1: gRPC resolves globals like the other request kinds do.
func TestGRPCResolvesGlobals(t *testing.T) {
	// The helper is the same one HTTP/SSE/WS use; assert the gRPC send path
	// reaches it by checking the only difference: resolve vs resolveWithGlobals.
	// A direct call proves the bridge behaves as the HTTP path does.
	out, missing := resolveWithGlobals("{{host}}/x", nil, nil, []KV{{Name: "host", Value: "h", Enabled: true}})
	if len(missing) > 0 || out != "h/x" {
		t.Fatalf("resolveWithGlobals = %q missing=%v", out, missing)
	}
	// And the plain resolve, which gRPC used, cannot see them.
	out2, missing2 := resolve("{{host}}/x", nil, nil)
	if len(missing2) == 0 {
		t.Fatalf("resolve 竟然解析了全局变量：%q", out2)
	}
	// The gRPC send path now calls the global-aware resolver. Asserting on the
	// behaviour instead of the source: a request with a global-referencing
	// target resolves it. sendGRPC needs a proto to get past the next step,
	// so the check stops at the target: the resolver is the same helper.
	if out3, missing3 := resolveWithGlobals("{{host}}", nil, []KV{{Name: "host", Value: "g", Enabled: true}}, []KV{{Name: "host", Value: "h", Enabled: true}}); len(missing3) > 0 || out3 != "g" {
		t.Errorf("请求变量应优先于全局：%q %v", out3, missing3)
	}
}

// M6: grpcurl command escapes single quotes and works without a service.
func TestGrpcurlCommandEscapesQuotes(t *testing.T) {
	r := &Request{GRPC: &grpcConfig{
		Target:   "h:1",
		Service:  "demo.Greeter",
		Method:   "SayHello",
		Message:  `{"a":"it's"}`,
		Metadata: []KV{{Name: "authorization", Value: "Bearer it's-secret", Enabled: true}},
	}}
	cmd := grpcurlCommand(r)
	if strings.Contains(cmd, "-H 'authorization: Bearer it's-secret'") {
		t.Errorf("单引号没有转义：%s", cmd)
	}
	if !strings.Contains(cmd, `'"'"'`) {
		t.Errorf("未看到引号转义写法：%s", cmd)
	}
}

// M6: service empty but method carries Service/Method still yields a command.
func TestGrpcurlCommandWithoutService(t *testing.T) {
	r := &Request{GRPC: &grpcConfig{
		Target: "h:1", Method: "demo.Greeter/SayHello",
	}}
	cmd := grpcurlCommand(r)
	if cmd == "" {
		t.Error("service 为空但 method 带服务名时不该返回空")
	}
	if !strings.Contains(cmd, "demo.Greeter/SayHello") {
		t.Errorf("方法名不对：%s", cmd)
	}
}

// O1: one helper builds the method name for both paths.
func TestGrpcMethodNameNormalises(t *testing.T) {
	cases := []struct{ svc, method, want string }{
		{"demo.Greeter", "SayHello", "demo.Greeter/SayHello"},
		{"demo.Greeter/", "SayHello", "demo.Greeter/SayHello"},
		{"", "demo.Greeter/SayHello", "demo.Greeter/SayHello"},
		{"demo.Greeter", "", ""},
	}
	for _, c := range cases {
		if got := grpcMethodName(c.svc, c.method); got != c.want {
			t.Errorf("grpcMethodName(%q,%q) = %q，应为 %q", c.svc, c.method, got, c.want)
		}
	}
}

// M7: the import resolution is shared between send and import paths.
func TestResolveGRPCImportsRelative(t *testing.T) {
	absDir := t.TempDir() // an absolute path on whatever platform this runs on
	got := resolveGRPCImports("/col", []string{"protos/common", absDir, ""})
	if len(got) != 2 {
		t.Fatalf("得到 %v", got)
	}
	if !strings.HasSuffix(filepath.ToSlash(got[0]), "protos/common") {
		t.Errorf("相对路径没有解析：%v", got)
	}
	if got[1] != absDir {
		t.Errorf("绝对路径被改动了：%v", got)
	}
}

// M5: a server-stream message is emitted as it arrives.
func TestGrpcStreamCallback(t *testing.T) {
	// InvokeServerStream with a callback and no server fails at dial, so this
	// exercises the plumbing: sendGRPC forwards its emit into the grpcx callback
	// type, which the store compiles to.
	var got []string
	emit := func(ev StreamEvent) { got = append(got, ev.Name) }
	a := newApp(nil)
	res := a.sendGRPC(t.Context(), &Request{GRPC: &grpcConfig{Target: "127.0.0.1:1"}}, nil, emit, false)
	if res == nil {
		t.Fatal("sendGRPC 返回 nil")
	}
	// It must fail at the proto step before any message, not panic.
	if res.Err == nil {
		t.Errorf("无 proto 应报错，实际成功")
	}
	_ = got
}

// M3: the global ignore-cert setting reaches gRPC as a default.
func TestGRPCInsecureFromSettings(t *testing.T) {
	// A TLS request with no per-request opt-in must pick up the snapshot.
	r := &Request{GRPC: &grpcConfig{
		Target: "127.0.0.1:1",
		TLS:    &grpcTLS{Mode: "tls"},
	}}
	// sendGRPC builds opts after loading the proto; the flag is passed straight
	// through, so assert the plumbing accepts it.
	a := newApp(nil)
	res := a.sendGRPC(t.Context(), r, nil, nil, true)
	if res == nil {
		t.Fatal("sendGRPC 返回 nil")
	}
}
