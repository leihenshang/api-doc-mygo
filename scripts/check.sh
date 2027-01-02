#!/usr/bin/env bash
# The single local/CI gate. Keep this list in sync with AGENTS.md.
#
# The gate is split into two groups, because a change should only pay for what
# it can break:
#
#   static — gofmt, banned markers, structure, i18n, docs consistency. Reads
#            every tracked file, so it reruns after a doc edit.
#   go     — build, test (E2E + screenshot baselines inside), race, mygo vet
#            (which runs go vet ./... itself), settings-section baselines.
#            Keyed by the Go sources, go.mod/sum, scripts and testdata.
#
# Each group stores a content hash in .mygo/gate/ after a green run and is
# skipped when that hash is unchanged: a doc-only change runs static alone
# (~4s), a rerun over an untouched tree is instant, and a Go change runs the Go
# group — whose steps are independent, so they run concurrently. The test step
# shards internal/app (see scripts/test-all.sh) because one package cannot be
# split into several binaries.
#
# FORCE=1 (or --force) ignores the stamps. SKIP_RACE=1 drops the race pass and
# keeps the Go group unstamped, so the next run still checks it.
# --cross (or CROSS=1) adds a compile+vet pass for linux/darwin/windows, the only
# check that sees a build-tag or platform-syscall mistake before CI does.
# --compile (or -c) runs only go build ./..., for small adjustments that only
# need a compile check; it runs no static checks or tests.
set -euo pipefail

cd "$(dirname "$0")/.."
# Local three-repo development keeps a go.work in a parent directory (see
# api-doc-go-share/scripts/gowork.sh) so uncommitted shared-library changes are
# visible; do not force it off here. CI has no go.work and resolves go.mod.

force=${FORCE:-0}
cross=0
compile=0
case "${1:-}" in
--force | -f) force=1 ;;
--compile | -c) compile=1 ;;
# The cross-platform pass compiles and vets for linux/darwin/windows, which is
# what catches a build-tag mistake or a platform-only syscall before CI or a
# user does. It costs a full recompile per platform (~2 min cold), so it is opt
# in locally and always on in CI (CROSS=1 in the workflow).
--cross) cross=1 ;;
--all) force=1 cross=1 ;;
--help | -h)
  sed -n '2,/^set -euo/p' "$0" | sed '$d' | sed 's/^# \{0,1\}//'
  exit 0
  ;;
esac
[ "${CROSS:-0}" = "1" ] && cross=1

step() {
  local name=$1
  shift
  printf '==> %s\n' "$name"
  local start=${SECONDS}
  "$@"
  printf '    %ss\n' "$((SECONDS - start))"
}

if [ "$compile" -eq 1 ]; then
  step build go build ./...
  echo "==> compile ok"
  exit 0
fi

stamp_dir=.mygo/gate
mkdir -p "$stamp_dir"

# file_hash prints one hash over the content of every file the pathspecs match.
# Tracked plus untracked-but-not-ignored: a new file must count before its first
# commit, and the .mygo cache must not. git hash-object does the work in one
# process; a few hundred files cost ~0.1s.
#
# Only paths that still exist are hashed. ls-files lists a tracked file deleted
# in the working tree, and hash-object then exits 128 on it; the pipeline fails,
# set -e ends the script before it prints anything, and the 2>/dev/null below
# swallows the one line that says why. A gate that dies silently reads as a
# pass in a scrollback. A moved or archived file is a normal step for this repo
# (docs move into issue的历史/), so the path is filtered, not the whole run.
#
# quotepath=off: ls-files writes a non-ASCII path C-quoted (core.quotepath is
# on by default), and a quoted string is not a path the test below can find;
# hash-object does unquote its stdin, so both sides see the same list either way.
file_hash() {
  git -c core.quotepath=off ls-files -co --exclude-standard -- "$@" |
    while IFS= read -r f; do
      [ -e "$f" ] || continue
      printf '%s\n' "$f"
    done |
    git hash-object --stdin-paths 2>/dev/null |
    sort | sha1sum | cut -d' ' -f1
}

# group_hash folds the toolchain version into the file hash: a Go upgrade can
# change a gate's verdict without touching a file.
group_hash() {
  {
    go version
    file_hash "$@"
  } | sha1sum | cut -d' ' -f1
}

stamp_matches() {
  local name=$1 hash=$2
  [ "$force" -eq 0 ] && [ -f "$stamp_dir/$name" ] && [ "$(cat "$stamp_dir/$name")" = "$hash" ]
}

# ---------------------------------------------------------------- static group
static_hash="$(group_hash '.' 'scripts/*')"
if stamp_matches static "$static_hash"; then
  echo "==> static (unchanged since last green run)"
else
  step static bash scripts/static.sh
  printf '%s\n' "$static_hash" >"$stamp_dir/static"
fi

# -------------------------------------------------------------------- go group
# testdata is part of this group: a baseline PNG changes what TestGoldenScreens
# asserts without touching a .go file, and skipping the suite would hide it.
go_hash="$(group_hash '*.go' go.mod go.sum 'scripts/*' testdata)"
if stamp_matches go "$go_hash"; then
  echo "==> build / test / race / mygo vet / settings golden (unchanged since last green run)"
  echo "==> ok"
  exit 0
fi

# The five Go steps do not depend on each other's output, and running them one
# after another left eleven of twelve cores idle while test and race — the two
# slow ones — waited their turn. Each keeps its own log, so a failure still
# reads as one named step instead of interleaved output.
names=()
pids=()
logs=()
# Logs live under the workspace, not $TMPDIR. Two reasons, both about a gate
# silently dying instead of failing:
#
#   - A sandbox or delete policy (this repo's safe-delete hook, a container
#     mount) can refuse to touch a path outside the tree. `rm` then returns
#     non-zero, and under `set -e` that aborts the whole script — mid-run, with
#     a green-looking exit code and the remaining steps never launched.
#   - On Windows $TMPDIR is often on another drive than the workspace, which
#     costs a copy on every write.
#
# The directory is inside .mygo/ (gitignored), and removal is best-effort: a
# failure to clean up must never change the gate's verdict.
log_dir=.mygo/tmp
mkdir -p "$log_dir"
cleanup_logs() {
  rm -f "$log_dir"/*.log 2>/dev/null || true
}
cleanup_logs

launch() {
  local name=$1
  shift
  local log
  log="$log_dir/$RANDOM$RANDOM.log"
  ( "$@" >"$log" 2>&1 ) &
  names+=("$name")
  pids+=("$!")
  logs+=("$log")
}

start=${SECONDS}
launch build go build ./...

# No separate `go vet ./...` step: `go tool mygo vet .` runs it first and then
# checks the native UI model, so a plain vet pass was the same work twice. A
# go vet diagnostic still fails this group, under the "mygo vet" label.

# The suite is cacheable: the test cache is keyed by the source and the files
# the test reads, which includes testdata/*.png — verified by editing a
# baseline: the next run reran and failed. TestGoldenScreens therefore needs no
# -count=1 here, and E2E runs in the same pass. To re-render baselines:
# UPDATE_GOLDEN=1 go test -run TestGoldenScreens ./internal/app, then review the
# PNGs before committing.
#
# It goes through test-all.sh rather than `go test ./...`: internal/app is 520+
# tests that each build an application, and one package cannot be split into
# several binaries, so the only way to use the cores is to hand each shard a
# -run list. Measured on a 16-core Windows box after one file changed: 84s
# serial, 58s sharded. The other packages run alongside it.
launch test bash scripts/test-all.sh

if [ "${SKIP_RACE:-0}" = "1" ]; then
  echo "==> race (skipped: SKIP_RACE=1)"
else
  launch race bash scripts/race.sh
fi
launch "mygo vet" go tool mygo vet .

# The settings dialog's four sections have baselines of their own, and
# TestSettingsSectionGolden skips itself unless SETTINGS_GOLDEN is set, so the
# default suite never looked at them: a spacing or clipping regression in
# appearance / network / local / about went unnoticed. -count=1 keeps it a real
# check instead of a cache hit. To re-render: SETTINGS_GOLDEN_UPDATE=1 go test
# -run TestSettingsSectionGolden ./internal/app, then review the PNGs.
launch "settings golden" bash -c 'SETTINGS_GOLDEN=1 go test -count=1 -run TestSettingsSectionGolden ./internal/app'

# Optional step: compile + vet for every supported platform. Runs last so the
# labels stay aligned with the steps above.
if [ "$cross" -eq 1 ]; then
  launch "cross-build" bash scripts/crossbuild.sh
fi

failed=0
# race_skipped distinguishes "the race pass did not run" (no C compiler) from
# "it ran and passed". Both are a green gate, but only the latter may be stamped:
# the stamp claims the whole group was checked.
race_skipped=0
for i in "${!pids[@]}"; do
  # `wait` returns the child's status, and a non-zero one would abort the script
  # under `set -e` before anything could read it. `||` keeps the assignment the
  # last command of the list, so the status is captured and never triggers exit.
  status=0
  wait "${pids[$i]}" || status=$?
  if [ "$status" -eq 78 ]; then
    race_skipped=1
    echo "==> ${names[$i]} skipped"
    tail -5 "${logs[$i]}" || true
  elif [ "$status" -ne 0 ]; then
    failed=1
    echo "==> ${names[$i]} failed"
    # `|| true` for the same reason the wait above is guarded: a log that is
    # gone (a second gate run in the same tree cleans .mygo/tmp/*.log, an
    # opener that could not read it) must not end the loop under set -e and
    # hide every step after this one. Say it is gone instead of dying.
    tail -40 "${logs[$i]}" || echo "    (log ${logs[$i]} is gone; rerun that step alone)"
  else
    # build and mygo vet say nothing when they pass; keep the line from
    # reading as a missing result. A log that is gone says so, rather than
    # letting `tail` end the loop under set -e.
    last="$(tail -1 "${logs[$i]}" 2>/dev/null || echo '(log gone)')"
    [ -n "$last" ] || last=ok
    printf '    %s: %s\n' "${names[$i]}" "$last"
  fi
  rm -f "${logs[$i]}" 2>/dev/null || true
done
printf '    %ss\n' "$((SECONDS - start))"

if [ "$failed" -ne 0 ]; then
  # A failed run must not leave a stamp behind: the stamp means "this exact tree
  # was green", and a red run is the one time that claim could be wrong.
  rm -f "$stamp_dir/go" 2>/dev/null || true
  exit 1
fi

# Only a fully green run earns the stamp; a skipped race means the group was not
# fully checked, so the next run still has work to do.
if [ "${SKIP_RACE:-0}" != "1" ] && [ "$race_skipped" -eq 0 ]; then
  printf '%s\n' "$go_hash" >"$stamp_dir/go"
fi

echo "==> ok"
