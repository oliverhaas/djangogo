package files

import (
	"bytes"
	"context"
	"errors"
	"io"
	"net/http"
	"net/url"
	"os"
	"slices"
	"sync"
)

// defaultChunkSize is the size of the chunks of a file that ParseForm hands
// the upload handlers, Django's FileUploadHandler.chunk_size of 64 KiB.
const defaultChunkSize = 64 << 10

// maxChunkSize is the largest chunk size, as Django keeps it under 2^31 for
// network APIs with 32-bit integers.
const maxChunkSize = 1<<31 - 4

// UploadHandler receives the files of a multipart body while ParseForm
// streams it (Django's FileUploadHandler). For each file ParseForm calls the
// handlers of the request in order:
//
//   - NewFile on each handler, until one returns ErrStopFutureHandlers.
//   - ReceiveDataChunk with each chunk of the content, from the start of the
//     file at offset start. A handler gets the chunk that the handler before
//     it returned; one that returns nil keeps the chunk from the handlers
//     after it. The data is valid only until the call returns.
//   - FileComplete with the size of the file, until one handler returns a
//     file: that file is the upload of the field.
//
// NewFile and ReceiveDataChunk return ErrSkipFile to leave the file out. Any
// method returns a *StopUpload to end the upload: ParseForm then returns the
// values and files before it. Another error ends ParseForm with the error.
//
// A handler can also implement RawInputHandler, ChunkSizer,
// UploadCompleteHandler, UploadInterruptedHandler and FreeFileHandler.
// FileUploadHandler is a base to embed, which keeps the FileInfo of the
// current file.
type UploadHandler interface {
	NewFile(info FileInfo) error
	ReceiveDataChunk(data []byte, start int64) ([]byte, error)
	FileComplete(size int64) (*UploadedFile, error)
}

// RawInputHandler is an upload handler that can parse the body itself
// (Django's handle_raw_input). ParseForm calls it before it parses the body,
// with the Content-Length of the request (-1 when unknown) and the boundary
// of the multipart body. A handler that parses the body returns non-nil
// values, which ParseForm then returns with the files; one that does not
// returns nil values.
type RawInputHandler interface {
	HandleRawInput(r *http.Request, body io.Reader, contentLength int64, boundary string) (url.Values, UploadedFiles, error)
}

// ChunkSizer is an upload handler with its own chunk size. ParseForm reads
// chunks of the smallest size of the handlers; one that does not implement
// ChunkSizer asks for 64 KiB.
type ChunkSizer interface {
	ChunkSize() int
}

// UploadCompleteHandler is an upload handler that cleans up once ParseForm
// has parsed the body (Django's upload_complete).
type UploadCompleteHandler interface {
	UploadComplete()
}

// UploadInterruptedHandler is an upload handler that cleans up after a body
// that ends within a file (Django's upload_interrupted), as when the client
// drops the connection.
type UploadInterruptedHandler interface {
	UploadInterrupted()
}

// FreeFileHandler is an upload handler that releases the file it is
// receiving when the file is skipped or the upload stops, as Django's
// MultiPartParser closes the file attribute of each handler.
type FreeFileHandler interface {
	FreeFile()
}

// FileInfo describes a file of a multipart body, as its part gives it.
type FileInfo struct {
	// FieldName is the name of the form field.
	FieldName string
	// FileName is the name of the file, cleaned of directories and of
	// characters that do not print.
	FileName string
	// ContentType is the media type of the part, without parameters.
	ContentType string
	// ContentLength is the Content-Length header of the part, or -1 when
	// it has none. As any data of the client, it is not to be trusted.
	ContentLength int64
	// Charset is the charset parameter of the content type.
	Charset string
	// ContentTypeExtra holds the parameters of the content type.
	ContentTypeExtra map[string]string
}

// FileUploadHandler is the base of an upload handler (Django's
// FileUploadHandler): a handler that embeds it keeps the FileInfo of the
// current file, which NewFile records.
type FileUploadHandler struct {
	FileInfo
}

// NewFile records info.
func (h *FileUploadHandler) NewFile(info FileInfo) error {
	h.FileInfo = info
	return nil
}

// The errors that steer ParseForm from an upload handler.
var (
	// ErrSkipFile is Django's SkipFile: the file is left out, and the
	// parse goes on.
	ErrSkipFile = errors.New("files: skip the uploaded file")
	// ErrStopFutureHandlers is Django's StopFutureHandlers: NewFile of the
	// handlers after this one is not called, as this one takes the file.
	ErrStopFutureHandlers = errors.New("files: stop future upload handlers")
	// ErrUploadHandlersAltered is the error of WithUploadHandlers for a
	// request whose body is parsed.
	ErrUploadHandlersAltered = errors.New("You cannot alter upload handlers after the upload has been processed.") //nolint:revive,staticcheck // Django's message
)

// StopUpload ends an upload (Django's StopUpload). The rest of the body is
// read and dropped, unless ConnectionReset is set: then the body is left
// unread, and the server drops the connection, which the browser shows as
// a reset connection.
type StopUpload struct {
	ConnectionReset bool
}

// Error returns Django's message.
func (e *StopUpload) Error() string {
	if e.ConnectionReset {
		return "StopUpload: Halt current upload."
	}
	return "StopUpload: Consume request data, then halt."
}

// MemoryFileUploadHandler keeps the files of a request in memory, when the
// body of the request is at most FileUploadMaxMemorySize long (Django's
// MemoryFileUploadHandler). A body of unknown length leaves it inactive.
// Inactive, it passes the chunks on.
type MemoryFileUploadHandler struct {
	FileUploadHandler
	activated bool
	buf       *bytes.Buffer
}

// NewMemoryFileUploadHandler returns a MemoryFileUploadHandler, for
// Config.FileUploadHandlers.
func NewMemoryFileUploadHandler(*http.Request) UploadHandler {
	return &MemoryFileUploadHandler{}
}

// HandleRawInput activates the handler when the body is short enough.
func (h *MemoryFileUploadHandler) HandleRawInput(_ *http.Request, _ io.Reader, contentLength int64, _ string) (url.Values, UploadedFiles, error) {
	h.activated = contentLength >= 0 && contentLength <= CurrentConfig().FileUploadMaxMemorySize
	return nil, nil, nil
}

// NewFile starts a file in memory and stops the handlers after it, when
// the handler is active.
func (h *MemoryFileUploadHandler) NewFile(info FileInfo) error {
	h.FileInfo = info
	if !h.activated {
		return nil
	}
	h.buf = &bytes.Buffer{}
	return ErrStopFutureHandlers
}

// ReceiveDataChunk keeps the chunk, or passes it on when the handler is
// not active.
func (h *MemoryFileUploadHandler) ReceiveDataChunk(data []byte, _ int64) ([]byte, error) {
	if !h.activated || h.buf == nil {
		return data, nil
	}
	h.buf.Write(data)
	return nil, nil
}

// FileComplete returns the file in memory, or nil when the handler is not
// active (Django's InMemoryUploadedFile).
func (h *MemoryFileUploadHandler) FileComplete(size int64) (*UploadedFile, error) {
	if !h.activated || h.buf == nil {
		return nil, nil
	}
	content := h.buf.Bytes()
	h.buf = nil
	return &UploadedFile{
		Name:             uploadName(h.FileName),
		Size:             size,
		ContentType:      h.ContentType,
		Charset:          h.Charset,
		ContentTypeExtra: h.ContentTypeExtra,
		open: func() (io.ReadSeekCloser, error) {
			return nopCloser{bytes.NewReader(content)}, nil
		},
	}, nil
}

// FreeFile drops the file in memory.
func (h *MemoryFileUploadHandler) FreeFile() { h.buf = nil }

// TemporaryFileUploadHandler writes the files of a request to temporary
// files in FileUploadTempDir (Django's TemporaryFileUploadHandler). The name
// of a temporary file ends with ".upload" and the extension of the upload.
// A FileSystemStorage moves the file when it saves the upload; at the end of
// the request CloseUploads removes it otherwise.
type TemporaryFileUploadHandler struct {
	FileUploadHandler
	file *UploadedFile
	w    *os.File
}

// NewTemporaryFileUploadHandler returns a TemporaryFileUploadHandler, for
// Config.FileUploadHandlers.
func NewTemporaryFileUploadHandler(*http.Request) UploadHandler {
	return &TemporaryFileUploadHandler{}
}

// NewFile creates the temporary file.
func (h *TemporaryFileUploadHandler) NewFile(info FileInfo) error {
	h.FileInfo = info
	name := uploadName(info.FileName)
	w, err := os.CreateTemp(CurrentConfig().FileUploadTempDir, "*.upload"+pythonExt(name))
	if err != nil {
		return err
	}
	f := &UploadedFile{
		Name:             name,
		ContentType:      info.ContentType,
		Charset:          info.Charset,
		ContentTypeExtra: info.ContentTypeExtra,
		tempPath:         w.Name(),
	}
	f.open = func() (io.ReadSeekCloser, error) {
		file, err := os.Open(f.tempPath)
		if err != nil {
			return nil, err
		}
		return &tempFileReader{file: file, name: f.Name, path: f.tempPath}, nil
	}
	h.file, h.w = f, w
	return nil
}

// ReceiveDataChunk writes the chunk to the temporary file.
func (h *TemporaryFileUploadHandler) ReceiveDataChunk(data []byte, _ int64) ([]byte, error) {
	if h.w == nil {
		return data, nil
	}
	_, err := h.w.Write(data)
	return nil, err
}

// FileComplete returns the file, Django's TemporaryUploadedFile.
func (h *TemporaryFileUploadHandler) FileComplete(size int64) (*UploadedFile, error) {
	if h.w == nil {
		return nil, nil
	}
	err := h.w.Close()
	h.w = nil
	if err != nil {
		_ = h.file.Close()
		return nil, err
	}
	h.file.Size = size
	return h.file, nil
}

// File returns the file that the handler received last, or nil before the
// first. Its TemporaryFilePath stays set when the file is removed.
func (h *TemporaryFileUploadHandler) File() *UploadedFile { return h.file }

// UploadInterrupted removes the temporary file of a file that did not end.
func (h *TemporaryFileUploadHandler) UploadInterrupted() { h.FreeFile() }

// FreeFile removes the temporary file of the file being received.
func (h *TemporaryFileUploadHandler) FreeFile() {
	if h.w == nil {
		return
	}
	_ = h.w.Close()
	h.w = nil
	_ = h.file.Close()
}

type uploadHandlersKey struct{}

// UploadHandlers returns the upload handlers of r (Django's
// request.upload_handlers): those of WithUploadHandlers, or else new ones
// from Config.FileUploadHandlers.
func UploadHandlers(r *http.Request) []UploadHandler {
	if handlers, ok := r.Context().Value(uploadHandlersKey{}).([]UploadHandler); ok {
		return slices.Clone(handlers)
	}
	newHandlers := CurrentConfig().FileUploadHandlers
	handlers := make([]UploadHandler, 0, len(newHandlers))
	for _, newHandler := range newHandlers {
		handlers = append(handlers, newHandler(r))
	}
	return handlers
}

// WithUploadHandlers returns a copy of r whose body ParseForm parses with
// handlers, as a Django view sets request.upload_handlers. A view adds a
// handler before the default ones with
//
//	r, err = files.WithUploadHandlers(r, append([]files.UploadHandler{h}, files.UploadHandlers(r)...)...)
//
// A request whose body is parsed gives r and ErrUploadHandlersAltered.
func WithUploadHandlers(r *http.Request, handlers ...UploadHandler) (*http.Request, error) {
	if formParsed(r) {
		return r, ErrUploadHandlersAltered
	}
	return r.WithContext(context.WithValue(r.Context(), uploadHandlersKey{}, slices.Clone(handlers))), nil
}

// uploadTracker holds the uploaded files of the requests of a context.
type uploadTracker struct {
	mu    sync.Mutex
	files []*UploadedFile
}

type uploadTrackerKey struct{}

// TrackUploads returns a context in which ParseForm records the files it
// parses, and a function that closes them. CloseUploads calls it for each
// request.
func TrackUploads(ctx context.Context) (context.Context, func()) {
	t := &uploadTracker{}
	return context.WithValue(ctx, uploadTrackerKey{}, t), t.close
}

// CloseUploads closes the files that ParseForm parses in the requests of
// next once next returns, as Django closes request.FILES at the end of a
// request: the temporary files that a storage did not move are removed. A
// request that is tracked already is passed on as it is. The Application
// wraps its handler in it.
func CloseUploads(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if _, ok := r.Context().Value(uploadTrackerKey{}).(*uploadTracker); ok {
			next.ServeHTTP(w, r)
			return
		}
		ctx, closeUploads := TrackUploads(r.Context())
		defer closeUploads()
		next.ServeHTTP(w, r.WithContext(ctx))
	})
}

// track records the files of a parse in the tracker of ctx.
func track(ctx context.Context, uploads UploadedFiles) {
	t, ok := ctx.Value(uploadTrackerKey{}).(*uploadTracker)
	if !ok {
		return
	}
	t.mu.Lock()
	defer t.mu.Unlock()
	for _, fs := range uploads {
		t.files = append(t.files, fs...)
	}
}

// close closes the recorded files.
func (t *uploadTracker) close() {
	t.mu.Lock()
	files := t.files
	t.files = nil
	t.mu.Unlock()
	for _, f := range files {
		_ = f.Close()
	}
}
