package orm_test

import (
	"errors"
	"io"
	"strings"
	"testing"

	"github.com/oliverhaas/djangogo/files"
	"github.com/oliverhaas/djangogo/orm"
)

// The tests in this file port the FileField tests of Django's
// tests/file_storage/test_generate_filename.py. The storage tests of that
// file are in files/django_file_storage_test.go.

// gnField returns a file field with upload_to dir on a file system storage,
// Django's FileField(upload_to=dir).
func gnField(dir string) *orm.Field {
	return &orm.Field{Name: "file", UploadTo: dir, Storage: &files.FileSystemStorage{}}
}

// gnFieldFunc returns a file field with a callable upload_to on a file
// system storage.
func gnFieldFunc(uploadTo orm.UploadToFunc) *orm.Field {
	return &orm.Field{Name: "file", UploadToFunc: uploadTo, Storage: &files.FileSystemStorage{}}
}

// gnAssertSuspicious checks that err matches ErrSuspiciousFileOperation and
// holds msg.
func gnAssertSuspicious(t *testing.T, err error, msg string) {
	t.Helper()
	if !errors.Is(err, files.ErrSuspiciousFileOperation) {
		t.Errorf("error %v does not match ErrSuspiciousFileOperation", err)
		return
	}
	if !strings.Contains(err.Error(), msg) {
		t.Errorf("error %q does not hold %q", err, msg)
	}
}

// Ported from Django: tests/file_storage/test_generate_filename.py::GenerateFilenameStorageTests.test_filefield_dangerous_filename
func TestFileFieldDangerousFilename(t *testing.T) {
	f := gnField("some/folder/")
	for _, c := range []struct{ fileName, msgFileName string }{
		{"..", "some/folder/.."},
		{".", "some/folder/."},
		{"", "some/folder/"},
		{"???", "???"},
		{"$.$.$", "$.$.$"},
	} {
		_, err := f.GenerateFilename(nil, c.fileName)
		gnAssertSuspicious(t, err, "Could not derive file name from '"+c.msgFileName+"'")
	}
}

// Ported from Django: tests/file_storage/test_generate_filename.py::GenerateFilenameStorageTests.test_filefield_dangerous_filename_dot_segments
func TestFileFieldDangerousFilenameDotSegments(t *testing.T) {
	_, err := gnField("some/folder/").GenerateFilename(nil, "../path")
	gnAssertSuspicious(t, err, "Detected path traversal attempt in 'some/folder/../path'")
}

// Ported from Django: tests/file_storage/test_generate_filename.py::GenerateFilenameStorageTests.test_filefield_generate_filename_absolute_path
func TestFileFieldGenerateFilenameAbsolutePath(t *testing.T) {
	f := gnField("some/folder/")
	for _, name := range []string{"/tmp/path", "/tmp/../path"} {
		_, err := f.GenerateFilename(nil, name)
		gnAssertSuspicious(t, err, "Detected path traversal attempt in '"+name+"'")
	}
}

// Ported from Django: tests/file_storage/test_generate_filename.py::GenerateFilenameStorageTests.test_filefield_generate_filename
func TestFileFieldGenerateFilename(t *testing.T) {
	got, err := gnField("some/folder/").GenerateFilename(nil, "test with space.txt")
	if err != nil || got != "some/folder/test_with_space.txt" {
		t.Errorf("GenerateFilename = %q, %v, want some/folder/test_with_space.txt", got, err)
	}
}

// Ported from Django: tests/file_storage/test_generate_filename.py::GenerateFilenameStorageTests.test_filefield_generate_filename_with_upload_to
func TestFileFieldGenerateFilenameWithUploadTo(t *testing.T) {
	f := gnFieldFunc(func(_ any, filename string) (string, error) {
		return "some/folder/" + filename, nil
	})
	got, err := f.GenerateFilename(nil, "test with space.txt")
	if err != nil || got != "some/folder/test_with_space.txt" {
		t.Errorf("GenerateFilename = %q, %v, want some/folder/test_with_space.txt", got, err)
	}
}

// Ported from Django: tests/file_storage/test_generate_filename.py::GenerateFilenameStorageTests.test_filefield_generate_filename_upload_to_overrides_dangerous_filename
func TestFileFieldGenerateFilenameUploadToOverridesDangerousFilename(t *testing.T) {
	f := gnFieldFunc(func(any, string) (string, error) { return "test.txt", nil })
	for _, name := range []string{
		"/tmp/.", "/tmp/..", "/tmp/../path", "/tmp/path", "some/folder/",
		"some/folder/.", "some/folder/..", "some/folder/???", "some/folder/$.$.$",
		"some/../test.txt", "",
	} {
		got, err := f.GenerateFilename(nil, name)
		if err != nil || got != "test.txt" {
			t.Errorf("GenerateFilename(%q) = %q, %v, want test.txt", name, got, err)
		}
	}
}

// Ported from Django: tests/file_storage/test_generate_filename.py::GenerateFilenameStorageTests.test_filefield_generate_filename_upload_to_absolute_path
func TestFileFieldGenerateFilenameUploadToAbsolutePath(t *testing.T) {
	f := gnFieldFunc(func(_ any, filename string) (string, error) { return "/tmp/" + filename, nil })
	for _, name := range []string{"path", "../path", "???", "$.$.$"} {
		_, err := f.GenerateFilename(nil, name)
		gnAssertSuspicious(t, err, "Detected path traversal attempt in '/tmp/"+name+"'")
	}
}

// Ported from Django: tests/file_storage/test_generate_filename.py::GenerateFilenameStorageTests.test_filefield_generate_filename_upload_to_dangerous_filename
func TestFileFieldGenerateFilenameUploadToDangerousFilename(t *testing.T) {
	f := gnFieldFunc(func(_ any, filename string) (string, error) { return "/tmp/" + filename, nil })
	for _, name := range []string{"..", ".", ""} {
		_, err := f.GenerateFilename(nil, name)
		gnAssertSuspicious(t, err, "Could not derive file name from '/tmp/"+name+"'")
	}
}

// gnAWSS3Storage is AWSS3Storage of Django's test: a storage of keys with
// any characters and no folders. Only the methods that the test calls are
// its own.
type gnAWSS3Storage struct {
	*files.InMemoryStorage
}

// gnS3Prefix is the prefix of every key of gnAWSS3Storage.
const gnS3Prefix = "mys3folder/"

// SaveFile stores nothing and keeps the name, so the test sees that Save
// does not turn the backslash into a slash.
func (gnAWSS3Storage) SaveFile(name string, _ io.Reader) (string, error) { return name, nil }

// ValidName keeps every character.
func (gnAWSS3Storage) ValidName(name string) (string, error) { return name, nil }

// AvailableName takes every name as free.
func (gnAWSS3Storage) AvailableName(name string, _ int) (string, error) { return name, nil }

// GenerateFilename adds the prefix without cleaning the path, which would
// break the key.
func (s gnAWSS3Storage) GenerateFilename(filename string) (string, error) {
	valid, err := s.ValidName(filename)
	return gnS3Prefix + valid, err
}

// Ported from Django: tests/file_storage/test_generate_filename.py::GenerateFilenameStorageTests.test_filefield_awss3_storage
func TestFileFieldAWSS3Storage(t *testing.T) {
	storage := gnAWSS3Storage{InMemoryStorage: &files.InMemoryStorage{}}
	const folder = "not/a/folder/"
	const key = `my-file-key\with odd characters`
	const want = gnS3Prefix + folder + key
	check := func(f *orm.Field) {
		t.Helper()
		got, err := f.GenerateFilename(nil, key)
		if err != nil || got != want {
			t.Errorf("GenerateFilename = %q, %v, want %q", got, err, want)
		}
		saved, err := files.Save(storage, got, files.NewContentFile([]byte("test"), ""), 0)
		if err != nil || saved != want {
			t.Errorf("Save = %q, %v, want %q", saved, err, want)
		}
	}
	check(&orm.Field{Name: "file", UploadTo: folder, Storage: storage})
	// A callable upload_to that returns a path that is not cleaned.
	check(&orm.Field{Name: "file", Storage: storage, UploadToFunc: func(_ any, filename string) (string, error) {
		return folder + filename, nil
	}})
}
