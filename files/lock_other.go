//go:build !(linux || darwin || freebsd || netbsd || openbsd || dragonfly)

package files

import "os"

// Lock takes no lock on this system and reports false, as Django's lock
// does without fcntl.
func Lock(*os.File, LockFlags) (bool, error) { return false, nil }

// Unlock releases nothing on this system.
func Unlock(*os.File) error { return nil }

// lockFile takes no lock on this system.
func lockFile(*os.File) error { return nil }

// unlockFile releases nothing on this system.
func unlockFile(*os.File) error { return nil }

// matchGroup leaves the group of the file alone on this system.
func matchGroup(_, _ string) error { return nil }
