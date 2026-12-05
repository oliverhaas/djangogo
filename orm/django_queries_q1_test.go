package orm_test

import (
	"context"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/oliverhaas/djangogo/djangotest"
	"github.com/oliverhaas/djangogo/orm"
)

// More ports of Queries1Tests in Django's tests/queries/tests.py. The reverse
// relations carry the q prefix of the models: Django's "item" is "qitem".

// qItemIDs returns the primary keys of the items of qs in their order.
func qItemIDs(t *testing.T, qs *orm.QuerySet[qItem]) []int64 {
	t.Helper()
	items := mustAll(t, qs)
	ids := make([]int64, len(items))
	for i, it := range items {
		ids[i] = it.ID
	}
	return ids
}

// qSelectSQL returns the SELECT of qs on its database.
func qSelectSQL[T any](t *testing.T, qs *orm.QuerySet[T]) string {
	t.Helper()
	sql, _, err := orm.CompileSelectForTest(qs)
	if err != nil {
		t.Fatalf("compile: %v", err)
	}
	return sql
}

// Ported from Django: tests/queries/tests.py::Queries1Tests.test_subquery_condition
//
// Go: Django reads the subquery alias prefixes of the query; here the SQL
// names them, and it quotes the aliases.
func TestQueriesSubqueryCondition(t *testing.T) {
	djangotest.EachDB(t, qModels(), func(t *testing.T, db *orm.DB) {
		tags := orm.Query[qTag](db)
		qs1 := tags.Filter("pk__lte", 0)
		qs2 := tags.Filter("parent__in", qs1)
		qs3 := tags.Filter("parent__in", qs2)
		sql := strings.ToLower(qSelectSQL(t, qs3))
		if !strings.Contains(sql, "v0") {
			t.Errorf("the third query level is not V: %s", sql)
		}
		qs4 := qs3.Filter("parent__in", qs1)
		sql = strings.ToLower(qSelectSQL(t, qs4))
		// It is possible to reuse U for the second subquery, no need to use W.
		if strings.Contains(sql, "w0") {
			t.Errorf("the second subquery does not reuse U: %s", sql)
		}
		// So, 'U0."id"' is referenced in SELECT and WHERE twice.
		djangotest.AssertEqual(t, strings.Count(sql, `"u0".`), 4)
	})
}

// Ported from Django: tests/queries/tests.py::Queries1Tests.test_ticket2306
//
// Go: Django counts the active tables of the query; here the SQL counts its
// joins.
func TestQueriesTicket2306(t *testing.T) {
	djangotest.EachDB(t, qModels(), func(t *testing.T, db *orm.DB) {
		f := qSetUp(t, db)
		items := orm.Query[qItem](db)
		// Checking that no join types are "left outer" joins.
		if sql := qSelectSQL(t, items.Filter("tags", f.t2)); strings.Contains(sql, "LEFT OUTER JOIN") {
			t.Errorf("a LEFT OUTER join: %s", sql)
		}

		djangotest.AssertQuerySetEqual(t, items.Filter(orm.Q("tags", f.t1)).OrderBy("name"),
			[]string{"one", "two"}, qItemName)
		djangotest.AssertQuerySetEqual(t, items.Filter(orm.Q("tags", f.t1)).Filter(orm.Q("tags", f.t2)),
			[]string{"one"}, qItemName)
		djangotest.AssertQuerySetEqual(t,
			items.Filter(orm.Q("tags", f.t1)).Filter(orm.Q("creator__name", "fred").Or(orm.Q("tags", f.t2))),
			[]string{"one"}, qItemName)

		// Each filter call is processed "at once" against a single table, so
		// this is different from the previous example as it tries to find tags
		// that are two things at once (rather than two tags).
		djangotest.AssertQuerySetEqual(t, items.Filter(orm.Q("tags", f.t1).And(orm.Q("tags", f.t2))),
			[]string{}, qItemName)
		djangotest.AssertQuerySetEqual(t,
			items.Filter(orm.Q("tags", f.t1), orm.Q("creator__name", "fred").Or(orm.Q("tags", f.t2))),
			[]string{}, qItemName)

		authors := orm.Query[qAuthor](db)
		qs := authors.Filter("qranking__rank", 2, "qranking__id", f.rank1.ID)
		djangotest.AssertQuerySetEqual(t, qs, []string{"a2"}, qAuthorName)
		qAssertJoins(t, qs, 1, 0)
		qs = authors.Filter("qranking__rank", 2).Filter("qranking__id", f.rank1.ID)
		qAssertJoins(t, qs, 2, 0)
	})
}

// Ported from Django: tests/queries/tests.py::Queries1Tests.test_ticket4464
func TestQueriesTicket4464(t *testing.T) {
	djangotest.EachDB(t, qModels(), func(t *testing.T, db *orm.DB) {
		f := qSetUp(t, db)
		items := orm.Query[qItem](db)
		djangotest.AssertQuerySetEqual(t, items.Filter("tags", f.t1).Filter("tags", f.t2),
			[]string{"one"}, qItemName)
		djangotest.AssertQuerySetEqual(t,
			items.Filter("tags__in", []*qTag{f.t1, f.t2}).Distinct().OrderBy("name"),
			[]string{"one", "two"}, qItemName)
		djangotest.AssertQuerySetEqual(t,
			items.Filter("tags__in", []*qTag{f.t1, f.t2}).Filter("tags", f.t3),
			[]string{"two"}, qItemName)

		// Make sure .distinct() works with slicing (this was broken in Oracle).
		djangotest.AssertQuerySetEqual(t,
			items.Filter("tags__in", []*qTag{f.t1, f.t2}).OrderBy("name").Limit(3),
			[]string{"one", "one", "two"}, qItemName)
		djangotest.AssertQuerySetEqual(t,
			items.Filter("tags__in", []*qTag{f.t1, f.t2}).Distinct().OrderBy("name").Limit(3),
			[]string{"one", "two"}, qItemName)
	})
}

// Ported from Django: tests/queries/tests.py::Queries1Tests.test_ticket2253
func TestQueriesTicket2253(t *testing.T) {
	djangotest.EachDB(t, qModels(), func(t *testing.T, db *orm.DB) {
		f := qSetUp(t, db)
		items := orm.Query[qItem](db)
		q1 := items.OrderBy("name")
		q2 := items.Filter("id", f.i1.ID)
		djangotest.AssertQuerySetEqual(t, q1, []string{"four", "one", "three", "two"}, qItemName)
		djangotest.AssertQuerySetEqual(t, q2, []string{"one"}, qItemName)
		djangotest.AssertQuerySetEqual(t, q1.Or(q2).OrderBy("name"),
			[]string{"four", "one", "three", "two"}, qItemName)
		djangotest.AssertQuerySetEqual(t, q1.And(q2).OrderBy("name"), []string{"one"}, qItemName)

		q1 = items.Filter("tags", f.t1)
		q2 = items.Filter("note", f.n3, "tags", f.t2)
		q3 := items.Filter("creator", f.a4)
		djangotest.AssertQuerySetEqual(t, q1.And(q2).Or(q3).OrderBy("name"),
			[]string{"four", "one"}, qItemName)
	})
}

// Ported from Django: tests/queries/tests.py::Queries1Tests.test_order_by_tables
//
// Go: Django counts the referenced tables of the query; here the SQL has no
// join.
func TestQueriesOrderByTables(t *testing.T) {
	djangotest.EachDB(t, qModels(), func(t *testing.T, db *orm.DB) {
		f := qSetUp(t, db)
		items := orm.Query[qItem](db)
		q1 := items.OrderBy("name")
		q2 := items.Filter("id", f.i1.ID)
		mustAll(t, q2)
		qAssertJoins(t, q1.And(q2).OrderBy("name"), 0, 0)
	})
}

// Ported from Django: tests/queries/tests.py::Queries1Tests.test_order_by_join_unref
//
// Go: OrderBy appends to the ordering, so OrderBy() clears it first.
func TestQueriesOrderByJoinUnref(t *testing.T) {
	djangotest.EachDB(t, qModels(), func(t *testing.T, db *orm.DB) {
		qs := orm.Query[qCelebrity](db).OrderBy("greatest_fan__fan_of")
		if sql := qSelectSQL(t, qs); !strings.Contains(sql, "OUTER JOIN") {
			t.Errorf("no OUTER JOIN: %s", sql)
		}
		qs = qs.OrderBy().OrderBy("id")
		if sql := qSelectSQL(t, qs); strings.Contains(sql, "OUTER JOIN") {
			t.Errorf("the replaced ordering keeps its join: %s", sql)
		}
	})
}

// Ported from Django: tests/queries/tests.py::Queries1Tests.test_tickets_4088_4306
func TestQueriesTickets4088And4306(t *testing.T) {
	djangotest.EachDB(t, qModels(), func(t *testing.T, db *orm.DB) {
		f := qSetUp(t, db)
		reports := orm.Query[qReport](db)
		djangotest.AssertQuerySetEqual(t, reports.Filter("creator", 1001), []string{"r1"}, qReportName)
		djangotest.AssertQuerySetEqual(t, reports.Filter("creator__num", 1001), []string{"r1"}, qReportName)
		djangotest.AssertQuerySetEqual(t, reports.Filter("creator__id", 1001), []string{}, qReportName)
		djangotest.AssertQuerySetEqual(t, reports.Filter("creator__id", f.a1.ID), []string{"r1"}, qReportName)
		djangotest.AssertQuerySetEqual(t, reports.Filter("creator__name", "a1"), []string{"r1"}, qReportName)
	})
}

// Ported from Django: tests/queries/tests.py::Queries1Tests.test_ticket4510
func TestQueriesTicket4510(t *testing.T) {
	djangotest.EachDB(t, qModels(), func(t *testing.T, db *orm.DB) {
		qSetUp(t, db)
		djangotest.AssertQuerySetEqual(t, orm.Query[qAuthor](db).Filter("qreport__name", "r1"),
			[]string{"a1"}, qAuthorName)
	})
}

// Ported from Django: tests/queries/tests.py::Queries1Tests.test_ticket7378
func TestQueriesTicket7378(t *testing.T) {
	djangotest.EachDB(t, qModels(), func(t *testing.T, db *orm.DB) {
		f := qSetUp(t, db)
		djangotest.AssertQuerySetEqual(t, orm.Related[qReport](db, f.a1, "qreport_set"),
			[]string{"r1"}, qReportName)
	})
}

// Ported from Django: tests/queries/tests.py::Queries1Tests.test_tickets_5324_6704
func TestQueriesTickets5324And6704(t *testing.T) {
	djangotest.EachDB(t, qModels(), func(t *testing.T, db *orm.DB) {
		f := qSetUp(t, db)
		items := orm.Query[qItem](db)
		djangotest.AssertQuerySetEqual(t, items.Filter("tags__name", "t4"), []string{"four"}, qItemName)
		djangotest.AssertQuerySetEqual(t, items.Exclude("tags__name", "t4").OrderBy("name").Distinct(),
			[]string{"one", "three", "two"}, qItemName)
		djangotest.AssertQuerySetEqual(t, items.Exclude("tags__name", "t4").OrderBy("name").Distinct().Reverse(),
			[]string{"two", "three", "one"}, qItemName)
		authors := orm.Query[qAuthor](db)
		djangotest.AssertQuerySetEqual(t, authors.Exclude("qitem__name", "one").Distinct().OrderBy("name"),
			[]string{"a2", "a3", "a4"}, qAuthorName)

		// Excluding across a m2m relation when there is more than one related
		// object associated was problematic.
		djangotest.AssertQuerySetEqual(t, items.Exclude("tags__name", "t1").OrderBy("name"),
			[]string{"four", "three"}, qItemName)
		djangotest.AssertQuerySetEqual(t, items.Exclude("tags__name", "t1").Exclude("tags__name", "t4"),
			[]string{"three"}, qItemName)

		// Excluding from a relation that cannot be NULL should not use outer
		// joins.
		if sql := qSelectSQL(t, items.Exclude("creator__in", []*qAuthor{f.a1, f.a2})); strings.Contains(sql, "LEFT OUTER JOIN") {
			t.Errorf("exclude on a non-null relation joins LEFT OUTER: %s", sql)
		}

		// Similarly, when one of the joins cannot possibly, ever, involve NULL
		// values (Author -> ExtraInfo, in the following), it should never be
		// promoted to a left outer join. So the following query should only
		// involve one "left outer" join (Author -> Item is 0-to-many).
		qs := authors.Filter("id", f.a1.ID).Filter(orm.Q("extra__note", f.n1).Or(orm.Q("qitem__note", f.n3)))
		djangotest.AssertEqual(t, strings.Count(qSelectSQL(t, qs), "LEFT OUTER JOIN"), 1)

		// The previous changes shouldn't affect nullable foreign key joins.
		tags := orm.Query[qTag](db)
		djangotest.AssertQuerySetEqual(t, tags.Filter("parent__isnull", true).OrderBy("name"),
			[]string{"t1"}, qTagName)
		djangotest.AssertQuerySetEqual(t, tags.Exclude("parent__isnull", true).OrderBy("name"),
			[]string{"t2", "t3", "t4", "t5"}, qTagName)
		djangotest.AssertQuerySetEqual(t,
			tags.Exclude(orm.Q("parent__name", "t1").Or(orm.Q("parent__isnull", true))).OrderBy("name"),
			[]string{"t4", "t5"}, qTagName)
		djangotest.AssertQuerySetEqual(t,
			tags.Exclude(orm.Q("parent__isnull", true).Or(orm.Q("parent__name", "t1"))).OrderBy("name"),
			[]string{"t4", "t5"}, qTagName)
		djangotest.AssertQuerySetEqual(t, tags.Exclude(orm.Q("parent__parent__isnull", true)).OrderBy("name"),
			[]string{"t4", "t5"}, qTagName)
		djangotest.AssertQuerySetEqual(t, tags.Filter(orm.Not(orm.Q("parent__parent__isnull", true))).OrderBy("name"),
			[]string{"t4", "t5"}, qTagName)
	})
}

// Ported from Django: tests/queries/tests.py::Queries1Tests.test_ticket2091
func TestQueriesTicket2091(t *testing.T) {
	djangotest.EachDB(t, qModels(), func(t *testing.T, db *orm.DB) {
		qSetUp(t, db)
		tag, err := orm.Query[qTag](db).Get(context.Background(), "name", "t4")
		if err != nil {
			t.Fatalf("Get: %v", err)
		}
		djangotest.AssertQuerySetEqual(t, orm.Query[qItem](db).Filter("tags__in", []qTag{tag}),
			[]string{"four"}, qItemName)
	})
}

// No Go counterpart: tests/queries/tests.py::Queries1Tests.test_avoid_infinite_loop_on_too_many_subqueries
// checks Python's RecursionError on nesting more subqueries than the
// recursion limit; a Go queryset nests subqueries without that limit.

// Ported from Django: tests/queries/tests.py::Queries1Tests.test_reasonable_number_of_subq_aliases
//
// Go: Django reads the subquery alias prefixes of the query; here the SQL
// names them, from U0 of the first subquery to AN0 of the twentieth.
func TestQueriesReasonableNumberOfSubqAliases(t *testing.T) {
	djangotest.EachDB(t, qModels(), func(t *testing.T, db *orm.DB) {
		tags := orm.Query[qTag](db)
		x := tags.Filter("pk", 1)
		for range 20 {
			x = tags.Filter("pk__in", x)
		}
		sql := qSelectSQL(t, x)
		for _, prefix := range []string{"U", "V", "W", "X", "Y", "Z", "AA", "AB", "AC", "AD", "AE", "AF", "AG", "AH", "AI", "AJ", "AK", "AL", "AM", "AN"} {
			if !strings.Contains(sql, prefix+"0") {
				t.Errorf("no alias %s0 in %s", prefix, sql)
			}
		}
		if strings.Contains(sql, "AO0") {
			t.Errorf("more aliases than subqueries: %s", sql)
		}
	})
}

// Ported from Django: tests/queries/tests.py::Queries1Tests.test_ticket3141
func TestQueriesTicket3141(t *testing.T) {
	djangotest.EachDB(t, qModels(), func(t *testing.T, db *orm.DB) {
		qSetUp(t, db)
		authors := orm.Query[qAuthor](db)
		djangotest.AssertEqual(t, mustCount(t, authors.Extra(orm.Extra{
			Select: []orm.ExtraSelect{{Name: "foo", SQL: "1"}},
		})), 4)
		djangotest.AssertEqual(t, mustCount(t, authors.Extra(orm.Extra{
			Select: []orm.ExtraSelect{{Name: "foo", SQL: "?"}}, SelectParams: []any{1},
		})), 4)
	})
}

// Ported from Django: tests/queries/tests.py::Queries1Tests.test_ticket2496
func TestQueriesTicket2496(t *testing.T) {
	djangotest.EachDB(t, qModels(), func(t *testing.T, db *orm.DB) {
		qSetUp(t, db)
		authors := orm.Query[qAuthor](db).Model().Table()
		qs := orm.Query[qItem](db).Extra(orm.Extra{Tables: []string{authors}}).SelectRelated().OrderBy("name").Limit(1)
		djangotest.AssertQuerySetEqual(t, qs, []string{"four"}, qItemName)
	})
}

// Ported from Django: tests/queries/tests.py::Queries1Tests.test_tickets_7087_12242
//
// Go: DateTimes runs the query, so only the Extra before it is ported;
// Django's datetimes().extra() has no counterpart.
func TestQueriesTickets7087And12242(t *testing.T) {
	djangotest.EachDB(t, qModels(), func(t *testing.T, db *orm.DB) {
		qSetUp(t, db)
		ctx := context.Background()
		// Dates with extra select columns.
		days, err := orm.Query[qItem](db).Extra(orm.Extra{Select: []orm.ExtraSelect{{Name: "a", SQL: "1"}}}).
			DateTimes(ctx, "created", "day", "ASC")
		assertDateTimes(t, days, err,
			time.Date(2007, 12, 19, 0, 0, 0, 0, time.UTC), time.Date(2007, 12, 20, 0, 0, 0, 0, time.UTC))
		name := "one"
		days, err = orm.Query[qItem](db).Extra(orm.Extra{Where: []string{"name=?"}, Params: []any{name}}).
			DateTimes(ctx, "created", "day", "ASC")
		assertDateTimes(t, days, err, time.Date(2007, 12, 19, 0, 0, 0, 0, time.UTC))
	})
}

// Ported from Django: tests/queries/tests.py::Queries1Tests.test_ticket2400
func TestQueriesTicket2400(t *testing.T) {
	djangotest.EachDB(t, qModels(), func(t *testing.T, db *orm.DB) {
		qSetUp(t, db)
		djangotest.AssertQuerySetEqual(t, orm.Query[qAuthor](db).Filter("qitem__isnull", true),
			[]string{"a3"}, qAuthorName)
		djangotest.AssertQuerySetEqual(t, orm.Query[qTag](db).Filter("qitem__isnull", true),
			[]string{"t5"}, qTagName)
	})
}

// Ported from Django: tests/queries/tests.py::Queries1Tests.test_error_raised_on_filter_with_dictionary
func TestQueriesErrorRaisedOnFilterWithDictionary(t *testing.T) {
	djangotest.EachDB(t, qModels(), func(t *testing.T, db *orm.DB) {
		_, err := orm.Query[qNote](db).Filter(map[string]any{"note": "n1", "misc": "foo"}).All(context.Background())
		assertErrorContains(t, err, "annot parse keyword query as dict")
	})
}

// Ported from Django: tests/queries/tests.py::Queries1Tests.test_ticket3037
func TestQueriesTicket3037(t *testing.T) {
	djangotest.EachDB(t, qModels(), func(t *testing.T, db *orm.DB) {
		qSetUp(t, db)
		djangotest.AssertQuerySetEqual(t, orm.Query[qItem](db).Filter(
			orm.Q("creator__name", "a3", "name", "two").Or(orm.Q("creator__name", "a4", "name", "four"))),
			[]string{"four"}, qItemName)
	})
}

// Ported from Django: tests/queries/tests.py::Queries1Tests.test_ticket6154
func TestQueriesTicket6154(t *testing.T) {
	djangotest.EachDB(t, qModels(), func(t *testing.T, db *orm.DB) {
		f := qSetUp(t, db)
		authors := orm.Query[qAuthor](db)
		// Multiple filter statements are joined using "AND" all the time.
		either := orm.Q("extra__note", f.n1).Or(orm.Q("qitem__note", f.n3))
		djangotest.AssertQuerySetEqual(t, authors.Filter("id", f.a1.ID).Filter(either),
			[]string{"a1"}, qAuthorName)
		djangotest.AssertQuerySetEqual(t, authors.Filter(either).Filter("id", f.a1.ID),
			[]string{"a1"}, qAuthorName)
	})
}

// Ported from Django: tests/queries/tests.py::Queries1Tests.test_ticket6981
func TestQueriesTicket6981(t *testing.T) {
	djangotest.EachDB(t, qModels(), func(t *testing.T, db *orm.DB) {
		qSetUp(t, db)
		djangotest.AssertQuerySetEqual(t, orm.Query[qTag](db).SelectRelated("parent").OrderBy("name"),
			[]string{"t1", "t2", "t3", "t4", "t5"}, qTagName)
	})
}

// Ported from Django: tests/queries/tests.py::Queries1Tests.test_tickets_6180_6203
//
// Go: DateTimes runs the query and returns the values, so the count of
// Django's datetimes() is the length of the result.
func TestQueriesTickets6180And6203(t *testing.T) {
	djangotest.EachDB(t, qModels(), func(t *testing.T, db *orm.DB) {
		qSetUp(t, db)
		ctx := context.Background()
		items := orm.Query[qItem](db)
		// Dates with limits and/or counts
		djangotest.AssertEqual(t, mustCount(t, items), 4)
		months, err := items.DateTimes(ctx, "created", "month", "ASC")
		assertDateTimes(t, months, err, time.Date(2007, 12, 1, 0, 0, 0, 0, time.UTC))
		days, err := items.DateTimes(ctx, "created", "day", "ASC")
		assertDateTimes(t, days, err,
			time.Date(2007, 12, 19, 0, 0, 0, 0, time.UTC), time.Date(2007, 12, 20, 0, 0, 0, 0, time.UTC))
	})
}

// Ported from Django: tests/queries/tests.py::Queries1Tests.test_ticket7155
func TestQueriesTicket7155(t *testing.T) {
	djangotest.EachDB(t, qModels(), func(t *testing.T, db *orm.DB) {
		qSetUp(t, db)
		// Nullable dates
		days, err := orm.Query[qItem](db).DateTimes(context.Background(), "modified", "day", "ASC")
		assertDateTimes(t, days, err, time.Date(2007, 12, 19, 0, 0, 0, 0, time.UTC))
	})
}

// No Go counterpart: tests/queries/tests.py::Queries1Tests.test_tickets_7204_7506,
// tests/queries/tests.py::Queries1Tests.test_ticket7813 and tests/queries/tests.py::Queries1Tests.test_deferred_load_qs_pickling
// pickle querysets, and a Go queryset is not serialized.

// Ported from Django: tests/queries/tests.py::Queries1Tests.test_ticket7277
func TestQueriesTicket7277(t *testing.T) {
	djangotest.EachDB(t, qModels(), func(t *testing.T, db *orm.DB) {
		f := qSetUp(t, db)
		djangotest.AssertQuerySetEqual(t, orm.Related[qAnnotation](db, f.n1, "qannotation_set").Filter(
			orm.Q("tag", f.t5).Or(orm.Q("tag__children", f.t5)).Or(orm.Q("tag__children__children", f.t5))),
			[]string{"a1"}, func(a qAnnotation) string { return a.Name })
	})
}

// Ported from Django: tests/queries/tests.py::Queries1Tests.test_ticket7791
//
// Go: the pickling of a DateTimes queryset has no counterpart.
func TestQueriesTicket7791(t *testing.T) {
	djangotest.EachDB(t, qModels(), func(t *testing.T, db *orm.DB) {
		qSetUp(t, db)
		// There were "issues" when ordering and distinct-ing on fields related
		// via ForeignKeys.
		djangotest.AssertEqual(t, len(mustAll(t, orm.Query[qNote](db).OrderBy("qextrainfo__info").Distinct())), 3)
	})
}

// Ported from Django: tests/queries/tests.py::Queries1Tests.test_ticket9985
//
// Go: a ValuesList queryset has no Values, so Values is called on the
// queryset itself.
func TestQueriesTicket9985(t *testing.T) {
	djangotest.EachDB(t, qModels(), func(t *testing.T, db *orm.DB) {
		f := qSetUp(t, db)
		notes := orm.Query[qNote](db)
		assertValues(t, notes.Values("id").OrderBy("id"), []map[string]any{
			{"id": f.n1.ID}, {"id": f.n2.ID}, {"id": f.n3.ID},
		})
		djangotest.AssertQuerySetEqual(t,
			orm.Query[qAnnotation](db).Filter("notes__in", notes.Filter("note", "n1").Values("id")),
			[]string{"a1"}, func(a qAnnotation) string { return a.Name })
	})
}

// Ported from Django: tests/queries/tests.py::Queries1Tests.test_ticket10432
//
// Go: an iterator over the keys stands for Django's generator.
func TestQueriesTicket10432(t *testing.T) {
	djangotest.EachDB(t, qModels(), func(t *testing.T, db *orm.DB) {
		qSetUp(t, db)
		notes := orm.Query[qNote](db)
		// Testing an empty "__in" filter with a generator as the value.
		djangotest.AssertQuerySetEqual(t, notes.Filter("pk__in", slices.Values([]int64{})),
			[]string{}, qNoteName)
		n, err := notes.First(context.Background())
		if err != nil {
			t.Fatalf("First: %v", err)
		}
		djangotest.AssertQuerySetEqual(t, notes.Filter("pk__in", slices.Values([]int64{n.ID})),
			[]string{n.Note}, qNoteName)
	})
}

// Ported from Django: tests/queries/tests.py::Queries1Tests.test_ticket8439
func TestQueriesTicket8439(t *testing.T) {
	djangotest.EachDB(t, qModels(), func(t *testing.T, db *orm.DB) {
		f := qSetUp(t, db)
		authors := orm.Query[qAuthor](db)
		// Complex combinations of conjunctions, disjunctions and nullable
		// relations.
		djangotest.AssertQuerySetEqual(t, authors.Filter(
			orm.Q("qitem__note__qextrainfo", f.e2).Or(orm.Q("qreport", f.r1, "name", "xyz"))),
			[]string{"a2"}, qAuthorName)
		djangotest.AssertQuerySetEqual(t, authors.Filter(
			orm.Q("qreport", f.r1, "name", "xyz").Or(orm.Q("qitem__note__qextrainfo", f.e2))),
			[]string{"a2"}, qAuthorName)
		djangotest.AssertQuerySetEqual(t, orm.Query[qAnnotation](db).Filter(
			orm.Q("tag__parent", f.t1).Or(orm.Q("notes__note", "n1", "name", "a1"))),
			[]string{"a1"}, func(a qAnnotation) string { return a.Name })
		xx := create(t, db, &qExtraInfo{Info: "xx", Note: fkOf(f.n3)})
		qs := orm.Query[qNote](db).Filter(orm.Q("qextrainfo__qauthor", f.a1).Or(orm.Q("qextrainfo", xx)))
		djangotest.AssertQuerySetEqual(t, qs, []string{"n1", "n3"}, qNoteName)
		djangotest.AssertEqual(t, strings.Count(qSelectSQL(t, qs), "LEFT OUTER JOIN"), 1)
	})
}

// No Go counterpart: tests/queries/tests.py::Queries1Tests.test_ticket17429
// sets Tag._meta.ordering to None at run time; Meta here is fixed for a
// type, and no ordering is a nil Ordering.

// Ported from Django: tests/queries/tests.py::Queries1Tests.test_exclude
func TestQueriesExclude(t *testing.T) {
	djangotest.EachDB(t, qModels(), func(t *testing.T, db *orm.DB) {
		qSetUp(t, db)
		items := orm.Query[qItem](db)
		t4, t3 := orm.Q("tags__name", "t4"), orm.Q("tags__name", "t3")
		djangotest.AssertSequenceEqual(t, qItemIDs(t, items.Exclude("tags__name", "t4")),
			qItemIDs(t, items.Filter(orm.Not(t4))))
		djangotest.AssertSequenceEqual(t, qItemIDs(t, items.Exclude(t4.Or(t3))),
			qItemIDs(t, items.Filter(orm.Not(t4.Or(t3)))))
		djangotest.AssertSequenceEqual(t, qItemIDs(t, items.Exclude(t4.Or(orm.Not(t3)))),
			qItemIDs(t, items.Filter(orm.Not(t4.Or(orm.Not(t3))))))
	})
}

// Ported from Django: tests/queries/tests.py::Queries1Tests.test_nested_exclude
func TestQueriesNestedExclude(t *testing.T) {
	djangotest.EachDB(t, qModels(), func(t *testing.T, db *orm.DB) {
		qSetUp(t, db)
		items := orm.Query[qItem](db)
		t4 := orm.Q("tags__name", "t4")
		djangotest.AssertSequenceEqual(t, qItemIDs(t, items.Exclude(orm.Not(t4))),
			qItemIDs(t, items.Filter(orm.Not(orm.Not(t4)))))
	})
}

// Ported from Django: tests/queries/tests.py::Queries1Tests.test_exclude_in
func TestQueriesExcludeIn(t *testing.T) {
	djangotest.EachDB(t, qModels(), func(t *testing.T, db *orm.DB) {
		qSetUp(t, db)
		items := orm.Query[qItem](db)
		in := orm.Q("tags__name__in", []string{"t4", "t3"})
		djangotest.AssertSequenceEqual(t, qItemIDs(t, items.Exclude(in)),
			qItemIDs(t, items.Filter(orm.Not(in))))
		djangotest.AssertSequenceEqual(t, qItemIDs(t, items.Filter(in)),
			qItemIDs(t, items.Filter(orm.Not(orm.Not(in)))))
	})
}

// Ported from Django: tests/queries/tests.py::Queries1Tests.test_ticket_10790_3
//
// Go: the key of the parent qDumbCategory is read from the link column of
// the child, so the query has no INNER join to the parent table.
func TestQueriesTicket10790Part3(t *testing.T) {
	djangotest.EachDB(t, qModels(), func(t *testing.T, db *orm.DB) {
		qSetUp(t, db)
		cats := orm.Query[qNamedCategory](db)
		// Querying via indirect fields should populate the left outer join
		q := cats.Filter("qtag__isnull", true)
		qAssertJoins(t, q, 0, 1)
		djangotest.AssertEqual(t, len(mustAll(t, q)), 0)

		// Querying across several tables should strip only the last join, while
		// preserving the preceding left outer joins.
		q = cats.Filter("qtag__parent__isnull", true)
		qAssertJoins(t, q, 0, 1)
		djangotest.AssertQuerySetEqual(t, q, []string{"Generic"}, func(c qNamedCategory) string { return c.Name })
	})
}

// Ported from Django: tests/queries/tests.py::Queries1Tests.test_ticket_10790_4
func TestQueriesTicket10790Part4(t *testing.T) {
	djangotest.EachDB(t, qModels(), func(t *testing.T, db *orm.DB) {
		qSetUp(t, db)
		authors := orm.Query[qAuthor](db)
		// Querying across m2m field should not strip the m2m table from join.
		q := authors.Filter("qitem__tags__isnull", true)
		djangotest.AssertQuerySetEqual(t, q, []string{"a2", "a3"}, qAuthorName)
		qAssertJoins(t, q, 0, 2)

		q = authors.Filter("qitem__tags__parent__isnull", true)
		djangotest.AssertQuerySetEqual(t, q, []string{"a1", "a2", "a2", "a3"}, qAuthorName)
		qAssertJoins(t, q, 0, 3)
	})
}

// Ported from Django: tests/queries/tests.py::Queries1Tests.test_ticket_10790_5
func TestQueriesTicket10790Part5(t *testing.T) {
	djangotest.EachDB(t, qModels(), func(t *testing.T, db *orm.DB) {
		qSetUp(t, db)
		authors := orm.Query[qAuthor](db)
		// Querying with isnull=False across m2m field should not create outer
		// joins
		q := authors.Filter("qitem__tags__isnull", false)
		djangotest.AssertQuerySetEqual(t, q, []string{"a1", "a1", "a2", "a2", "a4"}, qAuthorName)
		qAssertJoins(t, q, 2, 0)

		q = authors.Filter("qitem__tags__parent__isnull", false)
		djangotest.AssertQuerySetEqual(t, q, []string{"a1", "a2", "a4"}, qAuthorName)
		qAssertJoins(t, q, 3, 0)

		q = authors.Filter("qitem__tags__parent__parent__isnull", false)
		djangotest.AssertQuerySetEqual(t, q, []string{"a4"}, qAuthorName)
		qAssertJoins(t, q, 4, 0)
	})
}

// Ported from Django: tests/queries/tests.py::Queries1Tests.test_ticket_10790_6
func TestQueriesTicket10790Part6(t *testing.T) {
	djangotest.EachDB(t, qModels(), func(t *testing.T, db *orm.DB) {
		qSetUp(t, db)
		authors := orm.Query[qAuthor](db)
		// Querying with isnull=True across m2m field should not create inner
		// joins and strip last outer join
		q := authors.Filter("qitem__tags__parent__parent__isnull", true)
		djangotest.AssertQuerySetEqual(t, q, []string{"a1", "a1", "a2", "a2", "a2", "a3"}, qAuthorName)
		qAssertJoins(t, q, 0, 4)

		q = authors.Filter("qitem__tags__parent__isnull", true)
		djangotest.AssertQuerySetEqual(t, q, []string{"a1", "a2", "a2", "a3"}, qAuthorName)
		qAssertJoins(t, q, 0, 3)
	})
}

// Ported from Django: tests/queries/tests.py::Queries1Tests.test_ticket_10790_7
func TestQueriesTicket10790Part7(t *testing.T) {
	djangotest.EachDB(t, qModels(), func(t *testing.T, db *orm.DB) {
		qSetUp(t, db)
		authors := orm.Query[qAuthor](db)
		// Reverse querying with isnull should not strip the join
		q := authors.Filter("qitem__isnull", true)
		djangotest.AssertQuerySetEqual(t, q, []string{"a3"}, qAuthorName)
		qAssertJoins(t, q, 0, 1)

		q = authors.Filter("qitem__isnull", false)
		djangotest.AssertQuerySetEqual(t, q, []string{"a1", "a2", "a2", "a4"}, qAuthorName)
		qAssertJoins(t, q, 1, 0)
	})
}

// Ported from Django: tests/queries/tests.py::Queries1Tests.test_ticket_10790_combine
func TestQueriesTicket10790Combine(t *testing.T) {
	djangotest.EachDB(t, qModels(), func(t *testing.T, db *orm.DB) {
		f := qSetUp(t, db)
		tags := orm.Query[qTag](db)
		// Combining queries should not re-populate the left outer join
		q1 := tags.Filter("parent__isnull", true)
		q2 := tags.Filter("parent__isnull", false)

		q3 := q1.Or(q2)
		djangotest.AssertQuerySetEqual(t, q3, []string{"t1", "t2", "t3", "t4", "t5"}, qTagName)
		qAssertJoins(t, q3, 0, 0)

		q3 = q1.And(q2)
		djangotest.AssertQuerySetEqual(t, q3, []string{}, qTagName)
		qAssertJoins(t, q3, 0, 0)

		q2 = tags.Filter("parent", f.t1)
		q3 = q1.Or(q2)
		djangotest.AssertQuerySetEqual(t, q3, []string{"t1", "t2", "t3"}, qTagName)
		qAssertJoins(t, q3, 0, 0)

		q3 = q2.Or(q1)
		djangotest.AssertQuerySetEqual(t, q3, []string{"t1", "t2", "t3"}, qTagName)
		qAssertJoins(t, q3, 0, 0)

		q1 = tags.Filter("parent__isnull", true)
		q2 = tags.Filter("parent__parent__isnull", true)

		q3 = q1.Or(q2)
		djangotest.AssertQuerySetEqual(t, q3, []string{"t1", "t2", "t3"}, qTagName)
		qAssertJoins(t, q3, 0, 1)

		q3 = q2.Or(q1)
		djangotest.AssertQuerySetEqual(t, q3, []string{"t1", "t2", "t3"}, qTagName)
		qAssertJoins(t, q3, 0, 1)
	})
}

// Ported from Django: tests/queries/tests.py::Queries1Tests.test_ticket_20250
func TestQueriesTicket20250(t *testing.T) {
	djangotest.EachDB(t, qModels(), func(t *testing.T, db *orm.DB) {
		qSetUp(t, db)
		// A negated Q along with an annotated queryset failed in Django 1.4
		qs := orm.Query[qAuthor](db).Annotate(orm.Count("qitem"))
		qs = qs.Filter(orm.Not(orm.Q("extra__value", 0))).OrderBy("name")
		if sql := qSelectSQL(t, qs); !strings.Contains(sql, "SELECT") {
			t.Errorf("no SELECT: %s", sql)
		}
		djangotest.AssertQuerySetEqual(t, qs, []string{"a1", "a2", "a3", "a4"}, qAuthorName)
	})
}

// Ported from Django: tests/queries/tests.py::Queries1Tests.test_excluded_intermediary_m2m_table_joined
func TestQueriesExcludedIntermediaryM2MTableJoined(t *testing.T) {
	djangotest.EachDB(t, qModels(), func(t *testing.T, db *orm.DB) {
		qSetUp(t, db)
		notes := orm.Query[qNote](db)
		djangotest.AssertQuerySetEqual(t, notes.Filter(orm.Not(orm.Q("tag__qannotation__name", orm.F("note")))),
			[]string{"n1", "n2", "n3"}, qNoteName)
		djangotest.AssertQuerySetEqual(t,
			notes.Filter("tag__qannotation__name", "a1").Filter(orm.Not(orm.Q("tag__qannotation__name", orm.F("note")))),
			[]string{}, qNoteName)
	})
}

// Ported from Django: tests/queries/tests.py::Queries1Tests.test_combining_does_not_mutate
func TestQueriesCombiningDoesNotMutate(t *testing.T) {
	djangotest.EachDB(t, qModels(), func(t *testing.T, db *orm.DB) {
		qSetUp(t, db)
		allAuthors := orm.Query[qAuthor](db)
		authorsWithReport := orm.Query[qAuthor](db).Filter(
			orm.Exists(orm.Query[qReport](db).Filter("creator__pk", orm.OuterRef("id"))))
		authorsWithoutReport := allAuthors.Exclude("pk__in", authorsWithReport)
		itemsBefore := orm.Query[qItem](db).Filter("creator__in", authorsWithoutReport)
		want := []string{"two", "three", "four"}
		djangotest.AssertQuerySetEqual(t, itemsBefore, want, qItemName, djangotest.Unordered())
		// Combining querysets doesn't mutate them.
		allAuthors.Or(authorsWithReport)
		allAuthors.And(authorsWithReport)

		authorsWithoutReport = allAuthors.Exclude("pk__in", authorsWithReport)
		itemsAfter := orm.Query[qItem](db).Filter("creator__in", authorsWithoutReport)
		djangotest.AssertQuerySetEqual(t, itemsAfter, want, qItemName, djangotest.Unordered())
		djangotest.AssertSequenceEqual(t, qItemIDs(t, itemsBefore), qItemIDs(t, itemsAfter), djangotest.Unordered())
	})
}

// Ported from Django: tests/queries/tests.py::Queries1Tests.test_union_values_subquery
func TestQueriesUnionValuesSubquery(t *testing.T) {
	djangotest.EachDB(t, qModels(), func(t *testing.T, db *orm.DB) {
		qSetUp(t, db)
		authors := orm.Query[qAuthor](db)
		items := orm.Query[qItem](db).Filter("creator", orm.OuterRef("pk"))
		itemAuthors := authors.Annotate("is_creator", orm.Exists(items)).OrderBy()
		reports := orm.Query[qReport](db).Filter("creator", orm.OuterRef("pk"))
		reportAuthors := authors.Annotate("is_creator", orm.Exists(reports)).OrderBy()
		allAuthors := itemAuthors.Union(reportAuthors).OrderBy("is_creator")
		assertFlat(t, allAuthors.ValuesList("is_creator"), []any{false, true})
	})
}
