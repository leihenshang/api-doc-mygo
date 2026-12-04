package main

import (
	"fmt"
	"os"
	"sort"
	"strings"
	"testing"

	"github.com/egoist/mygo/ui"
)

// 设计稿契约：settings-page.html 是视觉基准，本文件把它的字段清单变成可执行断言。
// 目标：native 实现与设计稿不一致时，go test 自动失败，无需人工逐项比对。
//
// 三种模式（默认跳过，避免实现未落地期间阻塞日常 go test）：
//   go test ./api-doc-mygo/...                                  # 默认：跳过
//   SETTINGS_SPEC_REPORT=1 go test ./api-doc-mygo/... -run TestSettingsSpec -v
//       # 报告：打印差距清单但不失败，用于查看实现待办
//   SETTINGS_SPEC_ENFORCE=1 go test ./api-doc-mygo/... -run TestSettingsSpec
//       # 严格：任一差距即失败，CI 用此开关做硬门禁（实现落地后启用）

// settingsSpecFields 是设计稿每个分区必须出现的字段标签（逐字取自 settings-page.html）。
// 只列「静态可见」的标签，两类内容故意不列入，避免误报：
//  1. Select 的未选中项（如 rich/source/preview/split 中只显示当前值）
//  2. 状态依赖文案（如「停止 Mock」仅在 Mock 运行时显示、「打开同步面板」需当前集合有 Dir）
//
// 值用「包含」匹配：「响应读取上限」可匹配 native 的「响应读取上限（MB）」。
var settingsSpecFields = map[string][]string{
	"外观": {
		"语言", "中文", "English", "跟随系统", "浅色", "深色", "界面缩放",
		"文档分屏比例", "启动时窗口化", "关闭到托盘", "编辑器行号",
		"Markdown 默认模式", "响应读取上限", "PDF 导出字体（.ttf）",
	},
	"网络": {
		"默认超时", "代理", "mTLS 证书", "mTLS 私钥",
		"不跟随重定向", "忽略证书校验", "不持久化 Cookie", "不加密敏感值",
	},
	"本地": {
		"自动保存", "自动保存间隔", "默认集合根", "集合排序模式",
		"启动 Mock", "Mock 地址", "快捷键",
	},
	"同步": {
		"更新/同步仓库", "上次集合", "活动集合序号", "最近集合",
	},
	"MCP": {
		"启用 MCP", "MCP 地址", "只读模式", "关闭授权确认",
		"MCP 令牌", "MCP 允许来源", "MCP 分组", "MCP 允许工具",
	},
	"关于": {
		"api-doc-mygo", "轻量的 API 文档与请求测试桌面客户端",
		"github.com/owner/api-doc-go", "THIRD_PARTY_NOTICES.md",
		"~/.config/api-doc-mygo/settings.json", "检查更新",
	},
}

// settingsSpecForbidden 是设计稿明确移除的旧字段；native 若仍显示即为回退。
// 注意「顶栏」不作为子串匹配（会误伤「顶栏」无关文案之外的内容），用完整短语。
var settingsSpecForbidden = []string{
	"顶栏模式", "融合（-titlebar hidden）", "-titlebar",
	"左右分栏", "地址栏变量高亮", "设置保存在",
	"原生 UI 验证版", "集合格式来自", "复制仓库", "复制许可路径",
	"未配置（设置 → 同步 填写仓库地址）",
	"settings.json（0600，原子写）",
}

// settingsSpecSections 是设计稿左侧导航的六个分区。
var settingsSpecSections = []string{"外观", "网络", "本地", "同步", "MCP", "关于"}

// collectSettingsSpecDiffs 在已打开的设置页上逐分区校验字段契约，返回所有差距。
// 抽成函数供 TestSettingsSpec 与一键验收 TestSettingsAcceptance 复用，避免两处
// 各写一遍断言、日后漂移。
func collectSettingsSpecDiffs(tt *ui.Tester) []string {
	var diffs []string

	// 1) 六个分区导航必须齐全
	for _, section := range settingsSpecSections {
		if _, ok := tt.Find("设置分区：" + section); !ok {
			diffs = append(diffs, fmt.Sprintf("[导航] 缺少分区 %q", section))
		}
	}

	// 2) 逐分区校验字段
	for _, section := range settingsSpecSections {
		if err := tt.Click("设置分区：" + section); err != nil {
			diffs = append(diffs, fmt.Sprintf("[%s] 无法点击分区: %v", section, err))
			continue
		}
		tt.Frame()
		joined := strings.Join(tt.Texts(), "\n")

		for _, field := range settingsSpecFields[section] {
			if !strings.Contains(joined, field) {
				diffs = append(diffs, fmt.Sprintf("[%s] 缺少字段 %q", section, field))
			}
		}
		for _, bad := range settingsSpecForbidden {
			if strings.Contains(joined, bad) {
				diffs = append(diffs, fmt.Sprintf("[%s] 仍存在已删除项 %q", section, bad))
			}
		}
	}
	return diffs
}

// TestSettingsSpec 校验 native 设置页与设计稿的字段契约。
// 报告模式下把所有差距打到日志但不失败；严格模式下任一差距即失败。
func TestSettingsSpec(t *testing.T) {
	report := os.Getenv("SETTINGS_SPEC_REPORT") != ""
	enforce := os.Getenv("SETTINGS_SPEC_ENFORCE") != ""
	if !report && !enforce {
		t.Skip("契约测试默认跳过；实现落地后用 SETTINGS_SPEC_ENFORCE=1 启用，或 SETTINGS_SPEC_REPORT=1 查看差距")
	}

	a := testApp()
	tt := ui.NewTester(a.view, 1120, 760)
	if err := tt.Click("设置"); err != nil {
		t.Fatalf("open settings: %v", err)
	}
	tt.Frame()

	diffs := collectSettingsSpecDiffs(tt)
	if len(diffs) == 0 {
		return
	}

	sort.Strings(diffs)
	var b strings.Builder
	b.WriteString(fmt.Sprintf("\n设置页与设计稿不一致，共 %d 项：\n", len(diffs)))
	for _, d := range diffs {
		b.WriteString("  - " + d + "\n")
	}
	if report {
		t.Log(b.String())
		t.Log("报告模式：只输出不失败。实现落地后用 SETTINGS_SPEC_ENFORCE=1 启用 CI 硬门禁。")
		return
	}
	t.Error(b.String())
}
