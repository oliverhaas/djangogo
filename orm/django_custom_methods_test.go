package orm_test

import (
	"context"
	"testing"
	"time"

	"github.com/oliverhaas/djangogo/djangotest"
	"github.com/oliverhaas/djangogo/orm"
)

// cmArticle is tests/custom_methods/models.py::Article.
type cmArticle struct {
	ID       int64
	Headline string `orm:"max_length=100"`
	PubDate  orm.Date
}

// String returns the headline, as Django's Article.__str__.
func (a cmArticle) String() string { return a.Headline }

// WasPublishedToday reports whether the article was published today.
func (a cmArticle) WasPublishedToday() bool {
	now := time.Now()
	return a.PubDate == orm.NewDate(now.Year(), now.Month(), now.Day())
}

// ArticlesFromSameDay1 returns the other articles of the publication day of
// a.
func (a cmArticle) ArticlesFromSameDay1(db *orm.DB) *orm.QuerySet[cmArticle] {
	return orm.Query[cmArticle](db).Filter("pub_date", a.PubDate).Exclude("id", a.ID)
}

// ArticlesFromSameDay2 is ArticlesFromSameDay1 with a custom SQL query.
func (a cmArticle) ArticlesFromSameDay2(ctx context.Context, db *orm.DB) ([]cmArticle, error) {
	return orm.Raw[cmArticle](db, `
		SELECT id, headline, pub_date
		FROM custom_methods_cmarticle
		WHERE pub_date = ?
			AND id != ?`, a.PubDate, a.ID).All(ctx)
}

// Go: a model method that queries takes the *orm.DB, and the custom SQL
// query runs through orm.Raw.
//
// Ported from Django: tests/custom_methods/tests.py::MethodsTests.test_custom_methods
func TestCustomMethods(t *testing.T) {
	djangotest.EachDB(t, []any{djangotest.App("custom_methods", &cmArticle{})}, func(t *testing.T, db *orm.DB) {
		ctx := context.Background()
		a := create(t, db, &cmArticle{Headline: "Parrot programs in Python", PubDate: orm.NewDate(2005, time.July, 27)})
		b := create(t, db, &cmArticle{Headline: "Beatles reunite", PubDate: orm.NewDate(2005, time.July, 27)})

		djangotest.AssertEqual(t, a.WasPublishedToday(), false)
		headline := func(a cmArticle) string { return a.Headline }
		djangotest.AssertQuerySetEqual(t, a.ArticlesFromSameDay1(db), []string{"Beatles reunite"}, headline)
		sameDay, err := a.ArticlesFromSameDay2(ctx, db)
		djangotest.AssertEqual(t, err, nil)
		djangotest.AssertSequenceEqual(t, sameDay, []cmArticle{*b})

		djangotest.AssertQuerySetEqual(t, b.ArticlesFromSameDay1(db), []string{"Parrot programs in Python"}, headline)
		sameDay, err = b.ArticlesFromSameDay2(ctx, db)
		djangotest.AssertEqual(t, err, nil)
		djangotest.AssertSequenceEqual(t, sameDay, []cmArticle{*a})
	})
}
