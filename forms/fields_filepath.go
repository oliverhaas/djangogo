package forms

import (
	"os"
	"path/filepath"
	"regexp"
	"slices"
	"strings"
)

// FilePathField is a ChoiceField whose choices are the files or the folders
// in a directory (Django's forms.FilePathField). The value of a choice is
// the directory joined with the name of the entry; the label is the name,
// and with Recursive the path below the directory. NewFilePathField reads
// the choices once.
type FilePathField struct {
	ChoiceField
	// Path is the directory whose entries are the choices.
	Path string
	// Match keeps only the entries whose name it matches; nil keeps all.
	Match *regexp.Regexp
	// Recursive also offers the entries of the subdirectories.
	Recursive bool
	// AllowFiles offers the files.
	AllowFiles bool
	// AllowFolders offers the folders.
	AllowFolders bool
}

// NewFilePathField returns a FilePathField for the directory path. It reads
// the options Match, Recursive, AllowFiles and AllowFolders beside the
// common ones; it offers files unless AllowFiles(false) is given. It
// returns the error of reading a directory. Django skips the subdirectories
// that it cannot read in recursive mode; NewFilePathField reports them.
func NewFilePathField(path string, opts ...FieldOption) (*FilePathField, error) {
	o := collectOptions(opts)
	f := &FilePathField{
		Path:         path,
		Match:        o.match,
		Recursive:    o.recursive,
		AllowFiles:   o.allowFiles == nil || *o.allowFiles,
		AllowFolders: o.allowFolders,
	}
	f.init(f, Select{}, map[string]string{"invalid_choice": invalidChoiceMessage}, o)
	read := f.scan
	if f.Recursive {
		read = f.walk
	}
	found, err := read()
	if err != nil {
		return nil, err
	}
	if !f.Required {
		found = slices.Insert(found, 0, Choice{Value: "", Label: EmptyChoiceLabel})
	}
	f.Choices = found
	return f, nil
}

// Match keeps only the entries of a FilePathField whose name re matches
// (match=).
func Match(re *regexp.Regexp) FieldOption {
	return func(o *fieldOptions) { o.match = re }
}

// Recursive makes a FilePathField also offer the entries of the
// subdirectories (recursive=True).
func Recursive() FieldOption {
	return func(o *fieldOptions) { o.recursive = true }
}

// AllowFiles sets whether a FilePathField offers files (allow_files=); it
// does by default.
func AllowFiles(allow bool) FieldOption {
	return func(o *fieldOptions) { o.allowFiles = &allow }
}

// AllowFolders makes a FilePathField offer folders (allow_folders=True).
func AllowFolders() FieldOption {
	return func(o *fieldOptions) { o.allowFolders = true }
}

// matches reports whether the field offers an entry with the name.
func (f *FilePathField) matches(name string) bool {
	return f.Match == nil || f.Match.MatchString(name)
}

// scan returns the choices of the entries of Path, sorted by name.
func (f *FilePathField) scan() ([]Choice, error) {
	entries, err := os.ReadDir(f.Path)
	if err != nil {
		return nil, err
	}
	var choices []Choice
	for _, e := range entries {
		t := entryType(f.Path, e)
		if (f.AllowFiles && t.IsRegular() || f.AllowFolders && t.IsDir()) && f.matches(e.Name()) {
			choices = append(choices, Choice{Value: joinPath(f.Path, e.Name()), Label: e.Name()})
		}
	}
	return choices, nil
}

// walkedDir is a directory that walk visited, with the names of its
// subdirectories and of its other entries, as Python's os.walk yields it.
type walkedDir struct {
	root         string
	dirs, others []string
}

// walk returns the choices of the entries of Path and of its
// subdirectories: for each directory, in the order of the paths, the files
// and then the folders, each sorted by name. It does not follow links to
// directories.
func (f *FilePathField) walk() ([]Choice, error) {
	var found []walkedDir
	var visit func(root string) error
	visit = func(root string) error {
		entries, err := os.ReadDir(root)
		if err != nil {
			return err
		}
		d := walkedDir{root: root}
		for _, e := range entries {
			if entryType(root, e).IsDir() {
				d.dirs = append(d.dirs, e.Name())
			} else {
				d.others = append(d.others, e.Name())
			}
		}
		found = append(found, d)
		for _, e := range entries {
			if e.IsDir() {
				if err := visit(joinPath(root, e.Name())); err != nil {
					return err
				}
			}
		}
		return nil
	}
	if err := visit(f.Path); err != nil {
		return nil, err
	}
	slices.SortFunc(found, func(a, b walkedDir) int { return strings.Compare(a.root, b.root) })
	var choices []Choice
	add := func(root string, names []string) {
		for _, name := range names {
			if f.matches(name) {
				path := joinPath(root, name)
				choices = append(choices, Choice{Value: path, Label: strings.Replace(path, f.Path, "", 1)})
			}
		}
	}
	for _, d := range found {
		if f.AllowFiles {
			add(d.root, d.others)
		}
		if f.AllowFolders {
			add(d.root, d.dirs)
		}
	}
	return choices, nil
}

// entryType returns the type of a directory entry in dir, that of the
// target for a symbolic link. A broken link keeps the type os.ModeSymlink.
func entryType(dir string, e os.DirEntry) os.FileMode {
	if e.Type()&os.ModeSymlink != 0 {
		if info, err := os.Stat(joinPath(dir, e.Name())); err == nil {
			return info.Mode().Type()
		}
	}
	return e.Type()
}

// joinPath joins a directory and a name as Python's os.path.join does:
// unlike filepath.Join it does not clean the path, so the result starts
// with dir as given.
func joinPath(dir, name string) string {
	if dir == "" || strings.HasSuffix(dir, string(filepath.Separator)) {
		return dir + name
	}
	return dir + string(filepath.Separator) + name
}
