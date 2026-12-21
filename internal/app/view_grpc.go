package app

import (
	"strings"

	"github.com/egoist/mygo"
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

func (a *app) grpcRequestPane(c *ui.Context, tab *tab) {
	t := c.Theme()
	if tab.Req.GRPC == nil {
		tab.Req.GRPC = &grpcConfig{Stream: "unary"}
	}
	g := tab.Req.GRPC
	ui.Row(c).Gap(8).AlignItems(ui.Center).Children(func() {
		ui.Badge(c, "gRPC").TextColor(ui.RGB(0x7c, 0x3a, 0xed))
		if controlPrimaryButton(c, T("发送"), T("发送 gRPC")).Disabled(tab.Sending).Clicked() {
			a.send()
		}
		if controlButton(c, T("保存"), T("保存 gRPC 请求")).Clicked() {
			a.saveActive()
		}
	})
	ui.Scroll(c).Grow(1).Padding(6, 2).Children(func() {
		ui.Column(c).Gap(8).Children(func() {
			ui.Text(c, T("连接")).Bold().FontSize(12)
			ui.Row(c).Gap(8).Children(func() {
				singleLineInput(c, &g.Target).Placeholder("127.0.0.1:50051").Grow(1).Label(T("gRPC 地址"))
				stream := g.Stream
				if stream == "" {
					stream = "unary"
				}
				ui.Select(c, &stream, grpcStreams).Height(appControlHeight).Width(120).Label(T("gRPC 流类型"))
				if stream != g.Stream {
					g.Stream = stream
					tab.Dirty = true
				}
			})
			ui.Row(c).Gap(8).Children(func() {
				singleLineInput(c, &g.Service).Placeholder("demo.Greeter").Grow(1).Label(T("gRPC 服务"))
				singleLineInput(c, &g.Method).Placeholder("SayHello").Width(220).Label(T("gRPC 方法"))
			})
			ui.Row(c).Gap(8).Children(func() {
				singleLineInput(c, &g.Proto).Placeholder("protos/greeter.proto").Grow(1).Label(T("proto 路径"))
				imports := strings.Join(g.Imports, ", ")
				if singleLineInput(c, &imports).Placeholder(T("额外 import 目录，逗号分隔")).Grow(1).Label(T("proto import 目录")).Changed() {
					g.Imports = splitList(imports)
					tab.Dirty = true
				}
			})
			ui.Row(c).Gap(8).AlignItems(ui.Center).Children(func() {
				if controlButton(c, T("导入 .proto"), T("选择 .proto 并生成方法")).Clicked() {
					a.importProto(tab)
				}
				if controlButton(c, T("方法清单"), T("读取 gRPC 方法清单")).Clicked() {
					a.loadGRPCMethods(tab.Req)
				}
				if controlButton(c, T("复制 grpcurl"), T("复制 grpcurl 命令")).Clicked() {
					cmd := grpcurlCommand(tab.Req)
					if cmd == "" {
						a.setStatus(T("需要先填写服务与方法"), true)
					} else {
						mygo.Clipboard.WriteText(cmd)
						a.setStatus(T("已复制 grpcurl 命令"), false)
					}
				}
				if a.grpcSchemaMsg != "" {
					ui.Text(c, a.grpcSchemaMsg).FontSize(11).TextColor(t.TextMuted)
				}
			})
			if len(a.grpcMethods) > 0 {
				ui.Scroll(c).MaxHeight(120).Border(1, t.Border).Padding(6).Children(func() {
					for _, m := range a.grpcMethods {
						if controlButton(c, m, T("使用 gRPC 方法 ")+m).Clicked() {
							a.applyGRPCMethod(tab, m)
						}
					}
				})
			}
			ui.Text(c, T("元数据")).Bold().FontSize(12)
			a.kvTable(c, tab, &g.Metadata, kvTableOpts{key: "metadata", withDesc: true})
			ui.Text(c, T("请求消息（protojson）")).Bold().FontSize(12)
			ui.TextArea(c, &g.Message).Placeholder(`{"name":"alice"}`).Height(140).Font("monospace").Label(T("gRPC 请求消息"))
			ui.Row(c).Gap(8).Children(func() {
				compress := g.Compress
				if compress == "" {
					compress = "identity"
				}
				ui.Select(c, &compress, []string{"identity", "gzip"}).Height(appControlHeight).Width(120).Label(T("gRPC 压缩"))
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
				ui.Select(c, &tlsMode, []string{"none", "tls"}).Height(appControlHeight).Width(100).Label("gRPC TLS")
				if tlsMode != "none" && tlsMode != "tls" {
					tlsMode = "none"
				}
				if g.TLS == nil || g.TLS.Mode != tlsMode {
					// Keep the struct across a mode toggle. Setting TLS to nil
					// on "none" threw away CA/Cert/Key/InsecureSkipVerify, so
					// flipping the mode to check something lost the cert paths.
					if g.TLS == nil {
						g.TLS = &grpcTLS{}
					}
					g.TLS.Mode = tlsMode
					tab.Dirty = true
				}
			})
			if g.TLS != nil && g.TLS.Mode != "none" {
				singleLineInput(c, &g.TLS.CA).Placeholder(T("CA 证书路径（可选）")).Width(420).Label("gRPC CA")
				singleLineInput(c, &g.TLS.Cert).Placeholder(T("客户端证书路径（mTLS）")).Width(420).Label(T("gRPC 客户端证书"))
				singleLineInput(c, &g.TLS.Key).Placeholder(T("客户端私钥路径（mTLS）")).Width(420).Label(T("gRPC 客户端私钥"))
				ui.Checkbox(c, &g.TLS.InsecureSkipVerify, T("跳过证书校验")).Label(T("gRPC 跳过证书校验"))
			}
			ui.Text(c, T("说明：proto 相对集合根目录；服务端流只支持 unary/server。")).FontSize(11).TextColor(t.TextMuted)
		})
	})
}
