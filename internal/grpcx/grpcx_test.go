package grpcx

import (
	"context"
	"net"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"google.golang.org/grpc"
	"google.golang.org/grpc/metadata"
	"google.golang.org/protobuf/reflect/protoreflect"
	"google.golang.org/protobuf/types/dynamicpb"
)

const testProto = `syntax = "proto3";
package echo;
service Echo {
  rpc Say (Msg) returns (Msg);
  rpc List (Msg) returns (stream Msg);
}
message Msg { string text = 1; }
`

type testService interface{}

func TestLoadAndInvokeUnaryAndStream(t *testing.T) {
	dir := t.TempDir()
	protoPath := filepath.Join(dir, "echo.proto")
	if err := os.WriteFile(protoPath, []byte(testProto), 0o644); err != nil {
		t.Fatal(err)
	}
	l, err := Load(context.Background(), protoPath, nil)
	if err != nil {
		t.Fatal(err)
	}
	say, err := l.Method("Echo/Say")
	if err != nil {
		t.Fatal(err)
	}
	list, err := l.Method("echo.Echo/List")
	if err != nil {
		t.Fatal(err)
	}
	lis, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	srv := grpc.NewServer()
	desc := grpc.ServiceDesc{
		ServiceName: "echo.Echo",
		HandlerType: (*testService)(nil),
		Methods: []grpc.MethodDesc{{
			MethodName: "Say",
			Handler: func(srv any, ctx context.Context, dec func(any) error, interceptor grpc.UnaryServerInterceptor) (any, error) {
				in := dynamicpb.NewMessage(say.Input())
				if err := dec(in); err != nil {
					return nil, err
				}
				field := say.Input().Fields().ByName("text")
				out := dynamicpb.NewMessage(say.Output())
				out.Set(say.Output().Fields().ByName("text"), protoreflect.ValueOfString("ok:"+in.Get(field).String()))
				return out, nil
			},
		}},
		Streams: []grpc.StreamDesc{{
			StreamName:    "List",
			ServerStreams: true,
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

	opts := Options{Target: lis.Addr().String(), Timeout: 3e9}
	res, err := Invoke(context.Background(), l, "Echo/Say", `{"text":"hi"}`, opts)
	if err != nil {
		t.Fatal(err)
	}
	if res.Status != "OK" || !strings.Contains(res.Body, "ok:hi") {
		t.Fatalf("unary = %+v", res)
	}
	sres, err := InvokeServerStream(context.Background(), l, "Echo/List", `{"text":"x"}`, opts, nil)
	if err != nil {
		t.Fatal(err)
	}
	if len(sres.Messages) != 2 {
		t.Fatalf("stream = %+v", sres)
	}
}

func TestLoadCachesAndInvalidates(t *testing.T) {
	dir := t.TempDir()
	path := filepath.Join(dir, "cache.proto")
	if err := os.WriteFile(path, []byte(testProto), 0o644); err != nil {
		t.Fatal(err)
	}
	first, err := Load(context.Background(), path, nil)
	if err != nil {
		t.Fatal(err)
	}
	second, err := Load(context.Background(), path, nil)
	if err != nil || first != second {
		t.Fatalf("cache miss: %p %p %v", first, second, err)
	}
	time.Sleep(10 * time.Millisecond)
	if err := os.WriteFile(path, []byte(strings.Replace(testProto, "message Msg", "// changed\nmessage Msg", 1)), 0o644); err != nil {
		t.Fatal(err)
	}
	third, err := Load(context.Background(), path, nil)
	if err != nil || third == first {
		t.Fatalf("cache not invalidated: %p %p %v", third, first, err)
	}
}

// Metadata is part of the response: a failed call usually explains itself in a
// trailer, so both directions must be captured.
func TestInvokeCapturesHeaderAndTrailer(t *testing.T) {
	dir := t.TempDir()
	protoPath := filepath.Join(dir, "echo.proto")
	if err := os.WriteFile(protoPath, []byte(testProto), 0o644); err != nil {
		t.Fatal(err)
	}
	l, err := Load(context.Background(), protoPath, nil)
	if err != nil {
		t.Fatal(err)
	}
	say, err := l.Method("Echo/Say")
	if err != nil {
		t.Fatal(err)
	}
	lis, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	srv := grpc.NewServer()
	desc := grpc.ServiceDesc{
		ServiceName: "echo.Echo",
		HandlerType: (*testService)(nil),
		Methods: []grpc.MethodDesc{{
			MethodName: "Say",
			Handler: func(srv any, ctx context.Context, dec func(any) error, interceptor grpc.UnaryServerInterceptor) (any, error) {
				in := dynamicpb.NewMessage(say.Input())
				if err := dec(in); err != nil {
					return nil, err
				}
				_ = grpc.SetHeader(ctx, metadata.Pairs("x-request-id", "req-1"))
				grpc.SetTrailer(ctx, metadata.Pairs("x-elapsed", "12ms"))
				out := dynamicpb.NewMessage(say.Output())
				out.Set(say.Output().Fields().ByName("text"), protoreflect.ValueOfString("ok"))
				return out, nil
			},
		}},
	}
	srv.RegisterService(&desc, struct{}{})
	go func() { _ = srv.Serve(lis) }()
	defer srv.Stop()

	res, err := Invoke(context.Background(), l, "Echo/Say", `{"text":"hi"}`, Options{Target: lis.Addr().String(), Timeout: 3e9})
	if err != nil {
		t.Fatal(err)
	}
	if res.Headers["x-request-id"] != "req-1" {
		t.Errorf("headers = %+v", res.Headers)
	}
	if res.Trailers["x-elapsed"] != "12ms" {
		t.Errorf("trailers = %+v", res.Trailers)
	}
	if names := l.MethodNames(); len(names) != 2 || names[0] != "echo.Echo/List" {
		t.Errorf("MethodNames = %v", names)
	}
}
