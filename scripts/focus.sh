#!/usr/bin/env bash
# Runs the tests whose names match a pattern — the inner loop for a small change.
#
#   bash scripts/focus.sh CollectionMenu      # 集合菜单相关的用例
#   bash scripts/focus.sh 'Collection|Folder' # 多个主题
#   bash scripts/focus.sh -pkg ./internal/mcp Menu
#
# THIS IS NOT A COMPLETION CHECK. It runs a subset, so it cannot see:
#
#   - i18n 门禁：改一句 T("…") 的文案，英文表缺条目会让 static 组红
#     （实测：把 "集合菜单 " 改成 "集合操作菜单 "，TestEnglishTableHasNoStaleKeys 立刻失败）
#   - 截图基线：TestGoldenScreens 覆盖 welcome/overview/request/response/settings 等
#     多个屏幕 × 2 个尺寸
#   - 结构、行数、import 方向等 static 规则
#
# 提交前仍然必须跑 `bash scripts/check.sh`。这个脚本把"边改边试"从 ~46s 压到
# ~12s，是内循环，不是门禁。
#
# 为什么要有它而不是直接敲 go test -run：-run 只是正则，容易打错、容易忘加包
# 路径，而且没有任何东西提醒"这只是局部"。脚本把这三件事固定下来，并且每次
# 都把那行警告打出来。

set -euo pipefail

cd "$(dirname "$0")/.."
export GOWORK=off

pkg=./internal/app
if [ "${1:-}" = "-pkg" ]; then
  pkg=$2
  shift 2
fi

pattern=${1:-}
if [ -z "$pattern" ]; then
  echo "usage: bash scripts/focus.sh [-pkg ./internal/app] <test-name-pattern>" >&2
  echo "example: bash scripts/focus.sh CollectionMenu" >&2
  exit 2
fi

echo "==> focus: $pattern  ($pkg)"
echo "    只跑匹配的用例；i18n / 截图基线 / static 规则都没跑。"
echo "    提交前仍需：bash scripts/check.sh"
echo

log=.mygo/tmp/focus.log
mkdir -p .mygo/tmp

# One run: keep the full output on disk for a failure, show the per-test lines.
status=0
go test -run "$pattern" -v "$pkg" >"$log" 2>&1 || status=$?

grep -E '^\s*(=== RUN|--- (PASS|FAIL|SKIP)|ok|FAIL|PASS)' "$log" | sed 's/^/    /' || true

# "no tests to run" exits 0, which reads as a pass when the pattern was simply
# wrong. A typo'd module name must not look green.
ran=$(grep -cE '^\s*=== RUN' "$log" || true)
if [ "${ran:-0}" -eq 0 ] && [ "$status" -eq 0 ]; then
  echo
  echo "==> 没有用例匹配 \"$pattern\"：检查模式是否写错（可用 go test -list '^Test' $pkg 看名字）"
  rm -f "$log" 2>/dev/null || true
  exit 2
fi

if [ "$status" -ne 0 ]; then
  echo
  echo "==> 失败详情："
  grep -vE '^\s*(=== RUN|--- (PASS|SKIP)|PASS)' "$log" | tail -40
fi
rm -f "$log" 2>/dev/null || true

exit "$status"
