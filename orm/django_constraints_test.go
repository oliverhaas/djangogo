package orm_test

import (
	"context"
	"encoding/json"
	"errors"
	"strings"
	"testing"
	"time"

	"github.com/oliverhaas/djangogo/djangotest"
	"github.com/oliverhaas/djangogo/orm"
)

// consProduct mirrors Django's constraints.Product.
type consProduct struct {
	ID              int64
	Price           *int    `orm:"null"`
	DiscountedPrice *int    `orm:"null"`
	Unit            *string `orm:"max_length=15;null"`
}

// Meta declares the check constraints of Django's Product.
func (consProduct) Meta() orm.Meta {
	return orm.Meta{
		VerboseName: "product",
		Constraints: []orm.Constraint{
			orm.CheckConstraint{
				Condition: orm.Q("price__gt", orm.F("discounted_price")),
				Name:      "price_gt_discounted_price",
			},
			orm.CheckConstraint{
				Condition: orm.Q("price__gt", 0),
				Name:      "%(app_label)s_%(class)s_price_gt_0",
			},
			orm.CheckConstraint{
				Condition: orm.Q("unit__isnull", true).Or(orm.Q("unit__in", []string{"μg/mL", "ng/mL"})),
				Name:      "unicode_unit_list",
			},
		},
	}
}

// consUniqueProduct mirrors Django's constraints.UniqueConstraintProduct.
type consUniqueProduct struct {
	ID      int64
	Name    string     `orm:"max_length=255"`
	Color   *string    `orm:"max_length=32;null"`
	Age     *int       `orm:"null"`
	Updated *time.Time `orm:"null"`
}

// Meta declares the unique constraint of Django's UniqueConstraintProduct.
func (consUniqueProduct) Meta() orm.Meta {
	return orm.Meta{
		VerboseName: "unique constraint product",
		Constraints: []orm.Constraint{
			orm.UniqueConstraint{Fields: []string{"name", "color"}, Name: "name_color_uniq"},
		},
	}
}

// consConditionProduct mirrors Django's
// constraints.UniqueConstraintConditionProduct.
type consConditionProduct struct {
	ID    int64
	Name  string  `orm:"max_length=255"`
	Color *string `orm:"max_length=32;null"`
}

// Meta declares the partial unique constraint of Django's
// UniqueConstraintConditionProduct.
func (consConditionProduct) Meta() orm.Meta {
	return orm.Meta{
		Constraints: []orm.Constraint{
			orm.UniqueConstraint{
				Fields:    []string{"name"},
				Name:      "name_without_color_uniq",
				Condition: orm.Q("color__isnull", true),
			},
		},
	}
}

// consDeferrable mirrors Django's constraints.UniqueConstraintDeferrable.
// Django creates it on databases with deferrable unique constraints only;
// SQLite creates the table without the constraints.
type consDeferrable struct {
	ID    int64
	Name  string `orm:"max_length=255"`
	Shelf string `orm:"max_length=31"`
}

// Meta declares the deferrable unique constraints of Django's
// UniqueConstraintDeferrable.
func (consDeferrable) Meta() orm.Meta {
	return orm.Meta{
		Constraints: []orm.Constraint{
			orm.UniqueConstraint{Fields: []string{"name"}, Name: "name_init_deferred_uniq", Deferrable: orm.DeferrableDeferred},
			orm.UniqueConstraint{Fields: []string{"shelf"}, Name: "sheld_init_immediate_uniq", Deferrable: orm.DeferrableImmediate},
		},
	}
}

// consInclude mirrors Django's constraints.UniqueConstraintInclude. Django
// creates it on databases with covering indexes only; SQLite creates the
// table without the constraint.
type consInclude struct {
	ID    int64
	Name  string  `orm:"max_length=255"`
	Color *string `orm:"max_length=32;null"`
}

// Meta declares the covering unique constraint of Django's
// UniqueConstraintInclude.
func (consInclude) Meta() orm.Meta {
	return orm.Meta{
		Constraints: []orm.Constraint{
			orm.UniqueConstraint{Fields: []string{"name"}, Name: "name_include_color_uniq", Include: []string{"color"}},
		},
	}
}

// consChildModel mirrors Django's constraints.ChildModel, which inherits the
// check constraint of an abstract model.
type consChildModel struct {
	ID  int64
	Age int
}

// Meta declares the check constraint of Django's AbstractModel.
func (consChildModel) Meta() orm.Meta {
	return orm.Meta{
		Constraints: []orm.Constraint{
			orm.CheckConstraint{Condition: orm.Q("age__gte", 18), Name: "%(app_label)s_%(class)s_adult"},
		},
	}
}

// consJSONFieldModel mirrors Django's constraints.JSONFieldModel.
type consJSONFieldModel struct {
	ID   int64
	Data json.RawMessage `orm:"null"`
}

// consChildUniqueProduct mirrors Django's
// constraints.ChildUniqueConstraintProduct, a multi-table child of
// UniqueConstraintProduct.
type consChildUniqueProduct struct{ consUniqueProduct }

// consModels returns the models of Django's constraints app.
func consModels() []any {
	return []any{djangotest.App("constraints",
		&consProduct{}, &consUniqueProduct{}, &consConditionProduct{},
		&consChildModel{}, &consJSONFieldModel{}, &consChildUniqueProduct{}, &consSingleUnique{},
		&consDatabaseDefault{}, &consDeferrable{}, &consInclude{},
	)}
}

// consConstraint returns the constraint of model T named name.
func consConstraint[T any](t *testing.T, db *orm.DB, name string) orm.Constraint {
	t.Helper()
	var zero T
	m, ok := db.Registry().ModelOf(&zero)
	if !ok {
		t.Fatalf("%T is not registered", zero)
	}
	for _, c := range m.Constraints() {
		if c.ConstraintName() == name {
			return c
		}
	}
	t.Fatalf("%s has no constraint %q", m.Name(), name)
	return nil
}

// assertViolation checks that err is a validation error whose message
// contains msg, and returns it.
func assertViolation(t *testing.T, err error, msg string) *orm.ValidationError {
	t.Helper()
	var ve *orm.ValidationError
	if !errors.As(err, &ve) {
		t.Fatalf("error = %v, want a validation error %q", err, msg)
	}
	if !strings.Contains(ve.Error(), msg) {
		t.Errorf("error = %q, want it to contain %q", ve.Error(), msg)
	}
	return ve
}

// assertValid checks that a constraint check found no violation.
func assertValid(t *testing.T, err error) {
	t.Helper()
	if err != nil {
		t.Errorf("error = %v, want none", err)
	}
}

// consPtr returns a pointer to v.
func consPtr[T any](v T) *T { return &v }

// No Go counterpart: tests/constraints/tests.py::BaseConstraintTests.test_constraint_sql
// No Go counterpart: tests/constraints/tests.py::BaseConstraintTests.test_create_sql
// No Go counterpart: tests/constraints/tests.py::BaseConstraintTests.test_remove_sql
// No Go counterpart: tests/constraints/tests.py::BaseConstraintTests.test_validate
// No Go counterpart: tests/constraints/tests.py::BaseConstraintTests.test_contains_expressions
// No Go counterpart: tests/constraints/tests.py::BaseConstraintTests.test_deconstruction
//
// These test the methods of the abstract BaseConstraint, which orm.Constraint
// seals. The test_deconstruction tests of CheckConstraint and
// UniqueConstraint are ported in django_constraints_source_test.go.

// No Go counterpart: tests/constraints/tests.py::CheckConstraintTests.test_invalid_check_types
// No Go counterpart: tests/constraints/tests.py::UniqueConstraintTests.test_condition_must_be_q
//
// A condition that is not an orm.Cond is a type error in Go.

// No Go counterpart: tests/constraints/tests.py::CheckConstraintTests.test_eq
// No Go counterpart: tests/constraints/tests.py::CheckConstraintTests.test_repr
// No Go counterpart: tests/constraints/tests.py::CheckConstraintTests.test_repr_with_violation_error_code
// No Go counterpart: tests/constraints/tests.py::CheckConstraintTests.test_repr_with_violation_error_message
// No Go counterpart: tests/constraints/tests.py::UniqueConstraintTests.test_eq
// No Go counterpart: tests/constraints/tests.py::UniqueConstraintTests.test_eq_with_condition
// No Go counterpart: tests/constraints/tests.py::UniqueConstraintTests.test_eq_with_deferrable
// No Go counterpart: tests/constraints/tests.py::UniqueConstraintTests.test_eq_with_expressions
// No Go counterpart: tests/constraints/tests.py::UniqueConstraintTests.test_eq_with_include
// No Go counterpart: tests/constraints/tests.py::UniqueConstraintTests.test_eq_with_nulls_distinct
// No Go counterpart: tests/constraints/tests.py::UniqueConstraintTests.test_eq_with_opclasses
// No Go counterpart: tests/constraints/tests.py::UniqueConstraintTests.test_repr
// No Go counterpart: tests/constraints/tests.py::UniqueConstraintTests.test_repr_with_condition
// No Go counterpart: tests/constraints/tests.py::UniqueConstraintTests.test_repr_with_deferrable
// No Go counterpart: tests/constraints/tests.py::UniqueConstraintTests.test_repr_with_expressions
// No Go counterpart: tests/constraints/tests.py::UniqueConstraintTests.test_repr_with_include
// No Go counterpart: tests/constraints/tests.py::UniqueConstraintTests.test_repr_with_nulls_distinct
// No Go counterpart: tests/constraints/tests.py::UniqueConstraintTests.test_repr_with_opclasses
// No Go counterpart: tests/constraints/tests.py::UniqueConstraintTests.test_repr_with_violation_error_code
// No Go counterpart: tests/constraints/tests.py::UniqueConstraintTests.test_repr_with_violation_error_message
//
// Constraints are plain struct values without __eq__ or __repr__.

// Ported from Django: tests/constraints/tests.py::BaseConstraintTests.test_default_violation_error_message
func TestConstraintsDefaultViolationErrorMessage(t *testing.T) {
	c := orm.CheckConstraint{Name: "name"}
	djangotest.AssertEqual(t, c.ViolationMessage(), "Constraint “name” is violated.")
}

// Ported from Django: tests/constraints/tests.py::BaseConstraintTests.test_custom_violation_error_message
// Ported from Django: tests/constraints/tests.py::BaseConstraintTests.test_custom_violation_error_message_clone
func TestConstraintsCustomViolationErrorMessage(t *testing.T) {
	c := orm.UniqueConstraint{Name: "base_name", ViolationErrorMessage: "custom %(name)s message"}
	djangotest.AssertEqual(t, c.ViolationMessage(), "custom base_name message")
	// A copy of the value is Django's clone().
	clone := c
	djangotest.AssertEqual(t, clone.ViolationMessage(), "custom base_name message")
}

// Ported from Django: tests/constraints/tests.py::BaseConstraintTests.test_custom_violation_code_message
func TestConstraintsCustomViolationCodeMessage(t *testing.T) {
	c := orm.CheckConstraint{Name: "base_name", ViolationErrorCode: "custom_code"}
	djangotest.AssertEqual(t, c.ViolationErrorCode, "custom_code")
}

// Ported from Django: tests/constraints/tests.py::BaseConstraintTests.test_name_required
//
// Go checks the name when the model registers.
func TestConstraintsNameRequired(t *testing.T) {
	_, err := orm.NewRegistry().Register(&consNamelessCheck{})
	assertErrorContains(t, err, "a check constraint must be named")
}

// consNamelessCheck declares a check constraint without a name.
type consNamelessCheck struct {
	ID  int64
	Age int
}

// Meta declares the nameless constraint.
func (consNamelessCheck) Meta() orm.Meta {
	return orm.Meta{Constraints: []orm.Constraint{orm.CheckConstraint{Condition: orm.Q("age__gt", 0)}}}
}

// Ported from Django: tests/constraints/tests.py::CheckConstraintTests.test_database_constraint
func TestConstraintsCheckDatabaseConstraint(t *testing.T) {
	djangotest.EachDB(t, consModels(), func(t *testing.T, db *orm.DB) {
		ctx := context.Background()
		products := orm.Query[consProduct](db)
		djangotest.AssertEqual(t, products.Create(ctx, &consProduct{Price: consPtr(10), DiscountedPrice: consPtr(5)}), nil)
		err := products.Create(ctx, &consProduct{Price: consPtr(10), DiscountedPrice: consPtr(20)})
		if !errors.Is(err, orm.ErrIntegrity) || !errors.Is(err, orm.ErrCheckViolation) {
			t.Errorf("error = %v, want a check violation", err)
		}
	})
}

// Ported from Django: tests/constraints/tests.py::CheckConstraintTests.test_database_constraint_unicode
func TestConstraintsCheckDatabaseConstraintUnicode(t *testing.T) {
	djangotest.EachDB(t, consModels(), func(t *testing.T, db *orm.DB) {
		ctx := context.Background()
		products := orm.Query[consProduct](db)
		djangotest.AssertEqual(t, products.Create(ctx, &consProduct{Price: consPtr(10), DiscountedPrice: consPtr(5), Unit: consPtr("μg/mL")}), nil)
		err := products.Create(ctx, &consProduct{Price: consPtr(10), DiscountedPrice: consPtr(7), Unit: consPtr("l")})
		if !errors.Is(err, orm.ErrIntegrity) {
			t.Errorf("error = %v, want an integrity error", err)
		}
	})
}

// Ported from Django: tests/constraints/tests.py::CheckConstraintTests.test_name
// Ported from Django: tests/constraints/tests.py::CheckConstraintTests.test_abstract_name
//
// The Go models are named consProduct and consChildModel, which "%(class)s"
// lowercases.
func TestConstraintsCheckName(t *testing.T) {
	djangotest.EachDB(t, consModels(), func(t *testing.T, db *orm.DB) {
		for _, name := range []string{"price_gt_discounted_price", "constraints_consproduct_price_gt_0"} {
			djangotest.AssertConstraintExists(t, db, "constraints_consproduct", name)
		}
		djangotest.AssertConstraintExists(t, db, "constraints_conschildmodel", "constraints_conschildmodel_adult")
	})
}

// Ported from Django: tests/constraints/tests.py::CheckConstraintTests.test_validate
func TestConstraintsCheckValidate(t *testing.T) {
	djangotest.EachDB(t, consModels(), func(t *testing.T, db *orm.DB) {
		ctx := context.Background()
		constraint := orm.CheckConstraint{Condition: orm.Q("price__gt", orm.F("discounted_price")), Name: "price"}
		// Invalid product.
		invalid := &consProduct{Price: consPtr(10), DiscountedPrice: consPtr(42)}
		assertViolation(t, constraint.Validate(ctx, db, invalid), "Constraint “price” is violated.")
		assertViolation(t, constraint.Validate(ctx, db, invalid, "unit"), "Constraint “price” is violated.")
		// Fields used by the check constraint are excluded.
		assertValid(t, constraint.Validate(ctx, db, invalid, "price"))
		assertValid(t, constraint.Validate(ctx, db, invalid, "discounted_price"))
		assertValid(t, constraint.Validate(ctx, db, invalid, "discounted_price", "price"))
		// Valid product.
		assertValid(t, constraint.Validate(ctx, db, &consProduct{Price: consPtr(10), DiscountedPrice: consPtr(5)}))
	})
}

// Ported from Django: tests/constraints/tests.py::CheckConstraintTests.test_validate_custom_error
func TestConstraintsCheckValidateCustomError(t *testing.T) {
	djangotest.EachDB(t, consModels(), func(t *testing.T, db *orm.DB) {
		constraint := orm.CheckConstraint{
			Condition:             orm.Q("price__gt", orm.F("discounted_price")),
			Name:                  "price",
			ViolationErrorMessage: "discount is fake",
			ViolationErrorCode:    "fake_discount",
		}
		invalid := &consProduct{Price: consPtr(10), DiscountedPrice: consPtr(42)}
		ve := assertViolation(t, constraint.Validate(context.Background(), db, invalid), "discount is fake")
		djangotest.AssertEqual(t, ve.Code, "fake_discount")
	})
}

// Ported from Django: tests/constraints/tests.py::CheckConstraintTests.test_validate_boolean_expressions
//
// Django wraps the condition in an ExpressionWrapper; a Go condition is a
// Cond already.
func TestConstraintsCheckValidateBooleanExpressions(t *testing.T) {
	djangotest.EachDB(t, consModels(), func(t *testing.T, db *orm.DB) {
		ctx := context.Background()
		constraint := orm.CheckConstraint{
			Condition: orm.Q("price__gt", 500).Or(orm.Q("price__lt", 500)),
			Name:      "price_neq_500_wrap",
		}
		assertViolation(t, constraint.Validate(ctx, db, &consProduct{Price: consPtr(500), DiscountedPrice: consPtr(5)}),
			"Constraint “price_neq_500_wrap” is violated.")
		assertValid(t, constraint.Validate(ctx, db, &consProduct{Price: consPtr(501), DiscountedPrice: consPtr(5)}))
		assertValid(t, constraint.Validate(ctx, db, &consProduct{Price: consPtr(499), DiscountedPrice: consPtr(5)}))
	})
}

// Ported from Django: tests/constraints/tests.py::CheckConstraintTests.test_validate_rawsql_expressions_noop
//
// Go: Validate skips a condition with RawSQL. Django runs it and takes the
// database error for a pass.
func TestConstraintsCheckValidateRawSQLExpressionsNoop(t *testing.T) {
	djangotest.EachDB(t, consModels(), func(t *testing.T, db *orm.DB) {
		ctx := context.Background()
		constraint := orm.CheckConstraint{
			Condition: orm.Q(orm.ExpressionWrapper(
				orm.Q(orm.RawSQL("price < ? OR price > ?", 500, 500).Output(orm.KindBool)),
				orm.Field{Kind: orm.KindBool},
			)),
			Name: "price_neq_500_raw",
		}
		// RawSQL can not be checked and is always considered valid.
		assertValid(t, constraint.Validate(ctx, db, &consProduct{Price: consPtr(500), DiscountedPrice: consPtr(5)}))
		assertValid(t, constraint.Validate(ctx, db, &consProduct{Price: consPtr(501), DiscountedPrice: consPtr(5)}))
		assertValid(t, constraint.Validate(ctx, db, &consProduct{Price: consPtr(499), DiscountedPrice: consPtr(5)}))
	})
}

// Ported from Django: tests/constraints/tests.py::CheckConstraintTests.test_validate_nullable_field_with_none
// Ported from Django: tests/constraints/tests.py::CheckConstraintTests.test_validate_nullable_field_with_isnull
//
// Django runs the second test only on Oracle; both conditions hold here.
func TestConstraintsCheckValidateNullableField(t *testing.T) {
	djangotest.EachDB(t, consModels(), func(t *testing.T, db *orm.DB) {
		ctx := context.Background()
		// Nullable fields should be considered valid on None values.
		constraint := orm.CheckConstraint{Condition: orm.Q("price__gte", 0), Name: "positive_price"}
		assertValid(t, constraint.Validate(ctx, db, &consProduct{}))
		constraint = orm.CheckConstraint{
			Condition: orm.Q("price__gte", 0).Or(orm.Q("price__isnull", true)),
			Name:      "positive_price",
		}
		assertValid(t, constraint.Validate(ctx, db, &consProduct{}))
	})
}

// Ported from Django: tests/constraints/tests.py::CheckConstraintTests.test_validate_nullable_jsonfield
func TestConstraintsCheckValidateNullableJSONField(t *testing.T) {
	djangotest.EachDB(t, consModels(), func(t *testing.T, db *orm.DB) {
		ctx := context.Background()
		isNull := orm.CheckConstraint{Condition: orm.Q("data__isnull", true), Name: "nullable_data"}
		isNotNull := orm.CheckConstraint{Condition: orm.Q("data__isnull", false), Name: "nullable_data"}
		assertValid(t, isNull.Validate(ctx, db, &consJSONFieldModel{Data: nil}))
		assertViolation(t, isNull.Validate(ctx, db, &consJSONFieldModel{Data: json.RawMessage(`{}`)}),
			"Constraint “nullable_data” is violated.")
		assertViolation(t, isNotNull.Validate(ctx, db, &consJSONFieldModel{Data: nil}),
			"Constraint “nullable_data” is violated.")
		assertValid(t, isNotNull.Validate(ctx, db, &consJSONFieldModel{Data: json.RawMessage(`{}`)}))
	})
}

// Ported from Django: tests/constraints/tests.py::CheckConstraintTests.test_validate_pk_field
func TestConstraintsCheckValidatePKField(t *testing.T) {
	djangotest.EachDB(t, consModels(), func(t *testing.T, db *orm.DB) {
		ctx := context.Background()
		constraint := orm.CheckConstraint{Condition: orm.Not(orm.Q("pk", orm.F("age"))), Name: "pk_not_age_check"}
		assertValid(t, constraint.Validate(ctx, db, &consChildModel{ID: 1, Age: 2}))
		assertViolation(t, constraint.Validate(ctx, db, &consChildModel{ID: 1, Age: 1}),
			"Constraint “pk_not_age_check” is violated.")
		idConstraint := orm.CheckConstraint{Condition: orm.Not(orm.Q("id", orm.F("age"))), Name: "pk_not_age_check"}
		assertViolation(t, idConstraint.Validate(ctx, db, &consChildModel{ID: 1, Age: 1}),
			"Constraint “pk_not_age_check” is violated.")
		assertValid(t, constraint.Validate(ctx, db, &consChildModel{ID: 1, Age: 1}, "pk"))
	})
}

// Ported from Django: tests/constraints/tests.py::CheckConstraintTests.test_validate_fk_attname
func TestConstraintsCheckValidateFKAttname(t *testing.T) {
	djangotest.EachDB(t, consModels(), func(t *testing.T, db *orm.DB) {
		ctx := context.Background()
		constraint := orm.CheckConstraint{
			Condition: orm.Q("consuniqueproduct_ptr_id__isnull", false), Name: "parent_ptr_present",
		}
		assertViolation(t, constraint.Validate(ctx, db, &consChildUniqueProduct{}),
			"Constraint “parent_ptr_present” is violated.")
		assertValid(t, constraint.Validate(ctx, db, &consChildUniqueProduct{consUniqueProduct{ID: 1}}))
		// The name of the field excludes its references by column.
		assertValid(t, constraint.Validate(ctx, db, &consChildUniqueProduct{}, "consuniqueproduct_ptr"))
	})
}

// Ported from Django: tests/constraints/tests.py::CheckConstraintTests.test_validate_jsonfield_exact
func TestConstraintsCheckValidateJSONFieldExact(t *testing.T) {
	djangotest.EachDB(t, consModels(), func(t *testing.T, db *orm.DB) {
		ctx := context.Background()
		constraint := orm.CheckConstraint{Condition: orm.Q("data__version", "stable"), Name: "only_stable_version"}
		assertValid(t, constraint.Validate(ctx, db, &consJSONFieldModel{Data: json.RawMessage(`{"release": "5.0.2", "version": "stable"}`)}))
		assertViolation(t, constraint.Validate(ctx, db, &consJSONFieldModel{Data: json.RawMessage(`{"release": "5.0.2", "version": "not stable"}`)}),
			"Constraint “only_stable_version” is violated.")
	})
}

// consGeneratedStored is tests/constraints/models.py::GeneratedFieldStoredProduct:
// Rebate and LowerName are stored generated fields.
type consGeneratedStored struct {
	ID              int64
	Name            *string `orm:"max_length=255;null"`
	Price           *int    `orm:"null"`
	DiscountedPrice *int    `orm:"null"`
	Rebate          int     `orm:"generated=stored"`
	LowerName       *string `orm:"max_length=255;null;generated=stored"`
}

// Meta gives Rebate and LowerName their expressions.
func (consGeneratedStored) Meta() orm.Meta {
	return orm.Meta{VerboseName: "generated field stored product", Generated: consGeneratedExprs()}
}

// consGeneratedVirtual is tests/constraints/models.py::GeneratedFieldVirtualProduct,
// consGeneratedStored with virtual columns.
type consGeneratedVirtual struct {
	ID              int64
	Name            *string `orm:"max_length=255;null"`
	Price           *int    `orm:"null"`
	DiscountedPrice *int    `orm:"null"`
	Rebate          int     `orm:"generated=virtual"`
	LowerName       *string `orm:"max_length=255;null;generated=virtual"`
}

// Meta gives Rebate and LowerName their expressions.
func (consGeneratedVirtual) Meta() orm.Meta {
	return orm.Meta{VerboseName: "generated field virtual product", Generated: consGeneratedExprs()}
}

// consGeneratedExprs returns the expressions of the generated fields of
// consGeneratedStored and consGeneratedVirtual.
func consGeneratedExprs() map[string]orm.Expr {
	return map[string]orm.Expr{
		"Rebate":    orm.Coalesce("price", 0).Sub(orm.Coalesce("discounted_price", orm.Coalesce("price", 0))),
		"LowerName": orm.Lower(orm.F("name")),
	}
}

// consGenerated is a new consGeneratedStored or consGeneratedVirtual with
// the given name and prices, as the ports of Django's generated field tests
// build it for either model.
func consGenerated(stored bool, name *string, price, discounted *int) any {
	if stored {
		return &consGeneratedStored{Name: name, Price: price, DiscountedPrice: discounted}
	}
	return &consGeneratedVirtual{Name: name, Price: price, DiscountedPrice: discounted}
}

// consGeneratedEach runs fn for the stored model on every database and for
// the virtual model on SQLite, as Django's tests run on the backends with
// stored or virtual generated columns. PostgreSQL has no virtual ones.
func consGeneratedEach(t *testing.T, fn func(t *testing.T, db *orm.DB, stored bool)) {
	t.Helper()
	t.Run("stored", func(t *testing.T) {
		models := []any{djangotest.App("constraints", &consGeneratedStored{})}
		djangotest.EachDB(t, models, func(t *testing.T, db *orm.DB) { fn(t, db, true) })
	})
	t.Run("virtual", func(t *testing.T) {
		t.Run("sqlite", func(t *testing.T) {
			fn(t, djangotest.NewDB(t, djangotest.App("constraints", &consGeneratedVirtual{})), false)
		})
		t.Run("postgres", func(t *testing.T) {
			t.Skip("PostgreSQL does not support virtual generated columns.")
		})
	})
}

// consCreateGenerated inserts obj, a consGeneratedStored or a
// consGeneratedVirtual from consGenerated.
func consCreateGenerated(t *testing.T, db *orm.DB, obj any) {
	t.Helper()
	switch o := obj.(type) {
	case *consGeneratedStored:
		create(t, db, o)
	case *consGeneratedVirtual:
		create(t, db, o)
	default:
		t.Fatalf("consCreateGenerated: unexpected %T", obj)
	}
}

// Ported from Django: tests/constraints/tests.py::CheckConstraintTests.test_validate_generated_field_stored
// Ported from Django: tests/constraints/tests.py::CheckConstraintTests.test_validate_generated_field_virtual
func TestConstraintsCheckValidateGeneratedField(t *testing.T) {
	consGeneratedEach(t, func(t *testing.T, db *orm.DB, stored bool) {
		ctx := context.Background()
		constraint := orm.CheckConstraint{Condition: orm.Q("rebate__range", []int{0, 100}), Name: "bounded_rebate"}
		assertValid(t, constraint.Validate(ctx, db, consGenerated(stored, nil, consPtr(50), consPtr(20))))
		invalid := consGenerated(stored, nil, consPtr(1200), consPtr(500))
		assertViolation(t, constraint.Validate(ctx, db, invalid), "Constraint “bounded_rebate” is violated.")
		// Excluding referenced or generated fields should skip validation.
		assertValid(t, constraint.Validate(ctx, db, invalid, "price"))
		assertValid(t, constraint.Validate(ctx, db, invalid, "rebate"))
	})
}

// consDatabaseDefault is tests/constraints/models.py::ModelWithDatabaseDefault.
type consDatabaseDefault struct {
	ID                 int64
	Field              string `orm:"max_length=255"`
	FieldWithDBDefault string `orm:"max_length=255"`
}

// Meta gives field_with_db_default its database default, Django's
// db_default=Value("field_with_db_default").
func (consDatabaseDefault) Meta() orm.Meta {
	return orm.Meta{
		VerboseName: "model with database default",
		DBDefault:   map[string]orm.Expr{"field_with_db_default": orm.Value("field_with_db_default")},
	}
}

// Ported from Django: tests/constraints/tests.py::CheckConstraintTests.test_database_default
func TestConstraintsCheckDatabaseDefault(t *testing.T) {
	djangotest.EachDB(t, consModels(), func(t *testing.T, db *orm.DB) {
		ctx := context.Background()
		assertValid(t, orm.CheckConstraint{
			Condition: orm.Q("field_with_db_default", "field_with_db_default"),
			Name:      "check_field_with_db_default",
		}.Validate(ctx, db, &consDatabaseDefault{}))

		// Ensure that a check also does not silently pass with either
		// FieldError or DatabaseError when checking with a db_default.
		assertViolation(t, orm.CheckConstraint{
			Condition: orm.Q("field_with_db_default", "field_with_db_default", "field", "field"),
			Name:      "check_field_with_db_default_2",
		}.Validate(ctx, db, &consDatabaseDefault{Field: "not-field"}),
			"Constraint “check_field_with_db_default_2” is violated.")

		assertViolation(t, orm.CheckConstraint{
			Condition: orm.Q("field_with_db_default", "field_with_db_default"),
			Name:      "check_field_with_db_default",
		}.Validate(ctx, db, &consDatabaseDefault{FieldWithDBDefault: "other value"}),
			"Constraint “check_field_with_db_default” is violated.")
	})
}

// Ported from Django: tests/constraints/tests.py::UniqueConstraintTests.test_database_default
func TestConstraintsUniqueDatabaseDefault(t *testing.T) {
	djangotest.EachDB(t, consModels(), func(t *testing.T, db *orm.DB) {
		ctx := context.Background()
		byField := orm.UniqueConstraint{Fields: []string{"field_with_db_default"}, Name: "unique_field_with_db_default"}
		byExpression := orm.UniqueConstraint{
			Expressions: []orm.Expr{orm.Upper("field_with_db_default")},
			Name:        "unique_field_with_db_default_expression",
		}
		assertValid(t, byField.Validate(ctx, db, &consDatabaseDefault{}))
		assertValid(t, byExpression.Validate(ctx, db, &consDatabaseDefault{}))

		create(t, db, &consDatabaseDefault{})

		assertViolation(t, byField.Validate(ctx, db, &consDatabaseDefault{}),
			"Model with database default with this Field with db default already exists.")
		assertViolation(t, byExpression.Validate(ctx, db, &consDatabaseDefault{}),
			"Constraint “unique_field_with_db_default_expression” is violated.")
	})
}

// Ported from Django: tests/constraints/tests.py::UniqueConstraintTests.test_database_constraint
func TestConstraintsUniqueDatabaseConstraint(t *testing.T) {
	djangotest.EachDB(t, consModels(), func(t *testing.T, db *orm.DB) {
		p1, _ := consUniqueSetup(t, db)
		err := orm.Query[consUniqueProduct](db).Create(context.Background(), &consUniqueProduct{Name: p1.Name, Color: p1.Color})
		if !errors.Is(err, orm.ErrIntegrity) || !errors.Is(err, orm.ErrUniqueViolation) {
			t.Errorf("error = %v, want a unique violation", err)
		}
	})
}

// consUniqueSetup creates the rows of UniqueConstraintTests.setUpTestData.
func consUniqueSetup(t *testing.T, db *orm.DB) (p1, p2 *consUniqueProduct) {
	t.Helper()
	p1 = create(t, db, &consUniqueProduct{Name: "p1", Color: consPtr("red")})
	p2 = create(t, db, &consUniqueProduct{Name: "p2"})
	return p1, p2
}

// Ported from Django: tests/constraints/tests.py::UniqueConstraintTests.test_database_constraint_with_condition
func TestConstraintsUniqueDatabaseConstraintWithCondition(t *testing.T) {
	djangotest.EachDB(t, consModels(), func(t *testing.T, db *orm.DB) {
		ctx := context.Background()
		products := orm.Query[consConditionProduct](db)
		djangotest.AssertEqual(t, products.Create(ctx, &consConditionProduct{Name: "p1"}), nil)
		djangotest.AssertEqual(t, products.Create(ctx, &consConditionProduct{Name: "p2"}), nil)
		err := products.Create(ctx, &consConditionProduct{Name: "p1"})
		if !errors.Is(err, orm.ErrUniqueViolation) {
			t.Errorf("error = %v, want a unique violation", err)
		}
		// A color takes the row out of the partial index.
		djangotest.AssertEqual(t, products.Create(ctx, &consConditionProduct{Name: "p1", Color: consPtr("red")}), nil)
	})
}

// Ported from Django: tests/constraints/tests.py::UniqueConstraintTests.test_model_validation
func TestConstraintsUniqueModelValidation(t *testing.T) {
	djangotest.EachDB(t, consModels(), func(t *testing.T, db *orm.DB) {
		p1, _ := consUniqueSetup(t, db)
		err := orm.ValidateConstraints(context.Background(), db, &consUniqueProduct{Name: p1.Name, Color: p1.Color})
		assertViolation(t, err, "Unique constraint product with this Name and Color already exists.")
	})
}

// Ported from Django: tests/constraints/tests.py::UniqueConstraintTests.test_model_validation_with_condition
func TestConstraintsUniqueModelValidationWithCondition(t *testing.T) {
	djangotest.EachDB(t, consModels(), func(t *testing.T, db *orm.DB) {
		ctx := context.Background()
		obj1 := create(t, db, &consConditionProduct{Name: "p1", Color: consPtr("red")})
		obj2 := create(t, db, &consConditionProduct{Name: "p2"})
		assertValid(t, orm.ValidateConstraints(ctx, db, &consConditionProduct{Name: obj1.Name, Color: consPtr("blue")}))
		err := orm.ValidateConstraints(ctx, db, &consConditionProduct{Name: obj2.Name})
		assertViolation(t, err, "Constraint “name_without_color_uniq” is violated.")
	})
}

// No Go counterpart: tests/constraints/tests.py::UniqueConstraintTests.test_model_validation_constraint_no_code_error
//
// The test overrides validate() in a subclass; orm.Constraint is sealed.

// Ported from Django: tests/constraints/tests.py::UniqueConstraintTests.test_validate
//
// Go: Django validates the child against the parent model with
// validate(UniqueConstraintProduct, child). Go validates the parent struct
// that the child embeds; ValidateConstraints of the child also checks the
// constraints of its parent.
func TestConstraintsUniqueValidate(t *testing.T) {
	djangotest.EachDB(t, consModels(), func(t *testing.T, db *orm.DB) {
		ctx := context.Background()
		p1, p2 := consUniqueSetup(t, db)
		constraint := consConstraint[consUniqueProduct](t, db, "name_color_uniq")
		msg := "Unique constraint product with this Name and Color already exists."
		nonUnique := &consUniqueProduct{Name: p1.Name, Color: p1.Color}
		ve := assertViolation(t, constraint.Validate(ctx, db, nonUnique), msg)
		djangotest.AssertEqual(t, ve.Code, "unique_together")
		// Null values are ignored.
		assertValid(t, constraint.Validate(ctx, db, &consUniqueProduct{Name: p2.Name}))
		// Existing instances have their existing row excluded.
		assertValid(t, constraint.Validate(ctx, db, p1))
		// Unique fields are excluded.
		assertValid(t, constraint.Validate(ctx, db, nonUnique, "name"))
		assertValid(t, constraint.Validate(ctx, db, nonUnique, "color"))
		assertValid(t, constraint.Validate(ctx, db, nonUnique, "name", "color"))
		// Validation on a child instance.
		child := &consChildUniqueProduct{consUniqueProduct{Name: p1.Name, Color: p1.Color}}
		assertViolation(t, constraint.Validate(ctx, db, &child.consUniqueProduct), msg)
		err := orm.ValidateConstraints(ctx, db, child)
		if err == nil || !strings.Contains(err.Error(), msg) {
			t.Errorf("ValidateConstraints(child) = %v, want %q", err, msg)
		}
	})
}

// Ported from Django: tests/constraints/tests.py::UniqueConstraintTests.test_validate_unique_custom_code_and_message
func TestConstraintsUniqueValidateCustomCodeAndMessage(t *testing.T) {
	djangotest.EachDB(t, consModels(), func(t *testing.T, db *orm.DB) {
		ctx := context.Background()
		consUniqueSetup(t, db)
		product := create(t, db, &consUniqueProduct{Name: "test", Color: consPtr("red"), Age: consPtr(42)})
		multiple := orm.UniqueConstraint{
			Fields: []string{"color", "age"}, Name: "color_age_uniq",
			ViolationErrorCode: "custom_code", ViolationErrorMessage: "Custom message",
		}
		single := orm.UniqueConstraint{
			Fields: []string{"color"}, Name: "color_uniq",
			ViolationErrorCode: "custom_code", ViolationErrorMessage: "Custom message",
		}
		ve := assertViolation(t, multiple.Validate(ctx, db, &consUniqueProduct{Name: "new-test", Color: product.Color, Age: product.Age}), "Custom message")
		djangotest.AssertEqual(t, ve.Code, "custom_code")
		ve = assertViolation(t, single.Validate(ctx, db, &consUniqueProduct{Name: "new-test", Color: product.Color}), "Custom message")
		djangotest.AssertEqual(t, ve.Code, "custom_code")
	})
}

// Ported from Django: tests/constraints/tests.py::UniqueConstraintTests.test_validate_fields_unattached
func TestConstraintsUniqueValidateFieldsUnattached(t *testing.T) {
	djangotest.EachDB(t, consModels(), func(t *testing.T, db *orm.DB) {
		create(t, db, &consProduct{Price: consPtr(42)})
		constraint := orm.UniqueConstraint{Fields: []string{"price"}, Name: "uniq_prices"}
		assertViolation(t, constraint.Validate(context.Background(), db, &consProduct{Price: consPtr(42)}),
			"Product with this Price already exists.")
	})
}

// Ported from Django: tests/constraints/tests.py::UniqueConstraintTests.test_validate_condition
func TestConstraintsUniqueValidateCondition(t *testing.T) {
	djangotest.EachDB(t, consModels(), func(t *testing.T, db *orm.DB) {
		ctx := context.Background()
		p1 := create(t, db, &consConditionProduct{Name: "p1"})
		constraint := consConstraint[consConditionProduct](t, db, "name_without_color_uniq")
		assertViolation(t, constraint.Validate(ctx, db, &consConditionProduct{Name: p1.Name}),
			"Constraint “name_without_color_uniq” is violated.")
		// Values not matching condition are ignored.
		assertValid(t, constraint.Validate(ctx, db, &consConditionProduct{Name: p1.Name, Color: consPtr("anything-but-none")}))
		// Existing instances have their existing row excluded.
		assertValid(t, constraint.Validate(ctx, db, p1))
		// Unique field is excluded.
		assertValid(t, constraint.Validate(ctx, db, &consConditionProduct{Name: p1.Name}, "name"))
	})
}

// Ported from Django: tests/constraints/tests.py::UniqueConstraintTests.test_validate_condition_custom_error
func TestConstraintsUniqueValidateConditionCustomError(t *testing.T) {
	djangotest.EachDB(t, consModels(), func(t *testing.T, db *orm.DB) {
		p1 := create(t, db, &consConditionProduct{Name: "p1"})
		constraint := orm.UniqueConstraint{
			Fields:                []string{"name"},
			Name:                  "name_without_color_uniq",
			Condition:             orm.Q("color__isnull", true),
			ViolationErrorCode:    "custom_code",
			ViolationErrorMessage: "Custom message",
		}
		ve := assertViolation(t, constraint.Validate(context.Background(), db, &consConditionProduct{Name: p1.Name}), "Custom message")
		djangotest.AssertEqual(t, ve.Code, "custom_code")
	})
}

// Ported from Django: tests/constraints/tests.py::UniqueConstraintTests.test_validate_expression
func TestConstraintsUniqueValidateExpression(t *testing.T) {
	djangotest.EachDB(t, consModels(), func(t *testing.T, db *orm.DB) {
		ctx := context.Background()
		p1, _ := consUniqueSetup(t, db)
		constraint := orm.UniqueConstraint{Expressions: []orm.Expr{orm.Lower("name")}, Name: "name_lower_uniq"}
		upper := &consUniqueProduct{Name: strings.ToUpper(p1.Name)}
		assertViolation(t, constraint.Validate(ctx, db, upper), "Constraint “name_lower_uniq” is violated.")
		assertValid(t, constraint.Validate(ctx, db, &consUniqueProduct{Name: "another-name"}))
		// Existing instances have their existing row excluded.
		assertValid(t, constraint.Validate(ctx, db, p1))
		// Unique field is excluded.
		assertValid(t, constraint.Validate(ctx, db, upper, "name"))
	})
}

// Ported from Django: tests/constraints/tests.py::UniqueConstraintTests.test_validate_field_transform
func TestConstraintsUniqueValidateFieldTransform(t *testing.T) {
	djangotest.EachDB(t, consModels(), func(t *testing.T, db *orm.DB) {
		ctx := context.Background()
		updated := time.Date(2005, 7, 26, 0, 0, 0, 0, time.UTC)
		create(t, db, &consUniqueProduct{Name: "p1", Updated: &updated})
		constraint := orm.UniqueConstraint{Expressions: []orm.Expr{orm.F("updated__date")}, Name: "date_created_unique"}
		assertViolation(t, constraint.Validate(ctx, db, &consUniqueProduct{Updated: &updated}),
			"Constraint “date_created_unique” is violated.")
		nextDay := updated.AddDate(0, 0, 1)
		assertValid(t, constraint.Validate(ctx, db, &consUniqueProduct{Updated: &nextDay}))
	})
}

// Ported from Django: tests/constraints/tests.py::UniqueConstraintTests.test_validate_case_when
func TestConstraintsUniqueValidateCaseWhen(t *testing.T) {
	djangotest.EachDB(t, consModels(), func(t *testing.T, db *orm.DB) {
		ctx := context.Background()
		create(t, db, &consUniqueProduct{Name: "p1"})
		constraint := orm.UniqueConstraint{
			Expressions: []orm.Expr{orm.Case(orm.When{Cond: orm.Q("color__isnull", true), Then: orm.F("name")})},
			Name:        "name_without_color_uniq",
		}
		assertViolation(t, constraint.Validate(ctx, db, &consUniqueProduct{Name: "p1"}),
			"Constraint “name_without_color_uniq” is violated.")
		assertValid(t, constraint.Validate(ctx, db, &consUniqueProduct{Name: "p1", Color: consPtr("green")}))
	})
}

// Ported from Django: tests/constraints/tests.py::UniqueConstraintTests.test_validate_ordered_expression
func TestConstraintsUniqueValidateOrderedExpression(t *testing.T) {
	djangotest.EachDB(t, consModels(), func(t *testing.T, db *orm.DB) {
		ctx := context.Background()
		p1, _ := consUniqueSetup(t, db)
		constraint := orm.UniqueConstraint{
			Expressions: []orm.Expr{orm.OrderBy(orm.Lower("name").Desc())}, Name: "name_lower_uniq_desc",
		}
		upper := &consUniqueProduct{Name: strings.ToUpper(p1.Name)}
		assertViolation(t, constraint.Validate(ctx, db, upper), "Constraint “name_lower_uniq_desc” is violated.")
		assertValid(t, constraint.Validate(ctx, db, &consUniqueProduct{Name: "another-name"}))
		// Existing instances have their existing row excluded.
		assertValid(t, constraint.Validate(ctx, db, p1))
		// Unique field is excluded.
		assertValid(t, constraint.Validate(ctx, db, upper, "name"))
	})
}

// Ported from Django: tests/constraints/tests.py::UniqueConstraintTests.test_validate_expression_generated_field_stored
// Ported from Django: tests/constraints/tests.py::UniqueConstraintTests.test_validate_expression_generated_field_virtual
func TestConstraintsUniqueValidateExpressionGeneratedField(t *testing.T) {
	consGeneratedEach(t, func(t *testing.T, db *orm.DB, stored bool) {
		ctx := context.Background()
		constraint := orm.UniqueConstraint{Expressions: []orm.Expr{orm.Sqrt("rebate")}, Name: "unique_rebate_sqrt"}
		consCreateGenerated(t, db, consGenerated(stored, nil, consPtr(100), consPtr(84)))
		assertValid(t, constraint.Validate(ctx, db, consGenerated(stored, nil, consPtr(100), consPtr(75))))
		invalid := consGenerated(stored, nil, consPtr(20), consPtr(4))
		assertViolation(t, constraint.Validate(ctx, db, invalid), "Constraint “unique_rebate_sqrt” is violated.")
		// Excluding referenced or generated fields should skip validation.
		assertValid(t, constraint.Validate(ctx, db, invalid, "rebate"))
		assertValid(t, constraint.Validate(ctx, db, invalid, "price"))
	})
}

// consGeneratedMessage is the unique_error_message of Django's generated
// field tests for lower_name.
func consGeneratedMessage(stored bool) string {
	if stored {
		return "Generated field stored product with this Lower name already exists."
	}
	return "Generated field virtual product with this Lower name already exists."
}

// Ported from Django: tests/constraints/tests.py::UniqueConstraintTests.test_validate_fields_generated_field_stored
// Ported from Django: tests/constraints/tests.py::UniqueConstraintTests.test_validate_fields_generated_field_virtual
func TestConstraintsUniqueValidateFieldsGeneratedField(t *testing.T) {
	consGeneratedEach(t, func(t *testing.T, db *orm.DB, stored bool) {
		ctx := context.Background()
		constraint := orm.UniqueConstraint{Fields: []string{"lower_name"}, Name: "lower_name_unique"}
		consCreateGenerated(t, db, consGenerated(stored, consPtr("Box"), nil, nil))
		assertValid(t, constraint.Validate(ctx, db, consGenerated(stored, consPtr("Case"), nil, nil)))
		invalid := consGenerated(stored, consPtr("BOX"), nil, nil)
		assertViolation(t, constraint.Validate(ctx, db, invalid), consGeneratedMessage(stored))
		// Excluding referenced or generated fields should skip validation.
		assertValid(t, constraint.Validate(ctx, db, invalid, "lower_name"))
		assertValid(t, constraint.Validate(ctx, db, invalid, "name"))
	})
}

// Ported from Django: tests/constraints/tests.py::UniqueConstraintTests.test_validate_fields_generated_field_stored_nulls_distinct
// Ported from Django: tests/constraints/tests.py::UniqueConstraintTests.test_validate_fields_generated_field_virtual_nulls_distinct
func TestConstraintsUniqueValidateFieldsGeneratedFieldNullsDistinct(t *testing.T) {
	consGeneratedEach(t, func(t *testing.T, db *orm.DB, stored bool) {
		ctx := context.Background()
		constraint := orm.UniqueConstraint{
			Fields:           []string{"lower_name"},
			Name:             "lower_name_unique_nulls_distinct",
			NullsNotDistinct: true,
		}
		consCreateGenerated(t, db, consGenerated(stored, nil, nil, nil))
		assertValid(t, constraint.Validate(ctx, db, consGenerated(stored, consPtr("Box"), nil, nil)))
		assertViolation(t, constraint.Validate(ctx, db, consGenerated(stored, nil, nil, nil)), consGeneratedMessage(stored))
	})
}

// Ported from Django: tests/constraints/tests.py::UniqueConstraintTests.test_validate_expression_condition
func TestConstraintsUniqueValidateExpressionCondition(t *testing.T) {
	djangotest.EachDB(t, consModels(), func(t *testing.T, db *orm.DB) {
		ctx := context.Background()
		p1, p2 := consUniqueSetup(t, db)
		constraint := orm.UniqueConstraint{
			Expressions: []orm.Expr{orm.Lower("name")},
			Name:        "name_lower_without_color_uniq",
			Condition:   orm.Q("color__isnull", true),
		}
		nonUnique := &consUniqueProduct{Name: strings.ToUpper(p2.Name)}
		assertViolation(t, constraint.Validate(ctx, db, nonUnique), "Constraint “name_lower_without_color_uniq” is violated.")
		// Values not matching condition are ignored.
		assertValid(t, constraint.Validate(ctx, db, &consUniqueProduct{Name: p1.Name, Color: p1.Color}))
		// Existing instances have their existing row excluded.
		assertValid(t, constraint.Validate(ctx, db, p2))
		// Unique field is excluded.
		assertValid(t, constraint.Validate(ctx, db, nonUnique, "name"))
		// Field from a condition is excluded.
		assertValid(t, constraint.Validate(ctx, db, nonUnique, "color"))
	})
}

// Ported from Django: tests/constraints/tests.py::UniqueConstraintTests.test_validate_expression_str
//
// Django turns the string "name" into F("name").
func TestConstraintsUniqueValidateExpressionStr(t *testing.T) {
	djangotest.EachDB(t, consModels(), func(t *testing.T, db *orm.DB) {
		ctx := context.Background()
		p1, _ := consUniqueSetup(t, db)
		constraint := orm.UniqueConstraint{Expressions: []orm.Expr{orm.F("name")}, Name: "name_uniq"}
		assertViolation(t, constraint.Validate(ctx, db, &consUniqueProduct{Name: p1.Name}), "Constraint “name_uniq” is violated.")
		assertValid(t, constraint.Validate(ctx, db, &consUniqueProduct{Name: p1.Name}, "name"))
	})
}

// Ported from Django: tests/constraints/tests.py::UniqueConstraintTests.test_validate_nullable_textfield_with_isnull_true
func TestConstraintsUniqueValidateNullableTextFieldWithIsNullTrue(t *testing.T) {
	djangotest.EachDB(t, consModels(), func(t *testing.T, db *orm.DB) {
		ctx := context.Background()
		prices := []orm.Expr{orm.F("price"), orm.F("discounted_price")}
		isNull := orm.UniqueConstraint{Expressions: prices, Condition: orm.Q("unit__isnull", true), Name: "uniq_prices_no_unit"}
		isNotNull := orm.UniqueConstraint{Expressions: prices, Condition: orm.Q("unit__isnull", false), Name: "uniq_prices_unit"}

		create(t, db, &consProduct{Price: consPtr(2), DiscountedPrice: consPtr(1)})
		create(t, db, &consProduct{Price: consPtr(4), DiscountedPrice: consPtr(3), Unit: consPtr("ng/mL")})

		assertViolation(t, isNull.Validate(ctx, db, &consProduct{Price: consPtr(2), DiscountedPrice: consPtr(1)}),
			"Constraint “uniq_prices_no_unit” is violated.")
		assertValid(t, isNull.Validate(ctx, db, &consProduct{Price: consPtr(2), DiscountedPrice: consPtr(1), Unit: consPtr("ng/mL")}))
		assertValid(t, isNull.Validate(ctx, db, &consProduct{Price: consPtr(4), DiscountedPrice: consPtr(3)}))

		assertViolation(t, isNotNull.Validate(ctx, db, &consProduct{Price: consPtr(4), DiscountedPrice: consPtr(3), Unit: consPtr("μg/mL")}),
			"Constraint “uniq_prices_unit” is violated.")
		assertValid(t, isNotNull.Validate(ctx, db, &consProduct{Price: consPtr(4), DiscountedPrice: consPtr(3)}))
		assertValid(t, isNotNull.Validate(ctx, db, &consProduct{Price: consPtr(2), DiscountedPrice: consPtr(1)}))
	})
}

// Ported from Django: tests/constraints/tests.py::UniqueConstraintTests.test_validate_nulls_distinct_fields
func TestConstraintsUniqueValidateNullsDistinctFields(t *testing.T) {
	djangotest.EachDB(t, consModels(), func(t *testing.T, db *orm.DB) {
		ctx := context.Background()
		create(t, db, &consProduct{Price: consPtr(42)})
		constraint := orm.UniqueConstraint{Fields: []string{"price"}, NullsNotDistinct: true, Name: "uniq_prices_nulls_distinct"}
		assertValid(t, constraint.Validate(ctx, db, &consProduct{}))
		create(t, db, &consProduct{})
		assertViolation(t, constraint.Validate(ctx, db, &consProduct{}), "Product with this Price already exists.")
	})
}

// Ported from Django: tests/constraints/tests.py::UniqueConstraintTests.test_validate_nulls_distinct_expressions
//
// The orm has no Abs; Lower of the nullable unit stands in for it.
func TestConstraintsUniqueValidateNullsDistinctExpressions(t *testing.T) {
	djangotest.EachDB(t, consModels(), func(t *testing.T, db *orm.DB) {
		ctx := context.Background()
		create(t, db, &consProduct{Unit: consPtr("ng/mL")})
		constraint := orm.UniqueConstraint{
			Expressions:      []orm.Expr{orm.Lower("unit")},
			NullsNotDistinct: true,
			Name:             "uniq_units_nulls_distinct",
		}
		assertValid(t, constraint.Validate(ctx, db, &consProduct{}))
		create(t, db, &consProduct{})
		assertViolation(t, constraint.Validate(ctx, db, &consProduct{}), "Constraint “uniq_units_nulls_distinct” is violated.")
	})
}

// Ported from Django: tests/constraints/tests.py::UniqueConstraintTests.test_name
func TestConstraintsUniqueName(t *testing.T) {
	djangotest.EachDB(t, consModels(), func(t *testing.T, db *orm.DB) {
		djangotest.AssertConstraintExists(t, db, "constraints_consuniqueproduct", "name_color_uniq")
		djangotest.AssertConstraintExists(t, db, "constraints_consconditionproduct", "name_without_color_uniq")
	})
}

// consEachDeferrable runs fn on the databases with deferrable unique
// constraints, Django's
// skipUnlessDBFeature("supports_deferrable_unique_constraints"): PostgreSQL.
func consEachDeferrable(t *testing.T, fn func(t *testing.T, db *orm.DB)) {
	djangotest.EachDB(t, consModels(), func(t *testing.T, db *orm.DB) {
		if db.Dialect().Name() != "postgres" {
			t.Skip("Database doesn't support feature(s): supports_deferrable_unique_constraints")
		}
		fn(t, db)
	})
}

// setConstraints runs SET CONSTRAINTS name mode in the transaction of ctx.
func setConstraints(ctx context.Context, db *orm.DB, name, mode string) error {
	_, err := db.Exec(ctx, "SET CONSTRAINTS "+db.Dialect().Quote(name)+" "+mode)
	return err
}

// Ported from Django: tests/constraints/tests.py::UniqueConstraintTests.test_initially_deferred_database_constraint
//
// Go: Django's TestCase runs the test in a transaction, at whose end the
// database checks a deferred constraint. The Go test runs each swap in a
// transaction of its own.
func TestConstraintsUniqueInitiallyDeferredDatabaseConstraint(t *testing.T) {
	consEachDeferrable(t, func(t *testing.T, db *orm.DB) {
		ctx := context.Background()
		products := orm.Query[consDeferrable](db)
		obj1 := create(t, db, &consDeferrable{Name: "p1", Shelf: "front"})
		obj2 := create(t, db, &consDeferrable{Name: "p2", Shelf: "back"})
		swap := func(ctx context.Context) error {
			obj1.Name, obj2.Name = obj2.Name, obj1.Name
			if err := products.Save(ctx, obj1); err != nil {
				return err
			}
			return products.Save(ctx, obj2)
		}
		djangotest.AssertEqual(t, db.Atomic(ctx, swap), nil)
		// Behavior can be changed with SET CONSTRAINTS.
		err := db.Atomic(ctx, func(ctx context.Context) error {
			if err := setConstraints(ctx, db, "name_init_deferred_uniq", "IMMEDIATE"); err != nil {
				return err
			}
			return swap(ctx)
		})
		if !errors.Is(err, orm.ErrUniqueViolation) {
			t.Errorf("swap with the constraint immediate: error = %v, want a unique violation", err)
		}
	})
}

// Ported from Django: tests/constraints/tests.py::UniqueConstraintTests.test_initially_immediate_database_constraint
func TestConstraintsUniqueInitiallyImmediateDatabaseConstraint(t *testing.T) {
	consEachDeferrable(t, func(t *testing.T, db *orm.DB) {
		ctx := context.Background()
		products := orm.Query[consDeferrable](db)
		obj1 := create(t, db, &consDeferrable{Name: "p1", Shelf: "front"})
		obj2 := create(t, db, &consDeferrable{Name: "p2", Shelf: "back"})
		obj1.Shelf, obj2.Shelf = obj2.Shelf, obj1.Shelf
		err := db.Atomic(ctx, func(ctx context.Context) error { return products.Save(ctx, obj1) })
		if !errors.Is(err, orm.ErrUniqueViolation) {
			t.Errorf("save: error = %v, want a unique violation", err)
		}
		// Behavior can be changed with SET CONSTRAINTS.
		err = db.Atomic(ctx, func(ctx context.Context) error {
			if err := setConstraints(ctx, db, "sheld_init_immediate_uniq", "DEFERRED"); err != nil {
				return err
			}
			if err := products.Save(ctx, obj1); err != nil {
				return err
			}
			return products.Save(ctx, obj2)
		})
		djangotest.AssertEqual(t, err, nil)
	})
}

// Ported from Django: tests/constraints/tests.py::UniqueConstraintTests.test_deferrable_with_condition
// Ported from Django: tests/constraints/tests.py::UniqueConstraintTests.test_deferrable_with_include
// Ported from Django: tests/constraints/tests.py::UniqueConstraintTests.test_deferrable_with_opclasses
// Ported from Django: tests/constraints/tests.py::UniqueConstraintTests.test_deferrable_with_expressions
// Ported from Django: tests/constraints/tests.py::UniqueConstraintTests.test_invalid_defer_argument
// Ported from Django: tests/constraints/tests.py::UniqueConstraintTests.test_opclasses_and_fields_same_length
// Ported from Django: tests/constraints/tests.py::UniqueConstraintTests.test_expressions_with_opclasses
//
// Go checks the options when the model registers. A Deferrable outside the
// two constants stands in for an argument of another type. The message of
// opclasses with expressions leaves out the hint to OpClass() of
// django.contrib.postgres, which the Go port does not have.
func TestConstraintsUniqueInvalidDeferrableOptions(t *testing.T) {
	cases := []struct {
		constraint orm.UniqueConstraint
		want       string
	}{
		{
			orm.UniqueConstraint{
				Fields: []string{"age"}, Name: "name_without_color_unique",
				Condition: orm.Q("age__isnull", true), Deferrable: orm.DeferrableDeferred,
			},
			"UniqueConstraint with conditions cannot be deferred.",
		},
		{
			orm.UniqueConstraint{
				Fields: []string{"age"}, Name: "name_inc_color_color_unique",
				Include: []string{"id"}, Deferrable: orm.DeferrableDeferred,
			},
			"UniqueConstraint with include fields cannot be deferred.",
		},
		{
			orm.UniqueConstraint{
				Fields: []string{"age"}, Name: "name_text_pattern_ops_unique",
				OpClasses: []string{"text_pattern_ops"}, Deferrable: orm.DeferrableDeferred,
			},
			"UniqueConstraint with opclasses cannot be deferred.",
		},
		{
			orm.UniqueConstraint{
				Expressions: []orm.Expr{orm.F("age")}, Name: "deferred_expression_unique",
				Deferrable: orm.DeferrableDeferred,
			},
			"UniqueConstraint with expressions cannot be deferred.",
		},
		{
			orm.UniqueConstraint{Fields: []string{"age"}, Name: "name_invalid", Deferrable: orm.Deferrable(7)},
			"UniqueConstraint.deferrable must be a Deferrable instance.",
		},
		{
			orm.UniqueConstraint{Fields: []string{"age"}, Name: "uniq_opclasses", OpClasses: []string{"foo", "bar"}},
			"UniqueConstraint.fields and UniqueConstraint.opclasses must have the same number of elements.",
		},
		{
			orm.UniqueConstraint{Expressions: []orm.Expr{orm.F("age")}, Name: "test_func_opclass", OpClasses: []string{"jsonb_path_ops"}},
			"UniqueConstraint.opclasses cannot be used with expressions.",
		},
	}
	for _, tc := range cases {
		t.Run(tc.want, func(t *testing.T) {
			_, err := orm.NewRegistry().Register(&consInvalid{constraint: tc.constraint})
			assertErrorContains(t, err, tc.want)
		})
	}
}

// No Go counterpart: tests/constraints/tests.py::UniqueConstraintTests.test_invalid_include_argument
// No Go counterpart: tests/constraints/tests.py::UniqueConstraintTests.test_invalid_opclasses_argument
// No Go counterpart: tests/constraints/tests.py::UniqueConstraintTests.test_invalid_nulls_distinct_argument
//
// Go: Include and OpClasses are string slices and NullsNotDistinct is a bool,
// so another type does not compile.

// Ported from Django: tests/constraints/tests.py::UniqueConstraintTests.test_include_database_constraint
func TestConstraintsUniqueIncludeDatabaseConstraint(t *testing.T) {
	djangotest.EachDB(t, consModels(), func(t *testing.T, db *orm.DB) {
		if db.Dialect().Name() != "postgres" {
			t.Skip("Database doesn't support feature(s): supports_covering_indexes")
		}
		ctx := context.Background()
		create(t, db, &consInclude{Name: "p1", Color: consPtr("red")})
		err := db.Atomic(ctx, func(ctx context.Context) error {
			return orm.Query[consInclude](db).Create(ctx, &consInclude{Name: "p1", Color: consPtr("blue")})
		})
		if !errors.Is(err, orm.ErrUniqueViolation) {
			t.Errorf("create: error = %v, want a unique violation", err)
		}
	})
}

// Ported from Django: tests/constraints/tests.py::UniqueConstraintTests.test_requires_field_or_expression
// Ported from Django: tests/constraints/tests.py::UniqueConstraintTests.test_expressions_and_fields_mutually_exclusive
// Ported from Django: tests/constraints/tests.py::UniqueConstraintTests.test_requires_name
//
// Go checks the options when the model registers.
func TestConstraintsUniqueInvalidOptions(t *testing.T) {
	cases := []struct {
		constraint orm.UniqueConstraint
		want       string
	}{
		{orm.UniqueConstraint{Name: "name"}, "At least one field or expression is required to define a unique constraint."},
		{
			orm.UniqueConstraint{Fields: []string{"age"}, Expressions: []orm.Expr{orm.F("age")}, Name: "name"},
			"UniqueConstraint.fields and expressions are mutually exclusive.",
		},
		{orm.UniqueConstraint{Fields: []string{"age"}}, "A unique constraint must be named."},
		{orm.UniqueConstraint{Fields: []string{"missing"}, Name: "name"}, "'constraints' refers to the nonexistent field 'missing'."},
	}
	for _, tc := range cases {
		t.Run(tc.want, func(t *testing.T) {
			_, err := orm.NewRegistry().Register(&consInvalid{constraint: tc.constraint})
			assertErrorContains(t, err, tc.want)
		})
	}
}

// consInvalid declares the constraint that a test sets.
type consInvalid struct {
	ID         int64
	Age        int
	constraint orm.Constraint
}

// Meta declares the constraint of the test.
func (c consInvalid) Meta() orm.Meta {
	return orm.Meta{Constraints: []orm.Constraint{c.constraint}}
}

// consDuplicateNames declares two constraints of the same name.
type consDuplicateNames struct {
	ID int64
}

// Meta declares the two constraints.
func (consDuplicateNames) Meta() orm.Meta {
	return orm.Meta{Constraints: []orm.Constraint{
		orm.CheckConstraint{Condition: orm.Q("id__gt", 0), Name: "foo"},
		orm.CheckConstraint{Condition: orm.Q("id__lt", 100), Name: "foo"},
	}}
}

// Ported from Django: tests/check_framework/test_model_checks.py::ConstraintNameTests.test_collision_in_same_model
//
// Go reports the collision when the model registers. The other
// ConstraintNameTests are ported in checks/django_model_checks_test.go.
func TestConstraintsNameCollisionInSameModel(t *testing.T) {
	_, err := orm.NewRegistry().RegisterApp("check_framework", &consDuplicateNames{})
	assertErrorContains(t, err, "constraint name 'foo' is not unique for model check_framework.consDuplicateNames")
}

// Constraints referring to joined fields cannot be validated or created. No
// Django test exists: Django reports them with the system check models.E041.
func TestConstraintsJoinedField(t *testing.T) {
	djangotest.EachDB(t, consModels(), func(t *testing.T, db *orm.DB) {
		constraint := orm.CheckConstraint{Condition: orm.Q("consuniqueproduct_ptr__name", "x"), Name: "joined"}
		err := constraint.Validate(context.Background(), db, &consChildUniqueProduct{})
		assertErrorContains(t, err, `constraint "joined" refers to the joined field "consuniqueproduct_ptr__name"`)
	})
}

// FullClean checks Meta.Constraints after the unique checks and skips them
// for fields that failed already, and WithValidateConstraints(false) turns
// them off. No Django test exists for the Go option; the order is Django's
// full_clean.
func TestConstraintsFullClean(t *testing.T) {
	djangotest.EachDB(t, consModels(), func(t *testing.T, db *orm.DB) {
		ctx := context.Background()
		invalid := &consProduct{Price: consPtr(10), DiscountedPrice: consPtr(42), Unit: consPtr("ng/mL")}
		ve := assertViolation(t, orm.FullClean(ctx, db, invalid), "Constraint “price_gt_discounted_price” is violated.")
		djangotest.AssertEqual(t, len(ve.MessageDict()[orm.NonFieldErrors]), 1)
		assertValid(t, orm.FullClean(ctx, db, invalid, orm.WithValidateConstraints(false)))
		// A unit longer than 15 characters fails its field, which keeps the
		// unit list constraint from running on it.
		err := orm.FullClean(ctx, db, &consProduct{Unit: consPtr(strings.Repeat("x", 16))})
		ve = assertViolation(t, err, "Ensure this value has at most 15 characters")
		djangotest.AssertEqual(t, len(ve.MessageDict()[orm.NonFieldErrors]), 0)
	})
}

// A unique constraint on one field reports its error under that field, as
// Django's validate_constraints does for the code "unique". No Django test
// exists for this placement.
func TestConstraintsValidateConstraintsSingleField(t *testing.T) {
	djangotest.EachDB(t, consModels(), func(t *testing.T, db *orm.DB) {
		ctx := context.Background()
		create(t, db, &consSingleUnique{Name: "a"})
		err := orm.ValidateConstraints(ctx, db, &consSingleUnique{Name: "a"})
		ve := assertViolation(t, err, "Cons single unique with this Name already exists.")
		djangotest.AssertEqual(t, ve.MessageDict()["name"], []string{"Cons single unique with this Name already exists."})
		assertValid(t, orm.ValidateConstraints(ctx, db, &consSingleUnique{Name: "a"}, orm.WithExclude("Name")))
		// The constraint is a unique check of a model formset too.
		reg := db.Registry()
		m, _ := reg.ModelOf(&consSingleUnique{})
		djangotest.AssertEqual(t, m.UniqueChecksWithConstraints(), [][]string{{"name"}, {"id"}})
		djangotest.AssertEqual(t, m.UniqueChecks(), [][]string{{"id"}})
	})
}

// consSingleUnique declares a unique constraint on one field.
type consSingleUnique struct {
	ID   int64
	Name string `orm:"max_length=20"`
}

// Meta declares the constraint.
func (consSingleUnique) Meta() orm.Meta {
	return orm.Meta{Constraints: []orm.Constraint{orm.UniqueConstraint{Fields: []string{"name"}, Name: "single_name_uniq"}}}
}

// consIndexed declares the unique constraints that CreateTable writes as
// unique indexes.
type consIndexed struct {
	ID     int64
	Name   string `orm:"max_length=20"`
	Height *int   `orm:"null"`
	Weight *int   `orm:"null"`
}

// Meta declares a unique constraint on an expression and one on fields whose
// NULL values are equal.
func (consIndexed) Meta() orm.Meta {
	return orm.Meta{Constraints: []orm.Constraint{
		orm.UniqueConstraint{Expressions: []orm.Expr{orm.Upper("name")}, Name: "func_upper_uq"},
		orm.UniqueConstraint{Fields: []string{"height", "weight"}, Name: "constraint", NullsNotDistinct: true},
	}}
}

// CreateTable writes a unique constraint on an expression, or with
// NullsNotDistinct, as a unique index. SQLite cannot treat NULL values as
// equal, so it gets no index for that constraint, as Django does. No Django
// test exists for the table of a model; tests/schema/tests.py checks the same
// SQL through add_constraint.
func TestConstraintsCreateTableUniqueIndexes(t *testing.T) {
	djangotest.EachDB(t, []any{djangotest.App("constraints", &consIndexed{})}, func(t *testing.T, db *orm.DB) {
		ctx := context.Background()
		table := "constraints_consindexed"
		authors := orm.Query[consIndexed](db)
		djangotest.AssertConstraintExists(t, db, table, "func_upper_uq")
		djangotest.AssertEqual(t, authors.Create(ctx, &consIndexed{Name: "a"}), nil)
		if err := authors.Create(ctx, &consIndexed{Name: "A"}); !errors.Is(err, orm.ErrUniqueViolation) {
			t.Errorf("error = %v, want a unique violation", err)
		}

		djangotest.AssertEqual(t, authors.Create(ctx, &consIndexed{Name: "b", Height: consPtr(1)}), nil)
		djangotest.AssertEqual(t, authors.Create(ctx, &consIndexed{Name: "c", Weight: consPtr(1)}), nil)
		repeats := []*consIndexed{{Name: "d"}, {Name: "e", Height: consPtr(1)}, {Name: "f", Weight: consPtr(1)}}
		if db.Dialect().Name() == "sqlite" {
			djangotest.AssertConstraintNotExists(t, db, table, "constraint")
			for _, obj := range repeats {
				djangotest.AssertEqual(t, authors.Create(ctx, obj), nil)
			}
			// Model validation still finds the repeated values.
			err := orm.ValidateConstraints(ctx, db, &consIndexed{Name: "g"})
			assertViolation(t, err, "Cons indexed with this Height and Weight already exists.")
			return
		}
		djangotest.AssertConstraintExists(t, db, table, "constraint")
		for _, obj := range repeats {
			err := db.Atomic(ctx, func(ctx context.Context) error { return authors.Create(ctx, obj) })
			if !errors.Is(err, orm.ErrUniqueViolation) {
				t.Errorf("create %s: error = %v, want a unique violation", obj.Name, err)
			}
		}
	})
}
