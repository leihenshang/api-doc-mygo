#!/usr/bin/env bash
# Build the Linux executable, tarball, deb, rpm and PKGBUILD.
#
#   bash scripts/build-linux.sh                 # linux/amd64
#   bash scripts/build-linux.sh --arch arm64
#   bash scripts/build-linux.sh --version 0.2.0
set -euo pipefail

cd "$(dirname "$0")/.."

ARCH=amd64
VERSION=""
DEV=0

usage() {
  cat <<'EOF'
用法：bash scripts/build-linux.sh [选项]

  --arch amd64|arm64   目标架构（默认 amd64）
  --version X.Y.Z      覆盖 mygo.json 的版本
  --dev                构建开发通道：独立包名/标识/配置目录/端口，可与正式版共存
  -h, --help           显示本帮助
EOF
}

while [[ $# -gt 0 ]]; do
  case "$1" in
    --arch)
      ARCH="${2:-}"
      [[ -n "$ARCH" ]] || { echo "--arch 需要 amd64 或 arm64" >&2; exit 2; }
      shift 2
      ;;
    --version)
      VERSION="${2:-}"
      [[ -n "$VERSION" ]] || { echo "--version 需要版本号" >&2; exit 2; }
      shift 2
      ;;
    --dev) DEV=1; shift ;;
    -h|--help) usage; exit 0 ;;
    *) echo "未知参数：$1（-h 查看用法）" >&2; exit 2 ;;
  esac
done

case "$ARCH" in
  amd64|arm64) ;;
  *) echo "--arch 只支持 amd64 / arm64，收到：$ARCH" >&2; exit 2 ;;
esac

if ! command -v go >/dev/null 2>&1; then
  echo "找不到 go。请把 Go 1.27+ 的 bin 目录加进 PATH 后重试。" >&2
  exit 1
fi

export GOWORK=off
OUT="build/linux-$ARCH"
BIN="api-doc-mygo"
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
  OUT="$BUILD_ROOT/linux-$ARCH"
  BIN="api-doc-mygo-dev"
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

args=(-platform "linux/$ARCH")
if [[ -n "$BUILD_ROOT" ]]; then
  args+=(-o "$BUILD_ROOT")
fi
if [[ -n "$VERSION" ]]; then
  args+=(-version "$VERSION")
fi

echo "==> go tool mygo build ${args[*]} ."
go tool mygo build "${args[@]}" .

EXE="$OUT/$BIN"
if [[ ! -f "$EXE" ]]; then
  # Newer MyGo versions may put the executable directly under build/dist.
  EXE=$(find "$OUT" build/dist -maxdepth 2 -type f -name "$BIN" 2>/dev/null | head -n 1 || true)
fi
if [[ -z "${EXE:-}" || ! -f "$EXE" ]]; then
  echo "构建结束但没有找到 Linux 可执行文件" >&2
  exit 1
fi

echo "==> $EXE ($(du -h "$EXE" | cut -f1))"
command -v file >/dev/null 2>&1 && file "$EXE"
echo "==> 安装包/压缩包："
find "$OUT" -maxdepth 1 -type f \( -name '*.tar.gz' -o -name '*.deb' -o -name '*.rpm' -o -name 'PKGBUILD' \) -print 2>/dev/null || true
