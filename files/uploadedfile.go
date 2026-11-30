package files

import (
	"bytes"
	"html"
	"io"
	"mime"
	"mime/multipart"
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
// parameters come from the Content-Type header of the part.
func NewUploadedFile(h *multipart.FileHeader) *UploadedFile {
	f := &UploadedFile{Name: uploadName(h.Filename), Size: h.Size, open: func() (io.ReadSeekCloser, error) {
		return h.Open()
	}}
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
	ext := []rune(path.Ext(name))
	root := []rune(strings.TrimSuffix(name, string(ext)))
	// A name that is all dots, or that starts with its only dot, has no
	// extension for Python's os.path.splitext.
	if len(root) == 0 || strings.Trim(string(root), ".") == "" {
		root, ext = append(root, ext...), nil
	}
	ext = ext[:min(len(ext), maxUploadNameLength)]
	return string(root[:maxUploadNameLength-len(ext)]) + string(ext)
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
