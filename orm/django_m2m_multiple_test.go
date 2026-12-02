package orm_test

import (
	"context"
	"testing"
	"time"

	"github.com/oliverhaas/djangogo/djangotest"
	"github.com/oliverhaas/djangogo/orm"
)

// mmulCategory is tests/m2m_multiple/models.py::Category.
type mmulCategory struct {
	ID   int64
	Name string `orm:"max_length=20"`
}

// Meta orders the categories by name.
func (mmulCategory) Meta() orm.Meta { return orm.Meta{Ordering: []string{"name"}} }

// String returns the name, as Django's Category.__str__.
func (c mmulCategory) String() string { return c.Name }

// mmulArticle is tests/m2m_multiple/models.py::Article: two many-to-many
// relations to the same model, told apart by their related names.
type mmulArticle struct {
	ID                  int64
	Headline            string `orm:"max_length=50"`
	PubDate             time.Time
	PrimaryCategories   orm.M2M[mmulCategory] `orm:"related_name=primary_article_set"`
	SecondaryCategories orm.M2M[mmulCategory] `orm:"related_name=secondary_article_set"`
}

// Meta orders the articles by publication date.
func (mmulArticle) Meta() orm.Meta { return orm.Meta{Ordering: []string{"pub_date"}} }

// mmulModels returns the model list for the m2m_multiple test app.
func mmulModels() []any {
	return []any{djangotest.App("m2m_multiple", &mmulCategory{}, &mmulArticle{})}
}

// Ported from Django: tests/m2m_multiple/tests.py::M2MMultipleTests.test_multiple
func TestM2MMultiple(t *testing.T) {
	djangotest.EachDB(t, mmulModels(), func(t *testing.T, db *orm.DB) {
		ctx := context.Background()
		c1 := create(t, db, &mmulCategory{Name: "Sports"})
		c2 := create(t, db, &mmulCategory{Name: "News"})
		c3 := create(t, db, &mmulCategory{Name: "Crime"})
		c4 := create(t, db, &mmulCategory{Name: "Life"})

		add := func(a *mmulArticle, name string, cs ...*mmulCategory) {
			t.Helper()
			if err := orm.Many[mmulCategory](db, a, name).Add(ctx, cs...); err != nil {
				t.Fatal(err)
			}
		}
		a1 := create(t, db, &mmulArticle{Headline: "Parrot steals", PubDate: day(2005, time.November, 27)})
		add(a1, "primary_categories", c2, c3)
		add(a1, "secondary_categories", c4)
		a2 := create(t, db, &mmulArticle{Headline: "Parrot runs", PubDate: day(2005, time.November, 28)})
		add(a2, "primary_categories", c1, c2)
		add(a2, "secondary_categories", c4)

		name := func(c mmulCategory) string { return c.Name }
		categories := func(a *mmulArticle, rel string) *orm.QuerySet[mmulCategory] {
			return orm.Many[mmulCategory](db, a, rel).QuerySet()
		}
		djangotest.AssertQuerySetEqual(t, categories(a1, "primary_categories"), []string{"Crime", "News"}, name)
		djangotest.AssertQuerySetEqual(t, categories(a2, "primary_categories"), []string{"News", "Sports"}, name)
		djangotest.AssertQuerySetEqual(t, categories(a1, "secondary_categories"), []string{"Life"}, name)

		headline := func(a mmulArticle) string { return a.Headline }
		articles := func(c *mmulCategory, rel string) *orm.QuerySet[mmulArticle] {
			return orm.Many[mmulArticle](db, c, rel).QuerySet()
		}
		djangotest.AssertQuerySetEqual(t, articles(c1, "primary_article_set"), []string{"Parrot runs"}, headline)
		djangotest.AssertQuerySetEqual(t, articles(c1, "secondary_article_set"), []string{}, headline)
		djangotest.AssertQuerySetEqual(t, articles(c2, "primary_article_set"),
			[]string{"Parrot steals", "Parrot runs"}, headline)
		djangotest.AssertQuerySetEqual(t, articles(c2, "secondary_article_set"), []string{}, headline)
		djangotest.AssertQuerySetEqual(t, articles(c3, "primary_article_set"), []string{"Parrot steals"}, headline)
		djangotest.AssertQuerySetEqual(t, articles(c3, "secondary_article_set"), []string{}, headline)
		djangotest.AssertQuerySetEqual(t, articles(c4, "primary_article_set"), []string{}, headline)
		djangotest.AssertQuerySetEqual(t, articles(c4, "secondary_article_set"),
			[]string{"Parrot steals", "Parrot runs"}, headline)
	})
}
