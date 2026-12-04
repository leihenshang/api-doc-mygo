package main

import (
	"fmt"

	"github.com/egoist/mygo/ui"
)

// overviewPane is the aggregate view behind the fixed leftmost tab. Counts
// come from the loaded collection tree, so they match the sidebar after a
// refresh instead of being cached UI numbers.
func (a *app) overviewPane(c *ui.Context) {
	t := c.Theme()
	col := a.currentCollection()
	ui.Scroll(c).Fill().Padding(18, 20).Children(func() {
		if col == nil {
			ui.Text(c, T("还没有打开的集合")).FontSize(18).Bold()
			a.overviewActions(c)
			return
		}
		ui.Row(c).Gap(10).AlignItems(ui.Center).Children(func() {
			ui.Column(c).Gap(2).Grow(1).Children(func() {
				ui.Text(c, T("概览")).FontSize(19).Bold()
				ui.Text(c, col.Name+" · "+col.Dir).FontSize(11).TextColor(t.TextMuted).SingleLine().Tooltip(col.Dir)
			})
			ui.Textf(c, T("%d 个请求 · %d 个文档"), len(allRequests(col)), len(allDocs(col))).FontSize(11).TextColor(t.TextMuted)
		})
		ui.Spacer(c).Height(14)
		// Two per row when narrow: four cards need about 4*(120+20) DIPs, and in
		// an 800-wide window the last one was drawn past the right edge.
		winW, _ := c.Size()
		narrow := winW > 0 && winW < appNarrowWidth
		cards := []func(){
			func() { overviewCard(c, T("集合"), len(a.collections), T("已打开的根")) },
			func() { overviewCard(c, T("请求"), len(allRequests(col)), T("当前根")) },
			func() { overviewCard(c, T("文档"), len(allDocs(col)), "Markdown") },
			func() { overviewCard(c, T("环境"), len(col.EnvOrder), T("变量集")) },
		}
		step := len(cards)
		if narrow {
			step = 2
		}
		for i := 0; i < len(cards); i += step {
			from, to := i, i+step
			if to > len(cards) {
				to = len(cards)
			}
			ui.Row(c).Gap(10).Children(func() {
				for _, draw := range cards[from:to] {
					draw()
				}
			})
		}
		ui.Spacer(c).Height(18)
		ui.Text(c, T("快捷动作")).FontSize(13).Bold()
		ui.Spacer(c).Height(8)
		a.overviewActions(c)
		ui.Spacer(c).Height(18)
		ui.Row(c).Gap(10).Children(func() {
			ui.Column(c).Grow(1).Padding(12, 10).Gap(6).
				Background(t.Surface).Border(1, t.Border).Radius(appControlRadius + 2).Children(func() {
				ui.Text(c, T("字段映射")).FontSize(12).Bold()
				ui.Textf(c, T("项目级字段字典，共 %d 条；写入 field_mappings.yml 并随集合同步。"), fieldMappingCount(col.Dir)).
					FontSize(11).TextColor(t.TextMuted)
				if ui.Button(c, T("打开字段映射")).Label(T("概览打开字段映射")).Clicked() {
					a.openFieldMap()
				}
			})
			ui.Column(c).Grow(1).Gap(4).Children(func() {
				infoBox(c, T("同步"), a.overviewSyncLine(col))
				ui.Text(c, lifecycleSummary(col)).FontSize(10.5).TextColor(t.TextMuted)
			})
		})
		if col.VersionWarning != "" {
			ui.Spacer(c).Height(10)
			ui.Row(c).Gap(8).AlignItems(ui.Center).Padding(8, 10).
				Background(t.Danger.Alpha(0.08)).Border(1, t.Danger.Alpha(0.35)).Radius(appControlRadius).Children(func() {
				ui.Text(c, col.VersionWarning).FontSize(11).TextColor(t.Danger).Grow(1)
			})
		} else if col.Version != "" && col.Version != "1.0.0" {
			ui.Spacer(c).Height(10)
			ui.Text(c, T("集合格式版本 ")+col.Version).FontSize(10.5).TextColor(t.TextMuted)
		}
	})
}

func overviewCard(c *ui.Context, label string, value int, hint string) {
	t := c.Theme()
	ui.Column(c).Grow(1).MinWidth(120).Padding(14, 12).Gap(4).
		Background(t.Surface).Border(1, t.Border).Radius(appCardRadius).Children(func() {
		ui.Text(c, label).FontSize(11).TextColor(t.TextMuted)
		ui.Textf(c, "%d", value).FontSize(24).Bold()
		ui.Text(c, hint).FontSize(10.5).TextColor(t.TextMuted).SingleLine()
	})
}

func infoBox(c *ui.Context, title, body string) {
	t := c.Theme()
	ui.Column(c).Grow(1).Padding(12, 10).Gap(4).
		Background(t.Surface).Border(1, t.Border).Radius(appControlRadius + 2).Children(func() {
		ui.Text(c, title).FontSize(12).Bold()
		ui.Text(c, body).FontSize(11).TextColor(t.TextMuted)
	})
}

// overviewSyncLine summarizes the root's sync state for the overview card.
func (a *app) overviewSyncLine(col *collection) string {
	if col == nil || !col.Binding.isBound() {
		return T("未绑定；绑定后在这里显示最近同步状态")
	}
	return fmt.Sprintf(T("已绑定项目 %d · %s；最近同步 %s"), col.Binding.ProjectID, col.Binding.modeLabel(), col.Binding.LastSyncLabel())
}

func (a *app) overviewActions(c *ui.Context) {
	ui.Row(c).Gap(8).Wrap().Children(func() {
		if ui.PrimaryButton(c, T("新建请求")).Label(T("概览新建请求")).Clicked() {
			a.newScratch()
		}
		if ui.Button(c, T("新建文档")).Label(T("概览新建文档")).Clicked() {
			a.newDocOpen = true
			a.newDocName = ""
			a.newDocFolder = ""
		}
		if ui.Button(c, T("打开集合")).Label(T("概览打开集合")).Clicked() {
			a.chooseCollectionDir(c)
		}
		if col := a.currentCollection(); col != nil && col.Dir != "" {
			if ui.Button(c, T("刷新")).Label(T("概览刷新集合")).Clicked() {
				a.reloadCollection(col)
			}
		}
	})
}
