package orm_test

import (
	"context"
	"errors"
	"strings"
	"testing"

	"github.com/oliverhaas/djangogo/djangotest"
	"github.com/oliverhaas/djangogo/orm"
)

// Django's QTests compare Q objects with == and read the arguments of their
// deconstruct. A Cond is not comparable in Go. The source that the migration
// writer writes for it (orm.ConstraintSource) stands in for both: two
// conditions are the same when their sources are.

// condSource returns the Go source that builds c.
func condSource(t *testing.T, c orm.Cond) string {
	t.Helper()
	src, err := orm.ConstraintSource(orm.CheckConstraint{Name: "q", Condition: c}, sourceLiteral)
	if err != nil {
		t.Fatalf("ConstraintSource: %v", err)
	}
	src = strings.TrimPrefix(src, `orm.CheckConstraint{Name: "q", Condition: `)
	return strings.TrimSuffix(src, "}")
}

// assertSameCond checks that got is the same condition as want.
func assertSameCond(t *testing.T, got, want orm.Cond) {
	t.Helper()
	djangotest.AssertEqual(t, condSource(t, got), condSource(t, want))
}

// Ported from Django: tests/queries/test_q.py::QTests.test_combine_and_empty
func TestQCombineAndEmpty(t *testing.T) {
	for _, q := range []orm.Cond{orm.Q("x", 1), orm.Q("x__in", []int{})} {
		assertSameCond(t, q.And(orm.Q()), q)
		assertSameCond(t, orm.Q().And(q), q)
	}
}

// Ported from Django: tests/queries/test_q.py::QTests.test_combine_and_both_empty
func TestQCombineAndBothEmpty(t *testing.T) {
	assertSameCond(t, orm.Q().And(orm.Q()), orm.Q())
}

// Ported from Django: tests/queries/test_q.py::QTests.test_combine_or_empty
func TestQCombineOrEmpty(t *testing.T) {
	for _, q := range []orm.Cond{orm.Q("x", 1), orm.Q("x__in", []int{})} {
		assertSameCond(t, q.Or(orm.Q()), q)
		assertSameCond(t, orm.Q().Or(q), q)
	}
}

// Ported from Django: tests/queries/test_q.py::QTests.test_combine_xor_empty
func TestQCombineXorEmpty(t *testing.T) {
	for _, q := range []orm.Cond{orm.Q("x", 1), orm.Q("x__in", []int{})} {
		assertSameCond(t, q.Xor(orm.Q()), q)
		assertSameCond(t, orm.Q().Xor(q), q)
	}
}

// Ported from Django: tests/queries/test_q.py::QTests.test_combine_empty_copy
//
// Go: a Cond is a value, which has no identity to compare as assertIsNot
// does.
func TestQCombineEmptyCopy(t *testing.T) {
	base := orm.Q("x", 1)
	tests := []orm.Cond{
		base.Or(orm.Q()),
		orm.Q().Or(base),
		base.And(orm.Q()),
		orm.Q().And(base),
		base.Xor(orm.Q()),
		orm.Q().Xor(base),
	}
	for _, q := range tests {
		assertSameCond(t, q, base)
	}
}

// Ported from Django: tests/queries/test_q.py::QTests.test_combine_or_both_empty
func TestQCombineOrBothEmpty(t *testing.T) {
	assertSameCond(t, orm.Q().Or(orm.Q()), orm.Q())
}

// Ported from Django: tests/queries/test_q.py::QTests.test_combine_xor_both_empty
func TestQCombineXorBothEmpty(t *testing.T) {
	assertSameCond(t, orm.Q().Xor(orm.Q()), orm.Q())
}

// No Go counterpart: tests/queries/test_q.py::QTests.test_combine_not_q_object
// And, Or and Xor take Conds, so the compiler rejects another type.

// No Go counterpart: tests/queries/test_q.py::QTests.test_combine_negated_boolean_expression
// Django's Q() & ~Exists(...) returns the expression itself. And, Or and Xor
// take and return Conds, and a negated Exists goes into one through Q.

// Ported from Django: tests/queries/test_q.py::QTests.test_deconstruct
func TestQDeconstruct(t *testing.T) {
	djangotest.AssertEqual(t, condSource(t, orm.Q("price__gt", orm.F("discounted_price"))),
		`orm.Q("price__gt", orm.F("discounted_price"))`)
}

// Ported from Django: tests/queries/test_q.py::QTests.test_deconstruct_negated
func TestQDeconstructNegated(t *testing.T) {
	djangotest.AssertEqual(t, condSource(t, orm.Q("price__gt", orm.F("discounted_price")).Not()),
		`orm.Not(orm.Q("price__gt", orm.F("discounted_price")))`)
}

// Ported from Django: tests/queries/test_q.py::QTests.test_deconstruct_or
func TestQDeconstructOr(t *testing.T) {
	q1 := orm.Q("price__gt", orm.F("discounted_price"))
	q2 := orm.Q("price", orm.F("discounted_price"))
	djangotest.AssertEqual(t, condSource(t, q1.Or(q2)),
		`orm.Q("price__gt", orm.F("discounted_price")).Or(orm.Q("price", orm.F("discounted_price")))`)
}

// Ported from Django: tests/queries/test_q.py::QTests.test_deconstruct_xor
func TestQDeconstructXor(t *testing.T) {
	q1 := orm.Q("price__gt", orm.F("discounted_price"))
	q2 := orm.Q("price", orm.F("discounted_price"))
	djangotest.AssertEqual(t, condSource(t, q1.Xor(q2)),
		`orm.Q("price__gt", orm.F("discounted_price")).Xor(orm.Q("price", orm.F("discounted_price")))`)
}

// Ported from Django: tests/queries/test_q.py::QTests.test_deconstruct_and
func TestQDeconstructAnd(t *testing.T) {
	q1 := orm.Q("price__gt", orm.F("discounted_price"))
	q2 := orm.Q("price", orm.F("discounted_price"))
	djangotest.AssertEqual(t, condSource(t, q1.And(q2)),
		`orm.Q("price__gt", orm.F("discounted_price"), "price", orm.F("discounted_price"))`)
}

// Ported from Django: tests/queries/test_q.py::QTests.test_deconstruct_multiple_kwargs
//
// Go: Python sorts keyword arguments by name. The arguments of orm.Q have an
// order already, which the source keeps.
func TestQDeconstructMultipleKwargs(t *testing.T) {
	q := orm.Q("price__gt", orm.F("discounted_price"), "price", orm.F("discounted_price"))
	djangotest.AssertEqual(t, condSource(t, q),
		`orm.Q("price__gt", orm.F("discounted_price"), "price", orm.F("discounted_price"))`)
}

// Ported from Django: tests/queries/test_q.py::QTests.test_deconstruct_nested
//
// Go: orm.Q merges a nested condition of one child into its own children,
// so the source has no nesting. It builds the same condition.
func TestQDeconstructNested(t *testing.T) {
	djangotest.AssertEqual(t, condSource(t, orm.Q(orm.Q("price__gt", orm.F("discounted_price")))),
		`orm.Q("price__gt", orm.F("discounted_price"))`)
}

// Ported from Django: tests/queries/test_q.py::QTests.test_deconstruct_boolean_expression
func TestQDeconstructBooleanExpression(t *testing.T) {
	djangotest.AssertEqual(t, condSource(t, orm.Q(orm.RawSQL("1 = 1").Output(orm.KindBool))),
		`orm.Q(orm.RawSQL("1 = 1").Output(orm.KindBool))`)
}

// No Go counterpart: tests/queries/test_q.py::QTests.test_reconstruct,
// tests/queries/test_q.py::QTests.test_reconstruct_negated, tests/queries/test_q.py::QTests.test_reconstruct_or, tests/queries/test_q.py::QTests.test_reconstruct_xor and
// tests/queries/test_q.py::QTests.test_reconstruct_and. They build a Q from its deconstructed arguments at
// run time. Go source is compiled, not evaluated; the deconstruct ports above
// check the source, and TestConstraintSourceRebuildsConditions checks that
// it is the code that builds the same condition.

// Ported from Django: tests/queries/test_q.py::QTests.test_equal
//
// Go: the tuples, lists and dict keys of values are slices, of any element
// type.
func TestQEqual(t *testing.T) {
	assertSameCond(t, orm.Q(), orm.Q())
	assertSameCond(t, orm.Q("pk__in", []any{1, 2}), orm.Q("pk__in", []int{1, 2}))
	assertSameCond(t, orm.Q("pk__in", []int64{1, 2}), orm.Q("pk__in", []int{1, 2}))
	djangotest.AssertNotEqual(t,
		condSource(t, orm.Q("name__iexact", orm.F("other_name"))),
		condSource(t, orm.Q("name", orm.Lower(orm.F("other_name")))))
}

// No Go counterpart: tests/queries/test_q.py::QTests.test_hash
// A Cond is not comparable, so it is no map key; its source is.

// No Go counterpart: tests/queries/test_q.py::QTests.test_flatten
// Q.flatten walks the tree for Django's own code; the ORM walks a Cond
// internally.

// No Go counterpart: tests/queries/test_q.py::QTests.test_create_helper
// Q.create builds a Q of (key, value) children under a connector. orm.Q takes
// the pairs under AND, and Or and Xor combine conditions.

// No Go counterpart: tests/queries/test_q.py::QTests.test_connector_validation
// The connector of a Cond comes from And, Or and Xor only.

// No Go counterpart: tests/queries/test_q.py::QTests.test_referenced_base_fields
// referenced_base_fields serves Model.validate_constraints, which skips a
// constraint on an excluded field. The Go counterpart is internal, and
// TestConstraintsCheckValidate covers the skip.

// No Go counterpart: tests/queries/test_q.py::QTests.test_replace_expressions
// Django's Q.check replaces the F of each field with its value. The ORM
// compiles the condition with the values of the instance in place of the
// columns instead.

// Go: a Cond has no check of its own. CheckConstraint.Validate checks a
// condition against an instance, with the values of its fields in place of
// the columns, as Django's CheckConstraint.validate does with Q.check.

// Ported from Django: tests/queries/test_q.py::QCheckTests.test_basic
func TestQCheckBasic(t *testing.T) {
	djangotest.EachDB(t, consModels(), func(t *testing.T, db *orm.DB) {
		ctx := context.Background()
		c := orm.CheckConstraint{Name: "q", Condition: orm.Q("price__gt", 20)}
		assertValid(t, c.Validate(ctx, db, &consProduct{Price: consPtr(30)}))
		assertViolation(t, c.Validate(ctx, db, &consProduct{Price: consPtr(10)}), "Constraint “q” is violated.")
	})
}

// No Go counterpart: tests/queries/test_q.py::QCheckTests.test_expression
// The values come from the fields of an instance, which hold no expressions.

// Ported from Django: tests/queries/test_q.py::QCheckTests.test_missing_field
func TestQCheckMissingField(t *testing.T) {
	djangotest.EachDB(t, consModels(), func(t *testing.T, db *orm.DB) {
		c := orm.CheckConstraint{Name: "q", Condition: orm.Q("description__startswith", "prefix")}
		err := c.Validate(context.Background(), db, &consProduct{})
		if err == nil || !strings.Contains(err.Error(), "cannot resolve keyword 'description' into field.") {
			t.Fatalf("error = %v, want one about the keyword description", err)
		}
		var ve *orm.ValidationError
		if errors.As(err, &ve) {
			t.Errorf("error = %v, want no ValidationError", err)
		}
	})
}

// Ported from Django: tests/queries/test_q.py::QCheckTests.test_boolean_expression
func TestQCheckBooleanExpression(t *testing.T) {
	djangotest.EachDB(t, consModels(), func(t *testing.T, db *orm.DB) {
		ctx := context.Background()
		c := orm.CheckConstraint{
			Name:      "q",
			Condition: orm.Q(orm.ExpressionWrapper(orm.Q("price__gt", 20), orm.Field{Kind: orm.KindBool})),
		}
		assertValid(t, c.Validate(ctx, db, &consProduct{Price: consPtr(25)}))
		assertViolation(t, c.Validate(ctx, db, &consProduct{Price: consPtr(10)}), "Constraint “q” is violated.")
	})
}

// Ported from Django: tests/queries/test_q.py::QCheckTests.test_rawsql
//
// Go: Validate passes a condition with RawSQL without running it, where
// Django runs it, logs the database error and passes; nothing is logged.
func TestQCheckRawSQL(t *testing.T) {
	djangotest.EachDB(t, consModels(), func(t *testing.T, db *orm.DB) {
		ctx := context.Background()
		c := orm.CheckConstraint{Name: "q", Condition: orm.Q(orm.RawSQL("price > ?", 20).Output(orm.KindBool))}
		assertValid(t, c.Validate(ctx, db, &consProduct{Price: consPtr(10)}))
		// The connection is usable.
		if _, err := orm.Query[consProduct](db).Count(ctx); err != nil {
			t.Fatalf("Count: %v", err)
		}
	})
}
