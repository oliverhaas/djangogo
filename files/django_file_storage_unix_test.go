//go:build unix

package files

import (
	"errors"
	"io/fs"
	"os"
	"path/filepath"
	"syscall"
	"testing"
)

// skipAsRoot skips a test that needs a permission error, which root does
// not get.
func skipAsRoot(t *testing.T) {
	t.Helper()
	if os.Geteuid() == 0 {
		t.Skip("root ignores the permissions of files")
	}
}

// setUmask sets the umask of the process for the rest of the test.
func setUmask(t *testing.T, mask int) {
	t.Helper()
	old := syscall.Umask(mask)
	t.Cleanup(func() { syscall.Umask(old) })
}

// Ported from Django: tests/file_storage/tests.py::FileStorageTests.test_makedirs_race_handling
// Django replaces os.makedirs to fake a directory that another process
// creates and a permission error; here the directory exists before the
// save, and the error comes from a directory without write permission. Both
// ways to create directories run: os.MkdirAll and mkdirAllMode.
func TestMakedirsRaceHandling(t *testing.T) {
	for _, mode := range []fs.FileMode{0, 0o755} {
		t.Run(mode.String(), func(t *testing.T) {
			dir := t.TempDir()
			s := &FileSystemStorage{Location: dir, DirectoryPermissionsMode: mode}
			save(t, s, "normal/test.file", "saved normally")
			if got := readAll(t, s, "normal/test.file"); got != "saved normally" {
				t.Errorf("content = %q", got)
			}
			must(t, os.Mkdir(filepath.Join(dir, "raced"), 0o777))
			save(t, s, "raced/test.file", "saved with race")
			if got := readAll(t, s, "raced/test.file"); got != "saved with race" {
				t.Errorf("content = %q", got)
			}
			// Errors other than an existing directory are returned.
			skipAsRoot(t)
			must(t, os.Mkdir(filepath.Join(dir, "locked"), 0o500))
			_, err := s.Save("locked/error/test.file", NewContentFile([]byte("not saved"), ""), 0)
			if !errors.Is(err, fs.ErrPermission) {
				t.Errorf("error = %v, want fs.ErrPermission", err)
			}
		})
	}
}

// Ported from Django: tests/file_storage/tests.py::FileStorageTests.test_remove_race_handling
// Django replaces os.remove to fake a file that another process removes and
// a permission error; here the file is missing, and the error comes from a
// directory without write permission.
func TestRemoveRaceHandling(t *testing.T) {
	dir := t.TempDir()
	s := &FileSystemStorage{Location: dir}
	save(t, s, "normal.file", "delete normally")
	must(t, s.Delete("normal.file"))
	if exists(t, s, "normal.file") {
		t.Error("normal.file exists after Delete")
	}
	must(t, s.Delete("raced.file"))
	// Errors other than a missing file are returned.
	skipAsRoot(t)
	save(t, s, "locked/error.file", "delete with error")
	must(t, os.Chmod(filepath.Join(dir, "locked"), 0o500))
	t.Cleanup(func() { _ = os.Chmod(filepath.Join(dir, "locked"), 0o700) })
	if err := s.Delete("locked/error.file"); !errors.Is(err, fs.ErrPermission) {
		t.Errorf("error = %v, want fs.ErrPermission", err)
	}
}

// modeOf returns the permission bits of the file at p.
func modeOf(t *testing.T, p string) fs.FileMode {
	t.Helper()
	info, err := os.Stat(p)
	must(t, err)
	return info.Mode().Perm()
}

// permissionsStorage sets the umask of Django's FileStoragePermissions and
// returns a storage in a new directory.
func permissionsStorage(t *testing.T) *FileSystemStorage {
	setUmask(t, 0o027)
	return &FileSystemStorage{Location: t.TempDir()}
}

// Ported from Django: tests/file_storage/tests.py::FileStoragePermissions.test_file_upload_permissions
func TestFileUploadPermissions(t *testing.T) {
	withConfig(t, func(c *Config) { c.FileUploadPermissions = 0o654 })
	s := permissionsStorage(t)
	name := save(t, s, "the_file", "data")
	p, err := s.Path(name)
	must(t, err)
	if got := modeOf(t, p); got != 0o654 {
		t.Errorf("mode = %o, want 654", got)
	}
}

// Ported from Django: tests/file_storage/tests.py::FileStoragePermissions.test_file_upload_default_permissions
func TestFileUploadDefaultPermissions(t *testing.T) {
	withConfig(t, func(c *Config) { c.FileUploadPermissions = 0 })
	s := permissionsStorage(t)
	name := save(t, s, "some_file", "data")
	p, err := s.Path(name)
	must(t, err)
	if got, want := modeOf(t, p), fs.FileMode(0o666&^0o027); got != want {
		t.Errorf("mode = %o, want %o", got, want)
	}
}

// Ported from Django: tests/file_storage/tests.py::FileStoragePermissions.test_file_upload_directory_permissions
func TestFileUploadDirectoryPermissions(t *testing.T) {
	withConfig(t, func(c *Config) { c.FileUploadDirectoryPermissions = 0o765 })
	s := permissionsStorage(t)
	name := save(t, s, "the_directory/subdir/the_file", "data")
	p, err := s.Path(name)
	must(t, err)
	if got := modeOf(t, filepath.Dir(p)); got != 0o765 {
		t.Errorf("parent mode = %o, want 765", got)
	}
	if got := modeOf(t, filepath.Dir(filepath.Dir(p))); got != 0o765 {
		t.Errorf("grandparent mode = %o, want 765", got)
	}
}

// Ported from Django: tests/file_storage/tests.py::FileStoragePermissions.test_file_upload_directory_default_permissions
func TestFileUploadDirectoryDefaultPermissions(t *testing.T) {
	withConfig(t, func(c *Config) { c.FileUploadDirectoryPermissions = 0 })
	s := permissionsStorage(t)
	name := save(t, s, "the_directory/subdir/the_file", "data")
	p, err := s.Path(name)
	must(t, err)
	want := fs.FileMode(0o777 &^ 0o027)
	if got := modeOf(t, filepath.Dir(p)); got != want {
		t.Errorf("parent mode = %o, want %o", got, want)
	}
	if got := modeOf(t, filepath.Dir(filepath.Dir(p))); got != want {
		t.Errorf("grandparent mode = %o, want %o", got, want)
	}
}

// assertDirMode checks that p is a directory with mode, as assertDirMode of
// Django's SafeMakeDirsTests does.
func assertDirMode(t *testing.T, p string, mode fs.FileMode) {
	t.Helper()
	info, err := os.Stat(p)
	must(t, err)
	if !info.IsDir() {
		t.Fatalf("%s is no directory", p)
	}
	if got := info.Mode().Perm(); got != mode {
		t.Errorf("mode of %s = %o, want %o", p, got, mode)
	}
}

// Ported from Django: tests/utils_tests/test_os_utils.py::SafeMakeDirsTests.test_creates_directory_hierarchy_with_permissions
func TestSafeMakeDirsCreatesHierarchyWithPermissions(t *testing.T) {
	base := t.TempDir()
	p := filepath.Join(base, "a", "b", "c")
	must(t, mkdirAllMode(p, 0o755))
	assertDirMode(t, filepath.Join(base, "a"), 0o755)
	assertDirMode(t, filepath.Join(base, "a", "b"), 0o755)
	assertDirMode(t, p, 0o755)
}

// Ported from Django: tests/utils_tests/test_os_utils.py::SafeMakeDirsTests.test_existing_directory_exist_ok
func TestSafeMakeDirsExistingDirectory(t *testing.T) {
	p := filepath.Join(t.TempDir(), "a")
	must(t, os.Mkdir(p, 0o700))
	must(t, mkdirAllMode(p, 0o755))
	assertDirMode(t, p, 0o700)
}

// No Go counterpart: tests/utils_tests/test_os_utils.py::SafeMakeDirsTests.test_existing_directory_exist_ok_false_raises: the storage calls safe_makedirs with exist_ok=True only, which mkdirAllMode always is.

// Ported from Django: tests/utils_tests/test_os_utils.py::SafeMakeDirsTests.test_existing_file_at_target_raises
func TestSafeMakeDirsExistingFileAtTarget(t *testing.T) {
	p := filepath.Join(t.TempDir(), "a")
	must(t, os.WriteFile(p, []byte("x"), 0o666))
	if err := mkdirAllMode(p, 0o755); !errors.Is(err, fs.ErrExist) {
		t.Errorf("error = %v, want fs.ErrExist", err)
	}
}

// Ported from Django: tests/utils_tests/test_os_utils.py::SafeMakeDirsTests.test_file_in_intermediate_path_raises
func TestSafeMakeDirsFileInIntermediatePath(t *testing.T) {
	filePath := filepath.Join(t.TempDir(), "a")
	must(t, os.WriteFile(filePath, []byte("x"), 0o666))
	if err := mkdirAllMode(filepath.Join(filePath, "b"), 0o755); !errors.Is(err, syscall.ENOTDIR) {
		t.Errorf("error = %v, want ENOTDIR", err)
	}
}

// Ported from Django: tests/utils_tests/test_os_utils.py::SafeMakeDirsTests.test_existing_parent_preserves_permissions
func TestSafeMakeDirsExistingParentPreservesPermissions(t *testing.T) {
	a := filepath.Join(t.TempDir(), "a")
	b := filepath.Join(a, "b")
	must(t, os.Mkdir(a, 0o700))
	must(t, mkdirAllMode(b, 0o755))
	assertDirMode(t, a, 0o700)
	assertDirMode(t, b, 0o755)
	c := filepath.Join(a, "c")
	must(t, mkdirAllMode(c, 0o750))
	assertDirMode(t, a, 0o700)
	assertDirMode(t, c, 0o750)
}

// Ported from Django: tests/utils_tests/test_os_utils.py::SafeMakeDirsTests.test_path_is_normalized
func TestSafeMakeDirsPathIsNormalized(t *testing.T) {
	base := t.TempDir()
	p := filepath.Join(base, "a", "b") + "/../c"
	must(t, mkdirAllMode(p, 0o755))
	assertDirMode(t, filepath.Clean(p), 0o755)
	assertDirMode(t, filepath.Join(base, "a", "c"), 0o755)
}

// Ported from Django: tests/utils_tests/test_os_utils.py::SafeMakeDirsTests.test_permissions_unaffected_by_process_umask
func TestSafeMakeDirsPermissionsUnaffectedByUmask(t *testing.T) {
	base := t.TempDir()
	p := filepath.Join(base, "a", "b", "c")
	setUmask(t, 0o077)
	must(t, mkdirAllMode(p, 0o755))
	assertDirMode(t, filepath.Join(base, "a"), 0o755)
	assertDirMode(t, filepath.Join(base, "a", "b"), 0o755)
	assertDirMode(t, p, 0o755)
}

// No Go counterpart: tests/utils_tests/test_os_utils.py::SafeMakeDirsTests.test_permissions_correct_despite_concurrent_umask_change: the umask is process-wide and changing it from a mocked mkdir races with the other tests; the chmod after each mkdir covers it.
// No Go counterpart: tests/utils_tests/test_os_utils.py::SafeMakeDirsTests.test_race_condition_exist_ok_false: the storage calls safe_makedirs with exist_ok=True only, which mkdirAllMode always is.
// No Go counterpart: tests/utils_tests/test_os_utils.py::ToPathTests.test_to_path: a Go path is a string, there is no pathlib.Path to convert to.
// No Go counterpart: tests/utils_tests/test_os_utils.py::ToPathTests.test_to_path_invalid_value: a Go path is a string, so no other type reaches the storage.

// Ported from Django: tests/utils_tests/test_os_utils.py::SafeMakeDirsTests.test_race_condition_exist_ok_true
// Go: the mkdir variable takes the place of the patched os.mkdir.
func TestSafeMakeDirsRaceConditionExistOK(t *testing.T) {
	p := filepath.Join(t.TempDir(), "a", "b")
	calls := 0
	orig := mkdir
	t.Cleanup(func() { mkdir = orig })
	// mkdirAllMode calls mkdir for each level of the path: once for "a",
	// once for "b".
	mkdir = func(name string, perm fs.FileMode) error {
		calls++
		if err := orig(name, perm); err != nil {
			return err
		}
		if calls == 1 {
			return nil
		}
		// Another process created the directory during the race.
		return &fs.PathError{Op: "mkdir", Path: name, Err: fs.ErrExist}
	}
	must(t, mkdirAllMode(p, 0o755))
	if info, err := os.Stat(p); err != nil || !info.IsDir() {
		t.Errorf("%s is no directory: %v", p, err)
	}
}
