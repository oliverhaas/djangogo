package orm_test

import (
	"context"
	"encoding/json"
	"testing"
	"time"

	"github.com/oliverhaas/djangogo/djangotest"
	"github.com/oliverhaas/djangogo/orm"
)

// The tests in this file port the ValueTests and the remaining tests of
// Django's tests/expressions/tests.py.

// expRemoteEmployee is RemoteEmployee of Django's tests/expressions/models.py,
// a child of expEmployee under multi-table inheritance.
type expRemoteEmployee struct {
	expEmployee
	AdjustedSalary int64
}

// expJSONFieldModel is JSONFieldModel of Django's tests/expressions/models.py.
type expJSONFieldModel struct {
	ID   int64
	Data json.RawMessage `orm:"null"`
}

// Ported from Django: tests/expressions/tests.py::ValueTests.test_update_TimeField_using_Value
//
// Go: Django's Value(v, output_field=TimeField()) is
// ExpressionWrapper(Value(v), Field{Kind: KindTime}).
func TestValueUpdateTimeFieldUsingValue(t *testing.T) {
	djangotest.EachDB(t, expModels(), func(t *testing.T, db *orm.DB) {
		create(t, db, &expTime{})
		one := orm.NewTime(1, 0, 0, 0)
		if _, err := orm.Query[expTime](db).Update(context.Background(), "time",
			orm.ExpressionWrapper(orm.Value(one), orm.Field{Kind: orm.KindTime})); err != nil {
			t.Fatalf("Update: %v", err)
		}
		got := mustGet(t, orm.Query[expTime](db))
		djangotest.AssertEqual(t, got.Time, &one)
	})
}

// Ported from Django: tests/expressions/tests.py::ValueTests.test_update_UUIDField_using_Value
//
// Go: Django's Value(v, output_field=UUIDField()) is
// ExpressionWrapper(Value(v), Field{Kind: KindUUID}).
func TestValueUpdateUUIDFieldUsingValue(t *testing.T) {
	models := []any{djangotest.App("expressions", &expUUIDPK{}, &expUUID{})}
	djangotest.EachDB(t, models, func(t *testing.T, db *orm.DB) {
		create(t, db, &expUUID{})
		u := orm.MustUUID("12345678901234567890123456789012")
		if _, err := orm.Query[expUUID](db).Update(context.Background(), "uuid",
			orm.ExpressionWrapper(orm.Value(u), orm.Field{Kind: orm.KindUUID})); err != nil {
			t.Fatalf("Update: %v", err)
		}
		got := mustGet(t, orm.Query[expUUID](db))
		djangotest.AssertEqual(t, got.UUID, &u)
	})
}

// Ported from Django: tests/expressions/tests.py::ValueTests.test_output_field_decimalfield
func TestValueOutputFieldDecimalField(t *testing.T) {
	djangotest.EachDB(t, expModels(), func(t *testing.T, db *orm.DB) {
		create(t, db, &expTime{})
		row, err := orm.Query[expTime](db).
			Annotate("one", orm.ExpressionWrapper(orm.Value(1), orm.Field{Kind: orm.KindDecimal})).
			Values("one").First(context.Background())
		if err != nil {
			t.Fatalf("First: %v", err)
		}
		djangotest.AssertEqual[any](t, row["one"], orm.MustDecimal("1"))
	})
}

// Ported from Django: tests/expressions/tests.py::ValueTests.test_resolve_output_field
//
// Go: Value has no output_field to inspect. The kind follows the Go type of
// the value, and the value reads back with that type.
func TestValueResolveOutputField(t *testing.T) {
	values := []any{
		"str",
		true,
		int64(42),
		3.14,
		orm.NewDate(2019, time.May, 15),
		time.Date(2019, time.May, 15, 0, 0, 0, 0, time.UTC),
		orm.NewTime(3, 16, 0, 0),
		24 * time.Hour,
		orm.MustDecimal("3.14"),
		[]byte{},
		orm.MustUUID("12345678901234567890123456789012"),
	}
	djangotest.EachDB(t, expModels(), func(t *testing.T, db *orm.DB) {
		create(t, db, &expTime{})
		for _, value := range values {
			row, err := orm.Query[expTime](db).Annotate("v", orm.Value(value)).Values("v").First(context.Background())
			if err != nil {
				t.Fatalf("Value(%T): %v", value, err)
			}
			djangotest.AssertEqual[any](t, row["v"], value)
		}
	})
}

// No Go counterpart: tests/expressions/tests.py::ValueTests.test_deconstruct
// No Go counterpart: tests/expressions/tests.py::ValueTests.test_deconstruct_output_field
// No Go counterpart: tests/expressions/tests.py::ValueTests.test_repr
// No Go counterpart: tests/expressions/tests.py::ValueTests.test_equal
// No Go counterpart: tests/expressions/tests.py::ValueTests.test_hash
// No Go counterpart: tests/expressions/tests.py::ValueTests.test_equal_output_field
// No Go counterpart: tests/expressions/tests.py::ValueTests.test_compile_unresolved
// No Go counterpart: tests/expressions/tests.py::ValueTests.test_output_field_or_none_property_not_cached
// No Go counterpart: tests/expressions/tests.py::ValueTests.test_output_field_does_not_create_broken_validators
// No Go counterpart: tests/expressions/tests.py::ValueTests.test_output_field_is_none_error
// No Go counterpart: tests/expressions/tests.py::ValueTests.test_resolve_output_field_failure
//
// Go: an expression has no deconstruct(), repr(), equality, hash, as_sql()
// or output_field. An annotation of NULL reads back as nil, and Value binds
// a Go value the driver cannot bind with the error of the driver.

// Ported from Django: tests/expressions/tests.py::ExpressionsNumericTests.test_filter_decimal_expression
func TestExpressionsNumericFilterDecimalExpression(t *testing.T) {
	djangotest.EachDB(t, expModels(), func(t *testing.T, db *orm.DB) {
		one := orm.MustDecimal("1")
		float := 1.0
		obj := create(t, db, &expNumber{Integer: 0, Float: &float, DecimalValue: &one})
		qs := orm.Query[expNumber](db).
			Annotate("x", orm.ExpressionWrapper(orm.Value(1), orm.Field{Kind: orm.KindDecimal})).
			Filter(orm.Q("x", 1).And(orm.Q("integer", 0)).And(orm.Q("x", orm.MustDecimal("1"))))
		djangotest.AssertEqual(t, expNumberIDs(t, qs), []int64{obj.ID})
	})
}

// No Go counterpart: tests/expressions/tests.py::ExpressionsNumericTests.test_decimal_expression
// assigns F("decimal_value") - Decimal("0.4") to a model attribute, which a
// field of a Go struct cannot hold. Update writes an expression.

// Ported from Django: tests/expressions/tests.py::BasicExpressionsTests.test_update_jsonfield_case_when_key_is_null
func TestExpressionsUpdateJSONFieldCaseWhenKeyIsNull(t *testing.T) {
	models := []any{djangotest.App("expressions", &expJSONFieldModel{})}
	djangotest.EachDB(t, models, func(t *testing.T, db *orm.DB) {
		ctx := context.Background()
		obj := create(t, db, &expJSONFieldModel{Data: json.RawMessage(`{"key": null}`)})
		updated, err := orm.Query[expJSONFieldModel](db).Update(ctx, "data", orm.Case(orm.When{
			Cond: orm.Q("data__key", orm.ExpressionWrapper(orm.Value(nil), orm.Field{Kind: orm.KindJSON})),
			Then: orm.ExpressionWrapper(orm.Value(map[string]any{"key": "something"}), orm.Field{Kind: orm.KindJSON}),
		}))
		if err != nil {
			t.Fatalf("Update: %v", err)
		}
		djangotest.AssertEqual(t, updated, int64(1))
		got := mustGet(t, orm.Query[expJSONFieldModel](db), "pk", obj.ID)
		var data map[string]any
		if err := json.Unmarshal(got.Data, &data); err != nil {
			t.Fatalf("Unmarshal(%s): %v", got.Data, err)
		}
		djangotest.AssertEqual(t, data, map[string]any{"key": "something"})
	})
}

// Ported from Django: tests/expressions/tests.py::BasicExpressionsTests.test_update_inherited_field_value
func TestExpressionsUpdateInheritedFieldValue(t *testing.T) {
	models := []any{djangotest.App("expressions", &expEmployee{}, &expRemoteEmployee{})}
	djangotest.EachDB(t, models, func(t *testing.T, db *orm.DB) {
		_, err := orm.Query[expRemoteEmployee](db).Update(context.Background(), "adjusted_salary", orm.F("salary").Mul(5))
		assertErrorContains(t, err, "Joined field references are not permitted in this query")
	})
}

// Ported from Django: tests/expressions/tests.py::IterableLookupInnerExpressionsTests.test_relabeled_clone_rhs
func TestIterableLookupRelabeledCloneRHS(t *testing.T) {
	djangotest.EachDB(t, expModels(), func(t *testing.T, db *orm.DB) {
		if err := orm.Query[expNumber](db).BulkCreate(context.Background(),
			[]*expNumber{{Integer: 1}, {Integer: 2}}); err != nil {
			t.Fatalf("BulkCreate: %v", err)
		}
		inner := orm.Query[expNumber](db).Exclude("pk", orm.OuterRef("pk")).
			Filter("integer__range", []any{orm.F("integer"), orm.F("integer")})
		djangotest.AssertEqual(t, mustExists(t, orm.Query[expNumber](db).Filter(orm.Exists(inner))), true)
	})
}

// No Go counterpart: tests/expressions/tests.py::IterableLookupInnerExpressionsTests.test_range_lookup_namedtuple
// passes a namedtuple as the bounds of __range; Go passes a slice or an
// array.

// No Go counterpart: tests/expressions/tests.py::BasicExpressionsTests.test_subquery_eq
// No Go counterpart: tests/expressions/tests.py::BasicExpressionsTests.test_pickle_expression
// No Go counterpart: tests/expressions/tests.py::BasicExpressionsTests.test_subquery_filter_by_lazy
//
// Go: an expression has no equality and is not pickled, and there is no
// SimpleLazyObject.

// No Go counterpart: tests/expressions/tests.py::FTests.test_deepcopy
// No Go counterpart: tests/expressions/tests.py::FTests.test_deconstruct
// No Go counterpart: tests/expressions/tests.py::FTests.test_equal
// No Go counterpart: tests/expressions/tests.py::FTests.test_hash
// No Go counterpart: tests/expressions/tests.py::FTests.test_not_equal_Value
// No Go counterpart: tests/expressions/tests.py::FTests.test_contains
// No Go counterpart: tests/expressions/tests.py::FTests.test_replace_expressions_transform
// No Go counterpart: tests/expressions/tests.py::SimpleExpressionTests.test_equal
// No Go counterpart: tests/expressions/tests.py::SimpleExpressionTests.test_hash
// No Go counterpart: tests/expressions/tests.py::SimpleExpressionTests.test_get_expression_for_validation_only_one_source_expression
// No Go counterpart: tests/expressions/tests.py::SimpleExpressionTests.test_replace_expressions_falsey
// No Go counterpart: tests/expressions/tests.py::SimpleExpressionTests.test_expression_signature_uses_deferred_annotations
// No Go counterpart: tests/expressions/tests.py::OrderByTests.test_equal
// No Go counterpart: tests/expressions/tests.py::OrderByTests.test_hash
// No Go counterpart: tests/expressions/tests.py::ReprTests.test_expressions
// No Go counterpart: tests/expressions/tests.py::ReprTests.test_functions
// No Go counterpart: tests/expressions/tests.py::ReprTests.test_aggregates
// No Go counterpart: tests/expressions/tests.py::ReprTests.test_distinct_aggregates
// No Go counterpart: tests/expressions/tests.py::ReprTests.test_filtered_aggregates
//
// Go: an expression is a value of the struct Expr, without copy, equality,
// hash, repr(), deconstruct() or replace_expressions() of its own.

// No Go counterpart: tests/expressions/tests.py::CombinableTests.test_negation
// No Go counterpart: tests/expressions/tests.py::CombinableTests.test_and
// No Go counterpart: tests/expressions/tests.py::CombinableTests.test_or
// No Go counterpart: tests/expressions/tests.py::CombinableTests.test_xor
// No Go counterpart: tests/expressions/tests.py::CombinableTests.test_reversed_and
// No Go counterpart: tests/expressions/tests.py::CombinableTests.test_reversed_or
// No Go counterpart: tests/expressions/tests.py::CombinableTests.test_reversed_xor
//
// Go has no operators on Expr: Mul(-1) negates, the methods BitAnd, BitOr
// and BitXor name the bitwise operations, and And, Or and Xor combine
// conditions.

// No Go counterpart: tests/expressions/tests.py::ExistsTests.test_annotate_by_empty_custom_exists
// subclasses Exists with another template. A Go expression has no template
// to override.

// No Go counterpart: tests/expressions/tests.py::ExpressionWrapperTests.test_empty_group_by
// No Go counterpart: tests/expressions/tests.py::ExpressionWrapperTests.test_non_empty_group_by
//
// Go: get_group_by_cols() is internal to the compiler.

// expNumberIDs runs a Number queryset and returns the primary keys.
func expNumberIDs(t *testing.T, qs *orm.QuerySet[expNumber]) []int64 {
	t.Helper()
	rows := mustAll(t, qs)
	ids := make([]int64, len(rows))
	for i, row := range rows {
		ids[i] = row.ID
	}
	return ids
}

// Ported from Django: tests/expressions/tests.py::CombinedExpressionTests.test_mixed_char_date_with_annotate
func TestCombinedExpressionMixedCharDateWithAnnotate(t *testing.T) {
	djangotest.EachDB(t, expModels(), func(t *testing.T, db *orm.DB) {
		qs := orm.Query[expExperiment](db).Annotate("nonsense", orm.F("name").Add(orm.F("assigned")))
		_, err := qs.All(context.Background())
		assertFieldError(t, err, "Cannot infer type of '+' expression involving these types: CharField, DateField. You must set output_field.")
	})
}
