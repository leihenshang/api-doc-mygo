#!/usr/bin/env bash
# 设置页 native UI 实现验收脚本：另一个 AI 改完 dialogs.go 后直接跑这一个脚本。
# 用法：bash verify-settings.sh
# 任一步失败即退出（set -e），失败信息会精确列出还差哪些字段/哪些几何项。
set -euo pipefail

# Go 由 vfox 管理，非交互 shell 需显式加载；/tmp 仅 10MB tmpfs，必须重定向。
. ~/.vfox-env.sh
export TMPDIR=/home/zq-deepin/.cache/pwtmp
export GOTMPDIR="$TMPDIR"
mkdir -p "$TMPDIR"

# 本脚本位于 api-doc-mygo/doc/mygo版本ui优化/modules/01-设置页/，回到 api-doc-mygo 模块根目录。
cd "$(dirname "$0")/../../../.."
echo "== 工作目录: $(pwd) =="

echo "== [1/5] 编译 =="
GOWORK=off go build ./...

echo "== [2/5] 基础测试（不回归） =="
GOWORK=off go test ./... -count=1

echo "== [3/5] P0 字段契约（必现字段 + 删除项不复活） =="
GOWORK=off SETTINGS_SPEC_ENFORCE=1 go test . -run 'TestSettingsSpec$' -count=1

echo "== [4/5] P1 几何契约（导航/字号/两列/无溢出/双语） =="
GOWORK=off SETTINGS_GEOMETRY_ENFORCE=1 go test . -run 'TestSettingsGeometry$|TestSettingsGeometryCompact$|TestSettingsGeometryBilingual$' -count=1

echo "== [5/5] 像素基线 =="
if [ -f testdata/golden/settings-appearance-compact-light.png ]; then
  GOWORK=off SETTINGS_GOLDEN=1 go test . -run 'TestSettingsSectionGolden$' -count=1
else
  echo "SKIP: 像素基线尚未生成。确认上面全绿后运行："
  echo "  SETTINGS_GOLDEN_UPDATE=1 GOWORK=off go test . -run TestSettingsSectionGolden"
  echo "  生成后务必人工看过 testdata/golden/settings-*.png 再提交基线。"
fi

echo "== [汇总] 一键验收 =="
GOWORK=off SETTINGS_ACCEPT=1 go test . -run 'TestSettingsAcceptance$' -count=1 -v

echo "== 全部通过 =="
