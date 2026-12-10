package mermaid

import "github.com/egoist/mygo/ui"

// 布局与绘制共用的字号/尺寸常量：布局在 measure 阶段拿不到 Theme，
// 皮肤（flowThemeFor）里的字号必须与这里保持一致，否则测量与绘制会错位。
const (
	flowFontSkin      float32 = 15 // 节点文字
	flowEdgeFontSkin  float32 = 13 // 边标签
	flowTitleFontSkin float32 = 12 // subgraph 标题
)

// flowTheme 是流程图/时序图的「Mermaid 官方主题皮肤」：配色取自
// mermaid.js 的 default（浅色）与 dark 主题公开变量表，使自绘图与用户在
// 其他工具里看到的 mermaid 观感一致，而不是混用应用的通用令牌。
// fallback 提示条与 pie 保持应用主题——它们不是图形本体。
//
// 设计依据见 doc/api-doc-mygo设计文档/Mermaid渲染方案.md。
type flowTheme struct {
	// NodeFill / NodeBorder / NodeText: 节点填充、边框与文字。
	NodeFill, NodeBorder, NodeText ui.Color
	// Line: 连线与箭头。
	Line ui.Color
	// ClusterFill / ClusterBorder: subgraph 框。
	ClusterFill, ClusterBorder ui.Color
	// ClusterLabel: subgraph 标题文字。
	ClusterLabel ui.Color
	// EdgeLabelBg / EdgeLabel: 边标签 chip 背景与文字。
	EdgeLabelBg, EdgeLabel ui.Color
	// Font / EdgeFont / TitleFont: 节点、边标签、subgraph 标题字号。
	Font, EdgeFont, TitleFont float32
	// RectRadius / RoundedRadius: 矩形与圆角矩形的圆角。
	RectRadius, RoundedRadius float32
	// LineWidth / ThickWidth: 常规与粗边宽度。
	LineWidth, ThickWidth float32
}

// flowThemeFor picks the official-default or official-dark skin for the
// appearance the app is running in.
func flowThemeFor(t *ui.Theme) flowTheme {
	if t.Dark {
		return flowTheme{
			NodeFill:      ui.Hex("#58586e"),
			NodeBorder:    ui.Hex("#9370DB"),
			NodeText:      ui.Hex("#e8e8f0"),
			Line:          ui.Hex("#d8d8e8"),
			ClusterFill:   ui.Hex("#2a2a3a"),
			ClusterBorder: ui.Hex("#777788"),
			ClusterLabel:  ui.Hex("#c8c8d8"),
			EdgeLabelBg:   ui.Hex("#3a3a4a"),
			EdgeLabel:     ui.Hex("#e8e8f0"),
			Font:          flowFontSkin,
			EdgeFont:      flowEdgeFontSkin,
			TitleFont:     flowTitleFontSkin,
			RectRadius:    5,
			RoundedRadius: 10,
			LineWidth:     1.4,
			ThickWidth:    2.4,
		}
	}
	return flowTheme{
		NodeFill:      ui.Hex("#ECECFF"),
		NodeBorder:    ui.Hex("#9370DB"),
		NodeText:      ui.Hex("#333333"),
		Line:          ui.Hex("#333333"),
		ClusterFill:   ui.Hex("#ffffde"),
		ClusterBorder: ui.Hex("#aaaa33"),
		ClusterLabel:  ui.Hex("#333333"),
		EdgeLabelBg:   ui.Hex("#e8e8e8"),
		EdgeLabel:     ui.Hex("#333333"),
		Font:          flowFontSkin,
		EdgeFont:      flowEdgeFontSkin,
		TitleFont:     flowTitleFontSkin,
		RectRadius:    5,
		RoundedRadius: 10,
		LineWidth:     1.4,
		ThickWidth:    2.4,
	}
}
