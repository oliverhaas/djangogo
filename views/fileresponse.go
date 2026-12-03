package views

import (
	"fmt"
	"io"
	"net/http"
	"strconv"
	"strings"

	"github.com/oliverhaas/djangogo/internal/iri"
	"github.com/oliverhaas/djangogo/internal/mimetypes"
)

// compressedTypes are the content types of a compressed file by the
// compression its name gives. The compression is not sent as
// Content-Encoding, so that a browser does not uncompress the file.
var compressedTypes = map[string]string{
	"br":       "application/x-brotli",
	"bzip2":    "application/x-bzip",
	"compress": "application/x-compress",
	"gzip":     "application/gzip",
	"xz":       "application/x-xz",
}

// FileResponder holds the keyword arguments of Django's FileResponse. The
// zero value serves a file inline, with a type guessed from its name.
type FileResponder struct {
	// AsAttachment asks the browser to save the file instead of showing it:
	// the Content-Disposition is "attachment" instead of "inline".
	AsAttachment bool
	// Filename is the file name sent in the Content-Disposition header and
	// the name the type is guessed from. Empty uses the name of the file
	// (see Serve). Only the last element of a path is used.
	Filename string
	// ContentType is the Content-Type header. Empty guesses it from the file
	// name and falls back to application/octet-stream.
	ContentType string
	// Status is the HTTP status. Zero means 200.
	Status int
}

// FileResponse writes the content of f with status 200, Django's
// FileResponse(f). See FileResponder.Serve for the headers it sets.
func FileResponse(w http.ResponseWriter, f io.Reader) error {
	return FileResponder{}.Serve(w, f)
}

// Serve writes the content of f from its current position, Django's
// FileResponse. It sets these headers from f first:
//
//   - Content-Length is the number of bytes left, for an io.Seeker or a
//     value with a Len method such as a bytes.Buffer. A file that cannot
//     seek, such as a pipe, gets none.
//   - The file name is Filename, or the Name of f for an *os.File, a
//     files.ContentFile or any other value with a Name method.
//   - Content-Type is ContentType, or the type guessed from the file name. A
//     compressed file ("x.tar.gz") gets the type of its compression
//     (application/gzip) and no Content-Encoding.
//   - Content-Disposition is ContentDispositionHeader(AsAttachment, name),
//     left out when that is empty.
//
// Serve closes f when it is an io.Closer, as Django closes the file with the
// response. An error while the body is written is returned after the status
// line is out. Unlike http.ServeContent, Serve answers no Range or
// conditional request, as in Django.
func (fr FileResponder) Serve(w http.ResponseWriter, f io.Reader) error {
	if c, ok := f.(io.Closer); ok {
		defer func() { _ = c.Close() }()
	}
	size, sized, err := remainingSize(f)
	if err != nil {
		return err
	}
	name := fr.Filename
	if named, ok := f.(interface{ Name() string }); ok && name == "" {
		name = named.Name()
	}
	name = name[strings.LastIndexByte(name, '/')+1:]
	contentType := fr.ContentType
	if contentType == "" {
		contentType = guessFileType(name)
	}
	h := w.Header()
	if sized {
		h.Set("Content-Length", strconv.FormatInt(size, 10))
	}
	h.Set("Content-Type", contentType)
	if disposition := ContentDispositionHeader(fr.AsAttachment, name); disposition != "" {
		h.Set("Content-Disposition", disposition)
	}
	status := fr.Status
	if status == 0 {
		status = http.StatusOK
	}
	w.WriteHeader(status)
	if _, err := io.Copy(w, f); err != nil {
		return &writtenError{err: err}
	}
	return nil
}

// remainingSize returns the number of bytes f has left to read, and false
// when that is not known. Seeking to the end and back leaves an io.Seeker at
// its position. A seek that fails before the position changed means f cannot
// seek, and a failure to seek back is an error.
func remainingSize(f io.Reader) (int64, bool, error) {
	if s, ok := f.(io.Seeker); ok {
		if pos, err := s.Seek(0, io.SeekCurrent); err == nil {
			end, err := s.Seek(0, io.SeekEnd)
			if err != nil {
				return 0, false, fmt.Errorf("views: find the size of the file: %w", err)
			}
			if _, err := s.Seek(pos, io.SeekStart); err != nil {
				return 0, false, fmt.Errorf("views: find the size of the file: %w", err)
			}
			return end - pos, true, nil
		}
	}
	if l, ok := f.(interface{ Len() int }); ok {
		return int64(l.Len()), true, nil
	}
	return 0, false, nil
}

// guessFileType returns the content type of a file named name, as Django's
// FileResponse guesses it.
func guessFileType(name string) string {
	if name == "" {
		return "application/octet-stream"
	}
	mediaType, encoding := mimetypes.GuessType(name)
	if t, ok := compressedTypes[encoding]; ok {
		return t
	}
	if mediaType == "" {
		return "application/octet-stream"
	}
	return mediaType
}

// ContentDispositionHeader returns the Content-Disposition header for a file
// named filename, Django's content_disposition_header (RFC 6266): "inline",
// or "attachment" for an attachment, with the file name as a quoted string
// when it is printable ASCII and as filename*=utf-8”... otherwise. Without a
// file name it returns "attachment" for an attachment and "" for inline
// content, which needs no header.
func ContentDispositionHeader(asAttachment bool, filename string) string {
	disposition := "inline"
	if asAttachment {
		disposition = "attachment"
	}
	switch {
	case filename == "" && asAttachment:
		return disposition
	case filename == "":
		return ""
	case quotable(filename):
		return disposition + `; filename="` + quotedPairReplacer.Replace(filename) + `"`
	default:
		return disposition + "; filename*=utf-8''" + iri.Quote(filename, "/")
	}
}

// quotedPairReplacer escapes the two characters a quoted string of RFC 9110
// holds only behind a backslash.
var quotedPairReplacer = strings.NewReplacer(`\`, `\\`, `"`, `\"`)

// quotable reports whether s fits in a quoted string of RFC 9110: tabs,
// spaces and the visible ASCII characters.
func quotable(s string) bool {
	for i := range len(s) {
		if c := s[i]; c != '\t' && (c < ' ' || c > '~') {
			return false
		}
	}
	return true
}
