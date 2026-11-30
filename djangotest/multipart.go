package djangotest

import (
	"bytes"
	"fmt"
	"io"
	"maps"
	"mime"
	"path/filepath"
	"slices"

	"github.com/oliverhaas/djangogo/files"
)

// Boundary is the boundary of the multipart bodies that the client encodes
// (Django's django.test.client.BOUNDARY).
const Boundary = "BoUnDaRyStRiNg"

// MultipartContentType is the content type of a Multipart body (Django's
// MULTIPART_CONTENT).
const MultipartContentType = "multipart/form-data; boundary=" + Boundary

// Multipart is a request body of form values and files, which the client
// encodes as multipart/form-data, as Django's client encodes post data with
// files:
//
//	c.Post("/upload/", djangotest.Multipart{
//		Values: url.Values{"name": {"Ringo"}},
//		Files:  files.UploadedFiles{"file_field": {upload}},
//	})
type Multipart struct {
	// Values holds the form values.
	Values map[string][]string
	// Files holds the files of each field.
	Files files.UploadedFiles
}

// EncodeMultipart encodes data as a multipart/form-data body with boundary
// (Django's encode_multipart). The values come first, then the files, each
// sorted by the name of their field. A file part names the file by the last
// element of its Name, or by the field when Name is empty, and has the
// ContentType of the file with its Charset and ContentTypeExtra parameters,
// else the type of its extension, else application/octet-stream. As in
// Django, names are written between quotes without escaping.
func EncodeMultipart(boundary string, data Multipart) ([]byte, error) {
	var b bytes.Buffer
	for _, key := range slices.Sorted(maps.Keys(data.Values)) {
		for _, value := range data.Values[key] {
			fmt.Fprintf(&b, "--%s\r\nContent-Disposition: form-data; name=\"%s\"\r\n\r\n%s\r\n", boundary, key, value)
		}
	}
	for _, key := range slices.Sorted(maps.Keys(data.Files)) {
		for _, f := range data.Files[key] {
			if err := encodeFile(&b, boundary, key, f); err != nil {
				return nil, err
			}
		}
	}
	fmt.Fprintf(&b, "--%s--\r\n", boundary)
	return b.Bytes(), nil
}

// encodeFile writes the part of the file f of the field key to b (Django's
// encode_file).
func encodeFile(b *bytes.Buffer, boundary, key string, f *files.UploadedFile) error {
	filename := key
	if f.Name != "" {
		filename = filepath.Base(f.Name)
	}
	contentType := f.ContentType
	if contentType != "" && (f.Charset != "" || len(f.ContentTypeExtra) > 0) {
		params := maps.Clone(f.ContentTypeExtra)
		if params == nil {
			params = map[string]string{}
		}
		if f.Charset != "" {
			params["charset"] = f.Charset
		}
		if withParams := mime.FormatMediaType(contentType, params); withParams != "" {
			contentType = withParams
		}
	}
	if contentType == "" && f.Name != "" {
		// Python's mimetypes.guess_type gives the type without parameters.
		contentType, _, _ = mime.ParseMediaType(mime.TypeByExtension(filepath.Ext(filename)))
	}
	if contentType == "" {
		contentType = "application/octet-stream"
	}
	r, err := f.Open()
	if err != nil {
		return err
	}
	defer func() { _ = r.Close() }()
	fmt.Fprintf(b, "--%s\r\nContent-Disposition: form-data; name=\"%s\"; filename=\"%s\"\r\nContent-Type: %s\r\n\r\n",
		boundary, key, filename, contentType)
	if _, err := io.Copy(b, r); err != nil {
		return err
	}
	b.WriteString("\r\n")
	return nil
}

// multipartBoundary returns the boundary of a multipart/form-data content
// type, or Boundary for any other content type.
func multipartBoundary(contentType string) string {
	mediaType, params, err := mime.ParseMediaType(contentType)
	if err == nil && mediaType == "multipart/form-data" && params["boundary"] != "" {
		return params["boundary"]
	}
	return Boundary
}
