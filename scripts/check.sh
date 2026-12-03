#!/usr/bin/env bash
# The single local/CI gate. Keep this list in sync with AGENTS.md.
set -euo pipefail

cd "$(dirname "$0")/.."
export GOWORK=off

echo "==> gofmt"
test -z "$(gofmt -l .)"
echo "==> build"
go build ./...
echo "==> vet"
go vet ./...
echo "==> test"
go test ./...
echo "==> race"
go test -race ./...
echo "==> mygo vet"
go tool mygo vet .
echo "==> ok"
