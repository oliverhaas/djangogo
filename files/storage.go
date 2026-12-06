package files

import (
	"bytes"
	"errors"
	"io"
	"io/fs"
	"strings"
	"time"
	"unicode/utf8"
)

// Storage keeps files under names (Django's
// django.core.files.storage.Storage).
type Storage interface {
	// Open opens the file of name for reading.
	Open(name string) (io.ReadSeekCloser, error)
	// Save stores content under name, or under a free name near it, and
	// returns the name it used. A maxLength above zero limits the length of
	// that name in characters. An empty name takes the one that the Name
	// method of content returns.
	Save(name string, content io.Reader, maxLength int) (string, error)
	// Delete removes the file of name.
	Delete(name string) error
	// Exists reports whether name is taken.
	Exists(name string) (bool, error)
	// ListDir returns the names of the directories and of the files in the
	// directory dir.
	ListDir(dir string) (dirs, files []string, err error)
	// Size returns the size of the file of name in bytes.
	Size(name string) (int64, error)
	// URL returns the URL where a browser fetches the file of name.
	URL(name string) (string, error)
	// AccessedTime, CreatedTime and ModifiedTime return the time of the last
	// access, of the creation and of the last change of the file of name.
	AccessedTime(name string) (time.Time, error)
	CreatedTime(name string) (time.Time, error)
	ModifiedTime(name string) (time.Time, error)
	// ValidName returns name changed into a file name that the storage
	// accepts (Django's get_valid_name).
	ValidName(name string) (string, error)
	// AvailableName returns name, or another name in its directory when name
	// is taken, that is free for new content (Django's get_available_name).
	// A maxLength above zero limits the length of the result in characters.
	AvailableName(name string, maxLength int) (string, error)
	// GenerateFilename returns filename, which can start with directories,
	// with its last element passed through ValidName (Django's
	// generate_filename).
	GenerateFilename(filename string) (string, error)
}

// LocalStorage is a storage whose files have a path in the local file
// system, which Django's Storage.path returns. The other storages have no
// Path method.
type LocalStorage interface {
	Storage
	// Path returns the absolute path of the file of name.
	Path(name string) (string, error)
}

// Creator is a storage that opens a stored file for writing, Django's
// Storage.open with the mode "w". FileSystemStorage and InMemoryStorage are
// Creators.
type Creator interface {
	// Create opens the file of name for writing: it creates the file, or
	// empties the file of a taken name.
	Create(name string) (io.WriteCloser, error)
}

// Saver is a storage that the package function Save stores content on.
type Saver interface {
	// AvailableName is the method of Storage.
	AvailableName(name string, maxLength int) (string, error)
	// SaveFile writes content to the file of name and returns the name of the
	// file (Django's _save). When another file took name in the meantime, it
	// returns an error that matches fs.ErrExist and reads nothing.
	SaveFile(name string, content io.Reader) (string, error)
}

// Save stores content on s and returns the name of the new file (Django's
// Storage.save). An empty name takes the one that the Name method of content
// returns. s.AvailableName turns name into a free name; when the name is
// taken before s.SaveFile creates the file, Save asks s.AvailableName for
// another one. Each name, from the caller, from s.AvailableName and from
// s.SaveFile, goes through ValidateFileName, which accepts directories.
func Save(s Saver, name string, content io.Reader, maxLength int) (string, error) {
	if name == "" {
		if named, ok := content.(interface{ Name() string }); ok {
			name = named.Name()
		}
	}
	if err := ValidateFileName(name, true); err != nil {
		return "", err
	}
	for {
		var err error
		if name, err = s.AvailableName(name, maxLength); err != nil {
			return "", err
		}
		if err := ValidateFileName(name, true); err != nil {
			return "", err
		}
		saved, err := s.SaveFile(name, content)
		if errors.Is(err, fs.ErrExist) {
			// Django asks again without the limit of the length.
			maxLength = 0
			continue
		}
		if err != nil {
			return "", err
		}
		if err := ValidateFileName(saved, true); err != nil {
			return "", err
		}
		return saved, nil
	}
}

// NameChecker is a storage that the package function AvailableName finds a
// free name on.
type NameChecker interface {
	// IsNameAvailable reports whether new content can take name: name is
	// free, and not longer than maxLength characters when maxLength is above
	// zero (Django's is_name_available).
	IsNameAvailable(name string, maxLength int) (bool, error)
	// AlternativeName returns another name for a file whose name is fileRoot
	// followed by fileExt, the extensions with their dots (Django's
	// get_alternative_name).
	AlternativeName(fileRoot, fileExt string) string
}

// AvailableName returns name when s.IsNameAvailable accepts it, and otherwise
// the first name from s.AlternativeName in the same directory that it
// accepts (Django's Storage.get_available_name). With a maxLength above zero
// it shortens the part before the extensions until the name fits. Backslashes
// in name become slashes. A directory named "..", a last element that names
// no file, and a maxLength too short for the extensions give an error that
// matches ErrSuspiciousFileOperation.
func AvailableName(s NameChecker, name string, maxLength int) (string, error) {
	name = strings.ReplaceAll(name, `\`, "/")
	dir, file := splitName(name)
	if hasParentElement(dir) {
		return "", suspicious("Detected path traversal attempt in '%s'", dir)
	}
	if err := ValidateFileName(file, false); err != nil {
		return "", err
	}
	ext := suffixes(file)
	root := strings.TrimSuffix(file, ext)
	for {
		ok, err := s.IsNameAvailable(name, maxLength)
		if err != nil {
			return "", err
		}
		if ok {
			return name, nil
		}
		name = joinName(dir, s.AlternativeName(root, ext))
		if maxLength <= 0 {
			continue
		}
		if truncation := utf8.RuneCountInString(name) - maxLength; truncation > 0 {
			runes := []rune(root)
			root = string(runes[:max(len(runes)-truncation, 0)])
			if root == "" {
				return "", suspicious(`Storage can not find an available filename for "%s". `+
					`Please make sure that the corresponding file field allows sufficient "max_length".`, name)
			}
			name = joinName(dir, s.AlternativeName(root, ext))
		}
	}
}

// nameAvailable reports whether name is not longer than maxLength
// characters, when maxLength is above zero, and s has no file of that name
// (Django's Storage.is_name_available).
func nameAvailable(s interface{ Exists(string) (bool, error) }, name string, maxLength int) (bool, error) {
	if maxLength > 0 && utf8.RuneCountInString(name) > maxLength {
		return false, nil
	}
	exists, err := s.Exists(name)
	return !exists, err
}

// randomAlternative returns fileRoot, an underscore, seven random letters and
// digits, and fileExt (Django's Storage.get_alternative_name).
func randomAlternative(fileRoot, fileExt string) string {
	return fileRoot + "_" + randomString(7) + fileExt
}

// GenerateFilename returns filename with its last element passed through
// s.ValidName, cleaned and with slashes for backslashes (Django's
// Storage.generate_filename). The directories in filename come from the
// upload_to of a file field; one named ".." gives an error that matches
// ErrSuspiciousFileOperation.
func GenerateFilename(s interface{ ValidName(string) (string, error) }, filename string) (string, error) {
	filename = strings.ReplaceAll(filename, `\`, "/")
	dir, file := splitName(filename)
	if hasParentElement(dir) {
		return "", suspicious("Detected path traversal attempt in '%s'", dir)
	}
	valid, err := s.ValidName(file)
	if err != nil {
		return "", err
	}
	return normName(joinName(dir, valid)), nil
}

// ContentFile is content held in memory, with an optional name (Django's
// ContentFile).
type ContentFile struct {
	*bytes.Reader
	name string
}

// NewContentFile returns a ContentFile that reads content. name is the name
// that Save takes when it is given none.
func NewContentFile(content []byte, name string) *ContentFile {
	return &ContentFile{Reader: bytes.NewReader(content), name: name}
}

// Name returns the name of the content.
func (f *ContentFile) Name() string { return f.name }

// ScanLines is a split function for a bufio.Scanner that splits content into
// lines as iterating over a Django File does: a line ends with "\n", "\r\n" or
// a lone "\r", and keeps its ending. The last line has no ending when the
// content does not end with one. bufio.ScanLines, by contrast, drops the
// endings and does not end a line at a lone "\r", the ending of old Mac
// files.
func ScanLines(data []byte, atEOF bool) (advance int, token []byte, err error) {
	i := bytes.IndexAny(data, "\r\n")
	switch {
	case i < 0:
		if atEOF && len(data) > 0 {
			return len(data), data, nil
		}
		// The line goes on in the content still to come.
		return 0, nil, nil
	case data[i] == '\n':
		return i + 1, data[:i+1], nil
	case i+1 < len(data) && data[i+1] == '\n':
		return i + 2, data[:i+2], nil
	case i+1 < len(data) || atEOF:
		return i + 1, data[:i+1], nil
	}
	// The "\n" of a "\r\n" ending can still come.
	return 0, nil, nil
}
