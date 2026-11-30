package files

import (
	"errors"
	"fmt"
	"io"
	"io/fs"
	"mime/multipart"
	"os"
	"strings"
	"testing"
	"unicode/utf8"
)

// uploadBoundary is the multipart boundary of Django's test client.
const uploadBoundary = "BoUnDaRyStRiNg"

// candidateTraversalFileNames is CANDIDATE_TRAVERSAL_FILE_NAMES of Django's
// file upload tests.
var candidateTraversalFileNames = []string{
	"/tmp/hax0rd.txt",       // Absolute path, *nix-style.
	`C:\Windows\hax0rd.txt`, // Absolute path, win-style.
	"C:/Windows/hax0rd.txt", // Absolute path, broken-style.
	`\tmp\hax0rd.txt`,       // Absolute path, broken in a different way.
	`/tmp\hax0rd.txt`,       // Absolute path, broken by mixing.
	"subdir/hax0rd.txt",     // Descendant path, *nix-style.
	`subdir\hax0rd.txt`,     // Descendant path, win-style.
	`sub/dir\hax0rd.txt`,    // Descendant path, mixed.
	"../../hax0rd.txt",      // Relative path, *nix-style.
	`..\..\hax0rd.txt`,      // Relative path, win-style.
	`../..\hax0rd.txt`,      // Relative path, mixed.
	"..&#x2F;hax0rd.txt",    // HTML entities.
	"..&sol;hax0rd.txt",     // HTML entities.
}

// candidateInvalidFileNames is CANDIDATE_INVALID_FILE_NAMES of Django's file
// upload tests.
var candidateInvalidFileNames = []string{
	"/tmp/",     // Directory, *nix-style.
	`c:\tmp\`,   // Directory, win-style.
	"/tmp/.",    // Directory dot, *nix-style.
	`c:\tmp\.`,  // Directory dot, *nix-style.
	"/tmp/..",   // Parent directory, *nix-style.
	`c:\tmp\..`, // Parent directory, win-style.
	"",          // Empty filename.
}

// uploadPart is one file part of a multipart body.
type uploadPart struct {
	field, filename, content string
}

// echoUploads parses a multipart body with the parts, as Django's test
// client sends it, and returns the name of the uploaded file of each field,
// the answer of Django's file_upload_echo view.
func echoUploads(t *testing.T, parts []uploadPart) map[string]string {
	t.Helper()
	var b strings.Builder
	for _, p := range parts {
		b.WriteString(strings.Join([]string{
			"--" + uploadBoundary,
			fmt.Sprintf(`Content-Disposition: form-data; name="%s"; filename="%s"`, p.field, p.filename),
			"Content-Type: application/octet-stream",
			"",
			p.content,
		}, "\r\n"))
		b.WriteString("\r\n")
	}
	b.WriteString("--" + uploadBoundary + "--\r\n")
	form, err := multipart.NewReader(strings.NewReader(b.String()), uploadBoundary).ReadForm(1 << 20)
	if err != nil {
		t.Fatal(err)
	}
	out := map[string]string{}
	for field, f := range NewUploadedFiles(form) {
		out[field] = f[len(f)-1].Name
	}
	return out
}

// Ported from Django: tests/file_uploads/tests.py::FileUploadTests.test_blank_filenames
func TestUploadBlankFilenames(t *testing.T) {
	// Receiving file upload when filename is blank (before and after
	// sanitization) is okay.
	filenames := []string{
		"",
		// Normalized by the sanitizer of Internet Explorer paths.
		`C:\Windows\`,
		// Normalized by the base name.
		"/",
		"ends-with-slash/",
	}
	parts := make([]uploadPart, 0, len(filenames))
	for i, name := range filenames {
		parts = append(parts, uploadPart{fmt.Sprintf("file%d", i), name, "You got pwnd.\r\n"})
	}
	received := echoUploads(t, parts)
	// Empty filenames are ignored.
	for i := range filenames {
		if got, ok := received[fmt.Sprintf("file%d", i)]; ok {
			t.Errorf("file%d = %q, want no file", i, got)
		}
	}
}

// Django posts the name with a newline; Go's MIME reader ends a header line
// at a bare newline, so the port checks the cleaning of the name itself.
//
// Ported from Django: tests/file_uploads/tests.py::FileUploadTests.test_non_printable_chars_in_file_names
func TestUploadNonPrintableCharsInFileNames(t *testing.T) {
	// Non-printable chars are sanitized.
	if got := sanitizeUploadName("non-\x00printable\x00\n_chars.txt\x00"); got != "non-printable_chars.txt" {
		t.Errorf("got %q", got)
	}
}

// Ported from Django: tests/file_uploads/tests.py::FileUploadTests.test_dangerous_file_names
func TestUploadDangerousFileNames(t *testing.T) {
	// Uploaded file names are sanitized before they reach the view.
	parts := make([]uploadPart, 0, len(candidateTraversalFileNames))
	for i, name := range candidateTraversalFileNames {
		parts = append(parts, uploadPart{fmt.Sprintf("file%d", i), name, "You got pwnd.\r\n"})
	}
	received := echoUploads(t, parts)
	for i, name := range candidateTraversalFileNames {
		if got := received[fmt.Sprintf("file%d", i)]; got != "hax0rd.txt" {
			t.Errorf("%q: got %q", name, got)
		}
	}
}

// Ported from Django: tests/file_uploads/tests.py::FileUploadTests.test_filename_overflow
func TestUploadFilenameOverflow(t *testing.T) {
	// File names over 256 characters, which some platforms reject, get cut
	// to length.
	long := strings.Repeat("f", 300)
	cases := []struct{ field, filename, want string }{
		{"long_filename", long + ".txt", long[:251] + ".txt"},
		{"long_extension", "foo." + long, "." + long[:254]},
		{"no_extension", long, long[:255]},
		{"no_filename", "." + long, "." + long[:254]},
		{"long_everything", long + "." + long, "." + long[:254]},
	}
	parts := make([]uploadPart, 0, len(cases))
	for _, c := range cases {
		parts = append(parts, uploadPart{c.field, c.filename, "Oops."})
	}
	received := echoUploads(t, parts)
	for _, c := range cases {
		got := received[c.field]
		if got != c.want {
			t.Errorf("Mismatch for %s: got %q", c.field, got)
		}
		if n := utf8.RuneCountInString(got); n >= 256 {
			t.Errorf("Got a long file name (%d characters).", n)
		}
	}
}

// Ported from Django: tests/file_uploads/tests.py::MultiParserTests.test_sanitize_file_name
func TestSanitizeFileName(t *testing.T) {
	for _, name := range candidateTraversalFileNames {
		if got := sanitizeUploadName(name); got != "hax0rd.txt" {
			t.Errorf("%q: got %q", name, got)
		}
	}
}

// Django returns None for an invalid name; the Go function returns "".
//
// Ported from Django: tests/file_uploads/tests.py::MultiParserTests.test_sanitize_invalid_file_name
func TestSanitizeInvalidFileName(t *testing.T) {
	for _, name := range candidateInvalidFileNames {
		if got := sanitizeUploadName(name); got != "" {
			t.Errorf("%q: got %q", name, got)
		}
	}
}

// No Django test exists: the content type and its parameters come from the
// header of the part.
func TestNewUploadedFileContentType(t *testing.T) {
	body := "--" + uploadBoundary + "\r\n" +
		`Content-Disposition: form-data; name="doc"; filename="a.txt"` + "\r\n" +
		"Content-Type: text/plain; charset=utf-8; foo=bar\r\n\r\nhello\r\n" +
		"--" + uploadBoundary + "--\r\n"
	form, err := multipart.NewReader(strings.NewReader(body), uploadBoundary).ReadForm(1 << 20)
	if err != nil {
		t.Fatal(err)
	}
	f := NewUploadedFiles(form).Get("doc")
	if f == nil {
		t.Fatal("no file")
	}
	if f.ContentType != "text/plain" || f.Charset != "utf-8" || f.ContentTypeExtra["foo"] != "bar" || f.Size != 5 {
		t.Errorf("got %+v", f)
	}
	r, err := f.Open()
	if err != nil {
		t.Fatal(err)
	}
	defer r.Close()
	buf := make([]byte, 8)
	n, _ := r.Read(buf)
	if string(buf[:n]) != "hello" {
		t.Errorf("content = %q", buf[:n])
	}
}

// No Django test exists: a part that the multipart reader writes to a
// temporary file of its own gives an upload with a TemporaryFilePath, which
// a FileSystemStorage moves into place.
func TestNewUploadedFileOnDisk(t *testing.T) {
	body := "--" + uploadBoundary + "\r\n" +
		`Content-Disposition: form-data; name="doc"; filename="a.txt"` + "\r\n" +
		"Content-Type: text/plain\r\n\r\nhello\r\n" +
		"--" + uploadBoundary + "--\r\n"
	form, err := multipart.NewReader(strings.NewReader(body), uploadBoundary).ReadForm(1)
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = form.RemoveAll() }()
	f := NewUploadedFiles(form).Get("doc")
	tmp := f.TemporaryFilePath()
	if tmp == "" {
		t.Fatal("no temporary file")
	}
	r, err := f.Open()
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = r.Close() }()
	s := &FileSystemStorage{Location: t.TempDir()}
	name, err := s.Save(f.Name, r, 0)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := os.Stat(tmp); !errors.Is(err, fs.ErrNotExist) {
		t.Errorf("the temporary file is still there: %v", err)
	}
	stored, err := s.Open(name)
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = stored.Close() }()
	if content, err := io.ReadAll(stored); err != nil || string(content) != "hello" {
		t.Errorf("content = %q, %v", content, err)
	}
}
