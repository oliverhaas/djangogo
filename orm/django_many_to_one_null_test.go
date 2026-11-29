package orm_test

import (
	"context"
	"errors"
	"fmt"
	"testing"

	"github.com/oliverhaas/djangogo/djangotest"
	"github.com/oliverhaas/djangogo/orm"
)

// Models ported from Django's tests/many_to_one_null/models.py.

// m2onReporter is tests/many_to_one_null/models.py::Reporter.
type m2onReporter struct {
	ID   int64
	Name string `orm:"max_length=30"`
}

// m2onArticle is tests/many_to_one_null/models.py::Article.
type m2onArticle struct {
	ID       int64
	Headline string               `orm:"max_length=100"`
	Reporter orm.FK[m2onReporter] `orm:"null;on_delete=set_null"`
}

// Meta orders articles by headline, as Django's Article does.
func (m2onArticle) Meta() orm.Meta { return orm.Meta{Ordering: []string{"headline"}} }

// String returns the headline, Django's Article.__str__.
func (a m2onArticle) String() string { return a.Headline }

// m2onCar is tests/many_to_one_null/models.py::Car.
type m2onCar struct {
	ID   int64
	Make *string `orm:"max_length=100;null;unique"`
}

// m2onDriver is tests/many_to_one_null/models.py::Driver.
type m2onDriver struct {
	ID  int64
	Car orm.FK[m2onCar] `orm:"null;on_delete=set_null;to_field=make;related_name=drivers"`
}

// m2onModels returns the models of the many_to_one_null app.
func m2onModels() []any {
	return []any{djangotest.App("many_to_one_null",
		&m2onReporter{}, &m2onArticle{}, &m2onCar{}, &m2onDriver{},
	)}
}

// m2onFixture holds the rows of ManyToOneNullTests.setUpTestData.
type m2onFixture struct {
	r, r2         *m2onReporter
	a, a2, a3, a4 *m2onArticle
}

// m2onSetUp creates the rows of ManyToOneNullTests.setUpTestData.
func m2onSetUp(t *testing.T, db *orm.DB) *m2onFixture {
	t.Helper()
	ctx := context.Background()
	f := &m2onFixture{}
	f.r = create(t, db, &m2onReporter{Name: "John Smith"})
	f.a = create(t, db, &m2onArticle{Headline: "First", Reporter: fkTo[m2onReporter](f.r.ID)})
	f.a2 = &m2onArticle{Headline: "Second"}
	if err := orm.RelatedSet[m2onArticle](db, f.r, "m2onarticle_set").Create(ctx, f.a2); err != nil {
		t.Fatalf("Create a2: %v", err)
	}
	f.a3 = create(t, db, &m2onArticle{Headline: "Third"})
	f.r2 = create(t, db, &m2onReporter{Name: "Paul Jones"})
	f.a4 = &m2onArticle{Headline: "Fourth"}
	if err := orm.RelatedSet[m2onArticle](db, f.r2, "m2onarticle_set").Create(ctx, f.a4); err != nil {
		t.Fatalf("Create a4: %v", err)
	}
	return f
}

// m2onArticles returns the manager of the articles of reporter.
func m2onArticles(db *orm.DB, reporter *m2onReporter) *orm.RelatedManager[m2onArticle] {
	return orm.RelatedSet[m2onArticle](db, reporter, "m2onarticle_set")
}

// m2onHeadlines asserts that qs holds the articles with the given
// headlines, in order.
func m2onHeadlines(t *testing.T, qs *orm.QuerySet[m2onArticle], want ...string) {
	t.Helper()
	djangotest.AssertQuerySetEqual(t, qs, want, func(a m2onArticle) string { return a.Headline })
}

// Ported from Django: tests/many_to_one_null/tests.py::ManyToOneNullTests.test_get_related
func TestManyToOneNullGetRelated(t *testing.T) {
	djangotest.EachDB(t, m2onModels(), func(t *testing.T, db *orm.DB) {
		f := m2onSetUp(t, db)
		r, err := f.a.Reporter.Fetch(context.Background(), db)
		if err != nil {
			t.Fatalf("Fetch: %v", err)
		}
		djangotest.AssertEqual(t, r.ID, f.r.ID)
	})
}

// Ported from Django: tests/many_to_one_null/tests.py::ManyToOneNullTests.test_created_via_related_set
func TestManyToOneNullCreatedViaRelatedSet(t *testing.T) {
	djangotest.EachDB(t, m2onModels(), func(t *testing.T, db *orm.DB) {
		f := m2onSetUp(t, db)
		r, err := f.a2.Reporter.Fetch(context.Background(), db)
		if err != nil {
			t.Fatalf("Fetch: %v", err)
		}
		djangotest.AssertEqual(t, r.ID, f.r.ID)
	})
}

// Ported from Django: tests/many_to_one_null/tests.py::ManyToOneNullTests.test_related_set
func TestManyToOneNullRelatedSet(t *testing.T) {
	djangotest.EachDB(t, m2onModels(), func(t *testing.T, db *orm.DB) {
		f := m2onSetUp(t, db)
		articles := m2onArticles(db, f.r)
		m2onHeadlines(t, articles.QuerySet(), "First", "Second")
		m2onHeadlines(t, articles.Filter("headline__startswith", "Fir"), "First")
		djangotest.AssertEqual(t, mustCount(t, articles.QuerySet()), int64(2))
	})
}

// Django reads a3.reporter as None; the Go relation reports no key.
//
// Ported from Django: tests/many_to_one_null/tests.py::ManyToOneNullTests.test_created_without_related
func TestManyToOneNullCreatedWithoutRelated(t *testing.T) {
	djangotest.EachDB(t, m2onModels(), func(t *testing.T, db *orm.DB) {
		ctx := context.Background()
		f := m2onSetUp(t, db)
		djangotest.AssertEqual(t, f.a3.Reporter.Key(), nil)
		a3, err := orm.Query[m2onArticle](db).Get(ctx, "pk", f.a3.ID)
		if err != nil {
			t.Fatalf("Get: %v", err)
		}
		djangotest.AssertEqual(t, a3.Reporter.Key(), nil)
		if _, err := a3.Reporter.Fetch(ctx, db); !errors.Is(err, orm.ErrDoesNotExist) {
			t.Errorf("Fetch error = %v, want ErrDoesNotExist", err)
		}
		m2onHeadlines(t, orm.Query[m2onArticle](db).Filter("reporter__isnull", true), "Third")
		m2onHeadlines(t, orm.Query[m2onArticle](db).Filter("reporter", nil), "Third")

		articles := m2onArticles(db, f.r)
		m2onHeadlines(t, articles.QuerySet(), "First", "Second")
		if err := articles.Add(ctx, &a3); err != nil {
			t.Fatalf("Add: %v", err)
		}
		m2onHeadlines(t, articles.QuerySet(), "First", "Second", "Third")
		if err := articles.Remove(ctx, &a3); err != nil {
			t.Fatalf("Remove: %v", err)
		}
		m2onHeadlines(t, articles.QuerySet(), "First", "Second")
		m2onHeadlines(t, orm.Query[m2onArticle](db).Filter("reporter__isnull", true), "Third")
	})
}

// Ported from Django: tests/many_to_one_null/tests.py::ManyToOneNullTests.test_remove_from_wrong_set
func TestManyToOneNullRemoveFromWrongSet(t *testing.T) {
	djangotest.EachDB(t, m2onModels(), func(t *testing.T, db *orm.DB) {
		f := m2onSetUp(t, db)
		m2onHeadlines(t, m2onArticles(db, f.r2).QuerySet(), "Fourth")
		err := m2onArticles(db, f.r).Remove(context.Background(), f.a4)
		if !errors.Is(err, orm.ErrDoesNotExist) {
			t.Errorf("Remove error = %v, want ErrDoesNotExist", err)
		}
		m2onHeadlines(t, m2onArticles(db, f.r2).QuerySet(), "Fourth")
	})
}

// Ported from Django: tests/many_to_one_null/tests.py::ManyToOneNullTests.test_set
func TestManyToOneNullSet(t *testing.T) {
	djangotest.EachDB(t, m2onModels(), func(t *testing.T, db *orm.DB) {
		ctx := context.Background()
		f := m2onSetUp(t, db)
		articles := m2onArticles(db, f.r2)
		if err := articles.Set(ctx, []*m2onArticle{f.a2, f.a3}); err != nil {
			t.Fatalf("Set: %v", err)
		}
		m2onHeadlines(t, articles.QuerySet(), "Second", "Third")
		if err := articles.Set(ctx, []*m2onArticle{f.a3, f.a4}, orm.SetClear()); err != nil {
			t.Fatalf("Set clear: %v", err)
		}
		m2onHeadlines(t, articles.QuerySet(), "Fourth", "Third")
		if err := articles.Set(ctx, nil); err != nil {
			t.Fatalf("Set empty: %v", err)
		}
		m2onHeadlines(t, articles.QuerySet())
		m2onHeadlines(t, orm.Query[m2onArticle](db).Filter("reporter__isnull", true), "Fourth", "Second", "Third")
	})
}

// Ported from Django: tests/many_to_one_null/tests.py::ManyToOneNullTests.test_set_clear_non_bulk
func TestManyToOneNullSetClearNonBulk(t *testing.T) {
	djangotest.EachDB(t, m2onModels(), func(t *testing.T, db *orm.DB) {
		f := m2onSetUp(t, db)
		// 2 queries to clear, 1 to add, and 1 to select the objects.
		djangotest.AssertNumQueries(t, db, 4, func() {
			err := m2onArticles(db, f.r).Set(context.Background(), []*m2onArticle{f.a}, orm.Bulk(false), orm.SetClear())
			if err != nil {
				t.Fatalf("Set: %v", err)
			}
		})
	})
}

// Ported from Django: tests/many_to_one_null/tests.py::ManyToOneNullTests.test_assign_clear_related_set
func TestManyToOneNullAssignClearRelatedSet(t *testing.T) {
	djangotest.EachDB(t, m2onModels(), func(t *testing.T, db *orm.DB) {
		ctx := context.Background()
		f := m2onSetUp(t, db)
		if err := m2onArticles(db, f.r2).Set(ctx, []*m2onArticle{f.a2, f.a3}); err != nil {
			t.Fatalf("Set: %v", err)
		}
		m2onHeadlines(t, m2onArticles(db, f.r2).QuerySet(), "Second", "Third")
		if err := m2onArticles(db, f.r).Clear(ctx); err != nil {
			t.Fatalf("Clear: %v", err)
		}
		m2onHeadlines(t, m2onArticles(db, f.r).QuerySet())
		m2onHeadlines(t, orm.Query[m2onArticle](db).Filter("reporter__isnull", true), "First", "Fourth")
	})
}

// Django passes the queryset to set(), which evaluates it before it clears
// (#19816); Set takes objects, so the port evaluates the queryset first.
//
// Ported from Django: tests/many_to_one_null/tests.py::ManyToOneNullTests.test_assign_with_queryset
func TestManyToOneNullAssignWithQueryset(t *testing.T) {
	djangotest.EachDB(t, m2onModels(), func(t *testing.T, db *orm.DB) {
		ctx := context.Background()
		f := m2onSetUp(t, db)
		articles := m2onArticles(db, f.r2)
		if err := articles.Set(ctx, []*m2onArticle{f.a2, f.a3}); err != nil {
			t.Fatalf("Set: %v", err)
		}
		qs := articles.Filter("headline", "Second")
		rows := mustAll(t, qs)
		objs := make([]*m2onArticle, len(rows))
		for i := range rows {
			objs[i] = &rows[i]
		}
		if err := articles.Set(ctx, objs); err != nil {
			t.Fatalf("Set: %v", err)
		}
		djangotest.AssertEqual(t, mustCount(t, articles.QuerySet()), int64(1))
		djangotest.AssertEqual(t, mustCount(t, qs), int64(1))
	})
}

// Ported from Django: tests/many_to_one_null/tests.py::ManyToOneNullTests.test_add_efficiency
func TestManyToOneNullAddEfficiency(t *testing.T) {
	djangotest.EachDB(t, m2onModels(), func(t *testing.T, db *orm.DB) {
		r := create(t, db, &m2onReporter{})
		articles := make([]*m2onArticle, 3)
		for i := range articles {
			articles[i] = create(t, db, &m2onArticle{})
		}
		djangotest.AssertNumQueries(t, db, 1, func() {
			if err := m2onArticles(db, r).Add(context.Background(), articles...); err != nil {
				t.Fatalf("Add: %v", err)
			}
		})
		djangotest.AssertEqual(t, mustCount(t, m2onArticles(db, r).QuerySet()), int64(3))
	})
}

// Ported from Django: tests/many_to_one_null/tests.py::ManyToOneNullTests.test_clear_efficiency
func TestManyToOneNullClearEfficiency(t *testing.T) {
	djangotest.EachDB(t, m2onModels(), func(t *testing.T, db *orm.DB) {
		ctx := context.Background()
		r := create(t, db, &m2onReporter{})
		for range 3 {
			if err := m2onArticles(db, r).Create(ctx, &m2onArticle{}); err != nil {
				t.Fatalf("Create: %v", err)
			}
		}
		djangotest.AssertNumQueries(t, db, 1, func() {
			if err := m2onArticles(db, r).Clear(ctx); err != nil {
				t.Fatalf("Clear: %v", err)
			}
		})
		djangotest.AssertEqual(t, mustCount(t, m2onArticles(db, r).QuerySet()), int64(0))
	})
}

// Ported from Django: tests/many_to_one_null/tests.py::ManyToOneNullTests.test_related_null_to_field
func TestManyToOneNullRelatedNullToField(t *testing.T) {
	djangotest.EachDB(t, m2onModels(), func(t *testing.T, db *orm.DB) {
		c1 := create(t, db, &m2onCar{})
		d1 := create(t, db, &m2onDriver{})
		djangotest.AssertEqual(t, d1.Car.Key(), nil)
		djangotest.AssertNumQueries(t, db, 0, func() {
			djangotest.AssertEqual(t, len(mustAll(t, orm.Related[m2onDriver](db, c1, "drivers"))), 0)
		})
	})
}

// Ported from Django: tests/many_to_one_null/tests.py::ManyToOneNullTests.test_unsaved
func TestManyToOneNullUnsaved(t *testing.T) {
	djangotest.EachDB(t, m2onModels(), func(t *testing.T, db *orm.DB) {
		ford := "Ford"
		_, err := orm.Related[m2onDriver](db, &m2onCar{Make: &ford}, "drivers").All(context.Background())
		assertErrorContains(t, err,
			"'m2onCar' instance needs to have a primary key value before this relationship can be used")
	})
}

// Ported from Django: tests/many_to_one_null/tests.py::ManyToOneNullTests.test_related_null_to_field_related_managers
func TestManyToOneNullRelatedNullToFieldRelatedManagers(t *testing.T) {
	djangotest.EachDB(t, m2onModels(), func(t *testing.T, db *orm.DB) {
		ctx := context.Background()
		car := create(t, db, &m2onCar{})
		driver := create(t, db, &m2onDriver{})
		drivers := orm.RelatedSet[m2onDriver](db, car, "drivers")
		msg := fmt.Sprintf(`"<m2onCar: m2onCar object (%d)>" needs to have a value for field "make" before this relationship can be used`, car.ID)

		assertErrorContains(t, drivers.Add(ctx, driver), msg)
		assertErrorContains(t, drivers.Create(ctx, &m2onDriver{}), msg)
		_, _, err := drivers.GetOrCreate(ctx, nil)
		assertErrorContains(t, err, msg)
		_, _, err = drivers.UpdateOrCreate(ctx, nil)
		assertErrorContains(t, err, msg)
		assertErrorContains(t, drivers.Remove(ctx, driver), msg)
		assertErrorContains(t, drivers.Clear(ctx), msg)
		assertErrorContains(t, drivers.Set(ctx, []*m2onDriver{driver}), msg)

		djangotest.AssertNumQueries(t, db, 0, func() {
			djangotest.AssertEqual(t, mustCount(t, drivers.QuerySet()), int64(0))
		})
	})
}
