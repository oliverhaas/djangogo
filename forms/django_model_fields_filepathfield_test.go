package forms_test

import (
	"strings"
	"testing"

	"github.com/oliverhaas/djangogo/djangotest"
	"github.com/oliverhaas/djangogo/forms"
	"github.com/oliverhaas/djangogo/orm"
)

// fpTestDir is the directory of the file path fields of the tests, where
// Django's tests use the directory of the test module.
const fpTestDir = "testdata/filepathfield_test_dir"

// fpPathModel has a file path field with a path, the FilePathField(path=path)
// of Django's test_path.
type fpPathModel struct {
	ID    int64
	Field string `orm:"type=filepath;path=testdata/filepathfield_test_dir"`
}

// fpCallablePathModel has a file path field whose path a function of
// Meta.Path gives, the FilePathField(path=generate_path) of Django's
// test_callable_path.
type fpCallablePathModel struct {
	ID    int64
	Field string `orm:"type=filepath"`
}

// Meta gives the path of Field.
func (*fpCallablePathModel) Meta() orm.Meta {
	return orm.Meta{Path: map[string]func() string{
		"Field": func() string { return fpTestDir },
	}}
}

// fpFormField returns the form field of the model field name of the model
// of obj, from a model form of the field.
func fpFormField(t *testing.T, obj any, name string) (*orm.Field, *forms.FilePathField) {
	t.Helper()
	m, err := orm.NewRegistry().RegisterApp("model_fields", obj)
	if err != nil {
		t.Fatal(err)
	}
	mf, ok := m.FieldByName(name)
	if !ok {
		t.Fatalf("no field %s", name)
	}
	form := forms.FromModel(m, forms.WithFields(mf.Attr))
	if err := form.Err(); err != nil {
		t.Fatal(err)
	}
	def, _ := form.FieldDef(mf.Attr)
	ff, ok := def.(*forms.FilePathField)
	if !ok {
		t.Fatalf("%s is %T, want a *forms.FilePathField", mf.Attr, def)
	}
	return mf, ff
}

// Ported from Django: tests/model_fields/test_filepathfield.py::FilePathFieldTests.test_path
func TestModelFilePathFieldPath(t *testing.T) {
	field, formField := fpFormField(t, &fpPathModel{}, "Field")
	djangotest.AssertEqual(t, field.Path, fpTestDir)
	djangotest.AssertEqual(t, formField.Path, fpTestDir)
}

// Ported from Django: tests/model_fields/test_filepathfield.py::FilePathFieldTests.test_callable_path
func TestModelFilePathFieldCallablePath(t *testing.T) {
	field, formField := fpFormField(t, &fpCallablePathModel{}, "Field")
	djangotest.AssertEqual(t, field.PathFunc(), fpTestDir)
	djangotest.AssertEqual(t, formField.Path, fpTestDir)
}

// FilePathModel is Django's model_forms.FilePathModel. Django offers the
// files of the directory of models.py that match "models.py"; the port
// offers the README of the test directory.
type FilePathModel struct {
	ID   int64
	Path string `orm:"type=filepath;path=testdata/filepathfield_test_dir;match=README;blank"`
}

// Ported from Django: tests/model_forms/tests.py::FileAndImageFieldTests.test_file_path_field_blank
func TestModelFormFilePathFieldBlank(t *testing.T) {
	_, formField := fpFormField(t, &FilePathModel{}, "Path")
	labels := make([]string, 0, len(formField.Choices))
	for _, c := range formField.Choices {
		labels = append(labels, c.Label)
	}
	djangotest.AssertEqual(t, labels, []string{"---------", "README"})
}

// fpOptionsModel has a file path field with all options.
type fpOptionsModel struct {
	ID    int64
	Field string `orm:"type=filepath;path=testdata/filepathfield_test_dir;match=^[a-z][.]py$;recursive;allow_files=false;allow_folders"`
}

// No Django test exists: the options of a model FilePathField reach its
// form field, as Django's FilePathField.formfield passes them.
func TestModelFilePathFieldFormfieldOptions(t *testing.T) {
	_, formField := fpFormField(t, &fpOptionsModel{}, "Field")
	djangotest.AssertEqual(t, formField.Match.String(), `^[a-z][.]py$`)
	djangotest.AssertEqual(t, formField.Recursive, true)
	djangotest.AssertEqual(t, formField.AllowFiles, false)
	djangotest.AssertEqual(t, formField.AllowFolders, true)
}

// fpMissingDirModel has a file path field whose directory does not exist.
type fpMissingDirModel struct {
	ID    int64
	Field string `orm:"type=filepath;path=testdata/no_such_dir"`
}

// No Django test exists: a model form of a file path field whose directory
// cannot be read fails, where Django's form class raises the OSError.
func TestModelFilePathFieldMissingDirectory(t *testing.T) {
	m, err := orm.NewRegistry().RegisterApp("model_fields", &fpMissingDirModel{})
	if err != nil {
		t.Fatal(err)
	}
	form := forms.FromModel(m)
	if err := form.Err(); err == nil || !strings.Contains(err.Error(), "no_such_dir") {
		t.Errorf("Err() = %v, want the error of reading the directory", err)
	}
}
