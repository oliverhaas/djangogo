package files

import (
	"bytes"
	"errors"
	"fmt"
	"io"
	"mime"
	"net/http"
	"net/url"
	"strings"
)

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

var (
	// ErrNonUTF8Form is the BadRequest of Django for a url-encoded body
	// whose Content-Type names a charset other than UTF-8. The views package
	// answers it with 400.
	ErrNonUTF8Form = errors.New("HTTP requests with the 'application/x-www-form-urlencoded' content type must be UTF-8 encoded.") //nolint:revive,staticcheck // Django's message
	// ErrRawPostData is Django's RawPostDataException: ReadBody cannot
	// return a body that net/http parsed before ReadBody read it.
	ErrRawPostData = errors.New("You cannot access body after reading from request's data stream") //nolint:revive,staticcheck // Django's message
	// ErrUnreadablePost is Django's UnreadablePostError: reading the body
	// failed, as when the client drops the connection. ReadBody and
	// ParseForm wrap the error of the read in it.
	ErrUnreadablePost = errors.New("unreadable request body")
	// ErrMultiPartParser is Django's MultiPartParserError: a multipart body
	// cannot be parsed, as when its Content-Type has no boundary. The errors
	// of ParseForm with Django's messages match it, and the views package
	// answers them with 400.
	ErrMultiPartParser = errors.New("unable to parse the multipart body")
)

// cachedBody is a body that ReadBody read: the bytes, and a reader over
// them that stands in for the request body.
type cachedBody struct {
	*bytes.Reader
	data []byte
}

func newCachedBody(data []byte) *cachedBody {
	return &cachedBody{Reader: bytes.NewReader(data), data: data}
}

// Close does nothing: the bytes stay readable.
func (*cachedBody) Close() error { return nil }

// unreadable wraps a body and marks its read errors with ErrUnreadablePost.
type unreadable struct{ io.ReadCloser }

func (u unreadable) Read(p []byte) (int, error) {
	n, err := u.ReadCloser.Read(p)
	if err != nil && !errors.Is(err, io.EOF) {
		err = fmt.Errorf("%w: %w", ErrUnreadablePost, err)
	}
	return n, err
}

// ParseForm parses the form data in the body of r and returns the values and
// the uploaded files, Django's request.POST and request.FILES. A url-encoded
// body gives values only. Other bodies, such as JSON, give no values and stay
// readable with ReadBody.
//
// A multipart body is parsed as Django's MultiPartParser parses it: the
// values are read into memory, and each file is streamed to the upload
// handlers of the request (UploadHandlers). With the default handlers a
// request of at most FileUploadMaxMemorySize bytes keeps its files in
// memory, and a larger one writes them to temporary files, which a
// FileSystemStorage moves into place (TemporaryFilePath). A part whose
// Content-Transfer-Encoding is base64 is decoded. A file whose name is empty
// once cleaned is left out. An empty multipart body gives no values and no
// files, and a body that ends within a part gives the values and files
// before the part, as Django handles such bodies gracefully. A Content-Type
// without a valid boundary, or a part with more than 1024 bytes of headers,
// gives an error that wraps ErrMultiPartParser.
//
// The result is kept on r: r.PostForm holds the values, a later ParseForm
// returns the same values, files or error, and ParsedForm returns them
// without parsing. Once the body is parsed, WithUploadHandlers fails. The
// files are closed at the end of the request by CloseUploads, which the
// Application uses; a server without it closes them itself.
//
// A url-encoded body is read with ReadBody, so ReadBody still returns it
// afterwards, as Django keeps request.body. Its Content-Type must not name a
// charset other than UTF-8 (ErrNonUTF8Form). A multipart body is parsed from
// the request, and ReadBody then gives ErrRawPostData, unless ReadBody read
// it before. A failed read of the body gives an error that wraps
// ErrUnreadablePost.
//
// The form data is held to the limits of the current Config: more fields
// than DataUploadMaxNumberFields give ErrTooManyFieldsSent, more files than
// DataUploadMaxNumberFiles give ErrTooManyFilesSent, and more data than
// DataUploadMaxMemorySize gives ErrRequestDataTooBig. The data of a
// url-encoded body is its length; that of a multipart body is the length of
// each field name and value plus 2, without the files.
//
// Go: the body of a POST, PUT or PATCH request is parsed, as net/http parses
// it; Django parses the body of a POST request only. A multipart body without
// a Content-Length is parsed too, where Django gives no values; it keeps no
// file in memory. After an error a later ParseForm gives the error again,
// where Django gives empty data. A body that net/http parsed before, as with
// r.PostFormValue, is not parsed again but is held to the limits too.
func ParseForm(r *http.Request) (url.Values, UploadedFiles, error) {
	if p, ok := r.Body.(*parsedBody); ok {
		if p.err != nil {
			return nil, nil, p.err
		}
		return p.values, p.files, nil
	}
	cfg := CurrentConfig()
	contentType := r.Header.Get("Content-Type")
	mediaType, params, _ := mime.ParseMediaType(contentType)
	hasBody := formMethod(r.Method)
	if hasBody && mediaType == "multipart/form-data" && r.MultipartForm == nil {
		values, uploads, err := parseMultipartForm(r, contentType, params)
		if err != nil {
			return nil, nil, err
		}
		return values, uploads, nil
	}
	urlEncoded := hasBody && mediaType == "application/x-www-form-urlencoded"
	if urlEncoded {
		if charset, ok := params["charset"]; ok && !strings.EqualFold(charset, "utf-8") {
			return nil, nil, ErrNonUTF8Form
		}
		if r.PostForm == nil {
			if _, err := ReadBody(r); err != nil {
				return nil, nil, err
			}
		}
	}
	cached, _ := r.Body.(*cachedBody)
	if cached != nil {
		// Parse from the start of the body, however much of it a handler
		// read.
		r.Body = newCachedBody(cached.data)
	}
	err := r.ParseForm()
	if cached != nil {
		r.Body = newCachedBody(cached.data)
	}
	if err != nil {
		return nil, nil, err
	}
	if err := checkFormLimits(cfg, r, urlEncoded); err != nil {
		return nil, nil, err
	}
	return r.PostForm, NewUploadedFiles(r.MultipartForm), nil
}

// formMethod reports whether net/http parses a form body of a request with
// the method: one of POST, PUT or PATCH.
func formMethod(method string) bool {
	switch method {
	case http.MethodPost, http.MethodPut, http.MethodPatch:
		return true
	}
	return false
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

// ReadBody reads the body of r, Django's request.body, and keeps it: r.Body
// reads it again from the start, and a later ReadBody or ParseForm uses the
// kept bytes. A body over DataUploadMaxMemorySize gives ErrRequestDataTooBig:
// a Content-Length over the limit before anything is read, and a body without
// one once it passes the limit. A body that ParseForm or net/http parsed as
// multipart or url-encoded data before gives ErrRawPostData, and a failed
// read gives an error that wraps ErrUnreadablePost.
func ReadBody(r *http.Request) ([]byte, error) {
	if cached, ok := r.Body.(*cachedBody); ok {
		return cached.data, nil
	}
	if p, ok := r.Body.(*parsedBody); ok {
		if cached, ok := p.ReadCloser.(*cachedBody); ok {
			return cached.data, nil
		}
		return nil, ErrRawPostData
	}
	if r.MultipartForm != nil || r.PostForm != nil && formMethod(r.Method) && isURLEncoded(r) {
		return nil, ErrRawPostData
	}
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
	_ = r.Body.Close()
	if err != nil {
		return nil, fmt.Errorf("%w: %w", ErrUnreadablePost, err)
	}
	if limit > 0 && int64(len(body)) > limit {
		return nil, ErrRequestDataTooBig
	}
	r.Body = newCachedBody(body)
	return body, nil
}

// isURLEncoded reports whether the Content-Type of r is
// application/x-www-form-urlencoded.
func isURLEncoded(r *http.Request) bool {
	mediaType, _, _ := mime.ParseMediaType(r.Header.Get("Content-Type"))
	return mediaType == "application/x-www-form-urlencoded"
}
