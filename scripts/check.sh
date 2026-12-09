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

# The suite, cacheable: the test cache is keyed by source, so a repeat run over
# unchanged code is nearly free.
step test go test ./...

# ...except the screenshot baselines, which read PNGs from testdata — a path the
# test cache does not hash. They always run, or a changed baseline would "pass"
# from cache. E2E sits in the pass above; a rendering change needs
# UPDATE_GOLDEN=1 go test -run TestGoldenScreens ./internal/app, with the new
# PNGs reviewed before committing.
step golden go test -count=1 -run TestGoldenScreens ./internal/app

# scripts/race.sh shards internal/app, whose 520 tests dominate the pass, and
# -short skips the screenshot baselines: comparing 112 PNGs under the detector
# says nothing about concurrency. SKIP_RACE=1 drops the pass for a quick local
# loop; CI keeps it. RACE_SHARDS=1 falls back to one plain run.
if [ "${SKIP_RACE:-0}" = "1" ]; then
  echo "==> race (skipped: SKIP_RACE=1)"
else
  step race bash scripts/race.sh
fi

step "mygo vet" go tool mygo vet .

echo "==> ok"
