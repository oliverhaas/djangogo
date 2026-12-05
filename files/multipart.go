package files

import (
	"bytes"
	"errors"
	"fmt"
	"io"
	"mime"
	"mime/multipart"
	"net/http"
	"net/textproto"
	"net/url"
	"regexp"
	"strconv"
	"strings"
)

// maxTotalHeaderSize is the most bytes of the headers of a part, Django's
// MAX_TOTAL_HEADER_SIZE.
const maxTotalHeaderSize = 1024

// boundaryPattern matches a valid boundary, as Django's
// MultiPartParser.boundary_re.
var boundaryPattern = regexp.MustCompile(`^[ -~]{0,200}[!-~]$`)

// errTruncated ends the parse of a body that ends within a part.
var errTruncated = errors.New("files: truncated multipart body")

// parsedBody stands in for the body of a request whose multipart body
// ParseForm parsed, and keeps the result.
type parsedBody struct {
	io.ReadCloser
	values url.Values
	files  UploadedFiles
	err    error
}

// multipartParserError returns an error with Django's message that matches
// ErrMultiPartParser.
func multipartParserError(format string, args ...any) error {
	return &messageError{msg: fmt.Sprintf(format, args...), kind: ErrMultiPartParser}
}

// parseMultipartForm parses the multipart body of r with its upload
// handlers, as Django's MultiPartParser does, and keeps the result on r.
func parseMultipartForm(r *http.Request, contentType string, params map[string]string) (url.Values, UploadedFiles, error) {
	if !isASCII(contentType) {
		return nil, nil, multipartParserError("Invalid non-ASCII Content-Type in multipart: %s", latin1(contentType))
	}
	boundary, ok := params["boundary"]
	if !ok {
		return nil, nil, multipartParserError("Invalid boundary in multipart: None")
	}
	if !boundaryPattern.MatchString(boundary) {
		return nil, nil, multipartParserError("Invalid boundary in multipart: %s", boundary)
	}
	if err := r.ParseForm(); err != nil {
		return nil, nil, err
	}
	inner := r.Body
	if inner == nil || inner == http.NoBody || r.ContentLength == 0 {
		return finishMultipart(r, inner, url.Values{}, UploadedFiles{}, nil)
	}
	var body io.Reader
	if cached, ok := inner.(*cachedBody); ok {
		// Parse from the start of the body, however much of it a handler
		// read, and read it from the start again afterwards.
		body, inner = newCachedBody(cached.data), newCachedBody(cached.data)
	} else {
		body = unreadable{inner}
	}
	handlers := UploadHandlers(r)
	for _, h := range handlers {
		raw, ok := h.(RawInputHandler)
		if !ok {
			continue
		}
		values, uploads, err := raw.HandleRawInput(r, body, r.ContentLength, boundary)
		if err != nil || values != nil {
			return finishMultipart(r, inner, values, uploads, err)
		}
	}
	p := &multipartParser{
		cfg:       CurrentConfig(),
		handlers:  handlers,
		chunkSize: chunkSize(handlers),
		values:    url.Values{},
		files:     UploadedFiles{},
	}
	err := p.parse(multipart.NewReader(body, boundary), body)
	return finishMultipart(r, inner, p.values, p.files, err)
}

// finishMultipart keeps the result of a parse on r, as net/http keeps a
// parsed form in r.Form, r.PostForm and r.MultipartForm, and the files on
// the body. After an error the values and files are empty, as Django
// marks the parse error, and a later ParseForm gives the error again.
func finishMultipart(r *http.Request, body io.ReadCloser, values url.Values, uploads UploadedFiles, err error) (url.Values, UploadedFiles, error) {
	if err != nil || values == nil {
		values = url.Values{}
	}
	if err != nil || uploads == nil {
		uploads = UploadedFiles{}
	}
	if r.Form == nil {
		r.Form = url.Values{}
	}
	if r.PostForm == nil {
		r.PostForm = url.Values{}
	}
	for name, vs := range values {
		r.Form[name] = append(r.Form[name], vs...)
		r.PostForm[name] = append(r.PostForm[name], vs...)
	}
	r.MultipartForm = &multipart.Form{Value: values, File: map[string][]*multipart.FileHeader{}}
	if body == nil {
		body = http.NoBody
	}
	r.Body = &parsedBody{ReadCloser: body, values: values, files: uploads, err: err}
	track(r.Context(), uploads)
	if err != nil {
		return nil, nil, err
	}
	return values, uploads, nil
}

// formParsed reports whether the form data of r is parsed, by ParseForm or
// by net/http.
func formParsed(r *http.Request) bool {
	_, ok := r.Body.(*parsedBody)
	return ok || r.MultipartForm != nil || r.PostForm != nil
}

// ParsedForm returns the form data and the uploaded files of r that
// ParseForm or net/http parsed, and false when the body of r is not parsed.
// It does not read the body.
func ParsedForm(r *http.Request) (url.Values, UploadedFiles, bool) {
	if p, ok := r.Body.(*parsedBody); ok {
		return p.values, p.files, true
	}
	if r.MultipartForm != nil {
		return r.PostForm, NewUploadedFiles(r.MultipartForm), true
	}
	return r.PostForm, nil, r.PostForm != nil
}

// chunkSize returns the smallest chunk size of handlers.
func chunkSize(handlers []UploadHandler) int {
	size := maxChunkSize
	for _, h := range handlers {
		handlerSize := defaultChunkSize
		if s, ok := h.(ChunkSizer); ok {
			handlerSize = s.ChunkSize()
		}
		if handlerSize > 0 {
			size = min(size, handlerSize)
		}
	}
	return size
}

// multipartParser is the state of the parse of a multipart body.
type multipartParser struct {
	cfg       Config
	handlers  []UploadHandler
	chunkSize int
	values    url.Values
	files     UploadedFiles
	// fields, numFiles and size count the fields, the files and the
	// bytes of the fields, against the limits of cfg.
	fields, numFiles int
	size             int64
}

// parse parses the parts of mr. The values and files of a body that ends
// within a part are those before the part; a *StopUpload keeps those before
// it too. After another error the parse frees and closes all files.
func (p *multipartParser) parse(mr *multipart.Reader, body io.Reader) error {
	err := p.parseParts(mr)
	var stop *StopUpload
	switch {
	case errors.As(err, &stop):
		p.freeFiles()
		if !stop.ConnectionReset {
			_, _ = io.Copy(io.Discard, body)
		}
	case err != nil:
		p.freeFiles()
		for _, fs := range p.files {
			for _, f := range fs {
				_ = f.Close()
			}
		}
		return err
	default:
		_, _ = io.Copy(io.Discard, body)
	}
	for _, h := range p.handlers {
		if c, ok := h.(UploadCompleteHandler); ok {
			c.UploadComplete()
		}
	}
	return nil
}

// parseParts parses the parts of mr in order.
func (p *multipartParser) parseParts(mr *multipart.Reader) error {
	for {
		part, err := mr.NextRawPart()
		if errors.Is(err, io.EOF) {
			return nil
		}
		if err != nil {
			return bodyError(err)
		}
		err = p.parsePart(part)
		if errors.Is(err, errTruncated) {
			return nil
		}
		if err != nil {
			return err
		}
	}
}

// bodyError returns the error of reading a body: errTruncated for the end
// of a truncated body, which ends the parse without an error as in Django,
// an ErrUnreadablePost as it is, and ErrMultiPartParser for a body that is
// not valid multipart data.
func bodyError(err error) error {
	switch {
	case errors.Is(err, io.EOF), errors.Is(err, io.ErrUnexpectedEOF):
		return errTruncated
	case errors.Is(err, ErrUnreadablePost):
		return err
	}
	return fmt.Errorf("%w: %w", ErrMultiPartParser, err)
}

// parsePart parses one part: a field, a file, or a part without a name,
// which is left out.
func (p *multipartParser) parsePart(part *multipart.Part) error {
	if headerSize(part.Header) > maxTotalHeaderSize {
		return multipartParserError("Request max total header size exceeded.")
	}
	disposition := partHeader(part.Header, "Content-Disposition")
	_, params, err := mime.ParseMediaType(disposition)
	if err != nil {
		params = nil
	}
	fileName := params["filename"]
	if fileName == "" {
		// Django counts the parts without a name as fields too.
		p.fields++
		if limit := p.cfg.DataUploadMaxNumberFields; limit > 0 && p.fields > limit {
			return ErrTooManyFieldsSent
		}
	}
	name, ok := params["name"]
	if disposition == "" || !ok {
		return drain(part)
	}
	name = strings.TrimSpace(name)
	transfer, _, _ := strings.Cut(partHeader(part.Header, "Content-Transfer-Encoding"), ";")
	base64Encoded := strings.EqualFold(strings.TrimSpace(transfer), "base64")
	if fileName == "" {
		return p.parseField(part, name, base64Encoded)
	}
	return p.parseFile(part, name, fileName, base64Encoded)
}

// partHeader returns the value of the header name of a part. As in Django,
// a header with spaces before the colon counts too: textproto keeps them in
// the name.
func partHeader(header textproto.MIMEHeader, name string) string {
	if values, ok := header[name]; ok {
		return values[0]
	}
	for key, values := range header {
		if strings.EqualFold(strings.TrimRight(key, " "), name) {
			return values[0]
		}
	}
	return ""
}

// headerSize returns the length of the headers of a part, as the lines
// "Name: value" end with CRLF and the headers with another CRLF.
func headerSize(header textproto.MIMEHeader) int {
	size := 4
	for name, values := range header {
		for _, value := range values {
			size += len(name) + len(value) + 4
		}
	}
	return size
}

// drain reads the rest of a part. The error of a truncated body comes again
// from the next part.
func drain(part io.Reader) error {
	_, _ = io.Copy(io.Discard, part)
	return nil
}

// parseField adds the value of a field, held to DataUploadMaxMemorySize.
func (p *multipartParser) parseField(part io.Reader, name string, base64Encoded bool) error {
	limit := p.cfg.DataUploadMaxMemorySize
	if limit > 0 {
		part = io.LimitReader(part, max(limit-p.size, 0))
	}
	data, err := io.ReadAll(part)
	if err != nil {
		return bodyError(err)
	}
	// Django adds 2, as the url-encoded data counts "&" and "=".
	p.size += int64(len(data) + len(name) + 2)
	if limit > 0 && p.size > limit {
		return ErrRequestDataTooBig
	}
	if base64Encoded {
		if decoded, err := decodeBase64(data); err == nil {
			data = decoded
		}
	}
	p.values.Add(name, string(data))
	return nil
}

// parseFile streams a file to the upload handlers.
func (p *multipartParser) parseFile(part *multipart.Part, field, fileName string, base64Encoded bool) error {
	p.numFiles++
	if limit := p.cfg.DataUploadMaxNumberFiles; limit > 0 && p.numFiles > limit {
		return ErrTooManyFilesSent
	}
	fileName = sanitizeUploadName(fileName)
	if fileName == "" {
		return drain(part)
	}
	info := FileInfo{FieldName: field, FileName: fileName, ContentLength: -1}
	info.ContentType, info.Charset, info.ContentTypeExtra = parseContentType(partHeader(part.Header, "Content-Type"))
	if n, err := strconv.ParseInt(strings.TrimSpace(partHeader(part.Header, "Content-Length")), 10, 64); err == nil {
		info.ContentLength = n
	}
	counters := make([]int64, len(p.handlers))
	err := p.receiveFile(part, info, counters, base64Encoded)
	switch {
	case errors.Is(err, ErrSkipFile):
		p.freeFiles()
		return drain(part)
	case errors.Is(err, errTruncated):
		for _, h := range p.handlers {
			if i, ok := h.(UploadInterruptedHandler); ok {
				i.UploadInterrupted()
			}
		}
		return err
	case err != nil:
		return err
	}
	for i, h := range p.handlers {
		f, err := h.FileComplete(counters[i])
		if err != nil {
			return err
		}
		if f != nil {
			p.files[field] = append(p.files[field], f)
			break
		}
	}
	return nil
}

// receiveFile starts the file on the handlers and hands them its content
// in chunks of p.chunkSize bytes.
func (p *multipartParser) receiveFile(part io.Reader, info FileInfo, counters []int64, base64Encoded bool) error {
	for _, h := range p.handlers {
		if err := h.NewFile(info); errors.Is(err, ErrStopFutureHandlers) {
			break
		} else if err != nil {
			return err
		}
	}
	// The buffer grows to the length of the content, not to the chunk size,
	// which is 2 GiB without handlers.
	var buf bytes.Buffer
	var pending []byte
	for {
		buf.Reset()
		n, err := buf.ReadFrom(io.LimitReader(part, int64(p.chunkSize)))
		if err != nil {
			return bodyError(err)
		}
		last := n < int64(p.chunkSize)
		chunk := buf.Bytes()
		if base64Encoded {
			// Django decodes base64 in groups of 4 characters, without
			// white space.
			pending = append(pending, removeSpace(chunk)...)
			usable := len(pending) - len(pending)%4
			if last {
				usable = len(pending)
			}
			decoded, err := decodeBase64(pending[:usable])
			if err != nil {
				return multipartParserError("Could not decode base64 data.")
			}
			pending, chunk = pending[usable:], decoded
		}
		if len(chunk) > 0 {
			for i, h := range p.handlers {
				size := len(chunk)
				out, err := h.ReceiveDataChunk(chunk, counters[i])
				counters[i] += int64(size)
				if err != nil {
					return err
				}
				if out == nil {
					break
				}
				chunk = out
			}
		}
		if last {
			return nil
		}
	}
}

// freeFiles frees the file that each handler is receiving, as Django's
// MultiPartParser closes them when a file is skipped or the upload stops.
func (p *multipartParser) freeFiles() {
	for _, h := range p.handlers {
		if f, ok := h.(FreeFileHandler); ok {
			f.FreeFile()
		}
	}
}

// parseContentType returns the media type of a Content-Type header, its
// charset and its parameters. A header that does not parse keeps the media
// type before the first semicolon.
func parseContentType(header string) (contentType, charset string, extra map[string]string) {
	if header == "" {
		return "", "", nil
	}
	mediaType, params, err := mime.ParseMediaType(header)
	if err != nil {
		mediaType, _, _ = strings.Cut(header, ";")
		return strings.TrimSpace(mediaType), "", nil
	}
	return mediaType, params["charset"], params
}

// removeSpace returns b without ASCII white space, as Python's
// b"".join(b.split()).
func removeSpace(b []byte) []byte {
	out := make([]byte, 0, len(b))
	for _, c := range b {
		switch c {
		case ' ', '\t', '\n', '\r', '\v', '\f':
		default:
			out = append(out, c)
		}
	}
	return out
}

// errBase64 is the error of data that is not valid base64.
var errBase64 = errors.New("files: invalid base64 data")

// base64Alphabet is the standard base64 alphabet in the order of its values.
const base64Alphabet = "ABCDEFGHIJKLMNOPQRSTUVWXYZabcdefghijklmnopqrstuvwxyz0123456789+/"

// decodeBase64 decodes base64 data as Python's base64.b64decode does: the
// characters outside the alphabet are dropped, the data ends at its padding,
// and data that stops short of its padding is an error.
func decodeBase64(data []byte) ([]byte, error) {
	out := make([]byte, 0, len(data)*3/4)
	var quad, pads int
	var left byte
	for _, c := range data {
		if c == '=' {
			if quad >= 2 {
				pads++
				if quad+pads >= 4 {
					return out, nil
				}
			}
			continue
		}
		v := strings.IndexByte(base64Alphabet, c)
		if v < 0 {
			continue
		}
		pads = 0
		b := byte(v)
		switch quad {
		case 0:
			left = b
		case 1:
			out = append(out, left<<2|b>>4)
			left = b & 0x0f
		case 2:
			out = append(out, left<<4|b>>2)
			left = b & 0x03
		case 3:
			out = append(out, left<<6|b)
		}
		quad = (quad + 1) % 4
	}
	if quad != 0 {
		return nil, errBase64
	}
	return out, nil
}

// isASCII reports whether s holds only ASCII characters.
func isASCII(s string) bool {
	for i := range len(s) {
		if s[i] >= 0x80 {
			return false
		}
	}
	return true
}

// latin1 decodes the bytes of a header as Latin-1, as WSGI gives Django the
// headers of a request.
func latin1(s string) string {
	runes := make([]rune, len(s))
	for i := range len(s) {
		runes[i] = rune(s[i])
	}
	return string(runes)
}
