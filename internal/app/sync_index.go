package app

import (
	"errors"

	"api-doc-mygo/internal/syncindex"
)

// errNoIndexRoot is returned for the built-in demo collection, which has no
// directory to index.
func errNoIndexRoot() error { return errors.New(T("集合没有目录，无法建立索引")) }

// syncIndexEntry is the index row type, aliased so the call sites stay short.
type syncIndexEntry = syncindex.Entry

// indexFor returns the root's index, opening it on first use. One open handle
// per root keeps rebuilds cheap; shutdown closes them.
func (a *app) indexFor(col *collection) (*syncindex.Index, error) {
	if col == nil || col.Dir == "" {
		return nil, errNoIndexRoot()
	}
	// The lock covers the map and the one-time open, never a query or a
	// rebuild: syncindex.Index has its own lock for those, and a whole-collection
	// rebuild must not hold the main thread's map lock.
	a.syncIndexMu.Lock()
	defer a.syncIndexMu.Unlock()
	if a.syncIndexes == nil {
		a.syncIndexes = map[string]*syncindex.Index{}
	}
	if idx, ok := a.syncIndexes[col.Dir]; ok {
		return idx, nil
	}
	idx, err := syncindex.Open(col.Dir)
	if err != nil {
		return nil, err
	}
	a.syncIndexes[col.Dir] = idx
	return idx, nil
}

// closeSyncIndexes releases the sqlite handles on shutdown. WAL keeps the file
// readable without this, but leaving handles open on quit is sloppy.
func (a *app) closeSyncIndexes() {
	// Take the map off under the lock and close the handles outside it: a
	// sync still finishing on the queue must not wait for sqlite to flush.
	a.syncIndexMu.Lock()
	idxs := a.syncIndexes
	a.syncIndexes = nil
	a.syncIndexMu.Unlock()
	for _, idx := range idxs {
		_ = idx.Close()
	}
}
