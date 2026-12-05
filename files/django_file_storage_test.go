package files

import (
	"errors"
	"io"
	"os"
	"path"
	"path/filepath"
	"regexp"
	"slices"
	"strconv"
	"strings"
	"sync"
	"testing"
	"time"
)

// fileSuffix matches the random part of an alternative name (Django's
// FILE_SUFFIX_REGEX).
const fileSuffix = "[A-Za-z0-9]{7}"

// must fails the test on an error.
func must(t *testing.T, err error) {
	t.Helper()
	if err != nil {
		t.Fatal(err)
	}
}

// withConfig changes the file settings for the rest of the test.
func withConfig(t *testing.T, change func(*Config)) {
	t.Helper()
	cfg := CurrentConfig()
	change(&cfg)
	t.Cleanup(Configure(cfg))
}

// customStorage numbers the names of duplicate files instead of adding
// random letters, like Trac (Django's CustomStorage of the file_storage
// tests).
type customStorage struct{ *FileSystemStorage }

// AvailableName appends ".2", ".3" and so on before the extension until the
// name is free.
func (s customStorage) AvailableName(name string, _ int) (string, error) {
	ext := path.Ext(name)
	base := strings.TrimSuffix(name, ext)
	for number := 2; ; number++ {
		exists, err := s.Exists(name)
		if err != nil || !exists {
			return name, err
		}
		name = base + "." + strconv.Itoa(number) + ext
	}
}

// Save stores content with the AvailableName of customStorage.
func (s customStorage) Save(name string, content io.Reader, maxLength int) (string, error) {
	return Save(s, name, content, maxLength)
}

// storageClass is a storage that the tests of Django's FileStorageTests
// run on: the storage_class of the test class, which wrap applies to a
// FileSystemStorage, and the allow_overwrite of its setUp.
type storageClass struct {
	name      string
	wrap      func(*FileSystemStorage) LocalStorage
	overwrite bool
}

// newStorage returns a storage of the class, as storage_class(location=...,
// base_url=...) does.
func (c storageClass) newStorage(location, baseURL string) LocalStorage {
	return c.wrap(&FileSystemStorage{Location: location, BaseURL: baseURL})
}

// storageClasses are FileStorageTests and the subclasses that run its tests
// again: CustomStorageTests and OverwritingStorageTests.
var storageClasses = []storageClass{
	{name: "FileSystemStorage", wrap: func(s *FileSystemStorage) LocalStorage { return s }},
	{name: "CustomStorage", wrap: func(s *FileSystemStorage) LocalStorage { return customStorage{s} }},
	{name: "OverwritingStorage", wrap: func(s *FileSystemStorage) LocalStorage { return s }, overwrite: true},
}

// forEachStorageClass runs test once for each storage class, with the
// storage of the setUp of FileStorageTests: a temporary directory and the
// base URL "/test_media_url/".
func forEachStorageClass(t *testing.T, test func(t *testing.T, c storageClass, s LocalStorage, dir string)) {
	for _, c := range storageClasses {
		t.Run(c.name, func(t *testing.T) {
			dir := t.TempDir()
			s := c.wrap(&FileSystemStorage{Location: dir, BaseURL: "/test_media_url/", AllowOverwrite: c.overwrite})
			test(t, c, s, dir)
		})
	}
}

// save stores content under name and returns the name of the file.
func save(t *testing.T, s Storage, name, content string) string {
	t.Helper()
	got, err := s.Save(name, NewContentFile([]byte(content), ""), 0)
	must(t, err)
	return got
}

// exists reports whether s has a file of name.
func exists(t *testing.T, s Storage, name string) bool {
	t.Helper()
	ok, err := s.Exists(name)
	must(t, err)
	return ok
}

// readAll returns the content of the file of name.
func readAll(t *testing.T, s Storage, name string) string {
	t.Helper()
	f, err := s.Open(name)
	must(t, err)
	defer func() { _ = f.Close() }()
	data, err := io.ReadAll(f)
	must(t, err)
	return string(data)
}

// assertSuspicious checks that err matches ErrSuspiciousFileOperation and
// holds msg.
func assertSuspicious(t *testing.T, err error, msg string) {
	t.Helper()
	if !errors.Is(err, ErrSuspiciousFileOperation) {
		t.Fatalf("error %v does not match ErrSuspiciousFileOperation", err)
	}
	if !strings.Contains(err.Error(), msg) {
		t.Fatalf("error %q does not hold %q", err, msg)
	}
}

// pathExists reports whether p names a file or a directory.
func pathExists(p string) bool {
	_, err := os.Stat(p)
	return err == nil
}

// No Go counterpart: tests/file_storage/tests.py::FileSystemStorageTests.test_deconstruction
// checks deconstruct() of a storage for migrations; the migrations of a file
// field carry no storage.

// No Go counterpart: tests/file_storage/tests.py::FileSystemStorageTests.test_lazy_base_url_init
// checks that a lazy reverse() as base_url is not evaluated early; BaseURL
// is a string.

// Ported from Django: tests/file_storage/tests.py::FileStorageTests.test_empty_location
func TestEmptyLocation(t *testing.T) {
	forEachStorageClass(t, func(t *testing.T, c storageClass, _ LocalStorage, _ string) {
		storage := c.newStorage("", "")
		wd, err := os.Getwd()
		must(t, err)
		// Path of the empty name is Django's location.
		got, err := storage.Path("")
		must(t, err)
		if got != wd {
			t.Errorf("location = %q, want %q", got, wd)
		}
	})
}

// Ported from Django: tests/file_storage/tests.py::FileStorageTests.test_file_access_options
// Django writes through open(name, "w"); Save writes here, as Open only
// reads.
func TestFileAccessOptions(t *testing.T) {
	forEachStorageClass(t, func(t *testing.T, _ storageClass, s LocalStorage, _ string) {
		if exists(t, s, "storage_test") {
			t.Fatal("storage_test exists before the save")
		}
		save(t, s, "storage_test", "storage contents")
		if !exists(t, s, "storage_test") {
			t.Fatal("storage_test is missing after the save")
		}
		if got := readAll(t, s, "storage_test"); got != "storage contents" {
			t.Errorf("content = %q", got)
		}
		must(t, s.Delete("storage_test"))
		if exists(t, s, "storage_test") {
			t.Error("storage_test exists after Delete")
		}
	})
}

// assertFileTime checks a time getter of the storage against the time that
// stat reads from the file and against the current time, as the
// test_file_get_*_time tests of Django's FileStorageTests do.
func assertFileTime(t *testing.T, getter func(s LocalStorage, name string) (time.Time, error), stat func(os.FileInfo) time.Time) {
	forEachStorageClass(t, func(t *testing.T, _ storageClass, s LocalStorage, _ string) {
		if exists(t, s, "test.file") {
			t.Fatal("test.file exists before the save")
		}
		name := save(t, s, "test.file", "custom contents")
		p, err := s.Path(name)
		must(t, err)
		got, err := getter(s, name)
		must(t, err)
		info, err := os.Stat(p)
		must(t, err)
		if d := got.Sub(stat(info)).Abs(); d > time.Second {
			t.Errorf("time %v is %v from the time of the file", got, d)
		}
		if d := time.Since(got).Abs(); d > time.Second {
			t.Errorf("time %v is %v from now", got, d)
		}
	})
}

// Ported from Django: tests/file_storage/tests.py::FileStorageTests.test_file_get_accessed_time
func TestFileGetAccessedTime(t *testing.T) {
	assertFileTime(t, func(s LocalStorage, name string) (time.Time, error) { return s.AccessedTime(name) }, accessTime)
}

// Ported from Django: tests/file_storage/tests.py::FileStorageTests.test_file_get_created_time
func TestFileGetCreatedTime(t *testing.T) {
	assertFileTime(t, func(s LocalStorage, name string) (time.Time, error) { return s.CreatedTime(name) }, changeTime)
}

// Ported from Django: tests/file_storage/tests.py::FileStorageTests.test_file_get_modified_time
func TestFileGetModifiedTime(t *testing.T) {
	assertFileTime(t, func(s LocalStorage, name string) (time.Time, error) { return s.ModifiedTime(name) }, os.FileInfo.ModTime)
}

// assertFileTimeZone checks the time zone of a time getter with USE_TZ on
// and off, as _test_file_time_getter of Django's FileStorageTests does. Go
// has no active time zone of a request, so the checks of Django's
// timezone.override do not apply.
func assertFileTimeZone(t *testing.T, getter func(s LocalStorage, name string) (time.Time, error)) {
	algiers, err := time.LoadLocation("Africa/Algiers")
	must(t, err)
	forEachStorageClass(t, func(t *testing.T, _ storageClass, s LocalStorage, _ string) {
		t.Run("USE_TZ=True", func(t *testing.T) {
			withConfig(t, func(c *Config) { c.UseTZ, c.Location = true, algiers })
			name := save(t, s, "test.file.tz.on", "custom contents")
			t.Cleanup(func() { _ = s.Delete(name) })
			dt, err := getter(s, name)
			must(t, err)
			if dt.Location() != time.UTC {
				t.Errorf("time zone = %v, want UTC", dt.Location())
			}
			if d := time.Since(dt).Abs(); d > 2*time.Second {
				t.Errorf("time %v is %v from now", dt, d)
			}
		})
		t.Run("USE_TZ=False", func(t *testing.T) {
			withConfig(t, func(c *Config) { c.UseTZ, c.Location = false, algiers })
			name := save(t, s, "test.file.tz.off", "custom contents")
			t.Cleanup(func() { _ = s.Delete(name) })
			dt, err := getter(s, name)
			must(t, err)
			if dt.Location() != algiers {
				t.Errorf("time zone = %v, want Africa/Algiers", dt.Location())
			}
			if d := time.Since(dt).Abs(); d > 2*time.Second {
				t.Errorf("time %v is %v from now", dt, d)
			}
		})
	})
}

// Ported from Django: tests/file_storage/tests.py::FileStorageTests.test_file_get_accessed_time_timezone
func TestFileGetAccessedTimeTimezone(t *testing.T) {
	assertFileTimeZone(t, func(s LocalStorage, name string) (time.Time, error) { return s.AccessedTime(name) })
}

// Ported from Django: tests/file_storage/tests.py::FileStorageTests.test_file_get_created_time_timezone
func TestFileGetCreatedTimeTimezone(t *testing.T) {
	assertFileTimeZone(t, func(s LocalStorage, name string) (time.Time, error) { return s.CreatedTime(name) })
}

// Ported from Django: tests/file_storage/tests.py::FileStorageTests.test_file_get_modified_time_timezone
func TestFileGetModifiedTimeTimezone(t *testing.T) {
	assertFileTimeZone(t, func(s LocalStorage, name string) (time.Time, error) { return s.ModifiedTime(name) })
}

// Ported from Django: tests/file_storage/tests.py::FileStorageTests.test_file_save_without_name
func TestFileSaveWithoutName(t *testing.T) {
	forEachStorageClass(t, func(t *testing.T, _ storageClass, s LocalStorage, dir string) {
		if exists(t, s, "test.file") {
			t.Fatal("test.file exists before the save")
		}
		f := NewContentFile([]byte("custom contents"), "test.file")
		name, err := s.Save("", f, 0)
		must(t, err)
		if name != f.Name() {
			t.Errorf("name = %q, want %q", name, f.Name())
		}
		if !pathExists(filepath.Join(dir, f.Name())) {
			t.Error("the file is missing")
		}
		must(t, s.Delete(name))
	})
}

// Ported from Django: tests/file_storage/tests.py::FileStorageTests.test_file_save_with_path
func TestFileSaveWithPath(t *testing.T) {
	forEachStorageClass(t, func(t *testing.T, _ storageClass, s LocalStorage, dir string) {
		if exists(t, s, "path/to") {
			t.Fatal("path/to exists before the save")
		}
		save(t, s, "path/to/test.file", "file saved with path")
		if !exists(t, s, "path/to") {
			t.Error("path/to is missing after the save")
		}
		if got := readAll(t, s, "path/to/test.file"); got != "file saved with path" {
			t.Errorf("content = %q", got)
		}
		if !pathExists(filepath.Join(dir, "path", "to", "test.file")) {
			t.Error("the file is missing")
		}
		must(t, s.Delete("path/to/test.file"))
	})
}

// Ported from Django: tests/file_storage/tests.py::FileStorageTests.test_file_save_broken_symlink
func TestFileSaveBrokenSymlink(t *testing.T) {
	forEachStorageClass(t, func(t *testing.T, _ storageClass, s LocalStorage, dir string) {
		nonexistent := filepath.Join(dir, "nonexistent.txt")
		const brokenName = "symlink.txt"
		if err := os.Symlink(nonexistent, filepath.Join(dir, brokenName)); err != nil {
			t.Skipf("Must be able to symlink to run this test: %v", err)
		}
		name := save(t, s, brokenName, "some content")
		if !pathExists(filepath.Join(dir, name)) {
			t.Errorf("the file %q is missing", name)
		}
	})
}

// Ported from Django: tests/file_storage/tests.py::FileStorageTests.test_save_doesnt_close
// Django saves a TemporaryUploadedFile and an InMemoryUploadedFile; an open
// *os.File stands in for both.
func TestSaveDoesntClose(t *testing.T) {
	forEachStorageClass(t, func(t *testing.T, _ storageClass, s LocalStorage, _ string) {
		file, err := os.CreateTemp(t.TempDir(), "test")
		must(t, err)
		defer func() { _ = file.Close() }()
		_, err = file.WriteString("1")
		must(t, err)
		_, err = file.Seek(0, io.SeekStart)
		must(t, err)
		_, err = s.Save("path/to/test.file", file, 0)
		must(t, err)
		if _, err := file.Seek(0, io.SeekStart); err != nil {
			t.Errorf("the file is closed after Save: %v", err)
		}
	})
}

// Ported from Django: tests/file_storage/tests.py::FileStorageTests.test_file_path
func TestFilePath(t *testing.T) {
	forEachStorageClass(t, func(t *testing.T, _ storageClass, s LocalStorage, dir string) {
		if exists(t, s, "test.file") {
			t.Fatal("test.file exists before the save")
		}
		name := save(t, s, "test.file", "custom contents")
		got, err := s.Path(name)
		must(t, err)
		if want := filepath.Join(dir, name); got != want {
			t.Errorf("Path = %q, want %q", got, want)
		}
		must(t, s.Delete(name))
	})
}

// Ported from Django: tests/file_storage/tests.py::FileStorageTests.test_file_url
func TestFileURL(t *testing.T) {
	forEachStorageClass(t, func(t *testing.T, _ storageClass, s LocalStorage, _ string) {
		for _, tc := range []struct{ name, want string }{
			{"test.file", "/test_media_url/test.file"},
			// Encode the special characters except ~!*()', as JavaScript's
			// encodeURIComponent() does.
			{`~!*()'@#$%^&*abc` + "`" + `+ =.file`, "/test_media_url/~!*()'%40%23%24%25%5E%26*abc%60%2B%20%3D.file"},
			{"ab\x00c", "/test_media_url/ab%00c"},
			// Translate the separators of the operating system to slashes.
			{`a/b\c.file`, "/test_media_url/a/b/c.file"},
			// #25905: remove the leading slashes of a name, which would make
			// the URL unsafe.
			{"/evil.com", "/test_media_url/evil.com"},
			{`\evil.com`, "/test_media_url/evil.com"},
			{"///evil.com", "/test_media_url/evil.com"},
			{`\\\evil.com`, "/test_media_url/evil.com"},
			{"", "/test_media_url/"},
		} {
			got, err := s.URL(tc.name)
			must(t, err)
			if got != tc.want {
				t.Errorf("URL(%q) = %q, want %q", tc.name, got, tc.want)
			}
		}
	})
}

// Ported from Django: tests/file_storage/tests.py::FileStorageTests.test_base_url
// Django also sets base_url to None, which makes url() fail; BaseURL is a
// string, and an empty one takes MediaURL.
func TestBaseURL(t *testing.T) {
	forEachStorageClass(t, func(t *testing.T, c storageClass, _ LocalStorage, dir string) {
		// #22717: add the missing trailing slash of the base URL.
		storage := c.newStorage(dir, "/no_ending_slash")
		got, err := storage.URL("test.file")
		must(t, err)
		if want := "/no_ending_slash/test.file"; got != want {
			t.Errorf("URL = %q, want %q", got, want)
		}
	})
}

// Ported from Django: tests/file_storage/tests.py::FileStorageTests.test_listdir
func TestListdir(t *testing.T) {
	forEachStorageClass(t, func(t *testing.T, _ storageClass, s LocalStorage, dir string) {
		for _, name := range []string{"storage_test_1", "storage_test_2", "storage_dir_1"} {
			if exists(t, s, name) {
				t.Fatalf("%s exists before the test", name)
			}
		}
		save(t, s, "storage_test_1", "custom content")
		save(t, s, "storage_test_2", "custom content")
		must(t, os.Mkdir(filepath.Join(dir, "storage_dir_1"), 0o777))
		dirs, files, err := s.ListDir("")
		must(t, err)
		slices.Sort(files)
		if !slices.Equal(dirs, []string{"storage_dir_1"}) {
			t.Errorf("dirs = %q", dirs)
		}
		if !slices.Equal(files, []string{"storage_test_1", "storage_test_2"}) {
			t.Errorf("files = %q", files)
		}
	})
}

// Ported from Django: tests/file_storage/tests.py::FileStorageTests.test_file_storage_prevents_directory_traversal
func TestFileStoragePreventsDirectoryTraversal(t *testing.T) {
	forEachStorageClass(t, func(t *testing.T, _ storageClass, s LocalStorage, _ string) {
		for _, name := range []string{"..", "/etc/passwd"} {
			if _, err := s.Exists(name); !errors.Is(err, ErrSuspiciousFileOperation) {
				t.Errorf("Exists(%q) error = %v, want ErrSuspiciousFileOperation", name, err)
			}
		}
	})
}

// Ported from Django: tests/file_storage/tests.py::FileStorageTests.test_file_storage_preserves_filename_case
// Django writes through open(name, "w"); Save writes here.
func TestFileStoragePreservesFilenameCase(t *testing.T) {
	forEachStorageClass(t, func(t *testing.T, c storageClass, _ LocalStorage, _ string) {
		// Use a directory with a mixed case name.
		dir, err := os.MkdirTemp(t.TempDir(), "*aBc")
		must(t, err)
		other := c.newStorage(dir, "")
		const mixedCase = "CaSe_SeNsItIvE"
		save(t, other, mixedCase, "storage contents")
		got, err := other.Path(mixedCase)
		must(t, err)
		if want := filepath.Join(dir, mixedCase); got != want {
			t.Errorf("Path = %q, want %q", got, want)
		}
		must(t, other.Delete(mixedCase))
	})
}

// errReader fails every read.
type errReader struct{ err error }

// Read returns the error.
func (r errReader) Read([]byte) (int, error) { return 0, r.err }

// Ported from Django: tests/file_storage/tests.py::FileStorageTests.test_file_chunks_error
func TestFileChunksError(t *testing.T) {
	forEachStorageClass(t, func(t *testing.T, _ storageClass, s LocalStorage, _ string) {
		readErr := errors.New("chunks fails")
		if _, err := s.Save("error.file", errReader{readErr}, 0); !errors.Is(err, readErr) {
			t.Errorf("Save error = %v, want the read error", err)
		}
	})
}

// Ported from Django: tests/file_storage/tests.py::FileStorageTests.test_delete_no_name
// Django checks None and the empty name, which are one value in Go.
func TestDeleteNoName(t *testing.T) {
	forEachStorageClass(t, func(t *testing.T, _ storageClass, s LocalStorage, _ string) {
		err := s.Delete("")
		if err == nil || err.Error() != "The name must be given to delete()." {
			t.Errorf("Delete error = %v", err)
		}
	})
}

// Ported from Django: tests/file_storage/tests.py::FileStorageTests.test_delete_deletes_directories
func TestDeleteDeletesDirectories(t *testing.T) {
	forEachStorageClass(t, func(t *testing.T, _ storageClass, s LocalStorage, dir string) {
		tmpDir, err := os.MkdirTemp(dir, "")
		must(t, err)
		must(t, s.Delete(tmpDir))
		if pathExists(tmpDir) {
			t.Error("the directory exists after Delete")
		}
	})
}

// Ported from Django: tests/file_storage/tests.py::FileStorageTests.test_setting_changed
func TestSettingChanged(t *testing.T) {
	forEachStorageClass(t, func(t *testing.T, c storageClass, _ LocalStorage, _ string) {
		withConfig(t, func(cfg *Config) {
			cfg.MediaRoot = "media_root"
			cfg.MediaURL = "media_url/"
			cfg.FileUploadPermissions = 0o777
			cfg.FileUploadDirectoryPermissions = 0o777
		})
		explicit := &FileSystemStorage{
			Location:                 "explicit_location",
			BaseURL:                  "explicit_base_url/",
			FilePermissionsMode:      0o666,
			DirectoryPermissionsMode: 0o666,
		}
		c.wrap(explicit)
		defaults := &FileSystemStorage{}
		c.wrap(defaults)
		withConfig(t, func(cfg *Config) {
			cfg.MediaRoot = "overridden_media_root"
			cfg.MediaURL = "/overridden_media_url/"
			cfg.FileUploadPermissions = 0o333
			cfg.FileUploadDirectoryPermissions = 0o333
		})
		if !strings.Contains(explicit.location(), "explicit_location") {
			t.Errorf("location = %q", explicit.location())
		}
		if got, _ := explicit.URL(""); got != "explicit_base_url/" {
			t.Errorf("base URL = %q", got)
		}
		if got := explicit.fileMode(); got != 0o666 {
			t.Errorf("file mode = %o", got)
		}
		if got := explicit.dirMode(); got != 0o666 {
			t.Errorf("directory mode = %o", got)
		}
		if !strings.Contains(defaults.location(), "overridden_media_root") {
			t.Errorf("default location = %q", defaults.location())
		}
		if got, _ := defaults.URL(""); got != "/overridden_media_url/" {
			t.Errorf("default base URL = %q", got)
		}
		if got := defaults.fileMode(); got != 0o333 {
			t.Errorf("default file mode = %o", got)
		}
		if got := defaults.dirMode(); got != 0o333 {
			t.Errorf("default directory mode = %o", got)
		}
	})
}

// No Go counterpart: tests/file_storage/tests.py::FileStorageTests.test_file_methods_pathlib_path
// passes pathlib.Path names; the names are strings.

// Ported from Django: tests/file_storage/tests.py::CustomStorageTests.test_custom_get_available_name
func TestCustomGetAvailableName(t *testing.T) {
	s := customStorage{&FileSystemStorage{Location: t.TempDir(), BaseURL: "/test_media_url/"}}
	first := save(t, s, "custom_storage", "custom contents")
	if first != "custom_storage" {
		t.Errorf("first name = %q", first)
	}
	second := save(t, s, "custom_storage", "more contents")
	if second != "custom_storage.2" {
		t.Errorf("second name = %q", second)
	}
	must(t, s.Delete(first))
	must(t, s.Delete(second))
}

// overwritingStorage returns the storage of the setUp of Django's
// OverwritingStorageTests.
func overwritingStorage(t *testing.T) *FileSystemStorage {
	return &FileSystemStorage{Location: t.TempDir(), BaseURL: "/test_media_url/", AllowOverwrite: true}
}

// Ported from Django: tests/file_storage/tests.py::OverwritingStorageTests.test_save_overwrite_behavior
func TestSaveOverwriteBehavior(t *testing.T) {
	s := overwritingStorage(t)
	const name = "test.file"
	if exists(t, s, name) {
		t.Fatal("the file exists before the save")
	}
	if got := save(t, s, name, "content one"); got != name {
		t.Errorf("first name = %q", got)
	}
	if got := readAll(t, s, name); got != "content one" {
		t.Errorf("first content = %q", got)
	}
	if got := save(t, s, name, "second content"); got != name {
		t.Errorf("second name = %q", got)
	}
	if got := readAll(t, s, name); got != "second content" {
		t.Errorf("second content = %q", got)
	}
	must(t, s.Delete(name))
}

// Ported from Django: tests/file_storage/tests.py::OverwritingStorageTests.test_save_overwrite_behavior_truncate
func TestSaveOverwriteBehaviorTruncate(t *testing.T) {
	s := overwritingStorage(t)
	const name = "test.file"
	save(t, s, name, "content extra extra extra")
	save(t, s, name, "content")
	if got := readAll(t, s, name); got != "content" {
		t.Errorf("content = %q", got)
	}
}

// Ported from Django: tests/file_storage/tests.py::OverwritingStorageTests.test_save_overwrite_behavior_temp_file
func TestSaveOverwriteBehaviorTempFile(t *testing.T) {
	s := overwritingStorage(t)
	const name = "test.file"
	if exists(t, s, name) {
		t.Fatal("the file exists before the save")
	}
	for _, content := range []string{"content one", "second content"} {
		r, err := tempUpload(t, "tmp", content).Open()
		must(t, err)
		stored, err := s.Save(name, r, 0)
		must(t, errors.Join(err, r.Close()))
		if stored != name {
			t.Errorf("name = %q, want %q", stored, name)
		}
		if !pathExists(filepath.Join(s.Location, name)) {
			t.Error("the file is missing")
		}
		if got := readAll(t, s, name); got != content {
			t.Errorf("content = %q, want %q", got, content)
		}
	}
}

// Ported from Django: tests/file_storage/tests.py::OverwritingStorageTests.test_file_name_truncation
func TestFileNameTruncation(t *testing.T) {
	s := overwritingStorage(t)
	name, err := s.Save("test_long_file_name.txt", NewContentFile([]byte("content"), ""), 10)
	must(t, err)
	if name != "test_l.txt" {
		t.Errorf("name = %q, want %q", name, "test_l.txt")
	}
}

// Ported from Django: tests/file_storage/tests.py::OverwritingStorageTests.test_file_name_truncation_extension_too_long
func TestFileNameTruncationExtensionTooLong(t *testing.T) {
	s := overwritingStorage(t)
	_, err := s.Save("file_name.longext", NewContentFile([]byte("content"), ""), 5)
	assertSuspicious(t, err, "Storage can not find an available filename")
}

// No Go counterpart: tests/file_storage/tests.py::DiscardingFalseContentStorageTests.test_custom_storage_discarding_empty_content
// checks that Storage.save() wraps a file-like object in a File that is
// true; Go content has no truth value.

// slowReader is content whose first read waits (Django's SlowFile).
type slowReader struct {
	io.Reader
	once sync.Once
}

// Read waits before the first read.
func (r *slowReader) Read(p []byte) (int, error) {
	r.once.Do(func() { time.Sleep(200 * time.Millisecond) })
	return r.Reader.Read(p)
}

// Ported from Django: tests/file_storage/tests.py::FileSaveRaceConditionTest.test_race_condition
func TestRaceCondition(t *testing.T) {
	dir := t.TempDir()
	s := &FileSystemStorage{Location: dir}
	saveFile := func() error {
		_, err := s.Save("conflict", &slowReader{Reader: strings.NewReader("Data")}, 0)
		return err
	}
	done := make(chan error)
	go func() { done <- saveFile() }()
	must(t, saveFile())
	must(t, <-done)
	entries, err := os.ReadDir(dir)
	must(t, err)
	if len(entries) != 2 {
		t.Fatalf("files = %v, want two", entries)
	}
	if entries[0].Name() != "conflict" {
		t.Errorf("first file = %q", entries[0].Name())
	}
	if !regexp.MustCompile("^conflict_" + fileSuffix + "$").MatchString(entries[1].Name()) {
		t.Errorf("second file = %q", entries[1].Name())
	}
}

// Ported from Django: tests/file_storage/tests.py::FileStoragePathParsing.test_directory_with_dot
func TestDirectoryWithDot(t *testing.T) {
	dir := t.TempDir()
	s := &FileSystemStorage{Location: dir}
	save(t, s, "dotted.path/test", "1")
	save(t, s, "dotted.path/test", "2")
	entries, err := os.ReadDir(filepath.Join(dir, "dotted.path"))
	must(t, err)
	if pathExists(filepath.Join(dir, "dotted_.path")) {
		t.Error("the directory name was changed")
	}
	if len(entries) != 2 || entries[0].Name() != "test" ||
		!regexp.MustCompile("^test_"+fileSuffix+"$").MatchString(entries[1].Name()) {
		t.Errorf("files = %v", entries)
	}
}

// Ported from Django: tests/file_storage/tests.py::FileStoragePathParsing.test_first_character_dot
func TestFirstCharacterDot(t *testing.T) {
	dir := t.TempDir()
	s := &FileSystemStorage{Location: dir}
	save(t, s, "dotted.path/.test", "1")
	save(t, s, "dotted.path/.test", "2")
	entries, err := os.ReadDir(filepath.Join(dir, "dotted.path"))
	must(t, err)
	if pathExists(filepath.Join(dir, "dotted_.path")) {
		t.Error("the directory name was changed")
	}
	if len(entries) != 2 || entries[0].Name() != ".test" ||
		!regexp.MustCompile(`^\.test_`+fileSuffix+"$").MatchString(entries[1].Name()) {
		t.Errorf("files = %v", entries)
	}
}

// Ported from Django: tests/file_storage/tests.py::ContentFileStorageTestCase.test_content_saving
func TestContentSaving(t *testing.T) {
	s := &FileSystemStorage{Location: t.TempDir()}
	save(t, s, "bytes.txt", "content")
	save(t, s, "unicode.txt", "español")
	if got := readAll(t, s, "unicode.txt"); got != "español" {
		t.Errorf("content = %q", got)
	}
}

// No Go counterpart: tests/file_storage/tests.py::FileLikeObjectTestCase.test_urllib_request_urlopen
// saves the response of urlopen(), which Python wraps in File; any
// io.Reader is content in Go.

// Ported from Django: tests/file_storage/tests.py::StorageHandlerTests.test_same_instance
func TestStorageHandlerSameInstance(t *testing.T) {
	withConfig(t, func(c *Config) {
		c.Storages = map[string]Storage{"custom_storage": &FileSystemStorage{}}
	})
	cache1, err := Get("custom_storage")
	must(t, err)
	cache2, err := Get("custom_storage")
	must(t, err)
	if cache1 != cache2 {
		t.Error("Get returned two storages")
	}
}

// Ported from Django: tests/file_storage/tests.py::StorageHandlerTests.test_defaults
// Django's default STORAGES also has the staticfiles storage; collectstatic
// collects into Settings.StaticRoot unless Application.StaticStorage names a
// Storage, so the configuration of files holds none.
func TestStorageHandlerDefaults(t *testing.T) {
	storages := DefaultConfig().Storages
	if len(storages) != 1 {
		t.Errorf("storages = %v", storages)
	}
	if _, ok := storages[DefaultStorageAlias].(*FileSystemStorage); !ok {
		t.Errorf("default storage = %T", storages[DefaultStorageAlias])
	}
}

// Ported from Django: tests/file_storage/tests.py::StorageHandlerTests.test_nonexistent_alias
func TestStorageHandlerNonexistentAlias(t *testing.T) {
	_, err := Get("nonexistent")
	if !errors.Is(err, ErrInvalidStorage) {
		t.Fatalf("error = %v, want ErrInvalidStorage", err)
	}
	if want := "Could not find config for 'nonexistent' in settings.STORAGES."; err.Error() != want {
		t.Errorf("message = %q, want %q", err, want)
	}
}

// No Go counterpart: tests/file_storage/tests.py::StorageHandlerTests.test_nonexistent_backend
// imports the BACKEND path of a STORAGES entry; Config.Storages holds the
// storage values themselves.

// No Go counterpart: tests/file_storage/tests.py::StorageLazyObjectTests.test_lazy_object_is_not_evaluated_before_manual_access
// checks the LazyObject of a model's storage callable.

// fakeSaver is a Saver whose AvailableName and SaveFile return fixed names
// and record their calls, as the mocks of Django's
// StorageValidateFileNameTests do.
type fakeSaver struct {
	available, saved string
	availableCalls   int
	saveCalls        int
}

// AvailableName returns the fixed name, or name when there is none.
func (s *fakeSaver) AvailableName(name string, _ int) (string, error) {
	s.availableCalls++
	if s.available != "" {
		return s.available, nil
	}
	return name, nil
}

// SaveFile returns the fixed name, or name when there is none.
func (s *fakeSaver) SaveFile(name string, _ io.Reader) (string, error) {
	s.saveCalls++
	if s.saved != "" {
		return s.saved, nil
	}
	return name, nil
}

// invalidFileNames are the names of Django's StorageValidateFileNameTests.
var invalidFileNames = []string{"path/to/../test.file", "/path/to/test.file"}

// Ported from Django: tests/file_storage/test_base.py::StorageValidateFileNameTests.test_validate_before_get_available_name
func TestValidateBeforeGetAvailableName(t *testing.T) {
	for _, name := range invalidFileNames {
		t.Run(name, func(t *testing.T) {
			s := &fakeSaver{}
			_, err := Save(s, name, strings.NewReader("irrelevant"), 0)
			assertSuspicious(t, err, "Detected path traversal attempt in '"+name+"'")
			if s.availableCalls != 0 || s.saveCalls != 0 {
				t.Errorf("AvailableName ran %d times, SaveFile %d times", s.availableCalls, s.saveCalls)
			}
		})
	}
}

// Ported from Django: tests/file_storage/test_base.py::StorageValidateFileNameTests.test_validate_after_get_available_name
func TestValidateAfterGetAvailableName(t *testing.T) {
	for _, name := range invalidFileNames {
		t.Run(name, func(t *testing.T) {
			s := &fakeSaver{available: name}
			_, err := Save(s, "valid-file-name.txt", strings.NewReader("irrelevant"), 0)
			assertSuspicious(t, err, "Detected path traversal attempt in '"+name+"'")
			if s.saveCalls != 0 {
				t.Errorf("SaveFile ran %d times", s.saveCalls)
			}
		})
	}
}

// Ported from Django: tests/file_storage/test_base.py::StorageValidateFileNameTests.test_validate_after_internal_save
func TestValidateAfterInternalSave(t *testing.T) {
	for _, name := range invalidFileNames {
		t.Run(name, func(t *testing.T) {
			s := &fakeSaver{saved: name}
			_, err := Save(s, "valid-file-name.txt", strings.NewReader("irrelevant"), 0)
			assertSuspicious(t, err, "Detected path traversal attempt in '"+name+"'")
		})
	}
}

// Ported from Django: tests/file_storage/test_generate_filename.py::StorageGenerateFilenameTests.test_valid_names
// Django runs it on the base Storage and on FileSystemStorage, whose
// generate_filename is the same; the package function GenerateFilename is
// the base here.
func TestGenerateFilenameValidNames(t *testing.T) {
	s := &FileSystemStorage{}
	const name = "UnTRIVíAL @fil$ena#me!"
	valid, err := s.ValidName(name)
	must(t, err)
	for _, tc := range []struct{ name, want string }{
		{name, valid},
		{"././././././" + name, valid},
		{"some/path/" + name, "some/path/" + valid},
		{"some/./path/./" + name, "some/path/" + valid},
		{"././some/././path/./" + name, "some/path/" + valid},
		{`.\.\.\.\.\.\` + name, valid},
		{`some\path\` + name, "some/path/" + valid},
		{`some\.\path\.\` + name, "some/path/" + valid},
		{`.\.\some\.\.\path\.\` + name, "some/path/" + valid},
	} {
		got, err := s.GenerateFilename(tc.name)
		must(t, err)
		if got != tc.want {
			t.Errorf("GenerateFilename(%q) = %q, want %q", tc.name, got, tc.want)
		}
	}
}

// Ported from Django: tests/file_storage/test_generate_filename.py::GenerateFilenameStorageTests.test_storage_dangerous_paths
func TestStorageTraversalPaths(t *testing.T) {
	s := &FileSystemStorage{}
	overwrite := &FileSystemStorage{AllowOverwrite: true}
	for _, tc := range []struct{ fileName, baseName string }{
		{"/tmp/..", ".."},
		{`\tmp\..`, ".."},
		{"/tmp/.", "."},
		{`\tmp\.`, "."},
		{"..", ".."},
		{".", "."},
		{"", ""},
	} {
		t.Run(tc.fileName, func(t *testing.T) {
			msg := "Could not derive file name from '" + tc.baseName + "'"
			_, err := s.AvailableName(tc.fileName, 0)
			assertSuspicious(t, err, msg)
			_, err = overwrite.AvailableName(tc.fileName, 0)
			assertSuspicious(t, err, msg)
			_, err = s.GenerateFilename(tc.fileName)
			assertSuspicious(t, err, msg)
		})
	}
}

// Ported from Django: tests/file_storage/test_generate_filename.py::GenerateFilenameStorageTests.test_storage_dangerous_paths_dir_name
func TestStorageTraversalPathsDirName(t *testing.T) {
	s := &FileSystemStorage{}
	overwrite := &FileSystemStorage{AllowOverwrite: true}
	for _, tc := range []struct{ fileName, path string }{
		{"../path", ".."},
		{`..\path`, ".."},
		{"tmp/../path", "tmp/.."},
		{`tmp\..\path`, "tmp/.."},
		{"/tmp/../path", "/tmp/.."},
		{`\tmp\..\path`, "/tmp/.."},
	} {
		t.Run(tc.fileName, func(t *testing.T) {
			msg := "Detected path traversal attempt in '" + tc.path + "'"
			_, err := s.AvailableName(tc.fileName, 0)
			assertSuspicious(t, err, msg)
			_, err = overwrite.AvailableName(tc.fileName, 0)
			assertSuspicious(t, err, msg)
			_, err = s.GenerateFilename(tc.fileName)
			assertSuspicious(t, err, msg)
		})
	}
}

// Ported from Django: tests/utils_tests/test_text.py::TestUtilsText.test_get_valid_filename
func TestGetValidFilename(t *testing.T) {
	got, err := GetValidFilename("^&'@{}[],$=!-#()%+~_123.txt")
	must(t, err)
	if got != "-_123.txt" {
		t.Errorf("GetValidFilename = %q, want %q", got, "-_123.txt")
	}
	_, err = GetValidFilename("???")
	assertSuspicious(t, err, "Could not derive file name from '???'")
	// After sanitizing this would yield "..".
	_, err = GetValidFilename("$.$.$")
	assertSuspicious(t, err, "Could not derive file name from '$.$.$'")
}

// Ported from Django: tests/utils_tests/test_encoding.py::TestRFC3987IEncodingUtils.test_filepath_to_uri
// Django also passes None and pathlib paths; the names are strings.
func TestFilepathToURI(t *testing.T) {
	for _, tc := range []struct{ in, want string }{
		{`upload\чубака.mp4`, "upload/%D1%87%D1%83%D0%B1%D0%B0%D0%BA%D0%B0.mp4"},
		{"upload/test.png", "upload/test.png"},
		{`upload\test.png`, "upload/test.png"},
	} {
		if got := filepathToURI(tc.in); got != tc.want {
			t.Errorf("filepathToURI(%q) = %q, want %q", tc.in, got, tc.want)
		}
	}
}

// Ported from Django: tests/utils_tests/test_os_utils.py::SafeJoinTests.test_base_path_ends_with_sep
func TestSafeJoinBasePathEndsWithSep(t *testing.T) {
	got, err := safeJoin("/abc/", "abc")
	must(t, err)
	if want := filepath.FromSlash("/abc/abc"); got != want {
		t.Errorf("safeJoin = %q, want %q", got, want)
	}
}

// Ported from Django: tests/utils_tests/test_os_utils.py::SafeJoinTests.test_root_path
func TestSafeJoinRootPath(t *testing.T) {
	got, err := safeJoin("/", "path")
	must(t, err)
	if want := filepath.FromSlash("/path"); got != want {
		t.Errorf("safeJoin = %q, want %q", got, want)
	}
	got, err = safeJoin("/", "")
	must(t, err)
	if want := filepath.FromSlash("/"); got != want {
		t.Errorf("safeJoin = %q, want %q", got, want)
	}
}

// Ported from Django: tests/utils_tests/test_os_utils.py::SafeJoinTests.test_parent_path
func TestSafeJoinParentPath(t *testing.T) {
	_, err := safeJoin("/abc/", "../def")
	if !errors.Is(err, ErrSuspiciousFileOperation) {
		t.Errorf("error = %v, want ErrSuspiciousFileOperation", err)
	}
}
