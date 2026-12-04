//go:build linux || darwin || freebsd || netbsd || openbsd || dragonfly

package files

import (
	"errors"
	"syscall"
	"testing"
)

// Go: djangogo has no public locks module, so the port checks the exclusive
// lock that FileSystemStorage and MoveSafe take while they write a file. Where
// Django's lock returns False for a lock that LOCK_NB cannot take, flock gives
// EWOULDBLOCK.
//
// Ported from Django: tests/files/tests.py::FileTests.test_exclusive_lock
func TestExclusiveLock(t *testing.T) {
	f1, f2 := testImageFile(t, "test.png"), testImageFile(t, "test.png")
	must(t, lockFile(f1))
	if err := syscall.Flock(int(f2.Fd()), syscall.LOCK_EX|syscall.LOCK_NB); !errors.Is(err, syscall.EWOULDBLOCK) {
		t.Errorf("an exclusive lock of the second file = %v, want %v", err, syscall.EWOULDBLOCK)
	}
	if err := syscall.Flock(int(f2.Fd()), syscall.LOCK_SH|syscall.LOCK_NB); !errors.Is(err, syscall.EWOULDBLOCK) {
		t.Errorf("a shared lock of the second file = %v, want %v", err, syscall.EWOULDBLOCK)
	}
	must(t, unlockFile(f1))
}
