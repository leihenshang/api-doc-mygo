package app

import (
	"context"
	"os"
	"path/filepath"
	"strings"
	"time"

	"github.com/egoist/mygo"
)

// watchDebounce batches editor saves: a single Ctrl+S can produce a create,
// a write and a rename, and reloading the tree three times flickers.
const watchDebounce = 300 * time.Millisecond

// watchIgnore reports paths the watcher should not follow. Version-control
// metadata and the app's own bookkeeping files change constantly and never
// alter the tree.
func watchIgnore(rel string, isDir bool) bool {
	rel = filepath.ToSlash(rel)
	if rel == "." {
		return false
	}
	base := filepath.Base(rel)
	// A dot-directory anywhere in the path is app or VCS bookkeeping
	// (.git/config, .conflicts/x.yml); a dot-file is the same.
	for _, seg := range strings.Split(rel, "/") {
		if strings.HasPrefix(seg, ".") {
			return true
		}
	}
	switch {
	case strings.HasSuffix(base, "~"), strings.HasSuffix(base, ".swp"):
		return true
	case rel == "assets" || strings.HasPrefix(rel, "assets/"):
		return true
	case rel == ".conflicts" || strings.HasPrefix(rel, ".conflicts/"):
		return true
	}
	if isDir && (base == "node_modules" || base == ".git") {
		return true
	}
	return false
}

// externalChangeIsNew decides whether a batch of external changes actually
// differs from what is loaded. Comparing content hashes is what suppresses the
// app's own writes: our save produces a watch event too, but the file's hash
// already equals the in-memory DiskHash, so no reload loop starts.
func externalChangeIsNew(col *collection, rels []string) bool {
	if col == nil {
		return false
	}
	known := make(map[string]string, 64)
	for _, r := range allRequests(col) {
		known[filepath.ToSlash(r.ID)] = ""
		if r.DiskHash != "" {
			known[filepath.ToSlash(r.ID)] = r.DiskHash
		}
	}
	for _, d := range allDocs(col) {
		known[filepath.ToSlash(d.Path)] = d.DiskHash
	}
	for _, rel := range rels {
		rel = filepath.ToSlash(rel)
		if watchIgnore(rel, false) {
			continue
		}
		old, ok := known[rel]
		if !ok {
			return true // a file or folder that is not in the tree
		}
		if old == "" {
			continue // a node we do not hash (folder or unsaved request)
		}
		b, err := os.ReadFile(filepath.Join(col.Dir, filepath.FromSlash(rel)))
		if err != nil {
			return true // removed
		}
		if fileHash(b) != old {
			return true
		}
	}
	return false
}

// startFileWatch follows the collection directory so an edit made by another
// app (git pull, an editor, the desktop client) shows up without reopening the
// collection. Only the real app watches: WatchFiles needs a running app, and a
// headless test has nothing to reload into.
func (a *app) startFileWatch(col *collection) {
	if a.win == nil || col == nil || col.Dir == "" {
		return
	}
	a.stopFileWatch()
	ctx, cancel := context.WithCancel(context.Background())
	a.watchCancel = cancel
	dir := col.Dir
	go func() {
		w, err := mygo.WatchFiles(ctx, dir, mygo.FileWatchOptions{
			Recursive: true,
			Debounce:  watchDebounce,
			Ignore:    watchIgnore,
		})
		if err != nil {
			return
		}
		for {
			events, err := w.Next(ctx)
			if err != nil {
				return
			}
			if len(events) == 0 {
				continue
			}
			rels := make([]string, 0, len(events))
			for _, ev := range events {
				rels = append(rels, ev.Path)
				if ev.OldPath != "" {
					rels = append(rels, ev.OldPath)
				}
			}
			// The collection pointer is replaced by a reload, so resolve the
			// live one each batch instead of holding a stale tree.
			live := a.collectionByDir(dir)
			if live == nil || !externalChangeIsNew(live, rels) {
				continue
			}
			// The reload replaces the in-memory tree and writes UI state (the
			// status line, the sidebar revision), so it runs on the window's
			// thread: the worker only does the file reads, and the window's
			// Update posts the apply back. Headless callers have no window and
			// run the same apply inline.
			a.jobs.Go(func() {
				apply := func() { a.applyWatchedReload(dir) }
				if a.win != nil {
					a.win.Update(apply)
				} else {
					apply()
				}
			})
		}
	}()
}

// applyWatchedReload reloads the collection at dir after an external change
// and says so on the status line. It must run on the window's thread: the
// watcher's worker posts it there through Window.Update; a headless caller
// (a test) invokes it directly. It resolves the live collection itself,
// because a reload swaps the pointer the worker saw.
func (a *app) applyWatchedReload(dir string) {
	cur := a.collectionByDir(dir)
	if cur == nil {
		return
	}
	a.reloadCollectionQuiet(cur)
	// Open tabs hold the tree's old objects; refresh them so a document edited
	// in another app shows the new text (dirty tabs get the overwrite prompt).
	a.refreshAfterSync(cur)
	a.setStatus(T("检测到外部改动，已重新加载集合"), false)
}

// stopFileWatch cancels the current watch, if any.
func (a *app) stopFileWatch() {
	if a.watchCancel != nil {
		a.watchCancel()
		a.watchCancel = nil
	}
}

// collectionByDir finds the live collection for a directory. A reload swaps
// the pointer, so a long-lived watcher must look it up instead of caching it.
func (a *app) collectionByDir(dir string) *collection {
	for _, c := range a.collections {
		if c != nil && c.Dir == dir {
			return c
		}
	}
	return nil
}
