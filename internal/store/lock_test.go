package store

import (
	"bytes"
	"os"
	"os/exec"
	"path/filepath"
	"strconv"
	"strings"
	"testing"
	"time"
)

// TestLockHelper is run as a separate process by TestLockAcrossProcesses.
func TestLockHelper(t *testing.T) {
	dir := os.Getenv("WD2LAW_LOCK_DIR")
	if dir == "" {
		t.Skip("helper process only")
	}
	counter := filepath.Join(dir, "counter")
	for i := 0; i < 25; i++ {
		unlock, err := Lock(filepath.Join(dir, "x.lock"))
		if err != nil {
			t.Fatal(err)
		}
		b, _ := os.ReadFile(counter)
		n, _ := strconv.Atoi(strings.TrimSpace(string(b)))
		time.Sleep(time.Millisecond) // widen the window a missing lock would lose updates in
		if err := WriteFileRaw(counter, []byte(strconv.Itoa(n+1))); err != nil {
			t.Fatal(err)
		}
		unlock()
	}
}

func TestLockAcrossProcesses(t *testing.T) {
	dir := t.TempDir()
	const procs = 4
	cmds := make([]*exec.Cmd, procs)
	outs := make([]bytes.Buffer, procs)
	for i := range cmds {
		cmds[i] = exec.Command(os.Args[0], "-test.run=^TestLockHelper$", "-test.v")
		cmds[i].Env = append(os.Environ(), "WD2LAW_LOCK_DIR="+dir)
		cmds[i].Stdout, cmds[i].Stderr = &outs[i], &outs[i]
		if err := cmds[i].Start(); err != nil {
			t.Fatal(err)
		}
	}
	for i, c := range cmds {
		if err := c.Wait(); err != nil {
			t.Fatalf("helper %d: %v\n%s", i, err, outs[i].String())
		}
	}
	b, _ := os.ReadFile(filepath.Join(dir, "counter"))
	if got := strings.TrimSpace(string(b)); got != strconv.Itoa(procs*25) {
		t.Fatalf("counter = %s, want %d: the lock let writers interleave", got, procs*25)
	}
	if left, _ := filepath.Glob(filepath.Join(dir, "*.tmp")); len(left) > 0 {
		t.Fatalf("temp files left: %v", left)
	}
	if _, err := os.Stat(filepath.Join(dir, "x.lock")); !os.IsNotExist(err) {
		t.Fatalf("lock file left: %v", err)
	}
}

func TestLockReentrantAndStale(t *testing.T) {
	path := filepath.Join(t.TempDir(), "x.lock")
	u1, err := Lock(path)
	if err != nil {
		t.Fatal(err)
	}
	u2, err := Lock(path) // nested in the same process
	if err != nil {
		t.Fatal(err)
	}
	u2()
	if _, err := os.Stat(path); err != nil {
		t.Fatal("inner unlock released the outer lock")
	}
	u1()
	if _, err := os.Stat(path); !os.IsNotExist(err) {
		t.Fatal("lock not released")
	}

	oldWait, oldStale := LockWait, LockStale
	defer func() { LockWait, LockStale = oldWait, oldStale }()
	LockWait, LockStale = 200*time.Millisecond, time.Minute

	// a live lock of another process makes Lock wait, then fail
	if err := os.WriteFile(path, []byte("other pid 1\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	if _, err := Lock(path); err == nil || !strings.Contains(err.Error(), "is locked") {
		t.Fatalf("live lock: %v", err)
	}

	// a lock older than LockStale is broken
	old := time.Now().Add(-2 * time.Minute)
	if err := os.Chtimes(path, old, old); err != nil {
		t.Fatal(err)
	}
	u, err := Lock(path)
	if err != nil {
		t.Fatalf("stale lock not broken: %v", err)
	}
	// releasing does not remove a lock file that is no longer ours
	if err := os.WriteFile(path, []byte("other pid 2\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	u()
	if b, _ := os.ReadFile(path); !strings.HasPrefix(string(b), "other") {
		t.Fatal("unlock removed another holder's lock")
	}
}
