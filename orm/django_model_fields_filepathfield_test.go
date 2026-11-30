package orm_test

import (
	"strings"
	"testing"

	"github.com/oliverhaas/djangogo/djangotest"
	"github.com/oliverhaas/djangogo/orm"
)

// The ports of tests/model_fields/test_filepathfield.py are in package
// forms, which builds the form field of a model field.

// fpDefaults is a file path field without options.
type fpDefaults struct {
	ID    int64
	Field string `orm:"type=filepath"`
}

// No Django test exists: the defaults of Django's FilePathField, a
// max_length of 100 that offers files.
func TestFilePathFieldDefaults(t *testing.T) {
	m, err := orm.NewRegistry().RegisterApp("model_fields", &fpDefaults{})
	if err != nil {
		t.Fatal(err)
	}
	f, _ := m.FieldByName("Field")
	djangotest.AssertEqual(t, f.Kind, orm.KindFilePath)
	djangotest.AssertEqual(t, f.MaxLength, 100)
	djangotest.AssertEqual(t, f.AllowFiles, true)
	djangotest.AssertEqual(t, f.AllowFolders, false)
	djangotest.AssertEqual(t, f.InternalType(), "FilePathField")
}

// fpWrongMetaPath names a field that is no file path field in Meta.Path.
type fpWrongMetaPath struct {
	ID    int64
	Field string
}

// Meta gives a path to Field.
func (*fpWrongMetaPath) Meta() orm.Meta {
	return orm.Meta{Path: map[string]func() string{"Field": func() string { return "/tmp" }}}
}

// No Django test exists: Go reports the options of a file path field on
// another field and a match that is no regular expression at
// registration.
func TestFilePathFieldOptionErrors(t *testing.T) {
	type pathOnChar struct {
		ID    int64
		Field string `orm:"path=/tmp"`
	}
	type badMatch struct {
		ID    int64
		Field string `orm:"type=filepath;match=("`
	}
	type filepathOnInt struct {
		ID    int64
		Field int `orm:"type=filepath"`
	}
	for _, tc := range []struct {
		obj  any
		want string
	}{
		{&pathOnChar{}, "path is only valid for file path fields"},
		{&badMatch{}, `invalid match "("`},
		{&filepathOnInt{}, "type=filepath is only valid for string fields"},
		{&fpWrongMetaPath{}, `Meta.Path names field "Field", which is not a file path field`},
	} {
		_, err := orm.NewRegistry().RegisterApp("model_fields", tc.obj)
		if err == nil || !strings.Contains(err.Error(), tc.want) {
			t.Errorf("RegisterApp(%T): %v, want an error with %q", tc.obj, err, tc.want)
		}
	}
}
