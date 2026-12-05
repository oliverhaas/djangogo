package orm_test

import (
	"context"
	"fmt"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/oliverhaas/djangogo/djangotest"
	"github.com/oliverhaas/djangogo/orm"
)

// Ports of the smaller test classes of Django's tests/queries/tests.py, from
// SelectRelatedTests to NullJoinPromotionOrTest.

// Ported from Django: tests/queries/tests.py::SelectRelatedTests.test_tickets_3045_3288
func TestQueriesTickets3045And3288(t *testing.T) {
	djangotest.EachDB(t, qModels(), func(t *testing.T, db *orm.DB) {
		// SelectRelated with no fields follows the circular relations of X
		// and Y to a fixed depth, and does not loop.
		djangotest.AssertEqual(t, len(mustAll(t, orm.Query[qX](db))), 0)
		djangotest.AssertEqual(t, len(mustAll(t, orm.Query[qX](db).SelectRelated())), 0)
	})
}

// Ported from Django: tests/queries/tests.py::SubclassFKTests.test_ticket7778
func TestQueriesTicket7778(t *testing.T) {
	djangotest.EachDB(t, qModels(), func(t *testing.T, db *orm.DB) {
		// A child model whose parent is the target of a foreign key that
		// links back deletes with its parent.
		celebs := orm.Query[qCelebrity](db)
		numCelebs := mustCount(t, celebs)
		tvc := create(t, db, &qTvChef{qCelebrity: qCelebrity{Name: "Huey"}})
		djangotest.AssertEqual(t, mustCount(t, celebs), numCelebs+1)
		create(t, db, &qFan{FanOf: fkTo[qCelebrity](tvc.ID)})
		create(t, db, &qFan{FanOf: fkTo[qCelebrity](tvc.ID)})
		if _, err := orm.Query[qTvChef](db).Filter("pk", tvc.ID).Delete(context.Background()); err != nil {
			t.Fatalf("Delete: %v", err)
		}
		// The parent object is deleted as well.
		djangotest.AssertEqual(t, mustCount(t, celebs), numCelebs)
	})
}

// Ported from Django: tests/queries/tests.py::CustomPkTests.test_ticket7371
func TestQueriesTicket7371(t *testing.T) {
	djangotest.EachDB(t, qModels(), func(t *testing.T, db *orm.DB) {
		djangotest.AssertEqual(t, len(mustAll(t, orm.Query[qRelated](db).OrderBy("custom"))), 0)
	})
}

// Ported from Django: tests/queries/tests.py::NullableRelOrderingTests.test_ticket10028
func TestQueriesTicket10028(t *testing.T) {
	djangotest.EachDB(t, qModels(), func(t *testing.T, db *orm.DB) {
		// Ordering by a model behind a nullable relation uses outer joins,
		// so that every row is in the result.
		p1 := create(t, db, &qPlaything{Name: "p1"})
		djangotest.AssertQuerySetEqual(t, orm.Query[qPlaything](db), []int64{p1.ID},
			func(p qPlaything) int64 { return p.ID })
	})
}

// Ported from Django: tests/queries/tests.py::NullableRelOrderingTests.test_join_already_in_query
func TestQueriesJoinAlreadyInQuery(t *testing.T) {
	djangotest.EachDB(t, qModels(), func(t *testing.T, db *orm.DB) {
		// Ordering by a model behind a nullable relation does not change
		// the type of the joins the query has already.
		create(t, db, &qPlaything{Name: "p1"})
		s := create(t, db, &qSingleObject{Name: "s"})
		f := int64(1)
		r := create(t, db, &qRelatedObject{Single: fkOf(s), F: &f})
		p2 := create(t, db, &qPlaything{Name: "p2", Others: fkOf(r)})
		things := orm.Query[qPlaything](db)
		qs := things.Filter("others__isnull", false).OrderBy("pk")
		if sql := qSelectSQL(t, qs); strings.Contains(sql, "JOIN") {
			t.Errorf("others__isnull joins: %s", sql)
		}
		qs = things.Filter("others__f__isnull", false).OrderBy("pk")
		if sql := qSelectSQL(t, qs); !strings.Contains(sql, "INNER") {
			t.Errorf("others__f__isnull has no INNER join: %s", sql)
		}
		qs = qs.OrderBy().OrderBy("others__single__name")
		// The ordering by others__single__name adds one join, to single,
		// which is a LEFT join. The join to the related objects stays
		// INNER.
		sql := qSelectSQL(t, qs)
		djangotest.AssertEqual(t, strings.Count(sql, "LEFT"), 1)
		djangotest.AssertEqual(t, strings.Count(sql, "INNER"), 1)
		djangotest.AssertQuerySetEqual(t, qs, []int64{p2.ID}, func(p qPlaything) int64 { return p.ID })
	})
}

// Ported from Django: tests/queries/tests.py::DisjunctiveFilterTests.test_ticket7872
func TestQueriesTicket7872(t *testing.T) {
	djangotest.EachDB(t, qModels(), func(t *testing.T, db *orm.DB) {
		n1 := create(t, db, &qNote{ID: 1, Note: "n1", Misc: "foo"})
		create(t, db, &qExtraInfo{Info: "e1", Note: fkOf(n1)})
		// No Join row relates to the LeafA.
		l1 := create(t, db, &qLeafA{Data: "first"})
		leafs := orm.Query[qLeafA](db)
		byID := func(l qLeafA) int64 { return l.ID }
		djangotest.AssertQuerySetEqual(t, leafs, []int64{l1.ID}, byID)
		djangotest.AssertQuerySetEqual(t,
			leafs.Filter(orm.Q("data", "first").Or(orm.Q("qjoin__b__data", "second"))),
			[]int64{l1.ID}, byID)
	})
}

// Ported from Django: tests/queries/tests.py::RawQueriesTests.test_ticket14729
func TestQueriesTicket14729(t *testing.T) {
	djangotest.EachDB(t, qModels(), func(t *testing.T, db *orm.DB) {
		create(t, db, &qNote{ID: 1, Note: "n1", Misc: "foo"})
		note, _ := db.Registry().ModelOf(&qNote{})
		// The text of a raw query shows its parameters in place.
		query := "SELECT * FROM " + note.Table() + " WHERE note = ?"
		qs := orm.Raw[qNote](db, query, "n1")
		djangotest.AssertEqual(t, qs.String(),
			"<RawQuerySet: SELECT * FROM "+note.Table()+" WHERE note = n1>")
		query = "SELECT * FROM " + note.Table() + " WHERE note = ? and misc = ?"
		qs = orm.Raw[qNote](db, query, "n1", "foo")
		djangotest.AssertEqual(t, qs.String(),
			"<RawQuerySet: SELECT * FROM "+note.Table()+" WHERE note = n1 and misc = foo>")
	})
}

// Ported from Django: tests/queries/tests.py::GeneratorExpressionTests.test_ticket10432
func TestQueriesGeneratorExpressionTicket10432(t *testing.T) {
	djangotest.EachDB(t, qModels(), func(t *testing.T, db *orm.DB) {
		// An empty iterator is a valid value of an __in lookup.
		djangotest.AssertEqual(t,
			len(mustAll(t, orm.Query[qNote](db).Filter("pk__in", slices.Values([]int64{})))), 0)
	})
}

// qCapturedSQL runs fn and returns the statement of the one query it runs.
func qCapturedSQL(t *testing.T, db *orm.DB, fn func()) string {
	t.Helper()
	capture := djangotest.CaptureQueries(db)
	fn()
	capture.Stop()
	if capture.Len() != 1 {
		t.Fatalf("ran %d queries, want 1", capture.Len())
	}
	return capture.Queries()[0].SQL
}

// Ported from Django: tests/queries/tests.py::ExistsSql.test_distinct_exists
func TestQueriesDistinctExists(t *testing.T) {
	djangotest.EachDB(t, qModels(), func(t *testing.T, db *orm.DB) {
		sql := qCapturedSQL(t, db, func() {
			djangotest.AssertEqual(t, mustExists(t, orm.Query[qArticle](db).Distinct()), false)
		})
		// Exists drops the selected columns of a DISTINCT query.
		if strings.Contains(sql, `"id"`) || strings.Contains(sql, `"name"`) {
			t.Errorf("distinct exists selects the columns: %s", sql)
		}
	})
}

// Ported from Django: tests/queries/tests.py::ExistsSql.test_sliced_distinct_exists
func TestQueriesSlicedDistinctExists(t *testing.T) {
	djangotest.EachDB(t, qModels(), func(t *testing.T, db *orm.DB) {
		sql := qCapturedSQL(t, db, func() {
			djangotest.AssertEqual(t,
				mustExists(t, orm.Query[qArticle](db).Distinct().Offset(1).Limit(2)), false)
		})
		// A slice keeps the columns: they decide which rows are distinct.
		if !strings.Contains(sql, `"id"`) || !strings.Contains(sql, `"name"`) {
			t.Errorf("sliced distinct exists drops the columns: %s", sql)
		}
	})
}

// qSetUpSubquery creates the rows of SubqueryTests.setUpTestData.
func qSetUpSubquery(t *testing.T, db *orm.DB) {
	t.Helper()
	for i, name := range []string{"first", "second", "third", "fourth"} {
		create(t, db, &qNamedCategory{qDumbCategory: qDumbCategory{ID: int64(i + 1)}, Name: name})
	}
}

// Ported from Django: tests/queries/tests.py::SubqueryTests.test_related_sliced_subquery
func TestQueriesRelatedSlicedSubquery(t *testing.T) {
	djangotest.EachDB(t, qModels(), func(t *testing.T, db *orm.DB) {
		qSetUpSubquery(t, db)
		// The condition of a relation takes a sliced subquery.
		generic := create(t, db, &qNamedCategory{qDumbCategory: qDumbCategory{ID: 5}, Name: "Generic"})
		t1 := create(t, db, &qTag{Name: "t1", Category: fkOf(generic)})
		t2 := create(t, db, &qTag{Name: "t2", Category: fkOf(generic)})
		create(t, db, &qManagedModel{Data: "mm1", Tag: fkOf(t1), Public: true})
		mm2 := create(t, db, &qManagedModel{Data: "mm2", Tag: fkOf(t2), Public: true})
		normal := orm.NewManager[qManagedModel]("normal_manager", nil)
		query := normal.Query(db).Filter("tag__in", orm.Query[qTag](db).OrderBy("-id").Limit(1))
		djangotest.AssertQuerySetEqual(t, query, []int64{mm2.ID},
			func(m qManagedModel) int64 { return m.ID }, djangotest.Unordered())
	})
}

// Ported from Django: tests/queries/tests.py::SubqueryTests.test_distinct_ordered_sliced_subquery
func TestQueriesDistinctOrderedSlicedSubquery(t *testing.T) {
	djangotest.EachDB(t, qModels(), func(t *testing.T, db *orm.DB) {
		qSetUpSubquery(t, db)
		cats := orm.Query[qNamedCategory](db)
		// The subquery selects the primary key.
		assertFlat(t, cats.Filter("id__in", cats.Distinct().OrderBy("name").Limit(2)).
			OrderBy("name").ValuesList("name"), []any{"first", "fourth"})
		// The subquery selects id itself.
		assertFlat(t, cats.Filter("id__in", cats.Distinct().OrderBy("-name").Values("id").Limit(2)).
			OrderBy("name").ValuesList("name"), []any{"second", "third"})
		// The subquery selects an annotation.
		dumb := orm.Query[qDumbCategory](db)
		assertFlat(t, dumb.Filter("id__in", dumb.Annotate("double_id", orm.F("id").Mul(2)).
			OrderBy("id").Distinct().Values("double_id").Limit(2)).
			OrderBy("id").ValuesList("id"), []any{int64(2), int64(4)})
	})
}

// Ported from Django: tests/queries/tests.py::CloneTests.test_evaluated_queryset_as_argument
//
// Go: a QuerySet keeps no result cache and is not pickled; the test uses a
// queryset that ran before as the value of a lookup.
func TestQueriesEvaluatedQuerysetAsArgument(t *testing.T) {
	djangotest.EachDB(t, qModels(), func(t *testing.T, db *orm.DB) {
		n := create(t, db, &qNote{Note: "Test1", Misc: "misc"})
		create(t, db, &qExtraInfo{Info: "good", Note: fkOf(n)})
		nList := orm.Query[qNote](db)
		mustAll(t, nList)
		got := mustAll(t, orm.Query[qExtraInfo](db).Filter("note__in", nList).Limit(1))
		djangotest.AssertEqual(t, got[0].Info, "good")
	})
}

// No Go counterpart: tests/queries/tests.py::CloneTests.test_no_model_options_cloning checks that cloning does not deepcopy the model options; Go clones copy no model metadata.

// No Go counterpart: tests/queries/tests.py::CloneTests.test_no_fields_cloning checks that cloning does not deepcopy model fields; Go clones copy no fields.

// qSetUpWeirdSlicing creates the rows of WeirdQuerysetSlicingTests.setUpTestData.
func qSetUpWeirdSlicing(t *testing.T, db *orm.DB) {
	t.Helper()
	create(t, db, &qNumber{Num: 1})
	create(t, db, &qNumber{Num: 2})
	for _, name := range []string{"one", "two", "three", "four"} {
		create(t, db, &qArticle{Name: name, Created: time.Now()})
	}
	food := create(t, db, &qFood{Name: "spam"})
	create(t, db, &qEaten{Meal: "spam with eggs", Food: fkOf(food)})
}

// Ported from Django: tests/queries/tests.py::WeirdQuerysetSlicingTests.test_empty_resultset_sql
func TestQueriesEmptyResultsetSQL(t *testing.T) {
	djangotest.EachDB(t, qModels(), func(t *testing.T, db *orm.DB) {
		qSetUpWeirdSlicing(t, db)
		// An empty slice runs no query (ticket #12192).
		djangotest.AssertNumQueries(t, db, 0, func() {
			mustAll(t, orm.Query[qNumber](db).Offset(1).Limit(0))
		})
	})
}

// Ported from Django: tests/queries/tests.py::WeirdQuerysetSlicingTests.test_empty_sliced_subquery_exclude
func TestQueriesEmptySlicedSubqueryExclude(t *testing.T) {
	djangotest.EachDB(t, qModels(), func(t *testing.T, db *orm.DB) {
		qSetUpWeirdSlicing(t, db)
		djangotest.AssertEqual(t, mustCount(t, orm.Query[qEaten](db).
			Exclude("food__in", orm.Query[qFood](db).Limit(0))), 1)
	})
}

// Ported from Django: tests/queries/tests.py::WeirdQuerysetSlicingTests.test_zero_length_values_slicing
func TestQueriesZeroLengthValuesSlicing(t *testing.T) {
	djangotest.EachDB(t, qModels(), func(t *testing.T, db *orm.DB) {
		qSetUpWeirdSlicing(t, db)
		n := 42
		articles := orm.Query[qArticle](db)
		djangotest.AssertNumQueries(t, db, 0, func() {
			assertValues(t, articles.Values().Offset(n).Limit(0), []map[string]any{})
			assertValuesList(t, articles.ValuesList().Offset(n).Limit(0), [][]any{})
		})
	})
}

// Ported from Django: tests/queries/tests.py::EscapingTests.test_ticket_7302
func TestQueriesTicket7302(t *testing.T) {
	djangotest.EachDB(t, qModels(), func(t *testing.T, db *orm.DB) {
		// Reserved names are quoted.
		rA := create(t, db, &qReservedName{Name: "a", Order: 42})
		rB := create(t, db, &qReservedName{Name: "b", Order: 37})
		id := func(r qReservedName) int64 { return r.ID }
		djangotest.AssertQuerySetEqual(t, orm.Query[qReservedName](db).OrderBy("order"), []int64{rB.ID, rA.ID}, id)
		djangotest.AssertQuerySetEqual(t, orm.Query[qReservedName](db).Extra(orm.Extra{
			Select: erSelect("stuff", "name"), OrderBy: []string{"order", "stuff"},
		}), []int64{rB.ID, rA.ID}, id)
	})
}

// Ported from Django: tests/queries/tests.py::IsNullTests.test_primary_key
func TestQueriesIsNullPrimaryKey(t *testing.T) {
	djangotest.EachDB(t, qModels(), func(t *testing.T, db *orm.DB) {
		custom := create(t, db, &qCustomPk{Name: "pk"})
		null := create(t, db, &qRelated{})
		notnull := create(t, db, &qRelated{Custom: fkOf(custom)})
		related := orm.Query[qRelated](db)
		byID := func(r qRelated) int64 { return r.ID }
		djangotest.AssertQuerySetEqual(t, related.Filter("custom__isnull", false), []int64{notnull.ID}, byID)
		djangotest.AssertQuerySetEqual(t, related.Filter("custom__isnull", true), []int64{null.ID}, byID)
	})
}

// qSetUpConditional creates the rows of ConditionalTests.setUpTestData.
func qSetUpConditional(t *testing.T, db *orm.DB) {
	t.Helper()
	generic := create(t, db, &qNamedCategory{Name: "Generic"})
	t1 := create(t, db, &qTag{Name: "t1", Category: fkOf(generic)})
	create(t, db, &qTag{Name: "t2", Parent: fkOf(t1), Category: fkOf(generic)})
	t3 := create(t, db, &qTag{Name: "t3", Parent: fkOf(t1)})
	create(t, db, &qTag{Name: "t4", Parent: fkOf(t3)})
	create(t, db, &qTag{Name: "t5", Parent: fkOf(t3)})
}

// Ported from Django: tests/queries/tests.py::ConditionalTests.test_infinite_loop
func TestQueriesInfiniteLoop(t *testing.T) {
	djangotest.EachDB(t, qModels(), func(t *testing.T, db *orm.DB) {
		qSetUpConditional(t, db)
		ctx := context.Background()
		// A default ordering on foreign keys in a cycle loops; the ORM
		// detects it.
		_, err := orm.Query[qLoopX](db).All(ctx)
		assertFieldError(t, err, "Infinite loop caused by ordering.")
		_, err = orm.Query[qLoopZ](db).All(ctx)
		assertFieldError(t, err, "Infinite loop caused by ordering.")
		// Tag has no default ordering, so ordering by parent orders by the
		// primary key of the parent and does not loop.
		djangotest.AssertEqual(t, len(mustAll(t, orm.Query[qTag](db).OrderBy("parent"))), 5)
		// Ordering along the linked fields without the default ordering
		// works.
		djangotest.AssertEqual(t, len(mustAll(t, orm.Query[qLoopX](db).OrderBy("y__x__y__x__id"))), 0)
	})
}

// No Go counterpart: tests/queries/tests.py::ConditionalTests.test_null_ordering_added needs requires_explicit_null_ordering_when_grouping, a MySQL feature.

// Ported from Django: tests/queries/tests.py::ConditionalTests.test_in_list_limit
func TestQueriesInListLimit(t *testing.T) {
	djangotest.EachDB(t, qModels(), func(t *testing.T, db *orm.DB) {
		qSetUpConditional(t, db)
		// The in lookup works with lists of 1000 items or more.
		numbers := make([]int64, 2050)
		objs := make([]*qNumber, len(numbers))
		for i := range numbers {
			numbers[i] = int64(i)
			objs[i] = &qNumber{Num: int64(i)}
		}
		if err := orm.Query[qNumber](db).BulkCreate(context.Background(), objs); err != nil {
			t.Fatalf("BulkCreate: %v", err)
		}
		for _, number := range []int{1000, 1001, 2000, len(numbers)} {
			t.Run(fmt.Sprint(number), func(t *testing.T) {
				djangotest.AssertEqual(t,
					mustCount(t, orm.Query[qNumber](db).Filter("num__in", numbers[:number])), int64(number))
			})
		}
	})
}

// qSetUpUnion creates the rows of UnionTests.setUpTestData.
func qSetUpUnion(t *testing.T, db *orm.DB) {
	t.Helper()
	as := make([]*qObjectA, 0, 3)
	for _, name := range []string{"one", "two", "three"} {
		as = append(as, create(t, db, &qObjectA{Name: name}))
	}
	bs := []*qObjectB{
		create(t, db, &qObjectB{Name: "un", Num: 1, Objecta: fkOf(as[0])}),
		create(t, db, &qObjectB{Name: "deux", Num: 2, Objecta: fkOf(as[0])}),
		create(t, db, &qObjectB{Name: "trois", Num: 3, Objecta: fkOf(as[2])}),
	}
	create(t, db, &qObjectC{Name: "ein", Objecta: fkOf(as[2]), Objectb: fkOf(bs[2])})
	create(t, db, &qObjectC{Name: "zwei", Objecta: fkOf(as[1]), Objectb: fkOf(bs[1])})
}

// qCheckUnion checks that the union of the rows of q1 and q2 is the set of
// the rows of q1 OR q2.
func qCheckUnion[T any](t *testing.T, db *orm.DB, id func(T) int64, q1, q2 orm.Cond) {
	t.Helper()
	ids := func(qs *orm.QuerySet[T]) map[int64]bool {
		set := map[int64]bool{}
		for _, row := range mustAll(t, qs) {
			set[id(row)] = true
		}
		return set
	}
	all := orm.Query[T](db)
	both := ids(all.Filter(q1.Or(q2)))
	union := ids(all.Filter(q1))
	for k := range ids(all.Filter(q2)) {
		union[k] = true
	}
	djangotest.AssertEqual(t, union, both)
}

// qObjectAID returns the primary key of an ObjectA.
func qObjectAID(o qObjectA) int64 { return o.ID }

// qObjectBID returns the primary key of an ObjectB.
func qObjectBID(o qObjectB) int64 { return o.ID }

// Ported from Django: tests/queries/tests.py::UnionTests.test_A_AB
func TestQueriesUnionAAB(t *testing.T) {
	djangotest.EachDB(t, qModels(), func(t *testing.T, db *orm.DB) {
		qSetUpUnion(t, db)
		qCheckUnion(t, db, qObjectAID, orm.Q("name", "two"), orm.Q("qobjectb__name", "deux"))
	})
}

// Ported from Django: tests/queries/tests.py::UnionTests.test_A_AB2
func TestQueriesUnionAAB2(t *testing.T) {
	djangotest.EachDB(t, qModels(), func(t *testing.T, db *orm.DB) {
		qSetUpUnion(t, db)
		qCheckUnion(t, db, qObjectAID, orm.Q("name", "two"),
			orm.Q("qobjectb__name", "deux", "qobjectb__num", 2))
	})
}

// Ported from Django: tests/queries/tests.py::UnionTests.test_AB_ACB
func TestQueriesUnionABACB(t *testing.T) {
	djangotest.EachDB(t, qModels(), func(t *testing.T, db *orm.DB) {
		qSetUpUnion(t, db)
		qCheckUnion(t, db, qObjectAID, orm.Q("qobjectb__name", "deux"),
			orm.Q("qobjectc__objectb__name", "deux"))
	})
}

// Ported from Django: tests/queries/tests.py::UnionTests.test_BAB_BAC
func TestQueriesUnionBABBAC(t *testing.T) {
	djangotest.EachDB(t, qModels(), func(t *testing.T, db *orm.DB) {
		qSetUpUnion(t, db)
		qCheckUnion(t, db, qObjectBID, orm.Q("objecta__qobjectb__name", "deux"),
			orm.Q("objecta__qobjectc__name", "ein"))
	})
}

// Ported from Django: tests/queries/tests.py::UnionTests.test_BAB_BACB
func TestQueriesUnionBABBACB(t *testing.T) {
	djangotest.EachDB(t, qModels(), func(t *testing.T, db *orm.DB) {
		qSetUpUnion(t, db)
		qCheckUnion(t, db, qObjectBID, orm.Q("objecta__qobjectb__name", "deux"),
			orm.Q("objecta__qobjectc__objectb__name", "trois"))
	})
}

// Ported from Django: tests/queries/tests.py::UnionTests.test_BA_BCA__BAB_BAC_BCA
func TestQueriesUnionBABCABABBACBCA(t *testing.T) {
	djangotest.EachDB(t, qModels(), func(t *testing.T, db *orm.DB) {
		qSetUpUnion(t, db)
		qCheckUnion(t, db, qObjectBID,
			orm.Q("objecta__name", "one", "qobjectc__objecta__name", "two"),
			orm.Q("objecta__qobjectc__name", "ein", "qobjectc__objecta__name", "three",
				"objecta__qobjectb__name", "trois"))
	})
}

// Ported from Django: tests/queries/tests.py::DefaultValuesInsertTest.test_no_extra_params
func TestQueriesNoExtraParams(t *testing.T) {
	djangotest.EachDB(t, qModels(), func(t *testing.T, db *orm.DB) {
		// A model with only the primary key inserts (#17056).
		create(t, db, &qDumbCategory{})
	})
}

// qExcludeFixture holds the rows of ExcludeTests.setUpTestData.
type qExcludeFixture struct {
	f2     *qFood
	j1, j2 *qJob
	r1, r2 *qResponsibility
}

// qSetUpExclude creates the rows of ExcludeTests.setUpTestData.
func qSetUpExclude(t *testing.T, db *orm.DB) *qExcludeFixture {
	t.Helper()
	f := &qExcludeFixture{}
	f1 := create(t, db, &qFood{Name: "apples"})
	f.f2 = create(t, db, &qFood{Name: "oranges"})
	create(t, db, &qEaten{Food: fkOf(f1), Meal: "dinner"})
	f.j1 = create(t, db, &qJob{Name: "Manager"})
	f.r1 = create(t, db, &qResponsibility{Description: "Playing golf"})
	f.j2 = create(t, db, &qJob{Name: "Programmer"})
	f.r2 = create(t, db, &qResponsibility{Description: "Programming"})
	create(t, db, &qJobResponsibilities{Job: fkOf(f.j1), Responsibility: fkOf(f.r1)})
	create(t, db, &qJobResponsibilities{Job: fkOf(f.j2), Responsibility: fkOf(f.r2)})
	return f
}

// Ported from Django: tests/queries/tests.py::ExcludeTests.test_exclude_m2m_through
func TestQueriesExcludeM2MThrough(t *testing.T) {
	djangotest.EachDB(t, qModels(), func(t *testing.T, db *orm.DB) {
		qSetUpExclude(t, db)
		ctx := context.Background()
		person := func(name string) *qPerson {
			p, _, err := orm.Query[qPerson](db).GetOrCreate(ctx, nil, "name", name)
			if err != nil {
				t.Fatalf("GetOrCreate: %v", err)
			}
			return &p
		}
		company := func(name string) *qCompany {
			c, _, err := orm.Query[qCompany](db).GetOrCreate(ctx, nil, "name", name)
			if err != nil {
				t.Fatalf("GetOrCreate: %v", err)
			}
			return &c
		}
		alex, jane := person("Alex"), person("Jane")
		oracle, google, microsoft, intel := company("Oracle"), company("Google"), company("Microsoft"), company("Intel")
		employ := func(employer *qCompany, employee *qPerson, title string) {
			_, _, err := orm.Query[qEmployment](db).GetOrCreate(ctx, nil,
				"employee", employee, "employer", employer, "title", title)
			if err != nil {
				t.Fatalf("GetOrCreate: %v", err)
			}
		}
		employ(oracle, alex, "Engineer")
		employ(oracle, alex, "Developer")
		employ(google, alex, "Engineer")
		employ(google, alex, "Manager")
		employ(microsoft, alex, "Manager")
		employ(intel, alex, "Manager")
		employ(microsoft, jane, "Developer")
		employ(intel, jane, "Manager")

		byID := func(c qCompany) int64 { return c.ID }
		employers := orm.Related[qCompany](db, alex, "employers")
		techTitles := []string{"Engineer", "Developer"}
		djangotest.AssertQuerySetEqual(t,
			employers.Filter("qemployment__title__in", techTitles).Distinct().OrderBy("name"),
			[]int64{google.ID, oracle.ID}, byID)

		nontech := employers.Exclude("qemployment__title__in", techTitles).Distinct().OrderBy("name")
		sql := qCapturedSQL(t, db, func() {
			djangotest.AssertQuerySetEqual(t, nontech, []int64{google.ID, intel.ID, microsoft.ID}, byID)
		})
		// The id of Company is in the SELECT and the INNER JOIN, not in the
		// EXISTS: a reused alias needs no reference to the outer query.
		m, _ := db.Registry().ModelOf(&qCompany{})
		companyID := fmt.Sprintf(`"%s"."id"`, m.Table())
		djangotest.AssertEqual(t, strings.Count(sql, companyID), 2)
	})
}

// Ported from Django: tests/queries/tests.py::ExcludeTests.test_subquery_exclude_outerref
func TestQueriesSubqueryExcludeOuterRef(t *testing.T) {
	djangotest.EachDB(t, qModels(), func(t *testing.T, db *orm.DB) {
		f := qSetUpExclude(t, db)
		qs := orm.Query[qJobResponsibilities](db).Filter(
			orm.Exists(orm.Query[qResponsibility](db).Exclude("jobs", orm.OuterRef("job"))))
		djangotest.AssertEqual(t, mustExists(t, qs), true)
		if _, err := orm.Query[qResponsibility](db).Filter("pk", f.r1.ID).Delete(context.Background()); err != nil {
			t.Fatalf("Delete: %v", err)
		}
		djangotest.AssertEqual(t, mustExists(t, qs), false)
	})
}

// Ported from Django: tests/queries/tests.py::ExcludeTests.test_exclude_unsaved_object
func TestQueriesExcludeUnsavedObject(t *testing.T) {
	djangotest.EachDB(t, qModels(), func(t *testing.T, db *orm.DB) {
		qSetUpExclude(t, db)
		ctx := context.Background()
		company := create(t, db, &qCompany{Name: "Django"})
		msg := "odel instances passed to related filters must be saved"
		_, err := orm.Query[qEmployment](db).Exclude("employer", &qCompany{Name: "unsaved"}).All(ctx)
		assertErrorContains(t, err, msg)
		_, err = orm.Query[qEmployment](db).
			Exclude("employer__in", []*qCompany{company, {Name: "unsaved"}}).All(ctx)
		assertErrorContains(t, err, msg)
		_, err = orm.Query[qStaffUser](db).Exclude("staff", &qStaff{Name: "unsaved"}).All(ctx)
		assertErrorContains(t, err, msg)
	})
}

// q17600Fixture holds the rows of ExcludeTest17600.setUpTestData.
type q17600Fixture struct {
	o1, o2, o3 *qOrder
}

// qSetUp17600 creates the rows of ExcludeTest17600.setUpTestData.
func qSetUp17600(t *testing.T, db *orm.DB) *q17600Fixture {
	t.Helper()
	f := &q17600Fixture{
		o1: create(t, db, &qOrder{ID: 1}),
		o2: create(t, db, &qOrder{ID: 2}),
		o3: create(t, db, &qOrder{ID: 3}),
	}
	// Items of the first order with one status, of the second and third
	// with mixed ones.
	for _, item := range []struct {
		order  *qOrder
		status int64
	}{
		{f.o1, 1},
		{f.o1, 1},
		{f.o1, 1},
		{f.o2, 1},
		{f.o2, 2},
		{f.o2, 3},
		{f.o3, 2},
		{f.o3, 3},
		{f.o3, 4},
	} {
		create(t, db, &qOrderItem{Order: fkOf(item.order), Status: item.status})
	}
	return f
}

// qOrderIDs returns the primary keys of the orders of qs in their order.
func qOrderIDs(t *testing.T, qs *orm.QuerySet[qOrder]) []int64 {
	t.Helper()
	rows := mustAll(t, qs)
	ids := make([]int64, len(rows))
	for i, o := range rows {
		ids[i] = o.ID
	}
	return ids
}

// Ported from Django: tests/queries/tests.py::ExcludeTest17600.test_exclude_with_q_is_equal_to_plain_exclude
func TestQueriesExcludeWithQIsEqualToPlainExclude(t *testing.T) {
	djangotest.EachDB(t, qModels(), func(t *testing.T, db *orm.DB) {
		qSetUp17600(t, db)
		orders := orm.Query[qOrder](db)
		djangotest.AssertEqual(t,
			qOrderIDs(t, orders.Exclude("items__status", 1).Distinct()),
			qOrderIDs(t, orders.Exclude(orm.Q("items__status", 1)).Distinct()))
	})
}

// Ported from Django: tests/queries/tests.py::ExcludeTest17600.test_exclude_with_q_is_equal_to_plain_exclude_variation
func TestQueriesExcludeWithQIsEqualToPlainExcludeVariation(t *testing.T) {
	djangotest.EachDB(t, qModels(), func(t *testing.T, db *orm.DB) {
		qSetUp17600(t, db)
		orders := orm.Query[qOrder](db)
		djangotest.AssertEqual(t,
			qOrderIDs(t, orders.Exclude("items__status", 1)),
			qOrderIDs(t, orders.Exclude(orm.Q("items__status", 1)).Distinct()))
	})
}

// No Go counterpart: tests/queries/tests.py::ExcludeTest17600.test_only_orders_with_all_items_having_status_1 is an expected failure in Django.

// Ported from Django: tests/queries/tests.py::EmptyStringsAsNullTest.test_joined_exclude
func TestQueriesJoinedExclude(t *testing.T) {
	djangotest.EachDB(t, qModels(), func(t *testing.T, db *orm.DB) {
		nc := create(t, db, &qNamedCategory{Name: ""})
		djangotest.AssertQuerySetEqual(t,
			orm.Query[qDumbCategory](db).Exclude("qnamedcategory__name__in", []string{"nonexistent"}),
			[]int64{nc.ID}, func(c qDumbCategory) int64 { return c.ID })
	})
}

// Ported from Django: tests/queries/tests.py::ProxyQueryCleanupTest.test_evaluated_proxy_count
func TestQueriesEvaluatedProxyCount(t *testing.T) {
	djangotest.EachDB(t, qModels(), func(t *testing.T, db *orm.DB) {
		// Compiling the query does not change its state (#18248).
		create(t, db, &qProxyCategory{})
		qs := orm.Query[qProxyCategory](db)
		djangotest.AssertEqual(t, mustCount(t, qs), 1)
		qSelectSQL(t, qs)
		djangotest.AssertEqual(t, mustCount(t, qs), 1)
	})
}

// Ported from Django: tests/queries/tests.py::QuerySetExceptionTests.test_invalid_order_by
func TestQueriesInvalidOrderBy(t *testing.T) {
	djangotest.EachDB(t, qModels(), func(t *testing.T, db *orm.DB) {
		_, err := orm.Query[qArticle](db).OrderBy("*").All(context.Background())
		assertFieldError(t, err, "annot resolve keyword '*' into field. Choices are: created, id, name")
	})
}

// Ported from Django: tests/queries/tests.py::QuerySetExceptionTests.test_invalid_order_by_raw_column_alias
//
// Go: the reverse relations carry the q prefix of the models.
func TestQueriesInvalidOrderByRawColumnAlias(t *testing.T) {
	djangotest.EachDB(t, qModels(), func(t *testing.T, db *orm.DB) {
		author, _ := db.Registry().ModelOf(&qAuthor{})
		key := author.Table() + ".name"
		_, err := orm.Query[qItem](db).Values("creator__name").OrderBy(key).All(context.Background())
		assertFieldError(t, err, "annot resolve keyword '"+key+"' into field. Choices "+
			"are: created, creator, creator_id, id, modified, name, note, note_id, qcover, tags")
	})
}

// Ported from Django: tests/queries/tests.py::QuerySetExceptionTests.test_invalid_queryset_model
func TestQueriesInvalidQuerysetModel(t *testing.T) {
	djangotest.EachDB(t, qModels(), func(t *testing.T, db *orm.DB) {
		_, err := orm.Query[qAuthor](db).Filter("extra", orm.Query[qArticle](db)).All(context.Background())
		assertErrorContains(t, err, `Cannot use QuerySet for "qArticle": Use a QuerySet for "qExtraInfo".`)
	})
}

// Ported from Django: tests/queries/tests.py::NullJoinPromotionOrTest.test_ticket_17886
func TestQueriesTicket17886(t *testing.T) {
	djangotest.EachDB(t, qModels(), func(t *testing.T, db *orm.DB) {
		f := qSetUpNullJoin(t, db)
		// The first condition matches; the others match nothing and must
		// not drop the match. b__name makes a LEFT OUTER join, and the join
		// of b__c__name to c must be one too, though it is not nullable.
		cond := orm.Q("d__name", "foo").Or(orm.Q("b__name", "foo"), orm.Q("b__c__name", "foo"))
		qs := orm.Query[qModelA](db).Filter(cond)
		djangotest.AssertQuerySetEqual(t, qs, []int64{f.a1.ID}, func(a qModelA) int64 { return a.ID })
		// The join to D is direct and not nullable, so it is INNER; the
		// join from b to c is not, as a to b is nullable.
		djangotest.AssertEqual(t, strings.Count(qSelectSQL(t, qs), "INNER JOIN"), 1)
	})
}

// Ported from Django: tests/queries/tests.py::NullJoinPromotionOrTest.test_ticket_21366
func TestQueriesTicket21366(t *testing.T) {
	djangotest.EachDB(t, qModels(), func(t *testing.T, db *orm.DB) {
		qSetUpNullJoin(t, db)
		n := create(t, db, &qNote{Note: "n", Misc: "m"})
		e := create(t, db, &qExtraInfo{Info: "info", Note: fkOf(n)})
		a := create(t, db, &qAuthor{Name: "Author1", Num: 1, Extra: fkOf(e)})
		create(t, db, &qRanking{Rank: 1, Author: fkOf(a)})
		r1 := create(t, db, &qReport{Name: "Foo", Creator: fkOf(a)})
		r2 := create(t, db, &qReport{Name: "Bar"})
		create(t, db, &qReport{Name: "Bar", Creator: fkOf(a)})
		qs := orm.Query[qReport](db).Filter(orm.Q("creator__qranking__isnull", true).
			Or(orm.Q("creator__qranking__rank", 1, "name", "Foo")))
		sql := qSelectSQL(t, qs)
		djangotest.AssertEqual(t, strings.Count(sql, "LEFT OUTER JOIN"), 2)
		djangotest.AssertEqual(t, strings.Count(sql, " JOIN "), 2)
		djangotest.AssertQuerySetEqual(t, qs.OrderBy("name"), []int64{r2.ID, r1.ID},
			func(r qReport) int64 { return r.ID })
	})
}

// qIdentifierID returns the primary key of an Identifier.
func qIdentifierID(i qIdentifier) int64 { return i.ID }

// Ported from Django: tests/queries/tests.py::NullJoinPromotionOrTest.test_ticket_21748
func TestQueriesTicket21748(t *testing.T) {
	djangotest.EachDB(t, qModels(), func(t *testing.T, db *orm.DB) {
		qSetUpNullJoin(t, db)
		i1 := create(t, db, &qIdentifier{Name: "i1"})
		i2 := create(t, db, &qIdentifier{Name: "i2"})
		i3 := create(t, db, &qIdentifier{Name: "i3"})
		create(t, db, &qProgram{Identifier: o2oOf(i1)})
		create(t, db, &qChannel{Identifier: o2oOf(i1)})
		create(t, db, &qProgram{Identifier: o2oOf(i2)})
		ids := orm.Query[qIdentifier](db)
		djangotest.AssertQuerySetEqual(t, ids.Filter("qprogram", nil, "qchannel", nil),
			[]int64{i3.ID}, qIdentifierID)
		djangotest.AssertQuerySetEqual(t, ids.Exclude("qprogram", nil, "qchannel", nil).OrderBy("name"),
			[]int64{i1.ID, i2.ID}, qIdentifierID)
	})
}

// qSetUp21748 creates the identifiers, programs and channel of the
// test_ticket_21748 variants.
func qSetUp21748(t *testing.T, db *orm.DB) (p1, p2 *qProgram, c1 *qChannel) {
	t.Helper()
	i1 := create(t, db, &qIdentifier{Name: "i1"})
	i2 := create(t, db, &qIdentifier{Name: "i2"})
	create(t, db, &qIdentifier{Name: "i3"})
	p1 = create(t, db, &qProgram{Identifier: o2oOf(i1)})
	c1 = create(t, db, &qChannel{Identifier: o2oOf(i1)})
	p2 = create(t, db, &qProgram{Identifier: o2oOf(i2)})
	return p1, p2, c1
}

// Ported from Django: tests/queries/tests.py::NullJoinPromotionOrTest.test_ticket_21748_double_negated_and
func TestQueriesTicket21748DoubleNegatedAnd(t *testing.T) {
	djangotest.EachDB(t, qModels(), func(t *testing.T, db *orm.DB) {
		qSetUpNullJoin(t, db)
		p1, _, c1 := qSetUp21748(t, db)
		ids := orm.Query[qIdentifier](db)
		// ~~Q(), or exclude(~Q), promotes joins like Q().
		doubleNeg := ids.Exclude(orm.Q("qprogram__id", p1.ID, "qchannel__id", c1.ID).Not()).OrderBy("pk")
		filter := ids.Filter("qprogram__id", p1.ID, "qchannel__id", c1.ID).OrderBy("pk")
		djangotest.AssertEqual(t, qIDsOf(t, doubleNeg, qIdentifierID), qIDsOf(t, filter, qIdentifierID))
		doubleSQL, filterSQL := qSelectSQL(t, doubleNeg), qSelectSQL(t, filter)
		djangotest.AssertEqual(t, strings.Count(filterSQL, "JOIN"), strings.Count(doubleSQL, "JOIN"))
		djangotest.AssertEqual(t, strings.Count(doubleSQL, "INNER JOIN"), 2)
		djangotest.AssertEqual(t, strings.Count(filterSQL, "INNER JOIN"), strings.Count(doubleSQL, "INNER JOIN"))
	})
}

// qIDsOf returns the keys id gives the rows of qs, in their order.
func qIDsOf[T any](t *testing.T, qs *orm.QuerySet[T], id func(T) int64) []int64 {
	t.Helper()
	rows := mustAll(t, qs)
	ids := make([]int64, len(rows))
	for i, row := range rows {
		ids[i] = id(row)
	}
	return ids
}

// Ported from Django: tests/queries/tests.py::NullJoinPromotionOrTest.test_ticket_21748_double_negated_or
func TestQueriesTicket21748DoubleNegatedOr(t *testing.T) {
	djangotest.EachDB(t, qModels(), func(t *testing.T, db *orm.DB) {
		qSetUpNullJoin(t, db)
		p1, p2, c1 := qSetUp21748(t, db)
		ids := orm.Query[qIdentifier](db)
		// OR with a double negation: channel is a LEFT OUTER join, program
		// an INNER one.
		either := orm.Q("qprogram__id", p2.ID, "qchannel__id", c1.ID).Or(orm.Q("qprogram__id", p1.ID))
		filter := ids.Filter(either).OrderBy("pk")
		doubleNeg := ids.Exclude(either.Not()).OrderBy("pk")
		djangotest.AssertEqual(t, qIDsOf(t, doubleNeg, qIdentifierID), qIDsOf(t, filter, qIdentifierID))
		doubleSQL, filterSQL := qSelectSQL(t, doubleNeg), qSelectSQL(t, filter)
		djangotest.AssertEqual(t, strings.Count(filterSQL, "JOIN"), strings.Count(doubleSQL, "JOIN"))
		djangotest.AssertEqual(t, strings.Count(doubleSQL, "INNER JOIN"), 1)
		djangotest.AssertEqual(t, strings.Count(filterSQL, "INNER JOIN"), strings.Count(doubleSQL, "INNER JOIN"))
	})
}

// Ported from Django: tests/queries/tests.py::NullJoinPromotionOrTest.test_ticket_21748_complex_filter
func TestQueriesTicket21748ComplexFilter(t *testing.T) {
	djangotest.EachDB(t, qModels(), func(t *testing.T, db *orm.DB) {
		qSetUpNullJoin(t, db)
		p1, p2, c1 := qSetUp21748(t, db)
		ids := orm.Query[qIdentifier](db)
		// One query pushes each NOT to the lowest level of the condition
		// tree, the other does not.
		qs1 := ids.Filter(orm.Q("qprogram__id", p2.ID, "qchannel__id", c1.ID).Not().
			And(orm.Q("qprogram__id", p1.ID)).Not()).OrderBy("pk")
		qs2 := ids.Filter(orm.Q("qprogram__id", p2.ID, "qchannel__id", c1.ID).
			Or(orm.Q("qprogram__id", p1.ID).Not())).OrderBy("pk")
		djangotest.AssertEqual(t, qIDsOf(t, qs1, qIdentifierID), qIDsOf(t, qs2, qIdentifierID))
		sql1, sql2 := qSelectSQL(t, qs1), qSelectSQL(t, qs2)
		djangotest.AssertEqual(t, strings.Count(sql1, "JOIN"), strings.Count(sql2, "JOIN"))
		djangotest.AssertEqual(t, strings.Count(sql1, "INNER JOIN"), 0)
		djangotest.AssertEqual(t, strings.Count(sql1, "INNER JOIN"), strings.Count(sql2, "INNER JOIN"))
	})
}

// Ported from Django: tests/queries/tests.py::ManyToManyExcludeTest.test_exclude_many_to_many
func TestQueriesExcludeManyToMany(t *testing.T) {
	djangotest.EachDB(t, qModels(), func(t *testing.T, db *orm.DB) {
		iExtra := create(t, db, &qIdentifier{Name: "extra"})
		iProgram := create(t, db, &qIdentifier{Name: "program"})
		program := create(t, db, &qProgram{Identifier: o2oOf(iProgram)})
		iChannel := create(t, db, &qIdentifier{Name: "channel"})
		channel := create(t, db, &qChannel{Identifier: o2oOf(iChannel)})
		qAdd(t, db, channel, "programs", program)
		ids := orm.Query[qIdentifier](db)
		// The channel holds the program, so every identifier but that of
		// the program is in the result.
		djangotest.AssertQuerySetEqual(t, ids.Exclude("qprogram__qchannel", channel).OrderBy("name"),
			[]int64{iChannel.ID, iExtra.ID}, qIdentifierID)
		djangotest.AssertQuerySetEqual(t, ids.Exclude("qprogram__qchannel", nil).OrderBy("name"),
			[]int64{iProgram.ID}, qIdentifierID)
	})
}

// Ported from Django: tests/queries/tests.py::ManyToManyExcludeTest.test_ticket_12823
func TestQueriesTicket12823(t *testing.T) {
	djangotest.EachDB(t, qModels(), func(t *testing.T, db *orm.DB) {
		ctx := context.Background()
		pg3 := create(t, db, &qPage{Text: "pg3"})
		pg2 := create(t, db, &qPage{Text: "pg2"})
		pg1 := create(t, db, &qPage{Text: "pg1"})
		pa1 := create(t, db, &qParagraph{Text: "pa1"})
		if err := orm.Many[qPage](db, pa1, "page").Set(ctx, []*qPage{pg1, pg2}); err != nil {
			t.Fatalf("Set: %v", err)
		}
		pa2 := create(t, db, &qParagraph{Text: "pa2"})
		if err := orm.Many[qPage](db, pa2, "page").Set(ctx, []*qPage{pg2, pg3}); err != nil {
			t.Fatalf("Set: %v", err)
		}
		pa3 := create(t, db, &qParagraph{Text: "pa3"})
		ch1 := create(t, db, &qChapter{Title: "ch1", Paragraph: fkOf(pa1)})
		ch2 := create(t, db, &qChapter{Title: "ch2", Paragraph: fkOf(pa2)})
		ch3 := create(t, db, &qChapter{Title: "ch3", Paragraph: fkOf(pa3)})
		create(t, db, &qBook{Title: "b1", Chapter: fkOf(ch1)})
		b2 := create(t, db, &qBook{Title: "b2", Chapter: fkOf(ch2)})
		b3 := create(t, db, &qBook{Title: "b3", Chapter: fkOf(ch3)})
		q := orm.Query[qBook](db).Exclude("chapter__paragraph__page__text", "pg1")
		if sql := qSelectSQL(t, q); strings.Contains(sql, "IS NOT NULL") {
			t.Errorf("the exclude checks for NULL: %s", sql)
		}
		djangotest.AssertQuerySetEqual(t, q, []int64{b2.ID, b3.ID},
			func(b qBook) int64 { return b.ID }, djangotest.Unordered())
	})
}

// Ported from Django: tests/queries/tests.py::RelabelCloneTest.test_ticket_19964
func TestQueriesTicket19964(t *testing.T) {
	djangotest.EachDB(t, qModels(), func(t *testing.T, db *orm.DB) {
		ctx := context.Background()
		my1 := create(t, db, &qMyObject{Data: "foo"})
		my1.Parent = fkOf(my1)
		if err := orm.Query[qMyObject](db).Save(ctx, my1); err != nil {
			t.Fatalf("Save: %v", err)
		}
		my2 := create(t, db, &qMyObject{Data: "bar", Parent: fkOf(my1)})
		objs := orm.Query[qMyObject](db)
		parents := objs.Filter("parent", orm.F("id"))
		children := objs.Filter("parent__in", parents).Exclude("parent", orm.F("id"))
		byID := func(o qMyObject) int64 { return o.ID }
		djangotest.AssertQuerySetEqual(t, parents, []int64{my1.ID}, byID)
		// Running children, which holds parents, does not change the
		// result of parents.
		djangotest.AssertQuerySetEqual(t, children, []int64{my2.ID}, byID)
		djangotest.AssertQuerySetEqual(t, parents, []int64{my1.ID}, byID)
	})
}

// Ported from Django: tests/queries/tests.py::EmptyStringPromotionTests.test_empty_string_promotion
//
// Go: no supported database reads empty strings as NULL, so the join is
// never promoted.
func TestQueriesEmptyStringPromotion(t *testing.T) {
	djangotest.EachDB(t, qModels(), func(t *testing.T, db *orm.DB) {
		qs := orm.Query[qRelatedObject](db).Filter("single__name", "")
		if sql := qSelectSQL(t, qs); strings.Contains(sql, "LEFT OUTER JOIN") {
			t.Errorf("an empty string promotes the join: %s", sql)
		}
	})
}

// Ported from Django: tests/queries/tests.py::ValuesSubqueryTests.test_values_in_subquery
func TestQueriesValuesInSubquery(t *testing.T) {
	djangotest.EachDB(t, qModels(), func(t *testing.T, db *orm.DB) {
		// A values() subquery gives its own values, not those of the field
		// of the relation.
		o1 := create(t, db, &qOrder{ID: -2})
		o2 := create(t, db, &qOrder{ID: -1})
		oi1 := create(t, db, &qOrderItem{Order: fkOf(o1), Status: 0})
		oi1.Status = oi1.ID
		if err := orm.Query[qOrderItem](db).Save(context.Background(), oi1); err != nil {
			t.Fatalf("Save: %v", err)
		}
		create(t, db, &qOrderItem{Order: fkOf(o2), Status: 0})
		// o1 matches: it has an item whose id is its status.
		djangotest.AssertQuerySetEqual(t,
			orm.Query[qOrder](db).Filter("items__in", orm.Query[qOrderItem](db).ValuesList("status")),
			[]int64{o1.ID}, func(o qOrder) int64 { return o.ID })
	})
}

// Ported from Django: tests/queries/tests.py::Ticket20788Tests.test_ticket_20788
func TestQueriesTicket20788(t *testing.T) {
	djangotest.EachDB(t, qModels(), func(t *testing.T, db *orm.DB) {
		ctx := context.Background()
		create(t, db, &qParagraph{})
		paragraph := create(t, db, &qParagraph{})
		page := &qPage{}
		if err := orm.Many[qPage](db, paragraph, "page").Create(ctx, page); err != nil {
			t.Fatalf("Create: %v", err)
		}
		chapter := create(t, db, &qChapter{Paragraph: fkOf(paragraph)})
		create(t, db, &qBook{Chapter: fkOf(chapter)})
		paragraph2 := create(t, db, &qParagraph{})
		create(t, db, &qPage{})
		chapter2 := create(t, db, &qChapter{Paragraph: fkOf(paragraph2)})
		book2 := create(t, db, &qBook{Chapter: fkOf(chapter2)})
		djangotest.AssertQuerySetEqual(t, orm.Query[qBook](db).Exclude("chapter__paragraph__page", page),
			[]int64{book2.ID}, func(b qBook) int64 { return b.ID })
	})
}

// qLookupTypeFixture holds the rows of RelatedLookupTypeTests.setUpTestData.
type qLookupTypeFixture struct {
	oa        *qObjectA
	poa       *qProxyObjectA
	coa       *qChildObjectA
	wrongType *qOrder
	ob        *qObjectB
	pob1      *qProxyObjectB
	pob       *orm.QuerySet[qProxyObjectB]
	c         *qObjectC
}

// qSetUpLookupType creates the rows of RelatedLookupTypeTests.setUpTestData.
func qSetUpLookupType(t *testing.T, db *orm.DB) *qLookupTypeFixture {
	t.Helper()
	f := &qLookupTypeFixture{oa: create(t, db, &qObjectA{Name: "oa"})}
	poa := mustGet(t, orm.Query[qProxyObjectA](db), "name", "oa")
	f.poa = &poa
	f.coa = create(t, db, &qChildObjectA{qObjectA: qObjectA{Name: "coa"}})
	f.wrongType = create(t, db, &qOrder{ID: f.oa.ID})
	f.ob = create(t, db, &qObjectB{Name: "ob", Objecta: fkOf(f.oa), Num: 1})
	f.pob1 = create(t, db, &qProxyObjectB{qObjectB: qObjectB{Name: "pob", Objecta: fkOf(f.oa), Num: 2}})
	f.pob = orm.Query[qProxyObjectB](db)
	f.c = create(t, db, &qObjectC{Childobjecta: fkOf(f.coa)})
	return f
}

// qLookupTypeError returns the message of RelatedLookupTypeTests.error.
func qLookupTypeError(value, model string) string {
	return fmt.Sprintf(`Cannot query "%s": Must be "%s" instance.`, value, model)
}

// Ported from Django: tests/queries/tests.py::RelatedLookupTypeTests.test_wrong_type_lookup
func TestQueriesWrongTypeLookup(t *testing.T) {
	djangotest.EachDB(t, qModels(), func(t *testing.T, db *orm.DB) {
		f := qSetUpLookupType(t, db)
		ctx := context.Background()
		bs := orm.Query[qObjectB](db)
		wrong := fmt.Sprint(f.wrongType.ID)
		// An instance of another model is an error.
		_, err := bs.Get(ctx, "objecta", f.wrongType)
		assertErrorContains(t, err, qLookupTypeError(wrong, "qObjectA"))
		_, err = bs.Filter("objecta__in", []any{f.wrongType}).All(ctx)
		assertErrorContains(t, err, qLookupTypeError(wrong, "qObjectA"))
		_, err = bs.Filter("objecta", f.wrongType).All(ctx)
		assertErrorContains(t, err, qLookupTypeError(wrong, "qObjectA"))
		_, err = orm.Query[qObjectA](db).Filter("qobjectb__in", []any{f.wrongType, f.ob}).All(ctx)
		assertErrorContains(t, err, qLookupTypeError(wrong, "qObjectB"))
		// So is an instance of the model the query is on.
		_, err = bs.Filter("objecta__in", []any{f.poa, f.ob}).All(ctx)
		assertErrorContains(t, err, qLookupTypeError("ob", "qObjectA"))
		_, err = orm.Query[qObjectC](db).Exclude("childobjecta__in", []any{f.coa, f.ob}).All(ctx)
		assertErrorContains(t, err, qLookupTypeError("ob", "qChildObjectA"))
	})
}

// Ported from Django: tests/queries/tests.py::RelatedLookupTypeTests.test_wrong_backward_lookup
func TestQueriesWrongBackwardLookup(t *testing.T) {
	djangotest.EachDB(t, qModels(), func(t *testing.T, db *orm.DB) {
		f := qSetUpLookupType(t, db)
		ctx := context.Background()
		as := orm.Query[qObjectA](db)
		_, err := as.Filter("qobjectb__in", []any{f.oa, f.ob}).All(ctx)
		assertErrorContains(t, err, qLookupTypeError("oa", "qObjectB"))
		_, err = as.Exclude("qobjectb", f.oa).All(ctx)
		assertErrorContains(t, err, qLookupTypeError("oa", "qObjectB"))
		_, err = as.Get(ctx, "qobjectb", f.wrongType)
		assertErrorContains(t, err, qLookupTypeError(fmt.Sprint(f.wrongType.ID), "qObjectB"))
	})
}

// Ported from Django: tests/queries/tests.py::RelatedLookupTypeTests.test_correct_lookup
func TestQueriesCorrectLookup(t *testing.T) {
	djangotest.EachDB(t, qModels(), func(t *testing.T, db *orm.DB) {
		f := qSetUpLookupType(t, db)
		bs := orm.Query[qObjectB](db)
		outB := []int64{f.ob.ID, f.pob1.ID}
		// Instances of a proxy model.
		djangotest.AssertQuerySetEqual(t, bs.Filter("objecta", f.poa).OrderBy("name"), outB, qObjectBID)
		djangotest.AssertQuerySetEqual(t, orm.Query[qObjectA](db).Filter("qobjectb__in", f.pob).OrderBy("pk"),
			[]int64{f.oa.ID, f.oa.ID}, qObjectAID)
		// Instances of a child model.
		djangotest.AssertQuerySetEqual(t, bs.Filter("objecta__in", []any{f.coa}), []int64{}, qObjectBID)
		djangotest.AssertQuerySetEqual(t, bs.Filter("objecta__in", []any{f.poa, f.coa}).OrderBy("name"),
			outB, qObjectBID)
		djangotest.AssertQuerySetEqual(t,
			bs.Filter("objecta__in", slices.Values([]any{f.poa, f.coa})).OrderBy("name"), outB, qObjectBID)
		// Instances of a parent model.
		djangotest.AssertQuerySetEqual(t, orm.Query[qObjectC](db).Exclude("childobjecta", f.oa),
			[]int64{f.c.ID}, func(c qObjectC) int64 { return c.ID })
		// Checking the model of a queryset runs no query (#23266).
		djangotest.AssertNumQueries(t, db, 0, func() {
			qSelectSQL(t, bs.Filter("objecta__in", orm.Query[qObjectA](db)))
		})
	})
}

// Ported from Django: tests/queries/tests.py::RelatedLookupTypeTests.test_values_queryset_lookup
func TestQueriesValuesQuerysetLookup(t *testing.T) {
	djangotest.EachDB(t, qModels(), func(t *testing.T, db *orm.DB) {
		qSetUpLookupType(t, db)
		ctx := context.Background()
		bs := orm.Query[qObjectB](db)
		// The model of a values queryset is not checked against the field
		// of the lookup. Set num to the objecta of each row.
		ob := mustGet(t, bs, "name", "ob")
		ob.Num = ob.Objecta.PK()
		if err := bs.Save(ctx, &ob); err != nil {
			t.Fatalf("Save: %v", err)
		}
		pob := mustGet(t, bs, "name", "pob")
		pob.Num = pob.Objecta.PK()
		if err := bs.Save(ctx, &pob); err != nil {
			t.Fatalf("Save: %v", err)
		}
		djangotest.AssertQuerySetEqual(t, bs.Filter("objecta__in", bs.ValuesList("num")).OrderBy("pk"),
			[]int64{ob.ID, pob.ID}, qObjectBID)
	})
}

// Ported from Django: tests/queries/tests.py::Ticket14056Tests.test_ticket_14056
func TestQueriesTicket14056(t *testing.T) {
	djangotest.EachDB(t, qModels(), func(t *testing.T, db *orm.DB) {
		s1 := create(t, db, &qSharedConnection{Data: "s1"})
		s2 := create(t, db, &qSharedConnection{Data: "s2"})
		s3 := create(t, db, &qSharedConnection{Data: "s3"})
		create(t, db, &qPointerA{Connection: fkOf(s2)})
		// PostgreSQL orders NULL last (nulls_order_largest).
		want := []int64{s2.ID, s1.ID, s3.ID}
		if db.Dialect().Name() == "postgres" {
			want = []int64{s1.ID, s3.ID, s2.ID}
		}
		djangotest.AssertQuerySetEqual(t,
			orm.Query[qSharedConnection](db).OrderBy("-qpointera__connection", "pk"),
			want, func(s qSharedConnection) int64 { return s.ID })
	})
}

// qTaskStaff returns the staff of the user u, a creator or owner of a task.
func qTaskStaff(t *testing.T, db *orm.DB, u orm.FK[qBaseUser]) qStaff {
	t.Helper()
	user, ok := u.Object()
	if !ok {
		t.Fatalf("the user is not loaded")
	}
	staffUser, err := orm.RelatedOne[qStaffUser](context.Background(), db, user, "qstaffuser")
	if err != nil {
		t.Fatalf("RelatedOne qstaffuser: %v", err)
	}
	staff, ok := staffUser.Staff.Object()
	if !ok {
		t.Fatalf("the staff is not loaded")
	}
	return *staff
}

// Ported from Django: tests/queries/tests.py::Ticket20955Tests.test_ticket_20955
//
// Go: a Get does not load relations, so the expected staff are read with
// a query of their own.
func TestQueriesTicket20955(t *testing.T) {
	djangotest.EachDB(t, qModels(), func(t *testing.T, db *orm.DB) {
		jack := create(t, db, &qStaff{Name: "jackstaff"})
		jackstaff := create(t, db, &qStaffUser{Staff: o2oOf(jack)})
		jill := create(t, db, &qStaff{Name: "jillstaff"})
		jillstaff := create(t, db, &qStaffUser{Staff: o2oOf(jill)})
		task := create(t, db, &qTask{
			Creator: fkTo[qBaseUser](jackstaff.ID),
			Owner:   fkTo[qBaseUser](jillstaff.ID), Title: "task",
		})
		qs := orm.Query[qTask](db).SelectRelated("creator__qstaffuser__staff", "owner__qstaffuser__staff")
		djangotest.AssertEqual(t, strings.Count(qSelectSQL(t, qs), " JOIN "), 6)
		got := mustGet(t, qs, "pk", task.ID)
		djangotest.AssertNumQueries(t, db, 0, func() {
			djangotest.AssertEqual(t, qTaskStaff(t, db, got.Creator), *jack)
			djangotest.AssertEqual(t, qTaskStaff(t, db, got.Owner), *jill)
		})
	})
}

// Ported from Django: tests/queries/tests.py::Ticket21203Tests.test_ticket_21203
func TestQueriesTicket21203(t *testing.T) {
	djangotest.EachDB(t, qModels(), func(t *testing.T, db *orm.DB) {
		p := create(t, db, &qTicket21203Parent{ParentBool: true})
		c := create(t, db, &qTicket21203Child{Parent: fkOf(p)})
		qs := orm.Query[qTicket21203Child](db).SelectRelated("parent").Defer("parent__created")
		rows := mustAll(t, qs)
		djangotest.AssertEqual(t, len(rows), 1)
		djangotest.AssertEqual(t, rows[0].Childid, c.Childid)
		parent, _ := rows[0].Parent.Object()
		djangotest.AssertEqual(t, parent.ParentBool, true)
	})
}

// Ported from Django: tests/queries/tests.py::ForeignKeyToBaseExcludeTests.test_ticket_21787
func TestQueriesTicket21787(t *testing.T) {
	djangotest.EachDB(t, qModels(), func(t *testing.T, db *orm.DB) {
		special := func(name string) *qSpecialCategory {
			return create(t, db, &qSpecialCategory{qSimpleCategory: qSimpleCategory{Name: name}, SpecialName: name})
		}
		sc1, sc2, sc3 := special("sc1"), special("sc2"), special("sc3")
		c1 := create(t, db, &qCategoryItem{Category: fkTo[qSimpleCategory](sc1.ID)})
		create(t, db, &qCategoryItem{Category: fkTo[qSimpleCategory](sc2.ID)})
		cats := orm.Query[qSpecialCategory](db)
		byID := func(c qSpecialCategory) int64 { return c.ID }
		djangotest.AssertQuerySetEqual(t, cats.Exclude("qcategoryitem__id", c1.ID).OrderBy("name"),
			[]int64{sc2.ID, sc3.ID}, byID)
		djangotest.AssertQuerySetEqual(t, cats.Filter("qcategoryitem__id", c1.ID), []int64{sc1.ID}, byID)
	})
}

// Ported from Django: tests/queries/tests.py::ReverseM2MCustomPkTests.test_ticket_21879
func TestQueriesTicket21879(t *testing.T) {
	djangotest.EachDB(t, qModels(), func(t *testing.T, db *orm.DB) {
		cpt1 := create(t, db, &qCustomPkTag{ID: "cpt1", Tag: "cpt1"})
		cp1 := create(t, db, &qCustomPk{Name: "cp1", Extra: "extra"})
		qAdd(t, db, cp1, "qcustompktag_set", cpt1)
		djangotest.AssertQuerySetEqual(t, orm.Query[qCustomPk](db).Filter("qcustompktag", cpt1),
			[]string{"cp1"}, func(c qCustomPk) string { return c.Name })
		djangotest.AssertQuerySetEqual(t, orm.Query[qCustomPkTag](db).Filter("custom_pk", cp1),
			[]string{"cpt1"}, func(c qCustomPkTag) string { return c.ID })
	})
}

// Ported from Django: tests/queries/tests.py::Ticket22429Tests.test_ticket_22429
func TestQueriesTicket22429(t *testing.T) {
	djangotest.EachDB(t, qModels(), func(t *testing.T, db *orm.DB) {
		sc1 := create(t, db, &qSchool{})
		st1 := create(t, db, &qStudent{School: fkOf(sc1)})
		sc2 := create(t, db, &qSchool{})
		st2 := create(t, db, &qStudent{School: fkOf(sc2)})
		cr := create(t, db, &qClassroom{School: fkOf(sc1)})
		qAdd(t, db, cr, "students", st1)
		djangotest.AssertQuerySetEqual(t,
			orm.Query[qStudent](db).Filter(orm.Q("classroom__school", orm.F("school")).Not()),
			[]int64{st2.ID}, func(s qStudent) int64 { return s.ID })
	})
}

// qTicket23605AID returns the primary key of a Ticket23605A.
func qTicket23605AID(a qTicket23605A) int64 { return a.ID }

// Ported from Django: tests/queries/tests.py::Ticket23605Tests.test_ticket_23605
func TestQueriesTicket23605(t *testing.T) {
	djangotest.EachDB(t, qModels(), func(t *testing.T, db *orm.DB) {
		// A complex condition with nested subqueries, whose inner queries
		// must be relabeled (#24090).
		a1 := create(t, db, &qTicket23605A{})
		a2 := create(t, db, &qTicket23605A{})
		c1 := create(t, db, &qTicket23605C{FieldC0: 10000.0})
		b0 := int64(10000)
		create(t, db, &qTicket23605B{FieldB0: &b0, FieldB1: true, ModelcFk: fkOf(c1), ModelaFk: fkOf(a1)})
		as := orm.Query[qTicket23605A](db)
		// The negated subquery repeats the first two conditions, negated
		// twice: a1 matches, a2 does not.
		inner := orm.Query[qTicket23605B](db).Filter(orm.Q("field_b1", true).
			And(orm.Q("field_b0__gte", orm.Value(1000000).Div(orm.F("modelc_fk__field_c0")))).Not())
		complexQ := orm.Q("pk__in", as.Filter(
			// True for a1, whose field_b0 and field_c0 are 10000; false for
			// a2, which has no Ticket23605B.
			orm.Q("qticket23605b__field_b0__gte",
				orm.Value(1000000).Div(orm.F("qticket23605b__modelc_fk__field_c0"))).
				// True for a1, whose field_b1 is true.
				And(orm.Q("qticket23605b__field_b1", true)).
				And(orm.Q("qticket23605b__pk__in", inner).Not()),
		).Filter("qticket23605b__field_b1", true))
		djangotest.AssertQuerySetEqual(t, as.Filter(complexQ), []int64{a1.ID}, qTicket23605AID)
		djangotest.AssertQuerySetEqual(t, as.Exclude(complexQ), []int64{a2.ID}, qTicket23605AID)
	})
}

// Ported from Django: tests/queries/tests.py::TestTicket24279.test_ticket_24278
func TestQueriesTicket24278(t *testing.T) {
	djangotest.EachDB(t, qModels(), func(t *testing.T, db *orm.DB) {
		create(t, db, &qSchool{})
		qs := orm.Query[qSchool](db).Filter(orm.Q("pk__in", []int64{}).Or(orm.Q()))
		djangotest.AssertEqual(t, len(mustAll(t, qs)), 0)
	})
}

// Ported from Django: tests/queries/tests.py::TestInvalidValuesRelation.test_invalid_values
func TestQueriesInvalidValuesRelation(t *testing.T) {
	djangotest.EachDB(t, qModels(), func(t *testing.T, db *orm.DB) {
		ctx := context.Background()
		msg := "Field 'id' expected a number but got 'abc'."
		_, err := orm.Query[qAnnotation](db).Filter("tag", "abc").All(ctx)
		assertErrorContains(t, err, msg)
		_, err = orm.Query[qAnnotation](db).Filter("tag__in", []any{123, "abc"}).All(ctx)
		assertErrorContains(t, err, msg)
	})
}

// No Go counterpart: tests/queries/tests.py::TestInvalidFilterArguments.test_filter_rejects_invalid_arguments checks the _connector and _negated keyword arguments of Q, which Go conditions do not take.

// Ported from Django: tests/queries/tests.py::TestTicket24605.test_ticket_24605
func TestQueriesTicket24605(t *testing.T) {
	djangotest.EachDB(t, qModels(), func(t *testing.T, db *orm.DB) {
		// The table names of subqueries are quoted.
		i1 := create(t, db, &qIndividual{Alive: true})
		create(t, db, &qRelatedIndividual{Related: fkOf(i1)})
		i2 := create(t, db, &qIndividual{Alive: false})
		create(t, db, &qRelatedIndividual{Related: fkOf(i2)})
		i3 := create(t, db, &qIndividual{Alive: true})
		i4 := create(t, db, &qIndividual{Alive: false})
		people := orm.Query[qIndividual](db)
		byID := func(i qIndividual) int64 { return i.ID }
		djangotest.AssertQuerySetEqual(t,
			people.Filter(orm.Q("alive", false), orm.Q("related_individual__isnull", true)),
			[]int64{i4.ID}, byID)
		djangotest.AssertQuerySetEqual(t,
			people.Exclude(orm.Q("alive", false), orm.Q("related_individual__isnull", true)).OrderBy("pk"),
			[]int64{i1.ID, i2.ID, i3.ID}, byID)
	})
}

// Ported from Django: tests/queries/tests.py::Ticket23622Tests.test_ticket_23622
func TestQueriesTicket23622(t *testing.T) {
	djangotest.EachDB(t, qModels(), func(t *testing.T, db *orm.DB) {
		if !doDistinctOn(db) {
			t.Skip("can_distinct_on_fields")
		}
		// __pk__in and __in work the same for a relation with a DISTINCT ON
		// subquery.
		a1 := create(t, db, &qTicket23605A{})
		a2 := create(t, db, &qTicket23605A{})
		c1 := create(t, db, &qTicket23605C{FieldC0: 0.0})
		for _, row := range []struct {
			a  *qTicket23605A
			b0 int64
		}{{a1, 123}, {a1, 23}, {a1, 234}, {a1, 12}, {a2, 567}, {a2, 76}, {a2, 7}, {a2, 56}} {
			b0 := row.b0
			create(t, db, &qTicket23605B{ModelaFk: fkOf(row.a), FieldB0: &b0, FieldB1: true, ModelcFk: fkOf(c1)})
		}
		sub := func() *orm.QuerySet[qTicket23605B] {
			return orm.Query[qTicket23605B](db).OrderBy("modela_fk", "-field_b1").Distinct("modela_fk")
		}
		qx := orm.Q("qticket23605b__pk__in", sub()).And(orm.Q("qticket23605b__field_b0__gte", 300))
		qy := orm.Q("qticket23605b__in", sub()).And(orm.Q("qticket23605b__field_b0__gte", 300))
		as := orm.Query[qTicket23605A](db)
		pks := func(qs *orm.QuerySet[qTicket23605A]) []int64 {
			ids := qIDsOf(t, qs, qTicket23605AID)
			slices.Sort(ids)
			return ids
		}
		djangotest.AssertEqual(t, pks(as.Filter(qx)), pks(as.Filter(qy)))
		djangotest.AssertQuerySetEqual(t, as.Filter(qx), []int64{a2.ID}, qTicket23605AID)
	})
}
