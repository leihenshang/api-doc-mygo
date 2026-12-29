#!/usr/bin/env bash
# Build the macOS app bundle (and dmg/pkg on a Mac when configured).
#
#   bash scripts/build-macos.sh                  # darwin/amd64, .app in build/darwin-amd64
#   bash scripts/build-macos.sh --arch universal # arm64 + amd64 in one app
#   bash scripts/build-macos.sh --dev            # dev channel, coexists with release
#   bash scripts/build-macos.sh --no-dmg         # skip the disk image on macOS
#   bash scripts/build-macos.sh --exe            # also copy a standalone executable to build/dist/
#   bash scripts/build-macos.sh --min-macos 12.0 # experimental: lower the minimum macOS version
#
# Runs on Linux/macOS/WSL. mygo's CLI writes the .app bundle; signing,
# notarization, dmg and pkg need macOS (off a Mac they are skipped with a
# note), and signing off a Mac needs macos.signCommand in mygo.json.
set -euo pipefail

cd "$(dirname "$0")/.."

ARCH=amd64
VERSION=""
DEV=0
WANT_DMG=1
WANT_EXE=0
MIN_MACOS=""

usage() {
  cat <<'EOF'
用法：bash scripts/build-macos.sh [选项]

  --arch amd64|arm64|universal   目标架构（默认 amd64；universal 同时含 arm64 与 amd64）
  --version X.Y.Z                覆盖 mygo.json 的版本
  --dev                          构建开发通道：独立包名/标识/配置目录，可与正式版共存
  --no-dmg                       不生成 macOS 磁盘镜像（dmg）
  --exe                          额外复制一份独立可执行文件到 build/dist/
  --min-macos X.Y                覆盖最低 macOS 版本（默认 13.0；低于 13 为非官方实验选项）
  -h, --help                     显示本帮助

产物：build/darwin-<arch>/api-doc-mygo.app（--dev 为 api-doc-mygo-dev.app）。
在 macOS 上按 mygo.json 的 macos 配置签名、公证并生成 dmg/pkg；非 macOS 只生成
未签名的 .app（dmg/pkg 跳过）。
EOF
}

while [[ $# -gt 0 ]]; do
  case "$1" in
    --arch)
      ARCH="${2:-}"
      [[ -n "$ARCH" ]] || { echo "--arch 需要 amd64、arm64 或 universal" >&2; exit 2; }
      shift 2
      ;;
    --version)
      VERSION="${2:-}"
      [[ -n "$VERSION" ]] || { echo "--version 需要版本号" >&2; exit 2; }
      shift 2
      ;;
    --dev) DEV=1; shift ;;
    --no-dmg) WANT_DMG=0; shift ;;
    --exe) WANT_EXE=1; shift ;;
    --min-macos)
      MIN_MACOS="${2:-}"
      [[ -n "$MIN_MACOS" ]] || { echo "--min-macos 需要版本号，例如 12.0" >&2; exit 2; }
      shift 2
      ;;
    -h|--help) usage; exit 0 ;;
    *) echo "未知参数：$1（-h 查看用法）" >&2; exit 2 ;;
  esac
done

case "$ARCH" in
  amd64|arm64|universal) ;;
  *) echo "--arch 只支持 amd64 / arm64 / universal，收到：$ARCH" >&2; exit 2 ;;
esac

if [[ -n "$MIN_MACOS" ]]; then
  [[ "$MIN_MACOS" =~ ^[0-9]+(\.[0-9]+){1,2}$ ]] || { echo "--min-macos 需要形如 12.0 的版本号，收到：$MIN_MACOS" >&2; exit 2; }
  if python3 - "$MIN_MACOS" <<'PY'
import sys
parts = [int(x) for x in sys.argv[1].split(".")]
while len(parts) < 3:
    parts.append(0)
raise SystemExit(0 if tuple(parts) < (13, 0, 0) else 1)
PY
  then
    echo "警告：Go 1.27 官方最低要求 macOS 13，--min-macos $MIN_MACOS 属非官方实验选项，可能无法在旧系统正常运行。"
  fi
fi

if ! command -v go >/dev/null 2>&1; then
  echo "找不到 go。请把 Go 1.27+ 的 bin 目录加进 PATH 后重试。" >&2
  exit 1
fi

OUT="build/darwin-$ARCH"
APP_NAME="api-doc-mygo"
CONFIG_BACKUP=""
restore_config() {
  if [[ -n "$CONFIG_BACKUP" && -f "$CONFIG_BACKUP" ]]; then
    cp "$CONFIG_BACKUP" mygo.json
    rm -f "$CONFIG_BACKUP"
  fi
}
trap restore_config EXIT INT TERM

BUILD_ROOT=""
if [[ "$DEV" == "1" ]]; then
  BUILD_ROOT="build/dev"
  OUT="$BUILD_ROOT/darwin-$ARCH"
  APP_NAME="api-doc-mygo-dev"
  CONFIG_BACKUP=$(mktemp)
  cp mygo.json "$CONFIG_BACKUP"
  python3 - "$VERSION" <<'PY'
import json, sys
path = "mygo.json"
with open(path, encoding="utf-8") as f:
    cfg = json.load(f)
cfg["name"] = "api-doc-mygo-dev"
cfg["identifier"] = "com.leihenshang.apidocmygo.dev"
if len(sys.argv) > 1 and sys.argv[1]:
    cfg["version"] = sys.argv[1]
with open(path, "w", encoding="utf-8") as f:
    json.dump(cfg, f, ensure_ascii=False, indent=2)
    f.write("\n")
PY
  echo "==> 开发通道配置：name=api-doc-mygo-dev，配置目录 ~/.config/api-doc-mygo-dev"
fi

args=(-platform "darwin/$ARCH")
if [[ -n "$BUILD_ROOT" ]]; then
  args+=(-o "$BUILD_ROOT")
fi
if [[ -n "$VERSION" ]]; then
  args+=(-version "$VERSION")
fi
if [[ "$WANT_DMG" -eq 0 ]]; then
  args+=(-skip-dmg)
fi

if [[ -n "$MIN_MACOS" ]]; then
  export MYGO_LDFLAGS="-macos=$MIN_MACOS${MYGO_LDFLAGS:+ $MYGO_LDFLAGS}"
fi

echo "==> go tool mygo build ${args[*]} ."
go tool mygo build "${args[@]}" .

APP="$OUT/$APP_NAME.app"
if [[ ! -d "$APP" ]]; then
  echo "构建结束但没有找到 $APP" >&2
  exit 1
fi

if [[ -n "$MIN_MACOS" ]]; then
  PLIST="$APP/Contents/Info.plist"
  python3 - "$PLIST" "$MIN_MACOS" <<'PY'
import re, sys
path, ver = sys.argv[1], sys.argv[2]
with open(path, encoding="utf-8") as f:
    s = f.read()
s, n = re.subn(
    r"(<key>LSMinimumSystemVersion</key>\s*<string>)[^<]*(</string>)",
    lambda m: m.group(1) + ver + m.group(2),
    s,
    count=1,
)
if n != 1:
    raise SystemExit("Info.plist has no LSMinimumSystemVersion")
with open(path, "w", encoding="utf-8") as f:
    f.write(s)
PY
  echo "==> 最低 macOS 版本：$MIN_MACOS"
fi

BIN="$APP/Contents/MacOS/$APP_NAME"
echo "==> $APP ($(du -sh "$APP" | cut -f1))"
if [[ -f "$BIN" ]]; then
  command -v file >/dev/null 2>&1 && file "$BIN"
fi

if [[ -z "$VERSION" ]]; then
  VERSION=$(sed -n 's/.*"version"[[:space:]]*:[[:space:]]*"\([^"]*\)".*/\1/p' mygo.json | head -n 1)
fi
VERSION=${VERSION:-0.0.0}
DIST="build/dist"
mkdir -p "$DIST"

if [[ "$WANT_EXE" -eq 1 ]]; then
  STANDALONE="$DIST/$APP_NAME-$VERSION-darwin-$ARCH"
  cp -f "$BIN" "$STANDALONE"
  chmod +x "$STANDALONE"
  echo "==> $STANDALONE ($(du -h "$STANDALONE" | cut -f1))"
  command -v file >/dev/null 2>&1 && file "$STANDALONE"
fi

# 在 macOS 上 mygo 会生成 dmg/pkg；复制到 build/dist 供发布使用，非 macOS 没有这些产物。
shopt -s nullglob
found=0
for f in "$OUT"/*.dmg "$OUT"/*.pkg; do
  [[ -e "$f" ]] || continue
  cp -f "$f" "$DIST/"
  echo "==> $DIST/$(basename "$f")"
  found=1
done
shopt -u nullglob

if [[ "$found" -eq 0 ]]; then
  if [[ "$(uname -s)" == "Darwin" ]]; then
    echo "提示：本次没有生成 dmg/pkg（--no-dmg 或 mygo.json 未配置 macos.formats）。"
  else
    echo "提示：非 macOS 环境只生成 .app；签名、公证、dmg 与 pkg 需在 macOS 上构建（或配置 macos.signCommand）。"
  fi
fi
