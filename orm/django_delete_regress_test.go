package orm_test

import (
	"context"
	"strings"
	"testing"

	"github.com/oliverhaas/djangogo/contrib/contenttypes"
	"github.com/oliverhaas/djangogo/djangotest"
	"github.com/oliverhaas/djangogo/orm"
)

// Models ported from Django's tests/delete_regress/models.py.

// dlAward is tests/delete_regress/models.py::Award.
type dlAward struct {
	ID            int64
	Name          string                           `orm:"max_length=25"`
	ObjectID      int64                            `orm:"type=positive_int"`
	ContentType   orm.FK[contenttypes.ContentType] `orm:"on_delete=cascade"`
	ContentObject contenttypes.GenericForeignKey
}

// dlAwardNote is tests/delete_regress/models.py::AwardNote.
type dlAwardNote struct {
	ID    int64
	Award orm.FK[dlAward] `orm:"on_delete=cascade"`
	Note  string          `orm:"max_length=100"`
}

// dlPerson is tests/delete_regress/models.py::Person.
type dlPerson struct {
	ID     int64
	Name   string `orm:"max_length=25"`
	Awards contenttypes.GenericRelation[dlAward]
}

// dlBook is tests/delete_regress/models.py::Book.
type dlBook struct {
	ID        int64
	Pagecount int64           `orm:"type=int"`
	Owner     orm.FK[dlChild] `orm:"null;on_delete=cascade"`
}

// dlToy is tests/delete_regress/models.py::Toy.
type dlToy struct {
	ID   int64
	Name string `orm:"max_length=50"`
}

// dlChild is tests/delete_regress/models.py::Child.
type dlChild struct {
	ID   int64
	Name string         `orm:"max_length=50"`
	Toys orm.M2M[dlToy] `orm:"through=dlPlayedWith"`
}

// dlPlayedWith is tests/delete_regress/models.py::PlayedWith.
type dlPlayedWith struct {
	ID    int64
	Child orm.FK[dlChild] `orm:"on_delete=cascade"`
	Toy   orm.FK[dlToy]   `orm:"on_delete=cascade"`
	Date  orm.Date        `orm:"column=date_col"`
}

// dlPlayedWithNote is tests/delete_regress/models.py::PlayedWithNote.
type dlPlayedWithNote struct {
	ID     int64
	Played orm.FK[dlPlayedWith] `orm:"on_delete=cascade"`
	Note   string               `orm:"type=text"`
}

// dlContact is tests/delete_regress/models.py::Contact.
type dlContact struct {
	ID    int64
	Label string `orm:"max_length=100"`
}

// dlEmail is tests/delete_regress/models.py::Email, a child of dlContact.
type dlEmail struct {
	dlContact
	EmailAddress string `orm:"type=email;max_length=100"`
}

// dlResearcher is tests/delete_regress/models.py::Researcher.
type dlResearcher struct {
	ID               int64
	Contacts         orm.M2M[dlContact] `orm:"related_name=research_contacts"`
	PrimaryContact   orm.FK[dlContact]  `orm:"null;on_delete=set_null;related_name=primary_contacts"`
	SecondaryContact orm.FK[dlContact]  `orm:"null;on_delete=set_null;related_name=secondary_contacts"`
}

// dlPolicy is tests/delete_regress/models.py::Policy.
type dlPolicy struct {
	ID           int64
	PolicyNumber string `orm:"max_length=10"`
}

// dlVersion is tests/delete_regress/models.py::Version.
type dlVersion struct {
	ID     int64
	Policy orm.FK[dlPolicy] `orm:"on_delete=cascade"`
}

// dlLocation is tests/delete_regress/models.py::Location.
type dlLocation struct {
	ID      int64
	Version orm.FK[dlVersion] `orm:"blank;null;on_delete=set_null"`
}

// dlItem is tests/delete_regress/models.py::Item.
type dlItem struct {
	ID            int64
	Version       orm.FK[dlVersion]  `orm:"on_delete=cascade"`
	Location      orm.FK[dlLocation] `orm:"blank;null;on_delete=set_null"`
	LocationValue orm.FK[dlLocation] `orm:"default=1;on_delete=set(42);db_constraint=false;related_name=+"`
}

// dlFile is tests/delete_regress/models.py::File.
type dlFile struct {
	ID int64
}

// dlImage is tests/delete_regress/models.py::Image, a proxy of dlFile.
type dlImage struct{ dlFile }

// Meta makes dlImage a proxy model.
func (dlImage) Meta() orm.Meta { return orm.Meta{Proxy: true} }

// dlPhoto is tests/delete_regress/models.py::Photo, a proxy of dlImage.
type dlPhoto struct{ dlImage }

// Meta makes dlPhoto a proxy model.
func (dlPhoto) Meta() orm.Meta { return orm.Meta{Proxy: true} }

// dlFooImage is tests/delete_regress/models.py::FooImage.
type dlFooImage struct {
	ID      int64
	MyImage orm.FK[dlImage] `orm:"on_delete=cascade"`
}

// dlFooFile is tests/delete_regress/models.py::FooFile.
type dlFooFile struct {
	ID     int64
	MyFile orm.FK[dlFile] `orm:"on_delete=cascade"`
}

// dlFooPhoto is tests/delete_regress/models.py::FooPhoto.
type dlFooPhoto struct {
	ID      int64
	MyPhoto orm.FK[dlPhoto] `orm:"on_delete=cascade"`
}

// dlFooFileProxy is tests/delete_regress/models.py::FooFileProxy, a proxy
// of dlFooFile.
type dlFooFileProxy struct{ dlFooFile }

// Meta makes dlFooFileProxy a proxy model.
func (dlFooFileProxy) Meta() orm.Meta { return orm.Meta{Proxy: true} }

// dlOrgUnit is tests/delete_regress/models.py::OrgUnit.
type dlOrgUnit struct {
	ID   int64
	Name string `orm:"max_length=64;unique"`
}

// dlLogin is tests/delete_regress/models.py::Login.
type dlLogin struct {
	ID          int64
	Description string            `orm:"max_length=32"`
	Orgunit     orm.FK[dlOrgUnit] `orm:"on_delete=cascade"`
}

// dlHouse is tests/delete_regress/models.py::House.
type dlHouse struct {
	ID      int64
	Address string `orm:"max_length=32"`
}

// dlOrderedPerson is tests/delete_regress/models.py::OrderedPerson.
type dlOrderedPerson struct {
	ID      int64
	Name    string          `orm:"max_length=32"`
	LivesIn orm.FK[dlHouse] `orm:"on_delete=cascade"`
}

// Meta orders by name.
func (dlOrderedPerson) Meta() orm.Meta { return orm.Meta{Ordering: []string{"name"}} }

// dlCollector is tests/delete_regress/models.py::Collector.
type dlCollector struct {
	ID       int64
	BestToy  orm.FK[dlToy] `orm:"on_delete=set_default;related_name=toys"`
	WorstToy orm.FK[dlToy] `orm:"on_delete=set;related_name=bad_toys"`
}

// Meta sets the default of best_toy to dlBestToy and the value of
// worst_toy to dlWorstToy, Django's default=get_best_toy and
// SET(get_worst_toy).
func (dlCollector) Meta() orm.Meta {
	return orm.Meta{
		DefaultFunc: map[string]orm.ValueFunc{"best_toy": dlBestToy},
		OnDeleteSet: map[string]orm.ValueFunc{"worst_toy": dlWorstToy},
	}
}

// dlFood is tests/delete_regress/models.py::Food.
type dlFood struct {
	ID   int64
	Name string `orm:"max_length=20;unique"`
}

// dlEaten is tests/delete_regress/models.py::Eaten.
type dlEaten struct {
	ID   int64
	Food orm.FK[dlFood] `orm:"on_delete=cascade;to_field=name"`
	Meal string         `orm:"max_length=20"`
}

// deleteRegressDB is the database of the running delete_regress test.
// dlBestToy and dlWorstToy query it, as Django's get_best_toy and
// get_worst_toy query the default database.
var deleteRegressDB *orm.DB

// dlBestToy is tests/delete_regress/models.py::get_best_toy.
func dlBestToy(ctx context.Context) (any, error) { return dlToyNamed(ctx, "best") }

// dlWorstToy is tests/delete_regress/models.py::get_worst_toy.
func dlWorstToy(ctx context.Context) (any, error) { return dlToyNamed(ctx, "worst") }

// dlToyNamed returns the toy with the name name, created on first use.
func dlToyNamed(ctx context.Context, name string) (any, error) {
	toy, _, err := orm.Query[dlToy](deleteRegressDB).GetOrCreate(ctx, nil, "name", name)
	return &toy, err
}

// deleteRegressModels is the registry of the ported delete_regress tests.
func deleteRegressModels() []any {
	return []any{contenttypes.App{}, djangotest.App("delete_regress",
		&dlAward{}, &dlAwardNote{}, &dlPerson{}, &dlBook{}, &dlToy{}, &dlChild{},
		&dlPlayedWith{}, &dlPlayedWithNote{}, &dlContact{}, &dlEmail{}, &dlResearcher{},
		&dlPolicy{}, &dlVersion{}, &dlLocation{}, &dlItem{},
		&dlFile{}, &dlImage{}, &dlPhoto{}, &dlFooImage{}, &dlFooFile{}, &dlFooPhoto{}, &dlFooFileProxy{},
		&dlOrgUnit{}, &dlLogin{}, &dlHouse{}, &dlOrderedPerson{}, &dlCollector{}, &dlFood{}, &dlEaten{})}
}

// dlCreate saves obj through the queryset of its model and returns it.
func dlCreate[T any](t *testing.T, db *orm.DB, obj *T) *T {
	t.Helper()
	if err := orm.Query[T](db).Create(context.Background(), obj); err != nil {
		t.Fatalf("create %T: %v", obj, err)
	}
	return obj
}

// dlCount returns the number of rows of T.
func dlCount[T any](t *testing.T, db *orm.DB) int64 {
	t.Helper()
	n, err := orm.Query[T](db).Count(context.Background())
	if err != nil {
		t.Fatal(err)
	}
	return n
}

// dlDelete deletes the row of T with the primary key pk, as Django's
// Model.delete.
func dlDelete[T any](t *testing.T, db *orm.DB, pk any) {
	t.Helper()
	if _, err := orm.Query[T](db).Filter("pk", pk).Delete(context.Background()); err != nil {
		t.Fatalf("delete %T %v: %v", *new(T), pk, err)
	}
}

// dlDeleteAll deletes every row of T, as Django's T.objects.all().delete().
func dlDeleteAll[T any](t *testing.T, db *orm.DB) {
	t.Helper()
	if _, err := orm.Query[T](db).Delete(context.Background()); err != nil {
		t.Fatalf("delete %T: %v", *new(T), err)
	}
}

// Ported from Django: tests/delete_regress/tests.py::DeleteLockingTest.test_concurrent_delete
func TestDeleteRegressConcurrentDelete(t *testing.T) {
	djangotest.EachDB(t, deleteRegressModels(), func(t *testing.T, db *orm.DB) {
		if db.Dialect().Name() == "sqlite" {
			t.Skip("Django skips it unless the database allows a second connection; the SQLite pool has one")
		}
		// Concurrent deletes don't collide and lock the database (#9479).
		ctx := context.Background()
		err := db.Atomic(ctx, func(ctx context.Context) error {
			for i, pages := range []int64{100, 200, 300} {
				if err := orm.Query[dlBook](db).Create(ctx, &dlBook{ID: int64(i + 1), Pagecount: pages}); err != nil {
					return err
				}
			}
			return nil
		})
		if err != nil {
			t.Fatal(err)
		}
		m, _ := db.Registry().ModelOf(&dlBook{})
		err = db.Atomic(ctx, func(ctx context.Context) error {
			// Start a transaction on the main connection.
			n, err := orm.Query[dlBook](db).Count(ctx)
			if err != nil {
				return err
			}
			djangotest.AssertEqual(t, n, int64(3))

			// Delete something on another connection of the pool.
			if _, err := db.Exec(context.Background(), "DELETE FROM "+m.Table()+" WHERE id = 1"); err != nil {
				return err
			}

			// In the same transaction on the main connection, delete the
			// rows that include the one the other connection deleted.
			_, err = orm.Query[dlBook](db).Filter("pagecount__lt", 250).Delete(ctx)
			return err
		})
		if err != nil {
			t.Fatal(err)
		}
		djangotest.AssertEqual(t, dlCount[dlBook](t, db), int64(1))
	})
}

// Ported from Django: tests/delete_regress/tests.py::DeleteCascadeTests.test_generic_relation_cascade
func TestDeleteRegressGenericRelationCascade(t *testing.T) {
	djangotest.EachDB(t, deleteRegressModels(), func(t *testing.T, db *orm.DB) {
		// A delete cascades through generic related objects to their
		// reverse relations.
		person := dlCreate(t, db, &dlPerson{Name: "Nelson Mandela"})
		award := &dlAward{Name: "Nobel"}
		if err := contenttypes.SetObject(context.Background(), db, award, "content_object", person); err != nil {
			t.Fatal(err)
		}
		dlCreate(t, db, award)
		note := &dlAwardNote{Note: "a peace prize"}
		note.Award.SetPK(award.ID)
		dlCreate(t, db, note)
		djangotest.AssertEqual(t, dlCount[dlAwardNote](t, db), int64(1))
		dlDelete[dlPerson](t, db, person.ID)
		djangotest.AssertEqual(t, dlCount[dlAward](t, db), int64(0))
		// The first two asserts are sanity checks, this is the kicker.
		djangotest.AssertEqual(t, dlCount[dlAwardNote](t, db), int64(0))
	})
}

// Ported from Django: tests/delete_regress/tests.py::DeleteCascadeTests.test_fk_to_m2m_through
func TestDeleteRegressFKToM2MThrough(t *testing.T) {
	djangotest.EachDB(t, deleteRegressModels(), func(t *testing.T, db *orm.DB) {
		// A delete cascades from a side of a many-to-many relation with an
		// explicit through model to the through model and to the rows with
		// a foreign key to it.
		juan := dlCreate(t, db, &dlChild{Name: "Juan"})
		paints := dlCreate(t, db, &dlToy{Name: "Paints"})
		played := &dlPlayedWith{Date: orm.NewDate(2026, 1, 1)}
		played.Child.SetPK(juan.ID)
		played.Toy.SetPK(paints.ID)
		dlCreate(t, db, played)
		note := &dlPlayedWithNote{Note: "the next Jackson Pollock"}
		note.Played.SetPK(played.ID)
		dlCreate(t, db, note)
		djangotest.AssertEqual(t, dlCount[dlPlayedWithNote](t, db), int64(1))
		dlDelete[dlToy](t, db, paints.ID)
		djangotest.AssertEqual(t, dlCount[dlPlayedWith](t, db), int64(0))
		// The first two asserts are sanity checks, this is the kicker.
		djangotest.AssertEqual(t, dlCount[dlPlayedWithNote](t, db), int64(0))
	})
}

// Ported from Django: tests/delete_regress/tests.py::DeleteCascadeTests.test_15776
func TestDeleteRegress15776(t *testing.T) {
	djangotest.EachDB(t, deleteRegressModels(), func(t *testing.T, db *orm.DB) {
		policy := dlCreate(t, db, &dlPolicy{ID: 1, PolicyNumber: "1234"})
		version := &dlVersion{}
		version.Policy.SetPK(policy.ID)
		dlCreate(t, db, version)
		location := &dlLocation{}
		location.Version.SetPK(version.ID)
		dlCreate(t, db, location)
		item := &dlItem{}
		item.Version.SetPK(version.ID)
		item.Location.SetPK(location.ID)
		dlCreate(t, db, item)
		dlDelete[dlPolicy](t, db, policy.ID)
	})
}

// Ported from Django: tests/delete_regress/tests.py::DeleteCascadeTransactionTests.test_inheritance
func TestDeleteRegressInheritance(t *testing.T) {
	djangotest.EachDB(t, deleteRegressModels(), func(t *testing.T, db *orm.DB) {
		// The delete of a child finds the auto-created many-to-many tables
		// that refer to its parent (#14896).
		r := dlCreate(t, db, &dlResearcher{})
		email := dlCreate(t, db, &dlEmail{dlContact: dlContact{Label: "office-email"}, EmailAddress: "carl@science.edu"})
		if err := orm.Many[dlContact](db, r, "contacts").Add(context.Background(), &email.dlContact); err != nil {
			t.Fatal(err)
		}
		dlDelete[dlEmail](t, db, email.ID)
	})
}

// Ported from Django: tests/delete_regress/tests.py::DeleteCascadeTransactionTests.test_to_field
func TestDeleteRegressToField(t *testing.T) {
	djangotest.EachDB(t, deleteRegressModels(), func(t *testing.T, db *orm.DB) {
		apple := dlCreate(t, db, &dlFood{Name: "apple"})
		dlCreate(t, db, &dlEaten{Food: fkOf(apple), Meal: "lunch"})

		dlDelete[dlFood](t, db, apple.ID)
		djangotest.AssertEqual(t, dlCount[dlFood](t, db), int64(0))
		djangotest.AssertEqual(t, dlCount[dlEaten](t, db), int64(0))
	})
}

// Ported from Django: tests/delete_regress/tests.py::LargeDeleteTests.test_large_deletes
func TestDeleteRegressLargeDeletes(t *testing.T) {
	djangotest.EachDB(t, deleteRegressModels(), func(t *testing.T, db *orm.DB) {
		// A delete of more objects than the chunk size deletes them all.
		books := make([]*dlBook, 300)
		for i := range books {
			books[i] = &dlBook{Pagecount: int64(i + 100)}
		}
		if err := orm.Query[dlBook](db).BulkCreate(context.Background(), books); err != nil {
			t.Fatal(err)
		}
		// A signal handler keeps the delete off the fast path.
		cancel := orm.OnPostDelete[dlBook](func(context.Context, *dlBook) error { return nil })
		dlDeleteAll[dlBook](t, db)
		cancel()
		djangotest.AssertEqual(t, dlCount[dlBook](t, db), int64(0))
	})
}

// dlCreateImage returns an image referenced by both a dlFooImage and a
// dlFooFile, Django's ProxyDeleteTest.create_image.
func dlCreateImage(t *testing.T, db *orm.DB) *dlImage {
	t.Helper()
	image := dlCreate(t, db, &dlImage{})
	fooImage := &dlFooImage{}
	fooImage.MyImage.SetPK(image.ID)
	dlCreate(t, db, fooImage)
	file, err := orm.Query[dlFile](db).Get(context.Background(), "pk", image.ID)
	if err != nil {
		t.Fatal(err)
	}
	fooFile := &dlFooFile{}
	fooFile.MyFile.SetPK(file.ID)
	dlCreate(t, db, fooFile)
	return image
}

// Ported from Django: tests/delete_regress/tests.py::ProxyDeleteTest.test_delete_proxy
func TestDeleteRegressDeleteProxy(t *testing.T) {
	djangotest.EachDB(t, deleteRegressModels(), func(t *testing.T, db *orm.DB) {
		// The delete of a proxy instance deletes the concrete row and all
		// the objects that refer to it.
		dlCreateImage(t, db)
		dlDeleteAll[dlImage](t, db)
		djangotest.AssertEqual(t, dlCount[dlImage](t, db), int64(0))
		djangotest.AssertEqual(t, dlCount[dlFile](t, db), int64(0))
		djangotest.AssertEqual(t, dlCount[dlFooImage](t, db), int64(0))
		djangotest.AssertEqual(t, dlCount[dlFooFile](t, db), int64(0))
	})
}

// Ported from Django: tests/delete_regress/tests.py::ProxyDeleteTest.test_delete_proxy_of_proxy
func TestDeleteRegressDeleteProxyOfProxy(t *testing.T) {
	djangotest.EachDB(t, deleteRegressModels(), func(t *testing.T, db *orm.DB) {
		// The delete of a proxy of a proxy deletes the concrete row and all
		// the objects that refer to it through any of the models.
		image := dlCreateImage(t, db)
		photo, err := orm.Query[dlPhoto](db).Get(context.Background(), "pk", image.ID)
		if err != nil {
			t.Fatal(err)
		}
		fooPhoto := &dlFooPhoto{}
		fooPhoto.MyPhoto.SetPK(photo.ID)
		dlCreate(t, db, fooPhoto)

		dlDeleteAll[dlPhoto](t, db)
		djangotest.AssertEqual(t, dlCount[dlPhoto](t, db), int64(0))
		djangotest.AssertEqual(t, dlCount[dlImage](t, db), int64(0))
		djangotest.AssertEqual(t, dlCount[dlFile](t, db), int64(0))
		djangotest.AssertEqual(t, dlCount[dlFooPhoto](t, db), int64(0))
		djangotest.AssertEqual(t, dlCount[dlFooFile](t, db), int64(0))
		djangotest.AssertEqual(t, dlCount[dlFooImage](t, db), int64(0))
	})
}

// Ported from Django: tests/delete_regress/tests.py::ProxyDeleteTest.test_delete_concrete_parent
func TestDeleteRegressDeleteConcreteParent(t *testing.T) {
	djangotest.EachDB(t, deleteRegressModels(), func(t *testing.T, db *orm.DB) {
		// The delete of a concrete instance deletes the objects that refer
		// to its proxy too.
		dlCreateImage(t, db)
		dlDeleteAll[dlFile](t, db)
		djangotest.AssertEqual(t, dlCount[dlFile](t, db), int64(0))
		djangotest.AssertEqual(t, dlCount[dlImage](t, db), int64(0))
		djangotest.AssertEqual(t, dlCount[dlFooFile](t, db), int64(0))
		djangotest.AssertEqual(t, dlCount[dlFooImage](t, db), int64(0))
	})
}

// Ported from Django: tests/delete_regress/tests.py::ProxyDeleteTest.test_delete_proxy_pair
func TestDeleteRegressDeleteProxyPair(t *testing.T) {
	djangotest.EachDB(t, deleteRegressModels(), func(t *testing.T, db *orm.DB) {
		// Of two proxies whose concrete models are linked by a foreign key,
		// the delete of one deletes the other in an order that keeps the
		// foreign key valid (#17918).
		image := dlCreate(t, db, &dlImage{})
		asFile, err := orm.Query[dlFile](db).Get(context.Background(), "pk", image.ID)
		if err != nil {
			t.Fatal(err)
		}
		proxy := &dlFooFileProxy{}
		proxy.MyFile.SetPK(asFile.ID)
		dlCreate(t, db, proxy)

		dlDeleteAll[dlImage](t, db)
		djangotest.AssertEqual(t, dlCount[dlFooFileProxy](t, db), int64(0))
	})
}

// No Go counterpart: tests/delete_regress/tests.py::ProxyDeleteTest.test_19187_values
// checks the TypeError of delete() after values() or values_list(). The
// ValuesQuerySet and ValuesListQuerySet of the ORM have no Delete method.

// dlLogins creates the org units and logins of Django's Ticket19102Tests and
// returns the two logins.
func dlLogins(t *testing.T, db *orm.DB) (l1, l2 *dlLogin) {
	t.Helper()
	o1 := dlCreate(t, db, &dlOrgUnit{Name: "o1"})
	o2 := dlCreate(t, db, &dlOrgUnit{Name: "o2"})
	l1 = &dlLogin{Description: "l1"}
	l1.Orgunit.SetPK(o1.ID)
	dlCreate(t, db, l1)
	l2 = &dlLogin{Description: "l2"}
	l2.Orgunit.SetPK(o2.ID)
	dlCreate(t, db, l2)
	return l1, l2
}

// dlAssertLoginDeleted checks that l1 is gone and l2 is kept.
func dlAssertLoginDeleted(t *testing.T, db *orm.DB, l1, l2 *dlLogin) {
	t.Helper()
	ctx := context.Background()
	gone, err := orm.Query[dlLogin](db).Filter("pk", l1.ID).Exists(ctx)
	if err != nil {
		t.Fatal(err)
	}
	djangotest.AssertEqual(t, gone, false)
	kept, err := orm.Query[dlLogin](db).Filter("pk", l2.ID).Exists(ctx)
	if err != nil {
		t.Fatal(err)
	}
	djangotest.AssertEqual(t, kept, true)
}

// Ported from Django: tests/delete_regress/tests.py::Ticket19102Tests.test_ticket_19102_annotate
func TestDeleteRegressTicket19102Annotate(t *testing.T) {
	djangotest.EachDB(t, deleteRegressModels(), func(t *testing.T, db *orm.DB) {
		// A delete of a queryset with a join and an altered select list
		// runs as one query.
		l1, l2 := dlLogins(t, db)
		djangotest.AssertNumQueries(t, db, 1, func() {
			_, err := orm.Query[dlLogin](db).OrderBy("description").Filter("orgunit__name__isnull", false).
				Annotate("n", orm.Count("description")).Filter("n", 1, "pk", l1.ID).Delete(context.Background())
			if err != nil {
				t.Fatal(err)
			}
		})
		dlAssertLoginDeleted(t, db, l1, l2)
	})
}

// Ported from Django: tests/delete_regress/tests.py::Ticket19102Tests.test_ticket_19102_extra
func TestDeleteRegressTicket19102Extra(t *testing.T) {
	djangotest.EachDB(t, deleteRegressModels(), func(t *testing.T, db *orm.DB) {
		l1, l2 := dlLogins(t, db)
		djangotest.AssertNumQueries(t, db, 1, func() {
			_, err := orm.Query[dlLogin](db).OrderBy("description").Filter("orgunit__name__isnull", false).
				Extra(orm.Extra{Select: []orm.ExtraSelect{{Name: "extraf", SQL: "1"}}}).
				Filter("pk", l1.ID).Delete(context.Background())
			if err != nil {
				t.Fatal(err)
			}
		})
		dlAssertLoginDeleted(t, db, l1, l2)
	})
}

// Ported from Django: tests/delete_regress/tests.py::Ticket19102Tests.test_ticket_19102_select_related
func TestDeleteRegressTicket19102SelectRelated(t *testing.T) {
	djangotest.EachDB(t, deleteRegressModels(), func(t *testing.T, db *orm.DB) {
		l1, l2 := dlLogins(t, db)
		djangotest.AssertNumQueries(t, db, 1, func() {
			_, err := orm.Query[dlLogin](db).Filter("pk", l1.ID).Filter("orgunit__name__isnull", false).
				OrderBy("description").SelectRelated("orgunit").Delete(context.Background())
			if err != nil {
				t.Fatal(err)
			}
		})
		dlAssertLoginDeleted(t, db, l1, l2)
	})
}

// Ported from Django: tests/delete_regress/tests.py::Ticket19102Tests.test_ticket_19102_defer
func TestDeleteRegressTicket19102Defer(t *testing.T) {
	djangotest.EachDB(t, deleteRegressModels(), func(t *testing.T, db *orm.DB) {
		l1, l2 := dlLogins(t, db)
		djangotest.AssertNumQueries(t, db, 1, func() {
			_, err := orm.Query[dlLogin](db).Filter("pk", l1.ID).Filter("orgunit__name__isnull", false).
				OrderBy("description").Only("id").Delete(context.Background())
			if err != nil {
				t.Fatal(err)
			}
		})
		dlAssertLoginDeleted(t, db, l1, l2)
	})
}

// Ported from Django: tests/delete_regress/tests.py::DeleteTests.test_meta_ordered_delete
func TestDeleteRegressMetaOrderedDelete(t *testing.T) {
	djangotest.EachDB(t, deleteRegressModels(), func(t *testing.T, db *orm.DB) {
		// The subquery of a delete has no ordering, Meta ordering included
		// (#19720).
		h := dlCreate(t, db, &dlHouse{Address: "Foo"})
		for _, name := range []string{"Jack", "Bob"} {
			p := &dlOrderedPerson{Name: name}
			p.LivesIn.SetPK(h.ID)
			dlCreate(t, db, p)
		}
		if _, err := orm.Query[dlOrderedPerson](db).Filter("lives_in__address", "Foo").Delete(context.Background()); err != nil {
			t.Fatal(err)
		}
		djangotest.AssertEqual(t, dlCount[dlOrderedPerson](t, db), int64(0))
	})
}

// Ported from Django: tests/delete_regress/tests.py::DeleteTests.test_foreign_key_delete_nullifies_correct_columns
func TestDeleteRegressForeignKeyDeleteNullifiesCorrectColumns(t *testing.T) {
	djangotest.EachDB(t, deleteRegressModels(), func(t *testing.T, db *orm.DB) {
		ctx := context.Background()
		// Of a model with two foreign keys to the same model, the delete of
		// a target clears the right column.
		contact1 := dlCreate(t, db, &dlContact{Label: "Contact 1"})
		contact2 := dlCreate(t, db, &dlContact{Label: "Contact 2"})
		researcher1 := &dlResearcher{}
		researcher1.PrimaryContact.SetPK(contact1.ID)
		researcher1.SecondaryContact.SetPK(contact2.ID)
		dlCreate(t, db, researcher1)
		researcher2 := &dlResearcher{}
		researcher2.PrimaryContact.SetPK(contact2.ID)
		researcher2.SecondaryContact.SetPK(contact1.ID)
		dlCreate(t, db, researcher2)

		dlDelete[dlContact](t, db, contact1.ID)
		for _, r := range []*dlResearcher{researcher1, researcher2} {
			if err := orm.Query[dlResearcher](db).RefreshFromDB(ctx, r); err != nil {
				t.Fatal(err)
			}
		}
		djangotest.AssertEqual(t, researcher1.PrimaryContact.Key(), nil)
		djangotest.AssertEqual(t, researcher1.SecondaryContact.PK(), contact2.ID)
		djangotest.AssertEqual(t, researcher2.PrimaryContact.PK(), contact2.ID)
		djangotest.AssertEqual(t, researcher2.SecondaryContact.Key(), nil)
	})
}

// Ported from Django: tests/delete_regress/tests.py::DeleteTests.test_self_reference_with_through_m2m_at_second_level
func TestDeleteRegressSelfReferenceWithThroughM2MAtSecondLevel(t *testing.T) {
	djangotest.EachDB(t, deleteRegressModels(), func(t *testing.T, db *orm.DB) {
		ctx := context.Background()
		toy := dlCreate(t, db, &dlToy{Name: "Paints"})
		child := dlCreate(t, db, &dlChild{Name: "Juan"})
		book := &dlBook{Pagecount: 500}
		book.Owner.SetPK(child.ID)
		dlCreate(t, db, book)
		played := &dlPlayedWith{Date: orm.NewDate(2026, 1, 1)}
		played.Child.SetPK(child.ID)
		played.Toy.SetPK(toy.ID)
		dlCreate(t, db, played)

		qc := djangotest.CaptureQueries(db)
		djangotest.AssertNumQueries(t, db, 1, func() {
			_, err := orm.Query[dlBook](db).Filter(orm.Exists(
				orm.Query[dlBook](db).Filter("pk", orm.OuterRef("pk"), "owner__toys", toy.ID),
			)).Delete(ctx)
			if err != nil {
				t.Fatal(err)
			}
		})
		exists, err := orm.Query[dlBook](db).Exists(ctx)
		if err != nil {
			t.Fatal(err)
		}
		djangotest.AssertEqual(t, exists, false)
		// Both databases let a delete refer to its own table in a subquery,
		// Django's delete_can_self_reference_subquery.
		sql := strings.ToLower(qc.Queries()[0].SQL)
		djangotest.AssertEqual(t, strings.Count(sql, "select"), 1)
	})
}

// Ported from Django: tests/delete_regress/tests.py::DeleteDistinct.test_disallowed_delete_distinct_on
func TestDeleteRegressDisallowedDeleteDistinctOn(t *testing.T) {
	djangotest.EachDB(t, deleteRegressModels(), func(t *testing.T, db *orm.DB) {
		_, err := orm.Query[dlBook](db).Distinct("id").Delete(context.Background())
		assertErrorContains(t, err, "cannot call delete() after .distinct(*fields)")
	})
}

// Django deletes a loaded object, Go deletes through a queryset, which
// selects the primary keys of its rows first: one query more.
//
// Ported from Django: tests/delete_regress/tests.py::SetQueryCountTests.test_set_querycount
func TestDeleteRegressSetQuerycount(t *testing.T) {
	djangotest.EachDB(t, deleteRegressModels(), func(t *testing.T, db *orm.DB) {
		policy := create(t, db, &dlPolicy{})
		version := create(t, db, &dlVersion{Policy: fkTo[dlPolicy](policy.ID)})
		location := create(t, db, &dlLocation{Version: fkTo[dlVersion](version.ID)})
		create(t, db, &dlItem{
			Version:       fkTo[dlVersion](version.ID),
			Location:      fkTo[dlLocation](location.ID),
			LocationValue: fkTo[dlLocation](location.ID),
		})
		// 2 UPDATEs for SET of item values and one for DELETE locations.
		djangotest.AssertNumQueries(t, db, 4, func() {
			dlDelete[dlLocation](t, db, location.ID)
		})
	})
}

// Ported from Django: tests/delete_regress/tests.py::SetCallableCollectorDefaultTests.test_set
func TestDeleteRegressSetCallableCollectorDefault(t *testing.T) {
	djangotest.EachDB(t, deleteRegressModels(), func(t *testing.T, db *orm.DB) {
		deleteRegressDB = db
		// The delete calls the functions of on_delete=set and
		// on_delete=set_default only when rows refer to the deleted toys.
		dlCreate(t, db, &dlToy{Name: "test"})
		dlDeleteAll[dlToy](t, db)
		djangotest.AssertEqual(t, dlCount[dlToy](t, db), int64(0))
	})
}

// No Django test exists: the delete of a toy that a collector refers to
// calls the functions of on_delete=set_default and on_delete=set in the
// transaction of the delete, each returning an object of the target.
func TestDeleteRegressSetCallableCollectorReferenced(t *testing.T) {
	djangotest.EachDB(t, deleteRegressModels(), func(t *testing.T, db *orm.DB) {
		ctx := context.Background()
		deleteRegressDB = db
		toy := dlCreate(t, db, &dlToy{Name: "test"})
		c := dlCreate(t, db, &dlCollector{BestToy: fkTo[dlToy](toy.ID), WorstToy: fkTo[dlToy](toy.ID)})
		dlDelete[dlToy](t, db, toy.ID)
		got, err := orm.Query[dlCollector](db).Get(ctx, "pk", c.ID)
		if err != nil {
			t.Fatalf("Get: %v", err)
		}
		best, err := orm.Query[dlToy](db).Get(ctx, "name", "best")
		if err != nil {
			t.Fatalf("Get best: %v", err)
		}
		worst, err := orm.Query[dlToy](db).Get(ctx, "name", "worst")
		if err != nil {
			t.Fatalf("Get worst: %v", err)
		}
		djangotest.AssertEqual(t, got.BestToy.PK(), best.ID)
		djangotest.AssertEqual(t, got.WorstToy.PK(), worst.ID)
	})
}

// No Django test exists: Create gives a collector without a best toy the
// toy that the function of Meta.DefaultFunc returns.
func TestDeleteRegressCallableDefaultOnCreate(t *testing.T) {
	djangotest.EachDB(t, deleteRegressModels(), func(t *testing.T, db *orm.DB) {
		deleteRegressDB = db
		toy := dlCreate(t, db, &dlToy{Name: "test"})
		c := dlCreate(t, db, &dlCollector{WorstToy: fkTo[dlToy](toy.ID)})
		best := mustGet(t, orm.Query[dlToy](db), "name", "best")
		djangotest.AssertEqual(t, c.BestToy.PK(), best.ID)
	})
}
