package migrations_test

import (
	"strings"
	"testing"

	"github.com/oliverhaas/djangogo/djangotest"
	"github.com/oliverhaas/djangogo/migrations"
	"github.com/oliverhaas/djangogo/orm"
)

// authorWithDBTableComment is Django's author_with_db_table_comment.
var authorWithDBTableComment = variant(authorEmpty, func(m *migrations.ModelState) {
	m.TableComment = "Table comment"
})

// isPostgres reports whether db speaks PostgreSQL, the dialect that stores
// comments.
func isPostgres(db *orm.DB) bool { return db.Dialect().Name() == "postgres" }

// Ported from Django: tests/migrations/test_operations.py::OperationTests.test_alter_model_table_comment
//
// Go: Django skips the test without supports_comments. The port checks the
// description and the state on both dialects and the database on PostgreSQL.
// The writer test below covers the deconstruction.
func TestAlterModelTableComment(t *testing.T) {
	djangotest.EachDB(t, nil, func(t *testing.T, db *orm.DB) {
		const app = "test_almotaco"
		projectState := setUpTestModel(t, db, app, testModelOptions{})
		ponyTable := app + "_pony"
		// Add table comment.
		operation := migrations.AlterModelTableComment{Name: "Pony", TableComment: "Custom pony comment"}
		djangotest.AssertEqual(t, operation.Describe(), "Alter Pony table comment")
		djangotest.AssertEqual(t, migrations.FormattedDescription(operation), "~ Alter Pony table comment")
		djangotest.AssertEqual(t, operation.NameFragment(), "alter_pony_table_comment")
		newState := stateForwards(t, app, projectState, operation)
		djangotest.AssertEqual(t, modelOf(t, newState, app, "Pony").TableComment, "Custom pony comment")
		if !isPostgres(db) {
			return
		}
		djangotest.AssertTableCommentNotExists(t, db, ponyTable)
		databaseForwards(t, db, app, operation, projectState, newState)
		djangotest.AssertTableComment(t, db, ponyTable, "Custom pony comment")
		// Reversal.
		databaseBackwards(t, db, app, operation, newState, projectState)
		djangotest.AssertTableCommentNotExists(t, db, ponyTable)
	})
}

// Ported from Django: tests/migrations/test_optimizer.py::OptimizerTests.test_create_alter_model_table_comment
func TestOptimizerCreateAlterModelTableComment(t *testing.T) {
	assertOptimizesTo(t, []migrations.Operation{
		migrations.CreateModel{Name: "Foo"},
		migrations.AlterModelTableComment{Name: "Foo", TableComment: "A lovely table."},
	}, []migrations.Operation{
		migrations.CreateModel{Name: "Foo", TableComment: "A lovely table."},
	})
}

// No Django test exists: a later AlterModelTableComment or a DeleteModel of
// the same model replaces an AlterModelTableComment, as Django's
// ModelOptionOperation.reduce does.
func TestOptimizerAlterModelTableCommentReplaced(t *testing.T) {
	assertOptimizesTo(t, []migrations.Operation{
		migrations.AlterModelTableComment{Name: "Foo", TableComment: "First."},
		migrations.AlterModelTableComment{Name: "Foo", TableComment: "Second."},
	}, []migrations.Operation{
		migrations.AlterModelTableComment{Name: "Foo", TableComment: "Second."},
	})
	assertOptimizesTo(t, []migrations.Operation{
		migrations.AlterModelTableComment{Name: "Foo", TableComment: "First."},
		migrations.DeleteModel{Name: "Foo"},
	}, []migrations.Operation{
		migrations.DeleteModel{Name: "Foo"},
	})
}

// Ported from Django: tests/migrations/test_autodetector.py::AutodetectorTests.test_alter_db_table_comment_add
func TestAlterDBTableCommentAdd(t *testing.T) {
	changes := getChanges(t, models{authorEmpty}, models{authorWithDBTableComment}, nil)
	assertNumberMigrations(t, changes, "testapp", 1)
	assertOperationTypes(t, changes, "testapp", 0, "AlterModelTableComment")
	djangotest.AssertEqual(t, operationAt[migrations.AlterModelTableComment](t, changes, "testapp", 0, 0),
		migrations.AlterModelTableComment{Name: "Author", TableComment: "Table comment"})
}

// Ported from Django: tests/migrations/test_autodetector.py::AutodetectorTests.test_alter_db_table_comment_change
func TestAlterDBTableCommentChange(t *testing.T) {
	authorWithNewDBTableComment := variant(authorEmpty, func(m *migrations.ModelState) {
		m.TableComment = "New table comment"
	})
	changes := getChanges(t, models{authorWithDBTableComment}, models{authorWithNewDBTableComment}, nil)
	assertNumberMigrations(t, changes, "testapp", 1)
	assertOperationTypes(t, changes, "testapp", 0, "AlterModelTableComment")
	djangotest.AssertEqual(t, operationAt[migrations.AlterModelTableComment](t, changes, "testapp", 0, 0),
		migrations.AlterModelTableComment{Name: "Author", TableComment: "New table comment"})
}

// Ported from Django: tests/migrations/test_autodetector.py::AutodetectorTests.test_alter_db_table_comment_remove
func TestAlterDBTableCommentRemove(t *testing.T) {
	changes := getChanges(t, models{authorWithDBTableComment}, models{authorEmpty}, nil)
	assertNumberMigrations(t, changes, "testapp", 1)
	assertOperationTypes(t, changes, "testapp", 0, "AlterModelTableComment")
	djangotest.AssertEqual(t, operationAt[migrations.AlterModelTableComment](t, changes, "testapp", 0, 0),
		migrations.AlterModelTableComment{Name: "Author"})
}

// Ported from Django: tests/migrations/test_autodetector.py::AutodetectorTests.test_alter_db_table_comment_no_changes
func TestAlterDBTableCommentNoChanges(t *testing.T) {
	changes := getChanges(t, models{authorWithDBTableComment}, models{authorWithDBTableComment}, nil)
	assertNumberMigrations(t, changes, "testapp", 0)
}

// No Django test exists: a changed db_comment makes the autodetector alter
// the field, and a new model carries its table comment in CreateModel.
func TestAutodetectorDBComment(t *testing.T) {
	commented := variant(authorName, func(m *migrations.ModelState) {
		m.Fields[1].DBComment = "Column comment"
	})
	changes := getChanges(t, models{authorName}, models{commented}, nil)
	assertNumberMigrations(t, changes, "testapp", 1)
	assertOperationTypes(t, changes, "testapp", 0, "AlterField")
	djangotest.AssertEqual(t,
		operationAt[migrations.AlterField](t, changes, "testapp", 0, 0).Field.DBComment, "Column comment")

	changes = getChanges(t, models{}, models{authorWithDBTableComment}, nil)
	assertOperationTypes(t, changes, "testapp", 0, "CreateModel")
	djangotest.AssertEqual(t,
		operationAt[migrations.CreateModel](t, changes, "testapp", 0, 0).TableComment, "Table comment")
}

// No Django test exists: the writer writes table and column comments.
func TestWriteComments(t *testing.T) {
	m := migrations.Migration{
		App: "migrations", Name: "0001_initial", Initial: true,
		Operations: []migrations.Operation{
			migrations.CreateModel{Name: "Pony", Fields: []migrations.FieldState{
				idField,
				{Name: "Name", Column: "name", Kind: orm.KindChar, MaxLength: 20, DBComment: "The name"},
			}, TableComment: "Ponies"},
			migrations.AlterModelTableComment{Name: "Pony", TableComment: "Custom pony comment"},
			migrations.AlterModelTableComment{Name: "Pony"},
		},
	}
	src, err := migrations.RenderMigration("migrations", m)
	djangotest.AssertEqual(t, err, nil)
	assertContains(t, src, `DBComment: "The name"`)
	assertContains(t, src, "\t\t\t\tTableComment: \"Ponies\",\n\t\t\t},")
	assertContains(t, src, `migrations.AlterModelTableComment{Name: "Pony", TableComment: "Custom pony comment"},`)
	assertContains(t, src, `migrations.AlterModelTableComment{Name: "Pony"},`)
}

// commentedModel is a model with a table comment and a column comment.
type commentedModel struct {
	ID   int64
	Name string `orm:"max_length=20;db_comment=The name"`
}

// Meta sets the comment of the table.
func (commentedModel) Meta() orm.Meta { return orm.Meta{TableComment: "Commented models"} }

// No Django test exists: the state of a registered model holds its table
// comment and the comments of its fields.
func TestStateFromRegistryComments(t *testing.T) {
	state := stateFromModels(t, "migrations", &commentedModel{})
	ms := modelOf(t, state, "migrations", "commentedModel")
	djangotest.AssertEqual(t, ms.TableComment, "Commented models")
	djangotest.AssertEqual(t, fieldOf(t, state, "migrations", "commentedModel", "Name").DBComment, "The name")
}

// Ported from Django: tests/schema/tests.py::SchemaTests.test_add_db_comment_charfield
func TestSchemaAddDBCommentCharfield(t *testing.T) {
	djangotest.EachDB(t, nil, func(t *testing.T, db *orm.DB) {
		if !isPostgres(db) {
			return
		}
		comment := "Custom comment"
		state := createSchemaModel(t, db, "schema", "Author", schemaAuthorFields...)
		field := migrations.FieldState{
			Name: "NameWithComment", Column: "name_with_comment", Kind: orm.KindChar, MaxLength: 255,
			DBComment: comment, Default: "",
		}
		applyOps(t, db, "schema", state, migrations.AddField{Model: "Author", Field: field})
		djangotest.AssertColumnComment(t, db, "schema_author", "name_with_comment", comment)
	})
}

// No Go counterpart: tests/schema/tests.py::SchemaTests.test_add_db_comment_generated_field
//
// Go: djangogo has no GeneratedField.

// Ported from Django: tests/schema/tests.py::SchemaTests.test_add_db_comment_and_default_charfield
func TestSchemaAddDBCommentAndDefaultCharfield(t *testing.T) {
	djangotest.EachDB(t, nil, func(t *testing.T, db *orm.DB) {
		if !isPostgres(db) {
			return
		}
		comment := "Custom comment with default"
		state := createSchemaModel(t, db, "schema", "Author", schemaAuthorFields...)
		mustExec(t, db, `INSERT INTO schema_author (name) VALUES (?)`, "Before adding a new field")
		field := migrations.FieldState{
			Name: "NameWithCommentDefault", Column: "name_with_comment_default", Kind: orm.KindChar,
			MaxLength: 255, Default: "Joe Doe", DBComment: comment,
		}
		applyOps(t, db, "schema", state, migrations.AddField{Model: "Author", Field: field})
		djangotest.AssertColumnComment(t, db, "schema_author", "name_with_comment_default", comment)
		djangotest.AssertEqual(t, queryInt(t, db,
			`SELECT count(*) FROM schema_author WHERE name_with_comment_default = ?`, "Joe Doe"), int64(1))
		djangotest.AssertEqual(t, queryInt(t, db, `SELECT count(*) FROM schema_author`), int64(1))
	})
}

// Ported from Django: tests/schema/tests.py::SchemaTests.test_alter_db_comment
func TestSchemaAlterDBComment(t *testing.T) {
	djangotest.EachDB(t, nil, func(t *testing.T, db *orm.DB) {
		if !isPostgres(db) {
			return
		}
		state := createSchemaModel(t, db, "schema", "Author", schemaAuthorFields...)
		// Add comment.
		newField := schemaAuthorName
		newField.DBComment = "Custom comment"
		state = alterSchemaField(t, db, "schema", state, "Author", newField)
		djangotest.AssertColumnComment(t, db, "schema_author", "name", "Custom comment")
		// Alter comment.
		newField.DBComment = "New custom comment"
		state = alterSchemaField(t, db, "schema", state, "Author", newField)
		djangotest.AssertColumnComment(t, db, "schema_author", "name", "New custom comment")
		// Remove comment.
		alterSchemaField(t, db, "schema", state, "Author", schemaAuthorName)
		djangotest.AssertColumnComment(t, db, "schema_author", "name", "")
	})
}

// Ported from Django: tests/schema/tests.py::SchemaTests.test_alter_db_comment_foreign_key
func TestSchemaAlterDBCommentForeignKey(t *testing.T) {
	djangotest.EachDB(t, nil, func(t *testing.T, db *orm.DB) {
		if !isPostgres(db) {
			return
		}
		author := fkField("Author", "author_id", "schema.Author")
		state := createSchemaModel(t, db, "schema", "Author", schemaAuthorFields...)
		state = applyOps(t, db, "schema", state, migrations.CreateModel{Name: "Book", Fields: []migrations.FieldState{
			idField,
			author,
			{Name: "Title", Column: "title", Kind: orm.KindChar, MaxLength: 100, DBIndex: true},
			{Name: "PubDate", Column: "pub_date", Kind: orm.KindDateTime},
		}})
		comment := "FK custom comment"
		newField := author
		newField.DBComment = comment
		alterSchemaField(t, db, "schema", state, "Book", newField)
		djangotest.AssertColumnComment(t, db, "schema_book", "author_id", comment)
	})
}

// Ported from Django: tests/schema/tests.py::SchemaTests.test_alter_field_type_preserve_comment
//
// Go: Django passes the fields of the second alter_field in swapped order,
// which changes nothing for the comment. The port widens the column.
func TestSchemaAlterFieldTypePreserveComment(t *testing.T) {
	djangotest.EachDB(t, nil, func(t *testing.T, db *orm.DB) {
		if !isPostgres(db) {
			return
		}
		state := createSchemaModel(t, db, "schema", "Author", schemaAuthorFields...)
		comment := "This is the name."
		newField := schemaAuthorName
		newField.DBComment = comment
		state = alterSchemaField(t, db, "schema", state, "Author", newField)
		djangotest.AssertColumnComment(t, db, "schema_author", "name", comment)
		// Changing a field type should preserve the comment.
		newField.MaxLength = 511
		alterSchemaField(t, db, "schema", state, "Author", newField)
		djangotest.AssertEqual(t, columnType(t, db, "schema_author", "name"), "character varying(511)")
		// Comment is preserved.
		djangotest.AssertColumnComment(t, db, "schema_author", "name", comment)
	})
}

// Ported from Django: tests/schema/tests.py::SchemaTests.test_db_comment_table
func TestSchemaDBCommentTable(t *testing.T) {
	djangotest.EachDB(t, nil, func(t *testing.T, db *orm.DB) {
		if !isPostgres(db) {
			return
		}
		const table = "schema_modelwithdbtablecomment"
		state := applyOps(t, db, "schema", migrations.NewProjectState(), migrations.CreateModel{
			Name: "ModelWithDbTableComment", Fields: []migrations.FieldState{idField},
			TableComment: "Custom table comment",
		})
		djangotest.AssertTableComment(t, db, table, "Custom table comment")
		// Alter table comment.
		state = applyOps(t, db, "schema", state, migrations.AlterModelTableComment{
			Name: "ModelWithDbTableComment", TableComment: "New table comment",
		})
		djangotest.AssertTableComment(t, db, table, "New table comment")
		// Remove table comment.
		applyOps(t, db, "schema", state, migrations.AlterModelTableComment{Name: "ModelWithDbTableComment"})
		djangotest.AssertTableCommentNotExists(t, db, table)
	})
}

// Ported from Django: tests/schema/tests.py::SchemaTests.test_db_comment_table_unsupported
//
// Go: the port counts the statements that the editor collects.
func TestSchemaDBCommentTableUnsupported(t *testing.T) {
	djangotest.EachDB(t, nil, func(t *testing.T, db *orm.DB) {
		if isPostgres(db) {
			return
		}
		create := migrations.CreateModel{
			Name: "ModelWithDbTableComment", Fields: []migrations.FieldState{idField},
			TableComment: "Custom table comment",
		}
		// Table comments are ignored on databases that don't support them.
		empty := migrations.NewProjectState()
		state := stateForwards(t, "schema", empty, create)
		djangotest.AssertEqual(t, len(collectForwards(t, db, "schema", create, empty, state)), 1)
		alter := migrations.AlterModelTableComment{Name: "ModelWithDbTableComment", TableComment: "New table comment"}
		newState := stateForwards(t, "schema", state, alter)
		djangotest.AssertEqual(t, len(collectForwards(t, db, "schema", alter, state, newState)), 0)
	})
}

// abstractModelWithDBComments is AbstractModelWithDbComments of
// SchemaTests.test_db_comments_from_abstract_model.
type abstractModelWithDBComments struct {
	Name *string `orm:"max_length=255;db_comment=Custom comment;null;blank"`
}

// Meta makes the model abstract and sets the comment of the table.
func (abstractModelWithDBComments) Meta() orm.Meta {
	return orm.Meta{Abstract: true, TableComment: "Custom table comment"}
}

// ModelWithDBComments is ModelWithDbComments of
// SchemaTests.test_db_comments_from_abstract_model.
type ModelWithDBComments struct {
	abstractModelWithDBComments
	ID int64
}

// Ported from Django: tests/schema/tests.py::SchemaTests.test_db_comments_from_abstract_model
//
// Go: the port creates the table from the state of the registered model.
func TestSchemaDBCommentsFromAbstractModel(t *testing.T) {
	djangotest.EachDB(t, nil, func(t *testing.T, db *orm.DB) {
		if !isPostgres(db) {
			return
		}
		ms := modelOf(t, stateFromModels(t, "schema", &ModelWithDBComments{}), "schema", "ModelWithDBComments")
		applyOps(t, db, "schema", migrations.NewProjectState(), migrations.CreateModel{
			Name: ms.Name, Fields: ms.Fields, TableComment: ms.TableComment,
		})
		djangotest.AssertColumnComment(t, db, ms.Table, "name", "Custom comment")
		djangotest.AssertTableComment(t, db, ms.Table, "Custom table comment")
	})
}

// No Django test exists: a changed comment alone sets only the comment. SQLite,
// which has no comments, runs no statement, where Django rebuilds the table.
func TestSchemaAlterDBCommentOnly(t *testing.T) {
	djangotest.EachDB(t, nil, func(t *testing.T, db *orm.DB) {
		state := createSchemaModel(t, db, "schema", "Author", schemaAuthorFields...)
		newField := schemaAuthorName
		newField.DBComment = "Custom comment"
		op := migrations.AlterField{Model: "Author", Field: newField}
		newState := stateForwards(t, "schema", state, op)
		statements := collectForwards(t, db, "schema", op, state, newState)
		if !isPostgres(db) {
			djangotest.AssertEqual(t, len(statements), 0)
			return
		}
		djangotest.AssertEqual(t, len(statements), 1)
		djangotest.AssertEqual(t, strings.HasPrefix(statements[0], `COMMENT ON COLUMN "schema_author"."name" IS `), true)
	})
}
