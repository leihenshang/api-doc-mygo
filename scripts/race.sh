#!/usr/bin/env bash
# Race pass for the whole module, with the one big package sharded.
#
# `go test -race` runs a package's tests one at a time, so internal/app — 520+
# tests, most of them building a whole app — takes ~36s on its own while eleven
# cores sit idle. Splitting that package's test names into a few groups and
# running them concurrently cuts the pass to ~20s. The list comes from the
# package itself, so a test that is added or renamed is picked up automatically.
#
# Each shard is an ordinary `go test -run`, which keeps the test cache working:
# a repeat run over unchanged code returns in seconds instead of re-executing
# everything. Nothing here passes -count=1.
#
# RACE_SHARDS=1 disables the sharding and runs the plain `go test -race ./...`.
set -euo pipefail

cd "$(dirname "$0")/.."
export GOWORK=off

# -race needs cgo and a C compiler. Without one, `go test -race` fails on the
# tool chain rather than on the code — a red gate that says nothing about the
# change. Report it and pass, the way SKIP_RACE=1 does: the Go group keeps its
# stamp unwritten (check.sh only stamps a fully green run), so CI, which has a
# compiler, still runs the pass.
# Exit 78 (EX_CONFIG) means "not run", which check.sh distinguishes from pass so
# it does not stamp the Go group as fully checked.
if [ -z "${CGO_ENABLED:-}" ] || [ "${CGO_ENABLED}" = "0" ]; then
  if ! { command -v gcc || command -v cc || command -v clang; } >/dev/null 2>&1; then
    echo "race: no C compiler (gcc/cc/clang), skipping the race pass"
    echo "      install one, or leave this to CI where -race runs"
    exit 78
  fi
fi

big=./internal/app
shards=${RACE_SHARDS:-6}
if nproc >/dev/null 2>&1; then
  [ "$shards" -gt "$(nproc)" ] && shards=$(nproc)
fi
if [ "$shards" -lt 2 ]; then
  exec go test -race -short ./...
fi

# Every other package runs while the big one is being split: they are small
# (~7s together) and independent, so they cost nothing on top.
# Logs live in the workspace, not $TMPDIR: a sandbox or delete policy can refuse
# a path outside the tree, and `rm` returning non-zero under `set -e` would kill
# the pass instead of reporting it. Cleanup is best-effort.
log_dir=.mygo/tmp
mkdir -p "$log_dir"
others_log="$log_dir/race-others.log"
trap 'rm -f "$others_log" "$log_dir"/race-shard-*.log 2>/dev/null || true' EXIT

other_list="$(go list ./... | grep -v "^api-doc-mygo/internal/app$")"
other_pkgs=()
while IFS= read -r p; do
  [ -n "$p" ] && other_pkgs+=("$p")
done <<<"$other_list"
go test -race -short "${other_pkgs[@]}" >"$others_log" 2>&1 &
others_pid=$!

# The test list is the one part of this pass that cannot be cached by go test:
# -list builds the binary and runs it with -test.list every time (~4s here).
# Key it by the package's own sources instead, so an edit refreshes it and a
# repeat run over the same tree does not pay for it.
app_hash="$(git ls-files -co --exclude-standard -- 'internal/app/*.go' |
  git hash-object --stdin-paths 2>/dev/null | sort | sha1sum | cut -d' ' -f1)"
list_cache=.mygo/gate/race-tests
mkdir -p .mygo/gate
if [ -f "$list_cache" ] && [ "$(head -1 "$list_cache")" = "$app_hash" ]; then
  test_list="$(tail -n +2 "$list_cache")"
else
  test_list="$(go test -race -short -list '^Test' "$big" 2>/dev/null)"
  if [ -n "$test_list" ]; then
    printf '%s\n%s\n' "$app_hash" "$test_list" >"$list_cache"
  fi
fi

tests=()
while IFS= read -r line; do
  case "$line" in Test*) tests+=("$line") ;; esac
done <<<"$test_list"
count=${#tests[@]}
if [ "$count" -lt $((shards * 4)) ]; then
  # Too few tests to be worth the bookkeeping; the plain run is the same thing.
  wait "$others_pid"
  exec go test -race -short "$big"
fi

# Contiguous blocks, not a deal: the order inside a block stays the order the
# package declares, so a test that depends on an earlier one keeps working and
# the split cannot reorder anything by accident.
size=$(( (count + shards - 1) / shards ))
pids=()
logs=()
names=()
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
  log="$log_dir/race-shard-$s.log"
  logs+=("$log")
  names+=("$((start + 1))-$end")
  ( go test -race -short -run "^($re)$" "$big" >"$log" 2>&1 ) &
  pids+=($!)
done

failed=0
for i in "${!pids[@]}"; do
  if ! wait "${pids[$i]}"; then
    failed=1
    echo "race shard $i (tests ${names[$i]}) failed:"
    tail -40 "${logs[$i]}"
  fi
  rm -f "${logs[$i]}" 2>/dev/null || true
done

if ! wait "$others_pid"; then
  failed=1
  echo "race pass for the other packages failed:"
  tail -40 "$others_log"
fi

if [ "$failed" -ne 0 ]; then
  exit 1
fi
echo "ok  	api-doc-mygo/internal/app	($count tests in $shards shards)"
