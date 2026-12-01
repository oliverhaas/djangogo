package orm_test

import (
	"context"
	"testing"

	"github.com/oliverhaas/djangogo/djangotest"
	"github.com/oliverhaas/djangogo/orm"
)

// ctDumbCategory is Django's queries.DumbCategory.
type ctDumbCategory struct {
	ID int64
}

// ctProxyCategory is Django's queries.ProxyCategory.
type ctProxyCategory struct{ ctDumbCategory }

// Meta makes ctProxyCategory a proxy model.
func (ctProxyCategory) Meta() orm.Meta { return orm.Meta{Proxy: true} }

// ctNamedCategory is Django's queries.NamedCategory, a multi-table child of
// DumbCategory.
type ctNamedCategory struct {
	ctDumbCategory
	Name string `orm:"max_length=10"`
}

// ctModels returns the models of the ContainsTests.
func ctModels() []any {
	return []any{djangotest.App("queries", &ctDumbCategory{}, &ctProxyCategory{}, &ctNamedCategory{})}
}

// ctSetUp creates the rows of ContainsTests.setUpTestData.
func ctSetUp(t *testing.T, db *orm.DB) (category *ctDumbCategory, proxyCategory *ctProxyCategory) {
	t.Helper()
	return create(t, db, &ctDumbCategory{}), create(t, db, &ctProxyCategory{})
}

// Ported from Django: tests/queries/test_contains.py::ContainsTests.test_unsaved_obj
func TestContainsUnsavedObj(t *testing.T) {
	djangotest.EachDB(t, ctModels(), func(t *testing.T, db *orm.DB) {
		_, err := orm.Query[ctDumbCategory](db).Contains(context.Background(), &ctDumbCategory{})
		assertErrorContains(t, err, "QuerySet.contains() cannot be used on unsaved objects.")
	})
}

// Ported from Django: tests/queries/test_contains.py::ContainsTests.test_obj_type
func TestContainsObjType(t *testing.T) {
	djangotest.EachDB(t, ctModels(), func(t *testing.T, db *orm.DB) {
		_, err := orm.Query[ctDumbCategory](db).Contains(context.Background(), struct{}{})
		assertErrorContains(t, err, "'obj' must be a model instance.")
	})
}

// No Go counterpart: tests/queries/test_contains.py::ContainsTests.test_values
// (ValuesQuerySet and ValuesListQuerySet have no Contains method).

// Ported from Django: tests/queries/test_contains.py::ContainsTests.test_basic
func TestContainsBasic(t *testing.T) {
	djangotest.EachDB(t, ctModels(), func(t *testing.T, db *orm.DB) {
		ctx := context.Background()
		category, _ := ctSetUp(t, db)
		for range 2 {
			djangotest.AssertNumQueries(t, db, 1, func() {
				ok, err := orm.Query[ctDumbCategory](db).Contains(ctx, category)
				if err != nil || !ok {
					t.Fatalf("Contains = %v, %v, want true", ok, err)
				}
			})
		}
	})
}

// Ported from Django: tests/queries/test_contains.py::ContainsTests.test_evaluated_queryset
//
// Go: a queryset holds no result cache; the loaded rows of a prefetched
// relation are the one cache that Contains reads.
func TestContainsEvaluatedQueryset(t *testing.T) {
	djangotest.EachDB(t, prModels(), func(t *testing.T, db *orm.DB) {
		ctx := context.Background()
		f := prSetUp(t, db)
		books := mustAll(t, orm.Query[prBook](db).Filter("pk", f.book1.ID).PrefetchRelated("authors"))
		authors := orm.Many[prAuthor](db, &books[0], "authors")
		djangotest.AssertNumQueries(t, db, 0, func() {
			for _, tc := range []struct {
				author *prAuthor
				want   bool
			}{{f.author1, true}, {f.author4, false}} {
				ok, err := authors.QuerySet().Contains(ctx, tc.author)
				if err != nil || ok != tc.want {
					t.Fatalf("Contains(%s) = %v, %v, want %v", tc.author.Name, ok, err, tc.want)
				}
			}
		})
	})
}

// Ported from Django: tests/queries/test_contains.py::ContainsTests.test_proxy_model
func TestContainsProxyModel(t *testing.T) {
	djangotest.EachDB(t, ctModels(), func(t *testing.T, db *orm.DB) {
		ctx := context.Background()
		category, proxyCategory := ctSetUp(t, db)
		djangotest.AssertNumQueries(t, db, 1, func() {
			ok, err := orm.Query[ctDumbCategory](db).Contains(ctx, proxyCategory)
			if err != nil || !ok {
				t.Fatalf("Contains(proxy) = %v, %v, want true", ok, err)
			}
		})
		djangotest.AssertNumQueries(t, db, 1, func() {
			ok, err := orm.Query[ctProxyCategory](db).Contains(ctx, category)
			if err != nil || !ok {
				t.Fatalf("proxy Contains(category) = %v, %v, want true", ok, err)
			}
		})
	})
}

// Ported from Django: tests/queries/test_contains.py::ContainsTests.test_wrong_model
func TestContainsWrongModel(t *testing.T) {
	djangotest.EachDB(t, ctModels(), func(t *testing.T, db *orm.DB) {
		ctSetUp(t, db)
		named := &ctNamedCategory{Name: "category"}
		djangotest.AssertNumQueries(t, db, 0, func() {
			ok, err := orm.Query[ctDumbCategory](db).Contains(context.Background(), named)
			if err != nil || ok {
				t.Fatalf("Contains(named) = %v, %v, want false", ok, err)
			}
		})
	})
}
