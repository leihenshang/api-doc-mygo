// Package grpcx compiles .proto files at runtime and calls gRPC methods with
// dynamic messages, so the verification app needs no generated stubs.
package grpcx

import (
	"context"
	"crypto/tls"
	"crypto/x509"
	"fmt"
	"os"
	"path/filepath"
	"sort"
	"strings"
	"sync"
	"time"

	"github.com/bufbuild/protocompile"
	"google.golang.org/grpc"
	"google.golang.org/grpc/credentials"
	"google.golang.org/grpc/credentials/insecure"
	"google.golang.org/grpc/encoding/gzip"
	"google.golang.org/grpc/metadata"
	"google.golang.org/grpc/status"
	"google.golang.org/protobuf/encoding/protojson"
	"google.golang.org/protobuf/reflect/protoreflect"
	"google.golang.org/protobuf/types/dynamicpb"
)

type Loaded struct {
	File     protoreflect.FileDescriptor
	Services map[string]protoreflect.ServiceDescriptor
}

type Options struct {
	Target             string
	TLS                bool
	InsecureSkipVerify bool
	CertFile           string
	KeyFile            string
	CAFile             string
	Gzip               bool
	Timeout            time.Duration
	Metadata           map[string]string
}

type Result struct {
	Status   string
	Code     string
	Body     string
	Duration time.Duration
	Messages []string
	// Headers and Trailers are the response metadata. Trailers arrive only
	// after the stream ends, and servers put diagnostics there, so a caller
	// that drops them hides exactly the information a failed call needs.
	Headers  map[string]string
	Trailers map[string]string
}

// metaToMap flattens gRPC metadata to one value per key. Multi-value keys keep
// their values joined, which is what a user reading a response expects.
func metaToMap(md metadata.MD) map[string]string {
	if len(md) == 0 {
		return nil
	}
	out := make(map[string]string, len(md))
	for k, vals := range md {
		out[k] = strings.Join(vals, ", ")
	}
	return out
}

var loadCache sync.Map

type cacheEntry struct {
	mod  time.Time
	size int64
	l    *Loaded
}

func Load(ctx context.Context, protoPath string, imports []string) (*Loaded, error) {
	protoPath = strings.TrimSpace(protoPath)
	if protoPath == "" {
		return nil, fmt.Errorf("proto 路径为空")
	}
	abs, err := filepath.Abs(protoPath)
	if err != nil {
		return nil, err
	}
	if info, err := os.Stat(abs); err == nil {
		if cached, ok := loadCache.Load(abs); ok {
			if entry := cached.(cacheEntry); entry.mod.Equal(info.ModTime()) && entry.size == info.Size() {
				return entry.l, nil
			}
		}
	}
	paths := []string{filepath.Dir(abs)}
	paths = append(paths, imports...)
	compiler := protocompile.Compiler{
		Resolver: &protocompile.SourceResolver{ImportPaths: paths},
	}
	files, err := compiler.Compile(ctx, filepath.Base(abs))
	if err != nil {
		return nil, fmt.Errorf("编译 proto 失败：%w", err)
	}
	if len(files) == 0 {
		return nil, fmt.Errorf("proto 没有文件描述符")
	}
	fd, ok := files[0].(protoreflect.FileDescriptor)
	if !ok {
		return nil, fmt.Errorf("proto 描述符不可用")
	}
	l := &Loaded{File: fd, Services: map[string]protoreflect.ServiceDescriptor{}}
	svcs := fd.Services()
	for i := 0; i < svcs.Len(); i++ {
		svc := svcs.Get(i)
		l.Services[string(svc.FullName())] = svc
	}
	// Short names are a convenience; register one only if it is unambiguous.
	// Two packages can define a service with the same short name, and the
	// second used to overwrite the first, so "S/X" resolved to whichever was
	// written last.
	short := map[string]int{}
	for i := 0; i < svcs.Len(); i++ {
		short[string(svcs.Get(i).Name())]++
	}
	for i := 0; i < svcs.Len(); i++ {
		svc := svcs.Get(i)
		if short[string(svc.Name())] == 1 {
			l.Services[string(svc.Name())] = svc
		}
	}
	if info, err := os.Stat(abs); err == nil {
		// Size as well as mtime: a file rewritten within the filesystem's
		// timestamp resolution, or with mtime preserved (git checkout, copy),
		// used to hit the stale descriptor — and DiscardUnknown swallowed the
		// mismatched fields, so the call looked fine and returned nothing.
		loadCache.Store(abs, cacheEntry{mod: info.ModTime(), size: info.Size(), l: l})
	}
	return l, nil
}

func (l *Loaded) Method(name string) (protoreflect.MethodDescriptor, error) {
	name = strings.TrimPrefix(strings.TrimSpace(name), "/")
	if name == "" {
		return nil, fmt.Errorf("gRPC 方法为空")
	}
	var serviceName, methodName string
	if i := strings.LastIndex(name, "/"); i >= 0 {
		serviceName, methodName = name[:i], name[i+1:]
	} else {
		parts := strings.Split(name, ".")
		if len(parts) < 2 {
			return nil, fmt.Errorf("方法应写成 Service/Method")
		}
		serviceName, methodName = strings.Join(parts[:len(parts)-1], "."), parts[len(parts)-1]
	}
	svc, ok := l.Services[serviceName]
	if !ok {
		// A suffix match ("Greeter" for "demo.Greeter"). If more than one
		// service ends that way the result was whichever the map yielded
		// first, which is random by design; say so instead.
		var matches []protoreflect.ServiceDescriptor
		for full, s := range l.Services {
			if strings.HasSuffix(full, "."+serviceName) {
				matches = append(matches, s)
			}
		}
		if len(matches) > 1 {
			return nil, fmt.Errorf("service %q 有歧义：匹配到多个，请写全名", serviceName)
		}
		if len(matches) == 1 {
			svc, ok = matches[0], true
		}
	}
	if !ok {
		return nil, fmt.Errorf("找不到 service %q", serviceName)
	}
	m := svc.Methods().ByName(protoreflect.Name(methodName))
	if m == nil {
		return nil, fmt.Errorf("service %s 没有方法 %s", serviceName, methodName)
	}
	return m, nil
}

func dial(opts Options) (*grpc.ClientConn, error) {
	if strings.TrimSpace(opts.Target) == "" {
		return nil, fmt.Errorf("gRPC 地址为空")
	}
	var creds credentials.TransportCredentials
	if opts.TLS {
		cfg := &tls.Config{InsecureSkipVerify: opts.InsecureSkipVerify} // #nosec G402 -- explicit user option
		if opts.CAFile != "" {
			pem, err := os.ReadFile(opts.CAFile)
			if err != nil {
				return nil, fmt.Errorf("读取 CA：%w", err)
			}
			pool := x509.NewCertPool()
			if !pool.AppendCertsFromPEM(pem) {
				return nil, fmt.Errorf("CA 文件没有证书")
			}
			cfg.RootCAs = pool
		}
		if opts.CertFile != "" || opts.KeyFile != "" {
			cert, err := tls.LoadX509KeyPair(opts.CertFile, opts.KeyFile)
			if err != nil {
				return nil, fmt.Errorf("加载客户端证书：%w", err)
			}
			cfg.Certificates = []tls.Certificate{cert}
		}
		creds = credentials.NewTLS(cfg)
	} else {
		creds = insecure.NewCredentials()
	}
	callOpts := []grpc.DialOption{grpc.WithTransportCredentials(creds)}
	if opts.Gzip {
		callOpts = append(callOpts, grpc.WithDefaultCallOptions(grpc.UseCompressor(gzip.Name)))
	}
	return grpc.NewClient(opts.Target, callOpts...)
}

func contextWithOptions(ctx context.Context, opts Options) (context.Context, context.CancelFunc) {
	if opts.Timeout <= 0 {
		opts.Timeout = 20 * time.Second
	}
	ctx, cancel := context.WithTimeout(ctx, opts.Timeout)
	if len(opts.Metadata) > 0 {
		md := metadata.New(opts.Metadata)
		ctx = metadata.NewOutgoingContext(ctx, md)
	}
	return ctx, cancel
}

func Invoke(ctx context.Context, l *Loaded, methodName, reqJSON string, opts Options) (Result, error) {
	m, err := l.Method(methodName)
	if err != nil {
		return Result{}, err
	}
	conn, err := dial(opts)
	if err != nil {
		return Result{}, err
	}
	defer conn.Close()
	in := dynamicpb.NewMessage(m.Input())
	if strings.TrimSpace(reqJSON) == "" {
		reqJSON = "{}"
	}
	if err := (protojson.UnmarshalOptions{DiscardUnknown: true}).Unmarshal([]byte(reqJSON), in); err != nil {
		return Result{}, fmt.Errorf("请求 JSON 无效：%w", err)
	}
	out := dynamicpb.NewMessage(m.Output())
	ctx, cancel := contextWithOptions(ctx, opts)
	defer cancel()
	path := "/" + string(m.Parent().FullName()) + "/" + string(m.Name())
	start := time.Now()
	var hdr, trl metadata.MD
	err = conn.Invoke(ctx, path, in, out, grpc.Header(&hdr), grpc.Trailer(&trl))
	res := Result{Duration: time.Since(start), Code: status.Code(err).String(),
		Headers: metaToMap(hdr), Trailers: metaToMap(trl)}
	if err != nil {
		res.Status = err.Error()
		res.Body = fmt.Sprintf(`{"error":%q}`, err.Error())
		return res, nil
	}
	b, _ := protojson.MarshalOptions{Multiline: true, Indent: "  ", EmitUnpopulated: true}.Marshal(out)
	res.Status = "OK"
	res.Body = string(b)
	return res, nil
}

// InvokeServerStream runs a server-streaming call. onMessage, when non-nil, is
// called for each message as it arrives so the caller can show progress; the
// full list is still returned in Result.Messages.
func InvokeServerStream(ctx context.Context, l *Loaded, methodName, reqJSON string, opts Options, onMessage func(string)) (Result, error) {
	m, err := l.Method(methodName)
	if err != nil {
		return Result{}, err
	}
	conn, err := dial(opts)
	if err != nil {
		return Result{}, err
	}
	defer conn.Close()
	in := dynamicpb.NewMessage(m.Input())
	if strings.TrimSpace(reqJSON) == "" {
		reqJSON = "{}"
	}
	if err := (protojson.UnmarshalOptions{DiscardUnknown: true}).Unmarshal([]byte(reqJSON), in); err != nil {
		return Result{}, fmt.Errorf("请求 JSON 无效：%w", err)
	}
	path := "/" + string(m.Parent().FullName()) + "/" + string(m.Name())
	ctx, cancel := contextWithOptions(ctx, opts)
	defer cancel()
	stream, err := conn.NewStream(ctx, &grpc.StreamDesc{ServerStreams: true}, path)
	if err != nil {
		return Result{}, err
	}
	start := time.Now()
	if err := stream.SendMsg(in); err != nil {
		return Result{}, err
	}
	if err := stream.CloseSend(); err != nil {
		return Result{}, err
	}
	res := Result{Status: "OK"}
	for {
		out := dynamicpb.NewMessage(m.Output())
		err := stream.RecvMsg(out)
		if err != nil {
			if err.Error() == "EOF" {
				break
			}
			res.Code = status.Code(err).String()
			res.Status = err.Error()
			break
		}
		b, _ := protojson.MarshalOptions{Multiline: true, Indent: "  ", EmitUnpopulated: true}.Marshal(out)
		res.Messages = append(res.Messages, string(b))
		if onMessage != nil {
			onMessage(string(b))
		}
	}
	res.Duration = time.Since(start)
	// Header blocks until the server sends headers, so it is read after the
	// request is sent: calling it before SendMsg deadlocks.
	if hdr, err := stream.Header(); err == nil {
		res.Headers = metaToMap(hdr)
	}
	res.Trailers = metaToMap(stream.Trailer())
	res.Body = strings.Join(res.Messages, "\n")
	return res, nil
}

// MethodNames lists every RPC in the loaded file set as "package.Service/Method",
// sorted. The UI shows this as the schema so a user does not have to remember
// the exact spelling of a method.
func (l *Loaded) MethodNames() []string {
	if l == nil {
		return nil
	}
	// Load indexes each service by both its short and full name, so the same
	// descriptor is visited twice; dedupe by the rendered path.
	seen := map[string]bool{}
	var out []string
	for _, svc := range l.Services {
		methods := svc.Methods()
		for i := 0; i < methods.Len(); i++ {
			name := string(svc.FullName()) + "/" + string(methods.Get(i).Name())
			if seen[name] {
				continue
			}
			seen[name] = true
			out = append(out, name)
		}
	}
	sort.Strings(out)
	return out
}

// Read imports a file only to keep os imported for callers that build paths
// through this package (and to make missing file errors clearer in tests).
func Read(path string) ([]byte, error) {
	b, err := os.ReadFile(path)
	if err != nil {
		return nil, fmt.Errorf("读取 %s：%w", path, err)
	}
	return b, nil
}
