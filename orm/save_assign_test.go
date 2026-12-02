package orm_test

import (
	"context"
	"testing"

	"github.com/oliverhaas/djangogo/djangotest"
	"github.com/oliverhaas/djangogo/orm"
)

// asgPlace is a model with a counter for the Assign tests.
type asgPlace struct {
	orm.RelCache
	ID     int64
	Name   string `orm:"max_length=50"`
	Visits int64
}

// asgRestaurant is a child of asgPlace under multi-table inheritance.
type asgRestaurant struct {
	asgPlace
	Seats int64
}

// assignModels returns the models of the Assign tests.
func assignModels() []any {
	return []any{djangotest.App("assign", &asgPlace{}, &asgRestaurant{})}
}

// asgVisits returns the stored visits of the place with the given key.
func asgVisits(t *testing.T, db *orm.DB, id int64) int64 {
	t.Helper()
	p, err := orm.Query[asgPlace](db).Get(context.Background(), "pk", id)
	if err != nil {
		t.Fatalf("Get: %v", err)
	}
	return p.Visits
}

// An UPDATE writes the expression in place of the struct value and reads the
// stored value back in the same query.
func TestAssignUpdateReadsRow(t *testing.T) {
	djangotest.EachDB(t, assignModels(), func(t *testing.T, db *orm.DB) {
		ctx := context.Background()
		p := create(t, db, &asgPlace{Name: "Cafe", Visits: 3})
		p.Visits = 100
		djangotest.AssertNumQueries(t, db, 1, func() {
			if err := orm.Query[asgPlace](db).Save(ctx, p, orm.Assign("visits", orm.F("visits").Add(1))); err != nil {
				t.Fatalf("Save: %v", err)
			}
		})
		djangotest.AssertEqual(t, p.Visits, int64(4))
		djangotest.AssertEqual(t, asgVisits(t, db, p.ID), int64(4))
	})
}

// The expression of an inherited field reads the table of the ancestor that
// holds the field.
func TestAssignInheritedField(t *testing.T) {
	djangotest.EachDB(t, assignModels(), func(t *testing.T, db *orm.DB) {
		ctx := context.Background()
		r := create(t, db, &asgRestaurant{asgPlace: asgPlace{Name: "Diner", Visits: 1}, Seats: 5})
		err := orm.Query[asgRestaurant](db).Save(ctx, r,
			orm.Assign("visits", orm.F("visits").Add(2)), orm.Assign("seats", orm.F("seats").Add(3)))
		if err != nil {
			t.Fatalf("Save: %v", err)
		}
		djangotest.AssertEqual(t, r.Visits, int64(3))
		djangotest.AssertEqual(t, r.Seats, int64(8))
		djangotest.AssertEqual(t, asgVisits(t, db, r.ID), int64(3))
	})
}

// An INSERT cannot read the row it writes.
func TestAssignInsertRefusesColumns(t *testing.T) {
	djangotest.EachDB(t, assignModels(), func(t *testing.T, db *orm.DB) {
		ctx := context.Background()
		p := &asgPlace{Name: "New"}
		err := orm.Query[asgPlace](db).Save(ctx, p, orm.Assign("visits", orm.F("visits").Add(1)))
		assertErrorContains(t, err, "failed to insert expression on assign.asgPlace.visits: "+
			"F() expressions can only be used to update, not to insert")
		djangotest.AssertEqual(t, mustCount(t, orm.Query[asgPlace](db)), 0)
	})
}

// Create takes Assign and writes the stored value back into the struct.
func TestAssignCreate(t *testing.T) {
	djangotest.EachDB(t, assignModels(), func(t *testing.T, db *orm.DB) {
		ctx := context.Background()
		p := &asgPlace{Name: "ignored"}
		djangotest.AssertNumQueries(t, db, 1, func() {
			if err := orm.Query[asgPlace](db).Create(ctx, p, orm.Assign("name", orm.Lower(orm.Value("LOUD")))); err != nil {
				t.Fatalf("Create: %v", err)
			}
		})
		djangotest.AssertEqual(t, p.Name, "loud")
		err := orm.Query[asgPlace](db).Create(ctx, &asgPlace{}, orm.ForceUpdate())
		assertErrorContains(t, err, "cannot force both insert and updating in model saving")
	})
}

// A deferred field that Assign names is written.
func TestAssignDeferredField(t *testing.T) {
	djangotest.EachDB(t, assignModels(), func(t *testing.T, db *orm.DB) {
		ctx := context.Background()
		p := create(t, db, &asgPlace{Name: "Bar", Visits: 2})
		loaded, err := orm.Query[asgPlace](db).Only("name").Get(ctx, "pk", p.ID)
		if err != nil {
			t.Fatalf("Get: %v", err)
		}
		if err := orm.Query[asgPlace](db).Save(ctx, &loaded, orm.Assign("visits", orm.Value(9))); err != nil {
			t.Fatalf("Save: %v", err)
		}
		djangotest.AssertEqual(t, loaded.Visits, int64(9))
		djangotest.AssertEqual(t, asgVisits(t, db, p.ID), int64(9))
	})
}

// Assign refuses the primary key, an unknown field and a field that
// UpdateFields leaves out.
func TestAssignInvalidFields(t *testing.T) {
	djangotest.EachDB(t, assignModels(), func(t *testing.T, db *orm.DB) {
		ctx := context.Background()
		p := create(t, db, &asgPlace{Name: "Pub"})
		qs := orm.Query[asgPlace](db)
		assertFieldError(t, qs.Save(ctx, p, orm.Assign("id", orm.Value(5))), "cannot assign an expression to id")
		assertFieldError(t, qs.Save(ctx, p, orm.Assign("nope", orm.Value(5))), "cannot assign an expression to nope")
		assertFieldError(t, qs.Save(ctx, p, orm.UpdateFields("name"), orm.Assign("visits", orm.Value(5))),
			"cannot assign an expression to visits: UpdateFields does not name it")
		assertFieldError(t, qs.Save(ctx, p, orm.Assign("visits", orm.Max(orm.Value(1)))),
			"aggregate functions are not allowed in this query")
	})
}

// BulkCreate writes the expression of AssignTo for its object only and
// writes the stored value back into the struct.
func TestAssignToBulkCreate(t *testing.T) {
	djangotest.EachDB(t, assignModels(), func(t *testing.T, db *orm.DB) {
		ctx := context.Background()
		objs := []*asgPlace{{Name: "Plain"}, {Name: "ignored"}, {Name: "Also plain"}}
		djangotest.AssertNumQueries(t, db, 1, func() {
			err := orm.Query[asgPlace](db).BulkCreate(ctx, objs, orm.AssignTo(objs[1], "name", orm.Lower(orm.Value("LOUD"))))
			if err != nil {
				t.Fatalf("BulkCreate: %v", err)
			}
		})
		djangotest.AssertEqual(t, []string{objs[0].Name, objs[1].Name, objs[2].Name},
			[]string{"Plain", "loud", "Also plain"})
		djangotest.AssertEqual(t, mustCount(t, orm.Query[asgPlace](db).Filter("name", "loud")), 1)
	})
}

// BulkUpdate writes the expression of AssignTo for its object and the struct
// value for the others.
func TestAssignToBulkUpdate(t *testing.T) {
	djangotest.EachDB(t, assignModels(), func(t *testing.T, db *orm.DB) {
		ctx := context.Background()
		a := create(t, db, &asgPlace{Name: "A", Visits: 5})
		b := create(t, db, &asgPlace{Name: "B", Visits: 5})
		a.Visits, b.Visits = 100, 100
		_, err := orm.Query[asgPlace](db).BulkUpdate(ctx, []*asgPlace{a, b}, []string{"visits"},
			orm.AssignTo(a, "visits", orm.F("visits").Add(1)))
		if err != nil {
			t.Fatalf("BulkUpdate: %v", err)
		}
		djangotest.AssertEqual(t, asgVisits(t, db, a.ID), int64(6))
		djangotest.AssertEqual(t, asgVisits(t, db, b.ID), int64(100))
	})
}

// AssignTo needs a pointer to one of the objects and a field that the bulk
// call writes, and an insert cannot read columns.
func TestAssignToInvalid(t *testing.T) {
	djangotest.EachDB(t, assignModels(), func(t *testing.T, db *orm.DB) {
		ctx := context.Background()
		qs := orm.Query[asgPlace](db)
		objs := []*asgPlace{{Name: "One"}}
		assertErrorContains(t, qs.BulkCreate(ctx, objs, orm.AssignTo(*objs[0], "name", orm.Value("x"))),
			"AssignTo needs a pointer to one of the objects")
		assertErrorContains(t, qs.BulkCreate(ctx, objs, orm.AssignTo(&asgPlace{}, "name", orm.Value("x"))),
			"AssignTo names an object that is not one of the objects")
		assertFieldError(t, qs.BulkCreate(ctx, objs, orm.AssignTo(objs[0], "id", orm.Value(5))),
			"cannot assign an expression to id")
		assertErrorContains(t, qs.BulkCreate(ctx, objs, orm.AssignTo(objs[0], "visits", orm.F("visits").Add(1))),
			"F() expressions can only be used to update, not to insert")
		djangotest.AssertEqual(t, mustCount(t, qs), 0)
		p := create(t, db, &asgPlace{Name: "Two"})
		_, err := qs.BulkUpdate(ctx, []*asgPlace{p}, []string{"name"}, orm.AssignTo(p, "visits", orm.Value(5)))
		assertFieldError(t, err, "cannot assign an expression to visits: BulkUpdate does not update it")
	})
}
