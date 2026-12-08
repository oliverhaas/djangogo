// Package fixturesregress_test ports Django's tests/fixtures_regress. It
// lives in its own package because the tests declare models with names that
// the tests of the djangogo package use as well.
package fixturesregress_test

import (
	"context"
	"fmt"
	"io/fs"
	"os"
	"strings"

	"github.com/oliverhaas/djangogo/contrib/auth"
	"github.com/oliverhaas/djangogo/orm"
)

// Animal is tests/fixtures_regress/models.py::Animal.
type Animal struct {
	ID        int64
	Name      string `orm:"max_length=150"`
	LatinName string `orm:"max_length=150"`
	Count     int
	Weight    float64
}

// specimens is the default manager of Animal, which Django names
// "specimens" instead of "objects".
var specimens = orm.NewManager("specimens", func(qs *orm.QuerySet[Animal]) *orm.QuerySet[Animal] {
	return qs
})

// Meta declares specimens as the only manager of Animal.
func (Animal) Meta() orm.Meta { return orm.Meta{Managers: []orm.AnyManager{specimens}} }

// String returns the name of the animal.
func (a Animal) String() string { return a.Name }

// Plant is tests/fixtures_regress/models.py::Plant.
type Plant struct {
	ID   int64
	Name string `orm:"max_length=150"`
}

// Meta names the table with an upper case letter, Django's regression test
// for #4057.
func (Plant) Meta() orm.Meta { return orm.Meta{Table: "Fixtures_regress_plant"} }

// Stuff is tests/fixtures_regress/models.py::Stuff.
type Stuff struct {
	ID    int64
	Name  *string           `orm:"max_length=20;null"`
	Owner orm.FK[auth.User] `orm:"null;on_delete=set_null"`
}

// Absolute is tests/fixtures_regress/models.py::Absolute.
type Absolute struct {
	ID   int64
	Name string `orm:"max_length=40"`
}

// Parent is tests/fixtures_regress/models.py::Parent.
type Parent struct {
	ID   int64
	Name string `orm:"max_length=10"`
}

// Meta orders Parent rows by id.
func (Parent) Meta() orm.Meta { return orm.Meta{Ordering: []string{"id"}} }

// Child is tests/fixtures_regress/models.py::Child, a child of Parent.
type Child struct {
	Parent
	Data string `orm:"max_length=10"`
}

// Channel is tests/fixtures_regress/models.py::Channel.
type Channel struct {
	ID   int64
	Name string `orm:"max_length=255"`
}

// Article is tests/fixtures_regress/models.py::Article.
type Article struct {
	ID       int64
	Title    string `orm:"max_length=255"`
	Channels orm.M2M[Channel]
}

// Meta orders Article rows by id.
func (Article) Meta() orm.Meta { return orm.Meta{Ordering: []string{"id"}} }

// SpecialArticle is tests/fixtures_regress/models.py::SpecialArticle, a child
// of a model with a many-to-many field.
type SpecialArticle struct {
	Article
}

// CommonFeature is tests/fixtures_regress/models.py::CommonFeature, an
// abstract child of Article.
type CommonFeature struct {
	Article
}

// Meta makes CommonFeature abstract.
func (CommonFeature) Meta() orm.Meta { return orm.Meta{Abstract: true} }

// Feature is tests/fixtures_regress/models.py::Feature, a child of Article
// through the abstract CommonFeature.
type Feature struct {
	CommonFeature
}

// Meta replaces the Meta of CommonFeature.
func (Feature) Meta() orm.Meta { return orm.Meta{} }

// Widget is tests/fixtures_regress/models.py::Widget.
type Widget struct {
	ID   int64
	Name string `orm:"max_length=255"`
}

// Meta orders Widget rows by name.
func (Widget) Meta() orm.Meta { return orm.Meta{Ordering: []string{"name"}} }

// String returns the name of the widget.
func (w Widget) String() string { return w.Name }

// WidgetProxy is tests/fixtures_regress/models.py::WidgetProxy.
type WidgetProxy struct{ Widget }

// Meta makes WidgetProxy a proxy.
func (WidgetProxy) Meta() orm.Meta { return orm.Meta{Proxy: true} }

// getByName looks up a row of T by its name, Django's
// TestManager.get_by_natural_key.
func getByName[T any](ctx context.Context, db *orm.DB, key []any) (any, error) {
	if len(key) != 1 {
		return nil, orm.ErrDoesNotExist
	}
	row, err := orm.Query[T](db).Get(ctx, "name", key[0])
	if err != nil {
		return nil, err
	}
	return &row, nil
}

// Store is tests/fixtures_regress/models.py::Store.
type Store struct {
	ID   int64
	Name string        `orm:"max_length=255;unique"`
	Main orm.FK[Store] `orm:"null;on_delete=set_null"`
}

// Meta orders Store rows by name.
func (Store) Meta() orm.Meta { return orm.Meta{Ordering: []string{"name"}} }

// String returns the name of the store.
func (s Store) String() string { return s.Name }

// NaturalKey returns the natural key (name,) of the store.
func (s Store) NaturalKey() []any { return []any{s.Name} }

// GetByNaturalKey looks up a store by its name.
func (*Store) GetByNaturalKey(ctx context.Context, db *orm.DB, key ...any) (any, error) {
	return getByName[Store](ctx, db, key)
}

// Person is tests/fixtures_regress/models.py::Person.
type Person struct {
	ID   int64
	Name string `orm:"max_length=255;unique"`
}

// Meta orders Person rows by name.
func (Person) Meta() orm.Meta { return orm.Meta{Ordering: []string{"name"}} }

// String returns the name of the person.
func (p Person) String() string { return p.Name }

// NaturalKey returns the natural key (name,) of the person.
func (p Person) NaturalKey() []any { return []any{p.Name} }

// NaturalKeyDependencies declares a dependency on Store, which Person does
// not have, to test the dependency resolution.
func (Person) NaturalKeyDependencies() []string { return []string{"fixtures_regress.store"} }

// GetByNaturalKey looks up a person by name.
func (*Person) GetByNaturalKey(ctx context.Context, db *orm.DB, key ...any) (any, error) {
	return getByName[Person](ctx, db, key)
}

// Book is tests/fixtures_regress/models.py::Book.
type Book struct {
	orm.RelCache
	ID     int64
	Name   string         `orm:"max_length=255"`
	Author orm.FK[Person] `orm:"on_delete=cascade"`
	Stores orm.M2M[Store]
}

// Meta orders Book rows by name.
func (Book) Meta() orm.Meta { return orm.Meta{Ordering: []string{"name"}} }

// repr returns Django's repr of the book, "<Book: name by author (available
// at stores)>", which reads the author and the stores.
func (b *Book) repr(ctx context.Context, db *orm.DB) (string, error) {
	author, err := b.Author.Fetch(ctx, db)
	if err != nil {
		return "", err
	}
	stores, err := orm.Many[Store](db, b, "stores").All(ctx)
	if err != nil {
		return "", err
	}
	names := make([]string, len(stores))
	for i, s := range stores {
		names[i] = s.Name
	}
	return fmt.Sprintf("<Book: %s by %s (available at %s)>", b.Name, author.Name, strings.Join(names, ", ")), nil
}

// NaturalKeyWithFKDependency is
// tests/fixtures_regress/models.py::NaturalKeyWithFKDependency.
type NaturalKeyWithFKDependency struct {
	orm.RelCache
	ID     int64
	Name   string         `orm:"max_length=255"`
	Author orm.FK[Person] `orm:"on_delete=cascade"`
}

// Meta makes name and author unique together.
func (NaturalKeyWithFKDependency) Meta() orm.Meta {
	return orm.Meta{UniqueTogether: [][]string{{"name", "author"}}}
}

// NaturalKeyContext returns the natural key (name, author name), which reads
// the author.
func (n NaturalKeyWithFKDependency) NaturalKeyContext(ctx context.Context, db *orm.DB) ([]any, error) {
	author, err := n.Author.Fetch(ctx, db)
	if err != nil {
		return nil, err
	}
	return append([]any{n.Name}, author.NaturalKey()...), nil
}

// NaturalKeyDependencies declares the dependency on Person.
func (NaturalKeyWithFKDependency) NaturalKeyDependencies() []string {
	return []string{"fixtures_regress.Person"}
}

// GetByNaturalKey looks up the row by name and author name, Django's
// NaturalKeyWithFKDependencyManager.
func (*NaturalKeyWithFKDependency) GetByNaturalKey(ctx context.Context, db *orm.DB, key ...any) (any, error) {
	if len(key) != 2 {
		return nil, orm.ErrDoesNotExist
	}
	row, err := orm.Query[NaturalKeyWithFKDependency](db).Get(ctx, "name", key[0], "author__name", key[1])
	if err != nil {
		return nil, err
	}
	return &row, nil
}

// getByData looks up a row of T by its data, Django's
// NKManager.get_by_natural_key.
func getByData[T any](ctx context.Context, db *orm.DB, key []any) (any, error) {
	if len(key) != 1 {
		return nil, orm.ErrDoesNotExist
	}
	row, err := orm.Query[T](db).Get(ctx, "data", key[0])
	if err != nil {
		return nil, err
	}
	return &row, nil
}

// NKChild is tests/fixtures_regress/models.py::NKChild, a child of Parent.
type NKChild struct {
	Parent
	Data string `orm:"max_length=10;unique"`
}

// NaturalKey returns the natural key (data,) of the child.
func (c NKChild) NaturalKey() []any { return []any{c.Data} }

// GetByNaturalKey looks up a child by its data.
func (*NKChild) GetByNaturalKey(ctx context.Context, db *orm.DB, key ...any) (any, error) {
	return getByData[NKChild](ctx, db, key)
}

// RefToNKChild is tests/fixtures_regress/models.py::RefToNKChild.
type RefToNKChild struct {
	orm.RelCache
	ID    int64
	Text  string           `orm:"max_length=10"`
	NkFk  orm.FK[NKChild]  `orm:"on_delete=cascade;related_name=ref_fks"`
	NkM2m orm.M2M[NKChild] `orm:"related_name=ref_m2ms"`
}

// circle is the shape of the models Circle1 to Circle6 and
// ExternalDependency: a unique name and the natural key (name,).
type circle struct {
	ID   int64
	Name string `orm:"max_length=255;unique"`
}

// Meta makes circle abstract.
func (circle) Meta() orm.Meta { return orm.Meta{Abstract: true} }

// NaturalKey returns the natural key (name,).
func (c circle) NaturalKey() []any { return []any{c.Name} }

// Circle1 is tests/fixtures_regress/models.py::Circle1.
type Circle1 struct{ circle }

// NaturalKeyDependencies declares the dependency on Circle2.
func (Circle1) NaturalKeyDependencies() []string { return []string{"fixtures_regress.circle2"} }

// Circle2 is tests/fixtures_regress/models.py::Circle2.
type Circle2 struct{ circle }

// NaturalKeyDependencies declares the dependency on Circle1.
func (Circle2) NaturalKeyDependencies() []string { return []string{"fixtures_regress.circle1"} }

// Circle3 is tests/fixtures_regress/models.py::Circle3.
type Circle3 struct{ circle }

// NaturalKeyDependencies declares the dependency of Circle3 on itself.
func (Circle3) NaturalKeyDependencies() []string { return []string{"fixtures_regress.circle3"} }

// Circle4 is tests/fixtures_regress/models.py::Circle4.
type Circle4 struct{ circle }

// NaturalKeyDependencies declares the dependency on Circle5.
func (Circle4) NaturalKeyDependencies() []string { return []string{"fixtures_regress.circle5"} }

// Circle5 is tests/fixtures_regress/models.py::Circle5.
type Circle5 struct{ circle }

// NaturalKeyDependencies declares the dependency on Circle6.
func (Circle5) NaturalKeyDependencies() []string { return []string{"fixtures_regress.circle6"} }

// Circle6 is tests/fixtures_regress/models.py::Circle6.
type Circle6 struct{ circle }

// NaturalKeyDependencies declares the dependency on Circle4.
func (Circle6) NaturalKeyDependencies() []string { return []string{"fixtures_regress.circle4"} }

// ExternalDependency is
// tests/fixtures_regress/models.py::ExternalDependency.
type ExternalDependency struct{ circle }

// NaturalKeyDependencies declares the dependency on Book.
func (ExternalDependency) NaturalKeyDependencies() []string {
	return []string{"fixtures_regress.book"}
}

// Thingy is tests/fixtures_regress/models.py::Thingy.
type Thingy struct {
	ID   int64
	Name string `orm:"max_length=255"`
}

// M2MToSelf is tests/fixtures_regress/models.py::M2MToSelf.
type M2MToSelf struct {
	ID     int64
	Parent orm.M2M[M2MToSelf] `orm:"blank"`
}

// BaseNKModel is tests/fixtures_regress/models.py::BaseNKModel, an abstract
// base with the natural key (data,).
type BaseNKModel struct {
	ID   int64
	Data string `orm:"max_length=20;unique"`
}

// Meta makes BaseNKModel abstract.
func (BaseNKModel) Meta() orm.Meta { return orm.Meta{Abstract: true} }

// String returns the data.
func (b BaseNKModel) String() string { return b.Data }

// NaturalKey returns the natural key (data,).
func (b BaseNKModel) NaturalKey() []any { return []any{b.Data} }

// M2MSimpleA is tests/fixtures_regress/models.py::M2MSimpleA.
type M2MSimpleA struct {
	BaseNKModel
	BSet orm.M2M[M2MSimpleB]
}

// GetByNaturalKey looks up a row by its data.
func (*M2MSimpleA) GetByNaturalKey(ctx context.Context, db *orm.DB, key ...any) (any, error) {
	return getByData[M2MSimpleA](ctx, db, key)
}

// M2MSimpleB is tests/fixtures_regress/models.py::M2MSimpleB.
type M2MSimpleB struct{ BaseNKModel }

// GetByNaturalKey looks up a row by its data.
func (*M2MSimpleB) GetByNaturalKey(ctx context.Context, db *orm.DB, key ...any) (any, error) {
	return getByData[M2MSimpleB](ctx, db, key)
}

// M2MSimpleCircularA is tests/fixtures_regress/models.py::M2MSimpleCircularA.
type M2MSimpleCircularA struct {
	BaseNKModel
	BSet orm.M2M[M2MSimpleCircularB]
}

// M2MSimpleCircularB is tests/fixtures_regress/models.py::M2MSimpleCircularB.
type M2MSimpleCircularB struct {
	BaseNKModel
	ASet orm.M2M[M2MSimpleCircularA]
}

// M2MComplexA is tests/fixtures_regress/models.py::M2MComplexA.
type M2MComplexA struct {
	BaseNKModel
	BSet orm.M2M[M2MComplexB] `orm:"through=M2MThroughAB"`
}

// M2MComplexB is tests/fixtures_regress/models.py::M2MComplexB.
type M2MComplexB struct{ BaseNKModel }

// M2MThroughAB is tests/fixtures_regress/models.py::M2MThroughAB.
type M2MThroughAB struct {
	BaseNKModel
	A orm.FK[M2MComplexA] `orm:"on_delete=cascade"`
	B orm.FK[M2MComplexB] `orm:"on_delete=cascade"`
}

// M2MComplexCircular1A is
// tests/fixtures_regress/models.py::M2MComplexCircular1A.
type M2MComplexCircular1A struct {
	BaseNKModel
	BSet orm.M2M[M2MComplexCircular1B] `orm:"through=M2MCircular1ThroughAB"`
}

// M2MComplexCircular1B is
// tests/fixtures_regress/models.py::M2MComplexCircular1B.
type M2MComplexCircular1B struct {
	BaseNKModel
	CSet orm.M2M[M2MComplexCircular1C] `orm:"through=M2MCircular1ThroughBC"`
}

// M2MComplexCircular1C is
// tests/fixtures_regress/models.py::M2MComplexCircular1C.
type M2MComplexCircular1C struct {
	BaseNKModel
	ASet orm.M2M[M2MComplexCircular1A] `orm:"through=M2MCircular1ThroughCA"`
}

// M2MCircular1ThroughAB is
// tests/fixtures_regress/models.py::M2MCircular1ThroughAB.
type M2MCircular1ThroughAB struct {
	BaseNKModel
	A orm.FK[M2MComplexCircular1A] `orm:"on_delete=cascade"`
	B orm.FK[M2MComplexCircular1B] `orm:"on_delete=cascade"`
}

// M2MCircular1ThroughBC is
// tests/fixtures_regress/models.py::M2MCircular1ThroughBC.
type M2MCircular1ThroughBC struct {
	BaseNKModel
	B orm.FK[M2MComplexCircular1B] `orm:"on_delete=cascade"`
	C orm.FK[M2MComplexCircular1C] `orm:"on_delete=cascade"`
}

// M2MCircular1ThroughCA is
// tests/fixtures_regress/models.py::M2MCircular1ThroughCA.
type M2MCircular1ThroughCA struct {
	BaseNKModel
	C orm.FK[M2MComplexCircular1C] `orm:"on_delete=cascade"`
	A orm.FK[M2MComplexCircular1A] `orm:"on_delete=cascade"`
}

// M2MComplexCircular2A is
// tests/fixtures_regress/models.py::M2MComplexCircular2A.
type M2MComplexCircular2A struct {
	BaseNKModel
	BSet orm.M2M[M2MComplexCircular2B] `orm:"through=M2MCircular2ThroughAB"`
}

// M2MComplexCircular2B is
// tests/fixtures_regress/models.py::M2MComplexCircular2B.
type M2MComplexCircular2B struct{ BaseNKModel }

// NaturalKeyDependencies fakes a dependency on M2MComplexCircular2A for a
// circularity.
func (M2MComplexCircular2B) NaturalKeyDependencies() []string {
	return []string{"fixtures_regress.M2MComplexCircular2A"}
}

// M2MCircular2ThroughAB is
// tests/fixtures_regress/models.py::M2MCircular2ThroughAB.
type M2MCircular2ThroughAB struct {
	BaseNKModel
	A orm.FK[M2MComplexCircular2A] `orm:"on_delete=cascade"`
	B orm.FK[M2MComplexCircular2B] `orm:"on_delete=cascade"`
}

// fixturesRegressApp is the app fixtures_regress of Django's tests.
type fixturesRegressApp struct{}

// Name returns "fixtures_regress".
func (fixturesRegressApp) Name() string { return "fixtures_regress" }

// Models returns the models of tests/fixtures_regress/models.py.
func (fixturesRegressApp) Models() []any {
	return []any{
		&Animal{}, &Plant{}, &Stuff{}, &Absolute{}, &Parent{}, &Child{},
		&Channel{}, &Article{}, &SpecialArticle{}, &Feature{}, &Widget{},
		&WidgetProxy{}, &Store{}, &Person{}, &Book{},
		&NaturalKeyWithFKDependency{}, &NKChild{}, &RefToNKChild{},
		&Circle1{}, &Circle2{}, &Circle3{}, &Circle4{}, &Circle5{},
		&Circle6{}, &ExternalDependency{}, &Thingy{}, &M2MToSelf{},
		&M2MSimpleA{}, &M2MSimpleB{}, &M2MSimpleCircularA{},
		&M2MSimpleCircularB{}, &M2MComplexA{}, &M2MComplexB{},
		&M2MThroughAB{}, &M2MComplexCircular1A{}, &M2MComplexCircular1B{},
		&M2MComplexCircular1C{}, &M2MCircular1ThroughAB{},
		&M2MCircular1ThroughBC{}, &M2MCircular1ThroughCA{},
		&M2MComplexCircular2A{}, &M2MComplexCircular2B{},
		&M2MCircular2ThroughAB{},
	}
}

// Fixtures returns the directory testdata/fixtures, the fixtures directory
// of the app.
func (fixturesRegressApp) Fixtures() fs.FS { return os.DirFS(fixturesDir) }
