package migrations_test

import (
	"context"
	"strings"
	"testing"

	"github.com/oliverhaas/djangogo/djangotest"
	"github.com/oliverhaas/djangogo/migrations"
	"github.com/oliverhaas/djangogo/orm"
)

// The models of Django's tests/schema/models.py that the relation tests use,
// beyond Author, Book, Note and Tag.
var (
	schemaBookO2OFields = []migrations.FieldState{
		idField,
		o2oField("Author", "author_id", "schema.Author"),
		{Name: "Title", Column: "title", Kind: orm.KindChar, MaxLength: 100, DBIndex: true},
		{Name: "PubDate", Column: "pub_date", Kind: orm.KindDateTime},
	}
	schemaNodeFields = []migrations.FieldState{
		{Name: "NodeID", Column: "node_id", Kind: orm.KindAuto, PrimaryKey: true},
		nullable(fkField("Parent", "parent_id", "schema.Node")),
	}
)

// o2oField returns a cascading one-to-one field to the model with the given
// label.
func o2oField(name, column, to string) migrations.FieldState {
	f := fkField(name, column, to)
	f.RelKind, f.Unique = orm.RelO2O, true
	return f
}

// insertSchemaBook inserts a row of Django's schema Book into table.
func insertSchemaBook(db *orm.DB, table string, authorID int64, title string) error {
	query := "INSERT INTO " + table + " (author_id, title, pub_date) VALUES ($1, $2, CURRENT_TIMESTAMP)"
	if db.Dialect().Name() == "sqlite" {
		query = strings.NewReplacer("$1", "?", "$2", "?").Replace(query)
	}
	_, err := db.SQL().ExecContext(context.Background(), query, authorID, title)
	return err
}

// assertIntegrityError asserts that err is an integrity error of kind.
func assertIntegrityError(t *testing.T, db *orm.DB, err error, kind orm.IntegrityKind) {
	t.Helper()
	ec, ok := db.Dialect().(orm.ErrorClassifier)
	if err == nil || !ok || ec.ClassifyError(err) != kind {
		t.Errorf("got error %v, want an integrity error of kind %v", err, kind)
	}
}

// insertSchemaAuthorNamed inserts an Author and returns its primary key.
func insertSchemaAuthorNamed(t *testing.T, db *orm.DB, name string) int64 {
	t.Helper()
	query := "INSERT INTO schema_author (name) VALUES ($1) RETURNING id"
	if db.Dialect().Name() == "sqlite" {
		query = "INSERT INTO schema_author (name) VALUES (?) RETURNING id"
	}
	var id int64
	if err := db.SQL().QueryRowContext(context.Background(), query, name).Scan(&id); err != nil {
		t.Fatalf("insert author: %v", err)
	}
	return id
}

// Ported from Django: tests/schema/tests.py::SchemaTests.test_creation_deletion
//
// Go: the schema editor runs each statement at once and keeps no deferred
// SQL, so the check of editor.deferred_sql has no counterpart.
func TestSchemaCreationDeletion(t *testing.T) {
	djangotest.EachDB(t, nil, func(t *testing.T, db *orm.DB) {
		// Create the table
		state := createSchemaModel(t, db, "schema", "Author", schemaAuthorFields...)
		// The table is there
		mustExec(t, db, "SELECT * FROM schema_author")
		// Clean up that table
		applyOps(t, db, "schema", state, migrations.DeleteModel{Name: "Author"})
		// The table is gone
		if _, err := db.SQL().ExecContext(context.Background(), "SELECT * FROM schema_author"); err == nil {
			t.Error("SELECT from the deleted table succeeded")
		}
	})
}

// Ported from Django: tests/schema/tests.py::SchemaTests.test_fk
//
// Go: the migration state must hold the target of a foreign key before the
// table with the key is created, as in a Django migration, so the port
// creates Author before Book.
func TestSchemaFK(t *testing.T) {
	djangotest.EachDB(t, nil, func(t *testing.T, db *orm.DB) {
		// Creating tables, then repointing, works.
		state := applyOps(t, db, "schema", migrations.NewProjectState(),
			migrations.CreateModel{Name: "Author", Fields: schemaAuthorFields},
			migrations.CreateModel{Name: "Book", Fields: schemaBookFields},
			migrations.CreateModel{Name: "Tag", Fields: schemaTagFields},
		)
		// Initial tables are there
		mustExec(t, db, "SELECT * FROM schema_author")
		mustExec(t, db, "SELECT * FROM schema_book")
		// Make sure the FK constraint is present
		err := insertSchemaBook(db, "schema_book", 1, "Much Ado About Foreign Keys")
		assertIntegrityError(t, db, err, orm.IntegrityForeignKey)
		// Repoint the FK constraint
		alterSchemaField(t, db, "schema", state, "Book", fkField("Author", "author_id", "schema.Tag"))
		djangotest.AssertFKExists(t, db, "schema_book", "author_id", "schema_tag", "id")
	})
}

// fkpAuthor is Django's schema.Author of test_fk_to_proxy.
type fkpAuthor struct {
	ID   int64
	Name string `orm:"max_length=255"`
}

// fkpAuthorProxy is Django's schema.AuthorProxy.
type fkpAuthorProxy struct{ fkpAuthor }

// Meta makes fkpAuthorProxy a proxy model.
func (fkpAuthorProxy) Meta() orm.Meta { return orm.Meta{Proxy: true} }

// fkpAuthorRef is Django's schema.AuthorRef.
type fkpAuthorRef struct {
	ID     int64
	Author orm.FK[fkpAuthorProxy] `orm:"on_delete=cascade"`
}

// Ported from Django: tests/schema/tests.py::SchemaTests.test_fk_to_proxy
//
// Go: a proxy model has no migration state, so the state of a foreign key to
// a proxy model refers to its concrete model. The test registers the models
// and creates their tables from the registry.
func TestSchemaFKToProxy(t *testing.T) {
	djangotest.EachDB(t, []any{&fkpAuthor{}, &fkpAuthorProxy{}, &fkpAuthorRef{}}, func(t *testing.T, db *orm.DB) {
		ref, _ := db.Registry().ModelOf(&fkpAuthorRef{})
		author, _ := db.Registry().ModelOf(&fkpAuthor{})
		djangotest.AssertFKExists(t, db, ref.Table(), "author_id", author.Table(), "id")
	})
}

// Ported from Django: tests/schema/tests.py::SchemaTests.test_inline_fk
func TestSchemaInlineFK(t *testing.T) {
	djangotest.EachDB(t, nil, func(t *testing.T, db *orm.DB) {
		// Create some tables.
		state := applyOps(t, db, "schema", migrations.NewProjectState(),
			migrations.CreateModel{Name: "Author", Fields: schemaAuthorFields},
			migrations.CreateModel{Name: "Book", Fields: schemaBookFields},
			migrations.CreateModel{Name: "Note", Fields: schemaNoteFields},
		)
		djangotest.AssertFKNotExists(t, db, "schema_note", "book_id", "schema_book", "id")
		// Add a foreign key from one to the other.
		op := migrations.AddField{Model: "Note", Field: fkField("Book", "book_id", "schema.Book")}
		next := state.Clone()
		if err := op.StateForwards("schema", next); err != nil {
			t.Fatal(err)
		}
		sql, err := schemaIndexSQL(db, state, next, op)
		if err != nil {
			t.Fatal(err)
		}
		applyOps(t, db, "schema", state, op)
		djangotest.AssertFKExists(t, db, "schema_note", "book_id", "schema_book", "id")
		// Creating a FK field with a constraint uses a single statement
		// without a separate ALTER TABLE ... ADD CONSTRAINT.
		for stmt := range strings.SplitSeq(sql, "\n") {
			if strings.HasPrefix(stmt, "ALTER TABLE") && strings.Contains(stmt, "ADD CONSTRAINT") {
				t.Errorf("adding the foreign key ran %q", stmt)
			}
		}
	})
}

// Ported from Django: tests/schema/tests.py::SchemaTests.test_add_inline_fk_update_data
func TestSchemaAddInlineFKUpdateData(t *testing.T) {
	djangotest.EachDB(t, nil, func(t *testing.T, db *orm.DB) {
		state := createSchemaModel(t, db, "schema", "Node", schemaNodeFields...)
		// Add an inline foreign key and update data in the same transaction.
		mustExec(t, db, "INSERT INTO schema_node (parent_id) VALUES (NULL)")
		newField := nullable(fkField("NewParentFK", "new_parent_fk_id", "schema.Node"))
		applyOps(t, db, "schema", state,
			migrations.AddField{Model: "Node", Field: newField},
			migrations.RunSQL{SQL: []string{"UPDATE schema_node SET new_parent_fk_id = (SELECT min(node_id) FROM schema_node)"}},
		)
		djangotest.AssertIndexExists(t, db, "schema_node", "new_parent_fk_id")
	})
}

// Ported from Django: tests/schema/tests.py::SchemaTests.test_add_inline_fk_index_update_data
func TestSchemaAddInlineFKIndexUpdateData(t *testing.T) {
	djangotest.EachDB(t, nil, func(t *testing.T, db *orm.DB) {
		state := createSchemaModel(t, db, "schema", "Node", idField)
		// Add an inline foreign key, update data, and an index in the same
		// transaction.
		mustExec(t, db, "INSERT INTO schema_node (id) VALUES (1)")
		newField := nullable(fkField("NewParentFK", "new_parent_fk_id", "schema.Node"))
		applyOps(t, db, "schema", state,
			migrations.AddField{Model: "Node", Field: newField},
			migrations.RunSQL{SQL: []string{"UPDATE schema_node SET new_parent_fk_id = 1"}},
			migrations.AddIndex{Model: "Node", Index: migrations.Index{
				Name: "new_parent_inline_fk_idx", Fields: []string{"NewParentFK"},
			}},
		)
		djangotest.AssertIndexNameExists(t, db, "schema_node", "new_parent_inline_fk_idx")
	})
}

// Ported from Django: tests/schema/tests.py::SchemaTests.test_char_field_with_db_index_to_fk
func TestSchemaCharFieldWithDBIndexToFK(t *testing.T) {
	djangotest.EachDB(t, nil, func(t *testing.T, db *orm.DB) {
		state := applyOps(t, db, "schema", migrations.NewProjectState(),
			migrations.CreateModel{Name: "Author", Fields: schemaAuthorFields},
			migrations.CreateModel{Name: "AuthorCharFieldWithIndex", Fields: []migrations.FieldState{
				idField,
				{Name: "CharField", Column: "char_field", Kind: orm.KindChar, MaxLength: 31, DBIndex: true},
			}},
		)
		// Change CharField to FK
		newField := fkField("CharField", "char_field_id", "schema.Author")
		newField.Blank = true
		alterSchemaField(t, db, "schema", state, "AuthorCharFieldWithIndex", newField)
		djangotest.AssertFKExists(t, db, "schema_authorcharfieldwithindex", "char_field_id", "schema_author", "id")
	})
}

// Ported from Django: tests/schema/tests.py::SchemaTests.test_text_field_with_db_index_to_fk
func TestSchemaTextFieldWithDBIndexToFK(t *testing.T) {
	djangotest.EachDB(t, nil, func(t *testing.T, db *orm.DB) {
		state := applyOps(t, db, "schema", migrations.NewProjectState(),
			migrations.CreateModel{Name: "Author", Fields: schemaAuthorFields},
			migrations.CreateModel{Name: "AuthorTextFieldWithIndex", Fields: []migrations.FieldState{
				idField,
				{Name: "TextField", Column: "text_field", Kind: orm.KindText, DBIndex: true},
			}},
		)
		// Change TextField to FK
		newField := fkField("TextField", "text_field_id", "schema.Author")
		newField.Blank = true
		alterSchemaField(t, db, "schema", state, "AuthorTextFieldWithIndex", newField)
		djangotest.AssertFKExists(t, db, "schema_authortextfieldwithindex", "text_field_id", "schema_author", "id")
	})
}

// Ported from Django: tests/schema/tests.py::SchemaTests.test_alter_to_fk
func TestSchemaAlterToFK(t *testing.T) {
	djangotest.EachDB(t, nil, func(t *testing.T, db *orm.DB) {
		// Adding a FK constraint for an existing column works.
		state := applyOps(t, db, "schema", migrations.NewProjectState(),
			migrations.CreateModel{Name: "Author", Fields: schemaAuthorFields},
			migrations.CreateModel{Name: "LocalBook", Fields: []migrations.FieldState{
				idField,
				{Name: "Author", Column: "author", Kind: orm.KindInt},
				{Name: "Title", Column: "title", Kind: orm.KindChar, MaxLength: 100, DBIndex: true},
				{Name: "PubDate", Column: "pub_date", Kind: orm.KindDateTime},
			}},
		)
		// Ensure no FK constraint exists
		djangotest.AssertFKNotExists(t, db, "schema_localbook", "author", "schema_author", "id")
		alterSchemaField(t, db, "schema", state, "LocalBook", fkField("Author", "author_id", "schema.Author"))
		djangotest.AssertFKExists(t, db, "schema_localbook", "author_id", "schema_author", "id")
	})
}

// Ported from Django: tests/schema/tests.py::SchemaTests.test_alter_fk
//
// Go: editable=False has no counterpart in the state, so the altered field
// is the same foreign key, which changes nothing.
// SQLite declares a foreign key column integer, PostgreSQL bigint.
func TestSchemaAlterFK(t *testing.T) {
	djangotest.EachDB(t, nil, func(t *testing.T, db *orm.DB) {
		state := createSchemaAuthorBook(t, db)
		fkType := wantColumnType(db, "integer", "bigint")
		// Ensure the field is right to begin with
		djangotest.AssertEqual(t, columnType(t, db, "schema_book", "author_id"), fkType)
		djangotest.AssertFKExists(t, db, "schema_book", "author_id", "schema_author", "id")
		// Alter the FK
		alterSchemaField(t, db, "schema", state, "Book", fkField("Author", "author_id", "schema.Author"))
		djangotest.AssertEqual(t, columnType(t, db, "schema_book", "author_id"), fkType)
		djangotest.AssertFKExists(t, db, "schema_book", "author_id", "schema_author", "id")
	})
}

// Ported from Django: tests/schema/tests.py::SchemaTests.test_alter_fk_to_o2o
//
// Go: SQLite declares a foreign key column integer, PostgreSQL bigint.
func TestSchemaAlterFKToO2O(t *testing.T) {
	djangotest.EachDB(t, nil, func(t *testing.T, db *orm.DB) {
		state := createSchemaAuthorBook(t, db)
		fkType := wantColumnType(db, "integer", "bigint")
		// Ensure the field is right to begin with
		djangotest.AssertEqual(t, columnType(t, db, "schema_book", "author_id"), fkType)
		// Ensure the field is not unique
		author := insertSchemaAuthorNamed(t, db, "Joe")
		for _, title := range []string{"Django 1", "Django 2"} {
			if err := insertSchemaBook(db, "schema_book", author, title); err != nil {
				t.Fatal(err)
			}
		}
		mustExec(t, db, "DELETE FROM schema_book")
		djangotest.AssertFKExists(t, db, "schema_book", "author_id", "schema_author", "id")
		// Alter the ForeignKey to OneToOneField
		alterSchemaField(t, db, "schema", state, "Book", o2oField("Author", "author_id", "schema.Author"))
		djangotest.AssertEqual(t, columnType(t, db, "schema_book", "author_id"), fkType)
		// Ensure the field is unique now
		if err := insertSchemaBook(db, "schema_book", author, "Django 1"); err != nil {
			t.Fatal(err)
		}
		err := insertSchemaBook(db, "schema_book", author, "Django 2")
		assertIntegrityError(t, db, err, orm.IntegrityUnique)
		djangotest.AssertFKExists(t, db, "schema_book", "author_id", "schema_author", "id")
	})
}

// Ported from Django: tests/schema/tests.py::SchemaTests.test_alter_o2o_to_fk
//
// Go: SQLite declares a foreign key column integer, PostgreSQL bigint.
func TestSchemaAlterO2OToFK(t *testing.T) {
	djangotest.EachDB(t, nil, func(t *testing.T, db *orm.DB) {
		state := applyOps(t, db, "schema", migrations.NewProjectState(),
			migrations.CreateModel{Name: "Author", Fields: schemaAuthorFields},
			migrations.CreateModel{Name: "Book", Fields: schemaBookO2OFields},
		)
		fkType := wantColumnType(db, "integer", "bigint")
		// Ensure the field is right to begin with
		djangotest.AssertEqual(t, columnType(t, db, "schema_book", "author_id"), fkType)
		// Ensure the field is unique
		author := insertSchemaAuthorNamed(t, db, "Joe")
		if err := insertSchemaBook(db, "schema_book", author, "Django 1"); err != nil {
			t.Fatal(err)
		}
		err := insertSchemaBook(db, "schema_book", author, "Django 2")
		assertIntegrityError(t, db, err, orm.IntegrityUnique)
		mustExec(t, db, "DELETE FROM schema_book")
		djangotest.AssertFKExists(t, db, "schema_book", "author_id", "schema_author", "id")
		// Alter the OneToOneField to ForeignKey
		alterSchemaField(t, db, "schema", state, "Book", fkField("Author", "author_id", "schema.Author"))
		djangotest.AssertEqual(t, columnType(t, db, "schema_book", "author_id"), fkType)
		// Ensure the field is not unique anymore
		for _, title := range []string{"Django 1", "Django 2"} {
			if err := insertSchemaBook(db, "schema_book", author, title); err != nil {
				t.Fatal(err)
			}
		}
		djangotest.AssertFKExists(t, db, "schema_book", "author_id", "schema_author", "id")
	})
}

// schemaAuthorFKCounts counts the foreign keys to schema_author(id), the
// unique constraints and the other indexes on schema_book.author_id.
func schemaAuthorFKCounts(t *testing.T, db *orm.DB) djangotest.ConstraintCounts {
	t.Helper()
	return djangotest.CountConstraints(t, db, "schema_book", "author_id", "schema_author", "id")
}

// Ported from Django: tests/schema/tests.py::SchemaTests.test_alter_field_fk_to_o2o
func TestSchemaAlterFieldFKToO2O(t *testing.T) {
	djangotest.EachDB(t, nil, func(t *testing.T, db *orm.DB) {
		state := createSchemaAuthorBook(t, db)
		// Check the index is right to begin with.
		djangotest.AssertEqual(t, schemaAuthorFKCounts(t, db), djangotest.ConstraintCounts{FKs: 1, Indexes: 1})
		alterSchemaField(t, db, "schema", state, "Book", o2oField("Author", "author_id", "schema.Author"))
		// The index on ForeignKey is replaced with a unique constraint for
		// OneToOneField.
		djangotest.AssertEqual(t, schemaAuthorFKCounts(t, db), djangotest.ConstraintCounts{FKs: 1, Uniques: 1})
	})
}

// Ported from Django: tests/schema/tests.py::SchemaTests.test_alter_field_o2o_to_fk
func TestSchemaAlterFieldO2OToFK(t *testing.T) {
	djangotest.EachDB(t, nil, func(t *testing.T, db *orm.DB) {
		state := applyOps(t, db, "schema", migrations.NewProjectState(),
			migrations.CreateModel{Name: "Author", Fields: schemaAuthorFields},
			migrations.CreateModel{Name: "Book", Fields: schemaBookO2OFields},
		)
		// Check the unique constraint is right to begin with.
		djangotest.AssertEqual(t, schemaAuthorFKCounts(t, db), djangotest.ConstraintCounts{FKs: 1, Uniques: 1})
		alterSchemaField(t, db, "schema", state, "Book", fkField("Author", "author_id", "schema.Author"))
		// The unique constraint on OneToOneField is replaced with an index
		// for ForeignKey.
		djangotest.AssertEqual(t, schemaAuthorFKCounts(t, db), djangotest.ConstraintCounts{FKs: 1, Indexes: 1})
	})
}

// Ported from Django: tests/schema/tests.py::SchemaTests.test_alter_field_fk_keeps_index
//
// Go: the FOREIGN KEY constraint carries the ON DELETE action, so the change
// of on_delete replaces the constraint. The index stays all the same.
func TestSchemaAlterFieldFKKeepsIndex(t *testing.T) {
	djangotest.EachDB(t, nil, func(t *testing.T, db *orm.DB) {
		state := createSchemaAuthorBook(t, db)
		// Check the index is right to begin with.
		djangotest.AssertEqual(t, schemaAuthorFKCounts(t, db), djangotest.ConstraintCounts{FKs: 1, Indexes: 1})
		// on_delete changed from CASCADE.
		newField := fkField("Author", "author_id", "schema.Author")
		newField.RelOnDelete = orm.OnDeleteProtect
		alterSchemaField(t, db, "schema", state, "Book", newField)
		// The index remains.
		djangotest.AssertEqual(t, schemaAuthorFKCounts(t, db), djangotest.ConstraintCounts{FKs: 1, Indexes: 1})
	})
}

// Ported from Django: tests/schema/tests.py::SchemaTests.test_alter_field_o2o_keeps_unique
func TestSchemaAlterFieldO2OKeepsUnique(t *testing.T) {
	djangotest.EachDB(t, nil, func(t *testing.T, db *orm.DB) {
		state := applyOps(t, db, "schema", migrations.NewProjectState(),
			migrations.CreateModel{Name: "Author", Fields: schemaAuthorFields},
			migrations.CreateModel{Name: "Book", Fields: schemaBookO2OFields},
		)
		// Check the unique constraint is right to begin with.
		djangotest.AssertEqual(t, schemaAuthorFKCounts(t, db), djangotest.ConstraintCounts{FKs: 1, Uniques: 1})
		// on_delete changed from CASCADE.
		newField := o2oField("Author", "author_id", "schema.Author")
		newField.RelOnDelete = orm.OnDeleteProtect
		alterSchemaField(t, db, "schema", state, "Book", newField)
		// The unique constraint remains.
		djangotest.AssertEqual(t, schemaAuthorFKCounts(t, db), djangotest.ConstraintCounts{FKs: 1, Uniques: 1})
	})
}

// Ported from Django: tests/schema/tests.py::SchemaTests.test_alter_field_fk_attributes_noop
//
// Go: the state of a field holds blank but none of editable, error_messages,
// help_text, limit_choices_to, related_name, related_query_name, validators
// and verbose_name, which live on the model. The FOREIGN KEY constraint
// carries the ON DELETE action, so on_delete stays.
func TestSchemaAlterFieldFKAttributesNoop(t *testing.T) {
	djangotest.EachDB(t, nil, func(t *testing.T, db *orm.DB) {
		state := createSchemaAuthorBook(t, db)
		oldField := fkField("Author", "author_id", "schema.Author")
		newField := oldField
		newField.Blank = true
		// No statements run when changing field attributes that don't
		// affect the schema.
		for _, f := range []migrations.FieldState{newField, oldField} {
			op := migrations.AlterField{Model: "Book", Field: f}
			next := state.Clone()
			if err := op.StateForwards("schema", next); err != nil {
				t.Fatal(err)
			}
			sql, err := schemaIndexSQL(db, state, next, op)
			if err != nil {
				t.Fatal(err)
			}
			djangotest.AssertEqual(t, sql, "")
			state = next
		}
	})
}

// Ported from Django: tests/schema/tests.py::SchemaTests.test_alter_fk_checks_deferred_constraints
func TestSchemaAlterFKChecksDeferredConstraints(t *testing.T) {
	djangotest.EachDB(t, nil, func(t *testing.T, db *orm.DB) {
		state := createSchemaModel(t, db, "schema", "Node", schemaNodeFields...)
		mustExec(t, db, "INSERT INTO schema_node (parent_id) VALUES (NULL)")
		applyOps(t, db, "schema", state,
			// Update the parent FK to create a deferred constraint check.
			migrations.RunSQL{SQL: []string{"UPDATE schema_node SET parent_id = (SELECT min(node_id) FROM schema_node)"}},
			migrations.AlterField{Model: "Node", Field: fkField("Parent", "parent_id", "schema.Node")},
		)
	})
}

// Ported from Django: tests/schema/tests.py::SchemaTests.test_alter_null_with_default_value_deferred_constraints
func TestSchemaAlterNullWithDefaultValueDeferredConstraints(t *testing.T) {
	djangotest.EachDB(t, nil, func(t *testing.T, db *orm.DB) {
		title := migrations.FieldState{Name: "Title", Column: "title", Kind: orm.KindChar, MaxLength: 50, Null: true}
		description := migrations.FieldState{Name: "Description", Column: "description", Kind: orm.KindChar, MaxLength: 100, Null: true}
		state := applyOps(t, db, "schema", migrations.NewProjectState(),
			migrations.CreateModel{Name: "Publisher", Fields: []migrations.FieldState{idField}},
			migrations.CreateModel{Name: "Article", Fields: []migrations.FieldState{
				idField, fkField("Publisher", "publisher_id", "schema.Publisher"), title, description,
			}},
		)
		mustExec(t, db, "INSERT INTO schema_publisher (id) VALUES (1)")
		mustExec(t, db, "INSERT INTO schema_article (publisher_id) VALUES (1)")
		newTitle, newDescription := title, description
		newTitle.Null, newTitle.Default = false, ""
		newDescription.Null, newDescription.Default = false, ""
		applyOps(t, db, "schema", state,
			migrations.AlterField{Model: "Article", Field: newTitle},
			migrations.AlterField{Model: "Article", Field: newDescription},
		)
	})
}

// schemaLongNameFields are the fields of Django's
// schema.AuthorWithEvenLongerName and schema.BookWithLongName.
var (
	schemaAuthorWithEvenLongerNameFields = []migrations.FieldState{
		idField,
		{Name: "Name", Column: "name", Kind: orm.KindChar, MaxLength: 255},
		{Name: "Height", Column: "height", Kind: orm.KindPositiveInt, Null: true, Blank: true},
	}
	schemaBookWithLongNameFields = []migrations.FieldState{
		idField,
		fkField("AuthorForeignKeyWithReallyLongFieldName", "author_foreign_key_with_really_long_field_name_id",
			"schema.AuthorWithEvenLongerName"),
	}
)

// createSchemaLongNames creates the tables of AuthorWithEvenLongerName and
// BookWithLongName.
func createSchemaLongNames(t *testing.T, db *orm.DB) *migrations.ProjectState {
	t.Helper()
	return applyOps(t, db, "schema", migrations.NewProjectState(),
		migrations.CreateModel{Name: "AuthorWithEvenLongerName", Fields: schemaAuthorWithEvenLongerNameFields},
		migrations.CreateModel{Name: "BookWithLongName", Fields: schemaBookWithLongNameFields},
	)
}

// Ported from Django: tests/schema/tests.py::SchemaTests.test_add_foreign_key_long_names
func TestSchemaAddForeignKeyLongNames(t *testing.T) {
	djangotest.EachDB(t, nil, func(t *testing.T, db *orm.DB) {
		// Create the initial tables
		state := createSchemaLongNames(t, db)
		// Add a second FK, this would fail due to long ref name before the fix
		column := "author_other_really_long_named_i_mean_so_long_fk_id"
		applyOps(t, db, "schema", state, migrations.AddField{Model: "BookWithLongName", Field: fkField(
			"AuthorOtherReallyLongNamedIMeanSoLongFK", column, "schema.AuthorWithEvenLongerName")})
		djangotest.AssertFKExists(t, db, "schema_bookwithlongname", column, "schema_authorwithevenlongername", "id")
	})
}

// Ported from Django: tests/schema/tests.py::SchemaTests.test_add_foreign_key_quoted_db_table
func TestSchemaAddForeignKeyQuotedDBTable(t *testing.T) {
	djangotest.EachDB(t, nil, func(t *testing.T, db *orm.DB) {
		applyOps(t, db, "schema", migrations.NewProjectState(),
			migrations.CreateModel{Name: "Author", Table: `"table_author_double_quoted"`, Fields: []migrations.FieldState{idField}},
			migrations.CreateModel{Name: "Book", Fields: []migrations.FieldState{
				idField, fkField("Author", "author_id", "schema.Author"),
			}},
		)
		djangotest.AssertFKExists(t, db, "schema_book", "author_id", "table_author_double_quoted", "id")
	})
}

// Ported from Django: tests/schema/tests.py::SchemaTests.test_foreign_key_index_long_names_regression
func TestSchemaForeignKeyIndexLongNamesRegression(t *testing.T) {
	djangotest.EachDB(t, nil, func(t *testing.T, db *orm.DB) {
		// Create the table
		createSchemaLongNames(t, db)
		// Ensure the table is there and has an index on the column
		djangotest.AssertIndexExists(t, db, "schema_bookwithlongname", "author_foreign_key_with_really_long_field_name_id")
	})
}

// Ported from Django: tests/schema/tests.py::SchemaTests.test_unique_no_unnecessary_fk_drops
//
// Go: Django skips the test on SQLite, which remakes the table.
func TestSchemaUniqueNoUnnecessaryFKDrops(t *testing.T) {
	djangotest.EachDB(t, nil, func(t *testing.T, db *orm.DB) {
		if db.Dialect().Name() == "sqlite" {
			t.Skip("SQLite naively remakes the table on field alteration.")
		}
		name := migrations.FieldState{Name: "Name", Column: "name", Kind: orm.KindChar, MaxLength: 254, Unique: true}
		state := applyOps(t, db, "schema", migrations.NewProjectState(),
			migrations.CreateModel{Name: "Author", Fields: []migrations.FieldState{idField, name}},
			migrations.CreateModel{Name: "Book", Fields: []migrations.FieldState{
				idField, fkField("Author", "author_id", "schema.Author"),
			}},
		)
		newField := name
		newField.MaxLength = 255
		op := migrations.AlterField{Model: "Author", Field: newField}
		sql, err := schemaIndexSQL(db, state, stateForwards(t, "schema", state, op), op)
		if err != nil {
			t.Fatal(err)
		}
		// One SQL statement is executed to alter the field.
		if stmts := strings.Split(sql, "\n"); len(stmts) != 1 {
			t.Errorf("altering the field ran %d statements: %q", len(stmts), stmts)
		}
	})
}
