//go:build !linux && !darwin

package files

import (
	"io/fs"
	"time"
)

// accessTime returns the time of the last change of the content, as the
// time of the last access is not read on this system.
func accessTime(info fs.FileInfo) time.Time { return info.ModTime() }

// changeTime returns the time of the last change of the content, as the
// time of the last change of the status is not read on this system.
func changeTime(info fs.FileInfo) time.Time { return info.ModTime() }
