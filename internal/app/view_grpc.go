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
	ui.Row().Style(s.Gap(8), s.Align(s.Center)).Children(func() {
		ui.Badge("gRPC").Style(s.TextColor(s.RGB(0x7c, 0x3a, 0xed)))
		controlPrimaryButton(T("发送"), T("发送 gRPC")).Disabled(tab.Sending).OnClick(func() {
			a.send()
		})
		controlButton(T("保存"), T("保存 gRPC 请求")).OnClick(func() {
			a.saveActive()
		})
	})
	ui.ScrollView().Style(s.Grow(1), s.Padding(6, 2)).Children(func() {
		ui.Column().Style(s.Gap(8)).Children(func() {
			ui.Text(T("连接")).Style(s.FontWeight(s.Bold), s.FontSize(12))
			ui.Row().Style(s.Gap(8)).Children(func() {
				singleLineInput(&g.Target).Placeholder("127.0.0.1:50051").Style(s.Grow(1)).Label(T("gRPC 地址"))
				stream := g.Stream
				if stream == "" {
					stream = "unary"
				}
				// TODO(mygo 1.0): ui.Select takes a signal in 1.0, not a pointer: keep stream in a *ui.Signal and pass it
				selectField(&stream, grpcStreams).Style(s.Height(appControlHeight), s.Width(120)).Label(T("gRPC 流类型"))
				if stream != g.Stream {
					g.Stream = stream
					tab.Dirty = true
				}
			})
			ui.Row().Style(s.Gap(8)).Children(func() {
				singleLineInput(&g.Service).Placeholder("demo.Greeter").Style(s.Grow(1)).Label(T("gRPC 服务"))
				singleLineInput(&g.Method).Placeholder("SayHello").Style(s.Width(220)).Label(T("gRPC 方法"))
			})
			ui.Row().Style(s.Gap(8)).Children(func() {
				singleLineInput(&g.Proto).Placeholder("protos/greeter.proto").Style(s.Grow(1)).Label(T("proto 路径"))
				imports := strings.Join(g.Imports, ", ")
				// TODO(mygo 1.0): Changed() is gone: .OnChange(fn) runs after the user changes the widget's value; ui.Watch or ui.Effect on its signal follow the app's writes too
				singleLineInput(&imports).Placeholder(T("额外 import 目录，逗号分隔")).Style(s.Grow(1)).Label(T("proto import 目录")).OnChange(func() {
					g.Imports = splitList(imports)
					tab.Dirty = true

				})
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
				// TODO(mygo 1.0): this if runs once, as the view is made: if it depends on state, use ui.Show, ui.For or ui.Dynamic
				if a.grpcSchemaMsg != "" {
					ui.Text(a.grpcSchemaMsg).Style(s.FontSize(11), s.TextColor(s.Palette.TextMuted))
				}
			})
			// TODO(mygo 1.0): this if runs once, as the view is made: if it depends on state, use ui.Show, ui.For or ui.Dynamic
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
			a.kvTable(tab, &g.Metadata, kvTableOpts{key: "metadata", withDesc: true})
			ui.Text(T("请求消息（protojson）")).Style(s.FontWeight(s.Bold), s.FontSize(12))
			// TODO(mygo 1.0): ui.TextArea takes a signal in 1.0, not a pointer: keep g.Message in a *ui.Signal and pass it
			textAreaField(&g.Message).Placeholder(`{"name":"alice"}`).Style(s.Height(140), s.Font("monospace")).Label(T("gRPC 请求消息"))
			ui.Row().Style(s.Gap(8)).Children(func() {
				compress := g.Compress
				if compress == "" {
					compress = "identity"
				}
				// TODO(mygo 1.0): ui.Select takes a signal in 1.0, not a pointer: keep compress in a *ui.Signal and pass it
				selectField(&compress, []string{"identity", "gzip"}).Style(s.Height(appControlHeight), s.Width(120)).Label(T("gRPC 压缩"))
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
				// TODO(mygo 1.0): ui.Select takes a signal in 1.0, not a pointer: keep tlsMode in a *ui.Signal and pass it
				selectField(&tlsMode, []string{"none", "tls"}).Style(s.Height(appControlHeight), s.Width(100)).Label("gRPC TLS")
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
			// TODO(mygo 1.0): this if runs once, as the view is made: if it depends on state, use ui.Show, ui.For or ui.Dynamic
			if g.TLS != nil && g.TLS.Mode != "none" {
				singleLineInput(&g.TLS.CA).Placeholder(T("CA 证书路径（可选）")).Style(s.Width(420)).Label("gRPC CA")
				singleLineInput(&g.TLS.Cert).Placeholder(T("客户端证书路径（mTLS）")).Style(s.Width(420)).Label(T("gRPC 客户端证书"))
				singleLineInput(&g.TLS.Key).Placeholder(T("客户端私钥路径（mTLS）")).Style(s.Width(420)).Label(T("gRPC 客户端私钥"))
				// TODO(mygo 1.0): ui.Checkbox takes a signal in 1.0, not a pointer: keep g.TLS.InsecureSkipVerify in a *ui.Signal and pass it
				checkboxField(&g.TLS.InsecureSkipVerify, T("跳过证书校验")).Label(T("gRPC 跳过证书校验"))
			}
			ui.Text(T("说明：proto 相对集合根目录；服务端流只支持 unary/server。")).Style(s.FontSize(11), s.TextColor(s.Palette.TextMuted))
		})
	})
}
