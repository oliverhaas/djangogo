package files

import (
	"bytes"
	"errors"
	"io"
	"mime"
	"net/http"
	"net/url"
)

// maxFormMemory is the part of a multipart body that ParseForm keeps in
// memory, the default of net/http that FormValue and PostFormValue use too.
const maxFormMemory = 32 << 20

// The errors of a request over the limits of Config, which the views package
// answers with 400, as Django answers its SuspiciousOperation.
var (
	// ErrRequestDataTooBig is Django's RequestDataTooBig: the body, not
	// counting uploaded files, is over DataUploadMaxMemorySize.
	ErrRequestDataTooBig = errors.New("Request body exceeded settings.DATA_UPLOAD_MAX_MEMORY_SIZE.") //nolint:revive,staticcheck // Django's message
	// ErrTooManyFieldsSent is Django's TooManyFieldsSent: the form data has
	// more fields than DataUploadMaxNumberFields.
	ErrTooManyFieldsSent = errors.New("The number of GET/POST parameters exceeded settings.DATA_UPLOAD_MAX_NUMBER_FIELDS.") //nolint:revive,staticcheck // Django's message
	// ErrTooManyFilesSent is Django's TooManyFilesSent: the form data has
	// more files than DataUploadMaxNumberFiles.
	ErrTooManyFilesSent = errors.New("The number of files exceeded settings.DATA_UPLOAD_MAX_NUMBER_FILES.") //nolint:revive,staticcheck // Django's message
)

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
//
// The form data is held to the limits of the current Config: more fields
// than DataUploadMaxNumberFields give ErrTooManyFieldsSent, more files than
// DataUploadMaxNumberFiles give ErrTooManyFilesSent, and more data than
// DataUploadMaxMemorySize gives ErrRequestDataTooBig. The data of a
// url-encoded body is its length; that of a multipart body is the length of
// each field name and value plus 2, without the files.
//
// Go: net/http reads the whole body first, within its own limits of 10 MB of
// url-encoded data and 1000 multipart parts, and the limits are checked on
// the result. A body that net/http parsed before, as for the csrf
// middleware, is checked the same way.
func ParseForm(r *http.Request) (url.Values, UploadedFiles, error) {
	cfg := CurrentConfig()
	urlEncoded := isURLEncoded(r)
	if urlEncoded && cfg.DataUploadMaxMemorySize > 0 {
		if r.ContentLength > cfg.DataUploadMaxMemorySize {
			return nil, nil, ErrRequestDataTooBig
		}
		if r.PostForm == nil && r.Body != nil {
			r.Body = http.MaxBytesReader(nil, r.Body, cfg.DataUploadMaxMemorySize)
		}
	}
	// ParseMultipartForm reports http.ErrNotMultipart in place of the error
	// of a url-encoded body.
	if err := r.ParseForm(); err != nil {
		if _, ok := errors.AsType[*http.MaxBytesError](err); ok {
			return nil, nil, ErrRequestDataTooBig
		}
		return nil, nil, err
	}
	err := r.ParseMultipartForm(maxFormMemory)
	switch {
	case err == nil, errors.Is(err, http.ErrNotMultipart),
		errors.Is(err, io.EOF), errors.Is(err, io.ErrUnexpectedEOF):
	default:
		return nil, nil, err
	}
	if err := checkFormLimits(cfg, r, urlEncoded); err != nil {
		return nil, nil, err
	}
	return r.PostForm, NewUploadedFiles(r.MultipartForm), nil
}

// isURLEncoded reports whether r has a url-encoded body that net/http
// parses: one of a POST, PUT or PATCH request.
func isURLEncoded(r *http.Request) bool {
	switch r.Method {
	case http.MethodPost, http.MethodPut, http.MethodPatch:
	default:
		return false
	}
	mediaType, _, _ := mime.ParseMediaType(r.Header.Get("Content-Type"))
	return mediaType == "application/x-www-form-urlencoded"
}

// checkFormLimits checks the parsed form data of r against the limits of
// cfg, in the order in which Django's parsers check them.
func checkFormLimits(cfg Config, r *http.Request, urlEncoded bool) error {
	switch {
	case r.MultipartForm != nil:
		fields, size, files := 0, int64(0), 0
		for name, values := range r.MultipartForm.Value {
			fields += len(values)
			for _, value := range values {
				// Django adds 2, as the url-encoded data counts "&" and "=".
				size += int64(len(name) + len(value) + 2)
			}
		}
		for _, headers := range r.MultipartForm.File {
			files += len(headers)
		}
		switch {
		case cfg.DataUploadMaxNumberFields > 0 && fields > cfg.DataUploadMaxNumberFields:
			return ErrTooManyFieldsSent
		case cfg.DataUploadMaxMemorySize > 0 && size > cfg.DataUploadMaxMemorySize:
			return ErrRequestDataTooBig
		case cfg.DataUploadMaxNumberFiles > 0 && files > cfg.DataUploadMaxNumberFiles:
			return ErrTooManyFilesSent
		}
	case urlEncoded && cfg.DataUploadMaxNumberFields > 0:
		fields := 0
		for _, values := range r.PostForm {
			fields += len(values)
		}
		if fields > cfg.DataUploadMaxNumberFields {
			return ErrTooManyFieldsSent
		}
	}
	return nil
}

// ReadBody reads the body of r, Django's request.body, and puts a copy back
// into r.Body, so that ParseForm can still read it. A body over
// DataUploadMaxMemorySize gives ErrRequestDataTooBig: a Content-Length over
// the limit before anything is read, and a body without one once it passes
// the limit.
func ReadBody(r *http.Request) ([]byte, error) {
	if r.Body == nil {
		return nil, nil
	}
	limit := CurrentConfig().DataUploadMaxMemorySize
	var reader io.Reader = r.Body
	if limit > 0 {
		if r.ContentLength > limit {
			return nil, ErrRequestDataTooBig
		}
		reader = io.LimitReader(r.Body, limit+1)
	}
	body, err := io.ReadAll(reader)
	if err != nil {
		return nil, err
	}
	if limit > 0 && int64(len(body)) > limit {
		return nil, ErrRequestDataTooBig
	}
	r.Body = io.NopCloser(bytes.NewReader(body))
	return body, nil
}
