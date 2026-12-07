package app

import (
	"context"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"sort"
	"strings"
	"time"

	"api-doc-mygo/internal/grpcx"
)

// sendGRPC runs a request whose Kind is grpc. Variables are resolved before
// compiling the proto so paths and messages can use {{env}}/{{requestVar}}.
func (a *app) sendGRPC(ctx context.Context, r *Request, env *environment) *result {
	res := &result{URL: r.Name, Method: "GRPC", At: time.Now()}
	if r.GRPC == nil {
		res.Err = errors.New(T("gRPC 配置为空"))
		return res
	}
	root := r.Root
	if root == "" {
		if c := a.currentCollection(); c != nil {
			root = c.Dir
		}
	}
	resolveText := func(s string) (string, error) {
		out, missing := resolve(s, env, r.Vars)
		if len(missing) > 0 {
			return "", fmt.Errorf(T("缺少变量：%s"), strings.Join(missing, ", "))
		}
		return out, nil
	}
	target, err := resolveText(r.GRPC.Target)
	if err != nil {
		res.Err = err
		return res
	}
	if strings.TrimSpace(target) == "" {
		res.Err = errors.New(T("gRPC 地址为空"))
		return res
	}
	protoPath := r.GRPC.Proto
	if protoPath != "" && !filepath.IsAbs(protoPath) {
		protoPath = filepath.Join(root, filepath.FromSlash(protoPath))
	}
	var imports []string
	for _, imp := range r.GRPC.Imports {
		if imp != "" && !filepath.IsAbs(imp) {
			imp = filepath.Join(root, filepath.FromSlash(imp))
		}
		imports = append(imports, imp)
	}
	l, err := grpcx.Load(ctx, protoPath, imports)
	if err != nil {
		res.Err = err
		return res
	}
	method := strings.Trim(r.GRPC.Service+"/"+r.GRPC.Method, "/")
	if r.GRPC.Service == "" && strings.Contains(r.GRPC.Method, "/") {
		method = r.GRPC.Method
	}
	message, err := resolveText(r.GRPC.Message)
	if err != nil {
		res.Err = err
		return res
	}
	md := map[string]string{}
	for _, kv := range r.GRPC.Metadata {
		if !kv.Enabled || kv.Name == "" {
			continue
		}
		value, err := resolveText(kv.Value)
		if err != nil {
			res.Err = err
			return res
		}
		md[kv.Name] = value
	}
	opts := grpcx.Options{
		Target: target, Metadata: md, Gzip: strings.EqualFold(r.GRPC.Compress, "gzip"),
		Timeout: time.Duration(r.TimeoutSec) * time.Second,
	}
	if opts.Timeout <= 0 {
		opts.Timeout = time.Duration(a.prefs.TimeoutSec) * time.Second
	}
	if r.GRPC.TLS != nil && r.GRPC.TLS.Mode != "" && r.GRPC.TLS.Mode != "none" {
		opts.TLS = true
		opts.InsecureSkipVerify = r.GRPC.TLS.InsecureSkipVerify
		opts.CAFile = absAgainst(root, r.GRPC.TLS.CA)
		opts.CertFile = absAgainst(root, r.GRPC.TLS.Cert)
		opts.KeyFile = absAgainst(root, r.GRPC.TLS.Key)
	}
	stream := strings.EqualFold(r.GRPC.Stream, "server")
	var rpc grpcx.Result
	if stream {
		rpc, err = grpcx.InvokeServerStream(ctx, l, method, message, opts)
	} else {
		rpc, err = grpcx.Invoke(ctx, l, method, message, opts)
	}
	if err != nil {
		res.Err = err
		return res
	}
	res.Code = rpc.Code
	res.StatusText = rpc.Status
	res.Body = rpc.Body
	res.Size = len(rpc.Body)
	res.Duration = rpc.Duration
	res.Messages = rpc.Messages
	res.Stream = stream
	res.Trailers = metaKVs(rpc.Trailers)
	res.RespHeaders = metaKVs(rpc.Headers)
	return res
}

func absAgainst(root, path string) string {
	if path == "" || filepath.IsAbs(path) {
		return path
	}
	return filepath.Join(root, filepath.FromSlash(path))
}

// metaKVs turns gRPC metadata into sorted rows for display. Sorting keeps the
// panel stable between calls; map order is random and would make identical
// responses look different.
func metaKVs(m map[string]string) []KV {
	if len(m) == 0 {
		return nil
	}
	keys := make([]string, 0, len(m))
	for k := range m {
		keys = append(keys, k)
	}
	sort.Strings(keys)
	out := make([]KV, 0, len(keys))
	for _, k := range keys {
		out = append(out, KV{Name: k, Value: m[k], Enabled: true})
	}
	return out
}

// grpcurlCommand renders the equivalent grpcurl invocation. It is the fastest
// way to hand a failing call to someone else, and it does not need this app.
func grpcurlCommand(r *Request) string {
	if r == nil || r.GRPC == nil {
		return ""
	}
	service := strings.TrimSpace(r.GRPC.Service)
	method := strings.TrimSpace(r.GRPC.Method)
	full := strings.Trim(strings.TrimSuffix(service, "/")+"/"+strings.TrimPrefix(method, "/"), "/")
	if service == "" || method == "" {
		return ""
	}
	full = strings.ReplaceAll(full, "//", "/")
	args := []string{"grpcurl"}
	if r.GRPC.TLS == nil || r.GRPC.TLS.Mode == "" || r.GRPC.TLS.Mode == "none" {
		args = append(args, "-plaintext")
	} else {
		if r.GRPC.TLS.InsecureSkipVerify {
			args = append(args, "-insecure")
		}
		if r.GRPC.TLS.CA != "" {
			args = append(args, "-cacert", r.GRPC.TLS.CA)
		}
		if r.GRPC.TLS.Cert != "" {
			args = append(args, "-cert", r.GRPC.TLS.Cert, "-key", r.GRPC.TLS.Key)
		}
	}
	if msg := strings.TrimSpace(r.GRPC.Message); msg != "" {
		args = append(args, "-d", "'"+msg+"'")
	}
	for _, kv := range r.GRPC.Metadata {
		if kv.Enabled && kv.Name != "" {
			args = append(args, "-H", "'"+kv.Name+": "+kv.Value+"'")
		}
	}
	args = append(args, r.GRPC.Target, full)
	return strings.Join(args, " ")
}

// importProto copies a chosen .proto into the collection's protos/ directory
// (when the request belongs to a disk collection), compiles it, and fills the
// service/method from the first RPC. The file path is kept relative so the
// request stays portable with the collection.
func (a *app) importProto(tab *tab) {
	if tab == nil || tab.Req == nil || tab.Req.Kind != "grpc" || tab.Req.GRPC == nil {
		a.setStatus(T("当前不是 gRPC 请求"), true)
		return
	}
	src, err := pickProtoFile()
	if err != nil {
		a.setStatus(err.Error(), true)
		return
	}
	if src == "" {
		return
	}
	root := tab.Req.Root
	if root == "" {
		if c := a.currentCollection(); c != nil {
			root = c.Dir
		}
	}
	dst, display := src, src
	if root != "" {
		rel := filepath.ToSlash(filepath.Join("protos", filepath.Base(src)))
		dst = filepath.Join(root, filepath.FromSlash(rel))
		display = rel
		if filepath.Clean(src) != filepath.Clean(dst) {
			if err := os.MkdirAll(filepath.Dir(dst), 0o755); err != nil {
				a.setStatus(T("创建 protos 目录失败：")+err.Error(), true)
				return
			}
			data, err := os.ReadFile(src)
			if err != nil {
				a.setStatus(T("读取 proto 失败：")+err.Error(), true)
				return
			}
			if err := os.WriteFile(dst, data, 0o644); err != nil {
				a.setStatus(T("复制 proto 失败：")+err.Error(), true)
				return
			}
		}
	}
	g := tab.Req.GRPC
	g.Proto = display
	tab.Dirty = true
	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()
	l, err := grpcx.Load(ctx, absAgainst(root, g.Proto), g.Imports)
	if err != nil {
		a.grpcMethods = nil
		a.grpcSchemaMsg = T("编译 proto 失败：") + err.Error()
		a.setStatus(a.grpcSchemaMsg, true)
		return
	}
	a.grpcMethods = l.MethodNames()
	if len(a.grpcMethods) > 0 {
		a.applyGRPCMethod(tab, a.grpcMethods[0])
	}
	a.grpcSchemaMsg = fmt.Sprintf(T("共 %d 个方法"), len(a.grpcMethods))
	a.setStatus(T("已导入 proto：")+display, false)
}

// applyGRPCMethod fills Service/Method from the "package.Service/Method"
// spelling listed by the proto compiler.
func (a *app) applyGRPCMethod(tab *tab, name string) {
	if tab == nil || tab.Req == nil || tab.Req.GRPC == nil {
		return
	}
	i := strings.LastIndex(name, "/")
	if i <= 0 || i == len(name)-1 {
		return
	}
	tab.Req.GRPC.Service = name[:i]
	tab.Req.GRPC.Method = name[i+1:]
	tab.Dirty = true
	a.setStatus(T("已选择方法 ")+name, false)
}

// loadGRPCMethods compiles the proto and lists its RPCs. Compiling on demand
// (rather than every frame) keeps the request pane cheap, and a compile error
// is reported where the user can fix it.
func (a *app) loadGRPCMethods(r *Request) {
	if r == nil || r.GRPC == nil {
		a.setStatus(T("当前不是 gRPC 请求"), true)
		return
	}
	root := r.Root
	protoPath := absAgainst(root, r.GRPC.Proto)
	if protoPath == "" {
		a.setStatus(T("请先填写 proto 路径"), true)
		return
	}
	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()
	l, err := grpcx.Load(ctx, protoPath, r.GRPC.Imports)
	if err != nil {
		a.grpcMethods = nil
		a.grpcSchemaMsg = T("编译 proto 失败：") + err.Error()
		a.setStatus(a.grpcSchemaMsg, true)
		return
	}
	a.grpcMethods = l.MethodNames()
	a.grpcSchemaMsg = fmt.Sprintf(T("共 %d 个方法"), len(a.grpcMethods))
	a.setStatus(a.grpcSchemaMsg, false)
}
