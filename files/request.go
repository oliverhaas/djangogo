package files

import (
	"errors"
	"io"
	"net/http"
	"net/url"
)

// maxFormMemory is the part of a multipart body that ParseForm keeps in
// memory, the default of net/http that FormValue and PostFormValue use too.
const maxFormMemory = 32 << 20

// ParseForm parses the form data in the body of r and returns the values and
// the uploaded files, Django's request.POST and request.FILES. A url-encoded
// body gives values only. A multipart body is parsed with
// r.ParseMultipartForm, which keeps up to 32 MiB of files in memory and
// writes the rest to temporary files; such a file is an UploadedFile with a
// TemporaryFilePath, which a FileSystemStorage moves into place. An empty or
// truncated multipart body gives no values and no files, as Django's
// MultiPartParser handles it gracefully; another body that cannot be parsed
// gives an error. Files whose names are empty once cleaned are left out, as
// NewUploadedFiles leaves them out.
func ParseForm(r *http.Request) (url.Values, UploadedFiles, error) {
	// ParseMultipartForm reports http.ErrNotMultipart in place of the error
	// of a url-encoded body.
	if err := r.ParseForm(); err != nil {
		return nil, nil, err
	}
	err := r.ParseMultipartForm(maxFormMemory)
	switch {
	case err == nil, errors.Is(err, http.ErrNotMultipart),
		errors.Is(err, io.EOF), errors.Is(err, io.ErrUnexpectedEOF):
	default:
		return nil, nil, err
	}
	return r.PostForm, NewUploadedFiles(r.MultipartForm), nil
}
