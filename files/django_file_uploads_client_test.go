package files_test

import (
	"bytes"
	"context"
	"crypto/sha1" //nolint:gosec // Django's tests hash with SHA-1
	"encoding/base64"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"io/fs"
	"net/http"
	"net/http/httptest"
	"net/url"
	"os"
	"path"
	"path/filepath"
	"slices"
	"strconv"
	"strings"
	"syscall"
	"testing"

	"github.com/oliverhaas/djangogo/djangotest"
	"github.com/oliverhaas/djangogo/files"
	"github.com/oliverhaas/djangogo/orm"
)

// unicodeFilename is UNICODE_FILENAME of Django's file upload tests.
const unicodeFilename = "test-0123456789_中文_Orléans.jpg"

// uploadFolder is UPLOAD_FOLDER of Django's file upload tests.
const uploadFolder = "test_upload"

// fuStorage is the default storage of Django's file upload tests, at
// MEDIA_ROOT. newUploadClient points it at a new temporary directory.
var fuStorage = &files.FileSystemStorage{}

// fuFileModel is Django's file_uploads.FileModel.
type fuFileModel struct {
	ID       int64
	Testfile orm.FieldFile `orm:"upload_to=test_upload"`
}

// Meta stores the files of Testfile in fuStorage.
func (*fuFileModel) Meta() orm.Meta {
	return orm.Meta{Storage: map[string]files.Storage{"Testfile": fuStorage}}
}

// fuModels are the models of Django's file upload tests.
func fuModels() []any { return []any{&fuFileModel{}} }

// newUploadClient returns a client of the views of Django's file upload
// tests (file_uploads.urls), with MEDIA_ROOT in a new temporary directory.
// db is the database of the views that save a FileModel; the other tests
// pass nil.
func newUploadClient(t *testing.T, db *orm.DB) *djangotest.Client {
	t.Helper()
	fuStorage.Location = t.TempDir()
	mux := http.NewServeMux()
	mux.HandleFunc("/upload/", fileUploadView)
	mux.HandleFunc("/verify/", func(w http.ResponseWriter, r *http.Request) { fileUploadViewVerify(w, r, db) })
	mux.HandleFunc("/unicode_name/", func(w http.ResponseWriter, r *http.Request) { fileUploadUnicodeName(w, r, db) })
	mux.HandleFunc("/echo/", fileUploadEcho)
	mux.HandleFunc("/echo_content_type_extra/", fileUploadContentTypeExtra)
	mux.HandleFunc("/echo_content/", fileUploadEchoContent)
	mux.HandleFunc("/getlist_count/", fileUploadGetlistCount)
	mux.HandleFunc("/filename_case/", func(w http.ResponseWriter, r *http.Request) { fileUploadFilenameCaseView(w, r, db) })
	mux.HandleFunc("/quota/", fileUploadQuota)
	mux.HandleFunc("/quota/broken/", fileUploadQuotaBroken)
	mux.HandleFunc("/upload_errors/", fileUploadErrors)
	mux.HandleFunc("/temp_file/stop_upload/", tempFileView(func() tempFileHandler { return &stopUploadTemporaryFileHandler{} }))
	mux.HandleFunc("/temp_file/upload_interrupted/", tempFileView(func() tempFileHandler { return &files.TemporaryFileUploadHandler{} }))
	mux.HandleFunc("/fd_closing/{access}/", fileUploadFdClosing)
	mux.HandleFunc("/upload_traversal/", fileUploadTraversalView)
	return djangotest.NewClient(t, mux)
}

// quotaUploadHandler is QuotaUploadHandler of Django's file upload tests:
// it ends the upload, with a reset connection, when 5 MiB came.
type quotaUploadHandler struct {
	files.FileUploadHandler
	totalUpload int64
}

func (h *quotaUploadHandler) ReceiveDataChunk(data []byte, _ int64) ([]byte, error) {
	h.totalUpload += int64(len(data))
	if h.totalUpload >= 5<<20 {
		return nil, &files.StopUpload{ConnectionReset: true}
	}
	return data, nil
}

func (*quotaUploadHandler) FileComplete(int64) (*files.UploadedFile, error) { return nil, nil }

// stopUploadTemporaryFileHandler is StopUploadTemporaryFileHandler of
// Django's file upload tests: it stops the upload at the first chunk.
type stopUploadTemporaryFileHandler struct {
	files.TemporaryFileUploadHandler
}

func (*stopUploadTemporaryFileHandler) ReceiveDataChunk([]byte, int64) ([]byte, error) {
	return nil, &files.StopUpload{}
}

// errCustomUpload is CustomUploadError of Django's file upload tests.
var errCustomUpload = errors.New("Oops!") //nolint:revive,staticcheck // Django's message

// erroringUploadHandler is ErroringUploadHandler of Django's file upload
// tests: it fails at the first chunk.
type erroringUploadHandler struct {
	files.FileUploadHandler
}

func (*erroringUploadHandler) ReceiveDataChunk([]byte, int64) ([]byte, error) {
	return nil, errCustomUpload
}

func (*erroringUploadHandler) FileComplete(int64) (*files.UploadedFile, error) { return nil, nil }

// traversalUploadHandler is TraversalUploadHandler of Django's file upload
// tests: it writes each file to the folder under the name that the parse
// gives it, which is safe only when the name holds no directory.
//
// Go: the handler holds the content in memory, where Django's writes it to
// a temporary file in the folder first.
type traversalUploadHandler struct {
	files.FileUploadHandler
	uploadDir string
	content   bytes.Buffer
}

func (h *traversalUploadHandler) NewFile(info files.FileInfo) error {
	h.content.Reset()
	return h.FileUploadHandler.NewFile(info)
}

func (h *traversalUploadHandler) ReceiveDataChunk(data []byte, _ int64) ([]byte, error) {
	h.content.Write(data)
	return nil, nil
}

func (h *traversalUploadHandler) FileComplete(int64) (*files.UploadedFile, error) {
	if err := os.WriteFile(filepath.Join(h.uploadDir, h.FileName), h.content.Bytes(), 0o600); err != nil {
		return nil, err
	}
	return files.NewSimpleUploadedFile(h.FileName, h.content.Bytes(), h.ContentType), nil
}

// insertUploadHandler returns r with handler before its upload handlers,
// as Django's views call request.upload_handlers.insert(0, handler).
func insertUploadHandler(r *http.Request, handler files.UploadHandler) (*http.Request, error) {
	return files.WithUploadHandlers(r, append([]files.UploadHandler{handler}, files.UploadHandlers(r)...)...)
}

// fileUploadQuota is Django's file_upload_quota: it adds a handler and
// echoes the names of the files.
func fileUploadQuota(w http.ResponseWriter, r *http.Request) {
	r, err := insertUploadHandler(r, &quotaUploadHandler{})
	if err != nil {
		http.Error(w, err.Error(), http.StatusInternalServerError)
		return
	}
	fileUploadEcho(w, r)
}

// fileUploadQuotaBroken is Django's file_upload_quota_broken: a handler
// cannot be added after the parse.
//
// Go: the view answers the error with a status of 500, where Django's view
// raises it.
func fileUploadQuotaBroken(w http.ResponseWriter, r *http.Request) {
	echo := httptest.NewRecorder()
	fileUploadEcho(echo, r)
	if _, err := insertUploadHandler(r, &quotaUploadHandler{}); err != nil {
		http.Error(w, err.Error(), http.StatusInternalServerError)
		return
	}
	_, _ = w.Write(echo.Body.Bytes())
}

// fileUploadErrors is Django's file_upload_errors with the
// POSTAccessingHandler of test_file_error_blocking: after the error of the
// parse it reads the form again, as that handler reads request.POST while
// it handles the exception.
func fileUploadErrors(w http.ResponseWriter, r *http.Request) {
	r, err := insertUploadHandler(r, &erroringUploadHandler{})
	if err != nil {
		http.Error(w, err.Error(), http.StatusInternalServerError)
		return
	}
	if _, _, err := files.ParseForm(r); err != nil {
		_, _, again := files.ParseForm(r)
		http.Error(w, fmt.Sprintf("%v; again: %v", err, again), http.StatusInternalServerError)
		return
	}
	fileUploadEcho(w, r)
}

// tempFileHandler is an upload handler that keeps its temporary file.
type tempFileHandler interface {
	files.UploadHandler
	File() *files.UploadedFile
}

// tempFileView is Django's file_stop_upload_temporary_file and
// file_upload_interrupted_temporary_file: a new handler takes the place of
// the TemporaryFileUploadHandler, before the MemoryFileUploadHandler, and
// the view answers with the path of the temporary file of the handler.
func tempFileView(newHandler func() tempFileHandler) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		handler := newHandler()
		handlers := append([]files.UploadHandler{handler}, files.UploadHandlers(r)...)
		r, err := files.WithUploadHandlers(r, slices.Delete(handlers, 2, 3)...)
		if err != nil {
			http.Error(w, err.Error(), http.StatusInternalServerError)
			return
		}
		if _, _, ok := parseUpload(w, r); !ok {
			return
		}
		if handler.File() == nil {
			http.Error(w, "no file", http.StatusInternalServerError)
			return
		}
		writeJSON(w, map[string]string{"temp_path": handler.File().TemporaryFilePath()})
	}
}

// fileUploadFdClosing is Django's file_upload_fd_closing: it parses the
// body only when access is "t".
func fileUploadFdClosing(w http.ResponseWriter, r *http.Request) {
	if r.PathValue("access") == "t" {
		parseUpload(w, r)
	}
}

// fileUploadTraversalView is Django's file_upload_traversal_view: it adds
// a TraversalUploadHandler and answers with the name of its file.
func fileUploadTraversalView(w http.ResponseWriter, r *http.Request) {
	handler := &traversalUploadHandler{uploadDir: filepath.Join(fuStorage.Location, uploadFolder)}
	r, err := insertUploadHandler(r, handler)
	if err != nil {
		http.Error(w, err.Error(), http.StatusInternalServerError)
		return
	}
	if _, _, ok := parseUpload(w, r); !ok {
		return
	}
	writeJSON(w, map[string]string{"file_name": handler.FileName})
}

// parseUpload returns the form values and files of r, or answers 400 when
// the body cannot be parsed.
func parseUpload(w http.ResponseWriter, r *http.Request) (url.Values, files.UploadedFiles, bool) {
	values, uploads, err := files.ParseForm(r)
	if err != nil {
		http.Error(w, err.Error(), http.StatusBadRequest)
		return nil, nil, false
	}
	return values, uploads, true
}

// writeJSON answers with v as JSON (Django's JsonResponse).
func writeJSON(w http.ResponseWriter, v any) {
	w.Header().Set("Content-Type", "application/json")
	_ = json.NewEncoder(w).Encode(v)
}

// readUpload returns the content of f.
func readUpload(f *files.UploadedFile) ([]byte, error) {
	r, err := f.Open()
	if err != nil {
		return nil, err
	}
	defer func() { _ = r.Close() }()
	return io.ReadAll(r)
}

// sha1Hex returns the SHA-1 hash of b in hex (Django's
// hashlib.sha1(b).hexdigest()).
func sha1Hex(b []byte) string {
	sum := sha1.Sum(b) //nolint:gosec // Django's tests hash with SHA-1
	return hex.EncodeToString(sum[:])
}

// fileUploadView is Django's file_upload_view: a file upload comes with the
// form values.
func fileUploadView(w http.ResponseWriter, r *http.Request) {
	values, uploads, ok := parseUpload(w, r)
	if !ok {
		return
	}
	f := uploads.Get("file_field")
	if f == nil || !values.Has("name") {
		w.WriteHeader(http.StatusInternalServerError)
		return
	}
	// If a file is posted, the client posts only the file name, not the
	// full path.
	if path.Dir(f.Name) != "." {
		w.WriteHeader(http.StatusInternalServerError)
	}
}

// fileUploadViewVerify is Django's file_upload_view_verify: the SHA-1 hash
// of each value and file matches the value of its "_hash" field.
func fileUploadViewVerify(w http.ResponseWriter, r *http.Request, db *orm.DB) {
	values, uploads, ok := parseUpload(w, r)
	if !ok {
		return
	}
	hashes := map[string]string{}
	for key := range values {
		hashes[key] = sha1Hex([]byte(values.Get(key)))
	}
	for key := range uploads {
		content, err := readUpload(uploads.Get(key))
		if err != nil {
			http.Error(w, err.Error(), http.StatusInternalServerError)
			return
		}
		hashes[key] = sha1Hex(content)
	}
	for key, hash := range hashes {
		if strings.HasSuffix(key, "_hash") || !values.Has(key+"_hash") {
			continue
		}
		if values.Get(key+"_hash") != hash {
			w.WriteHeader(http.StatusInternalServerError)
			return
		}
	}
	// Adding a large file to the database succeeds.
	largefile := uploads.Get("file_field2")
	if err := orm.Query[fuFileModel](db).Create(r.Context(), &fuFileModel{Testfile: orm.FileUpload(largefile)}); err != nil {
		http.Error(w, err.Error(), http.StatusInternalServerError)
	}
}

// fileUploadUnicodeName is Django's file_upload_unicode_name: the Unicode
// name comes through, and the file keeps it in the storage.
func fileUploadUnicodeName(w http.ResponseWriter, r *http.Request, db *orm.DB) {
	_, uploads, ok := parseUpload(w, r)
	if !ok {
		return
	}
	uniNamedFile := uploads.Get("file_unicode")
	if uniNamedFile == nil || !strings.HasSuffix(uniNamedFile.Name, unicodeFilename) {
		w.WriteHeader(http.StatusInternalServerError)
		return
	}
	// The exotic characters are kept through the save of the file.
	fileModel := &fuFileModel{Testfile: orm.FileUpload(uniNamedFile)}
	if err := orm.Query[fuFileModel](db).Create(r.Context(), fileModel); err != nil {
		http.Error(w, err.Error(), http.StatusInternalServerError)
		return
	}
	storage, err := fileModel.Testfile.Storage()
	if err != nil {
		http.Error(w, err.Error(), http.StatusInternalServerError)
		return
	}
	if exists, err := storage.Exists(uploadFolder + "/" + uniNamedFile.Name); err != nil || !exists {
		w.WriteHeader(http.StatusInternalServerError)
	}
}

// fileUploadEcho is Django's file_upload_echo: the name of the uploaded file
// of each field.
func fileUploadEcho(w http.ResponseWriter, r *http.Request) {
	_, uploads, ok := parseUpload(w, r)
	if !ok {
		return
	}
	out := map[string]string{}
	for key := range uploads {
		out[key] = uploads.Get(key).Name
	}
	writeJSON(w, out)
}

// fileUploadEchoContent is Django's file_upload_echo_content: the content of
// the uploaded file of each field.
func fileUploadEchoContent(w http.ResponseWriter, r *http.Request) {
	_, uploads, ok := parseUpload(w, r)
	if !ok {
		return
	}
	out := map[string]string{}
	for key := range uploads {
		content, err := readUpload(uploads.Get(key))
		if err != nil {
			http.Error(w, err.Error(), http.StatusInternalServerError)
			return
		}
		out[key] = string(content)
	}
	writeJSON(w, out)
}

// fileUploadGetlistCount is Django's file_upload_getlist_count: the number
// of files of each field.
func fileUploadGetlistCount(w http.ResponseWriter, r *http.Request) {
	_, uploads, ok := parseUpload(w, r)
	if !ok {
		return
	}
	counts := map[string]int{}
	for key, list := range uploads {
		counts[key] = len(list)
	}
	writeJSON(w, counts)
}

// fileUploadFilenameCaseView is Django's file_upload_filename_case_view: it
// saves the file in a FileModel and answers with its primary key.
func fileUploadFilenameCaseView(w http.ResponseWriter, r *http.Request, db *orm.DB) {
	_, uploads, ok := parseUpload(w, r)
	if !ok {
		return
	}
	obj := &fuFileModel{Testfile: orm.FileUpload(uploads.Get("file_field"))}
	if err := orm.Query[fuFileModel](db).Create(r.Context(), obj); err != nil {
		http.Error(w, err.Error(), http.StatusInternalServerError)
		return
	}
	_, _ = fmt.Fprintf(w, "%d", obj.ID)
}

// fileUploadContentTypeExtra is Django's file_upload_content_type_extra: the
// parameters of the content type of each file.
func fileUploadContentTypeExtra(w http.ResponseWriter, r *http.Request) {
	_, uploads, ok := parseUpload(w, r)
	if !ok {
		return
	}
	params := map[string]map[string]string{}
	for key := range uploads {
		params[key] = uploads.Get(key).ContentTypeExtra
	}
	writeJSON(w, params)
}

// tempUpload returns an upload of content in a temporary file named name,
// the NamedTemporaryFile that Django's tests post.
func tempUpload(t *testing.T, name string, content []byte, contentType string) *files.UploadedFile {
	t.Helper()
	f, err := files.NewTemporaryUploadedFile(name, bytes.NewReader(content), contentType)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = f.Close() })
	return f
}

// postMultipart posts a raw multipart body with Django's boundary, as
// Django's tests post a FakePayload with client.request.
func postMultipart(c *djangotest.Client, path, payload string) *djangotest.Response {
	return c.Post(path, payload, djangotest.ContentType(djangotest.MultipartContentType))
}

// jsonOf decodes the JSON body of resp.
func jsonOf[T any](t *testing.T, resp *djangotest.Response) T {
	t.Helper()
	var v T
	if err := resp.JSON(&v); err != nil {
		t.Fatalf("%v: %s", err, resp.Body)
	}
	return v
}

// The Go UploadedFile names the error that Django's constructor raises.
//
// Ported from Django: tests/file_uploads/tests.py::FileUploadTests.test_upload_name_is_validated
func TestUploadNameIsValidated(t *testing.T) {
	for _, fileName := range []string{"/tmp/", "/tmp/..", "/tmp/."} {
		t.Run(fileName, func(t *testing.T) {
			f, err := files.NewTemporaryUploadedFile(fileName, nil, "")
			if !errors.Is(err, files.ErrSuspiciousFileOperation) {
				t.Errorf("err = %v, want a suspicious file operation", err)
			}
			if f != nil {
				_ = f.Close()
			}
		})
	}
}

// Ported from Django: tests/file_uploads/tests.py::FileUploadTests.test_simple_upload
func TestSimpleUpload(t *testing.T) {
	content, err := os.ReadFile("django_file_uploads_client_test.go")
	if err != nil {
		t.Fatal(err)
	}
	self, err := filepath.Abs("django_file_uploads_client_test.go")
	if err != nil {
		t.Fatal(err)
	}
	c := newUploadClient(t, nil)
	resp := c.Post("/upload/", djangotest.Multipart{
		Values: url.Values{"name": {"Ringo"}},
		Files:  files.UploadedFiles{"file_field": {tempUpload(t, self, content, "")}},
	})
	if resp.StatusCode != http.StatusOK {
		t.Errorf("status = %d", resp.StatusCode)
	}
}

// Ported from Django: tests/file_uploads/tests.py::FileUploadTests.test_large_upload
func TestLargeUpload(t *testing.T) {
	djangotest.EachDB(t, fuModels(), func(t *testing.T, db *orm.DB) {
		content1 := bytes.Repeat([]byte("a"), 1<<21)
		content2 := bytes.Repeat([]byte("a"), 10<<20)
		data := djangotest.Multipart{
			Values: url.Values{
				"name":             {"Ringo"},
				"name_hash":        {sha1Hex([]byte("Ringo"))},
				"file_field1_hash": {sha1Hex(content1)},
				"file_field2_hash": {sha1Hex(content2)},
			},
			Files: files.UploadedFiles{
				"file_field1": {tempUpload(t, "tmp.file1", content1, "")},
				"file_field2": {tempUpload(t, "tmp.file2", content2, "")},
			},
		}
		resp := newUploadClient(t, db).Post("/verify/", data)
		if resp.StatusCode != http.StatusOK {
			t.Errorf("status = %d: %s", resp.StatusCode, resp.Body)
		}
	})
}

// base64Payload is the body of _test_base64_upload of Django's file upload
// tests: a file with the content encoded.
func base64Payload(encoded string) string {
	return strings.Join([]string{
		"--" + djangotest.Boundary,
		`Content-Disposition: form-data; name="file"; filename="test.txt"`,
		"Content-Type: application/octet-stream",
		"Content-Transfer-Encoding: base64",
		"",
	}, "\r\n") + "\r\n" + encoded + "\r\n--" + djangotest.Boundary + "--\r\n"
}

// encodebytes is Python's base64.encodebytes: base64 in lines of 76
// characters, each ending with a newline.
func encodebytes(b []byte) string {
	s := base64.StdEncoding.EncodeToString(b)
	var out strings.Builder
	for len(s) > 76 {
		out.WriteString(s[:76] + "\n")
		s = s[76:]
	}
	out.WriteString(s + "\n")
	return out.String()
}

// Ported from Django: tests/file_uploads/tests.py::FileUploadTests.test_base64_upload
// Ported from Django: tests/file_uploads/tests.py::FileUploadTests.test_big_base64_upload
// Ported from Django: tests/file_uploads/tests.py::FileUploadTests.test_big_base64_newlines_upload
func TestUploadBase64(t *testing.T) {
	cases := []struct {
		name, content string
		encode        func([]byte) string
	}{
		{"base64_upload", "This data will be transmitted base64-encoded.", base64.StdEncoding.EncodeToString},
		{"big_base64_upload", strings.Repeat("Big data", 68000), base64.StdEncoding.EncodeToString}, // > 512Kb
		{"big_base64_newlines_upload", strings.Repeat("Big data", 68000), encodebytes},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			resp := postMultipart(newUploadClient(t, nil), "/echo_content/", base64Payload(tc.encode([]byte(tc.content))))
			if got := jsonOf[map[string]string](t, resp)["file"]; got != tc.content {
				t.Errorf("file has %d bytes, want the %d bytes of the content", len(got), len(tc.content))
			}
		})
	}
}

// Ported from Django: tests/file_uploads/tests.py::FileUploadTests.test_base64_invalid_upload
func TestUploadBase64Invalid(t *testing.T) {
	resp := postMultipart(newUploadClient(t, nil), "/echo_content/", base64Payload("!"))
	if got, ok := jsonOf[map[string]string](t, resp)["file"]; !ok || got != "" {
		t.Errorf("file = %q (%v), want an empty file", got, ok)
	}
}

// Ported from Django: tests/file_uploads/tests.py::FileUploadTests.test_unicode_file_name
func TestUploadUnicodeFileName(t *testing.T) {
	djangotest.EachDB(t, fuModels(), func(t *testing.T, db *orm.DB) {
		// The file name holds Chinese symbols and an accented character.
		file1 := tempUpload(t, filepath.Join(t.TempDir(), unicodeFilename), bytes.Repeat([]byte("b"), 1<<10), "")
		resp := newUploadClient(t, db).Post("/unicode_name/", djangotest.Multipart{
			Files: files.UploadedFiles{"file_unicode": {file1}},
		})
		if resp.StatusCode != http.StatusOK {
			t.Errorf("status = %d: %s", resp.StatusCode, resp.Body)
		}
	})
}

// unicodeNamePayload is the body of Django's RFC 2231 tests, with the
// Content-Disposition header disposition.
func unicodeNamePayload(disposition string) string {
	return strings.Join([]string{
		"--" + djangotest.Boundary,
		disposition,
		"Content-Type: application/octet-stream",
		"",
		"You got pwnd.\r\n",
		"\r\n--" + djangotest.Boundary + "--\r\n",
	}, "\r\n")
}

// Ported from Django: tests/file_uploads/tests.py::FileUploadTests.test_unicode_file_name_rfc2231
// Ported from Django: tests/file_uploads/tests.py::FileUploadTests.test_unicode_name_rfc2231
// Ported from Django: tests/file_uploads/tests.py::FileUploadTests.test_unicode_file_name_rfc2231_with_double_quotes
// Ported from Django: tests/file_uploads/tests.py::FileUploadTests.test_unicode_name_rfc2231_with_double_quotes
func TestUploadUnicodeNameRFC2231(t *testing.T) {
	// Receiving a file upload when the file name is encoded with RFC 2231.
	quoted := url.PathEscape(unicodeFilename)
	cases := map[string]string{
		"file_name":                    `Content-Disposition: form-data; name="file_unicode"; filename*=UTF-8''` + quoted,
		"name":                         `Content-Disposition: form-data; name*=UTF-8''file_unicode; filename*=UTF-8''` + quoted,
		"file_name_with_double_quotes": `Content-Disposition: form-data; name="file_unicode"; filename*="UTF-8''` + quoted + `"`,
		"name_with_double_quotes":      `Content-Disposition: form-data; name*="UTF-8''file_unicode"; filename*="UTF-8''` + quoted + `"`,
	}
	for name, disposition := range cases {
		t.Run(name, func(t *testing.T) {
			djangotest.EachDB(t, fuModels(), func(t *testing.T, db *orm.DB) {
				resp := postMultipart(newUploadClient(t, db), "/unicode_name/", unicodeNamePayload(disposition))
				if resp.StatusCode != http.StatusOK {
					t.Errorf("status = %d: %s", resp.StatusCode, resp.Body)
				}
			})
		})
	}
}

// Ported from Django: tests/file_uploads/tests.py::FileUploadTests.test_file_content
func TestUploadFileContent(t *testing.T) {
	noContentType := tempUpload(t, "tmp.ctype_extra", []byte("no content"), "")
	simpleFile := tempUpload(t, "tmp.ctype_extra", []byte("text content"), "text/plain")
	// Go has no file object without a name, such as a StringIO or a BytesIO;
	// uploads without a name stand in for them.
	stringIO := files.NewSimpleUploadedFile("", []byte("string content"), "")
	bytesIO := files.NewSimpleUploadedFile("", []byte("binary content"), "application/octet-stream")
	resp := newUploadClient(t, nil).Post("/echo_content/", djangotest.Multipart{
		Files: files.UploadedFiles{
			"no_content_type": {noContentType},
			"simple_file":     {simpleFile},
			"string":          {stringIO},
			"binary":          {bytesIO},
		},
	})
	received := jsonOf[map[string]string](t, resp)
	want := map[string]string{
		"no_content_type": "no content",
		"simple_file":     "text content",
		"string":          "string content",
		"binary":          "binary content",
	}
	for key, content := range want {
		if received[key] != content {
			t.Errorf("%s = %q, want %q", key, received[key], content)
		}
	}
}

// Django sets the content type "text/plain; test-key=test_value" on the
// file; the Go UploadedFile keeps the parameters in ContentTypeExtra.
//
// Ported from Django: tests/file_uploads/tests.py::FileUploadTests.test_content_type_extra
func TestUploadContentTypeExtra(t *testing.T) {
	// Uploaded files have the parameters of their content type.
	noContentType := tempUpload(t, "tmp.ctype_extra", []byte("something"), "")
	simpleFile := tempUpload(t, "tmp.ctype_extra", []byte("something"), "text/plain")
	simpleFile.ContentTypeExtra = map[string]string{"test-key": "test_value"}
	resp := newUploadClient(t, nil).Post("/echo_content_type_extra/", djangotest.Multipart{
		Files: files.UploadedFiles{
			"no_content_type": {noContentType},
			"simple_file":     {simpleFile},
		},
	})
	received := jsonOf[map[string]map[string]string](t, resp)
	if got, ok := received["no_content_type"]; !ok || got == nil || len(got) != 0 {
		t.Errorf("no_content_type = %v, want {}", got)
	}
	if got := received["simple_file"]; len(got) != 1 || got["test-key"] != "test_value" {
		t.Errorf("simple_file = %v", got)
	}
}

// Ported from Django: tests/file_uploads/tests.py::FileUploadTests.test_truncated_multipart_handled_gracefully
func TestUploadTruncatedMultipartHandledGracefully(t *testing.T) {
	// An incomplete multipart message gives no values and no files.
	payload := strings.Join([]string{
		"--" + djangotest.Boundary,
		`Content-Disposition: form-data; name="file"; filename="foo.txt"`,
		"Content-Type: application/octet-stream",
		"",
		"file contents" + "--" + djangotest.Boundary + "--",
		"",
	}, "\r\n")
	resp := postMultipart(newUploadClient(t, nil), "/echo/", payload[:len(payload)-10])
	if got := jsonOf[map[string]string](t, resp); got == nil || len(got) != 0 {
		t.Errorf("got %v, want {}", got)
	}
}

// Ported from Django: tests/file_uploads/tests.py::FileUploadTests.test_empty_multipart_handled_gracefully
func TestUploadEmptyMultipartHandledGracefully(t *testing.T) {
	// An empty multipart message gives no values and no files.
	resp := postMultipart(newUploadClient(t, nil), "/echo/", "")
	if got := jsonOf[map[string]string](t, resp); got == nil || len(got) != 0 {
		t.Errorf("got %v, want {}", got)
	}
}

// Ported from Django: tests/file_uploads/tests.py::FileUploadTests.test_custom_upload_handler
func TestUploadCustomUploadHandler(t *testing.T) {
	c := newUploadClient(t, nil)
	// A small file (under the 5M quota)
	smallfile := tempUpload(t, "smallfile", bytes.Repeat([]byte("a"), 1<<21), "")
	// A big file (over the quota)
	bigfile := tempUpload(t, "bigfile", bytes.Repeat([]byte("a"), 10<<20), "")
	// Small file posting works.
	resp := c.Post("/quota/", djangotest.Multipart{Files: files.UploadedFiles{"f": {smallfile}}})
	if _, ok := jsonOf[map[string]string](t, resp)["f"]; !ok {
		t.Errorf("the small file did not come through: %s", resp.Body)
	}
	// Large files don't go through.
	resp = c.Post("/quota/", djangotest.Multipart{Files: files.UploadedFiles{"f": {bigfile}}})
	if _, ok := jsonOf[map[string]string](t, resp)["f"]; ok {
		t.Errorf("the big file came through: %s", resp.Body)
	}
}

// Go: the view answers the error with a status of 500, where Django's test
// client raises the AttributeError of the view.
//
// Ported from Django: tests/file_uploads/tests.py::FileUploadTests.test_broken_custom_upload_handler
func TestUploadBrokenCustomUploadHandler(t *testing.T) {
	file := tempUpload(t, "file", bytes.Repeat([]byte("a"), 1<<21), "")
	resp := newUploadClient(t, nil).Post("/quota/broken/", djangotest.Multipart{Files: files.UploadedFiles{"f": {file}}})
	msg := "You cannot alter upload handlers after the upload has been processed."
	if resp.StatusCode != http.StatusInternalServerError || strings.TrimSpace(resp.Content()) != msg {
		t.Errorf("status = %d: %s, want 500: %s", resp.StatusCode, resp.Body, msg)
	}
}

// Ported from Django: tests/file_uploads/tests.py::FileUploadTests.test_stop_upload_temporary_file_handler
func TestUploadStopUploadTemporaryFileHandler(t *testing.T) {
	tempFile := tempUpload(t, "temp_file", []byte("a"), "")
	resp := newUploadClient(t, nil).Post("/temp_file/stop_upload/", djangotest.Multipart{Files: files.UploadedFiles{"file": {tempFile}}})
	tempPath := jsonOf[map[string]string](t, resp)["temp_path"]
	if _, err := os.Stat(tempPath); tempPath == "" || !errors.Is(err, fs.ErrNotExist) {
		t.Errorf("temporary file %q: %v, want it removed", tempPath, err)
	}
}

// Go: the body leaves out the closing boundary, where Django's test stops
// its Parser after the file part.
//
// Ported from Django: tests/file_uploads/tests.py::FileUploadTests.test_upload_interrupted_temporary_file_handler
func TestUploadInterruptedTemporaryFileHandler(t *testing.T) {
	// Simulate an interrupted upload by omitting the closing boundary.
	payload := strings.Join([]string{
		"--" + djangotest.Boundary,
		`Content-Disposition: form-data; name="file"; filename="temp_file"`,
		"Content-Type: application/octet-stream",
		"",
		"a",
	}, "\r\n")
	resp := postMultipart(newUploadClient(t, nil), "/temp_file/upload_interrupted/", payload)
	tempPath := jsonOf[map[string]string](t, resp)["temp_path"]
	if _, err := os.Stat(tempPath); tempPath == "" || !errors.Is(err, fs.ErrNotExist) {
		t.Errorf("temporary file %q: %v, want it removed", tempPath, err)
	}
}

// Ported from Django: tests/file_uploads/tests.py::FileUploadTests.test_filename_traversal_upload
func TestUploadFilenameTraversal(t *testing.T) {
	for _, fileName := range []string{"..&#x2F;test.txt", "..&sol;test.txt"} {
		t.Run(fileName, func(t *testing.T) {
			c := newUploadClient(t, nil)
			uploadTo := filepath.Join(fuStorage.Location, uploadFolder)
			if err := os.MkdirAll(uploadTo, 0o750); err != nil {
				t.Fatal(err)
			}
			payload := strings.Join([]string{
				"--" + djangotest.Boundary,
				`Content-Disposition: form-data; name="my_file"; filename="` + fileName + `";`,
				"Content-Type: text/plain",
				"",
				"file contents.\r\n",
				"\r\n--" + djangotest.Boundary + "--\r\n",
			}, "\r\n")
			resp := postMultipart(c, "/upload_traversal/", payload)
			if resp.StatusCode != http.StatusOK {
				t.Fatalf("status = %d: %s", resp.StatusCode, resp.Body)
			}
			djangotest.AssertEqual(t, jsonOf[map[string]string](t, resp)["file_name"], "test.txt")
			if _, err := os.Stat(filepath.Join(fuStorage.Location, "test.txt")); !errors.Is(err, fs.ErrNotExist) {
				t.Errorf("test.txt is in MEDIA_ROOT: %v", err)
			}
			if _, err := os.Stat(filepath.Join(uploadTo, "test.txt")); err != nil {
				t.Errorf("test.txt is not in UPLOAD_TO: %v", err)
			}
		})
	}
}

// Ported from Django: tests/file_uploads/tests.py::FileUploadTests.test_upload_large_header_fields
func TestUploadLargeHeaderFields(t *testing.T) {
	payload := strings.Join([]string{
		"--" + djangotest.Boundary,
		`Content-Disposition: form-data; name="my_file"; filename="test.txt"`,
		"Content-Type: text/plain",
		"X-Long-Header: " + strings.Repeat("-", 500),
		"",
		"file contents",
		"--" + djangotest.Boundary + "--\r\n",
	}, "\r\n")
	resp := postMultipart(newUploadClient(t, nil), "/echo_content/", payload)
	if resp.StatusCode != http.StatusOK {
		t.Fatalf("status = %d: %s", resp.StatusCode, resp.Body)
	}
	if got := jsonOf[map[string]string](t, resp); len(got) != 1 || got["my_file"] != "file contents" {
		t.Errorf("got %v", got)
	}
}

// Ported from Django: tests/file_uploads/tests.py::FileUploadTests.test_upload_header_fields_too_large
func TestUploadHeaderFieldsTooLarge(t *testing.T) {
	payload := strings.Join([]string{
		"--" + djangotest.Boundary,
		`Content-Disposition: form-data; name="my_file"; filename="test.txt"`,
		"Content-Type: text/plain",
		"X-Long-Header: " + strings.Repeat("-", 1024+1),
		"",
		"file contents",
		"--" + djangotest.Boundary + "--\r\n",
	}, "\r\n")
	resp := postMultipart(newUploadClient(t, nil), "/echo_content/", payload)
	if resp.StatusCode != http.StatusBadRequest {
		t.Errorf("status = %d: %s, want 400", resp.StatusCode, resp.Body)
	}
}

// Ported from Django: tests/file_uploads/tests.py::FileUploadTests.test_fileupload_getlist
func TestUploadGetlist(t *testing.T) {
	file1 := tempUpload(t, "tmp", bytes.Repeat([]byte("a"), 1<<23), "")
	file2 := tempUpload(t, "tmp", bytes.Repeat([]byte("a"), 2<<18), "")
	file2a := tempUpload(t, "tmp", bytes.Repeat([]byte("a"), 5<<20), "")
	resp := newUploadClient(t, nil).Post("/getlist_count/", djangotest.Multipart{
		Values: url.Values{
			"field1": {"test"},
			"field2": {"test3"},
			"field3": {"test5"},
			"field4": {"test6"},
			"field5": {"test7"},
		},
		Files: files.UploadedFiles{
			"file1": {file1},
			"file2": {file2, file2a},
		},
	})
	got := jsonOf[map[string]int](t, resp)
	if got["file1"] != 1 || got["file2"] != 2 {
		t.Errorf("got %v", got)
	}
}

// fdClosingFiles are the files that Django's fd closing tests post.
func fdClosingFiles(t *testing.T) djangotest.Multipart {
	t.Helper()
	return djangotest.Multipart{Files: files.UploadedFiles{
		"file":  {tempUpload(t, "f1", nil, "")},
		"file2": {tempUpload(t, "f2a", nil, ""), tempUpload(t, "f2b", nil, "")},
	}}
}

// Go: a file in memory holds nothing to close, so a
// FILE_UPLOAD_MAX_MEMORY_SIZE of 0 puts the files in temporary files, and
// the test checks that these are removed after the request.
//
// Ported from Django: tests/file_uploads/tests.py::FileUploadTests.test_fileuploads_closed_at_request_end
func TestUploadFileuploadsClosedAtRequestEnd(t *testing.T) {
	cfg := files.CurrentConfig()
	cfg.FileUploadMaxMemorySize = 0
	t.Cleanup(files.Configure(cfg))
	resp := newUploadClient(t, nil).Post("/fd_closing/t/", fdClosingFiles(t))
	// The files were parsed.
	_, uploads, ok := files.ParsedForm(resp.Request)
	if !ok {
		t.Fatal("the body was not parsed")
	}
	if len(uploads["file"]) != 1 || len(uploads["file2"]) != 2 {
		t.Fatalf("files = %v", uploads)
	}
	for _, f := range append(uploads["file"], uploads["file2"]...) {
		path := f.TemporaryFilePath()
		if _, err := os.Stat(path); path == "" || !errors.Is(err, fs.ErrNotExist) {
			t.Errorf("%s: temporary file %q: %v, want it removed", f.Name, path, err)
		}
	}
}

// Ported from Django: tests/file_uploads/tests.py::FileUploadTests.test_no_parsing_triggered_by_fd_closing
func TestUploadNoParsingTriggeredByFdClosing(t *testing.T) {
	resp := newUploadClient(t, nil).Post("/fd_closing/f/", fdClosingFiles(t))
	// The fd closing logic doesn't trigger parsing of the stream.
	if _, _, ok := files.ParsedForm(resp.Request); ok {
		t.Error("the body was parsed")
	}
}

// The server does not block when there are upload errors (bug #8622): a
// view that reads the form again after the error of the parse gets the
// error again.
//
// Ported from Django: tests/file_uploads/tests.py::FileUploadTests.test_file_error_blocking
func TestUploadFileErrorBlocking(t *testing.T) {
	content, err := os.ReadFile("django_file_uploads_client_test.go")
	if err != nil {
		t.Fatal(err)
	}
	resp := newUploadClient(t, nil).Post("/upload_errors/", djangotest.Multipart{
		Values: url.Values{"name": {"Ringo"}},
		Files:  files.UploadedFiles{"file_field": {tempUpload(t, "django_file_uploads_client_test.go", content, "")}},
	})
	want := errCustomUpload.Error() + "; again: " + errCustomUpload.Error()
	if resp.StatusCode != http.StatusInternalServerError || strings.TrimSpace(resp.Content()) != want {
		t.Errorf("status = %d: %s, want 500: %s", resp.StatusCode, resp.Body, want)
	}
}

// Ported from Django: tests/file_uploads/tests.py::FileUploadTests.test_filename_case_preservation
func TestUploadFilenameCasePreservation(t *testing.T) {
	// The storage keeps the case of the name of an uploaded file.
	djangotest.EachDB(t, fuModels(), func(t *testing.T, db *orm.DB) {
		const boundary = "oUrBoUnDaRyStRiNg"
		postData := strings.Join([]string{
			"--" + boundary,
			`Content-Disposition: form-data; name="file_field"; filename="MiXeD_cAsE.txt"`,
			"Content-Type: application/octet-stream",
			"",
			"file contents\n",
			"--" + boundary + "--\r\n",
		}, "\r\n")
		resp := newUploadClient(t, db).Post("/filename_case/", postData,
			djangotest.ContentType("multipart/form-data; boundary="+boundary))
		if resp.StatusCode != http.StatusOK {
			t.Fatalf("status = %d: %s", resp.StatusCode, resp.Body)
		}
		id, err := strconv.ParseInt(resp.Content(), 10, 64)
		if err != nil {
			t.Fatal(err)
		}
		obj, err := orm.Query[fuFileModel](db).Get(context.Background(), "id", id)
		if err != nil {
			t.Fatal(err)
		}
		// The names of the uploaded file and of the stored file are the same.
		p, err := obj.Testfile.Path()
		if err != nil {
			t.Fatal(err)
		}
		if got := filepath.Base(p); got != "MiXeD_cAsE.txt" {
			t.Errorf("stored as %q", got)
		}
	})
}

// Ported from Django: tests/file_uploads/tests.py::DirectoryCreationTests.test_readonly_root
func TestUploadReadonlyRoot(t *testing.T) {
	if os.Geteuid() == 0 {
		t.Skip("root ignores the permissions of the directory")
	}
	db := djangotest.NewDB(t, fuModels()...)
	newUploadClient(t, db)
	// Permission errors are not swallowed.
	if err := os.Chmod(fuStorage.Location, 0o500); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = os.Chmod(fuStorage.Location, 0o700) })
	obj := &fuFileModel{Testfile: orm.FileUpload(files.NewSimpleUploadedFile("foo.txt", []byte("x"), ""))}
	err := orm.Query[fuFileModel](db).Create(context.Background(), obj)
	if !errors.Is(err, fs.ErrPermission) {
		t.Errorf("err = %v, want a permission error", err)
	}
}

// Django raises a FileExistsError; the Go error matches syscall.ENOTDIR,
// as fs.ErrExist tells files.Save that another file took the name.
//
// Ported from Django: tests/file_uploads/tests.py::DirectoryCreationTests.test_not_a_directory
func TestUploadNotADirectory(t *testing.T) {
	db := djangotest.NewDB(t, fuModels()...)
	newUploadClient(t, db)
	// A file with the name of the upload directory.
	if _, err := fuStorage.Save(uploadFolder, strings.NewReader("x"), 0); err != nil {
		t.Fatal(err)
	}
	obj := &fuFileModel{Testfile: orm.FileUpload(files.NewSimpleUploadedFile("foo.txt", []byte("x"), ""))}
	err := orm.Query[fuFileModel](db).Create(context.Background(), obj)
	msg := filepath.Join(fuStorage.Location, uploadFolder) + " exists and is not a directory."
	if !errors.Is(err, syscall.ENOTDIR) || err.Error() != msg {
		t.Errorf("err = %v, want %q", err, msg)
	}
}

// Go: there is no MultiPartParser to build, so the test parses a body with
// no upload handlers: the values come through, and the files are left out.
//
// Ported from Django: tests/file_uploads/tests.py::MultiParserTests.test_empty_upload_handlers
func TestMultiParserEmptyUploadHandlers(t *testing.T) {
	r := httptest.NewRequest(http.MethodPost, "/", strings.NewReader(strings.Join([]string{
		"--_foo",
		`Content-Disposition: form-data; name="name"`,
		"",
		"value",
		"--_foo",
		`Content-Disposition: form-data; name="file"; filename="test.txt"`,
		"",
		"file contents",
		"--_foo--",
	}, "\r\n")))
	r.Header.Set("Content-Type", "multipart/form-data; boundary=_foo")
	r, err := files.WithUploadHandlers(r)
	if err != nil {
		t.Fatal(err)
	}
	values, uploads, err := files.ParseForm(r)
	if err != nil {
		t.Fatal(err)
	}
	if values.Get("name") != "value" || len(uploads) != 0 {
		t.Errorf("values = %v, files = %v, want name=value and no files", values, uploads)
	}
}

// No Go counterpart: tests/file_uploads/tests.py::MultiParserTests.test_invalid_content_type:
// there is no MultiPartParser to build, and ParseForm parses only a body of
// multipart/form-data as a multipart body.

// No Go counterpart: tests/file_uploads/tests.py::MultiParserTests.test_negative_content_length,
// tests/file_uploads/tests.py::MultiParserTests.test_bad_type_content_length:
// the server of net/http answers 400 to a request with such a
// Content-Length, and a request.ContentLength of -1 means a body of unknown
// length.
