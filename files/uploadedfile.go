package files

import (
	"bytes"
	"errors"
	"html"
	"io"
	"io/fs"
	"mime"
	"mime/multipart"
	"os"
	"path"
	"strings"
	"unicode"
	"unicode/utf8"
)

// maxUploadNameLength is the length in characters that Django cuts the name
// of an uploaded file to, as longer names fail on some file systems.
const maxUploadNameLength = 255

// UploadedFile is a file that a request uploaded (Django's UploadedFile).
// A form field reads it, and a model file field saves its content to a
// storage.
type UploadedFile struct {
	// Name is the name of the file, without directories.
	Name string
	// Size is the length of the content in bytes.
	Size int64
	// ContentType is the media type that the browser sent, such as
	// "image/png".
	ContentType string
	// Charset is the charset parameter of the content type.
	Charset string
	// ContentTypeExtra holds the parameters of the content type.
	ContentTypeExtra map[string]string
	// Image describes the image in the file once an image form field has
	// read it (Django's image attribute); it is nil before.
	Image *Image

	open func() (io.ReadSeekCloser, error)
	// tempPath is the path of the temporary file that holds the content,
	// empty when the content is elsewhere.
	tempPath string
}

// Open opens the content of the file for reading. Each call starts at the
// beginning.
func (f *UploadedFile) Open() (io.ReadSeekCloser, error) {
	if f.open == nil {
		return nopCloser{bytes.NewReader(nil)}, nil
	}
	return f.open()
}

// String returns the name, as str() of a Django file does.
func (f *UploadedFile) String() string { return f.Name }

// TemporaryFilePath returns the path of the temporary file that holds the
// content, or "" when the content is not in a temporary file (Django's
// temporary_file_path).
func (f *UploadedFile) TemporaryFilePath() string { return f.tempPath }

// Close removes the temporary file of the content, unless a storage moved
// it away (Django's TemporaryUploadedFile.close). It does nothing for
// content that is not in a temporary file.
func (f *UploadedFile) Close() error {
	if f.tempPath == "" {
		return nil
	}
	if err := os.Remove(f.tempPath); err != nil && !errors.Is(err, fs.ErrNotExist) {
		return err
	}
	return nil
}

// NewTemporaryUploadedFile returns an uploaded file whose content is copied
// to a new temporary file in the directory FileUploadTempDir, as Django
// keeps an upload too large for memory (Django's TemporaryUploadedFile).
// The name of the temporary file ends with ".upload" and the extension of
// name. A FileSystemStorage moves the temporary file when it saves the
// upload, an InMemoryStorage removes it; Close removes it otherwise. The
// name keeps its last element, cut to 255 characters, as for
// NewUploadedFile; a last element that is empty, "." or ".." gives an error
// that matches ErrSuspiciousFileOperation, as Django's UploadedFile rejects
// it. A nil content gives an empty file.
func NewTemporaryUploadedFile(name string, content io.Reader, contentType string) (*UploadedFile, error) {
	if err := ValidateFileName(name[strings.LastIndexByte(name, '/')+1:], false); err != nil {
		return nil, err
	}
	name = uploadName(name)
	tmp, err := os.CreateTemp(CurrentConfig().FileUploadTempDir, "*.upload"+pythonExt(name))
	if err != nil {
		return nil, err
	}
	var size int64
	if content != nil {
		size, err = io.Copy(tmp, content)
	}
	if err = errors.Join(err, tmp.Close()); err != nil {
		_ = os.Remove(tmp.Name())
		return nil, err
	}
	f := &UploadedFile{Name: name, Size: size, ContentType: contentType, tempPath: tmp.Name()}
	f.open = func() (io.ReadSeekCloser, error) {
		file, err := os.Open(f.tempPath)
		if err != nil {
			return nil, err
		}
		return &tempFileReader{file: file, name: f.Name, path: f.tempPath}, nil
	}
	return f, nil
}

// tempFileReader reads the temporary file of an upload. A storage that
// finds TemporaryFilePath moves or removes the file once it holds the
// content.
type tempFileReader struct {
	file       *os.File
	name, path string
}

// Read reads from the temporary file.
func (r *tempFileReader) Read(p []byte) (int, error) { return r.file.Read(p) }

// Seek sets the offset of the next Read.
func (r *tempFileReader) Seek(offset int64, whence int) (int64, error) {
	return r.file.Seek(offset, whence)
}

// Close closes the temporary file; it stays on disk.
func (r *tempFileReader) Close() error { return r.file.Close() }

// Name returns the name of the upload, which Save takes when it gets no
// name.
func (r *tempFileReader) Name() string { return r.name }

// TemporaryFilePath returns the path of the temporary file.
func (r *tempFileReader) TemporaryFilePath() string { return r.path }

// temporaryFile is content in a temporary file, such as the reader of a
// TemporaryUploadedFile, that a storage moves or removes once it holds the
// content.
type temporaryFile interface {
	// TemporaryFilePath returns the path of the file, or "" when the
	// content is not in a temporary file.
	TemporaryFilePath() string
}

// temporaryFilePath returns the path of the temporary file of content, or
// "" when content is not in a temporary file.
func temporaryFilePath(content io.Reader) string {
	if tmp, ok := content.(temporaryFile); ok {
		return tmp.TemporaryFilePath()
	}
	return ""
}

// NewSimpleUploadedFile returns an uploaded file that holds content in
// memory, for tests (Django's SimpleUploadedFile). An empty contentType
// means "text/plain". The name is kept as given.
func NewSimpleUploadedFile(name string, content []byte, contentType string) *UploadedFile {
	if contentType == "" {
		contentType = "text/plain"
	}
	return &UploadedFile{
		Name:        name,
		Size:        int64(len(content)),
		ContentType: contentType,
		open: func() (io.ReadSeekCloser, error) {
			return nopCloser{bytes.NewReader(content)}, nil
		},
	}
}

// NewUploadedFile returns the uploaded file of a part of a multipart form.
// The name keeps its last element, cut to 255 characters with its
// extension kept, as Django's UploadedFile does. The content type and its
// parameters come from the Content-Type header of the part. A part that the
// multipart reader wrote to a temporary file of its own gives a file with a
// TemporaryFilePath, Django's TemporaryUploadedFile, which a
// FileSystemStorage moves into place. (When more than one part of a form
// goes to disk, the reader keeps them in one shared file, and their content
// is copied.)
func NewUploadedFile(h *multipart.FileHeader) *UploadedFile {
	f := &UploadedFile{Name: uploadName(h.Filename), Size: h.Size}
	f.open = func() (io.ReadSeekCloser, error) {
		file, err := h.Open()
		if err != nil {
			return nil, err
		}
		if osFile, ok := file.(*os.File); ok {
			return &tempFileReader{file: osFile, name: f.Name, path: osFile.Name()}, nil
		}
		return file, nil
	}
	if file, err := h.Open(); err == nil {
		if osFile, ok := file.(*os.File); ok {
			f.tempPath = osFile.Name()
		}
		_ = file.Close()
	}
	if header := h.Header.Get("Content-Type"); header != "" {
		mediaType, params, err := mime.ParseMediaType(header)
		if err == nil {
			f.ContentType, f.Charset, f.ContentTypeExtra = mediaType, params["charset"], params
		} else {
			f.ContentType = strings.TrimSpace(strings.Split(header, ";")[0])
		}
	}
	return f
}

// uploadName returns the last element of name, cut to 255 characters with
// its extension kept (Django's UploadedFile._set_name).
func uploadName(name string) string {
	name = path.Base(strings.ReplaceAll(name, `\`, "/"))
	if utf8.RuneCountInString(name) <= maxUploadNameLength {
		return name
	}
	ext := []rune(pythonExt(name))
	root := []rune(strings.TrimSuffix(name, string(ext)))
	ext = ext[:min(len(ext), maxUploadNameLength)]
	return string(root[:maxUploadNameLength-len(ext)]) + string(ext)
}

// pythonExt returns the extension of the file name base, with its dot, as
// Python's os.path.splitext finds it: a name that is all dots, or that
// starts with its only dot, has none.
func pythonExt(base string) string {
	ext := path.Ext(base)
	if strings.Trim(strings.TrimSuffix(base, ext), ".") == "" {
		return ""
	}
	return ext
}

// sanitizeUploadName returns the name of an uploaded file as Django's
// MultiPartParser.sanitize_file_name cleans it: HTML entities decoded, the
// last element after a slash or a backslash, without characters that do
// not print. A name that is empty, "." or ".." afterwards gives "".
func sanitizeUploadName(name string) string {
	name = html.UnescapeString(name)
	name = name[strings.LastIndexAny(name, `/\`)+1:]
	name = strings.Map(func(r rune) rune {
		if unicode.IsPrint(r) {
			return r
		}
		return -1
	}, name)
	switch name {
	case ".", "..":
		return ""
	}
	return name
}

// rawFileName returns the file name of the Content-Disposition header of a
// part as the client sent it. FileHeader.Filename keeps only the last
// element of the path, so a name that ends with a slash would keep the
// directory, where Django leaves the file out.
func rawFileName(h *multipart.FileHeader) string {
	_, params, err := mime.ParseMediaType(h.Header.Get("Content-Disposition"))
	if name, ok := params["filename"]; err == nil && ok {
		return name
	}
	return h.Filename
}

// UploadedFiles holds the uploaded files of a request by the name of their
// form field (Django's request.FILES).
type UploadedFiles map[string][]*UploadedFile

// Get returns the last file of name, or nil when there is none, as Django's
// MultiValueDict.get does.
func (u UploadedFiles) Get(name string) *UploadedFile {
	if fs := u[name]; len(fs) > 0 {
		return fs[len(fs)-1]
	}
	return nil
}

// NewUploadedFiles returns the uploaded files of a parsed multipart form,
// such as the MultipartForm of an http.Request. A file whose name is empty,
// "." or ".." once cleaned is left out, as Django's MultiPartParser leaves
// it out. A nil form gives nil.
func NewUploadedFiles(form *multipart.Form) UploadedFiles {
	if form == nil {
		return nil
	}
	out := UploadedFiles{}
	for field, headers := range form.File {
		for _, h := range headers {
			name := sanitizeUploadName(rawFileName(h))
			if name == "" {
				continue
			}
			f := NewUploadedFile(h)
			f.Name = uploadName(name)
			out[field] = append(out[field], f)
		}
	}
	return out
}
