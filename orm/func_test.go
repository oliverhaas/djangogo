package orm_test

import (
	"context"
	"testing"

	"github.com/oliverhaas/djangogo/djangotest"
	"github.com/oliverhaas/djangogo/orm"
)

// TestFuncRawSQLGo checks the Go side of Func and RawSQL that the ported
// Django tests do not reach: the parameters of RawSQL, the Go type of its
// value, Output, and the errors of invalid arguments.
func TestFuncRawSQLGo(t *testing.T) {
	djangotest.EachDB(t, anAllModels(), func(t *testing.T, db *orm.DB) {
		anCreateCompanies(t, db)
		ctx := context.Background()
		qs := orm.Query[anCompany](db).Filter("name", "Apple")
		flat := func(t *testing.T, e orm.Expr) any {
			t.Helper()
			got, err := qs.Annotate("v", e).ValuesList("v").Flat(ctx)
			if err != nil {
				t.Fatalf("Flat: %v", err)
			}
			if len(got) != 1 {
				t.Fatalf("got %d rows, want 1", len(got))
			}
			return got[0]
		}
		t.Run("integer is int64", func(t *testing.T) {
			djangotest.AssertEqual(t, flat(t, orm.RawSQL("1")), any(int64(1)))
		})
		t.Run("parameters in order", func(t *testing.T) {
			djangotest.AssertEqual(t, flat(t, orm.RawSQL("? - ?", 50, 8)), any(int64(42)))
		})
		t.Run("question mark in a string", func(t *testing.T) {
			djangotest.AssertEqual(t, flat(t, orm.RawSQL("'?' || ?", "x")), any("?x"))
		})
		t.Run("Output", func(t *testing.T) {
			djangotest.AssertEqual(t, flat(t, orm.RawSQL("7").Output(orm.KindFloat)), any(float64(7)))
		})
		t.Run("text param of Func", func(t *testing.T) {
			djangotest.AssertEqual(t, flat(t, orm.Func("UPPER", orm.Value("abc"))), any("ABC"))
		})
		for name, tc := range map[string]struct {
			e    orm.Expr
			want string
		}{
			"too few values":      {orm.RawSQL("? + ?", 1), "has 2 parameters and gets 1 values"},
			"invalid name":        {orm.Func("LOWER(name); --"), "invalid function name"},
			"SetReturning on Sum": {orm.Sum("id").SetReturning(), "SetReturning applies to Func only"},
			"Output on Lower":     {orm.Lower("name").Output(orm.KindText), "Output applies to Func, RawSQL"},
		} {
			t.Run(name, func(t *testing.T) {
				_, err := qs.Annotate("v", tc.e).ValuesList("v").Flat(ctx)
				assertErrorContains(t, err, tc.want)
			})
		}
	})
}
