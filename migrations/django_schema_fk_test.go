package migrations_test

import (
	"strings"
	"testing"

	"github.com/oliverhaas/djangogo/djangotest"
	"github.com/oliverhaas/djangogo/migrations"
	"github.com/oliverhaas/djangogo/orm"
)

// The models of Django's tests/schema/models.py that the foreign key tests
// use.
var (
	schemaTagFields = []migrations.FieldState{
		idField,
		{Name: "Title", Column: "title", Kind: orm.KindChar, MaxLength: 255},
		{Name: "Slug", Column: "slug", Kind: orm.KindSlug, MaxLength: 50, Unique: true},
	}
	schemaBookWeakFields = []migrations.FieldState{
		idField,
		noDBConstraint(fkField("Author", "author_id", "schema.Author")),
		{Name: "Title", Column: "title", Kind: orm.KindChar, MaxLength: 100, DBIndex: true},
		{Name: "PubDate", Column: "pub_date", Kind: orm.KindDateTime},
	}
)

// noDBConstraint returns f with db_constraint=false.
func noDBConstraint(f migrations.FieldState) migrations.FieldState {
	f.RelNoDBConstraint = true
	return f
}

// Ported from Django: tests/schema/tests.py::SchemaTests.test_fk_db_constraint
func TestSchemaFKDBConstraint(t *testing.T) {
	djangotest.EachDB(t, nil, func(t *testing.T, db *orm.DB) {
		// Create the table
		state := applyOps(t, db, "schema", migrations.NewProjectState(),
			migrations.CreateModel{Name: "Tag", Fields: schemaTagFields},
			migrations.CreateModel{Name: "Author", Fields: schemaAuthorFields},
			migrations.CreateModel{Name: "BookWeak", Fields: schemaBookWeakFields},
		)
		// Initial tables are there
		for _, table := range []string{"schema_author", "schema_tag", "schema_bookweak"} {
			mustExec(t, db, "SELECT * FROM "+table)
		}
		djangotest.AssertFKNotExists(t, db, "schema_bookweak", "author_id", "schema_author", "id")
		// Make a db_constraint=False FK
		newField := noDBConstraint(fkField("Tag", "tag_id", "schema.Tag"))
		state = applyOps(t, db, "schema", state, migrations.AddField{Model: "Author", Field: newField})
		djangotest.AssertFKNotExists(t, db, "schema_author", "tag_id", "schema_tag", "id")
		// Alter to one with a constraint
		newField2 := fkField("Tag", "tag_id", "schema.Tag")
		state = alterSchemaField(t, db, "schema", state, "Author", newField2)
		djangotest.AssertFKExists(t, db, "schema_author", "tag_id", "schema_tag", "id")
		// Alter to one without a constraint again
		alterSchemaField(t, db, "schema", state, "Author", newField)
		djangotest.AssertFKNotExists(t, db, "schema_author", "tag_id", "schema_tag", "id")
	})
}

// Ported from Django: tests/schema/tests.py::SchemaTests.test_no_db_constraint_added_during_primary_key_change
//
// Go: orm.KindAuto is Django's BigAutoField, so the port changes a
// SmallIntegerField key into an IntegerField key, which changes the type of
// the foreign key column in the same way.
func TestSchemaNoDBConstraintAddedDuringPrimaryKeyChange(t *testing.T) {
	djangotest.EachDB(t, nil, func(t *testing.T, db *orm.DB) {
		oldField := migrations.FieldState{Name: "ID", Column: "id", Kind: orm.KindSmallInt, PrimaryKey: true}
		state := applyOps(t, db, "schema", migrations.NewProjectState(),
			migrations.CreateModel{Name: "Author", Fields: []migrations.FieldState{oldField}},
			migrations.CreateModel{Name: "BookWeak", Fields: []migrations.FieldState{
				idField, noDBConstraint(fkField("Author", "author_id", "schema.Author")),
			}},
		)
		djangotest.AssertFKNotExists(t, db, "schema_bookweak", "author_id", "schema_author", "id")
		newField := oldField
		newField.Kind = orm.KindInt
		alterSchemaField(t, db, "schema", state, "Author", newField)
		djangotest.AssertEqual(t, columnType(t, db, "schema_bookweak", "author_id"), wantColumnType(db, "integer", "bigint"))
		djangotest.AssertFKNotExists(t, db, "schema_bookweak", "author_id", "schema_author", "id")
	})
}

// Ported from Django: tests/schema/tests.py::SchemaTests.test_m2m_db_constraint
func TestSchemaM2MDBConstraint(t *testing.T) {
	djangotest.EachDB(t, nil, func(t *testing.T, db *orm.DB) {
		// Create the table
		state := applyOps(t, db, "schema", migrations.NewProjectState(),
			migrations.CreateModel{Name: "Tag", Fields: schemaTagFields},
			migrations.CreateModel{Name: "LocalAuthorWithM2M", Fields: []migrations.FieldState{idField, schemaAuthorName}},
		)
		// Initial tables are there
		mustExec(t, db, "SELECT * FROM schema_localauthorwithm2m")
		mustExec(t, db, "SELECT * FROM schema_tag")
		// Make a db_constraint=False FK
		newField := noDBConstraint(m2mField("Tags", "schema.Tag"))
		// Add the field
		applyOps(t, db, "schema", state, migrations.AddField{Model: "LocalAuthorWithM2M", Field: newField})
		djangotest.AssertFKNotExists(t, db, "schema_localauthorwithm2m_tags", "tag_id", "schema_tag", "id")
	})
}

// No Go counterpart: tests/schema/tests.py::SchemaTests.test_m2m_db_constraint_custom
// No Go counterpart: tests/schema/tests.py::SchemaTests.test_m2m_db_constraint_inherited
//
// Go: both repeat test_m2m_db_constraint with a custom M2M field class and a
// subclass of ManyToManyField, which Go has no counterpart of.

// No Django test exists: turning db_constraint off and on again on an M2M
// field drops and adds the foreign keys of its auto-created join table.
func TestSchemaAlterM2MDBConstraint(t *testing.T) {
	djangotest.EachDB(t, nil, func(t *testing.T, db *orm.DB) {
		withConstraint := m2mField("Tags", "schema.Tag")
		state := applyOps(t, db, "schema", migrations.NewProjectState(),
			migrations.CreateModel{Name: "Tag", Fields: schemaTagFields},
			migrations.CreateModel{
				Name:   "LocalAuthorWithM2M",
				Fields: []migrations.FieldState{idField, schemaAuthorName, withConstraint},
			},
		)
		table := "schema_localauthorwithm2m_tags"
		djangotest.AssertFKExists(t, db, table, "tag_id", "schema_tag", "id")
		djangotest.AssertFKExists(t, db, table, "localauthorwithm2m_id", "schema_localauthorwithm2m", "id")
		state = alterSchemaField(t, db, "schema", state, "LocalAuthorWithM2M", noDBConstraint(withConstraint))
		djangotest.AssertFKNotExists(t, db, table, "tag_id", "schema_tag", "id")
		djangotest.AssertFKNotExists(t, db, table, "localauthorwithm2m_id", "schema_localauthorwithm2m", "id")
		alterSchemaField(t, db, "schema", state, "LocalAuthorWithM2M", withConstraint)
		djangotest.AssertFKExists(t, db, table, "tag_id", "schema_tag", "id")
		djangotest.AssertFKExists(t, db, table, "localauthorwithm2m_id", "schema_localauthorwithm2m", "id")
	})
}

// No Django test exists: the db_constraint=false tag of a foreign key and of
// an M2M field reaches the state of the registry, and the rendered migration
// keeps it.
func TestDBConstraintStateFromRegistryAndWriter(t *testing.T) {
	type regTag struct {
		ID int64
	}
	type regPost struct {
		ID   int64
		Lead orm.FK[regTag]  `orm:"on_delete=cascade;db_constraint=false;related_name=+"`
		Tags orm.M2M[regTag] `orm:"db_constraint=false"`
	}
	reg := orm.NewRegistry()
	for _, m := range []any{&regTag{}, &regPost{}} {
		if _, err := reg.RegisterApp("blog", m); err != nil {
			t.Fatalf("RegisterApp %T: %v", m, err)
		}
	}
	if err := reg.Resolve(); err != nil {
		t.Fatalf("Resolve: %v", err)
	}
	reg.Freeze()

	state := migrations.StateFromRegistry(reg)
	post, ok := state.Model("blog", "regPost")
	if !ok {
		t.Fatal("regPost missing from ProjectState")
	}
	for _, name := range []string{"Lead", "Tags"} {
		f, ok := post.FieldByName(name)
		if !ok {
			t.Fatalf("field %s missing from ModelState", name)
		}
		djangotest.AssertEqual(t, f.RelNoDBConstraint, true)
	}

	changes, err := migrations.NewAutodetector(migrations.NewProjectState(), state, nil).Changes(nil, nil, "")
	if err != nil {
		t.Fatalf("Changes: %v", err)
	}
	assertNumberMigrations(t, changes, "blog", 1)
	src, err := migrations.RenderMigration("blog", *changes["blog"][0])
	if err != nil {
		t.Fatalf("RenderMigration: %v", err)
	}
	if n := strings.Count(src, "RelNoDBConstraint: true"); n != 2 {
		t.Errorf("rendered migration has RelNoDBConstraint: true %d times, want 2:\n%s", n, src)
	}
}
