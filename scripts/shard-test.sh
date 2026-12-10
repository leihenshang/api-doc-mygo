#!/usr/bin/env bash
# Runs one package's tests as independent shards, in parallel.
#
#   bash scripts/shard-test.sh [flags...] -- <package>
#
# Why: `go test` runs a package's tests one at a time, so internal/app — 520+
# top-level tests, 25k lines, most of them building a whole application — is a
# single ~35s wall-clock block while the other cores idle. Splitting the test
# names into contiguous blocks and running them concurrently is the only way to
# use the machine, because the package cannot be split into separate binaries.
#
# Flags before `--` are passed to `go test` (`-race`, `-short`, `-cover`…);
# `-run` is set here and must not be given. Everything after `--` is the
# package pattern, default ./internal/app.
#
# Contiguous blocks, not a round robin: the order inside a block is the order
# the package declares, so a test that relies on state an earlier test left
# keeps working, and the split cannot reorder anything by accident.
#
# The shard count defaults to the core count, capped at SHARD_MAX (4). More
# shards than cores only add process startup: on Windows a 64 MB test binary
# takes ~3s just to load, so 16 shards would cost more in startup than they win.
#
# The test list itself is cached by the package's source hash: `-list` has to
# build and run the binary every time (~4s), which would eat the win on repeat
# runs. An edit refreshes it.

set -euo pipefail

cd "$(dirname "$0")/.."
export GOWORK=off

goflags=()
while [ "$#" -gt 0 ]; do
  case "$1" in
  --)
    shift
    break
    ;;
  -run | -run=*)
    echo "shard-test: -run is set by this script, remove it from the flags" >&2
    exit 2
    ;;
  *)
    goflags+=("$1")
    shift
    ;;
  esac
done

pkg=${1:-./internal/app}

log_dir=.mygo/tmp
mkdir -p "$log_dir" .mygo/gate

shards=${SHARD_COUNT:-$(nproc 2>/dev/null || echo 4)}
shard_max=${SHARD_MAX:-4}
[ "$shards" -gt "$shard_max" ] && shards=$shard_max
[ "$shards" -lt 2 ] && exec go test "${goflags[@]}" "$pkg"

# The list cache is keyed by the package's own files, the same way the group
# stamps are keyed. A missing or failing -list falls back to the plain run.
pkg_dir=${pkg#./}
list_cache=".mygo/gate/shard-tests-$(printf '%s' "$pkg_dir" | tr '/.' '__')"
pkg_hash="$(git ls-files -co --exclude-standard -- "$pkg_dir/*.go" |
  git hash-object --stdin-paths 2>/dev/null | sort | sha1sum | cut -d' ' -f1)"

list_from_cache=0
if [ -f "$list_cache" ] && [ "$(head -1 "$list_cache")" = "$pkg_hash" ]; then
  test_list="$(tail -n +2 "$list_cache")"
  list_from_cache=1
else
  test_list="$(go test "${goflags[@]}" -list '^Test' "$pkg" 2>/dev/null)"
fi

tests=()
while IFS= read -r line; do
  case "$line" in Test*) tests+=("$line") ;; esac
done <<<"$test_list"
count=${#tests[@]}

# Too few tests to be worth the bookkeeping: the plain run does the same work.
if [ "$count" -lt $((shards * 8)) ]; then
  exec go test "${goflags[@]}" "$pkg"
fi

# Only write the list cache after a successful -list: a build failure would
# otherwise be remembered as "this package has no tests".
if [ "$list_from_cache" -eq 0 ] && [ "$count" -gt 0 ]; then
  printf '%s\n%s\n' "$pkg_hash" "$test_list" >"$list_cache" 2>/dev/null || true
fi

size=$(( (count + shards - 1) / shards ))
pids=()
logs=()
ranges=()
for ((s = 0; s < shards; s++)); do
  start=$((s * size))
  end=$((start + size))
  [ "$end" -gt "$count" ] && end=$count
  [ "$start" -ge "$count" ] && break
  re=""
  for ((i = start; i < end; i++)); do
    [ -n "$re" ] && re="$re|"
    re="$re^${tests[$i]}$"
  done
  log="$log_dir/shard-$s.log"
  logs+=("$log")
  ranges+=("$((start + 1))-$end")
  ( go test "${goflags[@]}" -run "^($re)\$" "$pkg" >"$log" 2>&1 ) &
  pids+=($!)
done

failed=0
for i in "${!pids[@]}"; do
  status=0
  wait "${pids[$i]}" || status=$?
  if [ "$status" -ne 0 ]; then
    failed=1
    echo "shard $i (tests ${ranges[$i]}) failed:"
    tail -60 "${logs[$i]}"
  fi
  rm -f "${logs[$i]}" 2>/dev/null || true
done

if [ "$failed" -ne 0 ]; then
  exit 1
fi
printf 'ok  %s\t(%d tests in %d shards)\n' "$pkg" "$count" "$shards"
