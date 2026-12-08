// Package pypath holds Python's posixpath functions that the ports of Django
// code need.
package pypath

import "strings"

// SplitExt is Python's posixpath.splitext. It splits path before the
// extension of its last element. Dots that start the element are no
// extension, so ".hidden" has none.
func SplitExt(path string) (root, ext string) {
	dot := strings.LastIndexByte(path, '.')
	slash := strings.LastIndexByte(path, '/')
	if dot <= slash {
		return path, ""
	}
	for i := slash + 1; i < dot; i++ {
		if path[i] != '.' {
			return path[:dot], path[dot:]
		}
	}
	return path, ""
}
