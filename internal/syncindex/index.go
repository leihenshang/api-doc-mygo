// Package syncindex is the uid → path index used by the sync engine. It is a
// local cache, never the source of truth: the collection directory is, and a
// lost index is rebuilt by walking it.
package syncindex

import (
	"crypto/sha256"
	"database/sql"
	"encoding/hex"
	"errors"
	"os"
	"path/filepath"
	"strings"

	"api-doc-mygo/internal/channel"

	_ "modernc.org/sqlite"
)

// Entry is one indexed node. Name/Method/URL are search columns: the index is
// what makes cross-root search avoid re-walking the tree on every keystroke.
type Entry struct {
	UID    string
	Path   string // path relative to the collection root
	Kind   string // api | doc | group
	Hash   string // content hash, used for dirty checks
	Name   string
	Method string
	URL    string
}

// Index wraps the sqlite handle.
type Index struct {
	db   *sql.DB
	path string
}

// Open opens (creating if needed) the index for a collection root. The file
// lives in the app config directory, not in the collection: a collection is a
// document users commit and sync, and a binary cache there is noise.
func Open(root string) (*Index, error) {
	dir, err := channel.ConfigDir()
	if err != nil {
		return nil, err
	}
	sum := sha256.Sum256([]byte(filepath.Clean(root)))
	name := hex.EncodeToString(sum[:8]) + ".db"
	return OpenFile(filepath.Join(dir, channel.AppDir(), "index", name))
}

// OpenFile opens a specific index file (tests use a temporary one).
func OpenFile(path string) (*Index, error) {
	if err := os.MkdirAll(filepath.Dir(path), 0o700); err != nil {
		return nil, err
	}
	db, err := sql.Open("sqlite", path)
	if err != nil {
		return nil, err
	}
	// One writer at a time: the app writes from the main thread, and a second
	// process on the same root is rare; busy_timeout makes it wait, not fail.
	if _, err := db.Exec(`PRAGMA journal_mode=WAL; PRAGMA busy_timeout=3000;`); err != nil {
		db.Close()
		return nil, err
	}
	if _, err := db.Exec(`
		CREATE TABLE IF NOT EXISTS entries (
			uid    TEXT PRIMARY KEY,
			path   TEXT NOT NULL,
			kind   TEXT NOT NULL,
			hash   TEXT NOT NULL DEFAULT '',
			name   TEXT NOT NULL DEFAULT '',
			method TEXT NOT NULL DEFAULT '',
			url    TEXT NOT NULL DEFAULT ''
		);
		CREATE INDEX IF NOT EXISTS entries_path ON entries(path);
	`); err != nil {
		db.Close()
		return nil, err
	}
	// An index written by an older build has only the first four columns. It is
	// a cache, so adding the search columns in place is cheaper than dropping
	// and forcing every root to rebuild on first launch.
	for _, col := range []struct{ name, ddl string }{
		{"name", `ALTER TABLE entries ADD COLUMN name TEXT NOT NULL DEFAULT ''`},
		{"method", `ALTER TABLE entries ADD COLUMN method TEXT NOT NULL DEFAULT ''`},
		{"url", `ALTER TABLE entries ADD COLUMN url TEXT NOT NULL DEFAULT ''`},
	} {
		if !hasColumn(db, "entries", col.name) {
			if _, err := db.Exec(col.ddl); err != nil {
				db.Close()
				return nil, err
			}
		}
	}
	return &Index{db: db, path: path}, nil
}

// hasColumn reports whether a table already has a column.
func hasColumn(db *sql.DB, table, column string) bool {
	rows, err := db.Query(`PRAGMA table_info(` + table + `)`)
	if err != nil {
		return false
	}
	defer rows.Close()
	for rows.Next() {
		var cid int
		var name, typ string
		var notNull, pk int
		var dflt any
		if err := rows.Scan(&cid, &name, &typ, &notNull, &dflt, &pk); err != nil {
			return false
		}
		if name == column {
			return true
		}
	}
	return false
}

// Rebuild replaces the whole index in one transaction. A 1000-entry
// collection rebuilds in a few milliseconds; the cost is why it only runs on
// demand or when the schema changes, not on every frame.
func (i *Index) Rebuild(entries []Entry) (int, error) {
	tx, err := i.db.Begin()
	if err != nil {
		return 0, err
	}
	defer tx.Rollback()
	if _, err := tx.Exec(`DELETE FROM entries`); err != nil {
		return 0, err
	}
	stmt, err := tx.Prepare(`INSERT INTO entries (uid, path, kind, hash, name, method, url) VALUES (?, ?, ?, ?, ?, ?, ?)`)
	if err != nil {
		return 0, err
	}
	defer stmt.Close()
	for _, e := range entries {
		if e.UID == "" {
			continue
		}
		if _, err := stmt.Exec(e.UID, e.Path, e.Kind, e.Hash, e.Name, e.Method, e.URL); err != nil {
			return 0, err
		}
	}
	if err := tx.Commit(); err != nil {
		return 0, err
	}
	return len(entries), nil
}

// Put inserts or updates one entry.
func (i *Index) Put(e Entry) error {
	if e.UID == "" {
		return errors.New("index entry needs a uid")
	}
	_, err := i.db.Exec(`INSERT INTO entries (uid, path, kind, hash, name, method, url) VALUES (?, ?, ?, ?, ?, ?, ?)
		ON CONFLICT(uid) DO UPDATE SET path=excluded.path, kind=excluded.kind, hash=excluded.hash,
			name=excluded.name, method=excluded.method, url=excluded.url`,
		e.UID, e.Path, e.Kind, e.Hash, e.Name, e.Method, e.URL)
	return err
}

// Get resolves a uid.
func (i *Index) Get(uid string) (Entry, bool, error) {
	var e Entry
	err := i.db.QueryRow(`SELECT uid, path, kind, hash, name, method, url FROM entries WHERE uid = ?`, uid).
		Scan(&e.UID, &e.Path, &e.Kind, &e.Hash, &e.Name, &e.Method, &e.URL)
	if errors.Is(err, sql.ErrNoRows) {
		return Entry{}, false, nil
	}
	if err != nil {
		return Entry{}, false, err
	}
	return e, true, nil
}

// Search finds entries whose path contains q, newest schema first (path order
// is stable and readable).
func (i *Index) Search(q string, limit int) ([]Entry, error) {
	if limit <= 0 {
		limit = 50
	}
	rows, err := i.db.Query(`SELECT uid, path, kind, hash, name, method, url FROM entries
		WHERE path LIKE ? ORDER BY path LIMIT ?`, "%"+q+"%", limit)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var out []Entry
	for rows.Next() {
		var e Entry
		if err := rows.Scan(&e.UID, &e.Path, &e.Kind, &e.Hash, &e.Name, &e.Method, &e.URL); err != nil {
			return nil, err
		}
		out = append(out, e)
	}
	return out, rows.Err()
}

// Count reports how many entries are indexed.
func (i *Index) Count() (int, error) {
	var n int
	err := i.db.QueryRow(`SELECT COUNT(*) FROM entries`).Scan(&n)
	return n, err
}

// Delete removes one uid (a deleted request must not stay resolvable).
func (i *Index) Delete(uid string) error {
	_, err := i.db.Exec(`DELETE FROM entries WHERE uid = ?`, uid)
	return err
}

// Close closes the database.
func (i *Index) Close() error {
	if i == nil || i.db == nil {
		return nil
	}
	return i.db.Close()
}

// Path returns the file the index is stored in, for the diagnostics line.
func (i *Index) Path() string { return i.path }

// NormalizePath makes a path comparable across platforms: slashes, no leading
// "./" and no duplicate separators.
func NormalizePath(p string) string {
	p = filepath.ToSlash(p)
	p = strings.TrimPrefix(p, "./")
	return strings.Trim(p, "/")
}

// SearchAll matches a query against path, name, URL and method, newest first
// by path. It is the cross-root search entry point: results come from the
// index, so a query never walks the collection tree.
func (i *Index) SearchAll(q string, limit int) ([]Entry, error) {
	q = strings.TrimSpace(q)
	if q == "" {
		return nil, nil
	}
	if limit <= 0 {
		limit = 50
	}
	like := "%" + q + "%"
	rows, err := i.db.Query(`SELECT uid, path, kind, hash, name, method, url FROM entries
		WHERE path LIKE ? OR name LIKE ? OR url LIKE ? OR method LIKE ?
		ORDER BY kind, path LIMIT ?`, like, like, like, like, limit)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var out []Entry
	for rows.Next() {
		var e Entry
		if err := rows.Scan(&e.UID, &e.Path, &e.Kind, &e.Hash, &e.Name, &e.Method, &e.URL); err != nil {
			return nil, err
		}
		out = append(out, e)
	}
	return out, rows.Err()
}
