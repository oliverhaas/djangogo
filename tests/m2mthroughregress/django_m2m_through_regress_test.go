package m2mthroughregress_test

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"slices"
	"testing"

	"github.com/oliverhaas/djangogo"
	"github.com/oliverhaas/djangogo/conf"
	"github.com/oliverhaas/djangogo/contrib/auth"
	"github.com/oliverhaas/djangogo/contrib/contenttypes"
	"github.com/oliverhaas/djangogo/djangotest"
	"github.com/oliverhaas/djangogo/orm"
)

// models returns the apps whose tables the tests create: contenttypes, auth
// and m2m_through_regress.
func models() []any { return []any{contenttypes.App{}, auth.App{}, m2mThroughRegressApp{}} }

// harness holds the application of a test, its database and its output.
type harness struct {
	t   *testing.T
	app *djangogo.Application
	db  *orm.DB
	out *bytes.Buffer
}

// eachApp runs fn on SQLite and PostgreSQL with an application of the apps
// of models, whose tables exist.
func eachApp(t *testing.T, fn func(t *testing.T, h *harness)) {
	t.Helper()
	djangotest.EachDB(t, models(), func(t *testing.T, db *orm.DB) {
		t.Helper()
		app, err := djangogo.New(conf.Settings{SecretKey: "k"}, contenttypes.App{}, auth.App{}, m2mThroughRegressApp{})
		if err != nil {
			t.Fatalf("New: %v", err)
		}
		h := &harness{t: t, app: app, db: db, out: &bytes.Buffer{}}
		app.Out = h.out
		app.Err = h.out
		app.DB = db
		app.Models = db.Registry()
		fn(t, h)
	})
}

// call runs the command of args, fails the test on an error and returns the
// output of the command.
func (h *harness) call(args ...string) string {
	h.t.Helper()
	h.out.Reset()
	if err := h.app.Execute(args); err != nil {
		h.t.Fatalf("%v: %v", args, err)
	}
	return h.out.String()
}

// create saves obj as a new row and returns it.
func create[T any](t *testing.T, db *orm.DB, obj *T) *T {
	t.Helper()
	if err := orm.Query[T](db).Create(context.Background(), obj); err != nil {
		t.Fatalf("create %T: %v", obj, err)
	}
	return obj
}

// fkTo returns a foreign key that holds obj, a saved row.
func fkTo[T any](obj *T) orm.FK[T] {
	var f orm.FK[T]
	f.SetObject(obj, nil)
	return f
}

// labels returns the String of each of objs.
func labels[T fmt.Stringer](objs []T) []string {
	out := make([]string, len(objs))
	for i, o := range objs {
		out[i] = o.String()
	}
	return out
}

// sortedLabels returns the labels of objs sorted, for Django's
// assertCountEqual.
func sortedLabels[T fmt.Stringer](objs []T) []string {
	out := labels(objs)
	slices.Sort(out)
	return out
}

// all returns the rows of qs and fails the test on an error.
func all[T any](t *testing.T, qs *orm.QuerySet[T]) []T {
	t.Helper()
	rows, err := qs.All(context.Background())
	if err != nil {
		t.Fatalf("all %T: %v", *new(T), err)
	}
	return rows
}

// usernames returns the usernames of users.
func usernames(users []auth.User) []string {
	out := make([]string, len(users))
	for i, u := range users {
		out[i] = u.Username
	}
	return out
}

// m2mThroughData holds the objects of M2MThroughTestCase.setUpTestData.
type m2mThroughData struct {
	bob, jim    *Person
	rock, roll  *Group
	frank, jane *auth.User
}

// setUpM2MThrough creates the people, groups, users and memberships of
// M2MThroughTestCase.
func setUpM2MThrough(t *testing.T, db *orm.DB) m2mThroughData {
	t.Helper()
	d := m2mThroughData{
		bob:   create(t, db, &Person{Name: "Bob"}),
		jim:   create(t, db, &Person{Name: "Jim"}),
		rock:  create(t, db, &Group{Name: "Rock"}),
		roll:  create(t, db, &Group{Name: "Roll"}),
		frank: create(t, db, &auth.User{Username: "frank", Email: "frank@example.com"}),
		jane:  create(t, db, &auth.User{Username: "jane", Email: "jane@example.com"}),
	}
	// A plain intermediate model.
	create(t, db, &Membership{Person: fkTo(d.bob), Group: fkTo(d.rock), Price: 100})
	create(t, db, &Membership{Person: fkTo(d.bob), Group: fkTo(d.roll), Price: 50})
	create(t, db, &Membership{Person: fkTo(d.jim), Group: fkTo(d.rock), Price: 50})
	// An intermediate model with a primary key column of its own name.
	create(t, db, &UserMembership{User: fkTo(d.frank), Group: fkTo(d.rock)})
	create(t, db, &UserMembership{User: fkTo(d.frank), Group: fkTo(d.roll)})
	create(t, db, &UserMembership{User: fkTo(d.jane), Group: fkTo(d.rock)})
	return d
}

// Ported from Django: tests/m2m_through_regress/tests.py::M2MThroughTestCase.test_retrieve_reverse_m2m_items
func TestM2MThroughRegressRetrieveReverse(t *testing.T) {
	djangotest.EachDB(t, models(), func(t *testing.T, db *orm.DB) {
		d := setUpM2MThrough(t, db)
		got := all(t, orm.Many[Group](db, d.bob, "group_set").QuerySet())
		djangotest.AssertSequenceEqual(t, sortedLabels(got), []string{"Rock", "Roll"})
	})
}

// Ported from Django: tests/m2m_through_regress/tests.py::M2MThroughTestCase.test_retrieve_forward_m2m_items
func TestM2MThroughRegressRetrieveForward(t *testing.T) {
	djangotest.EachDB(t, models(), func(t *testing.T, db *orm.DB) {
		d := setUpM2MThrough(t, db)
		got := all(t, orm.Many[Person](db, d.roll, "members").QuerySet())
		djangotest.AssertSequenceEqual(t, labels(got), []string{"Bob"})
	})
}

// Ported from Django: tests/m2m_through_regress/tests.py::M2MThroughTestCase.test_retrieve_reverse_m2m_items_via_custom_id_intermediary
func TestM2MThroughRegressRetrieveReverseCustomID(t *testing.T) {
	djangotest.EachDB(t, models(), func(t *testing.T, db *orm.DB) {
		d := setUpM2MThrough(t, db)
		got := all(t, orm.Many[Group](db, d.frank, "group_set").QuerySet())
		djangotest.AssertSequenceEqual(t, sortedLabels(got), []string{"Rock", "Roll"})
	})
}

// Ported from Django: tests/m2m_through_regress/tests.py::M2MThroughTestCase.test_retrieve_forward_m2m_items_via_custom_id_intermediary
func TestM2MThroughRegressRetrieveForwardCustomID(t *testing.T) {
	djangotest.EachDB(t, models(), func(t *testing.T, db *orm.DB) {
		d := setUpM2MThrough(t, db)
		got := all(t, orm.Many[auth.User](db, d.roll, "user_members").QuerySet())
		djangotest.AssertSequenceEqual(t, usernames(got), []string{"frank"})
	})
}

// Ported from Django: tests/m2m_through_regress/tests.py::M2MThroughTestCase.test_join_trimming_forwards
//
// The join does not take more copies of the intermediate table than needed
// (Django tickets #8046 and #8254).
func TestM2MThroughRegressJoinTrimmingForwards(t *testing.T) {
	djangotest.EachDB(t, models(), func(t *testing.T, db *orm.DB) {
		d := setUpM2MThrough(t, db)
		got := all(t, orm.Many[Person](db, d.rock, "members").Filter("membership__price", 50))
		djangotest.AssertSequenceEqual(t, labels(got), []string{"Jim"})
	})
}

// Ported from Django: tests/m2m_through_regress/tests.py::M2MThroughTestCase.test_join_trimming_reverse
func TestM2MThroughRegressJoinTrimmingReverse(t *testing.T) {
	djangotest.EachDB(t, models(), func(t *testing.T, db *orm.DB) {
		d := setUpM2MThrough(t, db)
		got := all(t, orm.Many[Group](db, d.bob, "group_set").Filter("membership__price", 50))
		djangotest.AssertSequenceEqual(t, labels(got), []string{"Roll"})
	})
}

// Ported from Django: tests/m2m_through_regress/tests.py::M2MThroughSerializationTestCase.test_serialization
//
// A relation with a through model is no many-to-many field of the output
// (Django ticket #8134).
func TestM2MThroughRegressSerialization(t *testing.T) {
	eachApp(t, func(t *testing.T, h *harness) {
		bob := create(t, h.db, &Person{Name: "Bob"})
		roll := create(t, h.db, &Group{Name: "Roll"})
		bobRoll := create(t, h.db, &Membership{Person: fkTo(bob), Group: fkTo(roll), Price: 100})

		out := h.call("dumpdata", "m2m_through_regress", "--format", "json")
		djangotest.AssertJSONEqual(t, out, json.RawMessage(fmt.Sprintf(
			`[{"pk": %[3]d, "model": "m2m_through_regress.membership", `+
				`"fields": {"person": %[1]d, "price": 100, "group": %[2]d}}, `+
				`{"pk": %[1]d, "model": "m2m_through_regress.person", `+
				`"fields": {"name": "Bob"}}, `+
				`{"pk": %[2]d, "model": "m2m_through_regress.group", `+
				`"fields": {"name": "Roll"}}]`,
			bob.ID, roll.ID, bobRoll.ID)))

		out = h.call("dumpdata", "m2m_through_regress", "--format", "xml", "--indent", "2")
		djangotest.AssertXMLEqual(t, out, fmt.Sprintf(`
<?xml version="1.0" encoding="utf-8"?>
<django-objects version="1.0">
  <object pk="%[3]d" model="m2m_through_regress.membership">
    <field to="m2m_through_regress.person" name="person" rel="ManyToOneRel">%[1]d</field>
    <field to="m2m_through_regress.group" name="group" rel="ManyToOneRel">%[2]d</field>
    <field type="IntegerField" name="price">100</field>
  </object>
  <object pk="%[1]d" model="m2m_through_regress.person">
    <field type="CharField" name="name">Bob</field>
  </object>
  <object pk="%[2]d" model="m2m_through_regress.group">
    <field type="CharField" name="name">Roll</field>
  </object>
</django-objects>`, bob.ID, roll.ID, bobRoll.ID))
	})
}

// toFieldData holds the objects of ToFieldThroughTests.setUpTestData.
type toFieldData struct {
	car, unusedCar1, unusedCar2 *Car
	driver, unusedDriver        *Driver
}

// ptr returns a pointer to s.
func ptr(s string) *string { return &s }

// setUpToField creates a car with a driver through CarDriver, whose foreign
// keys point at Car.make and Driver.name. The test checks that no query
// uses a primary key in place of these, so the primary keys of the cars and
// drivers differ.
func setUpToField(t *testing.T, db *orm.DB) toFieldData {
	t.Helper()
	d := toFieldData{
		car:    create(t, db, &Car{Make: ptr("Toyota")}),
		driver: create(t, db, &Driver{Name: ptr("Ryan Briscoe")}),
	}
	create(t, db, &CarDriver{Car: fkTo(d.car), Driver: fkTo(d.driver)})
	// An unused driver and two unused cars mix up the primary keys.
	d.unusedDriver = create(t, db, &Driver{Name: ptr("Barney Gumble")})
	d.unusedCar1 = create(t, db, &Car{Make: ptr("Trabant")})
	d.unusedCar2 = create(t, db, &Car{Make: ptr("Wartburg")})
	return d
}

// drivers returns the drivers of car.
func drivers(t *testing.T, db *orm.DB, car *Car) []string {
	t.Helper()
	return labels(all(t, orm.Many[Driver](db, car, "drivers").QuerySet()))
}

// cars returns the cars of driver.
func cars(t *testing.T, db *orm.DB, driver *Driver) []string {
	t.Helper()
	return labels(all(t, orm.Many[Car](db, driver, "car_set").QuerySet()))
}

// Ported from Django: tests/m2m_through_regress/tests.py::ToFieldThroughTests.test_to_field
func TestM2MThroughRegressToField(t *testing.T) {
	djangotest.EachDB(t, models(), func(t *testing.T, db *orm.DB) {
		d := setUpToField(t, db)
		djangotest.AssertSequenceEqual(t, drivers(t, db, d.car), []string{"Ryan Briscoe"})
	})
}

// Ported from Django: tests/m2m_through_regress/tests.py::ToFieldThroughTests.test_to_field_reverse
func TestM2MThroughRegressToFieldReverse(t *testing.T) {
	djangotest.EachDB(t, models(), func(t *testing.T, db *orm.DB) {
		d := setUpToField(t, db)
		djangotest.AssertSequenceEqual(t, cars(t, db, d.driver), []string{"Toyota"})
	})
}

// Ported from Django: tests/m2m_through_regress/tests.py::ToFieldThroughTests.test_to_field_clear_reverse
func TestM2MThroughRegressToFieldClearReverse(t *testing.T) {
	djangotest.EachDB(t, models(), func(t *testing.T, db *orm.DB) {
		d := setUpToField(t, db)
		if err := orm.Many[Car](db, d.driver, "car_set").Clear(context.Background()); err != nil {
			t.Fatalf("Clear: %v", err)
		}
		djangotest.AssertSequenceEqual(t, cars(t, db, d.driver), []string{})
	})
}

// Ported from Django: tests/m2m_through_regress/tests.py::ToFieldThroughTests.test_to_field_clear
func TestM2MThroughRegressToFieldClear(t *testing.T) {
	djangotest.EachDB(t, models(), func(t *testing.T, db *orm.DB) {
		d := setUpToField(t, db)
		if err := orm.Many[Driver](db, d.car, "drivers").Clear(context.Background()); err != nil {
			t.Fatalf("Clear: %v", err)
		}
		djangotest.AssertSequenceEqual(t, drivers(t, db, d.car), []string{})
	})
}

// Ported from Django: tests/m2m_through_regress/tests.py::ToFieldThroughTests.test_add
//
// Go: Django calls the private _add_items; the test calls Add, which does
// the same.
func TestM2MThroughRegressToFieldAdd(t *testing.T) {
	djangotest.EachDB(t, models(), func(t *testing.T, db *orm.DB) {
		d := setUpToField(t, db)
		djangotest.AssertSequenceEqual(t, drivers(t, db, d.car), []string{"Ryan Briscoe"})
		// Barney is going to drive.
		if err := orm.Many[Driver](db, d.car, "drivers").Add(context.Background(), d.unusedDriver); err != nil {
			t.Fatalf("Add: %v", err)
		}
		djangotest.AssertSequenceEqual(t, drivers(t, db, d.car), []string{"Barney Gumble", "Ryan Briscoe"})
	})
}

// assertErrorText fails the test unless err has the text want.
func assertErrorText(t *testing.T, err error, want string) {
	t.Helper()
	if err == nil || err.Error() != want {
		t.Fatalf("error = %v, want %q", err, want)
	}
}

// Ported from Django: tests/m2m_through_regress/tests.py::ToFieldThroughTests.test_m2m_relations_unusable_on_null_to_field
func TestM2MThroughRegressUnusableOnNullToField(t *testing.T) {
	djangotest.EachDB(t, models(), func(t *testing.T, db *orm.DB) {
		_, err := orm.Many[Driver](db, &Car{}, "drivers").All(context.Background())
		assertErrorText(t, err,
			`orm: "<Car: None>" needs to have a value for field "make" before this many-to-many relationship can be used`)
	})
}

// Ported from Django: tests/m2m_through_regress/tests.py::ToFieldThroughTests.test_m2m_relations_unusable_on_null_pk_obj
func TestM2MThroughRegressUnusableOnNullPK(t *testing.T) {
	djangotest.EachDB(t, models(), func(t *testing.T, db *orm.DB) {
		_, err := orm.Many[Driver](db, &Car{Make: ptr("Ford")}, "drivers").All(context.Background())
		assertErrorText(t, err,
			"orm: 'Car' instance needs to have a primary key value before a many-to-many relationship can be used")
	})
}

// Ported from Django: tests/m2m_through_regress/tests.py::ToFieldThroughTests.test_add_related_null
func TestM2MThroughRegressAddRelatedNull(t *testing.T) {
	djangotest.EachDB(t, models(), func(t *testing.T, db *orm.DB) {
		d := setUpToField(t, db)
		nullDriver := create(t, db, &Driver{})
		err := orm.Many[Driver](db, d.car, "drivers").Add(context.Background(), nullDriver)
		assertErrorText(t, err, `orm: Cannot add "<Driver: None>": the value for field "driver" is None`)
	})
}

// Ported from Django: tests/m2m_through_regress/tests.py::ToFieldThroughTests.test_add_reverse
func TestM2MThroughRegressAddReverse(t *testing.T) {
	djangotest.EachDB(t, models(), func(t *testing.T, db *orm.DB) {
		d := setUpToField(t, db)
		car2 := create(t, db, &Car{Make: ptr("Honda")})
		djangotest.AssertSequenceEqual(t, cars(t, db, d.driver), []string{"Toyota"})
		if err := orm.Many[Car](db, d.driver, "car_set").Add(context.Background(), car2); err != nil {
			t.Fatalf("Add: %v", err)
		}
		got := cars(t, db, d.driver)
		slices.Sort(got)
		djangotest.AssertSequenceEqual(t, got, []string{"Honda", "Toyota"})
	})
}

// Ported from Django: tests/m2m_through_regress/tests.py::ToFieldThroughTests.test_add_null_reverse
func TestM2MThroughRegressAddNullReverse(t *testing.T) {
	djangotest.EachDB(t, models(), func(t *testing.T, db *orm.DB) {
		d := setUpToField(t, db)
		nullCar := create(t, db, &Car{})
		err := orm.Many[Car](db, d.driver, "car_set").Add(context.Background(), nullCar)
		assertErrorText(t, err, `orm: Cannot add "<Car: None>": the value for field "car" is None`)
	})
}

// Ported from Django: tests/m2m_through_regress/tests.py::ToFieldThroughTests.test_add_null_reverse_related
func TestM2MThroughRegressAddNullReverseRelated(t *testing.T) {
	djangotest.EachDB(t, models(), func(t *testing.T, db *orm.DB) {
		d := setUpToField(t, db)
		nullDriver := create(t, db, &Driver{})
		err := orm.Many[Car](db, nullDriver, "car_set").Add(context.Background(), d.car)
		assertErrorText(t, err,
			`orm: "<Driver: None>" needs to have a value for field "name" before this many-to-many relationship can be used`)
	})
}

// Ported from Django: tests/m2m_through_regress/tests.py::ToFieldThroughTests.test_remove
//
// Go: Django calls the private _remove_items; the test calls Remove, which
// does the same.
func TestM2MThroughRegressToFieldRemove(t *testing.T) {
	djangotest.EachDB(t, models(), func(t *testing.T, db *orm.DB) {
		d := setUpToField(t, db)
		djangotest.AssertSequenceEqual(t, drivers(t, db, d.car), []string{"Ryan Briscoe"})
		if err := orm.Many[Driver](db, d.car, "drivers").Remove(context.Background(), d.driver); err != nil {
			t.Fatalf("Remove: %v", err)
		}
		djangotest.AssertSequenceEqual(t, drivers(t, db, d.car), []string{})
	})
}

// Ported from Django: tests/m2m_through_regress/tests.py::ToFieldThroughTests.test_remove_reverse
func TestM2MThroughRegressToFieldRemoveReverse(t *testing.T) {
	djangotest.EachDB(t, models(), func(t *testing.T, db *orm.DB) {
		d := setUpToField(t, db)
		djangotest.AssertSequenceEqual(t, cars(t, db, d.driver), []string{"Toyota"})
		if err := orm.Many[Car](db, d.driver, "car_set").Remove(context.Background(), d.car); err != nil {
			t.Fatalf("Remove: %v", err)
		}
		djangotest.AssertSequenceEqual(t, cars(t, db, d.driver), []string{})
	})
}

// Ported from Django: tests/m2m_through_regress/tests.py::ThroughLoadDataTestCase.test_sequence_creation
//
// The sequences of a relation with a through model are those of the through
// model, not of a phantom table of the relation (Django ticket #11107).
func TestM2MThroughRegressSequenceCreation(t *testing.T) {
	eachApp(t, func(t *testing.T, h *harness) {
		h.call("loaddata", "m2m_through", "-v", "0")
		out := h.call("dumpdata", "m2m_through_regress", "--format", "json")
		djangotest.AssertJSONEqual(t, out, json.RawMessage(
			`[{"pk": 1, "model": "m2m_through_regress.usermembership", `+
				`"fields": {"price": 100, "group": 1, "user": 1}}, `+
				`{"pk": 1, "model": "m2m_through_regress.person", `+
				`"fields": {"name": "Guido"}}, `+
				`{"pk": 1, "model": "m2m_through_regress.group", `+
				`"fields": {"name": "Python Core Group"}}]`))
	})
}
