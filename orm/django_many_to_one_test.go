package orm_test

import (
	"context"
	"errors"
	"fmt"
	"strings"
	"testing"

	"github.com/oliverhaas/djangogo/djangotest"
	"github.com/oliverhaas/djangogo/orm"
)

// Models ported from Django's tests/many_to_one/models.py.

type m2oReporter struct {
	ID        int64
	FirstName string `orm:"max_length=30"`
	LastName  string `orm:"max_length=30"`
	Email     string `orm:"type=email"`
}

type m2oArticle struct {
	ID       int64
	Headline string              `orm:"max_length=100"`
	PubDate  orm.Date            `orm:"type=date"`
	Reporter orm.FK[m2oReporter] `orm:"on_delete=cascade"`
}

// Meta sets default headline ordering as in Django's many_to_one.Article.
func (m2oArticle) Meta() orm.Meta { return orm.Meta{Ordering: []string{"headline"}} }

type m2oCountry struct {
	ID   int64
	Name string `orm:"max_length=50"`
}

// m2oCity embeds RelCache to hold its prefetched districts.
type m2oCity struct {
	orm.RelCache
	ID      int64
	Country orm.FK[m2oCountry] `orm:"null;on_delete=cascade;related_name=cities"`
	Name    string             `orm:"max_length=50"`
}

type m2oDistrict struct {
	ID   int64
	City orm.FK[m2oCity] `orm:"null;on_delete=cascade;related_name=districts"`
	Name string          `orm:"max_length=50"`
}

type m2oFirst struct {
	ID     int64
	Second int64
}

type m2oSecond struct {
	ID    int64
	First orm.FK[m2oFirst] `orm:"on_delete=cascade;related_name=the_first"`
}

type m2oThird struct {
	ID    int64
	Name  string           `orm:"max_length=20"`
	Third orm.FK[m2oThird] `orm:"null;on_delete=set_null;related_name=child_set"`
}

type m2oParent struct {
	ID        int64
	Name      string           `orm:"max_length=20;unique"`
	Bestchild orm.FK[m2oChild] `orm:"null;on_delete=set_null;related_name=favored_by"`
}

// m2oParentStringPrimaryKey is
// tests/many_to_one/models.py::ParentStringPrimaryKey.
type m2oParentStringPrimaryKey struct {
	Name string `orm:"pk;max_length=15"`
}

type m2oChild struct {
	ID     int64
	Name   string            `orm:"max_length=20"`
	Parent orm.FK[m2oParent] `orm:"on_delete=cascade"`
}

type m2oToFieldChild struct {
	ID     int64
	Parent orm.FK[m2oParent] `orm:"on_delete=cascade;to_field=name;related_name=to_field_children"`
}

type m2oChildNullableParent struct {
	ID     int64
	Parent orm.FK[m2oParent] `orm:"null;on_delete=cascade"`
}

// m2oChildStringPrimaryKeyParent is
// tests/many_to_one/models.py::ChildStringPrimaryKeyParent.
type m2oChildStringPrimaryKeyParent struct {
	ID     int64
	Parent orm.FK[m2oParentStringPrimaryKey] `orm:"on_delete=cascade"`
}

type m2oCategory struct {
	ID   int64
	Name string `orm:"max_length=20"`
}

type m2oRecord struct {
	ID       int64
	Category orm.FK[m2oCategory] `orm:"on_delete=cascade"`
}

type m2oRelation struct {
	ID    int64
	Left  orm.FK[m2oRecord] `orm:"on_delete=cascade;related_name=left_set"`
	Right orm.FK[m2oRecord] `orm:"on_delete=cascade;related_name=right_set"`
}

type m2oHidden struct {
	ID       int64
	Reporter orm.FK[m2oReporter] `orm:"on_delete=cascade;related_name=+"`
}

// m2oSchoolObjects is the default manager of School, Django's
// SchoolManager: it reads the public schools only.
var m2oSchoolObjects = orm.NewManager("objects", func(qs *orm.QuerySet[m2oSchool]) *orm.QuerySet[m2oSchool] {
	return qs.Filter("is_public", true)
})

// m2oSchool is tests/many_to_one/models.py::School.
type m2oSchool struct {
	ID       int64
	IsPublic bool
}

// Meta declares the manager of School.
func (m2oSchool) Meta() orm.Meta { return orm.Meta{Managers: []orm.AnyManager{m2oSchoolObjects}} }

// m2oStudent is tests/many_to_one/models.py::Student.
type m2oStudent struct {
	ID     int64
	School orm.FK[m2oSchool] `orm:"on_delete=cascade"`
}

// m2oModels returns the model list for the many_to_one test app.
func m2oModels() []any {
	return []any{djangotest.App("many_to_one",
		&m2oReporter{}, &m2oArticle{}, &m2oCountry{}, &m2oCity{}, &m2oDistrict{},
		&m2oFirst{}, &m2oSecond{}, &m2oThird{}, &m2oParent{}, &m2oChild{},
		&m2oChildNullableParent{}, &m2oCategory{}, &m2oRecord{}, &m2oRelation{},
		&m2oHidden{}, &m2oToFieldChild{}, &m2oParentStringPrimaryKey{}, &m2oChildStringPrimaryKeyParent{},
		&m2oSchool{}, &m2oStudent{},
	)}
}

// m2oFixture holds the shared setUpTestData rows for ManyToOneTests.
type m2oFixture struct {
	r, r2 *m2oReporter
	a     *m2oArticle
}

// m2oSetUp creates the base reporters and article from ManyToOneTests.setUpTestData.
func m2oSetUp(t *testing.T, db *orm.DB) m2oFixture {
	t.Helper()
	r := create(t, db, &m2oReporter{FirstName: "John", LastName: "Smith", Email: "john@example.com"})
	r2 := create(t, db, &m2oReporter{FirstName: "Paul", LastName: "Jones", Email: "paul@example.com"})
	a := create(t, db, &m2oArticle{
		Headline: "This is a test",
		PubDate:  orm.NewDate(2005, 7, 27),
		Reporter: fkTo[m2oReporter](r.ID),
	})
	return m2oFixture{r: r, r2: r2, a: a}
}

// m2oHeadline extracts the headline of an article for AssertQuerySetEqual.
func m2oHeadline(a m2oArticle) string { return a.Headline }

// m2oReporterID extracts the ID of a reporter for AssertQuerySetEqual.
func m2oReporterID(r m2oReporter) int64 { return r.ID }

// Ported from Django: tests/many_to_one/tests.py::ManyToOneTests.test_get
func TestManyToOneGet(t *testing.T) {
	djangotest.EachDB(t, m2oModels(), func(t *testing.T, db *orm.DB) {
		f := m2oSetUp(t, db)
		r, err := f.a.Reporter.Fetch(context.Background(), db)
		if err != nil {
			t.Fatalf("Fetch reporter: %v", err)
		}
		djangotest.AssertEqual(t, r.ID, f.r.ID)
		djangotest.AssertEqual(t, r.FirstName, "John")
		djangotest.AssertEqual(t, r.LastName, "Smith")
	})
}

// Ported from Django: tests/many_to_one/tests.py::ManyToOneTests.test_add
func TestManyToOneAdd(t *testing.T) {
	djangotest.EachDB(t, m2oModels(), func(t *testing.T, db *orm.DB) {
		ctx := context.Background()
		f := m2oSetUp(t, db)

		// Create an article via the reverse manager.
		newArticle := &m2oArticle{Headline: "John's second story", PubDate: orm.NewDate(2005, 7, 29)}
		if err := orm.RelatedSet[m2oArticle](db, f.r, "m2oarticle_set").Create(ctx, newArticle); err != nil {
			t.Fatalf("RelatedSet.Create: %v", err)
		}
		djangotest.AssertEqual(t, newArticle.Reporter.PK(), f.r.ID)

		// Adding an unsaved article via Add fails; AddSave saves it.
		newArticle2 := &m2oArticle{Headline: "Paul's story", PubDate: orm.NewDate(2006, 1, 17)}
		err := orm.RelatedSet[m2oArticle](db, f.r, "m2oarticle_set").Add(ctx, newArticle2)
		assertErrorContains(t, err, "isn't saved")

		if err := orm.RelatedSet[m2oArticle](db, f.r, "m2oarticle_set").AddSave(ctx, newArticle2); err != nil {
			t.Fatalf("AddSave: %v", err)
		}
		djangotest.AssertEqual(t, newArticle2.Reporter.PK(), f.r.ID)
		djangotest.AssertQuerySetEqual(t, orm.Related[m2oArticle](db, f.r, "m2oarticle_set"),
			[]string{"John's second story", "Paul's story", "This is a test"}, m2oHeadline)

		// Moving an article to another reporter updates its FK.
		if err := orm.RelatedSet[m2oArticle](db, f.r2, "m2oarticle_set").Add(ctx, newArticle2); err != nil {
			t.Fatalf("Add move: %v", err)
		}
		djangotest.AssertEqual(t, newArticle2.Reporter.PK(), f.r2.ID)
		djangotest.AssertQuerySetEqual(t, orm.Related[m2oArticle](db, f.r2, "m2oarticle_set"),
			[]string{"Paul's story"}, m2oHeadline)
		djangotest.AssertQuerySetEqual(t, orm.Related[m2oArticle](db, f.r, "m2oarticle_set"),
			[]string{"John's second story", "This is a test"}, m2oHeadline)
	})
}

// Ported from Django: tests/many_to_one/tests.py::ManyToOneTests.test_set
func TestManyToOneSet(t *testing.T) {
	djangotest.EachDB(t, m2oModels(), func(t *testing.T, db *orm.DB) {
		ctx := context.Background()
		f := m2oSetUp(t, db)

		newArticle := &m2oArticle{Headline: "John's second story", PubDate: orm.NewDate(2005, 7, 29)}
		if err := orm.RelatedSet[m2oArticle](db, f.r, "m2oarticle_set").Create(ctx, newArticle); err != nil {
			t.Fatalf("Create newArticle: %v", err)
		}
		newArticle2 := &m2oArticle{Headline: "Paul's story", PubDate: orm.NewDate(2006, 1, 17)}
		if err := orm.RelatedSet[m2oArticle](db, f.r2, "m2oarticle_set").Create(ctx, newArticle2); err != nil {
			t.Fatalf("Create newArticle2: %v", err)
		}

		// Reassign via direct save.
		newArticle2.Reporter.SetPK(f.r.ID)
		if err := orm.Query[m2oArticle](db).Save(ctx, newArticle2); err != nil {
			t.Fatalf("Save newArticle2: %v", err)
		}
		djangotest.AssertQuerySetEqual(t, orm.Related[m2oArticle](db, f.r, "m2oarticle_set"),
			[]string{"John's second story", "Paul's story", "This is a test"}, m2oHeadline)
		djangotest.AssertQuerySetEqual(t, orm.Related[m2oArticle](db, f.r2, "m2oarticle_set"),
			[]string{}, m2oHeadline)

		// Set moves both articles to r2.
		if err := orm.RelatedSet[m2oArticle](db, f.r2, "m2oarticle_set").Set(ctx, []*m2oArticle{newArticle, newArticle2}); err != nil {
			t.Fatalf("Set r2: %v", err)
		}
		djangotest.AssertQuerySetEqual(t, orm.Related[m2oArticle](db, f.r, "m2oarticle_set"),
			[]string{"This is a test"}, m2oHeadline)
		djangotest.AssertQuerySetEqual(t, orm.Related[m2oArticle](db, f.r2, "m2oarticle_set"),
			[]string{"John's second story", "Paul's story"}, m2oHeadline)

		// Because Reporter FK is not nullable, existing members of r remain.
		if err := orm.RelatedSet[m2oArticle](db, f.r, "m2oarticle_set").Set(ctx, []*m2oArticle{newArticle}); err != nil {
			t.Fatalf("Set r: %v", err)
		}
		djangotest.AssertQuerySetEqual(t, orm.Related[m2oArticle](db, f.r, "m2oarticle_set"),
			[]string{"John's second story", "This is a test"}, m2oHeadline)
		djangotest.AssertQuerySetEqual(t, orm.Related[m2oArticle](db, f.r2, "m2oarticle_set"),
			[]string{"Paul's story"}, m2oHeadline)

		// Non-nullable FK rejects Remove and Clear.
		assertErrorContains(t, orm.RelatedSet[m2oArticle](db, f.r2, "m2oarticle_set").Remove(ctx, newArticle2), "nullable")
		assertErrorContains(t, orm.RelatedSet[m2oArticle](db, f.r2, "m2oarticle_set").Clear(ctx), "nullable")
	})
}

// Ported from Django: tests/many_to_one/tests.py::ManyToOneTests.test_selects
func TestManyToOneSelects(t *testing.T) {
	djangotest.EachDB(t, m2oModels(), func(t *testing.T, db *orm.DB) {
		ctx := context.Background()
		f := m2oSetUp(t, db)
		newArticle1 := &m2oArticle{Headline: "John's second story", PubDate: orm.NewDate(2005, 7, 29)}
		if err := orm.RelatedSet[m2oArticle](db, f.r, "m2oarticle_set").Create(ctx, newArticle1); err != nil {
			t.Fatalf("Create: %v", err)
		}
		newArticle2 := &m2oArticle{Headline: "Paul's story", PubDate: orm.NewDate(2006, 1, 17)}
		if err := orm.RelatedSet[m2oArticle](db, f.r2, "m2oarticle_set").Create(ctx, newArticle2); err != nil {
			t.Fatalf("Create: %v", err)
		}

		djangotest.AssertQuerySetEqual(t, orm.Related[m2oArticle](db, f.r, "m2oarticle_set"),
			[]string{"John's second story", "This is a test"}, m2oHeadline)
		djangotest.AssertQuerySetEqual(t, orm.Related[m2oArticle](db, f.r, "m2oarticle_set").Filter("headline__startswith", "This"),
			[]string{"This is a test"}, m2oHeadline)
		djangotest.AssertEqual(t, mustCount(t, orm.Related[m2oArticle](db, f.r, "m2oarticle_set")), int64(2))
		djangotest.AssertEqual(t, mustCount(t, orm.Related[m2oArticle](db, f.r2, "m2oarticle_set")), int64(1))
		articles := func() *orm.QuerySet[m2oArticle] { return orm.Query[m2oArticle](db) }
		john := []string{"John's second story", "This is a test"}
		// Get articles by id.
		djangotest.AssertQuerySetEqual(t, articles().Filter("id__exact", f.a.ID), []string{"This is a test"}, m2oHeadline)
		djangotest.AssertQuerySetEqual(t, articles().Filter("pk", f.a.ID), []string{"This is a test"}, m2oHeadline)
		// Query on an article property.
		djangotest.AssertQuerySetEqual(t, articles().Filter("headline__startswith", "This"),
			[]string{"This is a test"}, m2oHeadline)
		// The keys follow relationships as far as you need.
		djangotest.AssertQuerySetEqual(t, articles().Filter("reporter__first_name__exact", "John"), john, m2oHeadline)
		// Implied __exact also works.
		djangotest.AssertQuerySetEqual(t, articles().Filter("reporter__first_name", "John"), john, m2oHeadline)
		// Query twice over the related field.
		twice := articles().Filter("reporter__first_name__exact", "John", "reporter__last_name__exact", "Smith")
		djangotest.AssertQuerySetEqual(t, twice, john, m2oHeadline)
		// The underlying query only makes one join when a related table is
		// referenced twice.
		capture := djangotest.CaptureQueries(db)
		_ = mustAll(t, twice)
		capture.Stop()
		djangotest.AssertEqual(t, capture.Len(), 1)
		djangotest.AssertEqual(t, strings.Count(capture.Queries()[0].SQL, "INNER JOIN"), 1)
		// The automatically joined table has a predictable name.
		reporters := orm.Query[m2oReporter](db).Model().Table()
		djangotest.AssertQuerySetEqual(t, articles().Filter("reporter__first_name__exact", "John").
			Extra(orm.Extra{Where: []string{reporters + ".last_name='Smith'"}}), john, m2oHeadline)
		// ... and works with a string built from a value.
		djangotest.AssertQuerySetEqual(t, articles().Filter("reporter__first_name__exact", "John").
			Extra(orm.Extra{Where: []string{fmt.Sprintf("%s.last_name='%s'", reporters, "Smith")}}), john, m2oHeadline)
		// Find all Articles for a Reporter by its id, its pk and the object.
		djangotest.AssertQuerySetEqual(t, articles().Filter("reporter__id__exact", f.r.ID), john, m2oHeadline)
		djangotest.AssertQuerySetEqual(t, articles().Filter("reporter__pk", f.r.ID), john, m2oHeadline)
		djangotest.AssertQuerySetEqual(t, articles().Filter("reporter", f.r.ID), john, m2oHeadline)
		djangotest.AssertQuerySetEqual(t, articles().Filter("reporter", f.r), john, m2oHeadline)
		all := []string{"John's second story", "Paul's story", "This is a test"}
		djangotest.AssertQuerySetEqual(t, articles().Filter("reporter__in", []int64{f.r.ID, f.r2.ID}).Distinct(),
			all, m2oHeadline)
		djangotest.AssertQuerySetEqual(t, articles().Filter("reporter__in", []*m2oReporter{f.r, f.r2}).Distinct(),
			all, m2oHeadline)
		// A queryset of Values can stand for the list.
		djangotest.AssertQuerySetEqual(t, articles().Filter("reporter__in",
			orm.Query[m2oReporter](db).Filter("first_name", "John").Values("pk")).Distinct(), john, m2oHeadline)
	})
}

// Ported from Django: tests/many_to_one/tests.py::ManyToOneTests.test_reverse_selects
func TestManyToOneReverseSelects(t *testing.T) {
	djangotest.EachDB(t, m2oModels(), func(t *testing.T, db *orm.DB) {
		f := m2oSetUp(t, db)
		a3 := create(t, db, &m2oArticle{
			Headline: "Third article",
			PubDate:  orm.NewDate(2005, 7, 27),
			Reporter: fkTo[m2oReporter](f.r.ID),
		})
		create(t, db, &m2oArticle{
			Headline: "Fourth article",
			PubDate:  orm.NewDate(2005, 7, 27),
			Reporter: fkTo[m2oReporter](f.r.ID),
		})

		johnSmith := []int64{f.r.ID}
		reporters := func() *orm.QuerySet[m2oReporter] { return orm.Query[m2oReporter](db) }

		djangotest.AssertQuerySetEqual(t, reporters().Filter("m2oarticle__id__exact", f.a.ID), johnSmith, m2oReporterID)
		djangotest.AssertQuerySetEqual(t, reporters().Filter("m2oarticle__pk", f.a.ID), johnSmith, m2oReporterID)
		djangotest.AssertQuerySetEqual(t, reporters().Filter("m2oarticle", f.a.ID), johnSmith, m2oReporterID)
		djangotest.AssertQuerySetEqual(t, reporters().Filter("m2oarticle", f.a), johnSmith, m2oReporterID)
		djangotest.AssertQuerySetEqual(t, reporters().Filter("m2oarticle__in", []int64{f.a.ID, a3.ID}).Distinct(), johnSmith, m2oReporterID)
		djangotest.AssertQuerySetEqual(t, reporters().Filter("m2oarticle__in", []any{f.a.ID, a3}).Distinct(), johnSmith, m2oReporterID)
		djangotest.AssertQuerySetEqual(t, reporters().Filter("m2oarticle__in", []any{f.a, a3}).Distinct(), johnSmith, m2oReporterID)

		// Without Distinct(), multi-valued reverse FK returns one row per match.
		djangotest.AssertQuerySetEqual(t, reporters().Filter("m2oarticle__headline__startswith", "T"),
			[]int64{f.r.ID, f.r.ID}, m2oReporterID, djangotest.Unordered())
		djangotest.AssertQuerySetEqual(t, reporters().Filter("m2oarticle__headline__startswith", "T").Distinct(),
			johnSmith, m2oReporterID)

		// Count respects Distinct().
		djangotest.AssertEqual(t, mustCount(t, reporters().Filter("m2oarticle__headline__startswith", "T")), int64(2))
		djangotest.AssertEqual(t, mustCount(t, reporters().Filter("m2oarticle__headline__startswith", "T").Distinct()), int64(1))

		// Round-trip queries across reverse then forward FK.
		djangotest.AssertQuerySetEqual(t, reporters().Filter("m2oarticle__reporter__first_name__startswith", "John"),
			[]int64{f.r.ID, f.r.ID, f.r.ID}, m2oReporterID, djangotest.Unordered())
		djangotest.AssertQuerySetEqual(t, reporters().Filter("m2oarticle__reporter__first_name__startswith", "John").Distinct(),
			johnSmith, m2oReporterID)
		djangotest.AssertQuerySetEqual(t, reporters().Filter("m2oarticle__reporter__exact", f.r).Distinct(),
			johnSmith, m2oReporterID)
		djangotest.AssertQuerySetEqual(t, reporters().Filter("m2oarticle__reporter", f.r).Distinct(),
			johnSmith, m2oReporterID)
	})
}

// Ported from Django: tests/many_to_one/tests.py::ManyToOneTests.test_delete
func TestManyToOneDelete(t *testing.T) {
	djangotest.EachDB(t, m2oModels(), func(t *testing.T, db *orm.DB) {
		ctx := context.Background()
		f := m2oSetUp(t, db)
		create(t, db, &m2oArticle{Headline: "John's second story", PubDate: orm.NewDate(2005, 7, 29), Reporter: fkTo[m2oReporter](f.r.ID)})
		create(t, db, &m2oArticle{Headline: "Paul's story", PubDate: orm.NewDate(2006, 1, 17), Reporter: fkTo[m2oReporter](f.r2.ID)})

		// Deleting r2 cascades to Paul's story.
		if _, err := orm.Query[m2oReporter](db).Filter("pk", f.r2.ID).Delete(ctx); err != nil {
			t.Fatalf("Delete r2: %v", err)
		}
		djangotest.AssertQuerySetEqual(t, orm.Query[m2oArticle](db),
			[]string{"John's second story", "This is a test"}, m2oHeadline)

		// Delete using a reverse-relation JOIN in the filter.
		if _, err := orm.Query[m2oReporter](db).Filter("m2oarticle__headline__startswith", "This").Delete(ctx); err != nil {
			t.Fatalf("Delete via reverse join: %v", err)
		}
		djangotest.AssertEqual(t, mustCount(t, orm.Query[m2oReporter](db)), int64(0))
		djangotest.AssertEqual(t, mustCount(t, orm.Query[m2oArticle](db)), int64(0))
	})
}

// Ported from Django: tests/many_to_one/tests.py::ManyToOneTests.test_values_list_exception
func TestManyToOneValuesListException(t *testing.T) {
	djangotest.EachDB(t, m2oModels(), func(t *testing.T, db *orm.DB) {
		_, err := orm.Query[m2oArticle](db).ValuesList("reporter__notafield").All(context.Background())
		assertFieldError(t, err, "cannot resolve keyword 'notafield' into field. Choices are: email, first_name, id, last_name, m2oarticle")
		_, err = orm.Query[m2oArticle](db).Extra(orm.Extra{Select: []orm.ExtraSelect{{Name: "EXTRA", SQL: "EXTRA_SELECT"}}}).
			ValuesList("notafield").All(context.Background())
		assertFieldError(t, err, "cannot resolve keyword 'notafield' into field. Choices are: "+
			"EXTRA, headline, id, pub_date, reporter, reporter_id")
	})
}

// Ported from Django: tests/many_to_one/tests.py::ManyToOneTests.test_save_parent_after_assign
func TestManyToOneSaveParentAfterAssign(t *testing.T) {
	djangotest.EachDB(t, m2oModels(), func(t *testing.T, db *orm.DB) {
		ctx := context.Background()
		category := &m2oCategory{Name: "cats"}
		record := &m2oRecord{}
		record.Category.SetObject(category, 0)

		// Saving child before parent fails with unsaved related object error.
		err := orm.Query[m2oRecord](db).Save(ctx, record)
		assertErrorContains(t, err, "unsaved related object 'category'")

		if err := orm.Query[m2oCategory](db).Save(ctx, category); err != nil {
			t.Fatalf("Save category: %v", err)
		}
		if err := orm.Query[m2oRecord](db).Save(ctx, record); err != nil {
			t.Fatalf("Save record: %v", err)
		}
		category.Name = "dogs"
		djangotest.AssertNumQueries(t, db, 0, func() {
			djangotest.AssertEqual(t, record.Category.PK(), category.ID)
			got, ok := record.Category.Object()
			djangotest.AssertEqual(t, ok, true)
			djangotest.AssertEqual(t, got.Name, "dogs")
		})
	})
}

// Ported from Django: tests/many_to_one/tests.py::ManyToOneTests.test_save_nullable_fk_after_parent
func TestManyToOneSaveNullableFKAfterParent(t *testing.T) {
	djangotest.EachDB(t, m2oModels(), func(t *testing.T, db *orm.DB) {
		ctx := context.Background()
		parent := &m2oParent{Name: "p"}
		child := &m2oChildNullableParent{}
		child.Parent.SetObject(parent, 0)
		if err := orm.Query[m2oParent](db).Save(ctx, parent); err != nil {
			t.Fatalf("Save parent: %v", err)
		}
		if err := orm.Query[m2oChildNullableParent](db).Save(ctx, child); err != nil {
			t.Fatalf("Save child: %v", err)
		}
		loaded, err := orm.Query[m2oChildNullableParent](db).Get(ctx, "pk", child.ID)
		if err != nil {
			t.Fatalf("Get child: %v", err)
		}
		djangotest.AssertEqual(t, loaded.Parent.PK(), parent.ID)
	})
}

// Ported from Django: tests/many_to_one/tests.py::ManyToOneTests.test_save_nullable_fk_after_parent_with_to_field
func TestManyToOneSaveNullableFKAfterParentWithToField(t *testing.T) {
	djangotest.EachDB(t, m2oModels(), func(t *testing.T, db *orm.DB) {
		ctx := context.Background()
		parent := &m2oParent{Name: "jeff"}
		child := &m2oToFieldChild{Parent: fkOf(parent)}
		if err := orm.Query[m2oParent](db).Save(ctx, parent); err != nil {
			t.Fatalf("Save parent: %v", err)
		}
		if err := orm.Query[m2oToFieldChild](db).Save(ctx, child); err != nil {
			t.Fatalf("Save child: %v", err)
		}
		loaded, err := orm.Query[m2oToFieldChild](db).Get(ctx, "pk", child.ID)
		if err != nil {
			t.Fatalf("Get child: %v", err)
		}
		got, err := loaded.Parent.Fetch(ctx, db)
		if err != nil {
			t.Fatalf("Fetch parent: %v", err)
		}
		djangotest.AssertEqual(t, got.ID, parent.ID)
		djangotest.AssertEqual(t, loaded.Parent.Key(), any(parent.Name))
	})
}

// Ported from Django: tests/many_to_one/tests.py::ManyToOneTests.test_multiple_foreignkeys
func TestManyToOneMultipleForeignKeys(t *testing.T) {
	djangotest.EachDB(t, m2oModels(), func(t *testing.T, db *orm.DB) {
		c1 := create(t, db, &m2oCategory{Name: "First"})
		c2 := create(t, db, &m2oCategory{Name: "Second"})
		c3 := create(t, db, &m2oCategory{Name: "Third"})
		r1 := create(t, db, &m2oRecord{Category: fkTo[m2oCategory](c1.ID)})
		r2 := create(t, db, &m2oRecord{Category: fkTo[m2oCategory](c1.ID)})
		r3 := create(t, db, &m2oRecord{Category: fkTo[m2oCategory](c2.ID)})
		r4 := create(t, db, &m2oRecord{Category: fkTo[m2oCategory](c2.ID)})
		r5 := create(t, db, &m2oRecord{Category: fkTo[m2oCategory](c3.ID)})
		create(t, db, &m2oRelation{Left: fkTo[m2oRecord](r1.ID), Right: fkTo[m2oRecord](r2.ID)})
		create(t, db, &m2oRelation{Left: fkTo[m2oRecord](r3.ID), Right: fkTo[m2oRecord](r4.ID)})
		rel := create(t, db, &m2oRelation{Left: fkTo[m2oRecord](r1.ID), Right: fkTo[m2oRecord](r3.ID)})
		create(t, db, &m2oRelation{Left: fkTo[m2oRecord](r5.ID), Right: fkTo[m2oRecord](r2.ID)})
		create(t, db, &m2oRelation{Left: fkTo[m2oRecord](r3.ID), Right: fkTo[m2oRecord](r2.ID)})

		q1 := orm.Query[m2oRelation](db).Filter(
			"left__category__name__in", []string{"First"},
			"right__category__name__in", []string{"Second"},
		)
		djangotest.AssertQuerySetEqual(t, q1, []int64{rel.ID}, func(r m2oRelation) int64 { return r.ID })

		q2 := orm.Query[m2oCategory](db).Filter(
			"m2orecord__left_set__right__category__name", "Second",
		).OrderBy("name")
		djangotest.AssertQuerySetEqual(t, q2, []string{"First", "Second"}, func(c m2oCategory) string { return c.Name })
	})
}

// Ported from Django: tests/many_to_one/tests.py::ManyToOneTests.test_relation_unsaved
func TestManyToOneRelationUnsaved(t *testing.T) {
	djangotest.EachDB(t, m2oModels(), func(t *testing.T, db *orm.DB) {
		ctx := context.Background()
		create(t, db, &m2oThird{Name: "Third 1"})
		create(t, db, &m2oThird{Name: "Third 2"})
		th := &m2oThird{Name: "testing"}

		_, err := orm.Related[m2oThird](db, th, "child_set").Count(ctx)
		assertErrorContains(t, err, "'m2oThird' instance needs to have a primary key value before this relationship can be used")

		if err := orm.Query[m2oThird](db).Save(ctx, th); err != nil {
			t.Fatalf("Save th: %v", err)
		}
		djangotest.AssertNumQueries(t, db, 1, func() {
			djangotest.AssertEqual(t, mustCount(t, orm.Related[m2oThird](db, th, "child_set")), int64(0))
		})
	})
}

// Ported from Django: tests/many_to_one/tests.py::ManyToOneTests.test_cached_foreign_key_with_to_field_not_cleared_by_save
func TestManyToOneCachedForeignKeyWithToFieldNotClearedBySave(t *testing.T) {
	djangotest.EachDB(t, m2oModels(), func(t *testing.T, db *orm.DB) {
		parent := create(t, db, &m2oParent{Name: "a"})
		child := create(t, db, &m2oToFieldChild{Parent: fkOf(parent)})
		djangotest.AssertNumQueries(t, db, 0, func() {
			got, err := child.Parent.Fetch(context.Background(), db)
			if err != nil {
				t.Fatalf("Fetch: %v", err)
			}
			if got != parent {
				t.Errorf("child.Parent holds %p, want the saved parent %p", got, parent)
			}
		})
	})
}

// Ported from Django: tests/many_to_one/tests.py::ManyToOneTests.test_reverse_foreign_key_instance_to_field_caching
func TestManyToOneReverseForeignKeyInstanceToFieldCaching(t *testing.T) {
	djangotest.EachDB(t, m2oModels(), func(t *testing.T, db *orm.DB) {
		ctx := context.Background()
		parent := create(t, db, &m2oParent{Name: "a"})
		create(t, db, &m2oToFieldChild{Parent: fkOf(parent)})
		child, err := orm.RelatedSet[m2oToFieldChild](db, parent, "to_field_children").Get(ctx)
		if err != nil {
			t.Fatalf("Get: %v", err)
		}
		djangotest.AssertNumQueries(t, db, 0, func() {
			got, err := child.Parent.Fetch(ctx, db)
			if err != nil {
				t.Fatalf("Fetch: %v", err)
			}
			if got != parent {
				t.Errorf("child.Parent holds %p, want the owner %p", got, parent)
			}
		})
	})
}

// TestManyToOneRemoveAndClear exercises Remove, Clear, Set, and custom
// related_name on nullable foreign keys.
func TestManyToOneRemoveAndClear(t *testing.T) {
	djangotest.EachDB(t, m2oModels(), func(t *testing.T, db *orm.DB) {
		ctx := context.Background()
		us := create(t, db, &m2oCountry{Name: "United States"})
		chicago := create(t, db, &m2oCity{Name: "Chicago", Country: fkTo[m2oCountry](us.ID)})
		nyc := create(t, db, &m2oCity{Name: "New York", Country: fkTo[m2oCountry](us.ID)})
		la := create(t, db, &m2oCity{Name: "Los Angeles"})

		mgr := orm.RelatedSet[m2oCity](db, us, "cities")
		djangotest.AssertEqual(t, mustCount(t, mgr.QuerySet()), int64(2))

		// Remove sets Country FK to NULL.
		if err := mgr.Remove(ctx, chicago); err != nil {
			t.Fatalf("Remove: %v", err)
		}
		djangotest.AssertQuerySetEqual(t, mgr.QuerySet().OrderBy("name"),
			[]string{"New York"}, func(c m2oCity) string { return c.Name })
		reloaded, err := orm.Query[m2oCity](db).Get(ctx, "pk", chicago.ID)
		if err != nil {
			t.Fatalf("Get chicago: %v", err)
		}
		djangotest.AssertEqual(t, reloaded.Country.PK(), int64(0))

		// Set on nullable FK replaces the set (nulling nyc and attaching la).
		if err := mgr.Set(ctx, []*m2oCity{la}); err != nil {
			t.Fatalf("Set: %v", err)
		}
		djangotest.AssertQuerySetEqual(t, mgr.QuerySet(),
			[]string{"Los Angeles"}, func(c m2oCity) string { return c.Name })
		reloadedNYC, err := orm.Query[m2oCity](db).Get(ctx, "pk", nyc.ID)
		if err != nil {
			t.Fatalf("Get nyc: %v", err)
		}
		djangotest.AssertEqual(t, reloadedNYC.Country.PK(), int64(0))

		// Clear nulls all remaining cities.
		if err := mgr.Clear(ctx); err != nil {
			t.Fatalf("Clear: %v", err)
		}
		djangotest.AssertEqual(t, mustCount(t, mgr.QuerySet()), int64(0))

		// Filter via custom related_name.
		if err := mgr.Add(ctx, chicago); err != nil {
			t.Fatalf("Add chicago: %v", err)
		}
		djangotest.AssertQuerySetEqual(t, orm.Query[m2oCountry](db).Filter("cities__name", "Chicago"),
			[]string{"United States"}, func(c m2oCountry) string { return c.Name })
	})
}

// TestManyToOneHiddenRelatedName verifies that related_name=+ suppresses the
// reverse accessor and excludes it from ReverseRelations and filter choices.
func TestManyToOneHiddenRelatedName(t *testing.T) {
	djangotest.EachDB(t, m2oModels(), func(t *testing.T, db *orm.DB) {
		ctx := context.Background()
		f := m2oSetUp(t, db)
		m, ok := db.Registry().ModelOf(m2oReporter{})
		if !ok {
			t.Fatal("m2oReporter not registered")
		}
		if _, found := m.ReverseRelation("m2ohidden_set"); found {
			t.Fatal("expected hidden reverse relation to be absent")
		}
		_, err := orm.Related[m2oHidden](db, f.r, "m2ohidden_set").All(ctx)
		if err == nil {
			t.Fatal("expected error when accessing hidden reverse relation")
		}
	})
}

// Ported from Django: tests/many_to_one/tests.py::ManyToOneTests.test_create
//
// Go: the key of an FK has the type of the primary key, so the port leaves
// out the reporter_id given as a string.
func TestManyToOneCreate(t *testing.T) {
	djangotest.EachDB(t, m2oModels(), func(t *testing.T, db *orm.DB) {
		f := m2oSetUp(t, db)
		a3 := create(t, db, &m2oArticle{
			Headline: "Third article", PubDate: orm.NewDate(2005, 7, 27), Reporter: fkTo[m2oReporter](f.r.ID),
		})
		r, err := a3.Reporter.Fetch(context.Background(), db)
		if err != nil {
			t.Fatalf("Fetch: %v", err)
		}
		djangotest.AssertEqual(t, r.ID, f.r.ID)
		djangotest.AssertEqual(t, r.FirstName+" "+r.LastName, "John Smith")
	})
}

// Ported from Django: tests/many_to_one/tests.py::ManyToOneTests.test_assign
//
// Go: Remove and Clear exist on every reverse set and fail on a foreign key
// that cannot be NULL, where Django's manager has no such methods.
func TestManyToOneAssign(t *testing.T) {
	djangotest.EachDB(t, m2oModels(), func(t *testing.T, db *orm.DB) {
		ctx := context.Background()
		f := m2oSetUp(t, db)
		articles := func(r *m2oReporter) *orm.RelatedManager[m2oArticle] {
			return orm.RelatedSet[m2oArticle](db, r, "m2oarticle_set")
		}
		newArticle := &m2oArticle{Headline: "John's second story", PubDate: orm.NewDate(2005, 7, 29)}
		if err := articles(f.r).Create(ctx, newArticle); err != nil {
			t.Fatalf("Create: %v", err)
		}
		newArticle2 := &m2oArticle{Headline: "Paul's story", PubDate: orm.NewDate(2006, 1, 17)}
		if err := articles(f.r2).Create(ctx, newArticle2); err != nil {
			t.Fatalf("Create: %v", err)
		}

		// Assign the article to the reporter directly.
		newArticle2.Reporter.SetObject(f.r, nil)
		if err := orm.Query[m2oArticle](db).Save(ctx, newArticle2); err != nil {
			t.Fatalf("Save: %v", err)
		}
		r, ok := newArticle2.Reporter.Object()
		djangotest.AssertEqual(t, ok && r == f.r, true)
		djangotest.AssertEqual(t, newArticle2.Reporter.PK(), f.r.ID)
		djangotest.AssertQuerySetEqual(t, articles(f.r).QuerySet(),
			[]string{"John's second story", "Paul's story", "This is a test"}, m2oHeadline)
		djangotest.AssertQuerySetEqual(t, articles(f.r2).QuerySet(), []string{}, m2oHeadline)

		// Set the article back again with Set.
		if err := articles(f.r2).Set(ctx, []*m2oArticle{newArticle, newArticle2}); err != nil {
			t.Fatalf("Set: %v", err)
		}
		djangotest.AssertQuerySetEqual(t, articles(f.r).QuerySet(), []string{"This is a test"}, m2oHeadline)
		djangotest.AssertQuerySetEqual(t, articles(f.r2).QuerySet(),
			[]string{"John's second story", "Paul's story"}, m2oHeadline)

		// Because the foreign key cannot be NULL, existing members of the set
		// remain.
		if err := articles(f.r).Set(ctx, []*m2oArticle{newArticle}); err != nil {
			t.Fatalf("Set: %v", err)
		}
		djangotest.AssertQuerySetEqual(t, articles(f.r).QuerySet(),
			[]string{"John's second story", "This is a test"}, m2oHeadline)
		djangotest.AssertQuerySetEqual(t, articles(f.r2).QuerySet(), []string{"Paul's story"}, m2oHeadline)
		assertErrorContains(t, articles(f.r2).Remove(ctx, newArticle2), "nullable")
		assertErrorContains(t, articles(f.r2).Clear(ctx), "nullable")
	})
}

// m2oSaveParent saves p and fails the test when that fails.
func m2oSaveParent(t *testing.T, db *orm.DB, p *m2oParent) {
	t.Helper()
	if err := orm.Query[m2oParent](db).Save(context.Background(), p); err != nil {
		t.Fatalf("Save: %v", err)
	}
}

// Ported from Django: tests/many_to_one/tests.py::ManyToOneTests.test_assign_fk_id_value
//
// Go: SetKey clears the loaded object even when the key stays the same, so
// the port leaves out the last assignment of the same key.
func TestManyToOneAssignFKIDValue(t *testing.T) {
	djangotest.EachDB(t, m2oModels(), func(t *testing.T, db *orm.DB) {
		parent := create(t, db, &m2oParent{Name: "jeff"})
		child1 := create(t, db, &m2oChild{Name: "frank", Parent: fkOf(parent)})
		child2 := create(t, db, &m2oChild{Name: "randy", Parent: fkOf(parent)})
		parent.Bestchild = fkOf(child1)
		m2oSaveParent(t, db, parent)
		parent.Bestchild.SetKey(child2.ID)
		m2oSaveParent(t, db, parent)
		djangotest.AssertEqual(t, parent.Bestchild.PK(), child2.ID)
		_, loaded := parent.Bestchild.Object()
		djangotest.AssertEqual(t, loaded, false)
		got, err := parent.Bestchild.Fetch(context.Background(), db)
		if err != nil {
			t.Fatalf("Fetch: %v", err)
		}
		djangotest.AssertEqual(t, got.ID, child2.ID)
		_, loaded = parent.Bestchild.Object()
		djangotest.AssertEqual(t, loaded, true)
	})
}

// Ported from Django: tests/many_to_one/tests.py::ManyToOneTests.test_assign_fk_id_none
//
// Go: Fetch of an FK without a key fails with ErrDoesNotExist, where Django
// returns None for a nullable foreign key and caches it.
func TestManyToOneAssignFKIDNone(t *testing.T) {
	djangotest.EachDB(t, m2oModels(), func(t *testing.T, db *orm.DB) {
		parent := create(t, db, &m2oParent{Name: "jeff"})
		child := create(t, db, &m2oChild{Name: "frank", Parent: fkOf(parent)})
		parent.Bestchild = fkOf(child)
		m2oSaveParent(t, db, parent)
		parent.Bestchild.SetKey(nil)
		m2oSaveParent(t, db, parent)
		djangotest.AssertEqual(t, parent.Bestchild.Key(), nil)
		_, loaded := parent.Bestchild.Object()
		djangotest.AssertEqual(t, loaded, false)
		_, err := parent.Bestchild.Fetch(context.Background(), db)
		djangotest.AssertEqual(t, errors.Is(err, orm.ErrDoesNotExist), true)
		djangotest.AssertEqual(t, mustGet(t, orm.Query[m2oParent](db), "pk", parent.ID).Bestchild.Key(), nil)
	})
}

// Ported from Django: tests/many_to_one/tests.py::ManyToOneTests.test_select_related
func TestManyToOneSelectRelated(t *testing.T) {
	djangotest.EachDB(t, m2oModels(), func(t *testing.T, db *orm.DB) {
		ctx := context.Background()
		m2oSetUp(t, db)
		r1 := create(t, db, &m2oReporter{FirstName: "Mike", LastName: "Royko", Email: "royko@suntimes.com"})
		r2 := create(t, db, &m2oReporter{FirstName: "John", LastName: "Kass", Email: "jkass@tribune.com"})
		create(t, db, &m2oArticle{Headline: "First", PubDate: orm.NewDate(1980, 4, 23), Reporter: fkOf(r1)})
		create(t, db, &m2oArticle{Headline: "Second", PubDate: orm.NewDate(1980, 4, 23), Reporter: fkOf(r2)})
		articles := orm.Query[m2oArticle](db).SelectRelated()
		got, err := articles.Dates(ctx, "pub_date", "day", "ASC")
		assertDates(t, got, err, orm.NewDate(1980, 4, 23), orm.NewDate(2005, 7, 27))
		got, err = articles.Dates(ctx, "pub_date", "month", "ASC")
		assertDates(t, got, err, orm.NewDate(1980, 4, 1), orm.NewDate(2005, 7, 1))
		got, err = articles.Dates(ctx, "pub_date", "year", "ASC")
		assertDates(t, got, err, orm.NewDate(1980, 1, 1), orm.NewDate(2005, 1, 1))
	})
}

// Ported from Django: tests/many_to_one/tests.py::ManyToOneTests.test_explicit_fk
func TestManyToOneExplicitFK(t *testing.T) {
	djangotest.EachDB(t, m2oModels(), func(t *testing.T, db *orm.DB) {
		ctx := context.Background()
		f := m2oSetUp(t, db)
		articles := orm.Query[m2oArticle](db)

		// Create an article with GetOrCreate and an explicit value for the
		// foreign key.
		a2, created, err := articles.GetOrCreate(ctx, nil,
			"headline", "John's second test", "pub_date", orm.NewDate(2011, 5, 7), "reporter_id", f.r.ID)
		if err != nil {
			t.Fatalf("GetOrCreate: %v", err)
		}
		djangotest.AssertEqual(t, created, true)
		djangotest.AssertEqual(t, a2.Reporter.PK(), f.r.ID)

		// Filters can name the explicit foreign key value.
		djangotest.AssertQuerySetEqual(t, articles.Filter("reporter_id__exact", f.r.ID),
			[]string{"John's second test", "This is a test"}, m2oHeadline)

		// Create an article by Paul for the same date.
		a3 := create(t, db, &m2oArticle{
			Headline: "Paul's commentary", PubDate: orm.NewDate(2011, 5, 7), Reporter: fkTo[m2oReporter](f.r2.ID),
		})
		djangotest.AssertEqual(t, a3.Reporter.PK(), f.r2.ID)

		// Get respects explicit foreign keys as well.
		_, err = articles.Get(ctx, "reporter_id", f.r.ID)
		assertErrorContains(t, err, "get() returned more than one m2oArticle -- it returned 2!")
		got := mustGet(t, articles, "reporter_id", f.r2.ID, "pub_date", orm.NewDate(2011, 5, 7))
		djangotest.AssertEqual(t, got.ID, a3.ID)
	})
}

// Ported from Django: tests/many_to_one/tests.py::ManyToOneTests.test_fk_assignment_and_related_object_cache
//
// Go: an FK holds its loaded object, which stands for Django's cache of the
// related object, so dropping the cache is assigning a new FK. The type of
// the FK rules out an object of another model.
func TestManyToOneFKAssignmentAndRelatedObjectCache(t *testing.T) {
	djangotest.EachDB(t, m2oModels(), func(t *testing.T, db *orm.DB) {
		ctx := context.Background()
		fetch := func(fk *orm.FK[m2oParent]) *m2oParent {
			t.Helper()
			p, err := fk.Fetch(ctx, db)
			if err != nil {
				t.Fatalf("Fetch: %v", err)
			}
			return p
		}
		p := create(t, db, &m2oParent{Name: "Parent"})
		create(t, db, &m2oChild{Name: "Child", Parent: fkOf(p)})

		// Look up the object again so that it is a fresh object.
		c := mustGet(t, orm.Query[m2oChild](db), "name", "Child")
		p = fetch(&c.Parent)

		// Reading the related object again returns the same object.
		djangotest.AssertEqual(t, fetch(&c.Parent) == p, true)

		// Without the cached object the read returns a new object.
		c.Parent = fkTo[m2oParent](p.ID)
		djangotest.AssertEqual(t, fetch(&c.Parent) == p, false)

		// An assigned object is cached at once.
		p2 := create(t, db, &m2oParent{Name: "Parent 2"})
		c.Parent = fkOf(p2)
		djangotest.AssertEqual(t, fetch(&c.Parent) == p2, true)

		// Assigning no object succeeds for a nullable foreign key, and stays
		// so after a save and a new read.
		p.Bestchild = orm.FK[m2oChild]{}
		djangotest.AssertEqual(t, p.Bestchild.Key(), nil)
		m2oSaveParent(t, db, p)
		djangotest.AssertEqual(t, p.Bestchild.Key(), nil)
		djangotest.AssertEqual(t, mustGet(t, orm.Query[m2oParent](db), "name", "Parent").Bestchild.Key(), nil)

		// A child without a parent fails in the database.
		err := orm.Query[m2oChild](db).Create(ctx, &m2oChild{Name: "xyzzy"})
		djangotest.AssertEqual(t, errors.Is(err, orm.ErrIntegrity), true)

		// An unsaved related object stops the save.
		unsaved := &m2oParent{}
		err = orm.Query[m2oChild](db).Create(ctx, &m2oChild{Parent: fkOf(unsaved)})
		assertErrorContains(t, err, "save() prohibited to prevent data loss due to unsaved related object 'parent'")
		err = orm.Query[m2oToFieldChild](db).Create(ctx, &m2oToFieldChild{Parent: fkOf(unsaved)})
		assertErrorContains(t, err, "save() prohibited to prevent data loss due to unsaved related object 'parent'")

		// A key without an object makes the read fetch the object.
		reloaded := mustGet(t, orm.Query[m2oParent](db), "name", "Parent")
		c2 := m2oChild{Parent: fkTo[m2oParent](reloaded.ID)}
		got := fetch(&c2.Parent)
		djangotest.AssertEqual(t, got == &reloaded, false)
		djangotest.AssertEqual(t, got.ID, reloaded.ID)
	})
}

// Ported from Django: tests/many_to_one/tests.py::ManyToOneTests.test_save_fk_after_parent_with_non_numeric_pk_set_on_child
func TestManyToOneSaveFKAfterParentWithNonNumericPKSetOnChild(t *testing.T) {
	djangotest.EachDB(t, m2oModels(), func(t *testing.T, db *orm.DB) {
		ctx := context.Background()
		parent := &m2oParentStringPrimaryKey{}
		child := &m2oChildStringPrimaryKeyParent{Parent: fkOf(parent)}
		obj, _ := child.Parent.Object()
		obj.Name = "jeff"
		if err := orm.Query[m2oParentStringPrimaryKey](db).Save(ctx, parent); err != nil {
			t.Fatalf("Save parent: %v", err)
		}
		if err := orm.Query[m2oChildStringPrimaryKeyParent](db).Save(ctx, child); err != nil {
			t.Fatalf("Save child: %v", err)
		}
		reloaded := mustGet(t, orm.Query[m2oChildStringPrimaryKeyParent](db), "pk", child.ID)
		got, err := reloaded.Parent.Fetch(ctx, db)
		if err != nil {
			t.Fatalf("Fetch: %v", err)
		}
		djangotest.AssertEqual(t, got.Name, parent.Name)
		djangotest.AssertEqual(t, reloaded.Parent.Key(), any("jeff"))
	})
}

// Ported from Django: tests/many_to_one/tests.py::ManyToOneTests.test_fk_to_bigautofield
func TestManyToOneFKToBigAutoField(t *testing.T) {
	djangotest.EachDB(t, m2oModels(), func(t *testing.T, db *orm.DB) {
		ch := create(t, db, &m2oCity{Name: "Chicago"})
		create(t, db, &m2oDistrict{City: fkOf(ch), Name: "Far South"})
		create(t, db, &m2oDistrict{City: fkOf(ch), Name: "North"})
		ny := create(t, db, &m2oCity{Name: "New York", ID: 1 << 33})
		create(t, db, &m2oDistrict{City: fkOf(ny), Name: "Brooklyn"})
		create(t, db, &m2oDistrict{City: fkOf(ny), Name: "Manhattan"})
	})
}

// Ported from Django: tests/many_to_one/tests.py::ManyToOneTests.test_fk_to_smallautofield
//
// Go: every automatic key is a BigAutoField, so Country has the column type
// of City.
func TestManyToOneFKToSmallAutoField(t *testing.T) {
	djangotest.EachDB(t, m2oModels(), func(t *testing.T, db *orm.DB) {
		us := create(t, db, &m2oCountry{Name: "United States"})
		create(t, db, &m2oCity{Country: fkOf(us), Name: "Chicago"})
		create(t, db, &m2oCity{Country: fkOf(us), Name: "New York"})
		uk := create(t, db, &m2oCountry{Name: "United Kingdom", ID: 1 << 11})
		create(t, db, &m2oCity{Country: fkOf(uk), Name: "London"})
		create(t, db, &m2oCity{Country: fkOf(uk), Name: "Edinburgh"})
	})
}

// Ported from Django: tests/many_to_one/tests.py::ManyToOneTests.test_related_object
//
// Go: Meta is fixed when the model is registered, so the port leaves out the
// change of School's base manager. The students are read again, as an FK
// holds the object it was created with.
func TestManyToOneRelatedObject(t *testing.T) {
	djangotest.EachDB(t, m2oModels(), func(t *testing.T, db *orm.DB) {
		ctx := context.Background()
		publicSchool := create(t, db, &m2oSchool{IsPublic: true})
		publicStudent := create(t, db, &m2oStudent{School: fkOf(publicSchool)})
		privateSchool := create(t, db, &m2oSchool{IsPublic: false})
		privateStudent := create(t, db, &m2oStudent{School: fkOf(privateSchool)})

		// Only one school is available through the default manager.
		djangotest.AssertQuerySetEqual(t, m2oSchoolObjects.Query(db), []int64{publicSchool.ID},
			func(s m2oSchool) int64 { return s.ID })

		// The base manager reads the school of a student, even one that the
		// default manager leaves out.
		for _, s := range []struct{ student, school int64 }{
			{publicStudent.ID, publicSchool.ID}, {privateStudent.ID, privateSchool.ID},
		} {
			student := mustGet(t, orm.Query[m2oStudent](db), "pk", s.student)
			school, err := student.School.Fetch(ctx, db)
			if err != nil {
				t.Fatalf("Fetch: %v", err)
			}
			djangotest.AssertEqual(t, school.ID, s.school)
		}
	})
}

// Ported from Django: tests/many_to_one/tests.py::ManyToOneTests.test_hasattr_related_object
//
// Go: reading the related object of an FK without a key fails with
// ErrDoesNotExist, Django's RelatedObjectDoesNotExist.
func TestManyToOneHasattrRelatedObject(t *testing.T) {
	djangotest.EachDB(t, m2oModels(), func(t *testing.T, db *orm.DB) {
		var a m2oArticle
		_, err := a.Reporter.Fetch(context.Background(), db)
		djangotest.AssertEqual(t, errors.Is(err, orm.ErrDoesNotExist), true)
	})
}

// m2oDistrictName returns the name of a district.
func m2oDistrictName(d m2oDistrict) string { return d.Name }

// m2oPrefetchedDistricts creates the city "Musical City" with the district
// "Ladida", and returns the districts of the city read again with its
// districts prefetched.
func m2oPrefetchedDistricts(t *testing.T, db *orm.DB) *orm.RelatedManager[m2oDistrict] {
	t.Helper()
	c := create(t, db, &m2oCity{Name: "Musical City"})
	create(t, db, &m2oDistrict{Name: "Ladida", City: fkOf(c)})
	city := mustGet(t, orm.Query[m2oCity](db).PrefetchRelated("districts"), "id", c.ID)
	return orm.RelatedSet[m2oDistrict](db, &city, "districts")
}

// Ported from Django: tests/many_to_one/tests.py::ManyToOneTests.test_create_after_prefetch
func TestManyToOneCreateAfterPrefetch(t *testing.T) {
	djangotest.EachDB(t, m2oModels(), func(t *testing.T, db *orm.DB) {
		districts := m2oPrefetchedDistricts(t, db)
		djangotest.AssertQuerySetEqual(t, districts.QuerySet(), []string{"Ladida"}, m2oDistrictName)
		if err := districts.Create(context.Background(), &m2oDistrict{Name: "Goa"}); err != nil {
			t.Fatalf("Create: %v", err)
		}
		// Go: Django's assertSequenceEqual reads the unordered queryset as
		// it is, which AssertQuerySetEqual refuses.
		rows := mustAll(t, districts.QuerySet())
		names := make([]string, len(rows))
		for i, d := range rows {
			names[i] = m2oDistrictName(d)
		}
		djangotest.AssertSequenceEqual(t, names, []string{"Ladida", "Goa"})
	})
}

// Ported from Django: tests/many_to_one/tests.py::ManyToOneTests.test_clear_after_prefetch
func TestManyToOneClearAfterPrefetch(t *testing.T) {
	djangotest.EachDB(t, m2oModels(), func(t *testing.T, db *orm.DB) {
		districts := m2oPrefetchedDistricts(t, db)
		djangotest.AssertQuerySetEqual(t, districts.QuerySet(), []string{"Ladida"}, m2oDistrictName)
		if err := districts.Clear(context.Background()); err != nil {
			t.Fatalf("Clear: %v", err)
		}
		djangotest.AssertQuerySetEqual(t, districts.QuerySet(), []string{}, m2oDistrictName)
	})
}

// Ported from Django: tests/many_to_one/tests.py::ManyToOneTests.test_remove_after_prefetch
func TestManyToOneRemoveAfterPrefetch(t *testing.T) {
	djangotest.EachDB(t, m2oModels(), func(t *testing.T, db *orm.DB) {
		districts := m2oPrefetchedDistricts(t, db)
		d := mustGet(t, orm.Query[m2oDistrict](db), "name", "Ladida")
		djangotest.AssertQuerySetEqual(t, districts.QuerySet(), []string{"Ladida"}, m2oDistrictName)
		if err := districts.Remove(context.Background(), &d); err != nil {
			t.Fatalf("Remove: %v", err)
		}
		djangotest.AssertQuerySetEqual(t, districts.QuerySet(), []string{}, m2oDistrictName)
	})
}

// Ported from Django: tests/many_to_one/tests.py::ManyToOneTests.test_add_after_prefetch
func TestManyToOneAddAfterPrefetch(t *testing.T) {
	djangotest.EachDB(t, m2oModels(), func(t *testing.T, db *orm.DB) {
		d2 := create(t, db, &m2oDistrict{Name: "Ladidu"})
		districts := m2oPrefetchedDistricts(t, db)
		djangotest.AssertEqual(t, mustCount(t, districts.QuerySet()), int64(1))
		if err := districts.Add(context.Background(), d2); err != nil {
			t.Fatalf("Add: %v", err)
		}
		djangotest.AssertEqual(t, mustCount(t, districts.QuerySet()), int64(2))
	})
}

// Ported from Django: tests/many_to_one/tests.py::ManyToOneTests.test_set_after_prefetch
func TestManyToOneSetAfterPrefetch(t *testing.T) {
	djangotest.EachDB(t, m2oModels(), func(t *testing.T, db *orm.DB) {
		d2 := create(t, db, &m2oDistrict{Name: "Ladidu"})
		districts := m2oPrefetchedDistricts(t, db)
		djangotest.AssertEqual(t, mustCount(t, districts.QuerySet()), int64(1))
		if err := districts.Set(context.Background(), []*m2oDistrict{d2}); err != nil {
			t.Fatalf("Set: %v", err)
		}
		djangotest.AssertQuerySetEqual(t, districts.QuerySet(), []string{"Ladidu"}, m2oDistrictName)
	})
}

// Ported from Django: tests/many_to_one/tests.py::ManyToOneTests.test_add_then_remove_after_prefetch
func TestManyToOneAddThenRemoveAfterPrefetch(t *testing.T) {
	djangotest.EachDB(t, m2oModels(), func(t *testing.T, db *orm.DB) {
		ctx := context.Background()
		d2 := create(t, db, &m2oDistrict{Name: "Ladidu"})
		districts := m2oPrefetchedDistricts(t, db)
		djangotest.AssertEqual(t, mustCount(t, districts.QuerySet()), int64(1))
		if err := districts.Add(ctx, d2); err != nil {
			t.Fatalf("Add: %v", err)
		}
		djangotest.AssertEqual(t, mustCount(t, districts.QuerySet()), int64(2))
		if err := districts.Remove(ctx, d2); err != nil {
			t.Fatalf("Remove: %v", err)
		}
		djangotest.AssertEqual(t, mustCount(t, districts.QuerySet()), int64(1))
	})
}

// Ported from Django: tests/many_to_one/tests.py::ManyToOneTests.test_cached_relation_invalidated_on_save
func TestManyToOneCachedRelationInvalidatedOnSave(t *testing.T) {
	djangotest.EachDB(t, m2oModels(), func(t *testing.T, db *orm.DB) {
		ctx := context.Background()
		f := m2oSetUp(t, db)
		r, err := f.a.Reporter.Fetch(ctx, db)
		if err != nil {
			t.Fatalf("Fetch: %v", err)
		}
		djangotest.AssertEqual(t, r.ID, f.r.ID)
		f.a.Reporter.SetKey(f.r2.ID)
		if err := orm.Query[m2oArticle](db).Save(ctx, f.a); err != nil {
			t.Fatalf("Save: %v", err)
		}
		r, err = f.a.Reporter.Fetch(ctx, db)
		if err != nil {
			t.Fatalf("Fetch: %v", err)
		}
		djangotest.AssertEqual(t, r.ID, f.r2.ID)
	})
}

// No Go counterpart: tests/many_to_one/tests.py::ManyToOneTests.test_reverse_assignment_deprecation
//
// Go: a reverse relation is no field of the struct, so nothing can be
// assigned to it.

// No Go counterpart: tests/many_to_one/tests.py::ManyToOneTests.test_deepcopy_and_circular_references
//
// Go: a model is a plain struct without deepcopy.

// No Go counterpart: tests/many_to_one/tests.py::ManyToOneTests.test_manager_class_caching
//
// Go: RelatedSet returns a RelatedManager of the generic type of the child,
// not a class made at run time.

// No Go counterpart: tests/many_to_one/tests.py::ManyToOneTests.test_create_relation_with_gettext_lazy
//
// Go: there are no lazy translation strings; i18n is out of scope.

// No Go counterpart: tests/many_to_one/tests.py::ManyToOneTests.test_fk_instantiation_outside_model
//
// Go: a foreign key is a field of a registered model struct only.

// No Go counterpart: tests/many_to_one/tests.py::ManyToOneTests.test_add_remove_set_by_pk_raises
//
// Go: Add, Remove and Set take pointers to the child model, so a key does
// not compile.

// No Go counterpart: tests/many_to_one/tests.py::ManyToOneTests.test_get_prefetch_querysets_invalid_querysets_length
// No Go counterpart: tests/many_to_one/tests.py::ManyToOneTests.test_get_prefetch_querysets_reverse_invalid_querysets_length
//
// Go: the descriptors of a relation and their get_prefetch_querysets are no
// public API; Prefetch takes one queryset.
