package orm_test

import (
	"context"
	"database/sql/driver"
	"errors"
	"fmt"
	"strconv"
	"strings"
	"testing"
	"time"

	"github.com/oliverhaas/djangogo/djangotest"
	"github.com/oliverhaas/djangogo/orm"
)

// lkAuthor is Author of Django's tests/lookup/models.py.
type lkAuthor struct {
	ID    int64
	Name  string `orm:"max_length=100"`
	Alias string `orm:"max_length=50;null;blank"`
	Bio   string `orm:"type=text;null"`
}

// Meta orders the authors as Django's Author.Meta does.
func (lkAuthor) Meta() orm.Meta { return orm.Meta{Ordering: []string{"name"}} }

// lkArticle is Article of Django's tests/lookup/models.py. The reverse query
// name of its author is Django's "article", which the Go type name does not
// give.
type lkArticle struct {
	ID       int64
	Headline string `orm:"max_length=100"`
	PubDate  time.Time
	Author   orm.FK[lkAuthor] `orm:"null;blank;on_delete=set_null;related_query_name=article"`
	Slug     string           `orm:"type=slug;unique;blank;null"`
}

// Meta orders the articles as Django's Article.Meta does.
func (lkArticle) Meta() orm.Meta { return orm.Meta{Ordering: []string{"-pub_date", "headline"}} }

// lkTag is Tag of Django's tests/lookup/models.py, with Django's reverse query
// name "tag".
type lkTag struct {
	ID       int64
	Articles orm.M2M[lkArticle] `orm:"related_query_name=tag"`
	Name     string             `orm:"max_length=100"`
}

// Meta orders the tags as Django's Tag.Meta does.
func (lkTag) Meta() orm.Meta { return orm.Meta{Ordering: []string{"name"}} }

// lkSeason is Season of Django's tests/lookup/models.py. NulledTextField is
// a plain nullable text field: Django's NulledTextField only stores "" as
// NULL, which a nil pointer does here.
type lkSeason struct {
	ID              int64
	Year            int64
	Gt              int64   `orm:"null;blank"`
	NulledTextField *string `orm:"type=text;null"`
}

// Meta holds the unique constraint of Django's Season.Meta.
func (lkSeason) Meta() orm.Meta {
	return orm.Meta{Constraints: []orm.Constraint{
		orm.UniqueConstraint{Fields: []string{"year"}, Name: "season_year_unique"},
	}}
}

// lkGame is Game of Django's tests/lookup/models.py.
type lkGame struct {
	ID     int64
	Season orm.FK[lkSeason] `orm:"on_delete=cascade;related_name=games"`
	Home   string           `orm:"max_length=100"`
	Away   string           `orm:"max_length=100"`
}

// lkProduct is Product of Django's tests/lookup/models.py.
type lkProduct struct {
	ID        int64
	Name      string      `orm:"max_length=80"`
	QtyTarget orm.Decimal `orm:"max_digits=6;decimal_places=2"`
}

// lkStock is Stock of Django's tests/lookup/models.py, with Django's reverse
// query name "stock".
type lkStock struct {
	ID           int64
	Product      orm.FK[lkProduct] `orm:"on_delete=cascade;related_query_name=stock"`
	Short        bool              `orm:"default=false"`
	QtyAvailable orm.Decimal       `orm:"max_digits=6;decimal_places=2"`
}

// lkPlayer is Player of Django's tests/lookup/models.py.
type lkPlayer struct {
	ID    int64
	Name  string          `orm:"max_length=100"`
	Games orm.M2M[lkGame] `orm:"related_name=players"`
}

// lkAlarm is Alarm of Django's tests/lookup/models.py.
type lkAlarm struct {
	ID   int64
	Desc string `orm:"max_length=100"`
	Time orm.Time
}

// lkFixture is the data of LookupTests.setUpTestData.
type lkFixture struct {
	au1, au2                   *lkAuthor
	a1, a2, a3, a4, a5, a6, a7 *lkArticle
	t1, t2, t3                 *lkTag
}

// lkModels returns the models of the lookup app.
func lkModels() []any {
	return []any{djangotest.App("lookup", &lkAuthor{}, &lkArticle{}, &lkTag{}, &lkSeason{}, &lkGame{},
		&lkPlayer{}, &lkProduct{}, &lkStock{}, &lkAlarm{})}
}

// lkSetNull stores NULL in one column of one row. A plain Go field cannot
// hold NULL, so the ports clear the column after the row is created.
func lkSetNull[T any](t *testing.T, db *orm.DB, pk int64, key string) {
	t.Helper()
	if _, err := orm.Query[T](db).Filter("pk", pk).Update(context.Background(), key, nil); err != nil {
		t.Fatalf("set %s to NULL: %v", key, err)
	}
}

// lkSetUp creates the authors and articles of LookupTests.setUpTestData.
func lkSetUp(t *testing.T, db *orm.DB) lkFixture {
	t.Helper()
	var f lkFixture
	f.au1 = create(t, db, &lkAuthor{Name: "Author 1", Alias: "a1", Bio: strings.Repeat("x", 4001)})
	f.au2 = create(t, db, &lkAuthor{Name: "Author 2", Alias: "a2"})
	lkSetNull[lkAuthor](t, db, f.au2.ID, "bio")
	article := func(headline string, pubDate time.Time, author *lkAuthor, slug string) *lkArticle {
		return create(t, db, &lkArticle{
			Headline: headline, PubDate: pubDate, Author: fkTo[lkAuthor](author.ID), Slug: slug,
		})
	}
	f.a1 = article("Article 1", day(2005, 7, 26), f.au1, "a1")
	f.a2 = article("Article 2", day(2005, 7, 27), f.au1, "a2")
	f.a3 = article("Article 3", day(2005, 7, 27), f.au1, "a3")
	f.a4 = article("Article 4", day(2005, 7, 28), f.au1, "a4")
	f.a5 = article("Article 5", time.Date(2005, 8, 1, 9, 0, 0, 0, time.UTC), f.au2, "a5")
	f.a6 = article("Article 6", time.Date(2005, 8, 1, 8, 0, 0, 0, time.UTC), f.au2, "a6")
	f.a7 = article("Article 7", day(2005, 7, 27), f.au2, "a7")
	tag := func(name string, articles ...*lkArticle) *lkTag {
		tg := create(t, db, &lkTag{Name: name})
		if err := orm.Many[lkArticle](db, tg, "articles").Add(context.Background(), articles...); err != nil {
			t.Fatalf("add the articles of %s: %v", name, err)
		}
		return tg
	}
	f.t1 = tag("Tag 1", f.a1, f.a2, f.a3)
	f.t2 = tag("Tag 2", f.a3, f.a4, f.a5)
	f.t3 = tag("Tag 3", f.a5, f.a6, f.a7)
	return f
}

// lkArticles returns the articles in the model's default order, Django's
// Article.objects.
func lkArticles(db *orm.DB) *orm.QuerySet[lkArticle] { return orm.Query[lkArticle](db) }

// lkAuthors returns the authors in the model's default order, Django's
// Author.objects.
func lkAuthors(db *orm.DB) *orm.QuerySet[lkAuthor] { return orm.Query[lkAuthor](db) }

// lkID is the transform of the ports that compare model instances.
func lkID(a lkArticle) int64 { return a.ID }

// lkHeadline is the transform attrgetter("headline").
func lkHeadline(a lkArticle) string { return a.Headline }

// lkIDs returns the primary keys of the articles.
func lkIDs(articles ...*lkArticle) []int64 {
	ids := make([]int64, len(articles))
	for i, a := range articles {
		ids[i] = a.ID
	}
	return ids
}

// lkSpecials creates the three articles with LIKE wildcards in their headline
// that test_escaping and test_exclude use. Django leaves their slug NULL; a Go
// string cannot be NULL and the slug is unique, so they get slugs here.
func lkSpecials(t *testing.T, db *orm.DB) (a8, a9, a10 *lkArticle) {
	t.Helper()
	a8 = create(t, db, &lkArticle{Headline: "Article_ with underscore", PubDate: day(2005, 11, 20), Slug: "a8"})
	a9 = create(t, db, &lkArticle{Headline: "Article% with percent sign", PubDate: day(2005, 11, 21), Slug: "a9"})
	a10 = create(t, db, &lkArticle{Headline: `Article with \ backslash`, PubDate: day(2005, 11, 22), Slug: "a10"})
	return a8, a9, a10
}

// Ported from Django: tests/lookup/tests.py::LookupTests.test_exists
//
// A Go model has no delete() method; each row is deleted through a queryset.
func TestLookupExists(t *testing.T) {
	djangotest.EachDB(t, lkModels(), func(t *testing.T, db *orm.DB) {
		lkSetUp(t, db)
		ctx := context.Background()

		// We can use Exists to check that there are some.
		ok, err := orm.Query[lkArticle](db).Exists(ctx)
		if err != nil || !ok {
			t.Fatalf("Exists = %v, %v; want true", ok, err)
		}
		for _, a := range mustAll(t, orm.Query[lkArticle](db)) {
			if _, err := orm.Query[lkArticle](db).Filter("pk", a.ID).Delete(ctx); err != nil {
				t.Fatalf("Delete: %v", err)
			}
		}
		// There should be none now.
		ok, err = orm.Query[lkArticle](db).Exists(ctx)
		if err != nil || ok {
			t.Fatalf("Exists = %v, %v; want false", ok, err)
		}
	})
}

// Ported from Django: tests/lookup/tests.py::LookupTests.test_lookup_int_as_str
func TestLookupIntAsStr(t *testing.T) {
	djangotest.EachDB(t, lkModels(), func(t *testing.T, db *orm.DB) {
		f := lkSetUp(t, db)

		// An integer value can be queried using a string.
		djangotest.AssertQuerySetEqual(t,
			lkArticles(db).Filter("id__iexact", strconv.FormatInt(f.a1.ID, 10)), lkIDs(f.a1), lkID)
	})
}

// Ported from Django: tests/lookup/tests.py::LookupTests.test_lookup_date_as_str
func TestLookupDateAsStr(t *testing.T) {
	djangotest.EachDB(t, lkModels(), func(t *testing.T, db *orm.DB) {
		f := lkSetUp(t, db)

		// A date lookup can be performed using a string search.
		djangotest.AssertQuerySetEqual(t,
			lkArticles(db).Filter("pub_date__startswith", "2005"),
			lkIDs(f.a5, f.a6, f.a4, f.a2, f.a3, f.a7, f.a1), lkID)
	})
}

// Ported from Django: tests/lookup/tests.py::LookupTests.test_count
//
// Slices are Limit and Offset. The last assertion of the Django test, a date
// given as a string, is left out: a Go query compares a time.Time.
func TestLookupCount(t *testing.T) {
	djangotest.EachDB(t, lkModels(), func(t *testing.T, db *orm.DB) {
		lkSetUp(t, db)

		// Count returns the number of objects matching search criteria.
		djangotest.AssertEqual(t, mustCount(t, orm.Query[lkArticle](db)), int64(7))
		djangotest.AssertEqual(t,
			mustCount(t, orm.Query[lkArticle](db).Filter("pub_date__exact", day(2005, 7, 27))), int64(3))
		djangotest.AssertEqual(t,
			mustCount(t, orm.Query[lkArticle](db).Filter("headline__startswith", "Blah blah")), int64(0))

		// Count should respect sliced query sets.
		articles := lkArticles(db)
		djangotest.AssertEqual(t, mustCount(t, articles), int64(7))
		djangotest.AssertEqual(t, mustCount(t, articles.Limit(4)), int64(4))
		djangotest.AssertEqual(t, mustCount(t, articles.Offset(1).Limit(99)), int64(6))
		djangotest.AssertEqual(t, mustCount(t, articles.Offset(10).Limit(90)), int64(0))
	})
}

// Ported from Django: tests/lookup/tests.py::LookupTests.test_in_bulk
//
// in_bulk() is the function orm.InBulk and always takes the list of keys, so
// the forms without a list, with a set, or with an iterator have no
// counterpart.
func TestLookupInBulk(t *testing.T) {
	djangotest.EachDB(t, lkModels(), func(t *testing.T, db *orm.DB) {
		f := lkSetUp(t, db)
		ctx := context.Background()
		inBulk := func(pks []int64) map[int64]lkArticle {
			t.Helper()
			arts, err := orm.InBulk(ctx, orm.Query[lkArticle](db), pks)
			if err != nil {
				t.Fatalf("InBulk: %v", err)
			}
			return arts
		}

		// InBulk takes a list of IDs and returns a map from ID to object.
		arts := inBulk([]int64{f.a1.ID, f.a2.ID})
		djangotest.AssertEqual(t, len(arts), 2)
		djangotest.AssertEqual(t, arts[f.a1.ID].Headline, "Article 1")
		djangotest.AssertEqual(t, arts[f.a2.ID].Headline, "Article 2")

		arts = inBulk([]int64{f.a3.ID})
		djangotest.AssertEqual(t, len(arts), 1)
		djangotest.AssertEqual(t, arts[f.a3.ID].Headline, "Article 3")

		djangotest.AssertEqual(t, len(inBulk([]int64{1000})), 0)
		djangotest.AssertNumQueries(t, db, 0, func() {
			djangotest.AssertEqual(t, len(inBulk([]int64{})), 0)
		})
	})
}

// Ported from Django: tests/lookup/tests.py::LookupTests.test_in_bulk_lots_of_ids
func TestLookupInBulkLotsOfIds(t *testing.T) {
	djangotest.EachDB(t, lkModels(), func(t *testing.T, db *orm.DB) {
		lkSetUp(t, db)
		ctx := context.Background()
		const testRange = 2000

		expectedNumQueries := 1
		if fd, ok := db.Dialect().(orm.FeatureDialect); ok {
			if maxParams := fd.Features().MaxQueryParams; maxParams > 0 {
				expectedNumQueries = (testRange + maxParams - 1) / maxParams
			}
		}
		extra := make([]*lkAuthor, testRange-int(mustCount(t, orm.Query[lkAuthor](db))))
		for i := range extra {
			extra[i] = &lkAuthor{}
		}
		if err := orm.Query[lkAuthor](db).BulkCreate(ctx, extra); err != nil {
			t.Fatalf("BulkCreate: %v", err)
		}
		pks, err := orm.Pluck[int64](ctx, orm.Query[lkAuthor](db), "pk")
		if err != nil {
			t.Fatalf("Pluck: %v", err)
		}
		djangotest.AssertEqual(t, len(pks), testRange)

		djangotest.AssertNumQueries(t, db, expectedNumQueries, func() {
			authors, err := orm.InBulk(ctx, orm.Query[lkAuthor](db), pks)
			if err != nil {
				t.Fatalf("InBulk: %v", err)
			}
			djangotest.AssertEqual(t, len(authors), testRange)
		})
	})
}

// Ported from Django: tests/lookup/tests.py::LookupTests.test_in_bulk_sliced_queryset
func TestLookupInBulkSlicedQueryset(t *testing.T) {
	djangotest.EachDB(t, lkModels(), func(t *testing.T, db *orm.DB) {
		f := lkSetUp(t, db)

		_, err := orm.InBulk(context.Background(), lkArticles(db).Limit(5), []int64{f.a1.ID, f.a2.ID})
		assertErrorContains(t, err, "cannot use 'limit' or 'offset' with in_bulk()")
	})
}

// lkKeyIDs maps each key of an InBulk result to the primary key of its row.
func lkKeyIDs[K comparable, T any](rows map[K]T, id func(T) int64) map[K]int64 {
	out := make(map[K]int64, len(rows))
	for k, row := range rows {
		out[k] = id(row)
	}
	return out
}

// Ported from Django: tests/lookup/tests.py::LookupTests.test_iterator
//
// Go: Iterator returns an iter.Seq2, the counterpart of the Python iterator.
func TestLookupIterator(t *testing.T) {
	djangotest.EachDB(t, lkModels(), func(t *testing.T, db *orm.DB) {
		lkSetUp(t, db)
		ctx := context.Background()
		headlines := func(qs *orm.QuerySet[lkArticle]) []string {
			t.Helper()
			var out []string
			for a, err := range qs.Iterator(ctx, 0) {
				if err != nil {
					t.Fatalf("Iterator: %v", err)
				}
				out = append(out, a.Headline)
			}
			return out
		}
		djangotest.AssertSequenceEqual(t, headlines(lkArticles(db)), []string{
			"Article 5", "Article 6", "Article 4", "Article 2", "Article 3", "Article 7", "Article 1",
		})
		// Iterator can be used on any QuerySet.
		djangotest.AssertSequenceEqual(t, headlines(lkArticles(db).Filter("headline__endswith", "4")),
			[]string{"Article 4"})
	})
}

// Ported from Django: tests/lookup/tests.py::LookupTests.test_in_bulk_with_field
//
// Go: orm.InBulkBy is in_bulk(field_name=...).
func TestLookupInBulkWithField(t *testing.T) {
	djangotest.EachDB(t, lkModels(), func(t *testing.T, db *orm.DB) {
		f := lkSetUp(t, db)
		arts, err := orm.InBulkBy(context.Background(), lkArticles(db), "slug",
			[]string{f.a1.Slug, f.a2.Slug, f.a3.Slug})
		if err != nil {
			t.Fatalf("InBulkBy: %v", err)
		}
		djangotest.AssertEqual(t, lkKeyIDs(arts, lkID), map[string]int64{
			f.a1.Slug: f.a1.ID, f.a2.Slug: f.a2.ID, f.a3.Slug: f.a3.ID,
		})
	})
}

// Ported from Django: tests/lookup/tests.py::LookupTests.test_in_bulk_meta_constraint
func TestLookupInBulkMetaConstraint(t *testing.T) {
	djangotest.EachDB(t, lkModels(), func(t *testing.T, db *orm.DB) {
		season2011 := create(t, db, &lkSeason{Year: 2011})
		season2012 := create(t, db, &lkSeason{Year: 2012})
		create(t, db, &lkSeason{Year: 2013})
		seasons, err := orm.InBulkBy(context.Background(), orm.Query[lkSeason](db), "year",
			[]int64{season2011.Year, season2012.Year})
		if err != nil {
			t.Fatalf("InBulkBy: %v", err)
		}
		djangotest.AssertEqual(t, lkKeyIDs(seasons, lqID), map[int64]int64{
			season2011.Year: season2011.ID, season2012.Year: season2012.ID,
		})
	})
}

// Ported from Django: tests/lookup/tests.py::LookupTests.test_in_bulk_non_unique_field
func TestLookupInBulkNonUniqueField(t *testing.T) {
	djangotest.EachDB(t, lkModels(), func(t *testing.T, db *orm.DB) {
		f := lkSetUp(t, db)
		_, err := orm.InBulkBy(context.Background(), lkArticles(db), "author", []int64{f.au1.ID})
		assertErrorContains(t, err, "in_bulk()'s field_name must be a unique field but 'author' isn't")
	})
}

// Ported from Django: tests/lookup/tests.py::LookupTests.test_in_bulk_distinct_field
func TestLookupInBulkDistinctField(t *testing.T) {
	djangotest.EachDB(t, lkModels(), func(t *testing.T, db *orm.DB) {
		if !doDistinctOn(db) {
			t.Skip("can_distinct_on_fields")
		}
		f := lkSetUp(t, db)
		arts, err := orm.InBulkBy(context.Background(), lkArticles(db).OrderBy("headline").Distinct("headline"),
			"headline", []string{f.a1.Headline, f.a5.Headline})
		if err != nil {
			t.Fatalf("InBulkBy: %v", err)
		}
		djangotest.AssertEqual(t, lkKeyIDs(arts, lkID), map[string]int64{
			f.a1.Headline: f.a1.ID, f.a5.Headline: f.a5.ID,
		})
	})
}

// Ported from Django: tests/lookup/tests.py::LookupTests.test_in_bulk_multiple_distinct_field
//
// Go: InBulkBy always takes the values, so nil stands in for the missing
// id_list.
func TestLookupInBulkMultipleDistinctField(t *testing.T) {
	djangotest.EachDB(t, lkModels(), func(t *testing.T, db *orm.DB) {
		if !doDistinctOn(db) {
			t.Skip("can_distinct_on_fields")
		}
		lkSetUp(t, db)
		_, err := orm.InBulkBy[time.Time](context.Background(),
			lkArticles(db).OrderBy("headline", "pub_date").Distinct("headline", "pub_date"), "pub_date", nil)
		assertErrorContains(t, err, "in_bulk()'s field_name must be a unique field but 'pub_date' isn't")
	})
}

// lkBulkModel is the model of test_in_bulk_non_unique_meta_constaint. Its
// partial constraint needs the field is_active, which the Django model does
// not declare.
type lkBulkModel struct {
	ID       int64
	Ean      string `orm:"max_length=100"`
	Brand    string `orm:"max_length=100"`
	Name     string `orm:"max_length=80"`
	IsActive bool
}

// Meta holds the constraints of the Django model: neither makes a single
// field unique for all rows.
func (lkBulkModel) Meta() orm.Meta {
	return orm.Meta{Constraints: []orm.Constraint{
		orm.UniqueConstraint{Fields: []string{"ean"}, Name: "partial_ean_unique", Condition: orm.Q("is_active", true)},
		orm.UniqueConstraint{Fields: []string{"brand", "name"}, Name: "together_brand_name_unique"},
	}}
}

// Ported from Django: tests/lookup/tests.py::LookupTests.test_in_bulk_non_unique_meta_constaint
func TestLookupInBulkNonUniqueMetaConstaint(t *testing.T) {
	djangotest.EachDB(t, []any{djangotest.App("lookup", &lkBulkModel{})}, func(t *testing.T, db *orm.DB) {
		for _, field := range []string{"brand", "ean"} {
			t.Run(field, func(t *testing.T) {
				_, err := orm.InBulkBy[string](context.Background(), orm.Query[lkBulkModel](db), field, nil)
				assertErrorContains(t, err,
					"in_bulk()'s field_name must be a unique field but '"+field+"' isn't")
			})
		}
	})
}

// No Go counterpart: tests/lookup/tests.py::LookupTests.test_in_bulk_not_model_iterable
// No Go counterpart: tests/lookup/tests.py::LookupTests.test_in_bulk_preserve_ordering
// No Go counterpart: tests/lookup/tests.py::LookupTests.test_in_bulk_preserve_ordering_with_batch_size
//
// Go: InBulk and InBulkBy take a *QuerySet[T], never the queryset of Values
// or ValuesList, and return a Go map, which has no order.

// Ported from Django: tests/lookup/tests.py::LookupTests.test_values
func TestLookupValues(t *testing.T) {
	djangotest.EachDB(t, lkModels(), func(t *testing.T, db *orm.DB) {
		f := lkSetUp(t, db)
		ctx := context.Background()

		// Values returns a list of maps instead of object instances, and you can
		// specify which fields you want to retrieve.
		assertValues(t, lkArticles(db).Filter("id__in", [2]int64{f.a5.ID, f.a6.ID}).Values(), []map[string]any{
			{
				"id":        f.a5.ID,
				"headline":  "Article 5",
				"pub_date":  time.Date(2005, 8, 1, 9, 0, 0, 0, time.UTC),
				"author_id": f.au2.ID,
				"slug":      "a5",
			},
			{
				"id":        f.a6.ID,
				"headline":  "Article 6",
				"pub_date":  time.Date(2005, 8, 1, 8, 0, 0, 0, time.UTC),
				"author_id": f.au2.ID,
				"slug":      "a6",
			},
		})
		assertValues(t, lkArticles(db).Values("headline"), []map[string]any{
			{"headline": "Article 5"},
			{"headline": "Article 6"},
			{"headline": "Article 4"},
			{"headline": "Article 2"},
			{"headline": "Article 3"},
			{"headline": "Article 7"},
			{"headline": "Article 1"},
		})
		assertValues(t, lkArticles(db).Filter("pub_date__exact", day(2005, 7, 27)).Values("id"),
			[]map[string]any{{"id": f.a2.ID}, {"id": f.a3.ID}, {"id": f.a7.ID}})
		idHeadlines := []map[string]any{
			{"id": f.a5.ID, "headline": "Article 5"},
			{"id": f.a6.ID, "headline": "Article 6"},
			{"id": f.a4.ID, "headline": "Article 4"},
			{"id": f.a2.ID, "headline": "Article 2"},
			{"id": f.a3.ID, "headline": "Article 3"},
			{"id": f.a7.ID, "headline": "Article 7"},
			{"id": f.a1.ID, "headline": "Article 1"},
		}
		assertValues(t, lkArticles(db).Values("id", "headline"), idHeadlines)
		// You can use Values with Iterator for memory savings, because
		// Iterator uses database-level iteration.
		var rows []map[string]any
		for row, err := range lkArticles(db).Values("id", "headline").Iterator(ctx, 0) {
			if err != nil {
				t.Fatalf("Iterator: %v", err)
			}
			rows = append(rows, row)
		}
		djangotest.AssertEqual(t, rows, idHeadlines)
		// Values works with the columns of Extra.Select.
		ordered := []*lkArticle{f.a5, f.a6, f.a4, f.a2, f.a3, f.a7, f.a1}
		plusOne := make([]map[string]any, len(ordered))
		for i, a := range ordered {
			plusOne[i] = map[string]any{"id": a.ID, "id_plus_one": a.ID + 1}
		}
		assertValues(t, lkArticles(db).Extra(orm.Extra{Select: []orm.ExtraSelect{{Name: "id_plus_one", SQL: "id + 1"}}}).
			Values("id", "id_plus_one"), plusOne)
		names := []string{"one", "two", "three", "four", "five", "six", "seven", "eight"}
		keys := make([]string, 0, len(names))
		data := make([]orm.ExtraSelect, 0, len(names))
		want := map[string]any{}
		for i, n := range names {
			key := "id_plus_" + n
			data = append(data, orm.ExtraSelect{Name: key, SQL: fmt.Sprintf("id+%d", i+1)})
			keys = append(keys, key)
			want[key] = f.a1.ID + int64(i+1)
		}
		assertValues(t, lkArticles(db).Filter("id", f.a1.ID).Extra(orm.Extra{Select: data}).Values(keys...),
			[]map[string]any{want})
		// You can specify fields from forward and reverse relations, just
		// like Filter.
		assertValues(t, lkArticles(db).Values("headline", "author__name"), []map[string]any{
			{"headline": f.a5.Headline, "author__name": f.au2.Name},
			{"headline": f.a6.Headline, "author__name": f.au2.Name},
			{"headline": f.a4.Headline, "author__name": f.au1.Name},
			{"headline": f.a2.Headline, "author__name": f.au1.Name},
			{"headline": f.a3.Headline, "author__name": f.au1.Name},
			{"headline": f.a7.Headline, "author__name": f.au2.Name},
			{"headline": f.a1.Headline, "author__name": f.au1.Name},
		})
		assertValues(t, lkAuthors(db).Values("name", "article__headline").OrderBy("name", "article__headline"),
			[]map[string]any{
				{"name": f.au1.Name, "article__headline": f.a1.Headline},
				{"name": f.au1.Name, "article__headline": f.a2.Headline},
				{"name": f.au1.Name, "article__headline": f.a3.Headline},
				{"name": f.au1.Name, "article__headline": f.a4.Headline},
				{"name": f.au2.Name, "article__headline": f.a5.Headline},
				{"name": f.au2.Name, "article__headline": f.a6.Headline},
				{"name": f.au2.Name, "article__headline": f.a7.Headline},
			})
		row := func(au *lkAuthor, a *lkArticle, tg *lkTag) map[string]any {
			return map[string]any{"name": au.Name, "article__headline": a.Headline, "article__tag__name": tg.Name}
		}
		assertValues(t, lkAuthors(db).Values("name", "article__headline", "article__tag__name").
			OrderBy("name", "article__headline", "article__tag__name"),
			[]map[string]any{
				row(f.au1, f.a1, f.t1),
				row(f.au1, f.a2, f.t1),
				row(f.au1, f.a3, f.t1),
				row(f.au1, f.a3, f.t2),
				row(f.au1, f.a4, f.t2),
				row(f.au2, f.a5, f.t2),
				row(f.au2, f.a5, f.t3),
				row(f.au2, f.a6, f.t3),
				row(f.au2, f.a7, f.t3),
			})
		// A name that is neither a field of the model nor a column of
		// Extra.Select is an error.
		_, err := lkArticles(db).Extra(orm.Extra{Select: []orm.ExtraSelect{{Name: "id_plus_one", SQL: "id + 1"}}}).
			Values("id", "id_plus_two").All(ctx)
		assertFieldError(t, err, "cannot resolve keyword 'id_plus_two' into field. Choices are: "+
			"author, author_id, headline, id, id_plus_one, pub_date, slug, tag")
		// If you don't specify field names to Values, all are returned.
		assertValues(t, orm.Query[lkArticle](db).Filter("id", f.a5.ID).Values(), []map[string]any{{
			"id":        f.a5.ID,
			"author_id": f.au2.ID,
			"headline":  "Article 5",
			"pub_date":  time.Date(2005, 8, 1, 9, 0, 0, 0, time.UTC),
			"slug":      "a5",
		}})
	})
}

// Ported from Django: tests/lookup/tests.py::LookupTests.test_values_list
//
// Go: flat=True is the method Flat, and orm.Pluck is its typed form. Flat
// is a method, so the error of a flat list of two fields comes from calling
// it rather than from building the queryset.
func TestLookupValuesList(t *testing.T) {
	djangotest.EachDB(t, lkModels(), func(t *testing.T, db *orm.DB) {
		f := lkSetUp(t, db)
		ctx := context.Background()

		// ValuesList is similar to Values, except that the results are slices
		// in the order of the keys, here the order of the model's fields.
		assertValuesList(t, lkArticles(db).Filter("id__in", [2]int64{f.a5.ID, f.a6.ID}).ValuesList(), [][]any{
			{f.a5.ID, "Article 5", time.Date(2005, 8, 1, 9, 0, 0, 0, time.UTC), f.au2.ID, "a5"},
			{f.a6.ID, "Article 6", time.Date(2005, 8, 1, 8, 0, 0, 0, time.UTC), f.au2.ID, "a6"},
		})
		assertFlat(t, lkArticles(db).ValuesList(),
			[]any{f.a5.ID, f.a6.ID, f.a4.ID, f.a2.ID, f.a3.ID, f.a7.ID, f.a1.ID})
		assertValuesList(t, lkArticles(db).ValuesList("headline"), [][]any{
			{"Article 5"}, {"Article 6"}, {"Article 4"}, {"Article 2"}, {"Article 3"}, {"Article 7"}, {"Article 1"},
		})
		byID := []*lkArticle{f.a1, f.a2, f.a3, f.a4, f.a5, f.a6, f.a7}
		ids := make([][]any, len(byID))
		for i, a := range byID {
			ids[i] = []any{a.ID}
		}
		assertValuesList(t, orm.Query[lkArticle](db).ValuesList("id").OrderBy("id"), ids)
		assertFlat(t, orm.Query[lkArticle](db).ValuesList("id").OrderBy("id"),
			[]any{f.a1.ID, f.a2.ID, f.a3.ID, f.a4.ID, f.a5.ID, f.a6.ID, f.a7.ID})
		plucked, err := orm.Pluck[int64](ctx, orm.Query[lkArticle](db).OrderBy("id"), "id")
		if err != nil {
			t.Fatalf("Pluck: %v", err)
		}
		djangotest.AssertSequenceEqual(t, plucked, lkIDs(byID...))
		plusOne := lkArticles(db).Extra(orm.Extra{Select: []orm.ExtraSelect{{Name: "id_plus_one", SQL: "id+1"}}}).
			OrderBy("id")
		assertValuesList(t, plusOne.ValuesList("id"), ids)
		plusOneFirst := make([][]any, len(byID))
		plusOneLast := make([][]any, len(byID))
		for i, a := range byID {
			plusOneFirst[i] = []any{a.ID + 1, a.ID}
			plusOneLast[i] = []any{a.ID, a.ID + 1}
		}
		assertValuesList(t, plusOne.ValuesList("id_plus_one", "id"), plusOneFirst)
		assertValuesList(t, plusOne.ValuesList("id", "id_plus_one"), plusOneLast)
		args := []string{"name", "article__headline", "article__tag__name"}
		row := func(au *lkAuthor, a *lkArticle, tg *lkTag) []any {
			return []any{au.Name, a.Headline, tg.Name}
		}
		assertValuesList(t, lkAuthors(db).ValuesList(args...).OrderBy("name", "article__headline", "article__tag__name"),
			[][]any{
				row(f.au1, f.a1, f.t1),
				row(f.au1, f.a2, f.t1),
				row(f.au1, f.a3, f.t1),
				row(f.au1, f.a3, f.t2),
				row(f.au1, f.a4, f.t2),
				row(f.au2, f.a5, f.t2),
				row(f.au2, f.a5, f.t3),
				row(f.au2, f.a6, f.t3),
				row(f.au2, f.a7, f.t3),
			})
		_, err = orm.Query[lkArticle](db).ValuesList("id", "headline").Flat(ctx)
		assertErrorContains(t, err, "Flat is not valid when ValuesList is called with more than one field")
	})
}

// Ported from Django: tests/lookup/tests.py::LookupTests.test_get_next_previous_by
func TestLookupGetNextPreviousBy(t *testing.T) {
	djangotest.EachDB(t, lkModels(), func(t *testing.T, db *orm.DB) {
		ctx := context.Background()
		f := lkSetUp(t, db)
		next := func(a *lkArticle, filters ...any) string {
			t.Helper()
			got, err := orm.GetNextBy(ctx, db, a, "pub_date", filters...)
			if err != nil {
				t.Fatal(err)
			}
			return got.Headline
		}
		previous := func(a *lkArticle) string {
			t.Helper()
			got, err := orm.GetPreviousBy(ctx, db, a, "pub_date")
			if err != nil {
				t.Fatal(err)
			}
			return got.Headline
		}
		// Every date and datetime field has GetNextBy and GetPreviousBy. In
		// the case of identical date values, they use the ID as a fallback
		// check. This guarantees that no records are skipped or duplicated.
		djangotest.AssertEqual(t, next(f.a1), "Article 2")
		djangotest.AssertEqual(t, next(f.a2), "Article 3")
		djangotest.AssertEqual(t, next(f.a2, "headline__endswith", "6"), "Article 6")
		djangotest.AssertEqual(t, next(f.a3), "Article 7")
		djangotest.AssertEqual(t, next(f.a4), "Article 6")
		if _, err := orm.GetNextBy(ctx, db, f.a5, "pub_date"); !errors.Is(err, orm.ErrDoesNotExist) {
			t.Fatalf("GetNextBy of the last article: got %v, want ErrDoesNotExist", err)
		}
		djangotest.AssertEqual(t, next(f.a6), "Article 5")
		djangotest.AssertEqual(t, next(f.a7), "Article 4")

		djangotest.AssertEqual(t, previous(f.a7), "Article 3")
		djangotest.AssertEqual(t, previous(f.a6), "Article 4")
		djangotest.AssertEqual(t, previous(f.a5), "Article 6")
		djangotest.AssertEqual(t, previous(f.a4), "Article 7")
		djangotest.AssertEqual(t, previous(f.a3), "Article 2")
		djangotest.AssertEqual(t, previous(f.a2), "Article 1")
	})
}

// Ported from Django: tests/lookup/tests.py::LookupTests.test_escaping
func TestLookupEscaping(t *testing.T) {
	djangotest.EachDB(t, lkModels(), func(t *testing.T, db *orm.DB) {
		f := lkSetUp(t, db)
		// Underscores, percent signs and backslashes have special meaning in the
		// underlying SQL code, but the ORM handles the quoting of them
		// automatically.
		a8, a9, a10 := lkSpecials(t, db)

		djangotest.AssertQuerySetEqual(t,
			lkArticles(db).Filter("headline__startswith", "Article"),
			lkIDs(a10, a9, a8, f.a5, f.a6, f.a4, f.a2, f.a3, f.a7, f.a1), lkID)
		djangotest.AssertQuerySetEqual(t,
			lkArticles(db).Filter("headline__startswith", "Article_"), lkIDs(a8), lkID)
		djangotest.AssertQuerySetEqual(t,
			lkArticles(db).Filter("headline__startswith", "Article%"), lkIDs(a9), lkID)
		djangotest.AssertQuerySetEqual(t,
			lkArticles(db).Filter("headline__contains", `\`), lkIDs(a10), lkID)
	})
}

// Ported from Django: tests/lookup/tests.py::LookupTests.test_exclude
func TestLookupExclude(t *testing.T) {
	djangotest.EachDB(t, lkModels(), func(t *testing.T, db *orm.DB) {
		f := lkSetUp(t, db)
		a8, a9, a10 := lkSpecials(t, db)

		// Exclude is the opposite of Filter when doing lookups.
		djangotest.AssertQuerySetEqual(t,
			lkArticles(db).Filter("headline__contains", "Article").Exclude("headline__contains", "with"),
			lkIDs(f.a5, f.a6, f.a4, f.a2, f.a3, f.a7, f.a1), lkID)
		djangotest.AssertQuerySetEqual(t,
			lkArticles(db).Exclude("headline__startswith", "Article_"),
			lkIDs(a10, a9, f.a5, f.a6, f.a4, f.a2, f.a3, f.a7, f.a1), lkID)
		djangotest.AssertQuerySetEqual(t,
			lkArticles(db).Exclude("headline", "Article 7"),
			lkIDs(a10, a9, a8, f.a5, f.a6, f.a4, f.a2, f.a3, f.a1), lkID)
	})
}

// Ported from Django: tests/lookup/tests.py::LookupTests.test_none
func TestLookupNone(t *testing.T) {
	djangotest.EachDB(t, lkModels(), func(t *testing.T, db *orm.DB) {
		lkSetUp(t, db)
		ctx := context.Background()
		// None returns a queryset that behaves like any other queryset.
		djangotest.AssertQuerySetEqual(t, lkArticles(db).None(), []int64{}, lkID)
		djangotest.AssertQuerySetEqual(t,
			lkArticles(db).None().Filter("headline__startswith", "Article"), []int64{}, lkID)
		djangotest.AssertQuerySetEqual(t,
			lkArticles(db).Filter("headline__startswith", "Article").None(), []int64{}, lkID)
		n, err := lkArticles(db).None().Count(ctx)
		if err != nil {
			t.Fatalf("Count: %v", err)
		}
		djangotest.AssertEqual(t, n, int64(0))
		n, err = lkArticles(db).None().Update(ctx, "headline", "This should not take effect")
		if err != nil {
			t.Fatalf("Update: %v", err)
		}
		djangotest.AssertEqual(t, n, int64(0))
		rows, err := itCollect(lkArticles(db).None().Iterator(ctx, 0))
		if err != nil {
			t.Fatalf("Iterator: %v", err)
		}
		djangotest.AssertEqual(t, len(rows), 0)
	})
}

// Ported from Django: tests/lookup/tests.py::LookupTests.test_in
func TestLookupIn(t *testing.T) {
	djangotest.EachDB(t, lkModels(), func(t *testing.T, db *orm.DB) {
		f := lkSetUp(t, db)

		djangotest.AssertQuerySetEqual(t,
			lkArticles(db).Exclude("id__in", []int64{}),
			lkIDs(f.a5, f.a6, f.a4, f.a2, f.a3, f.a7, f.a1), lkID)
	})
}

// Ported from Django: tests/lookup/tests.py::LookupTests.test_in_empty_list
func TestLookupInEmptyList(t *testing.T) {
	djangotest.EachDB(t, lkModels(), func(t *testing.T, db *orm.DB) {
		lkSetUp(t, db)

		djangotest.AssertQuerySetEqual(t, lkArticles(db).Filter("id__in", []int64{}), []int64{}, lkID)
	})
}

// Ported from Django: tests/lookup/tests.py::LookupTests.test_in_keeps_value_ordering
//
// Django reads the SQL with the values inlined. Here the values are bound
// parameters, so the port checks their order.
func TestLookupInKeepsValueOrdering(t *testing.T) {
	djangotest.EachDB(t, lkModels(), func(t *testing.T, db *orm.DB) {
		lkSetUp(t, db)
		slugs := []string{"a1", "a2", "a3", "a4", "a5", "a6", "a7"}

		qc := djangotest.CaptureQueries(db)
		_, err := orm.Query[lkArticle](db).Filter("slug__in", slugs).Values("pk").All(context.Background())
		qc.Stop()
		if err != nil {
			t.Fatalf("Values: %v", err)
		}
		queries := qc.Queries()
		if len(queries) != 1 {
			t.Fatalf("%d queries executed, 1 expected", len(queries))
		}
		want := make([]any, len(slugs))
		for i, s := range slugs {
			want[i] = s
		}
		djangotest.AssertSequenceEqual(t, queries[0].Args, want)
	})
}

// Ported from Django: tests/lookup/tests.py::LookupTests.test_in_ignore_none
func TestLookupInIgnoreNone(t *testing.T) {
	djangotest.EachDB(t, lkModels(), func(t *testing.T, db *orm.DB) {
		f := lkSetUp(t, db)

		qc := djangotest.CaptureQueries(db)
		djangotest.AssertQuerySetEqual(t,
			lkArticles(db).Filter("id__in", []any{nil, f.a1.ID}), lkIDs(f.a1), lkID)
		qc.Stop()
		queries := qc.Queries()
		if len(queries) != 1 {
			t.Fatalf("%d queries executed, 1 expected", len(queries))
		}
		// Only the primary key is bound: the nil is dropped from the list.
		djangotest.AssertSequenceEqual(t, queries[0].Args, []any{f.a1.ID})
	})
}

// Ported from Django: tests/lookup/tests.py::LookupTests.test_in_ignore_solo_none
func TestLookupInIgnoreSoloNone(t *testing.T) {
	djangotest.EachDB(t, lkModels(), func(t *testing.T, db *orm.DB) {
		lkSetUp(t, db)

		djangotest.AssertNumQueries(t, db, 0, func() {
			djangotest.AssertQuerySetEqual(t, lkArticles(db).Filter("id__in", []any{nil}), []int64{}, lkID)
		})
	})
}

// Ported from Django: tests/lookup/tests.py::LookupTests.test_in_select_mismatch
func TestLookupInSelectMismatch(t *testing.T) {
	djangotest.EachDB(t, lkModels(), func(t *testing.T, db *orm.DB) {
		lkSetUp(t, db)

		_, err := orm.Query[lkArticle](db).
			Filter("id__in", orm.Query[lkArticle](db).Values("id", "headline")).All(context.Background())
		assertErrorContains(t, err,
			"the QuerySet value for the 'in' lookup must have 1 selected fields (received 2)")
	})
}

// Ported from Django: tests/lookup/tests.py::LookupTests.test_error_messages
func TestLookupErrorMessages(t *testing.T) {
	djangotest.EachDB(t, lkModels(), func(t *testing.T, db *orm.DB) {
		// Programming errors are pointed out with nice error messages.
		_, err := orm.Query[lkArticle](db).Filter("pub_date_year", "2005").Count(context.Background())
		assertFieldError(t, err, "cannot resolve keyword 'pub_date_year' into field. Choices are: "+
			"author, author_id, headline, id, pub_date, slug, tag")
	})
}

// Ported from Django: tests/lookup/tests.py::LookupTests.test_unsupported_lookups
func TestLookupUnsupportedLookups(t *testing.T) {
	djangotest.EachDB(t, lkModels(), func(t *testing.T, db *orm.DB) {
		ctx := context.Background()
		tests := []struct {
			key   string
			value any
			want  string
		}{
			{"headline__starts", "Article", "unsupported lookup 'starts' for CharField or join on the field " +
				"not permitted, perhaps you meant startswith or istartswith?"},
			{"pub_date__is_null", true, "unsupported lookup 'is_null' for DateTimeField or join on the field " +
				"not permitted, perhaps you meant isnull?"},
			{"pub_date__gobbledygook", "blahblah", "unsupported lookup 'gobbledygook' for DateTimeField or " +
				"join on the field not permitted."},
			{"pub_date__gt__foo", "blahblah", "unsupported lookup 'gt__foo' for DateTimeField or join on the " +
				"field not permitted, perhaps you meant gt or gte?"},
			{"pub_date__gt__", "blahblah", "unsupported lookup 'gt__' for DateTimeField or join on the field " +
				"not permitted, perhaps you meant gt or gte?"},
			{"pub_date__gt__lt", "blahblah", "unsupported lookup 'gt__lt' for DateTimeField or join on the " +
				"field not permitted, perhaps you meant gt or gte?"},
			{"pub_date__gt__lt__foo", "blahblah", "unsupported lookup 'gt__lt__foo' for DateTimeField or join" +
				" on the field not permitted, perhaps you meant gt or gte?"},
		}
		for _, tc := range tests {
			_, err := orm.Query[lkArticle](db).Filter(tc.key, tc.value).All(ctx)
			assertFieldError(t, err, tc.want)
		}
	})
}

// Ported from Django: tests/lookup/tests.py::LookupTests.test_relation_nested_lookup_error
func TestLookupRelationNestedLookupError(t *testing.T) {
	djangotest.EachDB(t, lkModels(), func(t *testing.T, db *orm.DB) {
		// An invalid nested lookup on a related field raises a useful error.
		_, err := orm.Query[lkArticle](db).Filter("author__editor__name", "James").All(context.Background())
		assertFieldError(t, err,
			"unsupported lookup 'editor__name' for ForeignKey or join on the field not permitted.")
		_, err = orm.Query[lkTag](db).Filter("articles__foo", "bar").All(context.Background())
		assertFieldError(t, err,
			"unsupported lookup 'foo' for ForeignKey or join on the field not permitted.")
	})
}

// Ported from Django: tests/lookup/tests.py::LookupTests.test_unsupported_lookup_reverse_foreign_key
func TestLookupUnsupportedLookupReverseForeignKey(t *testing.T) {
	djangotest.EachDB(t, lkModels(), func(t *testing.T, db *orm.DB) {
		_, err := orm.Query[lkAuthor](db).Filter("article__title", "Article 1").All(context.Background())
		assertFieldError(t, err,
			"unsupported lookup 'title' for ManyToOneRel or join on the field not permitted.")
	})
}

// Ported from Django: tests/lookup/tests.py::LookupTests.test_unsupported_lookups_custom_lookups
func TestLookupUnsupportedLookupsCustomLookups(t *testing.T) {
	djangotest.EachDB(t, lkModels(), func(t *testing.T, db *orm.DB) {
		t.Cleanup(orm.RegisterTransform(orm.KindSlug, "length", orm.Length))
		_, err := orm.Query[lkArticle](db).Filter("slug__lengtp", 20).All(context.Background())
		assertFieldError(t, err, "unsupported lookup 'lengtp' for SlugField or join on the field not "+
			"permitted, perhaps you meant length?")
	})
}

// Ported from Django: tests/lookup/tests.py::LookupTests.test_unsupported_lookup_reverse_foreign_key_custom_lookups
func TestLookupUnsupportedLookupReverseForeignKeyCustomLookups(t *testing.T) {
	t.Skip("needs RegisterTransform on a relation field, which the ORM does not have")
}

// Ported from Django: tests/lookup/tests.py::LookupTests.test_filter_by_reverse_related_field_transform
func TestLookupFilterByReverseRelatedFieldTransform(t *testing.T) {
	t.Skip("needs RegisterTransform on a relation field, which the ORM does not have")
}

// lkRegexSetUp replaces the articles with the first set of headlines of
// test_regex.
func lkRegexSetUp(t *testing.T, db *orm.DB, headlines ...string) {
	t.Helper()
	now := time.Now().UTC().Truncate(time.Second)
	articles := make([]*lkArticle, len(headlines))
	for i, h := range headlines {
		// Django leaves the slug NULL; here it has to be unique.
		articles[i] = &lkArticle{PubDate: now, Headline: h, Slug: "regex-" + h}
	}
	if err := orm.Query[lkArticle](db).BulkCreate(context.Background(), articles); err != nil {
		t.Fatalf("BulkCreate: %v", err)
	}
}

// Ported from Django: tests/lookup/tests.py::LookupTests.test_regex
//
// Django compares each regex queryset with an "in" queryset of the expected
// headlines; the port lists the headlines.
func TestLookupRegex(t *testing.T) {
	djangotest.EachDB(t, lkModels(), func(t *testing.T, db *orm.DB) {
		lkSetUp(t, db)
		// Create some articles with a bit more interesting headlines for testing
		// field lookups.
		if _, err := orm.Query[lkArticle](db).Delete(context.Background()); err != nil {
			t.Fatalf("Delete: %v", err)
		}
		lkRegexSetUp(t, db, "f", "fo", "foo", "fooo", "hey-Foo", "bar", "AbBa", "baz", "baxZ")
		check := func(lookup, pattern string, want ...string) {
			t.Helper()
			djangotest.AssertQuerySetEqual(t,
				orm.Query[lkArticle](db).Filter("headline__"+lookup, pattern), want, lkHeadline,
				djangotest.Unordered())
		}

		// zero-or-more
		check("regex", `fo*`, "f", "fo", "foo", "fooo")
		check("iregex", `fo*`, "f", "fo", "foo", "fooo", "hey-Foo")
		// one-or-more
		check("regex", `fo+`, "fo", "foo", "fooo")
		// wildcard
		check("regex", `fooo?`, "foo", "fooo")
		// leading anchor
		check("regex", `^b`, "bar", "baxZ", "baz")
		check("iregex", `^a`, "AbBa")
		// trailing anchor
		check("regex", `z$`, "baz")
		check("iregex", `z$`, "baxZ", "baz")
		// character sets
		check("regex", `ba[rz]`, "bar", "baz")
		check("regex", `ba.[RxZ]`, "baxZ")
		check("iregex", `ba[RxZ]`, "bar", "baxZ", "baz")

		// and more articles:
		lkRegexSetUp(t, db, "foobar", "foobaz", "ooF", "foobarbaz", "zoocarfaz", "barfoobaz", "bazbaRFOO")

		// alternation
		check("regex", `oo(f|b)`, "barfoobaz", "foobar", "foobarbaz", "foobaz")
		check("iregex", `oo(f|b)`, "barfoobaz", "foobar", "foobarbaz", "foobaz", "ooF")
		check("regex", `^foo(f|b)`, "foobar", "foobarbaz", "foobaz")

		// greedy matching
		check("regex", `b.*az`, "barfoobaz", "baz", "bazbaRFOO", "foobarbaz", "foobaz")
		check("iregex", `b.*ar`, "bar", "barfoobaz", "bazbaRFOO", "foobar", "foobarbaz")
	})
}

// Ported from Django: tests/lookup/tests.py::LookupTests.test_regex_backreferencing
//
// Django skips the test on a database without regex backreferences. SQLite
// matches with Go's regexp package here, which has none.
func TestLookupRegexBackreferencing(t *testing.T) {
	djangotest.EachDB(t, lkModels(), func(t *testing.T, db *orm.DB) {
		if db.Dialect().Name() == "sqlite" {
			t.Skip("the regexp function of the SQLite backend has no backreferences")
		}
		// grouping and backreferences
		lkRegexSetUp(t, db, "foobar", "foobaz", "ooF", "foobarbaz", "zoocarfaz", "barfoobaz", "bazbaRFOO")

		assertFlat(t,
			orm.Query[lkArticle](db).Filter("headline__regex", `b(.).*b\1`).OrderBy("headline").ValuesList("headline"),
			[]any{"barfoobaz", "bazbaRFOO", "foobarbaz"})
	})
}

// Ported from Django: tests/lookup/tests.py::LookupTests.test_regex_null
func TestLookupRegexNull(t *testing.T) {
	djangotest.EachDB(t, lkModels(), func(t *testing.T, db *orm.DB) {
		// A regex lookup does not fail on NULL values.
		s := create(t, db, &lkSeason{Year: 2012})
		lkSetNull[lkSeason](t, db, s.ID, "gt")

		djangotest.AssertEqual(t, len(mustAll(t, orm.Query[lkSeason](db).Filter("gt__regex", `^$`))), 0)
	})
}

// Ported from Django: tests/lookup/tests.py::LookupTests.test_textfield_exact_null
func TestLookupTextfieldExactNull(t *testing.T) {
	djangotest.EachDB(t, lkModels(), func(t *testing.T, db *orm.DB) {
		f := lkSetUp(t, db)

		qc := djangotest.CaptureQueries(db)
		djangotest.AssertQuerySetEqual(t, lkAuthors(db).Filter("bio", nil), []int64{f.au2.ID},
			func(a lkAuthor) int64 { return a.ID })
		qc.Stop()
		queries := qc.Queries()
		if len(queries) != 1 {
			t.Fatalf("%d queries executed, 1 expected", len(queries))
		}
		// The column of an IS NULL condition is not wrapped.
		if want := db.Dialect().Quote("bio") + " IS NULL"; !strings.Contains(queries[0].SQL, want) {
			t.Errorf("SQL = %s, want it to contain %s", queries[0].SQL, want)
		}
	})
}

// Ported from Django: tests/lookup/tests.py::LookupTests.test_regex_non_string
func TestLookupRegexNonString(t *testing.T) {
	djangotest.EachDB(t, lkModels(), func(t *testing.T, db *orm.DB) {
		// A regex lookup does not fail on non-string fields.
		s := create(t, db, &lkSeason{Year: 2013, Gt: 444})

		djangotest.AssertQuerySetEqual(t, orm.Query[lkSeason](db).Filter("gt__regex", `^444$`),
			[]int64{s.ID}, func(s lkSeason) int64 { return s.ID })
	})
}

// Ported from Django: tests/lookup/tests.py::LookupTests.test_regex_non_ascii
func TestLookupRegexNonASCII(t *testing.T) {
	djangotest.EachDB(t, lkModels(), func(t *testing.T, db *orm.DB) {
		// A regex lookup does not trip on non-ASCII characters.
		create(t, db, &lkPlayer{Name: "♠"})

		if _, err := orm.Query[lkPlayer](db).Get(context.Background(), "name__regex", "♠"); err != nil {
			t.Errorf("Get: %v", err)
		}
	})
}

// Ported from Django: tests/lookup/tests.py::LookupTests.test_nonfield_lookups
//
// The choices do not list "tag", as in TestLookupErrorMessages.
func TestLookupNonfieldLookups(t *testing.T) {
	djangotest.EachDB(t, lkModels(), func(t *testing.T, db *orm.DB) {
		ctx := context.Background()
		// A lookup query containing non-fields raises the proper error.
		_, err := orm.Query[lkArticle](db).Filter("headline__blahblah", 99).All(ctx)
		assertFieldError(t, err,
			"unsupported lookup 'blahblah' for CharField or join on the field not permitted.")
		_, err = orm.Query[lkArticle](db).Filter("headline__blahblah__exact", 99).All(ctx)
		assertFieldError(t, err,
			"unsupported lookup 'blahblah__exact' for CharField or join on the field not permitted.")
		_, err = orm.Query[lkArticle](db).Filter("blahblah", 99).All(ctx)
		assertFieldError(t, err, "cannot resolve keyword 'blahblah' into field. Choices are: "+
			"author, author_id, headline, id, pub_date, slug, tag")
	})
}

// Ported from Django: tests/lookup/tests.py::LookupTests.test_exact_sliced_queryset_limit_one
func TestLookupExactSlicedQuerysetLimitOne(t *testing.T) {
	djangotest.EachDB(t, lkModels(), func(t *testing.T, db *orm.DB) {
		f := lkSetUp(t, db)

		djangotest.AssertQuerySetEqual(t,
			orm.Query[lkArticle](db).Filter("author", lkAuthors(db).Limit(1)),
			lkIDs(f.a1, f.a2, f.a3, f.a4), lkID, djangotest.Unordered())
	})
}

// Ported from Django: tests/lookup/tests.py::LookupTests.test_exact_sliced_queryset_limit_one_offset
func TestLookupExactSlicedQuerysetLimitOneOffset(t *testing.T) {
	djangotest.EachDB(t, lkModels(), func(t *testing.T, db *orm.DB) {
		f := lkSetUp(t, db)

		djangotest.AssertQuerySetEqual(t,
			orm.Query[lkArticle](db).Filter("author", lkAuthors(db).Offset(1).Limit(1)),
			lkIDs(f.a5, f.a6, f.a7), lkID, djangotest.Unordered())
	})
}

// Ported from Django: tests/lookup/tests.py::LookupTests.test_exact_sliced_queryset_not_limited_to_one
func TestLookupExactSlicedQuerysetNotLimitedToOne(t *testing.T) {
	djangotest.EachDB(t, lkModels(), func(t *testing.T, db *orm.DB) {
		lkSetUp(t, db)
		ctx := context.Background()
		// A Go error string does not end in a period.
		const msg = "the QuerySet value for an exact lookup must be limited to one result using slicing"

		_, err := orm.Query[lkArticle](db).Filter("author", lkAuthors(db).Limit(2)).All(ctx)
		assertErrorContains(t, err, msg)
		_, err = orm.Query[lkArticle](db).Filter("author", lkAuthors(db).Offset(1)).All(ctx)
		assertErrorContains(t, err, msg)
	})
}

// Ported from Django: tests/lookup/tests.py::LookupTests.test_exact_query_rhs_with_selected_columns_mismatch
func TestLookupExactQueryRHSWithSelectedColumnsMismatch(t *testing.T) {
	djangotest.EachDB(t, lkModels(), func(t *testing.T, db *orm.DB) {
		_, err := orm.Query[lkAuthor](db).
			Filter("id", orm.Query[lkAuthor](db).Values("id", "name").Limit(1)).All(context.Background())
		assertErrorContains(t, err,
			"the QuerySet value for the exact lookup must have 1 selected fields (received 2)")
	})
}

// Ported from Django: tests/lookup/tests.py::LookupTests.test_isnull_non_boolean_value
//
// The two querysets of the Django test that filter through reverse relations
// are left out.
func TestLookupIsnullNonBooleanValue(t *testing.T) {
	djangotest.EachDB(t, lkModels(), func(t *testing.T, db *orm.DB) {
		ctx := context.Background()
		// A Go error string does not end in a period.
		const msg = "the QuerySet value for an isnull lookup must be True or False"

		_, err := orm.Query[lkAuthor](db).Filter("alias__isnull", 1).Exists(ctx)
		assertErrorContains(t, err, msg)
		_, err = orm.Query[lkArticle](db).Filter("author__isnull", 1).Exists(ctx)
		assertErrorContains(t, err, msg)
	})
}

// Ported from Django: tests/lookup/tests.py::LookupTests.test_isnull_textfield
func TestLookupIsnullTextfield(t *testing.T) {
	djangotest.EachDB(t, lkModels(), func(t *testing.T, db *orm.DB) {
		f := lkSetUp(t, db)
		id := func(a lkAuthor) int64 { return a.ID }

		djangotest.AssertQuerySetEqual(t, lkAuthors(db).Filter("bio__isnull", true), []int64{f.au2.ID}, id)
		djangotest.AssertQuerySetEqual(t, lkAuthors(db).Filter("bio__isnull", false), []int64{f.au1.ID}, id)
	})
}

// Ported from Django: tests/lookup/tests.py::LookupTests.test_chain_date_time_lookups
func TestLookupChainDateTimeLookups(t *testing.T) {
	djangotest.EachDB(t, lkModels(), func(t *testing.T, db *orm.DB) {
		f := lkSetUp(t, db)
		for _, tc := range []struct {
			key   string
			value int
			want  []*lkArticle
		}{
			{"pub_date__month__gt", 7, []*lkArticle{f.a5, f.a6}},
			{"pub_date__day__gte", 27, []*lkArticle{f.a2, f.a3, f.a4, f.a7}},
			{"pub_date__hour__lt", 8, []*lkArticle{f.a1, f.a2, f.a3, f.a4, f.a7}},
			{"pub_date__minute__lte", 0, []*lkArticle{f.a1, f.a2, f.a3, f.a4, f.a5, f.a6, f.a7}},
		} {
			qs := orm.Query[lkArticle](db).Filter(tc.key, tc.value)
			djangotest.AssertQuerySetEqual(t, qs, lkIDs(tc.want...), lkID, djangotest.Unordered())
		}
	})
}

// Ported from Django: tests/lookup/tests.py::LookupTests.test_lookup_rhs
//
// Go: a Cond is a boolean value as it is, so the second query of the Django
// test, which wraps the Q in an ExpressionWrapper, is the first.
func TestLookupLookupRHS(t *testing.T) {
	djangotest.EachDB(t, lkModels(), func(t *testing.T, db *orm.DB) {
		product := create(t, db, &lkProduct{Name: "GME", QtyTarget: orm.MustDecimal("5000")})
		stock1 := create(t, db, &lkStock{Product: fkOf(product), Short: true, QtyAvailable: orm.MustDecimal("180")})
		stock2 := create(t, db, &lkStock{Product: fkOf(product), Short: false, QtyAvailable: orm.MustDecimal("5100")})
		create(t, db, &lkStock{Product: fkOf(product), Short: false, QtyAvailable: orm.MustDecimal("4000")})

		djangotest.AssertQuerySetEqual(t,
			orm.Query[lkStock](db).Filter("short", orm.Q("qty_available__lt", orm.F("product__qty_target"))),
			[]int64{stock1.ID, stock2.ID}, func(s lkStock) int64 { return s.ID }, djangotest.Unordered())
	})
}

// Ported from Django: tests/lookup/tests.py::LookupTests.test_lookup_direct_value_rhs_unwrapped
//
// Go: the values are bound parameters, so the port checks that the right
// side is a plain placeholder.
func TestLookupLookupDirectValueRHSUnwrapped(t *testing.T) {
	djangotest.EachDB(t, lkModels(), func(t *testing.T, db *orm.DB) {
		lkSetUp(t, db)
		qc := djangotest.CaptureQueries(db)
		djangotest.AssertEqual(t, mustExists(t, orm.Query[lkAuthor](db).Filter(orm.GreaterThan(2, 1))), true)
		qc.Stop()
		queries := qc.Queries()
		if len(queries) != 1 {
			t.Fatalf("%d queries executed, 1 expected", len(queries))
		}
		if !strings.Contains(queries[0].SQL, " > ? ") && !strings.Contains(queries[0].SQL, " > $2 ") {
			t.Errorf("SQL %q does not compare with a plain parameter", queries[0].SQL)
		}
		djangotest.AssertSequenceEqual(t, queries[0].Args, []any{2, 1})
	})
}

// Ported from Django: tests/lookup/tests.py::LookupTests.test_in_different_database
func TestLookupInDifferentDatabase(t *testing.T) {
	otherModels := append(lkModels(), djangotest.Alias("other"))
	run := func(t *testing.T, db, other *orm.DB) {
		_, err := lkArticles(db).Filter("id__in", orm.Query[lkArticle](other)).All(context.Background())
		assertErrorContains(t, err, "subqueries aren't allowed across different databases")
	}
	t.Run("sqlite", func(t *testing.T) {
		run(t, djangotest.NewDB(t, lkModels()...), djangotest.NewDB(t, otherModels...))
	})
	t.Run("postgres", func(t *testing.T) {
		run(t, djangotest.NewPostgresDB(t, lkModels()...), djangotest.NewPostgresDB(t, otherModels...))
	})
}

// No Go counterpart: tests/lookup/tests.py::LookupTests.test_in_ignore_none_with_unhashable_items
//
// Go: a value has no hash that the list of an "in" lookup could need, so
// test_in_ignore_none covers the list with nil.

// Ported from Django: tests/lookup/tests.py::LookupTests.test_lookup_collision
func TestLookupLookupCollision(t *testing.T) {
	djangotest.EachDB(t, lkModels(), func(t *testing.T, db *orm.DB) {
		ctx := context.Background()
		// gt is used as a code number for the year, e.g. 111=>2009.
		season := func(year, gt int64, aways ...string) {
			s := create(t, db, &lkSeason{Year: year, Gt: gt})
			for _, away := range aways {
				create(t, db, &lkGame{Season: fkOf(s), Home: "Houston Astros", Away: away})
			}
		}
		season(2009, 111, "St. Louis Cardinals")
		season(2010, 222, "Chicago Cubs", "Milwaukee Brewers", "St. Louis Cardinals")
		season(2011, 333, "St. Louis Cardinals", "Milwaukee Brewers")
		player := func(name string, args ...any) {
			p := create(t, db, &lkPlayer{Name: name})
			games, err := orm.Query[lkGame](db).Filter(args...).All(ctx)
			if err != nil {
				t.Fatalf("games of %s: %v", name, err)
			}
			ptrs := make([]*lkGame, len(games))
			for i := range games {
				ptrs[i] = &games[i]
			}
			if err := orm.Many[lkGame](db, p, "games").Set(ctx, ptrs); err != nil {
				t.Fatalf("set the games of %s: %v", name, err)
			}
		}
		player("Hunter Pence", "season__year__in", []int64{2009, 2010})
		player("Ivan Rodriquez", "season__year", 2009)
		player("Pedro Feliz", "season__year__in", []int64{2011})
		player("Johnson", "season__year__in", []int64{2011})
		games := func(args ...any) int64 {
			t.Helper()
			return mustCount(t, orm.Query[lkGame](db).Filter(args...))
		}
		players := func(args ...any) int64 {
			t.Helper()
			return mustCount(t, orm.Query[lkPlayer](db).Filter(args...).Distinct())
		}

		// Games in 2010
		djangotest.AssertEqual(t, games("season__year", 2010), 3)
		djangotest.AssertEqual(t, games("season__year__exact", 2010), 3)
		djangotest.AssertEqual(t, games("season__gt", 222), 3)
		djangotest.AssertEqual(t, games("season__gt__exact", 222), 3)

		// Games in 2011
		djangotest.AssertEqual(t, games("season__year", 2011), 2)
		djangotest.AssertEqual(t, games("season__year__exact", 2011), 2)
		djangotest.AssertEqual(t, games("season__gt", 333), 2)
		djangotest.AssertEqual(t, games("season__gt__exact", 333), 2)
		djangotest.AssertEqual(t, games("season__year__gt", 2010), 2)
		djangotest.AssertEqual(t, games("season__gt__gt", 222), 2)

		// Games played in 2010 and 2011
		djangotest.AssertEqual(t, games("season__year__in", []int64{2010, 2011}), 5)
		djangotest.AssertEqual(t, games("season__year__gt", 2009), 5)
		djangotest.AssertEqual(t, games("season__gt__in", []int64{222, 333}), 5)
		djangotest.AssertEqual(t, games("season__gt__gt", 111), 5)

		// Players who played in 2009
		djangotest.AssertEqual(t, players("games__season__year", 2009), 2)
		djangotest.AssertEqual(t, players("games__season__year__exact", 2009), 2)
		djangotest.AssertEqual(t, players("games__season__gt", 111), 2)
		djangotest.AssertEqual(t, players("games__season__gt__exact", 111), 2)

		// Players who played in 2010
		djangotest.AssertEqual(t, players("games__season__year", 2010), 1)
		djangotest.AssertEqual(t, players("games__season__year__exact", 2010), 1)
		djangotest.AssertEqual(t, players("games__season__gt", 222), 1)
		djangotest.AssertEqual(t, players("games__season__gt__exact", 222), 1)

		// Players who played in 2011
		djangotest.AssertEqual(t, players("games__season__year", 2011), 2)
		djangotest.AssertEqual(t, players("games__season__year__exact", 2011), 2)
		djangotest.AssertEqual(t, players("games__season__gt", 333), 2)
		djangotest.AssertEqual(t, players("games__season__year__gt", 2010), 2)
		djangotest.AssertEqual(t, players("games__season__gt__gt", 222), 2)
	})
}

// lkNulled is the transform "nulled" of Django's NulledTextField, whose SQL
// is NULL.
func lkNulled(any) orm.Expr { return orm.RawSQL("NULL") }

// Ported from Django: tests/lookup/tests.py::LookupTests.test_exact_none_transform
//
// Go: RegisterTransform registers the transform for every text field, where
// Django registers it on NulledTextField only.
func TestLookupExactNoneTransform(t *testing.T) {
	t.Cleanup(orm.RegisterTransform(orm.KindText, "nulled", lkNulled))
	djangotest.EachDB(t, lkModels(), func(t *testing.T, db *orm.DB) {
		create(t, db, &lkSeason{Year: 1, NulledTextField: new("not null")})
		seasons := orm.Query[lkSeason](db)
		djangotest.AssertEqual(t, mustExists(t, seasons.Filter("nulled_text_field__isnull", true)), false)
		djangotest.AssertEqual(t, mustExists(t, seasons.Filter("nulled_text_field__nulled__isnull", true)), true)
		djangotest.AssertEqual(t, mustExists(t, seasons.Filter("nulled_text_field__nulled__exact", nil)), true)
		djangotest.AssertEqual(t, mustExists(t, seasons.Filter("nulled_text_field__nulled", nil)), true)
	})
}

// No Go counterpart: tests/lookup/tests.py::LookupTests.test_exact_booleanfield
// No Go counterpart: tests/lookup/tests.py::LookupTests.test_exact_booleanfield_annotation
//
// Go: both test a workaround for MySQL, which is out of scope.

// lkNulledText is a text that is NULL when empty: Django's NulledTextField
// turns "" into None in get_prep_value.
type lkNulledText string

// Value returns nil for the empty text.
func (s lkNulledText) Value() (driver.Value, error) {
	if s == "" {
		return nil, nil
	}
	return string(s), nil
}

// Ported from Django: tests/lookup/tests.py::LookupTests.test_custom_field_none_rhs
//
// Go: the value converts itself with driver.Valuer, where Django's field
// converts it with get_prep_value. A value that converts to nil makes exact
// an isnull lookup, as in Django.
func TestLookupCustomFieldNoneRHS(t *testing.T) {
	djangotest.EachDB(t, lkModels(), func(t *testing.T, db *orm.DB) {
		season := create(t, db, &lkSeason{Year: 2012})
		seasons := orm.Query[lkSeason](db)
		djangotest.AssertEqual(t,
			mustExists(t, seasons.Filter("pk", season.ID, "nulled_text_field__isnull", true)), true)
		djangotest.AssertEqual(t,
			mustExists(t, seasons.Filter("pk", season.ID, "nulled_text_field", lkNulledText(""))), true)
	})
}

// Ported from Django: tests/lookup/tests.py::LookupTests.test_pattern_lookups_with_substr
func TestLookupPatternLookupsWithSubstr(t *testing.T) {
	djangotest.EachDB(t, lkModels(), func(t *testing.T, db *orm.DB) {
		lkSetUp(t, db)
		a := create(t, db, &lkAuthor{Name: "John Smith", Alias: "Johx"})
		b := create(t, db, &lkAuthor{Name: "Rhonda Simpson", Alias: "sonx"})
		tests := []struct {
			lookup string
			want   []*lkAuthor
		}{
			{"startswith", []*lkAuthor{a}},
			{"istartswith", []*lkAuthor{a}},
			{"contains", []*lkAuthor{a, b}},
			{"icontains", []*lkAuthor{a, b}},
			{"endswith", []*lkAuthor{b}},
			{"iendswith", []*lkAuthor{b}},
		}
		for _, tt := range tests {
			t.Run(tt.lookup, func(t *testing.T) {
				want := make([]int64, len(tt.want))
				for i, au := range tt.want {
					want[i] = au.ID
				}
				authors := lkAuthors(db).Filter("name__"+tt.lookup, orm.Substr("alias", 1, 3))
				djangotest.AssertQuerySetEqual(t, authors, want, func(au lkAuthor) int64 { return au.ID },
					djangotest.Unordered())
			})
		}
	})
}

// lkIsNullNoneRHS is the lookup "isnull_none_rhs" of Django's
// NulledTextField, an isnull lookup: it compares whether the value is NULL
// with the value of the lookup.
func lkIsNullNoneRHS(lhs, rhs any) orm.Expr { return orm.Exact(orm.IsNull(lhs, true), rhs) }

// Ported from Django: tests/lookup/tests.py::LookupTests.test_custom_lookup_none_rhs
//
// Go: RegisterLookup registers the lookup for every text field, where Django
// registers it on NulledTextField only. A registered lookup gets nil only as
// "exact" or "iexact", so can_use_none_as_rhs and the check of the lookup
// that build_lookup returns have no counterpart.
func TestLookupCustomLookupNoneRHS(t *testing.T) {
	t.Cleanup(orm.RegisterLookup(orm.KindText, "isnull_none_rhs", lkIsNullNoneRHS))
	djangotest.EachDB(t, lkModels(), func(t *testing.T, db *orm.DB) {
		season := create(t, db, &lkSeason{Year: 2012})
		djangotest.AssertEqual(t, mustExists(t,
			orm.Query[lkSeason](db).Filter("pk", season.ID, "nulled_text_field__isnull_none_rhs", true)), true)
	})
}

// Ported from Django: tests/lookup/tests.py::LookupTests.test_exact_exists
func TestLookupExactExists(t *testing.T) {
	djangotest.EachDB(t, lkModels(), func(t *testing.T, db *orm.DB) {
		lkSetUp(t, db)
		qs := orm.Query[lkArticle](db).Filter("pk", orm.OuterRef("pk"))
		seasons := orm.Query[lkSeason](db).Annotate("pk_exists", orm.Exists(qs)).Filter("pk_exists", orm.Exists(qs))
		all, err := orm.Pluck[int64](context.Background(), orm.Query[lkSeason](db), "pk")
		if err != nil {
			t.Fatalf("Pluck: %v", err)
		}
		djangotest.AssertQuerySetEqual(t, seasons, all, lqID, djangotest.Unordered())
	})
}

// Ported from Django: tests/lookup/tests.py::LookupTests.test_nested_outerref_lhs
func TestLookupNestedOuterRefLHS(t *testing.T) {
	djangotest.EachDB(t, lkModels(), func(t *testing.T, db *orm.DB) {
		f := lkSetUp(t, db)
		ctx := context.Background()
		tag := create(t, db, &lkTag{Name: f.au1.Alias})
		if err := orm.Many[lkArticle](db, tag, "articles").Add(ctx, f.a1); err != nil {
			t.Fatalf("Add: %v", err)
		}
		qs := orm.Query[lkTag](db).Annotate("has_author_alias_match", orm.Exists(
			orm.Query[lkArticle](db).Annotate("author_exists", orm.Exists(
				orm.Query[lkAuthor](db).Filter("alias", orm.OuterRef(orm.OuterRef("name"))),
			)).Filter("author_exists", true),
		))
		got, err := qs.Get(ctx, "has_author_alias_match", true)
		if err != nil {
			t.Fatalf("Get: %v", err)
		}
		djangotest.AssertEqual(t, got.ID, tag.ID)
	})
}

// Ported from Django: tests/lookup/tests.py::LookupTests.test_exact_query_rhs_with_selected_columns
func TestLookupExactQueryRHSWithSelectedColumns(t *testing.T) {
	djangotest.EachDB(t, lkModels(), func(t *testing.T, db *orm.DB) {
		lkSetUp(t, db)
		newestAuthor := create(t, db, &lkAuthor{Name: "Author 2"})
		authorsMaxIDs := orm.Query[lkAuthor](db).Filter("name", "Author 2").
			Values("name").Annotate("max_id", orm.Max("id")).Values("max_id")
		got, err := orm.Query[lkAuthor](db).Filter("id", authorsMaxIDs.Limit(1)).Get(context.Background())
		if err != nil {
			t.Fatalf("Get: %v", err)
		}
		djangotest.AssertEqual(t, got.ID, newestAuthor.ID)
	})
}

// No Go counterpart: tests/lookup/test_lookups.py::LookupTests.test_equality
// No Go counterpart: tests/lookup/test_lookups.py::LookupTests.test_repr
// No Go counterpart: tests/lookup/test_lookups.py::LookupTests.test_hash
// No Go counterpart: tests/lookup/test_lookups.py::YearLookupTests.test_get_bound_params
//
// Go: a lookup is an orm.Expr, which has no equality, hash or repr, and no
// lookup class whose subclasses provide get_bound_params.

// lqFixture is the data of LookupQueryingTests.setUpTestData.
type lqFixture struct {
	s1, s2, s3 *lkSeason
}

// lqSetUp creates the seasons and games of LookupQueryingTests.
func lqSetUp(t *testing.T, db *orm.DB) lqFixture {
	t.Helper()
	var f lqFixture
	f.s1 = create(t, db, &lkSeason{Year: 1942, Gt: 1942})
	f.s2 = create(t, db, &lkSeason{Year: 1842, Gt: 1942, NulledTextField: new("text")})
	f.s3 = create(t, db, &lkSeason{Year: 2042, Gt: 1942})
	create(t, db, &lkGame{Season: fkOf(f.s1), Home: "NY", Away: "Boston"})
	create(t, db, &lkGame{Season: fkOf(f.s1), Home: "NY", Away: "Tampa"})
	create(t, db, &lkGame{Season: fkOf(f.s3), Home: "Boston", Away: "Tampa"})
	return f
}

// lqSeasons returns the seasons ordered by year, which the ports use where
// Django compares the rows in any order.
func lqSeasons(db *orm.DB) *orm.QuerySet[lkSeason] { return orm.Query[lkSeason](db).OrderBy("year") }

// lqID returns the primary key of a season.
func lqID(s lkSeason) int64 { return s.ID }

// lqIDs returns the primary keys of seasons.
func lqIDs(seasons ...*lkSeason) []int64 {
	out := make([]int64, len(seasons))
	for i, s := range seasons {
		out[i] = s.ID
	}
	return out
}

// lqYearPairs checks the year and the annotation name of each season,
// ordered by year.
func lqYearPairs(t *testing.T, qs *orm.QuerySet[lkSeason], name string, want map[int64]bool) {
	t.Helper()
	rows := make([][]any, 0, 3)
	for _, year := range []int64{1842, 1942, 2042} {
		rows = append(rows, []any{year, want[year]})
	}
	assertValuesList(t, qs.OrderBy("year").ValuesList("year", name), rows)
}

// Ported from Django: tests/lookup/tests.py::LookupQueryingTests.test_annotate
func TestLookupQueryingAnnotate(t *testing.T) {
	djangotest.EachDB(t, lkModels(), func(t *testing.T, db *orm.DB) {
		lqSetUp(t, db)
		qs := orm.Query[lkSeason](db).Annotate("equal", orm.Exact(orm.F("year"), 1942))
		lqYearPairs(t, qs, "equal", map[int64]bool{1942: true, 1842: false, 2042: false})
	})
}

// Ported from Django: tests/lookup/tests.py::LookupQueryingTests.test_alias
func TestLookupQueryingAlias(t *testing.T) {
	djangotest.EachDB(t, lkModels(), func(t *testing.T, db *orm.DB) {
		f := lqSetUp(t, db)
		qs := lqSeasons(db).Alias("greater", orm.GreaterThan(orm.F("year"), 1910))
		djangotest.AssertQuerySetEqual(t, qs.Filter("greater", true), lqIDs(f.s1, f.s3), lqID)
	})
}

// Ported from Django: tests/lookup/tests.py::LookupQueryingTests.test_annotate_value_greater_than_value
func TestLookupQueryingAnnotateValueGreaterThanValue(t *testing.T) {
	djangotest.EachDB(t, lkModels(), func(t *testing.T, db *orm.DB) {
		lqSetUp(t, db)
		qs := orm.Query[lkSeason](db).Annotate("greater", orm.GreaterThan(orm.Value(40), orm.Value(30)))
		lqYearPairs(t, qs, "greater", map[int64]bool{1942: true, 1842: true, 2042: true})
	})
}

// Ported from Django: tests/lookup/tests.py::LookupQueryingTests.test_annotate_field_greater_than_field
func TestLookupQueryingAnnotateFieldGreaterThanField(t *testing.T) {
	djangotest.EachDB(t, lkModels(), func(t *testing.T, db *orm.DB) {
		lqSetUp(t, db)
		qs := orm.Query[lkSeason](db).Annotate("greater", orm.GreaterThan(orm.F("year"), orm.F("gt")))
		lqYearPairs(t, qs, "greater", map[int64]bool{1942: false, 1842: false, 2042: true})
	})
}

// Ported from Django: tests/lookup/tests.py::LookupQueryingTests.test_annotate_field_greater_than_value
func TestLookupQueryingAnnotateFieldGreaterThanValue(t *testing.T) {
	djangotest.EachDB(t, lkModels(), func(t *testing.T, db *orm.DB) {
		lqSetUp(t, db)
		qs := orm.Query[lkSeason](db).Annotate("greater", orm.GreaterThan(orm.F("year"), orm.Value(1930)))
		lqYearPairs(t, qs, "greater", map[int64]bool{1942: true, 1842: false, 2042: true})
	})
}

// Ported from Django: tests/lookup/tests.py::LookupQueryingTests.test_annotate_field_greater_than_literal
func TestLookupQueryingAnnotateFieldGreaterThanLiteral(t *testing.T) {
	djangotest.EachDB(t, lkModels(), func(t *testing.T, db *orm.DB) {
		lqSetUp(t, db)
		qs := orm.Query[lkSeason](db).Annotate("greater", orm.GreaterThan(orm.F("year"), 1930))
		lqYearPairs(t, qs, "greater", map[int64]bool{1942: true, 1842: false, 2042: true})
	})
}

// Ported from Django: tests/lookup/tests.py::LookupQueryingTests.test_annotate_literal_greater_than_field
func TestLookupQueryingAnnotateLiteralGreaterThanField(t *testing.T) {
	djangotest.EachDB(t, lkModels(), func(t *testing.T, db *orm.DB) {
		lqSetUp(t, db)
		qs := orm.Query[lkSeason](db).Annotate("greater", orm.GreaterThan(1930, orm.F("year")))
		lqYearPairs(t, qs, "greater", map[int64]bool{1942: false, 1842: true, 2042: false})
	})
}

// Ported from Django: tests/lookup/tests.py::LookupQueryingTests.test_annotate_less_than_float
func TestLookupQueryingAnnotateLessThanFloat(t *testing.T) {
	djangotest.EachDB(t, lkModels(), func(t *testing.T, db *orm.DB) {
		lqSetUp(t, db)
		qs := orm.Query[lkSeason](db).Annotate("lesser", orm.LessThan(orm.F("year"), 1942.1))
		lqYearPairs(t, qs, "lesser", map[int64]bool{1942: true, 1842: true, 2042: false})
	})
}

// Ported from Django: tests/lookup/tests.py::LookupQueryingTests.test_annotate_greater_than_or_equal
func TestLookupQueryingAnnotateGreaterThanOrEqual(t *testing.T) {
	djangotest.EachDB(t, lkModels(), func(t *testing.T, db *orm.DB) {
		lqSetUp(t, db)
		qs := orm.Query[lkSeason](db).Annotate("greater", orm.GreaterThanOrEqual(orm.F("year"), 1942))
		lqYearPairs(t, qs, "greater", map[int64]bool{1942: true, 1842: false, 2042: true})
	})
}

// Ported from Django: tests/lookup/tests.py::LookupQueryingTests.test_annotate_greater_than_or_equal_float
func TestLookupQueryingAnnotateGreaterThanOrEqualFloat(t *testing.T) {
	djangotest.EachDB(t, lkModels(), func(t *testing.T, db *orm.DB) {
		lqSetUp(t, db)
		qs := orm.Query[lkSeason](db).Annotate("greater", orm.GreaterThanOrEqual(orm.F("year"), 1942.1))
		lqYearPairs(t, qs, "greater", map[int64]bool{1942: false, 1842: false, 2042: true})
	})
}

// lqGte is Exact(F("year"), 1942) | GreaterThan(F("year"), 1942) of the
// Django tests. Go: Django's | of two lookups builds a Q, which Q and Or
// build here.
func lqGte() orm.Cond {
	return orm.Q(orm.Exact(orm.F("year"), 1942)).Or(orm.Q(orm.GreaterThan(orm.F("year"), 1942)))
}

// Ported from Django: tests/lookup/tests.py::LookupQueryingTests.test_combined_lookups
func TestLookupQueryingCombinedLookups(t *testing.T) {
	djangotest.EachDB(t, lkModels(), func(t *testing.T, db *orm.DB) {
		lqSetUp(t, db)
		qs := orm.Query[lkSeason](db).Annotate("gte", lqGte())
		lqYearPairs(t, qs, "gte", map[int64]bool{1942: true, 1842: false, 2042: true})
	})
}

// Ported from Django: tests/lookup/tests.py::LookupQueryingTests.test_lookup_in_filter
func TestLookupQueryingLookupInFilter(t *testing.T) {
	djangotest.EachDB(t, lkModels(), func(t *testing.T, db *orm.DB) {
		f := lqSetUp(t, db)
		djangotest.AssertQuerySetEqual(t, lqSeasons(db).Filter(orm.GreaterThan(orm.F("year"), 1910)),
			lqIDs(f.s1, f.s3), lqID)
	})
}

// Ported from Django: tests/lookup/tests.py::LookupQueryingTests.test_isnull_lookup_in_filter
func TestLookupQueryingIsnullLookupInFilter(t *testing.T) {
	djangotest.EachDB(t, lkModels(), func(t *testing.T, db *orm.DB) {
		f := lqSetUp(t, db)
		djangotest.AssertQuerySetEqual(t, lqSeasons(db).Filter(orm.IsNull(orm.F("nulled_text_field"), false)),
			lqIDs(f.s2), lqID)
		djangotest.AssertQuerySetEqual(t, lqSeasons(db).Filter(orm.IsNull(orm.F("nulled_text_field"), true)),
			lqIDs(f.s1, f.s3), lqID)
	})
}

// Ported from Django: tests/lookup/tests.py::LookupQueryingTests.test_in_lookup_in_filter
func TestLookupQueryingInLookupInFilter(t *testing.T) {
	djangotest.EachDB(t, lkModels(), func(t *testing.T, db *orm.DB) {
		f := lqSetUp(t, db)
		tests := []struct {
			years   []int64
			seasons []*lkSeason
		}{
			{[]int64{}, nil},
			{[]int64{1942}, []*lkSeason{f.s1}},
			{[]int64{1842}, []*lkSeason{f.s2}},
			{[]int64{2042}, []*lkSeason{f.s3}},
			{[]int64{1942, 1842}, []*lkSeason{f.s1, f.s2}},
			{[]int64{1942, 2042}, []*lkSeason{f.s1, f.s3}},
			{[]int64{1842, 2042}, []*lkSeason{f.s2, f.s3}},
			{[]int64{1942, 1942, 1942}, []*lkSeason{f.s1}},
			{[]int64{1942, 2042, 1842}, []*lkSeason{f.s1, f.s2, f.s3}},
		}
		for _, tt := range tests {
			t.Run(fmt.Sprint(tt.years), func(t *testing.T) {
				qs := orm.Query[lkSeason](db).Filter(orm.In(orm.F("year"), tt.years)).OrderBy("pk")
				djangotest.AssertQuerySetEqual(t, qs, lqIDs(tt.seasons...), lqID)
			})
		}
	})
}

// Ported from Django: tests/lookup/tests.py::LookupQueryingTests.test_filter_lookup_lhs
func TestLookupQueryingFilterLookupLHS(t *testing.T) {
	djangotest.EachDB(t, lkModels(), func(t *testing.T, db *orm.DB) {
		f := lqSetUp(t, db)
		qs := lqSeasons(db).Annotate("before_20", orm.LessThan(orm.F("year"), 2000)).
			Filter("before_20", orm.LessThan(orm.F("year"), 1900))
		djangotest.AssertQuerySetEqual(t, qs, lqIDs(f.s2, f.s3), lqID)
	})
}

// Ported from Django: tests/lookup/tests.py::LookupQueryingTests.test_filter_wrapped_lookup_lhs
//
// Go: a Cond is a boolean value as it is, without Django's ExpressionWrapper.
func TestLookupQueryingFilterWrappedLookupLHS(t *testing.T) {
	djangotest.EachDB(t, lkModels(), func(t *testing.T, db *orm.DB) {
		lqSetUp(t, db)
		qs := lqSeasons(db).Annotate("before_20", orm.Q("year__lt", 2000)).
			Filter("before_20", orm.LessThan(orm.F("year"), 1900)).ValuesList("year")
		assertFlat(t, qs, []any{int64(1842), int64(2042)})
	})
}

// Ported from Django: tests/lookup/tests.py::LookupQueryingTests.test_filter_exists_lhs
func TestLookupQueryingFilterExistsLHS(t *testing.T) {
	djangotest.EachDB(t, lkModels(), func(t *testing.T, db *orm.DB) {
		f := lqSetUp(t, db)
		qs := lqSeasons(db).Annotate("before_20", orm.Exists(
			orm.Query[lkSeason](db).Filter("pk", orm.OuterRef("pk"), "year__lt", 2000),
		)).Filter("before_20", orm.LessThan(orm.F("year"), 1900))
		djangotest.AssertQuerySetEqual(t, qs, lqIDs(f.s2, f.s3), lqID)
	})
}

// Ported from Django: tests/lookup/tests.py::LookupQueryingTests.test_filter_subquery_lhs
//
// Go: Values takes keys, so the inner query annotates the lookup first.
func TestLookupQueryingFilterSubqueryLHS(t *testing.T) {
	djangotest.EachDB(t, lkModels(), func(t *testing.T, db *orm.DB) {
		f := lqSetUp(t, db)
		qs := lqSeasons(db).Annotate("before_20", orm.Subquery(
			orm.Query[lkSeason](db).Filter("pk", orm.OuterRef("pk")).
				Annotate("lesser", orm.LessThan(orm.F("year"), 2000)).Values("lesser"),
		)).Filter("before_20", orm.LessThan(orm.F("year"), 1900))
		djangotest.AssertQuerySetEqual(t, qs, lqIDs(f.s2, f.s3), lqID)
	})
}

// Ported from Django: tests/lookup/tests.py::LookupQueryingTests.test_combined_lookups_in_filter
func TestLookupQueryingCombinedLookupsInFilter(t *testing.T) {
	djangotest.EachDB(t, lkModels(), func(t *testing.T, db *orm.DB) {
		f := lqSetUp(t, db)
		djangotest.AssertQuerySetEqual(t, lqSeasons(db).Filter(lqGte()), lqIDs(f.s1, f.s3), lqID)
	})
}

// Ported from Django: tests/lookup/tests.py::LookupQueryingTests.test_combined_annotated_lookups_in_filter
func TestLookupQueryingCombinedAnnotatedLookupsInFilter(t *testing.T) {
	djangotest.EachDB(t, lkModels(), func(t *testing.T, db *orm.DB) {
		f := lqSetUp(t, db)
		qs := lqSeasons(db).Annotate("gte", lqGte()).Filter("gte", true)
		djangotest.AssertQuerySetEqual(t, qs, lqIDs(f.s1, f.s3), lqID)
	})
}

// Ported from Django: tests/lookup/tests.py::LookupQueryingTests.test_combined_annotated_lookups_in_filter_false
func TestLookupQueryingCombinedAnnotatedLookupsInFilterFalse(t *testing.T) {
	djangotest.EachDB(t, lkModels(), func(t *testing.T, db *orm.DB) {
		f := lqSetUp(t, db)
		qs := lqSeasons(db).Annotate("gte", lqGte()).Filter("gte", false)
		djangotest.AssertQuerySetEqual(t, qs, lqIDs(f.s2), lqID)
	})
}

// Ported from Django: tests/lookup/tests.py::LookupQueryingTests.test_lookup_in_order_by
func TestLookupQueryingLookupInOrderBy(t *testing.T) {
	djangotest.EachDB(t, lkModels(), func(t *testing.T, db *orm.DB) {
		f := lqSetUp(t, db)
		qs := orm.Query[lkSeason](db).OrderBy(orm.LessThan(orm.F("year"), 1910), orm.F("year"))
		djangotest.AssertQuerySetEqual(t, qs, lqIDs(f.s1, f.s3, f.s2), lqID)
	})
}

// Ported from Django: tests/lookup/tests.py::LookupQueryingTests.test_aggregate_combined_lookup
func TestLookupQueryingAggregateCombinedLookup(t *testing.T) {
	djangotest.EachDB(t, lkModels(), func(t *testing.T, db *orm.DB) {
		lqSetUp(t, db)
		expression := orm.Cast(orm.GreaterThan(orm.F("year"), 1900), orm.Field{Kind: orm.KindInt})
		got, err := orm.Query[lkSeason](db).Aggregate(context.Background(), "modern", orm.Sum(expression))
		if err != nil {
			t.Fatalf("Aggregate: %v", err)
		}
		djangotest.AssertEqual(t, got["modern"], any(int64(2)))
	})
}

// Ported from Django: tests/lookup/tests.py::LookupQueryingTests.test_conditional_expression
func TestLookupQueryingConditionalExpression(t *testing.T) {
	djangotest.EachDB(t, lkModels(), func(t *testing.T, db *orm.DB) {
		lqSetUp(t, db)
		qs := lqSeasons(db).Annotate("century", orm.Case(orm.When{
			Cond: orm.Q(orm.GreaterThan(orm.F("year"), 1900), orm.LessThanOrEqual(orm.F("year"), 2000)),
			Then: orm.Value("20th"),
		}).Default(orm.Value("other"))).Values("year", "century")
		assertValues(t, qs, []map[string]any{
			{"year": int64(1842), "century": "other"},
			{"year": int64(1942), "century": "20th"},
			{"year": int64(2042), "century": "other"},
		})
	})
}

// Ported from Django: tests/lookup/tests.py::LookupQueryingTests.test_multivalued_join_reuse
//
// Go: Django's & of a lookup and a Q builds a Q, which Q builds here, so
// the second query of the Django test is the first.
func TestLookupQueryingMultivaluedJoinReuse(t *testing.T) {
	djangotest.EachDB(t, lkModels(), func(t *testing.T, db *orm.DB) {
		f := lqSetUp(t, db)
		got := mustGet(t, orm.Query[lkSeason](db), orm.Exact(orm.F("games__home"), "NY"), "games__away", "Boston")
		djangotest.AssertEqual(t, got.ID, f.s1.ID)
		got = mustGet(t, orm.Query[lkSeason](db),
			orm.Q(orm.Exact(orm.F("games__home"), "NY"), orm.Exact(orm.F("games__away"), "Boston")))
		djangotest.AssertEqual(t, got.ID, f.s1.ID)
	})
}
