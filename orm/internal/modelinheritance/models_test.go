// Package modelinheritance_test ports Django's tests/model_inheritance. It
// lives in its own package because the tests declare models with names that
// the orm tests use as well.
package modelinheritance_test

import (
	"github.com/oliverhaas/djangogo/djangotest"
	"github.com/oliverhaas/djangogo/orm"
)

// CommonInfo is tests/model_inheritance/models.py::CommonInfo, an abstract
// base.
type CommonInfo struct {
	Name string `orm:"max_length=50"`
	Age  int    `orm:"type=positive_int"`
}

// Meta makes CommonInfo abstract and orders by name.
func (CommonInfo) Meta() orm.Meta {
	return orm.Meta{Abstract: true, Ordering: []string{"name"}}
}

// String returns the name. Django's __str__ also writes the class name, which
// a method of the embedded struct cannot see.
func (c CommonInfo) String() string { return c.Name }

// Worker is tests/model_inheritance/models.py::Worker. It declares no Meta
// method and gets the one of CommonInfo.
type Worker struct {
	ID int64
	CommonInfo
	Job string `orm:"max_length=50"`
}

// Student is tests/model_inheritance/models.py::Student.
type Student struct {
	ID int64
	CommonInfo
	SchoolClass string `orm:"max_length=10"`
}

// Meta replaces the Meta of CommonInfo, Django's "class Meta: pass".
func (Student) Meta() orm.Meta { return orm.Meta{} }

// Post is tests/model_inheritance/models.py::Post.
type Post struct {
	ID    int64
	Title string `orm:"max_length=50"`
}

// Attachment is tests/model_inheritance/models.py::Attachment, an abstract
// base with a foreign key whose related names depend on the model.
type Attachment struct {
	Post    orm.FK[Post] `orm:"related_name=attached_%(class)s_set;related_query_name=attached_%(app_label)s_%(class)ss"`
	Content string       `orm:"type=text"`
}

// Meta makes Attachment abstract.
func (Attachment) Meta() orm.Meta { return orm.Meta{Abstract: true} }

// Comment is tests/model_inheritance/models.py::Comment.
type Comment struct {
	ID int64
	Attachment
	IsSpam bool
}

// Link is tests/model_inheritance/models.py::Link.
type Link struct {
	ID int64
	Attachment
	URL string `orm:"type=url"`
}

// Chef is tests/model_inheritance/models.py::Chef.
type Chef struct {
	ID   int64
	Name string `orm:"max_length=50"`
}

// Place is tests/model_inheritance/models.py::Place, the parent of the
// models below under multi-table inheritance.
type Place struct {
	orm.RelCache
	ID      int64
	Name    string `orm:"max_length=50"`
	Address string `orm:"max_length=80"`
}

// Rated is tests/model_inheritance/models.py::Rating, an abstract base. Go
// hides the field Rating of an embedded struct named Rating behind the
// struct itself, so the Go type has another name.
type Rated struct {
	Rating *int `orm:"null;blank"`
}

// Meta makes Rated abstract and orders by rating, descending.
func (Rated) Meta() orm.Meta {
	return orm.Meta{Abstract: true, Ordering: []string{"-rating"}}
}

// Restaurant is tests/model_inheritance/models.py::Restaurant, a child of
// Place.
type Restaurant struct {
	Place
	Rated
	ServesHotDogs bool
	ServesPizza   bool
	Chef          orm.FK[Chef] `orm:"null;blank;on_delete=set_null"`
}

// Meta is Django's "class Meta(Rating.Meta)" with a table name: it keeps the
// ordering of Rated.
func (Restaurant) Meta() orm.Meta {
	return orm.Meta{Table: "my_restaurant", Ordering: []string{"-rating"}}
}

// ItalianRestaurant is tests/model_inheritance/models.py::ItalianRestaurant,
// a child of Restaurant.
type ItalianRestaurant struct {
	Restaurant
	ServesGnocchi bool
}

// Supplier is tests/model_inheritance/models.py::Supplier.
type Supplier struct {
	Place
	Customers orm.M2M[Restaurant] `orm:"related_name=provider"`
}

// CustomSupplier is tests/model_inheritance/models.py::CustomSupplier.
type CustomSupplier struct {
	Supplier
}

// ParkingLot is tests/model_inheritance/models.py::ParkingLot. Its parent
// link to Place is the explicit link parent.
type ParkingLot struct {
	Place    `orm:"parent_link=parent"`
	MainSite orm.FK[Place] `orm:"related_name=lot;on_delete=cascade"`
}

// Title is tests/model_inheritance/models.py::Title.
type Title struct {
	ID    int64
	Title string `orm:"max_length=50"`
}

// Base is tests/model_inheritance/models.py::Base.
type Base struct {
	ID     int64
	Titles orm.M2M[Title]
}

// SubBase is tests/model_inheritance/models.py::SubBase, a child with a
// primary key of its own.
type SubBase struct {
	Base
	SubID int64 `orm:"pk;type=int"`
}

// GrandParent is tests/model_inheritance/models.py::GrandParent.
type GrandParent struct {
	ID        int64
	FirstName string        `orm:"max_length=80"`
	LastName  string        `orm:"max_length=80"`
	Email     string        `orm:"type=email;unique"`
	Place     orm.FK[Place] `orm:"null;related_name=+"`
}

// Meta orders by primary key, descending, for test_inherited_ordering_pk_desc.
func (GrandParent) Meta() orm.Meta {
	return orm.Meta{Ordering: []string{"-pk"}, UniqueTogether: [][]string{{"first_name", "last_name"}}}
}

// Parent is tests/model_inheritance/models.py::Parent.
type Parent struct{ GrandParent }

// Child is tests/model_inheritance/models.py::Child.
type Child struct{ Parent }

// GrandChild is tests/model_inheritance/models.py::GrandChild.
type GrandChild struct{ Child }

// ItalianRestaurantCommonParent is
// tests/model_inheritance/models.py::ItalianRestaurantCommonParent, a child
// of ItalianRestaurant and of Place, which ItalianRestaurant has as an
// ancestor. Its link to Place is the explicit link place_ptr_two.
type ItalianRestaurantCommonParent struct {
	ItalianRestaurant
	Place `orm:"parent_link=place_ptr_two"`
}

// CommonAncestor is tests/model_inheritance/models.py::CommonAncestor.
type CommonAncestor struct {
	ID int64 `orm:"pk;type=int;default=1"`
}

// FirstParent is tests/model_inheritance/models.py::FirstParent.
type FirstParent struct {
	CommonAncestor `orm:"parent_link=first_ancestor"`
}

// SecondParent is tests/model_inheritance/models.py::SecondParent.
type SecondParent struct {
	CommonAncestor `orm:"parent_link=second_ancestor"`
}

// CommonChild is tests/model_inheritance/models.py::CommonChild, a child of
// FirstParent and SecondParent, which have CommonAncestor as their parent.
type CommonChild struct {
	FirstParent
	SecondParent
}

// inheritanceModels is the registry of the ported model inheritance tests.
func inheritanceModels() []any {
	return []any{djangotest.App("model_inheritance",
		&Worker{}, &Student{}, &Post{}, &Comment{}, &Link{},
		&Chef{}, &Place{}, &Restaurant{}, &ItalianRestaurant{}, &Supplier{}, &CustomSupplier{}, &ParkingLot{},
		&Title{}, &Base{}, &SubBase{},
		&GrandParent{}, &Parent{}, &Child{}, &GrandChild{}, &ItalianRestaurantCommonParent{},
		&CommonAncestor{}, &FirstParent{}, &SecondParent{}, &CommonChild{})}
}
