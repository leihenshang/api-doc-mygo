package main

import (
	"context"
	"fmt"
	"path/filepath"
	"strings"
	"time"

	"api-doc-mygo/internal/grpcx"
)

// sendGRPC runs a request whose Kind is grpc. Variables are resolved before
// compiling the proto so paths and messages can use {{env}}/{{requestVar}}.
func (a *app) sendGRPC(ctx context.Context, r *Request, env *environment) *result {
	res := &result{URL: r.Name, Method: "GRPC", At: time.Now()}
	if r.GRPC == nil {
		res.Err = fmt.Errorf("gRPC 配置为空")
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
			return "", fmt.Errorf("缺少变量：%s", strings.Join(missing, ", "))
		}
		return out, nil
	}
	target, err := resolveText(r.GRPC.Target)
	if err != nil {
		res.Err = err
		return res
	}
	if strings.TrimSpace(target) == "" {
		res.Err = fmt.Errorf("gRPC 地址为空")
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
	return res
}

func absAgainst(root, path string) string {
	if path == "" || filepath.IsAbs(path) {
		return path
	}
	return filepath.Join(root, filepath.FromSlash(path))
}
