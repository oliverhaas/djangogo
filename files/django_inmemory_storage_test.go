package files

import (
	"errors"
	"io"
	"io/fs"
	"slices"
	"strings"
	"sync"
	"syscall"
	"testing"
	"time"
)

// create writes content to the file of name through Create, as Django's
// open(name, "w") does.
func create(t *testing.T, s interface {
	Create(name string) (io.WriteCloser, error)
}, name, content string,
) {
	t.Helper()
	w, err := s.Create(name)
	must(t, err)
	_, err = io.WriteString(w, content)
	must(t, err)
	must(t, w.Close())
}

// Ported from Django: tests/file_storage/test_inmemory_storage.py::MemoryStorageIOTests.test_write_string
func TestMemoryWriteString(t *testing.T) {
	s := &InMemoryStorage{}
	create(t, s, "file.txt", "hello")
	if got := readAll(t, s, "file.txt"); got != "hello" {
		t.Errorf("content = %q", got)
	}
}

// No Go counterpart: tests/file_storage/test_inmemory_storage.py::MemoryStorageIOTests.test_convert_str_to_bytes_and_back
// converts between the text and the binary modes of Python's open; Go
// reads and writes bytes.

// Ported from Django: tests/file_storage/test_inmemory_storage.py::MemoryStorageIOTests.test_open_missing_file
func TestMemoryOpenMissingFile(t *testing.T) {
	s := &InMemoryStorage{}
	if _, err := s.Open("missing.txt"); !errors.Is(err, fs.ErrNotExist) {
		t.Errorf("error = %v, want fs.ErrNotExist", err)
	}
}

// Ported from Django: tests/file_storage/test_inmemory_storage.py::MemoryStorageIOTests.test_open_dir_as_file
func TestMemoryOpenDirAsFile(t *testing.T) {
	s := &InMemoryStorage{}
	create(t, s, "a/b/file.txt", "hello")
	if _, err := s.Open("a/b"); !errors.Is(err, syscall.EISDIR) {
		t.Errorf("error = %v, want EISDIR", err)
	}
}

// Ported from Django: tests/file_storage/test_inmemory_storage.py::MemoryStorageIOTests.test_file_saving
func TestMemoryFileSaving(t *testing.T) {
	s := &InMemoryStorage{}
	save(t, s, "file.txt", "test")
	if got := readAll(t, s, "file.txt"); got != "test" {
		t.Errorf("content = %q", got)
	}
}

// Ported from Django: tests/file_storage/test_inmemory_storage.py::MemoryStorageIOTests.test_removing_temporary_file_after_save
func TestMemoryRemovingTemporaryFileAfterSave(t *testing.T) {
	s := &InMemoryStorage{}
	f := tempUpload(t, "test", "")
	r, err := f.Open()
	must(t, err)
	defer func() { _ = r.Close() }()
	_, err = s.Save("test.txt", r, 0)
	must(t, err)
	if pathExists(f.TemporaryFilePath()) {
		t.Error("the temporary file still exists")
	}
}

// Ported from Django: tests/file_storage/test_inmemory_storage.py::MemoryStorageIOTests.test_large_file_saving
func TestMemoryLargeFileSaving(t *testing.T) {
	s := &InMemoryStorage{}
	// Django's ContentFile.DEFAULT_CHUNK_SIZE is 64 KiB.
	content := strings.Repeat("A", 64*1024*3)
	save(t, s, "file.txt", content)
	if size, err := s.Size("file.txt"); err != nil || size != int64(len(content)) {
		t.Errorf("Size = %d, %v", size, err)
	}
}

// Ported from Django: tests/file_storage/test_inmemory_storage.py::MemoryStorageIOTests.test_file_size
func TestMemoryFileSize(t *testing.T) {
	s := &InMemoryStorage{}
	for _, tc := range []struct {
		name, content string
		want          int64
	}{
		{"file.txt", "test", 4},
		// A unicode char encoded to UTF-8 takes 2 bytes.
		{"unicode_file.txt", "è", 2},
		{"file.dat", "\xf1\xf1", 2},
	} {
		save(t, s, tc.name, tc.content)
		size, err := s.Size(tc.name)
		must(t, err)
		if size != tc.want {
			t.Errorf("Size(%q) = %d, want %d", tc.name, size, tc.want)
		}
	}
}

// Ported from Django: tests/file_storage/test_inmemory_storage.py::MemoryStorageIOTests.test_listdir
func TestMemoryListdir(t *testing.T) {
	s := &InMemoryStorage{}
	dirs, files, err := s.ListDir("")
	must(t, err)
	if len(dirs) != 0 || len(files) != 0 {
		t.Errorf("ListDir of an empty storage = %q, %q", dirs, files)
	}
	save(t, s, "file_a.txt", "test")
	save(t, s, "file_b.txt", "test")
	save(t, s, "dir/file_c.txt", "test")
	dirs, files, err = s.ListDir("")
	must(t, err)
	if !slices.Equal(files, []string{"file_a.txt", "file_b.txt"}) {
		t.Errorf("files = %q", files)
	}
	if !slices.Equal(dirs, []string{"dir"}) {
		t.Errorf("dirs = %q", dirs)
	}
}

// Ported from Django: tests/file_storage/test_inmemory_storage.py::MemoryStorageIOTests.test_list_relative_path
func TestMemoryListRelativePath(t *testing.T) {
	s := &InMemoryStorage{}
	save(t, s, "a/file.txt", "test")
	_, files, err := s.ListDir("./a/./.")
	must(t, err)
	if !slices.Equal(files, []string{"file.txt"}) {
		t.Errorf("files = %q", files)
	}
}

// Ported from Django: tests/file_storage/test_inmemory_storage.py::MemoryStorageIOTests.test_exists
func TestMemoryExists(t *testing.T) {
	s := &InMemoryStorage{}
	save(t, s, "dir/subdir/file.txt", "test")
	for _, name := range []string{"dir", "dir/subdir", "dir/subdir/file.txt"} {
		if !exists(t, s, name) {
			t.Errorf("%s is missing", name)
		}
	}
}

// Ported from Django: tests/file_storage/test_inmemory_storage.py::MemoryStorageIOTests.test_delete
func TestMemoryDelete(t *testing.T) {
	s := &InMemoryStorage{}
	save(t, s, "dir/subdir/file.txt", "test")
	save(t, s, "dir/subdir/other_file.txt", "test")
	if !exists(t, s, "dir/subdir/file.txt") || !exists(t, s, "dir/subdir/other_file.txt") {
		t.Fatal("a saved file is missing")
	}
	must(t, s.Delete("dir/subdir/other_file.txt"))
	if exists(t, s, "dir/subdir/other_file.txt") {
		t.Error("other_file.txt exists after Delete")
	}
	must(t, s.Delete("dir/subdir"))
	if exists(t, s, "dir/subdir/file.txt") || exists(t, s, "dir/subdir") {
		t.Error("the directory tree exists after Delete")
	}
}

// Ported from Django: tests/file_storage/test_inmemory_storage.py::MemoryStorageIOTests.test_delete_missing_file
func TestMemoryDeleteMissingFile(t *testing.T) {
	s := &InMemoryStorage{}
	must(t, s.Delete("missing_file.txt"))
	must(t, s.Delete("missing_dir/missing_file.txt"))
}

// Ported from Django: tests/file_storage/test_inmemory_storage.py::MemoryStorageIOTests.test_file_node_cannot_have_children
// Django raises FileExistsError; the error here matches syscall.ENOTDIR, as
// an error that matches fs.ErrExist makes Save look for another name.
func TestMemoryFileNodeCannotHaveChildren(t *testing.T) {
	s := &InMemoryStorage{}
	save(t, s, "file.txt", "test")
	if _, _, err := s.ListDir("file.txt/child_dir"); !errors.Is(err, syscall.ENOTDIR) {
		t.Errorf("ListDir error = %v, want ENOTDIR", err)
	}
	if _, err := s.Save("file.txt/child_file.txt", NewContentFile([]byte("test"), ""), 0); !errors.Is(err, syscall.ENOTDIR) {
		t.Errorf("Save error = %v, want ENOTDIR", err)
	}
}

// Ported from Django: tests/file_storage/test_inmemory_storage.py::MemoryStorageIOTests.test_url
// No Go counterpart for the first assertion, which passes a tuple as the
// name.
func TestMemoryURL(t *testing.T) {
	s := &InMemoryStorage{BaseURL: "http://www.example.com"}
	got, err := s.URL("file.txt")
	must(t, err)
	if want := "http://www.example.com/file.txt"; got != want {
		t.Errorf("URL = %q, want %q", got, want)
	}
}

// Ported from Django: tests/file_storage/test_inmemory_storage.py::MemoryStorageIOTests.test_url_with_none_filename
func TestMemoryURLWithEmptyFilename(t *testing.T) {
	s := &InMemoryStorage{BaseURL: "/test_media_url/"}
	got, err := s.URL("")
	must(t, err)
	if got != "/test_media_url/" {
		t.Errorf("URL = %q", got)
	}
}

// pause lets the clock move on between two operations of a times test.
func pause() { time.Sleep(10 * time.Millisecond) }

// Ported from Django: tests/file_storage/test_inmemory_storage.py::MemoryStorageTimesTests.test_file_modified_time
func TestMemoryFileModifiedTime(t *testing.T) {
	s := &InMemoryStorage{}
	save(t, s, "file.txt", "test")
	modified, err := s.ModifiedTime("file.txt")
	must(t, err)
	pause()
	create(t, s, "file.txt", "new content")
	newModified, err := s.ModifiedTime("file.txt")
	must(t, err)
	if !newModified.After(modified) {
		t.Errorf("modified time %v is not after %v", newModified, modified)
	}
}

// Ported from Django: tests/file_storage/test_inmemory_storage.py::MemoryStorageTimesTests.test_file_accessed_time
func TestMemoryFileAccessedTime(t *testing.T) {
	s := &InMemoryStorage{}
	save(t, s, "file.txt", "test")
	accessed, err := s.AccessedTime("file.txt")
	must(t, err)
	pause()
	f, err := s.Open("file.txt")
	must(t, err)
	must(t, f.Close())
	newAccessed, err := s.AccessedTime("file.txt")
	must(t, err)
	if !newAccessed.After(accessed) {
		t.Errorf("accessed time %v is not after %v", newAccessed, accessed)
	}
}

// Ported from Django: tests/file_storage/test_inmemory_storage.py::MemoryStorageTimesTests.test_file_created_time
func TestMemoryFileCreatedTime(t *testing.T) {
	s := &InMemoryStorage{}
	save(t, s, "file.txt", "test")
	created, err := s.CreatedTime("file.txt")
	must(t, err)
	pause()
	// Opening a file does not change its creation time.
	f, err := s.Open("file.txt")
	must(t, err)
	got, err := s.CreatedTime("file.txt")
	must(t, err)
	if !got.Equal(created) {
		t.Errorf("created time after Open = %v, want %v", got, created)
	}
	// Saving the file again does not change its creation time.
	_, err = s.Save("file.txt", f, 0)
	must(t, err)
	got, err = s.CreatedTime("file.txt")
	must(t, err)
	if !got.Equal(created) {
		t.Errorf("created time after Save = %v, want %v", got, created)
	}
}

// assertDirTimesChange checks that change moves the modified and the accessed
// time of the directory "dir" and keeps its created time, as the
// test_directory_times_changing tests of Django's MemoryStorageTimesTests do.
func assertDirTimesChange(t *testing.T, s *InMemoryStorage, change func()) {
	t.Helper()
	created, err := s.CreatedTime("dir")
	must(t, err)
	modified, err := s.ModifiedTime("dir")
	must(t, err)
	accessed, err := s.AccessedTime("dir")
	must(t, err)
	pause()
	change()
	newModified, err := s.ModifiedTime("dir")
	must(t, err)
	newAccessed, err := s.AccessedTime("dir")
	must(t, err)
	newCreated, err := s.CreatedTime("dir")
	must(t, err)
	if !newModified.After(modified) {
		t.Errorf("modified time %v is not after %v", newModified, modified)
	}
	if !newAccessed.After(accessed) {
		t.Errorf("accessed time %v is not after %v", newAccessed, accessed)
	}
	if !newCreated.Equal(created) {
		t.Errorf("created time = %v, want %v", newCreated, created)
	}
}

// Ported from Django: tests/file_storage/test_inmemory_storage.py::MemoryStorageTimesTests.test_directory_times_changing_after_file_creation
func TestMemoryDirectoryTimesChangingAfterFileCreation(t *testing.T) {
	s := &InMemoryStorage{}
	save(t, s, "dir/file1.txt", "test")
	assertDirTimesChange(t, s, func() { save(t, s, "dir/file2.txt", "test") })
}

// Ported from Django: tests/file_storage/test_inmemory_storage.py::MemoryStorageTimesTests.test_directory_times_changing_after_file_deletion
func TestMemoryDirectoryTimesChangingAfterFileDeletion(t *testing.T) {
	s := &InMemoryStorage{}
	save(t, s, "dir/file.txt", "test")
	assertDirTimesChange(t, s, func() { must(t, s.Delete("dir/file.txt")) })
}

// No Go counterpart: tests/file_storage/test_inmemory_storage.py::InMemoryStorageTests.test_deconstruction
// checks deconstruct() of a storage for migrations; the migrations of a file
// field carry no storage.

// Ported from Django: tests/file_storage/test_inmemory_storage.py::InMemoryStorageTests.test_setting_changed
// Django also checks the location and the modes of the storage, which only
// its path method and nothing else reads; the Go type has neither.
func TestInMemoryStorageSettingChanged(t *testing.T) {
	withConfig(t, func(c *Config) { c.MediaURL = "media_url/" })
	explicit := &InMemoryStorage{BaseURL: "explicit_base_url/"}
	defaults := &InMemoryStorage{}
	withConfig(t, func(c *Config) { c.MediaURL = "/overridden_media_url/" })
	if got, _ := explicit.URL(""); got != "explicit_base_url/" {
		t.Errorf("base URL = %q", got)
	}
	if got, _ := defaults.URL(""); got != "/overridden_media_url/" {
		t.Errorf("default base URL = %q", got)
	}
}

// No Django test exists: a name outside the location is refused, as on a
// FileSystemStorage.
func TestMemoryPreventsDirectoryTraversal(t *testing.T) {
	s := &InMemoryStorage{}
	for _, name := range []string{"..", "/etc/passwd"} {
		if _, err := s.Exists(name); !errors.Is(err, ErrSuspiciousFileOperation) {
			t.Errorf("Exists(%q) error = %v, want ErrSuspiciousFileOperation", name, err)
		}
	}
}

// No Django test exists: saves of one name at the same time get distinct
// names.
func TestMemoryConcurrentSave(t *testing.T) {
	s := &InMemoryStorage{}
	const n = 20
	names := make([]string, n)
	var wg sync.WaitGroup
	for i := range n {
		wg.Go(func() {
			name, err := s.Save("file.txt", strings.NewReader("x"), 0)
			if err != nil {
				t.Error(err)
			}
			names[i] = name
		})
	}
	wg.Wait()
	slices.Sort(names)
	if got := len(slices.Compact(names)); got != n {
		t.Errorf("%d distinct names for %d saves", got, n)
	}
}
