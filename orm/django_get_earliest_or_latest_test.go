package orm_test

import (
	"context"
	"errors"
	"testing"
	"time"

	"github.com/oliverhaas/djangogo/djangotest"
	"github.com/oliverhaas/djangogo/orm"
)

// gelArticle is Article of Django's tests/get_earliest_or_latest/models.py.
type gelArticle struct {
	ID         int64
	Headline   string    `orm:"max_length=100"`
	PubDate    time.Time `orm:"type=date"`
	ExpireDate time.Time `orm:"type=date"`
}

// Meta names the field of Earliest and Latest without arguments, as
// Django's Article.Meta does.
func (gelArticle) Meta() orm.Meta { return orm.Meta{GetLatestBy: []string{"pub_date"}} }

// gelArticleByDates is gelArticle with the get_latest_by tuple that the
// tests set on Django's Article while they run. The Meta of a Go model is
// fixed, so a proxy model declares the tuple.
type gelArticleByDates struct{ gelArticle }

// Meta makes gelArticleByDates a proxy of gelArticle with two fields for
// Earliest and Latest.
func (gelArticleByDates) Meta() orm.Meta {
	return orm.Meta{Proxy: true, GetLatestBy: []string{"pub_date", "expire_date"}}
}

// gelPerson is Person of Django's tests/get_earliest_or_latest/models.py,
// a model without GetLatestBy.
type gelPerson struct {
	ID       int64
	Name     string    `orm:"max_length=30"`
	Birthday time.Time `orm:"type=date"`
}

// gelComment is Comment of Django's tests/get_earliest_or_latest/models.py.
type gelComment struct {
	ID         int64
	Article    orm.FK[gelArticle] `orm:"on_delete=cascade"`
	LikesCount int64              `orm:"type=positive_int"`
}

// gelModels returns the models of the get_earliest_or_latest app.
func gelModels() []any {
	return []any{djangotest.App("get_earliest_or_latest",
		&gelArticle{}, &gelArticleByDates{}, &gelPerson{}, &gelComment{})}
}

// gelArticleOf creates an article with the dates at midnight.
func gelArticleOf(t *testing.T, db *orm.DB, headline string, pub, expire time.Time) *gelArticle {
	t.Helper()
	return create(t, db, &gelArticle{Headline: headline, PubDate: pub, ExpireDate: expire})
}

// gelID returns a function that returns the primary key of the article a
// call returned and fails the test on an error.
func gelID(t *testing.T) func(gelArticle, error) int64 {
	return func(a gelArticle, err error) int64 {
		t.Helper()
		if err != nil {
			t.Fatal(err)
		}
		return a.ID
	}
}

// gelByDatesID is gelID for the proxy model gelArticleByDates.
func gelByDatesID(t *testing.T) func(gelArticleByDates, error) int64 {
	return func(a gelArticleByDates, err error) int64 {
		t.Helper()
		if err != nil {
			t.Fatal(err)
		}
		return a.ID
	}
}

// gelNoLatestBy is the message of Earliest and Latest without fields on a
// model without GetLatestBy.
const gelNoLatestBy = "Earliest and Latest require either fields as arguments or GetLatestBy in the Meta of the model"

// Ported from Django: tests/get_earliest_or_latest/tests.py::EarliestOrLatestTests.test_earliest
//
// Django clears and sets Article._meta.get_latest_by while the test runs. The
// Meta of a Go model is fixed: the error without get_latest_by is checked on
// gelPerson, which has none, and the tuple on the proxy gelArticleByDates.
func TestGetEarliestOrLatestEarliest(t *testing.T) {
	djangotest.EachDB(t, gelModels(), func(t *testing.T, db *orm.DB) {
		ctx := context.Background()
		id, byDatesID := gelID(t), gelByDatesID(t)
		articles := orm.Query[gelArticle](db)
		// Because no Articles exist yet, Earliest returns ErrDoesNotExist.
		if _, err := articles.Earliest(ctx); !errors.Is(err, orm.ErrDoesNotExist) {
			t.Fatalf("Earliest on no rows: got %v, want ErrDoesNotExist", err)
		}

		a1 := gelArticleOf(t, db, "Article 1", day(2005, 7, 26), day(2005, 9, 1))
		a2 := gelArticleOf(t, db, "Article 2", day(2005, 7, 27), day(2005, 7, 28))
		a3 := gelArticleOf(t, db, "Article 3", day(2005, 7, 28), day(2005, 8, 27))
		a4 := gelArticleOf(t, db, "Article 4", day(2005, 7, 28), day(2005, 7, 30))

		// Get the earliest Article.
		djangotest.AssertEqual(t, id(articles.Earliest(ctx)), a1.ID)
		// Get the earliest Article that matches certain filters.
		djangotest.AssertEqual(t, id(articles.Filter("pub_date__gt", day(2005, 7, 26)).Earliest(ctx)), a2.ID)

		// Pass a custom field name to Earliest to change the field that's
		// used to determine the earliest object.
		djangotest.AssertEqual(t, id(articles.Earliest(ctx, "expire_date")), a2.ID)
		djangotest.AssertEqual(t,
			id(articles.Filter("pub_date__gt", day(2005, 7, 26)).Earliest(ctx, "expire_date")), a2.ID)

		// Earliest overrides any other ordering specified on the query.
		// Refs #11283.
		djangotest.AssertEqual(t, id(articles.OrderBy("id").Earliest(ctx)), a1.ID)

		// An error is returned if the model has no GetLatestBy.
		_, err := orm.Query[gelPerson](db).Earliest(ctx)
		assertErrorContains(t, err, gelNoLatestBy)

		// Earliest publication date, earliest expire date.
		djangotest.AssertEqual(t,
			id(articles.Filter("pub_date", day(2005, 7, 28)).Earliest(ctx, "pub_date", "expire_date")), a4.ID)
		// Earliest publication date, latest expire date.
		djangotest.AssertEqual(t,
			id(articles.Filter("pub_date", day(2005, 7, 28)).Earliest(ctx, "pub_date", "-expire_date")), a3.ID)

		// Meta.GetLatestBy may name several fields.
		djangotest.AssertEqual(t,
			byDatesID(orm.Query[gelArticleByDates](db).Filter("pub_date", day(2005, 7, 28)).Earliest(ctx)), a4.ID)
	})
}

// Ported from Django: tests/get_earliest_or_latest/tests.py::EarliestOrLatestTests.test_earliest_sliced_queryset
func TestGetEarliestOrLatestEarliestSlicedQueryset(t *testing.T) {
	djangotest.EachDB(t, gelModels(), func(t *testing.T, db *orm.DB) {
		_, err := orm.Query[gelArticle](db).Limit(5).Earliest(context.Background())
		assertErrorContains(t, err, "cannot change a query once a slice has been taken")
	})
}

// Ported from Django: tests/get_earliest_or_latest/tests.py::EarliestOrLatestTests.test_latest
//
// The error without get_latest_by and the tuple are checked as in
// TestGetEarliestOrLatestEarliest.
func TestGetEarliestOrLatestLatest(t *testing.T) {
	djangotest.EachDB(t, gelModels(), func(t *testing.T, db *orm.DB) {
		ctx := context.Background()
		id, byDatesID := gelID(t), gelByDatesID(t)
		articles := orm.Query[gelArticle](db)
		// Because no Articles exist yet, Latest returns ErrDoesNotExist.
		if _, err := articles.Latest(ctx); !errors.Is(err, orm.ErrDoesNotExist) {
			t.Fatalf("Latest on no rows: got %v, want ErrDoesNotExist", err)
		}

		a1 := gelArticleOf(t, db, "Article 1", day(2005, 7, 26), day(2005, 9, 1))
		a2 := gelArticleOf(t, db, "Article 2", day(2005, 7, 27), day(2005, 7, 28))
		a3 := gelArticleOf(t, db, "Article 3", day(2005, 7, 27), day(2005, 8, 27))
		a4 := gelArticleOf(t, db, "Article 4", day(2005, 7, 28), day(2005, 7, 30))

		// Get the latest Article.
		djangotest.AssertEqual(t, id(articles.Latest(ctx)), a4.ID)
		// Get the latest Article that matches certain filters.
		djangotest.AssertEqual(t, id(articles.Filter("pub_date__lt", day(2005, 7, 27)).Latest(ctx)), a1.ID)

		// Pass a custom field name to Latest to change the field that's used
		// to determine the latest object.
		djangotest.AssertEqual(t, id(articles.Latest(ctx, "expire_date")), a1.ID)
		djangotest.AssertEqual(t,
			id(articles.Filter("pub_date__gt", day(2005, 7, 26)).Latest(ctx, "expire_date")), a3.ID)

		// Latest overrides any other ordering specified on the query
		// (#11283).
		djangotest.AssertEqual(t, id(articles.OrderBy("id").Latest(ctx)), a4.ID)

		// An error is returned if the model has no GetLatestBy.
		_, err := orm.Query[gelPerson](db).Latest(ctx)
		assertErrorContains(t, err, gelNoLatestBy)

		// Latest publication date, latest expire date.
		djangotest.AssertEqual(t,
			id(articles.Filter("pub_date", day(2005, 7, 27)).Latest(ctx, "pub_date", "expire_date")), a3.ID)
		// Latest publication date, earliest expire date.
		djangotest.AssertEqual(t,
			id(articles.Filter("pub_date", day(2005, 7, 27)).Latest(ctx, "pub_date", "-expire_date")), a2.ID)

		// Meta.GetLatestBy may name several fields.
		djangotest.AssertEqual(t,
			byDatesID(orm.Query[gelArticleByDates](db).Filter("pub_date", day(2005, 7, 27)).Latest(ctx)), a3.ID)
	})
}

// Ported from Django: tests/get_earliest_or_latest/tests.py::EarliestOrLatestTests.test_latest_sliced_queryset
func TestGetEarliestOrLatestLatestSlicedQueryset(t *testing.T) {
	djangotest.EachDB(t, gelModels(), func(t *testing.T, db *orm.DB) {
		_, err := orm.Query[gelArticle](db).Limit(5).Latest(context.Background())
		assertErrorContains(t, err, "cannot change a query once a slice has been taken")
	})
}

// Ported from Django: tests/get_earliest_or_latest/tests.py::EarliestOrLatestTests.test_latest_manual
func TestGetEarliestOrLatestLatestManual(t *testing.T) {
	djangotest.EachDB(t, gelModels(), func(t *testing.T, db *orm.DB) {
		ctx := context.Background()
		// Latest works on a model without GetLatestBy when the field name
		// is passed.
		create(t, db, &gelPerson{Name: "Ralph", Birthday: day(1950, 1, 1)})
		p2 := create(t, db, &gelPerson{Name: "Stephanie", Birthday: day(1960, 2, 3)})
		people := orm.Query[gelPerson](db)
		_, err := people.Latest(ctx)
		assertErrorContains(t, err, gelNoLatestBy)
		got, err := people.Latest(ctx, "birthday")
		if err != nil {
			t.Fatal(err)
		}
		djangotest.AssertEqual(t, got.ID, p2.ID)
	})
}

// Ported from Django: tests/get_earliest_or_latest/tests.py::TestFirstLast.test_first
//
// First returns ErrDoesNotExist where Django's first() returns None.
func TestGetEarliestOrLatestFirst(t *testing.T) {
	djangotest.EachDB(t, gelModels(), func(t *testing.T, db *orm.DB) {
		ctx := context.Background()
		p1 := create(t, db, &gelPerson{Name: "Bob", Birthday: day(1950, 1, 1)})
		p2 := create(t, db, &gelPerson{Name: "Alice", Birthday: day(1961, 2, 3)})
		people := orm.Query[gelPerson](db)
		first := func(qs *orm.QuerySet[gelPerson]) int64 {
			t.Helper()
			p, err := qs.First(ctx)
			if err != nil {
				t.Fatal(err)
			}
			return p.ID
		}
		djangotest.AssertEqual(t, first(people), p1.ID)
		djangotest.AssertEqual(t, first(people.OrderBy("name")), p2.ID)
		djangotest.AssertEqual(t, first(people.Filter("birthday__lte", day(1955, 1, 1))), p1.ID)
		if _, err := people.Filter("birthday__lte", day(1940, 1, 1)).First(ctx); !errors.Is(err, orm.ErrDoesNotExist) {
			t.Fatalf("First on no rows: got %v, want ErrDoesNotExist", err)
		}
	})
}

// Ported from Django: tests/get_earliest_or_latest/tests.py::TestFirstLast.test_last
//
// Last returns ErrDoesNotExist where Django's last() returns None.
func TestGetEarliestOrLatestLast(t *testing.T) {
	djangotest.EachDB(t, gelModels(), func(t *testing.T, db *orm.DB) {
		ctx := context.Background()
		p1 := create(t, db, &gelPerson{Name: "Alice", Birthday: day(1950, 1, 1)})
		p2 := create(t, db, &gelPerson{Name: "Bob", Birthday: day(1960, 2, 3)})
		people := orm.Query[gelPerson](db)
		last := func(qs *orm.QuerySet[gelPerson]) int64 {
			t.Helper()
			p, err := qs.Last(ctx)
			if err != nil {
				t.Fatal(err)
			}
			return p.ID
		}
		// Note: by default PK ordering.
		djangotest.AssertEqual(t, last(people), p2.ID)
		djangotest.AssertEqual(t, last(people.OrderBy("-name")), p1.ID)
		djangotest.AssertEqual(t, last(people.Filter("birthday__lte", day(1955, 1, 1))), p1.ID)
		if _, err := people.Filter("birthday__lte", day(1940, 1, 1)).Last(ctx); !errors.Is(err, orm.ErrDoesNotExist) {
			t.Fatalf("Last on no rows: got %v, want ErrDoesNotExist", err)
		}
	})
}

// No Go counterpart: tests/get_earliest_or_latest/tests.py::TestFirstLast.test_index_error_not_suppressed
// checks that first() and last() let the IndexError of a broken __iter__
// through. A Go queryset has no iterator protocol to break.

// Ported from Django: tests/get_earliest_or_latest/tests.py::TestFirstLast.test_first_last_unordered_qs_aggregation_error
func TestGetEarliestOrLatestFirstLastUnorderedQsAggregationError(t *testing.T) {
	djangotest.EachDB(t, gelModels(), func(t *testing.T, db *orm.DB) {
		ctx := context.Background()
		a1 := gelArticleOf(t, db, "Article 1", day(2005, 7, 26), day(2005, 9, 1))
		create(t, db, &gelComment{Article: fkOf(a1), LikesCount: 5})

		qs := orm.Query[gelComment](db).Values("article").Annotate("avg_likes", orm.Avg("likes_count"))
		_, err := qs.First(ctx)
		assertErrorContains(t, err, "cannot use First on an unordered queryset performing aggregation; "+
			"add an ordering with OrderBy")
		_, err = qs.Last(ctx)
		assertErrorContains(t, err, "cannot use Last on an unordered queryset performing aggregation; "+
			"add an ordering with OrderBy")
	})
}

// No Django test exists: First and Last of a Values or ValuesList queryset
// without an ordering order by primary key, as QuerySet.First and Last do.
func TestValuesFirstLast(t *testing.T) {
	djangotest.EachDB(t, gelModels(), func(t *testing.T, db *orm.DB) {
		ctx := context.Background()
		create(t, db, &gelPerson{Name: "Bob", Birthday: day(1950, 1, 1)})
		create(t, db, &gelPerson{Name: "Alice", Birthday: day(1961, 2, 3)})
		people := orm.Query[gelPerson](db)
		row, err := people.Values("name").First(ctx)
		if err != nil {
			t.Fatal(err)
		}
		djangotest.AssertEqual(t, row["name"], any("Bob"))
		row, err = people.Values("name").OrderBy("name").Last(ctx)
		if err != nil {
			t.Fatal(err)
		}
		djangotest.AssertEqual(t, row["name"], any("Bob"))
		list, err := people.ValuesList("name").Last(ctx)
		if err != nil {
			t.Fatal(err)
		}
		djangotest.AssertEqual(t, list[0], any("Alice"))
		if _, err := people.Filter("name", "Carol").ValuesList("name").First(ctx); !errors.Is(err, orm.ErrDoesNotExist) {
			t.Fatalf("First on no rows: got %v, want ErrDoesNotExist", err)
		}
	})
}
