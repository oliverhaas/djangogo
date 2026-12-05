package modelinheritance_test

import (
	"context"
	"errors"
	"fmt"
	"strings"
	"testing"

	"github.com/oliverhaas/djangogo/djangotest"
	"github.com/oliverhaas/djangogo/orm"
)

// modelOf returns the registered model of obj.
func modelOf(t *testing.T, db *orm.DB, obj any) *orm.Model {
	t.Helper()
	m, ok := db.Registry().ModelOf(obj)
	if !ok {
		t.Fatalf("%T is not registered", obj)
	}
	return m
}

// fieldNames returns the attribute names of the fields of m, Django's
// [f.name for f in Model._meta.fields].
func fieldNames(m *orm.Model) []string {
	out := make([]string, 0, len(m.Fields()))
	for _, f := range m.Fields() {
		out = append(out, f.Attr)
	}
	return out
}

// Ported from Django: tests/model_inheritance/tests.py::ModelInheritanceTests.test_reverse_relation_for_different_hierarchy_tree
func TestReverseRelationForDifferentHierarchyTree(t *testing.T) {
	djangotest.EachDB(t, inheritanceModels(), func(t *testing.T, db *orm.DB) {
		ctx := context.Background()
		// A Place has the reverse relation supplier of its child Supplier,
		// but a Restaurant, another child of Place, has not.
		places, err := orm.Query[Place](db).Filter("supplier__name", "foo").All(ctx)
		if err != nil {
			t.Fatal(err)
		}
		djangotest.AssertEqual(t, len(places), 0)
		const msg = "cannot resolve keyword 'supplier' into field. Choices are: " +
			"address, chef, chef_id, id, italianrestaurant, lot, name, " +
			"place_ptr, place_ptr_id, provider, rating, serves_hot_dogs, serves_pizza"
		_, err = orm.Query[Restaurant](db).Filter("supplier__name", "foo").All(ctx)
		if err == nil || !strings.Contains(err.Error(), msg) {
			t.Fatalf("filter on supplier: %v, want an error containing %q", err, msg)
		}
	})
}

// Ported from Django: tests/model_inheritance/tests.py::ModelInheritanceTests.test_meta_fields_and_ordering
func TestMetaFieldsAndOrdering(t *testing.T) {
	db := djangotest.NewDB(t, inheritanceModels()...)
	restaurant := modelOf(t, db, &Restaurant{})
	djangotest.AssertEqual(t, fmt.Sprint(fieldNames(restaurant)),
		"[id name address place_ptr rating serves_hot_dogs serves_pizza chef]")
	djangotest.AssertEqual(t, fmt.Sprint(fieldNames(modelOf(t, db, &ItalianRestaurant{}))),
		"[id name address place_ptr rating serves_hot_dogs serves_pizza chef restaurant_ptr serves_gnocchi]")
	djangotest.AssertEqual(t, fmt.Sprint(restaurant.Ordering()), "[-rating]")
}

// Ported from Django: tests/model_inheritance/tests.py::ModelInheritanceTests.test_custompk_m2m
func TestCustomPKM2M(t *testing.T) {
	djangotest.EachDB(t, inheritanceModels(), func(t *testing.T, db *orm.DB) {
		ctx := context.Background()
		b := mustCreate(t, db, &Base{})
		title := mustCreate(t, db, &Title{Title: "foof"})
		if err := orm.Many[Title](db, b, "titles").Add(ctx, title); err != nil {
			t.Fatal(err)
		}
		s := mustCreate(t, db, &SubBase{SubID: b.ID})
		b2, err := orm.Query[Base](db).Get(ctx, "pk", s.ID)
		if err != nil {
			t.Fatal(err)
		}
		if b2.ID == s.SubID {
			t.Fatalf("the pk of the Base %d equals the pk of the SubBase", b2.ID)
		}
		// The titles of s are the ones of its own Base row, not of the Base
		// whose id equals the pk of s.
		titles, err := orm.Many[Title](db, s, "titles").All(ctx)
		if err != nil {
			t.Fatal(err)
		}
		djangotest.AssertEqual(t, len(titles), 0)
	})
}

// Ported from Django: tests/model_inheritance/tests.py::ModelInheritanceTests.test_create_diamond_mti_default_pk
func TestCreateDiamondMTIDefaultPK(t *testing.T) {
	djangotest.EachDB(t, inheritanceModels(), func(t *testing.T, db *orm.DB) {
		ctx := context.Background()
		var commonChild *CommonChild
		// 1 INSERT for each base.
		djangotest.AssertNumQueries(t, db, 4, func() {
			commonChild = mustCreate(t, db, &CommonChild{})
		})
		// 3 SELECTs for the parents, 1 UPDATE for the child.
		djangotest.AssertNumQueries(t, db, 4, func() {
			if err := orm.Query[CommonChild](db).Save(ctx, commonChild); err != nil {
				t.Fatal(err)
			}
		})
	})
}

// Ported from Django: tests/model_inheritance/tests.py::ModelInheritanceTests.test_create_diamond_mti_common_parent
func TestCreateDiamondMTICommonParent(t *testing.T) {
	djangotest.EachDB(t, inheritanceModels(), func(t *testing.T, db *orm.DB) {
		ctx := context.Background()
		var child *ItalianRestaurantCommonParent
		djangotest.AssertNumQueries(t, db, 4, func() {
			child = mustCreate(t, db, &ItalianRestaurantCommonParent{
				Place: Place{Name: "Ristorante Miron", Address: "1234 W. Ash"},
			})
		})
		// Go: the struct holds Place twice, once in ItalianRestaurant and
		// once for place_ptr_two. The parent links are the primary keys of
		// the embedded structs, so the test compares the keys and reads the
		// parents back.
		djangotest.AssertEqual(t, child.ItalianRestaurant.Restaurant.Place.ID, child.Place.ID)
		restaurant, err := orm.Query[Restaurant](db).Get(ctx, "pk", child.ItalianRestaurant.Restaurant.Place.ID)
		if err != nil {
			t.Fatal(err)
		}
		djangotest.AssertEqual(t, restaurant.ID, child.Place.ID)
		djangotest.AssertEqual(t, child.Name, "Ristorante Miron")
		djangotest.AssertEqual(t, child.Address, "1234 W. Ash")
		// Go: the common parent Place has one row.
		places, err := orm.Query[Place](db).Count(ctx)
		if err != nil {
			t.Fatal(err)
		}
		djangotest.AssertEqual(t, places, int64(1))
	})
}

// Ported from Django: tests/model_inheritance/tests.py::ModelInheritanceTests.test_update_parent_filtering
func TestUpdateParentFiltering(t *testing.T) {
	djangotest.EachDB(t, inheritanceModels(), func(t *testing.T, db *orm.DB) {
		ctx := context.Background()
		supplier := mustCreate(t, db, &Supplier{Place: Place{Name: "Central market", Address: "610 some street"}})
		capture := djangotest.CaptureQueries(db)
		if _, err := orm.Query[Place](db).Filter("pk", supplier.ID).Update(ctx, "name", supplier.Name); err != nil {
			t.Fatal(err)
		}
		capture.Stop()
		want := capture.Queries()[0].SQL
		// Saving a field of the parent issues the same UPDATE, without a
		// subquery.
		capture = djangotest.CaptureQueries(db)
		if err := orm.Query[Supplier](db).Save(ctx, supplier, orm.UpdateFields("name")); err != nil {
			t.Fatal(err)
		}
		capture.Stop()
		for _, q := range capture.Queries() {
			if strings.Contains(q.SQL, "UPDATE") {
				djangotest.AssertEqual(t, q.SQL, want)
			}
		}
	})
}

// Ported from Django: tests/model_inheritance/tests.py::ModelInheritanceTests.test_create_child_no_update
func TestCreateChildNoUpdate(t *testing.T) {
	djangotest.EachDB(t, inheritanceModels(), func(t *testing.T, db *orm.DB) {
		ctx := context.Background()
		tests := []func() error{
			func() error {
				return orm.Query[GrandChild](db).Create(ctx, &GrandChild{Child: Child{Parent: Parent{GrandParent: GrandParent{
					Email: "grand_parent@example.com", FirstName: "grand", LastName: "parent",
				}}}})
			},
			func() error { return orm.Query[GrandChild](db).Save(ctx, &GrandChild{}) },
		}
		for i, test := range tests {
			capture := djangotest.CaptureQueries(db)
			if err := test(); err != nil {
				t.Fatalf("test %d: %v", i, err)
			}
			capture.Stop()
			if capture.Len() != 4 {
				t.Fatalf("test %d: %d queries, want 4: %v", i, capture.Len(), capture.Queries())
			}
			for _, q := range capture.Queries() {
				if !strings.Contains(q.SQL, "INSERT INTO") {
					t.Errorf("test %d: %s is no INSERT", i, q.SQL)
				}
			}
		}
	})
}

// Ported from Django: tests/model_inheritance/tests.py::ModelInheritanceTests.test_create_copy_with_inherited_m2m
func TestCreateCopyWithInheritedM2M(t *testing.T) {
	djangotest.EachDB(t, inheritanceModels(), func(t *testing.T, db *orm.DB) {
		ctx := context.Background()
		restaurant := mustCreate(t, db, &Restaurant{})
		supplier := mustCreate(t, db, &CustomSupplier{Supplier: Supplier{Place: Place{
			Name: "Central market", Address: "944 W. Fullerton",
		}}})
		if err := orm.Many[Restaurant](db, supplier, "customers").Set(ctx, []*Restaurant{restaurant}); err != nil {
			t.Fatal(err)
		}
		old, err := orm.Many[Restaurant](db, supplier, "customers").All(ctx)
		if err != nil {
			t.Fatal(err)
		}
		supplier.ID = 0
		if err := orm.Query[CustomSupplier](db).Save(ctx, supplier); err != nil {
			t.Fatal(err)
		}
		oldPtrs := make([]*Restaurant, len(old))
		for i := range old {
			oldPtrs[i] = &old[i]
		}
		if err := orm.Many[Restaurant](db, supplier, "customers").Set(ctx, oldPtrs); err != nil {
			t.Fatal(err)
		}
		copied, err := orm.Query[Supplier](db).Get(ctx, "pk", supplier.ID)
		if err != nil {
			t.Fatal(err)
		}
		customers, err := orm.Many[Restaurant](db, &copied, "customers").All(ctx)
		if err != nil {
			t.Fatal(err)
		}
		djangotest.AssertEqual(t, len(customers), 1)
		djangotest.AssertEqual(t, customers[0].ID, restaurant.ID)
	})
}

// No Go counterpart: tests/model_inheritance/tests.py::ModelInheritanceTests.test_eq
// compares a Place and a Restaurant with ==, which Go does not allow for
// values of two struct types.

// No Go counterpart: tests/model_inheritance/tests.py::ModelInheritanceTests.test_mixin_init,
// tests/model_inheritance/tests.py::ModelInheritanceTests.test_init_subclass, tests/model_inheritance/tests.py::ModelInheritanceTests.test_set_name, tests/model_inheritance/tests.py::ModelInheritanceTests.test_queryset_class_getitem and the
// test_shadow_parent_* tests test Python class creation.

// plA is the model A of test_abstract_parent_link.
type plA struct{ ID int64 }

// plB is the abstract model B of test_abstract_parent_link. It declares the
// parent link a to plA.
type plB struct {
	plA `orm:"parent_link=a"`
}

// Meta makes plB abstract.
func (plB) Meta() orm.Meta { return orm.Meta{Abstract: true} }

// plC is the model C of test_abstract_parent_link.
type plC struct{ plB }

// Ported from Django: tests/model_inheritance/tests.py::ModelInheritanceTests.test_abstract_parent_link
func TestAbstractParentLink(t *testing.T) {
	c := inheritanceModel(t, &plA{}, &plC{})
	if c.ParentLink() != field(t, c, "a") {
		t.Errorf("parent link = %v, want the field a", c.ParentLink())
	}
	djangotest.AssertEqual(t, c.ParentLink().Rel.Target.Name(), "plA")
}

// Ported from Django: tests/model_inheritance/tests.py::ModelInheritanceTests.test_inherited_ordering_pk_desc
func TestInheritedOrderingPKDesc(t *testing.T) {
	djangotest.EachDB(t, inheritanceModels(), func(t *testing.T, db *orm.DB) {
		ctx := context.Background()
		p1 := mustCreate(t, db, &Parent{GrandParent{FirstName: "Joe", Email: "joe@email.com"}})
		p2 := mustCreate(t, db, &Parent{GrandParent{FirstName: "Jon", Email: "jon@email.com"}})
		capture := djangotest.CaptureQueries(db)
		got, err := orm.Query[Parent](db).All(ctx)
		capture.Stop()
		if err != nil {
			t.Fatal(err)
		}
		djangotest.AssertEqual(t, fmt.Sprint(got[0].ID, got[1].ID), fmt.Sprint(p2.ID, p1.ID))
		const want = `ORDER BY "model_inheritance_parent"."grandparent_ptr_id" DESC`
		if sql := capture.Queries()[0].SQL; !strings.Contains(sql, want) {
			t.Errorf("%s does not contain %s", sql, want)
		}
	})
}

// Ported from Django: tests/model_inheritance/tests.py::ModelInheritanceTests.test_full_clean
func TestFullClean(t *testing.T) {
	djangotest.EachDB(t, inheritanceModels(), func(t *testing.T, db *orm.DB) {
		ctx := context.Background()
		restaurant := mustCreate(t, db, &Restaurant{})
		var err error
		djangotest.AssertNumQueries(t, db, 0, func() {
			err = orm.FullClean(ctx, db, restaurant)
		})
		var verr *orm.ValidationError
		if !errors.As(err, &verr) {
			t.Fatalf("FullClean: %v, want a ValidationError", err)
		}
	})
}

// inheritanceData is the data of ModelInheritanceDataTests.setUpTestData.
type inheritanceData struct {
	restaurant        *Restaurant
	italianRestaurant *ItalianRestaurant
}

// rating returns a pointer to n.
func rating(n int) *int { return &n }

// setUpInheritanceData creates the objects of
// ModelInheritanceDataTests.setUpTestData.
func setUpInheritanceData(t *testing.T, db *orm.DB) inheritanceData {
	t.Helper()
	restaurant := mustCreate(t, db, &Restaurant{
		Place:         Place{Name: "Demon Dogs", Address: "944 W. Fullerton"},
		ServesHotDogs: true, Rated: Rated{Rating: rating(2)},
	})
	chef := mustCreate(t, db, &Chef{Name: "Albert"})
	italian := &ItalianRestaurant{Restaurant: Restaurant{
		Place: Place{Name: "Ristorante Miron", Address: "1234 W. Ash"},
		Rated: Rated{Rating: rating(4)},
	}, ServesGnocchi: true}
	italian.Chef.SetPK(chef.ID)
	mustCreate(t, db, italian)
	return inheritanceData{restaurant: restaurant, italianRestaurant: italian}
}

// placeName is the attrgetter("name") of a model with Place as its parent.
func placeName[T interface{ placeName() string }](obj T) string { return obj.placeName() }

func (p Place) placeName() string { return p.Name }

// Ported from Django: tests/model_inheritance/tests.py::ModelInheritanceDataTests.test_filter_inherited_model
func TestFilterInheritedModel(t *testing.T) {
	djangotest.EachDB(t, inheritanceModels(), func(t *testing.T, db *orm.DB) {
		setUpInheritanceData(t, db)
		djangotest.AssertQuerySetEqual(t, orm.Query[ItalianRestaurant](db).Filter("address", "1234 W. Ash"),
			[]string{"Ristorante Miron"}, placeName[ItalianRestaurant])
	})
}

// Ported from Django: tests/model_inheritance/tests.py::ModelInheritanceDataTests.test_update_inherited_model
func TestUpdateInheritedModel(t *testing.T) {
	djangotest.EachDB(t, inheritanceModels(), func(t *testing.T, db *orm.DB) {
		data := setUpInheritanceData(t, db)
		data.italianRestaurant.Address = "1234 W. Elm"
		if err := orm.Query[ItalianRestaurant](db).Save(context.Background(), data.italianRestaurant); err != nil {
			t.Fatal(err)
		}
		djangotest.AssertQuerySetEqual(t, orm.Query[ItalianRestaurant](db).Filter("address", "1234 W. Elm"),
			[]string{"Ristorante Miron"}, placeName[ItalianRestaurant])
	})
}

// Ported from Django: tests/model_inheritance/tests.py::ModelInheritanceDataTests.test_parent_fields_available_for_filtering_in_child_model
func TestParentFieldsAvailableForFilteringInChildModel(t *testing.T) {
	djangotest.EachDB(t, inheritanceModels(), func(t *testing.T, db *orm.DB) {
		setUpInheritanceData(t, db)
		djangotest.AssertQuerySetEqual(t, orm.Query[Restaurant](db).Filter("name", "Demon Dogs"),
			[]string{"Demon Dogs"}, placeName[Restaurant])
		djangotest.AssertQuerySetEqual(t, orm.Query[ItalianRestaurant](db).Filter("address", "1234 W. Ash"),
			[]string{"Ristorante Miron"}, placeName[ItalianRestaurant])
	})
}

// Ported from Django: tests/model_inheritance/tests.py::ModelInheritanceDataTests.test_filter_on_parent_returns_object_of_parent_type
func TestFilterOnParentReturnsObjectOfParentType(t *testing.T) {
	djangotest.EachDB(t, inheritanceModels(), func(t *testing.T, db *orm.DB) {
		setUpInheritanceData(t, db)
		// The type of the result is Place by construction in Go: check that
		// the row of the parent table is found.
		p, err := orm.Query[Place](db).Get(context.Background(), "name", "Demon Dogs")
		if err != nil {
			t.Fatal(err)
		}
		djangotest.AssertEqual(t, p.Address, "944 W. Fullerton")
	})
}

// Ported from Django: tests/model_inheritance/tests.py::ModelInheritanceDataTests.test_parent_child_one_to_one_link
func TestParentChildOneToOneLink(t *testing.T) {
	djangotest.EachDB(t, inheritanceModels(), func(t *testing.T, db *orm.DB) {
		setUpInheritanceData(t, db)
		// Since the parent and child are linked by an automatically created
		// OneToOneField, you can get from the parent to the child by using
		// the child's name.
		place := mustGet[Place](t, db, "name", "Demon Dogs")
		restaurant := mustRelatedOne[Restaurant](t, db, &place, "restaurant")
		djangotest.AssertEqual(t, restaurant.ID, mustGet[Restaurant](t, db, "name", "Demon Dogs").ID)

		place = mustGet[Place](t, db, "name", "Ristorante Miron")
		restaurant = mustRelatedOne[Restaurant](t, db, &place, "restaurant")
		italian := mustRelatedOne[ItalianRestaurant](t, db, restaurant, "italianrestaurant")
		want := mustGet[ItalianRestaurant](t, db, "name", "Ristorante Miron")
		djangotest.AssertEqual(t, italian.ID, want.ID)

		r := mustGet[Restaurant](t, db, "name", "Ristorante Miron")
		italian = mustRelatedOne[ItalianRestaurant](t, db, &r, "italianrestaurant")
		djangotest.AssertEqual(t, italian.ID, want.ID)
		djangotest.AssertEqual(t, italian.Name, "Ristorante Miron")
		djangotest.AssertEqual(t, italian.ServesGnocchi, true)
	})
}

// mustGet returns the single T that matches args.
func mustGet[T any](t *testing.T, db *orm.DB, args ...any) T {
	t.Helper()
	obj, err := orm.Query[T](db).Get(context.Background(), args...)
	if err != nil {
		t.Fatal(err)
	}
	return obj
}

// mustRelatedOne returns the object of the reverse one-to-one relation name
// of owner.
func mustRelatedOne[T any](t *testing.T, db *orm.DB, owner any, name string) *T {
	t.Helper()
	obj, err := orm.RelatedOne[T](context.Background(), db, owner, name)
	if err != nil {
		t.Fatal(err)
	}
	return obj
}

// Ported from Django: tests/model_inheritance/tests.py::ModelInheritanceDataTests.test_parent_child_one_to_one_link_on_nonrelated_objects
func TestParentChildOneToOneLinkOnNonrelatedObjects(t *testing.T) {
	djangotest.EachDB(t, inheritanceModels(), func(t *testing.T, db *orm.DB) {
		setUpInheritanceData(t, db)
		// This won't work because the Demon Dogs restaurant is not an Italian
		// restaurant.
		place := mustGet[Place](t, db, "name", "Demon Dogs")
		restaurant := mustRelatedOne[Restaurant](t, db, &place, "restaurant")
		_, err := orm.RelatedOne[ItalianRestaurant](context.Background(), db, restaurant, "italianrestaurant")
		if !errors.Is(err, orm.ErrDoesNotExist) {
			t.Fatalf("RelatedOne: %v, want ErrDoesNotExist", err)
		}
	})
}

// Ported from Django: tests/model_inheritance/tests.py::ModelInheritanceDataTests.test_inherited_does_not_exist_exception
func TestInheritedDoesNotExistException(t *testing.T) {
	djangotest.EachDB(t, inheritanceModels(), func(t *testing.T, db *orm.DB) {
		setUpInheritanceData(t, db)
		_, err := orm.Query[ItalianRestaurant](db).Get(context.Background(), "name", "The Noodle Void")
		if !errors.Is(err, orm.ErrDoesNotExist) {
			t.Fatalf("Get: %v, want ErrDoesNotExist", err)
		}
	})
}

// Ported from Django: tests/model_inheritance/tests.py::ModelInheritanceDataTests.test_inherited_multiple_objects_returned_exception
func TestInheritedMultipleObjectsReturnedException(t *testing.T) {
	djangotest.EachDB(t, inheritanceModels(), func(t *testing.T, db *orm.DB) {
		setUpInheritanceData(t, db)
		_, err := orm.Query[Restaurant](db).Get(context.Background())
		if !errors.Is(err, orm.ErrMultipleObjectsReturned) {
			t.Fatalf("Get: %v, want ErrMultipleObjectsReturned", err)
		}
	})
}

// Ported from Django: tests/model_inheritance/tests.py::ModelInheritanceDataTests.test_related_objects_for_inherited_models
func TestRelatedObjectsForInheritedModels(t *testing.T) {
	djangotest.EachDB(t, inheritanceModels(), func(t *testing.T, db *orm.DB) {
		ctx := context.Background()
		data := setUpInheritanceData(t, db)
		// Related objects work just as they normally do.
		s1 := mustCreate(t, db, &Supplier{Place: Place{Name: "Joe's Chickens", Address: "123 Sesame St"}})
		if err := orm.Many[Restaurant](db, s1, "customers").Set(ctx,
			[]*Restaurant{data.restaurant, &data.italianRestaurant.Restaurant}); err != nil {
			t.Fatal(err)
		}
		s2 := mustCreate(t, db, &Supplier{Place: Place{Name: "Luigi's Pasta", Address: "456 Sesame St"}})
		if err := orm.Many[Restaurant](db, s2, "customers").Set(ctx,
			[]*Restaurant{&data.italianRestaurant.Restaurant}); err != nil {
			t.Fatal(err)
		}

		// This won't work because the Place we select is not a Restaurant
		// (it's a Supplier).
		p := mustGet[Place](t, db, "name", "Joe's Chickens")
		if _, err := orm.RelatedOne[Restaurant](ctx, db, &p, "restaurant"); !errors.Is(err, orm.ErrDoesNotExist) {
			t.Fatalf("RelatedOne: %v, want ErrDoesNotExist", err)
		}

		djangotest.AssertEqual(t, mustRelatedOne[Supplier](t, db, &p, "supplier").ID, s1.ID)
		djangotest.AssertQuerySetEqual(t,
			orm.Related[Supplier](db, data.italianRestaurant, "provider").OrderBy("-name"),
			[]string{"Luigi's Pasta", "Joe's Chickens"}, placeName[Supplier])
		djangotest.AssertQuerySetEqual(t,
			orm.Query[Restaurant](db).Filter("provider__name__contains", "Chickens"),
			[]string{"Ristorante Miron", "Demon Dogs"}, placeName[Restaurant])
		djangotest.AssertQuerySetEqual(t,
			orm.Query[ItalianRestaurant](db).Filter("provider__name__contains", "Chickens"),
			[]string{"Ristorante Miron"}, placeName[ItalianRestaurant])

		lot := &ParkingLot{Place: Place{Name: "Main St", Address: "111 Main St"}}
		lot.MainSite.SetPK(s1.ID)
		mustCreate(t, db, lot)
		lot = &ParkingLot{Place: Place{Name: "Well Lit", Address: "124 Sesame St"}}
		lot.MainSite.SetPK(data.italianRestaurant.ID)
		mustCreate(t, db, lot)

		djangotest.AssertEqual(t, mustGet[Restaurant](t, db, "lot__name", "Well Lit").Name, "Ristorante Miron")
	})
}

// Ported from Django: tests/model_inheritance/tests.py::ModelInheritanceDataTests.test_update_works_on_parent_and_child_models_at_once
func TestUpdateWorksOnParentAndChildModelsAtOnce(t *testing.T) {
	djangotest.EachDB(t, inheritanceModels(), func(t *testing.T, db *orm.DB) {
		data := setUpInheritanceData(t, db)
		ctx := context.Background()
		// The update() command can update fields in parent and child classes
		// at once (although it executed multiple SQL queries to do so).
		rows, err := orm.Query[Restaurant](db).Filter("serves_hot_dogs", true, "name__contains", "D").
			Update(ctx, "name", "Demon Puppies", "serves_hot_dogs", false)
		if err != nil {
			t.Fatal(err)
		}
		djangotest.AssertEqual(t, rows, int64(1))

		r1, err := orm.Query[Restaurant](db).Get(ctx, "pk", data.restaurant.ID)
		if err != nil {
			t.Fatal(err)
		}
		djangotest.AssertEqual(t, r1.ServesHotDogs, false)
		djangotest.AssertEqual(t, r1.Name, "Demon Puppies")
	})
}

// Ported from Django: tests/model_inheritance/tests.py::ModelInheritanceDataTests.test_values_works_on_parent_model_fields
func TestValuesWorksOnParentModelFields(t *testing.T) {
	djangotest.EachDB(t, inheritanceModels(), func(t *testing.T, db *orm.DB) {
		setUpInheritanceData(t, db)
		got, err := orm.Query[ItalianRestaurant](db).Values("name", "rating").All(context.Background())
		if err != nil {
			t.Fatal(err)
		}
		djangotest.AssertEqual(t, fmt.Sprint(got), "[map[name:Ristorante Miron rating:4]]")
	})
}

// Ported from Django: tests/model_inheritance/tests.py::ModelInheritanceDataTests.test_select_related_works_on_parent_model_fields
func TestSelectRelatedWorksOnParentModelFields(t *testing.T) {
	djangotest.EachDB(t, inheritanceModels(), func(t *testing.T, db *orm.DB) {
		ctx := context.Background()
		setUpInheritanceData(t, db)
		djangotest.AssertNumQueries(t, db, 2, func() {
			r, err := orm.Query[ItalianRestaurant](db).First(ctx)
			if err != nil {
				t.Fatal(err)
			}
			if _, err := r.Chef.Fetch(ctx, db); err != nil {
				t.Fatal(err)
			}
		})
		djangotest.AssertNumQueries(t, db, 1, func() {
			r, err := orm.Query[ItalianRestaurant](db).SelectRelated("chef").First(ctx)
			if err != nil {
				t.Fatal(err)
			}
			chef, err := r.Chef.Fetch(ctx, db)
			if err != nil {
				t.Fatal(err)
			}
			djangotest.AssertEqual(t, chef.Name, "Albert")
		})
	})
}

// Ported from Django: tests/model_inheritance/tests.py::ModelInheritanceDataTests.test_select_related_defer
func TestSelectRelatedDefer(t *testing.T) {
	djangotest.EachDB(t, inheritanceModels(), func(t *testing.T, db *orm.DB) {
		ctx := context.Background()
		setUpInheritanceData(t, db)
		// #23370 - Should be able to defer child fields when using
		// select_related() from parent to child.
		qs := orm.Query[Restaurant](db).SelectRelated("italianrestaurant").
			Defer("italianrestaurant__serves_gnocchi").OrderBy("rating")

		// The field was actually deferred.
		djangotest.AssertNumQueries(t, db, 2, func() {
			objs, err := qs.All(ctx)
			if err != nil {
				t.Fatal(err)
			}
			italian := mustRelatedOne[ItalianRestaurant](t, db, &objs[1], "italianrestaurant")
			djangotest.AssertEqual(t, orm.DeferredFields(italian), []string{"serves_gnocchi"})
			if err := orm.Query[ItalianRestaurant](db).RefreshFromDB(ctx, italian, "serves_gnocchi"); err != nil {
				t.Fatal(err)
			}
			djangotest.AssertEqual(t, italian.ServesGnocchi, true)
		})

		// Model fields where assigned correct values.
		objs, err := qs.All(ctx)
		if err != nil {
			t.Fatal(err)
		}
		djangotest.AssertEqual(t, objs[0].Name, "Demon Dogs")
		djangotest.AssertEqual(t, *objs[0].Rating, 2)
		italian := mustRelatedOne[ItalianRestaurant](t, db, &objs[1], "italianrestaurant")
		djangotest.AssertEqual(t, italian.Name, "Ristorante Miron")
		djangotest.AssertEqual(t, *italian.Rating, 4)
	})
}

// Ported from Django: tests/model_inheritance/tests.py::ModelInheritanceDataTests.test_parent_cache_reuse
func TestParentCacheReuse(t *testing.T) {
	djangotest.EachDB(t, inheritanceModels(), func(t *testing.T, db *orm.DB) {
		ctx := context.Background()
		place := mustCreate(t, db, &Place{})
		gc := &GrandChild{}
		gc.Place.SetPK(place.ID)
		mustCreate(t, db, gc)
		// Django's latest("pk").
		grandParent, err := orm.Query[GrandParent](db).OrderBy("-pk").First(ctx)
		if err != nil {
			t.Fatal(err)
		}
		fetchPlace := func(fk *orm.FK[Place]) {
			t.Helper()
			got, err := fk.Fetch(ctx, db)
			if err != nil {
				t.Fatal(err)
			}
			djangotest.AssertEqual(t, got.ID, place.ID)
		}
		djangotest.AssertNumQueries(t, db, 1, func() { fetchPlace(&grandParent.Place) })
		parent := mustRelatedOne[Parent](t, db, &grandParent, "parent")
		djangotest.AssertNumQueries(t, db, 0, func() { fetchPlace(&parent.Place) })
		child := mustRelatedOne[Child](t, db, parent, "child")
		djangotest.AssertNumQueries(t, db, 0, func() { fetchPlace(&child.Place) })
		grandchild := mustRelatedOne[GrandChild](t, db, child, "grandchild")
		djangotest.AssertNumQueries(t, db, 0, func() { fetchPlace(&grandchild.Place) })
	})
}

// Ported from Django: tests/model_inheritance/tests.py::ModelInheritanceDataTests.test_update_query_counts
func TestUpdateQueryCounts(t *testing.T) {
	djangotest.EachDB(t, inheritanceModels(), func(t *testing.T, db *orm.DB) {
		data := setUpInheritanceData(t, db)
		djangotest.AssertNumQueries(t, db, 3, func() {
			if err := orm.Query[ItalianRestaurant](db).Save(context.Background(), data.italianRestaurant); err != nil {
				t.Fatal(err)
			}
		})
	})
}

// Ported from Django: tests/model_inheritance/tests.py::ModelInheritanceDataTests.test_filter_inherited_on_null
func TestFilterInheritedOnNull(t *testing.T) {
	djangotest.EachDB(t, inheritanceModels(), func(t *testing.T, db *orm.DB) {
		setUpInheritanceData(t, db)
		mustCreate(t, db, &Supplier{Place: Place{Name: "Central market", Address: "610 some street"}})
		djangotest.AssertQuerySetEqual(t, orm.Query[Place](db).Filter("supplier__isnull", false),
			[]string{"Central market"}, placeName[Place])
		djangotest.AssertQuerySetEqual(t, orm.Query[Place](db).Filter("supplier__isnull", true).OrderBy("name"),
			[]string{"Demon Dogs", "Ristorante Miron"}, placeName[Place])
	})
}

// Ported from Django: tests/model_inheritance/tests.py::ModelInheritanceDataTests.test_exclude_inherited_on_null
func TestExcludeInheritedOnNull(t *testing.T) {
	djangotest.EachDB(t, inheritanceModels(), func(t *testing.T, db *orm.DB) {
		setUpInheritanceData(t, db)
		mustCreate(t, db, &Supplier{Place: Place{Name: "Central market", Address: "610 some street"}})
		djangotest.AssertQuerySetEqual(t, orm.Query[Place](db).Exclude("supplier__isnull", false).OrderBy("name"),
			[]string{"Demon Dogs", "Ristorante Miron"}, placeName[Place])
		djangotest.AssertQuerySetEqual(t, orm.Query[Place](db).Exclude("supplier__isnull", true),
			[]string{"Central market"}, placeName[Place])
	})
}

// setUpGrandParent creates the object of InheritanceUniqueTests.setUpTestData.
func setUpGrandParent(t *testing.T, db *orm.DB) *GrandParent {
	t.Helper()
	return mustCreate(t, db, &GrandParent{Email: "grand_parent@example.com", FirstName: "grand", LastName: "parent"})
}

// Ported from Django: tests/model_inheritance/tests.py::InheritanceUniqueTests.test_unique
func TestInheritanceUnique(t *testing.T) {
	djangotest.EachDB(t, inheritanceModels(), func(t *testing.T, db *orm.DB) {
		gp := setUpGrandParent(t, db)
		gc := &GrandChild{Child{Parent{GrandParent{Email: gp.Email, FirstName: "grand", LastName: "child"}}}}
		err := orm.ValidateUnique(context.Background(), db, gc)
		const msg = "Grand parent with this Email already exists."
		if err == nil || !strings.Contains(err.Error(), msg) {
			t.Fatalf("ValidateUnique: %v, want an error containing %q", err, msg)
		}
	})
}

// Ported from Django: tests/model_inheritance/tests.py::InheritanceUniqueTests.test_unique_together
func TestInheritanceUniqueTogether(t *testing.T) {
	djangotest.EachDB(t, inheritanceModels(), func(t *testing.T, db *orm.DB) {
		gp := setUpGrandParent(t, db)
		gc := &GrandChild{Child{Parent{GrandParent{
			Email: "grand_child@example.com", FirstName: gp.FirstName, LastName: gp.LastName,
		}}}}
		err := orm.ValidateUnique(context.Background(), db, gc)
		const msg = "Grand parent with this First name and Last name already exists."
		if err == nil || !strings.Contains(err.Error(), msg) {
			t.Fatalf("ValidateUnique: %v, want an error containing %q", err, msg)
		}
	})
}
