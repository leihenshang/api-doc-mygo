#!/usr/bin/env bash
# 设置页 native UI 实现验收脚本：另一个 AI 改完 dialogs.go 后直接跑这一个脚本。
# 用法：bash verify-settings.sh
# 任一步失败即退出（set -e），失败信息会精确列出还差哪些字段/哪些几何项。
set -euo pipefail

# Go 由 vfox 管理，非交互 shell 需显式加载；/tmp 仅 10MB tmpfs，必须重定向。
if [ -f "$HOME/.vfox-env.sh" ]; then . "$HOME/.vfox-env.sh"; fi
export TMPDIR=/home/zq-deepin/.cache/pwtmp
export GOTMPDIR="$TMPDIR"
mkdir -p "$TMPDIR"

# 本脚本位于 api-doc-mygo/doc/mygo版本ui优化/modules/01-设置页/，回到 api-doc-mygo 模块根目录。
cd "$(dirname "$0")/../../../.."
echo "== 工作目录: $(pwd) =="

echo "== [1/6] 编译 =="
GOWORK=off go build ./...

echo "== [2/6] 基础测试（不回归） =="
# -short 跳过 TestGoldenScreens 的整屏像素比对（golden 单独在 [6/6] 处理），
# 其余所有逻辑测试照常运行。测试都在 internal/app：按领域拆包后根目录只剩
# main.go，`go test .` 会变成 no-op，门禁要求显式写包路径。
GOWORK=off go test -short ./... -count=1

echo "== [3/6] P0 字段契约（必现字段 + 删除项不复活） =="
GOWORK=off SETTINGS_SPEC_ENFORCE=1 go test ./internal/app -run 'TestSettingsSpec$' -count=1

echo "== [4/6] P1 几何契约（导航/字号/两列/无溢出/双语） =="
GOWORK=off SETTINGS_GEOMETRY_ENFORCE=1 go test ./internal/app -run 'TestSettingsGeometry$|TestSettingsGeometryCompact$|TestSettingsGeometryBilingual$|TestSettingsGeometrySmallScreen$' -count=1

echo "== [5/6] P3 视觉契约（分组底色/控件白底/换行/选中态/等高布局） =="
GOWORK=off SETTINGS_VISUAL_ENFORCE=1 go test ./internal/app -run 'TestSettingsVisual$' -count=1

echo "== [6/6] 像素基线 =="
if [ -f testdata/golden/settings-appearance-compact-light.png ]; then
  GOWORK=off SETTINGS_GOLDEN=1 go test ./internal/app -run 'TestSettingsSectionGolden$' -count=1
else
  echo "SKIP: 分区像素基线尚未生成。确认上面全绿后运行："
  echo "  SETTINGS_GOLDEN_UPDATE=1 GOWORK=off go test ./internal/app -run TestSettingsSectionGolden"
  echo "  生成后务必人工看过 testdata/golden/settings-*.png 再提交基线。"
fi
echo "提示：分区基线 settings-{appearance,network,local,about}-{compact,wide}-{light,dark}.png"
echo "      已按当前四分区布局生成；设置窗不再有「同步」页（同步属于每个集合）。"
echo "      改界面后先人工核对新图，再执行 UPDATE_GOLDEN=1 GOWORK=off go test ./internal/app -run TestGoldenScreens。"

echo "== [汇总] 一键验收 =="
GOWORK=off SETTINGS_ACCEPT=1 go test ./internal/app -run 'TestSettingsAcceptance$' -count=1 -v

echo "== [7/7] 控件高度一致性（输入框/下拉/按钮同高 + 文字居中） =="
GOWORK=off CTRLUI_GEOM_ENFORCE=1 go test ./internal/app -run '^TestControlHeights$' -count=1

echo "== 全部通过 =="
