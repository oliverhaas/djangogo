package orm_test

import (
	"context"
	"strings"
	"testing"
	"time"

	"github.com/oliverhaas/djangogo/djangotest"
	"github.com/oliverhaas/djangogo/orm"
)

// qConditionSQL returns the SQL of cond as the condition of a constraint on
// the model of v, the counterpart of Django's Query(model,
// alias_cols=False).build_where: each column is written without its table.
func qConditionSQL(t *testing.T, db *orm.DB, v any, cond orm.Cond) string {
	t.Helper()
	sql, err := orm.ConditionSQLForTest(db, v, cond)
	if err != nil {
		t.Fatalf("condition SQL: %v", err)
	}
	return sql
}

// qConditionError returns the error of cond as the condition of a
// constraint on the model of v.
func qConditionError(t *testing.T, db *orm.DB, v any, cond orm.Cond) error {
	t.Helper()
	_, err := orm.ConditionSQLForTest(db, v, cond)
	if err == nil {
		t.Fatal("condition SQL: no error")
	}
	return err
}

// Ported from Django: tests/queries/test_query.py::TestQuery.test_simple_query
//
// Go: there is no tree of lookup objects to inspect; the test reads the SQL
// of the condition.
func TestQueryBuildWhereSimple(t *testing.T) {
	db := djangotest.NewDB(t, qModels()...)
	djangotest.AssertEqual(t, qConditionSQL(t, db, &qAuthor{}, orm.Q("num__gt", 2)), `"num" > 2`)
}

// Ported from Django: tests/queries/test_query.py::TestQuery.test_non_alias_cols_query
func TestQueryBuildWhereNonAliasCols(t *testing.T) {
	db := djangotest.NewDB(t, qModels()...)
	cond := orm.Q("name__isnull", false, "num__gt", 2).Or(orm.Q("num__lt", orm.F("id")))
	djangotest.AssertEqual(t, qConditionSQL(t, db, &qAuthor{}, cond),
		`(("name" IS NOT NULL AND "num" > 2) OR "num" < "id")`)
}

// Ported from Django: tests/queries/test_query.py::TestQuery.test_complex_query
func TestQueryBuildWhereComplex(t *testing.T) {
	db := djangotest.NewDB(t, qModels()...)
	cond := orm.Q("num__gt", 2).Or(orm.Q("num__lt", 0))
	djangotest.AssertEqual(t, qConditionSQL(t, db, &qAuthor{}, cond), `("num" > 2 OR "num" < 0)`)
}

// Ported from Django: tests/queries/test_query.py::TestQuery.test_multiple_fields
func TestQueryBuildWhereMultipleFields(t *testing.T) {
	db := djangotest.NewDB(t, qModels()...)
	djangotest.AssertEqual(t, qConditionSQL(t, db, &qItem{}, orm.Q("modified__gt", orm.F("created"))),
		`"modified" > "created"`)
}

// Ported from Django: tests/queries/test_query.py::TestQuery.test_transform
func TestQueryBuildWhereTransform(t *testing.T) {
	db := djangotest.NewDB(t, qModels()...)
	defer orm.RegisterTransform(orm.KindChar, "lower", func(arg any) orm.Expr { return orm.Lower(arg) })()
	djangotest.AssertEqual(t, qConditionSQL(t, db, &qAuthor{}, orm.Not(orm.Q("name__lower", "foo"))),
		`NOT (LOWER("name") = 'foo')`)
}

// Ported from Django: tests/queries/test_query.py::TestQuery.test_negated_nullable
func TestQueryBuildWhereNegatedNullable(t *testing.T) {
	db := djangotest.NewDB(t, qModels()...)
	sql := qConditionSQL(t, db, &qItem{},
		orm.Not(orm.Q("modified__lt", time.Date(2017, 1, 1, 0, 0, 0, 0, time.UTC))))
	// The negation also holds for the rows whose modified is NULL.
	if !strings.HasPrefix(sql, `NOT ("modified" < `) || !strings.HasSuffix(sql, ` AND "modified" IS NOT NULL)`) {
		t.Errorf("negated nullable condition: %s", sql)
	}
}

// Ported from Django: tests/queries/test_query.py::TestQuery.test_foreign_key
//
// Go: the condition of a constraint fails with the message of Django's
// check E041 for a joined field.
func TestQueryBuildWhereForeignKey(t *testing.T) {
	db := djangotest.NewDB(t, qModels()...)
	err := qConditionError(t, db, &qItem{}, orm.Q("creator__num__gt", 2))
	if !strings.Contains(err.Error(), "joined field") {
		t.Errorf("err = %v", err)
	}
}

// Ported from Django: tests/queries/test_query.py::TestQuery.test_foreign_key_f
func TestQueryBuildWhereForeignKeyF(t *testing.T) {
	db := djangotest.NewDB(t, qModels()...)
	qConditionError(t, db, &qRanking{}, orm.Q("rank__gt", orm.F("author__num")))
}

// Ported from Django: tests/queries/test_query.py::TestQuery.test_foreign_key_exclusive
func TestQueryBuildWhereForeignKeyExclusive(t *testing.T) {
	db := djangotest.NewDB(t, qModels()...)
	cond := orm.Q("objecta", nil).Or(orm.Q("objectb", nil))
	djangotest.AssertEqual(t, qConditionSQL(t, db, &qObjectC{}, cond),
		`("objecta_id" IS NULL OR "objectb_id" IS NULL)`)
}

// Ported from Django: tests/queries/test_query.py::TestQuery.test_clone_select_related
//
// Go: a QuerySet is immutable, so SelectRelated on the derived queryset
// leaves the first one as it was.
func TestQueryCloneSelectRelated(t *testing.T) {
	db := djangotest.NewDB(t, qModels()...)
	query := orm.Query[qItem](db).SelectRelated("creator")
	clone := query.SelectRelated("note", "creator__extra")
	sql, _, err := orm.CompileSelectForTest(query)
	if err != nil {
		t.Fatal(err)
	}
	cloneSQL, _, err := orm.CompileSelectForTest(clone)
	if err != nil {
		t.Fatal(err)
	}
	// The default ordering of Item joins note for both; only the clone
	// selects the columns of note and joins extra.
	extra, _ := db.Registry().ModelOf(&qExtraInfo{})
	note, _ := db.Registry().ModelOf(&qNote{})
	noteColumns := `"` + note.Table() + `"."misc"`
	djangotest.AssertEqual(t, strings.Contains(sql, extra.Table()), false)
	djangotest.AssertEqual(t, strings.Contains(sql, noteColumns), false)
	djangotest.AssertEqual(t, strings.Contains(cloneSQL, extra.Table()), true)
	djangotest.AssertEqual(t, strings.Contains(cloneSQL, noteColumns), true)
}

// Ported from Django: tests/queries/test_query.py::TestQuery.test_iterable_lookup_value
//
// Go: Django compares a list with a CharField as its str(), "['a', 'b']".
// Go does not convert the slice, and the query fails when the database
// driver cannot bind it.
func TestQueryIterableLookupValue(t *testing.T) {
	db := djangotest.NewDB(t, qModels()...)
	_, err := orm.Query[qItem](db).Filter("name", []string{"a", "b"}).All(context.Background())
	if err == nil {
		t.Error("a slice as the value of an exact lookup on a text field: no error")
	}
}

// Ported from Django: tests/queries/test_query.py::TestQuery.test_filter_conditional
func TestQueryFilterConditional(t *testing.T) {
	db := djangotest.NewDB(t, qModels()...)
	// A boolean expression is the condition itself, without "= true".
	cond := orm.Q(orm.Func("is_valid", "name").Output(orm.KindBool))
	djangotest.AssertEqual(t, qConditionSQL(t, db, &qItem{}, cond), `is_valid("name")`)
}

// Ported from Django: tests/queries/test_query.py::TestQuery.test_filter_conditional_join
func TestQueryFilterConditionalJoin(t *testing.T) {
	db := djangotest.NewDB(t, qModels()...)
	err := qConditionError(t, db, &qItem{}, orm.Q(orm.Func("is_valid", "note__note").Output(orm.KindBool)))
	if !strings.Contains(err.Error(), "joined field") {
		t.Errorf("err = %v", err)
	}
}

// Ported from Django: tests/queries/test_query.py::TestQuery.test_filter_non_conditional
func TestQueryFilterNonConditional(t *testing.T) {
	db := djangotest.NewDB(t, qModels()...)
	_, err := orm.Query[qItem](db).Filter(orm.Q(orm.Func("upper", "name").Output(orm.KindChar))).All(context.Background())
	assertErrorContains(t, err, "annot filter against a non-conditional expression")
}

// No Go counterpart: tests/queries/test_query.py::TestQueryNoModel.test_rawsql_annotation,
// tests/queries/test_query.py::TestQueryNoModel.test_subquery_annotation, tests/queries/test_query.py::TestQueryNoModel.test_q_annotation, tests/queries/test_query.py::TestQueryNoModel.test_names_to_path_field,
// tests/queries/test_query.py::TestQueryNoModel.test_names_to_path_field_error and tests/queries/test_query.py::TestQueryNoModel.test_get_field_names_from_opts run a
// Query without a model, or Query.names_to_path and get_field_names_from_opts
// directly; a Go query always has a model.

// No Go counterpart: tests/queries/test_query.py::JoinPromoterTest.test_repr
// tests the repr of Django's internal JoinPromoter.
