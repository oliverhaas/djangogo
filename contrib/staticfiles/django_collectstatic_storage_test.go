package staticfiles_test

import (
	"io"
	"os"
	"path/filepath"
	"slices"
	"testing"
	"time"

	"github.com/oliverhaas/djangogo/contrib/staticfiles"
	"github.com/oliverhaas/djangogo/djangotest"
	"github.com/oliverhaas/djangogo/files"
)

// The tests in this file are ports of the tests of Django's
// tests/staticfiles_tests/test_management.py that collect into a storage
// other than the static root, CollectOptions.Storage. Their storages are
// those of tests/staticfiles_tests/storage.py.

// dummyStorage is Django's DummyStorage: a storage without a path that saves
// nothing, has no file and reports the epoch as the time of each file.
type dummyStorage struct {
	files.InMemoryStorage
	// saved lists the names that Save was called with.
	saved []string
}

func (s *dummyStorage) Save(name string, _ io.Reader, _ int) (string, error) {
	s.saved = append(s.saved, name)
	return "dummy", nil
}

func (*dummyStorage) Delete(string) error { return nil }

func (*dummyStorage) Exists(string) (bool, error) { return false, nil }

func (*dummyStorage) ModifiedTime(string) (time.Time, error) { return time.Unix(0, 0).UTC(), nil }

// pathNotImplementedStorage is Django's PathNotImplementedStorage: the files
// of STATIC_ROOT through a storage without a path. Embedding the interface
// hides the Path method of the FileSystemStorage.
type pathNotImplementedStorage struct{ files.Storage }

// newPathNotImplementedStorage returns a pathNotImplementedStorage of root.
func newPathNotImplementedStorage(root string) pathNotImplementedStorage {
	return pathNotImplementedStorage{&files.FileSystemStorage{Location: root}}
}

// neverCopyRemoteStorage is Django's NeverCopyRemoteStorage: a
// pathNotImplementedStorage whose files are all newer than their sources, so
// that nothing is collected.
type neverCopyRemoteStorage struct{ pathNotImplementedStorage }

func (neverCopyRemoteStorage) ModifiedTime(string) (time.Time, error) {
	return time.Now().Add(30 * 24 * time.Hour), nil
}

// Ported from Django: tests/staticfiles_tests/test_management.py::TestCollectionNonLocalStorage.test_storage_properties
// Go: a storage without absolute paths has no Path method, where Django's
// path() raises NotImplementedError.
func TestCollectionNonLocalStorageStorageProperties(t *testing.T) {
	var storage files.Storage = &dummyStorage{}
	modified, err := storage.ModifiedTime("name")
	if err != nil {
		t.Fatal(err)
	}
	djangotest.AssertEqual(t, modified, time.Date(1970, 1, 1, 0, 0, 0, 0, time.UTC))
	if _, ok := storage.(files.LocalStorage); ok {
		t.Error("the storage has absolute paths")
	}
}

// TestCollectionNonLocalStorageNoFilesCreated saves the files in the storage
// and creates none in STATIC_ROOT.
//
// Ported from Django: tests/staticfiles_tests/test_management.py::TestCollectionNonLocalStorage.test_no_files_created
func TestCollectionNonLocalStorageNoFilesCreated(t *testing.T) {
	root := t.TempDir()
	storage := &dummyStorage{}
	runCollectstatic(t, newSite(t).finder(), staticfiles.CollectOptions{Root: root, Storage: storage})

	entries, err := os.ReadDir(root)
	if err != nil {
		t.Fatalf("read STATIC_ROOT: %v", err)
	}
	djangotest.AssertEqual(t, len(entries), 0)
	if !slices.Contains(storage.saved, "test.txt") {
		t.Errorf("the storage did not get test.txt: %q", storage.saved)
	}
}

// Ported from Django: tests/staticfiles_tests/test_management.py::TestCollectionClear.test_handle_path_notimplemented
func TestCollectionClearHandlePathNotImplemented(t *testing.T) {
	root := t.TempDir()
	clearCollectstatic(t, newSite(t).finder(), staticfiles.CollectOptions{
		Root:    root,
		Storage: newPathNotImplementedStorage(root),
	})
	assertFileNotFound(t, staticRoot(root), "cleared.txt")
}

// Ported from Django: tests/staticfiles_tests/test_management.py::TestCollectionLinks.test_no_remote_link
func TestCollectionLinksNoRemoteLink(t *testing.T) {
	root := t.TempDir()
	_, err := staticfiles.Collect(newSite(t).finder(), staticfiles.CollectOptions{
		Link:    true,
		Storage: newPathNotImplementedStorage(root),
	})
	djangotest.AssertErrorIs(t, err, staticfiles.ErrRemoteLink)
	djangotest.AssertEqual(t, err.Error(), "Can't symlink to a remote destination.")
}

// TestCollectStorageReplacesModifiedFiles saves a file of the storage again
// when its source is newer, and leaves a file that is not older.
//
// No Django test exists.
func TestCollectStorageReplacesModifiedFiles(t *testing.T) {
	s, root := newSite(t), t.TempDir()
	storage := newPathNotImplementedStorage(root)
	runCollectstatic(t, s.finder(), staticfiles.CollectOptions{Storage: storage})
	get := staticRoot(root)
	assertFileContains(t, get, "test.txt", "Can we find")

	past := time.Now().Add(-time.Hour)
	if err := os.Chtimes(filepath.Join(root, "test.txt"), past, past); err != nil {
		t.Fatal(err)
	}
	out := runCollectstatic(t, s.finder(), staticfiles.CollectOptions{Storage: storage, Verbosity: 2})
	assertIn(t, out, "Deleting 'test.txt'")
	assertIn(t, out, "Skipping 'test/file.txt' (not modified)")
	assertFileContains(t, get, "test.txt", "Can we find")
}

// TestCollectStorageRefusesManifest refuses to post-process a storage: the
// manifest works on the static root.
//
// No Django test exists.
func TestCollectStorageRefusesManifest(t *testing.T) {
	root := t.TempDir()
	_, err := staticfiles.Collect(newSite(t).finder(), staticfiles.CollectOptions{
		Storage:  newPathNotImplementedStorage(root),
		Manifest: staticfiles.NewManifest(root, "/static/"),
	})
	if err == nil {
		t.Fatal("Collect post-processed a storage")
	}
}
