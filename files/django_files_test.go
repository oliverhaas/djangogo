package files

import (
	"bufio"
	"bytes"
	"errors"
	"fmt"
	"io"
	"io/fs"
	"mime/multipart"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"
)

// Django's File wraps a Python file object. Go content is an io.Reader, so
// most tests of the wrapper have no Go counterpart.
//
// No Go counterpart: tests/files/tests.py::FileTests.test_unicode_file_name: Go has no File wrapper; a Go string holds any UTF-8 text, and repr() returning bytes was a Python 2 problem
// No Go counterpart: tests/files/tests.py::FileTests.test_context_manager: Go has no with statement; the caller closes a reader with Close, usually in a defer
// No Go counterpart: tests/files/tests.py::FileTests.test_open_resets_opened_file_to_start_and_returns_context_manager: Go has no File wrapper to reopen; UploadedFile.Open starts at the beginning, see TestInMemoryUploadedFileOpenResetsFileToStart
// No Go counterpart: tests/files/tests.py::FileTests.test_open_reopens_closed_file_and_returns_context_manager: same reason; os.Open opens a closed file again
// No Go counterpart: tests/files/tests.py::FileTests.test_namedtemporaryfile_closes: Django's NamedTemporaryFile works around Windows; Go's os.CreateTemp returns an *os.File, whose Close is checked by the compiler
// No Go counterpart: tests/files/tests.py::FileTests.test_file_mode: an UploadedFile has no mode attribute to confuse gzip; gzip.NewReader takes any io.Reader
// No Go counterpart: tests/files/tests.py::FileTests.test_readable: Go types state whether they read, write or seek in their interfaces (io.Reader, io.Writer, io.Seeker), which the compiler checks
// No Go counterpart: tests/files/tests.py::FileTests.test_writable: same reason
// No Go counterpart: tests/files/tests.py::FileTests.test_seekable: same reason
// No Go counterpart: tests/files/tests.py::FileTests.test_io_wrapper: Go has no TextIOWrapper; a Go reader gives bytes, and UTF-8 text needs no decoding layer
// No Go counterpart: tests/files/tests.py::FileTests.test_shared_lock: djangogo has no locks module; FileSystemStorage and MoveSafe take only the exclusive lock of TestExclusiveLock
// No Go counterpart: tests/files/tests.py::FileTests.test_open_supports_full_signature: Go has no File.open with an opener argument; os.OpenFile takes the flags
// No Go counterpart: tests/files/tests.py::NoNameFileTestCase.test_noname_file_default_name: a Go reader has no name attribute; the empty name of a ContentFile is checked by TestContentFileDefaultName

// Ported from Django: tests/files/tests.py::FileTests.test_unicode_uploadedfile_name
//
// Go: Django checks that repr() gives a str; the port checks that String
// keeps a name that is not ASCII.
func TestUnicodeUploadedFileName(t *testing.T) {
	uf := NewSimpleUploadedFile("¿Cómo?", nil, "text")
	if s := uf.String(); s != "¿Cómo?" {
		t.Errorf("String = %q, want %q", s, "¿Cómo?")
	}
}

// scanLines returns the lines that ScanLines splits the content of r into,
// the lines of Django's list(File(...)).
func scanLines(t *testing.T, r io.Reader) []string {
	t.Helper()
	sc := bufio.NewScanner(r)
	sc.Split(ScanLines)
	var lines []string
	for sc.Scan() {
		lines = append(lines, sc.Text())
	}
	must(t, sc.Err())
	return lines
}

// assertLines checks the lines that ScanLines splits the content of r into.
func assertLines(t *testing.T, r io.Reader, want ...string) {
	t.Helper()
	if got := scanLines(t, r); !slices.Equal(got, want) {
		t.Errorf("lines = %q, want %q", got, want)
	}
}

// chunkReader reads at most size bytes per call, as Django's File reads
// chunks of DEFAULT_CHUNK_SIZE bytes.
type chunkReader struct {
	r    io.Reader
	size int
}

// Read reads at most size bytes into p.
func (c chunkReader) Read(p []byte) (int, error) {
	return c.r.Read(p[:min(len(p), c.size)])
}

// Go: Django iterates over a File; the port splits a reader with ScanLines.
//
// Ported from Django: tests/files/tests.py::FileTests.test_file_iteration
func TestFileIteration(t *testing.T) {
	assertLines(t, bytes.NewReader([]byte("one\ntwo\nthree")), "one\n", "two\n", "three")
}

// Ported from Django: tests/files/tests.py::FileTests.test_file_iteration_windows_newlines
func TestFileIterationWindowsNewlines(t *testing.T) {
	assertLines(t, bytes.NewReader([]byte("one\r\ntwo\r\nthree")), "one\r\n", "two\r\n", "three")
}

// Ported from Django: tests/files/tests.py::FileTests.test_file_iteration_mac_newlines
func TestFileIterationMacNewlines(t *testing.T) {
	assertLines(t, bytes.NewReader([]byte("one\rtwo\rthree")), "one\r", "two\r", "three")
}

// Ported from Django: tests/files/tests.py::FileTests.test_file_iteration_mixed_newlines
func TestFileIterationMixedNewlines(t *testing.T) {
	assertLines(t, bytes.NewReader([]byte("one\rtwo\nthree\r\nfour")), "one\r", "two\n", "three\r\n", "four")
}

// Go: a chunkReader of 4 bytes stands for Django's DEFAULT_CHUNK_SIZE = 4:
// the scanner gets the content 4 bytes at a time.
//
// Ported from Django: tests/files/tests.py::FileTests.test_file_iteration_with_unix_newline_at_chunk_boundary
func TestFileIterationWithUnixNewlineAtChunkBoundary(t *testing.T) {
	// A boundary after \n: b'one\n...
	assertLines(t, chunkReader{bytes.NewReader([]byte("one\ntwo\nthree")), 4}, "one\n", "two\n", "three")
}

// Ported from Django: tests/files/tests.py::FileTests.test_file_iteration_with_windows_newline_at_chunk_boundary
func TestFileIterationWithWindowsNewlineAtChunkBoundary(t *testing.T) {
	// A boundary between \r and \n: b'one\r\n...
	assertLines(t, chunkReader{bytes.NewReader([]byte("one\r\ntwo\r\nthree")), 4}, "one\r\n", "two\r\n", "three")
}

// Ported from Django: tests/files/tests.py::FileTests.test_file_iteration_with_mac_newline_at_chunk_boundary
func TestFileIterationWithMacNewlineAtChunkBoundary(t *testing.T) {
	// A boundary after \r: b'one\r...
	assertLines(t, chunkReader{bytes.NewReader([]byte("one\rtwo\rthree")), 4}, "one\r", "two\r", "three")
}

// Go: Django's StringIO gives str lines; a Go scanner reads a
// strings.Reader the same way as bytes and gives the lines as strings with
// Text.
//
// Ported from Django: tests/files/tests.py::FileTests.test_file_iteration_with_text
func TestFileIterationWithText(t *testing.T) {
	assertLines(t, strings.NewReader("one\ntwo\nthree"), "one\n", "two\n", "three")
}

// Go: Go has no File wrapper; a ContentFile reads a bytes.Reader, whose Size
// is the length of the content.
//
// Ported from Django: tests/files/tests.py::NoNameFileTestCase.test_noname_file_get_size
func TestNonameFileGetSize(t *testing.T) {
	if size := NewContentFile([]byte("A file with no name"), "").Size(); size != 19 {
		t.Errorf("Size = %d, want 19", size)
	}
}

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

// No Go counterpart: tests/files/tests.py::ContentFileTestCase.test_content_file_input_type: a Go ContentFile holds bytes; a string converts to bytes without a text mode
// No Go counterpart: tests/files/tests.py::ContentFileTestCase.test_open_resets_file_to_start_and_returns_context_manager: a Go ContentFile has no open(); it is an io.ReadSeeker, which Seek starts again
// No Go counterpart: tests/files/tests.py::ContentFileTestCase.test_size_changing_after_writing: a Go ContentFile is read-only content; bytes.Buffer is Go's writable content in memory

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

// closeRecorder is a reader that records whether it was closed.
type closeRecorder struct {
	io.Reader
	closed bool
}

// Close records the call.
func (r *closeRecorder) Close() error {
	r.closed = true
	return nil
}

// Go: ReadImage gives an error for the empty reader, where Django returns
// (None, None).
//
// Ported from Django: tests/files/tests.py::DimensionClosingBug.test_not_closing_of_files
func TestReadImageNotClosingOfFiles(t *testing.T) {
	r := &closeRecorder{Reader: strings.NewReader("")}
	if img, err := ReadImage(r); err == nil {
		t.Errorf("ReadImage = %+v, want an error", img)
	}
	if r.closed {
		t.Error("ReadImage closed the reader it was given")
	}
}

// No Go counterpart: tests/files/tests.py::DimensionClosingBug.test_closing_of_filenames: ReadImage never opens a file by its name; the caller that opens a file closes it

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

// No Go counterpart: tests/files/tests.py::GetImageDimensionsTests.test_valid_image: it makes Pillow's parser fail with struct.error; ReadImage uses Go's image decoders
// No Go counterpart: tests/files/tests.py::GetImageDimensionsTests.test_missing_file: ReadImage reads an io.Reader, not a path; os.Open reports a missing file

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

// spooledUpload returns the upload of a file part with content, which the
// multipart reader keeps in memory up to maxMemory bytes and writes to a
// temporary file beyond, as Python's SpooledTemporaryFile spools.
func spooledUpload(t *testing.T, content string, maxMemory int64) *UploadedFile {
	t.Helper()
	body := "--" + uploadBoundary + "\r\n" +
		`Content-Disposition: form-data; name="file"; filename="something.txt"` + "\r\n" +
		"Content-Type: text/plain\r\n\r\n" + content + "\r\n" +
		"--" + uploadBoundary + "--\r\n"
	form, err := multipart.NewReader(strings.NewReader(body), uploadBoundary).ReadForm(maxMemory)
	must(t, err)
	t.Cleanup(func() { _ = form.RemoveAll() })
	f := NewUploadedFiles(form).Get("file")
	if f == nil {
		t.Fatal("the form has no file")
	}
	return f
}

// Go: Go has no SpooledTemporaryFile and no File wrapper around one. The
// multipart reader spools a file part in the same way; the port checks the
// size of the upload of a part kept in memory.
//
// Ported from Django: tests/files/tests.py::SpooledTempTests.test_in_memory_spooled_temp
func TestInMemorySpooledTemp(t *testing.T) {
	f := spooledUpload(t, "foo bar baz quux\n", 1<<20)
	if path := f.TemporaryFilePath(); path != "" {
		t.Errorf("TemporaryFilePath = %q, want the content in memory", path)
	}
	if f.Size != 17 {
		t.Errorf("Size = %d, want 17", f.Size)
	}
}

// Go: the part goes to a temporary file, as the content of Django's
// SpooledTemporaryFile(max_size=4) rolls over to disk.
//
// Ported from Django: tests/files/tests.py::SpooledTempTests.test_written_spooled_temp
func TestWrittenSpooledTemp(t *testing.T) {
	f := spooledUpload(t, "foo bar baz quux\n", 4)
	if f.TemporaryFilePath() == "" {
		t.Error("the content is not in a temporary file")
	}
	if f.Size != 17 {
		t.Errorf("Size = %d, want 17", f.Size)
	}
}
