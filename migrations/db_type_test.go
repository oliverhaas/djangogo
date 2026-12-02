package migrations_test

import (
	"testing"

	"github.com/oliverhaas/djangogo/djangotest"
	"github.com/oliverhaas/djangogo/migrations"
	"github.com/oliverhaas/djangogo/orm"
)

// No Django test exists: the tag db_type= gives a column its type in place
// of the type of its kind, as the db_type of a Django field subclass.
// Creating and altering the field use the type.
func TestSchemaDBType(t *testing.T) {
	djangotest.EachDB(t, nil, func(t *testing.T, db *orm.DB) {
		field := charField("Code", "code", 10)
		field.DBType = "varchar(7)"
		state := createSchemaModel(t, db, "schema", "Foo", idField, field)
		djangotest.AssertEqual(t, columnType(t, db, "schema_foo", "code"),
			wantColumnType(db, "varchar(7)", "character varying(7)"))
		field.DBType = "text"
		alterSchemaField(t, db, "schema", state, "Foo", field)
		djangotest.AssertEqual(t, columnType(t, db, "schema_foo", "code"), "text")
	})
}

// No Django test exists: the writer writes the db_type of a field.
func TestWriteDBType(t *testing.T) {
	m := migrations.Migration{
		App: "migrations", Name: "0001_initial", Initial: true,
		Operations: []migrations.Operation{
			migrations.CreateModel{Name: "Pony", Fields: []migrations.FieldState{
				idField,
				{Name: "Code", Column: "code", Kind: orm.KindChar, MaxLength: 7, DBType: "varchar(7)"},
			}},
		},
	}
	src, err := migrations.RenderMigration("migrations", m)
	djangotest.AssertEqual(t, err, nil)
	assertContains(t, src, `DBType: "varchar(7)"`)
}

// No Django test exists: a changed db_type makes the autodetector alter the
// field.
func TestAutodetectorDBType(t *testing.T) {
	typed := variant(authorName, func(m *migrations.ModelState) {
		m.Fields[1].DBType = "text"
	})
	changes := getChanges(t, models{authorName}, models{typed}, nil)
	assertNumberMigrations(t, changes, "testapp", 1)
	assertOperationTypes(t, changes, "testapp", 0, "AlterField")
	djangotest.AssertEqual(t, operationAt[migrations.AlterField](t, changes, "testapp", 0, 0).Field.DBType, "text")
}
