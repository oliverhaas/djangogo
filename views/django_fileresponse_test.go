package views_test

import (
	"bytes"
	"io"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strconv"
	"testing"

	"github.com/oliverhaas/djangogo/djangotest"
	"github.com/oliverhaas/djangogo/files"
	"github.com/oliverhaas/djangogo/views"
)

// serveFile serves f with fr and returns the recorded response.
func serveFile(t *testing.T, fr views.FileResponder, f io.Reader) *httptest.ResponseRecorder {
	t.Helper()
	rec := httptest.NewRecorder()
	if err := fr.Serve(rec, f); err != nil {
		t.Fatal(err)
	}
	return rec
}

// pyTestFile writes a file named like Django's test module,
// test_fileresponse.py, and returns its path: the Go tests serve it where
// Django serves __file__.
func pyTestFile(t *testing.T) string {
	t.Helper()
	path := filepath.Join(t.TempDir(), "test_fileresponse.py")
	content := bytes.Repeat([]byte("# FileResponse test content.\n"), 20)
	if err := os.WriteFile(path, content, 0o600); err != nil {
		t.Fatal(err)
	}
	return path
}

// openFile opens path for reading and closes it when the test ends.
func openFile(t *testing.T, path string) *os.File {
	t.Helper()
	f, err := os.Open(path)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = f.Close() })
	return f
}

// fileSize returns the size of the file at path as a header value.
func fileSize(t *testing.T, path string, minus int64) string {
	t.Helper()
	info, err := os.Stat(path)
	if err != nil {
		t.Fatal(err)
	}
	return strconv.FormatInt(info.Size()-minus, 10)
}

// binaryContent is the buffer most of Django's tests serve.
func binaryContent() *bytes.Reader { return bytes.NewReader([]byte("binary content")) }

// unseekableBuffer is Django's UnseekableBytesIO positioned at pos: a
// bytes.Buffer reads like a file but cannot seek.
func unseekableBuffer(pos int) *bytes.Buffer {
	b := bytes.NewBufferString("binary content")
	b.Next(pos)
	return b
}

// Ported from Django: tests/responses/test_fileresponse.py::FileResponseTests.test_content_length_file
func TestFileResponseContentLengthFile(t *testing.T) {
	path := pyTestFile(t)
	rec := serveFile(t, views.FileResponder{}, openFile(t, path))
	djangotest.AssertEqual(t, rec.Header().Get("Content-Length"), fileSize(t, path, 0))
}

// Ported from Django: tests/responses/test_fileresponse.py::FileResponseTests.test_content_length_buffer
func TestFileResponseContentLengthBuffer(t *testing.T) {
	rec := serveFile(t, views.FileResponder{}, binaryContent())
	djangotest.AssertEqual(t, rec.Header().Get("Content-Length"), "14")
}

// Ported from Django: tests/responses/test_fileresponse.py::FileResponseTests.test_content_length_nonzero_starting_position_file
func TestFileResponseContentLengthNonzeroStartingPositionFile(t *testing.T) {
	path := pyTestFile(t)
	f := openFile(t, path)
	if _, err := f.Seek(10, io.SeekStart); err != nil {
		t.Fatal(err)
	}
	rec := serveFile(t, views.FileResponder{}, f)
	djangotest.AssertEqual(t, rec.Header().Get("Content-Length"), fileSize(t, path, 10))
}

// Ported from Django: tests/responses/test_fileresponse.py::FileResponseTests.test_content_length_nonzero_starting_position_buffer
func TestFileResponseContentLengthNonzeroStartingPositionBuffer(t *testing.T) {
	t.Run("BytesIO", func(t *testing.T) {
		buffer := binaryContent()
		if _, err := buffer.Seek(10, io.SeekStart); err != nil {
			t.Fatal(err)
		}
		rec := serveFile(t, views.FileResponder{}, buffer)
		djangotest.AssertEqual(t, rec.Header().Get("Content-Length"), "4")
	})
	t.Run("UnseekableBytesIO", func(t *testing.T) {
		rec := serveFile(t, views.FileResponder{}, unseekableBuffer(10))
		djangotest.AssertEqual(t, rec.Header().Get("Content-Length"), "4")
	})
}

// seekOnlyFile is the TestFile of Django's test: a file with Read, Seek,
// Name and Close and nothing else.
type seekOnlyFile struct{ f *os.File }

func (s seekOnlyFile) Read(p []byte) (int, error)                   { return s.f.Read(p) }
func (s seekOnlyFile) Seek(offset int64, whence int) (int64, error) { return s.f.Seek(offset, whence) }
func (s seekOnlyFile) Name() string                                 { return s.f.Name() }
func (s seekOnlyFile) Close() error                                 { return s.f.Close() }

// Ported from Django: tests/responses/test_fileresponse.py::FileResponseTests.test_content_length_nonzero_starting_position_file_seekable_no_tell
//
// Go: an io.Seeker always has a tell, Seek(0, io.SeekCurrent).
func TestFileResponseContentLengthNonzeroStartingPositionFileSeekableNoTell(t *testing.T) {
	path := pyTestFile(t)
	file := seekOnlyFile{f: openFile(t, path)}
	if _, err := file.Seek(10, io.SeekStart); err != nil {
		t.Fatal(err)
	}
	rec := serveFile(t, views.FileResponder{}, file)
	djangotest.AssertEqual(t, rec.Header().Get("Content-Length"), fileSize(t, path, 10))
}

// Ported from Django: tests/responses/test_fileresponse.py::FileResponseTests.test_content_type_file
func TestFileResponseContentTypeFile(t *testing.T) {
	rec := serveFile(t, views.FileResponder{}, openFile(t, pyTestFile(t)))
	djangotest.AssertIn(t, rec.Header().Get("Content-Type"), []string{"text/x-python", "text/plain"})
}

// Ported from Django: tests/responses/test_fileresponse.py::FileResponseTests.test_content_type_buffer
func TestFileResponseContentTypeBuffer(t *testing.T) {
	rec := serveFile(t, views.FileResponder{}, binaryContent())
	djangotest.AssertEqual(t, rec.Header().Get("Content-Type"), "application/octet-stream")
}

// Ported from Django: tests/responses/test_fileresponse.py::FileResponseTests.test_content_type_buffer_explicit
func TestFileResponseContentTypeBufferExplicit(t *testing.T) {
	rec := serveFile(t, views.FileResponder{ContentType: "video/webm"}, binaryContent())
	djangotest.AssertEqual(t, rec.Header().Get("Content-Type"), "video/webm")
}

// Ported from Django: tests/responses/test_fileresponse.py::FileResponseTests.test_content_type_buffer_explicit_default
func TestFileResponseContentTypeBufferExplicitDefault(t *testing.T) {
	rec := serveFile(t, views.FileResponder{ContentType: "text/html; charset=utf-8"}, binaryContent())
	djangotest.AssertEqual(t, rec.Header().Get("Content-Type"), "text/html; charset=utf-8")
}

// Ported from Django: tests/responses/test_fileresponse.py::FileResponseTests.test_content_type_buffer_named
//
// Go: a named buffer is a files.ContentFile.
func TestFileResponseContentTypeBufferNamed(t *testing.T) {
	file := filepath.Join(t.TempDir(), "test_fileresponse.py")
	for _, tc := range []struct {
		filename     string
		contentTypes []string
	}{
		{file, []string{"text/x-python", "text/plain"}},
		{file + "nosuchfile", []string{"application/octet-stream"}},
		{"test_fileresponse.py", []string{"text/x-python", "text/plain"}},
		{"test_fileresponse.pynosuchfile", []string{"application/octet-stream"}},
	} {
		t.Run(tc.filename, func(t *testing.T) {
			buffer := files.NewContentFile([]byte("binary content"), tc.filename)
			rec := serveFile(t, views.FileResponder{}, buffer)
			djangotest.AssertIn(t, rec.Header().Get("Content-Type"), tc.contentTypes)
		})
	}
}

// Ported from Django: tests/responses/test_fileresponse.py::FileResponseTests.test_content_disposition_file
func TestFileResponseContentDispositionFile(t *testing.T) {
	path := pyTestFile(t)
	for _, name := range []struct{ filename, header string }{
		{"", "test_fileresponse.py"},
		{"custom_name.py", "custom_name.py"},
	} {
		for _, disposition := range []struct {
			asAttachment bool
			header       string
		}{{false, "inline"}, {true, "attachment"}} {
			t.Run(name.filename+"/"+disposition.header, func(t *testing.T) {
				fr := views.FileResponder{Filename: name.filename, AsAttachment: disposition.asAttachment}
				rec := serveFile(t, fr, openFile(t, path))
				djangotest.AssertEqual(t, rec.Header().Get("Content-Disposition"),
					disposition.header+`; filename="`+name.header+`"`)
			})
		}
	}
}

// Ported from Django: tests/responses/test_fileresponse.py::FileResponseTests.test_content_disposition_escaping
func TestFileResponseContentDispositionEscaping(t *testing.T) {
	for _, tc := range []struct{ filename, escaped string }{
		{`multi-part-one";" dummy".txt`, `multi-part-one\";\" dummy\".txt`},
		{`multi-part-one\";" dummy".txt`, `multi-part-one\\\";\" dummy\".txt`},
		{`multi-part-one\";\" dummy".txt`, `multi-part-one\\\";\\\" dummy\".txt`},
	} {
		t.Run(tc.filename, func(t *testing.T) {
			rec := serveFile(t, views.FileResponder{Filename: tc.filename, AsAttachment: true}, binaryContent())
			djangotest.AssertEqual(t, rec.Header().Get("Content-Disposition"), `attachment; filename="`+tc.escaped+`"`)
		})
	}
}

// Ported from Django: tests/responses/test_fileresponse.py::FileResponseTests.test_content_disposition_buffer
func TestFileResponseContentDispositionBuffer(t *testing.T) {
	rec := serveFile(t, views.FileResponder{}, binaryContent())
	if _, ok := rec.Header()["Content-Disposition"]; ok {
		t.Errorf("Content-Disposition = %q, want none", rec.Header().Get("Content-Disposition"))
	}
}

// Ported from Django: tests/responses/test_fileresponse.py::FileResponseTests.test_content_disposition_buffer_attachment
func TestFileResponseContentDispositionBufferAttachment(t *testing.T) {
	rec := serveFile(t, views.FileResponder{AsAttachment: true}, binaryContent())
	djangotest.AssertEqual(t, rec.Header().Get("Content-Disposition"), "attachment")
}

// Ported from Django: tests/responses/test_fileresponse.py::FileResponseTests.test_content_disposition_buffer_explicit_filename
func TestFileResponseContentDispositionBufferExplicitFilename(t *testing.T) {
	for _, disposition := range []struct {
		asAttachment bool
		header       string
	}{{false, "inline"}, {true, "attachment"}} {
		fr := views.FileResponder{AsAttachment: disposition.asAttachment, Filename: "custom_name.py"}
		rec := serveFile(t, fr, binaryContent())
		djangotest.AssertEqual(t, rec.Header().Get("Content-Disposition"), disposition.header+`; filename="custom_name.py"`)
	}
}

// Ported from Django: tests/responses/test_fileresponse.py::FileResponseTests.test_response_buffer
//
// Go: Django's test_repr has no counterpart, a Go response has no repr.
func TestFileResponseResponseBuffer(t *testing.T) {
	rec := httptest.NewRecorder()
	if err := views.FileResponse(rec, binaryContent()); err != nil {
		t.Fatal(err)
	}
	djangotest.AssertEqual(t, rec.Code, 200)
	djangotest.AssertEqual(t, rec.Body.String(), "binary content")
}

// Ported from Django: tests/responses/test_fileresponse.py::FileResponseTests.test_response_nonzero_starting_position
func TestFileResponseResponseNonzeroStartingPosition(t *testing.T) {
	t.Run("BytesIO", func(t *testing.T) {
		buffer := binaryContent()
		if _, err := buffer.Seek(10, io.SeekStart); err != nil {
			t.Fatal(err)
		}
		djangotest.AssertEqual(t, serveFile(t, views.FileResponder{}, buffer).Body.String(), "tent")
	})
	t.Run("UnseekableBytesIO", func(t *testing.T) {
		djangotest.AssertEqual(t, serveFile(t, views.FileResponder{}, unseekableBuffer(10)).Body.String(), "tent")
	})
}

// Ported from Django: tests/responses/test_fileresponse.py::FileResponseTests.test_buffer_explicit_absolute_filename
func TestFileResponseBufferExplicitAbsoluteFilename(t *testing.T) {
	filename := filepath.Join(t.TempDir(), "test_fileresponse.py")
	rec := serveFile(t, views.FileResponder{Filename: filename}, binaryContent())
	djangotest.AssertEqual(t, rec.Header().Get("Content-Length"), "14")
	djangotest.AssertEqual(t, rec.Header().Get("Content-Disposition"), `inline; filename="test_fileresponse.py"`)
}

// Ported from Django: tests/responses/test_fileresponse.py::FileResponseTests.test_compressed_response
func TestFileResponseCompressedResponse(t *testing.T) {
	for _, tc := range []struct{ extension, mimetype string }{
		{".tar.gz", "application/gzip"},
		{".tar.br", "application/x-brotli"},
		{".tar.bz2", "application/x-bzip"},
		{".tar.xz", "application/x-xz"},
		{".tar.Z", "application/x-compress"},
	} {
		t.Run(tc.extension, func(t *testing.T) {
			tmp, err := os.CreateTemp(t.TempDir(), "*"+tc.extension)
			if err != nil {
				t.Fatal(err)
			}
			rec := serveFile(t, views.FileResponder{}, tmp)
			djangotest.AssertEqual(t, rec.Header().Get("Content-Type"), tc.mimetype)
			if _, ok := rec.Header()["Content-Encoding"]; ok {
				t.Errorf("Content-Encoding = %q, want none", rec.Header().Get("Content-Encoding"))
			}
		})
	}
}

// Ported from Django: tests/responses/test_fileresponse.py::FileResponseTests.test_unicode_attachment
func TestFileResponseUnicodeAttachment(t *testing.T) {
	fr := views.FileResponder{AsAttachment: true, ContentType: "application/vnd.oasis.opendocument.text"}
	rec := serveFile(t, fr, files.NewContentFile([]byte("binary content"), "祝您平安.odt"))
	djangotest.AssertEqual(t, rec.Header().Get("Content-Type"), "application/vnd.oasis.opendocument.text")
	djangotest.AssertEqual(t, rec.Header().Get("Content-Disposition"),
		"attachment; filename*=utf-8''%E7%A5%9D%E6%82%A8%E5%B9%B3%E5%AE%89.odt")
}

// Ported from Django: tests/utils_tests/test_http.py::ContentDispositionHeaderTests.test_basic
//
// Go: Django's None is "".
func TestContentDispositionHeader(t *testing.T) {
	for _, tc := range []struct {
		isAttachment bool
		filename     string
		want         string
	}{
		{false, "", ""},
		{false, "example", `inline; filename="example"`},
		{true, "", "attachment"},
		{true, "example", `attachment; filename="example"`},
		{true, `"example" file\name`, `attachment; filename="\"example\" file\\name"`},
		{true, "espécimen", "attachment; filename*=utf-8''esp%C3%A9cimen"},
		{true, `"espécimen" filename`, "attachment; filename*=utf-8''%22esp%C3%A9cimen%22%20filename"},
		{true, "some\nfile", "attachment; filename*=utf-8''some%0Afile"},
	} {
		t.Run(tc.filename, func(t *testing.T) {
			djangotest.AssertEqual(t, views.ContentDispositionHeader(tc.isAttachment, tc.filename), tc.want)
		})
	}
}

// No Go counterpart: tests/responses/test_fileresponse.py::FileResponseTests.test_repr: Python repr
