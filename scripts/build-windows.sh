#!/usr/bin/env bash
# Build the Windows executable (and installer when NSIS is available).
#
#   bash scripts/build-windows.sh                 # windows/amd64, zip in build/dist
#   bash scripts/build-windows.sh --arch arm64
#   bash scripts/build-windows.sh --no-installer  # skip NSIS even if installed
#   bash scripts/build-windows.sh --no-zip
#
# Runs on Linux/macOS/WSL. mygo's CLI writes the icon, manifest and version
# resources into the .exe; on Windows installers are built with NSIS
# (makensis), which this script only uses when it is in PATH.
set -euo pipefail

cd "$(dirname "$0")/.."

ARCH=amd64
VERSION=""
WANT_INSTALLER=1
WANT_ZIP=1

usage() {
  cat <<'EOF'
用法：bash scripts/build-windows.sh [选项]

  --arch amd64|arm64   目标架构（默认 amd64）
  --version X.Y.Z      覆盖 mygo.json 的版本
  --no-installer       不生成 Windows 安装包（不调用 NSIS）
  --no-zip             只构建，不打包 zip
  -h, --help           显示本帮助

产物：build/windows-<arch>/api-doc-mygo.exe，zip 在 build/dist/。
装了 NSIS（makensis）时额外生成 *setup*.exe 与 install.ps1。
EOF
}

hash_file() {
  if command -v sha256sum >/dev/null 2>&1; then
    sha256sum "$1"
  else
    shasum -a 256 "$1"
  fi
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
    --no-installer) WANT_INSTALLER=0; shift ;;
    --no-zip) WANT_ZIP=0; shift ;;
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

# This module is standalone; the parent go.work must not pull in the other
# api-doc-go modules (their platforms differ).
export GOWORK=off

args=(-platform "windows/$ARCH")
if [[ -n "$VERSION" ]]; then
  args+=(-version "$VERSION")
fi
if [[ "$WANT_INSTALLER" -eq 0 ]]; then
  args+=(-skip-installer)
elif ! command -v makensis >/dev/null 2>&1; then
  echo "提示：未安装 NSIS（makensis），本次只生成 exe；需要安装包请先安装 nsis。"
  args+=(-skip-installer)
fi

echo "==> go tool mygo build ${args[*]} ."
go tool mygo build "${args[@]}" .

OUT="build/windows-$ARCH"
EXE="$OUT/api-doc-mygo.exe"
if [[ ! -f "$EXE" ]]; then
  echo "构建结束但没有找到 $EXE" >&2
  exit 1
fi

if [[ -z "$VERSION" ]]; then
  VERSION=$(sed -n 's/.*"version"[[:space:]]*:[[:space:]]*"\([^"]*\)".*/\1/p' mygo.json | head -n 1)
fi
VERSION=${VERSION:-0.0.0}
DIST="build/dist"
mkdir -p "$DIST"

# mygo names the installer *-setup-<version>-<arch>.exe; copy it next to the
# zip when the build produced one.
shopt -s nullglob
for f in "$OUT"/*setup*.exe "$OUT"/install.ps1; do
  [[ -e "$f" ]] || continue
  cp -f "$f" "$DIST/"
  echo "==> $DIST/$(basename "$f")"
done
shopt -u nullglob

if [[ "$WANT_ZIP" -eq 1 ]]; then
  ZIP="$DIST/api-doc-mygo-$VERSION-windows-$ARCH.zip"
  rm -f "$ZIP"
  ZIP_ABS="$(pwd)/$ZIP"
  (cd "$OUT" && zip -q -r "$ZIP_ABS" .)
  echo "==> $ZIP"
fi

(
  cd "$DIST"
  hash_file "../windows-$ARCH/api-doc-mygo.exe"
  for f in *setup*.exe; do
    [[ -e "$f" ]] || continue
    hash_file "$f"
  done
) | sed 's/^/    /'

echo
echo "完成：$EXE ($(du -h "$EXE" | cut -f1))"
command -v file >/dev/null 2>&1 && file "$EXE"
