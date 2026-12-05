package orm_test

import (
	"context"
	"testing"

	"github.com/oliverhaas/djangogo/djangotest"
	"github.com/oliverhaas/djangogo/orm"
)

// The ports of Django's tests/custom_lookups/tests.py.

// clAuthor is Author of Django's tests/custom_lookups/models.py.
type clAuthor struct {
	ID            int64
	Name          string    `orm:"max_length=20"`
	Alias         string    `orm:"max_length=20"`
	Age           *int      `orm:"null"`
	Birthdate     *orm.Date `orm:"null"`
	AverageRating *float64  `orm:"null"`
}

// clArticle is Article.
type clArticle struct {
	ID     int64
	Author orm.FK[clAuthor]
}

// clModels returns the models of the custom_lookups app that the ports use.
func clModels() []any {
	return []any{djangotest.App("custom_lookups", &clAuthor{}, &clArticle{})}
}

// clArticleID is the transform of the assertions on articles.
func clArticleID(a clArticle) int64 { return a.ID }

// clAssertUnsupported asserts that filtering qs by key with the value "Isa"
// is the error of the unsupported lookup of the field class.
func clAssertUnsupported[T any](t *testing.T, qs *orm.QuerySet[T], key, lookup, class string) {
	t.Helper()
	_, err := qs.Filter(key, "Isa").All(context.Background())
	assertErrorContains(t, err, "unsupported lookup '"+lookup+"' for "+class)
}

// clID is the transform of the assertions: the primary key of an author.
func clID(a clAuthor) int64 { return a.ID }

// clName is the transform of the assertions on names.
func clName(a clAuthor) string { return a.Name }

// clIDs returns the primary keys of authors.
func clIDs(authors ...*clAuthor) []int64 {
	ids := make([]int64, len(authors))
	for i, a := range authors {
		ids[i] = a.ID
	}
	return ids
}

// clAges creates the authors a1 to a4 with the ages of ages.
func clAges(t *testing.T, db *orm.DB, ages ...int) []*clAuthor {
	t.Helper()
	authors := make([]*clAuthor, len(ages))
	for i, age := range ages {
		authors[i] = create(t, db, &clAuthor{Name: "a" + string(rune('1'+i)), Age: new(age)})
	}
	return authors
}

// clDiv3 is Div3Transform: the remainder of the value divided by 3.
func clDiv3(arg any) orm.Expr { return orm.Mod(arg, 3) }

// clMult3 is Mult3BilateralTransform: three times the value.
func clMult3(arg any) orm.Expr { return orm.Value(3).Mul(arg) }

// clLastDigit is LastDigitTransform: the second character of the value as
// text of two characters.
func clLastDigit(arg any) orm.Expr {
	return orm.Substr(orm.Cast(arg, orm.Field{Kind: orm.KindChar, MaxLength: 2}), 2, 1)
}

// clYear is YearTransform: the year of a date.
func clYear(arg any) orm.Expr { return orm.Extract(arg, "year") }

// clDiv3Lookup is Div3Lookup: whether the value divided by 3 leaves rhs.
func clDiv3Lookup(lhs, rhs any) orm.Expr { return orm.Exact(orm.Mod(lhs, 3), rhs) }

// clInMonth is InMonth: whether the value lies in the month of rhs.
func clInMonth(lhs, rhs any) orm.Expr {
	return orm.Exact(orm.Trunc(lhs, "month"), orm.Trunc(rhs, "month"))
}

// Ported from Django: tests/custom_lookups/tests.py::LookupTests.test_custom_name_lookup
//
// Go: a lookup of a transform is registered for the name of the transform,
// so Exactly is registered for both names of YearTransform.
func TestCustomLookupsCustomNameLookup(t *testing.T) {
	for _, name := range []string{"testyear", "justtheyear"} {
		t.Cleanup(orm.RegisterTransform(orm.KindDate, name, clYear))
		t.Cleanup(orm.RegisterTransformLookup(orm.KindDate, name, "exactly", orm.Exact))
		t.Cleanup(orm.RegisterTransformLookup(orm.KindDate, name, "isactually", orm.Exact))
	}
	djangotest.EachDB(t, clModels(), func(t *testing.T, db *orm.DB) {
		a1 := create(t, db, &clAuthor{Name: "a1", Birthdate: new(orm.NewDate(1981, 2, 16))})
		create(t, db, &clAuthor{Name: "a2", Birthdate: new(orm.NewDate(2012, 2, 29))})
		authors := orm.Query[clAuthor](db)
		djangotest.AssertQuerySetEqual(t, authors.Filter("birthdate__testyear__exactly", 1981), clIDs(a1), clID)
		djangotest.AssertQuerySetEqual(t, authors.Filter("birthdate__justtheyear__isactually", 1981), clIDs(a1), clID)
	})
}

// Ported from Django: tests/custom_lookups/tests.py::LookupTests.test_custom_lookup_with_subquery
//
// Go: NotEqual is registered for the kind of the annotations, where Django
// registers it on every field.
func TestCustomLookupsCustomLookupWithSubquery(t *testing.T) {
	notEqual := func(lhs, rhs any) orm.Expr { return orm.Exact(lhs, rhs).Not() }
	t.Cleanup(orm.RegisterLookup(orm.KindChar, "ne", notEqual))
	djangotest.EachDB(t, clModels(), func(t *testing.T, db *orm.DB) {
		author := create(t, db, &clAuthor{Name: "Isabella"})
		authors := orm.Query[clAuthor](db)
		unknownAge := authors.Filter("age__isnull", true).OrderBy("name").Values("name").Limit(1)
		qs := authors.Annotate("unknown_age", orm.Subquery(unknownAge)).Filter("unknown_age__ne", "Plato")
		djangotest.AssertQuerySetEqual(t, qs, clIDs(author), clID)
		qs = authors.Annotate("unknown_age", orm.Lower(orm.Subquery(unknownAge))).Filter("unknown_age__ne", "plato")
		djangotest.AssertQuerySetEqual(t, qs, clIDs(author), clID)
	})
}

// Ported from Django: tests/custom_lookups/tests.py::LookupTests.test_custom_exact_lookup_none_rhs
func TestCustomLookupsCustomExactLookupNoneRHS(t *testing.T) {
	djangotest.EachDB(t, clModels(), func(t *testing.T, db *orm.DB) {
		author := create(t, db, &clAuthor{Name: "author"})
		t.Cleanup(modelField(t, db, &clAuthor{}, "birthdate").RegisterLookup("exact", orm.Exact))
		if got := mustGet(t, orm.Query[clAuthor](db), "birthdate__exact", nil); got.ID != author.ID {
			t.Errorf("got author %d, want %d", got.ID, author.ID)
		}
	})
}

// Ported from Django: tests/custom_lookups/tests.py::LookupTests.test_basic_lookup
func TestCustomLookupsBasicLookup(t *testing.T) {
	t.Cleanup(orm.RegisterLookup(orm.KindInt, "div3", clDiv3Lookup))
	djangotest.EachDB(t, clModels(), func(t *testing.T, db *orm.DB) {
		a := clAges(t, db, 1, 2, 3, 4)
		authors := orm.Query[clAuthor](db)
		djangotest.AssertQuerySetEqual(t, authors.Filter("age__div3", 0), clIDs(a[2]), clID)
		djangotest.AssertQuerySetEqual(t, authors.Filter("age__div3", 1).OrderBy("age"), clIDs(a[0], a[3]), clID)
		djangotest.AssertQuerySetEqual(t, authors.Filter("age__div3", 2), clIDs(a[1]), clID)
		djangotest.AssertQuerySetEqual(t, authors.Filter("age__div3", 3), []int64{}, clID)
	})
}

// Ported from Django: tests/custom_lookups/tests.py::LookupTests.test_birthdate_month
//
// Go: InMonth compares the months of both sides with Trunc, which runs on
// SQLite as well, where Django's SQL of the lookup is PostgreSQL's.
func TestCustomLookupsBirthdateMonth(t *testing.T) {
	t.Cleanup(orm.RegisterLookup(orm.KindDate, "inmonth", clInMonth))
	djangotest.EachDB(t, clModels(), func(t *testing.T, db *orm.DB) {
		a1 := create(t, db, &clAuthor{Name: "a1", Birthdate: new(orm.NewDate(1981, 2, 16))})
		a2 := create(t, db, &clAuthor{Name: "a2", Birthdate: new(orm.NewDate(2012, 2, 29))})
		a3 := create(t, db, &clAuthor{Name: "a3", Birthdate: new(orm.NewDate(2012, 1, 31))})
		a4 := create(t, db, &clAuthor{Name: "a4", Birthdate: new(orm.NewDate(2012, 3, 1))})
		authors := orm.Query[clAuthor](db)
		for _, tc := range []struct {
			date orm.Date
			want []int64
		}{
			{orm.NewDate(2012, 1, 15), clIDs(a3)},
			{orm.NewDate(2012, 2, 1), clIDs(a2)},
			{orm.NewDate(1981, 2, 28), clIDs(a1)},
			{orm.NewDate(2012, 3, 12), clIDs(a4)},
			{orm.NewDate(2012, 4, 1), []int64{}},
		} {
			djangotest.AssertQuerySetEqual(t, authors.Filter("birthdate__inmonth", tc.date), tc.want, clID)
		}
	})
}

// Ported from Django: tests/custom_lookups/tests.py::LookupTests.test_div3_extract
func TestCustomLookupsDiv3Extract(t *testing.T) {
	t.Cleanup(orm.RegisterTransform(orm.KindInt, "div3", clDiv3))
	djangotest.EachDB(t, clModels(), func(t *testing.T, db *orm.DB) {
		a := clAges(t, db, 1, 2, 3, 4)
		baseqs := orm.Query[clAuthor](db).OrderBy("name")
		djangotest.AssertQuerySetEqual(t, baseqs.Filter("age__div3", 2), clIDs(a[1]), clID)
		djangotest.AssertQuerySetEqual(t, baseqs.Filter("age__div3__lte", 3), clIDs(a...), clID)
		djangotest.AssertQuerySetEqual(t, baseqs.Filter("age__div3__in", []int{0, 2}), clIDs(a[1], a[2]), clID)
		djangotest.AssertQuerySetEqual(t, baseqs.Filter("age__div3__in", []int{2, 4}), clIDs(a[1]), clID)
		djangotest.AssertQuerySetEqual(t, baseqs.Filter("age__div3__gte", 3), []int64{}, clID)
		djangotest.AssertQuerySetEqual(t, baseqs.Filter("age__div3__range", []int{1, 2}), clIDs(a[0], a[1], a[3]), clID)
	})
}

// Ported from Django: tests/custom_lookups/tests.py::LookupTests.test_foreignobject_lookup_registration
//
// Go: the test filters with the lookup, where Django reads get_lookup. A
// lookup of RegisterLookup for the kind of the key stands for Django's
// registration on Field.
func TestCustomLookupsForeignObjectLookupRegistration(t *testing.T) {
	djangotest.EachDB(t, clModels(), func(t *testing.T, db *orm.DB) {
		ctx := context.Background()
		author := create(t, db, &clAuthor{Name: "a1"})
		article := create(t, db, &clArticle{Author: fkOf(author)})
		articles := orm.Query[clArticle](db)

		unregister := orm.RegisterRelationLookup("exactly", orm.Exact)
		djangotest.AssertQuerySetEqual(t, articles.Filter("author__exactly", author), []int64{article.ID}, clArticleID)
		unregister()

		// ForeignObject should ignore regular Field lookups
		pk := modelField(t, db, &clAuthor{}, "id")
		t.Cleanup(orm.RegisterLookup(pk.Kind, "exactly", orm.Exact))
		_, err := articles.Filter("author__exactly", author).All(ctx)
		assertErrorContains(t, err, "unsupported lookup 'exactly' for ForeignKey")
	})
}

// Ported from Django: tests/custom_lookups/tests.py::LookupTests.test_lookups_caching
//
// Go: Go keeps no cache of the lookups. The test checks that the lookup is
// unknown before its registration and after its removal.
func TestCustomLookupsLookupsCaching(t *testing.T) {
	djangotest.EachDB(t, clModels(), func(t *testing.T, db *orm.DB) {
		ctx := context.Background()
		author := create(t, db, &clAuthor{Name: "a1"})
		article := create(t, db, &clArticle{Author: fkOf(author)})
		articles := orm.Query[clArticle](db)
		_, err := articles.Filter("author__exactly", author).All(ctx)
		assertErrorContains(t, err, "unsupported lookup 'exactly' for ForeignKey")
		// registration should bust the cache
		unregister := orm.RegisterRelationLookup("exactly", orm.Exact)
		djangotest.AssertQuerySetEqual(t, articles.Filter("author__exactly", author), []int64{article.ID}, clArticleID)
		// Unregistration should bust the cache.
		unregister()
		_, err = articles.Filter("author__exactly", author).All(ctx)
		assertErrorContains(t, err, "unsupported lookup 'exactly' for ForeignKey")
	})
}

// Ported from Django: tests/custom_lookups/tests.py::BilateralTransformTests.test_bilateral_upper
func TestCustomLookupsBilateralUpper(t *testing.T) {
	t.Cleanup(orm.RegisterBilateralTransform(orm.KindChar, "upper", orm.Upper))
	djangotest.EachDB(t, clModels(), func(t *testing.T, db *orm.DB) {
		author1 := create(t, db, &clAuthor{Name: "Doe"})
		author2 := create(t, db, &clAuthor{Name: "doe"})
		author3 := create(t, db, &clAuthor{Name: "Foo"})
		authors := orm.Query[clAuthor](db)
		djangotest.AssertQuerySetEqual(t, authors.Filter("name__upper", "doe"), clIDs(author1, author2), clID, djangotest.Unordered())
		djangotest.AssertQuerySetEqual(t, authors.Filter("name__upper__contains", "f"), clIDs(author3), clID)
	})
}

// Ported from Django: tests/custom_lookups/tests.py::BilateralTransformTests.test_bilateral_inner_qs
func TestCustomLookupsBilateralInnerQS(t *testing.T) {
	t.Cleanup(orm.RegisterBilateralTransform(orm.KindChar, "upper", orm.Upper))
	djangotest.EachDB(t, clModels(), func(t *testing.T, db *orm.DB) {
		authors := orm.Query[clAuthor](db)
		_, err := authors.Filter("name__upper__in", authors.ValuesList("name")).All(context.Background())
		assertErrorContains(t, err, "bilateral transformations on nested querysets are not implemented")
	})
}

// Ported from Django: tests/custom_lookups/tests.py::BilateralTransformTests.test_bilateral_multi_value
func TestCustomLookupsBilateralMultiValue(t *testing.T) {
	t.Cleanup(orm.RegisterBilateralTransform(orm.KindChar, "upper", orm.Upper))
	djangotest.EachDB(t, clModels(), func(t *testing.T, db *orm.DB) {
		authors := orm.Query[clAuthor](db)
		must(t, authors.BulkCreate(context.Background(), []*clAuthor{{Name: "Foo"}, {Name: "Bar"}, {Name: "Ray"}}))
		djangotest.AssertQuerySetEqual(t,
			authors.Filter("name__upper__in", []string{"foo", "bar", "doe"}).OrderBy("name"),
			[]string{"Bar", "Foo"}, clName)
	})
}

// Ported from Django: tests/custom_lookups/tests.py::BilateralTransformTests.test_div3_bilateral_extract
func TestCustomLookupsDiv3BilateralExtract(t *testing.T) {
	t.Cleanup(orm.RegisterBilateralTransform(orm.KindInt, "div3", clDiv3))
	djangotest.EachDB(t, clModels(), func(t *testing.T, db *orm.DB) {
		a := clAges(t, db, 1, 2, 3, 4)
		baseqs := orm.Query[clAuthor](db).OrderBy("name")
		djangotest.AssertQuerySetEqual(t, baseqs.Filter("age__div3", 2), clIDs(a[1]), clID)
		djangotest.AssertQuerySetEqual(t, baseqs.Filter("age__div3__lte", 3), clIDs(a[2]), clID)
		djangotest.AssertQuerySetEqual(t, baseqs.Filter("age__div3__in", []int{0, 2}), clIDs(a[1], a[2]), clID)
		djangotest.AssertQuerySetEqual(t, baseqs.Filter("age__div3__in", []int{2, 4}), clIDs(a[0], a[1], a[3]), clID)
		djangotest.AssertQuerySetEqual(t, baseqs.Filter("age__div3__gte", 3), clIDs(a...), clID)
		djangotest.AssertQuerySetEqual(t, baseqs.Filter("age__div3__range", []int{1, 2}), clIDs(a[0], a[1], a[3]), clID)
	})
}

// Ported from Django: tests/custom_lookups/tests.py::BilateralTransformTests.test_bilateral_order
func TestCustomLookupsBilateralOrder(t *testing.T) {
	t.Cleanup(orm.RegisterBilateralTransform(orm.KindInt, "mult3", clMult3))
	t.Cleanup(orm.RegisterBilateralTransform(orm.KindInt, "div3", clDiv3))
	djangotest.EachDB(t, clModels(), func(t *testing.T, db *orm.DB) {
		a := clAges(t, db, 1, 2, 3, 4)
		baseqs := orm.Query[clAuthor](db).OrderBy("name")
		// mult3__div3 always leads to 0
		djangotest.AssertQuerySetEqual(t, baseqs.Filter("age__mult3__div3", 42), clIDs(a...), clID)
		djangotest.AssertQuerySetEqual(t, baseqs.Filter("age__div3__mult3", 42), clIDs(a[2]), clID)
	})
}

// Ported from Django: tests/custom_lookups/tests.py::BilateralTransformTests.test_transform_order_by
func TestCustomLookupsTransformOrderBy(t *testing.T) {
	t.Cleanup(orm.RegisterTransform(orm.KindInt, "lastdigit", clLastDigit))
	djangotest.EachDB(t, clModels(), func(t *testing.T, db *orm.DB) {
		a := clAges(t, db, 11, 23, 32, 40)
		qs := orm.Query[clAuthor](db).OrderBy("age__lastdigit")
		djangotest.AssertQuerySetEqual(t, qs, clIDs(a[3], a[0], a[2], a[1]), clID)
	})
}

// Ported from Django: tests/custom_lookups/tests.py::BilateralTransformTests.test_bilateral_fexpr
func TestCustomLookupsBilateralFExpr(t *testing.T) {
	t.Cleanup(orm.RegisterBilateralTransform(orm.KindInt, "mult3", clMult3))
	djangotest.EachDB(t, clModels(), func(t *testing.T, db *orm.DB) {
		a1 := create(t, db, &clAuthor{Name: "a1", Age: new(1), AverageRating: new(3.2)})
		a2 := create(t, db, &clAuthor{Name: "a2", Age: new(2), AverageRating: new(0.5)})
		a3 := create(t, db, &clAuthor{Name: "a3", Age: new(3), AverageRating: new(1.5)})
		a4 := create(t, db, &clAuthor{Name: "a4", Age: new(4)})
		baseqs := orm.Query[clAuthor](db).OrderBy("name")
		djangotest.AssertQuerySetEqual(t, baseqs.Filter("age__mult3", orm.F("age")), clIDs(a1, a2, a3, a4), clID)
		// Same as age >= average_rating
		djangotest.AssertQuerySetEqual(t, baseqs.Filter("age__mult3__gte", orm.F("average_rating")), clIDs(a2, a3), clID)
	})
}

// No Go counterpart: tests/custom_lookups/tests.py::DateTimeLookupTests.test_datetime_output_field
// runs MySQL's from_unixtime, and Go has no MySQL backend.

// clYearLte runs fn on every database with the authors of Django's
// YearLteTests.setUpTestData and the testyear transform of its setUp.
func clYearLte(t *testing.T, fn func(t *testing.T, db *orm.DB, a []*clAuthor)) {
	t.Helper()
	t.Cleanup(orm.RegisterTransform(orm.KindDate, "testyear", clYear))
	djangotest.EachDB(t, clModels(), func(t *testing.T, db *orm.DB) {
		a := []*clAuthor{
			create(t, db, &clAuthor{Name: "a1", Birthdate: new(orm.NewDate(1981, 2, 16))}),
			create(t, db, &clAuthor{Name: "a2", Birthdate: new(orm.NewDate(2012, 2, 29))}),
			create(t, db, &clAuthor{Name: "a3", Birthdate: new(orm.NewDate(2012, 1, 31))}),
			create(t, db, &clAuthor{Name: "a4", Birthdate: new(orm.NewDate(2012, 3, 1))}),
		}
		fn(t, db, a)
	})
}

// Ported from Django: tests/custom_lookups/tests.py::YearLteTests.test_year_lte
//
// Go: testyear is Extract, whose exact and lte compare the date with the
// first or last day of the year, as Django's ExtractYear does, with BETWEEN
// for exact. Django's test checks that its own YearExact, which compares
// with >= and <=, takes the place of the BETWEEN. A lookup of RegisterLookup
// gets the value of the transform, not the date the transform reads, so Go
// has no counterpart of YearExact and YearLte, and the test checks the
// results only. It runs on SQLite as well.
func TestCustomLookupsYearLte(t *testing.T) {
	clYearLte(t, func(t *testing.T, db *orm.DB, a []*clAuthor) {
		baseqs := orm.Query[clAuthor](db).OrderBy("name")
		djangotest.AssertQuerySetEqual(t, baseqs.Filter("birthdate__testyear__lte", 2012), clIDs(a...), clID)
		djangotest.AssertQuerySetEqual(t, baseqs.Filter("birthdate__testyear", 2012), clIDs(a[1], a[2], a[3]), clID)
		djangotest.AssertQuerySetEqual(t, baseqs.Filter("birthdate__testyear__lte", 2011), clIDs(a[0]), clID)
		// The non-optimized version works, too.
		djangotest.AssertQuerySetEqual(t, baseqs.Filter("birthdate__testyear__lt", 2012), clIDs(a[0]), clID)
	})
}

// Ported from Django: tests/custom_lookups/tests.py::YearLteTests.test_year_lte_fexpr
//
// Go: as TestCustomLookupsYearLte, the test runs on SQLite as well.
func TestCustomLookupsYearLteFExpr(t *testing.T) {
	clYearLte(t, func(t *testing.T, db *orm.DB, a []*clAuthor) {
		ctx := context.Background()
		authors := orm.Query[clAuthor](db)
		for i, age := range []int{2011, 2012, 2013} {
			a[i+1].Age = new(age)
			must(t, authors.Save(ctx, a[i+1]))
		}
		baseqs := authors.OrderBy("name")
		djangotest.AssertQuerySetEqual(t, baseqs.Filter("birthdate__testyear__lte", orm.F("age")), clIDs(a[2], a[3]), clID)
		djangotest.AssertQuerySetEqual(t, baseqs.Filter("birthdate__testyear__lt", orm.F("age")), clIDs(a[3]), clID)
	})
}

// No Go counterpart: tests/custom_lookups/tests.py::YearLteTests.test_year_lte_sql,
// tests/custom_lookups/tests.py::YearLteTests.test_postgres_year_exact and
// tests/custom_lookups/tests.py::YearLteTests.test_custom_implementation_year_exact
// check the SQL of YearLte
// and YearExact, which read the date before the transform; see
// TestCustomLookupsYearLte.

// Ported from Django: tests/custom_lookups/tests.py::LookupTransformCallOrderTests.test_call_order
//
// Go: the test checks the errors and that the lookups after the transform
// work. Go has no get_lookup and get_transform calls whose order it could
// track.
func TestCustomLookupsCallOrder(t *testing.T) {
	t.Cleanup(orm.RegisterTransform(orm.KindDate, "testyear", clYear))
	djangotest.EachDB(t, clModels(), func(t *testing.T, db *orm.DB) {
		ctx := context.Background()
		authors := orm.Query[clAuthor](db)
		// junk lookup - tries lookup, then transform, then fails
		_, err := authors.Filter("birthdate__testyear__junk", 2012).All(ctx)
		assertErrorContains(t, err, "unsupported lookup 'junk' for IntegerField or join on the field not permitted")
		// junk transform - tries transform only, then fails
		_, err = authors.Filter("birthdate__testyear__junk__more_junk", 2012).All(ctx)
		assertErrorContains(t, err, "unsupported lookup 'junk__more_junk' for IntegerField or join on the field not permitted")
		// Just getting the year (implied __exact) - lookup only
		_, err = authors.Filter("birthdate__testyear", 2012).All(ctx)
		must(t, err)
		// Just getting the year (explicit __exact) - lookup only
		_, err = authors.Filter("birthdate__testyear__exact", 2012).All(ctx)
		must(t, err)
	})
}

// No Go counterpart: tests/custom_lookups/tests.py::CustomizedMethodsTests.test_overridden_get_lookup,
// tests/custom_lookups/tests.py::CustomizedMethodsTests.test_overridden_get_transform,
// tests/custom_lookups/tests.py::CustomizedMethodsTests.test_overridden_get_lookup_chain and
// tests/custom_lookups/tests.py::CustomizedMethodsTests.test_overridden_get_transform_chain override
// get_lookup and get_transform of a field subclass; Go has no field
// subclasses.

// Ported from Django: tests/custom_lookups/tests.py::SubqueryTransformTests.test_subquery_usage
func TestCustomLookupsSubqueryUsage(t *testing.T) {
	t.Cleanup(orm.RegisterTransform(orm.KindInt, "div3", clDiv3))
	djangotest.EachDB(t, clModels(), func(t *testing.T, db *orm.DB) {
		a := clAges(t, db, 1, 2, 3, 4)
		authors := orm.Query[clAuthor](db)
		qs := authors.OrderBy("name").Filter("id__in", authors.Filter("age__div3", 2))
		djangotest.AssertQuerySetEqual(t, qs, clIDs(a[1]), clID)
	})
}

// Ported from Django: tests/custom_lookups/tests.py::RegisterLookupTests.test_class_lookup
//
// Go: the test checks that the lookup filters while it is registered and is
// unknown after the function that RegisterLookup returns ran, where Django
// reads get_lookup.
func TestCustomLookupsClassLookup(t *testing.T) {
	djangotest.EachDB(t, clModels(), func(t *testing.T, db *orm.DB) {
		ctx := context.Background()
		author := create(t, db, &clAuthor{Name: "Isabella"})
		create(t, db, &clAuthor{Name: "Plato"})
		authors := orm.Query[clAuthor](db)
		unregister := orm.RegisterLookup(orm.KindChar, "sw", orm.StartsWith)
		djangotest.AssertQuerySetEqual(t, authors.Filter("name__sw", "Isa"), clIDs(author), clID)
		unregister()
		_, err := authors.Filter("name__sw", "Isa").All(ctx)
		assertErrorContains(t, err, "unsupported lookup 'sw' for CharField")
	})
}

// Ported from Django: tests/custom_lookups/tests.py::RegisterLookupTests.test_instance_lookup
//
// Go: the test filters with the lookup, where Django reads get_lookup and
// instance_lookups.
func TestCustomLookupsInstanceLookup(t *testing.T) {
	djangotest.EachDB(t, clModels(), func(t *testing.T, db *orm.DB) {
		author := create(t, db, &clAuthor{Name: "Isabella", Alias: "Isa"})
		create(t, db, &clAuthor{Name: "Plato", Alias: "Isabella"})
		authors := orm.Query[clAuthor](db)
		unregister := modelField(t, db, &clAuthor{}, "name").RegisterLookup("sw", orm.StartsWith)
		djangotest.AssertQuerySetEqual(t, authors.Filter("name__sw", "Isa"), clIDs(author), clID)
		clAssertUnsupported(t, authors, "alias__sw", "sw", "CharField")
		unregister()
		clAssertUnsupported(t, authors, "name__sw", "sw", "CharField")
		clAssertUnsupported(t, authors, "alias__sw", "sw", "CharField")
	})
}

// Ported from Django: tests/custom_lookups/tests.py::RegisterLookupTests.test_instance_lookup_override_class_lookups
//
// Go: the test filters with the lookup, where Django reads get_lookup.
func TestCustomLookupsInstanceLookupOverrideClassLookups(t *testing.T) {
	djangotest.EachDB(t, clModels(), func(t *testing.T, db *orm.DB) {
		a1 := create(t, db, &clAuthor{Name: "Isabella", Alias: "Bea"})
		a2 := create(t, db, &clAuthor{Name: "Bea", Alias: "Isabella"})
		authors := orm.Query[clAuthor](db).OrderBy("id")
		unregisterClass := orm.RegisterLookup(orm.KindChar, "st_end", orm.StartsWith)
		unregisterAlias := modelField(t, db, &clAuthor{}, "alias").RegisterLookup("st_end", orm.EndsWith)
		djangotest.AssertQuerySetEqual(t, authors.Filter("name__st_end", "Isa"), clIDs(a1), clID)
		djangotest.AssertQuerySetEqual(t, authors.Filter("alias__st_end", "bella"), clIDs(a2), clID)
		unregisterAlias()
		djangotest.AssertQuerySetEqual(t, authors.Filter("name__st_end", "Isa"), clIDs(a1), clID)
		djangotest.AssertQuerySetEqual(t, authors.Filter("alias__st_end", "Isa"), clIDs(a2), clID)
		unregisterClass()
		clAssertUnsupported(t, authors, "name__st_end", "st_end", "CharField")
		clAssertUnsupported(t, authors, "alias__st_end", "st_end", "CharField")
	})
}

// Ported from Django: tests/custom_lookups/tests.py::RegisterLookupTests.test_instance_lookup_override
//
// Go: each registration returns the function that removes it, where
// Django's register_lookup context removes the name.
func TestCustomLookupsInstanceLookupOverride(t *testing.T) {
	djangotest.EachDB(t, clModels(), func(t *testing.T, db *orm.DB) {
		a1 := create(t, db, &clAuthor{Name: "Isabella"})
		a2 := create(t, db, &clAuthor{Name: "Abella"})
		authors := orm.Query[clAuthor](db)
		name := modelField(t, db, &clAuthor{}, "name")
		unregisterStart := name.RegisterLookup("st_end", orm.StartsWith)
		djangotest.AssertQuerySetEqual(t, authors.Filter("name__st_end", "Isa"), clIDs(a1), clID)
		unregisterEnd := name.RegisterLookup("st_end", orm.EndsWith)
		djangotest.AssertQuerySetEqual(t, authors.Filter("name__st_end", "bella"), clIDs(a1, a2), clID, djangotest.Unordered())
		unregisterEnd()
		unregisterStart()
		clAssertUnsupported(t, authors, "name__st_end", "st_end", "CharField")
	})
}

// Ported from Django: tests/custom_lookups/tests.py::RegisterLookupTests.test_lookup_on_transform
//
// Go: the transform is Lower on char fields, whose value StartsWith and
// EndsWith compare as text, where Django registers them on Div3Transform. The
// test filters with the lookups, where Django reads get_lookups.
func TestCustomLookupsLookupOnTransform(t *testing.T) {
	t.Cleanup(orm.RegisterTransform(orm.KindChar, "lower", orm.Lower))
	djangotest.EachDB(t, clModels(), func(t *testing.T, db *orm.DB) {
		author := create(t, db, &clAuthor{Name: "Isabella"})
		create(t, db, &clAuthor{Name: "Plato"})
		authors := orm.Query[clAuthor](db)
		unregisterSW := orm.RegisterTransformLookup(orm.KindChar, "lower", "sw", orm.StartsWith)
		unregisterEW := orm.RegisterTransformLookup(orm.KindChar, "lower", "ew", orm.EndsWith)
		djangotest.AssertQuerySetEqual(t, authors.Filter("name__lower__sw", "isa"), clIDs(author), clID)
		djangotest.AssertQuerySetEqual(t, authors.Filter("name__lower__ew", "ella"), clIDs(author), clID)
		clAssertUnsupported(t, authors, "name__sw", "sw", "CharField")
		unregisterEW()
		djangotest.AssertQuerySetEqual(t, authors.Filter("name__lower__sw", "isa"), clIDs(author), clID)
		clAssertUnsupported(t, authors, "name__lower__ew", "ew", "CharField")
		unregisterSW()
		clAssertUnsupported(t, authors, "name__lower__sw", "sw", "CharField")
	})
}

// Ported from Django: tests/custom_lookups/tests.py::RegisterLookupTests.test_transform_on_field
//
// Go: the transform is Lower, where Django registers Div3Transform on the
// char fields. The test filters with the transform, where Django reads
// get_transform.
func TestCustomLookupsTransformOnField(t *testing.T) {
	djangotest.EachDB(t, clModels(), func(t *testing.T, db *orm.DB) {
		author := create(t, db, &clAuthor{Name: "Isabella", Alias: "Isa"})
		authors := orm.Query[clAuthor](db)
		unregister := orm.RegisterTransform(orm.KindChar, "lower", orm.Lower)
		djangotest.AssertQuerySetEqual(t, authors.Filter("alias__lower", "isa"), clIDs(author), clID)
		djangotest.AssertQuerySetEqual(t, authors.Filter("name__lower", "isabella"), clIDs(author), clID)
		unregister()
		unregister = modelField(t, db, &clAuthor{}, "alias").RegisterTransform("lower", orm.Lower)
		djangotest.AssertQuerySetEqual(t, authors.Filter("alias__lower", "isa"), clIDs(author), clID)
		clAssertUnsupported(t, authors, "name__lower", "lower", "CharField")
		unregister()
		clAssertUnsupported(t, authors, "alias__lower", "lower", "CharField")
		clAssertUnsupported(t, authors, "name__lower", "lower", "CharField")
	})
}

// Ported from Django: tests/custom_lookups/tests.py::RegisterLookupTests.test_related_lookup
//
// Go: a lookup of RegisterLookup for the kind of the key stands for Django's
// registration on Field, and RegisterRelationLookup for the registration on
// ForeignKey. The test filters with the lookups, where Django reads
// get_lookup.
func TestCustomLookupsRelatedLookup(t *testing.T) {
	djangotest.EachDB(t, clModels(), func(t *testing.T, db *orm.DB) {
		a1 := create(t, db, &clAuthor{Name: "a1"})
		a2 := create(t, db, &clAuthor{Name: "a2"})
		create(t, db, &clArticle{Author: fkOf(a1)})
		article := create(t, db, &clArticle{Author: fkOf(a2)})
		articles := orm.Query[clArticle](db)
		pk := modelField(t, db, &clAuthor{}, "id")
		unregister := orm.RegisterLookup(pk.Kind, "sw", orm.StartsWith)
		_, err := articles.Filter("author__sw", "1").All(context.Background())
		assertErrorContains(t, err, "unsupported lookup 'sw' for ForeignKey")
		unregister()
		t.Cleanup(orm.RegisterRelationLookup("rmt", orm.GreaterThan))
		djangotest.AssertQuerySetEqual(t, articles.Filter("author__rmt", a1), []int64{article.ID}, clArticleID)
	})
}

// Ported from Django: tests/custom_lookups/tests.py::RegisterLookupTests.test_instance_related_lookup
//
// Go: the test filters with the lookup, where Django reads get_lookup.
func TestCustomLookupsInstanceRelatedLookup(t *testing.T) {
	djangotest.EachDB(t, clModels(), func(t *testing.T, db *orm.DB) {
		a1 := create(t, db, &clAuthor{Name: "a1"})
		a2 := create(t, db, &clAuthor{Name: "a2"})
		create(t, db, &clArticle{Author: fkOf(a1)})
		article := create(t, db, &clArticle{Author: fkOf(a2)})
		articles := orm.Query[clArticle](db)
		unregister := modelField(t, db, &clArticle{}, "author").RegisterLookup("rmt", orm.GreaterThan)
		djangotest.AssertQuerySetEqual(t, articles.Filter("author__rmt", a1), []int64{article.ID}, clArticleID)
		djangotest.AssertQuerySetEqual(t, articles.Filter("author__rmt", a1.ID), []int64{article.ID}, clArticleID)
		unregister()
		_, err := articles.Filter("author__rmt", a1).All(context.Background())
		assertErrorContains(t, err, "unsupported lookup 'rmt' for ForeignKey")
	})
}
