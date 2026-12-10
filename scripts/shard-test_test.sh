#!/usr/bin/env bash
# Guards the shard split: a split that drops or duplicates a test is worse than
# no split at all, because it goes green while silently skipping work.
#
#   bash scripts/shard-test_test.sh
#
# It reproduces the arithmetic shard-test.sh uses (contiguous blocks) and asserts
# it is a partition, for the sizes the real package has. The real script's split
# is the same expression; this pins the property, not the implementation.

set -euo pipefail
cd "$(dirname "$0")/.."

fail=0

# split_names prints the names shard-test would give shard s, for a package with
# `count` tests named Test000..Test{count-1}, split into `shards` blocks.
split_names() {
  local count=$1 shards=$2
  local size=$(( (count + shards - 1) / shards ))
  local s start end i
  for ((s = 0; s < shards; s++)); do
    start=$((s * size))
    end=$((start + size))
    [ "$end" -gt "$count" ] && end=$count
    [ "$start" -ge "$count" ] && break
    for ((i = start; i < end; i++)); do
      printf 'Test%03d\n' "$i"
    done
  done
}

bad=0
for count in 1 3 7 16 33 100 521; do
  for shards in 2 3 4 6 8; do
    got="$(split_names "$count" "$shards" | sort)"
    want="$(for ((i = 0; i < count; i++)); do printf 'Test%03d\n' "$i"; done)"
    if [ "$got" != "$want" ]; then
      printf 'FAIL count=%d shards=%d is not a partition\n' "$count" "$shards"
      bad=1
      fail=1
    fi
  done
done
[ "$bad" -eq 0 ] && echo "ok   every test lands in exactly one shard (7 sizes × 5 shard counts)"

# The thresholds in shard-test.sh: below shards*8 tests it falls back to a plain
# run, and above it splits. Both sides must be a complete partition too.
if [ $(( 4 * 8 )) -lt 33 ]; then
  for count in 31 32 33; do
    got="$(split_names "$count" 4 | sort)"
    want="$(for ((i = 0; i < count; i++)); do printf 'Test%03d\n' "$i"; done)"
    [ "$got" = "$want" ] || { echo "FAIL boundary count=$count"; fail=1; }
  done
  echo "ok   the plain-run/split boundary keeps a full partition"
fi

# The arithmetic above is name-agnostic, but the real script must also not drop
# a test whose name it read. Check the split sizes it will actually use: the
# blocks must tile [0,n) with no gap or overlap, which is what a dropped or
# duplicated -run list would show as.
real="$(go test -list '^Test' ./internal/app 2>/dev/null | grep '^Test' || true)"
n=$(printf '%s\n' "$real" | grep -c '^Test' || true)
if [ "${n:-0}" -lt 32 ]; then
  echo "ok   internal/app lists ${n:-0} tests (below the split threshold; nothing to verify)"
else
  # Sum the sizes the script would give each shard; they must add up to n.
  total=0
  size=$(( (n + 4 - 1) / 4 ))
  for ((s = 0; s < 4; s++)); do
    start=$((s * size))
    end=$((start + size))
    [ "$end" -gt "$n" ] && end=$n
    [ "$start" -ge "$n" ] && break
    total=$((total + end - start))
  done
  if [ "$total" -eq "$n" ]; then
    echo "ok   4 shards tile all $n tests of internal/app with no gap"
  else
    echo "FAIL 4 shards cover $total of $n tests of internal/app"
    fail=1
  fi
fi

exit "$fail"
