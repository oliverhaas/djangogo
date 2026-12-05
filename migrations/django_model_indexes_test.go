package migrations_test

import (
	"testing"

	"github.com/oliverhaas/djangogo/djangotest"
	"github.com/oliverhaas/djangogo/migrations"
	"github.com/oliverhaas/djangogo/orm"
)

// The tests in this file port the deconstruct tests of Django's
// tests/model_indexes/tests.py: the source that the migration writer writes
// for an index stands in for Index.deconstruct.

// renderOperation returns the source of a migration with the operation op.
func renderOperation(t *testing.T, op migrations.Operation) string {
	t.Helper()
	src, err := migrations.RenderMigration("migrations", migrations.Migration{
		App: "migrations", Name: "0001_initial", Operations: []migrations.Operation{op},
	})
	djangotest.AssertEqual(t, err, nil)
	return src
}

// renderIndex returns the source of an AddIndex operation with idx on the
// model Book.
func renderIndex(t *testing.T, idx migrations.Index) string {
	t.Helper()
	return renderOperation(t, migrations.AddIndex{Model: "Book", Index: idx})
}

// Ported from Django: tests/model_indexes/tests.py::SimpleIndexesTests.test_deconstruction
func TestModelIndexesDeconstruction(t *testing.T) {
	src := renderIndex(t, migrations.Index{Fields: []string{"Title"}, Name: "model_index_title_196f42_idx", DBTablespace: "idx_tbls"})
	assertContains(t, src, `Index: migrations.Index{Name: "model_index_title_196f42_idx", Fields: []string{"Title"}, DBTablespace: "idx_tbls"},`)
}

// Ported from Django: tests/model_indexes/tests.py::SimpleIndexesTests.test_deconstruct_with_condition
func TestModelIndexesDeconstructWithCondition(t *testing.T) {
	src := renderIndex(t, migrations.Index{
		Name: "big_book_index", Fields: []string{"Title"}, Condition: orm.Q("pages__gt", 400),
	})
	assertContains(t, src, `Index: migrations.Index{Name: "big_book_index", Fields: []string{"Title"}, `+
		`Condition: orm.Q("pages__gt", int64(400))},`)
}

// Ported from Django: tests/model_indexes/tests.py::SimpleIndexesTests.test_deconstruct_with_include
func TestModelIndexesDeconstructWithInclude(t *testing.T) {
	src := renderIndex(t, migrations.Index{
		Name: "book_include_idx", Fields: []string{"Title"}, Include: []string{"Author"},
	})
	assertContains(t, src, `Index: migrations.Index{Name: "book_include_idx", Fields: []string{"Title"}, `+
		`Include: []string{"Author"}},`)
}

// Ported from Django: tests/model_indexes/tests.py::SimpleIndexesTests.test_deconstruct_with_expressions
func TestModelIndexesDeconstructWithExpressions(t *testing.T) {
	src := renderIndex(t, migrations.Index{Expressions: []orm.Expr{orm.Upper("title")}, Name: "book_func_idx"})
	assertContains(t, src, `Index: migrations.Index{Name: "book_func_idx", `+
		`Expressions: []orm.Expr{orm.Upper(orm.F("title"))}},`)
}

// Django's OrderBy(F("name").desc()) wraps the OrderBy of desc() in a second
// one; orm.OrderBy takes the OrderExpr of Desc() once.
//
// Ported from Django: tests/migrations/test_writer.py::WriterTests.test_serialize_complex_func_index
func TestWriterSerializeComplexFuncIndex(t *testing.T) {
	src := renderIndex(t, migrations.Index{
		Expressions: []orm.Expr{
			orm.Func("ABS", "rating"),
			orm.Case(orm.When{Cond: orm.Q("name", "special"), Then: orm.Value("X")}).Default(orm.Value("other")),
			orm.ExpressionWrapper(orm.F("pages"), orm.Field{Kind: orm.KindInt}),
			orm.OrderBy(orm.F("name").Desc()),
		},
		Name: "complex_func_index",
	})
	assertContains(t, src, `Index: migrations.Index{Name: "complex_func_index", Expressions: []orm.Expr{`+
		`orm.Func("ABS", orm.F("rating")), `+
		`orm.Case(orm.When{Cond: orm.Q("name", "special"), Then: orm.Value("X")}).Default(orm.Value("other")), `+
		`orm.ExpressionWrapper(orm.F("pages"), orm.Field{Kind: orm.KindInt}), `+
		`orm.OrderBy(orm.F("name").Desc())}},`)
}
