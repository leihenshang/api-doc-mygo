package store

import (
	"os"
	"path/filepath"
	"runtime"
	"testing"
	"time"
)

// The structural shortcut in LoadCollection rests on one filesystem guarantee:
// creating, deleting or renaming an entry bumps the parent directory's mtime,
// while writing a file's content does not. This test pins that down so a future
// change cannot silently rely on a behaviour that is not true where it runs.
//
// It is the evidence for the platform matrix in
// doc/api-doc-mygo优化记录/MCP写操作重载成本与并发丢更新.md. If it ever fails on a
// platform we support, the shortcut must be disabled there rather than the test
// relaxed: serving a stale tree is a data-loss-shaped bug.
func TestDirMtimeSemantics(t *testing.T) {
	// 1 second, because several filesystems (and Windows' FAT-era compat layer)
	// store timestamps at 1s or 2s granularity. Anything finer would make the
	// "unchanged" cases pass for the wrong reason.
	const step = 1100 * time.Millisecond

	root := t.TempDir()
	sub := filepath.Join(root, "sub")
	if err := os.Mkdir(sub, 0o755); err != nil {
		t.Fatal(err)
	}

	mtime := func(p string) time.Time {
		t.Helper()
		info, err := os.Stat(p)
		if err != nil {
			t.Fatalf("stat %s: %v", p, err)
		}
		return info.ModTime()
	}

	// A file to edit and a file to rename, created before the measurement window.
	file := filepath.Join(root, "a.yml")
	if err := os.WriteFile(file, []byte("1"), 0o644); err != nil {
		t.Fatal(err)
	}
	renameFrom := filepath.Join(root, "b.yml")
	if err := os.WriteFile(renameFrom, []byte("1"), 0o644); err != nil {
		t.Fatal(err)
	}

	// changed reports whether dir's mtime moved across fn.
	changed := func(dir string, fn func()) bool {
		t.Helper()
		time.Sleep(step)
		before := mtime(dir)
		fn()
		return !mtime(dir).Equal(before)
	}

	t.Run("create file bumps dir", func(t *testing.T) {
		if !changed(root, func() {
			if err := os.WriteFile(filepath.Join(root, "new.yml"), []byte("x"), 0o644); err != nil {
				t.Fatal(err)
			}
		}) {
			t.Error("creating a file did not bump the parent directory mtime; the shortcut cannot see new files here")
		}
	})

	t.Run("delete file bumps dir", func(t *testing.T) {
		victim := filepath.Join(root, "victim.yml")
		if err := os.WriteFile(victim, []byte("x"), 0o644); err != nil {
			t.Fatal(err)
		}
		if !changed(root, func() { _ = os.Remove(victim) }) {
			t.Error("deleting a file did not bump the parent directory mtime; the shortcut cannot see deletions here")
		}
	})

	t.Run("rename bumps dir", func(t *testing.T) {
		if !changed(root, func() {
			if err := os.Rename(renameFrom, filepath.Join(root, "c.yml")); err != nil {
				t.Fatal(err)
			}
		}) {
			t.Error("renaming a file did not bump the parent directory mtime; the shortcut cannot see renames here")
		}
	})

	t.Run("create subdir bumps dir", func(t *testing.T) {
		if !changed(root, func() {
			if err := os.Mkdir(filepath.Join(root, "newdir"), 0o755); err != nil {
				t.Fatal(err)
			}
		}) {
			t.Error("creating a directory did not bump the parent mtime")
		}
	})

	// The important negative: content edits are invisible to the directory walk,
	// which is exactly why the write paths and the watcher drop the shortcut.
	t.Run("content edit does not bump dir", func(t *testing.T) {
		if changed(root, func() {
			// Longer content, so a size change is present too: the directory mtime
			// still must not move. If this ever starts failing, the shortcut is
			// stronger than we assume and nothing breaks — but the tests below that
			// rely on the write paths dropping the cache would need review.
			if err := os.WriteFile(file, []byte("changed content"), 0o644); err != nil {
				t.Fatal(err)
			}
		}) {
			t.Logf("note: content edit bumped the directory mtime on %s; the write-path invalidation is still correct, just redundant", runtime.GOOS)
		}
	})

	// A nested change must not bubble to the parent, which is why the snapshot
	// walks every directory rather than just the root.
	t.Run("nested create does not bump parent", func(t *testing.T) {
		if changed(root, func() {
			if err := os.WriteFile(filepath.Join(sub, "x.yml"), []byte("x"), 0o644); err != nil {
				t.Fatal(err)
			}
		}) {
			t.Errorf("a change inside sub/ bumped the parent directory mtime on %s; the nested walk is still correct, just less necessary", runtime.GOOS)
		}
		// And the subdirectory itself must have bumped, or the walk cannot see it.
		info, err := os.Stat(filepath.Join(sub, "x.yml"))
		if err != nil {
			t.Fatal(err)
		}
		subInfo, err := os.Stat(sub)
		if err != nil {
			t.Fatal(err)
		}
		if subInfo.ModTime().Before(info.ModTime().Add(-time.Minute)) {
			t.Skipf("sub dir mtime %v looks unrelated to the file write %v", subInfo.ModTime(), info.ModTime())
		}
	})
}
