package main

import (
	"fmt"
	"strings"

	"github.com/egoist/mygo"
	"github.com/egoist/mygo/ui"
)

// validPanel is the accepted -panel matrix. Unknown names are rejected before
// the window opens instead of silently starting on the normal workspace.
func validPanel(name string) bool {
	return name == "" || name == "mcp"
}

// mcpPanel is the five-area MCP control surface: service, permissions,
// collections, client and audit. The actual server is mcp_server.go.
func (a *app) mcpPanel(c *ui.Context) {
	if !a.panelOpen || a.panel != "mcp" {
		a.mcpConfirmDialog(c)
		return
	}
	appModal(c, &a.panelOpen, func() {
		t := c.Theme()
		ui.Text(c, "MCP 服务").Bold().FontSize(16)
		ui.Row(c).Gap(8).AlignItems(ui.Center).Children(func() {
			ui.Text(c, a.mcpStatus()).FontSize(11).TextColor(t.TextMuted).Grow(1)
			if a.mcpOn {
				if ui.Button(c, "停止").Label("停止 MCP 服务").Clicked() {
					a.prefs.MCPEnabled = false
					a.saveSettings()
					a.stopMCP()
				}
			} else {
				if ui.PrimaryButton(c, "启动").Label("启动 MCP 服务").Clicked() {
					a.prefs.MCPEnabled = true
					a.saveSettings()
					if err := a.startMCP(); err != nil {
						a.setStatus("MCP 启动失败："+err.Error(), true)
					}
				}
			}
		})
		ui.Row(c).Gap(4).Children(func() {
			for i, label := range []string{"服务", "权限", "集合", "客户端", "审计"} {
				i, label := i, label
				b := ui.ButtonBase(c).Label("MCP 分区："+label).Height(appControlHeight).Padding(0, 8).Radius(appControlRadius)
				if a.mcpSection == i {
					b.Background(t.SurfaceHover)
				}
				b.Children(func() { ui.Text(c, label).FontSize(12) })
				if b.Clicked() {
					a.mcpSection = i
				}
			}
		})
		ui.Scroll(c).Grow(1).MinHeight(180).MaxHeight(320).Children(func() {
			switch a.mcpSection {
			case 0:
				a.mcpServiceSection(c)
			case 1:
				a.mcpPermissionSection(c)
			case 2:
				a.mcpCollectionSection(c)
			case 3:
				a.mcpClientSection(c)
			default:
				a.mcpAuditSection(c)
			}
		})
		ui.Row(c).Gap(8).Justify(ui.End).Children(func() {
			if ui.Button(c, "保存").Label("保存 MCP 设置").Clicked() {
				a.saveMCPConfig()
				a.saveSettings()
				a.restartMCP()
				a.setStatus("MCP 设置已保存", false)
			}
			if ui.PrimaryButton(c, "关闭").Label("关闭 MCP 面板").Clicked() {
				a.panelOpen = false
			}
		})
	})
	a.mcpConfirmDialog(c)
}

func (a *app) mcpServiceSection(c *ui.Context) {
	t := c.Theme()
	ui.Checkbox(c, &a.prefs.MCPEnabled, "启用 MCP").Label("启用 MCP")
	ui.TextInput(c, &a.prefs.MCPAddr).Placeholder("127.0.0.1:3010").Width(280).Label("MCP 地址")
	ui.Text(c, "状态："+a.mcpStatus()).FontSize(11).TextColor(t.TextMuted)
	ui.Textf(c, "已注册工具 %d 个；只读模式会隐藏写工具。", mcpToolCount).FontSize(11).TextColor(t.TextMuted)
	ui.Text(c, "服务使用 HTTP JSON-RPC，MCP 客户端地址为 http://<地址>/mcp。").FontSize(11).TextColor(t.TextMuted)
}

func (a *app) mcpPermissionSection(c *ui.Context) {
	t := c.Theme()
	ui.Checkbox(c, &a.prefs.MCPReadOnly, "只读模式").Label("MCP 只读模式")
	ui.Checkbox(c, &a.prefs.MCPConsentDisabled, "关闭写操作确认").Label("关闭 MCP 写操作确认")
	groups := strings.Join(a.prefs.MCPGroups, ", ")
	if ui.TextInput(c, &groups).Placeholder("read, write, send").Width(360).Label("MCP 工具组").Changed() {
		a.prefs.MCPGroups = splitList(groups)
	}
	allow := strings.Join(a.prefs.MCPAllow, ", ")
	if ui.TextInput(c, &allow).Placeholder("工具名，逗号分隔；留空为全部").Width(420).Label("MCP 允许工具").Changed() {
		a.prefs.MCPAllow = splitList(allow)
	}
	ui.Text(c, "写操作默认弹出 60 秒确认；拒绝时不会落盘。").FontSize(11).TextColor(t.TextMuted)
}

func (a *app) mcpCollectionSection(c *ui.Context) {
	t := c.Theme()
	roots := strings.Join(a.mcpRoots, ", ")
	if ui.TextInput(c, &roots).Placeholder("集合目录/名称，逗号分隔；留空为全部").Width(460).Label("MCP 集合白名单").Changed() {
		a.mcpRoots = splitList(roots)
	}
	ui.Checkbox(c, &a.mcpWritable, "允许写集合").Label("MCP 允许写集合")
	ui.Text(c, "已打开集合：").FontSize(11).TextColor(t.TextMuted)
	for _, col := range a.collections {
		state := "可见"
		if !a.mcpRootAllowed(col) {
			state = "未授权"
		}
		ui.Textf(c, "· %s（%s，%d 请求）", col.Name, state, len(allRequests(col))).FontSize(11).TextColor(t.TextMuted)
	}
}

func (a *app) mcpClientSection(c *ui.Context) {
	t := c.Theme()
	ui.TextInput(c, &a.prefs.MCPToken).Placeholder("Bearer Token").Width(420).Label("MCP Token")
	ui.Row(c).Gap(8).Children(func() {
		if ui.Button(c, "生成 Token").Label("生成 MCP Token").Clicked() {
			a.newMCPToken()
			a.saveSettings()
			a.restartMCP()
			a.setStatus("已生成新的 MCP Token", false)
		}
		if ui.Button(c, "复制 Token").Label("复制 MCP Token").Clicked() {
			mygo.Clipboard.WriteText(a.prefs.MCPToken)
			a.setStatus("已复制 MCP Token", false)
		}
		if ui.Button(c, "复制客户端配置").Label("复制 MCP 客户端配置").Clicked() {
			mygo.Clipboard.WriteText(a.mcpClientConfig())
			a.setStatus("已复制 MCP 客户端配置", false)
		}
	})
	ui.Text(c, "客户端配置（含 Bearer）：").FontSize(11).TextColor(t.TextMuted)
	ui.Text(c, a.mcpClientConfig()).FontSize(10.5).Font("monospace").Selectable()
	ui.Text(c, "配置 JSON 只保存集合白名单与写开关；Token 在 settings.json。").FontSize(11).TextColor(t.TextMuted)
}

func (a *app) mcpAuditSection(c *ui.Context) {
	t := c.Theme()
	entries := a.mcpAuditEntries(20)
	ui.Textf(c, "最近 %d 条审计（参数中的 token/password/secret 已打码）", len(entries)).FontSize(11).TextColor(t.TextMuted)
	if len(entries) == 0 {
		ui.Text(c, "暂无记录。").FontSize(11).TextColor(t.TextMuted)
	}
	for _, e := range entries {
		state := "OK"
		if !e.OK {
			state = "FAIL"
		}
		line := fmt.Sprintf("%s %s · %s · %dms", e.Time.Format("15:04:05"), e.Tool, state, e.DurationMs)
		if e.Error != "" {
			line += " · " + e.Error
		}
		ui.Text(c, line).FontSize(10.5).Font("monospace").TextColor(t.TextMuted).SingleLine().Tooltip(line)
	}
	ui.Row(c).Gap(8).Children(func() {
		if ui.Button(c, "复制审计").Label("复制 MCP 审计").Clicked() {
			text := ""
			if a.mcpSrv != nil {
				text = a.mcpSrv.Audit.Export()
			}
			mygo.Clipboard.WriteText(text)
			a.setStatus("已复制 MCP 审计", false)
		}
		if ui.Button(c, "清空审计").Label("清空 MCP 审计").Clicked() {
			if a.mcpSrv != nil {
				a.mcpSrv.Audit.Clear()
			}
			a.setStatus("已清空 MCP 审计", false)
		}
	})
}

func (a *app) mcpToolNames() []string {
	if a.mcpSrv == nil {
		return nil
	}
	tools := a.mcpSrv.Tools()
	out := make([]string, 0, len(tools))
	for _, t := range tools {
		out = append(out, t.Name)
	}
	return out
}

func (a *app) mcpConfirmDialog(c *ui.Context) {
	if !a.mcpConfirmOpen {
		return
	}
	t := c.Theme()
	appModal(c, &a.mcpConfirmOpen, func() {
		ui.Text(c, "MCP 写操作确认").Bold().FontSize(16)
		ui.Text(c, "工具："+a.mcpConfirmTool).FontSize(12)
		ui.Text(c, a.mcpConfirmArgs).FontSize(10.5).Font("monospace").Selectable()
		ui.Text(c, "60 秒内未确认将自动拒绝。").FontSize(11).TextColor(t.TextMuted)
		ui.Row(c).Gap(8).Justify(ui.End).Children(func() {
			if ui.Button(c, "拒绝").Label("拒绝 MCP 写操作").Clicked() {
				a.answerMCPConfirm(false)
			}
			if ui.PrimaryButton(c, "允许").Label("允许 MCP 写操作").Clicked() {
				a.answerMCPConfirm(true)
			}
		})
	})
}
