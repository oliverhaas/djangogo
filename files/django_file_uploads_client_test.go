package files_test

import (
	"bytes"
	"context"
	"crypto/sha1" //nolint:gosec // Django's tests hash with SHA-1
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"io/fs"
	"net/http"
	"net/url"
	"os"
	"path"
	"path/filepath"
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
	return djangotest.NewClient(t, mux)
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

// No Go counterpart: tests/file_uploads/tests.py::FileUploadTests.test_base64_upload,
// tests/file_uploads/tests.py::FileUploadTests.test_big_base64_upload,
// tests/file_uploads/tests.py::FileUploadTests.test_big_base64_newlines_upload,
// tests/file_uploads/tests.py::FileUploadTests.test_base64_invalid_upload:
// RFC 7578 forbids Content-Transfer-Encoding in multipart/form-data, and the
// multipart reader of Go does not decode it.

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

// No Go counterpart: tests/file_uploads/tests.py::FileUploadTests.test_custom_upload_handler,
// tests/file_uploads/tests.py::FileUploadTests.test_broken_custom_upload_handler,
// tests/file_uploads/tests.py::FileUploadTests.test_stop_upload_temporary_file_handler,
// tests/file_uploads/tests.py::FileUploadTests.test_upload_interrupted_temporary_file_handler:
// Go has no upload handlers: net/http parses the multipart body.

// Ported from Django: tests/file_uploads/tests.py::FileUploadTests.test_filename_traversal_upload
// Go: Go has no upload handlers, so the echo view stands in for Django's
// TraversalUploadHandler and shows the name that the parse gives the file.
// The name keeps no directory, so a storage saves the file in its own folder.
func TestUploadFilenameTraversal(t *testing.T) {
	for _, fileName := range []string{"..&#x2F;test.txt", "..&sol;test.txt"} {
		t.Run(fileName, func(t *testing.T) {
			payload := strings.Join([]string{
				"--" + djangotest.Boundary,
				`Content-Disposition: form-data; name="my_file"; filename="` + fileName + `";`,
				"Content-Type: text/plain",
				"",
				"file contents.\r\n",
				"\r\n--" + djangotest.Boundary + "--\r\n",
			}, "\r\n")
			resp := postMultipart(newUploadClient(t, nil), "/echo/", payload)
			if resp.StatusCode != http.StatusOK {
				t.Fatalf("status = %d: %s", resp.StatusCode, resp.Body)
			}
			djangotest.AssertEqual(t, jsonOf[map[string]string](t, resp)["my_file"], "test.txt")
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

// No Go counterpart: tests/file_uploads/tests.py::FileUploadTests.test_upload_header_fields_too_large.
// The multipart reader of Go limits the headers of all parts to 10 MiB
// together, not those of one part to Django's MAX_TOTAL_HEADER_SIZE of
// 1024 bytes.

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

// No Go counterpart: tests/file_uploads/tests.py::FileUploadTests.test_fileuploads_closed_at_request_end,
// tests/file_uploads/tests.py::FileUploadTests.test_no_parsing_triggered_by_fd_closing:
// an UploadedFile holds no open file between reads; the client removes the
// temporary files of a parsed form after the request, as the server of
// net/http does.

// No Go counterpart: tests/file_uploads/tests.py::FileUploadTests.test_file_error_blocking.
// Go has no upload handlers that raise during the parse.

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

// No Go counterpart: tests/file_uploads/tests.py::MultiParserTests.test_empty_upload_handlers,
// tests/file_uploads/tests.py::MultiParserTests.test_invalid_content_type,
// tests/file_uploads/tests.py::MultiParserTests.test_negative_content_length,
// tests/file_uploads/tests.py::MultiParserTests.test_bad_type_content_length:
// net/http parses the multipart body, and Go has no MultiPartParser.
