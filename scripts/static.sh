#!/usr/bin/env bash
# Static gates that are cheap enough to run on every change: formatting, banned
# markers, package structure, and documentation/task-list consistency.
# check.sh calls this file.
set -euo pipefail

cd "$(dirname "$0")/.."
export GOWORK=off

# One file list for every source gate. Tracked files plus untracked ones that
# are not ignored: a brand new package must be gated before its first commit,
# while the .mygo build cache (gitignored) stays out. Outside a git checkout
# (a tarball, say) fall back to find with the cache excluded.
#
# A here-string rather than <(...): process substitution needs /dev/fd, which
# minimal containers and some sandboxes do not mount.
if git rev-parse --git-dir >/dev/null 2>&1; then
  file_list="$(git ls-files -co --exclude-standard '*.go')"
else
  file_list="$(find . -name '*.go' -not -path './.mygo/*')"
fi
gofiles=()
while IFS= read -r f; do
  [ -n "$f" ] && gofiles+=("$f")
done <<<"$file_list"
if [ "${#gofiles[@]}" -eq 0 ]; then
  echo "no .go files found; run this from the repository root"
  exit 1
fi

# Non-test sources, minus the one file exempt from the size cap: one line per
# string, and splitting it only makes a translation harder to find.
srcfiles=()
for f in "${gofiles[@]}"; do
  case "$f" in
  *_test.go | internal/i18n/locale_en.go) continue ;;
  esac
  srcfiles+=("$f")
done

echo "==> gofmt"
unformatted="$(gofmt -l "${gofiles[@]}")"
if [ -n "$unformatted" ]; then
  echo "gofmt needs to run on:"
  echo "$unformatted"
  exit 1
fi

echo "==> leftover markers"
# TODO/FIXME/XXX in shipped code mean an unfinished slice slipped through. Test
# files may mention them.
if matches="$(grep -nE '(TODO|FIXME|XXX)(\(|:| )' "${srcfiles[@]}")"; then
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

# import_violation prints the graph lines of package row that import dep. A
# graph line is "importPath dep dep…", so row is anchored at the start of the
# line: the old pattern put "$ " after the package name, which can never match,
# and the gate had been letting every reverse edge through.
import_violation() {
  local what="$1" row="$2" dep="$3" bad
  bad="$(printf '%s\n' "$graph" | grep -E "$row" | grep -E "$dep" || true)"
  if [ -n "$bad" ]; then
    echo "$what:"
    echo "$bad"
    return 1
  fi
}

if ! import_violation "the domain layer must stay UI-free" \
  '^api-doc-mygo/internal/(model|store|send|i18n) ' 'api-doc-mygo/internal/app'; then
  exit 1
fi

# Two boundaries the decoupling pulled apart on purpose; without a gate they
# grow back the moment a caller finds them convenient.
# See doc/api-doc-mygo优化记录/代码解耦度评估与重构.md §6.
if ! import_violation "internal/model must stay a value layer: no encryption implementation" \
  '^api-doc-mygo/internal/model ' 'api-doc-mygo/internal/(syncing|secretbox)( |$)'; then
  exit 1
fi
if ! import_violation "internal/send must stay a network layer: no channel or settings" \
  '^api-doc-mygo/internal/send ' 'api-doc-mygo/internal/(channel|settings)( |$)'; then
  exit 1
fi

echo "==> file size"
# 900 lines is a convention, not a compiler rule. Every non-test source is
# checked, not a hand-kept list of package directories: a new package used to
# escape the cap entirely until someone remembered to add it here.
over="$(awk 'FNR>900{print FILENAME}' "${srcfiles[@]}" | sort -u)"
if [ -n "$over" ]; then
  echo "over the 900-line cap, split by responsibility:"
  echo "$over"
  exit 1
fi

echo "==> root is entry only"
# Implementation belongs under internal/<domain>; the root only wires the
# executable, so a stray .go file there is a file that drifted out of its domain.
if extra="$(find . -maxdepth 1 -name '*.go' ! -name 'main.go' ! -name '*_test.go')"; then
  if [ -n "$extra" ]; then
    echo "implementation files at the root, move them under internal/<domain>:"
    echo "$extra"
    exit 1
  fi
fi

echo "==> i18n and docs"
# Every T("…") needs an English entry and every entry must still be used; a
# missing one shows Chinese in the English interface, a stale one hides a rename.
# The task list, module headers and the total row must agree, and the "当前建议"
# section cannot claim work is pending while every table says done.
#
# Both packages in one go test: separate invocations spent a second each on the
# tool chain alone, and the patterns are disjoint per package, so one run covers
# both.
go test -count=1 \
  -run 'TestNoMissingEnglishEntries|TestEnglishTableHasNoStaleKeys|TestDocsConsistency|TestSuggestionSectionMatchesCounts' \
  ./internal/i18n ./internal/app

echo "==> static ok"
