package migrations_test

import (
	"strings"
	"testing"

	"github.com/oliverhaas/djangogo/djangotest"
	"github.com/oliverhaas/djangogo/migrations"
	"github.com/oliverhaas/djangogo/orm"
)

// schemaUniqueTestFields are the fields of Django's schema UniqueTest, whose
// Meta.unique_together is Year and Slug.
var schemaUniqueTestFields = []migrations.FieldState{
	idField,
	{Name: "Year", Column: "year", Kind: orm.KindInt},
	{Name: "Slug", Column: "slug", Kind: orm.KindSlug, MaxLength: 50, DBIndex: true},
}

// schemaLocalBookWithM2M creates Django's schema Author, TagM2MTest and the
// LocalBookWithM2M of the M2M tests, whose Tags field refers to TagM2MTest.
func schemaLocalBookWithM2M(t *testing.T, db *orm.DB, extra ...migrations.Operation) *migrations.ProjectState {
	t.Helper()
	ops := make([]migrations.Operation, 0, 3+len(extra))
	ops = append(ops,
		migrations.CreateModel{Name: "Author", Fields: schemaAuthorFields},
		migrations.CreateModel{Name: "TagM2MTest", Fields: schemaTagFields},
		migrations.CreateModel{
			Name:   "LocalBookWithM2M",
			Fields: append(append([]migrations.FieldState{}, schemaBookFields...), m2mField("Tags", "schema.TagM2MTest")),
		},
	)
	return applyOps(t, db, "schema", migrations.NewProjectState(), append(ops, extra...)...)
}

// Ported from Django: tests/schema/tests.py::SchemaTests.test_m2m_create
func TestSchemaM2MCreate(t *testing.T) {
	djangotest.EachDB(t, nil, func(t *testing.T, db *orm.DB) {
		// Create the tables
		schemaLocalBookWithM2M(t, db)
		// Ensure there is now an m2m table there
		djangotest.AssertEqual(t, columnType(t, db, "schema_localbookwithm2m_tags", "tagm2mtest_id"),
			wantColumnType(db, "integer", "bigint"))
	})
}

// No Go counterpart: tests/schema/tests.py::SchemaTests.test_m2m_create_custom
// No Go counterpart: tests/schema/tests.py::SchemaTests.test_m2m_create_inherited
//
// Go: both repeat test_m2m_create with a custom M2M field class and a
// subclass of ManyToManyField, which Go has no counterpart of.

// Ported from Django: tests/schema/tests.py::SchemaTests.test_m2m_create_through
func TestSchemaM2MCreateThrough(t *testing.T) {
	djangotest.EachDB(t, nil, func(t *testing.T, db *orm.DB) {
		// Create the tables
		applyOps(t, db, "schema", migrations.NewProjectState(),
			migrations.CreateModel{Name: "TagM2MTest", Fields: schemaTagFields},
			migrations.CreateModel{Name: "LocalBookWithM2MThrough", Fields: []migrations.FieldState{idField}},
			migrations.CreateModel{Name: "LocalTagThrough", Fields: []migrations.FieldState{
				idField,
				fkField("Book", "book_id", "schema.LocalBookWithM2MThrough"),
				fkField("Tag", "tag_id", "schema.TagM2MTest"),
			}},
			migrations.AddField{
				Model: "LocalBookWithM2MThrough",
				Field: m2mThroughField("Tags", "schema.TagM2MTest", "schema.LocalTagThrough"),
			},
		)
		// Ensure there is now an m2m table there
		bigint := wantColumnType(db, "integer", "bigint")
		djangotest.AssertEqual(t, columnType(t, db, "schema_localtagthrough", "book_id"), bigint)
		djangotest.AssertEqual(t, columnType(t, db, "schema_localtagthrough", "tag_id"), bigint)
	})
}

// No Go counterpart: tests/schema/tests.py::SchemaTests.test_m2m_create_through_custom
// No Go counterpart: tests/schema/tests.py::SchemaTests.test_m2m_create_through_inherited
//
// Go: both repeat test_m2m_create_through with a custom M2M field class and
// a subclass of ManyToManyField, which Go has no counterpart of.

// Ported from Django: tests/schema/tests.py::SchemaTests.test_m2m
func TestSchemaM2M(t *testing.T) {
	djangotest.EachDB(t, nil, func(t *testing.T, db *orm.DB) {
		// Create the tables
		state := applyOps(t, db, "schema", migrations.NewProjectState(),
			migrations.CreateModel{Name: "LocalAuthorWithM2M", Fields: []migrations.FieldState{idField, schemaAuthorName}},
			migrations.CreateModel{Name: "TagM2MTest", Fields: schemaTagFields},
		)
		// Create an M2M field
		newField := m2mField("Tags", "schema.TagM2MTest")
		// Ensure there's no m2m table there
		djangotest.AssertTableNotExists(t, db, "schema_localauthorwithm2m_tags")
		// Add the field
		add := migrations.AddField{Model: "LocalAuthorWithM2M", Field: newField}
		sql, err := schemaIndexSQL(db, state, stateForwards(t, "schema", state, add), add)
		if err != nil {
			t.Fatal(err)
		}
		state = applyOps(t, db, "schema", state, add)
		// Table is not rebuilt.
		djangotest.AssertEqual(t, strings.Count(sql, "CREATE TABLE"), 1)
		djangotest.AssertEqual(t, strings.Contains(sql, "DROP TABLE"), false)
		// Ensure there is now an m2m table there
		djangotest.AssertEqual(t, columnType(t, db, "schema_localauthorwithm2m_tags", "tagm2mtest_id"),
			wantColumnType(db, "integer", "bigint"))

		// "Alter" the field. This should not rename the DB table to itself.
		state = alterSchemaField(t, db, "schema", state, "LocalAuthorWithM2M", newField)

		// Remove the M2M table again
		applyOps(t, db, "schema", state, migrations.RemoveField{Model: "LocalAuthorWithM2M", Field: "Tags"})
		// Ensure there's no m2m table there
		djangotest.AssertTableNotExists(t, db, "schema_localauthorwithm2m_tags")
	})
}

// No Go counterpart: tests/schema/tests.py::SchemaTests.test_m2m_custom
// No Go counterpart: tests/schema/tests.py::SchemaTests.test_m2m_inherited
//
// Go: both repeat test_m2m with a custom M2M field class and a subclass of
// ManyToManyField, which Go has no counterpart of.

// Ported from Django: tests/schema/tests.py::SchemaTests.test_m2m_through_alter
func TestSchemaM2MThroughAlter(t *testing.T) {
	djangotest.EachDB(t, nil, func(t *testing.T, db *orm.DB) {
		tags := m2mThroughField("Tags", "schema.TagM2MTest", "schema.LocalAuthorTag")
		// Create the tables
		state := applyOps(t, db, "schema", migrations.NewProjectState(),
			migrations.CreateModel{Name: "TagM2MTest", Fields: schemaTagFields},
			migrations.CreateModel{Name: "LocalAuthorWithM2MThrough", Fields: []migrations.FieldState{
				idField, schemaAuthorName,
			}},
			migrations.CreateModel{Name: "LocalAuthorTag", Fields: []migrations.FieldState{
				idField,
				fkField("Author", "author_id", "schema.LocalAuthorWithM2MThrough"),
				fkField("Tag", "tag_id", "schema.TagM2MTest"),
			}},
			migrations.AddField{Model: "LocalAuthorWithM2MThrough", Field: tags},
		)
		// Ensure the m2m table is there
		djangotest.AssertEqual(t, len(djangotest.TableColumns(t, db, "schema_localauthortag")), 3)
		// "Alter" the field's blankness. This should not actually do anything.
		newField := tags
		newField.Blank = true
		alterSchemaField(t, db, "schema", state, "LocalAuthorWithM2MThrough", newField)
		// Ensure the m2m table is still there
		djangotest.AssertEqual(t, len(djangotest.TableColumns(t, db, "schema_localauthortag")), 3)
	})
}

// No Go counterpart: tests/schema/tests.py::SchemaTests.test_m2m_through_alter_custom
// No Go counterpart: tests/schema/tests.py::SchemaTests.test_m2m_through_alter_inherited
//
// Go: both repeat test_m2m_through_alter with a custom M2M field class and
// a subclass of ManyToManyField, which Go has no counterpart of.

// Ported from Django: tests/schema/tests.py::SchemaTests.test_m2m_repoint
//
// Go: Django alters the field tags into a field uniques in one step. A
// migration renames the field and then alters it.
func TestSchemaM2MRepoint(t *testing.T) {
	djangotest.EachDB(t, nil, func(t *testing.T, db *orm.DB) {
		// Create the tables
		state := schemaLocalBookWithM2M(t, db, migrations.CreateModel{
			Name: "UniqueTest", Fields: schemaUniqueTestFields, UniqueTogether: [][]string{{"Year", "Slug"}},
		})
		// Ensure the M2M exists and points to TagM2MTest
		djangotest.AssertFKExists(t, db, "schema_localbookwithm2m_tags", "tagm2mtest_id", "schema_tagm2mtest", "id")
		// Repoint the M2M
		applyOps(t, db, "schema", state,
			migrations.RenameField{Model: "LocalBookWithM2M", OldName: "Tags", NewName: "Uniques"},
			migrations.AlterField{Model: "LocalBookWithM2M", Field: m2mField("Uniques", "schema.UniqueTest")},
		)
		// Ensure old M2M is gone
		djangotest.AssertTableNotExists(t, db, "schema_localbookwithm2m_tags")
		// Ensure the new M2M exists and points to UniqueTest
		djangotest.AssertFKExists(t, db, "schema_localbookwithm2m_uniques", "uniquetest_id", "schema_uniquetest", "id")
	})
}

// No Go counterpart: tests/schema/tests.py::SchemaTests.test_m2m_repoint_custom
// No Go counterpart: tests/schema/tests.py::SchemaTests.test_m2m_repoint_inherited
//
// Go: both repeat test_m2m_repoint with a custom M2M field class and a
// subclass of ManyToManyField, which Go has no counterpart of.

// Ported from Django: tests/schema/tests.py::SchemaTests.test_m2m_rename_field_in_target_model
//
// Go: Django alters the field title into a field title1 in one step. A
// migration renames the field and then alters it.
func TestSchemaM2MRenameFieldInTargetModel(t *testing.T) {
	djangotest.EachDB(t, nil, func(t *testing.T, db *orm.DB) {
		// Create the tables.
		state := applyOps(t, db, "schema", migrations.NewProjectState(),
			migrations.CreateModel{Name: "LocalTagM2MTest", Fields: []migrations.FieldState{
				idField, charField("Title", "title", 255),
			}},
			migrations.CreateModel{Name: "LocalM2M", Fields: []migrations.FieldState{
				idField, m2mField("Tags", "schema.LocalTagM2MTest"),
			}},
		)
		// Ensure the m2m table is there.
		djangotest.AssertEqual(t, len(djangotest.TableColumns(t, db, "schema_localm2m")), 1)
		djangotest.AssertTableExists(t, db, "schema_localm2m_tags")
		// Alter a field in LocalTagM2MTest.
		applyOps(t, db, "schema", state,
			migrations.RenameField{Model: "LocalTagM2MTest", OldName: "Title", NewName: "Title1"},
			migrations.AlterField{Model: "LocalTagM2MTest", Field: charField("Title1", "title1", 254)},
		)
		// Ensure the m2m table is still there.
		djangotest.AssertEqual(t, len(djangotest.TableColumns(t, db, "schema_localm2m")), 1)
		djangotest.AssertTableExists(t, db, "schema_localm2m_tags")
	})
}

// Ported from Django: tests/schema/tests.py::SchemaTests.test_m2m_rename
func TestSchemaM2MRename(t *testing.T) {
	djangotest.EachDB(t, nil, func(t *testing.T, db *orm.DB) {
		state := applyOps(t, db, "schema", migrations.NewProjectState(),
			migrations.CreateModel{Name: "Author", Fields: schemaAuthorFields},
			migrations.CreateModel{Name: "LocalBook", Fields: []migrations.FieldState{
				idField, m2mField("Authors", "schema.Author"),
			}},
		)
		applyOps(t, db, "schema", state,
			migrations.RenameField{Model: "LocalBook", OldName: "Authors", NewName: "Writers"})
		// Ensure old M2M is gone.
		djangotest.AssertTableNotExists(t, db, "schema_localbook_authors")
		// The new through table is named after writers, not authors.
		djangotest.AssertFKExists(t, db, "schema_localbook_writers", "author_id", "schema_author", "id")
	})
}

// Ported from Django: tests/schema/tests.py::SchemaTests.test_m2m_through_remove
func TestSchemaM2MThroughRemove(t *testing.T) {
	djangotest.EachDB(t, nil, func(t *testing.T, db *orm.DB) {
		state := applyOps(t, db, "schema", migrations.NewProjectState(),
			migrations.CreateModel{Name: "Author", Fields: schemaAuthorFields},
			migrations.CreateModel{Name: "LocalAuthorNoteThrough", Fields: []migrations.FieldState{
				idField,
				fkField("Book", "book_id", "schema.Author"),
				fkField("Tag", "tag_id", "schema.LocalAuthorNoteThrough"),
			}},
			migrations.CreateModel{Name: "LocalNoteWithM2MThrough", Fields: []migrations.FieldState{
				idField,
				m2mThroughField("Authors", "schema.Author", "schema.LocalAuthorNoteThrough"),
			}},
		)
		// Remove the through parameter.
		_, err := tryApplyOps(db, "schema", state, migrations.AlterField{
			Model: "LocalNoteWithM2MThrough", Field: m2mField("Authors", "schema.Author"),
		})
		assertErrorMessage(t, err, "Cannot alter field schema.LocalNoteWithM2MThrough.authors into "+
			"schema.LocalNoteWithM2MThrough.authors - they are not compatible types (you cannot alter to "+
			"or from M2M fields, or add or remove through= on M2M fields)")
	})
}

// Ported from Django: tests/schema/tests.py::SchemaTests.test_unique_and_reverse_m2m
//
// Go: Django skips the test on SQLite, which remakes the table.
func TestSchemaUniqueAndReverseM2M(t *testing.T) {
	djangotest.EachDB(t, nil, func(t *testing.T, db *orm.DB) {
		if db.Dialect().Name() == "sqlite" {
			t.Skip("SQLite naively remakes the table on field alteration.")
		}
		state := applyOps(t, db, "schema", migrations.NewProjectState(),
			migrations.CreateModel{Name: "Tag", Fields: schemaTagFields},
			migrations.CreateModel{Name: "Book", Fields: []migrations.FieldState{
				idField, m2mField("Tags", "schema.Tag"),
			}},
		)
		newField := migrations.FieldState{Name: "Slug", Column: "slug", Kind: orm.KindSlug, MaxLength: 75, Unique: true}
		op := migrations.AlterField{Model: "Tag", Field: newField}
		sql, err := schemaIndexSQL(db, state, stateForwards(t, "schema", state, op), op)
		if err != nil {
			t.Fatal(err)
		}
		// One SQL statement is executed to alter the field.
		if stmts := strings.Split(sql, "\n"); len(stmts) != 1 {
			t.Errorf("altering the field ran %d statements: %q", len(stmts), stmts)
		}
		applyOps(t, db, "schema", state, op)
		// Ensure that the field is still unique.
		mustExec(t, db, `INSERT INTO schema_tag (title, slug) VALUES (?, ?)`, "foo", "foo")
		assertIntegrityError(t, db, execSQL(db, `INSERT INTO schema_tag (title, slug) VALUES (?, ?)`, "bar", "foo"),
			orm.IntegrityUnique)
	})
}
