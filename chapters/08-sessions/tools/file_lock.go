package tools

import (
	"path/filepath"
	"sync"
)

// fileLocks lets edit and write calls on one file take turns. The agent loop runs the tool
// calls of one assistant message in parallel, and edit reads the whole file, replaces text and
// writes it all back: two edits of one file would both read the old content, the later write
// would drop the earlier change, and both would report success. The table is shared by every
// tool in the process, so two sessions that edit one file also take turns.
var fileLocks = struct {
	mu    sync.Mutex
	locks map[string]*fileLock
}{locks: map[string]*fileLock{}}

// fileLock is one file's mutex and the number of calls holding or waiting for it. The entry
// goes when that number drops to zero, so the table does not grow with every file touched.
type fileLock struct {
	mu    sync.Mutex
	users int
}

// lockFile waits until no other edit or write holds path, an absolute path, and returns the
// function that releases it. The path is cleaned, so a/./b.txt and a/b.txt share one lock.
func lockFile(path string) (unlock func()) {
	key := filepath.Clean(path)
	fileLocks.mu.Lock()
	l := fileLocks.locks[key]
	if l == nil {
		l = &fileLock{}
		fileLocks.locks[key] = l
	}
	l.users++
	fileLocks.mu.Unlock()

	l.mu.Lock()
	return func() {
		l.mu.Unlock()
		fileLocks.mu.Lock()
		l.users--
		if l.users == 0 {
			delete(fileLocks.locks, key)
		}
		fileLocks.mu.Unlock()
	}
}
