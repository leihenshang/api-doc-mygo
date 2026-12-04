package main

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
	for dir, idx := range a.syncIndexes {
		_ = idx.Close()
		delete(a.syncIndexes, dir)
	}
}
