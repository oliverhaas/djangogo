package files

import (
	"errors"
	"fmt"
	"io"
	"io/fs"
	"os"
	"path/filepath"
	"syscall"
	"time"
	"unicode/utf8"
)

// errNoName is Django's error for a Delete without a name, which would
// remove the location itself.
var errNoName = errors.New("The name must be given to delete().") //nolint:revive,staticcheck // Django's message

// FileSystemStorage keeps files in a directory of the local file system
// (Django's FileSystemStorage). The zero value keeps them in the MediaRoot
// of the configuration and serves them under MediaURL. A field left empty
// takes the setting at each call, so a later Configure applies to it.
type FileSystemStorage struct {
	// Location is the directory of the files. Empty means MediaRoot, and an
	// empty MediaRoot the current directory.
	Location string
	// BaseURL is the URL prefix of the files; a missing trailing slash is
	// added. Empty means MediaURL.
	BaseURL string
	// FilePermissionsMode is the mode of a saved file. Zero means
	// FileUploadPermissions, and a zero FileUploadPermissions the mode 0o666
	// less the umask.
	FilePermissionsMode fs.FileMode
	// DirectoryPermissionsMode is the mode of each directory that Save
	// creates. Zero means FileUploadDirectoryPermissions, and a zero
	// FileUploadDirectoryPermissions the mode 0o777 less the umask.
	DirectoryPermissionsMode fs.FileMode
	// AllowOverwrite makes Save replace the file of a taken name instead of
	// choosing a free name.
	AllowOverwrite bool
}

// location returns the absolute directory of the files (Django's location).
func (s *FileSystemStorage) location() string {
	loc := s.Location
	if loc == "" {
		loc = CurrentConfig().MediaRoot
	}
	abs, err := filepath.Abs(loc)
	if err != nil {
		return loc
	}
	return abs
}

// fileMode returns the mode of a saved file; zero leaves the mode that
// os.OpenFile gives.
func (s *FileSystemStorage) fileMode() fs.FileMode {
	if s.FilePermissionsMode != 0 {
		return s.FilePermissionsMode
	}
	return CurrentConfig().FileUploadPermissions
}

// dirMode returns the mode of a created directory; zero leaves the mode that
// os.MkdirAll gives.
func (s *FileSystemStorage) dirMode() fs.FileMode {
	if s.DirectoryPermissionsMode != 0 {
		return s.DirectoryPermissionsMode
	}
	return CurrentConfig().FileUploadDirectoryPermissions
}

// Path returns the absolute path of the file of name. A name outside the
// location gives an error that matches ErrSuspiciousFileOperation.
func (s *FileSystemStorage) Path(name string) (string, error) {
	return safeJoin(s.location(), name)
}

// Open opens the file of name for reading.
func (s *FileSystemStorage) Open(name string) (io.ReadSeekCloser, error) {
	p, err := s.Path(name)
	if err != nil {
		return nil, err
	}
	return os.Open(p)
}

// Create opens the file of name for writing, as Django's open with the mode
// "w" does: it creates the file, or empties the file of a taken name. Unlike
// SaveFile, it creates no directories and keeps the permissions of a file
// that exists.
func (s *FileSystemStorage) Create(name string) (io.WriteCloser, error) {
	p, err := s.Path(name)
	if err != nil {
		return nil, err
	}
	return os.OpenFile(p, os.O_WRONLY|os.O_CREATE|os.O_TRUNC, 0o666)
}

// Save stores content and returns the name of the new file; see the package
// function Save.
func (s *FileSystemStorage) Save(name string, content io.Reader, maxLength int) (string, error) {
	return Save(s, name, content, maxLength)
}

// SaveFile writes content to the file of name, creating its directories, and
// returns the name relative to the location (Django's _save). Content in a
// temporary file, such as that of a TemporaryUploadedFile, is moved with
// MoveSafe instead. Without AllowOverwrite a file that exists gives an
// error that matches fs.ErrExist; a file in place of the directory of the
// new file gives one that matches syscall.ENOTDIR. A file that SaveFile
// created and could not fill is removed.
func (s *FileSystemStorage) SaveFile(name string, content io.Reader) (string, error) {
	full, err := s.Path(name)
	if err != nil {
		return "", err
	}
	dir := filepath.Dir(full)
	if mode := s.dirMode(); mode != 0 {
		err = mkdirAllMode(dir, mode)
	} else {
		err = os.MkdirAll(dir, 0o777)
	}
	if err != nil {
		if info, statErr := os.Stat(dir); statErr == nil && !info.IsDir() {
			// Django raises a FileExistsError; fs.ErrExist would tell Save
			// that another file took the name.
			return "", &messageError{msg: fmt.Sprintf("%s exists and is not a directory.", dir), kind: syscall.ENOTDIR}
		}
		return "", err
	}
	if tmp := temporaryFilePath(content); tmp != "" {
		if err := MoveSafe(tmp, full, s.AllowOverwrite); err != nil {
			return "", err
		}
	} else if err := s.writeFile(full, content); err != nil {
		return "", err
	}
	if mode := s.fileMode(); mode != 0 {
		if err := os.Chmod(full, mode); err != nil {
			return "", err
		}
	}
	if err := matchGroup(full, s.location()); err != nil {
		return "", err
	}
	rel, err := filepath.Rel(s.location(), full)
	if err != nil {
		return "", err
	}
	return filepath.ToSlash(rel), nil
}

// writeFile writes content to the new file full. Without AllowOverwrite a
// file that exists gives an error that matches fs.ErrExist, and a file that
// writeFile created and could not fill is removed.
func (s *FileSystemStorage) writeFile(full string, content io.Reader) error {
	flags := os.O_WRONLY | os.O_CREATE | os.O_EXCL
	if s.AllowOverwrite {
		flags = os.O_WRONLY | os.O_CREATE | os.O_TRUNC
	}
	f, err := os.OpenFile(full, flags, 0o666)
	if err != nil {
		return err
	}
	if err := writeLocked(f, content); err != nil {
		if !s.AllowOverwrite {
			_ = os.Remove(full)
		}
		return err
	}
	return nil
}

// writeLocked copies content to f under an exclusive lock and closes f.
func writeLocked(f *os.File, content io.Reader) error {
	if err := lockFile(f); err != nil {
		_ = f.Close()
		return err
	}
	_, err := io.Copy(f, content)
	unlockErr := unlockFile(f)
	closeErr := f.Close()
	return errors.Join(err, unlockErr, closeErr)
}

// mkdir is os.Mkdir; a test replaces it to create a directory between the
// check and the mkdir of mkdirAllMode, as another process does.
var mkdir = os.Mkdir

// mkdirAllMode creates dir and its missing parents, each with mode exactly,
// whatever the umask (Django's django.utils._os.safe_makedirs with
// exist_ok). A file at dir gives an error that matches fs.ErrExist, a file
// in place of a parent one that matches syscall.ENOTDIR.
func mkdirAllMode(dir string, mode fs.FileMode) error {
	dir = filepath.Clean(dir)
	if info, err := os.Stat(dir); err == nil {
		if info.IsDir() {
			return nil
		}
		return &fs.PathError{Op: "mkdir", Path: dir, Err: syscall.EEXIST}
	}
	if parent := filepath.Dir(dir); parent != dir {
		if _, err := os.Stat(parent); errors.Is(err, fs.ErrNotExist) {
			if err := mkdirAllMode(parent, mode); err != nil {
				return err
			}
		}
	}
	if err := mkdir(dir, mode); err != nil {
		// Another process created it in the meantime.
		if info, statErr := os.Stat(dir); statErr == nil && info.IsDir() {
			return nil
		}
		return err
	}
	return os.Chmod(dir, mode)
}

// Delete removes the file or the empty directory of name. A missing file is
// no error. An empty name is an error.
func (s *FileSystemStorage) Delete(name string) error {
	if name == "" {
		return errNoName
	}
	p, err := s.Path(name)
	if err != nil {
		return err
	}
	if err := os.Remove(p); err != nil && !errors.Is(err, fs.ErrNotExist) {
		return err
	}
	return nil
}

// Exists reports whether a file, a directory or a symbolic link, even a
// broken one, has the name.
func (s *FileSystemStorage) Exists(name string) (bool, error) {
	p, err := s.Path(name)
	if err != nil {
		return false, err
	}
	_, err = os.Lstat(p)
	return err == nil, nil
}

// ListDir returns the names of the directories and of the files in the
// directory dir. A symbolic link to a directory counts as a directory.
func (s *FileSystemStorage) ListDir(dir string) (dirs, files []string, err error) {
	p, err := s.Path(dir)
	if err != nil {
		return nil, nil, err
	}
	entries, err := os.ReadDir(p)
	if err != nil {
		return nil, nil, err
	}
	dirs, files = []string{}, []string{}
	for _, entry := range entries {
		isDir := entry.IsDir()
		if entry.Type()&fs.ModeSymlink != 0 {
			info, err := os.Stat(filepath.Join(p, entry.Name()))
			isDir = err == nil && info.IsDir()
		}
		if isDir {
			dirs = append(dirs, entry.Name())
		} else {
			files = append(files, entry.Name())
		}
	}
	return dirs, files, nil
}

// Size returns the size of the file of name in bytes.
func (s *FileSystemStorage) Size(name string) (int64, error) {
	info, err := s.stat(name)
	if err != nil {
		return 0, err
	}
	return info.Size(), nil
}

// URL returns the URL of the file of name: the base URL followed by the
// percent-encoded name without leading slashes.
func (s *FileSystemStorage) URL(name string) (string, error) {
	return fileURL(baseURLOr(s.BaseURL), name), nil
}

// AccessedTime returns the time of the last access to the file of name, in
// UTC when UseTZ is set and in Location otherwise.
func (s *FileSystemStorage) AccessedTime(name string) (time.Time, error) {
	return s.fileTime(name, accessTime)
}

// CreatedTime returns the time of the last change of the status of the file
// of name, which Django reads as the creation time, in UTC when UseTZ is set
// and in Location otherwise.
func (s *FileSystemStorage) CreatedTime(name string) (time.Time, error) {
	return s.fileTime(name, changeTime)
}

// ModifiedTime returns the time of the last change of the content of the
// file of name, in UTC when UseTZ is set and in Location otherwise.
func (s *FileSystemStorage) ModifiedTime(name string) (time.Time, error) {
	return s.fileTime(name, fs.FileInfo.ModTime)
}

// fileTime returns the time that get reads from the status of the file of
// name, in the time zone of the configuration.
func (s *FileSystemStorage) fileTime(name string, get func(fs.FileInfo) time.Time) (time.Time, error) {
	info, err := s.stat(name)
	if err != nil {
		return time.Time{}, err
	}
	return inZone(get(info)), nil
}

// stat returns the status of the file of name, following symbolic links.
func (s *FileSystemStorage) stat(name string) (fs.FileInfo, error) {
	p, err := s.Path(name)
	if err != nil {
		return nil, err
	}
	return os.Stat(p)
}

// ValidName returns name as GetValidFilename changes it.
func (s *FileSystemStorage) ValidName(name string) (string, error) {
	return GetValidFilename(name)
}

// AvailableName returns a free name for new content; see the package
// function AvailableName. With AllowOverwrite every name that fits
// maxLength is free.
func (s *FileSystemStorage) AvailableName(name string, maxLength int) (string, error) {
	return AvailableName(s, name, maxLength)
}

// IsNameAvailable reports whether name fits maxLength, when that is above
// zero, and is free or AllowOverwrite is set.
func (s *FileSystemStorage) IsNameAvailable(name string, maxLength int) (bool, error) {
	if s.AllowOverwrite {
		return maxLength <= 0 || utf8.RuneCountInString(name) <= maxLength, nil
	}
	return nameAvailable(s, name, maxLength)
}

// AlternativeName returns fileRoot, an underscore, seven random letters and
// digits, and fileExt. With AllowOverwrite it returns fileRoot and fileExt
// unchanged, as only the length of a name can make it unavailable.
func (s *FileSystemStorage) AlternativeName(fileRoot, fileExt string) string {
	if s.AllowOverwrite {
		return fileRoot + fileExt
	}
	return randomAlternative(fileRoot, fileExt)
}

// GenerateFilename returns filename with a valid last element; see the
// package function GenerateFilename.
func (s *FileSystemStorage) GenerateFilename(filename string) (string, error) {
	return GenerateFilename(s, filename)
}
