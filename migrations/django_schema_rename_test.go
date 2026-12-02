package migrations_test

import (
	"testing"

	"github.com/oliverhaas/djangogo/djangotest"
	"github.com/oliverhaas/djangogo/migrations"
	"github.com/oliverhaas/djangogo/orm"
)

// The ported tests of Django's schema editor for renamed fields and tables.
// Django renames a field with alter_field; a migration renames it with
// RenameField, which renames the column, and alters the rest with
// AlterField.

// Ported from Django: tests/schema/tests.py::SchemaTests.test_rename
func TestSchemaRename(t *testing.T) {
	djangotest.EachDB(t, nil, func(t *testing.T, db *orm.DB) {
		// Create the table
		state := createSchemaModel(t, db, "schema", "Author", schemaAuthorFields...)
		// Ensure the field is right to begin with
		djangotest.AssertEqual(t, columnType(t, db, "schema_author", "name"),
			wantColumnType(db, "varchar(255)", "character varying(255)"))
		djangotest.AssertColumnNotExists(t, db, "schema_author", "display_name")
		// Alter the name field's name
		applyOps(t, db, "schema", state,
			migrations.RenameField{Model: "Author", OldName: "Name", NewName: "DisplayName"},
			migrations.AlterField{Model: "Author", Field: charField("DisplayName", "display_name", 254)},
		)
		djangotest.AssertEqual(t, columnType(t, db, "schema_author", "display_name"),
			wantColumnType(db, "varchar(254)", "character varying(254)"))
		djangotest.AssertColumnNotExists(t, db, "schema_author", "name")
	})
}

// Ported from Django: tests/schema/tests.py::SchemaTests.test_rename_keep_null_status
func TestSchemaRenameKeepNullStatus(t *testing.T) {
	djangotest.EachDB(t, nil, func(t *testing.T, db *orm.DB) {
		state := createSchemaModel(t, db, "schema", "Note", schemaNoteFields...)
		assertNotNullViolation(t, db, execSQL(db, `INSERT INTO schema_note (info) VALUES (NULL)`))
		applyOps(t, db, "schema", state,
			migrations.RenameField{Model: "Note", OldName: "Info", NewName: "DetailInfo"})
		djangotest.AssertEqual(t, columnType(t, db, "schema_note", "detail_info"), "text")
		djangotest.AssertColumnNotExists(t, db, "schema_note", "info")
		assertNotNullViolation(t, db, execSQL(db, `INSERT INTO schema_note (detail_info) VALUES (NULL)`))
	})
}

// Ported from Django: tests/schema/tests.py::SchemaTests.test_rename_field_with_check_to_truncated_name
//
// Go: the check constraint is found by its effect, as in
// TestSchemaCheckConstraints, and counted among the constraints of the
// column on PostgreSQL, where constraints have names.
func TestSchemaRenameFieldWithCheckToTruncatedName(t *testing.T) {
	djangotest.EachDB(t, nil, func(t *testing.T, db *orm.DB) {
		state := createSchemaModel(t, db, "schema", "AuthorWithLongColumn", idField, migrations.FieldState{
			Name: "FieldWithVeryLooooooongName", Column: "field_with_very_looooooong_name",
			Kind: orm.KindPositiveInt, Null: true,
		})
		applyOps(t, db, "schema", state, migrations.RenameField{
			Model: "AuthorWithLongColumn", OldName: "FieldWithVeryLooooooongName", NewName: "RenamedFieldWithVeryLongName",
		})
		column := "renamed_field_with_very_long_name"
		err := execSQL(db, `INSERT INTO schema_authorwithlongcolumn (`+column+`) VALUES (-1)`)
		assertIntegrityError(t, db, err, orm.IntegrityCheck)
		if db.Dialect().Name() == "postgres" {
			djangotest.AssertEqual(t, len(djangotest.ConstraintsForColumn(t, db, "schema_authorwithlongcolumn", column)), 1)
		}
	})
}

// Ported from Django: tests/schema/tests.py::SchemaTests.test_rename_column_renames_deferred_sql_references
//
// Go: the schema editor runs each statement at once and keeps no deferred
// SQL that a rename could leave pointing at an old column. One migration
// creates the tables and renames the columns; the index and the foreign key
// end up on the renamed columns.
func TestSchemaRenameColumnRenamesDeferredSQLReferences(t *testing.T) {
	djangotest.EachDB(t, nil, func(t *testing.T, db *orm.DB) {
		applyOps(t, db, "schema", migrations.NewProjectState(),
			migrations.CreateModel{Name: "Author", Fields: schemaAuthorFields},
			migrations.CreateModel{Name: "Book", Fields: schemaBookFields},
			migrations.RenameField{Model: "Book", OldName: "Title", NewName: "RenamedTitle"},
			migrations.RenameField{Model: "Book", OldName: "Author", NewName: "RenamedAuthor"},
		)
		djangotest.AssertColumnNotExists(t, db, "schema_book", "title")
		djangotest.AssertColumnNotExists(t, db, "schema_book", "author_id")
		djangotest.AssertIndexExists(t, db, "schema_book", "renamed_title")
		djangotest.AssertFKExists(t, db, "schema_book", "renamed_author_id", "schema_author", "id")
	})
}

// Ported from Django: tests/schema/tests.py::SchemaTests.test_rename_table_renames_deferred_sql_references
//
// Go: as in TestSchemaRenameColumnRenamesDeferredSQLReferences, one
// migration creates and renames the tables, and the index and the foreign
// key end up on the renamed tables.
func TestSchemaRenameTableRenamesDeferredSQLReferences(t *testing.T) {
	djangotest.EachDB(t, nil, func(t *testing.T, db *orm.DB) {
		applyOps(t, db, "schema", migrations.NewProjectState(),
			migrations.CreateModel{Name: "Author", Fields: schemaAuthorFields},
			migrations.CreateModel{Name: "Book", Fields: schemaBookFields},
			migrations.AlterModelTable{Name: "Author", Table: "schema_renamed_author"},
			migrations.AlterModelTable{Name: "Book", Table: "schema_renamed_book"},
		)
		djangotest.AssertTableNotExists(t, db, "schema_author")
		djangotest.AssertTableNotExists(t, db, "schema_book")
		djangotest.AssertIndexExists(t, db, "schema_renamed_book", "title")
		djangotest.AssertFKExists(t, db, "schema_renamed_book", "author_id", "schema_renamed_author", "id")
	})
}

// fooBarToFieldNoConstraint creates Django's isolated Foo, with a unique
// field, and Bar, with a foreign key to Foo.field without a database
// constraint.
func fooBarToFieldNoConstraint(t *testing.T, db *orm.DB) *migrations.ProjectState {
	t.Helper()
	foo := toField(fkField("Foo", "foo_id", "schema.Foo"), "Field")
	foo.Kind, foo.MaxLength, foo.RelNoDBConstraint = orm.KindChar, 255, true
	return applyOps(t, db, "schema", migrations.NewProjectState(),
		migrations.CreateModel{Name: "Foo", Fields: []migrations.FieldState{idField, unique(charField("Field", "field", 255))}},
		migrations.CreateModel{Name: "Bar", Fields: []migrations.FieldState{idField, foo}},
	)
}

// Ported from Django: tests/schema/tests.py::SchemaTests.test_referenced_field_without_constraint_rename_inside_atomic_block
func TestSchemaReferencedFieldWithoutConstraintRenameInsideAtomicBlock(t *testing.T) {
	djangotest.EachDB(t, nil, func(t *testing.T, db *orm.DB) {
		state := fooBarToFieldNoConstraint(t, db)
		applyOps(t, db, "schema", state, migrations.RenameField{Model: "Foo", OldName: "Field", NewName: "Renamed"})
		djangotest.AssertColumnExists(t, db, "schema_foo", "renamed")
	})
}

// Ported from Django: tests/schema/tests.py::SchemaTests.test_referenced_table_without_constraint_rename_inside_atomic_block
func TestSchemaReferencedTableWithoutConstraintRenameInsideAtomicBlock(t *testing.T) {
	djangotest.EachDB(t, nil, func(t *testing.T, db *orm.DB) {
		state := fooBarToFieldNoConstraint(t, db)
		applyOps(t, db, "schema", state, migrations.AlterModelTable{Name: "Foo", Table: "renamed_table"})
		djangotest.AssertTableExists(t, db, "renamed_table")
	})
}
