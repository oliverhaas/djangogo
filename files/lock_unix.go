//go:build linux || darwin || freebsd || netbsd || openbsd || dragonfly

package files

import (
	"errors"
	"io/fs"
	"os"
	"syscall"
)

// lockFile takes an exclusive lock on f, waiting for other holders
// (Django's django.core.files.locks.lock with LOCK_EX).
func lockFile(f *os.File) error {
	return syscall.Flock(int(f.Fd()), syscall.LOCK_EX)
}

// unlockFile releases the lock of lockFile.
func unlockFile(f *os.File) error {
	return syscall.Flock(int(f.Fd()), syscall.LOCK_UN)
}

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
