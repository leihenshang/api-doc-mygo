#!/usr/bin/env bash
# 环境管理 native 实现验收脚本：改完 dialogs.go 的 envDialog 后直接跑这一个。
# 用法：bash verify-env.sh
set -euo pipefail

# Go 由 vfox 管理，非交互 shell 需显式加载；/tmp 仅 10MB tmpfs，必须重定向。
if [ -f "$HOME/.vfox-env.sh" ]; then . "$HOME/.vfox-env.sh"; fi
export TMPDIR=/home/zq-deepin/.cache/pwtmp
export GOTMPDIR="$TMPDIR"
mkdir -p "$TMPDIR"

# 本脚本在 modules/03-环境管理/，回到 api-doc-mygo 模块根目录。
cd "$(dirname "$0")/../../../.."
echo "== 工作目录: $(pwd) =="

echo "== [1/6] 编译 =="
GOWORK=off go build ./...

echo "== [2/6] 基础测试（不回归） =="
# -short 跳过 PNG 基线比对：那批 golden 仍是环境管理改造前的布局，
# 设计方未授权重生成前本就会红，不能让它冒充"代码回归"阻断后续门禁。
GOWORK=off go test -short ./... -count=1

echo "== [3/6] P0 语义契约（两栏结构 / 表头文案 / 底栏按钮） =="
GOWORK=off ENVUI_SPEC_ENFORCE=1 go test ./internal/app -run '^TestEnvSpec$' -count=1

echo "== [4/6] P1 几何契约（内容宽 / 左栏 / 行高 / 不溢出） =="
GOWORK=off ENVUI_GEOM_ENFORCE=1 go test ./internal/app -run '^TestEnvGeometry$' -count=1

echo "== [5/6] P2 视觉契约（选中项淡蓝底 / 表头浅灰底） =="
GOWORK=off ENVUI_VISUAL_ENFORCE=1 go test ./internal/app -run '^TestEnvVisual$' -count=1

echo "== [6/6] 控件高度一致性（输入框/下拉/按钮同高 + 文字居中） =="
GOWORK=off CTRLUI_GEOM_ENFORCE=1 go test ./internal/app -run '^TestControlHeights$' -count=1

echo "== 全部通过 =="
echo "提示：三层断言只覆盖结构与容器，改完务必导出 1180×800 与 1440×900 截图人工确认。"
