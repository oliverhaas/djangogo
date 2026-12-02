package aggregationregress_test

import (
	"context"
	"slices"
	"strings"
	"testing"

	"github.com/oliverhaas/djangogo/contenttypes"
	"github.com/oliverhaas/djangogo/djangotest"
	"github.com/oliverhaas/djangogo/orm"
)

// d is orm.MustDecimal.
func d(s string) orm.Decimal { return orm.MustDecimal(s) }

// Ported from Django: tests/aggregation_regress/tests.py::AggregationTests.test_annotation_with_value
func TestAnnotationWithValue(t *testing.T) {
	djangotest.EachDB(t, models(), func(t *testing.T, db *orm.DB) {
		setUp(t, db)
		values := orm.Query[Book](db).Filter("name", "Practical Django Projects").
			Annotate("discount_price", orm.F("price").Mul(2)).
			Values("discount_price").
			Annotate("sum_discount", orm.Sum("discount_price"))
		var sql string
		djangotest.AssertNumQueries(t, db, 1, func() {
			sql = selectSQL(t, db, func() {
				assertValues(t, values, []map[string]any{
					{"discount_price": d("59.38"), "sum_discount": d("59.38")},
				})
			})
		})
		// allows_group_by_select_index
		if !strings.Contains(sql, "GROUP BY 1") {
			t.Errorf("no GROUP BY 1 in %s", sql)
		}
	})
}

// subqueryIDs returns the id__max of the books of each contact, the subquery
// of the aggregates_in_where_clause tests.
func subqueryIDs(db *orm.DB) *orm.ValuesQuerySet {
	return orm.Query[Book](db).Values("contact").Annotate(orm.Max("id")).
		OrderBy("contact").Values("id__max")
}

// assertSubqueryIn checks that filtering the books by id__in qs finds the
// books of the ids that qs selects.
func assertSubqueryIn(t *testing.T, db *orm.DB, qs *orm.ValuesQuerySet) {
	t.Helper()
	books := orm.Query[Book](db).OrderBy("id")
	qs1 := all(t, books.Filter("id__in", qs))
	rows := values(t, qs)
	ids := make([]int64, 0, len(rows))
	for _, row := range rows {
		ids = append(ids, row["id__max"].(int64))
	}
	qs2 := all(t, books.Filter("id__in", ids))
	djangotest.AssertEqual(t, qs1, qs2)
}

// Ported from Django: tests/aggregation_regress/tests.py::AggregationTests.test_aggregates_in_where_clause
//
// Regression test for #12822: DatabaseError: aggregates not allowed in
// WHERE clause. The subselect works and returns results equivalent to a
// query with the IDs listed.
func TestAggregatesInWhereClause(t *testing.T) {
	djangotest.EachDB(t, models(), func(t *testing.T, db *orm.DB) {
		setUp(t, db)
		// don't do anything with the queryset (qs) before including it as a
		// subquery
		assertSubqueryIn(t, db, subqueryIDs(db))
	})
}

// Ported from Django: tests/aggregation_regress/tests.py::AggregationTests.test_aggregates_in_where_clause_pre_eval
//
// Same as the above test, but evaluates the queryset for the subquery
// before it's used as a subquery.
func TestAggregatesInWhereClausePreEval(t *testing.T) {
	djangotest.EachDB(t, models(), func(t *testing.T, db *orm.DB) {
		setUp(t, db)
		qs := subqueryIDs(db)
		// force the queryset (qs) for the subquery to be evaluated in its
		// current state
		values(t, qs)
		assertSubqueryIn(t, db, qs)
	})
}

// Ported from Django: tests/aggregation_regress/tests.py::AggregationTests.test_annotate_with_extra
//
// Regression test for #11916: Extra params + aggregation creates incorrect
// SQL.
//
// Go: there is no extra(); RawSQL in Annotate selects the SQL.
func TestAnnotateWithExtra(t *testing.T) {
	djangotest.EachDB(t, models(), func(t *testing.T, db *orm.DB) {
		setUp(t, db)
		shortestBookSQL := `
        SELECT name
        FROM aggregation_regress_book b
        WHERE b.publisher_id = aggregation_regress_publisher.id
        ORDER BY b.pages
        LIMIT 1
        `
		// tests that this query does not raise a DatabaseError due to the
		// full subselect being (erroneously) added to the GROUP BY
		// parameters
		qs := orm.Query[Publisher](db).
			Annotate("name_of_shortest_book", orm.RawSQL(shortestBookSQL)).
			Annotate("total_books", orm.Count("book"))
		// force execution of the query
		annotated(t, qs)
	})
}

// Ported from Django: tests/aggregation_regress/tests.py::AggregationTests.test_aggregate
//
// Go: there is no extra(); RawSQL in Annotate selects the SQL.
func TestAggregate(t *testing.T) {
	djangotest.EachDB(t, models(), func(t *testing.T, db *orm.DB) {
		setUp(t, db)
		// Ordering requests are ignored
		assertMap(t, aggregate(t, orm.Query[Author](db).OrderBy("name"), orm.Avg("age")),
			map[string]any{"age__avg": approx{37.444, 1}})
		// Implicit ordering is also ignored
		assertMap(t, aggregate(t, orm.Query[Book](db), orm.Sum("pages")),
			map[string]any{"pages__sum": 3703})
		// Baseline results
		assertMap(t, aggregate(t, orm.Query[Book](db), orm.Sum("pages"), orm.Avg("pages")),
			map[string]any{"pages__sum": 3703, "pages__avg": approx{617.166, 2}})
		// Empty values query doesn't affect grouping or results
		vals, err := orm.Query[Book](db).Values().Aggregate(context.Background(), orm.Sum("pages"), orm.Avg("pages"))
		if err != nil {
			t.Fatal(err)
		}
		assertMap(t, vals, map[string]any{"pages__sum": 3703, "pages__avg": approx{617.166, 2}})
		// Aggregate overrides extra selected column
		assertMap(t, aggregate(t, orm.Query[Book](db).Annotate("price_per_page", orm.RawSQL("price / pages")),
			orm.Sum("pages")), map[string]any{"pages__sum": 3703})
	})
}

// manufactureCost reports whether v is 11.545, as a float or a decimal.
//
// Go: RawSQL reads the value as the driver returns it, and the PostgreSQL
// driver returns a numeric as its text.
func manufactureCost(v any) bool {
	if s, ok := v.(string); ok {
		dec, err := orm.ParseDecimal(s)
		return err == nil && match(dec, d("11.545"))
	}
	return match(v, 11.545) || match(v, d("11.545"))
}

// getAnnotated returns the row of qs that args filter, with its
// annotations, Django's get().
func getAnnotated[T any](t *testing.T, qs *orm.QuerySet[T], args ...any) orm.Annotated[T] {
	t.Helper()
	rows := annotated(t, qs.Filter(args...))
	if len(rows) != 1 {
		t.Fatalf("got %d rows, want 1", len(rows))
	}
	return rows[0]
}

// getValues returns the row of vs that args filter, Django's get().
func getValues(t *testing.T, vs *orm.ValuesQuerySet, args ...any) map[string]any {
	t.Helper()
	row, err := vs.Get(context.Background(), args...)
	if err != nil {
		t.Fatalf("Get: %v", err)
	}
	return row
}

// Ported from Django: tests/aggregation_regress/tests.py::AggregationTests.test_annotation
//
// Go: there is no extra(); RawSQL in Annotate selects the SQL. An extra()
// after values() selects a column that the rows leave out, which Alias
// stands for.
func TestAnnotation(t *testing.T) {
	djangotest.EachDB(t, models(), func(t *testing.T, db *orm.DB) {
		f := setUp(t, db)
		books := orm.Query[Book](db)
		cost := orm.RawSQL("price * .5")
		assertB2 := func(row orm.Annotated[Book]) {
			t.Helper()
			obj := row.Object
			djangotest.AssertEqual(t, obj.Contact.PK(), f.a3.ID)
			djangotest.AssertEqual(t, obj.Isbn, "067232959")
			if !match(row.Annotations["mean_auth_age"], 45.0) {
				t.Errorf("mean_auth_age = %v, want 45.0", row.Annotations["mean_auth_age"])
			}
			djangotest.AssertEqual(t, obj.Name, "Sams Teach Yourself Django in 24 Hours")
			djangotest.AssertEqual(t, obj.Pages, int64(528))
			djangotest.AssertEqual(t, match(obj.Price, d("23.09")), true)
			djangotest.AssertEqual(t, obj.Pubdate, orm.Date{Year: 2008, Month: 3, Day: 3})
			djangotest.AssertEqual(t, obj.Publisher.PK(), f.p2.ID)
			djangotest.AssertEqual(t, obj.Rating, 3.0)
			// Different DB backends return different types for the extra
			// select computation
			if !manufactureCost(row.Annotations["manufacture_cost"]) {
				t.Errorf("manufacture_cost = %v (%T), want 11.545", row.Annotations["manufacture_cost"], row.Annotations["manufacture_cost"])
			}
		}
		// Annotations get combined with extra select clauses
		assertB2(getAnnotated(t, books.Annotate("mean_auth_age", orm.Avg("authors__age")).
			Annotate("manufacture_cost", cost), "pk", f.b2.ID))
		// Order of the annotate/extra in the query doesn't matter
		assertB2(getAnnotated(t, books.Annotate("manufacture_cost", cost).
			Annotate("mean_auth_age", orm.Avg("authors__age")), "pk", f.b2.ID))

		b2 := map[string]any{
			"id":            f.b2.ID,
			"contact_id":    f.a3.ID,
			"isbn":          "067232959",
			"mean_auth_age": 45.0,
			"name":          "Sams Teach Yourself Django in 24 Hours",
			"pages":         528,
			"price":         d("23.09"),
			"pubdate":       orm.Date{Year: 2008, Month: 3, Day: 3},
			"publisher_id":  f.p2.ID,
			"rating":        3.0,
		}
		assertValuesB2 := func(obj map[string]any) {
			t.Helper()
			if !manufactureCost(obj["manufacture_cost"]) {
				t.Errorf("manufacture_cost = %v (%T), want 11.545", obj["manufacture_cost"], obj["manufacture_cost"])
			}
			delete(obj, "manufacture_cost")
			assertMap(t, obj, b2)
		}
		// Values queries can be combined with annotate and extra
		assertValuesB2(getValues(t, books.Annotate("mean_auth_age", orm.Avg("authors__age")).
			Annotate("manufacture_cost", cost).Values(), "pk", f.b2.ID))
		// The order of the (empty) values, annotate and extra clauses doesn't
		// matter
		assertValuesB2(getValues(t, books.Values().Annotate("mean_auth_age", orm.Avg("authors__age")).
			Annotate("manufacture_cost", cost), "pk", f.b2.ID))

		// If the annotation precedes the values clause, it won't be included
		// unless it is explicitly named
		pricePerPage := orm.RawSQL("price / pages")
		assertMap(t, getValues(t, books.Annotate("mean_auth_age", orm.Avg("authors__age")).
			Annotate("price_per_page", pricePerPage).Values("name"), "pk", f.b1.ID),
			map[string]any{"name": "The Definitive Guide to Django: Web Development Done Right"})
		assertMap(t, getValues(t, books.Annotate("mean_auth_age", orm.Avg("authors__age")).
			Annotate("price_per_page", pricePerPage).Values("name", "mean_auth_age"), "pk", f.b1.ID),
			map[string]any{
				"mean_auth_age": 34.5,
				"name":          "The Definitive Guide to Django: Web Development Done Right",
			})

		// If an annotation isn't included in the values, it can still be
		// used in a filter
		assertValues(t, books.Annotate("n_authors", orm.Count("authors")).Values("name").
			Filter("n_authors__gt", 2),
			[]map[string]any{{"name": "Python Web Development with Django"}})

		// The annotations are added to values output if values() precedes
		// annotate()
		assertMap(t, getValues(t, books.Values("name").Annotate("mean_auth_age", orm.Avg("authors__age")).
			Alias("price_per_page", pricePerPage), "pk", f.b1.ID),
			map[string]any{
				"mean_auth_age": 34.5,
				"name":          "The Definitive Guide to Django: Web Development Done Right",
			})

		// All of the objects are getting counted (allow_nulls) and that
		// values respects the amount of objects
		djangotest.AssertEqual(t, len(values(t, orm.Query[Author](db).Annotate(orm.Avg("friends__age")).Values())), 9)

		// Consecutive calls to annotate accumulate in the query
		assertValues(t, books.Values("price").Annotate("oldest", orm.Max("authors__age")).
			OrderBy("oldest", "price").Annotate(orm.Max("publisher__num_awards")),
			[]map[string]any{
				{"price": d("30"), "oldest": 35, "publisher__num_awards__max": 3},
				{"price": d("29.69"), "oldest": 37, "publisher__num_awards__max": 7},
				{"price": d("23.09"), "oldest": 45, "publisher__num_awards__max": 1},
				{"price": d("75"), "oldest": 57, "publisher__num_awards__max": 9},
				{"price": d("82.8"), "oldest": 57, "publisher__num_awards__max": 7},
			})
	})
}

// Ported from Django: tests/aggregation_regress/tests.py::AggregationTests.test_aggregate_annotation
func TestAggregateAnnotation(t *testing.T) {
	djangotest.EachDB(t, models(), func(t *testing.T, db *orm.DB) {
		setUp(t, db)
		// Aggregates can be composed over annotations.
		// The return type is derived from the composed aggregate
		vals := aggregate(t, orm.Query[Book](db).Annotate("num_authors", orm.Count("authors__id")),
			orm.Max("pages"), orm.Max("price"), orm.Sum("num_authors"), orm.Avg("num_authors"))
		assertMap(t, vals, map[string]any{
			"num_authors__sum": 10,
			"num_authors__avg": approx{1.666, 2},
			"pages__max":       1132,
			"price__max":       d("82.80"),
		})
		// Regression for #15624 - Missing SELECT columns when using values,
		// annotate and aggregate in a single query
		vals, err := orm.Query[Book](db).Annotate("c", orm.Count("authors")).Values("c").
			Aggregate(context.Background(), orm.Max("c"))
		if err != nil {
			t.Fatal(err)
		}
		assertMap(t, vals, map[string]any{"c__max": 3})
	})
}

// Ported from Django: tests/aggregation_regress/tests.py::AggregationTests.test_conditional_aggregate
func TestConditionalAggregate(t *testing.T) {
	djangotest.EachDB(t, models(), func(t *testing.T, db *orm.DB) {
		setUp(t, db)
		// Conditional aggregation of a grouped queryset.
		vals, err := orm.Query[Book](db).Annotate("c", orm.Count("authors")).Values("pk").
			Aggregate(context.Background(), "test", orm.Sum(orm.Case(orm.When{Cond: orm.Q("c__gt", 1), Then: 1})))
		if err != nil {
			t.Fatal(err)
		}
		djangotest.AssertEqual(t, match(vals["test"], 3), true)
	})
}

// Ported from Django: tests/aggregation_regress/tests.py::AggregationTests.test_sliced_conditional_aggregate
func TestSlicedConditionalAggregate(t *testing.T) {
	djangotest.EachDB(t, models(), func(t *testing.T, db *orm.DB) {
		setUp(t, db)
		vals := aggregate(t, orm.Query[Author](db).OrderBy("pk").Limit(5),
			"test", orm.Sum(orm.Case(orm.When{Cond: orm.Q("age__lte", 35), Then: 1})))
		djangotest.AssertEqual(t, match(vals["test"], 3), true)
	})
}

// Ported from Django: tests/aggregation_regress/tests.py::AggregationTests.test_annotated_conditional_aggregate
//
// Go: a Case takes the type of its branches and needs no output field.
func TestAnnotatedConditionalAggregate(t *testing.T) {
	djangotest.EachDB(t, models(), func(t *testing.T, db *orm.DB) {
		setUp(t, db)
		annotatedQS := orm.Query[Book](db).Annotate("discount_price", orm.F("price").Mul(d("0.75")))
		vals := aggregate(t, annotatedQS, "test", orm.Avg(
			orm.Case(orm.When{Cond: orm.Q("pages__lt", 400), Then: "discount_price"})))
		if !match(vals["test"], approx{22.27, 2}) {
			t.Errorf("test = %v, want about 22.27", vals["test"])
		}
	})
}

// Ported from Django: tests/aggregation_regress/tests.py::AggregationTests.test_distinct_conditional_aggregate
//
// Go: a Case takes the type of its branches and needs no output field.
func TestDistinctConditionalAggregate(t *testing.T) {
	djangotest.EachDB(t, models(), func(t *testing.T, db *orm.DB) {
		setUp(t, db)
		vals := aggregate(t, orm.Query[Book](db).Distinct(), "test", orm.Avg(
			orm.Case(orm.When{Cond: orm.Q("price", d("29.69")), Then: "pages"})))
		djangotest.AssertEqual(t, match(vals["test"], 325), true)
	})
}

// Ported from Django: tests/aggregation_regress/tests.py::AggregationTests.test_conditional_aggregate_on_complex_condition
//
// Go: a Case takes the type of its branches and needs no output field.
func TestConditionalAggregateOnComplexCondition(t *testing.T) {
	djangotest.EachDB(t, models(), func(t *testing.T, db *orm.DB) {
		setUp(t, db)
		vals := aggregate(t, orm.Query[Book](db).Distinct(), "test", orm.Avg(
			orm.Case(orm.When{
				Cond: orm.Q("price__gte", d("29")).And(orm.Q("price__lt", d("30"))),
				Then: "pages",
			})))
		djangotest.AssertEqual(t, match(vals["test"], 325), true)
	})
}

// Ported from Django: tests/aggregation_regress/tests.py::AggregationTests.test_q_annotation_aggregate
func TestQAnnotationAggregate(t *testing.T) {
	djangotest.EachDB(t, models(), func(t *testing.T, db *orm.DB) {
		setUp(t, db)
		djangotest.AssertEqual(t, count(t, orm.Query[Book](db).Annotate("has_pk", orm.Q("pk__isnull", false))), int64(6))
	})
}

// Ported from Django: tests/aggregation_regress/tests.py::AggregationTests.test_decimal_aggregate_annotation_filter
//
// Filtering on an aggregate annotation with Decimal values should work.
// Requires special handling on SQLite (#18247).
func TestDecimalAggregateAnnotationFilter(t *testing.T) {
	djangotest.EachDB(t, models(), func(t *testing.T, db *orm.DB) {
		setUp(t, db)
		authors := orm.Query[Author](db).Annotate("sum", orm.Sum("book_contact_set__price"))
		djangotest.AssertEqual(t, len(all(t, authors.Filter("sum__gt", d("40")))), 1)
		djangotest.AssertEqual(t, len(all(t, authors.Filter("sum__lte", d("40")))), 4)
	})
}

// Ported from Django: tests/aggregation_regress/tests.py::AggregationTests.test_field_error
func TestFieldError(t *testing.T) {
	djangotest.EachDB(t, models(), func(t *testing.T, db *orm.DB) {
		ctx := context.Background()
		// Bad field requests in aggregates are caught and reported
		msg := "Cannot resolve keyword 'foo' into field. Choices are: authors, " +
			"contact, contact_id, hardbackbook, id, isbn, name, pages, price, " +
			"pubdate, publisher, publisher_id, rating, store, tags"
		_, err := orm.Query[Book](db).Aggregate(ctx, "num_authors", orm.Count("foo"))
		assertErrorContains(t, err, msg)
		_, err = orm.Query[Book](db).Annotate("num_authors", orm.Count("foo")).All(ctx)
		assertErrorContains(t, err, msg)

		msg = "Cannot resolve keyword 'foo' into field. Choices are: authors, " +
			"contact, contact_id, hardbackbook, id, isbn, name, num_authors, " +
			"pages, price, pubdate, publisher, publisher_id, rating, store, tags"
		_, err = orm.Query[Book](db).Annotate("num_authors", orm.Count("authors__id")).Aggregate(ctx, orm.Max("foo"))
		assertErrorContains(t, err, msg)
	})
}

// Ported from Django: tests/aggregation_regress/tests.py::AggregationTests.test_more
func TestMore(t *testing.T) {
	djangotest.EachDB(t, models(), func(t *testing.T, db *orm.DB) {
		f := setUp(t, db)
		books := orm.Query[Book](db)
		// Old-style count aggregations can be mixed with new-style
		djangotest.AssertEqual(t, count(t, books.Annotate("num_authors", orm.Count("authors"))), int64(6))

		// Non-ordinal, non-computed Aggregates over annotations correctly
		// inherit the annotation's internal type if the annotation is
		// ordinal or computed
		assertMap(t, aggregate(t, books.Annotate("num_authors", orm.Count("authors")), orm.Max("num_authors")),
			map[string]any{"num_authors__max": 3})
		assertMap(t, aggregate(t, orm.Query[Publisher](db).Annotate("avg_price", orm.Avg("book__price")), orm.Max("avg_price")),
			map[string]any{"avg_price__max": 75.0})

		// Aliases are quoted to protected aliases that might be reserved
		// names
		assertMap(t, aggregate(t, books, "number", orm.Max("pages"), "select", orm.Max("pages")),
			map[string]any{"number": 1132, "select": 1132})

		// Regression for #10064: select_related() plays nice with aggregates
		assertMap(t, getValues(t, books.SelectRelated("publisher").Annotate("num_authors", orm.Count("authors")).Values(),
			"isbn", "013790395"),
			map[string]any{
				"contact_id":   f.a8.ID,
				"id":           f.b5.ID,
				"isbn":         "013790395",
				"name":         "Artificial Intelligence: A Modern Approach",
				"num_authors":  2,
				"pages":        1132,
				"price":        d("82.8"),
				"pubdate":      orm.Date{Year: 1995, Month: 1, Day: 15},
				"publisher_id": f.p3.ID,
				"rating":       4.0,
			})

		// Regression for #10010: exclude on an aggregate field is correctly
		// negated
		annotatedBooks := books.Annotate("num_authors", orm.Count("authors"))
		djangotest.AssertEqual(t, len(all(t, annotatedBooks)), 6)
		djangotest.AssertEqual(t, len(all(t, annotatedBooks.Filter("num_authors__gt", 2))), 1)
		djangotest.AssertEqual(t, len(all(t, annotatedBooks.Exclude("num_authors__gt", 2))), 5)
		djangotest.AssertEqual(t, len(all(t, annotatedBooks.Filter("num_authors__lt", 3).Exclude("num_authors__lt", 2))), 2)
		djangotest.AssertEqual(t, len(all(t, annotatedBooks.Exclude("num_authors__lt", 2).Filter("num_authors__lt", 3))), 2)
	})
}

// Ported from Django: tests/aggregation_regress/tests.py::AggregationTests.test_aggregate_fexpr
func TestAggregateFexpr(t *testing.T) {
	djangotest.EachDB(t, models(), func(t *testing.T, db *orm.DB) {
		setUp(t, db)
		publishers := orm.Query[Publisher](db).Annotate("num_books", orm.Count("book"))
		filtered := []map[string]any{
			{"num_books": 1, "name": "Morgan Kaufmann", "num_awards": 9},
			{"num_books": 2, "name": "Prentice Hall", "num_awards": 7},
		}
		excluded := []map[string]any{
			{"num_books": 2, "name": "Apress", "num_awards": 3},
			{"num_books": 0, "name": "Jonno's House of Books", "num_awards": 0},
			{"num_books": 1, "name": "Sams", "num_awards": 1},
		}
		// Aggregates can be used with F() expressions
		// ... where the F() is pushed into the HAVING clause
		assertValues(t, publishers.Filter("num_books__lt", orm.F("num_awards").Div(2)).
			OrderBy("name").Values("name", "num_books", "num_awards"), filtered)
		assertValues(t, publishers.Exclude("num_books__lt", orm.F("num_awards").Div(2)).
			OrderBy("name").Values("name", "num_books", "num_awards"), excluded)
		// ... and where the F() references an aggregate
		assertValues(t, publishers.Filter("num_awards__gt", orm.Value(2).Mul(orm.F("num_books"))).
			OrderBy("name").Values("name", "num_books", "num_awards"), filtered)
		assertValues(t, publishers.Exclude("num_books__lt", orm.F("num_awards").Div(2)).
			OrderBy("name").Values("name", "num_books", "num_awards"), excluded)
	})
}

// Ported from Django: tests/aggregation_regress/tests.py::AggregationTests.test_db_col_table
func TestDBColTable(t *testing.T) {
	djangotest.EachDB(t, models(), func(t *testing.T, db *orm.DB) {
		// Tests on fields with non-default table and column names.
		assertValues(t, orm.Query[Clues](db).Values("entry_id__entry").Annotate(
			"Appearances", orm.Count("entry_id"), "Distinct_Clues", orm.Count("clue").Distinct()),
			[]map[string]any{})
		djangotest.AssertEqual(t, len(all(t, orm.Query[Entries](db).Annotate("clue_count", orm.Count("clues__id")))), 0)
	})
}

// Ported from Django: tests/aggregation_regress/tests.py::AggregationTests.test_boolean_conversion
func TestBooleanConversion(t *testing.T) {
	djangotest.EachDB(t, models(), func(t *testing.T, db *orm.DB) {
		// Aggregates mixed up ordering of columns for backend's
		// convert_values method. Refs #21126.
		e := create(t, db, &Entries{Entry: "foo"})
		c := &Clues{Clue: "bar"}
		c.EntryID.SetObject(e, e.EntryID)
		create(t, db, c)
		qs := all(t, orm.Query[Clues](db).SelectRelated("entry_id").Annotate(orm.Count("id")))
		if len(qs) != 1 || qs[0].ID != c.ID {
			t.Fatalf("got %v, want [%v]", qs, c)
		}
		entry, ok := qs[0].EntryID.Object()
		if !ok {
			t.Fatal("entry_id is not loaded")
		}
		djangotest.AssertEqual(t, *entry, *e)
		djangotest.AssertEqual(t, entry.Exclude, false)
	})
}

// Ported from Django: tests/aggregation_regress/tests.py::AggregationTests.test_empty
func TestEmpty(t *testing.T) {
	djangotest.EachDB(t, models(), func(t *testing.T, db *orm.DB) {
		f := setUp(t, db)
		// Regression for #10089: Check handling of empty result sets with
		// aggregates
		djangotest.AssertEqual(t, count(t, orm.Query[Book](db).Filter("id__in", []int64{})), int64(0))

		vals := aggregate(t, orm.Query[Book](db).Filter("id__in", []int64{}),
			"num_authors", orm.Count("authors"),
			"avg_authors", orm.Avg("authors"),
			"max_authors", orm.Max("authors"),
			"max_price", orm.Max("price"),
			"max_rating", orm.Max("rating"),
		)
		assertMap(t, vals, map[string]any{
			"max_authors": nil,
			"max_rating":  nil,
			"num_authors": 0,
			"avg_authors": nil,
			"max_price":   nil,
		})

		assertValues(t, orm.Query[Publisher](db).Filter("name", "Jonno's House of Books").Annotate(
			"num_authors", orm.Count("book__authors"),
			"avg_authors", orm.Avg("book__authors"),
			"max_authors", orm.Max("book__authors"),
			"max_price", orm.Max("book__price"),
			"max_rating", orm.Max("book__rating"),
		).Values(), []map[string]any{{
			"max_authors": nil,
			"name":        "Jonno's House of Books",
			"num_awards":  0,
			"max_price":   nil,
			"num_authors": 0,
			"max_rating":  nil,
			"id":          f.p5.ID,
			"avg_authors": nil,
		}})
	})
}

// Ported from Django: tests/aggregation_regress/tests.py::AggregationTests.test_more_more
//
// Go: there is no extra(); RawSQL in Annotate selects the SQL.
// SelectRelated() without names selects no relation, so the select_related()
// of Django, which follows every non-null foreign key, names them.
func TestMoreMore(t *testing.T) {
	djangotest.EachDB(t, models(), func(t *testing.T, db *orm.DB) {
		f := setUp(t, db)
		books := orm.Query[Book](db)
		// Regression for #10113 - Fields mentioned in order_by() must be
		// included in the GROUP BY. This only becomes a problem when the
		// order_by introduces a new join.
		djangotest.AssertEqual(t, names(t, books.Annotate("num_authors", orm.Count("authors")).
			OrderBy("publisher__name", "name"), bookName), []string{
			"Practical Django Projects",
			"The Definitive Guide to Django: Web Development Done Right",
			"Paradigms of Artificial Intelligence Programming: Case Studies in Common Lisp",
			"Artificial Intelligence: A Modern Approach",
			"Python Web Development with Django",
			"Sams Teach Yourself Django in 24 Hours",
		})

		// Regression for #10127 - Empty select_related() works with annotate
		rows := annotated(t, books.Filter("rating__lt", 4.5).SelectRelated("contact", "publisher").
			Annotate(orm.Avg("authors__age")).OrderBy("name"))
		got := make([][]any, len(rows))
		for i, r := range rows {
			publisher, _ := r.Object.Publisher.Object()
			contact, _ := r.Object.Contact.Object()
			if publisher == nil || contact == nil {
				t.Fatalf("relations of %s are not loaded", r.Object.Name)
			}
			got[i] = []any{r.Object.Name, r.Annotations["authors__age__avg"], publisher.Name, contact.Name}
		}
		assertRows(t, got, [][]any{
			{"Artificial Intelligence: A Modern Approach", 51.5, "Prentice Hall", "Peter Norvig"},
			{"Practical Django Projects", 29.0, "Apress", "James Bennett"},
			{"Python Web Development with Django", approx{30.333, 2}, "Prentice Hall", "Jeffrey Forcier"},
			{"Sams Teach Yourself Django in 24 Hours", 45.0, "Sams", "Brad Dayley"},
		})

		// Regression for #10132 - If the values() clause only mentioned extra
		// (select=) columns, those columns are used for grouping
		byPublisher := []map[string]any{
			{"pub": f.p1.ID, "id__count": 2},
			{"pub": f.p2.ID, "id__count": 1},
			{"pub": f.p3.ID, "id__count": 2},
			{"pub": f.p4.ID, "id__count": 1},
		}
		assertValues(t, books.Annotate("pub", orm.RawSQL("publisher_id")).Values("pub").
			Annotate(orm.Count("id")).OrderBy("pub"), byPublisher)
		assertValues(t, books.Annotate("pub", orm.RawSQL("publisher_id"), "foo", orm.RawSQL("pages")).Values("pub").
			Annotate(orm.Count("id")).OrderBy("pub"), byPublisher)

		// Regression for #10182 - Queries with aggregate calls are correctly
		// realiased when used in a subquery
		ids := books.Filter("pages__gt", 100).Annotate("n_authors", orm.Count("authors")).
			Filter("n_authors__gt", 2).OrderBy("n_authors")
		djangotest.AssertEqual(t, names(t, books.Filter("id__in", ids), bookName),
			[]string{"Python Web Development with Django"})

		// Regression for #15709 - Ensure each group_by field only exists once
		// per query
		qstr := selectSQL(t, db, func() {
			values(t, books.Values("publisher").Annotate("max_pages", orm.Max("pages")).OrderBy())
		})
		// There is just one GROUP BY clause (zero commas means at most one
		// clause).
		djangotest.AssertEqual(t, strings.Count(qstr[strings.Index(qstr, "GROUP BY"):], ", "), 0)
	})
}

// Ported from Django: tests/aggregation_regress/tests.py::AggregationTests.test_duplicate_alias
func TestDuplicateAlias(t *testing.T) {
	djangotest.EachDB(t, models(), func(t *testing.T, db *orm.DB) {
		// Regression for #11256 - duplicating a default alias raises
		// ValueError.
		_, err := orm.Query[Book](db).Annotate(orm.Avg("authors__age"), "authors__age__avg", orm.Avg("authors__age")).
			All(context.Background())
		assertErrorContains(t, err, "The named annotation 'authors__age__avg' conflicts with "+
			"the default name for another annotation.")
	})
}

// Ported from Django: tests/aggregation_regress/tests.py::AggregationTests.test_field_name_conflict
func TestFieldNameConflict(t *testing.T) {
	djangotest.EachDB(t, models(), func(t *testing.T, db *orm.DB) {
		// Regression for #11256 - providing an aggregate name that conflicts
		// with a field name on the model raises ValueError
		_, err := orm.Query[Author](db).Annotate("age", orm.Avg("friends__age")).All(context.Background())
		assertErrorContains(t, err, "The annotation 'age' conflicts with a field on the model.")
	})
}

// Ported from Django: tests/aggregation_regress/tests.py::AggregationTests.test_m2m_name_conflict
func TestM2MNameConflict(t *testing.T) {
	djangotest.EachDB(t, models(), func(t *testing.T, db *orm.DB) {
		// Regression for #11256 - providing an aggregate name that conflicts
		// with an m2m name on the model raises ValueError
		_, err := orm.Query[Author](db).Annotate("friends", orm.Count("friends")).All(context.Background())
		assertErrorContains(t, err, "The annotation 'friends' conflicts with a field on the model.")
	})
}

// Ported from Django: tests/aggregation_regress/tests.py::AggregationTests.test_fk_attname_conflict
func TestFKAttnameConflict(t *testing.T) {
	djangotest.EachDB(t, models(), func(t *testing.T, db *orm.DB) {
		_, err := orm.Query[Book](db).Annotate("contact_id", orm.F("publisher_id")).All(context.Background())
		assertErrorContains(t, err, "The annotation 'contact_id' conflicts with a field on the model.")
	})
}

// Ported from Django: tests/aggregation_regress/tests.py::AggregationTests.test_values_queryset_non_conflict
func TestValuesQuerysetNonConflict(t *testing.T) {
	djangotest.EachDB(t, models(), func(t *testing.T, db *orm.DB) {
		setUp(t, db)
		authors := orm.Query[Author](db).Values("name")
		// If you're using a values query set, some potential conflicts are
		// avoided.
		// age is a field on Author, so it shouldn't be allowed as an
		// aggregate. But age isn't included in values(), so it is.
		results := values(t, authors.Annotate("age", orm.Count("book_contact_set")).OrderBy("name"))
		djangotest.AssertEqual(t, len(results), 9)
		djangotest.AssertEqual(t, results[0]["name"], any("Adrian Holovaty"))
		djangotest.AssertEqual(t, match(results[0]["age"], 1), true)

		// Same problem, but aggregating over m2m fields
		results = values(t, authors.Annotate("age", orm.Avg("friends__age")).OrderBy("name"))
		djangotest.AssertEqual(t, len(results), 9)
		djangotest.AssertEqual(t, results[0]["name"], any("Adrian Holovaty"))
		djangotest.AssertEqual(t, match(results[0]["age"], 32.0), true)

		// Same problem, but colliding with an m2m field
		results = values(t, authors.Annotate("friends", orm.Count("friends")).OrderBy("name"))
		djangotest.AssertEqual(t, len(results), 9)
		djangotest.AssertEqual(t, results[0]["name"], any("Adrian Holovaty"))
		djangotest.AssertEqual(t, match(results[0]["friends"], 2), true)
	})
}

// Ported from Django: tests/aggregation_regress/tests.py::AggregationTests.test_reverse_relation_name_conflict
func TestReverseRelationNameConflict(t *testing.T) {
	djangotest.EachDB(t, models(), func(t *testing.T, db *orm.DB) {
		// Regression for #11256 - providing an aggregate name that conflicts
		// with a reverse-related name on the model raises ValueError
		_, err := orm.Query[Author](db).Annotate("book_contact_set", orm.Avg("friends__age")).All(context.Background())
		assertErrorContains(t, err, "The annotation 'book_contact_set' conflicts with a field on the model.")
	})
}

// No Go counterpart: tests/aggregation_regress/tests.py::AggregationTests.test_pickle
//
// Go: a queryset is not pickled.

// Ported from Django: tests/aggregation_regress/tests.py::AggregationTests.test_more_more_more
//
// Go: there is no extra(); RawSQL in Annotate selects the SQL.
func TestMoreMoreMore(t *testing.T) {
	djangotest.EachDB(t, models(), func(t *testing.T, db *orm.DB) {
		f := setUp(t, db)
		ctx := context.Background()
		// Regression for #10199 - Aggregate calls clone the original query
		// so the original query can still be used
		books := orm.Query[Book](db)
		aggregate(t, books, orm.Avg("authors__age"))
		djangotest.AssertEqual(t, names(t, books, bookName), []string{
			"Artificial Intelligence: A Modern Approach",
			"Paradigms of Artificial Intelligence Programming: Case Studies in Common Lisp",
			"Practical Django Projects",
			"Python Web Development with Django",
			"Sams Teach Yourself Django in 24 Hours",
			"The Definitive Guide to Django: Web Development Done Right",
		})

		// Regression for #10248 - Annotations work with dates()
		dates, err := books.Annotate("num_authors", orm.Count("authors")).Filter("num_authors", 2).
			Dates(ctx, "pubdate", "day", "ASC")
		if err != nil {
			t.Fatal(err)
		}
		djangotest.AssertEqual(t, dates, []orm.Date{{Year: 1995, Month: 1, Day: 15}, {Year: 2007, Month: 12, Day: 6}})

		// Regression for #10290 - extra selects with parameters can be used
		// for grouping.
		sheetRows := values(t, books.Annotate("mean_auth_age", orm.Avg("authors__age")).
			Annotate("sheets", orm.RawSQL("(pages + ?) / ?", 1, 2)).OrderBy("sheets").Values("sheets"))
		sheets := make([]int64, 0, len(sheetRows))
		for _, row := range sheetRows {
			r, _ := number(row["sheets"])
			f, _ := r.Float64()
			sheets = append(sheets, int64(f))
		}
		djangotest.AssertEqual(t, sheets, []int64{150, 175, 224, 264, 473, 566})

		// Regression for 10425 - annotations don't get in the way of a
		// count() clause
		n, err := books.Values("publisher").Annotate(orm.Count("publisher")).Count(ctx)
		if err != nil {
			t.Fatal(err)
		}
		djangotest.AssertEqual(t, n, int64(4))
		n, err = books.Annotate(orm.Count("publisher")).Values("publisher").Count(ctx)
		if err != nil {
			t.Fatal(err)
		}
		djangotest.AssertEqual(t, n, int64(6))

		// Note: intentionally no order_by(), that case needs tests, too.
		sortedNames := func(qs *orm.QuerySet[Publisher]) []string {
			out := names(t, qs, publisherName)
			slices.Sort(out)
			return out
		}
		publishers := orm.Query[Publisher](db).Filter("id__in", []int64{f.p1.ID, f.p2.ID})
		djangotest.AssertEqual(t, sortedNames(publishers), []string{"Apress", "Sams"})

		publishers = publishers.Annotate("n_books", orm.Count("book"))
		sortedPublishers := annotated(t, publishers)
		slices.SortFunc(sortedPublishers, func(a, b orm.Annotated[Publisher]) int { return strings.Compare(a.Object.Name, b.Object.Name) })
		djangotest.AssertEqual(t, match(sortedPublishers[0].Annotations["n_books"], 2), true)
		djangotest.AssertEqual(t, match(sortedPublishers[1].Annotations["n_books"], 1), true)

		djangotest.AssertEqual(t, sortedNames(publishers), []string{"Apress", "Sams"})

		djangotest.AssertEqual(t, names(t, books.Filter("publisher__in", publishers), bookName), []string{
			"Practical Django Projects",
			"Sams Teach Yourself Django in 24 Hours",
			"The Definitive Guide to Django: Web Development Done Right",
		})
		djangotest.AssertEqual(t, sortedNames(publishers), []string{"Apress", "Sams"})

		// Regression for 10666 - inherited fields work with annotations and
		// aggregations
		hardbacks := orm.Query[HardbackBook](db)
		assertMap(t, aggregate(t, hardbacks, "n_pages", orm.Sum("book_ptr__pages")), map[string]any{"n_pages": 2078})
		assertMap(t, aggregate(t, hardbacks, "n_pages", orm.Sum("pages")), map[string]any{"n_pages": 2078})

		nAuthors := []map[string]any{
			{"n_authors": 2, "name": "Artificial Intelligence: A Modern Approach"},
			{"n_authors": 1, "name": "Paradigms of Artificial Intelligence Programming: Case Studies in Common Lisp"},
		}
		assertValues(t, hardbacks.Annotate("n_authors", orm.Count("book_ptr__authors")).
			Values("name", "n_authors").OrderBy("name"), nAuthors)
		assertValues(t, hardbacks.Annotate("n_authors", orm.Count("authors")).
			Values("name", "n_authors").OrderBy("name"), nAuthors)

		// Regression for #10766 - Shouldn't be able to reference an aggregate
		// fields in an aggregate() call.
		_, err = books.Annotate("mean_age", orm.Avg("authors__age")).Annotate(orm.Avg("mean_age")).All(ctx)
		assertErrorContains(t, err, "Cannot compute Avg('mean_age'): 'mean_age' is an aggregate")
	})
}

// Ported from Django: tests/aggregation_regress/tests.py::AggregationTests.test_empty_filter_count
func TestEmptyFilterCount(t *testing.T) {
	djangotest.EachDB(t, models(), func(t *testing.T, db *orm.DB) {
		setUp(t, db)
		djangotest.AssertEqual(t, count(t, orm.Query[Author](db).Filter("id__in", []int64{}).Annotate(orm.Count("friends"))), int64(0))
	})
}

// Ported from Django: tests/aggregation_regress/tests.py::AggregationTests.test_empty_filter_aggregate
func TestEmptyFilterAggregate(t *testing.T) {
	djangotest.EachDB(t, models(), func(t *testing.T, db *orm.DB) {
		setUp(t, db)
		assertMap(t, aggregate(t, orm.Query[Author](db).Filter("id__in", []int64{}).Annotate(orm.Count("friends")), orm.Count("pk")),
			map[string]any{"pk__count": 0})
	})
}

// Ported from Django: tests/aggregation_regress/tests.py::AggregationTests.test_none_call_before_aggregate
func TestNoneCallBeforeAggregate(t *testing.T) {
	djangotest.EachDB(t, models(), func(t *testing.T, db *orm.DB) {
		setUp(t, db)
		// Regression for #11789
		assertMap(t, aggregate(t, orm.Query[Author](db).None(), orm.Avg("age")), map[string]any{"age__avg": nil})
	})
}

// Ported from Django: tests/aggregation_regress/tests.py::AggregationTests.test_annotate_and_join
func TestAnnotateAndJoin(t *testing.T) {
	djangotest.EachDB(t, models(), func(t *testing.T, db *orm.DB) {
		setUp(t, db)
		authors := orm.Query[Author](db)
		djangotest.AssertEqual(t,
			count(t, authors.Annotate("c", orm.Count("friends__name")).Exclude("friends__name", "Joe")),
			count(t, authors))
	})
}

// Ported from Django: tests/aggregation_regress/tests.py::AggregationTests.test_f_expression_annotation
func TestFExpressionAnnotation(t *testing.T) {
	djangotest.EachDB(t, models(), func(t *testing.T, db *orm.DB) {
		setUp(t, db)
		// Books with less than 200 pages per author.
		qs := orm.Query[Book](db).Values("name").
			Annotate("n_authors", orm.Count("authors")).
			Filter("pages__lt", orm.F("n_authors").Mul(200)).
			ValuesList("pk")
		djangotest.AssertEqual(t, names(t, orm.Query[Book](db).Filter("pk__in", qs), bookName),
			[]string{"Python Web Development with Django"})
	})
}

// flat runs vl with Flat and fails the test on an error.
func flat(t *testing.T, vl *orm.ValuesListQuerySet) []any {
	t.Helper()
	vals, err := vl.Flat(context.Background())
	if err != nil {
		t.Fatalf("Flat: %v", err)
	}
	return vals
}

// Ported from Django: tests/aggregation_regress/tests.py::AggregationTests.test_values_annotate_values
func TestValuesAnnotateValues(t *testing.T) {
	djangotest.EachDB(t, models(), func(t *testing.T, db *orm.DB) {
		setUp(t, db)
		qs := orm.Query[Book](db).Values("name").
			Annotate("n_authors", orm.Count("authors")).
			ValuesList("pk").
			OrderBy("name")
		djangotest.AssertEqual(t, flat(t, qs), flat(t, orm.Query[Book](db).ValuesList("pk")))
	})
}

// Ported from Django: tests/aggregation_regress/tests.py::AggregationTests.test_having_group_by
func TestHavingGroupBy(t *testing.T) {
	djangotest.EachDB(t, models(), func(t *testing.T, db *orm.DB) {
		setUp(t, db)
		// When a field occurs on the LHS of a HAVING clause that it
		// appears correctly in the GROUP BY clause
		qs := orm.Query[Book](db).ValuesList("name").
			Annotate("n_authors", orm.Count("authors")).
			Filter("pages__gt", orm.F("n_authors")).
			ValuesList("name").
			OrderBy("name")
		// Results should be the same, all Books have more pages than authors
		djangotest.AssertEqual(t, flat(t, qs), flat(t, orm.Query[Book](db).ValuesList("name")))
	})
}

// Ported from Django: tests/aggregation_regress/tests.py::AggregationTests.test_values_list_annotation_args_ordering
//
// Annotate *args ordering should be preserved in values_list results.
// **kwargs comes after *args. Regression test for #23659.
//
// Go: Annotate takes its positional aggregates and named pairs in one list,
// and the row keeps that order.
func TestValuesListAnnotationArgsOrdering(t *testing.T) {
	djangotest.EachDB(t, models(), func(t *testing.T, db *orm.DB) {
		setUp(t, db)
		books := orm.Query[Book](db).ValuesList("publisher__name").
			Annotate(orm.Count("id"), orm.Avg("price"), orm.Avg("authors__age"), "avg_pgs", orm.Avg("pages")).
			OrderBy("-publisher__name")
		first, err := books.First(context.Background())
		if err != nil {
			t.Fatal(err)
		}
		assertRows(t, [][]any{first}, [][]any{{"Sams", 1, d("23.09"), 45.0, 528.0}})
	})
}

// Ported from Django: tests/aggregation_regress/tests.py::AggregationTests.test_annotation_disjunction
func TestAnnotationDisjunction(t *testing.T) {
	djangotest.EachDB(t, models(), func(t *testing.T, db *orm.DB) {
		setUp(t, db)
		books := orm.Query[Book](db).Annotate("n_authors", orm.Count("authors"))
		qs := books.Filter(orm.Q("n_authors", 2).Or(orm.Q("name", "Python Web Development with Django"))).OrderBy("name")
		djangotest.AssertEqual(t, names(t, qs, bookName), []string{
			"Artificial Intelligence: A Modern Approach",
			"Python Web Development with Django",
			"The Definitive Guide to Django: Web Development Done Right",
		})

		qs = books.Filter(orm.Q("name", "The Definitive Guide to Django: Web Development Done Right").Or(
			orm.Q("name", "Artificial Intelligence: A Modern Approach").And(orm.Q("n_authors", 3)),
		)).OrderBy("name")
		djangotest.AssertEqual(t, names(t, qs, bookName), []string{
			"The Definitive Guide to Django: Web Development Done Right",
		})

		publishers := orm.Query[Publisher](db).Annotate("rating_sum", orm.Sum("book__rating"), "book_count", orm.Count("book"))
		pqs := publishers.Filter(orm.Q("rating_sum__gt", 5.5).Or(orm.Q("rating_sum__isnull", true))).OrderBy("pk")
		djangotest.AssertEqual(t, names(t, pqs, publisherName), []string{
			"Apress",
			"Prentice Hall",
			"Jonno's House of Books",
		})

		pqs = publishers.Filter(orm.Q("rating_sum__gt", orm.F("book_count")).Or(orm.Q("rating_sum", nil))).OrderBy("num_awards")
		djangotest.AssertEqual(t, names(t, pqs, publisherName), []string{
			"Jonno's House of Books",
			"Sams",
			"Apress",
			"Prentice Hall",
			"Morgan Kaufmann",
		})
	})
}

// Ported from Django: tests/aggregation_regress/tests.py::AggregationTests.test_quoting_aggregate_order_by
func TestQuotingAggregateOrderBy(t *testing.T) {
	djangotest.EachDB(t, models(), func(t *testing.T, db *orm.DB) {
		setUp(t, db)
		qs := orm.Query[Book](db).Filter("name", "Python Web Development with Django").
			Annotate("authorCount", orm.Count("authors")).
			OrderBy("authorCount")
		assertRows(t, named(t, qs, bookName, "authorCount"), [][]any{
			{"Python Web Development with Django", 3},
		})
	})
}

// Ported from Django: tests/aggregation_regress/tests.py::AggregationTests.test_stddev
func TestStddev(t *testing.T) {
	djangotest.EachDB(t, models(), func(t *testing.T, db *orm.DB) {
		setUp(t, db)
		books := orm.Query[Book](db)
		cases := []struct {
			agg  orm.Expr
			key  string
			want approx
		}{
			{orm.StdDev("pages", false), "pages__stddev", approx{311.46, 1}},
			{orm.StdDev("rating", false), "rating__stddev", approx{0.60, 1}},
			{orm.StdDev("price", false), "price__stddev", approx{24.16, 2}},
			{orm.StdDev("pages", true), "pages__stddev", approx{341.19, 2}},
			{orm.StdDev("rating", true), "rating__stddev", approx{0.66, 2}},
			{orm.StdDev("price", true), "price__stddev", approx{26.46, 1}},
			{orm.Variance("pages", false), "pages__variance", approx{97010.80, 1}},
			{orm.Variance("rating", false), "rating__variance", approx{0.36, 1}},
			{orm.Variance("price", false), "price__variance", approx{583.77, 1}},
			{orm.Variance("pages", true), "pages__variance", approx{116412.96, 1}},
			{orm.Variance("rating", true), "rating__variance", approx{0.44, 2}},
			{orm.Variance("price", true), "price__variance", approx{700.53, 2}},
		}
		for _, c := range cases {
			assertMap(t, aggregate(t, books, c.agg), map[string]any{c.key: c.want})
		}
	})
}

// Ported from Django: tests/aggregation_regress/tests.py::AggregationTests.test_filtering_by_annotation_name
func TestFilteringByAnnotationName(t *testing.T) {
	djangotest.EachDB(t, models(), func(t *testing.T, db *orm.DB) {
		setUp(t, db)
		authors := orm.Query[Author](db)
		// Regression test for #14476

		// The name of the explicitly provided annotation name in this case
		// poses no problem
		qs := authors.Annotate("book_cnt", orm.Count("book")).Filter("book_cnt", 2).OrderBy("name")
		djangotest.AssertEqual(t, names(t, qs, authorName), []string{"Peter Norvig"})
		// Neither in this case
		qs = authors.Annotate("book_count", orm.Count("book")).Filter("book_count", 2).OrderBy("name")
		djangotest.AssertEqual(t, names(t, qs, authorName), []string{"Peter Norvig"})
		// This case used to fail because the ORM couldn't resolve the
		// automatically generated annotation name `book__count`
		qs = authors.Annotate(orm.Count("book")).Filter("book__count", 2).OrderBy("name")
		djangotest.AssertEqual(t, names(t, qs, authorName), []string{"Peter Norvig"})
		// Referencing the auto-generated name in an aggregate() also works.
		assertMap(t, aggregate(t, authors.Annotate(orm.Count("book")), orm.Max("book__count")),
			map[string]any{"book__count__max": 2})
	})
}

// Ported from Django: tests/aggregation_regress/tests.py::AggregationTests.test_annotate_joins
//
// The base table's join isn't promoted to LOUTER. This could cause the
// query generation to fail if there is an exclude() for fk-field in the
// query, too. Refs #19087.
//
// Go: a query has no alias_map; the SQL shows that the book table is the
// plain FROM table.
func TestAnnotateJoins(t *testing.T) {
	djangotest.EachDB(t, models(), func(t *testing.T, db *orm.DB) {
		setUp(t, db)
		qs := orm.Query[Book](db).Annotate("n", orm.Count("pk"))
		sql := selectSQL(t, db, func() { all(t, qs) })
		if strings.Contains(sql, "JOIN") {
			t.Errorf("the base table is joined: %s", sql)
		}
		// The query executes without problems.
		djangotest.AssertEqual(t, len(all(t, qs.Exclude("publisher", -1))), 6)
	})
}

// groupBySelectedPKs reports whether db groups by the primary key of a
// table in place of its other columns, Django's
// allows_group_by_selected_pks.
func groupBySelectedPKs(db *orm.DB) bool {
	fd, ok := db.Dialect().(orm.FeatureDialect)
	return ok && fd.Features().GroupBySelectedPKs
}

// assertGroupedOnID checks the GROUP BY clause of the query that fn runs:
// it has n expressions, and the first names the column id but no column of
// absent.
func assertGroupedOnID(t *testing.T, db *orm.DB, n int, fn func(), absent ...string) {
	t.Helper()
	grouping := groupBy(t, selectSQL(t, db, fn))
	if len(grouping) != n {
		t.Fatalf("GROUP BY %v, want %d expressions", grouping, n)
	}
	if !strings.Contains(grouping[0], `"id"`) {
		t.Errorf("GROUP BY %v does not start with the id", grouping)
	}
	for _, col := range absent {
		if strings.Contains(grouping[0], col) {
			t.Errorf("GROUP BY %v groups on %s", grouping, col)
		}
	}
}

// contacts are the authors with their number of contact books, the result
// of the aggregate_duplicate_columns tests.
var contacts = [][]any{
	{"Adrian Holovaty", 1},
	{"Brad Dayley", 1},
	{"Jacob Kaplan-Moss", 0},
	{"James Bennett", 1},
	{"Jeffrey Forcier", 1},
	{"Paul Bissex", 0},
	{"Peter Norvig", 2},
	{"Stuart Russell", 0},
	{"Wesley J. Chun", 0},
}

// Ported from Django: tests/aggregation_regress/tests.py::AggregationTests.test_aggregate_duplicate_columns
func TestAggregateDuplicateColumns(t *testing.T) {
	djangotest.EachDB(t, models(), func(t *testing.T, db *orm.DB) {
		if !groupBySelectedPKs(db) {
			t.Skip("Database doesn't support feature(s): allows_group_by_selected_pks")
		}
		setUp(t, db)
		// Regression test for #17144

		results := orm.Query[Author](db).Annotate("num_contacts", orm.Count("book_contact_set"))

		// There should only be one GROUP BY clause, for the `id` column.
		// `name` and `age` should not be grouped on.
		assertGroupedOnID(t, db, 1, func() { all(t, results) }, "name", "age")
		assertRows(t, named(t, results.OrderBy("name"), authorName, "num_contacts"), contacts)
	})
}

// Ported from Django: tests/aggregation_regress/tests.py::AggregationTests.test_aggregate_duplicate_columns_only
func TestAggregateDuplicateColumnsOnly(t *testing.T) {
	djangotest.EachDB(t, models(), func(t *testing.T, db *orm.DB) {
		if !groupBySelectedPKs(db) {
			t.Skip("Database doesn't support feature(s): allows_group_by_selected_pks")
		}
		setUp(t, db)
		// Works with only() too.
		results := orm.Query[Author](db).Only("id", "name").Annotate("num_contacts", orm.Count("book_contact_set"))
		assertGroupedOnID(t, db, 1, func() { all(t, results) }, "name", "age")
		assertRows(t, named(t, results.OrderBy("name"), authorName, "num_contacts"), contacts)
	})
}

// numAuthors are the books with their number of authors, the result of
// the select_related duplicate column tests.
var numAuthors = [][]any{
	{"Artificial Intelligence: A Modern Approach", 2},
	{"Paradigms of Artificial Intelligence Programming: Case Studies in Common Lisp", 1},
	{"Practical Django Projects", 1},
	{"Python Web Development with Django", 3},
	{"Sams Teach Yourself Django in 24 Hours", 1},
	{"The Definitive Guide to Django: Web Development Done Right", 2},
}

// Ported from Django: tests/aggregation_regress/tests.py::AggregationTests.test_aggregate_duplicate_columns_select_related
func TestAggregateDuplicateColumnsSelectRelated(t *testing.T) {
	djangotest.EachDB(t, models(), func(t *testing.T, db *orm.DB) {
		if !groupBySelectedPKs(db) {
			t.Skip("Database doesn't support feature(s): allows_group_by_selected_pks")
		}
		setUp(t, db)
		// And select_related()
		results := orm.Query[Book](db).SelectRelated("contact").Annotate("num_authors", orm.Count("authors"))
		assertGroupedOnID(t, db, 2, func() { all(t, results) }, "name", "contact")
		assertRows(t, named(t, results.OrderBy("name"), bookName, "num_authors"), numAuthors)
	})
}

// Ported from Django: tests/aggregation_regress/tests.py::AggregationTests.test_aggregate_unmanaged_model_columns
//
// Unmanaged models are sometimes used to represent database views which
// may not allow grouping by selected primary key.
//
// Go: a test cannot patch the Meta of a model. The unmanaged recipe with
// its unmanaged author plays the patched models: the query groups on every
// column of both.
func TestAggregateUnmanagedModelColumns(t *testing.T) {
	djangotest.EachDB(t, models(), func(t *testing.T, db *orm.DB) {
		if !groupBySelectedPKs(db) {
			t.Skip("Database doesn't support feature(s): allows_group_by_selected_pks")
		}
		f := setUp(t, db)
		author := &AuthorProxy{Author: *f.a9}
		recipe := create(t, db, &RecipeProxy{Recipe: Recipe{Name: "Dahl", Author: fk[AuthorProxy](author.ID)}})
		add(t, db, &recipe.Recipe, "tasters", author)
		queryset := orm.Query[RecipeUnmanaged](db).SelectRelated("author").Annotate("num_tasters", orm.Count("tasters"))
		grouping := groupBy(t, selectSQL(t, db, func() { all(t, queryset) }))
		want := []string{`"id"`, `"author_id"`, `"id"`, `"age"`}
		if len(grouping) != len(want) {
			t.Fatalf("GROUP BY %v, want %d expressions", grouping, len(want))
		}
		for i, col := range want {
			if !strings.Contains(grouping[i], col) {
				t.Errorf("GROUP BY %v: expression %d does not name %s", grouping, i, col)
			}
		}
		rows := annotated(t, queryset)
		djangotest.AssertEqual(t, len(rows), 1)
		got, _ := rows[0].Object.Author.Object()
		djangotest.AssertEqual(t, got.Age, int64(46))
		assertMap(t, rows[0].Annotations, map[string]any{"num_tasters": 1})
	})
}

// No Go counterpart: tests/aggregation_regress/tests.py::AggregationTests.test_aggregate_unmanaged_model_as_tables
//
// Go: a test cannot patch the features of a database or the Meta of a model.

// Ported from Django: tests/aggregation_regress/tests.py::AggregationTests.test_reverse_join_trimming
func TestReverseJoinTrimming(t *testing.T) {
	djangotest.EachDB(t, models(), func(t *testing.T, db *orm.DB) {
		setUp(t, db)
		qs := orm.Query[Author](db).Annotate(orm.Count("book_contact_set__contact"))
		sql := selectSQL(t, db, func() { all(t, qs) })
		if !strings.Contains(sql, " JOIN ") {
			t.Errorf("no JOIN in %s", sql)
		}
	})
}

// contentType returns the content type of the model of v.
func contentType(t *testing.T, db *orm.DB, v any) orm.FK[contenttypes.ContentType] {
	t.Helper()
	m, ok := db.Registry().ModelOf(v)
	if !ok {
		t.Fatalf("%T is not registered", v)
	}
	ct, err := contenttypes.GetForModel(context.Background(), db, m)
	if err != nil {
		t.Fatal(err)
	}
	return fk[contenttypes.ContentType](ct.ID)
}

// Ported from Django: tests/aggregation_regress/tests.py::AggregationTests.test_aggregation_with_generic_reverse_relation
//
// Regression test for #10870: Aggregates with joins ignore extra filters
// provided by setup_joins
//
// tests aggregations with generic reverse relations
func TestAggregationWithGenericReverseRelation(t *testing.T) {
	djangotest.EachDB(t, models(), func(t *testing.T, db *orm.DB) {
		setUp(t, db)
		ctx := context.Background()
		books := orm.Query[Book](db)
		djangoBook, err := books.Get(ctx, "name", "Practical Django Projects")
		if err != nil {
			t.Fatal(err)
		}
		create(t, db, &ItemTag{ObjectID: djangoBook.ID, Tag: "intermediate", ContentType: contentType(t, db, djangoBook)})
		create(t, db, &ItemTag{ObjectID: djangoBook.ID, Tag: "django", ContentType: contentType(t, db, djangoBook)})
		// Assign a tag to model with same PK as the book above. If the JOIN
		// used in aggregation doesn't have content type as part of the
		// condition the annotation will also count the 'hi mom' tag for b.
		wmpk := create(t, db, &WithManualPK{ID: djangoBook.ID})
		create(t, db, &ItemTag{ObjectID: wmpk.ID, Tag: "hi mom", ContentType: contentType(t, db, wmpk)})
		aiBook, err := books.Get(ctx, "name__startswith", "Paradigms of Artificial Intelligence")
		if err != nil {
			t.Fatal(err)
		}
		create(t, db, &ItemTag{ObjectID: aiBook.ID, Tag: "intermediate", ContentType: contentType(t, db, aiBook)})

		assertMap(t, aggregate(t, books, orm.Count("tags")), map[string]any{"tags__count": 3})
		results := books.Annotate(orm.Count("tags")).OrderBy("-tags__count", "name")
		assertRows(t, named(t, results, bookName, "tags__count"), [][]any{
			{"Practical Django Projects", 2},
			{"Paradigms of Artificial Intelligence Programming: Case Studies in Common Lisp", 1},
			{"Artificial Intelligence: A Modern Approach", 0},
			{"Python Web Development with Django", 0},
			{"Sams Teach Yourself Django in 24 Hours", 0},
			{"The Definitive Guide to Django: Web Development Done Right", 0},
		})
	})
}

// Ported from Django: tests/aggregation_regress/tests.py::AggregationTests.test_negated_aggregation
func TestNegatedAggregation(t *testing.T) {
	djangotest.EachDB(t, models(), func(t *testing.T, db *orm.DB) {
		setUp(t, db)
		authors := orm.Query[Author](db)
		expectedResults := names(t, authors.Exclude(
			"pk__in", authors.Annotate("book_cnt", orm.Count("book")).Filter("book_cnt", 2),
		).OrderBy("name"), authorName)
		qs := authors.Annotate("book_cnt", orm.Count("book")).
			Exclude(orm.Q("book_cnt", 2), orm.Q("book_cnt", 2)).
			OrderBy("name")
		djangotest.AssertEqual(t, names(t, qs, authorName), expectedResults)
		qs = authors.Annotate("book_cnt", orm.Count("book")).
			Exclude(orm.Q("book_cnt", 2).Or(orm.Q("book_cnt", 2))).
			OrderBy("name")
		djangotest.AssertEqual(t, names(t, qs, authorName), expectedResults)
	})
}

// Ported from Django: tests/aggregation_regress/tests.py::AggregationTests.test_name_filters
func TestNameFilters(t *testing.T) {
	djangotest.EachDB(t, models(), func(t *testing.T, db *orm.DB) {
		setUp(t, db)
		qs := orm.Query[Author](db).Annotate(orm.Count("book")).
			Filter(orm.Q("book__count__exact", 2).Or(orm.Q("name", "Adrian Holovaty"))).
			OrderBy("name")
		djangotest.AssertEqual(t, names(t, qs, authorName), []string{"Adrian Holovaty", "Peter Norvig"})
	})
}

// Ported from Django: tests/aggregation_regress/tests.py::AggregationTests.test_name_expressions
func TestNameExpressions(t *testing.T) {
	djangotest.EachDB(t, models(), func(t *testing.T, db *orm.DB) {
		setUp(t, db)
		// Aggregates are spotted correctly from F objects.
		// Note that Adrian's age is 34 in the fixtures, and he has one book
		// so both conditions match one author.
		qs := orm.Query[Author](db).Annotate(orm.Count("book")).
			Filter(orm.Q("name", "Peter Norvig").Or(orm.Q("age", orm.F("book__count").Add(33)))).
			OrderBy("name")
		djangotest.AssertEqual(t, names(t, qs, authorName), []string{"Adrian Holovaty", "Peter Norvig"})
	})
}

// bookPKs returns the primary key of each book that cond selects among the
// books annotated with their number of authors, in primary key order.
func bookPKs(t *testing.T, db *orm.DB, cond orm.Cond) []int64 {
	t.Helper()
	rows := all(t, orm.Query[Book](db).Annotate(orm.Count("authors")).Filter(cond).OrderBy("pk"))
	out := make([]int64, len(rows))
	for i, b := range rows {
		out[i] = b.ID
	}
	return out
}

// Ported from Django: tests/aggregation_regress/tests.py::AggregationTests.test_filter_aggregates_or_connector
func TestFilterAggregatesOrConnector(t *testing.T) {
	djangotest.EachDB(t, models(), func(t *testing.T, db *orm.DB) {
		f := setUp(t, db)
		q1 := orm.Q("price__gt", 50)
		q2 := orm.Q("authors__count__gt", 1)
		djangotest.AssertEqual(t, bookPKs(t, db, q1.Or(q2)), []int64{f.b1.ID, f.b4.ID, f.b5.ID, f.b6.ID})
	})
}

// Ported from Django: tests/aggregation_regress/tests.py::AggregationTests.test_filter_aggregates_negated_and_connector
func TestFilterAggregatesNegatedAndConnector(t *testing.T) {
	djangotest.EachDB(t, models(), func(t *testing.T, db *orm.DB) {
		f := setUp(t, db)
		q1 := orm.Q("price__gt", 50)
		q2 := orm.Q("authors__count__gt", 1)
		djangotest.AssertEqual(t, bookPKs(t, db, orm.Not(q1.And(q2))), []int64{f.b1.ID, f.b2.ID, f.b3.ID, f.b4.ID, f.b6.ID})
	})
}

// Ported from Django: tests/aggregation_regress/tests.py::AggregationTests.test_filter_aggregates_xor_connector
func TestFilterAggregatesXorConnector(t *testing.T) {
	djangotest.EachDB(t, models(), func(t *testing.T, db *orm.DB) {
		f := setUp(t, db)
		q1 := orm.Q("price__gt", 50)
		q2 := orm.Q("authors__count__gt", 1)
		djangotest.AssertEqual(t, bookPKs(t, db, q1.Xor(q2)), []int64{f.b1.ID, f.b4.ID, f.b6.ID})
	})
}

// Ported from Django: tests/aggregation_regress/tests.py::AggregationTests.test_filter_aggregates_negated_xor_connector
func TestFilterAggregatesNegatedXorConnector(t *testing.T) {
	djangotest.EachDB(t, models(), func(t *testing.T, db *orm.DB) {
		f := setUp(t, db)
		q1 := orm.Q("price__gt", 50)
		q2 := orm.Q("authors__count__gt", 1)
		djangotest.AssertEqual(t, bookPKs(t, db, orm.Not(q1.Xor(q2))), []int64{f.b2.ID, f.b3.ID, f.b5.ID})
	})
}

// Ported from Django: tests/aggregation_regress/tests.py::AggregationTests.test_ticket_11293_q_immutable
//
// Splitting a q object to parts for where/having doesn't alter the
// original q-object.
//
// Go: a Cond has no children to count; q2 filters as a fresh copy of it
// does after the queryset used it.
func TestTicket11293QImmutable(t *testing.T) {
	djangotest.EachDB(t, models(), func(t *testing.T, db *orm.DB) {
		setUp(t, db)
		q1 := orm.Q("isbn", "")
		q2 := orm.Q("authors__count__gt", 1)
		query := orm.Query[Book](db).Annotate(orm.Count("authors"))
		all(t, query.Filter(q1.Or(q2)))
		djangotest.AssertEqual(t, bookPKs(t, db, q2), bookPKs(t, db, orm.Q("authors__count__gt", 1)))
	})
}

// Ported from Django: tests/aggregation_regress/tests.py::AggregationTests.test_fobj_group_by
//
// An F() object referring to related column works correctly in group by.
func TestFobjGroupBy(t *testing.T) {
	djangotest.EachDB(t, models(), func(t *testing.T, db *orm.DB) {
		setUp(t, db)
		qs := orm.Query[Book](db).Annotate("account", orm.Count("authors")).
			Filter("account", orm.F("publisher__num_awards"))
		djangotest.AssertEqual(t, names(t, qs, bookName), []string{"Sams Teach Yourself Django in 24 Hours"})
	})
}

// Ported from Django: tests/aggregation_regress/tests.py::AggregationTests.test_annotate_reserved_word
//
// Regression #18333 - Ensure annotated column name is properly quoted.
func TestAnnotateReservedWord(t *testing.T) {
	djangotest.EachDB(t, models(), func(t *testing.T, db *orm.DB) {
		setUp(t, db)
		vals := aggregate(t, orm.Query[Book](db).Annotate("select", orm.Count("authors__id")),
			orm.Sum("select"), orm.Avg("select"))
		assertMap(t, vals, map[string]any{
			"select__sum": 10,
			"select__avg": approx{1.666, 2},
		})
	})
}

// Ported from Django: tests/aggregation_regress/tests.py::AggregationTests.test_annotate_on_relation
func TestAnnotateOnRelation(t *testing.T) {
	djangotest.EachDB(t, models(), func(t *testing.T, db *orm.DB) {
		f := setUp(t, db)
		book := getAnnotated(t, orm.Query[Book](db).Annotate(
			"avg_price", orm.Avg("price"), "publisher_name", orm.F("publisher__name"),
		), "pk", f.b1.ID)
		djangotest.AssertEqual(t, match(book.Annotations["avg_price"], 30.00), true)
		djangotest.AssertEqual(t, book.Annotations["publisher_name"], any("Apress"))
	})
}

// Ported from Django: tests/aggregation_regress/tests.py::AggregationTests.test_aggregate_on_relation
func TestAggregateOnRelation(t *testing.T) {
	djangotest.EachDB(t, models(), func(t *testing.T, db *orm.DB) {
		setUp(t, db)
		// A query with an existing annotation aggregation on a relation should
		// succeed.
		qs := aggregate(t, orm.Query[Book](db).Annotate("avg_price", orm.Avg("price")),
			"publisher_awards", orm.Sum("publisher__num_awards"))
		djangotest.AssertEqual(t, match(qs["publisher_awards"], 30), true)
	})
}

// Ported from Django: tests/aggregation_regress/tests.py::AggregationTests.test_annotate_distinct_aggregate
func TestAnnotateDistinctAggregate(t *testing.T) {
	djangotest.EachDB(t, models(), func(t *testing.T, db *orm.DB) {
		setUp(t, db)
		// There are three books with rating of 4.0 and two of the books have
		// the same price. Hence, the distinct removes one rating of 4.0
		// from the results.
		vals1, err := orm.Query[Book](db).Values("rating", "price").Distinct().
			Aggregate(context.Background(), "result", orm.Sum("rating"))
		if err != nil {
			t.Fatal(err)
		}
		vals2 := aggregate(t, orm.Query[Book](db), "result", orm.Sum("rating").Sub(orm.Value(4.0)))
		assertMap(t, vals1, vals2)
	})
}

// Ported from Django: tests/aggregation_regress/tests.py::AggregationTests.test_annotate_values_list_flat
//
// Find ages that are shared by at least two authors.
func TestAnnotateValuesListFlat(t *testing.T) {
	djangotest.EachDB(t, models(), func(t *testing.T, db *orm.DB) {
		setUp(t, db)
		qs := orm.Query[Author](db).ValuesList("age").
			Annotate("age_count", orm.Count("age")).
			Filter("age_count__gt", 1)
		djangotest.AssertEqual(t, flat(t, qs), []any{int64(29)})
	})
}

// Ported from Django: tests/aggregation_regress/tests.py::AggregationTests.test_allow_distinct
//
// Go: an aggregate is no class to subclass; Distinct is refused on the
// aggregates that do not allow it.
func TestAllowDistinct(t *testing.T) {
	djangotest.EachDB(t, models(), func(t *testing.T, db *orm.DB) {
		setUp(t, db)
		_, err := orm.Query[Book](db).Aggregate(context.Background(), orm.Max("pages").Distinct())
		assertErrorContains(t, err, "orm: Max does not allow distinct")
		aggregate(t, orm.Query[Book](db), orm.Sum("pages").Distinct())
	})
}

// Ported from Django: tests/aggregation_regress/tests.py::AggregationTests.test_having_subquery_select
func TestHavingSubquerySelect(t *testing.T) {
	djangotest.EachDB(t, models(), func(t *testing.T, db *orm.DB) {
		f := setUp(t, db)
		authors := orm.Query[Author](db).Filter("pk", f.a1.ID)
		books := orm.Query[Book](db).Annotate(orm.Count("authors")).Filter(
			orm.Q("authors__in", authors).Or(orm.Q("authors__count__gt", 2)),
		)
		ids := map[int64]bool{}
		for _, b := range all(t, books) {
			ids[b.ID] = true
		}
		djangotest.AssertEqual(t, ids, map[int64]bool{f.b1.ID: true, f.b4.ID: true})
	})
}

// Ported from Django: tests/aggregation_regress/tests.py::AggregationTests.test_aggregate_and_annotate_duplicate_columns
func TestAggregateAndAnnotateDuplicateColumns(t *testing.T) {
	djangotest.EachDB(t, models(), func(t *testing.T, db *orm.DB) {
		setUp(t, db)
		books := orm.Query[Book](db).Values("isbn").
			Annotate("name", orm.F("publisher__name"), "num_authors", orm.Count("authors")).
			OrderBy("isbn")
		assertValues(t, books, []map[string]any{
			{"isbn": "013235613", "name": "Prentice Hall", "num_authors": 3},
			{"isbn": "013790395", "name": "Prentice Hall", "num_authors": 2},
			{"isbn": "067232959", "name": "Sams", "num_authors": 1},
			{"isbn": "155860191", "name": "Morgan Kaufmann", "num_authors": 1},
			{"isbn": "159059725", "name": "Apress", "num_authors": 2},
			{"isbn": "159059996", "name": "Apress", "num_authors": 1},
		})
	})
}

// latestAuthorProxy returns AuthorProxy.objects.latest("pk").
func latestAuthorProxy(t *testing.T, db *orm.DB) *AuthorProxy {
	t.Helper()
	author, err := orm.Query[AuthorProxy](db).Latest(context.Background(), "pk")
	if err != nil {
		t.Fatal(err)
	}
	return &author
}

// Ported from Django: tests/aggregation_regress/tests.py::AggregationTests.test_aggregate_and_annotate_duplicate_columns_proxy
func TestAggregateAndAnnotateDuplicateColumnsProxy(t *testing.T) {
	djangotest.EachDB(t, models(), func(t *testing.T, db *orm.DB) {
		setUp(t, db)
		author := latestAuthorProxy(t, db)
		recipe := create(t, db, &RecipeProxy{Recipe: Recipe{Name: "Dahl", Author: fk[AuthorProxy](author.ID)}})
		add(t, db, &recipe.Recipe, "tasters", author)
		recipes := orm.Query[RecipeProxy](db).Values("pk").
			Annotate("name", orm.F("author__name"), "num_tasters", orm.Count("tasters"))
		assertValues(t, recipes, []map[string]any{
			{"pk": recipe.ID, "name": "Stuart Russell", "num_tasters": 1},
		})
	})
}

// Ported from Django: tests/aggregation_regress/tests.py::AggregationTests.test_aggregate_and_annotate_duplicate_columns_unmanaged
func TestAggregateAndAnnotateDuplicateColumnsUnmanaged(t *testing.T) {
	djangotest.EachDB(t, models(), func(t *testing.T, db *orm.DB) {
		setUp(t, db)
		author := latestAuthorProxy(t, db)
		recipe := create(t, db, &RecipeProxy{Recipe: Recipe{Name: "Dahl", Author: fk[AuthorProxy](author.ID)}})
		add(t, db, &recipe.Recipe, "tasters", author)
		recipes := orm.Query[RecipeUnmanaged](db).Values("pk").
			Annotate("name", orm.F("author__age"), "num_tasters", orm.Count("tasters"))
		assertValues(t, recipes, []map[string]any{
			{"pk": recipe.ID, "name": 46, "num_tasters": 1},
		})
	})
}

// Ported from Django: tests/aggregation_regress/tests.py::AggregationTests.test_aggregate_group_by_unseen_columns_unmanaged
func TestAggregateGroupByUnseenColumnsUnmanaged(t *testing.T) {
	djangotest.EachDB(t, models(), func(t *testing.T, db *orm.DB) {
		setUp(t, db)
		author := latestAuthorProxy(t, db)
		shadowAuthor := create(t, db, &AuthorProxy{Author: Author{Name: author.Name, Age: author.Age - 2}})
		recipe := create(t, db, &RecipeProxy{Recipe: Recipe{Name: "Dahl", Author: fk[AuthorProxy](author.ID)}})
		shadowRecipe := create(t, db, &RecipeProxy{Recipe: Recipe{Name: "Shadow Dahl", Author: fk[AuthorProxy](shadowAuthor.ID)}})
		add(t, db, &recipe.Recipe, "tasters", shadowAuthor)
		add(t, db, &shadowRecipe.Recipe, "tasters", author)
		// This selects how many tasters each author had according to a
		// calculated field "name". The table has a column "name" that Django is
		// unaware of, and is equal for the two authors. The grouping column
		// cannot be referenced by its name ("name"), as it'd return one result
		// which is incorrect.
		authorRecipes := orm.Query[AuthorUnmanaged](db).
			Annotate("name", orm.Concat(orm.Value("Writer at "), orm.Cast(orm.F("age"), orm.Field{Kind: orm.KindChar}))).
			Values("name"). // Field used for grouping.
			Annotate("num_recipes", orm.Count("recipeunmanaged")).
			Filter("num_recipes__gt", 0).
			Values("num_recipes") // Drop grouping column.
		assertValues(t, authorRecipes, []map[string]any{{"num_recipes": 1}, {"num_recipes": 1}})
	})
}

// Ported from Django: tests/aggregation_regress/tests.py::JoinPromotionTests.test_ticket_21150
func TestTicket21150(t *testing.T) {
	djangotest.EachDB(t, models(), func(t *testing.T, db *orm.DB) {
		ctx := context.Background()
		b := create(t, db, &Bravo{})
		c := create(t, db, &Charlie{Bravo: fk[Bravo](b.ID)})
		qs := orm.Query[Charlie](db).SelectRelated("alfa").Annotate(orm.Count("bravo__charlie"))
		rows := all(t, qs)
		djangotest.AssertEqual(t, len(rows), 1)
		djangotest.AssertEqual(t, rows[0].ID, c.ID)
		if alfa, ok := rows[0].Alfa.Object(); ok || alfa != nil {
			t.Errorf("alfa = %v, want None", alfa)
		}
		a := create(t, db, &Alfa{})
		c.Alfa = fk[Alfa](a.ID)
		if err := orm.Query[Charlie](db).Save(ctx, c); err != nil {
			t.Fatal(err)
		}
		// Force re-evaluation
		rows = all(t, qs)
		djangotest.AssertEqual(t, len(rows), 1)
		djangotest.AssertEqual(t, rows[0].ID, c.ID)
		alfa, ok := rows[0].Alfa.Object()
		if !ok || alfa.ID != a.ID {
			t.Errorf("alfa = %v, want %v", alfa, a)
		}
	})
}

// Ported from Django: tests/aggregation_regress/tests.py::JoinPromotionTests.test_existing_join_not_promoted
func TestExistingJoinNotPromoted(t *testing.T) {
	djangotest.EachDB(t, models(), func(t *testing.T, db *orm.DB) {
		sqlOf := func(qs *orm.QuerySet[Charlie]) string {
			return selectSQL(t, db, func() { all(t, qs) })
		}
		// No promotion for existing joins
		qs := orm.Query[Charlie](db).Filter("alfa__name__isnull", false).Annotate(orm.Count("alfa__name"))
		if sql := sqlOf(qs); !strings.Contains(sql, " INNER JOIN ") {
			t.Errorf("no INNER JOIN in %s", sql)
		}
		// Also, the existing join is unpromoted when doing filtering for
		// already promoted join.
		qs = orm.Query[Charlie](db).Annotate(orm.Count("alfa__name")).Filter("alfa__name__isnull", false)
		if sql := sqlOf(qs); !strings.Contains(sql, " INNER JOIN ") {
			t.Errorf("no INNER JOIN in %s", sql)
		}
		// But, as the join is nullable first use by annotate will be LOUTER
		qs = orm.Query[Charlie](db).Annotate(orm.Count("alfa__name"))
		if sql := sqlOf(qs); !strings.Contains(sql, " LEFT OUTER JOIN ") {
			t.Errorf("no LEFT OUTER JOIN in %s", sql)
		}
	})
}

// Ported from Django: tests/aggregation_regress/tests.py::JoinPromotionTests.test_non_nullable_fk_not_promoted
func TestNonNullableFKNotPromoted(t *testing.T) {
	djangotest.EachDB(t, models(), func(t *testing.T, db *orm.DB) {
		qs := orm.Query[Book](db).Annotate(orm.Count("contact__name"))
		if sql := selectSQL(t, db, func() { all(t, qs) }); !strings.Contains(sql, " INNER JOIN ") {
			t.Errorf("no INNER JOIN in %s", sql)
		}
	})
}

// Ported from Django: tests/aggregation_regress/tests.py::SelfReferentialFKTests.test_ticket_24748
func TestTicket24748(t *testing.T) {
	djangotest.EachDB(t, models(), func(t *testing.T, db *orm.DB) {
		t1 := create(t, db, &SelfRefFK{Name: "t1"})
		create(t, db, &SelfRefFK{Name: "t2", Parent: fk[SelfRefFK](t1.ID)})
		create(t, db, &SelfRefFK{Name: "t3", Parent: fk[SelfRefFK](t1.ID)})
		qs := orm.Query[SelfRefFK](db).Annotate("num_children", orm.Count("children")).OrderBy("name")
		assertRows(t, named(t, qs, func(x SelfRefFK) string { return x.Name }, "num_children"), [][]any{
			{"t1", 2}, {"t2", 0}, {"t3", 0},
		})
	})
}
