package app

// 集合目录同步锁（R6）：同一集合目录同一时间只允许一个进程跑同步。
// 锁文件 .sync.lock 放在集合根目录，创建用 O_EXCL 原子抢占；内容记录进程号和
// 时间戳，超过 syncLockStale 视为进程崩溃留下的旧锁，可以在下一轮被接管。
// 锁只在本地生效，不参与同步，导出时排除。

import (
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"sync"
	"time"
)

const (
	syncLockFile  = ".sync.lock"
	syncLockStale = 30 * time.Minute
)

// syncLockHeartbeat is how often a held lock refreshes its modification time,
// well below syncLockStale, so a legitimately long sync is not taken over by a
// second process. Tests may shorten it.
var syncLockHeartbeat = time.Minute

// syncDirLock is a held directory lock. The token lets release remove only our
// own file: if our run died long enough for another process to take over, a
// late release must not delete the new holder's lock.
type syncDirLock struct {
	Path  string    `json:"-"`
	Token string    `json:"token"`
	PID   int       `json:"pid"`
	At    time.Time `json:"at"`

	stop    chan struct{}
	done    chan struct{}
	stopOne sync.Once
}

// acquireSyncDirLock takes the collection directory's sync lock. locked reports
// that another process currently holds it; other errors (for example an
// unwritable directory) leave the caller free to continue so per-item write
// failures are reported by the sync itself.
func acquireSyncDirLock(dir string) (lock *syncDirLock, locked bool, err error) {
	if dir == "" {
		return nil, false, nil
	}
	path := filepath.Join(dir, syncLockFile)
	token := fmt.Sprintf("%d-%d", os.Getpid(), time.Now().UnixNano())
	for attempt := 0; attempt < 3; attempt++ {
		f, err := os.OpenFile(path, os.O_CREATE|os.O_EXCL|os.O_WRONLY, 0o600)
		if err == nil {
			l := &syncDirLock{Path: path, Token: token, PID: os.Getpid(), At: time.Now()}
			data, merr := json.Marshal(l)
			_, werr := f.Write(data)
			cerr := f.Close()
			if merr != nil || werr != nil || cerr != nil {
				_ = os.Remove(path)
				if merr != nil {
					return nil, false, merr
				}
				if werr != nil {
					return nil, false, werr
				}
				return nil, false, cerr
			}
			l.startHeartbeat()
			return l, false, nil
		}
		if !os.IsExist(err) {
			return nil, false, err
		}
		raw, rerr := os.ReadFile(path)
		if rerr != nil {
			if os.IsNotExist(rerr) {
				continue // released between our open and read
			}
			return nil, false, rerr
		}
		if !syncLockStaleAt(path, raw) {
			return nil, true, nil
		}
		if rmerr := os.Remove(path); rmerr != nil && !os.IsNotExist(rmerr) {
			return nil, false, rmerr
		}
	}
	return nil, true, nil
}

// syncLockStaleAt reports whether an existing lock file is old enough to be a
// leftover from a crashed process. The modification time is authoritative
// because the holder refreshes it while alive; readable content without mtime
// falls back to its timestamp so a hand-copied or half-written lock cannot
// block forever.
func syncLockStaleAt(path string, raw []byte) bool {
	if info, err := os.Stat(path); err == nil {
		if time.Since(info.ModTime()) > syncLockStale {
			return true
		}
		var cur syncDirLock
		if json.Unmarshal(raw, &cur) == nil && !cur.At.IsZero() && time.Since(cur.At) > syncLockStale {
			// A live holder refreshes mtime; an old embedded timestamp with a
			// fresh mtime means the file was just touched, so mtime wins.
			return false
		}
		return false
	}
	var cur syncDirLock
	if json.Unmarshal(raw, &cur) == nil && !cur.At.IsZero() {
		return time.Since(cur.At) > syncLockStale
	}
	return false
}

// startHeartbeat refreshes the lock's mtime until release so long syncs keep
// their lease alive.
func (l *syncDirLock) startHeartbeat() {
	if l == nil || syncLockHeartbeat <= 0 {
		return
	}
	l.stop = make(chan struct{})
	l.done = make(chan struct{})
	go func() {
		defer close(l.done)
		t := time.NewTicker(syncLockHeartbeat)
		defer t.Stop()
		for {
			select {
			case <-l.stop:
				return
			case <-t.C:
				now := time.Now()
				_ = os.Chtimes(l.Path, now, now)
			}
		}
	}()
}

func (l *syncDirLock) stopHeartbeat() {
	if l == nil || l.stop == nil {
		return
	}
	l.stopOne.Do(func() { close(l.stop) })
	<-l.done
}

// touch refreshes the lock mtime (exposed for tests).
func (l *syncDirLock) touch() {
	if l == nil || l.Path == "" {
		return
	}
	now := time.Now()
	_ = os.Chtimes(l.Path, now, now)
}

// release removes the lock only when it still carries our token.
func (l *syncDirLock) release() {
	if l == nil || l.Path == "" {
		return
	}
	l.stopHeartbeat()
	raw, err := os.ReadFile(l.Path)
	if err != nil {
		return
	}
	var cur syncDirLock
	if json.Unmarshal(raw, &cur) != nil || cur.Token != l.Token {
		return
	}
	_ = os.Remove(l.Path)
}

// lockForAction takes the directory lock for a direct write action that does
// not run a full sync (conflict resolution, merge save, forced delete, index
// rebuild). It returns the release function; ok is false when another process
// currently holds the lock, in which case the status line explains why.
func (a *app) lockForAction(col *collection) (release func(), ok bool) {
	if col == nil || col.Dir == "" {
		return func() {}, true
	}
	lock, locked, err := acquireSyncDirLock(col.Dir)
	if locked {
		a.setStatus(T("另一个进程正在同步这个集合，请等它完成后再试"), true)
		return nil, false
	}
	if err != nil {
		// Unwritable directory: let the action itself report its write failure.
		return func() {}, true
	}
	if lock == nil {
		return func() {}, true
	}
	return lock.release, true
}
