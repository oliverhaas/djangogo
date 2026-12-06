//go:build linux || darwin || freebsd || netbsd || openbsd || dragonfly

package files

import (
	"errors"
	"io/fs"
	"os"
	"syscall"
)

// Lock takes an advisory lock on f, Django's django.core.files.locks.lock:
// LockSH for a shared lock or LockEX for an exclusive one, waiting for
// other holders unless LockNB is set. It reports whether it took the lock:
// false when LockNB finds the file locked. On a system without flock, such
// as Windows, it takes no lock and reports false.
func Lock(f *os.File, flags LockFlags) (bool, error) {
	how := syscall.LOCK_SH
	if flags&LockEX != 0 {
		how = syscall.LOCK_EX
	}
	if flags&LockNB != 0 {
		how |= syscall.LOCK_NB
	}
	if err := syscall.Flock(int(f.Fd()), how); err != nil {
		if errors.Is(err, syscall.EWOULDBLOCK) {
			return false, nil
		}
		return false, err
	}
	return true, nil
}

// Unlock releases the lock that Lock took on f, Django's locks.unlock.
func Unlock(f *os.File) error {
	return syscall.Flock(int(f.Fd()), syscall.LOCK_UN)
}

// lockFile takes an exclusive lock on f, waiting for other holders.
func lockFile(f *os.File) error {
	_, err := Lock(f, LockEX)
	return err
}

// unlockFile releases the lock of lockFile.
func unlockFile(f *os.File) error { return Unlock(f) }

// matchGroup gives the file at path the group of the directory location
// when they differ, as Django's _ensure_location_group_id does. A missing
// permission is no error.
func matchGroup(path, location string) error {
	fileInfo, err := os.Stat(path)
	if err != nil {
		return err
	}
	locInfo, err := os.Stat(location)
	if err != nil {
		return err
	}
	fileStat, ok1 := fileInfo.Sys().(*syscall.Stat_t)
	locStat, ok2 := locInfo.Sys().(*syscall.Stat_t)
	if !ok1 || !ok2 || fileStat.Gid == locStat.Gid {
		return nil
	}
	if err := os.Chown(path, -1, int(locStat.Gid)); err != nil && !errors.Is(err, fs.ErrPermission) {
		return err
	}
	return nil
}
