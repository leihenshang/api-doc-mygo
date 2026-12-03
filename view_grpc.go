package main

import (
	"strings"

	"github.com/egoist/mygo"
	"github.com/egoist/mygo/ui"
)

var grpcStreams = []string{"unary", "server"}

func (a *app) grpcRequestPane(c *ui.Context, tab *tab) {
	t := c.Theme()
	if tab.Req.GRPC == nil {
		tab.Req.GRPC = &grpcConfig{Stream: "unary"}
	}
	g := tab.Req.GRPC
	ui.Row(c).Gap(8).AlignItems(ui.Center).Children(func() {
		ui.Badge(c, "gRPC").TextColor(ui.RGB(0x7c, 0x3a, 0xed))
		if ui.PrimaryButton(c, "发送").Label("发送 gRPC").Disabled(tab.Sending).Clicked() {
			a.send()
		}
		if ui.Button(c, "保存").Label("保存 gRPC 请求").Clicked() {
			a.saveActive()
		}
	})
	ui.Scroll(c).Grow(1).Padding(6, 2).Children(func() {
		ui.Column(c).Gap(8).Children(func() {
			ui.Text(c, "连接").Bold().FontSize(12)
			ui.Row(c).Gap(8).Children(func() {
				ui.TextInput(c, &g.Target).Placeholder("127.0.0.1:50051").Grow(1).Label("gRPC 地址")
				stream := g.Stream
				if stream == "" {
					stream = "unary"
				}
				ui.Select(c, &stream, grpcStreams).Width(120).Label("gRPC 流类型")
				if stream != g.Stream {
					g.Stream = stream
					tab.Dirty = true
				}
			})
			ui.Row(c).Gap(8).Children(func() {
				ui.TextInput(c, &g.Service).Placeholder("demo.Greeter").Grow(1).Label("gRPC 服务")
				ui.TextInput(c, &g.Method).Placeholder("SayHello").Width(220).Label("gRPC 方法")
			})
			ui.Row(c).Gap(8).Children(func() {
				ui.TextInput(c, &g.Proto).Placeholder("protos/greeter.proto").Grow(1).Label("proto 路径")
				imports := strings.Join(g.Imports, ", ")
				if ui.TextInput(c, &imports).Placeholder("额外 import 目录，逗号分隔").Grow(1).Label("proto import 目录").Changed() {
					g.Imports = splitList(imports)
					tab.Dirty = true
				}
			})
			ui.Row(c).Gap(8).AlignItems(ui.Center).Children(func() {
				if ui.Button(c, "方法清单").Label("读取 gRPC 方法清单").Clicked() {
					a.loadGRPCMethods(tab.Req)
				}
				if ui.Button(c, "复制 grpcurl").Label("复制 grpcurl 命令").Clicked() {
					cmd := grpcurlCommand(tab.Req)
					if cmd == "" {
						a.setStatus("需要先填写服务与方法", true)
					} else {
						mygo.Clipboard.WriteText(cmd)
						a.setStatus("已复制 grpcurl 命令", false)
					}
				}
				if a.grpcSchemaMsg != "" {
					ui.Text(c, a.grpcSchemaMsg).FontSize(11).TextColor(t.TextMuted)
				}
			})
			if len(a.grpcMethods) > 0 {
				ui.Scroll(c).MaxHeight(120).Border(1, t.Border).Padding(6).Children(func() {
					for _, m := range a.grpcMethods {
						ui.Text(c, m).Font("monospace").FontSize(11).Selectable()
					}
				})
			}
			ui.Text(c, "元数据").Bold().FontSize(12)
			kvEditor(c, "metadata", &g.Metadata, tab, true)
			ui.Text(c, "请求消息（protojson）").Bold().FontSize(12)
			ui.TextArea(c, &g.Message).Placeholder(`{"name":"alice"}`).Height(140).Font("monospace").Label("gRPC 请求消息")
			ui.Row(c).Gap(8).Children(func() {
				compress := g.Compress
				if compress == "" {
					compress = "identity"
				}
				ui.Select(c, &compress, []string{"identity", "gzip"}).Width(120).Label("gRPC 压缩")
				if compress != g.Compress {
					if compress == "identity" {
						compress = ""
					}
					g.Compress = compress
					tab.Dirty = true
				}
				tlsMode := "none"
				if g.TLS != nil && g.TLS.Mode != "" {
					tlsMode = g.TLS.Mode
				}
				ui.Select(c, &tlsMode, []string{"none", "tls"}).Width(100).Label("gRPC TLS")
				if tlsMode != "none" && tlsMode != "tls" {
					tlsMode = "none"
				}
				if g.TLS == nil || g.TLS.Mode != tlsMode {
					if tlsMode == "none" {
						g.TLS = nil
					} else {
						g.TLS = &grpcTLS{Mode: tlsMode}
					}
					tab.Dirty = true
				}
			})
			if g.TLS != nil && g.TLS.Mode != "none" {
				ui.TextInput(c, &g.TLS.CA).Placeholder("CA 证书路径（可选）").Width(420).Label("gRPC CA")
				ui.TextInput(c, &g.TLS.Cert).Placeholder("客户端证书路径（mTLS）").Width(420).Label("gRPC 客户端证书")
				ui.TextInput(c, &g.TLS.Key).Placeholder("客户端私钥路径（mTLS）").Width(420).Label("gRPC 客户端私钥")
				ui.Checkbox(c, &g.TLS.InsecureSkipVerify, "跳过证书校验").Label("gRPC 跳过证书校验")
			}
			ui.Text(c, "说明：proto 相对集合根目录；服务端流只支持 unary/server。").FontSize(11).TextColor(t.TextMuted)
		})
	})
}
