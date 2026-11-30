// Package files stores the files of a project, as Django's
// django.core.files does: the Storage interface, FileSystemStorage, which
// keeps the files in a directory, InMemoryStorage, which keeps them in
// memory for tests, the named storages of the configuration and the helpers
// that check file names. UploadedFile is a file of a request, which
// NewUploadedFiles reads from a parsed multipart form for the file fields
// of package forms. ReadImage reads the format and size of an image, as
// Pillow does for Django's image fields.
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
