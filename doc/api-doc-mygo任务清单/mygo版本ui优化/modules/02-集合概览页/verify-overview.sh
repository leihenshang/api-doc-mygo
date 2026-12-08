#!/usr/bin/env bash
# 集合概览页 native 实现验收脚本：改完 view_overview.go 后直接跑这一个脚本。
# 用法：bash verify-overview.sh
# 任一步失败即退出（set -e），失败信息会精确列出还差哪些项。
set -euo pipefail

# Go 由 vfox 管理，非交互 shell 需显式加载；/tmp 仅 10MB tmpfs，必须重定向。
if [ -f "$HOME/.vfox-env.sh" ]; then . "$HOME/.vfox-env.sh"; fi
export TMPDIR=/home/zq-deepin/.cache/pwtmp
export GOTMPDIR="$TMPDIR"
mkdir -p "$TMPDIR"

# 本脚本位于 modules/02-集合概览页/，回到 api-doc-mygo 模块根目录。
cd "$(dirname "$0")/../../../.."
echo "== 工作目录: $(pwd) =="

echo "== [1/6] 编译 =="
GOWORK=off go build ./...

echo "== [2/6] 基础测试（不回归） =="
# -short 跳过 TestGoldenScreens 的 PNG 基线比对：那批图仍是概览页改造前的布局，
# 设计方未授权重生成前本就会红，不能让它冒充"代码回归"阻断后续门禁。
GOWORK=off go test -short ./... -count=1

echo "== [3/6] P0 语义契约（页头/小节/按钮/信息卡文案） =="
GOWORK=off OVERVIEW_SPEC_ENFORCE=1 go test ./internal/app -run '^TestOverviewSpec$' -count=1

echo "== [4/6] P1 几何契约（容器 padding / 卡片等宽对齐 / 不溢出） =="
GOWORK=off OVERVIEW_GEOM_ENFORCE=1 go test ./internal/app -run '^TestOverviewGeometry$' -count=1

echo "== [5/6] P2 视觉契约（小节标题蓝竖条 / 同步 tag 底色） =="
GOWORK=off OVERVIEW_VISUAL_ENFORCE=1 go test ./internal/app -run '^TestOverviewVisual$' -count=1

echo "== [6/6] 控件高度一致性（输入框/下拉/按钮同高 + 文字居中） =="
GOWORK=off CTRLUI_GEOM_ENFORCE=1 go test ./internal/app -run '^TestControlHeights$' -count=1

echo "== 全部通过 =="
echo "提示：三层断言只覆盖结构性与首末元素，改完务必导出 1180×760 与 1440×900 截图人工确认。"
