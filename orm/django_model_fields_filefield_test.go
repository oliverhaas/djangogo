package orm_test

import (
	"context"
	"errors"
	"fmt"
	"io"
	"os"
	"strconv"
	"strings"
	"testing"
	"time"

	"github.com/oliverhaas/djangogo/djangotest"
	"github.com/oliverhaas/djangogo/files"
	"github.com/oliverhaas/djangogo/orm"
)

// ffStorage is Django's model_fields.models.temp_storage. The port keeps the
// files in memory instead of a temporary directory.
var ffStorage = &files.InMemoryStorage{}

// ffDocument is Django's model_fields.Document.
type ffDocument struct {
	orm.RelCache
	ID     int64
	Myfile orm.FieldFile `orm:"upload_to=unused;unique"`
}

// Meta stores the files of Myfile in ffStorage.
func (*ffDocument) Meta() orm.Meta {
	return orm.Meta{Storage: map[string]files.Storage{"Myfile": ffStorage}}
}

// ffDocumentWithTimestamp is Django's model_fields.DocumentWithTimestamp.
type ffDocumentWithTimestamp struct {
	ID        int64
	CreatedAt time.Time `orm:"auto_now_add"`
	Myfile    orm.FieldFile
}

// Meta stores the files of Myfile in ffStorage, in a directory named after
// the year of CreatedAt (Django's upload_to_with_date).
func (*ffDocumentWithTimestamp) Meta() orm.Meta {
	return orm.Meta{
		UploadTo: map[string]orm.UploadToFunc{
			"Myfile": func(instance any, filename string) (string, error) {
				d := instance.(*ffDocumentWithTimestamp)
				return fmt.Sprintf("%d/%s", d.CreatedAt.Year(), filename), nil
			},
		},
		Storage: map[string]files.Storage{"Myfile": ffStorage},
	}
}

// ffModels returns the models of the file field tests.
func ffModels() []any {
	return []any{&ffDocument{}, &ffDocumentWithTimestamp{}}
}

// ffMyfile returns the model ffDocument of a new registry and its field
// Myfile.
func ffMyfile(t *testing.T) (*orm.Model, *orm.Field) {
	t.Helper()
	m, err := orm.NewRegistry().RegisterApp("model_fields", &ffDocument{})
	if err != nil {
		t.Fatal(err)
	}
	f, ok := m.FieldByName("Myfile")
	if !ok {
		t.Fatal("ffDocument has no field Myfile")
	}
	return m, f
}

// Ported from Django: tests/model_fields/test_filefield.py::FileFieldTests.test_clearable
func TestFileFieldClearable(t *testing.T) {
	_, f := ffMyfile(t)
	d := &ffDocument{Myfile: orm.FieldFile{Name: "something.txt"}}
	djangotest.AssertEqual(t, d.Myfile.Name, "something.txt")
	if err := f.SaveFormData(d, false); err != nil {
		t.Fatal(err)
	}
	djangotest.AssertEqual(t, d.Myfile.Name, "")
}

// Ported from Django: tests/model_fields/test_filefield.py::FileFieldTests.test_unchanged
func TestFileFieldUnchanged(t *testing.T) {
	_, f := ffMyfile(t)
	d := &ffDocument{Myfile: orm.FieldFile{Name: "something.txt"}}
	djangotest.AssertEqual(t, d.Myfile.Name, "something.txt")
	if err := f.SaveFormData(d, nil); err != nil {
		t.Fatal(err)
	}
	djangotest.AssertEqual(t, d.Myfile.Name, "something.txt")
}

// Ported from Django: tests/model_fields/test_filefield.py::FileFieldTests.test_changed
func TestFileFieldChanged(t *testing.T) {
	_, f := ffMyfile(t)
	d := &ffDocument{Myfile: orm.FieldFile{Name: "something.txt"}}
	djangotest.AssertEqual(t, d.Myfile.Name, "something.txt")
	if err := f.SaveFormData(d, "else.txt"); err != nil {
		t.Fatal(err)
	}
	djangotest.AssertEqual(t, d.Myfile.Name, "else.txt")
}

// Ported from Django: tests/model_fields/test_filefield.py::FileFieldTests.test_delete_when_file_unset
func TestFileFieldDeleteWhenFileUnset(t *testing.T) {
	m, _ := ffMyfile(t)
	d := &ffDocument{}
	ff, err := m.File(d, "myfile")
	if err != nil {
		t.Fatal(err)
	}
	if err := ff.Delete(); err != nil {
		t.Errorf("Delete: %v", err)
	}
}

// Django checks that the file refers to the refreshed instance; a Go
// FieldFile refers to its field, so the port checks that the refreshed file
// is bound to the field of the model.
//
// Ported from Django: tests/model_fields/test_filefield.py::FileFieldTests.test_refresh_from_db
func TestFileFieldRefreshFromDB(t *testing.T) {
	djangotest.EachDB(t, ffModels(), func(t *testing.T, db *orm.DB) {
		d := create(t, db, &ffDocument{Myfile: orm.FieldFile{Name: "something.txt"}})
		d.Myfile = orm.FieldFile{}
		if err := orm.Query[ffDocument](db).RefreshFromDB(context.Background(), d); err != nil {
			t.Fatal(err)
		}
		m, _ := db.Registry().ModelOf(d)
		f, _ := m.FieldByName("Myfile")
		djangotest.AssertEqual(t, d.Myfile.Name, "something.txt")
		if d.Myfile.Field() != f {
			t.Errorf("Field() = %v, want the field Myfile of the model", d.Myfile.Field())
		}
	})
}

// Ported from Django: tests/model_fields/test_filefield.py::FileFieldTests.test_save_without_name
func TestFileFieldSaveWithoutName(t *testing.T) {
	djangotest.EachDB(t, ffModels(), func(t *testing.T, db *orm.DB) {
		tmp, err := os.CreateTemp(t.TempDir(), "*.txt")
		if err != nil {
			t.Fatal(err)
		}
		defer func() { _ = tmp.Close() }()
		document := create(t, db, &ffDocument{Myfile: orm.FieldFile{Name: "something.txt"}})
		document.Myfile = orm.FileContent("", tmp)
		err = orm.Query[ffDocument](db).Save(context.Background(), document)
		if !errors.Is(err, files.ErrSuspiciousFileOperation) {
			t.Errorf("Save: %v, want a suspicious file operation", err)
		}
		assertErrorContains(t, err, fmt.Sprintf("Detected path traversal attempt in '%s'", tmp.Name()))
	})
}

// No Go counterpart: Django also checks the note "Pass a 'name' argument to
// ContentFile." of the error; Go errors carry no notes.
//
// Ported from Django: tests/model_fields/test_filefield.py::FileFieldTests.test_save_content_file_without_name
func TestFileFieldSaveContentFileWithoutName(t *testing.T) {
	djangotest.EachDB(t, ffModels(), func(t *testing.T, db *orm.DB) {
		d := &ffDocument{Myfile: orm.FileContent("", files.NewContentFile(nil, ""))}
		err := orm.Query[ffDocument](db).Save(context.Background(), d)
		assertFieldError(t, err, "file for myfile must have the name attribute specified to be saved.")
	})
}

// Django reads the attribute file of the cleared FieldFile; the port opens
// it.
//
// Ported from Django: tests/model_fields/test_filefield.py::FileFieldTests.test_delete_content_file
func TestFileFieldDeleteContentFile(t *testing.T) {
	djangotest.EachDB(t, ffModels(), func(t *testing.T, db *orm.DB) {
		file := files.NewContentFile(nil, "foo")
		d := create(t, db, &ffDocument{Myfile: orm.FileContent("", file)})
		if err := d.Myfile.Delete(); err != nil {
			t.Fatal(err)
		}
		djangotest.AssertEqual(t, d.Myfile.Name, "")
		_, err := d.Myfile.Open()
		assertErrorContains(t, err, "The 'myfile' attribute has no file associated with it.")
	})
}

// Django loads the deferred field on access; Go loads it with
// RefreshFromDB.
//
// Ported from Django: tests/model_fields/test_filefield.py::FileFieldTests.test_defer
func TestFileFieldDefer(t *testing.T) {
	djangotest.EachDB(t, ffModels(), func(t *testing.T, db *orm.DB) {
		create(t, db, &ffDocument{Myfile: orm.FieldFile{Name: "something.txt"}})
		docs := mustAll(t, orm.Query[ffDocument](db).Defer("myfile"))
		djangotest.AssertEqual(t, orm.DeferredFields(docs[0]), []string{"myfile"})
		if err := orm.Query[ffDocument](db).RefreshFromDB(context.Background(), &docs[0], "myfile"); err != nil {
			t.Fatal(err)
		}
		djangotest.AssertEqual(t, docs[0].Myfile.Name, "something.txt")
	})
}

// Ported from Django: tests/model_fields/test_filefield.py::FileFieldTests.test_unique_when_same_filename
func TestFileFieldUniqueWhenSameFilename(t *testing.T) {
	djangotest.EachDB(t, ffModels(), func(t *testing.T, db *orm.DB) {
		create(t, db, &ffDocument{Myfile: orm.FieldFile{Name: "something.txt"}})
		err := orm.Query[ffDocument](db).Create(context.Background(), &ffDocument{Myfile: orm.FieldFile{Name: "something.txt"}})
		if !errors.Is(err, orm.ErrIntegrity) {
			t.Errorf("Create: %v, want an integrity error", err)
		}
	})
}

// ffStorage keeps its files in memory, so it removes the temporary file
// where Django's temp_storage moves it.
//
// Ported from Django: tests/model_fields/test_filefield.py::FileFieldTests.test_move_temporary_file
func TestFileFieldMoveTemporaryFile(t *testing.T) {
	djangotest.EachDB(t, ffModels(), func(t *testing.T, db *orm.DB) {
		tmpFile, err := files.NewTemporaryUploadedFile("something.txt", nil, "text/plain")
		if err != nil {
			t.Fatal(err)
		}
		defer func() { _ = tmpFile.Close() }()
		tmpFilePath := tmpFile.TemporaryFilePath()
		create(t, db, &ffDocument{Myfile: orm.FileUpload(tmpFile)})
		if _, err := os.Stat(tmpFilePath); !errors.Is(err, os.ErrNotExist) {
			t.Errorf("Temporary file still exists: %v", err)
		}
	})
}

// Django checks that open returns the FieldFile, for use as a context
// manager; Go's Open returns a reader of the stored file, so the port reads
// the content back.
//
// Ported from Django: tests/model_fields/test_filefield.py::FileFieldTests.test_open_returns_self
func TestFileFieldOpenReturnsSelf(t *testing.T) {
	djangotest.EachDB(t, ffModels(), func(t *testing.T, db *orm.DB) {
		d := create(t, db, &ffDocument{Myfile: orm.FileContent("bla", strings.NewReader("content"))})
		r, err := d.Myfile.Open()
		if err != nil {
			t.Fatal(err)
		}
		defer func() { _ = r.Close() }()
		content, err := io.ReadAll(r)
		if err != nil {
			t.Fatal(err)
		}
		djangotest.AssertEqual(t, string(content), "content")
	})
}

// Go: Django sets MEDIA_ROOT to a pathlib.Path; Go settings hold strings,
// and the files of the Document stay in the storage of its field. The name
// is checked by its prefix, as the storage is shared by the tests and the
// unique name can get a suffix.
//
// Ported from Django: tests/model_fields/test_filefield.py::FileFieldTests.test_media_root_pathlib
func TestFileFieldMediaRootPathlib(t *testing.T) {
	djangotest.EachDB(t, ffModels(), func(t *testing.T, db *orm.DB) {
		upload, err := files.NewTemporaryUploadedFile("foo.txt", nil, "text/plain")
		if err != nil {
			t.Fatal(err)
		}
		defer func() { _ = upload.Close() }()
		document := create(t, db, &ffDocument{Myfile: orm.FileUpload(upload)})
		storage, err := document.Myfile.Storage()
		if err != nil {
			t.Fatal(err)
		}
		if !strings.HasPrefix(document.Myfile.Name, "unused/foo") {
			t.Errorf("Name = %q, want it in unused", document.Myfile.Name)
		}
		exists, err := storage.Exists(document.Myfile.Name)
		if err != nil {
			t.Fatal(err)
		}
		djangotest.AssertEqual(t, exists, true)
	})
}

// No Go counterpart: tests/model_fields/test_filefield.py::FileFieldTests.test_pickle
// pickles a model instance and its FieldFile.

// ffAbstractMyDocument is the abstract AbstractMyDocument of Django's
// test_abstract_filefield_model.
type ffAbstractMyDocument struct {
	Myfile orm.FieldFile `orm:"upload_to=unused"`
}

// Meta makes ffAbstractMyDocument abstract.
func (ffAbstractMyDocument) Meta() orm.Meta { return orm.Meta{Abstract: true} }

// ffMyDocument is MyDocument of Django's test_abstract_filefield_model.
type ffMyDocument struct {
	ID int64
	ffAbstractMyDocument
}

// Django checks the model of the field of the file; a Go field has no
// model, so the port checks that the file is bound to the field of the
// concrete model.
//
// Ported from Django: tests/model_fields/test_filefield.py::FileFieldTests.test_abstract_filefield_model
func TestFileFieldAbstractFilefieldModel(t *testing.T) {
	m, err := orm.NewRegistry().RegisterApp("model_fields", &ffMyDocument{})
	if err != nil {
		t.Fatal(err)
	}
	document := &ffMyDocument{ffAbstractMyDocument: ffAbstractMyDocument{Myfile: orm.FieldFile{Name: "test_file.py"}}}
	ff, err := m.File(document, "myfile")
	if err != nil {
		t.Fatal(err)
	}
	f, _ := m.FieldByName("Myfile")
	if ff.Field() != f {
		t.Errorf("Field() = %v, want the field Myfile of ffMyDocument", ff.Field())
	}
}

// Ported from Django: tests/model_fields/test_filefield.py::FileFieldTests.test_upload_to_callable_sees_auto_now_add_field_value
func TestFileFieldUploadToCallableSeesAutoNowAddFieldValue(t *testing.T) {
	djangotest.EachDB(t, ffModels(), func(t *testing.T, db *orm.DB) {
		d := &ffDocumentWithTimestamp{Myfile: orm.FileContent("foo", strings.NewReader("content"))}
		if err := orm.Query[ffDocumentWithTimestamp](db).Save(context.Background(), d); err != nil {
			t.Fatal(err)
		}
		if d.CreatedAt.IsZero() {
			t.Error("CreatedAt is not set")
		}
		if !strings.HasPrefix(d.Myfile.Name, strconv.Itoa(d.CreatedAt.Year())+"/foo") {
			t.Errorf("Name = %q, want it in the directory %d", d.Myfile.Name, d.CreatedAt.Year())
		}
	})
}
