#!/usr/bin/env bash
# The whole module's tests, with the one big package sharded.
#
#   bash scripts/test-all.sh              # everything
#   bash scripts/test-all.sh -race        # extra go test flags are passed through
#
# `go test ./...` runs each package's tests serially, so internal/app — 520+
# tests that each build a whole application — is a single ~35s block while the
# other cores idle, and the rest of the module waits behind it. This runs
# internal/app through shard-test.sh (contiguous blocks, in parallel) while the
# remaining packages go in the background, so the wall clock is roughly
# max(big package / shards, everything else).
#
# Test names, not packages, are the unit of the split: a second package cannot
# be produced for the same directory, so the only way to parallelise internal/app
# is to give each shard a -run list.
#
# The cache still applies. Each shard is an ordinary `go test -run`, so a repeat
# run over an unchanged tree returns from the test cache; nothing here passes
# -count=1.

set -euo pipefail

cd "$(dirname "$0")/.."
export GOWORK=off

big=./internal/app
log_dir=.mygo/tmp
mkdir -p "$log_dir"

# The other packages run alongside the sharded big one: together they take a few
# seconds, and making them wait would waste the whole point of splitting.
others_log="$log_dir/test-others.log"
other_pkgs=()
while IFS= read -r p; do
  [ -n "$p" ] && other_pkgs+=("$p")
done <<<"$(go list ./... | grep -v "^api-doc-mygo/internal/app$")"

go test "$@" "${other_pkgs[@]}" >"$others_log" 2>&1 &
others_pid=$!

big_log="$log_dir/test-big.log"
big_status=0
bash scripts/shard-test.sh "$@" -- "$big" >"$big_log" 2>&1 || big_status=$?

others_status=0
wait "$others_pid" || others_status=$?

failed=0
if [ "$big_status" -ne 0 ]; then
  failed=1
  echo "internal/app tests failed:"
  cat "$big_log"
fi
if [ "$others_status" -ne 0 ]; then
  failed=1
  echo "the other packages' tests failed:"
  cat "$others_log"
fi
rm -f "$big_log" "$others_log" 2>/dev/null || true

if [ "$failed" -ne 0 ]; then
  exit 1
fi
echo "==> all tests passed (internal/app sharded, the rest in parallel)"
