package files

import (
	"bytes"
	"errors"
	"io"
	"io/fs"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"sync"
	"syscall"
	"time"
)

// InMemoryStorage keeps files in memory, for tests (Django's
// InMemoryStorage). The zero value is an empty storage that serves its files
// under MediaURL; use it by pointer. Its methods are safe for concurrent use.
//
// Names resolve as on a FileSystemStorage in MediaRoot, so a name that climbs
// out of it gives an error that matches ErrSuspiciousFileOperation. A name
// that continues below a file gives an error that matches syscall.ENOTDIR,
// where Django raises FileExistsError.
type InMemoryStorage struct {
	// BaseURL is the URL prefix of the files; a missing trailing slash is
	// added. Empty means MediaURL.
	BaseURL string

	mu   sync.Mutex
	root *memNode
}

// memNode is a file or a directory of an InMemoryStorage.
type memNode struct {
	// children holds the entries of a directory; it is nil for a file.
	children map[string]*memNode
	// data is the content of a file.
	data []byte

	created, accessed, modified time.Time
}

// newMemNode returns a file node, or a directory node when dir is set,
// created now.
func newMemNode(dir bool) *memNode {
	now := time.Now()
	n := &memNode{created: now, accessed: now, modified: now}
	if dir {
		n.children = map[string]*memNode{}
	}
	return n
}

// isDir reports whether the node is a directory.
func (n *memNode) isDir() bool { return n.children != nil }

// touch sets the access and the modification time of the node to now.
func (n *memNode) touch() {
	n.accessed = time.Now()
	n.modified = n.accessed
}

// memParts returns the elements of name relative to the location of the
// storage, which is MediaRoot. A name outside it gives an error that matches
// ErrSuspiciousFileOperation.
func memParts(name string) ([]string, error) {
	location, err := filepath.Abs(CurrentConfig().MediaRoot)
	if err != nil {
		return nil, err
	}
	full, err := safeJoin(location, name)
	if err != nil {
		return nil, err
	}
	rel, err := filepath.Rel(location, full)
	if err != nil {
		return nil, err
	}
	if rel == "." {
		return nil, nil
	}
	return strings.Split(filepath.ToSlash(rel), "/"), nil
}

// notDir returns the error for a name that continues below a file.
func notDir(name string) error {
	return &fs.PathError{Op: "resolve", Path: name, Err: syscall.ENOTDIR}
}

// resolve returns the node of name, or nil when it is missing. With create,
// it creates the missing directories and, when file is set, a missing last
// element as a file; each directory it passes then counts as accessed and
// modified, as in Django. The caller holds s.mu.
func (s *InMemoryStorage) resolve(name string, create, file bool) (*memNode, error) {
	parts, err := memParts(name)
	if err != nil {
		return nil, err
	}
	if s.root == nil {
		s.root = newMemNode(true)
	}
	node := s.root
	for i, part := range parts {
		if !node.isDir() {
			return nil, notDir(name)
		}
		child := node.children[part]
		if create {
			node.touch()
			if child == nil {
				child = newMemNode(!file || i < len(parts)-1)
				node.children[part] = child
			}
		}
		if child == nil {
			return nil, nil
		}
		node = child
	}
	return node, nil
}

// resolveExisting returns the node of name, or an error that matches
// fs.ErrNotExist when it is missing. The caller holds s.mu.
func (s *InMemoryStorage) resolveExisting(op, name string) (*memNode, error) {
	node, err := s.resolve(name, false, false)
	if err != nil {
		return nil, err
	}
	if node == nil {
		return nil, &fs.PathError{Op: op, Path: name, Err: fs.ErrNotExist}
	}
	return node, nil
}

// Open opens the file of name for reading. The reader holds the content at
// the time of the call.
func (s *InMemoryStorage) Open(name string) (io.ReadSeekCloser, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	node, err := s.resolveExisting("open", name)
	if err != nil {
		return nil, err
	}
	if node.isDir() {
		return nil, &fs.PathError{Op: "open", Path: name, Err: syscall.EISDIR}
	}
	node.accessed = time.Now()
	return nopCloser{bytes.NewReader(slices.Clone(node.data))}, nil
}

// nopCloser is a reader whose Close does nothing.
type nopCloser struct{ io.ReadSeeker }

// Close does nothing.
func (nopCloser) Close() error { return nil }

// Create opens the file of name for writing, as Django's open with the
// mode "w" does: it creates the file and its directories, or empties the
// file of a taken name.
func (s *InMemoryStorage) Create(name string) (io.WriteCloser, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	node, err := s.resolve(name, true, true)
	if err != nil {
		return nil, err
	}
	if node.isDir() {
		return nil, &fs.PathError{Op: "open", Path: name, Err: syscall.EISDIR}
	}
	node.data = nil
	node.touch()
	return &memWriter{s: s, node: node}, nil
}

// memWriter appends to a file of an InMemoryStorage.
type memWriter struct {
	s    *InMemoryStorage
	node *memNode
}

// Write appends p to the file.
func (w *memWriter) Write(p []byte) (int, error) {
	w.s.mu.Lock()
	defer w.s.mu.Unlock()
	w.node.data = append(w.node.data, p...)
	w.node.modified = time.Now()
	return len(p), nil
}

// Close does nothing.
func (w *memWriter) Close() error { return nil }

// Save stores content and returns the name of the new file; see the package
// function Save.
func (s *InMemoryStorage) Save(name string, content io.Reader, maxLength int) (string, error) {
	return Save(s, name, content, maxLength)
}

// SaveFile stores content as the file of name, creating its directories, and
// returns the name (Django's _save). Content in a temporary file, such as
// that of a TemporaryUploadedFile, has the file removed afterwards. A taken
// name gives an error that matches fs.ErrExist.
func (s *InMemoryStorage) SaveFile(name string, content io.Reader) (string, error) {
	data, err := io.ReadAll(content)
	if err != nil {
		return "", err
	}
	parts, err := memParts(name)
	if err != nil {
		return "", err
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	if node, err := s.resolve(name, false, false); err != nil {
		return "", err
	} else if node != nil {
		return "", &fs.PathError{Op: "save", Path: name, Err: fs.ErrExist}
	}
	node, err := s.resolve(name, true, true)
	if err != nil {
		return "", err
	}
	node.data = data
	if tmp := temporaryFilePath(content); tmp != "" {
		if err := os.Remove(tmp); err != nil && !errors.Is(err, fs.ErrNotExist) {
			return "", err
		}
	}
	return strings.Join(parts, "/"), nil
}

// Delete removes the file or the directory tree of name. A missing name is no
// error.
func (s *InMemoryStorage) Delete(name string) error {
	parts, err := memParts(name)
	if err != nil || len(parts) == 0 {
		return err
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	dir, err := s.resolve(strings.Join(parts[:len(parts)-1], "/"), false, false)
	if err != nil || dir == nil {
		return err
	}
	if !dir.isDir() {
		return notDir(name)
	}
	last := parts[len(parts)-1]
	if _, ok := dir.children[last]; ok {
		dir.touch()
		delete(dir.children, last)
	}
	return nil
}

// Exists reports whether a file or a directory has the name.
func (s *InMemoryStorage) Exists(name string) (bool, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	node, err := s.resolve(name, false, false)
	return node != nil, err
}

// ListDir returns the sorted names of the directories and of the files in
// the directory dir.
func (s *InMemoryStorage) ListDir(dir string) (dirs, files []string, err error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	node, err := s.resolveExisting("listdir", dir)
	if err != nil {
		return nil, nil, err
	}
	if !node.isDir() {
		return nil, nil, notDir(dir)
	}
	dirs, files = []string{}, []string{}
	for name, child := range node.children {
		if child.isDir() {
			dirs = append(dirs, name)
		} else {
			files = append(files, name)
		}
	}
	slices.Sort(dirs)
	slices.Sort(files)
	return dirs, files, nil
}

// Size returns the size of the file of name in bytes.
func (s *InMemoryStorage) Size(name string) (int64, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	node, err := s.resolveExisting("size", name)
	if err != nil {
		return 0, err
	}
	if node.isDir() {
		return 0, &fs.PathError{Op: "size", Path: name, Err: syscall.EISDIR}
	}
	node.accessed = time.Now()
	return int64(len(node.data)), nil
}

// URL returns the URL of the file of name: the base URL followed by the
// percent-encoded name without leading slashes.
func (s *InMemoryStorage) URL(name string) (string, error) {
	return fileURL(baseURLOr(s.BaseURL), name), nil
}

// AccessedTime returns the time of the last access to the file or the
// directory of name, in UTC when UseTZ is set and in Location otherwise.
func (s *InMemoryStorage) AccessedTime(name string) (time.Time, error) {
	return s.nodeTime(name, func(n *memNode) time.Time { return n.accessed })
}

// CreatedTime returns the time of the creation of the file or the directory
// of name, in UTC when UseTZ is set and in Location otherwise.
func (s *InMemoryStorage) CreatedTime(name string) (time.Time, error) {
	return s.nodeTime(name, func(n *memNode) time.Time { return n.created })
}

// ModifiedTime returns the time of the last change of the file or the
// directory of name, in UTC when UseTZ is set and in Location otherwise.
func (s *InMemoryStorage) ModifiedTime(name string) (time.Time, error) {
	return s.nodeTime(name, func(n *memNode) time.Time { return n.modified })
}

// nodeTime returns the time that get reads from the node of name, in the
// time zone of the configuration.
func (s *InMemoryStorage) nodeTime(name string, get func(*memNode) time.Time) (time.Time, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	node, err := s.resolveExisting("stat", name)
	if err != nil {
		return time.Time{}, err
	}
	return inZone(get(node)), nil
}

// ValidName returns name as GetValidFilename changes it.
func (s *InMemoryStorage) ValidName(name string) (string, error) {
	return GetValidFilename(name)
}

// AvailableName returns a free name for new content; see the package
// function AvailableName.
func (s *InMemoryStorage) AvailableName(name string, maxLength int) (string, error) {
	return AvailableName(s, name, maxLength)
}

// IsNameAvailable reports whether name is free and fits maxLength, when that
// is above zero.
func (s *InMemoryStorage) IsNameAvailable(name string, maxLength int) (bool, error) {
	return nameAvailable(s, name, maxLength)
}

// AlternativeName returns fileRoot, an underscore, seven random letters and
// digits, and fileExt.
func (s *InMemoryStorage) AlternativeName(fileRoot, fileExt string) string {
	return randomAlternative(fileRoot, fileExt)
}

// GenerateFilename returns filename with a valid last element; see the
// package function GenerateFilename.
func (s *InMemoryStorage) GenerateFilename(filename string) (string, error) {
	return GenerateFilename(s, filename)
}
