#!/usr/bin/env bash
# 响应区 native 实现验收：改完 internal/app/view_response*.go 后跑这一个。
# 用法：bash verify-response.sh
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

echo "== [3/6] P0 语义契约（四分段 / 状态行 / 工具行 / 表头与计数） =="
GOWORK=off RESP_SPEC_ENFORCE=1 go test ./internal/app -run '^TestResponseSpec$' -count=1

echo "== [4/6] P1 几何契约（图标排布 / 分段高度 / 列左缘对齐 / 不越界） =="
GOWORK=off RESP_GEOM_ENFORCE=1 go test ./internal/app -run '^TestResponseGeometry$' -count=1

echo "== [5/6] P2 视觉契约（选中下划线与斑马纹与 pill 底色，明暗各一遍） =="
GOWORK=off RESP_VISUAL_ENFORCE=1 go test ./internal/app -run '^TestResponseVisual$' -count=1

echo "== [6/6] 控件高度一致性 + 窗口标签条对齐 =="
GOWORK=off CTRLUI_GEOM_ENFORCE=1 go test ./internal/app -run '^(TestControlHeights|TestTabStripAlignment)$' -count=1

echo "== 全部通过 =="
echo "提示：断言覆盖结构/尺寸/颜色，改完务必导出 1180×800 与 1440×900 截图人工确认。"
