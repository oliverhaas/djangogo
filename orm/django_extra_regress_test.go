package orm_test

import (
	"context"
	"testing"
	"time"

	"github.com/oliverhaas/djangogo/djangotest"
	"github.com/oliverhaas/djangogo/orm"
)

// The ORM has no QuerySet.extra(). The ports below use what Django
// recommends in its place: Annotate with orm.RawSQL for extra(select=...),
// and Filter with a boolean orm.RawSQL for extra(where=...). Each RawSQL
// carries its own parameters, so the bookkeeping of select_params that
// several of these tests guard cannot go wrong in Go.
//
// No Go counterpart: tests/extra_regress/tests.py::ExtraRegressTests.test_regression_8039: extra(tables=...) adds a table to the FROM clause, which RawSQL cannot do.

// erRevisionableModel is Django's extra_regress.RevisionableModel. Django's
// when has default=datetime.now; the tests set it on every row.
type erRevisionableModel struct {
	ID    int64
	Base  orm.FK[erRevisionableModel] `orm:"null;on_delete=set_null"`
	Title string                      `orm:"blank;max_length=255"`
	When  time.Time
}

// Meta gives erRevisionableModel Django's table name, which the raw SQL of
// the tests names.
func (erRevisionableModel) Meta() orm.Meta {
	return orm.Meta{Table: "extra_regress_revisionablemodel"}
}

// erTestObject is Django's extra_regress.TestObject.
type erTestObject struct {
	ID     int64
	First  string `orm:"max_length=20"`
	Second string `orm:"max_length=20"`
	Third  string `orm:"max_length=20"`
}

// erUser stands in for the auth.User of the tests, which read only its
// primary key.
type erUser struct {
	ID       int64
	Username string `orm:"max_length=150;unique"`
}

// erModels returns the models of Django's extra_regress test app.
func erModels() []any {
	return []any{djangotest.App("extra_regress", &erRevisionableModel{}, &erTestObject{}, &erUser{})}
}

// erSetUp creates the user of ExtraRegressTests.setUpTestData.
func erSetUp(t *testing.T, db *orm.DB) *erUser {
	t.Helper()
	return create(t, db, &erUser{Username: "fred"})
}

// erUserID returns the primary key of u, the transform that compares users.
func erUserID(u erUser) int64 { return u.ID }

// erObjectID returns the primary key of o, the transform that compares test
// objects.
func erObjectID(o erTestObject) int64 { return o.ID }

// erInt is a parameter of the select list as an integer. PostgreSQL reads an
// untyped parameter in the select list as text; Django's psycopg driver
// sends it typed.
func erInt(n int) orm.Expr { return orm.RawSQL("CAST(? AS INTEGER)", n) }

// erRevisions returns the title and the title of the base of each row of
// qs.
func erRevisions(t *testing.T, db *orm.DB, qs *orm.QuerySet[erRevisionableModel]) [][2]string {
	t.Helper()
	rows := mustAll(t, qs)
	got := make([][2]string, 0, len(rows))
	for _, r := range rows {
		base, err := r.Base.Fetch(context.Background(), db)
		if err != nil {
			t.Fatalf("base of %q: %v", r.Title, err)
		}
		got = append(got, [2]string{r.Title, base.Title})
	}
	return got
}

// Ported from Django: tests/extra_regress/tests.py::ExtraRegressTests.test_regression_7314_7372
//
// Go: RevisionableModel.save points base at the row itself after the
// insert. Go has no save override, so the test saves base in a second step,
// and new_revision is a copy of the struct without its primary key.
func TestExtraRegressRegression7314And7372(t *testing.T) {
	djangotest.EachDB(t, erModels(), func(t *testing.T, db *orm.DB) {
		ctx := context.Background()
		rm := create(t, db, &erRevisionableModel{Title: "First Revision", When: time.Date(2008, 9, 28, 10, 30, 0, 0, time.UTC)})
		rm.Base = fkOf(rm)
		if err := orm.Query[erRevisionableModel](db).Save(ctx, rm); err != nil {
			t.Fatalf("save base: %v", err)
		}
		djangotest.AssertEqual(t, rm.Base.PK(), rm.ID)

		rm2 := *rm
		rm2.ID = 0
		rm2.Title = "Second Revision"
		rm.When = time.Date(2008, 9, 28, 14, 25, 0, 0, time.UTC)
		create(t, db, &rm2)

		djangotest.AssertEqual(t, rm2.Title, "Second Revision")
		base, err := rm2.Base.Fetch(ctx, db)
		if err != nil {
			t.Fatalf("rm2.base: %v", err)
		}
		djangotest.AssertEqual(t, base.Title, "First Revision")
		djangotest.AssertNotEqual(t, rm2.ID, rm.ID)
		djangotest.AssertEqual(t, rm2.Base.PK(), rm.ID)

		// Queryset to match most recent revision:
		qs := orm.Query[erRevisionableModel](db).Filter(orm.RawSQL(
			"extra_regress_revisionablemodel.id IN " +
				"(SELECT MAX(rev.id) FROM extra_regress_revisionablemodel rev GROUP BY rev.base_id)",
		).Output(orm.KindBool))
		djangotest.AssertSequenceEqual(t, erRevisions(t, db, qs), [][2]string{{"Second Revision", "First Revision"}})

		// Queryset to search for string in title:
		qs2 := orm.Query[erRevisionableModel](db).Filter("title__contains", "Revision")
		djangotest.AssertSequenceEqual(t, erRevisions(t, db, qs2), [][2]string{
			{"First Revision", "First Revision"},
			{"Second Revision", "First Revision"},
		}, djangotest.Unordered())

		// Following queryset should return the most recent revision:
		djangotest.AssertSequenceEqual(t, erRevisions(t, db, qs.And(qs2)),
			[][2]string{{"Second Revision", "First Revision"}}, djangotest.Unordered())
	})
}

// Ported from Django: tests/extra_regress/tests.py::ExtraRegressTests.test_extra_stay_tied
//
// Go: an annotation of a name annotated before replaces it, as a key of
// extra(select=...) given again does.
func TestExtraRegressExtraStayTied(t *testing.T) {
	djangotest.EachDB(t, erModels(), func(t *testing.T, db *orm.DB) {
		u := erSetUp(t, db)
		qs := orm.Query[erUser](db).Annotate("alpha", erInt(1), "beta", orm.RawSQL("2"), "gamma", erInt(3))
		qs = qs.Annotate("beta", orm.RawSQL("4"))
		qs = qs.Annotate("alpha", erInt(5))
		assertValues(t, qs.Filter("id", u.ID).Values("alpha", "beta", "gamma"),
			[]map[string]any{{"alpha": int64(5), "beta": int64(4), "gamma": int64(3)}})
	})
}

// Ported from Django: tests/extra_regress/tests.py::ExtraRegressTests.test_regression_7957
//
// Go: the annotation of the first row is read through ValuesList.
func TestExtraRegressRegression7957(t *testing.T) {
	djangotest.EachDB(t, erModels(), func(t *testing.T, db *orm.DB) {
		erSetUp(t, db)
		assertFlat(t, orm.Query[erUser](db).
			Annotate("alpha", erInt(1)).
			Annotate("beta", erInt(2)).
			Limit(1).ValuesList("alpha"), []any{int64(1)})
		assertFlat(t, orm.Query[erUser](db).
			Annotate("beta", erInt(1)).
			Annotate("alpha", erInt(2)).
			Limit(1).ValuesList("alpha"), []any{int64(2)})
	})
}

// Ported from Django: tests/extra_regress/tests.py::ExtraRegressTests.test_regression_7961
func TestExtraRegressRegression7961(t *testing.T) {
	djangotest.EachDB(t, erModels(), func(t *testing.T, db *orm.DB) {
		u := erSetUp(t, db)
		assertFlat(t, orm.Query[erUser](db).
			Annotate("alpha", erInt(-6)).
			Filter("id", u.ID).
			ValuesList("id"), []any{u.ID})
	})
}

// Ported from Django: tests/extra_regress/tests.py::ExtraRegressTests.test_regression_8063
func TestExtraRegressRegression8063(t *testing.T) {
	djangotest.EachDB(t, erModels(), func(t *testing.T, db *orm.DB) {
		u := erSetUp(t, db)
		qs := orm.Query[erUser](db).Filter(orm.RawSQL("id = ?", u.ID).Output(orm.KindBool))
		djangotest.AssertQuerySetEqual(t, qs, []int64{u.ID}, erUserID)
		djangotest.AssertQuerySetEqual(t, qs.Limit(1), []int64{u.ID}, erUserID)
	})
}

// Ported from Django: tests/extra_regress/tests.py::ExtraRegressTests.test_regression_8819
func TestExtraRegressRegression8819(t *testing.T) {
	djangotest.EachDB(t, erModels(), func(t *testing.T, db *orm.DB) {
		u := erSetUp(t, db)
		qs := orm.Query[erUser](db).Filter("pk", u.ID).Annotate("extra_field", orm.RawSQL("1"))
		djangotest.AssertQuerySetEqual(t, qs.Distinct(), []int64{u.ID}, erUserID)
		djangotest.AssertQuerySetEqual(t, qs.OrderBy("extra_field"), []int64{u.ID}, erUserID)
		djangotest.AssertQuerySetEqual(t, qs.OrderBy("extra_field").Distinct(), []int64{u.ID}, erUserID)
	})
}

// Ported from Django: tests/extra_regress/tests.py::ExtraRegressTests.test_dates_query
func TestExtraRegressDatesQuery(t *testing.T) {
	djangotest.EachDB(t, erModels(), func(t *testing.T, db *orm.DB) {
		create(t, db, &erRevisionableModel{Title: "First Revision", When: time.Date(2008, 9, 28, 10, 30, 0, 0, time.UTC)})
		got, err := orm.Query[erRevisionableModel](db).
			Annotate("the_answer", orm.RawSQL("id")).
			DateTimes(context.Background(), "when", "month", "ASC")
		assertDateTimes(t, got, err, day(2008, 9, 1))
	})
}

// Ported from Django: tests/extra_regress/tests.py::ExtraRegressTests.test_values_with_extra
//
// Go: Values and ValuesList without keys put the annotations after the
// fields, as Django's annotate() does; extra(select=...) puts its columns
// first. An annotation added after Values with keys is selected, as with
// Django's annotate(). Django's extra() drops it there, so the two asserts
// of that case are not ported.
func TestExtraRegressValuesWithExtra(t *testing.T) {
	djangotest.EachDB(t, erModels(), func(t *testing.T, db *orm.DB) {
		obj := create(t, db, &erTestObject{First: "first", Second: "second", Third: "third"})
		extra := []any{"foo", orm.RawSQL("first"), "bar", orm.RawSQL("second"), "whiz", orm.RawSQL("third")}
		qs := func() *orm.QuerySet[erTestObject] { return orm.Query[erTestObject](db).Annotate(extra...) }
		all := map[string]any{
			"bar": "second", "third": "third", "second": "second", "whiz": "third",
			"foo": "first", "id": obj.ID, "first": "first",
		}

		assertValues(t, qs().Values(), []map[string]any{all})
		// Extra clauses after an empty values clause are still included
		assertValues(t, orm.Query[erTestObject](db).Values().Annotate(extra...), []map[string]any{all})
		// Extra columns are ignored if not mentioned in the values() clause
		assertValues(t, qs().Values("first", "second"), []map[string]any{{"second": "second", "first": "first"}})
		// Extra columns can be partially returned
		assertValues(t, qs().Values("first", "second", "foo"),
			[]map[string]any{{"second": "second", "foo": "first", "first": "first"}})
		// Also works if only extra columns are included
		assertValues(t, qs().Values("foo", "whiz"), []map[string]any{{"foo": "first", "whiz": "third"}})

		// Values list works the same way
		// All columns are returned for an empty values_list()
		row := []any{obj.ID, "first", "second", "third", "first", "second", "third"}
		assertValuesList(t, qs().ValuesList(), [][]any{row})
		// Extra columns after an empty values_list() are still included
		assertValuesList(t, orm.Query[erTestObject](db).ValuesList().Annotate(extra...), [][]any{row})
		// Extra columns ignored completely if not mentioned in values_list()
		assertValuesList(t, qs().ValuesList("first", "second"), [][]any{{"first", "second"}})
		assertFlat(t, qs().ValuesList("second"), []any{"second"})
		// Only the extra columns specified in the values_list() are returned
		assertValuesList(t, qs().ValuesList("first", "second", "whiz"), [][]any{{"first", "second", "third"}})
		// ...also works if only extra columns are included
		assertValuesList(t, qs().ValuesList("foo", "whiz"), [][]any{{"first", "third"}})
		assertFlat(t, qs().ValuesList("whiz"), []any{"third"})
		// ... and values are returned in the order they are specified
		assertValuesList(t, qs().ValuesList("whiz", "foo"), [][]any{{"third", "first"}})
		assertValuesList(t, qs().ValuesList("first", "id"), [][]any{{"first", obj.ID}})
		assertValuesList(t, qs().ValuesList("whiz", "first", "bar", "id"), [][]any{{"third", "first", "second", obj.ID}})
	})
}

// Ported from Django: tests/extra_regress/tests.py::ExtraRegressTests.test_regression_10847
//
// Go: an annotation added after Values("pk") is selected, as with Django's
// annotate(), so the row of the third assert holds it too. The fourth
// assert, the pk__in subquery of that queryset, would select two columns
// and is not ported.
func TestExtraRegressRegression10847(t *testing.T) {
	djangotest.EachDB(t, erModels(), func(t *testing.T, db *orm.DB) {
		obj := create(t, db, &erTestObject{First: "first", Second: "second", Third: "third"})
		objects := func() *orm.QuerySet[erTestObject] { return orm.Query[erTestObject](db) }

		assertValues(t, objects().Annotate("extra", orm.RawSQL("1")).Values("pk"), []map[string]any{{"pk": obj.ID}})
		djangotest.AssertQuerySetEqual(t,
			objects().Filter("pk__in", objects().Annotate("extra", orm.RawSQL("1")).Values("pk")),
			[]int64{obj.ID}, erObjectID)
		assertValues(t, objects().Values("pk").Annotate("extra", orm.RawSQL("1")),
			[]map[string]any{{"pk": obj.ID, "extra": int64(1)}})
		djangotest.AssertQuerySetEqual(t,
			objects().Filter("pk", obj.ID).Or(objects().Filter(orm.RawSQL("id > ?", obj.ID).Output(orm.KindBool))),
			[]int64{obj.ID}, erObjectID)
	})
}

// Ported from Django: tests/extra_regress/tests.py::ExtraRegressTests.test_regression_17877
//
// Go: RawSQL writes its SQL in parentheses, so each condition keeps its OR.
func TestExtraRegressRegression17877(t *testing.T) {
	djangotest.EachDB(t, erModels(), func(t *testing.T, db *orm.DB) {
		// Test Case 1: should appear in queryset.
		t1 := create(t, db, &erTestObject{First: "a", Second: "a", Third: "a"})
		// Test Case 2: should appear in queryset.
		t2 := create(t, db, &erTestObject{First: "b", Second: "a", Third: "a"})
		// Test Case 3: should not appear in queryset, bug case.
		create(t, db, &erTestObject{First: "a", Second: "a", Third: "b"})
		// Test Case 4: should not appear in queryset.
		create(t, db, &erTestObject{First: "b", Second: "a", Third: "b"})
		// Test Case 5: should not appear in queryset.
		create(t, db, &erTestObject{First: "b", Second: "b", Third: "a"})
		// Test Case 6: should not appear in queryset, bug case.
		create(t, db, &erTestObject{First: "a", Second: "b", Third: "b"})

		qs := orm.Query[erTestObject](db).
			Filter(orm.RawSQL("first = 'a' OR second = 'a'").Output(orm.KindBool)).
			Filter(orm.RawSQL("third = 'a'").Output(orm.KindBool))
		djangotest.AssertQuerySetEqual(t, qs, []int64{t1.ID, t2.ID}, erObjectID, djangotest.Unordered())
	})
}

// Ported from Django: tests/extra_regress/tests.py::ExtraRegressTests.test_extra_values_distinct_ordering
func TestExtraRegressExtraValuesDistinctOrdering(t *testing.T) {
	djangotest.EachDB(t, erModels(), func(t *testing.T, db *orm.DB) {
		t1 := create(t, db, &erTestObject{First: "a", Second: "a", Third: "a"})
		t2 := create(t, db, &erTestObject{First: "a", Second: "b", Third: "b"})
		qs := orm.Query[erTestObject](db).
			Annotate("second_extra", orm.RawSQL("second")).
			ValuesList("id").
			Distinct()
		assertFlat(t, qs.OrderBy("second_extra"), []any{t1.ID, t2.ID})
		assertFlat(t, qs.OrderBy("-second_extra"), []any{t2.ID, t1.ID})
		// Note: the extra ordering must appear in select clause, so we get
		// two non-distinct results here (this is on purpose, see #7070).
		// Extra select doesn't appear in result values.
		assertValuesList(t, qs.OrderBy("-second_extra").ValuesList("first"), [][]any{{"a"}, {"a"}})
	})
}
