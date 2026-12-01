package migrations_test

import (
	"context"
	"strings"
	"testing"

	"github.com/oliverhaas/djangogo/djangotest"
	"github.com/oliverhaas/djangogo/migrations"
	"github.com/oliverhaas/djangogo/orm"
)

// Django's schema tests add and remove indexes with the schema editor and
// read them back through introspection. Here AddIndex and RemoveIndex run
// the same schema editor code, and the SQL comes from CollectSQL. Django's
// sql.references_column becomes a check that the SQL holds the quoted
// column.

// schemaBookFields are the fields of Django's schema Book.
var schemaBookFields = []migrations.FieldState{
	idField,
	fkField("Author", "author_id", "schema.Author"),
	{Name: "Title", Column: "title", Kind: orm.KindChar, MaxLength: 100, DBIndex: true},
	{Name: "PubDate", Column: "pub_date", Kind: orm.KindDateTime},
}

// createSchemaAuthorBook creates Django's schema Author and Book.
func createSchemaAuthorBook(t *testing.T, db *orm.DB) *migrations.ProjectState {
	t.Helper()
	return applyOps(t, db, "schema", migrations.NewProjectState(),
		migrations.CreateModel{Name: "Author", Fields: schemaAuthorFields},
		migrations.CreateModel{Name: "Book", Fields: schemaBookFields})
}

// addSchemaIndex adds idx to model and returns the new state and the SQL
// that adds it.
func addSchemaIndex(
	t *testing.T, db *orm.DB, state *migrations.ProjectState, model string, idx migrations.Index,
) (*migrations.ProjectState, string) {
	t.Helper()
	op := migrations.AddIndex{Model: model, Index: idx}
	next := stateForwards(t, "schema", state, op)
	sql, err := schemaIndexSQL(db, state, next, op)
	if err != nil {
		t.Fatalf("collect the SQL of %s: %v", op.Describe(), err)
	}
	databaseForwards(t, db, "schema", op, state, next)
	return next, sql
}

// schemaIndexSQL returns the SQL that op runs from state to next.
func schemaIndexSQL(db *orm.DB, state, next *migrations.ProjectState, op migrations.Operation) (string, error) {
	stmts, err := migrations.CollectSQL(db.Dialect(), func(e *migrations.SchemaEditor) error {
		return op.DatabaseForwards(context.Background(), "schema", e, state, next)
	})
	return strings.Join(stmts, "\n"), err
}

// removeSchemaIndex removes the index name from model and asserts that the
// table has no index of that name any more.
func removeSchemaIndex(t *testing.T, db *orm.DB, state *migrations.ProjectState, model, table, name string) {
	t.Helper()
	applyOps(t, db, "schema", state, migrations.RemoveIndex{Model: model, Name: name})
	djangotest.AssertIndexNameNotExists(t, db, table, name)
}

// assertSchemaIndexError asserts that adding idx to Author fails with msg.
func assertSchemaIndexError(t *testing.T, db *orm.DB, idx migrations.Index, msg string) {
	t.Helper()
	state := createSchemaModel(t, db, "schema", "Author", schemaAuthorFields...)
	op := migrations.AddIndex{Model: "Author", Index: idx}
	_, err := schemaIndexSQL(db, state, stateForwards(t, "schema", state, op), op)
	if err == nil || !strings.Contains(err.Error(), msg) {
		t.Errorf("got error %v, want one containing %q", err, msg)
	}
}

// schemaCollation returns Django's test_collations["non_default"] of the
// database: a case-insensitive collation.
func schemaCollation(db *orm.DB) string {
	if db.Dialect().Name() == "postgres" {
		return "sv-x-icu"
	}
	return "nocase"
}

// testComposedIndexWithFK adds idx to Book and removes it again, Django's
// SchemaTests._test_composed_index_with_fk.
func testComposedIndexWithFK(t *testing.T, idx migrations.Index) {
	t.Helper()
	djangotest.EachDB(t, nil, func(t *testing.T, db *orm.DB) {
		state := createSchemaAuthorBook(t, db)
		state, _ = addSchemaIndex(t, db, state, "Book", idx)
		djangotest.AssertIndexNameExists(t, db, "schema_book", idx.Name)
		removeSchemaIndex(t, db, state, "Book", "schema_book", idx.Name)
	})
}

// Ported from Django: tests/schema/tests.py::SchemaTests.test_composed_index_with_fk
func TestSchemaComposedIndexWithFK(t *testing.T) {
	testComposedIndexWithFK(t, migrations.Index{Fields: []string{"Author", "Title"}, Name: "book_author_title_idx"})
}

// Ported from Django: tests/schema/tests.py::SchemaTests.test_composed_desc_index_with_fk
func TestSchemaComposedDescIndexWithFK(t *testing.T) {
	testComposedIndexWithFK(t, migrations.Index{Fields: []string{"-Author", "Title"}, Name: "book_author_title_idx"})
}

// Ported from Django: tests/schema/tests.py::SchemaTests.test_composed_func_index_with_fk
func TestSchemaComposedFuncIndexWithFK(t *testing.T) {
	testComposedIndexWithFK(t, migrations.Index{
		Expressions: []orm.Expr{orm.F("author"), orm.F("title")}, Name: "book_author_title_idx",
	})
}

// Ported from Django: tests/schema/tests.py::SchemaTests.test_composed_desc_func_index_with_fk
func TestSchemaComposedDescFuncIndexWithFK(t *testing.T) {
	testComposedIndexWithFK(t, migrations.Index{
		Expressions: []orm.Expr{orm.OrderBy(orm.F("author").Desc()), orm.F("title")}, Name: "book_author_title_idx",
	})
}

// Ported from Django: tests/schema/tests.py::SchemaTests.test_composed_func_transform_index_with_fk
func TestSchemaComposedFuncTransformIndexWithFK(t *testing.T) {
	t.Cleanup(orm.RegisterTransform(orm.KindChar, "lower", orm.Lower))
	testComposedIndexWithFK(t, migrations.Index{
		Expressions: []orm.Expr{orm.F("title__lower")}, Name: "book_title_lower_idx",
	})
}

// Ported from Django: tests/schema/tests.py::SchemaTests.test_order_index
func TestSchemaOrderIndex(t *testing.T) {
	djangotest.EachDB(t, nil, func(t *testing.T, db *orm.DB) {
		state := createSchemaModel(t, db, "schema", "Author", schemaAuthorFields...)
		// Add the index
		idx := migrations.Index{Fields: []string{"Name", "-Weight"}, Name: "author_name_idx"}
		state, _ = addSchemaIndex(t, db, state, "Author", idx)
		djangotest.AssertIndexOrder(t, db, "schema_author", "author_name_idx", "ASC", "DESC")
		// Drop the index
		removeSchemaIndex(t, db, state, "Author", "schema_author", "author_name_idx")
	})
}

// Ported from Django: tests/schema/tests.py::SchemaTests.test_func_index_multiple_wrapper_references
func TestSchemaFuncIndexMultipleWrapperReferences(t *testing.T) {
	djangotest.EachDB(t, nil, func(t *testing.T, db *orm.DB) {
		assertSchemaIndexError(t, db, migrations.Index{
			Expressions: []orm.Expr{orm.OrderBy(orm.OrderBy(orm.F("name").Desc()).Desc())}, Name: "name",
		}, "Multiple references to OrderBy, Collate can't be used in an indexed expression.")
	})
}

// Ported from Django: tests/schema/tests.py::SchemaTests.test_func_index_invalid_topmost_expressions
func TestSchemaFuncIndexInvalidTopmostExpressions(t *testing.T) {
	djangotest.EachDB(t, nil, func(t *testing.T, db *orm.DB) {
		assertSchemaIndexError(t, db, migrations.Index{
			Expressions: []orm.Expr{orm.Upper(orm.F("name").Desc())}, Name: "name",
		}, "OrderBy, Collate must be topmost expressions in an indexed expression.")
	})
}

// Ported from Django: tests/schema/tests.py::SchemaTests.test_func_index
func TestSchemaFuncIndex(t *testing.T) {
	djangotest.EachDB(t, nil, func(t *testing.T, db *orm.DB) {
		state := createSchemaModel(t, db, "schema", "Author", schemaAuthorFields...)
		idx := migrations.Index{Expressions: []orm.Expr{orm.OrderBy(orm.Lower("name").Desc())}, Name: "func_lower_idx"}
		// Add index.
		state, sql := addSchemaIndex(t, db, state, "Author", idx)
		djangotest.AssertIndexOrder(t, db, "schema_author", idx.Name, "DESC")
		// SQL contains a database function.
		assertSQLContains(t, sql, "LOWER("+db.Dialect().Quote("name")+")")
		// Remove index.
		removeSchemaIndex(t, db, state, "Author", "schema_author", idx.Name)
	})
}

// Ported from Django: tests/schema/tests.py::SchemaTests.test_func_index_f
func TestSchemaFuncIndexF(t *testing.T) {
	djangotest.EachDB(t, nil, func(t *testing.T, db *orm.DB) {
		state := createSchemaModel(t, db, "schema", "Tag", schemaTagFields...)
		idx := migrations.Index{
			Expressions: []orm.Expr{orm.F("slug"), orm.OrderBy(orm.F("title").Desc())}, Name: "func_f_idx",
		}
		// Add index.
		state, sql := addSchemaIndex(t, db, state, "Tag", idx)
		djangotest.AssertIndexNameExists(t, db, "schema_tag", idx.Name)
		djangotest.AssertIndexOrder(t, db, "schema_tag", idx.Name, "ASC", "DESC")
		// SQL contains columns.
		d := db.Dialect()
		assertSQLContains(t, sql, d.Quote("slug"), d.Quote("title"))
		// Remove index.
		removeSchemaIndex(t, db, state, "Tag", "schema_tag", idx.Name)
	})
}

// Ported from Django: tests/schema/tests.py::SchemaTests.test_func_index_lookups
func TestSchemaFuncIndexLookups(t *testing.T) {
	djangotest.EachDB(t, nil, func(t *testing.T, db *orm.DB) {
		state := createSchemaModel(t, db, "schema", "Author", schemaAuthorFields...)
		t.Cleanup(orm.RegisterTransform(orm.KindChar, "lower", orm.Lower))
		t.Cleanup(orm.RegisterTransform(orm.KindInt, "abs", orm.Abs))
		idx := migrations.Index{
			Expressions: []orm.Expr{orm.F("name__lower"), orm.F("weight__abs")}, Name: "func_lower_abs_lookup_idx",
		}
		// Add index.
		state, sql := addSchemaIndex(t, db, state, "Author", idx)
		djangotest.AssertIndexNameExists(t, db, "schema_author", idx.Name)
		// SQL contains columns.
		d := db.Dialect()
		assertSQLContains(t, sql, d.Quote("name"), d.Quote("weight"))
		// Remove index.
		removeSchemaIndex(t, db, state, "Author", "schema_author", idx.Name)
	})
}

// Ported from Django: tests/schema/tests.py::SchemaTests.test_composite_func_index
func TestSchemaCompositeFuncIndex(t *testing.T) {
	djangotest.EachDB(t, nil, func(t *testing.T, db *orm.DB) {
		state := createSchemaModel(t, db, "schema", "Author", schemaAuthorFields...)
		idx := migrations.Index{Expressions: []orm.Expr{orm.Lower("name"), orm.Upper("name")}, Name: "func_lower_upper_idx"}
		// Add index.
		state, sql := addSchemaIndex(t, db, state, "Author", idx)
		djangotest.AssertIndexNameExists(t, db, "schema_author", idx.Name)
		// SQL contains database functions.
		d := db.Dialect()
		assertSQLContains(t, sql, "LOWER("+d.Quote("name")+")", "UPPER("+d.Quote("name")+")")
		if strings.Index(sql, "LOWER") > strings.Index(sql, "UPPER") {
			t.Errorf("LOWER comes after UPPER:\n%s", sql)
		}
		// Remove index.
		removeSchemaIndex(t, db, state, "Author", "schema_author", idx.Name)
	})
}

// Ported from Django: tests/schema/tests.py::SchemaTests.test_composite_func_index_field_and_expression
func TestSchemaCompositeFuncIndexFieldAndExpression(t *testing.T) {
	djangotest.EachDB(t, nil, func(t *testing.T, db *orm.DB) {
		state := createSchemaAuthorBook(t, db)
		idx := migrations.Index{
			Expressions: []orm.Expr{
				orm.OrderBy(orm.F("author").Desc()),
				orm.OrderBy(orm.Lower("title").Asc()),
				orm.F("pub_date"),
			},
			Name: "func_f_lower_field_idx",
		}
		// Add index.
		state, sql := addSchemaIndex(t, db, state, "Book", idx)
		djangotest.AssertIndexOrder(t, db, "schema_book", idx.Name, "DESC", "ASC", "ASC")
		columns := djangotest.IndexColumns(t, db, "schema_book", idx.Name)
		if len(columns) != 3 || columns[2] != "pub_date" {
			t.Errorf("the index has the columns %q, want three ending with pub_date", columns)
		}
		// SQL contains database functions and columns.
		d := db.Dialect()
		assertSQLContains(t, sql, d.Quote("author_id"), d.Quote("title"), d.Quote("pub_date"), "LOWER("+d.Quote("title")+")")
		// Remove index.
		removeSchemaIndex(t, db, state, "Book", "schema_book", idx.Name)
	})
}

// Ported from Django: tests/schema/tests.py::SchemaTests.test_func_index_f_decimalfield
func TestSchemaFuncIndexFDecimalField(t *testing.T) {
	djangotest.EachDB(t, nil, func(t *testing.T, db *orm.DB) {
		state := createSchemaModel(t, db, "schema", "Node", idField,
			migrations.FieldState{Name: "Value", Column: "value", Kind: orm.KindDecimal, MaxDigits: 5, DecimalPlaces: 2})
		idx := migrations.Index{Expressions: []orm.Expr{orm.F("value")}, Name: "func_f_decimalfield_idx"}
		// Add index.
		state, sql := addSchemaIndex(t, db, state, "Node", idx)
		djangotest.AssertIndexNameExists(t, db, "schema_node", idx.Name)
		assertSQLContains(t, sql, db.Dialect().Quote("value"))
		// SQL doesn't contain casting.
		if strings.Contains(sql, "CAST") {
			t.Errorf("the SQL casts the value:\n%s", sql)
		}
		// Remove index.
		removeSchemaIndex(t, db, state, "Node", "schema_node", idx.Name)
	})
}

// Ported from Django: tests/schema/tests.py::SchemaTests.test_func_index_cast
func TestSchemaFuncIndexCast(t *testing.T) {
	djangotest.EachDB(t, nil, func(t *testing.T, db *orm.DB) {
		state := createSchemaModel(t, db, "schema", "Author", schemaAuthorFields...)
		idx := migrations.Index{
			Expressions: []orm.Expr{orm.Cast("weight", orm.Field{Kind: orm.KindFloat})}, Name: "func_cast_idx",
		}
		// Add index.
		state, sql := addSchemaIndex(t, db, state, "Author", idx)
		djangotest.AssertIndexNameExists(t, db, "schema_author", idx.Name)
		assertSQLContains(t, sql, db.Dialect().Quote("weight"))
		// Remove index.
		removeSchemaIndex(t, db, state, "Author", "schema_author", idx.Name)
	})
}

// Django's BookWithSlug shares the table schema_book with Book.
//
// Ported from Django: tests/schema/tests.py::SchemaTests.test_func_index_collate
func TestSchemaFuncIndexCollate(t *testing.T) {
	djangotest.EachDB(t, nil, func(t *testing.T, db *orm.DB) {
		collation := schemaCollation(db)
		fields := append(append([]migrations.FieldState{}, schemaBookFields...),
			migrations.FieldState{Name: "Slug", Column: "slug", Kind: orm.KindChar, MaxLength: 20, Unique: true})
		state := applyOps(t, db, "schema", migrations.NewProjectState(),
			migrations.CreateModel{Name: "Author", Fields: schemaAuthorFields},
			migrations.CreateModel{Name: "BookWithSlug", Fields: fields, Table: "schema_book"})
		idx := migrations.Index{
			Expressions: []orm.Expr{
				orm.OrderBy(orm.Collate(orm.F("title"), collation).Desc()),
				orm.Collate("slug", collation),
			},
			Name: "func_collate_idx",
		}
		// Add index.
		state, sql := addSchemaIndex(t, db, state, "BookWithSlug", idx)
		djangotest.AssertIndexNameExists(t, db, "schema_book", idx.Name)
		djangotest.AssertIndexOrder(t, db, "schema_book", idx.Name, "DESC", "ASC")
		// SQL contains columns and a collation.
		d := db.Dialect()
		assertSQLContains(t, sql, d.Quote("title"), d.Quote("slug"), "COLLATE "+d.Quote(collation))
		// Remove index.
		removeSchemaIndex(t, db, state, "BookWithSlug", "schema_book", idx.Name)
	})
}

// Ported from Django: tests/schema/tests.py::SchemaTests.test_func_index_collate_f_ordered
func TestSchemaFuncIndexCollateFOrdered(t *testing.T) {
	djangotest.EachDB(t, nil, func(t *testing.T, db *orm.DB) {
		collation := schemaCollation(db)
		state := createSchemaModel(t, db, "schema", "Author", schemaAuthorFields...)
		idx := migrations.Index{
			Expressions: []orm.Expr{orm.Collate(orm.F("name").Desc(), collation)}, Name: "func_collate_f_desc_idx",
		}
		// Add index.
		state, sql := addSchemaIndex(t, db, state, "Author", idx)
		djangotest.AssertIndexNameExists(t, db, "schema_author", idx.Name)
		djangotest.AssertIndexOrder(t, db, "schema_author", idx.Name, "DESC")
		// SQL contains columns and a collation.
		d := db.Dialect()
		assertSQLContains(t, sql, d.Quote("name"), "COLLATE "+d.Quote(collation))
		// Remove index.
		removeSchemaIndex(t, db, state, "Author", "schema_author", idx.Name)
	})
}

// Ported from Django: tests/schema/tests.py::SchemaTests.test_func_index_calc
func TestSchemaFuncIndexCalc(t *testing.T) {
	djangotest.EachDB(t, nil, func(t *testing.T, db *orm.DB) {
		state := createSchemaModel(t, db, "schema", "Author", schemaAuthorFields...)
		idx := migrations.Index{
			Expressions: []orm.Expr{orm.F("height").Div(orm.F("weight").Add(orm.Value(5)))}, Name: "func_calc_idx",
		}
		// Add index.
		state, sql := addSchemaIndex(t, db, state, "Author", idx)
		djangotest.AssertIndexNameExists(t, db, "schema_author", idx.Name)
		// SQL contains columns and expressions.
		d := db.Dialect()
		positions := []int{
			strings.Index(sql, d.Quote("height")), strings.Index(sql, "/"),
			strings.Index(sql, d.Quote("weight")), strings.Index(sql, "+"), strings.Index(sql, "5"),
		}
		for i := 1; i < len(positions); i++ {
			if positions[i-1] < 0 || positions[i-1] >= positions[i] {
				t.Errorf("the SQL does not read height / (weight + 5) in order:\n%s", sql)
				break
			}
		}
		// Remove index.
		removeSchemaIndex(t, db, state, "Author", "schema_author", idx.Name)
	})
}

// schemaJSONFields are the fields of the JSONModel of Django's JSON key
// index tests.
var schemaJSONFields = []migrations.FieldState{idField, {Name: "Field", Column: "field", Kind: orm.KindJSON}}

// Ported from Django: tests/schema/tests.py::SchemaTests.test_func_index_json_key_transform
func TestSchemaFuncIndexJSONKeyTransform(t *testing.T) {
	djangotest.EachDB(t, nil, func(t *testing.T, db *orm.DB) {
		state := createSchemaModel(t, db, "schema", "JSONModel", schemaJSONFields...)
		idx := migrations.Index{Expressions: []orm.Expr{orm.F("field__some_key")}, Name: "func_json_key_idx"}
		state, sql := addSchemaIndex(t, db, state, "JSONModel", idx)
		djangotest.AssertIndexNameExists(t, db, "schema_jsonmodel", idx.Name)
		assertSQLContains(t, sql, db.Dialect().Quote("field"))
		removeSchemaIndex(t, db, state, "JSONModel", "schema_jsonmodel", idx.Name)
	})
}

// Ported from Django: tests/schema/tests.py::SchemaTests.test_func_index_json_key_transform_cast
func TestSchemaFuncIndexJSONKeyTransformCast(t *testing.T) {
	djangotest.EachDB(t, nil, func(t *testing.T, db *orm.DB) {
		state := createSchemaModel(t, db, "schema", "JSONModel", schemaJSONFields...)
		idx := migrations.Index{
			Expressions: []orm.Expr{orm.Cast(orm.KeyTextTransform("some_key", "field"), orm.Field{Kind: orm.KindInt})},
			Name:        "func_json_key_cast_idx",
		}
		state, sql := addSchemaIndex(t, db, state, "JSONModel", idx)
		djangotest.AssertIndexNameExists(t, db, "schema_jsonmodel", idx.Name)
		assertSQLContains(t, sql, db.Dialect().Quote("field"))
		removeSchemaIndex(t, db, state, "JSONModel", "schema_jsonmodel", idx.Name)
	})
}

// No Go counterpart: SchemaTests.test_func_index_unsupported tests a
// database without expression indexes; SQLite and PostgreSQL both have them.

// Ported from Django: tests/schema/tests.py::SchemaTests.test_func_index_nonexistent_field
//
// Go: the registry refuses the index when it builds the model of the new
// state, with the message of Django's check models.E012, before the schema
// editor resolves the expression.
func TestSchemaFuncIndexNonexistentField(t *testing.T) {
	djangotest.EachDB(t, nil, func(t *testing.T, db *orm.DB) {
		assertSchemaIndexError(t, db, migrations.Index{
			Expressions: []orm.Expr{orm.Lower("nonexistent")}, Name: "func_nonexistent_idx",
		}, "'indexes' refers to the nonexistent field 'nonexistent'.")
	})
}

// Ported from Django: tests/schema/tests.py::SchemaTests.test_func_index_nondeterministic
func TestSchemaFuncIndexNondeterministic(t *testing.T) {
	djangotest.EachDB(t, nil, func(t *testing.T, db *orm.DB) {
		state := createSchemaModel(t, db, "schema", "Author", schemaAuthorFields...)
		op := migrations.AddIndex{Model: "Author", Index: migrations.Index{
			Expressions: []orm.Expr{orm.Random()}, Name: "func_random_idx",
		}}
		if _, err := tryApplyOps(db, "schema", state, op); err == nil {
			t.Error("the database accepted an index on Random()")
		}
	})
}
