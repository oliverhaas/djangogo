package files

import (
	"errors"
	"fmt"
	"io"
	"io/fs"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

// No Go counterpart: tests/files/tests.py::FileTests checks Django's File
// wrapper of Python file objects (names, context managers, modes, line
// iteration, readable/writable/seekable, io wrappers and the
// django.core.files.locks module); Go content is an io.Reader, and
// FileSystemStorage locks the files it writes itself.

// No Go counterpart: tests/files/tests.py::NoNameFileTestCase checks the
// name and size of a File around a BytesIO; Go has no File wrapper.

// Ported from Django: tests/files/tests.py::ContentFileTestCase.test_content_file_default_name
func TestContentFileDefaultName(t *testing.T) {
	if name := NewContentFile([]byte("content"), "").Name(); name != "" {
		t.Errorf("Name = %q, want none", name)
	}
}

// Ported from Django: tests/files/tests.py::ContentFileTestCase.test_content_file_custom_name
func TestContentFileCustomName(t *testing.T) {
	const name = "I can have a name too!"
	if got := NewContentFile([]byte("content"), name).Name(); got != name {
		t.Errorf("Name = %q, want %q", got, name)
	}
}

// No Go counterpart: tests/files/tests.py::ContentFileTestCase.test_content_file_input_type,
// test_open_resets_file_to_start_and_returns_context_manager and
// test_size_changing_after_writing check the text mode, open() and write()
// of a ContentFile; a Go ContentFile reads bytes once.

// Ported from Django: tests/files/tests.py::InMemoryUploadedFileTests.test_open_resets_file_to_start_and_returns_context_manager
func TestInMemoryUploadedFileOpenResetsFileToStart(t *testing.T) {
	uf := NewSimpleUploadedFile("test", []byte("1"), "text/plain")
	for range 2 {
		r, err := uf.Open()
		must(t, err)
		content, err := io.ReadAll(r)
		must(t, err)
		must(t, r.Close())
		if string(content) != "1" {
			t.Errorf("content = %q, want %q", content, "1")
		}
	}
}

// tempUpload returns a TemporaryUploadedFile of content that the test
// closes.
func tempUpload(t *testing.T, name, content string) *UploadedFile {
	t.Helper()
	f, err := NewTemporaryUploadedFile(name, strings.NewReader(content), "text/plain")
	must(t, err)
	t.Cleanup(func() { _ = f.Close() })
	return f
}

// Ported from Django: tests/files/tests.py::TemporaryUploadedFileTests.test_extension_kept
func TestTemporaryUploadedFileExtensionKept(t *testing.T) {
	f := tempUpload(t, "test.txt", "")
	if path := f.TemporaryFilePath(); !strings.HasSuffix(path, ".upload.txt") {
		t.Errorf("TemporaryFilePath = %q, want the suffix .upload.txt", path)
	}
}

// Ported from Django: tests/files/tests.py::TemporaryUploadedFileTests.test_file_upload_temp_dir_pathlib
func TestTemporaryUploadedFileUploadTempDir(t *testing.T) {
	cfg := DefaultConfig()
	cfg.FileUploadTempDir = t.TempDir()
	defer Configure(cfg)()
	f := tempUpload(t, "test.txt", "")
	if !pathExists(f.TemporaryFilePath()) {
		t.Error("the temporary file is missing")
	}
	if dir := filepath.Dir(f.TemporaryFilePath()); dir != cfg.FileUploadTempDir {
		t.Errorf("directory = %q, want %q", dir, cfg.FileUploadTempDir)
	}
}

// No Go counterpart: tests/files/tests.py::DimensionClosingBug checks that
// get_image_dimensions() leaves an open file open and closes a file that it
// opened from a path; ReadImage reads an io.Reader and closes nothing.

// testImageFile opens the image name of testdata, Django's
// tests/files/<name>.
func testImageFile(t *testing.T, name string) *os.File {
	t.Helper()
	f, err := os.Open(filepath.Join("testdata", name))
	must(t, err)
	t.Cleanup(func() { _ = f.Close() })
	return f
}

// assertImageSize checks the size of the image that ReadImage reads from r.
func assertImageSize(t *testing.T, r io.Reader, width, height int) {
	t.Helper()
	img, err := ReadImage(r)
	must(t, err)
	if img.Width != width || img.Height != height {
		t.Errorf("size = %dx%d, want %dx%d", img.Width, img.Height, width, height)
	}
}

// Django compares with the size that Pillow reads; the port compares with
// the size in the header of test.png.
//
// Ported from Django: tests/files/tests.py::InconsistentGetImageDimensionsBug.test_multiple_calls
func TestGetImageDimensionsMultipleCalls(t *testing.T) {
	f := testImageFile(t, "test.png")
	for range 2 {
		_, err := f.Seek(0, io.SeekStart)
		must(t, err)
		assertImageSize(t, f, 16, 16)
	}
}

// Ported from Django: tests/files/tests.py::InconsistentGetImageDimensionsBug.test_bug_19457
func TestGetImageDimensionsBug19457(t *testing.T) {
	assertImageSize(t, testImageFile(t, "magic.png"), 666, 666)
}

// Django gets (None, None) for an invalid image; ReadImage returns an
// error.
//
// Ported from Django: tests/files/tests.py::GetImageDimensionsTests.test_invalid_image
func TestGetImageDimensionsInvalidImage(t *testing.T) {
	if img, err := ReadImage(testImageFile(t, "brokenimg.png")); err == nil {
		t.Errorf("ReadImage = %+v, want an error", img)
	}
}

// No Go counterpart: tests/files/tests.py::GetImageDimensionsTests.test_valid_image
// makes Pillow's parser fail with struct.error, and test_missing_file
// passes a path; ReadImage uses Go's image decoders and reads an io.Reader.

// Ported from Django: tests/files/tests.py::GetImageDimensionsTests.test_webp
func TestGetImageDimensionsWebp(t *testing.T) {
	assertImageSize(t, testImageFile(t, "test.webp"), 540, 405)
}

// replace sets *p to v for the rest of the test.
func replace[T any](t *testing.T, p *T, v T) {
	t.Helper()
	old := *p
	*p = v
	t.Cleanup(func() { *p = old })
}

// tempFile creates a file with content in a new temporary directory and
// returns its path.
func tempFile(t *testing.T, content string) string {
	t.Helper()
	f, err := os.CreateTemp(t.TempDir(), "")
	must(t, err)
	_, err = f.WriteString(content)
	must(t, errors.Join(err, f.Close()))
	return f.Name()
}

// Ported from Django: tests/files/tests.py::FileMoveSafeTests.test_file_move_overwrite
func TestFileMoveOverwrite(t *testing.T) {
	a, b := tempFile(t, ""), tempFile(t, "")
	// MoveSafe gives an error that matches fs.ErrExist if the destination
	// file exists and allowOverwrite is false.
	if err := MoveSafe(a, b, false); !errors.Is(err, fs.ErrExist) {
		t.Errorf("MoveSafe = %v, want an error that matches fs.ErrExist", err)
	}
	// It moves the file if allowOverwrite is true.
	must(t, MoveSafe(a, b, true))
}

// Ported from Django: tests/files/tests.py::FileMoveSafeTests.test_file_move_permissionerror
func TestFileMovePermissionError(t *testing.T) {
	permissionErr := fmt.Errorf("msg: %w", fs.ErrPermission)
	otherErr := errors.New("msg")
	fail := func(err error) func(string, string) error {
		return func(string, string) error { return err }
	}
	a, b, c := tempFile(t, ""), tempFile(t, ""), tempFile(t, "")
	// The failed rename makes MoveSafe copy the file.
	replace(t, &rename, fail(errors.New("rename")))
	replace(t, &copyStat, copyStat)
	replace(t, &copyMode, copyMode)
	origMode := copyMode

	// An error besides fs.ErrPermission isn't ignored.
	copyStat = fail(otherErr)
	if err := MoveSafe(a, b, true); !errors.Is(err, otherErr) {
		t.Errorf("MoveSafe = %v, want %v", err, otherErr)
	}
	// When copyStat fails with fs.ErrPermission, an error of copyMode
	// besides fs.ErrPermission isn't ignored.
	copyStat, copyMode = fail(permissionErr), fail(otherErr)
	if err := MoveSafe(a, b, true); !errors.Is(err, otherErr) {
		t.Errorf("MoveSafe = %v, want %v", err, otherErr)
	}
	// fs.ErrPermission of copyStat is ignored.
	copyMode = origMode
	must(t, MoveSafe(a, b, true))
	// fs.ErrPermission of copyMode is ignored too.
	copyMode = fail(permissionErr)
	must(t, MoveSafe(c, b, true))
}

// Ported from Django: tests/files/tests.py::FileMoveSafeTests.test_file_move_ensure_truncation
func TestFileMoveEnsureTruncation(t *testing.T) {
	src := tempFile(t, "content")
	dest := tempFile(t, "This is a longer content.")
	replace(t, &rename, func(string, string) error { return errors.New("rename") })
	must(t, MoveSafe(src, dest, true))
	content, err := os.ReadFile(dest)
	must(t, err)
	if string(content) != "content" {
		t.Errorf("content = %q, want %q", content, "content")
	}
}

// No Go counterpart: tests/files/tests.py::SpooledTempTests checks the size
// of a File around a SpooledTemporaryFile; Go has no File wrapper.
