//go:build unix

package staticfiles_test

import (
	"io/fs"
	"os"
	"path/filepath"
	"syscall"
	"testing"

	"github.com/oliverhaas/djangogo/contrib/staticfiles"
	"github.com/oliverhaas/djangogo/djangotest"
)

// The ports of Django's TestStaticFilePermissions, which skips Windows.
// FILE_UPLOAD_PERMISSIONS and FILE_UPLOAD_DIRECTORY_PERMISSIONS are
// CollectOptions.FileMode and CollectOptions.DirMode.

// permissionsUmask is the umask of TestStaticFilePermissions.setUp.
const permissionsUmask = 0o027

// collectWithModes runs collectstatic under the umask of the test class and
// checks the mode of a collected file and of the directories that collect
// created.
func collectWithModes(t *testing.T, fileMode, dirMode, wantFile, wantDir fs.FileMode) {
	t.Helper()
	old := syscall.Umask(permissionsUmask)
	t.Cleanup(func() { syscall.Umask(old) })
	root := t.TempDir()
	runCollectstatic(t, hashedSite(t).finder(), staticfiles.CollectOptions{
		Root:     root,
		FileMode: fileMode,
		DirMode:  dirMode,
	})
	info, err := os.Stat(filepath.Join(root, "test.txt"))
	if err != nil {
		t.Fatalf("stat test.txt: %v", err)
	}
	djangotest.AssertEqual(t, info.Mode().Perm(), wantFile)
	for _, dir := range []string{"subdir", "nested", filepath.Join("nested", "css")} {
		t.Run(dir, func(t *testing.T) {
			info, err := os.Stat(filepath.Join(root, dir))
			if err != nil {
				t.Fatalf("stat %s: %v", dir, err)
			}
			djangotest.AssertEqual(t, info.Mode().Perm(), wantDir)
		})
	}
}

// Ported from Django: tests/staticfiles_tests/test_storage.py::TestStaticFilePermissions.test_collect_static_files_permissions
func TestStaticFilePermissionsCollectStaticFilesPermissions(t *testing.T) {
	collectWithModes(t, 0o655, 0o765, 0o655, 0o765)
}

// Ported from Django: tests/staticfiles_tests/test_storage.py::TestStaticFilePermissions.test_collect_static_files_default_permissions
func TestStaticFilePermissionsCollectStaticFilesDefaultPermissions(t *testing.T) {
	collectWithModes(t, 0, 0, 0o666&^permissionsUmask, 0o777&^permissionsUmask)
}

// Ported from Django: tests/staticfiles_tests/test_storage.py::TestStaticFilePermissions.test_collect_static_files_subclass_of_static_storage
// Go: there is no storage class to override the settings; the modes of
// CustomStaticFilesStorage are the CollectOptions of the run.
func TestStaticFilePermissionsCollectStaticFilesSubclassOfStaticStorage(t *testing.T) {
	collectWithModes(t, 0o640, 0o740, 0o640, 0o740)
}
