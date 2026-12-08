#!/usr/bin/env bash
# MCP 设置 native 实现验收脚本：改完 view_mcp.go 后跑这一个。
# 用法：bash verify-mcp.sh
set -euo pipefail

if [ -f "$HOME/.vfox-env.sh" ]; then . "$HOME/.vfox-env.sh"; fi
export TMPDIR=/home/zq-deepin/.cache/pwtmp
export GOTMPDIR="$TMPDIR"
mkdir -p "$TMPDIR"

cd "$(dirname "$0")/../../../.."
echo "== 工作目录: $(pwd) =="

echo "== [1/6] 编译 =="
GOWORK=off go build ./...

echo "== [2/6] 基础测试（不回归） =="
GOWORK=off go test -short ./... -count=1

echo "== [3/6] P0 语义契约（8 分组 / 工具组复选框 / 集合勾选 / 审计表头） =="
GOWORK=off MCPUI_SPEC_ENFORCE=1 go test ./internal/app -run '^TestMCPSpec$' -count=1

echo "== [4/6] P1 几何契约（无溢出 / 表头对齐） =="
GOWORK=off MCPUI_GEOM_ENFORCE=1 go test ./internal/app -run '^TestMCPGeometry$' -count=1

echo "== [5/6] P2 视觉契约（审计表头浅灰底） =="
GOWORK=off MCPUI_VISUAL_ENFORCE=1 go test ./internal/app -run '^TestMCPVisual$' -count=1

echo "== [6/6] 控件高度一致性（输入框/下拉/按钮同高 + 文字居中） =="
GOWORK=off CTRLUI_GEOM_ENFORCE=1 go test ./internal/app -run '^TestControlHeights$' -count=1

echo "== 全部通过 =="
echo "提示：改完务必导出 1180×800 与 1440×900 截图，确认分组卡片与审计表不错位。"
