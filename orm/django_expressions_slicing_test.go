package orm_test

import (
	"context"
	"strings"
	"testing"

	"github.com/oliverhaas/djangogo/djangotest"
	"github.com/oliverhaas/djangogo/orm"
)

// expText is Django's expressions.Text.
type expText struct {
	ID   int64
	Name string `orm:"type=text"`
}

// expSliceCase is a slice of F("name") and the value it makes of "Example
// Inc.", a row of _test_slicing_of_f_expressions.
type expSliceCase struct {
	name string
	expr orm.Expr
	want string
}

// expSliceCases returns the cases of Django's _test_slicing_of_f_expressions.
// Go has no index operator: Slice(start, stop) is [start:stop],
// SliceFrom(start) is [start:] and Index(i) is [i].
func expSliceCases() []expSliceCase {
	return []expSliceCase{
		{"[:]", orm.F("name").SliceFrom(0), "Example Inc."},
		{"[:7]", orm.F("name").Slice(0, 7), "Example"},
		{"[:6][:5]", orm.F("name").Slice(0, 6).Slice(0, 5), "Examp"},
		{"[0]", orm.F("name").Index(0), "E"},
		{"[13]", orm.F("name").Index(13), ""},
		{"[8:]", orm.F("name").SliceFrom(8), "Inc."},
		{"[0:15]", orm.F("name").Slice(0, 15), "Example Inc."},
		{"[2:7]", orm.F("name").Slice(2, 7), "ample"},
		{"[1:][:3]", orm.F("name").SliceFrom(1).Slice(0, 3), "xam"},
		{"[2:2]", orm.F("name").Slice(2, 2), ""},
	}
}

// expSlicingOfF runs the cases of expSliceCases on the row of T named
// "Example Inc.". A string field cannot hold an expression, so each case
// updates the row with it, as Django's save(update_fields=["name"]) does,
// and reads the name back.
func expSlicingOfF[T any](t *testing.T, db *orm.DB, id func(T) int64, name func(T) string) {
	t.Helper()
	ctx := context.Background()
	obj, err := orm.Query[T](db).Get(ctx, "name", "Example Inc.")
	if err != nil {
		t.Fatalf("Get: %v", err)
	}
	row := orm.Query[T](db).Filter("pk", id(obj))
	for _, tc := range expSliceCases() {
		t.Run(tc.name, func(t *testing.T) {
			t.Cleanup(func() {
				if _, err := row.Update(ctx, "name", "Example Inc."); err != nil {
					t.Errorf("restore: %v", err)
				}
			})
			if _, err := row.Update(ctx, "name", tc.expr); err != nil {
				t.Fatalf("Update: %v", err)
			}
			got, err := row.Get(ctx)
			if err != nil {
				t.Fatalf("Get: %v", err)
			}
			if name(got) != tc.want {
				t.Errorf("name = %q, want %q", name(got), tc.want)
			}
		})
	}
}

// Ported from Django: tests/expressions/tests.py::BasicExpressionsTests.test_slicing_of_f_expressions_charfield
func TestExpressionsSlicingOfFExpressionsCharField(t *testing.T) {
	djangotest.EachDB(t, expModels(), func(t *testing.T, db *orm.DB) {
		expSetUpBasic(t, db)
		expSlicingOfF(t, db, func(c expCompany) int64 { return c.ID }, expCompanyName)
	})
}

// Ported from Django: tests/expressions/tests.py::BasicExpressionsTests.test_slicing_of_f_expressions_textfield
func TestExpressionsSlicingOfFExpressionsTextField(t *testing.T) {
	djangotest.EachDB(t, expModels(), func(t *testing.T, db *orm.DB) {
		expSetUpBasic(t, db)
		companies, err := orm.Query[expCompany](db).All(context.Background())
		if err != nil {
			t.Fatalf("All: %v", err)
		}
		texts := make([]*expText, len(companies))
		for i, c := range companies {
			texts[i] = &expText{Name: c.Name}
		}
		if err := orm.Query[expText](db).BulkCreate(context.Background(), texts); err != nil {
			t.Fatalf("BulkCreate: %v", err)
		}
		expSlicingOfF(t, db, func(x expText) int64 { return x.ID }, func(x expText) string { return x.Name })
	})
}

// Ported from Django: tests/expressions/tests.py::BasicExpressionsTests.test_slicing_of_f_expressions_with_annotate
func TestExpressionsSlicingOfFExpressionsWithAnnotate(t *testing.T) {
	djangotest.EachDB(t, expModels(), func(t *testing.T, db *orm.DB) {
		expSetUpBasic(t, db)
		qs := orm.Query[expCompany](db).Annotate(
			"first_three", orm.F("name").Slice(0, 3),
			"after_three", orm.F("name").SliceFrom(3),
			"random_four", orm.F("name").Slice(2, 5),
			"first_letter_slice", orm.F("name").Slice(0, 1),
			"first_letter_index", orm.F("name").Index(0),
		).OrderBy("name")
		tests := []struct {
			annotation string
			want       []any
		}{
			{"first_three", []any{"Exa", "Foo", "Tes"}},
			{"after_three", []any{"mple Inc.", "bar Ltd.", "t GmbH"}},
			{"random_four", []any{"amp", "oba", "st "}},
			{"first_letter_slice", []any{"E", "F", "T"}},
			{"first_letter_index", []any{"E", "F", "T"}},
		}
		for _, tc := range tests {
			t.Run(tc.annotation, func(t *testing.T) {
				assertFlat(t, qs.ValuesList(tc.annotation), tc.want)
			})
		}
	})
}

// Ported from Django: tests/expressions/tests.py::BasicExpressionsTests.test_slicing_of_f_expression_with_annotated_expression
func TestExpressionsSlicingOfFExpressionWithAnnotatedExpression(t *testing.T) {
	djangotest.EachDB(t, expModels(), func(t *testing.T, db *orm.DB) {
		expSetUpBasic(t, db)
		qs := orm.Query[expCompany](db).Annotate(
			"new_name", orm.Case(orm.When{
				Cond: orm.Q("based_in_eu", true),
				Then: orm.Concat(orm.Value("EU:"), orm.F("name")),
			}).Default(orm.F("name")),
			"first_two", orm.F("new_name").Slice(0, 3),
		).OrderBy("name")
		assertFlat(t, qs.ValuesList("first_two"), []any{"Exa", "EU:", "Tes"})
	})
}

// expSliceError checks that the query with the annotation e fails with an
// error that contains want.
func expSliceError(t *testing.T, db *orm.DB, e orm.Expr, want string) {
	t.Helper()
	_, err := orm.Query[expCompany](db).Annotate("sliced", e).All(context.Background())
	if err == nil || !strings.Contains(err.Error(), want) {
		t.Errorf("error = %v, want it to contain %q", err, want)
	}
}

// Ported from Django: tests/expressions/tests.py::BasicExpressionsTests.test_slicing_of_f_expressions_with_negative_index
//
// Go: Django raises in F.__getitem__. The Expr holds the error, and the
// query that uses it fails, as for the other constructors.
func TestExpressionsSlicingOfFExpressionsWithNegativeIndex(t *testing.T) {
	djangotest.EachDB(t, expModels(), func(t *testing.T, db *orm.DB) {
		const msg = "negative indexing is not supported"
		for name, e := range map[string]orm.Expr{
			"[0:-4]": orm.F("name").Slice(0, -4),
			"[-4:0]": orm.F("name").Slice(-4, 0),
			"[-4:]":  orm.F("name").SliceFrom(-4),
			"[-5]":   orm.F("name").Index(-5),
		} {
			t.Run(name, func(t *testing.T) { expSliceError(t, db, e, msg) })
		}
	})
}

// Ported from Django: tests/expressions/tests.py::BasicExpressionsTests.test_slicing_of_f_expressions_with_slice_stop_less_than_slice_start
func TestExpressionsSlicingOfFExpressionsWithSliceStopLessThanSliceStart(t *testing.T) {
	djangotest.EachDB(t, expModels(), func(t *testing.T, db *orm.DB) {
		expSliceError(t, db, orm.F("name").Slice(4, 2), "slice stop must be greater than slice start")
	})
}

// No Go counterpart: tests/expressions/tests.py::BasicExpressionsTests.test_slicing_of_f_expressions_with_invalid_type
// and tests/expressions/tests.py::BasicExpressionsTests.test_slicing_of_f_expressions_with_step:
// Slice, SliceFrom and Index
// take int indexes and no step.

// Ported from Django: tests/expressions/tests.py::BasicExpressionsTests.test_slicing_of_f_unsupported_field
func TestExpressionsSlicingOfFUnsupportedField(t *testing.T) {
	djangotest.EachDB(t, expModels(), func(t *testing.T, db *orm.DB) {
		_, err := orm.Query[expCompany](db).Update(context.Background(), "num_chairs", orm.F("num_chairs").Slice(0, 4))
		if err == nil || !strings.Contains(err.Error(), "does not support slicing") {
			t.Errorf("error = %v, want it to contain %q", err, "does not support slicing")
		}
	})
}
