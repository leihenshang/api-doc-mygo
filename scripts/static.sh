#!/usr/bin/env bash
# Static gates that are cheap enough to run on every change: formatting, banned
# markers, package structure, and documentation/task-list consistency.
# check.sh calls this file.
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

# The three structure gates below used to be a Go test at the root. go list
# already hands out the import graph the test walked by hand, and the other two
# are one-line queries, so they run here instead: the same rules, no test file.
# See doc/api-doc-mygo设计文档/代码结构规范.md §4 for which of them the
# compiler also guarantees.

echo "==> import direction"
# The domain layer must not import internal/app. The compiler cannot say so: it
# only rejects an import cycle, and app imports these packages today, so the
# reverse edge merely happens to be a cycle. One import the app stops needing
# and that edge compiles again.
#
# A failing go list is an error, not a clean run: a cycle makes it fail, and
# swallowing that would let exactly the import this gate is looking for through.
if ! graph="$(go list -f '{{.ImportPath}}{{range .Imports}} {{.}}{{end}}' ./internal/... 2>&1)"; then
  echo "go list failed; the import graph cannot be checked:"
  echo "$graph"
  exit 1
fi
# Anchored at the start of the line: a graph line is "importPath dep dep…".
# The old pattern put "$ " after the package name, which can never match, so the
# gate had been letting every reverse edge through.
if bad="$(printf '%s\n' "$graph" | grep -E '^api-doc-mygo/internal/(model|store|send|i18n) ' | grep 'api-doc-mygo/internal/app' || true)"; [ -n "$bad" ]; then
  echo "the domain layer must stay UI-free:"
  echo "$bad"
  exit 1
fi

# Two boundaries the decoupling pulled apart on purpose; without a gate they
# grow back the moment a caller finds them convenient.
# See doc/api-doc-mygo优化记录/代码解耦度评估与重构.md §6.
if bad="$(printf '%s\n' "$graph" | grep -E '^api-doc-mygo/internal/model ' | grep -E 'api-doc-mygo/internal/(syncing|secretbox)( |$)' || true)"; [ -n "$bad" ]; then
  echo "internal/model must stay a value layer: no encryption implementation:"
  echo "$bad"
  exit 1
fi
if bad="$(printf '%s\n' "$graph" | grep -E '^api-doc-mygo/internal/send ' | grep -E 'api-doc-mygo/internal/(channel|settings)( |$)' || true)"; [ -n "$bad" ]; then
  echo "internal/send must stay a network layer: no channel or settings:"
  echo "$bad"
  exit 1
fi

echo "==> file size"
# 900 lines is a convention, not a compiler rule. locale_en.go is exempt: one
# line per string, and splitting it only makes a translation harder to find.
if over="$(awk 'FNR>900{print FILENAME}' \
             internal/app/*.go internal/model/*.go internal/store/*.go \
             internal/send/*.go internal/i18n/*.go 2>/dev/null \
           | grep -v '_test\.go$' | grep -v '/locale_en\.go$' | sort -u || true)"; [ -n "$over" ]; then
  echo "over the 900-line cap, split by responsibility:"
  echo "$over"
  exit 1
fi

echo "==> root is entry only"
# Implementation belongs under internal/<domain>; the root only wires the
# executable, so a stray .go file there is a file that drifted out of its domain.
if extra="$(find . -maxdepth 1 -name '*.go' ! -name 'main.go' ! -name '*_test.go' || true)"; [ -n "$extra" ]; then
  echo "implementation files at the root, move them under internal/<domain>:"
  echo "$extra"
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
