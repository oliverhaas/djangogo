//go:build unix

package commands_test

import (
	"io/fs"
	"os"
	"path/filepath"
	"syscall"
	"testing"

	"github.com/oliverhaas/djangogo/conf"
	"github.com/oliverhaas/djangogo/files"
)

// The ports of Django's TestStaticFilePermissions, which skips Windows, run
// through the command and FILE_UPLOAD_PERMISSIONS and
// FILE_UPLOAD_DIRECTORY_PERMISSIONS, as Django's tests do. The ports in the
// staticfiles package give the modes to Collect.

// staticPermissionsUmask is the umask of TestStaticFilePermissions.setUp.
const staticPermissionsUmask = 0o027

// collectstaticWithModes runs collectstatic under the umask of the test
// class with change applied to the settings, and checks the mode of a
// collected file and of the directories that the command created. New
// sets the modes in the global files configuration, so the cleanup restores
// it for the tests that build no application.
func collectstaticWithModes(t *testing.T, change func(*conf.Settings), wantFile, wantDir fs.FileMode) {
	t.Helper()
	prev := files.CurrentConfig()
	t.Cleanup(func() { files.Configure(prev) })
	old := syscall.Umask(staticPermissionsUmask)
	t.Cleanup(func() { syscall.Umask(old) })
	f := newStaticFixtureWith(t, true, "", change)
	writeStaticFile(t, filepath.Join(f.src, "test.txt"), "Can we find this file?\n")
	writeStaticFile(t, filepath.Join(f.src, "subdir", "test.txt"), "Can we find this file?\n")
	writeStaticFile(t, filepath.Join(f.src, "nested", "css", "base.css"), "html {height: 100%;}\n")
	if err := f.app.Execute([]string{"collectstatic", "--noinput", "-v", "0", "--ignore", "*.ignoreme"}); err != nil {
		t.Fatal(err)
	}
	info, err := os.Stat(filepath.Join(f.root, "test.txt"))
	if err != nil {
		t.Fatal(err)
	}
	if got := info.Mode().Perm(); got != wantFile {
		t.Errorf("mode of test.txt = %o, want %o", got, wantFile)
	}
	for _, dir := range []string{"subdir", "nested", filepath.Join("nested", "css")} {
		info, err := os.Stat(filepath.Join(f.root, dir))
		if err != nil {
			t.Fatal(err)
		}
		if got := info.Mode().Perm(); got != wantDir {
			t.Errorf("mode of %s = %o, want %o", dir, got, wantDir)
		}
	}
}

// Ported from Django: tests/staticfiles_tests/test_storage.py::TestStaticFilePermissions.test_collect_static_files_permissions
// Go: through the command, as in Django.
func TestCollectstaticStaticFilePermissions(t *testing.T) {
	collectstaticWithModes(t, func(s *conf.Settings) {
		s.FileUploadPermissions = 0o655
		s.FileUploadDirectoryPermissions = 0o765
	}, 0o655, 0o765)
}

// Ported from Django: tests/staticfiles_tests/test_storage.py::TestStaticFilePermissions.test_collect_static_files_default_permissions
// Go: through the command, as in Django. The settings start from
// conf.Defaults, so the zero FileUploadPermissions stays None.
func TestCollectstaticStaticFileDefaultPermissions(t *testing.T) {
	collectstaticWithModes(t, func(s *conf.Settings) {
		d := conf.Defaults()
		d.SecretKey, d.StaticFilesDirs, d.StaticRoot = s.SecretKey, s.StaticFilesDirs, s.StaticRoot
		d.FileUploadPermissions = 0
		d.FileUploadDirectoryPermissions = 0
		*s = d
	}, 0o666&^staticPermissionsUmask, 0o777&^staticPermissionsUmask)
}
