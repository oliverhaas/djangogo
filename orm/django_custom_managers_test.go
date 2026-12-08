package orm_test

import (
	"context"
	"strings"
	"testing"

	"github.com/oliverhaas/djangogo/contrib/contenttypes"
	"github.com/oliverhaas/djangogo/djangotest"
	"github.com/oliverhaas/djangogo/orm"
)

// cmPerson is Django's custom_managers.Person.
type cmPerson struct {
	ID                int64
	FirstName         string                           `orm:"max_length=30"`
	LastName          string                           `orm:"max_length=30"`
	Fun               bool                             `orm:"default=false"`
	FavoriteBook      orm.FK[cmBook]                   `orm:"null;on_delete=set_null;related_name=favorite_books"`
	FavoriteThingType orm.FK[contenttypes.ContentType] `orm:"null;on_delete=set_null"`
	FavoriteThingID   *int64                           `orm:"type=int"`
	FavoriteThing     contenttypes.GenericForeignKey   `orm:"ct_field=favorite_thing_type;fk_field=favorite_thing_id"`
}

// Meta declares the managers of cmPerson: objects, fun_people and
// boring_people, as Django's Person does.
func (cmPerson) Meta() orm.Meta {
	return orm.Meta{Managers: []orm.AnyManager{cmPeople, cmFunPeople, cmBoringPeople}}
}

// String returns the full name of the person.
func (p cmPerson) String() string { return p.FirstName + " " + p.LastName }

// cmPersonManager is Django's custom_managers.PersonManager: a plain manager
// with an extra method.
type cmPersonManager struct{ *orm.Manager[cmPerson] }

// FunPeople returns the fun people, Django's PersonManager.get_fun_people.
func (m cmPersonManager) FunPeople(db *orm.DB) *orm.QuerySet[cmPerson] {
	return m.Query(db).Filter("fun", true)
}

// cmFunPerson is Django's custom_managers.FunPerson. Django's fun field has
// default=True; the Go field has no default, because Create would replace an
// explicit false with it. The tests set fun on every row.
type cmFunPerson struct {
	ID                int64
	FirstName         string `orm:"max_length=30"`
	LastName          string `orm:"max_length=30"`
	Fun               bool
	FavoriteBook      orm.FK[cmBook]                   `orm:"null;on_delete=set_null;related_name=fun_people_favorite_books"`
	FavoriteThingType orm.FK[contenttypes.ContentType] `orm:"null;on_delete=set_null"`
	FavoriteThingID   *int64                           `orm:"type=int"`
	FavoriteThing     contenttypes.GenericForeignKey   `orm:"ct_field=favorite_thing_type;fk_field=favorite_thing_id"`
}

// Meta declares the only manager of cmFunPerson, objects, which holds the
// fun people, as Django's FunPerson does.
func (cmFunPerson) Meta() orm.Meta {
	return orm.Meta{Managers: []orm.AnyManager{cmFunPersonObjects}}
}

// cmBook is Django's custom_managers.Book.
type cmBook struct {
	ID                      int64
	Title                   string                                    `orm:"max_length=50"`
	Author                  string                                    `orm:"max_length=30"`
	IsPublished             bool                                      `orm:"default=false"`
	Authors                 orm.M2M[cmPerson]                         `orm:"related_name=books"`
	FunAuthors              orm.M2M[cmFunPerson]                      `orm:"related_name=books"`
	FavoriteThings          contenttypes.GenericRelation[cmPerson]    `orm:"content_type_field=favorite_thing_type;object_id_field=favorite_thing_id"`
	FunPeopleFavoriteThings contenttypes.GenericRelation[cmFunPerson] `orm:"content_type_field=favorite_thing_type;object_id_field=favorite_thing_id"`
}

// Meta declares the managers of cmBook, published_objects and
// annotated_objects, and makes annotated_objects the base manager, as
// Django's Book does.
func (cmBook) Meta() orm.Meta {
	return orm.Meta{
		Managers:    []orm.AnyManager{cmPublishedBooks, cmAnnotatedBooks},
		BaseManager: "annotated_objects",
	}
}

// cmCar is Django's custom_managers.Car.
type cmCar struct {
	ID       int64
	Name     string `orm:"max_length=10"`
	Mileage  int    `orm:"type=int"`
	TopSpeed int    `orm:"type=int"`
}

// Meta declares the managers of cmCar, cars and fast_cars, as Django's Car
// does.
func (cmCar) Meta() orm.Meta {
	return orm.Meta{Managers: []orm.AnyManager{cmCars, cmFastCars}}
}

// cmFastCarAsBase is Django's custom_managers.FastCarAsBase, a proxy of
// cmCar whose base manager is fast_cars.
type cmFastCarAsBase struct{ cmCar }

// Meta makes cmFastCarAsBase a proxy model with fast_cars as its base
// manager.
func (cmFastCarAsBase) Meta() orm.Meta { return orm.Meta{Proxy: true, BaseManager: "fast_cars"} }

// cmFastCarAsDefault is Django's custom_managers.FastCarAsDefault, a proxy
// of cmCar whose default manager is fast_cars.
type cmFastCarAsDefault struct{ cmCar }

// Meta makes cmFastCarAsDefault a proxy model with fast_cars as its default
// manager.
func (cmFastCarAsDefault) Meta() orm.Meta {
	return orm.Meta{Proxy: true, DefaultManager: "fast_cars"}
}

// cmRelatedModel is Django's custom_managers.RelatedModel.
type cmRelatedModel struct {
	ID   int64
	Name string `orm:"max_length=50"`
}

// cmRestrictedModel is Django's custom_managers.RestrictedModel.
type cmRestrictedModel struct {
	ID       int64
	Name     string                 `orm:"max_length=50"`
	IsPublic bool                   `orm:"default=false"`
	Related  orm.FK[cmRelatedModel] `orm:"on_delete=cascade"`
}

// Meta declares the managers of cmRestrictedModel: objects holds the public
// rows, plain_manager every row.
func (cmRestrictedModel) Meta() orm.Meta {
	return orm.Meta{Managers: []orm.AnyManager{cmRestricted, cmRestrictedPlain}}
}

// cmOneToOneRestrictedModel is Django's
// custom_managers.OneToOneRestrictedModel.
type cmOneToOneRestrictedModel struct {
	ID       int64
	Name     string                  `orm:"max_length=50"`
	IsPublic bool                    `orm:"default=false"`
	Related  orm.O2O[cmRelatedModel] `orm:"on_delete=cascade"`
}

// Meta declares the managers of cmOneToOneRestrictedModel, as
// cmRestrictedModel does.
func (cmOneToOneRestrictedModel) Meta() orm.Meta {
	return orm.Meta{Managers: []orm.AnyManager{cmO2ORestricted, cmO2ORestrictedPlain}}
}

// The managers of the models above.
var (
	cmPeople       = cmPersonManager{orm.NewManager[cmPerson]("objects", nil)}
	cmFunPeople    = orm.NewManager("fun_people", cmFunFilter[cmPerson])
	cmBoringPeople = orm.NewManager("boring_people", func(qs *orm.QuerySet[cmPerson]) *orm.QuerySet[cmPerson] {
		return qs.Filter("fun", false)
	})
	cmFunPersonObjects = orm.NewManager("objects", cmFunFilter[cmFunPerson])
	cmPublishedBooks   = orm.NewManager("published_objects", func(qs *orm.QuerySet[cmBook]) *orm.QuerySet[cmBook] {
		return qs.Filter("is_published", true)
	})
	cmAnnotatedBooks = orm.NewManager("annotated_objects", func(qs *orm.QuerySet[cmBook]) *orm.QuerySet[cmBook] {
		return qs.Annotate("favorite_avg", orm.Avg("favorite_books__favorite_thing_id"))
	})
	cmCars     = orm.NewManager[cmCar]("cars", nil)
	cmFastCars = orm.NewManager("fast_cars", func(qs *orm.QuerySet[cmCar]) *orm.QuerySet[cmCar] {
		return qs.Filter("top_speed__gt", 150)
	})
	cmRestricted         = orm.NewManager("objects", cmPublicFilter[cmRestrictedModel])
	cmRestrictedPlain    = orm.NewManager[cmRestrictedModel]("plain_manager", nil)
	cmO2ORestricted      = orm.NewManager("objects", cmPublicFilter[cmOneToOneRestrictedModel])
	cmO2ORestrictedPlain = orm.NewManager[cmOneToOneRestrictedModel]("plain_manager", nil)
)

// cmFunFilter restricts qs to the fun people, Django's FunPeopleManager.
func cmFunFilter[T any](qs *orm.QuerySet[T]) *orm.QuerySet[T] {
	return qs.Filter("fun", true)
}

// cmPublicFilter restricts qs to the public rows, Django's
// RestrictedManager.
func cmPublicFilter[T any](qs *orm.QuerySet[T]) *orm.QuerySet[T] {
	return qs.Filter("is_public", true)
}

// cmModels returns the models of Django's custom_managers test app.
func cmModels() []any {
	return []any{
		contenttypes.App{},
		djangotest.App("custom_managers",
			&cmPerson{},
			&cmFunPerson{},
			&cmBook{},
			&cmCar{},
			&cmFastCarAsBase{},
			&cmFastCarAsDefault{},
			&cmRelatedModel{},
			&cmRestrictedModel{},
			&cmOneToOneRestrictedModel{},
		),
	}
}

// cmFixture holds the rows of CustomManagerTests.setUpTestData.
type cmFixture struct {
	b1, b2     *cmBook
	p1, droopy *cmPerson
}

// cmSetUp creates the rows of CustomManagerTests.setUpTestData.
func cmSetUp(t *testing.T, db *orm.DB) cmFixture {
	t.Helper()
	ctx := context.Background()
	var fx cmFixture
	fx.b1 = &cmBook{Title: "How to program", Author: "Rodney Dangerfield", IsPublished: true}
	fx.b2 = &cmBook{Title: "How to be smart", Author: "Albert Einstein", IsPublished: false}
	for _, b := range []*cmBook{fx.b1, fx.b2} {
		if err := cmPublishedBooks.Query(db).Create(ctx, b); err != nil {
			t.Fatalf("Book.published_objects.create: %v", err)
		}
	}
	fx.p1 = cmCreatePerson(t, db, &cmPerson{FirstName: "Bugs", LastName: "Bunny", Fun: true})
	fx.droopy = cmCreatePerson(t, db, &cmPerson{FirstName: "Droopy", LastName: "Dog", Fun: false})
	return fx
}

// cmCreatePerson inserts p through Person.objects.
func cmCreatePerson(t *testing.T, db *orm.DB, p *cmPerson) *cmPerson {
	t.Helper()
	if err := cmPeople.Query(db).Create(context.Background(), p); err != nil {
		t.Fatalf("Person.objects.create: %v", err)
	}
	return p
}

// cmCreateFunPerson inserts p through FunPerson.objects.
func cmCreateFunPerson(t *testing.T, db *orm.DB, p *cmFunPerson) *cmFunPerson {
	t.Helper()
	if err := cmFunPersonObjects.Query(db).Create(context.Background(), p); err != nil {
		t.Fatalf("FunPerson.objects.create: %v", err)
	}
	return p
}

// cmFavoriteThing assigns thing to the generic foreign key favorite_thing of
// person, Django's favorite_thing=thing.
func cmFavoriteThing(t *testing.T, db *orm.DB, person, thing any) {
	t.Helper()
	if err := contenttypes.SetObject(context.Background(), db, person, "favorite_thing", thing); err != nil {
		t.Fatalf("set favorite_thing: %v", err)
	}
}

// cmFirstName returns the first name of a person.
func cmFirstName(p cmPerson) string { return p.FirstName }

// cmFunFirstName returns the first name of a fun person.
func cmFunFirstName(p cmFunPerson) string { return p.FirstName }

// cmTitle returns the title of a book.
func cmTitle(b cmBook) string { return b.Title }

// cmFavoriteBooks returns Django's b.favorite_books.
func cmFavoriteBooks(db *orm.DB, b *cmBook) *orm.RelatedManager[cmPerson] {
	return orm.RelatedSet[cmPerson](db, b, "favorite_books")
}

// cmFunPeopleFavoriteBooks returns Django's b.fun_people_favorite_books.
func cmFunPeopleFavoriteBooks(db *orm.DB, b *cmBook) *orm.RelatedManager[cmFunPerson] {
	return orm.RelatedSet[cmFunPerson](db, b, "fun_people_favorite_books")
}

// cmFavoriteThings returns Django's b.favorite_things.
func cmFavoriteThings(db *orm.DB, b *cmBook) *orm.GenericRelatedManager[cmPerson] {
	return orm.GenericSet[cmPerson](db, b, "favorite_things")
}

// cmFunPeopleFavoriteThings returns Django's b.fun_people_favorite_things.
func cmFunPeopleFavoriteThings(db *orm.DB, b *cmBook) *orm.GenericRelatedManager[cmFunPerson] {
	return orm.GenericSet[cmFunPerson](db, b, "fun_people_favorite_things")
}

// cmAuthors returns Django's b.authors.
func cmAuthors(db *orm.DB, b *cmBook) *orm.ManyManager[cmPerson] {
	return orm.Many[cmPerson](db, b, "authors")
}

// cmFunAuthors returns Django's b.fun_authors.
func cmFunAuthors(db *orm.DB, b *cmBook) *orm.ManyManager[cmFunPerson] {
	return orm.Many[cmFunPerson](db, b, "fun_authors")
}

// cmSave saves obj and fails the test when that fails.
func cmSave[T any](t *testing.T, db *orm.DB, obj *T) {
	t.Helper()
	if err := orm.Query[T](db).Save(context.Background(), obj); err != nil {
		t.Fatalf("save %T: %v", *obj, err)
	}
}

// cmCheck fails the test when err is not nil.
func cmCheck(t *testing.T, what string, err error) {
	t.Helper()
	if err != nil {
		t.Fatalf("%s: %v", what, err)
	}
}

// Ported from Django: tests/custom_managers/tests.py::CustomManagerTests.test_custom_manager_basic
func TestCustomManagerBasic(t *testing.T) {
	djangotest.EachDB(t, cmModels(), func(t *testing.T, db *orm.DB) {
		cmSetUp(t, db)
		djangotest.AssertQuerySetEqual(t, cmPeople.FunPeople(db), []string{"Bugs Bunny"}, cmPerson.String)
	})
}

// No Go counterpart: tests/custom_managers/tests.py::CustomManagerTests.test_queryset_copied_to_default,
// tests/custom_managers/tests.py::CustomManagerTests.test_manager_honors_queryset_only,
// tests/custom_managers/tests.py::CustomManagerTests.test_manager_use_queryset_methods,
// tests/custom_managers/tests.py::CustomManagerTests.test_init_args,
// tests/custom_managers/tests.py::CustomManagerTests.test_manager_attributes and
// tests/custom_managers/tests.py::CustomManagerTests.test_queryset_and_manager check
// Python's QuerySet.as_manager and Manager.from_queryset, which copy the
// methods of a QuerySet subclass onto a manager class. A Go queryset has no
// subclasses; a manager method is a method of a type that embeds the
// manager, as cmPersonManager.FunPeople shows.

// Ported from Django: tests/custom_managers/tests.py::CustomManagerTests.test_related_manager
//
// Django checks the class of the related managers. The Go test checks what
// that class does: droopy.books holds only the published books, because
// Book's default manager is published_objects, and b2.authors holds every
// author, because Person's default manager is the plain objects manager.
func TestCustomManagerRelatedManager(t *testing.T) {
	djangotest.EachDB(t, cmModels(), func(t *testing.T, db *orm.DB) {
		ctx := context.Background()
		fx := cmSetUp(t, db)
		books := orm.Many[cmBook](db, fx.droopy, "books")
		cmCheck(t, "droopy.books.add", books.Add(ctx, fx.b1, fx.b2))
		djangotest.AssertQuerySetEqual(t, books.QuerySet(), []string{"How to program"}, cmTitle)
		cmCheck(t, "b2.authors.add", cmAuthors(db, fx.b2).Add(ctx, fx.p1, fx.droopy))
		djangotest.AssertQuerySetEqual(t, cmAuthors(db, fx.b2).QuerySet(),
			[]string{"Bugs", "Droopy"}, cmFirstName, djangotest.Unordered())
	})
}

// No Go counterpart: tests/custom_managers/tests.py::CustomManagerTests.test_no_objects
// checks that a Python model with custom managers has no objects attribute.
// Go has no such attribute; Query[T] is the plain queryset of every model,
// and Model.Manager reports no manager named "objects" for such a model, as
// TestCustomManagerModelManagers checks.

// No Django test exists: Django checks the managers through model
// attributes. The test checks the managers that Model.Managers,
// Model.Manager, Model.DefaultManager and Model.BaseManager report.
func TestCustomManagerModelManagers(t *testing.T) {
	djangotest.EachDB(t, cmModels(), func(t *testing.T, db *orm.DB) {
		book, _ := db.Registry().ModelOf(cmBook{})
		names := make([]string, 0, 2)
		for _, mgr := range book.Managers() {
			names = append(names, mgr.Name())
		}
		djangotest.AssertEqual(t, names, []string{"published_objects", "annotated_objects"})
		_, ok := book.Manager("objects")
		djangotest.AssertEqual(t, ok, false)
		djangotest.AssertEqual(t, book.DefaultManager().Name(), "published_objects")
		djangotest.AssertEqual(t, book.BaseManager().Name(), "annotated_objects")

		related, _ := db.Registry().ModelOf(cmRelatedModel{})
		djangotest.AssertEqual(t, related.DefaultManager().Name(), "objects")
		djangotest.AssertEqual(t, related.BaseManager().Name(), "_base_manager")
		_, ok = related.Manager("objects")
		djangotest.AssertEqual(t, ok, true)
	})
}

// No Django test exists: Django raises ValueError for a default_manager_name
// or base_manager_name that names no manager when the model reads it. The
// test checks that registration rejects such names, a manager of another
// model, and two managers with one name.
func TestCustomManagerMetaErrors(t *testing.T) {
	cases := []struct {
		name  string
		model any
		want  string
	}{
		{"default", &cmBadDefault{}, `Meta.DefaultManager: no manager named "missing"`},
		{"base", &cmBadBase{}, `Meta.BaseManager: no manager named "missing"`},
		{"other model", &cmOtherModelManager{}, `manager "cars" is a manager of`},
		{"duplicate", &cmDuplicateManager{}, `duplicate manager name "objects"`},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			reg := orm.NewRegistry()
			if _, err := reg.Register(&cmCar{}); err != nil {
				t.Fatalf("register cmCar: %v", err)
			}
			_, err := reg.Register(tc.model)
			if err == nil || !strings.Contains(err.Error(), tc.want) {
				t.Fatalf("NewRegistry error = %v, want one with %q", err, tc.want)
			}
		})
	}
}

// cmBadDefault names a default manager that it does not declare.
type cmBadDefault struct{ ID int64 }

// Meta names the missing default manager.
func (cmBadDefault) Meta() orm.Meta { return orm.Meta{DefaultManager: "missing"} }

// cmBadBase names a base manager that it does not declare.
type cmBadBase struct{ ID int64 }

// Meta names the missing base manager.
func (cmBadBase) Meta() orm.Meta { return orm.Meta{BaseManager: "missing"} }

// cmOtherModelManager declares a manager of cmCar.
type cmOtherModelManager struct{ ID int64 }

// Meta declares the manager of the other model.
func (cmOtherModelManager) Meta() orm.Meta { return orm.Meta{Managers: []orm.AnyManager{cmCars}} }

// cmDuplicateManager declares two managers named objects.
type cmDuplicateManager struct{ ID int64 }

// Meta declares the two managers.
func (cmDuplicateManager) Meta() orm.Meta {
	return orm.Meta{Managers: []orm.AnyManager{
		orm.NewManager[cmDuplicateManager]("objects", nil),
		orm.NewManager[cmDuplicateManager]("objects", nil),
	}}
}

// Ported from Django: tests/custom_managers/tests.py::CustomManagerTests.test_filtering
func TestCustomManagerFiltering(t *testing.T) {
	djangotest.EachDB(t, cmModels(), func(t *testing.T, db *orm.DB) {
		cmSetUp(t, db)
		djangotest.AssertQuerySetEqual(t, cmPublishedBooks.Query(db), []string{"How to program"}, cmTitle)
	})
}

// Ported from Django: tests/custom_managers/tests.py::CustomManagerTests.test_fk_related_manager
func TestCustomManagerFKRelatedManager(t *testing.T) {
	djangotest.EachDB(t, cmModels(), func(t *testing.T, db *orm.DB) {
		fx := cmSetUp(t, db)
		for _, p := range []*cmPerson{
			{FirstName: "Bugs", LastName: "Bunny", Fun: true},
			{FirstName: "Droopy", LastName: "Dog", Fun: false},
		} {
			p.FavoriteBook.SetKey(fx.b1.ID)
			cmCreatePerson(t, db, p)
		}
		for _, p := range []*cmFunPerson{
			{FirstName: "Bugs", LastName: "Bunny", Fun: true},
			{FirstName: "Droopy", LastName: "Dog", Fun: false},
		} {
			p.FavoriteBook.SetKey(fx.b1.ID)
			cmCreateFunPerson(t, db, p)
		}

		djangotest.AssertQuerySetEqual(t, cmFavoriteBooks(db, fx.b1).OrderBy("first_name"),
			[]string{"Bugs", "Droopy"}, cmFirstName, djangotest.Unordered())
		djangotest.AssertQuerySetEqual(t, cmFunPeopleFavoriteBooks(db, fx.b1).QuerySet(),
			[]string{"Bugs"}, cmFunFirstName, djangotest.Unordered())
		djangotest.AssertQuerySetEqual(t, cmFavoriteBooks(db, fx.b1).WithManager("boring_people").QuerySet(),
			[]string{"Droopy"}, cmFirstName, djangotest.Unordered())
		djangotest.AssertQuerySetEqual(t, cmFavoriteBooks(db, fx.b1).WithManager("fun_people").QuerySet(),
			[]string{"Bugs"}, cmFirstName, djangotest.Unordered())
	})
}

// Ported from Django: tests/custom_managers/tests.py::CustomManagerTests.test_gfk_related_manager
func TestCustomManagerGFKRelatedManager(t *testing.T) {
	djangotest.EachDB(t, cmModels(), func(t *testing.T, db *orm.DB) {
		fx := cmSetUp(t, db)
		for _, p := range []*cmPerson{
			{FirstName: "Bugs", LastName: "Bunny", Fun: true},
			{FirstName: "Droopy", LastName: "Dog", Fun: false},
		} {
			cmFavoriteThing(t, db, p, fx.b1)
			cmCreatePerson(t, db, p)
		}
		for _, p := range []*cmFunPerson{
			{FirstName: "Bugs", LastName: "Bunny", Fun: true},
			{FirstName: "Droopy", LastName: "Dog", Fun: false},
		} {
			cmFavoriteThing(t, db, p, fx.b1)
			cmCreateFunPerson(t, db, p)
		}

		djangotest.AssertQuerySetEqual(t, cmFavoriteThings(db, fx.b1).QuerySet(),
			[]string{"Bugs", "Droopy"}, cmFirstName, djangotest.Unordered())
		djangotest.AssertQuerySetEqual(t, cmFunPeopleFavoriteThings(db, fx.b1).QuerySet(),
			[]string{"Bugs"}, cmFunFirstName, djangotest.Unordered())
		djangotest.AssertQuerySetEqual(t, cmFavoriteThings(db, fx.b1).WithManager("boring_people").QuerySet(),
			[]string{"Droopy"}, cmFirstName, djangotest.Unordered())
		djangotest.AssertQuerySetEqual(t, cmFavoriteThings(db, fx.b1).WithManager("fun_people").QuerySet(),
			[]string{"Bugs"}, cmFirstName, djangotest.Unordered())
	})
}

// Ported from Django: tests/custom_managers/tests.py::CustomManagerTests.test_m2m_related_manager
func TestCustomManagerM2MRelatedManager(t *testing.T) {
	djangotest.EachDB(t, cmModels(), func(t *testing.T, db *orm.DB) {
		ctx := context.Background()
		fx := cmSetUp(t, db)
		bugs := cmCreatePerson(t, db, &cmPerson{FirstName: "Bugs", LastName: "Bunny", Fun: true})
		cmCheck(t, "b1.authors.add", cmAuthors(db, fx.b1).Add(ctx, bugs))
		droopy := cmCreatePerson(t, db, &cmPerson{FirstName: "Droopy", LastName: "Dog", Fun: false})
		cmCheck(t, "b1.authors.add", cmAuthors(db, fx.b1).Add(ctx, droopy))
		funBugs := cmCreateFunPerson(t, db, &cmFunPerson{FirstName: "Bugs", LastName: "Bunny", Fun: true})
		cmCheck(t, "b1.fun_authors.add", cmFunAuthors(db, fx.b1).Add(ctx, funBugs))
		funDroopy := cmCreateFunPerson(t, db, &cmFunPerson{FirstName: "Droopy", LastName: "Dog", Fun: false})
		cmCheck(t, "b1.fun_authors.add", cmFunAuthors(db, fx.b1).Add(ctx, funDroopy))

		djangotest.AssertQuerySetEqual(t, cmAuthors(db, fx.b1).OrderBy("first_name"),
			[]string{"Bugs", "Droopy"}, cmFirstName, djangotest.Unordered())
		djangotest.AssertQuerySetEqual(t, cmFunAuthors(db, fx.b1).OrderBy("first_name"),
			[]string{"Bugs"}, cmFunFirstName, djangotest.Unordered())
		djangotest.AssertQuerySetEqual(t, cmAuthors(db, fx.b1).WithManager("boring_people").QuerySet(),
			[]string{"Droopy"}, cmFirstName, djangotest.Unordered())
		djangotest.AssertQuerySetEqual(t, cmAuthors(db, fx.b1).WithManager("fun_people").QuerySet(),
			[]string{"Bugs"}, cmFirstName, djangotest.Unordered())
	})
}

// No Django test exists: Django counts and checks the rows of a related
// manager whose class is not the plain Manager through its queryset. The test
// checks that Count and Exists of a many-to-many manager count only the rows
// of the manager.
func TestCustomManagerM2MCountExists(t *testing.T) {
	djangotest.EachDB(t, cmModels(), func(t *testing.T, db *orm.DB) {
		ctx := context.Background()
		fx := cmSetUp(t, db)
		funDroopy := cmCreateFunPerson(t, db, &cmFunPerson{FirstName: "Droopy", LastName: "Dog", Fun: false})
		cmCheck(t, "b1.fun_authors.add", cmFunAuthors(db, fx.b1).Add(ctx, funDroopy))

		n, err := cmFunAuthors(db, fx.b1).Count(ctx)
		cmCheck(t, "b1.fun_authors.count", err)
		djangotest.AssertEqual(t, n, int64(0))
		exists, err := cmFunAuthors(db, fx.b1).Exists(ctx)
		cmCheck(t, "b1.fun_authors.exists", err)
		djangotest.AssertEqual(t, exists, false)

		cmCheck(t, "b1.authors.add", cmAuthors(db, fx.b1).Add(ctx, fx.droopy))
		n, err = cmAuthors(db, fx.b1).Count(ctx)
		cmCheck(t, "b1.authors.count", err)
		djangotest.AssertEqual(t, n, int64(1))
		n, err = cmAuthors(db, fx.b1).WithManager("fun_people").Count(ctx)
		cmCheck(t, "b1.authors(manager=fun_people).count", err)
		djangotest.AssertEqual(t, n, int64(0))
	})
}

// cmRemovalThroughDefaultFKRelatedManager is
// CustomManagerTests.test_removal_through_default_fk_related_manager with its
// bulk argument.
func cmRemovalThroughDefaultFKRelatedManager(t *testing.T, db *orm.DB, bulk bool) {
	t.Helper()
	ctx := context.Background()
	fx := cmSetUp(t, db)
	bugs := &cmFunPerson{FirstName: "Bugs", LastName: "Bunny", Fun: true}
	bugs.FavoriteBook.SetKey(fx.b1.ID)
	cmCreateFunPerson(t, db, bugs)
	droopy := &cmFunPerson{FirstName: "Droopy", LastName: "Dog", Fun: false}
	droopy.FavoriteBook.SetKey(fx.b1.ID)
	cmCreateFunPerson(t, db, droopy)
	base := func() *orm.QuerySet[cmFunPerson] {
		return orm.BaseQuery[cmFunPerson](db).Filter("favorite_book", fx.b1.ID)
	}

	cmCheck(t, "remove", cmFunPeopleFavoriteBooks(db, fx.b1).RemoveWith(ctx, []*cmFunPerson{droopy}, orm.Bulk(bulk)))
	djangotest.AssertQuerySetEqual(t, base(), []string{"Bugs", "Droopy"}, cmFunFirstName, djangotest.Unordered())

	cmCheck(t, "remove", cmFunPeopleFavoriteBooks(db, fx.b1).RemoveWith(ctx, []*cmFunPerson{bugs}, orm.Bulk(bulk)))
	djangotest.AssertQuerySetEqual(t, base(), []string{"Droopy"}, cmFunFirstName, djangotest.Unordered())
	bugs.FavoriteBook.SetKey(fx.b1.ID)
	cmSave(t, db, bugs)

	cmCheck(t, "clear", cmFunPeopleFavoriteBooks(db, fx.b1).ClearWith(ctx, orm.Bulk(bulk)))
	djangotest.AssertQuerySetEqual(t, base(), []string{"Droopy"}, cmFunFirstName, djangotest.Unordered())
}

// Ported from Django: tests/custom_managers/tests.py::CustomManagerTests.test_removal_through_default_fk_related_manager
func TestCustomManagerRemovalThroughDefaultFKRelatedManager(t *testing.T) {
	djangotest.EachDB(t, cmModels(), func(t *testing.T, db *orm.DB) {
		cmRemovalThroughDefaultFKRelatedManager(t, db, true)
	})
}

// Ported from Django: tests/custom_managers/tests.py::CustomManagerTests.test_slow_removal_through_default_fk_related_manager
func TestCustomManagerSlowRemovalThroughDefaultFKRelatedManager(t *testing.T) {
	djangotest.EachDB(t, cmModels(), func(t *testing.T, db *orm.DB) {
		cmRemovalThroughDefaultFKRelatedManager(t, db, false)
	})
}

// cmRemovalThroughSpecifiedFKRelatedManager is
// CustomManagerTests.test_removal_through_specified_fk_related_manager with
// its bulk argument.
func cmRemovalThroughSpecifiedFKRelatedManager(t *testing.T, db *orm.DB, bulk bool) {
	t.Helper()
	ctx := context.Background()
	fx := cmSetUp(t, db)
	bugs := &cmPerson{FirstName: "Bugs", LastName: "Bunny", Fun: true}
	bugs.FavoriteBook.SetKey(fx.b1.ID)
	cmCreatePerson(t, db, bugs)
	droopy := &cmPerson{FirstName: "Droopy", LastName: "Dog", Fun: false}
	droopy.FavoriteBook.SetKey(fx.b1.ID)
	cmCreatePerson(t, db, droopy)
	with := func(name string) *orm.RelatedManager[cmPerson] {
		return cmFavoriteBooks(db, fx.b1).WithManager(name)
	}

	// The fun manager DOESN'T remove boring people.
	cmCheck(t, "remove", with("fun_people").RemoveWith(ctx, []*cmPerson{droopy}, orm.Bulk(bulk)))
	djangotest.AssertQuerySetEqual(t, with("boring_people").QuerySet(),
		[]string{"Droopy"}, cmFirstName, djangotest.Unordered())
	// The boring manager DOES remove boring people.
	cmCheck(t, "remove", with("boring_people").RemoveWith(ctx, []*cmPerson{droopy}, orm.Bulk(bulk)))
	djangotest.AssertQuerySetEqual(t, with("boring_people").QuerySet(),
		[]string{}, cmFirstName, djangotest.Unordered())
	droopy.FavoriteBook.SetKey(fx.b1.ID)
	cmSave(t, db, droopy)

	// The fun manager ONLY clears fun people.
	cmCheck(t, "clear", with("fun_people").ClearWith(ctx, orm.Bulk(bulk)))
	djangotest.AssertQuerySetEqual(t, with("boring_people").QuerySet(),
		[]string{"Droopy"}, cmFirstName, djangotest.Unordered())
	djangotest.AssertQuerySetEqual(t, with("fun_people").QuerySet(),
		[]string{}, cmFirstName, djangotest.Unordered())
}

// Ported from Django: tests/custom_managers/tests.py::CustomManagerTests.test_removal_through_specified_fk_related_manager
func TestCustomManagerRemovalThroughSpecifiedFKRelatedManager(t *testing.T) {
	djangotest.EachDB(t, cmModels(), func(t *testing.T, db *orm.DB) {
		cmRemovalThroughSpecifiedFKRelatedManager(t, db, true)
	})
}

// Ported from Django: tests/custom_managers/tests.py::CustomManagerTests.test_slow_removal_through_specified_fk_related_manager
func TestCustomManagerSlowRemovalThroughSpecifiedFKRelatedManager(t *testing.T) {
	djangotest.EachDB(t, cmModels(), func(t *testing.T, db *orm.DB) {
		cmRemovalThroughSpecifiedFKRelatedManager(t, db, false)
	})
}

// cmRemovalThroughDefaultGFKRelatedManager is
// CustomManagerTests.test_removal_through_default_gfk_related_manager with
// its bulk argument.
func cmRemovalThroughDefaultGFKRelatedManager(t *testing.T, db *orm.DB, bulk bool) {
	t.Helper()
	ctx := context.Background()
	fx := cmSetUp(t, db)
	bugs := &cmFunPerson{FirstName: "Bugs", LastName: "Bunny", Fun: true}
	cmFavoriteThing(t, db, bugs, fx.b1)
	cmCreateFunPerson(t, db, bugs)
	droopy := &cmFunPerson{FirstName: "Droopy", LastName: "Dog", Fun: false}
	cmFavoriteThing(t, db, droopy, fx.b1)
	cmCreateFunPerson(t, db, droopy)
	base := func() *orm.QuerySet[cmFunPerson] {
		return orm.BaseQuery[cmFunPerson](db).OrderBy("first_name").Filter("favorite_thing_id", fx.b1.ID)
	}

	cmCheck(t, "remove", cmFunPeopleFavoriteThings(db, fx.b1).RemoveWith(ctx, []*cmFunPerson{droopy}, orm.Bulk(bulk)))
	djangotest.AssertQuerySetEqual(t, base(), []string{"Bugs", "Droopy"}, cmFunFirstName, djangotest.Unordered())

	cmCheck(t, "remove", cmFunPeopleFavoriteThings(db, fx.b1).RemoveWith(ctx, []*cmFunPerson{bugs}, orm.Bulk(bulk)))
	djangotest.AssertQuerySetEqual(t, base(), []string{"Droopy"}, cmFunFirstName, djangotest.Unordered())
	bugs.FavoriteBook.SetKey(fx.b1.ID)
	cmSave(t, db, bugs)

	cmCheck(t, "clear", cmFunPeopleFavoriteThings(db, fx.b1).ClearWith(ctx, orm.Bulk(bulk)))
	djangotest.AssertQuerySetEqual(t, base(), []string{"Droopy"}, cmFunFirstName, djangotest.Unordered())
}

// Ported from Django: tests/custom_managers/tests.py::CustomManagerTests.test_removal_through_default_gfk_related_manager
func TestCustomManagerRemovalThroughDefaultGFKRelatedManager(t *testing.T) {
	djangotest.EachDB(t, cmModels(), func(t *testing.T, db *orm.DB) {
		cmRemovalThroughDefaultGFKRelatedManager(t, db, true)
	})
}

// Ported from Django: tests/custom_managers/tests.py::CustomManagerTests.test_slow_removal_through_default_gfk_related_manager
func TestCustomManagerSlowRemovalThroughDefaultGFKRelatedManager(t *testing.T) {
	djangotest.EachDB(t, cmModels(), func(t *testing.T, db *orm.DB) {
		cmRemovalThroughDefaultGFKRelatedManager(t, db, false)
	})
}

// cmRemovalThroughSpecifiedGFKRelatedManager is
// CustomManagerTests.test_removal_through_specified_gfk_related_manager with
// its bulk argument.
func cmRemovalThroughSpecifiedGFKRelatedManager(t *testing.T, db *orm.DB, bulk bool) {
	t.Helper()
	ctx := context.Background()
	fx := cmSetUp(t, db)
	bugs := &cmPerson{FirstName: "Bugs", LastName: "Bunny", Fun: true}
	cmFavoriteThing(t, db, bugs, fx.b1)
	cmCreatePerson(t, db, bugs)
	droopy := &cmPerson{FirstName: "Droopy", LastName: "Dog", Fun: false}
	cmFavoriteThing(t, db, droopy, fx.b1)
	cmCreatePerson(t, db, droopy)
	with := func(name string) *orm.GenericRelatedManager[cmPerson] {
		return cmFavoriteThings(db, fx.b1).WithManager(name)
	}

	// The fun manager DOESN'T remove boring people.
	cmCheck(t, "remove", with("fun_people").RemoveWith(ctx, []*cmPerson{droopy}, orm.Bulk(bulk)))
	djangotest.AssertQuerySetEqual(t, with("boring_people").QuerySet(),
		[]string{"Droopy"}, cmFirstName, djangotest.Unordered())

	// The boring manager DOES remove boring people.
	cmCheck(t, "remove", with("boring_people").RemoveWith(ctx, []*cmPerson{droopy}, orm.Bulk(bulk)))
	djangotest.AssertQuerySetEqual(t, with("boring_people").QuerySet(),
		[]string{}, cmFirstName, djangotest.Unordered())
	cmFavoriteThing(t, db, droopy, fx.b1)
	cmSave(t, db, droopy)

	// The fun manager ONLY clears fun people.
	cmCheck(t, "clear", with("fun_people").ClearWith(ctx, orm.Bulk(bulk)))
	djangotest.AssertQuerySetEqual(t, with("boring_people").QuerySet(),
		[]string{"Droopy"}, cmFirstName, djangotest.Unordered())
	djangotest.AssertQuerySetEqual(t, with("fun_people").QuerySet(),
		[]string{}, cmFirstName, djangotest.Unordered())
}

// Ported from Django: tests/custom_managers/tests.py::CustomManagerTests.test_removal_through_specified_gfk_related_manager
func TestCustomManagerRemovalThroughSpecifiedGFKRelatedManager(t *testing.T) {
	djangotest.EachDB(t, cmModels(), func(t *testing.T, db *orm.DB) {
		cmRemovalThroughSpecifiedGFKRelatedManager(t, db, true)
	})
}

// Ported from Django: tests/custom_managers/tests.py::CustomManagerTests.test_slow_removal_through_specified_gfk_related_manager
func TestCustomManagerSlowRemovalThroughSpecifiedGFKRelatedManager(t *testing.T) {
	djangotest.EachDB(t, cmModels(), func(t *testing.T, db *orm.DB) {
		cmRemovalThroughSpecifiedGFKRelatedManager(t, db, false)
	})
}

// Ported from Django: tests/custom_managers/tests.py::CustomManagerTests.test_removal_through_default_m2m_related_manager
//
// Django reads the rows of the through model of fun_authors. The Go test
// reads the fun people that a row of the through model relates to b1, which
// are the same rows, because the through model has rows of b1 only.
func TestCustomManagerRemovalThroughDefaultM2MRelatedManager(t *testing.T) {
	djangotest.EachDB(t, cmModels(), func(t *testing.T, db *orm.DB) {
		ctx := context.Background()
		fx := cmSetUp(t, db)
		bugs := cmCreateFunPerson(t, db, &cmFunPerson{FirstName: "Bugs", LastName: "Bunny", Fun: true})
		cmCheck(t, "add", cmFunAuthors(db, fx.b1).Add(ctx, bugs))
		droopy := cmCreateFunPerson(t, db, &cmFunPerson{FirstName: "Droopy", LastName: "Dog", Fun: false})
		cmCheck(t, "add", cmFunAuthors(db, fx.b1).Add(ctx, droopy))
		through := func() *orm.QuerySet[cmFunPerson] {
			return orm.Query[cmFunPerson](db).Filter("books", fx.b1.ID)
		}

		cmCheck(t, "remove", cmFunAuthors(db, fx.b1).Remove(ctx, droopy))
		djangotest.AssertQuerySetEqual(t, through(), []string{"Bugs", "Droopy"}, cmFunFirstName, djangotest.Unordered())

		cmCheck(t, "remove", cmFunAuthors(db, fx.b1).Remove(ctx, bugs))
		djangotest.AssertQuerySetEqual(t, through(), []string{"Droopy"}, cmFunFirstName, djangotest.Unordered())
		cmCheck(t, "add", cmFunAuthors(db, fx.b1).Add(ctx, bugs))

		cmCheck(t, "clear", cmFunAuthors(db, fx.b1).Clear(ctx))
		djangotest.AssertQuerySetEqual(t, through(), []string{"Droopy"}, cmFunFirstName, djangotest.Unordered())
	})
}

// Ported from Django: tests/custom_managers/tests.py::CustomManagerTests.test_removal_through_specified_m2m_related_manager
func TestCustomManagerRemovalThroughSpecifiedM2MRelatedManager(t *testing.T) {
	djangotest.EachDB(t, cmModels(), func(t *testing.T, db *orm.DB) {
		ctx := context.Background()
		fx := cmSetUp(t, db)
		bugs := cmCreatePerson(t, db, &cmPerson{FirstName: "Bugs", LastName: "Bunny", Fun: true})
		cmCheck(t, "add", cmAuthors(db, fx.b1).Add(ctx, bugs))
		droopy := cmCreatePerson(t, db, &cmPerson{FirstName: "Droopy", LastName: "Dog", Fun: false})
		cmCheck(t, "add", cmAuthors(db, fx.b1).Add(ctx, droopy))
		with := func(name string) *orm.ManyManager[cmPerson] {
			return cmAuthors(db, fx.b1).WithManager(name)
		}

		// The fun manager DOESN'T remove boring people.
		cmCheck(t, "remove", with("fun_people").Remove(ctx, droopy))
		djangotest.AssertQuerySetEqual(t, with("boring_people").QuerySet(),
			[]string{"Droopy"}, cmFirstName, djangotest.Unordered())

		// The boring manager DOES remove boring people.
		cmCheck(t, "remove", with("boring_people").Remove(ctx, droopy))
		djangotest.AssertQuerySetEqual(t, with("boring_people").QuerySet(),
			[]string{}, cmFirstName, djangotest.Unordered())
		cmCheck(t, "add", cmAuthors(db, fx.b1).Add(ctx, droopy))

		// The fun manager ONLY clears fun people.
		cmCheck(t, "clear", with("fun_people").Clear(ctx))
		djangotest.AssertQuerySetEqual(t, with("boring_people").QuerySet(),
			[]string{"Droopy"}, cmFirstName, djangotest.Unordered())
		djangotest.AssertQuerySetEqual(t, with("fun_people").QuerySet(),
			[]string{}, cmFirstName, djangotest.Unordered())
	})
}

// No Go counterpart: tests/custom_managers/tests.py::CustomManagerTests.test_deconstruct_default,
// tests/custom_managers/tests.py::CustomManagerTests.test_deconstruct_as_manager,
// tests/custom_managers/tests.py::CustomManagerTests.test_deconstruct_from_queryset and
// tests/custom_managers/tests.py::CustomManagerTests.test_deconstruct_from_queryset_failing
// check Manager.deconstruct, which
// Django's migrations use to serialize managers. djangogo migrations do not
// record managers.

// No Go counterpart: tests/custom_managers/tests.py::CustomManagerTests.test_abstract_model_with_custom_manager_name
// checks a manager of an abstract model next to a field named objects. A Go
// manager belongs to one model type, and a model that embeds an abstract
// model does not inherit its Meta managers.

// Ported from Django: tests/custom_managers/tests.py::TestCars.test_managers
func TestCustomManagerCars(t *testing.T) {
	djangotest.EachDB(t, cmModels(), func(t *testing.T, db *orm.DB) {
		ctx := context.Background()
		for _, car := range []*cmCar{
			{Name: "Corvette", Mileage: 21, TopSpeed: 180},
			{Name: "Neon", Mileage: 31, TopSpeed: 100},
		} {
			if err := cmCars.Query(db).Create(ctx, car); err != nil {
				t.Fatal(err)
			}
		}
		name := func(c cmCar) string { return c.Name }
		baseName := func(c cmFastCarAsBase) string { return c.Name }
		defaultName := func(c cmFastCarAsDefault) string { return c.Name }

		both := []string{"Corvette", "Neon"}
		djangotest.AssertQuerySetEqual(t, orm.DefaultQuery[cmCar](db).OrderBy("name"), both, name)
		djangotest.AssertQuerySetEqual(t, cmCars.Query(db).OrderBy("name"), both, name)
		// alternate manager
		djangotest.AssertQuerySetEqual(t, cmFastCars.Query(db), []string{"Corvette"}, name)
		// explicit default manager
		djangotest.AssertQuerySetEqual(t, orm.ManagerQuery[cmFastCarAsDefault](db, "cars").OrderBy("name"), both, defaultName)
		djangotest.AssertQuerySetEqual(t, orm.DefaultQuery[cmFastCarAsDefault](db), []string{"Corvette"}, defaultName)
		// explicit base manager
		djangotest.AssertQuerySetEqual(t, orm.ManagerQuery[cmFastCarAsBase](db, "cars").OrderBy("name"), both, baseName)
		djangotest.AssertQuerySetEqual(t, orm.BaseQuery[cmFastCarAsBase](db), []string{"Corvette"}, baseName)
	})
}

// No Django test exists: orm.ManagerQuery reports a manager name that the
// model does not have.
func TestCustomManagerManagerQueryUnknownName(t *testing.T) {
	djangotest.EachDB(t, cmModels(), func(t *testing.T, db *orm.DB) {
		_, err := orm.ManagerQuery[cmFastCarAsBase](db, "slow_cars").All(context.Background())
		assertErrorContains(t, err, `cmFastCarAsBase has no manager named "slow_cars"`)
	})
}

// Ported from Django: tests/custom_managers/tests.py::CustomManagersRegressTestCase.test_filtered_default_manager
func TestCustomManagerFilteredDefaultManager(t *testing.T) {
	djangotest.EachDB(t, cmModels(), func(t *testing.T, db *orm.DB) {
		related := create(t, db, &cmRelatedModel{Name: "xyzzy"})
		obj := &cmRestrictedModel{Name: "hidden"}
		obj.Related.SetKey(related.ID)
		cmCheck(t, "RestrictedModel.objects.create", cmRestricted.Query(db).Create(context.Background(), obj))
		obj.Name = "still hidden"
		cmSave(t, db, obj)

		// If the hidden object wasn't seen during the save process,
		// there would now be two objects in the database.
		djangotest.AssertEqual(t, mustCount(t, cmRestrictedPlain.Query(db)), int64(1))
	})
}

// Ported from Django: tests/custom_managers/tests.py::CustomManagersRegressTestCase.test_refresh_from_db_when_default_manager_filters
func TestCustomManagerRefreshFromDBWhenDefaultManagerFilters(t *testing.T) {
	djangotest.EachDB(t, cmModels(), func(t *testing.T, db *orm.DB) {
		ctx := context.Background()
		book := &cmBook{IsPublished: false}
		cmCheck(t, "Book._base_manager.create", orm.BaseQuery[cmBook](db).Create(ctx, book))
		_, err := orm.BaseQuery[cmBook](db).Filter("pk", book.ID).Update(ctx, "title", "Hi")
		cmCheck(t, "update", err)
		cmCheck(t, "refresh_from_db", orm.BaseQuery[cmBook](db).RefreshFromDB(ctx, book))
		djangotest.AssertEqual(t, book.Title, "Hi")
	})
}

// Ported from Django: tests/custom_managers/tests.py::CustomManagersRegressTestCase.test_save_clears_annotations_from_base_manager
func TestCustomManagerSaveClearsAnnotationsFromBaseManager(t *testing.T) {
	djangotest.EachDB(t, cmModels(), func(t *testing.T, db *orm.DB) {
		ctx := context.Background()
		model, _ := db.Registry().ModelOf(cmBook{})
		djangotest.AssertEqual(t, model.BaseManager().Name(), "annotated_objects")
		book := &cmBook{Title: "Hunting"}
		cmCheck(t, "Book.annotated_objects.create", cmAnnotatedBooks.Query(db).Create(ctx, book))
		one := int64(1)
		bugs := &cmPerson{FirstName: "Bugs", LastName: "Bunny", Fun: true, FavoriteThingID: &one}
		bugs.FavoriteBook.SetKey(book.ID)
		cmCreatePerson(t, db, bugs)
		first := func() orm.Annotated[cmBook] {
			t.Helper()
			rows, err := cmAnnotatedBooks.Query(db).OrderBy("pk").AllAnnotated(ctx)
			cmCheck(t, "Book.annotated_objects.first", err)
			if len(rows) == 0 {
				t.Fatal("Book.annotated_objects.first: no rows")
			}
			return rows[0]
		}
		got := first()
		// Annotation from the manager.
		djangotest.AssertEqual(t, got.Annotations["favorite_avg"], any(float64(1)))
		got.Object.Title = "New Hunting"
		cmSave(t, db, &got.Object)
		djangotest.AssertEqual(t, first().Object.Title, "New Hunting")
	})
}

// Ported from Django: tests/custom_managers/tests.py::CustomManagersRegressTestCase.test_delete_related_on_filtered_manager
func TestCustomManagerDeleteRelatedOnFilteredManager(t *testing.T) {
	djangotest.EachDB(t, cmModels(), func(t *testing.T, db *orm.DB) {
		ctx := context.Background()
		related := create(t, db, &cmRelatedModel{Name: "xyzzy"})
		for _, row := range []struct {
			name   string
			public bool
		}{{"one", true}, {"two", false}, {"three", false}} {
			obj := &cmRestrictedModel{Name: row.name, IsPublic: row.public}
			obj.Related.SetKey(related.ID)
			cmCheck(t, "RestrictedModel.objects.create", cmRestricted.Query(db).Create(ctx, obj))
		}

		obj, err := orm.Query[cmRelatedModel](db).Get(ctx, "name", "xyzzy")
		cmCheck(t, "RelatedModel.objects.get", err)
		_, err = orm.Query[cmRelatedModel](db).Filter("pk", obj.ID).Delete(ctx)
		cmCheck(t, "delete", err)

		// All of the RestrictedModel instances should have been
		// deleted, since they *all* pointed to the RelatedModel. If
		// the default manager is used, only the public one will be
		// deleted.
		djangotest.AssertEqual(t, len(mustAll(t, cmRestrictedPlain.Query(db))), 0)
	})
}

// Ported from Django: tests/custom_managers/tests.py::CustomManagersRegressTestCase.test_delete_one_to_one_manager
func TestCustomManagerDeleteOneToOneManager(t *testing.T) {
	djangotest.EachDB(t, cmModels(), func(t *testing.T, db *orm.DB) {
		ctx := context.Background()
		// The same test case as the last one, but for one-to-one
		// models, which are implemented slightly different internally,
		// so it's a different code path.
		obj := create(t, db, &cmRelatedModel{Name: "xyzzy"})
		o2o := &cmOneToOneRestrictedModel{Name: "foo", IsPublic: false}
		o2o.Related.SetKey(obj.ID)
		cmCheck(t, "OneToOneRestrictedModel.objects.create", cmO2ORestricted.Query(db).Create(ctx, o2o))
		got, err := orm.Query[cmRelatedModel](db).Get(ctx, "name", "xyzzy")
		cmCheck(t, "RelatedModel.objects.get", err)
		_, err = orm.Query[cmRelatedModel](db).Filter("pk", got.ID).Delete(ctx)
		cmCheck(t, "delete", err)
		djangotest.AssertEqual(t, len(mustAll(t, cmO2ORestrictedPlain.Query(db))), 0)
	})
}

// No Go counterpart: tests/custom_managers/tests.py::CustomManagersRegressTestCase.test_queryset_with_custom_init
// checks that BaseManager.get_queryset passes keyword arguments to a
// QuerySet subclass with its own __init__. A Go manager has no QuerySet
// subclass to construct.

// No Django test exists: Django's FK descriptor, reverse one-to-one
// descriptor and prefetch_related read the related rows through the base
// manager or the default manager. The test checks that FK.Fetch reads
// through the base manager and that PrefetchRelated of a reverse foreign key
// and of a many-to-many relation reads through the default manager.
func TestCustomManagerFetchAndPrefetch(t *testing.T) {
	djangotest.EachDB(t, cmModels(), func(t *testing.T, db *orm.DB) {
		ctx := context.Background()
		fx := cmSetUp(t, db)
		funDroopy := &cmFunPerson{FirstName: "Droopy", LastName: "Dog", Fun: false}
		funDroopy.FavoriteBook.SetKey(fx.b2.ID)
		cmCreateFunPerson(t, db, funDroopy)
		cmCheck(t, "add", cmFunAuthors(db, fx.b2).Add(ctx, funDroopy))

		// b2 is not published, but the base manager of Book holds it.
		book, err := funDroopy.FavoriteBook.Fetch(ctx, db)
		cmCheck(t, "favorite_book", err)
		djangotest.AssertEqual(t, book.Title, "How to be smart")

		books, err := orm.Query[cmBook](db).Filter("pk", fx.b2.ID).
			PrefetchRelated("fun_people_favorite_books", "fun_authors").All(ctx)
		cmCheck(t, "prefetch", err)
		djangotest.AssertEqual(t, len(books), 1)
		djangotest.AssertQuerySetEqual(t, cmFunPeopleFavoriteBooks(db, &books[0]).QuerySet(),
			[]string{}, cmFunFirstName)
		djangotest.AssertQuerySetEqual(t, cmFunAuthors(db, &books[0]).QuerySet(),
			[]string{}, cmFunFirstName)
		djangotest.AssertQuerySetEqual(t, cmFunPeopleFavoriteBooks(db, &books[0]).WithManager("objects").QuerySet(),
			[]string{}, cmFunFirstName)
	})
}
