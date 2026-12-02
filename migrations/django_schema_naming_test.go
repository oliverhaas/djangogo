package migrations_test

import (
	"context"
	"strings"
	"testing"

	"github.com/oliverhaas/djangogo/djangotest"
	"github.com/oliverhaas/djangogo/migrations"
	"github.com/oliverhaas/djangogo/orm"
)

// Ported from Django: tests/schema/tests.py::SchemaTests.test_creation_deletion_reserved_names
func TestSchemaCreationDeletionReservedNames(t *testing.T) {
	djangotest.EachDB(t, nil, func(t *testing.T, db *orm.DB) {
		ctx := context.Background()
		// Create the table
		state, err := tryApplyOps(db, "schema", migrations.NewProjectState(), migrations.CreateModel{
			Name: "Thing", Table: "drop", Fields: []migrations.FieldState{
				{Name: "When", Column: "when", Kind: orm.KindChar, MaxLength: 1, PrimaryKey: true},
			},
		})
		if err != nil {
			t.Fatalf("Errors when applying initial migration for a model "+
				"with a table named after an SQL reserved word: %v", err)
		}
		// The table is there
		mustExec(t, db, `SELECT * FROM "drop"`)
		// Clean up that table
		applyOps(t, db, "schema", state, migrations.DeleteModel{Name: "Thing"})
		// The table is gone
		if _, err := db.SQL().ExecContext(ctx, `SELECT * FROM "drop"`); err == nil {
			t.Error(`SELECT from "drop" succeeded after the table was deleted, want an error`)
		}
	})
}

// Ported from Django: tests/schema/tests.py::SchemaTests.test_alter_db_table_case
func TestSchemaAlterDBTableCase(t *testing.T) {
	djangotest.EachDB(t, nil, func(t *testing.T, db *orm.DB) {
		if db.Dialect().Name() == "postgres" {
			t.Skip("Database doesn't support feature(s): ignores_table_name_case")
		}
		// Create the table
		state := createSchemaModel(t, db, "schema", "Author", schemaAuthorFields...)
		// Alter the case of the table
		applyOps(t, db, "schema", state, migrations.AlterModelTable{Name: "Author", Table: strings.ToUpper("schema_author")})
	})
}

// Ported from Django: tests/schema/tests.py::SchemaTests.test_db_table
func TestSchemaDBTable(t *testing.T) {
	djangotest.EachDB(t, nil, func(t *testing.T, db *orm.DB) {
		// Create the table and one referring it.
		state := applyOps(t, db, "schema", migrations.NewProjectState(),
			migrations.CreateModel{Name: "Author", Fields: []migrations.FieldState{
				idField, {Name: "Name", Column: "name", Kind: orm.KindChar, MaxLength: 255},
			}},
			migrations.CreateModel{Name: "Book", Fields: []migrations.FieldState{
				idField, fkField("Author", "author_id", "schema.Author"),
			}},
		)
		charType := wantColumnType(db, "varchar(255)", "character varying(255)")
		// Ensure the table is there to begin with
		djangotest.AssertEqual(t, columnType(t, db, "schema_author", "name"), charType)
		// Alter the table
		state = applyOps(t, db, "schema", state, migrations.AlterModelTable{Name: "Author", Table: "schema_otherauthor"})
		djangotest.AssertEqual(t, columnType(t, db, "schema_otherauthor", "name"), charType)
		// Ensure the foreign key reference was updated
		djangotest.AssertFKExists(t, db, "schema_book", "author_id", "schema_otherauthor", "id")
		// Alter the table again
		applyOps(t, db, "schema", state, migrations.AlterModelTable{Name: "Author", Table: "schema_author"})
		// Ensure the table is still there
		djangotest.AssertEqual(t, columnType(t, db, "schema_author", "name"), charType)
	})
}

// Ported from Django: tests/schema/tests.py::SchemaTests.test_unique_name_quoting
func TestSchemaUniqueNameQuoting(t *testing.T) {
	djangotest.EachDB(t, nil, func(t *testing.T, db *orm.DB) {
		state := applyOps(t, db, "schema", migrations.NewProjectState(),
			migrations.CreateModel{Name: "TagUniqueRename", Table: "schema_tag", Fields: []migrations.FieldState{
				idField,
				{Name: "Title", Column: "title", Kind: orm.KindChar, MaxLength: 255},
				{Name: "Slug2", Column: "slug2", Kind: orm.KindSlug, MaxLength: 50, Unique: true},
			}},
		)
		state = applyOps(t, db, "schema", state,
			migrations.AlterModelTable{Name: "TagUniqueRename", Table: "unique-table"},
			// This fails if the unique index name isn't quoted.
			migrations.AlterUniqueTogether{Name: "TagUniqueRename", UniqueTogether: [][]string{{"Title", "Slug2"}}},
		)
		applyOps(t, db, "schema", state, migrations.DeleteModel{Name: "TagUniqueRename"})
	})
}

// Ported from Django: tests/schema/tests.py::SchemaTests.test_namespaced_db_table_create_index_name
//
// Go: the test runs with the limits of both databases, 63 for PostgreSQL and
// Django's fallback of 200 for SQLite.
func TestSchemaNamespacedDBTableCreateIndexName(t *testing.T) {
	for _, maxNameLength := range []int{63, 200} {
		namespace := strings.Repeat("n", maxNameLength)
		tableName := strings.Repeat("t", maxNameLength)
		namespacedTableName := `"` + namespace + `"."` + tableName + `"`
		djangotest.AssertEqual(t,
			orm.CreateIndexName(namespacedTableName, nil, "", maxNameLength),
			orm.CreateIndexName(tableName, nil, "", maxNameLength))
	}
}

// Ported from Django: tests/schema/tests.py::SchemaTests.test_namespaced_db_table_foreign_key_reference
//
// Go: the namespace takes the name of the test's schema, so that test runs
// that share the database do not collide.
func TestSchemaNamespacedDBTableForeignKeyReference(t *testing.T) {
	djangotest.EachDB(t, nil, func(t *testing.T, db *orm.DB) {
		if db.Dialect().Name() != "postgres" {
			t.Skip("PostgreSQL specific db_table syntax.")
		}
		ctx := context.Background()
		var namespace string
		if err := db.SQL().QueryRowContext(ctx, "SELECT current_schema() || '_django_schema_tests'").Scan(&namespace); err != nil {
			t.Fatal(err)
		}
		mustExec(t, db, `CREATE SCHEMA "`+namespace+`"`)
		t.Cleanup(func() {
			if _, err := db.SQL().ExecContext(ctx, `DROP SCHEMA "`+namespace+`" CASCADE`); err != nil {
				t.Error(err)
			}
		})
		applyOps(t, db, "schema", migrations.NewProjectState(),
			migrations.CreateModel{Name: "Author", Fields: []migrations.FieldState{idField}},
			migrations.CreateModel{Name: "Book", Table: `"` + namespace + `"."schema_book"`, Fields: []migrations.FieldState{idField}},
			migrations.AddField{Model: "Book", Field: fkField("Author", "author_id", "schema.Author")},
		)
	})
}

// No Go counterpart: tests/schema/tests.py::SchemaTests.test_creation_with_db_table_double_quotes
// (Oracle only).
