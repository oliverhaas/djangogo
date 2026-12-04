package foreignobject_test

import (
	"context"
	"errors"
	"fmt"
	"strings"
	"testing"
	"time"

	"github.com/oliverhaas/djangogo/djangotest"
	"github.com/oliverhaas/djangogo/orm"
)

// mustCreate saves obj as a new row and fails the test on an error.
func mustCreate[T any](t *testing.T, db *orm.DB, obj *T) *T {
	t.Helper()
	if err := orm.Query[T](db).Create(context.Background(), obj); err != nil {
		t.Fatalf("create %T: %v", obj, err)
	}
	return obj
}

// fkOf returns a foreign key that holds obj, a saved row.
func fkOf[T any](obj *T) orm.FK[T] {
	var f orm.FK[T]
	f.SetObject(obj, nil)
	return f
}

// fkTo returns a foreign key that holds the key pk and no object, Django's
// <field>_id=pk.
func fkTo[T any](pk int64) orm.FK[T] {
	var f orm.FK[T]
	f.SetPK(pk)
	return f
}

// assertCount checks that qs counts want rows.
func assertCount[T any](t *testing.T, qs *orm.QuerySet[T], want int64) {
	t.Helper()
	got, err := qs.Count(context.Background())
	if err != nil {
		t.Fatalf("Count: %v", err)
	}
	djangotest.AssertEqual(t, got, want)
}

// assertFieldError checks that err is a FieldError with Django's message
// want. Go messages start in lower case and Django's do not.
func assertFieldError(t *testing.T, err error, want string) {
	t.Helper()
	want = strings.ToLower(want[:1]) + want[1:]
	if !errors.Is(err, orm.ErrFieldError) || !strings.Contains(err.Error(), want) {
		t.Errorf("error = %v, want a FieldError containing %q", err, want)
	}
}

// TODO-PORT: tests/foreign_object/tests.py::MultiColumnFKTests.test_foreign_key_raises_informative_does_not_exist: FK.Fetch of an unset key reports "Article matching query does not exist."; Django's "ArticleTranslation has no article" comes from the descriptor of the field, which knows its owner model and name. FK.Fetch is a method of the FK value alone, and on ArticleTranslation{}, which the code built and never saved, nothing links the FK to its owner: the ORM records such data on an FK only when it loads or saves the row, as with the key field of to_field. The message needs an owner-aware forward accessor (owner, field name), which Go does not have.

// Ported from Django: tests/foreign_object/tests.py::MultiColumnFKTests.test_foreign_key_related_query_name
func TestForeignKeyRelatedQueryName(t *testing.T) {
	djangotest.EachDB(t, models(), func(t *testing.T, db *orm.DB) {
		ctx := context.Background()
		a1 := mustCreate(t, db, &Article{PubDate: orm.DateFromTime(time.Now())})
		mustCreate(t, db, &ArticleTag{Article: fkOf(a1), Name: "foo"})
		assertCount(t, orm.Query[Article](db).Filter("tag__name", "foo"), 1)
		assertCount(t, orm.Query[Article](db).Filter("tag__name", "bar"), 0)
		// Go: the choices leave out active_translation and
		// active_translation_q, the ForeignObject fields that Article does
		// not have in Go.
		msg := "Cannot resolve keyword 'tags' into field. Choices are: " +
			"articletranslation, id, idea_things, newsarticle, pub_date, tag"
		_, err := orm.Query[Article](db).Filter("tags__name", "foo").All(ctx)
		assertFieldError(t, err, msg)
	})
}

// Ported from Django: tests/foreign_object/tests.py::MultiColumnFKTests.test_many_to_many_related_query_name
func TestManyToManyRelatedQueryName(t *testing.T) {
	djangotest.EachDB(t, models(), func(t *testing.T, db *orm.DB) {
		ctx := context.Background()
		a1 := mustCreate(t, db, &Article{PubDate: orm.DateFromTime(time.Now())})
		i1 := mustCreate(t, db, &ArticleIdea{Name: "idea1"})
		if err := orm.Many[ArticleIdea](db, a1, "ideas").Add(ctx, i1); err != nil {
			t.Fatal(err)
		}
		assertCount(t, orm.Query[Article](db).Filter("idea_things__name", "idea1"), 1)
		assertCount(t, orm.Query[Article](db).Filter("idea_things__name", "idea2"), 0)
		// Go: the choices leave out the ForeignObject fields, as in
		// TestForeignKeyRelatedQueryName.
		msg := "Cannot resolve keyword 'ideas' into field. Choices are: " +
			"articletranslation, id, idea_things, newsarticle, pub_date, tag"
		_, err := orm.Query[Article](db).Filter("ideas__name", "idea1").All(ctx)
		assertFieldError(t, err, msg)
	})
}

// Ported from Django: tests/foreign_object/tests.py::MultiColumnFKTests.test_batch_create_foreign_object
func TestBatchCreateForeignObject(t *testing.T) {
	djangotest.EachDB(t, models(), func(t *testing.T, db *orm.DB) {
		usa := mustCreate(t, db, &Country{Name: "United States of America"})
		objs := make([]*Person, 0, 5)
		for i := range 5 {
			objs = append(objs, &Person{Name: fmt.Sprintf("abcd_%d", i), PersonCountry: fkOf(usa)})
		}
		if err := orm.Query[Person](db).BulkCreate(context.Background(), objs, orm.BatchSize(10)); err != nil {
			t.Fatal(err)
		}
	})
}

// Ported from Django: tests/foreign_object/tests.py::ForeignObjectModelValidationTests.test_validate_constraints_with_foreign_object
func TestValidateConstraintsWithForeignObject(t *testing.T) {
	djangotest.EachDB(t, models(), func(t *testing.T, db *orm.DB) {
		customerTab := &CustomerTab{Customer: fkTo[Customer](1500)}
		err := orm.ValidateConstraints(context.Background(), db, customerTab)
		var ve *orm.ValidationError
		if !errors.As(err, &ve) || !strings.Contains(ve.Error(), "customer_id_limit") {
			t.Errorf("ValidateConstraints = %v, want a ValidationError containing %q", err, "customer_id_limit")
		}
	})
}

// Ported from Django: tests/foreign_object/tests.py::ForeignObjectModelValidationTests.test_validate_constraints_success_case_single_query
func TestValidateConstraintsSuccessCaseSingleQuery(t *testing.T) {
	djangotest.EachDB(t, models(), func(t *testing.T, db *orm.DB) {
		customerTab := &CustomerTab{Customer: fkTo[Customer](500)}
		qc := djangotest.CaptureQueries(db)
		err := orm.ValidateConstraints(context.Background(), db, customerTab)
		qc.Stop()
		if err != nil {
			t.Fatal(err)
		}
		var selectQueries []string
		for _, q := range qc.Queries() {
			if strings.Contains(strings.ToLower(q.SQL), "select") {
				selectQueries = append(selectQueries, q.SQL)
			}
		}
		djangotest.AssertEqual(t, len(selectQueries), 1)
	})
}

// Ported from Django: tests/foreign_object/tests.py::ForeignObjectModelValidationTests.test_validate_constraints_excluding_foreign_object
func TestValidateConstraintsExcludingForeignObject(t *testing.T) {
	djangotest.EachDB(t, models(), func(t *testing.T, db *orm.DB) {
		customerTab := &CustomerTab{Customer: fkTo[Customer](150)}
		err := orm.ValidateConstraints(context.Background(), db, customerTab, orm.WithExclude("customer"))
		if err != nil {
			t.Fatal(err)
		}
	})
}

// Ported from Django: tests/foreign_object/tests.py::ForeignObjectModelValidationTests.test_validate_constraints_excluding_foreign_object_member
func TestValidateConstraintsExcludingForeignObjectMember(t *testing.T) {
	djangotest.EachDB(t, models(), func(t *testing.T, db *orm.DB) {
		customerTab := &CustomerTab{Customer: fkTo[Customer](150)}
		err := orm.ValidateConstraints(context.Background(), db, customerTab, orm.WithExclude("customer_id"))
		if err != nil {
			t.Fatal(err)
		}
	})
}

// The tests below use relations over two columns: Membership and Friendship
// join Person and Group on the country and the id together, and Contact
// joins Customer on the company and the customer id. Django keeps
// ForeignObject out of its public API, and Go has only single-column
// relations.
//
// No Go counterpart: tests/foreign_object/test_agnostic_order_trimjoin.py::TestLookupQuery.test_deep_mixed_forward: multi-column relations (ForeignObject) are out of scope like composite primary keys
// No Go counterpart: tests/foreign_object/test_agnostic_order_trimjoin.py::TestLookupQuery.test_deep_mixed_backward: multi-column relations (ForeignObject) are out of scope like composite primary keys
// No Go counterpart: tests/foreign_object/tests.py::MultiColumnFKTests.test_get_succeeds_on_multicolumn_match: multi-column relations (ForeignObject) are out of scope like composite primary keys
// No Go counterpart: tests/foreign_object/tests.py::MultiColumnFKTests.test_get_fails_on_multicolumn_mismatch: multi-column relations (ForeignObject) are out of scope like composite primary keys
// No Go counterpart: tests/foreign_object/tests.py::MultiColumnFKTests.test_reverse_query_returns_correct_result: multi-column relations (ForeignObject) are out of scope like composite primary keys
// No Go counterpart: tests/foreign_object/tests.py::MultiColumnFKTests.test_query_filters_correctly: multi-column relations (ForeignObject) are out of scope like composite primary keys
// No Go counterpart: tests/foreign_object/tests.py::MultiColumnFKTests.test_reverse_query_filters_correctly: multi-column relations (ForeignObject) are out of scope like composite primary keys
// No Go counterpart: tests/foreign_object/tests.py::MultiColumnFKTests.test_forward_in_lookup_filters_correctly: multi-column relations (ForeignObject) are out of scope like composite primary keys
// No Go counterpart: tests/foreign_object/tests.py::MultiColumnFKTests.test_double_nested_query: multi-column relations (ForeignObject) are out of scope like composite primary keys
// No Go counterpart: tests/foreign_object/tests.py::MultiColumnFKTests.test_query_does_not_mutate: multi-column relations (ForeignObject) are out of scope like composite primary keys
// No Go counterpart: tests/foreign_object/tests.py::MultiColumnFKTests.test_select_related_foreignkey_forward_works: multi-column relations (ForeignObject) are out of scope like composite primary keys
// No Go counterpart: tests/foreign_object/tests.py::MultiColumnFKTests.test_prefetch_foreignobject_forward: multi-column relations (ForeignObject) are out of scope like composite primary keys
// No Go counterpart: tests/foreign_object/tests.py::MultiColumnFKTests.test_prefetch_foreignobject_hidden_forward: multi-column relations (ForeignObject) are out of scope like composite primary keys
// No Go counterpart: tests/foreign_object/tests.py::MultiColumnFKTests.test_prefetch_foreignobject_null_hidden_forward_skipped: multi-column relations (ForeignObject) are out of scope like composite primary keys
// No Go counterpart: tests/foreign_object/tests.py::MultiColumnFKTests.test_prefetch_foreignobject_reverse: multi-column relations (ForeignObject) are out of scope like composite primary keys
// No Go counterpart: tests/foreign_object/tests.py::MultiColumnFKTests.test_m2m_through_forward_returns_valid_members: multi-column relations (ForeignObject) are out of scope like composite primary keys
// No Go counterpart: tests/foreign_object/tests.py::MultiColumnFKTests.test_m2m_through_reverse_returns_valid_members: multi-column relations (ForeignObject) are out of scope like composite primary keys
// No Go counterpart: tests/foreign_object/tests.py::MultiColumnFKTests.test_m2m_through_forward_ignores_invalid_members: multi-column relations (ForeignObject) are out of scope like composite primary keys
// No Go counterpart: tests/foreign_object/tests.py::MultiColumnFKTests.test_m2m_through_reverse_ignores_invalid_members: multi-column relations (ForeignObject) are out of scope like composite primary keys
// No Go counterpart: tests/foreign_object/tests.py::MultiColumnFKTests.test_m2m_through_on_self_works: multi-column relations (ForeignObject) are out of scope like composite primary keys
// No Go counterpart: tests/foreign_object/tests.py::MultiColumnFKTests.test_m2m_through_on_self_ignores_mismatch_columns: multi-column relations (ForeignObject) are out of scope like composite primary keys
// No Go counterpart: tests/foreign_object/tests.py::MultiColumnFKTests.test_prefetch_related_m2m_forward_works: multi-column relations (ForeignObject) are out of scope like composite primary keys
// No Go counterpart: tests/foreign_object/tests.py::MultiColumnFKTests.test_prefetch_related_m2m_reverse_works: multi-column relations (ForeignObject) are out of scope like composite primary keys
// No Go counterpart: tests/foreign_object/tests.py::MultiColumnFKTests.test_refresh_foreign_object: multi-column relations (ForeignObject) are out of scope like composite primary keys
// No Go counterpart: tests/foreign_object/tests.py::MultiColumnFKTests.test_isnull_lookup: multi-column relations (ForeignObject) are out of scope like composite primary keys
// No Go counterpart: tests/foreign_object/tests.py::TestModelCheckTests.test_check_composite_foreign_object: multi-column relations (ForeignObject) are out of scope like composite primary keys
// No Go counterpart: tests/foreign_object/tests.py::TestModelCheckTests.test_check_subset_composite_foreign_object: multi-column relations (ForeignObject) are out of scope like composite primary keys

// Django's tuple lookups compare several columns at once, the lookups that
// multi-column relations and composite primary keys build on.
//
// No Go counterpart: tests/foreign_object/test_tuple_lookups.py::TupleLookupsTests.test_exact: tuple lookups serve composite keys, which are out of scope
// No Go counterpart: tests/foreign_object/test_tuple_lookups.py::TupleLookupsTests.test_exact_subquery: tuple lookups serve composite keys, which are out of scope
// No Go counterpart: tests/foreign_object/test_tuple_lookups.py::TupleLookupsTests.test_in: tuple lookups serve composite keys, which are out of scope
// No Go counterpart: tests/foreign_object/test_tuple_lookups.py::TupleLookupsTests.test_in_subquery: tuple lookups serve composite keys, which are out of scope
// No Go counterpart: tests/foreign_object/test_tuple_lookups.py::TupleLookupsTests.test_tuple_in_subquery_must_be_query: tuple lookups serve composite keys, which are out of scope
// No Go counterpart: tests/foreign_object/test_tuple_lookups.py::TupleLookupsTests.test_tuple_in_subquery_must_have_2_fields: tuple lookups serve composite keys, which are out of scope
// No Go counterpart: tests/foreign_object/test_tuple_lookups.py::TupleLookupsTests.test_tuple_in_subquery: tuple lookups serve composite keys, which are out of scope
// No Go counterpart: tests/foreign_object/test_tuple_lookups.py::TupleLookupsTests.test_tuple_in_rhs_must_be_collection_of_tuples_or_lists: tuple lookups serve composite keys, which are out of scope
// No Go counterpart: tests/foreign_object/test_tuple_lookups.py::TupleLookupsTests.test_tuple_in_rhs_must_have_2_elements_each: tuple lookups serve composite keys, which are out of scope
// No Go counterpart: tests/foreign_object/test_tuple_lookups.py::TupleLookupsTests.test_lt: tuple lookups serve composite keys, which are out of scope
// No Go counterpart: tests/foreign_object/test_tuple_lookups.py::TupleLookupsTests.test_lt_subquery: tuple lookups serve composite keys, which are out of scope
// No Go counterpart: tests/foreign_object/test_tuple_lookups.py::TupleLookupsTests.test_lte: tuple lookups serve composite keys, which are out of scope
// No Go counterpart: tests/foreign_object/test_tuple_lookups.py::TupleLookupsTests.test_lte_subquery: tuple lookups serve composite keys, which are out of scope
// No Go counterpart: tests/foreign_object/test_tuple_lookups.py::TupleLookupsTests.test_gt: tuple lookups serve composite keys, which are out of scope
// No Go counterpart: tests/foreign_object/test_tuple_lookups.py::TupleLookupsTests.test_gt_subquery: tuple lookups serve composite keys, which are out of scope
// No Go counterpart: tests/foreign_object/test_tuple_lookups.py::TupleLookupsTests.test_gte: tuple lookups serve composite keys, which are out of scope
// No Go counterpart: tests/foreign_object/test_tuple_lookups.py::TupleLookupsTests.test_gte_subquery: tuple lookups serve composite keys, which are out of scope
// No Go counterpart: tests/foreign_object/test_tuple_lookups.py::TupleLookupsTests.test_isnull: tuple lookups serve composite keys, which are out of scope
// No Go counterpart: tests/foreign_object/test_tuple_lookups.py::TupleLookupsTests.test_isnull_subquery: tuple lookups serve composite keys, which are out of scope
// No Go counterpart: tests/foreign_object/test_tuple_lookups.py::TupleLookupsTests.test_lookup_errors: tuple lookups serve composite keys, which are out of scope
// No Go counterpart: tests/foreign_object/test_tuple_lookups.py::TupleLookupsTests.test_tuple_lookup_names: tuple lookups serve composite keys, which are out of scope
// No Go counterpart: tests/foreign_object/test_tuple_lookups.py::TupleLookupsTests.test_tuple_lookup_rhs_must_be_tuple_or_list: tuple lookups serve composite keys, which are out of scope
// No Go counterpart: tests/foreign_object/test_tuple_lookups.py::TupleLookupsTests.test_tuple_lookup_rhs_must_have_2_elements: tuple lookups serve composite keys, which are out of scope

// These tests use ForeignObject subclasses that add their own join
// conditions: SlugPage joins on a slug prefix with no joining columns, and
// Article joins its translation in the active language. Go has no custom
// relation classes and no translations. The form test checks that these
// non-concrete fields get no form field.
//
// No Go counterpart: tests/foreign_object/test_empty_join.py::RestrictedConditionsTests.test_restrictions_with_no_joining_columns: custom relation classes (ForeignObject subclasses)
// No Go counterpart: tests/foreign_object/test_empty_join.py::RestrictedConditionsTests.test_empty_join_conditions: custom relation classes (ForeignObject subclasses)
// No Go counterpart: tests/foreign_object/test_forms.py::FormsTests.test_foreign_object_form: non-concrete ForeignObject fields
// No Go counterpart: tests/foreign_object/tests.py::MultiColumnFKTests.test_translations: custom relation classes and i18n
// No Go counterpart: tests/foreign_object/tests.py::MultiColumnFKTests.test_inheritance: custom relation classes and i18n
// No Go counterpart: tests/foreign_object/tests.py::TestExtraJoinFilterQ.test_extra_join_filter_q: custom relation classes and i18n

// Django caches the join paths of a relation in its __dict__ and drops them
// on copy, deepcopy and pickle. Go has no such cache on a field, and no copy
// protocol or pickling.
//
// No Go counterpart: tests/foreign_object/tests.py::TestCachedPathInfo.test_equality: Python cached_property on ForeignObject
// No Go counterpart: tests/foreign_object/tests.py::TestCachedPathInfo.test_copy_removes_direct_cached_values: Python copy
// No Go counterpart: tests/foreign_object/tests.py::TestCachedPathInfo.test_deepcopy_removes_cached_values: Python deepcopy
// No Go counterpart: tests/foreign_object/tests.py::TestCachedPathInfo.test_pickling_foreignobjectrel: pickling
// No Go counterpart: tests/foreign_object/tests.py::TestCachedPathInfo.test_pickling_foreignobject: pickling
