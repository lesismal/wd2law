package store

import (
	"crypto/rand"
	"encoding/hex"
	"errors"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
	"runtime"
	"sync"
	"syscall"
	"time"
)

// Lock timing; variables so tests can shorten them.
var (
	// LockStale is how old a lock file may get before a waiter breaks it
	// (its holder is assumed to have died: holders keep it for milliseconds).
	LockStale = 10 * time.Second
	// LockWait is how long Lock waits before giving up.
	LockWait = 30 * time.Second
)

var (
	heldMu sync.Mutex
	held   = map[string]*heldLock{}
)

type heldLock struct {
	token string
	depth int
}

// Lock takes an exclusive lock between processes on path, a lock file it
// creates and removes, and returns the function that releases it. Within one
// process the lock is reentrant: a nested Lock on the same path succeeds at
// once (wd2law runs one command per process, on one goroutine).
//
// A lock file older than LockStale is taken to belong to a process that died
// and is broken.
func Lock(path string) (func(), error) {
	heldMu.Lock()
	if h := held[path]; h != nil {
		h.depth++
		heldMu.Unlock()
		return func() { unlock(path) }, nil
	}
	heldMu.Unlock()

	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		return nil, err
	}
	token := randToken()
	deadline := time.Now().Add(LockWait)
	for {
		f, err := os.OpenFile(path, os.O_CREATE|os.O_EXCL|os.O_WRONLY, 0o644)
		if err == nil {
			_, werr := fmt.Fprintf(f, "%s pid %d\n", token, os.Getpid())
			cerr := f.Close()
			if werr == nil {
				werr = cerr
			}
			if werr != nil {
				_ = os.Remove(path)
				return nil, werr
			}
			heldMu.Lock()
			held[path] = &heldLock{token: token, depth: 1}
			heldMu.Unlock()
			return func() { unlock(path) }, nil
		}
		if !os.IsExist(err) && !windowsBusy(err) {
			return nil, err
		}
		breakStale(path)
		if time.Now().After(deadline) {
			b, _ := os.ReadFile(path)
			return nil, fmt.Errorf("%s is locked (%s); remove it if no wd2law is running", path, firstLine(b))
		}
		time.Sleep(10*time.Millisecond + time.Duration(randByte()%16)*time.Millisecond)
	}
}

func unlock(path string) {
	heldMu.Lock()
	defer heldMu.Unlock()
	h := held[path]
	if h == nil {
		return
	}
	if h.depth--; h.depth > 0 {
		return
	}
	delete(held, path)
	// remove the file only while it is still ours (it may have been broken as stale)
	if b, err := os.ReadFile(path); err == nil && tokenOf(b) == h.token {
		_ = retryBusy(func() error { return os.Remove(path) })
	}
}

// windowsBusy reports an error Windows gives for a file another process has
// open or is deleting (access denied, sharing violation), where Unix would
// succeed or report that the file exists: the operation may be retried.
func windowsBusy(err error) bool {
	if runtime.GOOS != "windows" || err == nil {
		return false
	}
	const errorSharingViolation = syscall.Errno(32) // ERROR_SHARING_VIOLATION
	return errors.Is(err, fs.ErrPermission) || errors.Is(err, errorSharingViolation)
}

// retryBusy runs op again for up to a second while Windows reports the file busy.
func retryBusy(op func() error) error {
	err := op()
	for i := 0; i < 100 && windowsBusy(err); i++ {
		time.Sleep(10 * time.Millisecond)
		err = op()
	}
	return err
}

// breakStale removes path if it is older than LockStale. It moves the file
// aside first and puts it back if a fresh lock was moved by mistake (another
// waiter broke the stale one and took the lock in between).
func breakStale(path string) {
	fi, err := os.Stat(path)
	if err != nil || time.Since(fi.ModTime()) < LockStale {
		return
	}
	aside := path + "." + randToken() + ".stale"
	if os.Rename(path, aside) != nil {
		return
	}
	if fi2, err := os.Stat(aside); err == nil && time.Since(fi2.ModTime()) < LockStale {
		_ = os.Link(aside, path) // fails if a newer lock exists: then that one wins
	}
	_ = os.Remove(aside)
}

func tokenOf(b []byte) string {
	l := firstLine(b)
	for i := 0; i < len(l); i++ {
		if l[i] == ' ' {
			return l[:i]
		}
	}
	return l
}

func firstLine(b []byte) string {
	for i, c := range b {
		if c == '\n' {
			return string(b[:i])
		}
	}
	return string(b)
}

func randToken() string {
	var b [8]byte
	_, _ = rand.Read(b[:])
	return hex.EncodeToString(b[:])
}

func randByte() byte {
	var b [1]byte
	_, _ = rand.Read(b[:])
	return b[0]
}
