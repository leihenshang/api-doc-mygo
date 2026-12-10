#!/usr/bin/env bash
# Builds and vets the module for every supported platform.
#
# Why this is separate from check.sh's build step: the local build only proves
# the host compiles the code. A file with a `//go:build windows` tag and no
# counterpart, a syscall behind a build tag, or a `path/filepath` misuse on a
# platform the developer does not use is invisible until CI or a user reports
# it. This is the cheap net: compile + vet for each GOOS/GOARCH pair.
#
# CGO_ENABLED=0 throughout, which is what the project targets: the sqlite driver
# is pure Go (modernc.org/sqlite), so a cgo-free build is the shipping build and
# the one worth checking.
#
# Tests are NOT run here — they cannot be: a binary built for darwin does not
# run on Windows. Platform-dependent *test* behaviour is handled at the
# assertion instead (runtime.GOOS guards, per-OS tolerances); see AGENTS.md.
#
# Usage:
#   bash scripts/crossbuild.sh              # all supported platforms
#   bash scripts/crossbuild.sh linux        # one GOOS
#   CROSS_PLATFORMS="linux/amd64" bash scripts/crossbuild.sh

set -euo pipefail

cd "$(dirname "$0")/.."
export GOWORK=off

# The platforms the client ships to. Keep in sync with the packaging scripts.
default_platforms="linux/amd64 darwin/arm64 darwin/amd64 windows/amd64"

platforms="${CROSS_PLATFORMS:-$default_platforms}"
if [ "$#" -gt 0 ]; then
  # A bare GOOS selects its default architecture.
  case "$1" in
  linux) platforms="linux/amd64" ;;
  darwin) platforms="darwin/arm64 darwin/amd64" ;;
  windows) platforms="windows/amd64" ;;
  */*) platforms="$1" ;;
  *)
    echo "unknown platform: $1 (use linux, darwin, windows, or GOOS/GOARCH)" >&2
    exit 2
    ;;
  esac
fi

log_dir=.mygo/tmp
mkdir -p "$log_dir"

fail=0
for p in $platforms; do
  goos=${p%/*}
  goarch=${p#*/}
  [ "$goos" = "$p" ] && goarch=amd64
  printf '==> %s/%s\n' "$goos" "$goarch"
  log="$log_dir/cross-$goos-$goarch.log"
  if GOOS=$goos GOARCH=$goarch CGO_ENABLED=0 go build ./... >"$log" 2>&1 &&
    GOOS=$goos GOARCH=$goarch CGO_ENABLED=0 go vet ./... >>"$log" 2>&1; then
    printf '    build + vet ok\n'
  else
    fail=1
    printf '    FAILED\n'
    tail -30 "$log"
  fi
  rm -f "$log" 2>/dev/null || true
done

if [ "$fail" -ne 0 ]; then
  echo "cross-build failed: fix the platform-specific code above" >&2
  exit 1
fi
echo "==> cross-build ok"
