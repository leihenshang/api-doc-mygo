#!/usr/bin/env bash
# 请求详情页 native 实现验收脚本：改完 view_request.go 后跑这一个。
# 用法：bash verify-request.sh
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
# -short 跳过 PNG 基线比对：那批 golden 仍是改造前的布局，设计方未授权重生成前本就会红。
GOWORK=off go test -short ./... -count=1

echo "== [3/6] P0 语义契约（分段 10 个 / ⋯ 菜单 4 项 / 表格文案） =="
GOWORK=off REQ_SPEC_ENFORCE=1 go test ./internal/app -run '^TestReqSpec$' -count=1

echo "== [4/6] P1 几何契约（分段高度 / 表头底带 / URL 行按钮顺序 / 不溢出） =="
GOWORK=off REQ_GEOM_ENFORCE=1 go test ./internal/app -run '^TestReqGeometry$' -count=1

echo "== [5/6] P2 视觉契约（表头浅灰底 / 选中分段指示线） =="
GOWORK=off REQ_VISUAL_ENFORCE=1 go test ./internal/app -run '^TestReqVisual$' -count=1

echo "== [6/6] 控件高度一致性（输入框/下拉/按钮同高 + 文字居中） =="
GOWORK=off CTRLUI_GEOM_ENFORCE=1 go test ./internal/app -run '^TestControlHeights$' -count=1

echo "== 全部通过 =="
echo "提示：断言只覆盖结构/容器/颜色，改完务必导出 1180×800 与 1440×900 截图人工确认。"
