package orm_test

import (
	"context"
	"errors"
	"fmt"
	"testing"
	"time"

	"github.com/oliverhaas/djangogo/djangotest"
	"github.com/oliverhaas/djangogo/orm"
)

// basArticle is Django's basic.Article, without its Meta.ordering. It embeds
// orm.RelCache for the cached relations of the refresh tests.
type basArticle struct {
	orm.RelCache
	ID       int64
	Headline string `orm:"max_length=100;default=Default headline"`
	PubDate  time.Time
}

// basFeaturedArticle is Django's basic.FeaturedArticle.
type basFeaturedArticle struct {
	ID      int64
	Article orm.O2O[basArticle] `orm:"on_delete=cascade;related_name=featured"`
}

// basSelfRef is Django's basic.SelfRef, without the __str__ that the refresh
// tests do not use.
type basSelfRef struct {
	ID           int64
	Selfref      orm.FK[basSelfRef] `orm:"null;blank;on_delete=set_null;related_name=+"`
	Article      orm.FK[basArticle] `orm:"null;blank;on_delete=set_null"`
	ArticleCited orm.FK[basArticle] `orm:"null;blank;on_delete=set_null;related_name=cited"`
}

// basModels returns the models of Django's basic test app.
func basModels() []any {
	return []any{djangotest.App("basic", &basArticle{}, &basFeaturedArticle{}, &basSelfRef{})}
}

// basSave saves an article and fails the test on an error.
func basSave(t *testing.T, db *orm.DB, a *basArticle) {
	t.Helper()
	if err := orm.Query[basArticle](db).Save(context.Background(), a); err != nil {
		t.Fatalf("Save: %v", err)
	}
}

// basGet returns the one article the arguments match.
func basGet(t *testing.T, db *orm.DB, args ...any) basArticle {
	t.Helper()
	a, err := orm.Query[basArticle](db).Get(context.Background(), args...)
	if err != nil {
		t.Fatalf("Get: %v", err)
	}
	return a
}

// basAssertSame checks that two articles are the same row with the same
// values. Times are compared as instants.
func basAssertSame(t *testing.T, got basArticle, want *basArticle) {
	t.Helper()
	if got.ID != want.ID || got.Headline != want.Headline || !got.PubDate.Equal(want.PubDate) {
		t.Errorf("got %+v, want %+v", got, *want)
	}
}

// basSetUpLookup creates the article of Django's ModelLookupTest.
func basSetUpLookup(t *testing.T, db *orm.DB) *basArticle {
	t.Helper()
	a := &basArticle{Headline: "Swallow programs in Python", PubDate: day(2005, 7, 28)}
	basSave(t, db, a)
	return a
}

// Ported from Django: tests/basic/tests.py::ModelInstanceCreationTests.test_object_is_not_written_to_database_until_save_was_called
func TestBasicObjectIsNotWrittenToDatabaseUntilSaveWasCalled(t *testing.T) {
	djangotest.EachDB(t, basModels(), func(t *testing.T, db *orm.DB) {
		a := &basArticle{Headline: "Parrot programs in Python", PubDate: day(2005, 7, 28)}
		djangotest.AssertEqual(t, a.ID, int64(0))
		djangotest.AssertEqual(t, mustCount(t, orm.Query[basArticle](db)), int64(0))
		basSave(t, db, a)
		if a.ID == 0 {
			t.Error("Save did not set the primary key")
		}
		djangotest.AssertEqual(t, mustCount(t, orm.Query[basArticle](db)), int64(1))
	})
}

// Ported from Django: tests/basic/tests.py::ModelInstanceCreationTests.test_autofields_generate_different_values_for_each_instance
func TestBasicAutofieldsGenerateDifferentValuesForEachInstance(t *testing.T) {
	djangotest.EachDB(t, basModels(), func(t *testing.T, db *orm.DB) {
		a1 := create(t, db, &basArticle{Headline: "First", PubDate: day(2005, 7, 30)})
		a2 := create(t, db, &basArticle{Headline: "First", PubDate: day(2005, 7, 30)})
		a3 := create(t, db, &basArticle{Headline: "First", PubDate: day(2005, 7, 30)})
		if a3.ID == a1.ID || a3.ID == a2.ID {
			t.Errorf("ids = %d, %d, %d, want three different ones", a1.ID, a2.ID, a3.ID)
		}
	})
}

// Ported from Django: tests/basic/tests.py::ModelInstanceCreationTests.test_can_leave_off_value_for_autofield_and_it_gets_value_on_save
func TestBasicCanLeaveOffValueForAutofieldAndItGetsValueOnSave(t *testing.T) {
	djangotest.EachDB(t, basModels(), func(t *testing.T, db *orm.DB) {
		a := &basArticle{Headline: "Article 5", PubDate: day(2005, 7, 31)}
		basSave(t, db, a)
		djangotest.AssertEqual(t, a.Headline, "Article 5")
		if a.ID == 0 {
			t.Error("Save did not set the primary key")
		}
	})
}

// Ported from Django: tests/basic/tests.py::ModelInstanceCreationTests.test_leaving_off_a_field_with_default_set_the_default_will_be_saved
func TestBasicLeavingOffAFieldWithDefaultSetTheDefaultWillBeSaved(t *testing.T) {
	djangotest.EachDB(t, basModels(), func(t *testing.T, db *orm.DB) {
		a := &basArticle{PubDate: day(2005, 7, 31)}
		basSave(t, db, a)
		djangotest.AssertEqual(t, a.Headline, "Default headline")
		djangotest.AssertEqual(t, basGet(t, db, "pk", a.ID).Headline, "Default headline")
	})
}

// Ported from Django: tests/basic/tests.py::ModelInstanceCreationTests.test_for_datetimefields_saves_as_much_precision_as_was_given
func TestBasicForDatetimefieldsSavesAsMuchPrecisionAsWasGiven(t *testing.T) {
	djangotest.EachDB(t, basModels(), func(t *testing.T, db *orm.DB) {
		for _, pubDate := range []time.Time{
			time.Date(2005, 7, 31, 12, 30, 0, 0, time.UTC),
			time.Date(2005, 7, 31, 12, 30, 45, 0, time.UTC),
		} {
			a := &basArticle{Headline: "Article", PubDate: pubDate}
			basSave(t, db, a)
			if got := basGet(t, db, "id__exact", a.ID).PubDate; !got.Equal(pubDate) {
				t.Errorf("pub_date = %v, want %v", got, pubDate)
			}
		}
	})
}

// Ported from Django: tests/basic/tests.py::ModelInstanceCreationTests.test_saving_an_object_again_does_not_create_a_new_object
func TestBasicSavingAnObjectAgainDoesNotCreateANewObject(t *testing.T) {
	djangotest.EachDB(t, basModels(), func(t *testing.T, db *orm.DB) {
		a := &basArticle{Headline: "original", PubDate: day(2014, 5, 16)}
		basSave(t, db, a)
		currentID := a.ID

		basSave(t, db, a)
		djangotest.AssertEqual(t, a.ID, currentID)

		a.Headline = "Updated headline"
		basSave(t, db, a)
		djangotest.AssertEqual(t, a.ID, currentID)
		djangotest.AssertEqual(t, mustCount(t, orm.Query[basArticle](db)), int64(1))
		djangotest.AssertEqual(t, basGet(t, db).Headline, "Updated headline")
	})
}

// Ported from Django: tests/basic/tests.py::ModelInstanceCreationTests.test_querysets_checking_for_membership
func TestBasicQuerysetsCheckingForMembership(t *testing.T) {
	djangotest.EachDB(t, basModels(), func(t *testing.T, db *orm.DB) {
		pubDate := time.Date(2014, 5, 16, 12, 1, 0, 0, time.UTC)
		for _, headline := range []string{"Parrot programs in Python", "Second article", "Third article"} {
			basSave(t, db, &basArticle{Headline: headline, PubDate: pubDate})
		}
		a := &basArticle{Headline: "Some headline", PubDate: pubDate}
		basSave(t, db, a)

		found := false
		for _, row := range mustAll(t, orm.Query[basArticle](db)) {
			found = found || row.ID == a.ID
		}
		djangotest.AssertEqual(t, found, true)
		exists, err := orm.Query[basArticle](db).Filter("id", a.ID).Exists(context.Background())
		if err != nil {
			t.Fatalf("Exists: %v", err)
		}
		djangotest.AssertEqual(t, exists, true)
	})
}

// basPrimaryKeyWithDBDefault is tests/basic/models.py::PrimaryKeyWithDbDefault.
type basPrimaryKeyWithDBDefault struct {
	UUID int64 `orm:"pk;db_default=1"`
}

// basPrimaryKeyWithFalseyDBDefault is
// tests/basic/models.py::PrimaryKeyWithFalseyDbDefault.
type basPrimaryKeyWithFalseyDBDefault struct {
	UUID int64 `orm:"pk;db_default=0"`
}

// basPrimaryKeyWithDefault is tests/basic/models.py::PrimaryKeyWithDefault.
type basPrimaryKeyWithDefault struct {
	UUID orm.UUID `orm:"pk;default=uuid4"`
}

// basPrimaryKeyWithFalseyDefault is
// tests/basic/models.py::PrimaryKeyWithFalseyDefault.
type basPrimaryKeyWithFalseyDefault struct {
	UUID int64 `orm:"pk;type=int;default=0"`
}

// basChildPrimaryKeyWithDefault is
// tests/basic/models.py::ChildPrimaryKeyWithDefault.
type basChildPrimaryKeyWithDefault struct {
	basPrimaryKeyWithDefault
}

// Ported from Django: tests/basic/tests.py::ModelInstanceCreationTests.test_save_primary_with_default
func TestBasicSavePrimaryWithDefault(t *testing.T) {
	models := []any{djangotest.App("basic", &basPrimaryKeyWithDefault{})}
	djangotest.EachDB(t, models, func(t *testing.T, db *orm.DB) {
		// An UPDATE attempt is skipped when a primary key has default.
		djangotest.AssertNumQueries(t, db, 1, func() {
			if err := orm.Query[basPrimaryKeyWithDefault](db).Save(context.Background(), &basPrimaryKeyWithDefault{}); err != nil {
				t.Fatalf("Save: %v", err)
			}
		})
	})
}

// basPrimaryKeyWithDefaultState is basPrimaryKeyWithDefault with
// orm.RelCache, so that it records whether it is saved.
type basPrimaryKeyWithDefaultState struct {
	orm.RelCache
	UUID orm.UUID `orm:"pk;default=uuid4"`
}

// No Django test exists: Save of a new object whose key has a default skips
// the UPDATE attempt also when the key is set, as Django's save checks
// _state.adding, and Save of a saved object runs the UPDATE.
func TestBasicSaveSetPrimaryWithDefault(t *testing.T) {
	models := []any{djangotest.App("basic", &basPrimaryKeyWithDefaultState{})}
	djangotest.EachDB(t, models, func(t *testing.T, db *orm.DB) {
		ctx := context.Background()
		obj := &basPrimaryKeyWithDefaultState{UUID: orm.NewUUID()}
		djangotest.AssertNumQueries(t, db, 1, func() {
			if err := orm.Query[basPrimaryKeyWithDefaultState](db).Save(ctx, obj); err != nil {
				t.Fatalf("Save: %v", err)
			}
		})
		djangotest.AssertNumQueries(t, db, 1, func() {
			if err := orm.Query[basPrimaryKeyWithDefaultState](db).Save(ctx, obj); err != nil {
				t.Fatalf("Save: %v", err)
			}
		})
		djangotest.AssertEqual(t, mustCount(t, orm.Query[basPrimaryKeyWithDefaultState](db)), int64(1))
	})
}

// Ported from Django: tests/basic/tests.py::ModelInstanceCreationTests.test_save_primary_with_default_force_update
func TestBasicSavePrimaryWithDefaultForceUpdate(t *testing.T) {
	models := []any{djangotest.App("basic", &basPrimaryKeyWithDefault{})}
	djangotest.EachDB(t, models, func(t *testing.T, db *orm.DB) {
		// An UPDATE attempt is made if explicitly requested.
		obj := create(t, db, &basPrimaryKeyWithDefault{})
		djangotest.AssertNumQueries(t, db, 1, func() {
			err := orm.Query[basPrimaryKeyWithDefault](db).Save(context.Background(),
				&basPrimaryKeyWithDefault{UUID: obj.UUID}, orm.ForceUpdate())
			if err != nil {
				t.Fatalf("Save: %v", err)
			}
		})
	})
}

// Ported from Django: tests/basic/tests.py::ModelInstanceCreationTests.test_save_primary_with_db_default
func TestBasicSavePrimaryWithDBDefault(t *testing.T) {
	models := []any{djangotest.App("basic", &basPrimaryKeyWithDBDefault{})}
	djangotest.EachDB(t, models, func(t *testing.T, db *orm.DB) {
		// An UPDATE attempt is skipped when a primary key has db_default.
		obj := &basPrimaryKeyWithDBDefault{}
		djangotest.AssertNumQueries(t, db, 1, func() {
			if err := orm.Query[basPrimaryKeyWithDBDefault](db).Save(context.Background(), obj); err != nil {
				t.Fatalf("Save: %v", err)
			}
		})
		djangotest.AssertEqual(t, obj.UUID, int64(1))
	})
}

// Ported from Django: tests/basic/tests.py::ModelInstanceCreationTests.test_save_parent_primary_with_default
func TestBasicSaveParentPrimaryWithDefault(t *testing.T) {
	models := []any{djangotest.App("basic", &basPrimaryKeyWithDefault{}, &basChildPrimaryKeyWithDefault{})}
	djangotest.EachDB(t, models, func(t *testing.T, db *orm.DB) {
		// An UPDATE attempt is skipped when an inherited primary key has
		// default.
		djangotest.AssertNumQueries(t, db, 2, func() {
			if err := orm.Query[basChildPrimaryKeyWithDefault](db).Save(context.Background(), &basChildPrimaryKeyWithDefault{}); err != nil {
				t.Fatalf("Save: %v", err)
			}
		})
	})
}

// Ported from Django: tests/basic/tests.py::ModelInstanceCreationTests.test_save_primary_with_falsey_default
func TestBasicSavePrimaryWithFalseyDefault(t *testing.T) {
	models := []any{djangotest.App("basic", &basPrimaryKeyWithFalseyDefault{})}
	djangotest.EachDB(t, models, func(t *testing.T, db *orm.DB) {
		djangotest.AssertNumQueries(t, db, 1, func() {
			if err := orm.Query[basPrimaryKeyWithFalseyDefault](db).Save(context.Background(), &basPrimaryKeyWithFalseyDefault{}); err != nil {
				t.Fatalf("Save: %v", err)
			}
		})
	})
}

// Ported from Django: tests/basic/tests.py::ModelInstanceCreationTests.test_save_primary_with_falsey_db_default
func TestBasicSavePrimaryWithFalseyDBDefault(t *testing.T) {
	models := []any{djangotest.App("basic", &basPrimaryKeyWithFalseyDBDefault{})}
	djangotest.EachDB(t, models, func(t *testing.T, db *orm.DB) {
		djangotest.AssertNumQueries(t, db, 1, func() {
			if err := orm.Query[basPrimaryKeyWithFalseyDBDefault](db).Save(context.Background(), &basPrimaryKeyWithFalseyDBDefault{}); err != nil {
				t.Fatalf("Save: %v", err)
			}
		})
	})
}

// No Go counterpart: tests/basic/tests.py::ModelInstanceCreationTests.test_auto_field_with_value_refreshed
// creates an article with the key "123456", a string; the key of a Go
// struct has the type of its field.

// No Go counterpart: tests/basic/tests.py::ModelInstanceCreationTests.test_can_initialize_model_instance_using_positional_arguments
// No Go counterpart: tests/basic/tests.py::ModelInstanceCreationTests.test_can_create_instance_using_kwargs
// No Go counterpart: tests/basic/tests.py::ModelInstanceCreationTests.test_can_mix_and_match_position_and_kwargs
// No Go counterpart: tests/basic/tests.py::ModelInstanceCreationTests.test_positional_and_keyword_args_for_the_same_field
// No Go counterpart: tests/basic/tests.py::ModelInstanceCreationTests.test_cannot_create_instance_with_invalid_kwargs
// These five check the positional and keyword arguments of a Python model
// constructor; a Go model is a struct literal, which the compiler checks.

// No Go counterpart: tests/basic/tests.py::ModelTest.test_objects_attribute_is_only_available_on_the_class_itself
// checks the Python descriptor that hides the manager from instances; a Go
// queryset starts from orm.Query, not from a model attribute.

// Ported from Django: tests/basic/tests.py::ModelTest.test_queryset_delete_removes_all_items_in_that_queryset
func TestBasicQuerysetDeleteRemovesAllItemsInThatQueryset(t *testing.T) {
	djangotest.EachDB(t, basModels(), func(t *testing.T, db *orm.DB) {
		pubDate := time.Date(2014, 5, 16, 12, 1, 0, 0, time.UTC)
		for _, headline := range []string{"An article", "Article One", "Amazing article", "Boring article"} {
			basSave(t, db, &basArticle{Headline: headline, PubDate: pubDate})
		}
		djangotest.AssertQuerySetEqual(t, orm.Query[basArticle](db).OrderBy("headline"),
			[]string{"Amazing article", "An article", "Article One", "Boring article"},
			func(a basArticle) string { return a.Headline })
		if _, err := orm.Query[basArticle](db).Filter("headline__startswith", "A").Delete(context.Background()); err != nil {
			t.Fatalf("Delete: %v", err)
		}
		djangotest.AssertEqual(t, basGet(t, db).Headline, "Boring article")
	})
}

// Ported from Django: tests/basic/tests.py::ModelTest.test_not_equal_and_equal_operators_behave_as_expected_on_instances
//
// Go: Django's == on two instances of a model compares their primary keys,
// which the test compares.
func TestBasicNotEqualAndEqualOperatorsBehaveAsExpectedOnInstances(t *testing.T) {
	djangotest.EachDB(t, basModels(), func(t *testing.T, db *orm.DB) {
		somePubDate := time.Date(2014, 5, 16, 12, 1, 0, 0, time.UTC)
		a1 := create(t, db, &basArticle{Headline: "First", PubDate: somePubDate})
		a2 := create(t, db, &basArticle{Headline: "Second", PubDate: somePubDate})
		if a1.ID == a2.ID {
			t.Errorf("a1 and a2 have the same key %d", a1.ID)
		}
		djangotest.AssertEqual(t, basGet(t, db, "id__exact", a1.ID).ID, a1.ID)
		if basGet(t, db, "id__exact", a1.ID).ID == basGet(t, db, "id__exact", a2.ID).ID {
			t.Error("the articles of a1 and a2 have the same key")
		}
	})
}

// Ported from Django: tests/basic/tests.py::ModelTest.test_microsecond_precision
func TestBasicMicrosecondPrecision(t *testing.T) {
	djangotest.EachDB(t, basModels(), func(t *testing.T, db *orm.DB) {
		pubDate := time.Date(2005, 7, 31, 12, 30, 45, 180*int(time.Microsecond), time.UTC)
		a9 := &basArticle{Headline: "Article 9", PubDate: pubDate}
		basSave(t, db, a9)
		if got := basGet(t, db, "pk", a9.ID).PubDate; !got.Equal(pubDate) {
			t.Errorf("pub_date = %v, want %v", got, pubDate)
		}
	})
}

// Ported from Django: tests/basic/tests.py::ModelTest.test_manually_specify_primary_key
func TestBasicManuallySpecifyPrimaryKey(t *testing.T) {
	djangotest.EachDB(t, basModels(), func(t *testing.T, db *orm.DB) {
		a101 := &basArticle{ID: 101, Headline: "Article 101", PubDate: time.Date(2005, 7, 31, 12, 30, 45, 0, time.UTC)}
		basSave(t, db, a101)
		djangotest.AssertEqual(t, basGet(t, db, "pk", 101).Headline, "Article 101")
	})
}

// Ported from Django: tests/basic/tests.py::ModelTest.test_create_method
func TestBasicCreateMethod(t *testing.T) {
	djangotest.EachDB(t, basModels(), func(t *testing.T, db *orm.DB) {
		a10 := create(t, db, &basArticle{Headline: "Article 10", PubDate: time.Date(2005, 7, 31, 12, 30, 45, 0, time.UTC)})
		basAssertSame(t, basGet(t, db, "headline", "Article 10"), a10)
	})
}

// Ported from Django: tests/basic/tests.py::ModelTest.test_year_lookup_edge_case
func TestBasicYearLookupEdgeCase(t *testing.T) {
	djangotest.EachDB(t, basModels(), func(t *testing.T, db *orm.DB) {
		// Edge-case test: A year lookup should retrieve all objects in
		// the given year, including Jan. 1 and Dec. 31.
		a11 := create(t, db, &basArticle{Headline: "Article 11", PubDate: day(2008, 1, 1)})
		a12 := create(t, db, &basArticle{
			Headline: "Article 12",
			PubDate:  time.Date(2008, 12, 31, 23, 59, 59, 999999000, time.UTC),
		})
		got := mustAll(t, orm.Query[basArticle](db).Filter("pub_date__year", 2008).OrderBy("pub_date", "headline"))
		if len(got) != 2 {
			t.Fatalf("got %d articles, want 2", len(got))
		}
		basAssertSame(t, got[0], a11)
		basAssertSame(t, got[1], a12)
	})
}

// Ported from Django: tests/basic/tests.py::ModelTest.test_unicode_data
func TestBasicUnicodeData(t *testing.T) {
	djangotest.EachDB(t, basModels(), func(t *testing.T, db *orm.DB) {
		a := &basArticle{Headline: "林原 めぐみ", PubDate: day(2005, 7, 28)}
		basSave(t, db, a)
		djangotest.AssertEqual(t, basGet(t, db, "pk", a.ID).Headline, "林原 めぐみ")
	})
}

// No Go counterpart: tests/basic/tests.py::ModelTest.test_hash_function
// puts instances in a Python set, which hashes them by their primary key.

// basBulkCreateDashes creates the articles of the dashes tests of
// ModelTest.
func basBulkCreateDashes(t *testing.T, db *orm.DB) {
	t.Helper()
	rows := []*basArticle{
		{Headline: "Article 10", PubDate: time.Date(2005, 7, 31, 12, 30, 45, 0, time.UTC)},
		{Headline: "Article 11", PubDate: day(2008, 1, 1)},
		{Headline: "Article 12", PubDate: time.Date(2008, 12, 31, 23, 59, 59, 999999000, time.UTC)},
	}
	if err := orm.Query[basArticle](db).BulkCreate(context.Background(), rows); err != nil {
		t.Fatalf("BulkCreate: %v", err)
	}
}

// Ported from Django: tests/basic/tests.py::ModelTest.test_extra_method_select_argument_with_dashes_and_values
//
// Go: basArticle has no Meta.ordering, so the query orders by it.
func TestBasicExtraMethodSelectArgumentWithDashesAndValues(t *testing.T) {
	djangotest.EachDB(t, basModels(), func(t *testing.T, db *orm.DB) {
		basBulkCreateDashes(t, db)
		vs := orm.Query[basArticle](db).Filter("pub_date__year", 2008).OrderBy("pub_date", "headline").
			Extra(orm.Extra{Select: []orm.ExtraSelect{{Name: "dashed-value", SQL: "1"}}}).
			Values("headline", "dashed-value")
		assertValues(t, vs, []map[string]any{
			{"dashed-value": int64(1), "headline": "Article 11"},
			{"dashed-value": int64(1), "headline": "Article 12"},
		})
	})
}

// Ported from Django: tests/basic/tests.py::ModelTest.test_extra_method_select_argument_with_dashes
//
// Go: basArticle has no Meta.ordering, so the query orders by it.
func TestBasicExtraMethodSelectArgumentWithDashes(t *testing.T) {
	djangotest.EachDB(t, basModels(), func(t *testing.T, db *orm.DB) {
		basBulkCreateDashes(t, db)
		qs := orm.Query[basArticle](db).Filter("pub_date__year", 2008).OrderBy("pub_date", "headline").
			Extra(orm.Extra{Select: []orm.ExtraSelect{
				{Name: "dashed-value", SQL: "1"},
				{Name: "undashedvalue", SQL: "2"},
			}})
		djangotest.AssertEqual(t, erFirst(t, qs, "undashedvalue"), any(int64(2)))
	})
}

// No Go counterpart: tests/basic/tests.py::ModelTest.test_create_relation_with_gettext_lazy
// saves lazy translation strings; djangogo has no translations.

// Ported from Django: tests/basic/tests.py::ModelTest.test_multiple_objects_max_num_fetched
func TestBasicMultipleObjectsMaxNumFetched(t *testing.T) {
	djangotest.EachDB(t, basModels(), func(t *testing.T, db *orm.DB) {
		ctx := context.Background()
		// One row fewer than Django's MAX_GET_RESULTS.
		const maxResults = 20
		rows := make([]*basArticle, maxResults)
		for i := range rows {
			rows[i] = &basArticle{Headline: fmt.Sprintf("Area %d", i), PubDate: day(2005, 7, 28)}
		}
		if err := orm.Query[basArticle](db).BulkCreate(ctx, rows); err != nil {
			t.Fatalf("BulkCreate: %v", err)
		}
		_, err := orm.Query[basArticle](db).Get(ctx, "headline__startswith", "Area")
		if !errors.Is(err, orm.ErrMultipleObjectsReturned) {
			t.Fatalf("error = %v, want ErrMultipleObjectsReturned", err)
		}
		assertErrorContains(t, err, "get() returned more than one basArticle -- it returned 20!")

		create(t, db, &basArticle{Headline: "Area 20", PubDate: day(2005, 7, 28)})
		_, err = orm.Query[basArticle](db).Get(ctx, "headline__startswith", "Area")
		if !errors.Is(err, orm.ErrMultipleObjectsReturned) {
			t.Fatalf("error = %v, want ErrMultipleObjectsReturned", err)
		}
		assertErrorContains(t, err, "get() returned more than one basArticle -- it returned more than 20!")
	})
}

// No Go counterpart: tests/basic/tests.py::ModelTest.test_emptyqs checks that
// none() returns an instance of the Python class EmptyQuerySet. A Go queryset
// has no separate type for None.

// Ported from Django: tests/basic/tests.py::ModelTest.test_emptyqs_values
func TestBasicEmptyQuerySetValues(t *testing.T) {
	djangotest.EachDB(t, basModels(), func(t *testing.T, db *orm.DB) {
		create(t, db, &basArticle{Headline: "foo", PubDate: time.Now()})
		djangotest.AssertNumQueries(t, db, 0, func() {
			rows, err := orm.Query[basArticle](db).None().ValuesList("pk").All(context.Background())
			if err != nil {
				t.Fatalf("All: %v", err)
			}
			djangotest.AssertEqual(t, len(rows), 0)
		})
	})
}

// No Go counterpart: tests/basic/tests.py::ModelTest.test_emptyqs_customqs
// swaps the Python class of a queryset for a subclass with an extra method.

// Ported from Django: tests/basic/tests.py::ModelTest.test_emptyqs_values_order
func TestBasicEmptyQuerySetValuesOrder(t *testing.T) {
	djangotest.EachDB(t, basModels(), func(t *testing.T, db *orm.DB) {
		ctx := context.Background()
		create(t, db, &basArticle{Headline: "foo", PubDate: time.Now()})
		articles := orm.Query[basArticle](db)
		djangotest.AssertNumQueries(t, db, 0, func() {
			rows, err := articles.None().ValuesList("id").OrderBy("id").All(ctx)
			if err != nil {
				t.Fatalf("All: %v", err)
			}
			djangotest.AssertEqual(t, len(rows), 0)
		})
		djangotest.AssertNumQueries(t, db, 0, func() {
			rows, err := articles.None().Filter("id__in", articles.ValuesList("id")).All(ctx)
			if err != nil {
				t.Fatalf("All: %v", err)
			}
			djangotest.AssertEqual(t, len(rows), 0)
		})
	})
}

// Ported from Django: tests/basic/tests.py::ModelTest.test_emptyqs_distinct
func TestBasicEmptyQuerySetDistinct(t *testing.T) {
	djangotest.EachDB(t, basModels(), func(t *testing.T, db *orm.DB) {
		if !doDistinctOn(db) {
			t.Skip("can_distinct_on_fields")
		}
		create(t, db, &basArticle{Headline: "foo", PubDate: time.Now()})
		djangotest.AssertNumQueries(t, db, 0, func() {
			rows, err := orm.Query[basArticle](db).None().Distinct("headline", "pub_date").All(context.Background())
			must(t, err)
			djangotest.AssertEqual(t, len(rows), 0)
		})
	})
}

// Ported from Django: tests/basic/tests.py::ModelTest.test_ticket_20278
func TestBasicTicket20278(t *testing.T) {
	djangotest.EachDB(t, basModels(), func(t *testing.T, db *orm.DB) {
		sr := create(t, db, &basSelfRef{})
		_, err := orm.Query[basSelfRef](db).Get(context.Background(), "selfref", sr)
		if !errors.Is(err, orm.ErrDoesNotExist) {
			t.Errorf("got error %v, want ErrDoesNotExist", err)
		}
	})
}

// No Go counterpart: tests/basic/tests.py::ModelTest.test_eq
// No Go counterpart: tests/basic/tests.py::ModelTest.test_hash
// No Go counterpart: tests/basic/tests.py::ModelTest.test_missing_hash_not_inherited
// No Go counterpart: tests/basic/tests.py::ModelTest.test_specified_parent_hash_inherited
// These four check the __eq__ and __hash__ methods of Python model
// instances; a Go struct has neither.

// No Go counterpart: tests/basic/tests.py::ModelTest.test_delete_and_access_field
// deletes an attribute of an instance with del, after which Django loads it
// again on access; RefreshFromDB with field names reloads fields in Go.

// No Go counterpart: tests/basic/tests.py::ModelTest.test_is_pk_unset
// No Go counterpart: tests/basic/tests.py::ModelTest.test_is_pk_set
// These two call the private method _is_pk_set. A Go object whose key holds
// its zero value has no key, where Django sets the key 0.

// Ported from Django: tests/basic/tests.py::ModelTest.test_save_expressions
//
// Go: a struct field cannot hold an expression, so orm.Assign hands Save the
// expression of the field. Save writes the stored value into the struct.
// PostgreSQL and SQLite return it from the INSERT and the UPDATE, so Save
// runs one query each time and reading the field runs none.
func TestBasicSaveExpressions(t *testing.T) {
	djangotest.EachDB(t, basModels(), func(t *testing.T, db *orm.DB) {
		ctx := context.Background()
		qs := orm.Query[basArticle](db)
		article := &basArticle{}
		djangotest.AssertNumQueries(t, db, 1, func() {
			if err := qs.Save(ctx, article, orm.Assign("pub_date", orm.Now())); err != nil {
				t.Fatalf("Save: %v", err)
			}
		})
		first := article.PubDate
		if first.IsZero() {
			t.Fatal("Save left pub_date zero")
		}
		// Sleep slightly to ensure a different database level NOW().
		time.Sleep(100 * time.Millisecond)
		djangotest.AssertNumQueries(t, db, 1, func() {
			if err := qs.Save(ctx, article, orm.Assign("pub_date", orm.Now())); err != nil {
				t.Fatalf("Save: %v", err)
			}
		})
		if !article.PubDate.After(first) {
			t.Errorf("pub_date %v is not after %v", article.PubDate, first)
		}
	})
}

// Ported from Django: tests/basic/tests.py::ModelLookupTest.test_all_lookup
func TestBasicAllLookup(t *testing.T) {
	djangotest.EachDB(t, basModels(), func(t *testing.T, db *orm.DB) {
		a := basSetUpLookup(t, db)
		a.Headline = "Parrot programs in Python"
		basSave(t, db, a)
		rows := mustAll(t, orm.Query[basArticle](db))
		if len(rows) != 1 {
			t.Fatalf("rows = %+v, want one", rows)
		}
		basAssertSame(t, rows[0], a)
	})
}

// Ported from Django: tests/basic/tests.py::ModelLookupTest.test_rich_lookup
func TestBasicRichLookup(t *testing.T) {
	djangotest.EachDB(t, basModels(), func(t *testing.T, db *orm.DB) {
		a := basSetUpLookup(t, db)
		basAssertSame(t, basGet(t, db, "id__exact", a.ID), a)
		basAssertSame(t, basGet(t, db, "headline__startswith", "Swallow"), a)
		basAssertSame(t, basGet(t, db, "pub_date__year", 2005), a)
		basAssertSame(t, basGet(t, db, "pub_date__year", 2005, "pub_date__month", 7), a)
		basAssertSame(t, basGet(t, db, "pub_date__year", 2005, "pub_date__month", 7, "pub_date__day", 28), a)
		basAssertSame(t, basGet(t, db, "pub_date__week_day", 5), a)
	})
}

// Ported from Django: tests/basic/tests.py::ModelLookupTest.test_equal_lookup
func TestBasicEqualLookup(t *testing.T) {
	djangotest.EachDB(t, basModels(), func(t *testing.T, db *orm.DB) {
		a := basSetUpLookup(t, db)
		basAssertSame(t, basGet(t, db, "id", a.ID), a)
		basAssertSame(t, basGet(t, db, "headline", "Swallow programs in Python"), a)
		id := func(r basArticle) int64 { return r.ID }
		for _, tc := range []struct {
			args []any
			want []int64
		}{
			{[]any{"pub_date__year", 2005}, []int64{a.ID}},
			{[]any{"pub_date__year", 2004}, []int64{}},
			{[]any{"pub_date__year", 2005, "pub_date__month", 7}, []int64{a.ID}},
			{[]any{"pub_date__week_day", 5}, []int64{a.ID}},
			{[]any{"pub_date__week_day", 6}, []int64{}},
		} {
			djangotest.AssertQuerySetEqual(t, orm.Query[basArticle](db).Filter(tc.args...), tc.want, id)
		}
	})
}

// Ported from Django: tests/basic/tests.py::ModelLookupTest.test_does_not_exist
func TestBasicDoesNotExist(t *testing.T) {
	djangotest.EachDB(t, basModels(), func(t *testing.T, db *orm.DB) {
		basSetUpLookup(t, db)
		ctx := context.Background()
		_, err := orm.Query[basArticle](db).Get(ctx, "id__exact", 2000)
		if !errors.Is(err, orm.ErrDoesNotExist) {
			t.Fatalf("error = %v, want ErrDoesNotExist", err)
		}
		assertErrorContains(t, err, "basArticle matching query does not exist.")
		_, err = orm.Query[basArticle](db).Get(ctx, "pub_date__year", 2005, "pub_date__month", 8)
		if !errors.Is(err, orm.ErrDoesNotExist) {
			t.Errorf("error = %v, want ErrDoesNotExist", err)
		}
		_, err = orm.Query[basArticle](db).Get(ctx, "pub_date__week_day", 6)
		if !errors.Is(err, orm.ErrDoesNotExist) {
			t.Fatalf("error = %v, want ErrDoesNotExist", err)
		}
		assertErrorContains(t, err, "basArticle matching query does not exist.")
	})
}

// Ported from Django: tests/basic/tests.py::ModelLookupTest.test_lookup_by_primary_key
func TestBasicLookupByPrimaryKey(t *testing.T) {
	djangotest.EachDB(t, basModels(), func(t *testing.T, db *orm.DB) {
		a := basSetUpLookup(t, db)
		basAssertSame(t, basGet(t, db, "pk", a.ID), a)
		rows := mustAll(t, orm.Query[basArticle](db).Filter("pk__in", []int64{a.ID}))
		if len(rows) != 1 {
			t.Fatalf("rows = %+v, want one", rows)
		}
		basAssertSame(t, rows[0], a)
		first, second := basGet(t, db, "pk", a.ID), basGet(t, db, "pk", a.ID)
		basAssertSame(t, first, &second)
	})
}

// Ported from Django: tests/basic/tests.py::ModelLookupTest.test_too_many
func TestBasicTooMany(t *testing.T) {
	djangotest.EachDB(t, basModels(), func(t *testing.T, db *orm.DB) {
		basSetUpLookup(t, db)
		basSave(t, db, &basArticle{Headline: "Swallow bites Python", PubDate: day(2005, 7, 28)})
		djangotest.AssertEqual(t, mustCount(t, orm.Query[basArticle](db)), int64(2))

		ctx := context.Background()
		const msg = "get() returned more than one basArticle -- it returned 2!"
		for _, args := range [][]any{
			{"headline__startswith", "Swallow"},
			{"pub_date__year", 2005},
			{"pub_date__year", 2005, "pub_date__month", 7},
		} {
			_, err := orm.Query[basArticle](db).Get(ctx, args...)
			if !errors.Is(err, orm.ErrMultipleObjectsReturned) {
				t.Errorf("Get(%v): error = %v, want ErrMultipleObjectsReturned", args, err)
				continue
			}
			assertErrorContains(t, err, msg)
		}
	})
}

// Django deletes the row on a second connection of a thread. The outcome is
// the same without one: saving an object whose row is gone inserts it again.
//
// Ported from Django: tests/basic/tests.py::ConcurrentSaveTests.test_concurrent_delete_with_save
func TestBasicConcurrentDeleteWithSave(t *testing.T) {
	djangotest.EachDB(t, basModels(), func(t *testing.T, db *orm.DB) {
		a := create(t, db, &basArticle{Headline: "foo", PubDate: day(2020, 1, 1)})
		if _, err := orm.Query[basArticle](db).Filter("pk", a.ID).Delete(context.Background()); err != nil {
			t.Fatalf("Delete: %v", err)
		}
		a.Headline = "foo"
		basSave(t, db, a)
		djangotest.AssertEqual(t, basGet(t, db, "pk", a.ID).Headline, "foo")
	})
}

// No Go counterpart: tests/basic/tests.py::ManagerTest.test_manager_methods
// No Go counterpart: tests/basic/tests.py::ManagerTest.test_manager_method_attributes
// No Go counterpart: tests/basic/tests.py::ManagerTest.test_manager_method_signature
// These three check the QuerySet methods that Python copies onto Manager,
// with their docstrings and signatures; a Go manager returns a queryset.

// basArticleSelectOnSave is tests/basic/models.py::ArticleSelectOnSave.
type basArticleSelectOnSave struct{ basArticle }

// Meta makes basArticleSelectOnSave a proxy of basArticle with
// select_on_save.
func (basArticleSelectOnSave) Meta() orm.Meta { return orm.Meta{Proxy: true, SelectOnSave: true} }

// Ported from Django: tests/basic/tests.py::SelectOnSaveTests.test_select_on_save
func TestBasicSelectOnSave(t *testing.T) {
	models := []any{djangotest.App("basic", &basArticle{}, &basArticleSelectOnSave{})}
	djangotest.EachDB(t, models, func(t *testing.T, db *orm.DB) {
		ctx := context.Background()
		a1 := create(t, db, &basArticle{PubDate: time.Now()})
		djangotest.AssertNumQueries(t, db, 1, func() { basSave(t, db, a1) })
		asos := create(t, db, &basArticleSelectOnSave{basArticle{PubDate: time.Now()}})
		qs := orm.Query[basArticleSelectOnSave](db)
		djangotest.AssertNumQueries(t, db, 2, func() {
			if err := qs.Save(ctx, asos); err != nil {
				t.Fatalf("Save: %v", err)
			}
		})
		djangotest.AssertNumQueries(t, db, 1, func() {
			if err := qs.Save(ctx, asos, orm.ForceUpdate()); err != nil {
				t.Fatalf("Save: %v", err)
			}
		})
		if _, err := orm.Query[basArticle](db).Delete(ctx); err != nil {
			t.Fatalf("Delete: %v", err)
		}
		djangotest.AssertNumQueries(t, db, 1, func() {
			assertErrorContains(t, qs.Save(ctx, asos, orm.ForceUpdate()), "forced update did not affect any rows")
		})
	})
}

// No Go counterpart: tests/basic/tests.py::SelectOnSaveTests.test_select_on_save_lying_update
// swaps the queryset class of the base manager for one whose UPDATE reports
// no matched rows, which a Go queryset cannot.

// A slice of the caller bounds the rows Get looks at, so the count in the
// message is exact.
func TestGetOnSlicedQuerysetCountsItsRows(t *testing.T) {
	djangotest.EachDB(t, basModels(), func(t *testing.T, db *orm.DB) {
		for i := range 5 {
			create(t, db, &basArticle{Headline: fmt.Sprintf("Area %d", i), PubDate: day(2005, 7, 28)})
		}
		ctx := context.Background()
		_, err := orm.Query[basArticle](db).OrderBy("headline").Limit(3).Get(ctx)
		assertErrorContains(t, err, "it returned 3!")
		got, err := orm.Query[basArticle](db).OrderBy("-headline").Limit(1).Get(ctx)
		if err != nil {
			t.Fatalf("Get: %v", err)
		}
		djangotest.AssertEqual(t, got.Headline, "Area 4")
	})
}

// First and Last report an empty queryset with the message of Get.
func TestFirstAndLastOnEmptyQueryset(t *testing.T) {
	djangotest.EachDB(t, basModels(), func(t *testing.T, db *orm.DB) {
		ctx := context.Background()
		_, err := orm.Query[basArticle](db).First(ctx)
		if !errors.Is(err, orm.ErrDoesNotExist) {
			t.Errorf("First: error = %v, want ErrDoesNotExist", err)
		}
		_, err = orm.Query[basArticle](db).Last(ctx)
		if !errors.Is(err, orm.ErrDoesNotExist) {
			t.Errorf("Last: error = %v, want ErrDoesNotExist", err)
		}
		assertErrorContains(t, err, "basArticle matching query does not exist.")
	})
}
