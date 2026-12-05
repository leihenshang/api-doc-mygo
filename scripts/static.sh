#!/usr/bin/env bash
# Static gates that are cheap enough to run on every change: formatting, banned
# markers, and documentation/task-list consistency. check.sh calls this file.
set -euo pipefail

cd "$(dirname "$0")/.."
export GOWORK=off

echo "==> gofmt"
unformatted="$(gofmt -l . | grep -v '^\.mygo/' || true)"
if [ -n "$unformatted" ]; then
  echo "gofmt needs to run on:"
  echo "$unformatted"
  exit 1
fi

echo "==> leftover markers"
# TODO/FIXME/XXX in shipped code mean an unfinished slice slipped through. Test
# files may mention them, and .mygo is a build cache.
if matches="$(grep -rnE '(TODO|FIXME|XXX)(\(|:| )' --include='*.go' --exclude='*_test.go' --exclude-dir='.mygo' .)"; then
  echo "unfinished markers in code:"
  echo "$matches"
  exit 1
fi

echo "==> i18n keys"
# Every T("…") needs an English entry and every entry must still be used; a
# missing one shows Chinese in the English interface, a stale one hides a rename.
go test -run 'TestNoMissingEnglishEntries|TestEnglishTableHasNoStaleKeys' -count=1 ./internal/i18n

echo "==> docs consistency"
# Tables, module headers, the total row, and the prose: the "当前建议" section
# can claim work is pending while every table says done, and that paragraph is
# what a reader trusts before starting.
go test -run 'TestDocsConsistency|TestSuggestionSectionMatchesCounts' -count=1 ./internal/app

echo "==> static ok"
