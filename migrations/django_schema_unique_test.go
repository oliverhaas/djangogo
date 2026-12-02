package migrations_test

import (
	"slices"
	"testing"
	"time"

	"github.com/oliverhaas/djangogo/djangotest"
	"github.com/oliverhaas/djangogo/migrations"
	"github.com/oliverhaas/djangogo/orm"
)

// assertNoError fails the test when err is not nil.
func assertNoError(t *testing.T, err error) {
	t.Helper()
	if err != nil {
		t.Fatal(err)
	}
}

// otherConstraints returns the names of the constraints of table other than
// custom whose columns are columns and that match the kind: unique or
// check (the list comprehensions of Django's tests).
func otherConstraints(t *testing.T, db *orm.DB, table, custom string, check bool, columns ...string) []string {
	t.Helper()
	var names []string
	for name, info := range djangotest.Constraints(t, db, table) {
		if name == custom || !slices.Equal(info.Columns, columns) {
			continue
		}
		if check && info.Check || !check && info.Unique {
			names = append(names, name)
		}
	}
	return names
}

// Ported from Django: tests/schema/tests.py::SchemaTests.test_unique
func TestSchemaUnique(t *testing.T) {
	djangotest.EachDB(t, nil, func(t *testing.T, db *orm.DB) {
		insert := func(column, title, slug string) error {
			return execSQL(db, `INSERT INTO schema_tag (title, `+column+`) VALUES (?, ?)`, title, slug)
		}
		// Create the table
		state := createSchemaModel(t, db, "schema", "Tag", schemaTagFields...)
		// Ensure the field is unique to begin with
		assertNoError(t, insert("slug", "foo", "foo"))
		assertIntegrityError(t, db, insert("slug", "bar", "foo"), orm.IntegrityUnique)
		mustExec(t, db, `DELETE FROM schema_tag`)
		// Alter the slug field to be non-unique
		slug := migrations.FieldState{Name: "Slug", Column: "slug", Kind: orm.KindSlug, MaxLength: 50, DBIndex: true}
		state = alterSchemaField(t, db, "schema", state, "Tag", slug)
		// Ensure the field is no longer unique
		assertNoError(t, insert("slug", "foo", "foo"))
		assertNoError(t, insert("slug", "bar", "foo"))
		mustExec(t, db, `DELETE FROM schema_tag`)
		// Alter the slug field to be unique
		slug.Unique, slug.DBIndex = true, false
		state = alterSchemaField(t, db, "schema", state, "Tag", slug)
		// Ensure the field is unique again
		assertNoError(t, insert("slug", "foo", "foo"))
		assertIntegrityError(t, db, insert("slug", "bar", "foo"), orm.IntegrityUnique)
		mustExec(t, db, `DELETE FROM schema_tag`)
		// Rename the field
		applyOps(t, db, "schema", state, migrations.RenameField{Model: "Tag", OldName: "Slug", NewName: "Slug2"})
		// Ensure the field is still unique
		assertNoError(t, insert("slug2", "foo", "foo"))
		assertIntegrityError(t, db, insert("slug2", "bar", "foo"), orm.IntegrityUnique)
	})
}

// Ported from Django: tests/schema/tests.py::SchemaTests.test_unique_together
func TestSchemaUniqueTogether(t *testing.T) {
	djangotest.EachDB(t, nil, func(t *testing.T, db *orm.DB) {
		insert := func(year int, slug string) error {
			return execSQL(db, `INSERT INTO schema_uniquetest (year, slug) VALUES (?, ?)`, year, slug)
		}
		together := [][]string{{"Year", "Slug"}}
		// Create the table
		state := applyOps(t, db, "schema", migrations.NewProjectState(), migrations.CreateModel{
			Name: "UniqueTest", Fields: schemaUniqueTestFields, UniqueTogether: together,
		})
		// Ensure the fields are unique to begin with
		assertNoError(t, insert(2012, "foo"))
		assertNoError(t, insert(2011, "foo"))
		assertNoError(t, insert(2011, "bar"))
		assertIntegrityError(t, db, insert(2012, "foo"), orm.IntegrityUnique)
		mustExec(t, db, `DELETE FROM schema_uniquetest`)
		// Alter the model to its non-unique-together companion
		state = applyOps(t, db, "schema", state, migrations.AlterUniqueTogether{Name: "UniqueTest"})
		// Ensure the fields are no longer unique
		assertNoError(t, insert(2012, "foo"))
		assertNoError(t, insert(2012, "foo"))
		mustExec(t, db, `DELETE FROM schema_uniquetest`)
		// Alter it back
		applyOps(t, db, "schema", state, migrations.AlterUniqueTogether{Name: "UniqueTest", UniqueTogether: together})
		// Ensure the fields are unique again
		assertNoError(t, insert(2012, "foo"))
		assertIntegrityError(t, db, insert(2012, "foo"), orm.IntegrityUnique)
	})
}

// Ported from Django: tests/schema/tests.py::SchemaTests.test_unique_together_with_fk
func TestSchemaUniqueTogetherWithFK(t *testing.T) {
	djangotest.EachDB(t, nil, func(t *testing.T, db *orm.DB) {
		// Create the table
		state := createSchemaAuthorBook(t, db)
		// Add the unique_together constraint
		together := [][]string{{"Author", "Title"}}
		state = applyOps(t, db, "schema", state, migrations.AlterUniqueTogether{Name: "Book", UniqueTogether: together})
		djangotest.AssertUniqueConstraintExists(t, db, "schema_book", "author_id", "title")
		// Alter it back
		applyOps(t, db, "schema", state, migrations.AlterUniqueTogether{Name: "Book"})
		djangotest.AssertUniqueConstraintNotExists(t, db, "schema_book", "author_id", "title")
	})
}

// Ported from Django: tests/schema/tests.py::SchemaTests.test_unique_together_with_fk_with_existing_index
func TestSchemaUniqueTogetherWithFKWithExistingIndex(t *testing.T) {
	djangotest.EachDB(t, nil, func(t *testing.T, db *orm.DB) {
		// Create the tables
		state := applyOps(t, db, "schema", migrations.NewProjectState(),
			migrations.CreateModel{Name: "Author", Fields: schemaAuthorFields},
			migrations.CreateModel{Name: "BookWithoutAuthor", Table: "schema_book", Fields: []migrations.FieldState{
				idField,
				{Name: "Title", Column: "title", Kind: orm.KindChar, MaxLength: 100, DBIndex: true},
				{Name: "PubDate", Column: "pub_date", Kind: orm.KindDateTime},
			}},
			migrations.AddField{Model: "BookWithoutAuthor", Field: fkField("Author", "author_id", "schema.Author")},
		)
		// Add the unique_together constraint
		together := [][]string{{"Author", "Title"}}
		state = applyOps(t, db, "schema", state,
			migrations.AlterUniqueTogether{Name: "BookWithoutAuthor", UniqueTogether: together})
		djangotest.AssertUniqueConstraintExists(t, db, "schema_book", "author_id", "title")
		// Alter it back
		applyOps(t, db, "schema", state, migrations.AlterUniqueTogether{Name: "BookWithoutAuthor"})
		djangotest.AssertUniqueConstraintNotExists(t, db, "schema_book", "author_id", "title")
	})
}

// testComposedConstraintWithFK adds constraint to Book and removes it again,
// Django's _test_composed_constraint_with_fk.
func testComposedConstraintWithFK(t *testing.T, constraint orm.Constraint) {
	t.Helper()
	djangotest.EachDB(t, nil, func(t *testing.T, db *orm.DB) {
		state := createSchemaAuthorBook(t, db)
		state, _ = addSchemaConstraint(t, db, "schema", state, "Book", constraint)
		djangotest.AssertConstraintExists(t, db, "schema_book", constraint.ConstraintName())
		removeSchemaConstraint(t, db, "schema", state, "Book", constraint.ConstraintName())
		djangotest.AssertConstraintNotExists(t, db, "schema_book", constraint.ConstraintName())
	})
}

// Ported from Django: tests/schema/tests.py::SchemaTests.test_composed_check_constraint_with_fk
func TestSchemaComposedCheckConstraintWithFK(t *testing.T) {
	testComposedConstraintWithFK(t, orm.CheckConstraint{Condition: orm.Q("author__gt", 0), Name: "book_author_check"})
}

// Ported from Django: tests/schema/tests.py::SchemaTests.test_composed_constraint_with_fk
func TestSchemaComposedConstraintWithFK(t *testing.T) {
	testComposedConstraintWithFK(t, orm.UniqueConstraint{Fields: []string{"Author", "Title"}, Name: "book_author_title_uniq"})
}

// Ported from Django: tests/schema/tests.py::SchemaTests.test_check_constraint_exact_jsonfield
func TestSchemaCheckConstraintExactJSONField(t *testing.T) {
	djangotest.EachDB(t, nil, func(t *testing.T, db *orm.DB) {
		state := createSchemaModel(t, db, "schema", "JSONConstraintModel",
			idField, migrations.FieldState{Name: "Data", Column: "data", Kind: orm.KindJSON})
		constraintName := "check_only_stable_version"
		constraint := orm.CheckConstraint{Condition: orm.Q("data__version", "stable"), Name: constraintName}
		addSchemaConstraint(t, db, "schema", state, "JSONConstraintModel", constraint)
		djangotest.AssertConstraintExists(t, db, "schema_jsonconstraintmodel", constraintName)
		insert := func(data string) error {
			return execSQL(db, `INSERT INTO schema_jsonconstraintmodel (data) VALUES (?)`, data)
		}
		assertIntegrityError(t, db, insert(`{"release": "5.0.2dev", "version": "dev"}`), orm.IntegrityCheck)
		assertNoError(t, insert(`{"release": "5.0.3", "version": "stable"}`))
	})
}

// Ported from Django: tests/schema/tests.py::SchemaTests.test_check_constraint_timedelta_param
func TestSchemaCheckConstraintTimedeltaParam(t *testing.T) {
	djangotest.EachDB(t, nil, func(t *testing.T, db *orm.DB) {
		state := createSchemaModel(t, db, "schema", "DurationModel",
			idField, migrations.FieldState{Name: "Duration", Column: "duration", Kind: orm.KindDuration})
		constraintName := "duration_gte_5_minutes"
		constraint := orm.CheckConstraint{Condition: orm.Q("duration__gt", 5*time.Minute), Name: constraintName}
		addSchemaConstraint(t, db, "schema", state, "DurationModel", constraint)
		djangotest.AssertConstraintExists(t, db, "schema_durationmodel", constraintName)
		insert := func(d time.Duration) error {
			// SQLite stores a duration as microseconds, as Django does.
			var value any = d
			if db.Dialect().Name() == "sqlite" {
				value = d.Microseconds()
			}
			return execSQL(db, `INSERT INTO schema_durationmodel (duration) VALUES (?)`, value)
		}
		assertIntegrityError(t, db, insert(4*time.Minute), orm.IntegrityCheck)
		assertNoError(t, insert(10*time.Minute))
	})
}

// Ported from Django: tests/schema/tests.py::SchemaTests.test_remove_field_check_does_not_remove_meta_constraints
func TestSchemaRemoveFieldCheckDoesNotRemoveMetaConstraints(t *testing.T) {
	djangotest.EachDB(t, nil, func(t *testing.T, db *orm.DB) {
		state := createSchemaModel(t, db, "schema", "Author", schemaAuthorFields...)
		// Add the custom check constraint
		constraint := orm.CheckConstraint{Condition: orm.Q("height__gte", 0), Name: "author_height_gte_0_check"}
		custom := constraint.Name
		state, _ = addSchemaConstraint(t, db, "schema", state, "Author", constraint)
		// Ensure the constraints exist
		djangotest.AssertConstraintExists(t, db, "schema_author", custom)
		djangotest.AssertEqual(t, len(otherConstraints(t, db, "schema_author", custom, true, "height")), 1)
		// Alter the column to remove field check
		newField := migrations.FieldState{Name: "Height", Column: "height", Kind: orm.KindInt, Null: true, Blank: true}
		state = alterSchemaField(t, db, "schema", state, "Author", newField)
		djangotest.AssertConstraintExists(t, db, "schema_author", custom)
		djangotest.AssertEqual(t, len(otherConstraints(t, db, "schema_author", custom, true, "height")), 0)
		// Alter the column to re-add field check
		state = alterSchemaField(t, db, "schema", state, "Author", schemaAuthorHeight)
		djangotest.AssertConstraintExists(t, db, "schema_author", custom)
		djangotest.AssertEqual(t, len(otherConstraints(t, db, "schema_author", custom, true, "height")), 1)
		// Drop the check constraint
		removeSchemaConstraint(t, db, "schema", state, "Author", custom)
	})
}

// Ported from Django: tests/schema/tests.py::SchemaTests.test_remove_field_unique_does_not_remove_meta_constraints
func TestSchemaRemoveFieldUniqueDoesNotRemoveMetaConstraints(t *testing.T) {
	djangotest.EachDB(t, nil, func(t *testing.T, db *orm.DB) {
		table := "schema_authorwithuniquename"
		state := createSchemaModel(t, db, "schema", "AuthorWithUniqueName", idField, unique(charField("Name", "name", 255)))
		// Add the custom unique constraint
		constraint := orm.UniqueConstraint{Fields: []string{"Name"}, Name: "author_name_uniq"}
		custom := constraint.Name
		state, _ = addSchemaConstraint(t, db, "schema", state, "AuthorWithUniqueName", constraint)
		// Ensure the constraints exist
		djangotest.AssertConstraintExists(t, db, table, custom)
		djangotest.AssertEqual(t, len(otherConstraints(t, db, table, custom, false, "name")), 1)
		// Alter the column to remove field uniqueness
		state = alterSchemaField(t, db, "schema", state, "AuthorWithUniqueName", charField("Name", "name", 255))
		djangotest.AssertConstraintExists(t, db, table, custom)
		djangotest.AssertEqual(t, len(otherConstraints(t, db, table, custom, false, "name")), 0)
		// Alter the column to re-add field uniqueness
		state = alterSchemaField(t, db, "schema", state, "AuthorWithUniqueName", unique(charField("Name", "name", 255)))
		djangotest.AssertConstraintExists(t, db, table, custom)
		djangotest.AssertEqual(t, len(otherConstraints(t, db, table, custom, false, "name")), 1)
		// Drop the unique constraint
		removeSchemaConstraint(t, db, "schema", state, "AuthorWithUniqueName", custom)
	})
}

// Ported from Django: tests/schema/tests.py::SchemaTests.test_remove_unique_together_does_not_remove_meta_constraints
func TestSchemaRemoveUniqueTogetherDoesNotRemoveMetaConstraints(t *testing.T) {
	djangotest.EachDB(t, nil, func(t *testing.T, db *orm.DB) {
		table := "schema_authorwithuniquenameandbirthday"
		together := [][]string{{"Name", "Birthday"}}
		state := applyOps(t, db, "schema", migrations.NewProjectState(), migrations.CreateModel{
			Name: "AuthorWithUniqueNameAndBirthday", UniqueTogether: together, Fields: []migrations.FieldState{
				idField, charField("Name", "name", 255), {Name: "Birthday", Column: "birthday", Kind: orm.KindDate},
			},
		})
		// Add the custom unique constraint
		constraint := orm.UniqueConstraint{Fields: []string{"Name", "Birthday"}, Name: "author_name_birthday_uniq"}
		custom := constraint.Name
		state, _ = addSchemaConstraint(t, db, "schema", state, "AuthorWithUniqueNameAndBirthday", constraint)
		// Ensure the constraints exist
		djangotest.AssertConstraintExists(t, db, table, custom)
		djangotest.AssertEqual(t, len(otherConstraints(t, db, table, custom, false, "name", "birthday")), 1)
		// Remove unique together
		state = applyOps(t, db, "schema", state, migrations.AlterUniqueTogether{Name: "AuthorWithUniqueNameAndBirthday"})
		djangotest.AssertConstraintExists(t, db, table, custom)
		djangotest.AssertEqual(t, len(otherConstraints(t, db, table, custom, false, "name", "birthday")), 0)
		// Re-add unique together
		state = applyOps(t, db, "schema", state,
			migrations.AlterUniqueTogether{Name: "AuthorWithUniqueNameAndBirthday", UniqueTogether: together})
		djangotest.AssertConstraintExists(t, db, table, custom)
		djangotest.AssertEqual(t, len(otherConstraints(t, db, table, custom, false, "name", "birthday")), 1)
		// Drop the unique constraint
		removeSchemaConstraint(t, db, "schema", state, "AuthorWithUniqueNameAndBirthday", custom)
	})
}

// Ported from Django: tests/schema/tests.py::SchemaTests.test_remove_ignored_unique_constraint_not_create_fk_index
func TestSchemaRemoveIgnoredUniqueConstraintNotCreateFKIndex(t *testing.T) {
	djangotest.EachDB(t, nil, func(t *testing.T, db *orm.DB) {
		state := createSchemaAuthorBook(t, db)
		constraint := orm.UniqueConstraint{
			Fields:    []string{"Author"},
			Condition: orm.Q("title__in", []string{"tHGttG", "tRatEotU"}),
			Name:      "book_author_condition_uniq",
		}
		// Add unique constraint.
		state, _ = addSchemaConstraint(t, db, "schema", state, "Book", constraint)
		oldConstraints := djangotest.ConstraintsForColumn(t, db, "schema_book", "author_id")
		// Remove unique constraint.
		removeSchemaConstraint(t, db, "schema", state, "Book", constraint.Name)
		newConstraints := djangotest.ConstraintsForColumn(t, db, "schema_book", "author_id")
		// Redundant foreign key index is not added.
		djangotest.AssertEqual(t, len(newConstraints), len(oldConstraints)-1)
	})
}

// No Go counterpart: tests/schema/tests.py::SchemaTests.test_index_together
// alters index_together, which left Meta in Django 5.1. Django keeps the
// schema editor method only for the migrations written before; Go
// migrations have none, and Meta.Indexes declares such an index.
