package main

import (
	"fmt"

	"github.com/egoist/mygo/ui"
)

func (a *app) mockPanel(c *ui.Context) {
	appModal(c, &a.mockPanelOpen, func() {
		t := c.Theme()
		ui.Text(c, T("本地 Mock")).Bold().FontSize(16)
		ui.Text(c, T("按根启用；只有启用的集合会生成路由。规则：请求 YAML 的 mock.status/delayMs/body，其次响应示例，最后字段表。")).FontSize(11).TextColor(t.TextMuted)
		ui.Row(c).Gap(8).AlignItems(ui.Center).Children(func() {
			ui.Text(c, T("监听地址")).FontSize(12)
			singleLineInput(c, &a.mockAddr).Width(220).Label(T("Mock 监听地址"))
			state := T("启动")
			if a.mockOn {
				state = T("停止")
			}
			if ui.PrimaryButton(c, state).Label(state + T(" Mock 服务")).Clicked() {
				a.toggleMock()
			}
			if a.mockOn {
				ui.Badge(c, T("运行中")).TextColor(t.Success)
			} else {
				ui.Badge(c, T("已停止")).TextColor(t.TextMuted)
			}
		})
		if a.mockErr != "" {
			ui.Text(c, T("启动错误：")+a.mockErr).FontSize(11).TextColor(t.Danger)
		}
		ui.Text(c, T("集合路由")).Bold().FontSize(12).PaddingY(4)
		for _, col := range a.collections {
			col := col
			ui.Row(c).Gap(8).AlignItems(ui.Center).Children(func() {
				on := a.mockRootEnabled(col)
				if ui.Checkbox(c, &on, "").Label(T("Mock 启用 ") + col.Name).Changed() {
					a.mockRoots[mockRootKey(col)] = on
					a.syncMockRoutes()
				}
				ui.Text(c, col.Name).Width(180).FontSize(12)
				ui.Textf(c, T("%d 条路由"), len(mockRoutesFromCollections([]*collection{col}))).FontSize(11).TextColor(t.TextMuted)
				if col.Dir == "" {
					ui.Text(c, T("内置示例")).FontSize(10.5).TextColor(t.TextMuted)
				}
			})
		}
		ui.Text(c, T("固定端点")).Bold().FontSize(12).PaddingY(4)
		for _, line := range []string{
			"GET /__mock/routes — 路由清单",
			"POST /echo — 回显请求",
			"GET /api/users — 演示用户列表",
			"GET /slow?ms=500 — 延迟响应",
			"GET /__mock/sse — SSE 事件流",
			"GET /__mock/ws — WebSocket 回显",
		} {
			ui.Text(c, line).FontSize(11).Font("monospace").TextColor(t.TextMuted)
		}
		ui.Text(c, fmt.Sprintf(T("当前启用 %d 个集合，共 %d 条动态路由"), len(a.mockEnabledCollections()), len(mockRoutesFromCollections(a.mockEnabledCollections())))).FontSize(11).TextColor(t.TextMuted)
		ui.Row(c).Gap(8).Justify(ui.End).Children(func() {
			if ui.Button(c, T("完成")).Label(T("关闭 Mock 面板")).Clicked() {
				a.mockPanelOpen = false
			}
		})
	})
}
