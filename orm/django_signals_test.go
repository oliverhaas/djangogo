package orm_test

import (
	"context"
	"testing"

	"github.com/oliverhaas/djangogo/djangotest"
	"github.com/oliverhaas/djangogo/orm"
)

// The tests in this file are ports of Django's tests/signals/tests.py. The
// port of SignalTests.test_save_signals is TestSaveSignalsRaw.

// No Go counterpart: tests/signals/tests.py::SignalTests.test_model_pre_init_and_post_init
// connects pre_init and post_init. A Go struct literal runs no code, so a
// model has no init signals.

// No Go counterpart: tests/signals/tests.py::SignalTests.test_lazy_model_signal
// checks the weak references of receivers. A handler of package orm is a Go
// func, which has no weak reference.

// No Go counterpart: tests/signals/tests.py::SignalTests.test_disconnect_model,
// tests/signals/tests.py::LazyModelRefTests.test_invalid_sender_model_name,
// tests/signals/tests.py::LazyModelRefTests.test_already_loaded_model,
// tests/signals/tests.py::LazyModelRefTests.test_not_loaded_model,
// tests/signals/tests.py::LazyModelRefTests.test_disconnect_registered_model,
// tests/signals/tests.py::LazyModelRefTests.test_disconnect_unregistered_model,
// tests/signals/tests.py::LazyModelRefTests.test_register_model_class_senders_immediately:
// these name the sender by its model label and an apps registry. A handler of
// package orm is connected for a Go type, such as OnPreSave[T], which the
// compiler checks.

// No Go counterpart: tests/signals/tests.py::AsyncReceiversTests.test_asend,
// tests/signals/tests.py::AsyncReceiversTests.test_send,
// tests/signals/tests.py::AsyncReceiversTests.test_send_robust,
// tests/signals/tests.py::AsyncReceiversTests.test_asend_robust,
// tests/signals/tests.py::AsyncReceiversTests.test_asend_only_async_receivers,
// tests/signals/tests.py::AsyncReceiversTests.test_asend_robust_only_async_receivers:
// these mix sync and async receivers. Async receivers are out of scope; the
// dispatch package ports the tests of a sync Signal.

// sgPerson is tests/signals/models.py::Person.
type sgPerson struct {
	ID        int64
	FirstName string `orm:"max_length=20"`
	LastName  string `orm:"max_length=20"`
}

// String is Person.__str__.
func (p *sgPerson) String() string { return p.FirstName + " " + p.LastName }

// sgAuthor is tests/signals/models.py::Author.
type sgAuthor struct {
	ID   int64
	Name string `orm:"max_length=20"`
}

// sgBook is tests/signals/models.py::Book.
type sgBook struct {
	ID      int64
	Name    string `orm:"max_length=20"`
	Authors orm.M2M[sgAuthor]
}

// sgPage is tests/signals/models.py::Page.
type sgPage struct {
	ID   int64
	Book orm.FK[sgBook] `orm:"on_delete=cascade"`
	Text string         `orm:"type=text"`
}

// eachSignals runs fn on each database with the models of the signals tests.
func eachSignals(t *testing.T, fn func(t *testing.T, ctx context.Context, db *orm.DB)) {
	t.Helper()
	models := []any{djangotest.App("signals", &sgPerson{}, &sgAuthor{}, &sgBook{}, &sgPage{})}
	djangotest.EachDB(t, models, func(t *testing.T, db *orm.DB) {
		fn(t, context.Background(), db)
	})
}

// sgCreate creates obj or fails the test.
func sgCreate[T any](ctx context.Context, t *testing.T, db *orm.DB, obj *T) *T {
	t.Helper()
	if err := orm.Query[T](db).Create(ctx, obj); err != nil {
		t.Fatal(err)
	}
	return obj
}

// sgOriginEvent is one call of a delete handler: the model of the handler
// and the origin of the deletion.
type sgOriginEvent struct {
	sender string
	origin any
}

// sgRecordOrigins connects a pre_delete and a post_delete handler of T that
// append sender and the origin to data, and returns a function that
// disconnects both.
func sgRecordOrigins[T any](data *[]sgOriginEvent, sender string) func() {
	record := func(ctx context.Context, _ *T) error {
		*data = append(*data, sgOriginEvent{sender, orm.DeleteOrigin(ctx)})
		return nil
	}
	pre, post := orm.OnPreDelete(record), orm.OnPostDelete(record)
	return func() { pre(); post() }
}

// sgAssertOrigins checks that the handlers of senders ran in that order, each
// with origin, the same pointer, as its origin.
func sgAssertOrigins(t *testing.T, got []sgOriginEvent, senders []string, origin any) {
	t.Helper()
	gotSenders := make([]string, 0, len(got))
	for _, e := range got {
		gotSenders = append(gotSenders, e.sender)
		if e.origin != origin {
			t.Errorf("origin of a %s handler = %#v, want %#v", e.sender, e.origin, origin)
		}
	}
	djangotest.AssertEqual(t, gotSenders, senders)
}

// sgDeleteEvent is one call of a delete handler of test_delete_signals.
type sgDeleteEvent struct {
	instance string
	idIsZero bool
	origin   any
}

// Go: a person is deleted with orm.WithOrigin(person), Django's
// person.delete(). A handler gets the row that the deletion loaded, so the
// event holds the name of the instance.
//
// Ported from Django: tests/signals/tests.py::SignalTests.test_delete_signals
func TestSignalsDeleteSignals(t *testing.T) {
	eachSignals(t, func(t *testing.T, ctx context.Context, db *orm.DB) {
		var data []sgDeleteEvent
		record := func(ctx context.Context, p *sgPerson) error {
			data = append(data, sgDeleteEvent{p.String(), p.ID == 0, orm.DeleteOrigin(ctx)})
			return nil
		}
		defer orm.OnPreDelete(record)()
		defer orm.OnPostDelete(record)()
		deletePerson := func(p *sgPerson) {
			t.Helper()
			if _, err := orm.Query[sgPerson](db).Filter("pk", p.ID).Delete(ctx, orm.WithOrigin(p)); err != nil {
				t.Fatal(err)
			}
		}

		p1 := sgCreate(ctx, t, db, &sgPerson{FirstName: "John", LastName: "Smith"})
		deletePerson(p1)
		djangotest.AssertEqual(t, data, []sgDeleteEvent{
			{"John Smith", false, p1},
			{"John Smith", false, p1},
		})
		data = nil

		p2 := &sgPerson{FirstName: "James", LastName: "Jones"}
		p2.ID = 99999
		if err := orm.Query[sgPerson](db).Save(ctx, p2); err != nil {
			t.Fatal(err)
		}
		p2.ID = 99998
		if err := orm.Query[sgPerson](db).Save(ctx, p2); err != nil {
			t.Fatal(err)
		}
		deletePerson(p2)
		djangotest.AssertEqual(t, data, []sgDeleteEvent{
			{"James Jones", false, p2},
			{"James Jones", false, p2},
		})
		data = nil

		people, err := orm.Query[sgPerson](db).All(ctx)
		if err != nil {
			t.Fatal(err)
		}
		names := make([]string, 0, len(people))
		for _, p := range people {
			names = append(names, p.String())
		}
		djangotest.AssertEqual(t, names, []string{"James Jones"})
	})
}

// Ported from Django: tests/signals/tests.py::SignalTests.test_delete_signals_origin_model
func TestSignalsDeleteSignalsOriginModel(t *testing.T) {
	eachSignals(t, func(t *testing.T, ctx context.Context, db *orm.DB) {
		var data []sgOriginEvent
		person := sgCreate(ctx, t, db, &sgPerson{FirstName: "John", LastName: "Smith"})
		book := sgCreate(ctx, t, db, &sgBook{Name: "Rayuela"})
		for _, text := range []string{"Page 1", "Page 2"} {
			page := &sgPage{Text: text}
			page.Book.SetKey(book.ID)
			sgCreate(ctx, t, db, page)
		}

		defer sgRecordOrigins[sgPerson](&data, "Person")()
		defer sgRecordOrigins[sgBook](&data, "Book")()
		defer sgRecordOrigins[sgPage](&data, "Page")()

		// Instance deletion.
		if _, err := orm.Query[sgPerson](db).Filter("pk", person.ID).Delete(ctx, orm.WithOrigin(person)); err != nil {
			t.Fatal(err)
		}
		sgAssertOrigins(t, data, []string{"Person", "Person"}, person)
		data = nil
		// Cascade deletion.
		if _, err := orm.Query[sgBook](db).Filter("pk", book.ID).Delete(ctx, orm.WithOrigin(book)); err != nil {
			t.Fatal(err)
		}
		sgAssertOrigins(t, data, []string{"Page", "Page", "Book", "Page", "Page", "Book"}, book)
	})
}

// Ported from Django: tests/signals/tests.py::SignalTests.test_delete_signals_origin_queryset
func TestSignalsDeleteSignalsOriginQueryset(t *testing.T) {
	eachSignals(t, func(t *testing.T, ctx context.Context, db *orm.DB) {
		var data []sgOriginEvent
		sgCreate(ctx, t, db, &sgPerson{FirstName: "John", LastName: "Smith"})
		book := sgCreate(ctx, t, db, &sgBook{Name: "Rayuela"})
		for _, text := range []string{"Page 1", "Page 2"} {
			page := &sgPage{Text: text}
			page.Book.SetKey(book.ID)
			sgCreate(ctx, t, db, page)
		}

		defer sgRecordOrigins[sgPerson](&data, "Person")()
		defer sgRecordOrigins[sgBook](&data, "Book")()
		defer sgRecordOrigins[sgPage](&data, "Page")()

		// Queryset deletion.
		people := orm.Query[sgPerson](db)
		if _, err := people.Delete(ctx); err != nil {
			t.Fatal(err)
		}
		sgAssertOrigins(t, data, []string{"Person", "Person"}, people)
		data = nil
		// Cascade deletion.
		books := orm.Query[sgBook](db)
		if _, err := books.Delete(ctx); err != nil {
			t.Fatal(err)
		}
		sgAssertOrigins(t, data, []string{"Page", "Page", "Book", "Page", "Page", "Book"}, books)
	})
}

// sgRecordAll connects save and delete handlers of T that append the events
// of test_save_and_delete_signals_with_m2m to data, and returns a function
// that disconnects them. name gives the text of an instance.
func sgRecordAll[T any](data *[]string, name func(*T) string) func() {
	cancels := []func(){
		orm.OnPreSave(func(ctx context.Context, obj *T) error {
			*data = append(*data, "pre_save signal, "+name(obj))
			if orm.IsRaw(ctx) {
				*data = append(*data, "Is raw")
			}
			return nil
		}),
		orm.OnPostSave(func(ctx context.Context, obj *T) error {
			*data = append(*data, "post_save signal, "+name(obj))
			if orm.Created(ctx) {
				*data = append(*data, "Is created")
			} else {
				*data = append(*data, "Is updated")
			}
			if orm.IsRaw(ctx) {
				*data = append(*data, "Is raw")
			}
			return nil
		}),
		orm.OnPreDelete(func(_ context.Context, obj *T) error {
			*data = append(*data, "pre_delete signal, "+name(obj))
			return nil
		}),
		orm.OnPostDelete(func(_ context.Context, obj *T) error {
			*data = append(*data, "post_delete signal, "+name(obj))
			return nil
		}),
	}
	return func() {
		for _, cancel := range cancels {
			cancel()
		}
	}
}

// Go: the handlers are connected for Author and Book, the senders of the
// test.
//
// Ported from Django: tests/signals/tests.py::SignalTests.test_save_and_delete_signals_with_m2m
func TestSignalsSaveAndDeleteSignalsWithM2M(t *testing.T) {
	eachSignals(t, func(t *testing.T, ctx context.Context, db *orm.DB) {
		var data []string
		defer sgRecordAll(&data, func(a *sgAuthor) string { return a.Name })()
		defer sgRecordAll(&data, func(b *sgBook) string { return b.Name })()

		a1 := sgCreate(ctx, t, db, &sgAuthor{Name: "Neal Stephenson"})
		djangotest.AssertEqual(t, data, []string{
			"pre_save signal, Neal Stephenson",
			"post_save signal, Neal Stephenson",
			"Is created",
		})
		data = nil

		b1 := sgCreate(ctx, t, db, &sgBook{Name: "Snow Crash"})
		djangotest.AssertEqual(t, data, []string{
			"pre_save signal, Snow Crash",
			"post_save signal, Snow Crash",
			"Is created",
		})
		data = nil

		// Assigning and removing to/from m2m shouldn't generate an m2m
		// signal.
		authors := orm.Many[sgAuthor](db, b1, "authors")
		if err := authors.Set(ctx, []*sgAuthor{a1}); err != nil {
			t.Fatal(err)
		}
		djangotest.AssertEqual(t, data, []string(nil))
		if err := authors.Set(ctx, nil); err != nil {
			t.Fatal(err)
		}
		djangotest.AssertEqual(t, data, []string(nil))
	})
}

// Go: a handler disconnects itself with the function that OnPostSave
// returned. A second save runs no handler, as Django's empty receivers.
//
// Ported from Django: tests/signals/tests.py::SignalTests.test_disconnect_in_dispatch
func TestSignalsDisconnectInDispatch(t *testing.T) {
	eachSignals(t, func(t *testing.T, ctx context.Context, db *orm.DB) {
		runs := make([]int, 2)
		cancels := make([]func(), 2)
		for i := range cancels {
			cancels[i] = orm.OnPostSave(func(context.Context, *sgPerson) error {
				runs[i]++
				cancels[i]()
				return nil
			})
		}
		sgCreate(ctx, t, db, &sgPerson{FirstName: "John", LastName: "Smith"})
		djangotest.AssertEqual(t, runs, []int{1, 1})
		sgCreate(ctx, t, db, &sgPerson{FirstName: "Jane", LastName: "Smith"})
		djangotest.AssertEqual(t, runs, []int{1, 1})
	})
}

// No Django test exists: a delete handler outside a deletion and a
// deletion without WithOrigin.
func TestDeleteOriginDefault(t *testing.T) {
	eachSignals(t, func(t *testing.T, ctx context.Context, db *orm.DB) {
		djangotest.AssertEqual(t, orm.DeleteOrigin(ctx), any(nil))
		person := sgCreate(ctx, t, db, &sgPerson{FirstName: "John", LastName: "Smith"})
		var data []sgOriginEvent
		defer sgRecordOrigins[sgPerson](&data, "Person")()
		qs := orm.Query[sgPerson](db).Filter("pk", person.ID)
		if _, err := qs.Delete(ctx); err != nil {
			t.Fatal(err)
		}
		sgAssertOrigins(t, data, []string{"Person", "Person"}, qs)
	})
}
