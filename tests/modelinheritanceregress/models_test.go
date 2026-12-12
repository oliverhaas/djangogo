// Package modelinheritanceregress_test ports Django's
// tests/model_inheritance_regress. It lives in its own package because the
// tests declare models with names that other tests use as well.
package modelinheritanceregress_test

import (
	"context"
	"time"

	"github.com/oliverhaas/djangogo/djangotest"
	"github.com/oliverhaas/djangogo/orm"
)

// Place is tests/model_inheritance_regress/models.py::Place. It embeds
// orm.RelCache, which keeps the restaurant that SelectRelated loads.
type Place struct {
	orm.RelCache
	ID      int64
	Name    string `orm:"max_length=50"`
	Address string `orm:"max_length=80"`
}

// Meta orders by name.
func (Place) Meta() orm.Meta { return orm.Meta{Ordering: []string{"name"}} }

// Restaurant is tests/model_inheritance_regress/models.py::Restaurant.
type Restaurant struct {
	Place
	ServesHotDogs bool `orm:"default=false"`
	ServesPizza   bool `orm:"default=false"`
}

// ItalianRestaurant is
// tests/model_inheritance_regress/models.py::ItalianRestaurant.
type ItalianRestaurant struct {
	Restaurant
	ServesGnocchi bool `orm:"default=false"`
}

// ParkingLot is tests/model_inheritance_regress/models.py::ParkingLot. Its
// parent link to Place is the explicit link parent.
type ParkingLot struct {
	Place    `orm:"parent_link=parent"`
	Capacity int64 `orm:"type=int"`
}

// ParkingLot3 is tests/model_inheritance_regress/models.py::ParkingLot3: the
// parent link parent is not its primary key.
type ParkingLot3 struct {
	Place      `orm:"parent_link=parent"`
	PrimaryKey int64 `orm:"pk"`
}

// ParkingLot4 is tests/model_inheritance_regress/models.py::ParkingLot4, an
// abstract base that declares the parent link parent.
type ParkingLot4 struct {
	Place `orm:"parent_link=parent"`
}

// Meta makes ParkingLot4 abstract.
func (ParkingLot4) Meta() orm.Meta { return orm.Meta{Abstract: true} }

// ParkingLot4A is tests/model_inheritance_regress/models.py::ParkingLot4A.
type ParkingLot4A struct{ ParkingLot4 }

// ParkingLot4B is tests/model_inheritance_regress/models.py::ParkingLot4B.
// Go has no order of bases, so it is ParkingLot4A under another name.
type ParkingLot4B struct{ ParkingLot4 }

// Supplier is tests/model_inheritance_regress/models.py::Supplier.
type Supplier struct {
	ID         int64
	Name       string             `orm:"max_length=50"`
	Restaurant orm.FK[Restaurant] `orm:"on_delete=cascade"`
}

// Wholesaler is tests/model_inheritance_regress/models.py::Wholesaler.
type Wholesaler struct {
	Supplier
	Retailer orm.FK[Supplier] `orm:"on_delete=cascade;related_name=wholesale_supplier"`
}

// Parent is tests/model_inheritance_regress/models.py::Parent.
type Parent struct {
	ID      int64
	Created time.Time
}

// Meta sets the default of created to the current time, Django's
// default=datetime.datetime.now.
func (Parent) Meta() orm.Meta {
	return orm.Meta{DefaultFunc: map[string]orm.ValueFunc{
		"created": func(context.Context) (any, error) { return time.Now(), nil },
	}}
}

// Child is tests/model_inheritance_regress/models.py::Child.
type Child struct {
	Parent
	Name string `orm:"max_length=10"`
}

// SelfRefParent is tests/model_inheritance_regress/models.py::SelfRefParent.
type SelfRefParent struct {
	ID         int64
	ParentData int64                 `orm:"type=int"`
	SelfData   orm.FK[SelfRefParent] `orm:"null;on_delete=set_null"`
}

// SelfRefChild is tests/model_inheritance_regress/models.py::SelfRefChild.
type SelfRefChild struct {
	SelfRefParent
	ChildData int64 `orm:"type=int"`
}

// Article is tests/model_inheritance_regress/models.py::Article.
type Article struct {
	ID       int64
	Headline string `orm:"max_length=100"`
	PubDate  time.Time
}

// Meta orders by publication date, newest first, then by headline.
func (Article) Meta() orm.Meta { return orm.Meta{Ordering: []string{"-pub_date", "headline"}} }

// ArticleWithAuthor is
// tests/model_inheritance_regress/models.py::ArticleWithAuthor.
type ArticleWithAuthor struct {
	Article
	Author string `orm:"max_length=100"`
}

// M2MBase is tests/model_inheritance_regress/models.py::M2MBase.
type M2MBase struct {
	ID       int64
	Articles orm.M2M[Article]
}

// M2MChild is tests/model_inheritance_regress/models.py::M2MChild.
type M2MChild struct {
	M2MBase
	Name string `orm:"max_length=50"`
}

// Evaluation is tests/model_inheritance_regress/models.py::Evaluation, an
// abstract base that embeds the concrete Article.
type Evaluation struct {
	Article
	Quality int64 `orm:"type=int"`
}

// Meta makes Evaluation abstract.
func (Evaluation) Meta() orm.Meta { return orm.Meta{Abstract: true} }

// QualityControl is tests/model_inheritance_regress/models.py::QualityControl.
type QualityControl struct {
	Evaluation
	Assignee string `orm:"max_length=50"`
}

// BaseM is tests/model_inheritance_regress/models.py::BaseM.
type BaseM struct {
	ID       int64
	BaseName string `orm:"max_length=100"`
}

// DerivedM is tests/model_inheritance_regress/models.py::DerivedM, a child
// with a primary key of its own.
type DerivedM struct {
	BaseM
	CustomPK    int64  `orm:"pk;type=int"`
	DerivedName string `orm:"max_length=100"`
}

// AuditBase is tests/model_inheritance_regress/models.py::AuditBase.
type AuditBase struct {
	PlannedDate orm.Date
}

// Meta makes AuditBase abstract and sets the plural verbose name.
func (AuditBase) Meta() orm.Meta { return orm.Meta{Abstract: true, VerboseNamePlural: "Audits"} }

// CertificationAudit is
// tests/model_inheritance_regress/models.py::CertificationAudit.
type CertificationAudit struct {
	AuditBase
}

// Meta extends the Meta of AuditBase, as Django's Meta(AuditBase.Meta).
func (CertificationAudit) Meta() orm.Meta {
	m := AuditBase{}.Meta()
	m.Abstract = true
	return m
}

// InternalCertificationAudit is
// tests/model_inheritance_regress/models.py::InternalCertificationAudit.
type InternalCertificationAudit struct {
	ID int64
	CertificationAudit
	AuditingDept string `orm:"max_length=20"`
}

// Person is tests/model_inheritance_regress/models.py::Person.
type Person struct {
	ID   int64
	Name string `orm:"max_length=100"`
}

// Meta orders by name.
func (Person) Meta() orm.Meta { return orm.Meta{Ordering: []string{"name"}} }

// Politician is tests/model_inheritance_regress/models.py::Politician.
type Politician struct {
	PoliticianID int64  `orm:"pk"`
	Title        string `orm:"max_length=50"`
}

// Congressman is tests/model_inheritance_regress/models.py::Congressman, a
// child of Person and Politician.
type Congressman struct {
	Person
	Politician
	State string `orm:"max_length=2"`
}

// Senator is tests/model_inheritance_regress/models.py::Senator.
type Senator struct{ Congressman }

// AbstractEvent is tests/model_inheritance_regress/models.py::AbstractEvent.
type AbstractEvent struct {
	Name      string          `orm:"max_length=100"`
	Attendees orm.M2M[Person] `orm:"related_name=%(class)s_set"`
}

// Meta makes AbstractEvent abstract and orders by name.
func (AbstractEvent) Meta() orm.Meta {
	return orm.Meta{Abstract: true, Ordering: []string{"name"}}
}

// BirthdayParty is tests/model_inheritance_regress/models.py::BirthdayParty.
type BirthdayParty struct {
	ID int64
	AbstractEvent
}

// BachelorParty is tests/model_inheritance_regress/models.py::BachelorParty.
type BachelorParty struct {
	ID int64
	AbstractEvent
}

// MessyBachelorParty is
// tests/model_inheritance_regress/models.py::MessyBachelorParty.
type MessyBachelorParty struct {
	BachelorParty
}

// SearchableLocation is
// tests/model_inheritance_regress/models.py::SearchableLocation.
type SearchableLocation struct {
	ID       int64
	Keywords string `orm:"max_length=255"`
}

// Station is tests/model_inheritance_regress/models.py::Station, an abstract
// base that embeds the concrete SearchableLocation.
type Station struct {
	SearchableLocation
	Name string `orm:"max_length=128"`
}

// Meta makes Station abstract.
func (Station) Meta() orm.Meta { return orm.Meta{Abstract: true} }

// BusStation is tests/model_inheritance_regress/models.py::BusStation.
type BusStation struct {
	Station
	Inbound bool `orm:"default=false"`
}

// TrainStation is tests/model_inheritance_regress/models.py::TrainStation.
type TrainStation struct {
	Station
	Zone int64 `orm:"type=int"`
}

// User is tests/model_inheritance_regress/models.py::User.
type User struct {
	ID       int64
	Username string `orm:"max_length=30;unique"`
}

// Profile is tests/model_inheritance_regress/models.py::Profile, a child
// with an automatic primary key of its own.
type Profile struct {
	User
	ProfileID int64  `orm:"pk"`
	Extra     string `orm:"max_length=30;blank"`
}

// regressModels is the registry of the ported model inheritance regression
// tests.
func regressModels() []any {
	return []any{djangotest.App("model_inheritance_regress",
		&Place{}, &Restaurant{}, &ItalianRestaurant{}, &ParkingLot{},
		&ParkingLot3{}, &ParkingLot4A{}, &ParkingLot4B{},
		&Supplier{}, &Wholesaler{}, &Parent{}, &Child{},
		&SelfRefParent{}, &SelfRefChild{}, &Article{}, &ArticleWithAuthor{},
		&M2MBase{}, &M2MChild{}, &QualityControl{}, &BaseM{}, &DerivedM{},
		&InternalCertificationAudit{}, &Person{}, &BirthdayParty{},
		&Politician{}, &Congressman{}, &Senator{},
		&BachelorParty{}, &MessyBachelorParty{}, &SearchableLocation{},
		&BusStation{}, &TrainStation{}, &User{}, &Profile{})}
}
