package orm_test

import (
	"context"
	"errors"
	"fmt"
	"io"
	"math/rand/v2"
	"os"
	"regexp"
	"slices"
	"strings"
	"testing"

	"github.com/oliverhaas/djangogo/djangotest"
	"github.com/oliverhaas/djangogo/files"
	"github.com/oliverhaas/djangogo/orm"
)

// fsFileSuffix matches the seven characters that a storage appends to a
// taken name (Django's FILE_SUFFIX_REGEX).
const fsFileSuffix = "[A-Za-z0-9]{7}"

// fsTempStorage is Django's file_storage.models.temp_storage. eachFS points
// it at a new temporary directory for each database.
var fsTempStorage = &files.FileSystemStorage{}

// fsCallableStorage is Django's callable_storage: it returns fsTempStorage.
func fsCallableStorage() files.Storage { return fsTempStorage }

// fsCustomValidNameStorage is Django's CustomValidNameStorage, a file
// system storage that marks each valid name.
type fsCustomValidNameStorage struct {
	*files.FileSystemStorage
}

// ValidName marks the name to show that it was called.
func (fsCustomValidNameStorage) ValidName(name string) (string, error) {
	return name + "_valid", nil
}

// GenerateFilename passes the last element of filename through the
// ValidName of s.
func (s fsCustomValidNameStorage) GenerateFilename(filename string) (string, error) {
	return files.GenerateFilename(s, filename)
}

// fsStorage is Django's file_storage.Storage. The Go port leaves out
// storage_callable_class (a storage class as storage) and lazy_storage
// (no lazy objects). StorageCallableDefault
// has no storage, so it uses the default storage, as Django's
// callable_default_storage gives it.
type fsStorage struct {
	ID                     int64
	Normal                 orm.FieldFile `orm:"upload_to=tests"`
	Custom                 orm.FieldFile
	PathlibCallable        orm.FieldFile
	PathlibDirect          orm.FieldFile `orm:"upload_to=bar"`
	Random                 orm.FieldFile
	CustomValidName        orm.FieldFile
	StorageCallable        orm.FieldFile `orm:"upload_to=storage_callable"`
	StorageCallableDefault orm.FieldFile `orm:"upload_to=storage_callable_default"`
	Default                orm.FieldFile `orm:"upload_to=tests;default=tests/default.txt"`
	DBDefault              orm.FieldFile `orm:"upload_to=tests;db_default=tests/db_default.txt"`
	Empty                  orm.FieldFile
	LimitedLength          orm.FieldFile `orm:"upload_to=tests;max_length=20"`
	ExtendedLength         orm.FieldFile `orm:"upload_to=tests;max_length=1024"`
}

// randomUploadTo is Django's Storage.random_upload_to: a different
// directory on each call, to make sure that it is called once.
func randomUploadTo(_ any, filename string) (string, error) {
	return fmt.Sprintf("%d/%s", 100+rand.IntN(900), filename), nil //nolint:gosec // Django's random.randint
}

// Meta gives the file fields their storages and upload_to functions.
func (*fsStorage) Meta() orm.Meta {
	return orm.Meta{
		UploadTo: map[string]orm.UploadToFunc{
			"Custom": func(any, string) (string, error) { return "foo", nil },
			"PathlibCallable": func(_ any, filename string) (string, error) {
				return "bar/" + filename, nil
			},
			"Random":          randomUploadTo,
			"CustomValidName": randomUploadTo,
		},
		Storage: map[string]files.Storage{
			"Normal":          fsTempStorage,
			"Custom":          fsTempStorage,
			"PathlibCallable": fsTempStorage,
			"PathlibDirect":   fsTempStorage,
			"Random":          fsTempStorage,
			"CustomValidName": fsCustomValidNameStorage{fsTempStorage},
			"StorageCallable": fsCallableStorage(),
			"Default":         fsTempStorage,
			"DBDefault":       fsTempStorage,
			"Empty":           fsTempStorage,
			"LimitedLength":   fsTempStorage,
			"ExtendedLength":  fsTempStorage,
		},
	}
}

// eachFS runs fn on every database with fsStorage and fsTempStorage in a
// new temporary directory, which Django's tearDown removes.
func eachFS(t *testing.T, fn func(t *testing.T, db *orm.DB)) {
	t.Helper()
	djangotest.EachDB(t, []any{&fsStorage{}}, func(t *testing.T, db *orm.DB) {
		fsTempStorage.Location = t.TempDir()
		fn(t, db)
	})
}

// fsSave stores content under name in the file field ff of obj and saves
// obj, Django's FieldFile.save(name, ContentFile(content)).
func fsSave(db *orm.DB, obj *fsStorage, ff *orm.FieldFile, name, content string) error {
	*ff = orm.FileContent(name, strings.NewReader(content))
	return orm.Query[fsStorage](db).Save(context.Background(), obj)
}

// mustFSSave is fsSave that fails the test on an error.
func mustFSSave(t *testing.T, db *orm.DB, obj *fsStorage, ff *orm.FieldFile, name, content string) {
	t.Helper()
	if err := fsSave(db, obj, ff, name, content); err != nil {
		t.Fatal(err)
	}
}

// fsRead returns the content of the file of ff.
func fsRead(t *testing.T, ff *orm.FieldFile) string {
	t.Helper()
	r, err := ff.Open()
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = r.Close() }()
	data, err := io.ReadAll(r)
	if err != nil {
		t.Fatal(err)
	}
	return string(data)
}

// fsDelete deletes the row of obj and clears its primary key, as Django's
// Model.delete does.
func fsDelete(t *testing.T, db *orm.DB, obj *fsStorage) {
	t.Helper()
	if _, err := orm.Query[fsStorage](db).Filter("pk", obj.ID).Delete(context.Background()); err != nil {
		t.Fatal(err)
	}
	obj.ID = 0
}

// assertMatch fails the test unless s matches the regular expression
// pattern.
func assertMatch(t *testing.T, s, pattern string) {
	t.Helper()
	if !regexp.MustCompile(pattern).MatchString(s) {
		t.Errorf("%q does not match %q", s, pattern)
	}
}

// Ported from Django: tests/file_storage/tests.py::FileFieldStorageTests.test_files
func TestFileFieldStorageFiles(t *testing.T) {
	eachFS(t, func(t *testing.T, db *orm.DB) {
		ctx := context.Background()
		m, _ := db.Registry().ModelOf(&fsStorage{})

		// An object without a file has limited functionality.
		obj1 := &fsStorage{}
		djangotest.AssertEqual(t, obj1.Normal.Name, "")
		normal, err := m.File(obj1, "Normal")
		if err != nil {
			t.Fatal(err)
		}
		if _, err := normal.Size(); err == nil {
			t.Error("Size of a field without a file passed, want an error")
		}

		// Saving a file enables full functionality.
		mustFSSave(t, db, obj1, &obj1.Normal, "django_test.txt", "content")
		djangotest.AssertEqual(t, obj1.Normal.Name, "tests/django_test.txt")
		size, err := obj1.Normal.Size()
		if err != nil {
			t.Fatal(err)
		}
		djangotest.AssertEqual(t, size, int64(7))
		djangotest.AssertEqual(t, fsRead(t, &obj1.Normal), "content")

		// File objects can be assigned to FileField attributes, but
		// shouldn't get committed until the model it's attached to is
		// saved.
		obj1.Normal = orm.FileUpload(files.NewSimpleUploadedFile("assignment.txt", []byte("content"), ""))
		dirs, names, err := fsTempStorage.ListDir("tests")
		if err != nil {
			t.Fatal(err)
		}
		djangotest.AssertEqual(t, len(dirs), 0)
		djangotest.AssertEqual(t, slices.Contains(names, "assignment.txt"), false)

		if err := orm.Query[fsStorage](db).Save(ctx, obj1); err != nil {
			t.Fatal(err)
		}
		_, names, err = fsTempStorage.ListDir("tests")
		if err != nil {
			t.Fatal(err)
		}
		slices.Sort(names)
		djangotest.AssertEqual(t, names, []string{"assignment.txt", "django_test.txt"})

		// Save another file with the same name.
		obj2 := &fsStorage{}
		mustFSSave(t, db, obj2, &obj2.Normal, "django_test.txt", "more content")
		obj2Name := obj2.Normal.Name
		assertMatch(t, obj2Name, `^tests/django_test_`+fsFileSuffix+`\.txt$`)
		size, err = obj2.Normal.Size()
		if err != nil {
			t.Fatal(err)
		}
		djangotest.AssertEqual(t, size, int64(12))

		// Deleting an object does not delete the file it uses.
		fsDelete(t, db, obj2)
		mustFSSave(t, db, obj2, &obj2.Normal, "django_test.txt", "more content")
		if obj2.Normal.Name == obj2Name {
			t.Errorf("the second save reused the name %q", obj2Name)
		}
		assertMatch(t, obj2.Normal.Name, `^tests/django_test_`+fsFileSuffix+`\.txt$`)
	})
}

// Ported from Django: tests/file_storage/tests.py::FileFieldStorageTests.test_filefield_read
func TestFileFieldStorageFilefieldRead(t *testing.T) {
	eachFS(t, func(t *testing.T, db *orm.DB) {
		// Files can be read in a little at a time, if necessary.
		obj := &fsStorage{Normal: orm.FileUpload(files.NewSimpleUploadedFile("assignment.txt", []byte("content"), ""))}
		if err := orm.Query[fsStorage](db).Create(context.Background(), obj); err != nil {
			t.Fatal(err)
		}
		r, err := obj.Normal.Open()
		if err != nil {
			t.Fatal(err)
		}
		defer func() { _ = r.Close() }()
		head := make([]byte, 3)
		if _, err := io.ReadFull(r, head); err != nil {
			t.Fatal(err)
		}
		djangotest.AssertEqual(t, string(head), "con")
		rest, err := io.ReadAll(r)
		if err != nil {
			t.Fatal(err)
		}
		djangotest.AssertEqual(t, string(rest), "tent")
		// Django's chunks(chunk_size=2) reads from the start again.
		if _, err := r.Seek(0, io.SeekStart); err != nil {
			t.Fatal(err)
		}
		var chunks []string
		for {
			chunk := make([]byte, 2)
			n, err := io.ReadFull(r, chunk)
			if n > 0 {
				chunks = append(chunks, string(chunk[:n]))
			}
			if err != nil {
				break
			}
		}
		djangotest.AssertEqual(t, chunks, []string{"co", "nt", "en", "t"})
	})
}

// Ported from Django: tests/file_storage/tests.py::FileFieldStorageTests.test_filefield_write
//
// Files can be written to. Go: FieldFile.Create stands for
// FieldFile.open("wb").
func TestFileFieldStorageFilefieldWrite(t *testing.T) {
	eachFS(t, func(t *testing.T, db *orm.DB) {
		ctx := context.Background()
		obj := &fsStorage{Normal: orm.FileUpload(files.NewSimpleUploadedFile("rewritten.txt", []byte("content"), ""))}
		if err := orm.Query[fsStorage](db).Create(ctx, obj); err != nil {
			t.Fatal(err)
		}
		w, err := obj.Normal.Create()
		if err != nil {
			t.Fatal(err)
		}
		if _, err := io.WriteString(w, "updated"); err != nil {
			t.Fatal(err)
		}
		if err := w.Close(); err != nil {
			t.Fatal(err)
		}
		got, err := orm.Query[fsStorage](db).Get(ctx, "pk", obj.ID)
		if err != nil {
			t.Fatal(err)
		}
		r, err := got.Normal.Open()
		if err != nil {
			t.Fatal(err)
		}
		content, err := io.ReadAll(r)
		if err != nil {
			t.Fatal(err)
		}
		djangotest.AssertEqual(t, string(content), "updated")
		if err := r.Close(); err != nil {
			t.Fatal(err)
		}
	})
}

// Ported from Django: tests/file_storage/tests.py::FileFieldStorageTests.test_filefield_reopen
func TestFileFieldStorageFilefieldReopen(t *testing.T) {
	eachFS(t, func(t *testing.T, db *orm.DB) {
		obj := &fsStorage{Normal: orm.FileUpload(files.NewSimpleUploadedFile("reopen.txt", []byte("content"), ""))}
		if err := orm.Query[fsStorage](db).Create(context.Background(), obj); err != nil {
			t.Fatal(err)
		}
		r, err := obj.Normal.Open()
		if err != nil {
			t.Fatal(err)
		}
		if err := r.Close(); err != nil {
			t.Fatal(err)
		}
		r, err = obj.Normal.Open()
		if err != nil {
			t.Fatal(err)
		}
		if _, err := r.Seek(0, io.SeekStart); err != nil {
			t.Fatal(err)
		}
		if err := r.Close(); err != nil {
			t.Fatal(err)
		}
	})
}

// Ported from Django: tests/file_storage/tests.py::FileFieldStorageTests.test_duplicate_filename
func TestFileFieldStorageDuplicateFilename(t *testing.T) {
	eachFS(t, func(t *testing.T, db *orm.DB) {
		// Multiple files with the same name get _(7 random chars) appended
		// to them.
		for _, tc := range []struct{ filename, extension string }{
			{"multiple_files", "txt"},
			{"multiple_files_many_extensions", "tar.gz"},
		} {
			t.Run(tc.filename, func(t *testing.T) {
				objs := []*fsStorage{{}, {}}
				for _, o := range objs {
					mustFSSave(t, db, o, &o.Normal, tc.filename+"."+tc.extension, "Content")
				}
				djangotest.AssertEqual(t, objs[0].Normal.Name, "tests/"+tc.filename+"."+tc.extension)
				assertMatch(t, objs[1].Normal.Name,
					"^tests/"+tc.filename+"_"+fsFileSuffix+regexp.QuoteMeta("."+tc.extension)+"$")
				for _, o := range objs {
					fsDelete(t, db, o)
				}
			})
		}
	})
}

// Ported from Django: tests/file_storage/tests.py::FileFieldStorageTests.test_file_truncation
func TestFileFieldStorageFileTruncation(t *testing.T) {
	eachFS(t, func(t *testing.T, db *orm.DB) {
		// Given the max_length is limited, when multiple files get uploaded
		// under the same name, then the filename gets truncated to
		// fit in _(7 random chars). When most of the max_length is taken by
		// dirname + extension and there are not enough characters in the
		// filename to truncate, an error is returned.
		objs := []*fsStorage{{}, {}}
		filename := "filename.ext"
		for _, o := range objs {
			mustFSSave(t, db, o, &o.LimitedLength, filename, "Same Content")
		}
		// Testing truncation.
		djangotest.AssertEqual(t, objs[0].LimitedLength.Name, "tests/"+filename)
		assertMatch(t, objs[1].LimitedLength.Name, `^tests/fi_`+fsFileSuffix+`\.ext$`)

		// Testing an error is returned when filename is too short to
		// truncate.
		filename = "short.longext"
		mustFSSave(t, db, objs[0], &objs[0].LimitedLength, filename, "Same Content")
		err := fsSave(db, objs[1], &objs[1].LimitedLength, filename, "Same Content")
		if !errors.Is(err, files.ErrSuspiciousFileOperation) ||
			!strings.Contains(err.Error(), "Storage can not find an available filename") {
			t.Errorf("second save of %s: %v, want a SuspiciousFileOperation", filename, err)
		}
		for _, o := range objs {
			fsDelete(t, db, o)
		}
	})
}

// Ported from Django: tests/file_storage/tests.py::FileFieldStorageTests.test_extended_length_storage
//
// Django asks the file system for its maximum name length; the port takes
// 255, the limit of the common file systems and Django's fallback.
func TestFileFieldStorageExtendedLengthStorage(t *testing.T) {
	eachFS(t, func(t *testing.T, db *orm.DB) {
		// Testing FileField with max_length > 255. Most systems have
		// filename length limitation of 255. Path takes extra chars.
		filename := strings.Repeat("a", 255-4) // 4 chars for extension.
		obj := &fsStorage{}
		mustFSSave(t, db, obj, &obj.ExtendedLength, filename+".txt", "Same Content")
		djangotest.AssertEqual(t, obj.ExtendedLength.Name, "tests/"+filename+".txt")
		djangotest.AssertEqual(t, fsRead(t, &obj.ExtendedLength), "Same Content")
	})
}

// Ported from Django: tests/file_storage/tests.py::FileFieldStorageTests.test_filefield_default
func TestFileFieldStorageFilefieldDefault(t *testing.T) {
	eachFS(t, func(t *testing.T, db *orm.DB) {
		ctx := context.Background()
		// Default values allow an object to access a single file.
		if _, err := fsTempStorage.Save("tests/default.txt", strings.NewReader("default content"), 0); err != nil {
			t.Fatal(err)
		}
		obj := &fsStorage{}
		if err := orm.Query[fsStorage](db).Create(ctx, obj); err != nil {
			t.Fatal(err)
		}
		djangotest.AssertEqual(t, obj.Default.Name, "tests/default.txt")
		djangotest.AssertEqual(t, fsRead(t, &obj.Default), "default content")

		// But it shouldn't be deleted, even if there are no more objects
		// using it. A Go struct gets its defaults from ApplyDefaults, where
		// Django's constructor sets them.
		fsDelete(t, db, obj)
		obj = &fsStorage{}
		m, _ := db.Registry().ModelOf(obj)
		if err := m.ApplyDefaults(ctx, obj); err != nil {
			t.Fatal(err)
		}
		def, err := m.File(obj, "Default")
		if err != nil {
			t.Fatal(err)
		}
		djangotest.AssertEqual(t, fsRead(t, def), "default content")
	})
}

// Ported from Django: tests/file_storage/tests.py::FileFieldStorageTests.test_filefield_db_default
//
// Go: the second half, which reads the file of the field of a new
// unsaved object, is not ported. The field of a Go struct holds its zero
// value until an insert returns the database default.
func TestFileFieldStorageFilefieldDBDefault(t *testing.T) {
	eachFS(t, func(t *testing.T, db *orm.DB) {
		ctx := context.Background()
		if _, err := fsTempStorage.Save("tests/db_default.txt", strings.NewReader("default content"), 0); err != nil {
			t.Fatal(err)
		}
		obj := &fsStorage{}
		if err := orm.Query[fsStorage](db).Create(ctx, obj); err != nil {
			t.Fatal(err)
		}
		m, _ := db.Registry().ModelOf(obj)
		ff, err := m.File(obj, "DBDefault")
		if err != nil {
			t.Fatal(err)
		}
		djangotest.AssertEqual(t, ff.Name, "tests/db_default.txt")
		djangotest.AssertEqual(t, fsRead(t, ff), "default content")

		// The file is not deleted, even if there are no more objects using
		// it.
		fsDelete(t, db, obj)
		exists, err := fsTempStorage.Exists("tests/db_default.txt")
		if err != nil {
			t.Fatal(err)
		}
		djangotest.AssertEqual(t, exists, true)
	})
}

// Ported from Django: tests/file_storage/tests.py::FileFieldStorageTests.test_empty_upload_to
func TestFileFieldStorageEmptyUploadTo(t *testing.T) {
	eachFS(t, func(t *testing.T, db *orm.DB) {
		// upload_to can be empty, meaning it does not use subdirectory.
		obj := &fsStorage{}
		mustFSSave(t, db, obj, &obj.Empty, "django_test.txt", "more content")
		djangotest.AssertEqual(t, obj.Empty.Name, "django_test.txt")
		djangotest.AssertEqual(t, fsRead(t, &obj.Empty), "more content")
	})
}

// Ported from Django: tests/file_storage/tests.py::FileFieldStorageTests.test_pathlib_upload_to
//
// A Go upload_to is a string or a function, which stand in for Django's
// Path("bar") and the function that returns a Path.
func TestFileFieldStoragePathlibUploadTo(t *testing.T) {
	eachFS(t, func(t *testing.T, db *orm.DB) {
		obj := &fsStorage{}
		mustFSSave(t, db, obj, &obj.PathlibCallable, "some_file1.txt", "some content")
		djangotest.AssertEqual(t, obj.PathlibCallable.Name, "bar/some_file1.txt")
		mustFSSave(t, db, obj, &obj.PathlibDirect, "some_file2.txt", "some content")
		djangotest.AssertEqual(t, obj.PathlibDirect.Name, "bar/some_file2.txt")
	})
}

// Ported from Django: tests/file_storage/tests.py::FileFieldStorageTests.test_random_upload_to
func TestFileFieldStorageRandomUploadTo(t *testing.T) {
	eachFS(t, func(t *testing.T, db *orm.DB) {
		// Verify the fix for #5655, making sure the directory is only
		// determined once.
		obj := &fsStorage{}
		mustFSSave(t, db, obj, &obj.Random, "random_file", "random content")
		djangotest.AssertEqual(t, strings.HasSuffix(obj.Random.Name, "/random_file"), true)
		djangotest.AssertEqual(t, fsRead(t, &obj.Random), "random content")
	})
}

// Ported from Django: tests/file_storage/tests.py::FileFieldStorageTests.test_custom_valid_name_callable_upload_to
//
// The ValidName of the storage is called when upload_to is a function.
func TestFileFieldStorageCustomValidNameCallableUploadTo(t *testing.T) {
	eachFS(t, func(t *testing.T, db *orm.DB) {
		obj := &fsStorage{}
		mustFSSave(t, db, obj, &obj.CustomValidName, "random_file", "random content")
		// fsCustomValidNameStorage.ValidName appends "_valid" to the name.
		djangotest.AssertEqual(t, strings.HasSuffix(obj.CustomValidName.Name, "/random_file_valid"), true)
	})
}

// No Go counterpart: tests/file_storage/tests.py::FileFieldStorageTests.test_filefield_pickling
// puts an object into the cache through pickle; Go has no pickling.

// Ported from Django: tests/file_storage/tests.py::FileFieldStorageTests.test_file_object
func TestFileFieldStorageFileObject(t *testing.T) {
	fsTempStorage.Location = t.TempDir()
	// Create sample file.
	if _, err := fsTempStorage.Save("tests/example.txt", strings.NewReader("some content"), 0); err != nil {
		t.Fatal(err)
	}
	// Load it as a Go file and save it using storage.
	path, err := fsTempStorage.Path("tests/example.txt")
	if err != nil {
		t.Fatal(err)
	}
	f, err := os.Open(path)
	if err != nil {
		t.Fatal(err)
	}
	_, err = fsTempStorage.Save("tests/file_obj", f, 0)
	_ = f.Close()
	if err != nil {
		t.Fatal(err)
	}
	assertStorageFile(t, fsTempStorage, "tests/file_obj", "some content")
}

// Ported from Django: tests/file_storage/tests.py::FileFieldStorageTests.test_stringio
func TestFileFieldStorageStringio(t *testing.T) {
	fsTempStorage.Location = t.TempDir()
	// Test passing a strings.Reader, Django's StringIO, as content to
	// save.
	if _, err := fsTempStorage.Save("tests/stringio", strings.NewReader("content"), 0); err != nil {
		t.Fatal(err)
	}
	assertStorageFile(t, fsTempStorage, "tests/stringio", "content")
}

// assertStorageFile asserts that the storage s has a file name with the
// content.
func assertStorageFile(t *testing.T, s files.Storage, name, content string) {
	t.Helper()
	ok, err := s.Exists(name)
	if err != nil {
		t.Fatal(err)
	}
	djangotest.AssertEqual(t, ok, true)
	r, err := s.Open(name)
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = r.Close() }()
	data, err := io.ReadAll(r)
	if err != nil {
		t.Fatal(err)
	}
	djangotest.AssertEqual(t, string(data), content)
}

// Ported from Django: tests/file_storage/tests.py::FileFieldStorageTests.test_create_file_field_from_another_file_field_in_memory_storage
func TestFileFieldStorageCreateFileFieldFromAnotherFileFieldInMemoryStorage(t *testing.T) {
	cfg := files.CurrentConfig()
	cfg.Storages = map[string]files.Storage{files.DefaultStorageAlias: &files.InMemoryStorage{}}
	t.Cleanup(files.Configure(cfg))
	eachFS(t, func(t *testing.T, db *orm.DB) {
		ctx := context.Background()
		obj := &fsStorage{StorageCallableDefault: orm.FileContent("file.txt", strings.NewReader("content"))}
		if err := orm.Query[fsStorage](db).Create(ctx, obj); err != nil {
			t.Fatal(err)
		}
		r, err := obj.StorageCallableDefault.Open()
		if err != nil {
			t.Fatal(err)
		}
		defer func() { _ = r.Close() }()
		newObj := &fsStorage{StorageCallableDefault: orm.FileContent(obj.StorageCallableDefault.Name, r)}
		if err := orm.Query[fsStorage](db).Create(ctx, newObj); err != nil {
			t.Fatal(err)
		}
		storage, err := files.Default()
		if err != nil {
			t.Fatal(err)
		}
		assertStorageFile(t, storage, newObj.StorageCallableDefault.Name, "content")
	})
}

// No Go counterpart: tests/file_storage/tests.py::FieldCallableFileStorageTests.test_callable_base_class_error_raises
// passes values that are no storage; the Go types reject them at compile
// time.

// fsPlain has a file field without a storage.
type fsPlain struct {
	ID   int64
	File orm.FieldFile
}

// Ported from Django: tests/file_storage/tests.py::FieldCallableFileStorageTests.test_file_field_storage_none_uses_default_storage
func TestFieldCallableFileStorageNoneUsesDefaultStorage(t *testing.T) {
	m, err := orm.NewRegistry().RegisterApp("file_storage", &fsPlain{})
	if err != nil {
		t.Fatal(err)
	}
	f, _ := m.FieldByName("File")
	got, err := f.FileStorage()
	if err != nil {
		t.Fatal(err)
	}
	want, err := files.Default()
	if err != nil {
		t.Fatal(err)
	}
	djangotest.AssertEqual(t, got == want, true)
}

// No Go counterpart: tests/file_storage/tests.py::FieldCallableFileStorageTests.test_callable_function_storage_file_field
// and tests/file_storage/tests.py::FieldCallableFileStorageTests.test_callable_class_storage_file_field pass a function or a class as
// storage; Meta.Storage takes the storage that a function returns.

// Ported from Django: tests/file_storage/tests.py::FieldCallableFileStorageTests.test_callable_storage_file_field_in_model
//
// The storage_callable_class part has no Go counterpart.
func TestFieldCallableFileStorageInModel(t *testing.T) {
	fsTempStorage.Location = t.TempDir()
	m, err := orm.NewRegistry().RegisterApp("file_storage", &fsStorage{})
	if err != nil {
		t.Fatal(err)
	}
	ff, err := m.File(&fsStorage{}, "StorageCallable")
	if err != nil {
		t.Fatal(err)
	}
	storage, err := ff.Storage()
	if err != nil {
		t.Fatal(err)
	}
	djangotest.AssertEqual(t, storage == files.Storage(fsTempStorage), true)
	djangotest.AssertEqual(t, storage.(*files.FileSystemStorage).Location, fsTempStorage.Location)
}

// No Go counterpart: tests/file_storage/tests.py::FieldCallableFileStorageTests.test_deconstruction
// and tests/file_storage/tests.py::FieldCallableFileStorageTests.test_deconstruction_storage_callable_default; the migrations of a file
// field carry no storage.
