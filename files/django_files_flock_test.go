//go:build linux || darwin || freebsd || netbsd || openbsd || dragonfly

package files

import (
	"os"
	"testing"
)

// assertLock checks the result of a Lock of f.
func assertLock(t *testing.T, f *os.File, got bool, err error, want bool) {
	t.Helper()
	if err != nil || got != want {
		t.Errorf("Lock(%s) = %v, %v; want %v", f.Name(), got, err, want)
	}
}

// Ported from Django: tests/files/tests.py::FileTests.test_exclusive_lock
func TestExclusiveLock(t *testing.T) {
	f1, f2 := testImageFile(t, "test.png"), testImageFile(t, "test.png")
	got, err := Lock(f1, LockEX)
	assertLock(t, f1, got, err, true)
	got, err = Lock(f2, LockEX|LockNB)
	assertLock(t, f2, got, err, false)
	got, err = Lock(f2, LockSH|LockNB)
	assertLock(t, f2, got, err, false)
	must(t, Unlock(f1))
}

// Ported from Django: tests/files/tests.py::FileTests.test_shared_lock
func TestSharedLock(t *testing.T) {
	f1, f2 := testImageFile(t, "test.png"), testImageFile(t, "test.png")
	got, err := Lock(f1, LockSH)
	assertLock(t, f1, got, err, true)
	got, err = Lock(f2, LockSH|LockNB)
	assertLock(t, f2, got, err, true)
	must(t, Unlock(f1))
	must(t, Unlock(f2))
}

// No Django test exists for the lock that FileSystemStorage takes while it
// writes a file: lockFile takes an exclusive one.
func TestLockFileIsExclusive(t *testing.T) {
	f1, f2 := testImageFile(t, "test.png"), testImageFile(t, "test.png")
	must(t, lockFile(f1))
	got, err := Lock(f2, LockSH|LockNB)
	assertLock(t, f2, got, err, false)
	must(t, unlockFile(f1))
	got, err = Lock(f2, LockSH|LockNB)
	assertLock(t, f2, got, err, true)
	must(t, Unlock(f2))
}
