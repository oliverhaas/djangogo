package orm_test

import (
	"context"
	"strings"
	"testing"

	"github.com/oliverhaas/djangogo/djangotest"
	"github.com/oliverhaas/djangogo/orm"
	"github.com/oliverhaas/djangogo/orm/backends/postgres"
	"github.com/oliverhaas/djangogo/orm/backends/sqlite"
)

// fsCustomTyped holds a field of Django's CustomTypedField in
// tests/field_subclassing/fields.py, a text field whose db_type is
// "custom_field".
type fsCustomTyped struct {
	ID    int64
	Field string `orm:"type=text;db_type=custom_field"`
}

// fsCoded has a primary key of its own column type.
type fsCoded struct {
	Code string `orm:"pk;max_length=7;db_type=varchar(7)"`
}

// fsCodeRef refers to fsCoded.
type fsCodeRef struct {
	ID    int64
	Coded orm.FK[fsCoded] `orm:"on_delete=cascade"`
}

// Ported from Django: tests/field_subclassing/tests.py::TestDbType.test_db_parameters_respects_db_type
//
// Go: the tag db_type= is the db_type of CustomTypedField, and the column
// definition of each dialect starts with it.
func TestFieldSubclassingDBParametersRespectsDBType(t *testing.T) {
	reg := djangotest.NewRegistry(t, djangotest.App("field_subclassing", &fsCustomTyped{}))
	m, _ := reg.ModelOf(&fsCustomTyped{})
	f, _ := m.FieldByAttr("field")
	djangotest.AssertEqual(t, strings.Fields(sqlite.New().ColumnType(f))[0], "custom_field")
	djangotest.AssertEqual(t, strings.Fields(postgres.New().ColumnType(f))[0], "custom_field")
}

// No Go counterpart: tests/field_subclassing/tests.py::DescriptorClassTest.test_descriptor_class counts the calls of descriptor_class, a Python attribute descriptor.

// Go: a field with the tag db_type= stores and reads its values as values
// of its kind, and a foreign key to it takes its type, as the rel_db_type of
// a Django field subclass.
func TestFieldSubclassingDBTypeRoundTrip(t *testing.T) {
	models := []any{djangotest.App("field_subclassing", &fsCoded{}, &fsCodeRef{})}
	djangotest.EachDB(t, models, func(t *testing.T, db *orm.DB) {
		ctx := context.Background()
		m, _ := db.Registry().ModelOf(&fsCodeRef{})
		f, _ := m.FieldByAttr("coded")
		djangotest.AssertEqual(t, f.DBType, "varchar(7)")

		if err := orm.Query[fsCoded](db).Create(ctx, &fsCoded{Code: "abc1234"}); err != nil {
			t.Fatal(err)
		}
		ref := &fsCodeRef{}
		ref.Coded.SetKey("abc1234")
		if err := orm.Query[fsCodeRef](db).Create(ctx, ref); err != nil {
			t.Fatal(err)
		}
		got, err := orm.Query[fsCodeRef](db).SelectRelated("coded").Get(ctx, "id", ref.ID)
		if err != nil {
			t.Fatal(err)
		}
		coded, _ := got.Coded.Object()
		djangotest.AssertEqual(t, coded.Code, "abc1234")
	})
}
