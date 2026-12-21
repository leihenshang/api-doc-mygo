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
func (a *app) sendGRPC(ctx context.Context, r *Request, env *environment, emit func(StreamEvent), insecureFromSettings bool) *result {
	// URL is what actually got called. r.Name was stored here, so history showed
	// the request's title instead of the address — useless when comparing calls
	// or exporting. The resolved target is filled in below.
	res := &result{Method: "GRPC", At: time.Now()}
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
	// HTTP, SSE and WebSocket all resolve globals (ResolveWith(..., r.Globals));
	// gRPC called Resolve, which passes nil for them. A shared host or token
	// kept in globals worked everywhere except here, reported as a missing
	// variable — the kind of gap that makes people blame the address.
	resolveText := func(s string) (string, error) {
		out, missing := resolveWithScopes(s, env, r.Vars, r.FolderVars, r.CollectionVars, r.Globals)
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
	res.URL = target
	protoPath := r.GRPC.Proto
	if protoPath != "" && !filepath.IsAbs(protoPath) {
		protoPath = filepath.Join(root, filepath.FromSlash(protoPath))
	}
	imports := resolveGRPCImports(root, r.GRPC.Imports)
	l, err := grpcx.Load(ctx, protoPath, imports)
	if err != nil {
		res.Err = err
		return res
	}
	method := grpcMethodName(r.GRPC.Service, r.GRPC.Method)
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
		// The global setting is the default, as it is for HTTPS and WSS; an
		// explicit per-request value wins. Without this, ticking "ignore
		// certificate errors" fixed HTTPS/WSS and left gRPC failing on TLS.
		// insecureFromSettings is the snapshot send() took on the main thread;
		// this runs in the jobs goroutine, so reading a.prefs here would be the
		// data race that was fixed in the settings review.
		opts.InsecureSkipVerify = r.GRPC.TLS.InsecureSkipVerify || insecureFromSettings
		opts.CAFile = absAgainst(root, r.GRPC.TLS.CA)
		opts.CertFile = absAgainst(root, r.GRPC.TLS.Cert)
		opts.KeyFile = absAgainst(root, r.GRPC.TLS.Key)
	}
	stream := strings.EqualFold(r.GRPC.Stream, "server")
	var rpc grpcx.Result
	if stream {
		// Each message is emitted as it arrives, like SSE and WebSocket already
		// do; a long-running stream used to sit on "sending" until it ended.
		var onMsg func(string)
		if emit != nil {
			onMsg = func(m string) {
				emit(StreamEvent{At: time.Now(), Name: "message", Data: m})
			}
		}
		rpc, err = grpcx.InvokeServerStream(ctx, l, method, message, opts, onMsg)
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
	if method == "" {
		return ""
	}
	// The send path also accepts "pkg.Service/Method" written into Method with
	// Service empty; the command used to return "" for it, so a request that
	// sends fine could not be copied as grpcurl.
	full := grpcMethodName(service, method)
	if full == "" {
		return ""
	}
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
		args = append(args, "-d", "'"+shellSingleQuote(msg)+"'")
	}
	for _, kv := range r.GRPC.Metadata {
		if kv.Enabled && kv.Name != "" {
			args = append(args, "-H", "'"+shellSingleQuote(kv.Name+": "+kv.Value)+"'")
		}
	}
	args = append(args, r.GRPC.Target, full)
	return strings.Join(args, " ")
}

// shellSingleQuote escapes text placed inside a single-quoted shell word: a
// literal ' would otherwise close the quote and let the rest of the value run
// as shell syntax. Metadata tokens and JSON bodies routinely contain one.
func shellSingleQuote(s string) string {
	return strings.ReplaceAll(s, "'", `'"'"'`)
}

// grpcMethodName normalises service and method into "pkg.Service/Method".
// The send path used strings.Trim and the grpcurl path a ReplaceAll("//", "/"),
// which disagreed on trailing slashes; one helper keeps them in step. A method
// that already carries "Service/Method" with an empty service is accepted as
// written, matching what the send path does.
func grpcMethodName(service, method string) string {
	service = strings.Trim(strings.TrimSpace(service), "/")
	method = strings.TrimPrefix(strings.TrimSpace(method), "/")
	if method == "" {
		return ""
	}
	if service == "" {
		return method
	}
	return service + "/" + method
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
	l, err := grpcx.Load(ctx, absAgainst(root, g.Proto), resolveGRPCImports(root, g.Imports))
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
	l, err := grpcx.Load(ctx, protoPath, resolveGRPCImports(root, r.GRPC.Imports))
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

// resolveGRPCImports turns proto import paths relative to the collection root
// into absolute ones. The send path and importProto each had their own version
// of this, and only the send path resolved the relative ones, so a relative
// import dir compiled on send but not on import.
func resolveGRPCImports(root string, imports []string) []string {
	out := make([]string, 0, len(imports))
	for _, imp := range imports {
		imp = strings.TrimSpace(imp)
		if imp == "" {
			continue
		}
		if !filepath.IsAbs(imp) {
			imp = filepath.Join(root, filepath.FromSlash(imp))
		}
		out = append(out, imp)
	}
	return out
}
