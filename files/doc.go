// Package files stores the files of a project, as Django's
// django.core.files does: the Storage interface, FileSystemStorage, which
// keeps the files in a directory, InMemoryStorage, which keeps them in
// memory for tests, the named storages of the configuration and the helpers
// that check file names. UploadedFile is a file of a request, which
// ParseForm reads from the request for the file fields of package forms.
// ReadImage reads the format and size of an image, as Pillow does for
// Django's image fields.
//
// # Upload handlers
//
// ParseForm streams the files of a multipart body to the upload handlers of
// the request, as Django's MultiPartParser does. The default handlers of
// Config.FileUploadHandlers keep the files of a short request in memory and
// write the others to temporary files. A view changes the handlers of one
// request with WithUploadHandlers before the body is parsed:
//
//	type QuotaHandler struct {
//		files.FileUploadHandler
//		total int64
//	}
//
//	func (h *QuotaHandler) ReceiveDataChunk(data []byte, start int64) ([]byte, error) {
//		h.total += int64(len(data))
//		if h.total > 5<<20 {
//			return nil, &files.StopUpload{ConnectionReset: true}
//		}
//		return data, nil
//	}
//
//	func (h *QuotaHandler) FileComplete(int64) (*files.UploadedFile, error) { return nil, nil }
//
//	r, err := files.WithUploadHandlers(r, append([]files.UploadHandler{&QuotaHandler{}}, files.UploadHandlers(r)...)...)
//
// A middleware that parses the body first, such as the CSRF middleware,
// makes WithUploadHandlers fail with ErrUploadHandlersAltered, as in Django.
// Such a view is wrapped in csrf.Exempt, sets the handlers and passes the
// request on to a handler wrapped in csrf.Middleware, as Django's
// documentation pairs csrf_exempt with csrf_protect.
//
// A name of a stored file is a relative path with forward slashes, such as
// "photos/cat.jpg". The storages reject a name that climbs out of their
// location with an error that matches ErrSuspiciousFileOperation.
//
// # Changing a step of Save
//
// Django's Storage.save calls get_available_name and _save of the storage,
// so a subclass that overrides one of them changes what save does. A Go
// method of an embedded type calls the methods of that type, not those of
// the type that embeds it. A storage that embeds *FileSystemStorage and
// changes a step therefore defines that step and Save, which calls the
// package function Save with the storage itself:
//
//	type NumberedStorage struct{ *files.FileSystemStorage }
//
//	func (s NumberedStorage) AvailableName(name string, maxLength int) (string, error) {
//		// Return a free name.
//	}
//
//	func (s NumberedStorage) Save(name string, content io.Reader, maxLength int) (string, error) {
//		return files.Save(s, name, content, maxLength)
//	}
//
// In the same way, the package function AvailableName calls IsNameAvailable
// and AlternativeName, and GenerateFilename calls ValidName.
package files
