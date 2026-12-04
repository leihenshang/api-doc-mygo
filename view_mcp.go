package main

import (
	"fmt"
	"strings"
	"time"

	"api-doc-mygo/internal/mcp"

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
		ui.Text(c, T("MCP 服务")).Bold().FontSize(16)
		ui.Row(c).Gap(8).AlignItems(ui.Center).Children(func() {
			ui.Text(c, a.mcpStatus()).FontSize(11).TextColor(t.TextMuted).Grow(1)
			if a.mcpOn {
				if ui.Button(c, T("停止")).Label(T("停止 MCP 服务")).Clicked() {
					a.prefs.MCPEnabled = false
					a.saveSettings()
					a.stopMCP()
				}
			} else {
				if ui.PrimaryButton(c, T("启动")).Label(T("启动 MCP 服务")).Clicked() {
					a.prefs.MCPEnabled = true
					a.saveSettings()
					if err := a.startMCP(); err != nil {
						a.setStatus(T("MCP 启动失败：")+err.Error(), true)
					}
				}
			}
		})
		ui.Row(c).Gap(4).Children(func() {
			for i, label := range []string{T("服务"), T("权限"), T("集合"), T("客户端"), T("审计")} {
				i, label := i, label
				b := ui.ButtonBase(c).Label(T("MCP 分区：")+label).Height(appControlHeight).Padding(0, 8).Radius(appControlRadius)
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
			if ui.Button(c, T("保存")).Label(T("保存 MCP 设置")).Clicked() {
				a.saveMCPConfig()
				a.saveSettings()
				a.restartMCP()
				a.setStatus(T("MCP 设置已保存"), false)
			}
			if ui.PrimaryButton(c, T("关闭")).Label(T("关闭 MCP 面板")).Clicked() {
				a.panelOpen = false
			}
		})
	})
	a.mcpConfirmDialog(c)
}

func (a *app) mcpServiceSection(c *ui.Context) {
	t := c.Theme()
	ui.Checkbox(c, &a.prefs.MCPEnabled, T("启用 MCP")).Label(T("启用 MCP"))
	ui.TextInput(c, &a.prefs.MCPAddr).Placeholder("127.0.0.1:3010").Width(280).Label(T("MCP 地址"))
	ui.Text(c, T("状态：")+a.mcpStatus()).FontSize(11).TextColor(t.TextMuted)
	ui.Textf(c, T("已注册工具 %d 个；只读模式会隐藏写工具。"), mcpToolCount).FontSize(11).TextColor(t.TextMuted)
	ui.Text(c, T("服务使用 HTTP JSON-RPC，MCP 客户端地址为 http://<地址>/mcp。")).FontSize(11).TextColor(t.TextMuted)
}

func (a *app) mcpPermissionSection(c *ui.Context) {
	t := c.Theme()
	ui.Checkbox(c, &a.prefs.MCPReadOnly, T("只读模式")).Label(T("MCP 只读模式"))
	ui.Checkbox(c, &a.prefs.MCPConsentDisabled, T("关闭写操作确认")).Label(T("关闭 MCP 写操作确认"))
	groups := strings.Join(a.prefs.MCPGroups, ", ")
	if ui.TextInput(c, &groups).Placeholder("read, write, send").Width(360).Label(T("MCP 工具组")).Changed() {
		a.prefs.MCPGroups = splitList(groups)
	}
	allow := strings.Join(a.prefs.MCPAllow, ", ")
	if ui.TextInput(c, &allow).Placeholder(T("工具名，逗号分隔；留空为全部")).Width(420).Label(T("MCP 允许工具")).Changed() {
		a.prefs.MCPAllow = splitList(allow)
	}
	ui.Text(c, T("写操作默认弹出 60 秒确认；拒绝时不会落盘。")).FontSize(11).TextColor(t.TextMuted)
}

func (a *app) mcpCollectionSection(c *ui.Context) {
	t := c.Theme()
	roots := strings.Join(a.mcpRoots, ", ")
	if ui.TextInput(c, &roots).Placeholder(T("集合目录/名称，逗号分隔；留空为全部")).Width(460).Label(T("MCP 集合白名单")).Changed() {
		a.mcpRoots = splitList(roots)
	}
	ui.Checkbox(c, &a.mcpWritable, T("允许写集合")).Label(T("MCP 允许写集合"))
	ui.Text(c, T("已打开集合：")).FontSize(11).TextColor(t.TextMuted)
	for _, col := range a.collections {
		state := T("可见")
		if !a.mcpRootAllowed(col) {
			state = T("未授权")
		}
		ui.Textf(c, T("· %s（%s，%d 请求）"), col.Name, state, len(allRequests(col))).FontSize(11).TextColor(t.TextMuted)
	}
}

func (a *app) mcpClientSection(c *ui.Context) {
	t := c.Theme()
	ui.TextInput(c, &a.prefs.MCPToken).Placeholder("Bearer Token").Width(420).Label("MCP Token")
	ui.Row(c).Gap(8).Children(func() {
		if ui.Button(c, T("生成 Token")).Label(T("生成 MCP Token")).Clicked() {
			a.newMCPToken()
			a.saveSettings()
			a.restartMCP()
			a.setStatus(T("已生成新的 MCP Token"), false)
		}
		if ui.Button(c, T("复制 Token")).Label(T("复制 MCP Token")).Clicked() {
			mygo.Clipboard.WriteText(a.prefs.MCPToken)
			a.setStatus(T("已复制 MCP Token"), false)
		}
		if ui.Button(c, T("复制客户端配置")).Label(T("复制 MCP 客户端配置")).Clicked() {
			mygo.Clipboard.WriteText(a.mcpClientConfig())
			a.setStatus(T("已复制 MCP 客户端配置"), false)
		}
	})
	ui.Text(c, T("客户端配置（含 Bearer）：")).FontSize(11).TextColor(t.TextMuted)
	ui.Text(c, a.mcpClientConfig()).FontSize(10.5).Font("monospace").Selectable()
	ui.Text(c, T("配置 JSON 只保存集合白名单与写开关；Token 在 settings.json。")).FontSize(11).TextColor(t.TextMuted)
}

func (a *app) mcpAuditSection(c *ui.Context) {
	t := c.Theme()
	if a.mcpAuditLimit <= 0 {
		a.mcpAuditLimit = 20
	}
	all := a.mcpAuditEntries(a.mcpAuditLimit * 4)
	filter := strings.ToLower(strings.TrimSpace(a.mcpAuditFilter))
	entries := make([]mcp.AuditEntry, 0, a.mcpAuditLimit)
	for _, e := range all {
		if filter != "" &&
			!strings.Contains(strings.ToLower(e.Tool), filter) &&
			!strings.Contains(strings.ToLower(e.Error), filter) {
			continue
		}
		entries = append(entries, e)
		if len(entries) >= a.mcpAuditLimit {
			break
		}
	}
	ui.Row(c).Gap(8).AlignItems(ui.Center).Children(func() {
		ui.TextInput(c, &a.mcpAuditFilter).Placeholder(T("按工具名或错误过滤")).Width(240).Label(T("审计过滤"))
		limit := fmt.Sprintf(T("%d 条"), a.mcpAuditLimit)
		limit, changed := selectString(c, limit, []string{T("20 条"), T("50 条"), T("100 条")}, T("审计条数"))
		if changed {
			switch limit {
			case "50 条":
				a.mcpAuditLimit = 50
			case "100 条":
				a.mcpAuditLimit = 100
			default:
				a.mcpAuditLimit = 20
			}
		}
	})
	ui.Textf(c, T("显示 %d 条（参数中的 token/password/secret 已打码；文件超过 2 MB 自动轮转）"), len(entries)).FontSize(11).TextColor(t.TextMuted)
	if len(entries) == 0 {
		ui.Text(c, T("暂无记录。")).FontSize(11).TextColor(t.TextMuted)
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
		if ui.Button(c, T("复制审计")).Label(T("复制 MCP 审计")).Clicked() {
			text := ""
			if a.mcpSrv != nil {
				text = a.mcpSrv.Audit.Export()
			}
			mygo.Clipboard.WriteText(text)
			a.setStatus(T("已复制 MCP 审计"), false)
		}
		if ui.Button(c, T("导出审计")).Label(T("导出 MCP 审计到文件")).Clicked() {
			path, err := a.exportMCPAudit()
			if err != nil {
				a.setStatus(T("导出审计失败：")+err.Error(), true)
			} else {
				a.setStatus(T("已导出审计：")+path, false)
			}
		}
		if ui.Button(c, T("清空审计")).Label(T("清空 MCP 审计")).Clicked() {
			if a.mcpSrv != nil {
				a.mcpSrv.Audit.Clear()
			}
			a.setStatus(T("已清空 MCP 审计"), false)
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
		ui.Text(c, T("MCP 写操作确认")).Bold().FontSize(16)
		ui.Text(c, T("工具：")+a.mcpConfirmTool).FontSize(12)
		ui.Text(c, a.mcpConfirmArgs).FontSize(10.5).Font("monospace").Selectable()
		left := int(time.Until(a.mcpConfirmDeadline).Seconds())
		if left < 0 {
			left = 0
		}
		group := a.mcpConfirmGroup
		if group == "" {
			group = a.mcpToolGroup(a.mcpConfirmTool)
		}
		ui.Textf(c, T("工具组：%s · %d 秒内未确认将自动拒绝。"), group, left).FontSize(11).TextColor(t.TextMuted)
		ui.Text(c, T("「15 分钟」只在本会话有效；「始终允许」写入设置，可在上方移除。")).FontSize(10.5).TextColor(t.TextMuted)
		ui.Row(c).Gap(8).Justify(ui.End).Children(func() {
			if ui.Button(c, T("拒绝")).Label(T("拒绝 MCP 写操作")).Clicked() {
				a.answerMCPConfirmWithScope(false, "")
			}
			if ui.Button(c, T("允许一次")).Label(T("仅本次允许 MCP 写操作")).Clicked() {
				a.answerMCPConfirmWithScope(true, "once")
			}
			if ui.Button(c, T("15 分钟")).Label(T("15 分钟内允许该工具组")).Clicked() {
				a.answerMCPConfirmWithScope(true, "15m")
			}
			if ui.PrimaryButton(c, T("始终允许")).Label(T("始终允许该工具组")).Clicked() {
				a.answerMCPConfirmWithScope(true, "always")
			}
		})
	})
}
