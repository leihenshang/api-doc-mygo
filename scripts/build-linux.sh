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

usage() {
  cat <<'EOF'
用法：bash scripts/build-linux.sh [选项]

  --arch amd64|arm64   目标架构（默认 amd64）
  --version X.Y.Z      覆盖 mygo.json 的版本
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
args=(-platform "linux/$ARCH")
if [[ -n "$VERSION" ]]; then
  args+=(-version "$VERSION")
fi

echo "==> go tool mygo build ${args[*]} ."
go tool mygo build "${args[@]}" .

OUT="build/linux-$ARCH"
EXE="$OUT/api-doc-mygo"
if [[ ! -f "$EXE" ]]; then
  # Newer MyGo versions may put the executable directly under build/dist.
  EXE=$(find "$OUT" build/dist -maxdepth 2 -type f -name api-doc-mygo 2>/dev/null | head -n 1 || true)
fi
if [[ -z "${EXE:-}" || ! -f "$EXE" ]]; then
  echo "构建结束但没有找到 Linux 可执行文件" >&2
  exit 1
fi

echo "==> $EXE ($(du -h "$EXE" | cut -f1))"
command -v file >/dev/null 2>&1 && file "$EXE"
echo "==> 安装包/压缩包："
find build/linux-$ARCH -maxdepth 1 -type f \( -name '*.tar.gz' -o -name '*.deb' -o -name '*.rpm' -o -name 'PKGBUILD' \) -print 2>/dev/null || true
