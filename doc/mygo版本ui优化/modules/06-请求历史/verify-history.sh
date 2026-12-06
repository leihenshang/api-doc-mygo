#!/usr/bin/env bash
# 请求历史 native 实现验收：改完 internal/app/dialogs_history.go 后跑这一个。
# 用法：bash verify-history.sh
set -euo pipefail

if [ -f "$HOME/.vfox-env.sh" ]; then . "$HOME/.vfox-env.sh"; fi
export TMPDIR=/home/zq-deepin/.cache/pwtmp
export GOTMPDIR="$TMPDIR"
mkdir -p "$TMPDIR"

cd "$(dirname "$0")/../../../.."
echo "== 工作目录: $(pwd) =="

echo "== [1/6] 编译 =="
GOWORK=off go build ./...

echo "== [2/6] 基础测试（不回归；-short 跳过 PNG 基线） =="
GOWORK=off go test -short ./... -count=1

echo "== [3/6] P0 语义契约（无「显示全部根」/ 集合下拉 / 两行式列表 / 详情分区） =="
GOWORK=off HIST_SPEC_ENFORCE=1 go test ./internal/app -run '^TestHistorySpec$' -count=1

echo "== [4/6] P1 几何契约（列表 392 / 行高 72 / 操作贴底 / 不溢出） =="
GOWORK=off HIST_GEOM_ENFORCE=1 go test ./internal/app -run '^TestHistoryGeometry$' -count=1

echo "== [5/6] P2 视觉契约（选中行 accent 底色 / 状态徽标绿底） =="
GOWORK=off HIST_VISUAL_ENFORCE=1 go test ./internal/app -run '^TestHistoryVisual$' -count=1

echo "== [6/6] 控件高度一致性（输入框/下拉/按钮同高 + 文字居中） =="
GOWORK=off CTRLUI_GEOM_ENFORCE=1 go test ./internal/app -run '^TestControlHeights$' -count=1

echo "== 全部通过 =="
echo "提示：断言只覆盖结构/尺寸/颜色，改完务必导出 1180×800 与 1440×900 截图人工确认。"
