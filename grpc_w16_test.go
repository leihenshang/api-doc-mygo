package main

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

const w16Proto = `syntax = "proto3";
package demo;
service Greeter {
  rpc SayHello (Msg) returns (Msg);
}
message Msg { string name = 1; }
`

// The schema button compiles the proto and lists its RPCs; a broken proto
// reports the compiler error instead of an empty list.
func TestLoadGRPCMethods(t *testing.T) {
	c := testDiskCollection(t)
	protoPath := filepath.Join(c.Dir, "greeter.proto")
	if err := os.WriteFile(protoPath, []byte(w16Proto), 0o644); err != nil {
		t.Fatal(err)
	}
	r := &Request{ID: "g.yml", Name: "grpc", Kind: "grpc", Root: c.Dir,
		GRPC: &grpcConfig{Proto: "greeter.proto", Target: "127.0.0.1:50051", Service: "demo.Greeter", Method: "SayHello"}}
	a := newApp([]*collection{c})
	a.loadGRPCMethods(r)
	if len(a.grpcMethods) != 1 || a.grpcMethods[0] != "demo.Greeter/SayHello" {
		t.Fatalf("methods = %v (%s)", a.grpcMethods, a.grpcSchemaMsg)
	}

	// A bad proto clears the list and explains why.
	r.GRPC.Proto = "missing.proto"
	a.loadGRPCMethods(r)
	if len(a.grpcMethods) != 0 || !strings.Contains(a.grpcSchemaMsg, "失败") {
		t.Errorf("broken proto: methods=%v msg=%q", a.grpcMethods, a.grpcSchemaMsg)
	}
}

// grpcurl output must match the request's transport settings: plaintext for a
// plain connection, TLS flags when TLS is configured, metadata as -H.
func TestGrpcurlCommand(t *testing.T) {
	r := &Request{GRPC: &grpcConfig{
		Target: "127.0.0.1:50051", Service: "demo.Greeter", Method: "SayHello",
		Message:  `{"name":"alice"}`,
		Metadata: []KV{{Name: "x-token", Value: "abc", Enabled: true}, {Name: "off", Value: "x"}},
	}}
	got := grpcurlCommand(r)
	for _, want := range []string{
		"grpcurl", "-plaintext", `-d '{"name":"alice"}'`, "-H 'x-token: abc'",
		"127.0.0.1:50051", "demo.Greeter/SayHello",
	} {
		if !strings.Contains(got, want) {
			t.Errorf("grpcurl missing %q: %s", want, got)
		}
	}
	if strings.Contains(got, "off") {
		t.Errorf("disabled metadata leaked: %s", got)
	}

	r.GRPC.TLS = &grpcTLS{Mode: "tls", InsecureSkipVerify: true, CA: "ca.pem"}
	got = grpcurlCommand(r)
	if strings.Contains(got, "-plaintext") || !strings.Contains(got, "-insecure") || !strings.Contains(got, "-cacert ca.pem") {
		t.Errorf("tls flags wrong: %s", got)
	}

	// Missing service or method yields no command rather than a broken one.
	if cmd := grpcurlCommand(&Request{GRPC: &grpcConfig{Target: "x"}}); cmd != "" {
		t.Errorf("incomplete request produced %q", cmd)
	}
}
