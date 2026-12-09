#!/usr/bin/env bash
# The single local/CI gate. Keep this list in sync with AGENTS.md.
#
# Steps print their own elapsed time: the suite and the race pass are the two
# slow ones, and only a number stops the gate from quietly growing.
set -euo pipefail

cd "$(dirname "$0")/.."
export GOWORK=off

step() {
  local name=$1
  shift
  printf '==> %s\n' "$name"
  local start=${SECONDS}
  "$@"
  printf '    %ss\n' "$((SECONDS - start))"
}

step static bash scripts/static.sh
step build go build ./...
step vet go vet ./...

# E2E and TestGoldenScreens run inside this pass. There used to be a second,
# explicit pass over just those two, which re-ran the slowest tests for nothing.
# -count=1 matters: the screenshot baselines live in testdata, which the test
# cache does not hash, so a changed PNG would otherwise "pass" from cache.
# A rendering change needs UPDATE_GOLDEN=1 go test -run TestGoldenScreens
# ./internal/app, with the new PNGs reviewed.
step test go test -count=1 ./...

# -short skips the screenshot baselines: comparing 112 PNGs under the race
# detector costs minutes and says nothing about concurrency. SKIP_RACE=1 drops
# the pass for a quick local loop; CI keeps it.
if [ "${SKIP_RACE:-0}" = "1" ]; then
  echo "==> race (skipped: SKIP_RACE=1)"
else
  step race go test -race -short ./...
fi

step "mygo vet" go tool mygo vet .

echo "==> ok"
