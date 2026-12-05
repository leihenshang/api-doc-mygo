#!/usr/bin/env bash
# The single local/CI gate. Keep this list in sync with AGENTS.md.
set -euo pipefail

cd "$(dirname "$0")/.."
export GOWORK=off

echo "==> static"
bash scripts/static.sh
echo "==> build"
go build ./...
echo "==> vet"
go vet ./...
echo "==> test"
go test ./...
echo "==> e2e"
# Scenario tests and the screenshot baselines. A rendering change needs
# UPDATE_GOLDEN=1 go test -run TestGoldenScreens, with the new PNGs reviewed.
go test -run 'TestE2E|TestGoldenScreens' -count=1 ./internal/app
echo "==> race"
go test -race ./...
echo "==> mygo vet"
go tool mygo vet .
echo "==> ok"
