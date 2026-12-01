package orm_test

import (
	"context"
	"testing"

	"github.com/oliverhaas/djangogo/djangotest"
	"github.com/oliverhaas/djangogo/orm"
)

// prFlea is Django's prefetch_related.Flea, a model with a UUID primary key.
type prFlea struct {
	orm.RelCache
	ID            orm.UUID          `orm:"pk"`
	CurrentRoom   orm.FK[prRoom]    `orm:"null;on_delete=set_null;related_name=fleas"`
	PetsVisited   orm.M2M[prPet]    `orm:"related_name=fleas_hosted"`
	PeopleVisited orm.M2M[prPerson] `orm:"related_name=fleas_hosted"`
}

// uuidAdd adds the related objects to the many-to-many relation name of
// owner.
func uuidAdd[T any](t *testing.T, db *orm.DB, owner any, name string, objs ...*T) {
	t.Helper()
	if err := orm.Many[T](db, owner, name).Add(context.Background(), objs...); err != nil {
		t.Fatalf("%s.Add: %v", name, err)
	}
}

// uuidFleas creates n fleas in room, which can be nil.
func uuidFleas(t *testing.T, db *orm.DB, n int, room *prRoom) []*prFlea {
	t.Helper()
	fleas := make([]*prFlea, n)
	for i := range fleas {
		flea := &prFlea{ID: orm.NewUUID()}
		if room != nil {
			flea.CurrentRoom = fkTo[prRoom](room.ID)
		}
		fleas[i] = create(t, db, flea)
	}
	return fleas
}

// uuidMany returns the rows of the many-to-many relation name of owner,
// read from its cache with no query.
func uuidMany[T any](t *testing.T, db *orm.DB, owner any, name string) []T {
	t.Helper()
	rows, err := orm.Many[T](db, owner, name).All(context.Background())
	if err != nil {
		t.Fatalf("%s.All: %v", name, err)
	}
	return rows
}

// uuidSet returns the rows of the reverse foreign key name of owner.
func uuidSet[T any](t *testing.T, db *orm.DB, owner any, name string) []T {
	t.Helper()
	rows, err := orm.RelatedSet[T](db, owner, name).All(context.Background())
	if err != nil {
		t.Fatalf("%s.All: %v", name, err)
	}
	return rows
}

// Ported from Django: tests/prefetch_related/test_uuid.py::UUIDPrefetchRelated.test_prefetch_related_from_uuid_model
func TestUUIDPrefetchRelatedFromUUIDModel(t *testing.T) {
	djangotest.EachDB(t, prModels(), func(t *testing.T, db *orm.DB) {
		ctx := context.Background()
		pet := create(t, db, &prPet{ID: orm.NewUUID(), Name: "Fifi"})
		uuidAdd[prPerson](t, db, pet, "people",
			create(t, db, &prPerson{Name: "Ellen"}), create(t, db, &prPerson{Name: "George"}))
		var got prPet
		djangotest.AssertNumQueries(t, db, 2, func() {
			var err error
			if got, err = orm.Query[prPet](db).PrefetchRelated("people").Get(ctx, "name", "Fifi"); err != nil {
				t.Fatalf("Get: %v", err)
			}
		})
		djangotest.AssertNumQueries(t, db, 0, func() {
			djangotest.AssertEqual(t, len(uuidMany[prPerson](t, db, &got, "people")), 2)
		})
	})
}

// Ported from Django: tests/prefetch_related/test_uuid.py::UUIDPrefetchRelated.test_prefetch_related_to_uuid_model
func TestUUIDPrefetchRelatedToUUIDModel(t *testing.T) {
	djangotest.EachDB(t, prModels(), func(t *testing.T, db *orm.DB) {
		ctx := context.Background()
		person := create(t, db, &prPerson{Name: "Bella"})
		uuidAdd[prPet](t, db, person, "pets",
			create(t, db, &prPet{ID: orm.NewUUID(), Name: "Socks"}), create(t, db, &prPet{ID: orm.NewUUID(), Name: "Coffee"}))
		var got prPerson
		djangotest.AssertNumQueries(t, db, 2, func() {
			var err error
			if got, err = orm.Query[prPerson](db).PrefetchRelated("pets").Get(ctx, "name", "Bella"); err != nil {
				t.Fatalf("Get: %v", err)
			}
		})
		djangotest.AssertNumQueries(t, db, 0, func() {
			djangotest.AssertEqual(t, len(uuidMany[prPet](t, db, &got, "pets")), 2)
		})
	})
}

// Ported from Django: tests/prefetch_related/test_uuid.py::UUIDPrefetchRelated.test_prefetch_related_from_uuid_model_to_uuid_model
func TestUUIDPrefetchRelatedFromUUIDModelToUUIDModel(t *testing.T) {
	djangotest.EachDB(t, prModels(), func(t *testing.T, db *orm.DB) {
		ctx := context.Background()
		fleas := uuidFleas(t, db, 3, nil)
		uuidAdd[prFlea](t, db, create(t, db, &prPet{ID: orm.NewUUID(), Name: "Fifi"}), "fleas_hosted", fleas...)
		uuidAdd[prFlea](t, db, create(t, db, &prPet{ID: orm.NewUUID(), Name: "Bobo"}), "fleas_hosted", fleas...)

		var pet prPet
		djangotest.AssertNumQueries(t, db, 2, func() {
			var err error
			if pet, err = orm.Query[prPet](db).PrefetchRelated("fleas_hosted").Get(ctx, "name", "Fifi"); err != nil {
				t.Fatalf("Get pet: %v", err)
			}
		})
		djangotest.AssertNumQueries(t, db, 0, func() {
			djangotest.AssertEqual(t, len(uuidMany[prFlea](t, db, &pet, "fleas_hosted")), 3)
		})

		var flea prFlea
		djangotest.AssertNumQueries(t, db, 2, func() {
			var err error
			flea, err = orm.Query[prFlea](db).PrefetchRelated("pets_visited").Get(ctx, "pk", fleas[0].ID)
			if err != nil {
				t.Fatalf("Get flea: %v", err)
			}
		})
		djangotest.AssertNumQueries(t, db, 0, func() {
			djangotest.AssertEqual(t, len(uuidMany[prPet](t, db, &flea, "pets_visited")), 2)
		})
	})
}

// Ported from Django: tests/prefetch_related/test_uuid.py::UUIDPrefetchRelated.test_prefetch_related_from_uuid_model_to_uuid_model_with_values_flat
func TestUUIDPrefetchRelatedFromUUIDModelToUUIDModelWithValuesFlat(t *testing.T) {
	djangotest.EachDB(t, prModels(), func(t *testing.T, db *orm.DB) {
		pet := create(t, db, &prPet{ID: orm.NewUUID(), Name: "Fifi"})
		uuidAdd[prPerson](t, db, pet, "people",
			create(t, db, &prPerson{Name: "Ellen"}), create(t, db, &prPerson{Name: "George"}))
		ids, err := orm.Query[prPet](db).PrefetchRelated("fleas_hosted").ValuesList("id").Flat(context.Background())
		if err != nil {
			t.Fatalf("Flat: %v", err)
		}
		djangotest.AssertEqual(t, ids, []any{pet.ID})
	})
}

// uuidLookupsSetUp creates the rows of UUIDPrefetchRelatedLookups.setUpTestData.
func uuidLookupsSetUp(t *testing.T, db *orm.DB) {
	t.Helper()
	house := create(t, db, &prHouse{Name: "Redwood", Address: "Arcata"})
	room := create(t, db, &prRoom{Name: "Racoon", House: fkTo[prHouse](house.ID)})
	fleas := uuidFleas(t, db, 3, room)
	pet := create(t, db, &prPet{ID: orm.NewUUID(), Name: "Spooky"})
	uuidAdd[prFlea](t, db, pet, "fleas_hosted", fleas...)
	person := create(t, db, &prPerson{Name: "Bob"})
	uuidAdd[prHouse](t, db, person, "houses", house)
	uuidAdd[prPet](t, db, person, "pets", pet)
	uuidAdd[prFlea](t, db, person, "fleas_hosted", fleas...)
}

// Ported from Django: tests/prefetch_related/test_uuid.py::UUIDPrefetchRelatedLookups.test_from_uuid_pk_lookup_uuid_pk_integer_pk
func TestUUIDPrefetchRelatedLookupsFromUUIDPkLookupUUIDPkIntegerPk(t *testing.T) {
	djangotest.EachDB(t, prModels(), func(t *testing.T, db *orm.DB) {
		ctx := context.Background()
		uuidLookupsSetUp(t, db)
		var spooky prPet
		djangotest.AssertNumQueries(t, db, 4, func() {
			var err error
			spooky, err = orm.Query[prPet](db).PrefetchRelated("fleas_hosted__current_room__house").Get(ctx, "name", "Spooky")
			if err != nil {
				t.Fatalf("Get: %v", err)
			}
		})
		djangotest.AssertNumQueries(t, db, 0, func() {
			room, err := uuidMany[prFlea](t, db, &spooky, "fleas_hosted")[0].CurrentRoom.Fetch(ctx, db)
			if err != nil {
				t.Fatalf("CurrentRoom.Fetch: %v", err)
			}
			djangotest.AssertEqual(t, room.Name, "Racoon")
		})
	})
}

// Ported from Django: tests/prefetch_related/test_uuid.py::UUIDPrefetchRelatedLookups.test_from_uuid_pk_lookup_integer_pk2_uuid_pk2
func TestUUIDPrefetchRelatedLookupsFromUUIDPkLookupIntegerPk2UUIDPk2(t *testing.T) {
	djangotest.EachDB(t, prModels(), func(t *testing.T, db *orm.DB) {
		ctx := context.Background()
		uuidLookupsSetUp(t, db)
		var spooky prPet
		djangotest.AssertNumQueries(t, db, 5, func() {
			var err error
			spooky, err = orm.Query[prPet](db).PrefetchRelated("people__houses__rooms__fleas").Get(ctx, "name", "Spooky")
			if err != nil {
				t.Fatalf("Get: %v", err)
			}
		})
		djangotest.AssertNumQueries(t, db, 0, func() {
			people := uuidMany[prPerson](t, db, &spooky, "people")
			houses := uuidMany[prHouse](t, db, &people[0], "houses")
			rooms := uuidSet[prRoom](t, db, &houses[0], "rooms")
			djangotest.AssertEqual(t, len(uuidSet[prFlea](t, db, &rooms[0], "fleas")), 3)
		})
	})
}

// Ported from Django: tests/prefetch_related/test_uuid.py::UUIDPrefetchRelatedLookups.test_from_integer_pk_lookup_uuid_pk_integer_pk
func TestUUIDPrefetchRelatedLookupsFromIntegerPkLookupUUIDPkIntegerPk(t *testing.T) {
	djangotest.EachDB(t, prModels(), func(t *testing.T, db *orm.DB) {
		ctx := context.Background()
		uuidLookupsSetUp(t, db)
		var racoon prRoom
		djangotest.AssertNumQueries(t, db, 3, func() {
			var err error
			racoon, err = orm.Query[prRoom](db).PrefetchRelated("fleas__people_visited").Get(ctx, "name", "Racoon")
			if err != nil {
				t.Fatalf("Get: %v", err)
			}
		})
		djangotest.AssertNumQueries(t, db, 0, func() {
			fleas := uuidSet[prFlea](t, db, &racoon, "fleas")
			djangotest.AssertEqual(t, uuidMany[prPerson](t, db, &fleas[0], "people_visited")[0].Name, "Bob")
		})
	})
}

// Ported from Django: tests/prefetch_related/test_uuid.py::UUIDPrefetchRelatedLookups.test_from_integer_pk_lookup_integer_pk_uuid_pk
func TestUUIDPrefetchRelatedLookupsFromIntegerPkLookupIntegerPkUUIDPk(t *testing.T) {
	djangotest.EachDB(t, prModels(), func(t *testing.T, db *orm.DB) {
		ctx := context.Background()
		uuidLookupsSetUp(t, db)
		var redwood prHouse
		djangotest.AssertNumQueries(t, db, 3, func() {
			var err error
			redwood, err = orm.Query[prHouse](db).PrefetchRelated("rooms__fleas").Get(ctx, "name", "Redwood")
			if err != nil {
				t.Fatalf("Get: %v", err)
			}
		})
		djangotest.AssertNumQueries(t, db, 0, func() {
			rooms := uuidSet[prRoom](t, db, &redwood, "rooms")
			djangotest.AssertEqual(t, len(uuidSet[prFlea](t, db, &rooms[0], "fleas")), 3)
		})
	})
}

// Ported from Django: tests/prefetch_related/test_uuid.py::UUIDPrefetchRelatedLookups.test_from_integer_pk_lookup_integer_pk_uuid_pk_uuid_pk
func TestUUIDPrefetchRelatedLookupsFromIntegerPkLookupIntegerPkUUIDPkUUIDPk(t *testing.T) {
	djangotest.EachDB(t, prModels(), func(t *testing.T, db *orm.DB) {
		ctx := context.Background()
		uuidLookupsSetUp(t, db)
		var redwood prHouse
		djangotest.AssertNumQueries(t, db, 4, func() {
			var err error
			redwood, err = orm.Query[prHouse](db).PrefetchRelated("rooms__fleas__pets_visited").Get(ctx, "name", "Redwood")
			if err != nil {
				t.Fatalf("Get: %v", err)
			}
		})
		djangotest.AssertNumQueries(t, db, 0, func() {
			rooms := uuidSet[prRoom](t, db, &redwood, "rooms")
			fleas := uuidSet[prFlea](t, db, &rooms[0], "fleas")
			djangotest.AssertEqual(t, uuidMany[prPet](t, db, &fleas[0], "pets_visited")[0].Name, "Spooky")
		})
	})
}
