package files

import (
	"errors"
	"io/fs"
	"os"
	"time"
)

// The file operations of MoveSafe that tests make fail.
var (
	// rename is os.Rename.
	rename = os.Rename
	// copyStat gives dst the permission bits and the modification time of
	// src (Python's shutil.copystat).
	copyStat = func(src, dst string) error {
		info, err := os.Stat(src)
		if err != nil {
			return err
		}
		if err := os.Chmod(dst, info.Mode().Perm()); err != nil {
			return err
		}
		return os.Chtimes(dst, time.Time{}, info.ModTime())
	}
	// copyMode gives dst the permission bits of src (Python's
	// shutil.copymode).
	copyMode = func(src, dst string) error {
		info, err := os.Stat(src)
		if err != nil {
			return err
		}
		return os.Chmod(dst, info.Mode().Perm())
	}
)

// MoveSafe moves the file oldName to newName (Django's file_move_safe). It
// renames the file, and copies the content when the rename fails, as it
// does across file systems. A file at newName gives an error that matches
// fs.ErrExist, unless allowOverwrite is set; the overwritten file then
// gets the new content only. When oldName and newName are the same file,
// MoveSafe does nothing.
func MoveSafe(oldName, newName string, allowOverwrite bool) error {
	if same, err := sameFile(oldName, newName); err == nil && same {
		return nil
	}
	if !allowOverwrite {
		if _, err := os.Lstat(newName); err == nil {
			return &fs.PathError{Op: "move", Path: newName, Err: fs.ErrExist}
		}
	}
	if rename(oldName, newName) == nil {
		return nil
	}
	if err := copyFile(oldName, newName, allowOverwrite); err != nil {
		return err
	}
	// Some file systems, such as CIFS, refuse the metadata of another file
	// system; the content is moved all the same.
	if err := copyStat(oldName, newName); errors.Is(err, fs.ErrPermission) {
		if err := copyMode(oldName, newName); err != nil && !errors.Is(err, fs.ErrPermission) {
			return err
		}
	} else if err != nil {
		return err
	}
	return os.Remove(oldName)
}

// sameFile reports whether the files a and b are the same file.
func sameFile(a, b string) (bool, error) {
	infoA, err := os.Stat(a)
	if err != nil {
		return false, err
	}
	infoB, err := os.Stat(b)
	if err != nil {
		return false, err
	}
	return os.SameFile(infoA, infoB), nil
}

// copyFile copies the content of src to dst under an exclusive lock. dst
// is truncated first; without allowOverwrite a file at dst gives an error
// that matches fs.ErrExist.
func copyFile(src, dst string, allowOverwrite bool) error {
	in, err := os.Open(src)
	if err != nil {
		return err
	}
	defer func() { _ = in.Close() }()
	flags := os.O_WRONLY | os.O_CREATE | os.O_TRUNC
	if !allowOverwrite {
		flags |= os.O_EXCL
	}
	out, err := os.OpenFile(dst, flags, 0o666)
	if err != nil {
		return err
	}
	return writeLocked(out, in)
}
