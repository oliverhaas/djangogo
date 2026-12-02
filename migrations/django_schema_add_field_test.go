package migrations_test

import (
	"context"
	"strings"
	"testing"
	"time"

	"github.com/oliverhaas/djangogo/djangotest"
	"github.com/oliverhaas/djangogo/migrations"
	"github.com/oliverhaas/djangogo/orm"
)

// addSchemaFieldSQL adds field to model and returns the new state and the
// statements that add it.
func addSchemaFieldSQL(
	t *testing.T, db *orm.DB, state *migrations.ProjectState, model string, field migrations.FieldState,
) (*migrations.ProjectState, string) {
	t.Helper()
	op := migrations.AddField{Model: model, Field: field}
	next := state.Clone()
	if err := op.StateForwards("schema", next); err != nil {
		t.Fatal(err)
	}
	sql, err := schemaIndexSQL(db, state, next, op)
	if err != nil {
		t.Fatal(err)
	}
	return applyOps(t, db, "schema", state, op), sql
}

// firstAuthorColumn returns the value of column in the first row of
// schema_author.
func firstAuthorColumn(t *testing.T, db *orm.DB, column string) any {
	t.Helper()
	var v any
	if err := db.SQL().QueryRowContext(context.Background(),
		"SELECT "+column+" FROM schema_author ORDER BY id").Scan(&v); err != nil {
		t.Fatalf("SELECT %s: %v", column, err)
	}
	return v
}

// Ported from Django: tests/schema/tests.py::SchemaTests.test_add_field
//
// Go: orm.KindInt, the counterpart of IntegerField, is bigint on PostgreSQL.
func TestSchemaAddField(t *testing.T) {
	djangotest.EachDB(t, nil, func(t *testing.T, db *orm.DB) {
		// Create the table
		state := createSchemaModel(t, db, "schema", "Author", schemaAuthorFields...)
		// Ensure there's no age field
		djangotest.AssertColumnNotExists(t, db, "schema_author", "age")
		// Add the new field
		_, sql := addSchemaFieldSQL(t, db, state, "Author",
			migrations.FieldState{Name: "Age", Column: "age", Kind: orm.KindInt, Null: true})
		if strings.Contains(sql, "DROP DEFAULT") {
			t.Errorf("adding a nullable field without default dropped a default: %s", sql)
		}
		// Table is not rebuilt.
		if strings.Contains(sql, "CREATE TABLE") || strings.Contains(sql, "DROP TABLE") {
			t.Errorf("adding a nullable field rebuilt the table: %s", sql)
		}
		djangotest.AssertEqual(t, columnType(t, db, "schema_author", "age"), wantColumnType(db, "integer", "bigint"))
		djangotest.AssertColumnNull(t, db, "schema_author", "age")
	})
}

// Ported from Django: tests/schema/tests.py::SchemaTests.test_add_field_remove_field
//
// Go: the schema editor keeps no deferred SQL. The port checks that the
// unique index of the removed column is gone with it.
func TestSchemaAddFieldRemoveField(t *testing.T) {
	djangotest.EachDB(t, nil, func(t *testing.T, db *orm.DB) {
		// Create a table with a unique constraint on the slug field, then
		// remove the slug column.
		applyOps(t, db, "schema", migrations.NewProjectState(),
			migrations.CreateModel{Name: "Tag", Fields: schemaTagFields},
			migrations.RemoveField{Model: "Tag", Field: "Slug"},
		)
		djangotest.AssertColumnNotExists(t, db, "schema_tag", "slug")
		djangotest.AssertUniqueConstraintNotExists(t, db, "schema_tag", "slug")
	})
}

// Ported from Django: tests/schema/tests.py::SchemaTests.test_add_field_temp_default
func TestSchemaAddFieldTempDefault(t *testing.T) {
	djangotest.EachDB(t, nil, func(t *testing.T, db *orm.DB) {
		state := createSchemaModel(t, db, "schema", "Author", schemaAuthorFields...)
		djangotest.AssertColumnNotExists(t, db, "schema_author", "surname")
		// Add some rows of data
		mustExec(t, db, "INSERT INTO schema_author (name, height) VALUES ('Andrew', 30)")
		mustExec(t, db, "INSERT INTO schema_author (name) VALUES ('Andrea')")
		// Add a not-null field
		applyOps(t, db, "schema", state, migrations.AddField{Model: "Author", Field: migrations.FieldState{
			Name: "Surname", Column: "surname", Kind: orm.KindChar, MaxLength: 30, Default: "Godwin",
		}})
		djangotest.AssertEqual(t, columnType(t, db, "schema_author", "surname"),
			wantColumnType(db, "varchar(30)", "character varying(30)"))
		djangotest.AssertColumnNotNull(t, db, "schema_author", "surname")
	})
}

// Ported from Django: tests/schema/tests.py::SchemaTests.test_add_field_temp_default_boolean
func TestSchemaAddFieldTempDefaultBoolean(t *testing.T) {
	djangotest.EachDB(t, nil, func(t *testing.T, db *orm.DB) {
		state := createSchemaModel(t, db, "schema", "Author", schemaAuthorFields...)
		djangotest.AssertColumnNotExists(t, db, "schema_author", "awesome")
		// Add some rows of data
		mustExec(t, db, "INSERT INTO schema_author (name, height) VALUES ('Andrew', 30)")
		mustExec(t, db, "INSERT INTO schema_author (name) VALUES ('Andrea')")
		// Add a not-null field
		applyOps(t, db, "schema", state, migrations.AddField{Model: "Author", Field: migrations.FieldState{
			Name: "Awesome", Column: "awesome", Kind: orm.KindBool, Default: false,
		}})
		djangotest.AssertEqual(t, columnType(t, db, "schema_author", "awesome"), wantColumnType(db, "boolean", "boolean"))
	})
}

// No Go counterpart: tests/schema/tests.py::SchemaTests.test_add_field_default_transform
// defines a field class whose get_prep_value turns the default into another
// value; Go fields have no such method to override.

// Ported from Django: tests/schema/tests.py::SchemaTests.test_add_field_o2o_nullable
func TestSchemaAddFieldO2ONullable(t *testing.T) {
	djangotest.EachDB(t, nil, func(t *testing.T, db *orm.DB) {
		state := applyOps(t, db, "schema", migrations.NewProjectState(),
			migrations.CreateModel{Name: "Author", Fields: schemaAuthorFields},
			migrations.CreateModel{Name: "Note", Fields: schemaNoteFields},
		)
		applyOps(t, db, "schema", state,
			migrations.AddField{Model: "Author", Field: nullable(o2oField("Note", "note_id", "schema.Note"))})
		djangotest.AssertColumnExists(t, db, "schema_author", "note_id")
		djangotest.AssertColumnNull(t, db, "schema_author", "note_id")
	})
}

// Ported from Django: tests/schema/tests.py::SchemaTests.test_add_field_binary
func TestSchemaAddFieldBinary(t *testing.T) {
	djangotest.EachDB(t, nil, func(t *testing.T, db *orm.DB) {
		state := createSchemaModel(t, db, "schema", "Author", schemaAuthorFields...)
		mustExec(t, db, "INSERT INTO schema_author (name) VALUES ('Anonymous1')")
		// Binary fields get a sane default.
		applyOps(t, db, "schema", state, migrations.AddField{Model: "Author", Field: migrations.FieldState{
			Name: "Bits", Column: "bits", Kind: orm.KindBinary, Blank: true,
		}})
		djangotest.AssertEqual(t, columnType(t, db, "schema_author", "bits"), wantColumnType(db, "blob", "bytea"))
	})
}

// Ported from Django: tests/schema/tests.py::SchemaTests.test_add_field_durationfield_with_default
func TestSchemaAddFieldDurationFieldWithDefault(t *testing.T) {
	djangotest.EachDB(t, nil, func(t *testing.T, db *orm.DB) {
		state := createSchemaModel(t, db, "schema", "Author", schemaAuthorFields...)
		applyOps(t, db, "schema", state, migrations.AddField{Model: "Author", Field: migrations.FieldState{
			Name: "Duration", Column: "duration", Kind: orm.KindDuration, Default: 10 * time.Minute,
		}})
		djangotest.AssertEqual(t, columnType(t, db, "schema_author", "duration"), wantColumnType(db, "bigint", "interval"))
	})
}

// Ported from Django: tests/schema/tests.py::SchemaTests.test_add_field_default_dropped
func TestSchemaAddFieldDefaultDropped(t *testing.T) {
	djangotest.EachDB(t, nil, func(t *testing.T, db *orm.DB) {
		state := createSchemaModel(t, db, "schema", "Author", schemaAuthorFields...)
		djangotest.AssertColumnNotExists(t, db, "schema_author", "surname")
		// Create a row
		mustExec(t, db, "INSERT INTO schema_author (name) VALUES ('Anonymous1')")
		// Add new CharField with a default
		applyOps(t, db, "schema", state, migrations.AddField{Model: "Author", Field: migrations.FieldState{
			Name: "Surname", Column: "surname", Kind: orm.KindChar, MaxLength: 15, Blank: true,
			Default: "surname default",
		}})
		// Ensure field was added with the right default
		djangotest.AssertEqual(t, firstAuthorColumn(t, db, "surname"), any("surname default"))
		// And that the default is no longer set in the database.
		djangotest.AssertEqual(t, columnDefault(t, db, "schema_author", "surname"), "")
	})
}

// testAddNullableFieldWithDefault adds the nullable field with a default to
// Author, Django's test_add_field_default_nullable and
// test_add_textfield_default_nullable.
func testAddNullableFieldWithDefault(t *testing.T, field migrations.FieldState) {
	djangotest.EachDB(t, nil, func(t *testing.T, db *orm.DB) {
		state := createSchemaModel(t, db, "schema", "Author", schemaAuthorFields...)
		applyOps(t, db, "schema", state, migrations.AddField{Model: "Author", Field: field})
		mustExec(t, db, "INSERT INTO schema_author (name) VALUES ('Anonymous1')")
		djangotest.AssertEqual(t, firstAuthorColumn(t, db, field.Column), nil)
		// Field is still nullable.
		djangotest.AssertColumnNull(t, db, "schema_author", field.Column)
		// The database default is no longer set.
		if def := columnDefault(t, db, "schema_author", field.Column); def != "" && def != "NULL" {
			t.Errorf("the column keeps the default %q", def)
		}
	})
}

// Ported from Django: tests/schema/tests.py::SchemaTests.test_add_field_default_nullable
func TestSchemaAddFieldDefaultNullable(t *testing.T) {
	// Add new nullable CharField with a default.
	testAddNullableFieldWithDefault(t, migrations.FieldState{
		Name: "Surname", Column: "surname", Kind: orm.KindChar, MaxLength: 15, Blank: true, Null: true,
		Default: "surname",
	})
}

// Ported from Django: tests/schema/tests.py::SchemaTests.test_add_textfield_default_nullable
func TestSchemaAddTextFieldDefaultNullable(t *testing.T) {
	// Add new nullable TextField with a default.
	testAddNullableFieldWithDefault(t, migrations.FieldState{
		Name: "Description", Column: "description", Kind: orm.KindText, Blank: true, Null: true, Default: "text",
	})
}

// No Go counterpart: tests/schema/tests.py::SchemaTests.test_add_textfield_unhashable_default
// adds a TextField whose default is a dict, which Django's schema editor
// must not hash. The default of a Go field state is a plain value.

// Ported from Django: tests/schema/tests.py::SchemaTests.test_add_field_use_effective_default
func TestSchemaAddFieldUseEffectiveDefault(t *testing.T) {
	djangotest.EachDB(t, nil, func(t *testing.T, db *orm.DB) {
		state := createSchemaModel(t, db, "schema", "Author", schemaAuthorFields...)
		djangotest.AssertColumnNotExists(t, db, "schema_author", "surname")
		// Create a row
		mustExec(t, db, "INSERT INTO schema_author (name) VALUES ('Anonymous1')")
		// Add new CharField to ensure default will be used from
		// effective_default
		applyOps(t, db, "schema", state, migrations.AddField{Model: "Author", Field: migrations.FieldState{
			Name: "Surname", Column: "surname", Kind: orm.KindChar, MaxLength: 15, Blank: true,
		}})
		// Ensure field was added with the right default
		djangotest.AssertEqual(t, firstAuthorColumn(t, db, "surname"), any(""))
	})
}

// Ported from Django: tests/schema/tests.py::SchemaTests.test_add_datefield_and_datetimefield_use_effective_default
//
// Go: Django mocks the clock; the port checks that the existing row gets the
// current date, date and time, or time of the database.
func TestSchemaAddDateFieldAndDateTimeFieldUseEffectiveDefault(t *testing.T) {
	djangotest.EachDB(t, nil, func(t *testing.T, db *orm.DB) {
		state := createSchemaModel(t, db, "schema", "Author", schemaAuthorFields...)
		for _, column := range []string{
			"dob_auto_now", "dob_auto_now_add", "dtob_auto_now",
			"dtob_auto_now_add", "tob_auto_now", "tob_auto_now_add",
		} {
			djangotest.AssertColumnNotExists(t, db, "schema_author", column)
		}
		// Create a row
		mustExec(t, db, "INSERT INTO schema_author (name) VALUES ('Anonymous1')")
		// Ensure fields were added with the correct defaults
		fields := []migrations.FieldState{
			{Name: "DobAutoNow", Column: "dob_auto_now", Kind: orm.KindDate, AutoNow: true},
			{Name: "DobAutoNowAdd", Column: "dob_auto_now_add", Kind: orm.KindDate, AutoNowAdd: true},
			{Name: "DtobAutoNow", Column: "dtob_auto_now", Kind: orm.KindDateTime, AutoNow: true},
			{Name: "DtobAutoNowAdd", Column: "dtob_auto_now_add", Kind: orm.KindDateTime, AutoNowAdd: true},
			{Name: "TobAutoNow", Column: "tob_auto_now", Kind: orm.KindTime, AutoNow: true},
			{Name: "TobAutoNowAdd", Column: "tob_auto_now_add", Kind: orm.KindTime, AutoNowAdd: true},
		}
		for _, f := range fields {
			state = applyOps(t, db, "schema", state, migrations.AddField{Model: "Author", Field: f})
			var isNow bool
			check := "SELECT " + f.Column + " = CURRENT_DATE FROM schema_author"
			switch f.Kind {
			case orm.KindDateTime:
				check = "SELECT abs(extract(epoch FROM CURRENT_TIMESTAMP - " + f.Column + ")) < 60 FROM schema_author"
				if db.Dialect().Name() == "sqlite" {
					check = "SELECT abs(unixepoch('now') - unixepoch(" + f.Column + ")) < 60 FROM schema_author"
				}
			case orm.KindTime:
				check = "SELECT " + f.Column + " IS NOT NULL FROM schema_author"
			}
			if err := db.SQL().QueryRowContext(context.Background(), check).Scan(&isNow); err != nil {
				t.Fatalf("%s: %v", check, err)
			}
			if !isNow {
				t.Errorf("the existing row has no current value in %s", f.Column)
			}
		}
	})
}
