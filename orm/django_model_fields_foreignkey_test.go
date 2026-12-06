package orm_test

import (
	"context"
	"testing"

	"github.com/oliverhaas/djangogo/djangotest"
	"github.com/oliverhaas/djangogo/orm"
)

// fkfFoo is Django's Foo in tests/model_fields/models.py.
type fkfFoo struct {
	ID int64
	A  string      `orm:"max_length=10"`
	D  orm.Decimal `orm:"max_digits=5;decimal_places=3"`
}

// fkfBar is Django's Bar, whose foreign key defaults to the result of
// get_foo.
type fkfBar struct {
	orm.RelCache
	ID int64
	B  string         `orm:"max_length=10"`
	A  orm.FK[fkfFoo] `orm:"on_delete=cascade;related_name=bars"`
}

// fkfDB is the database that fkfGetFoo reads, set by each test that creates
// an fkfBar.
var fkfDB *orm.DB

// fkfGetFoo is Django's get_foo: the primary key of the Foo with id 1.
func fkfGetFoo(ctx context.Context) (any, error) {
	foo, err := orm.Query[fkfFoo](fkfDB).Get(ctx, "id", 1)
	if err != nil {
		return nil, err
	}
	return foo.ID, nil
}

// Meta gives fkfBar.A the default of fkfGetFoo.
func (fkfBar) Meta() orm.Meta {
	return orm.Meta{DefaultFunc: map[string]orm.ValueFunc{"a": fkfGetFoo}}
}

// fkfPrimaryKeyCharModel is Django's PrimaryKeyCharModel.
type fkfPrimaryKeyCharModel struct {
	String string `orm:"pk;max_length=10"`
}

// fkfFkToChar is Django's FkToChar: model with FK to a model with a
// CharField primary key, #19299.
type fkfFkToChar struct {
	ID  int64
	Out orm.FK[fkfPrimaryKeyCharModel] `orm:"on_delete=cascade"`
}

// fkfModels returns the models of ForeignKeyTests.
func fkfModels() []any {
	return []any{djangotest.App("model_fields", &fkfFoo{}, &fkfBar{}, &fkfPrimaryKeyCharModel{}, &fkfFkToChar{})}
}

// Ported from Django: tests/model_fields/test_foreignkey.py::ForeignKeyTests.test_callable_default
func TestForeignKeyCallableDefault(t *testing.T) {
	djangotest.EachDB(t, fkfModels(), func(t *testing.T, db *orm.DB) {
		fkfDB = db
		a := create(t, db, &fkfFoo{ID: 1, A: "abc", D: orm.MustDecimal("12.34")})
		b := create(t, db, &fkfBar{B: "bcd"})
		djangotest.AssertEqual(t, b.A.PK(), a.ID)
	})
}

// Ported from Django: tests/model_fields/test_foreignkey.py::ForeignKeyTests.test_empty_string_fk
//
// Empty strings foreign key values don't get converted to None (#19299).
func TestForeignKeyEmptyStringFK(t *testing.T) {
	djangotest.EachDB(t, fkfModels(), func(t *testing.T, db *orm.DB) {
		ctx := context.Background()
		charModelEmpty := create(t, db, &fkfPrimaryKeyCharModel{String: ""})
		fkModelEmpty := &fkfFkToChar{}
		fkModelEmpty.Out.SetObject(charModelEmpty, charModelEmpty.String)
		create(t, db, fkModelEmpty)
		got, err := orm.Query[fkfFkToChar](db).SelectRelated("out").Get(ctx, "id", fkModelEmpty.ID)
		if err != nil {
			t.Fatal(err)
		}
		out, ok := got.Out.Object()
		if !ok || out == nil {
			t.Fatal("the select_related object is not loaded")
		}
		djangotest.AssertEqual(t, *out, *charModelEmpty)
		// Go: the key of a row read without the object is "" too.
		got, err = orm.Query[fkfFkToChar](db).Get(ctx, "id", fkModelEmpty.ID)
		if err != nil {
			t.Fatal(err)
		}
		djangotest.AssertEqual(t, got.Out.Key(), any(""))
		fetched, err := got.Out.Fetch(ctx, db)
		if err != nil {
			t.Fatal(err)
		}
		djangotest.AssertEqual(t, *fetched, *charModelEmpty)
	})
}

// No Go counterpart: tests/model_fields/test_foreignkey.py::ForeignKeyTests.test_related_name_converted_to_text
// checks that a lazy translation string becomes a str; a related_name tag
// is a string.

// No Go counterpart: tests/model_fields/test_foreignkey.py::ForeignKeyTests.test_abstract_model_pending_operations
// and tests/model_fields/test_foreignkey.py::ForeignKeyTests.test_abstract_model_app_relative_foreign_key resolve a relation named
// by a string on an abstract model. An orm.FK[T] names its target by its Go
// type, and an abstract model is an embedded struct that registers nothing.

// Ported from Django: tests/model_fields/test_foreignkey.py::ForeignKeyTests.test_to_python
func TestForeignKeyToPython(t *testing.T) {
	type Foo struct {
		ID int64
	}
	type Bar struct {
		ID int64
		Fk orm.FK[Foo] `orm:"on_delete=cascade"`
	}
	reg := djangotest.NewRegistry(t, djangotest.App("model_fields", &Foo{}, &Bar{}))
	m, _ := reg.ModelOf(&Bar{})
	f, _ := m.FieldByName("Fk")
	got, err := f.ToPython("1")
	djangotest.AssertEqual(t, err, nil)
	djangotest.AssertEqual(t, got, any(int64(1)))
}

// fkfChainFoo, fkfChainBar and fkfChainBaz are the models of
// test_fk_to_fk_get_col_output_field: Baz's primary key is a foreign key to
// Bar, whose primary key is a foreign key to Foo.
type fkfChainFoo struct {
	ID int64
}

// fkfChainBar is Bar of test_fk_to_fk_get_col_output_field.
type fkfChainBar struct {
	Foo orm.FK[fkfChainFoo] `orm:"pk;on_delete=cascade"`
}

// fkfChainBaz is Baz of test_fk_to_fk_get_col_output_field.
type fkfChainBaz struct {
	Bar orm.FK[fkfChainBar] `orm:"pk;on_delete=cascade"`
}

// Ported from Django: tests/model_fields/test_foreignkey.py::ForeignKeyTests.test_fk_to_fk_get_col_output_field
//
// Go: the column of Baz.bar has no Go counterpart; the test reads it back as
// the value of Foo's primary key.
func TestForeignKeyFKToFKGetColOutputField(t *testing.T) {
	models := []any{djangotest.App("model_fields", &fkfChainFoo{}, &fkfChainBar{}, &fkfChainBaz{})}
	djangotest.EachDB(t, models, func(t *testing.T, db *orm.DB) {
		foo := create(t, db, &fkfChainFoo{})
		bar := create(t, db, &fkfChainBar{Foo: fkOf(foo)})
		create(t, db, &fkfChainBaz{Bar: fkOf(bar)})
		rows, err := orm.Query[fkfChainBaz](db).ValuesList("bar").All(context.Background())
		if err != nil {
			t.Fatalf("ValuesList: %v", err)
		}
		djangotest.AssertEqual(t, rows, [][]any{{foo.ID}})
	})
}

// fkfRecursiveFoo and fkfRecursiveBar are the models of
// test_recursive_fks_get_col, whose primary keys are foreign keys to each
// other.
type fkfRecursiveFoo struct {
	Bar orm.FK[fkfRecursiveBar] `orm:"pk;on_delete=cascade"`
}

// fkfRecursiveBar is Bar of test_recursive_fks_get_col.
type fkfRecursiveBar struct {
	Foo orm.FK[fkfRecursiveFoo] `orm:"pk;on_delete=cascade"`
}

// fkfRegister registers models in the app model_fields of a new registry,
// resolves their relations and returns the first error.
func fkfRegister(models ...any) error {
	reg := orm.NewRegistry()
	for _, m := range models {
		if _, err := reg.RegisterApp("model_fields", m); err != nil {
			return err
		}
	}
	return reg.Resolve()
}

// Ported from Django: tests/model_fields/test_foreignkey.py::ForeignKeyTests.test_recursive_fks_get_col
//
// Go: the registration fails, where Django fails when it resolves the column.
func TestForeignKeyRecursiveFKsGetCol(t *testing.T) {
	err := fkfRegister(&fkfRecursiveFoo{}, &fkfRecursiveBar{})
	assertErrorContains(t, err, "Cannot resolve output_field")
}

// Ported from Django: tests/model_fields/test_foreignkey.py::ForeignKeyTests.test_non_local_to_field
//
// Go: the registration fails, where Django fails when it resolves the
// related fields.
func TestForeignKeyNonLocalToField(t *testing.T) {
	type Parent struct {
		ID  int64
		Key int64 `orm:"unique"`
	}
	type Child struct {
		Parent
	}
	type Related struct {
		ID    int64
		Child orm.FK[Child] `orm:"on_delete=cascade;to_field=key"`
	}
	err := fkfRegister(&Parent{}, &Child{}, &Related{})
	assertErrorContains(t, err, "'model_fields.Related.child' refers to field 'key' which is not local to model 'model_fields.Child'.")
}

// No Go counterpart: tests/model_fields/test_foreignkey.py::ForeignKeyTests.test_invalid_to_parameter
// passes 1 as the target of a ForeignKey; the target of an orm.FK[T] is a
// type parameter, which the compiler checks.

// No Go counterpart: tests/model_fields/test_foreignkey.py::ForeignKeyTests.test_manager_class_getitem
// checks ForeignKey["Foo"] for type hints.
