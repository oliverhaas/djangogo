package orm_test

import (
	"context"
	"errors"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/oliverhaas/djangogo/djangotest"
	"github.com/oliverhaas/djangogo/orm"
)

// Models ported from Django's tests/model_regress/models.py.

// mrArticle is tests/model_regress/models.py::Article.
type mrArticle struct {
	ID          int64
	Headline    string `orm:"max_length=100;default=Default headline"`
	PubDate     time.Time
	Status      *int64 `orm:"blank;null"`
	MiscData    string `orm:"max_length=100;blank"`
	ArticleText string `orm:"type=text"`
}

// Meta gives mrArticle Django's ordering, choices and a non-ASCII verbose
// name.
func (mrArticle) Meta() orm.Meta {
	return orm.Meta{
		Ordering:    []string{"pub_date", "headline"},
		VerboseName: "Ångström's Articles",
		Choices: map[string][]orm.Choice{
			"Status": {orm.ChoiceOf(1, "first"), orm.ChoiceOf(2, "second")},
		},
	}
}

// mrParty is tests/model_regress/models.py::Party.
type mrParty struct {
	ID   int64
	When *orm.Date `orm:"null"`
}

// mrDepartment is tests/model_regress/models.py::Department.
type mrDepartment struct {
	ID   int64  `orm:"pk;type=positive_int"`
	Name string `orm:"max_length=200"`
}

// mrWorker is tests/model_regress/models.py::Worker.
type mrWorker struct {
	ID         int64
	Department orm.FK[mrDepartment] `orm:"on_delete=cascade"`
	Name       string               `orm:"max_length=200"`
}

// String returns the name of the worker, Django's Worker.__str__.
func (w mrWorker) String() string { return w.Name }

// mrNonAutoPK is tests/model_regress/models.py::NonAutoPK.
type mrNonAutoPK struct {
	Name string `orm:"pk;max_length=10"`
}

// The chain of foreign keys with to_field of ticket #18432.

// mrModel1 is tests/model_regress/models.py::Model1.
type mrModel1 struct {
	ID   int64
	Pkey int64 `orm:"unique;index"`
}

// mrModel2 is tests/model_regress/models.py::Model2.
type mrModel2 struct {
	ID     int64
	Model1 orm.FK[mrModel1] `orm:"on_delete=cascade;unique;to_field=pkey"`
}

// mrModel3 is tests/model_regress/models.py::Model3.
type mrModel3 struct {
	ID     int64
	Model2 orm.FK[mrModel2] `orm:"on_delete=cascade;unique;to_field=model1"`
}

// mrEvent is tests/model_regress/models.py::Event.
type mrEvent struct {
	ID   int64
	When time.Time
}

// modelRegressModels returns the models of the model_regress app.
func modelRegressModels() []any {
	return []any{djangotest.App("model_regress",
		&mrArticle{}, &mrParty{}, &mrEvent{}, &mrDepartment{}, &mrWorker{}, &mrNonAutoPK{},
		&mrModel1{}, &mrModel2{}, &mrModel3{},
	)}
}

// Ported from Django: tests/model_regress/tests.py::ModelTests.test_chained_fks
func TestModelRegressChainedFKs(t *testing.T) {
	djangotest.EachDB(t, modelRegressModels(), func(t *testing.T, db *orm.DB) {
		ctx := context.Background()
		m1 := create(t, db, &mrModel1{Pkey: 1000})
		m2 := create(t, db, &mrModel2{Model1: fkOf(m1)})
		create(t, db, &mrModel3{Model2: fkOf(m2)})

		// The actual test for #18432.
		m3, err := orm.Query[mrModel3](db).Get(ctx, "model2", 1000)
		if err != nil {
			t.Fatalf("Get: %v", err)
		}
		got, err := m3.Model2.Fetch(ctx, db)
		if err != nil {
			t.Fatalf("Fetch: %v", err)
		}
		djangotest.AssertEqual(t, got.ID, m2.ID)
	})
}

// Ported from Django: tests/model_regress/tests.py::ModelTests.test_get_next_prev_by_field
func TestModelRegressGetNextPrevByField(t *testing.T) {
	djangotest.EachDB(t, modelRegressModels(), func(t *testing.T, db *orm.DB) {
		ctx := context.Background()
		// GetNextBy and GetPreviousBy don't fail when microseconds values
		// are stored in the database.
		at := func(hour, minute, sec, usec int) time.Time {
			return time.Date(2000, 1, 1, hour, minute, sec, usec*1000, time.UTC)
		}
		create(t, db, &mrEvent{When: at(16, 0, 0, 0)})
		create(t, db, &mrEvent{When: at(6, 1, 1, 0)})
		create(t, db, &mrEvent{When: at(13, 1, 1, 0)})
		e := create(t, db, &mrEvent{When: at(12, 0, 20, 24)})
		next, err := orm.GetNextBy(ctx, db, e, "when")
		if err != nil {
			t.Fatal(err)
		}
		djangotest.AssertEqual(t, next.When.Equal(at(13, 1, 1, 0)), true)
		previous, err := orm.GetPreviousBy(ctx, db, e, "when")
		if err != nil {
			t.Fatal(err)
		}
		djangotest.AssertEqual(t, previous.When.Equal(at(6, 1, 1, 0)), true)
	})
}

// Ported from Django: tests/model_regress/tests.py::ModelTests.test_get_next_prev_by_field_unsaved
func TestModelRegressGetNextPrevByFieldUnsaved(t *testing.T) {
	djangotest.EachDB(t, modelRegressModels(), func(t *testing.T, db *orm.DB) {
		ctx := context.Background()
		const msg = "get_next/get_previous cannot be used on unsaved objects"
		_, err := orm.GetNextBy(ctx, db, &mrEvent{}, "when")
		assertErrorContains(t, err, msg)
		_, err = orm.GetPreviousBy(ctx, db, &mrEvent{}, "when")
		assertErrorContains(t, err, msg)
	})
}

// No Django test exists: GetNextBy refuses a field that Django gives no
// get_next_by method, as a field that is not a date or a datetime field.
func TestModelRegressGetNextByNotADateField(t *testing.T) {
	djangotest.EachDB(t, modelRegressModels(), func(t *testing.T, db *orm.DB) {
		e := create(t, db, &mrEvent{When: time.Date(2000, 1, 1, 0, 0, 0, 0, time.UTC)})
		_, err := orm.GetNextBy(context.Background(), db, e, "id")
		assertErrorContains(t, err, "need a date or datetime field that is not null, not mrEvent.id")
	})
}

// No Go counterpart: tests/model_regress/tests.py::ModelTests.test_model_init_too_many_args
// (a Go struct literal with too many positional values does not compile),
// tests/model_regress/tests.py::ModelTests.test_sql_insert_compiler_return_id_attribute
// (Django's InsertQuery compiler internals) and
// tests/model_regress/tests.py::ModelTests.test_metaclass_can_access_attribute_dict
// (Python metaclasses).

// Ported from Django: tests/model_regress/tests.py::ModelTests.test_related_gte_lookup
//
// Go: Django only builds the queryset. The port also runs it.
func TestModelRegressRelatedGteLookup(t *testing.T) {
	djangotest.EachDB(t, modelRegressModels(), func(t *testing.T, db *orm.DB) {
		djangotest.AssertEqual(t, mustCount(t, orm.Query[mrWorker](db).Filter("department__gte", 0)), int64(0))
	})
}

// Ported from Django: tests/model_regress/tests.py::ModelTests.test_related_lte_lookup
//
// Go: Django only builds the queryset. The port also runs it.
func TestModelRegressRelatedLteLookup(t *testing.T) {
	djangotest.EachDB(t, modelRegressModels(), func(t *testing.T, db *orm.DB) {
		djangotest.AssertEqual(t, mustCount(t, orm.Query[mrWorker](db).Filter("department__lte", 0)), int64(0))
	})
}

// Ported from Django: tests/model_regress/tests.py::ModelTests.test_empty_choice
func TestModelRegressEmptyChoice(t *testing.T) {
	djangotest.EachDB(t, modelRegressModels(), func(t *testing.T, db *orm.DB) {
		a := create(t, db, &mrArticle{Headline: "Look at me!", PubDate: time.Now()})
		m, _ := db.Registry().ModelOf(a)
		// An empty choice field returns nil for the display name.
		djangotest.AssertEqual(t, orm.GetDisplay(m, a, "status"), nil)

		// Empty strings are returned as strings.
		got := mustGet(t, orm.Query[mrArticle](db), "pk", a.ID)
		djangotest.AssertEqual(t, got.MiscData, "")
	})
}

// Ported from Django: tests/model_regress/tests.py::ModelTests.test_long_textfield
func TestModelRegressLongTextField(t *testing.T) {
	djangotest.EachDB(t, modelRegressModels(), func(t *testing.T, db *orm.DB) {
		// Text fields hold more than 4000 characters (this was broken in
		// Oracle).
		a := create(t, db, &mrArticle{
			Headline:    "Really, really big",
			PubDate:     time.Now(),
			ArticleText: strings.Repeat("ABCDE", 1000),
		})
		got := mustGet(t, orm.Query[mrArticle](db), "pk", a.ID)
		djangotest.AssertEqual(t, len(got.ArticleText), 5000)
	})
}

// Ported from Django: tests/model_regress/tests.py::ModelTests.test_long_unicode_textfield
func TestModelRegressLongUnicodeTextField(t *testing.T) {
	djangotest.EachDB(t, modelRegressModels(), func(t *testing.T, db *orm.DB) {
		// Text fields hold more than 4000 bytes also when they hold less
		// than 4000 characters.
		a := create(t, db, &mrArticle{
			Headline:    "Really, really big",
			PubDate:     time.Now(),
			ArticleText: strings.Repeat("\u05d0\u05d1\u05d2", 1000),
		})
		got := mustGet(t, orm.Query[mrArticle](db), "pk", a.ID)
		djangotest.AssertEqual(t, len([]rune(got.ArticleText)), 3000)
	})
}

// partyDates returns the dates of the parties of qs as strings, sorted when
// sorted is true.
func partyDates(t *testing.T, qs *orm.QuerySet[mrParty], sorted bool) []string {
	t.Helper()
	rows := mustAll(t, qs)
	out := make([]string, 0, len(rows))
	for _, p := range rows {
		out = append(out, p.When.String())
	}
	if sorted {
		slices.Sort(out)
	}
	return out
}

// Ported from Django: tests/model_regress/tests.py::ModelTests.test_date_lookup
func TestModelRegressDateLookup(t *testing.T) {
	djangotest.EachDB(t, modelRegressModels(), func(t *testing.T, db *orm.DB) {
		// Regression test for #659.
		for _, d := range []orm.Date{
			orm.NewDate(1999, 12, 31), orm.NewDate(1998, 12, 31), orm.NewDate(1999, 1, 1), orm.NewDate(1, 3, 3),
		} {
			create(t, db, &mrParty{When: &d})
		}
		parties := func(lookup string, value any) *orm.QuerySet[mrParty] {
			return orm.Query[mrParty](db).Filter(lookup, value)
		}
		djangotest.AssertEqual(t, partyDates(t, parties("when__month", 2), false), []string{})
		djangotest.AssertEqual(t, partyDates(t, parties("when__month", 1), false), []string{"1999-01-01"})
		djangotest.AssertEqual(t, partyDates(t, parties("when__month", 12), true), []string{"1998-12-31", "1999-12-31"})
		djangotest.AssertEqual(t, partyDates(t, parties("when__year", 1998), false), []string{"1998-12-31"})
		// Regression test for #8510.
		djangotest.AssertEqual(t, partyDates(t, parties("when__day", "31"), true), []string{"1998-12-31", "1999-12-31"})
		djangotest.AssertEqual(t, partyDates(t, parties("when__month", "12"), true), []string{"1998-12-31", "1999-12-31"})
		djangotest.AssertEqual(t, partyDates(t, parties("when__year", "1998"), false), []string{"1998-12-31"})
		// Regression test for #18969.
		djangotest.AssertEqual(t, partyDates(t, parties("when__year", 1), false), []string{"0001-03-03"})
		djangotest.AssertEqual(t, partyDates(t, parties("when__year", "1"), false), []string{"0001-03-03"})
	})
}

// Ported from Django: tests/model_regress/tests.py::ModelTests.test_date_filter_null
func TestModelRegressDateFilterNull(t *testing.T) {
	djangotest.EachDB(t, modelRegressModels(), func(t *testing.T, db *orm.DB) {
		ctx := context.Background()
		// Date filtering was failing with NULL date values in SQLite
		// (regression test for #3501, among other things).
		when := orm.NewDate(1999, 1, 1)
		create(t, db, &mrParty{When: &when})
		create(t, db, &mrParty{})
		p, err := orm.Query[mrParty](db).Filter("when__month", 1).First(ctx)
		if err != nil {
			t.Fatal(err)
		}
		djangotest.AssertEqual(t, *p.When, when)
		months, err := orm.Query[mrParty](db).Filter("pk", p.ID).Dates(ctx, "when", "month", "ASC")
		if err != nil {
			t.Fatal(err)
		}
		got := make([]time.Month, 0, len(months))
		for _, m := range months {
			got = append(got, m.Month)
		}
		djangotest.AssertEqual(t, got, []time.Month{1})
	})
}

// Ported from Django: tests/model_regress/tests.py::ModelTests.test_primary_key_foreign_key_types
func TestModelRegressPrimaryKeyForeignKeyTypes(t *testing.T) {
	djangotest.EachDB(t, modelRegressModels(), func(t *testing.T, db *orm.DB) {
		// Department and Worker have a primary key that is not an auto
		// field.
		d := create(t, db, &mrDepartment{ID: 10, Name: "IT"})
		w := create(t, db, &mrWorker{Department: fkOf(d), Name: "Full-time"})
		djangotest.AssertEqual(t, w.String(), "Full-time")
		got := mustGet(t, orm.Query[mrWorker](db), "pk", w.ID)
		djangotest.AssertEqual(t, got.Department.Key(), any(int64(10)))
	})
}

// Ported from Django: tests/model_regress/tests.py::ModelTests.test_timezones
//
// Go: Django skips the test on SQLite, which lacks supports_timezones. The
// port runs on both backends, which store the instant of an aware time.
func TestModelRegressTimezones(t *testing.T) {
	djangotest.EachDB(t, modelRegressModels(), func(t *testing.T, db *orm.DB) {
		ctx := context.Background()
		// Saving and updating with time zone aware datetimes (regression
		// test for #10443).
		zone := time.FixedZone("", 600*60)
		dt1 := time.Date(2008, 8, 31, 16, 20, 0, 0, zone)
		dt2 := time.Date(2008, 8, 31, 17, 20, 0, 0, zone)
		obj := create(t, db, &mrArticle{Headline: "A headline", PubDate: dt1, ArticleText: "foo"})
		obj.PubDate = dt2
		if err := orm.Query[mrArticle](db).Save(ctx, obj); err != nil {
			t.Fatal(err)
		}
		n, err := orm.Query[mrArticle](db).Filter("headline", "A headline").Update(ctx, "pub_date", dt1)
		if err != nil {
			t.Fatal(err)
		}
		djangotest.AssertEqual(t, n, int64(1))
		got := mustGet(t, orm.Query[mrArticle](db), "pk", obj.ID)
		djangotest.AssertEqual(t, got.PubDate.Equal(dt1), true)
	})
}

// Ported from Django: tests/model_regress/tests.py::ModelValidationTest.test_pk_validation
//
// Go: WithAdding(true) stands in for the _state.adding of an unsaved
// instance, since a set primary key reads as a saved row.
func TestModelRegressPKValidation(t *testing.T) {
	djangotest.EachDB(t, modelRegressModels(), func(t *testing.T, db *orm.DB) {
		ctx := context.Background()
		create(t, db, &mrNonAutoPK{Name: "one"})
		again := &mrNonAutoPK{Name: "one"}
		err := orm.ValidateUnique(ctx, db, again, orm.WithAdding(true))
		var ve *orm.ValidationError
		if !errors.As(err, &ve) {
			t.Fatalf("ValidateUnique = %v, want *ValidationError", err)
		}
	})
}

// Ported from Django: tests/model_regress/tests.py::EvaluateMethodTest.test_model_with_evaluate_method
//
// Go: Django checks that an instance with an evaluate attribute is not taken
// for an expression. A Go filter value is an expression only when its type
// implements the expression interface, so the port filters by an instance
// and runs the query.
func TestModelRegressModelWithEvaluateMethod(t *testing.T) {
	djangotest.EachDB(t, modelRegressModels(), func(t *testing.T, db *orm.DB) {
		dept := create(t, db, &mrDepartment{ID: 1, Name: "abc"})
		djangotest.AssertEqual(t, mustCount(t, orm.Query[mrWorker](db).Filter("department", dept)), int64(0))
	})
}

// Ported from Django: tests/model_regress/tests.py::ModelFieldsCacheTest.test_fields_cache_reset_on_copy
func TestModelRegressFieldsCacheResetOnCopy(t *testing.T) {
	djangotest.EachDB(t, modelRegressModels(), func(t *testing.T, db *orm.DB) {
		ctx := context.Background()
		department1 := create(t, db, &mrDepartment{ID: 1, Name: "department1"})
		department2 := create(t, db, &mrDepartment{ID: 2, Name: "department2"})
		worker1 := create(t, db, &mrWorker{Name: "worker", Department: fkOf(department1)})
		worker2 := *worker1

		fetch := func(w *mrWorker) int64 {
			t.Helper()
			d, err := w.Department.Fetch(ctx, db)
			if err != nil {
				t.Fatal(err)
			}
			return d.ID
		}
		djangotest.AssertEqual(t, fetch(&worker2), department1.ID)
		// Changing related fields doesn't mutate the base object.
		worker2.Department = fkOf(department2)
		djangotest.AssertEqual(t, fetch(&worker2), department2.ID)
		djangotest.AssertEqual(t, fetch(worker1), department1.ID)
	})
}

// No Django test exists: a date field keeps 0001-01-01, Django's date.min,
// the date of Go's zero time.Time, through a save, a filter and a read.
func TestModelRegressDateMin(t *testing.T) {
	djangotest.EachDB(t, modelRegressModels(), func(t *testing.T, db *orm.DB) {
		first := orm.NewDate(1, 1, 1)
		p := create(t, db, &mrParty{When: &first})
		got := mustGet(t, orm.Query[mrParty](db), "when", first)
		djangotest.AssertEqual(t, got.ID, p.ID)
		djangotest.AssertEqual(t, *got.When, first)
	})
}

// Pickling is out of scope: a Go model is a plain struct, and no pickle
// protocol or Django version stamp exists.
//
// No Go counterpart: tests/model_regress/test_pickle.py::ModelPickleTests.test_missing_django_version_unpickling: pickling
// No Go counterpart: tests/model_regress/test_pickle.py::ModelPickleTests.test_unsupported_unpickle: pickling
// No Go counterpart: tests/model_regress/test_pickle.py::ModelPickleTests.test_with_getstate: pickling

// No Go counterpart: tests/model_regress/test_state.py::ModelStateTests.test_fields_cache_descriptor:
// it checks the type of a Python descriptor on ModelState; a Go model keeps
// its related objects in orm.RelCache.
