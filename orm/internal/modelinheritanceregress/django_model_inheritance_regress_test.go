package modelinheritanceregress_test

import (
	"context"
	"errors"
	"fmt"
	"net/url"
	"strings"
	"testing"
	"time"

	"github.com/oliverhaas/djangogo/djangotest"
	"github.com/oliverhaas/djangogo/forms"
	"github.com/oliverhaas/djangogo/orm"
)

// mustCreate saves obj through the queryset of its model and returns it.
func mustCreate[T any](t *testing.T, db *orm.DB, obj *T) *T {
	t.Helper()
	if err := orm.Query[T](db).Create(context.Background(), obj); err != nil {
		t.Fatalf("create %T: %v", obj, err)
	}
	return obj
}

// mustSaveRaw writes obj with orm.SaveRaw, Django's save_base(raw=True).
func mustSaveRaw(t *testing.T, db *orm.DB, obj any) {
	t.Helper()
	if err := orm.SaveRaw(context.Background(), db, obj); err != nil {
		t.Fatalf("SaveRaw %T: %v", obj, err)
	}
}

// values returns the rows of qs as a string, for comparison.
func values(t *testing.T, qs *orm.ValuesQuerySet) string {
	t.Helper()
	rows, err := qs.All(context.Background())
	if err != nil {
		t.Fatal(err)
	}
	return fmt.Sprint(rows)
}

// placeIDs returns the primary keys of all places, in their order.
func placeIDs(t *testing.T, db *orm.DB) []int64 {
	t.Helper()
	places, err := orm.Query[Place](db).All(context.Background())
	if err != nil {
		t.Fatal(err)
	}
	ids := make([]int64, len(places))
	for i, p := range places {
		ids[i] = p.ID
	}
	return ids
}

// Ported from Django: tests/model_inheritance_regress/tests.py::ModelInheritanceTest.test_model_inheritance
func TestModelInheritance(t *testing.T) {
	djangotest.EachDB(t, regressModels(), func(t *testing.T, db *orm.DB) {
		// Regression for #7350, #7202. A raw save of a child with the key of
		// an existing parent row writes the table of the child only.

		// Create a child-parent-grandparent chain.
		place1 := &Place{Name: "Guido's House of Pasta", Address: "944 W. Fullerton"}
		mustSaveRaw(t, db, place1)
		restaurant := &Restaurant{Place: *place1, ServesHotDogs: true, ServesPizza: false}
		mustSaveRaw(t, db, restaurant)
		italian := &ItalianRestaurant{Restaurant: *restaurant, ServesGnocchi: true}
		mustSaveRaw(t, db, italian)

		// Create a child-parent chain with an explicit parent link.
		place2 := &Place{Name: "Main St", Address: "111 Main St"}
		mustSaveRaw(t, db, place2)
		park := &ParkingLot{Place: *place2, Capacity: 100}
		mustSaveRaw(t, db, park)

		// No extra parent objects have been created.
		djangotest.AssertEqual(t, placeIDs(t, db), []int64{place1.ID, place2.ID})
		djangotest.AssertEqual(t, values(t, orm.Query[Restaurant](db).Values("name", "serves_hot_dogs")),
			"[map[name:Guido's House of Pasta serves_hot_dogs:true]]")
		djangotest.AssertEqual(t,
			values(t, orm.Query[ItalianRestaurant](db).Values("name", "serves_hot_dogs", "serves_gnocchi")),
			"[map[name:Guido's House of Pasta serves_gnocchi:true serves_hot_dogs:true]]")
		djangotest.AssertEqual(t, values(t, orm.Query[ParkingLot](db).Values("name", "capacity")),
			"[map[capacity:100 name:Main St]]")

		// A raw save also updates objects.
		place1.Name = "Guido's All New House of Pasta"
		mustSaveRaw(t, db, place1)
		restaurant.ServesHotDogs = false
		mustSaveRaw(t, db, restaurant)
		italian.ServesGnocchi = false
		mustSaveRaw(t, db, italian)
		place2.Name = "Derelict lot"
		mustSaveRaw(t, db, place2)
		park.Capacity = 50
		mustSaveRaw(t, db, park)

		// No extra parent objects after an update, either.
		places, err := orm.Query[Place](db).All(context.Background())
		if err != nil {
			t.Fatal(err)
		}
		djangotest.AssertEqual(t, len(places), 2)
		djangotest.AssertEqual(t, places[0].ID, place2.ID)
		djangotest.AssertEqual(t, places[0].Name, "Derelict lot")
		djangotest.AssertEqual(t, places[1].ID, place1.ID)
		djangotest.AssertEqual(t, places[1].Name, "Guido's All New House of Pasta")
		djangotest.AssertEqual(t, values(t, orm.Query[Restaurant](db).Values("name", "serves_hot_dogs")),
			"[map[name:Guido's All New House of Pasta serves_hot_dogs:false]]")
		djangotest.AssertEqual(t,
			values(t, orm.Query[ItalianRestaurant](db).Values("name", "serves_hot_dogs", "serves_gnocchi")),
			"[map[name:Guido's All New House of Pasta serves_gnocchi:false serves_hot_dogs:false]]")
		djangotest.AssertEqual(t, values(t, orm.Query[ParkingLot](db).Values("name", "capacity")),
			"[map[capacity:50 name:Derelict lot]]")

		// A raw save of a child ignores a field of its parent: name is a
		// field of Place, not of ItalianRestaurant.
		italian.Name = "Lorenzo's Pasta Hut"
		mustSaveRaw(t, db, italian)
		djangotest.AssertEqual(t,
			values(t, orm.Query[ItalianRestaurant](db).Values("name", "serves_hot_dogs", "serves_gnocchi")),
			"[map[name:Guido's All New House of Pasta serves_gnocchi:false serves_hot_dogs:false]]")
	})
}

// Ported from Django: tests/model_inheritance_regress/tests.py::ModelInheritanceTest.test_issue_7105
func TestIssue7105(t *testing.T) {
	djangotest.EachDB(t, regressModels(), func(t *testing.T, db *orm.DB) {
		// DateTimes reads a field of the parent as easily as one of the
		// child.
		mustCreate(t, db, &Child{Parent: Parent{Created: time.Date(2008, 6, 26, 17, 0, 0, 0, time.UTC)}, Name: "child"})
		got, err := orm.Query[Child](db).DateTimes(context.Background(), "created", "month", "ASC")
		if err != nil {
			t.Fatal(err)
		}
		djangotest.AssertEqual(t, len(got), 1)
		djangotest.AssertEqual(t, got[0].UTC().Format(time.DateTime), "2008-06-01 00:00:00")
	})
}

// Ported from Django: tests/model_inheritance_regress/tests.py::ModelInheritanceTest.test_issue_7276
func TestIssue7276(t *testing.T) {
	djangotest.EachDB(t, regressModels(), func(t *testing.T, db *orm.DB) {
		ctx := context.Background()
		// Deleting a child deletes the rows of its ancestors and of its
		// descendants.
		place1 := &Place{Name: "Guido's House of Pasta", Address: "944 W. Fullerton"}
		mustSaveRaw(t, db, place1)
		restaurant := &Restaurant{Place: *place1, ServesHotDogs: true, ServesPizza: false}
		mustSaveRaw(t, db, restaurant)
		mustSaveRaw(t, db, &ItalianRestaurant{Restaurant: *restaurant, ServesGnocchi: true})

		italian, err := orm.Query[ItalianRestaurant](db).First(ctx)
		if err != nil {
			t.Fatal(err)
		}
		ident := italian.ID
		place, err := orm.Query[Place](db).Get(ctx, "pk", ident)
		if err != nil {
			t.Fatal(err)
		}
		djangotest.AssertEqual(t, place.ID, place1.ID)
		mustCreate(t, db, &Restaurant{Place: Place{Name: "a", Address: "xx"}, ServesHotDogs: true, ServesPizza: false})

		// This deletes both restaurants, their places and the italian
		// restaurant.
		if _, err := orm.Query[Restaurant](db).Delete(ctx); err != nil {
			t.Fatal(err)
		}
		if _, err := orm.Query[Place](db).Get(ctx, "pk", ident); !errors.Is(err, orm.ErrDoesNotExist) {
			t.Fatalf("Get place: %v, want ErrDoesNotExist", err)
		}
		if _, err := orm.Query[ItalianRestaurant](db).Get(ctx, "pk", ident); !errors.Is(err, orm.ErrDoesNotExist) {
			t.Fatalf("Get italian restaurant: %v, want ErrDoesNotExist", err)
		}
	})
}

// Ported from Django: tests/model_inheritance_regress/tests.py::ModelInheritanceTest.test_issue_6755
func TestIssue6755(t *testing.T) {
	djangotest.EachDB(t, regressModels(), func(t *testing.T, db *orm.DB) {
		ctx := context.Background()
		// The parent link place_ptr of a restaurant is the id of its
		// embedded Place, so r.id and r.place_ptr_id are one value.
		r := &Restaurant{ServesPizza: false, ServesHotDogs: false}
		if err := orm.Query[Restaurant](db).Save(ctx, r); err != nil {
			t.Fatal(err)
		}
		origID := r.ID
		r = &Restaurant{Place: Place{ID: origID}, ServesPizza: true, ServesHotDogs: false}
		if err := orm.Query[Restaurant](db).Save(ctx, r); err != nil {
			t.Fatal(err)
		}
		djangotest.AssertEqual(t, r.ID, origID)
		n, err := orm.Query[Restaurant](db).Count(ctx)
		if err != nil {
			t.Fatal(err)
		}
		djangotest.AssertEqual(t, n, int64(1))
	})
}

// Ported from Django: tests/model_inheritance_regress/tests.py::ModelInheritanceTest.test_issue_11764
func TestIssue11764(t *testing.T) {
	djangotest.EachDB(t, regressModels(), func(t *testing.T, db *orm.DB) {
		// Django's select_related() without names follows every non-null
		// foreign key; SelectRelated names them.
		wholesalers, err := orm.Query[Wholesaler](db).SelectRelated("retailer", "restaurant").All(context.Background())
		if err != nil {
			t.Fatal(err)
		}
		djangotest.AssertEqual(t, len(wholesalers), 0)
	})
}

// Ported from Django: tests/model_inheritance_regress/tests.py::ModelInheritanceTest.test_issue_7853
func TestIssue7853(t *testing.T) {
	djangotest.EachDB(t, regressModels(), func(t *testing.T, db *orm.DB) {
		// A self-referential link of the parent is updated in the table of
		// the parent when the child is deleted.
		obj := mustCreate(t, db, &SelfRefChild{SelfRefParent: SelfRefParent{ParentData: 42}, ChildData: 37})
		if _, err := orm.Query[SelfRefChild](db).Filter("pk", obj.ID).Delete(context.Background()); err != nil {
			t.Fatal(err)
		}
	})
}

// Ported from Django: tests/model_inheritance_regress/tests.py::ModelInheritanceTest.test_get_next_previous_by_date
func TestGetNextPreviousByDate(t *testing.T) {
	djangotest.EachDB(t, regressModels(), func(t *testing.T, db *orm.DB) {
		ctx := context.Background()
		// Regression tests for #8076: GetNextBy and GetPreviousBy work on
		// a date field of the parent.
		c1 := mustCreate(t, db, &ArticleWithAuthor{
			Article: Article{Headline: "ArticleWithAuthor 1", PubDate: time.Date(2005, 8, 1, 3, 0, 0, 0, time.UTC)},
			Author:  "Person 1",
		})
		c2 := mustCreate(t, db, &ArticleWithAuthor{
			Article: Article{Headline: "ArticleWithAuthor 2", PubDate: time.Date(2005, 8, 1, 10, 0, 0, 0, time.UTC)},
			Author:  "Person 2",
		})
		c3 := mustCreate(t, db, &ArticleWithAuthor{
			Article: Article{Headline: "ArticleWithAuthor 3", PubDate: time.Date(2005, 8, 2, 0, 0, 0, 0, time.UTC)},
			Author:  "Person 3",
		})
		id := func(a ArticleWithAuthor, err error) int64 {
			t.Helper()
			if err != nil {
				t.Fatal(err)
			}
			return a.ID
		}
		djangotest.AssertEqual(t, id(orm.GetNextBy(ctx, db, c1, "pub_date")), c2.ID)
		djangotest.AssertEqual(t, id(orm.GetNextBy(ctx, db, c2, "pub_date")), c3.ID)
		if _, err := orm.GetNextBy(ctx, db, c3, "pub_date"); !errors.Is(err, orm.ErrDoesNotExist) {
			t.Fatalf("GetNextBy of the last child: got %v, want ErrDoesNotExist", err)
		}
		djangotest.AssertEqual(t, id(orm.GetPreviousBy(ctx, db, c3, "pub_date")), c2.ID)
		djangotest.AssertEqual(t, id(orm.GetPreviousBy(ctx, db, c2, "pub_date")), c1.ID)
		if _, err := orm.GetPreviousBy(ctx, db, c1, "pub_date"); !errors.Is(err, orm.ErrDoesNotExist) {
			t.Fatalf("GetPreviousBy of the first child: got %v, want ErrDoesNotExist", err)
		}
	})
}

// Ported from Django: tests/model_inheritance_regress/tests.py::ModelInheritanceTest.test_inherited_fields
func TestInheritedFields(t *testing.T) {
	djangotest.EachDB(t, regressModels(), func(t *testing.T, db *orm.DB) {
		ctx := context.Background()
		// Regression test for #8825 and #9390: the inherited many-to-many
		// field is a field of the child.
		children, err := orm.Query[M2MChild](db).Filter("articles__isnull", false).All(ctx)
		if err != nil {
			t.Fatal(err)
		}
		djangotest.AssertEqual(t, len(children), 0)

		// The ordering names no column twice.
		qc := djangotest.CaptureQueries(db)
		if _, err := orm.Query[ArticleWithAuthor](db).OrderBy("pub_date", "pk").All(ctx); err != nil {
			t.Fatal(err)
		}
		sql := qc.Queries()[0].SQL
		fragment := sql[strings.Index(sql, "ORDER BY"):]
		djangotest.AssertEqual(t, strings.Count(fragment, "pub_date"), 1)
	})
}

// Ported from Django: tests/model_inheritance_regress/tests.py::ModelInheritanceTest.test_queryset_update_on_parent_model
func TestQuerysetUpdateOnParentModel(t *testing.T) {
	djangotest.EachDB(t, regressModels(), func(t *testing.T, db *orm.DB) {
		ctx := context.Background()
		// Regression test for #10362: Update changes a field of an ancestor
		// only.
		article := mustCreate(t, db, &ArticleWithAuthor{Author: "fred", Article: Article{
			Headline: "Hey there!", PubDate: time.Date(2009, 3, 1, 8, 0, 0, 0, time.UTC),
		}})
		n, err := orm.Query[ArticleWithAuthor](db).Filter("author", "fred").Update(ctx, "headline", "Oh, no!")
		if err != nil {
			t.Fatal(err)
		}
		djangotest.AssertEqual(t, n, int64(1))
		n, err = orm.Query[ArticleWithAuthor](db).Filter("pk", article.ID).Update(ctx, "headline", "Oh, no!")
		if err != nil {
			t.Fatal(err)
		}
		djangotest.AssertEqual(t, n, int64(1))

		derived := mustCreate(t, db, &DerivedM{CustomPK: 44, BaseM: BaseM{BaseName: "b1"}, DerivedName: "d1"})
		djangotest.AssertEqual(t, derived.CustomPK, int64(44))
		djangotest.AssertEqual(t, derived.BaseName, "b1")
		djangotest.AssertEqual(t, derived.DerivedName, "d1")
		all, err := orm.Query[DerivedM](db).All(ctx)
		if err != nil {
			t.Fatal(err)
		}
		djangotest.AssertEqual(t, all, []DerivedM{*derived})
	})
}

// Ported from Django: tests/model_inheritance_regress/tests.py::ModelInheritanceTest.test_use_explicit_o2o_to_parent_as_pk
func TestUseExplicitO2OToParentAsPK(t *testing.T) {
	reg := djangotest.NewRegistry(t, regressModels()...)
	m, ok := reg.ModelOf(&ParkingLot3{})
	if !ok {
		t.Fatal("ParkingLot3 is not registered")
	}
	// The connector from child to parent need not be the pk on the child.
	djangotest.AssertEqual(t, m.PrimaryKey().Attr, "primary_key")
	// The child to parent link.
	djangotest.AssertEqual(t, m.ParentLink().Attr, "parent")
}

// Ported from Django: tests/model_inheritance_regress/tests.py::ModelInheritanceTest.test_use_explicit_o2o_to_parent_from_abstract_model
func TestUseExplicitO2OToParentFromAbstractModel(t *testing.T) {
	djangotest.EachDB(t, regressModels(), func(t *testing.T, db *orm.DB) {
		m, ok := db.Registry().ModelOf(&ParkingLot4A{})
		if !ok {
			t.Fatal("ParkingLot4A is not registered")
		}
		djangotest.AssertEqual(t, m.PrimaryKey().Attr, "parent")
		mustCreate(t, db, &ParkingLot4A{ParkingLot4{Place{Name: "Parking4A", Address: "21 Jump Street"}}})

		m, ok = db.Registry().ModelOf(&ParkingLot4B{})
		if !ok {
			t.Fatal("ParkingLot4B is not registered")
		}
		djangotest.AssertEqual(t, m.PrimaryKey().Attr, "parent")
		mustCreate(t, db, &ParkingLot4A{ParkingLot4{Place{Name: "Parking4B", Address: "21 Jump Street"}}})
	})
}

// Ported from Django: tests/model_inheritance_regress/tests.py::ModelInheritanceTest.test_all_fields_from_abstract_base_class
func TestAllFieldsFromAbstractBaseClass(t *testing.T) {
	djangotest.EachDB(t, regressModels(), func(t *testing.T, db *orm.DB) {
		// Regression test for #7588: the child of an abstract base gets all
		// of its fields, those it inherits from a concrete model included.
		mustCreate(t, db, &QualityControl{Assignee: "adrian", Evaluation: Evaluation{
			Article: Article{Headline: "Problems in Django", PubDate: time.Now()}, Quality: 10,
		}})
	})
}

// partyIDs returns the primary keys of the parties of p, read through the
// reverse many-to-many relation name.
func partyIDs[T any](t *testing.T, db *orm.DB, p *Person, name string, id func(T) int64) []int64 {
	t.Helper()
	parties, err := orm.Many[T](db, p, name).All(context.Background())
	if err != nil {
		t.Fatal(err)
	}
	ids := make([]int64, len(parties))
	for i, party := range parties {
		ids[i] = id(party)
	}
	return ids
}

// Ported from Django: tests/model_inheritance_regress/tests.py::ModelInheritanceTest.test_abstract_base_class_m2m_relation_inheritance
func TestAbstractBaseClassM2MRelationInheritance(t *testing.T) {
	djangotest.EachDB(t, regressModels(), func(t *testing.T, db *orm.DB) {
		ctx := context.Background()
		// A many-to-many relation of an abstract base is inherited by its
		// children and gets a table of its own for each.
		p1 := mustCreate(t, db, &Person{Name: "Alice"})
		p2 := mustCreate(t, db, &Person{Name: "Bob"})
		p3 := mustCreate(t, db, &Person{Name: "Carol"})
		p4 := mustCreate(t, db, &Person{Name: "Dave"})

		birthday := mustCreate(t, db, &BirthdayParty{AbstractEvent: AbstractEvent{Name: "Birthday party for Alice"}})
		if err := orm.Many[Person](db, birthday, "attendees").Set(ctx, []*Person{p1, p3}); err != nil {
			t.Fatal(err)
		}
		bachelor := mustCreate(t, db, &BachelorParty{AbstractEvent: AbstractEvent{Name: "Bachelor party for Bob"}})
		if err := orm.Many[Person](db, bachelor, "attendees").Set(ctx, []*Person{p2, p4}); err != nil {
			t.Fatal(err)
		}

		birthdayID := func(b BirthdayParty) int64 { return b.ID }
		bachelorID := func(b BachelorParty) int64 { return b.ID }
		djangotest.AssertEqual(t, partyIDs(t, db, p1, "birthdayparty_set", birthdayID), []int64{birthday.ID})
		djangotest.AssertEqual(t, partyIDs(t, db, p1, "bachelorparty_set", bachelorID), []int64{})
		djangotest.AssertEqual(t, partyIDs(t, db, p2, "bachelorparty_set", bachelorID), []int64{bachelor.ID})

		// A child of a child of an abstract model gets no accessor of its
		// own...
		if _, err := orm.Many[MessyBachelorParty](db, p2, "messybachelorparty_set").All(ctx); err == nil {
			t.Fatal("messybachelorparty_set: no error, want an unknown relation")
		}

		// ... but it inherits the many-to-many relation of its parent.
		messy := mustCreate(t, db, &MessyBachelorParty{BachelorParty: BachelorParty{
			AbstractEvent: AbstractEvent{Name: "Bachelor party for Dave"},
		}})
		if err := orm.Many[Person](db, messy, "attendees").Set(ctx, []*Person{p4}); err != nil {
			t.Fatal(err)
		}
		djangotest.AssertEqual(t, partyIDs(t, db, p4, "bachelorparty_set", bachelorID),
			[]int64{bachelor.ID, messy.ID})
	})
}

// Ported from Django: tests/model_inheritance_regress/tests.py::ModelInheritanceTest.test_abstract_verbose_name_plural_inheritance
func TestAbstractVerboseNamePluralInheritance(t *testing.T) {
	djangotest.EachDB(t, regressModels(), func(t *testing.T, db *orm.DB) {
		// Regression test for #11369: the plural verbose name of an abstract
		// base is inherited through an abstract model between them.
		m, ok := db.Registry().ModelOf(&InternalCertificationAudit{})
		if !ok {
			t.Fatal("InternalCertificationAudit is not registered")
		}
		djangotest.AssertEqual(t, m.VerboseNamePlural(), "Audits")
	})
}

// Ported from Django: tests/model_inheritance_regress/tests.py::ModelInheritanceTest.test_inherited_nullable_exclude
func TestInheritedNullableExclude(t *testing.T) {
	djangotest.EachDB(t, regressModels(), func(t *testing.T, db *orm.DB) {
		obj := mustCreate(t, db, &SelfRefChild{SelfRefParent: SelfRefParent{ParentData: 42}, ChildData: 37})
		djangotest.AssertQuerySetEqual(t, orm.Query[SelfRefParent](db).Exclude("self_data", 72),
			[]int64{obj.ID}, func(p SelfRefParent) int64 { return p.ID })
		djangotest.AssertQuerySetEqual(t, orm.Query[SelfRefChild](db).Exclude("self_data", 72),
			[]int64{obj.ID}, func(c SelfRefChild) int64 { return c.ID })
	})
}

// Ported from Django: tests/model_inheritance_regress/tests.py::ModelInheritanceTest.test_concrete_abstract_concrete_pk
func TestConcreteAbstractConcretePK(t *testing.T) {
	djangotest.EachDB(t, regressModels(), func(t *testing.T, db *orm.DB) {
		// Regression test for #13987: the primary key of each model of two
		// concrete, abstract, concrete chains is its own parent link.
		for _, obj := range []any{&BusStation{}, &TrainStation{}} {
			m, ok := db.Registry().ModelOf(obj)
			if !ok {
				t.Fatalf("%T is not registered", obj)
			}
			pks := 0
			for _, f := range m.LocalFields() {
				if f.PrimaryKey {
					pks++
				}
			}
			djangotest.AssertEqual(t, pks, 1)
			if m.PrimaryKey() != m.ParentLink() || m.PrimaryKey().InheritedFrom() != nil {
				t.Fatalf("%s: primary key %s, want its own parent link", m.Name(), m.PrimaryKey().Attr)
			}
		}
	})
}

// Ported from Django: tests/model_inheritance_regress/tests.py::ModelInheritanceTest.test_inherited_unique_field_with_form
func TestInheritedUniqueFieldWithForm(t *testing.T) {
	djangotest.EachDB(t, regressModels(), func(t *testing.T, db *orm.DB) {
		// A child with a primary key other than the one of its parent passes
		// the unique checks of a model form (#17615).
		mustCreate(t, db, &User{Username: "user_only"})
		p := mustCreate(t, db, &Profile{User: User{Username: "user_with_profile"}})
		form := forms.NewModelForm[Profile](db, forms.WithFields(forms.AllFields)).WithInstance(p).
			Bind(url.Values{"username": {"user_with_profile"}, "extra": {"hello"}})
		if !form.IsValid() {
			t.Fatalf("form is invalid: %v", form.Errors().Messages())
		}
	})
}

// joins returns the number of joins of the first query that fn runs.
func joins(t *testing.T, db *orm.DB, fn func() error) int {
	t.Helper()
	qc := djangotest.CaptureQueries(db)
	if err := fn(); err != nil {
		t.Fatal(err)
	}
	return strings.Count(qc.Queries()[0].SQL, "JOIN")
}

// Ported from Django: tests/model_inheritance_regress/tests.py::ModelInheritanceTest.test_inheritance_joins
func TestInheritanceJoins(t *testing.T) {
	djangotest.EachDB(t, regressModels(), func(t *testing.T, db *orm.DB) {
		ctx := context.Background()
		// Regression test for #17502: a filter through two levels of
		// inheritance adds no join.
		djangotest.AssertEqual(t, joins(t, db, func() error {
			_, err := orm.Query[ItalianRestaurant](db).All(ctx)
			return err
		}), 2)
		djangotest.AssertEqual(t, joins(t, db, func() error {
			_, err := orm.Query[ItalianRestaurant](db).Filter("name", "foo").All(ctx)
			return err
		}), 2)
	})
}

// Ported from Django: tests/model_inheritance_regress/tests.py::ModelInheritanceTest.test_inheritance_values_joins
func TestInheritanceValuesJoins(t *testing.T) {
	djangotest.EachDB(t, regressModels(), func(t *testing.T, db *orm.DB) {
		// The middle join could be skipped, as nothing of the middle model
		// is read and the top table has a direct pointer to the bottom one.
		// Django marks the test expectedFailure for its want of 1 join; the
		// ORM joins the middle table too, as Django does.
		djangotest.AssertEqual(t, joins(t, db, func() error {
			_, err := orm.Query[ItalianRestaurant](db).ValuesList("serves_gnocchi").Filter("name", "foo").All(context.Background())
			return err
		}), 2)
	})
}

// Ported from Django: tests/model_inheritance_regress/tests.py::ModelInheritanceTest.test_issue_21554
func TestIssue21554(t *testing.T) {
	djangotest.EachDB(t, regressModels(), func(t *testing.T, db *orm.DB) {
		senator := mustCreate(t, db, &Senator{Congressman{
			Person:     Person{Name: "John Doe"},
			Politician: Politician{Title: "X"},
			State:      "Y",
		}})
		got, err := orm.Query[Senator](db).Get(context.Background(), "pk", senator.ID)
		if err != nil {
			t.Fatal(err)
		}
		djangotest.AssertEqual(t, got.Name, "John Doe")
		djangotest.AssertEqual(t, got.Title, "X")
		djangotest.AssertEqual(t, got.State, "Y")
	})
}

// Ported from Django: tests/model_inheritance_regress/tests.py::ModelInheritanceTest.test_inheritance_resolve_columns
func TestInheritanceResolveColumns(t *testing.T) {
	djangotest.EachDB(t, regressModels(), func(t *testing.T, db *orm.DB) {
		ctx := context.Background()
		mustCreate(t, db, &Restaurant{Place: Place{Name: "Bobs Cafe", Address: "Somewhere"}, ServesPizza: true, ServesHotDogs: true})
		p, err := orm.Query[Place](db).SelectRelated("restaurant").First(ctx)
		if err != nil {
			t.Fatal(err)
		}
		var r *Restaurant
		djangotest.AssertNumQueries(t, db, 0, func() {
			r, err = orm.RelatedOne[Restaurant](ctx, db, &p, "restaurant")
		})
		if err != nil {
			t.Fatal(err)
		}
		djangotest.AssertEqual(t, r.ServesPizza, true)
	})
}

// Ported from Django: tests/model_inheritance_regress/tests.py::ModelInheritanceTest.test_inheritance_select_related
func TestInheritanceSelectRelated(t *testing.T) {
	djangotest.EachDB(t, regressModels(), func(t *testing.T, db *orm.DB) {
		ctx := context.Background()
		// Regression test for #7246.
		r1 := mustCreate(t, db, &Restaurant{Place: Place{Name: "Nobu"}, ServesHotDogs: true, ServesPizza: false})
		r2 := mustCreate(t, db, &Restaurant{Place: Place{Name: "Craft"}, ServesHotDogs: false, ServesPizza: true})
		john := &Supplier{Name: "John"}
		john.Restaurant.SetPK(r1.ID)
		mustCreate(t, db, john)
		jane := &Supplier{Name: "Jane"}
		jane.Restaurant.SetPK(r2.ID)
		mustCreate(t, db, jane)

		// Django's select_related() without names follows every non-null
		// foreign key; SelectRelated names them.
		djangotest.AssertQuerySetEqual(t, orm.Query[Supplier](db).OrderBy("name").SelectRelated("restaurant"),
			[]string{"Jane", "John"}, func(s Supplier) string { return s.Name })

		first, err := orm.Query[Supplier](db).OrderBy("name").SelectRelated("restaurant").First(ctx)
		if err != nil {
			t.Fatal(err)
		}
		restaurant, ok := first.Restaurant.Object()
		if !ok {
			t.Fatal("the restaurant of the supplier is not loaded")
		}
		djangotest.AssertEqual(t, restaurant.Name, "Craft")
	})
}

// Ported from Django: tests/model_inheritance_regress/tests.py::ModelInheritanceTest.test_filter_with_parent_fk
func TestFilterWithParentFK(t *testing.T) {
	djangotest.EachDB(t, regressModels(), func(t *testing.T, db *orm.DB) {
		r := mustCreate(t, db, &Restaurant{})
		s := &Supplier{}
		s.Restaurant.SetPK(r.ID)
		mustCreate(t, db, s)
		// The mismatch between Restaurant and Place is intentional (#28175).
		djangotest.AssertQuerySetEqual(t, orm.Query[Supplier](db).Filter("restaurant__in", orm.Query[Place](db)),
			[]int64{s.ID}, func(s Supplier) int64 { return s.ID })
	})
}

// Ported from Django: tests/model_inheritance_regress/tests.py::ModelInheritanceTest.test_ptr_accessor_assigns_state
//
// Go: place_ptr is the embedded Place, which holds the state of the child.
func TestPtrAccessorAssignsState(t *testing.T) {
	djangotest.EachDB(t, regressModels(), func(t *testing.T, db *orm.DB) {
		r := mustCreate(t, db, &Restaurant{})
		state, ok := orm.State(&r.Place)
		if !ok {
			t.Fatal("Place records no state")
		}
		djangotest.AssertEqual(t, state.Adding, false)
		djangotest.AssertEqual(t, state.DB, orm.DefaultAlias)
	})
}

// Ported from Django: tests/model_inheritance_regress/tests.py::ModelInheritanceTest.test_related_filtering_query_efficiency_ticket_15844
func TestRelatedFilteringQueryEfficiencyTicket15844(t *testing.T) {
	djangotest.EachDB(t, regressModels(), func(t *testing.T, db *orm.DB) {
		r := mustCreate(t, db, &Restaurant{
			Place:         Place{Name: "Guido's House of Pasta", Address: "944 W. Fullerton"},
			ServesHotDogs: true, ServesPizza: false,
		})
		s := &Supplier{}
		s.Restaurant.SetPK(r.ID)
		mustCreate(t, db, s)
		id := func(s Supplier) int64 { return s.ID }
		djangotest.AssertNumQueries(t, db, 1, func() {
			djangotest.AssertQuerySetEqual(t, orm.Query[Supplier](db).Filter("restaurant", r), []int64{s.ID}, id)
		})
		djangotest.AssertNumQueries(t, db, 1, func() {
			djangotest.AssertQuerySetEqual(t, orm.Related[Supplier](db, r, "supplier_set"), []int64{s.ID}, id)
		})
	})
}

// No Go counterpart: tests/model_inheritance_regress/tests.py::ModelInheritanceTest.test_queries_on_parent_access
// counts the queries of the parent descriptors restaurant_ptr and
// place_ptr. The parent of a Go child is its embedded struct, which a read
// loads with the child, deferred fields included as zero values.

// No Go counterpart: tests/model_inheritance_regress/tests.py::ModelInheritanceTest.test_id_field_update_on_ancestor_change
// assigns another parent to place_ptr and reads the id that follows it. The
// primary key of a Go child is the id of its embedded parent struct, so the
// two cannot differ.

// Ported from Django: tests/model_inheritance_regress/tests.py::ModelInheritanceTest.test_create_new_instance_with_pk_equals_none
func TestCreateNewInstanceWithPKEqualsNone(t *testing.T) {
	djangotest.EachDB(t, regressModels(), func(t *testing.T, db *orm.DB) {
		ctx := context.Background()
		// The ID of a profile is the one of its embedded User, the parent
		// link user_ptr; ProfileID is its primary key.
		p1 := mustCreate(t, db, &Profile{User: User{Username: "john"}})
		user, err := orm.Query[User](db).Get(ctx, "pk", p1.ID)
		if err != nil {
			t.Fatal(err)
		}
		p2, err := orm.RelatedOne[Profile](ctx, db, &user, "profile")
		if err != nil {
			t.Fatal(err)
		}
		// Create a new profile by clearing the primary key and the parent
		// link.
		p2.ProfileID = 0
		p2.ID = 0
		p2.Username = "bill"
		if err := orm.Query[Profile](db).Save(ctx, p2); err != nil {
			t.Fatal(err)
		}
		n, err := orm.Query[Profile](db).Count(ctx)
		if err != nil {
			t.Fatal(err)
		}
		djangotest.AssertEqual(t, n, int64(2))
		user, err = orm.Query[User](db).Get(ctx, "pk", p1.ID)
		if err != nil {
			t.Fatal(err)
		}
		djangotest.AssertEqual(t, user.Username, "john")
	})
}

// Ported from Django: tests/model_inheritance_regress/tests.py::ModelInheritanceTest.test_create_new_instance_with_pk_equals_none_multi_inheritance
func TestCreateNewInstanceWithPKEqualsNoneMultiInheritance(t *testing.T) {
	djangotest.EachDB(t, regressModels(), func(t *testing.T, db *orm.DB) {
		ctx := context.Background()
		c1 := mustCreate(t, db, &Congressman{
			Person:     Person{Name: "John"},
			Politician: Politician{Title: "senator 1"},
			State:      "PA",
		})
		person, err := orm.Query[Person](db).Get(ctx, "pk", c1.ID)
		if err != nil {
			t.Fatal(err)
		}
		c2, err := orm.RelatedOne[Congressman](ctx, db, &person, "congressman")
		if err != nil {
			t.Fatal(err)
		}
		// Create a new congressman by clearing the primary key and the
		// parent links. Go: the primary key and the link to Person are the
		// field ID, the link to Politician is PoliticianID.
		c2.ID = 0
		c2.PoliticianID = 0
		c2.Name = "Bill"
		c2.Title = "senator 2"
		if err := orm.Query[Congressman](db).Save(ctx, c2); err != nil {
			t.Fatal(err)
		}
		n, err := orm.Query[Congressman](db).Count(ctx)
		if err != nil {
			t.Fatal(err)
		}
		djangotest.AssertEqual(t, n, int64(2))
		person, err = orm.Query[Person](db).Get(ctx, "pk", c1.ID)
		if err != nil {
			t.Fatal(err)
		}
		djangotest.AssertEqual(t, person.Name, "John")
		politician, err := orm.Query[Politician](db).Get(ctx, "pk", c1.PoliticianID)
		if err != nil {
			t.Fatal(err)
		}
		djangotest.AssertEqual(t, politician.Title, "senator 1")
	})
}

// Ported from Django: tests/model_inheritance_regress/tests.py::ModelInheritanceTest.test_mti_update_parent_through_child
func TestMTIUpdateParentThroughChild(t *testing.T) {
	djangotest.EachDB(t, regressModels(), func(t *testing.T, db *orm.DB) {
		ctx := context.Background()
		mustCreate(t, db, &Politician{})
		mustCreate(t, db, &Congressman{})
		if _, err := orm.Query[Congressman](db).Update(ctx, "title", "senator 1"); err != nil {
			t.Fatal(err)
		}
		got, err := orm.Query[Congressman](db).Get(ctx)
		if err != nil {
			t.Fatal(err)
		}
		djangotest.AssertEqual(t, got.Title, "senator 1")
	})
}

// Ported from Django: tests/model_inheritance_regress/tests.py::ModelInheritanceTest.test_mti_update_grand_parent_through_child
func TestMTIUpdateGrandParentThroughChild(t *testing.T) {
	djangotest.EachDB(t, regressModels(), func(t *testing.T, db *orm.DB) {
		ctx := context.Background()
		mustCreate(t, db, &Politician{})
		mustCreate(t, db, &Senator{})
		if _, err := orm.Query[Senator](db).Update(ctx, "title", "senator 1"); err != nil {
			t.Fatal(err)
		}
		got, err := orm.Query[Senator](db).Get(ctx)
		if err != nil {
			t.Fatal(err)
		}
		djangotest.AssertEqual(t, got.Title, "senator 1")
	})
}
