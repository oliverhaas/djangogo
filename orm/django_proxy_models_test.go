package orm_test

import (
	"context"
	"errors"
	"fmt"
	"slices"
	"strings"
	"testing"

	"github.com/oliverhaas/djangogo/auth"
	"github.com/oliverhaas/djangogo/contenttypes"
	"github.com/oliverhaas/djangogo/djangotest"
	"github.com/oliverhaas/djangogo/orm"
	"github.com/oliverhaas/djangogo/serializers"
)

// A proxy model embeds the struct of the model it proxies and sets
// Meta.Proxy, as a Django proxy model subclasses its model and sets
// Meta.proxy. A multi-table child embeds the struct of its parent without
// Meta.Proxy.

// pmExcludeName returns the get function of a manager that hides the rows
// named name.
func pmExcludeName[T any](name string) func(*orm.QuerySet[T]) *orm.QuerySet[T] {
	return func(qs *orm.QuerySet[T]) *orm.QuerySet[T] { return qs.Exclude("name", name) }
}

// pmPerson is Django's proxy_models.Person.
type pmPerson struct {
	ID   int64
	Name string `orm:"max_length=50"`
}

// Meta declares objects, Django's PersonManager, which hides fred.
func (pmPerson) Meta() orm.Meta {
	return orm.Meta{Managers: []orm.AnyManager{pmPersonObjects}}
}

// String returns the name of the person.
func (p pmPerson) String() string { return p.Name }

// pmPersonObjects is the objects manager of Django's Person.
var pmPersonObjects = orm.NewManager("objects", pmExcludeName[pmPerson]("fred"))

// pmMyPerson is Django's proxy_models.MyPerson, a proxy of pmPerson ordered
// by name, with managers of its own.
type pmMyPerson struct{ pmPerson }

// Meta makes pmMyPerson a proxy with the managers objects, Django's
// SubManager, which hides wilma, and other, which hides fred.
func (pmMyPerson) Meta() orm.Meta {
	return orm.Meta{
		Proxy:    true,
		Ordering: []string{"name"},
		Managers: []orm.AnyManager{pmMyPersonObjects, pmMyPersonOther},
	}
}

// Permissions is Django's Meta.permissions of MyPerson.
func (pmMyPerson) Permissions() []auth.ModelPermission {
	return []auth.ModelPermission{{Codename: "display_users", Name: "May display users information"}}
}

// HasSpecialName reports whether the name is "special", Django's
// MyPerson.has_special_name.
func (p pmMyPerson) HasSpecialName() bool { return strings.ToLower(p.Name) == "special" }

// pmMyPersonObjects and pmMyPersonOther are the managers of Django's
// MyPerson.
var (
	pmMyPersonObjects = orm.NewManager("objects", pmExcludeName[pmMyPerson]("wilma"))
	pmMyPersonOther   = orm.NewManager("other", pmExcludeName[pmMyPerson]("fred"))
)

// pmOtherPerson is Django's proxy_models.OtherPerson. Django's excluder
// manager comes from the abstract ManagerMixin, after the objects manager
// that OtherPerson inherits from Person; the Go model declares excluder and
// names the inherited objects manager as its default.
type pmOtherPerson struct{ pmPerson }

// Meta makes pmOtherPerson a proxy ordered by name.
func (pmOtherPerson) Meta() orm.Meta {
	return orm.Meta{
		Proxy:          true,
		Ordering:       []string{"name"},
		Managers:       []orm.AnyManager{pmOtherPersonExcluder},
		DefaultManager: "objects",
	}
}

// pmOtherPersonExcluder is the excluder manager of Django's ManagerMixin.
var pmOtherPersonExcluder = orm.NewManager("excluder", pmExcludeName[pmOtherPerson]("wilma"))

// pmStatusPerson is Django's proxy_models.StatusPerson, a multi-table
// child of the proxy MyPerson, with a table of its own.
type pmStatusPerson struct {
	pmMyPerson
	Status string `orm:"max_length=80"`
}

// Meta declares objects, a manager of every row.
func (pmStatusPerson) Meta() orm.Meta {
	return orm.Meta{Managers: []orm.AnyManager{orm.NewManager[pmStatusPerson]("objects", nil)}}
}

// pmMyPersonProxy is Django's proxy_models.MyPersonProxy, a proxy of a
// proxy.
type pmMyPersonProxy struct{ pmMyPerson }

// Meta makes pmMyPersonProxy a proxy.
func (pmMyPersonProxy) Meta() orm.Meta { return orm.Meta{Proxy: true} }

// pmLowerStatusPerson is Django's proxy_models.LowerStatusPerson, a
// multi-table child of a proxy of a proxy.
type pmLowerStatusPerson struct {
	pmMyPersonProxy
	Status string `orm:"max_length=80"`
}

// Meta declares objects, a manager of every row.
func (pmLowerStatusPerson) Meta() orm.Meta {
	return orm.Meta{Managers: []orm.AnyManager{orm.NewManager[pmLowerStatusPerson]("objects", nil)}}
}

// pmUser is Django's proxy_models.User.
type pmUser struct {
	ID   int64
	Name string `orm:"max_length=100"`
}

// String returns the name of the user.
func (u pmUser) String() string { return u.Name }

// pmUserProxy is Django's proxy_models.UserProxy.
type pmUserProxy struct{ pmUser }

// Meta makes pmUserProxy a proxy.
func (pmUserProxy) Meta() orm.Meta { return orm.Meta{Proxy: true} }

// pmAnotherUserProxy is Django's proxy_models.AnotherUserProxy.
type pmAnotherUserProxy struct{ pmUser }

// Meta makes pmAnotherUserProxy a proxy.
func (pmAnotherUserProxy) Meta() orm.Meta { return orm.Meta{Proxy: true} }

// pmUserProxyProxy is Django's proxy_models.UserProxyProxy.
type pmUserProxyProxy struct{ pmUserProxy }

// Meta makes pmUserProxyProxy a proxy.
func (pmUserProxyProxy) Meta() orm.Meta { return orm.Meta{Proxy: true} }

// pmCountry is Django's proxy_models.Country.
type pmCountry struct {
	ID   int64
	Name string `orm:"max_length=50"`
}

// pmState is Django's proxy_models.State.
type pmState struct {
	orm.RelCache
	ID      int64
	Name    string            `orm:"max_length=50"`
	Country orm.FK[pmCountry] `orm:"on_delete=cascade"`
}

// String returns the name of the state.
func (s pmState) String() string { return s.Name }

// pmStateProxy is Django's proxy_models.StateProxy.
type pmStateProxy struct{ pmState }

// Meta makes pmStateProxy a proxy.
func (pmStateProxy) Meta() orm.Meta { return orm.Meta{Proxy: true} }

// pmBaseUser is Django's proxy_models.BaseUser.
type pmBaseUser struct {
	orm.RelCache
	ID   int64
	Name string `orm:"max_length=255"`
}

// pmTrackerUser is Django's proxy_models.TrackerUser, a multi-table child
// of BaseUser.
type pmTrackerUser struct {
	pmBaseUser
	Status string `orm:"max_length=50"`
}

// pmProxyTrackerUser is Django's proxy_models.ProxyTrackerUser.
type pmProxyTrackerUser struct{ pmTrackerUser }

// Meta makes pmProxyTrackerUser a proxy.
func (pmProxyTrackerUser) Meta() orm.Meta { return orm.Meta{Proxy: true} }

// pmIssue is Django's proxy_models.Issue, whose assignee is a proxy.
type pmIssue struct {
	orm.RelCache
	ID       int64
	Summary  string                     `orm:"max_length=255"`
	Assignee orm.FK[pmProxyTrackerUser] `orm:"on_delete=cascade;related_name=issues"`
}

// pmBug is Django's proxy_models.Bug, a multi-table child of Issue.
type pmBug struct {
	pmIssue
	Version  string             `orm:"max_length=50"`
	Reporter orm.FK[pmBaseUser] `orm:"on_delete=cascade"`
}

// pmProxyBug is Django's proxy_models.ProxyBug, a proxy of a multi-table
// child.
type pmProxyBug struct{ pmBug }

// Meta makes pmProxyBug a proxy.
func (pmProxyBug) Meta() orm.Meta { return orm.Meta{Proxy: true} }

// pmProxyProxyBug is Django's proxy_models.ProxyProxyBug.
type pmProxyProxyBug struct{ pmProxyBug }

// Meta makes pmProxyProxyBug a proxy.
func (pmProxyProxyBug) Meta() orm.Meta { return orm.Meta{Proxy: true} }

// pmImprovement is Django's proxy_models.Improvement, a multi-table child of
// Issue with relations to a proxy and to a proxy of a proxy.
type pmImprovement struct {
	pmIssue
	Version       string                     `orm:"max_length=50"`
	Reporter      orm.FK[pmProxyTrackerUser] `orm:"on_delete=cascade"`
	AssociatedBug orm.FK[pmProxyProxyBug]    `orm:"on_delete=cascade"`
}

// pmProxyImprovement is Django's proxy_models.ProxyImprovement.
type pmProxyImprovement struct{ pmImprovement }

// Meta makes pmProxyImprovement a proxy.
func (pmProxyImprovement) Meta() orm.Meta { return orm.Meta{Proxy: true} }

// pmModels returns the models of Django's proxy_models test app.
func pmModels() []any {
	return []any{djangotest.App("proxy_models",
		&pmPerson{}, &pmMyPerson{}, &pmOtherPerson{}, &pmStatusPerson{},
		&pmMyPersonProxy{}, &pmLowerStatusPerson{},
		&pmUser{}, &pmUserProxy{}, &pmAnotherUserProxy{}, &pmUserProxyProxy{},
		&pmCountry{}, &pmState{}, &pmStateProxy{},
		&pmBaseUser{}, &pmTrackerUser{}, &pmProxyTrackerUser{}, &pmIssue{},
		&pmBug{}, &pmProxyBug{}, &pmProxyProxyBug{}, &pmImprovement{},
		&pmProxyImprovement{},
	)}
}

// pmName returns the name of a person or a user, or of a proxy of one,
// through the String method that the proxy struct promotes.
func pmName[T fmt.Stringer](p T) string { return p.String() }

// pmCreate creates obj or fails the test.
func pmCreate[T any](t *testing.T, db *orm.DB, obj *T) *T {
	t.Helper()
	if err := orm.Query[T](db).Create(context.Background(), obj); err != nil {
		t.Fatalf("create %T: %v", obj, err)
	}
	return obj
}

// pmPeople creates fred, wilma and barney.
func pmPeople(t *testing.T, db *orm.DB) {
	t.Helper()
	for _, name := range []string{"fred", "wilma", "barney"} {
		pmCreate(t, db, &pmPerson{Name: name})
	}
}

// pmMaxPersonID returns the largest id of the people, Django's
// Person.objects.aggregate(max_id=Max("id"))["max_id"].
func pmMaxPersonID(t *testing.T, db *orm.DB) int64 {
	t.Helper()
	row, err := orm.Query[pmPerson](db).Aggregate(context.Background(), "max_id", orm.Max("id"))
	if err != nil {
		t.Fatal(err)
	}
	maxID, ok := row["max_id"].(int64)
	if !ok {
		t.Fatalf("max_id = %#v, want an int64", row["max_id"])
	}
	return maxID
}

// pmSQL returns the SQL of the statements fn runs.
func pmSQL(t *testing.T, db *orm.DB, fn func()) []string {
	t.Helper()
	qc := djangotest.CaptureQueries(db)
	fn()
	qc.Stop()
	out := make([]string, 0, qc.Len())
	for _, q := range qc.Queries() {
		out = append(out, q.SQL)
	}
	return out
}

// Ported from Django: tests/proxy_models/tests.py::ProxyModelTests.test_same_manager_queries
func TestProxySameManagerQueries(t *testing.T) {
	djangotest.EachDB(t, pmModels(), func(t *testing.T, db *orm.DB) {
		ctx := context.Background()
		myPerson := pmSQL(t, db, func() { _, _ = pmMyPersonOther.Query(db).All(ctx) })
		person := pmSQL(t, db, func() { _, _ = pmPersonObjects.Query(db).OrderBy("name").All(ctx) })
		djangotest.AssertEqual(t, myPerson, person)
	})
}

// Ported from Django: tests/proxy_models/tests.py::ProxyModelTests.test_inheritance_new_table
func TestProxyInheritanceNewTable(t *testing.T) {
	djangotest.EachDB(t, pmModels(), func(t *testing.T, db *orm.DB) {
		ctx := context.Background()
		spSQL := pmSQL(t, db, func() { _, _ = orm.DefaultQuery[pmStatusPerson](db).All(ctx) })
		pSQL := pmSQL(t, db, func() { _, _ = orm.DefaultQuery[pmPerson](db).All(ctx) })
		if slices.Equal(spSQL, pSQL) {
			t.Fatalf("StatusPerson and Person read the same SQL: %q", spSQL)
		}
	})
}

// Ported from Django: tests/proxy_models/tests.py::ProxyModelTests.test_no_proxy
func TestProxyNoProxy(t *testing.T) {
	djangotest.EachDB(t, pmModels(), func(t *testing.T, db *orm.DB) {
		pmCreate(t, db, &pmPerson{Name: "Foo McBar"})
		djangotest.AssertEqual(t, len(mustAll(t, orm.DefaultQuery[pmStatusPerson](db))), 0)
	})
}

// Ported from Django: tests/proxy_models/tests.py::ProxyModelTests.test_basic_proxy
func TestProxyBasicProxy(t *testing.T) {
	djangotest.EachDB(t, pmModels(), func(t *testing.T, db *orm.DB) {
		ctx := context.Background()
		person := pmCreate(t, db, &pmPerson{Name: "Foo McBar"})
		djangotest.AssertQuerySetEqual(t, orm.DefaultQuery[pmPerson](db), []string{"Foo McBar"}, pmName[pmPerson])
		djangotest.AssertQuerySetEqual(t, orm.DefaultQuery[pmMyPerson](db), []string{"Foo McBar"}, pmName[pmMyPerson])
		got, err := orm.DefaultQuery[pmMyPerson](db).Get(ctx, "name", "Foo McBar")
		if err != nil {
			t.Fatal(err)
		}
		djangotest.AssertEqual(t, got.ID, person.ID)
		got, err = orm.DefaultQuery[pmMyPerson](db).Get(ctx, "id", person.ID)
		if err != nil {
			t.Fatal(err)
		}
		djangotest.AssertEqual(t, got.HasSpecialName(), false)
	})
}

// Ported from Django: tests/proxy_models/tests.py::ProxyModelTests.test_basic_proxy_reverse
func TestProxyBasicProxyReverse(t *testing.T) {
	djangotest.EachDB(t, pmModels(), func(t *testing.T, db *orm.DB) {
		pmCreate(t, db, &pmMyPerson{pmPerson{Name: "Bazza del Frob"}})
		djangotest.AssertQuerySetEqual(t, orm.DefaultQuery[pmMyPerson](db), []string{"Bazza del Frob"}, pmName[pmMyPerson])
		djangotest.AssertQuerySetEqual(t, orm.DefaultQuery[pmPerson](db), []string{"Bazza del Frob"}, pmName[pmPerson])

		pmCreate(t, db, &pmLowerStatusPerson{pmMyPersonProxy: pmMyPersonProxy{pmMyPerson{pmPerson{Name: "homer"}}}, Status: "low"})
		djangotest.AssertQuerySetEqual(t, orm.DefaultQuery[pmLowerStatusPerson](db), []string{"homer"}, pmName[pmLowerStatusPerson])
	})
}

// Ported from Django: tests/proxy_models/tests.py::ProxyModelTests.test_correct_type_proxy_of_proxy
func TestProxyCorrectTypeProxyOfProxy(t *testing.T) {
	djangotest.EachDB(t, pmModels(), func(t *testing.T, db *orm.DB) {
		pmCreate(t, db, &pmPerson{Name: "Foo McBar"})
		pmCreate(t, db, &pmMyPerson{pmPerson{Name: "Bazza del Frob"}})
		pmCreate(t, db, &pmLowerStatusPerson{pmMyPersonProxy: pmMyPersonProxy{pmMyPerson{pmPerson{Name: "homer"}}}, Status: "low"})
		djangotest.AssertQuerySetEqual(t, orm.DefaultQuery[pmMyPersonProxy](db),
			[]string{"Bazza del Frob", "Foo McBar", "homer"}, pmName[pmMyPersonProxy])
	})
}

// Ported from Django: tests/proxy_models/tests.py::ProxyModelTests.test_proxy_included_in_ancestors
func TestProxyIncludedInAncestors(t *testing.T) {
	djangotest.EachDB(t, pmModels(), func(t *testing.T, db *orm.DB) {
		// Go has one ErrDoesNotExist and one ErrMultipleObjectsReturned for
		// every model.
		ctx := context.Background()
		pmCreate(t, db, &pmPerson{Name: "Foo McBar"})
		pmCreate(t, db, &pmMyPerson{pmPerson{Name: "Bazza del Frob"}})
		pmCreate(t, db, &pmLowerStatusPerson{pmMyPersonProxy: pmMyPersonProxy{pmMyPerson{pmPerson{Name: "homer"}}}, Status: "low"})
		maxID := pmMaxPersonID(t, db)
		_, err := orm.DefaultQuery[pmMyPersonProxy](db).Get(ctx, "name", "Zathras")
		djangotest.AssertEqual(t, errors.Is(err, orm.ErrDoesNotExist), true)
		_, err = orm.DefaultQuery[pmMyPersonProxy](db).Get(ctx, "id__lt", maxID+1)
		djangotest.AssertEqual(t, errors.Is(err, orm.ErrMultipleObjectsReturned), true)
		_, err = orm.DefaultQuery[pmStatusPerson](db).Get(ctx, "name", "Zathras")
		djangotest.AssertEqual(t, errors.Is(err, orm.ErrDoesNotExist), true)

		pmCreate(t, db, &pmStatusPerson{pmMyPerson: pmMyPerson{pmPerson{Name: "Bazza Jr."}}})
		pmCreate(t, db, &pmStatusPerson{pmMyPerson: pmMyPerson{pmPerson{Name: "Foo Jr."}}})
		maxID = pmMaxPersonID(t, db)
		_, err = orm.DefaultQuery[pmStatusPerson](db).Get(ctx, "id__lt", maxID+1)
		djangotest.AssertEqual(t, errors.Is(err, orm.ErrMultipleObjectsReturned), true)
	})
}

// pmAbstract is Django's proxy_models.Abstract, an abstract base with a
// field.
type pmAbstract struct {
	Data string `orm:"max_length=10"`
}

// Meta makes pmAbstract abstract.
func (pmAbstract) Meta() orm.Meta { return orm.Meta{Abstract: true} }

// pmNoAbstract is Django's NoAbstract of test_abstract_base_with_model_fields.
type pmNoAbstract struct{ pmAbstract }

// Meta makes pmNoAbstract a proxy.
func (pmNoAbstract) Meta() orm.Meta { return orm.Meta{Proxy: true} }

// Ported from Django: tests/proxy_models/tests.py::ProxyModelTests.test_abstract_base_with_model_fields
func TestProxyAbstractBaseWithModelFields(t *testing.T) {
	_, err := orm.NewRegistry().RegisterApp("proxy_models", &pmNoAbstract{})
	if err == nil || !strings.Contains(err.Error(), "abstract base class containing model fields not permitted for proxy model pmNoAbstract") {
		t.Fatalf("got %v", err)
	}
}

// pmTooManyBases is Django's TooManyBases of test_too_many_concrete_classes.
type pmTooManyBases struct {
	pmUser
	pmPerson
}

// Meta makes pmTooManyBases a proxy.
func (pmTooManyBases) Meta() orm.Meta { return orm.Meta{Proxy: true} }

// Ported from Django: tests/proxy_models/tests.py::ProxyModelTests.test_too_many_concrete_classes
func TestProxyTooManyConcreteClasses(t *testing.T) {
	reg := orm.NewRegistry()
	for _, m := range []any{&pmUser{}, &pmPerson{}} {
		if _, err := reg.RegisterApp("proxy_models", m); err != nil {
			t.Fatal(err)
		}
	}
	_, err := reg.RegisterApp("proxy_models", &pmTooManyBases{})
	if err == nil || !strings.Contains(err.Error(), "proxy model pmTooManyBases has more than one non-abstract model base class") {
		t.Fatalf("got %v", err)
	}
}

// pmNoBaseClasses is Django's NoBaseClasses of test_no_base_classes.
type pmNoBaseClasses struct {
	ID int64
}

// Meta makes pmNoBaseClasses a proxy.
func (pmNoBaseClasses) Meta() orm.Meta { return orm.Meta{Proxy: true} }

// Ported from Django: tests/proxy_models/tests.py::ProxyModelTests.test_no_base_classes
func TestProxyNoBaseClasses(t *testing.T) {
	_, err := orm.NewRegistry().RegisterApp("proxy_models", &pmNoBaseClasses{})
	if err == nil || !strings.Contains(err.Error(), "proxy model pmNoBaseClasses has no non-abstract model base class") {
		t.Fatalf("got %v", err)
	}
}

// pmNoNewFields is Django's NoNewFields of test_new_fields.
type pmNoNewFields struct {
	pmPerson
	Newfield bool
}

// Meta makes pmNoNewFields a proxy.
func (pmNoNewFields) Meta() orm.Meta { return orm.Meta{Proxy: true} }

// Ported from Django: tests/proxy_models/tests.py::ProxyModelTests.test_new_fields
func TestProxyNewFields(t *testing.T) {
	// Django reports models.E017 from the system checks; the Go registry
	// refuses the model.
	reg := orm.NewRegistry()
	if _, err := reg.RegisterApp("proxy_models", &pmPerson{}); err != nil {
		t.Fatal(err)
	}
	_, err := reg.RegisterApp("proxy_models", &pmNoNewFields{})
	if err == nil || !strings.Contains(err.Error(), "proxy model pmNoNewFields contains model fields") {
		t.Fatalf("got %v", err)
	}
}

// No Go counterpart: tests/proxy_models/tests.py::ProxyModelTests.test_swappable
// proxies a swapped model; the ORM has no swappable models.

// Ported from Django: tests/proxy_models/tests.py::ProxyModelTests.test_myperson_manager
func TestProxyMyPersonManager(t *testing.T) {
	djangotest.EachDB(t, pmModels(), func(t *testing.T, db *orm.DB) {
		pmPeople(t, db)
		djangotest.AssertQuerySetEqual(t, pmMyPersonObjects.Query(db), []string{"barney", "fred"}, pmName[pmMyPerson])
		djangotest.AssertQuerySetEqual(t, orm.DefaultQuery[pmMyPerson](db), []string{"barney", "fred"}, pmName[pmMyPerson])
	})
}

// Ported from Django: tests/proxy_models/tests.py::ProxyModelTests.test_otherperson_manager
func TestProxyOtherPersonManager(t *testing.T) {
	djangotest.EachDB(t, pmModels(), func(t *testing.T, db *orm.DB) {
		pmPeople(t, db)
		m, _ := db.Registry().ModelOf(pmOtherPerson{})
		objects, ok := m.Manager("objects")
		djangotest.AssertEqual(t, ok, true)
		djangotest.AssertEqual(t, m.DefaultManager(), objects)
		djangotest.AssertQuerySetEqual(t, pmOtherPersonExcluder.Query(db), []string{"barney", "fred"}, pmName[pmOtherPerson])
		djangotest.AssertQuerySetEqual(t, orm.DefaultQuery[pmOtherPerson](db), []string{"barney", "wilma"}, pmName[pmOtherPerson])
	})
}

// Ported from Django: tests/proxy_models/tests.py::ProxyModelTests.test_permissions_created
//
// pmMyPersonProxy embeds pmMyPerson, so Go promotes its Permissions method.
// The proxy of the proxy does not get the permission as well, so Get finds
// exactly one.
func TestProxyPermissionsCreated(t *testing.T) {
	models := append([]any{contenttypes.App{}, auth.App{}}, pmModels()...)
	djangotest.EachDB(t, models, func(t *testing.T, db *orm.DB) {
		ctx := context.Background()
		_, err := auth.SyncPermissions(ctx, db)
		if err != nil {
			t.Fatal(err)
		}
		if _, err := orm.Query[auth.Permission](db).Get(ctx, "name", "May display users information"); err != nil {
			t.Fatal(err)
		}
	})
}

// Ported from Django: tests/proxy_models/tests.py::ProxyModelTests.test_proxy_model_signals
func TestProxyModelSignals(t *testing.T) {
	djangotest.EachDB(t, pmModels(), func(t *testing.T, db *orm.DB) {
		ctx := context.Background()
		var output []string
		handler := func(model, event string) func() {
			return func() { output = append(output, model+" "+event+" save") }
		}
		h1, h2, h3, h4 := handler("MyPerson", "pre"), handler("MyPerson", "post"), handler("Person", "pre"), handler("Person", "post")
		t.Cleanup(orm.OnPreSave(func(context.Context, *pmMyPerson) error { h1(); return nil }))
		t.Cleanup(orm.OnPostSave(func(context.Context, *pmMyPerson) error { h2(); return nil }))
		t.Cleanup(orm.OnPreSave(func(context.Context, *pmPerson) error { h3(); return nil }))
		t.Cleanup(orm.OnPostSave(func(context.Context, *pmPerson) error { h4(); return nil }))

		if err := orm.Query[pmMyPerson](db).Create(ctx, &pmMyPerson{pmPerson{Name: "dino"}}); err != nil {
			t.Fatal(err)
		}
		djangotest.AssertEqual(t, output, []string{"MyPerson pre save", "MyPerson post save"})

		output = nil
		h5, h6 := handler("MyPersonProxy", "pre"), handler("MyPersonProxy", "post")
		t.Cleanup(orm.OnPreSave(func(context.Context, *pmMyPersonProxy) error { h5(); return nil }))
		t.Cleanup(orm.OnPostSave(func(context.Context, *pmMyPersonProxy) error { h6(); return nil }))
		if err := orm.Query[pmMyPersonProxy](db).Create(ctx, &pmMyPersonProxy{pmMyPerson{pmPerson{Name: "pebbles"}}}); err != nil {
			t.Fatal(err)
		}
		djangotest.AssertEqual(t, output, []string{"MyPersonProxy pre save", "MyPersonProxy post save"})
	})
}

// Ported from Django: tests/proxy_models/tests.py::ProxyModelTests.test_content_type
func TestProxyContentType(t *testing.T) {
	djangotest.EachDB(t, append([]any{contenttypes.App{}}, pmModels()...), func(t *testing.T, db *orm.DB) {
		ctype := func(instance any) contenttypes.ContentType {
			t.Helper()
			ct, err := contenttypes.GetForInstance(context.Background(), db, instance)
			if err != nil {
				t.Fatal(err)
			}
			return ct
		}
		djangotest.AssertEqual(t, ctype(&pmPerson{}), ctype(&pmOtherPerson{}))
	})
}

// Ported from Django: tests/proxy_models/tests.py::ProxyModelTests.test_user_proxy_models
func TestProxyUserProxyModels(t *testing.T) {
	djangotest.EachDB(t, pmModels(), func(t *testing.T, db *orm.DB) {
		// Django's MultiUserProxy proxies two proxies of User; a Go
		// struct that embeds both has the fields of User twice.
		pmCreate(t, db, &pmUser{Name: "Bruce"})
		djangotest.AssertQuerySetEqual(t, orm.DefaultQuery[pmUser](db), []string{"Bruce"}, pmName[pmUser])
		djangotest.AssertQuerySetEqual(t, orm.DefaultQuery[pmUserProxy](db), []string{"Bruce"}, pmName[pmUserProxy])
		djangotest.AssertQuerySetEqual(t, orm.DefaultQuery[pmUserProxyProxy](db), []string{"Bruce"}, pmName[pmUserProxyProxy])
	})
}

// Ported from Django: tests/proxy_models/tests.py::ProxyModelTests.test_proxy_for_model
// Ported from Django: tests/proxy_models/tests.py::ProxyModelTests.test_concrete_model
func TestProxyForModelAndConcreteModel(t *testing.T) {
	djangotest.EachDB(t, pmModels(), func(t *testing.T, db *orm.DB) {
		user, _ := db.Registry().ModelOf(pmUser{})
		userProxy, _ := db.Registry().ModelOf(pmUserProxy{})
		userProxyProxy, _ := db.Registry().ModelOf(pmUserProxyProxy{})
		djangotest.AssertEqual(t, userProxyProxy.ProxyFor(), userProxy)
		djangotest.AssertEqual(t, userProxyProxy.ConcreteModel(), user)
		djangotest.AssertEqual(t, userProxyProxy.Proxy(), true)
		djangotest.AssertEqual(t, user.Proxy(), false)
		djangotest.AssertEqual(t, user.ProxyFor() == nil, true)
		djangotest.AssertEqual(t, user.ConcreteModel(), user)
		djangotest.AssertEqual(t, userProxyProxy.Table(), user.Table())
	})
}

// Ported from Django: tests/proxy_models/tests.py::ProxyModelTests.test_proxy_delete
func TestProxyDelete(t *testing.T) {
	djangotest.EachDB(t, pmModels(), func(t *testing.T, db *orm.DB) {
		ctx := context.Background()
		pmCreate(t, db, &pmUser{Name: "Bruce"})
		u2 := pmCreate(t, db, &pmUserProxy{pmUser{Name: "George"}})
		qs := orm.DefaultQuery[pmUserProxy](db).OrderBy("id")
		djangotest.AssertQuerySetEqual(t, qs, []string{"Bruce", "George"}, pmName[pmUserProxy])
		if _, err := orm.Query[pmUserProxy](db).Filter("pk", u2.ID).Delete(ctx); err != nil {
			t.Fatal(err)
		}
		djangotest.AssertQuerySetEqual(t, qs, []string{"Bruce"}, pmName[pmUserProxy])
	})
}

// Ported from Django: tests/proxy_models/tests.py::ProxyModelTests.test_proxy_update
func TestProxyUpdate(t *testing.T) {
	djangotest.EachDB(t, pmModels(), func(t *testing.T, db *orm.DB) {
		ctx := context.Background()
		user := pmCreate(t, db, &pmUser{Name: "Bruce"})
		djangotest.AssertNumQueries(t, db, 1, func() {
			if _, err := orm.Query[pmUserProxy](db).Filter("id", user.ID).Update(ctx, "name", "George"); err != nil {
				t.Fatal(err)
			}
		})
		if err := orm.Query[pmUser](db).RefreshFromDB(ctx, user); err != nil {
			t.Fatal(err)
		}
		djangotest.AssertEqual(t, user.Name, "George")
	})
}

// Ported from Django: tests/proxy_models/tests.py::ProxyModelTests.test_select_related
func TestProxySelectRelated(t *testing.T) {
	djangotest.EachDB(t, pmModels(), func(t *testing.T, db *orm.DB) {
		ctx := context.Background()
		country := pmCreate(t, db, &pmCountry{Name: "Australia"})
		state := &pmState{Name: "New South Wales"}
		state.Country.SetPK(country.ID)
		pmCreate(t, db, state)

		stateName := func(s pmState) string { return s.Name }
		proxyName := func(s pmStateProxy) string { return s.Name }
		// Django's select_related() follows every foreign key; the Go
		// SelectRelated names them.
		djangotest.AssertQuerySetEqual(t, orm.Query[pmState](db).SelectRelated("country"), []string{"New South Wales"}, stateName)
		djangotest.AssertQuerySetEqual(t, orm.Query[pmStateProxy](db).SelectRelated("country"), []string{"New South Wales"}, proxyName)

		got, err := orm.Query[pmStateProxy](db).Get(ctx, "name", "New South Wales")
		if err != nil {
			t.Fatal(err)
		}
		djangotest.AssertEqual(t, got.Name, "New South Wales")

		got, err = orm.Query[pmStateProxy](db).SelectRelated("country").Get(ctx, "name", "New South Wales")
		if err != nil {
			t.Fatal(err)
		}
		djangotest.AssertEqual(t, got.Name, "New South Wales")
		djangotest.AssertNumQueries(t, db, 0, func() {
			c, err := got.Country.Fetch(ctx, db)
			if err != nil {
				t.Fatal(err)
			}
			djangotest.AssertEqual(t, c.Name, "Australia")
		})
	})
}

// Ported from Django: tests/proxy_models/tests.py::ProxyModelTests.test_filter_proxy_relation_reverse
func TestProxyFilterProxyRelationReverse(t *testing.T) {
	djangotest.EachDB(t, pmModels(), func(t *testing.T, db *orm.DB) {
		ctx := context.Background()
		tu := pmCreate(t, db, &pmTrackerUser{pmBaseUser: pmBaseUser{Name: "Contributor"}, Status: "contrib"})
		ptu, err := orm.Query[pmProxyTrackerUser](db).Get(ctx)
		if err != nil {
			t.Fatal(err)
		}
		issue := &pmIssue{}
		issue.Assignee.SetPK(tu.ID)
		pmCreate(t, db, issue)

		got, err := orm.Related[pmIssue](db, tu, "issues").Get(ctx)
		if err != nil {
			t.Fatal(err)
		}
		djangotest.AssertEqual(t, got.ID, issue.ID)
		got, err = orm.Related[pmIssue](db, &ptu, "issues").Get(ctx)
		if err != nil {
			t.Fatal(err)
		}
		djangotest.AssertEqual(t, got.ID, issue.ID)

		users, err := orm.Query[pmTrackerUser](db).Filter("issues", issue.ID).All(ctx)
		if err != nil {
			t.Fatal(err)
		}
		djangotest.AssertEqual(t, len(users), 1)
		djangotest.AssertEqual(t, users[0].ID, tu.ID)
		proxies, err := orm.Query[pmProxyTrackerUser](db).Filter("issues", issue.ID).All(ctx)
		if err != nil {
			t.Fatal(err)
		}
		djangotest.AssertEqual(t, len(proxies), 1)
		djangotest.AssertEqual(t, proxies[0].ID, ptu.ID)
	})
}

// Ported from Django: tests/proxy_models/tests.py::ProxyModelTests.test_proxy_bug
//
// Django compares the repr of each object, which names its class; the Go
// queryset returns the type it reads, so the test compares the summaries.
func TestProxyBug(t *testing.T) {
	djangotest.EachDB(t, pmModels(), func(t *testing.T, db *orm.DB) {
		contributor := pmCreate(t, db, &pmProxyTrackerUser{pmTrackerUser{
			pmBaseUser: pmBaseUser{Name: "Contributor"}, Status: "contrib",
		}})
		someone := pmCreate(t, db, &pmBaseUser{Name: "Someone"})
		bug := &pmBug{pmIssue: pmIssue{Summary: "fix this"}, Version: "1.1beta"}
		bug.Assignee.SetPK(contributor.ID)
		bug.Reporter.SetPK(someone.ID)
		pmCreate(t, db, bug)
		pcontributor := pmCreate(t, db, &pmProxyTrackerUser{pmTrackerUser{
			pmBaseUser: pmBaseUser{Name: "OtherContributor"}, Status: "proxy",
		}})
		improvement := &pmImprovement{pmIssue: pmIssue{Summary: "improve that"}, Version: "1.1beta"}
		improvement.Assignee.SetPK(contributor.ID)
		improvement.Reporter.SetPK(pcontributor.ID)
		improvement.AssociatedBug.SetPK(mustAll(t, orm.Query[pmProxyProxyBug](db))[0].ID)
		pmCreate(t, db, improvement)

		// Related field filter on proxy
		resp := mustGet(t, orm.Query[pmProxyBug](db), "version__icontains", "beta")
		djangotest.AssertEqual(t, resp.Summary, "fix this")

		// Select related + filter on proxy
		resp = mustGet(t, orm.Query[pmProxyBug](db).SelectRelated(), "version__icontains", "beta")
		djangotest.AssertEqual(t, resp.Summary, "fix this")

		// Proxy of proxy, select_related + filter
		pp := mustGet(t, orm.Query[pmProxyProxyBug](db).SelectRelated(), "version__icontains", "beta")
		djangotest.AssertEqual(t, pp.Summary, "fix this")

		// Select related + filter on a related proxy field
		imp := mustGet(t, orm.Query[pmProxyImprovement](db).SelectRelated(), "reporter__name__icontains", "butor")
		djangotest.AssertEqual(t, imp.Summary, "improve that")

		// Select related + filter on a related proxy of proxy field
		imp = mustGet(t, orm.Query[pmProxyImprovement](db).SelectRelated(), "associated_bug__summary__icontains", "fix")
		djangotest.AssertEqual(t, imp.Summary, "improve that")
	})
}

// pmMyPeopleFixture is Django's tests/proxy_models/fixtures/mypeople.json.
// The Go model names carry the prefix pm, so the model is
// proxy_models.pmmyperson.
const pmMyPeopleFixture = `[
    {
        "pk": 100,
        "model": "proxy_models.pmmyperson",
        "fields": {
            "name": "Elvis Presley"
        }
    }
]`

// Ported from Django: tests/proxy_models/tests.py::ProxyModelTests.test_proxy_load_from_fixture
//
// The loaddata command lives in the djangogo package, which imports orm. The
// test saves the objects of the fixture as loaddata does, through
// serializers.Deserialize.
func TestProxyLoadFromFixture(t *testing.T) {
	djangotest.EachDB(t, pmModels(), func(t *testing.T, db *orm.DB) {
		ctx := context.Background()
		for obj, err := range serializers.Deserialize(ctx, db, "json", strings.NewReader(pmMyPeopleFixture)) {
			if err != nil {
				t.Fatal(err)
			}
			if err := obj.Save(ctx, db); err != nil {
				t.Fatal(err)
			}
		}
		p, err := orm.Query[pmMyPerson](db).Get(ctx, "pk", 100)
		if err != nil {
			t.Fatal(err)
		}
		djangotest.AssertEqual(t, p.Name, "Elvis Presley")
	})
}

// Ported from Django: tests/proxy_models/tests.py::ProxyModelTests.test_select_related_only
func TestProxySelectRelatedOnly(t *testing.T) {
	djangotest.EachDB(t, pmModels(), func(t *testing.T, db *orm.DB) {
		ctx := context.Background()
		user := pmCreate(t, db, &pmProxyTrackerUser{pmTrackerUser{pmBaseUser: pmBaseUser{Name: "Joe Doe"}, Status: "test"}})
		issue := &pmIssue{Summary: "New issue"}
		issue.Assignee.SetPK(user.ID)
		pmCreate(t, db, issue)
		got, err := orm.Query[pmIssue](db).SelectRelated("assignee").Only("assignee__status").Get(ctx)
		if err != nil {
			t.Fatal(err)
		}
		djangotest.AssertEqual(t, got.ID, issue.ID)
	})
}

// No Go counterpart: tests/proxy_models/tests.py::ProxyModelTests.test_eq
// compares a MyPerson and a Person with ==, which Django's Model.__eq__
// defines through the concrete model; Go compares structs of two types as
// different values.

// Ported from Django: tests/proxy_models/tests.py::ProxyModelAdminTests.test_cascade_delete_proxy_model_admin_warning
// Ported from Django: tests/proxy_models/tests.py::ProxyModelAdminTests.test_delete_str_in_model_admin
func TestProxyModelAdmin(t *testing.T) {
	t.Skip("FIXME-PORT: Go: multi-table inheritance, Django: deletes a ProxyTrackerUser, whose TrackerUser is a multi-table child of BaseUser, through the admin")
}
