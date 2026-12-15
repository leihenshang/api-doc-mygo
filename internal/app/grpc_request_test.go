package app

import (
	"context"
	"net"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"api-doc-mygo/internal/grpcx"

	"google.golang.org/grpc"
	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/status"
	"google.golang.org/protobuf/reflect/protoreflect"
	"google.golang.org/protobuf/types/dynamicpb"

	"github.com/egoist/mygo/ui"
)

const grpcTestProto = `syntax = "proto3";
package echo;
service Echo {
  rpc Say (Msg) returns (Msg);
  rpc List (Msg) returns (stream Msg);
}
message Msg { string text = 1; }
`

type grpcTestService interface{}

func TestGRPCRequestRoundTripAndPane(t *testing.T) {
	c := newImportCollection(t)
	protoPath := filepath.Join(c.Dir, "echo.proto")
	if err := os.WriteFile(protoPath, []byte(grpcTestProto), 0o644); err != nil {
		t.Fatal(err)
	}
	yml := `info:
  name: Say
  type: grpc
  seq: 1
grpc:
  target: 127.0.0.1:50051
  service: echo.Echo
  method: Say
  proto: echo.proto
  message: '{"text":"hi"}'
  stream: unary
`
	if err := os.WriteFile(filepath.Join(c.Dir, "say.yml"), []byte(yml), 0o644); err != nil {
		t.Fatal(err)
	}
	loaded, err := loadCollection(c.Dir)
	if err != nil {
		t.Fatal(err)
	}
	r := allRequests(loaded)[0]
	if r.Kind != "grpc" || r.GRPC == nil || r.GRPC.Proto != "echo.proto" {
		t.Fatalf("loaded = %+v grpc=%+v", r, r.GRPC)
	}
	r.GRPC.Stream = "server"
	r.GRPC.Compress = "gzip"
	if err := saveRequest(loaded, r); err != nil {
		t.Fatal(err)
	}
	back, err := loadCollection(c.Dir)
	if err != nil {
		t.Fatal(err)
	}
	got := allRequests(back)[0]
	if got.GRPC == nil || got.GRPC.Stream != "server" || got.GRPC.Compress != "gzip" {
		t.Fatalf("roundtrip = %+v", got.GRPC)
	}
	a := newApp([]*collection{back})
	a.openRequest(got)
	tt := ui.NewTester(a.view, 1120, 760)
	if !tt.HasText("gRPC 服务") || !tt.HasText("gRPC 请求消息") {
		t.Fatalf("gRPC pane missing: %q", tt.Texts())
	}
}

func TestGRPCSendUnaryAndServerStream(t *testing.T) {
	c := newImportCollection(t)
	if err := os.WriteFile(filepath.Join(c.Dir, "echo.proto"), []byte(grpcTestProto), 0o644); err != nil {
		t.Fatal(err)
	}
	l, err := grpcx.Load(context.Background(), filepath.Join(c.Dir, "echo.proto"), nil)
	if err != nil {
		t.Fatal(err)
	}
	say, _ := l.Method("Echo/Say")
	list, _ := l.Method("Echo/List")
	lis, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	srv := grpc.NewServer()
	desc := grpc.ServiceDesc{
		ServiceName: "echo.Echo",
		HandlerType: (*grpcTestService)(nil),
		Methods: []grpc.MethodDesc{{
			MethodName: "Say",
			Handler: func(srv any, ctx context.Context, dec func(any) error, interceptor grpc.UnaryServerInterceptor) (any, error) {
				in := dynamicpb.NewMessage(say.Input())
				if err := dec(in); err != nil {
					return nil, err
				}
				out := dynamicpb.NewMessage(say.Output())
				out.Set(say.Output().Fields().ByName("text"), protoreflect.ValueOfString("ok:"+in.Get(say.Input().Fields().ByName("text")).String()))
				return out, nil
			},
		}},
		Streams: []grpc.StreamDesc{{
			StreamName: "List", ServerStreams: true,
			Handler: func(srv any, stream grpc.ServerStream) error {
				in := dynamicpb.NewMessage(list.Input())
				if err := stream.RecvMsg(in); err != nil {
					return err
				}
				for i := 0; i < 2; i++ {
					out := dynamicpb.NewMessage(list.Output())
					out.Set(list.Output().Fields().ByName("text"), protoreflect.ValueOfString("item"))
					if err := stream.SendMsg(out); err != nil {
						return err
					}
				}
				return nil
			},
		}},
	}
	srv.RegisterService(&desc, struct{}{})
	go func() { _ = srv.Serve(lis) }()
	defer srv.Stop()

	a := newApp([]*collection{c})
	a.prefs.TimeoutSec = 3
	r := &Request{Kind: "grpc", Root: c.Dir, TimeoutSec: 3, GRPC: &grpcConfig{
		Target: lis.Addr().String(), Service: "echo.Echo", Method: "Say", Proto: "echo.proto", Message: `{"text":"hi"}`,
	}}
	res := a.sendGRPC(context.Background(), r, nil, nil, false)
	if res.Err != nil || res.Code != "OK" || !strings.Contains(res.Body, "ok:hi") {
		t.Fatalf("unary = %+v", res)
	}
	r.GRPC.Method, r.GRPC.Stream = "List", "server"
	res = a.sendGRPC(context.Background(), r, nil, nil, false)
	if res.Err != nil || !res.Stream || len(res.Messages) != 2 {
		t.Fatalf("stream = %+v", res)
	}
	r.GRPC.Method, r.GRPC.Stream = "Say", "unary"
	mcpOut, _ := a.mcpSend(c, r)
	if mcpOut["kind"] != "grpc" || mcpOut["code"] != "OK" {
		t.Fatalf("mcp grpc = %+v", mcpOut)
	}
}

func TestGRPCErrorCodeVisible(t *testing.T) {
	c := newImportCollection(t)
	if err := os.WriteFile(filepath.Join(c.Dir, "echo.proto"), []byte(grpcTestProto), 0o644); err != nil {
		t.Fatal(err)
	}
	lis, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	srv := grpc.NewServer()
	desc := grpc.ServiceDesc{
		ServiceName: "echo.Echo", HandlerType: (*grpcTestService)(nil),
		Methods: []grpc.MethodDesc{{
			MethodName: "Say",
			Handler: func(srv any, ctx context.Context, dec func(any) error, interceptor grpc.UnaryServerInterceptor) (any, error) {
				return nil, status.Error(codes.InvalidArgument, "bad input")
			},
		}},
	}
	srv.RegisterService(&desc, struct{}{})
	go func() { _ = srv.Serve(lis) }()
	defer srv.Stop()
	a := newApp([]*collection{c})
	a.prefs.TimeoutSec = 3
	r := &Request{Kind: "grpc", Root: c.Dir, TimeoutSec: 3, GRPC: &grpcConfig{
		Target: lis.Addr().String(), Service: "echo.Echo", Method: "Say", Proto: "echo.proto", Message: `{"text":"x"}`,
	}}
	res := a.sendGRPC(context.Background(), r, nil, nil, false)
	if res.Code != "InvalidArgument" || !strings.Contains(res.Body, "bad input") || res.Err != nil {
		t.Fatalf("error result = %+v", res)
	}
}
