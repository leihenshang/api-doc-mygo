package app

import (
	"strings"

	"github.com/egoist/mygo"
	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
)

var grpcStreams = []string{"unary", "server"}

// pickProtoFile is a variable so headless tests can answer without a dialog.
var pickProtoFile = func() (string, error) {
	paths, err := mygo.Dialog.Open(mygo.OpenDialogOptions{
		Title:   T("选择 .proto 文件"),
		Filters: []mygo.FileFilter{{Name: "Proto", Extensions: []string{"proto"}}},
	})
	if err != nil || len(paths) == 0 {
		return "", err
	}
	return paths[0], nil
}

func (a *app) grpcRequestPane(tab *tab) {
	if tab.Req.GRPC == nil {
		tab.Req.GRPC = &grpcConfig{Stream: "unary"}
	}
	g := tab.Req.GRPC
	// Every field binds the tab's persistent form signal (form_cells.go): a
	// change writes the gRPC config, and a value set elsewhere (an import, a
	// method pick) is synced or reseeded instead of staying on a build snapshot.
	f := tab.ensureForms()
	grpcCfg := func() *grpcConfig {
		if tab.Req.GRPC == nil {
			tab.Req.GRPC = &grpcConfig{Stream: "unary"}
		}
		return tab.Req.GRPC
	}
	ui.Row().Style(s.Gap(8), s.Align(s.Center)).Children(func() {
		ui.Badge("gRPC").Style(s.TextColor(s.RGB(0x7c, 0x3a, 0xed)))
		controlPrimaryButton(T("发送"), T("发送 gRPC")).Disabled(tab.Sending).OnClick(func() {
			a.send()
		})
	})
	ui.ScrollView().Style(s.Grow(1), s.Padding(6, 2)).Children(func() {
		ui.Column().Style(s.Gap(8)).Children(func() {
			ui.Text(T("连接")).Style(s.FontWeight(s.Bold), s.FontSize(12))
			ui.Row().Style(s.Gap(8)).Children(func() {
				f.input("grpc-target", g.Target, func(v string) { grpcCfg().Target = v; tab.setDirty(true) }).
					Placeholder("127.0.0.1:50051").Style(s.Grow(1)).Label(T("gRPC 地址"))
				stream := g.Stream
				if stream == "" {
					stream = "unary"
				}
				f.selectStr("grpc-stream", stream, grpcStreams, func(v string) {
					grpcCfg().Stream = v
					tab.setDirty(true)
				}).Style(s.Height(appControlHeight), s.Width(120)).Label(T("gRPC 流类型"))
			})
			ui.Row().Style(s.Gap(8)).Children(func() {
				f.input("grpc-service", g.Service, func(v string) { grpcCfg().Service = v; tab.setDirty(true) }).
					Placeholder("demo.Greeter").Style(s.Grow(1)).Label(T("gRPC 服务"))
				f.input("grpc-method", g.Method, func(v string) { grpcCfg().Method = v; tab.setDirty(true) }).
					Placeholder("SayHello").Style(s.Width(220)).Label(T("gRPC 方法"))
			})
			ui.Row().Style(s.Gap(8)).Children(func() {
				f.input("grpc-proto", g.Proto, func(v string) { grpcCfg().Proto = v; tab.setDirty(true) }).
					Placeholder("protos/greeter.proto").Style(s.Grow(1)).Label(T("proto 路径"))
				imports := strings.Join(g.Imports, ", ")
				f.input("grpc-imports", imports, func(v string) {
					grpcCfg().Imports = splitList(v)
					tab.setDirty(true)
				}).Placeholder(T("额外 import 目录，逗号分隔")).Style(s.Grow(1)).Label(T("proto import 目录"))
			})
			ui.Row().Style(s.Gap(8), s.Align(s.Center)).Children(func() {
				controlButton(T("导入 .proto"), T("选择 .proto 并生成方法")).OnClick(func() {
					a.importProto(tab)
				})
				controlButton(T("方法清单"), T("读取 gRPC 方法清单")).OnClick(func() {
					a.loadGRPCMethods(tab.Req)
				})
				controlButton(T("复制 grpcurl"), T("复制 grpcurl 命令")).OnClick(func() {
					cmd := grpcurlCommand(tab.Req)
					if cmd == "" {
						a.setStatus(T("需要先填写服务与方法"), true)
					} else {
						mygo.Clipboard.WriteText(cmd)
						a.setStatus(T("已复制 grpcurl 命令"), false)
					}
				})
				if a.grpcSchemaMsg != "" {
					ui.Text(a.grpcSchemaMsg).Style(s.FontSize(11), s.TextColor(s.Palette.TextMuted))
				}
			})
			if len(a.grpcMethods) > 0 {
				ui.ScrollView().Style(s.MaxHeight(120), s.BorderWidth(1), s.BorderColor(s.Palette.Border), s.Padding(6)).Children(func() {
					for _, m := range a.grpcMethods {
						controlButton(m, T("使用 gRPC 方法 ")+m).OnClick(func() {
							a.applyGRPCMethod(tab, m)
						})
					}
				})
			}
			ui.Text(T("元数据")).Style(s.FontWeight(s.Bold), s.FontSize(12))
			a.kvTable(tab, func() *[]KV {
				if tab != nil && tab.Req != nil && tab.Req.GRPC != nil {
					return &tab.Req.GRPC.Metadata
				}
				return &g.Metadata
			}, kvTableOpts{key: "metadata", withDesc: true})
			ui.Text(T("请求消息（protojson）")).Style(s.FontWeight(s.Bold), s.FontSize(12))
			f.textarea("grpc-message", g.Message, func(v string) { grpcCfg().Message = v; tab.setDirty(true) }).
				Placeholder(`{"name":"alice"}`).Style(s.Height(140), s.Font("monospace")).Label(T("gRPC 请求消息"))
			ui.Row().Style(s.Gap(8)).Children(func() {
				compress := g.Compress
				if compress == "" {
					compress = "identity"
				}
				f.selectStr("grpc-compress", compress, []string{"identity", "gzip"}, func(v string) {
					if v == "identity" {
						v = ""
					}
					grpcCfg().Compress = v
					tab.setDirty(true)
				}).Style(s.Height(appControlHeight), s.Width(120)).Label(T("gRPC 压缩"))
				tlsMode := "none"
				if g.TLS != nil && g.TLS.Mode != "" {
					tlsMode = g.TLS.Mode
				}
				if tlsMode != "none" && tlsMode != "tls" {
					tlsMode = "none"
				}
				f.selectStr("grpc-tls-mode", tlsMode, []string{"none", "tls"}, func(v string) {
					// Keep the struct across a mode toggle. Setting TLS to nil
					// on "none" threw away CA/Cert/Key/InsecureSkipVerify, so
					// flipping the mode to check something lost the cert paths.
					cfg := grpcCfg()
					if cfg.TLS == nil {
						cfg.TLS = &grpcTLS{}
					}
					cfg.TLS.Mode = v
					tab.setDirty(true)
					// The CA/cert/key fields and the skip-verify box show only
					// while TLS is on: ask for the pane again so they appear.
					a.uiBump()
				}).Style(s.Height(appControlHeight), s.Width(100)).Label("gRPC TLS")
			})
			if g.TLS != nil && g.TLS.Mode != "none" {
				grpcTLS := func() *grpcTLS {
					cfg := grpcCfg()
					if cfg.TLS == nil {
						cfg.TLS = &grpcTLS{}
					}
					return cfg.TLS
				}
				f.input("grpc-tls-ca", g.TLS.CA, func(v string) { grpcTLS().CA = v; tab.setDirty(true) }).
					Placeholder(T("CA 证书路径（可选）")).Style(s.Width(420)).Label("gRPC CA")
				f.input("grpc-tls-cert", g.TLS.Cert, func(v string) { grpcTLS().Cert = v; tab.setDirty(true) }).
					Placeholder(T("客户端证书路径（mTLS）")).Style(s.Width(420)).Label(T("gRPC 客户端证书"))
				f.input("grpc-tls-key", g.TLS.Key, func(v string) { grpcTLS().Key = v; tab.setDirty(true) }).
					Placeholder(T("客户端私钥路径（mTLS）")).Style(s.Width(420)).Label(T("gRPC 客户端私钥"))
				f.checkbox("grpc-tls-skip", g.TLS.InsecureSkipVerify, T("跳过证书校验"), func(v bool) { grpcTLS().InsecureSkipVerify = v; tab.setDirty(true) }).
					Label(T("gRPC 跳过证书校验"))
			}
			ui.Text(T("说明：proto 相对集合根目录；服务端流只支持 unary/server。")).Style(s.FontSize(11), s.TextColor(s.Palette.TextMuted))
		})
	})
}
