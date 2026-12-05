package orm_test

import (
	"context"
	"testing"
	"time"

	"github.com/oliverhaas/djangogo/djangotest"
	"github.com/oliverhaas/djangogo/orm"
)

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

// erOrder is Django's extra_regress.Order.
type erOrder struct {
	ID        int64
	CreatedBy orm.FK[erUser] `orm:"on_delete=cascade"`
	Text      string
}

// erTestObject is Django's extra_regress.TestObject.
type erTestObject struct {
	ID     int64
	First  string `orm:"max_length=20"`
	Second string `orm:"max_length=20"`
	Third  string `orm:"max_length=20"`
}

// erUser stands in for the auth.User of the tests, which read its primary
// key and its username.
type erUser struct {
	ID       int64
	Username string `orm:"max_length=150;unique"`
}

// erModels returns the models of Django's extra_regress test app.
func erModels() []any {
	return []any{djangotest.App("extra_regress", &erRevisionableModel{}, &erOrder{}, &erTestObject{}, &erUser{})}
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

// erSelect returns the Extra.Select of names and SQL texts given in pairs.
func erSelect(pairs ...string) []orm.ExtraSelect {
	out := make([]orm.ExtraSelect, 0, len(pairs)/2)
	for i := 0; i+1 < len(pairs); i += 2 {
		out = append(out, orm.ExtraSelect{Name: pairs[i], SQL: pairs[i+1]})
	}
	return out
}

// erFirst returns the value of the Extra.Select column name of the first
// row of qs, Django's qs[0].name.
func erFirst[T any](t *testing.T, qs *orm.QuerySet[T], name string) any {
	t.Helper()
	rows, err := qs.Limit(1).AllAnnotated(context.Background())
	if err != nil {
		t.Fatalf("AllAnnotated: %v", err)
	}
	if len(rows) == 0 {
		t.Fatal("no row")
	}
	return rows[0].Annotations[name]
}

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
		table := orm.Query[erRevisionableModel](db).Model().Table()
		qs := orm.Query[erRevisionableModel](db).Extra(orm.Extra{Where: []string{
			table + ".id IN (SELECT MAX(rev.id) FROM " + table + " rev GROUP BY rev.base_id)",
		}})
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
func TestExtraRegressExtraStayTied(t *testing.T) {
	djangotest.EachDB(t, erModels(), func(t *testing.T, db *orm.DB) {
		u := erSetUp(t, db)
		// Extra select parameters should stay tied to their corresponding
		// select portions. Applies when portions are updated or otherwise
		// moved around.
		qs := orm.Query[erUser](db).Extra(orm.Extra{
			Select:       erSelect("alpha", "?", "beta", "2", "gamma", "?"),
			SelectParams: []any{1, 3},
		})
		qs = qs.Extra(orm.Extra{Select: erSelect("beta", "4")})
		qs = qs.Extra(orm.Extra{Select: erSelect("alpha", "?"), SelectParams: []any{5}})
		assertValues(t, qs.Filter("id", u.ID).Values("alpha", "beta", "gamma"),
			[]map[string]any{{"alpha": int64(5), "beta": int64(4), "gamma": int64(3)}})
	})
}

// Ported from Django: tests/extra_regress/tests.py::ExtraRegressTests.test_regression_7957
func TestExtraRegressRegression7957(t *testing.T) {
	djangotest.EachDB(t, erModels(), func(t *testing.T, db *orm.DB) {
		erSetUp(t, db)
		qs := orm.Query[erUser](db).
			Extra(orm.Extra{Select: erSelect("alpha", "?"), SelectParams: []any{1}}).
			Extra(orm.Extra{Select: erSelect("beta", "?"), SelectParams: []any{2}})
		djangotest.AssertEqual(t, erFirst(t, qs, "alpha"), any(int64(1)))
		qs = orm.Query[erUser](db).
			Extra(orm.Extra{Select: erSelect("beta", "?"), SelectParams: []any{1}}).
			Extra(orm.Extra{Select: erSelect("alpha", "?"), SelectParams: []any{2}})
		djangotest.AssertEqual(t, erFirst(t, qs, "alpha"), any(int64(2)))
	})
}

// Ported from Django: tests/extra_regress/tests.py::ExtraRegressTests.test_regression_7961
func TestExtraRegressRegression7961(t *testing.T) {
	djangotest.EachDB(t, erModels(), func(t *testing.T, db *orm.DB) {
		u := erSetUp(t, db)
		assertFlat(t, orm.Query[erUser](db).
			Extra(orm.Extra{Select: erSelect("alpha", "?"), SelectParams: []any{-6}}).
			Filter("id", u.ID).
			ValuesList("id"), []any{u.ID})
	})
}

// Ported from Django: tests/extra_regress/tests.py::ExtraRegressTests.test_regression_8063
func TestExtraRegressRegression8063(t *testing.T) {
	djangotest.EachDB(t, erModels(), func(t *testing.T, db *orm.DB) {
		u := erSetUp(t, db)
		qs := orm.Query[erUser](db).Extra(orm.Extra{Where: []string{"id=?"}, Params: []any{u.ID}})
		djangotest.AssertQuerySetEqual(t, qs, []int64{u.ID}, erUserID)
		djangotest.AssertQuerySetEqual(t, qs.Limit(1), []int64{u.ID}, erUserID)
	})
}

// Ported from Django: tests/extra_regress/tests.py::ExtraRegressTests.test_regression_8039
//
// Go: erUser stands in for auth.User, so its table stands in for auth_user.
func TestExtraRegressRegression8039(t *testing.T) {
	djangotest.EachDB(t, erModels(), func(t *testing.T, db *orm.DB) {
		erSetUp(t, db)
		users := orm.Query[erUser](db).Model().Table()
		djangotest.AssertQuerySetEqual(t, orm.Query[erOrder](db).Extra(orm.Extra{
			Where: []string{"username=?"}, Params: []any{"fred"}, Tables: []string{users},
		}).OrderBy("created_by"), []int64{}, func(o erOrder) int64 { return o.ID })
	})
}

// Ported from Django: tests/extra_regress/tests.py::ExtraRegressTests.test_regression_8819
func TestExtraRegressRegression8819(t *testing.T) {
	djangotest.EachDB(t, erModels(), func(t *testing.T, db *orm.DB) {
		u := erSetUp(t, db)
		users := func() *orm.QuerySet[erUser] { return orm.Query[erUser](db).Filter("pk", u.ID) }
		djangotest.AssertQuerySetEqual(t, users().Extra(orm.Extra{Select: erSelect("extra_field", "1")}).Distinct(),
			[]int64{u.ID}, erUserID)
		djangotest.AssertQuerySetEqual(t, users().Extra(orm.Extra{
			Select: erSelect("extra_field", "1"), OrderBy: []string{"extra_field"},
		}), []int64{u.ID}, erUserID)
		djangotest.AssertQuerySetEqual(t, users().Extra(orm.Extra{
			Select: erSelect("extra_field", "1"), OrderBy: []string{"extra_field"},
		}).Distinct(), []int64{u.ID}, erUserID)
	})
}

// Ported from Django: tests/extra_regress/tests.py::ExtraRegressTests.test_dates_query
func TestExtraRegressDatesQuery(t *testing.T) {
	djangotest.EachDB(t, erModels(), func(t *testing.T, db *orm.DB) {
		create(t, db, &erRevisionableModel{Title: "First Revision", When: time.Date(2008, 9, 28, 10, 30, 0, 0, time.UTC)})
		got, err := orm.Query[erRevisionableModel](db).
			Extra(orm.Extra{Select: erSelect("the_answer", "id")}).
			DateTimes(context.Background(), "when", "month", "ASC")
		assertDateTimes(t, got, err, day(2008, 9, 1))
	})
}

// Ported from Django: tests/extra_regress/tests.py::ExtraRegressTests.test_values_with_extra
func TestExtraRegressValuesWithExtra(t *testing.T) {
	djangotest.EachDB(t, erModels(), func(t *testing.T, db *orm.DB) {
		obj := create(t, db, &erTestObject{First: "first", Second: "second", Third: "third"})
		extra := orm.Extra{Select: erSelect("foo", "first", "bar", "second", "whiz", "third")}
		objects := func() *orm.QuerySet[erTestObject] { return orm.Query[erTestObject](db) }
		qs := func() *orm.QuerySet[erTestObject] { return objects().Extra(extra) }
		all := map[string]any{
			"bar": "second", "third": "third", "second": "second", "whiz": "third",
			"foo": "first", "id": obj.ID, "first": "first",
		}

		assertValues(t, qs().Values(), []map[string]any{all})
		// Extra clauses after an empty values clause are still included
		assertValues(t, objects().Values().Extra(extra), []map[string]any{all})
		// Extra columns are ignored if not mentioned in the values() clause
		assertValues(t, qs().Values("first", "second"), []map[string]any{{"second": "second", "first": "first"}})
		// Extra columns after a non-empty values() clause are ignored
		assertValues(t, objects().Values("first", "second").Extra(extra),
			[]map[string]any{{"second": "second", "first": "first"}})
		// Extra columns can be partially returned
		assertValues(t, qs().Values("first", "second", "foo"),
			[]map[string]any{{"second": "second", "foo": "first", "first": "first"}})
		// Also works if only extra columns are included
		assertValues(t, qs().Values("foo", "whiz"), []map[string]any{{"foo": "first", "whiz": "third"}})

		// Values list works the same way
		// All columns are returned for an empty values_list()
		row := []any{"first", "second", "third", obj.ID, "first", "second", "third"}
		assertValuesList(t, qs().ValuesList(), [][]any{row})
		// Extra columns after an empty values_list() are still included
		assertValuesList(t, objects().ValuesList().Extra(extra), [][]any{row})
		// Extra columns ignored completely if not mentioned in values_list()
		assertValuesList(t, qs().ValuesList("first", "second"), [][]any{{"first", "second"}})
		// Extra columns after a non-empty values_list() clause are ignored
		// completely
		assertValuesList(t, objects().ValuesList("first", "second").Extra(extra), [][]any{{"first", "second"}})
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
func TestExtraRegressRegression10847(t *testing.T) {
	djangotest.EachDB(t, erModels(), func(t *testing.T, db *orm.DB) {
		obj := create(t, db, &erTestObject{First: "first", Second: "second", Third: "third"})
		objects := func() *orm.QuerySet[erTestObject] { return orm.Query[erTestObject](db) }
		extra := orm.Extra{Select: erSelect("extra", "1")}

		assertValues(t, objects().Extra(extra).Values("pk"), []map[string]any{{"pk": obj.ID}})
		djangotest.AssertQuerySetEqual(t,
			objects().Filter("pk__in", objects().Extra(extra).Values("pk")),
			[]int64{obj.ID}, erObjectID)
		assertValues(t, objects().Values("pk").Extra(extra), []map[string]any{{"pk": obj.ID}})
		djangotest.AssertQuerySetEqual(t,
			objects().Filter("pk__in", objects().Values("pk").Extra(extra)),
			[]int64{obj.ID}, erObjectID)
		djangotest.AssertQuerySetEqual(t,
			objects().Filter("pk", obj.ID).Or(objects().Extra(orm.Extra{Where: []string{"id > ?"}, Params: []any{obj.ID}})),
			[]int64{obj.ID}, erObjectID)
	})
}

// Ported from Django: tests/extra_regress/tests.py::ExtraRegressTests.test_regression_17877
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

		qs := orm.Query[erTestObject](db).Extra(orm.Extra{
			Where: []string{"first = 'a' OR second = 'a'", "third = 'a'"},
		})
		djangotest.AssertQuerySetEqual(t, qs, []int64{t1.ID, t2.ID}, erObjectID, djangotest.Unordered())
	})
}

// Ported from Django: tests/extra_regress/tests.py::ExtraRegressTests.test_extra_values_distinct_ordering
func TestExtraRegressExtraValuesDistinctOrdering(t *testing.T) {
	djangotest.EachDB(t, erModels(), func(t *testing.T, db *orm.DB) {
		t1 := create(t, db, &erTestObject{First: "a", Second: "a", Third: "a"})
		t2 := create(t, db, &erTestObject{First: "a", Second: "b", Third: "b"})
		qs := orm.Query[erTestObject](db).
			Extra(orm.Extra{Select: erSelect("second_extra", "second")}).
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
