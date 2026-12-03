package main

import "github.com/egoist/mygo/ui"

// validPanel is the accepted -panel matrix. Unknown names are rejected before
// the window opens instead of silently starting on the normal workspace.
func validPanel(name string) bool {
	return name == "" || name == "mcp"
}

// mcpPanel is the startup entry for the MCP settings. The server/tooling
// implementation belongs to the O series; this panel keeps the flag honest by
// showing the current settings and the integration boundary.
func (a *app) mcpPanel(c *ui.Context) {
	if !a.panelOpen || a.panel != "mcp" {
		return
	}
	ui.Modal(c, &a.panelOpen, func() {
		t := c.Theme()
		ui.Text(c, "MCP 服务").Bold().FontSize(16)
		ui.Text(c, "MCP 工具服务将在 O 系列接入；当前面板用于启动参数与设置读写验证。").FontSize(11).TextColor(t.TextMuted)
		ui.Checkbox(c, &a.prefs.MCPEnabled, "启用 MCP").Label("启用 MCP")
		ui.TextInput(c, &a.prefs.MCPAddr).Placeholder("127.0.0.1:3010").Width(280).Label("MCP 地址")
		ui.Checkbox(c, &a.prefs.MCPReadOnly, "只读模式").Label("MCP 只读模式")
		ui.TextInput(c, &a.prefs.MCPToken).Placeholder("访问令牌").Width(360).Label("MCP 令牌")
		ui.Text(c, "设置会写入 settings.json；未接入前不会启动监听端口。").FontSize(11).TextColor(t.TextMuted)
		ui.Row(c).Gap(8).Justify(ui.End).Children(func() {
			if ui.Button(c, "保存").Label("保存 MCP 设置").Clicked() {
				a.saveSettings()
				a.setStatus("MCP 设置已保存；服务待 O 系列接入", false)
			}
			if ui.PrimaryButton(c, "关闭").Label("关闭 MCP 面板").Clicked() {
				a.panelOpen = false
			}
		})
	})
}
