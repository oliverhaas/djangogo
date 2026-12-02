package migrations_test

import (
	"reflect"
	"testing"

	"github.com/oliverhaas/djangogo/djangotest"
	"github.com/oliverhaas/djangogo/migrations"
	"github.com/oliverhaas/djangogo/orm"
)

var (
	// schemaBookWithoutAuthorFields are the fields of Django's schema
	// BookWithoutAuthor, whose table is "schema_book".
	schemaBookWithoutAuthorTitle  = migrations.FieldState{Name: "Title", Column: "title", Kind: orm.KindChar, MaxLength: 100, DBIndex: true}
	schemaBookWithoutAuthorFields = []migrations.FieldState{
		idField, schemaBookWithoutAuthorTitle, {Name: "PubDate", Column: "pub_date", Kind: orm.KindDateTime},
	}
)

// createSchemaBookWithoutAuthor creates the table of Django's schema
// BookWithoutAuthor.
func createSchemaBookWithoutAuthor(t *testing.T, db *orm.DB) *migrations.ProjectState {
	t.Helper()
	return applyOps(t, db, "schema", migrations.NewProjectState(),
		migrations.CreateModel{Name: "BookWithoutAuthor", Table: "schema_book", Fields: schemaBookWithoutAuthorFields})
}

// assertConstraintsForColumn asserts the sorted names of the constraints and
// indexes on exactly column (Django's get_constraints_for_column).
func assertConstraintsForColumn(t *testing.T, db *orm.DB, table, column string, want ...string) {
	t.Helper()
	got := djangotest.ConstraintsForColumn(t, db, table, column)
	if len(got) == 0 && len(want) == 0 {
		return
	}
	if !reflect.DeepEqual(got, want) {
		t.Errorf("constraints of %s.%s: got %q, want %q", table, column, got, want)
	}
}

// skipUnlessPostgres skips the test on other databases, as Django's
// skipUnless(connection.vendor == "postgresql", "PostgreSQL specific").
func skipUnlessPostgres(t *testing.T, db *orm.DB) {
	t.Helper()
	if !isPostgres(db) {
		t.Skip("PostgreSQL specific")
	}
}

// Ported from Django: tests/schema/tests.py::SchemaTests.test_add_indexed_charfield
func TestSchemaAddIndexedCharfield(t *testing.T) {
	djangotest.EachDB(t, nil, func(t *testing.T, db *orm.DB) {
		skipUnlessPostgres(t, db)
		field := migrations.FieldState{Name: "NomDePlume", Column: "nom_de_plume", Kind: orm.KindChar, MaxLength: 255, DBIndex: true}
		state := createSchemaModel(t, db, "schema", "Author", schemaAuthorFields...)
		applyOps(t, db, "schema", state, migrations.AddField{Model: "Author", Field: field})
		// Should create two indexes; one for like operator.
		assertConstraintsForColumn(t, db, "schema_author", "nom_de_plume",
			"schema_author_nom_de_plume_7570a851",
			"schema_author_nom_de_plume_7570a851_like",
		)
	})
}

// Ported from Django: tests/schema/tests.py::SchemaTests.test_add_unique_charfield
func TestSchemaAddUniqueCharfield(t *testing.T) {
	djangotest.EachDB(t, nil, func(t *testing.T, db *orm.DB) {
		skipUnlessPostgres(t, db)
		field := migrations.FieldState{Name: "NomDePlume", Column: "nom_de_plume", Kind: orm.KindChar, MaxLength: 255, Unique: true}
		state := createSchemaModel(t, db, "schema", "Author", schemaAuthorFields...)
		applyOps(t, db, "schema", state, migrations.AddField{Model: "Author", Field: field})
		// Should create two indexes; one for like operator.
		assertConstraintsForColumn(t, db, "schema_author", "nom_de_plume",
			"schema_author_nom_de_plume_7570a851_like",
			"schema_author_nom_de_plume_key",
		)
	})
}

// Ported from Django: tests/schema/tests.py::SchemaTests.test_alter_field_add_index_to_charfield
func TestSchemaAlterFieldAddIndexToCharfield(t *testing.T) {
	djangotest.EachDB(t, nil, func(t *testing.T, db *orm.DB) {
		skipUnlessPostgres(t, db)
		// Create the table and verify no initial indexes.
		state := createSchemaModel(t, db, "schema", "Author", schemaAuthorFields...)
		assertConstraintsForColumn(t, db, "schema_author", "name")
		// Alter to add db_index=True and create 2 indexes.
		newField := schemaAuthorName
		newField.DBIndex = true
		state = alterSchemaField(t, db, "schema", state, "Author", newField)
		assertConstraintsForColumn(t, db, "schema_author", "name",
			"schema_author_name_1fbc5617", "schema_author_name_1fbc5617_like")
		// Remove db_index=True to drop both indexes.
		alterSchemaField(t, db, "schema", state, "Author", schemaAuthorName)
		assertConstraintsForColumn(t, db, "schema_author", "name")
	})
}

// Ported from Django: tests/schema/tests.py::SchemaTests.test_alter_field_add_unique_to_charfield
func TestSchemaAlterFieldAddUniqueToCharfield(t *testing.T) {
	djangotest.EachDB(t, nil, func(t *testing.T, db *orm.DB) {
		skipUnlessPostgres(t, db)
		// Create the table and verify no initial indexes.
		state := createSchemaModel(t, db, "schema", "Author", schemaAuthorFields...)
		assertConstraintsForColumn(t, db, "schema_author", "name")
		// Alter to add unique=True and create 2 indexes.
		newField := schemaAuthorName
		newField.Unique = true
		state = alterSchemaField(t, db, "schema", state, "Author", newField)
		assertConstraintsForColumn(t, db, "schema_author", "name",
			"schema_author_name_1fbc5617_like", "schema_author_name_1fbc5617_uniq")
		// Remove unique=True to drop both indexes.
		alterSchemaField(t, db, "schema", state, "Author", schemaAuthorName)
		assertConstraintsForColumn(t, db, "schema_author", "name")
	})
}

// Ported from Django: tests/schema/tests.py::SchemaTests.test_alter_field_add_index_to_textfield
func TestSchemaAlterFieldAddIndexToTextfield(t *testing.T) {
	djangotest.EachDB(t, nil, func(t *testing.T, db *orm.DB) {
		skipUnlessPostgres(t, db)
		// Create the table and verify no initial indexes.
		state := createSchemaModel(t, db, "schema", "Note", schemaNoteFields...)
		assertConstraintsForColumn(t, db, "schema_note", "info")
		// Alter to add db_index=True and create 2 indexes.
		newField := schemaNoteInfo
		newField.DBIndex = true
		state = alterSchemaField(t, db, "schema", state, "Note", newField)
		assertConstraintsForColumn(t, db, "schema_note", "info",
			"schema_note_info_4b0ea695", "schema_note_info_4b0ea695_like")
		// Remove db_index=True to drop both indexes.
		alterSchemaField(t, db, "schema", state, "Note", schemaNoteInfo)
		assertConstraintsForColumn(t, db, "schema_note", "info")
	})
}

// Ported from Django: tests/schema/tests.py::SchemaTests.test_alter_field_add_unique_to_charfield_with_db_index
func TestSchemaAlterFieldAddUniqueToCharfieldWithDBIndex(t *testing.T) {
	djangotest.EachDB(t, nil, func(t *testing.T, db *orm.DB) {
		skipUnlessPostgres(t, db)
		// Create the table and verify initial indexes.
		state := createSchemaBookWithoutAuthor(t, db)
		assertConstraintsForColumn(t, db, "schema_book", "title",
			"schema_book_title_2dfb2dff", "schema_book_title_2dfb2dff_like")
		// Alter to add unique=True (should replace the index)
		newField := schemaBookWithoutAuthorTitle
		newField.Unique = true
		state = alterSchemaField(t, db, "schema", state, "BookWithoutAuthor", newField)
		assertConstraintsForColumn(t, db, "schema_book", "title",
			"schema_book_title_2dfb2dff_like", "schema_book_title_2dfb2dff_uniq")
		// Alter to remove unique=True (should drop unique index)
		alterSchemaField(t, db, "schema", state, "BookWithoutAuthor", schemaBookWithoutAuthorTitle)
		assertConstraintsForColumn(t, db, "schema_book", "title",
			"schema_book_title_2dfb2dff", "schema_book_title_2dfb2dff_like")
	})
}

// Ported from Django: tests/schema/tests.py::SchemaTests.test_alter_field_remove_unique_and_db_index_from_charfield
func TestSchemaAlterFieldRemoveUniqueAndDBIndexFromCharfield(t *testing.T) {
	djangotest.EachDB(t, nil, func(t *testing.T, db *orm.DB) {
		skipUnlessPostgres(t, db)
		// Create the table and verify initial indexes.
		state := createSchemaBookWithoutAuthor(t, db)
		assertConstraintsForColumn(t, db, "schema_book", "title",
			"schema_book_title_2dfb2dff", "schema_book_title_2dfb2dff_like")
		// Alter to add unique=True (should replace the index)
		newField := schemaBookWithoutAuthorTitle
		newField.Unique = true
		state = alterSchemaField(t, db, "schema", state, "BookWithoutAuthor", newField)
		assertConstraintsForColumn(t, db, "schema_book", "title",
			"schema_book_title_2dfb2dff_like", "schema_book_title_2dfb2dff_uniq")
		// Alter to remove both unique=True and db_index=True (should drop all
		// indexes)
		newField2 := schemaBookWithoutAuthorTitle
		newField2.DBIndex = false
		alterSchemaField(t, db, "schema", state, "BookWithoutAuthor", newField2)
		assertConstraintsForColumn(t, db, "schema_book", "title")
	})
}

// Ported from Django: tests/schema/tests.py::SchemaTests.test_alter_field_swap_unique_and_db_index_with_charfield
func TestSchemaAlterFieldSwapUniqueAndDBIndexWithCharfield(t *testing.T) {
	djangotest.EachDB(t, nil, func(t *testing.T, db *orm.DB) {
		skipUnlessPostgres(t, db)
		// Create the table and verify initial indexes.
		state := createSchemaBookWithoutAuthor(t, db)
		assertConstraintsForColumn(t, db, "schema_book", "title",
			"schema_book_title_2dfb2dff", "schema_book_title_2dfb2dff_like")
		// Alter to set unique=True and remove db_index=True (should replace the
		// index)
		newField := schemaBookWithoutAuthorTitle
		newField.Unique, newField.DBIndex = true, false
		state = alterSchemaField(t, db, "schema", state, "BookWithoutAuthor", newField)
		assertConstraintsForColumn(t, db, "schema_book", "title",
			"schema_book_title_2dfb2dff_like", "schema_book_title_2dfb2dff_uniq")
		// Alter to set db_index=True and remove unique=True (should restore
		// index)
		alterSchemaField(t, db, "schema", state, "BookWithoutAuthor", schemaBookWithoutAuthorTitle)
		assertConstraintsForColumn(t, db, "schema_book", "title",
			"schema_book_title_2dfb2dff", "schema_book_title_2dfb2dff_like")
	})
}

// Ported from Django: tests/schema/tests.py::SchemaTests.test_alter_field_add_db_index_to_charfield_with_unique
func TestSchemaAlterFieldAddDBIndexToCharfieldWithUnique(t *testing.T) {
	djangotest.EachDB(t, nil, func(t *testing.T, db *orm.DB) {
		skipUnlessPostgres(t, db)
		// Create the table and verify initial indexes.
		state := createSchemaModel(t, db, "schema", "Tag", schemaTagFields...)
		assertConstraintsForColumn(t, db, "schema_tag", "slug",
			"schema_tag_slug_2c418ba3_like", "schema_tag_slug_key")
		// Alter to add db_index=True
		slug := schemaTagFields[2]
		newField := slug
		newField.DBIndex = true
		state = alterSchemaField(t, db, "schema", state, "Tag", newField)
		assertConstraintsForColumn(t, db, "schema_tag", "slug",
			"schema_tag_slug_2c418ba3_like", "schema_tag_slug_key")
		// Alter to remove db_index=True
		alterSchemaField(t, db, "schema", state, "Tag", slug)
		assertConstraintsForColumn(t, db, "schema_tag", "slug",
			"schema_tag_slug_2c418ba3_like", "schema_tag_slug_key")
	})
}

// Ported from Django: tests/schema/tests.py::SchemaTests.test_alter_field_add_index_to_integerfield
func TestSchemaAlterFieldAddIndexToIntegerfield(t *testing.T) {
	djangotest.EachDB(t, nil, func(t *testing.T, db *orm.DB) {
		// Create the table and verify no initial indexes.
		state := createSchemaModel(t, db, "schema", "Author", schemaAuthorFields...)
		assertConstraintsForColumn(t, db, "schema_author", "weight")

		// Alter to add db_index=True and create index.
		oldField := schemaAuthorFields[3]
		newField := oldField
		newField.DBIndex = true
		state = alterSchemaField(t, db, "schema", state, "Author", newField)
		assertConstraintsForColumn(t, db, "schema_author", "weight", "schema_author_weight_587740f9")

		// Remove db_index=True to drop index.
		alterSchemaField(t, db, "schema", state, "Author", oldField)
		assertConstraintsForColumn(t, db, "schema_author", "weight")
	})
}

// Ported from Django: tests/schema/tests.py::SchemaTests.test_indexed_charfield_to_textfield
func TestSchemaIndexedCharfieldToTextfield(t *testing.T) {
	djangotest.EachDB(t, nil, func(t *testing.T, db *orm.DB) {
		skipUnlessPostgres(t, db)
		field1 := migrations.FieldState{Name: "Field1", Column: "field1", Kind: orm.KindChar, MaxLength: 10, DBIndex: true}
		state := createSchemaModel(t, db, "schema", "SimpleModel", idField, field1)
		want := []string{"schema_simplemodel_field1_f07a3d6a", "schema_simplemodel_field1_f07a3d6a_like"}
		assertConstraintsForColumn(t, db, "schema_simplemodel", "field1", want...)
		// Change to TextField.
		state = alterSchemaField(t, db, "schema", state, "SimpleModel",
			migrations.FieldState{Name: "Field1", Column: "field1", Kind: orm.KindText, DBIndex: true})
		assertConstraintsForColumn(t, db, "schema_simplemodel", "field1", want...)
		// Change back to CharField.
		alterSchemaField(t, db, "schema", state, "SimpleModel", field1)
		assertConstraintsForColumn(t, db, "schema_simplemodel", "field1", want...)
	})
}

// Ported from Django: tests/schema/tests.py::SchemaTests.test_text_field_with_db_index
func TestSchemaTextFieldWithDBIndex(t *testing.T) {
	djangotest.EachDB(t, nil, func(t *testing.T, db *orm.DB) {
		createSchemaModel(t, db, "schema", "AuthorTextFieldWithIndex", idField,
			migrations.FieldState{Name: "TextField", Column: "text_field", Kind: orm.KindText, DBIndex: true})
		// The text_field index is present if the database supports it.
		djangotest.AssertIndexExists(t, db, "schema_authortextfieldwithindex", "text_field")
	})
}

// Ported from Django: tests/schema/tests.py::SchemaTests.test_add_remove_index
func TestSchemaAddRemoveIndex(t *testing.T) {
	djangotest.EachDB(t, nil, func(t *testing.T, db *orm.DB) {
		// Create the table
		state := createSchemaModel(t, db, "schema", "Author", schemaAuthorFields...)
		// Ensure the table is there and has no index
		djangotest.AssertIndexNotExists(t, db, "schema_author", "title")
		// Add the index
		index := migrations.Index{Fields: []string{"Name"}, Name: "author_title_idx"}
		state, _ = addSchemaIndex(t, db, state, "Author", index)
		djangotest.AssertIndexExists(t, db, "schema_author", "name")
		// Drop the index
		applyOps(t, db, "schema", state, migrations.RemoveIndex{Model: "Author", Name: index.Name})
		djangotest.AssertIndexNotExists(t, db, "schema_author", "name")
	})
}

// Ported from Django: tests/schema/tests.py::SchemaTests.test_remove_db_index_doesnt_remove_custom_indexes
func TestSchemaRemoveDBIndexDoesntRemoveCustomIndexes(t *testing.T) {
	djangotest.EachDB(t, nil, func(t *testing.T, db *orm.DB) {
		const table = "schema_authorwithindexedname"
		name := migrations.FieldState{Name: "Name", Column: "name", Kind: orm.KindChar, MaxLength: 255, DBIndex: true}
		state := createSchemaModel(t, db, "schema", "AuthorWithIndexedName", idField, name)
		// Ensure the table has its index
		djangotest.AssertIndexExists(t, db, table, "name")

		// Add the custom index
		index := migrations.Index{Fields: []string{"-Name"}, Name: "author_name_idx"}
		authorIndexName := index.Name
		maxNameLength := 200
		if isPostgres(db) {
			maxNameLength = 63
		}
		dbIndexName := orm.CreateIndexName(table, []string{"name"}, "", maxNameLength)
		state, _ = addSchemaIndex(t, db, state, "AuthorWithIndexedName", index)
		djangotest.AssertConstraintExists(t, db, table, authorIndexName)
		djangotest.AssertConstraintExists(t, db, table, dbIndexName)
		// Change name field to db_index=False
		newField := name
		newField.DBIndex = false
		state = alterSchemaField(t, db, "schema", state, "AuthorWithIndexedName", newField)
		djangotest.AssertConstraintNotExists(t, db, table, dbIndexName)
		// The index from Meta.indexes is still in the database.
		djangotest.AssertConstraintExists(t, db, table, authorIndexName)
		// Drop the index
		applyOps(t, db, "schema", state, migrations.RemoveIndex{Model: "AuthorWithIndexedName", Name: index.Name})
	})
}

// Ported from Django: tests/schema/tests.py::SchemaTests.test_remove_indexed_field
func TestSchemaRemoveIndexedField(t *testing.T) {
	djangotest.EachDB(t, nil, func(t *testing.T, db *orm.DB) {
		state := createSchemaModel(t, db, "schema", "AuthorCharFieldWithIndex", idField,
			migrations.FieldState{Name: "CharField", Column: "char_field", Kind: orm.KindChar, MaxLength: 31, DBIndex: true})
		applyOps(t, db, "schema", state, migrations.RemoveField{Model: "AuthorCharFieldWithIndex", Field: "CharField"})
		djangotest.AssertColumnNotExists(t, db, "schema_authorcharfieldwithindex", "char_field")
	})
}

// Ported from Django: tests/schema/tests.py::SchemaTests.test_indexes
func TestSchemaIndexes(t *testing.T) {
	djangotest.EachDB(t, nil, func(t *testing.T, db *orm.DB) {
		// Create the table
		state := createSchemaAuthorBook(t, db)
		// Ensure the table is there and has the right index
		djangotest.AssertIndexExists(t, db, "schema_book", "title")
		// Alter to remove the index
		title := schemaBookFields[2]
		newField := title
		newField.DBIndex = false
		state = alterSchemaField(t, db, "schema", state, "Book", newField)
		// Ensure the table is there and has no index
		djangotest.AssertIndexNotExists(t, db, "schema_book", "title")
		// Alter to re-add the index
		state = alterSchemaField(t, db, "schema", state, "Book", title)
		// Ensure the table is there and has the index again
		djangotest.AssertIndexExists(t, db, "schema_book", "title")
		// Add a unique column, verify that creates an implicit index
		slug := migrations.FieldState{Name: "Slug", Column: "slug", Kind: orm.KindChar, MaxLength: 20, Unique: true}
		state = applyOps(t, db, "schema", state, migrations.AddField{Model: "Book", Field: slug})
		djangotest.AssertUniqueConstraintExists(t, db, "schema_book", "slug")
		// Remove the unique, check the index goes with it
		newField4 := slug
		newField4.Unique = false
		alterSchemaField(t, db, "schema", state, "Book", newField4)
		djangotest.AssertUniqueConstraintNotExists(t, db, "schema_book", "slug")
	})
}

// Ported from Django: tests/schema/tests.py::SchemaTests.test_remove_constraints_capital_letters
//
// Go: Django passes alter_field an old field that differs from the column
// in the database. The port records that old field in the state alone, then
// alters the column from it.
func TestSchemaRemoveConstraintsCapitalLetters(t *testing.T) {
	djangotest.EachDB(t, nil, func(t *testing.T, db *orm.DB) {
		getField := func(f migrations.FieldState) migrations.FieldState {
			f.Name, f.Column = "CamelCase", "CamelCase"
			if f.Kind == 0 {
				f.Kind = orm.KindBigInt
			}
			return f
		}
		field := getField(migrations.FieldState{})
		table := "schema_author"
		column := field.Column
		// alterFrom alters the field from old, which only the state holds, to
		// field.
		alterFrom := func(state *migrations.ProjectState, old migrations.FieldState) *migrations.ProjectState {
			t.Helper()
			oldState := stateForwards(t, "schema", state, migrations.AlterField{Model: "Author", Field: old})
			op := migrations.AlterField{Model: "Author", Field: field}
			next := stateForwards(t, "schema", oldState, op)
			databaseForwards(t, db, "schema", op, oldState, next)
			return next
		}

		state := createSchemaModel(t, db, "schema", "Author", schemaAuthorFields...)
		state = applyOps(t, db, "schema", state, migrations.AddField{Model: "Author", Field: field})

		constraintName := "CamelCaseIndex"
		mustExec(t, db, `CREATE INDEX "`+constraintName+`" ON "`+table+`" ("`+column+`")`)
		djangotest.AssertConstraintExists(t, db, table, constraintName)
		state = alterFrom(state, getField(migrations.FieldState{DBIndex: true}))
		djangotest.AssertConstraintNotExists(t, db, table, constraintName)

		constraintName = "CamelCaseUniqConstraint"
		if isPostgres(db) {
			mustExec(t, db, `ALTER TABLE "`+table+`" ADD CONSTRAINT "`+constraintName+`" UNIQUE ("`+column+`")`)
		} else {
			mustExec(t, db, `CREATE UNIQUE INDEX "`+constraintName+`" ON "`+table+`" ("`+column+`")`)
		}
		djangotest.AssertConstraintExists(t, db, table, constraintName)
		state = alterFrom(state, getField(migrations.FieldState{Unique: true}))
		djangotest.AssertConstraintNotExists(t, db, table, constraintName)

		if isPostgres(db) {
			constraintName = "CamelCaseFKConstraint"
			mustExec(t, db, `ALTER TABLE "`+table+`" ADD CONSTRAINT "`+constraintName+`" FOREIGN KEY ("`+column+`")`+
				` REFERENCES "`+table+`" ("id") DEFERRABLE INITIALLY DEFERRED`)
			djangotest.AssertConstraintExists(t, db, table, constraintName)
			alterFrom(state, getField(fkField("", "", "schema.Author")))
			djangotest.AssertConstraintNotExists(t, db, table, constraintName)
		}
	})
}
