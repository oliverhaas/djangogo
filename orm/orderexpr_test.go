package orm_test

import (
	"context"
	"testing"

	"github.com/oliverhaas/djangogo/djangotest"
	"github.com/oliverhaas/djangogo/orm"
)

// An OrderBy expression orders a query, an index or a unique constraint. As
// a value, such as an annotation, it fails with an error and not with
// invalid SQL.
func TestOrderByExpressionOutsideOrdering(t *testing.T) {
	djangotest.EachDB(t, ordModels(), func(t *testing.T, db *orm.DB) {
		ordSetUp(t, db)
		_, err := orm.Query[ordArticle](db).Annotate("ordered", orm.OrderBy(orm.F("headline").Desc())).All(context.Background())
		const msg = "orm: an OrderBy expression applies to OrderBy and to the expressions of an index or a unique constraint only"
		if err == nil || err.Error() != msg {
			t.Errorf("got error %v, want %q", err, msg)
		}
	})
}

// Ordered returns the OrderExpr that OrderBy took.
func TestExprOrdered(t *testing.T) {
	o, ok := orm.OrderBy(orm.F("headline").Desc()).Ordered()
	name, isField := o.Expr().FieldName()
	if !ok || !o.Descending() || !isField || name != "headline" {
		t.Errorf("Ordered() = %v, %v, want the descending headline", o, ok)
	}
	if _, ok := orm.F("headline").Ordered(); ok {
		t.Error("Ordered() of F reports an OrderBy")
	}
}
