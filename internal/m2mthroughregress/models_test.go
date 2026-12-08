// Package m2mthroughregress_test ports Django's tests/m2m_through_regress.
// It lives in its own package so that the models keep the names of Django's
// models, which the output of dumpdata shows.
package m2mthroughregress_test

import (
	"io/fs"
	"os"
	"path/filepath"

	"github.com/oliverhaas/djangogo/contrib/auth"
	"github.com/oliverhaas/djangogo/orm"
)

// Membership is tests/m2m_through_regress/models.py::Membership.
type Membership struct {
	ID     int64
	Person orm.FK[Person] `orm:"on_delete=cascade"`
	Group  orm.FK[Group]  `orm:"on_delete=cascade"`
	Price  int64          `orm:"default=100"`
}

// UserMembership is tests/m2m_through_regress/models.py::UserMembership,
// whose primary key has a column of its own name.
type UserMembership struct {
	ID    int64             `orm:"column=usermembership_id"`
	User  orm.FK[auth.User] `orm:"on_delete=cascade"`
	Group orm.FK[Group]     `orm:"on_delete=cascade"`
	Price int64             `orm:"default=100"`
}

// Person is tests/m2m_through_regress/models.py::Person.
type Person struct {
	orm.RelCache
	ID   int64
	Name string `orm:"max_length=128"`
}

// String returns the name, as Django's Person.__str__ does.
func (p Person) String() string { return p.Name }

// Group is tests/m2m_through_regress/models.py::Group.
type Group struct {
	ID          int64
	Name        string             `orm:"max_length=128"`
	Members     orm.M2M[Person]    `orm:"through=Membership"`
	UserMembers orm.M2M[auth.User] `orm:"through=UserMembership"`
}

// String returns the name, as Django's Group.__str__ does.
func (g Group) String() string { return g.Name }

// Car is tests/m2m_through_regress/models.py::Car, the target of the
// to_field of CarDriver.
type Car struct {
	ID      int64
	Make    *string         `orm:"max_length=20;unique;null"`
	Drivers orm.M2M[Driver] `orm:"through=CarDriver"`
}

// String returns the make, as Django's str(self.make) does.
func (c Car) String() string { return strOrNone(c.Make) }

// Driver is tests/m2m_through_regress/models.py::Driver.
type Driver struct {
	ID   int64
	Name *string `orm:"max_length=20;unique;null"`
}

// Meta orders drivers by name.
func (Driver) Meta() orm.Meta { return orm.Meta{Ordering: []string{"name"}} }

// String returns the name, as Django's str(self.name) does.
func (d Driver) String() string { return strOrNone(d.Name) }

// strOrNone returns *s, or "None" for a nil s, as Python's str() of None.
func strOrNone(s *string) string {
	if s == nil {
		return "None"
	}
	return *s
}

// CarDriver is tests/m2m_through_regress/models.py::CarDriver, whose
// foreign keys point at Car.make and Driver.name.
type CarDriver struct {
	ID     int64
	Car    orm.FK[Car]    `orm:"on_delete=cascade;to_field=make"`
	Driver orm.FK[Driver] `orm:"on_delete=cascade;to_field=name"`
}

// Event is tests/m2m_through_regress/models.py::Event, whose through models
// use multi-table inheritance.
type Event struct {
	orm.RelCache
	ID            int64
	Name          string          `orm:"max_length=50;unique"`
	People        orm.M2M[Person] `orm:"through=IndividualCompetitor"`
	SpecialPeople orm.M2M[Person] `orm:"through=ProxiedIndividualCompetitor;related_name=special_event_set"`
	Teams         orm.M2M[Group]  `orm:"through=CompetingTeam"`
}

// Competitor is tests/m2m_through_regress/models.py::Competitor.
type Competitor struct {
	ID    int64
	Event orm.FK[Event] `orm:"on_delete=cascade"`
}

// IndividualCompetitor is
// tests/m2m_through_regress/models.py::IndividualCompetitor, a child of
// Competitor.
type IndividualCompetitor struct {
	Competitor
	Person orm.FK[Person] `orm:"on_delete=cascade"`
}

// CompetingTeam is tests/m2m_through_regress/models.py::CompetingTeam, a
// child of Competitor.
type CompetingTeam struct {
	Competitor
	Team orm.FK[Group] `orm:"on_delete=cascade"`
}

// ProxiedIndividualCompetitor is
// tests/m2m_through_regress/models.py::ProxiedIndividualCompetitor, a proxy
// of IndividualCompetitor.
type ProxiedIndividualCompetitor struct{ IndividualCompetitor }

// Meta makes ProxiedIndividualCompetitor a proxy model.
func (ProxiedIndividualCompetitor) Meta() orm.Meta { return orm.Meta{Proxy: true} }

// m2mThroughRegressApp is the app m2m_through_regress of Django's tests.
type m2mThroughRegressApp struct{}

// Name returns "m2m_through_regress".
func (m2mThroughRegressApp) Name() string { return "m2m_through_regress" }

// Models returns the models of tests/m2m_through_regress/models.py in the
// order of the file, the order of dumpdata.
func (m2mThroughRegressApp) Models() []any {
	return []any{
		&Membership{}, &UserMembership{}, &Person{}, &Group{}, &Car{}, &Driver{},
		&CarDriver{}, &Event{}, &Competitor{}, &IndividualCompetitor{},
		&CompetingTeam{}, &ProxiedIndividualCompetitor{},
	}
}

// fixturesDir is the fixtures directory of the app, Django's
// tests/m2m_through_regress/fixtures.
var fixturesDir = func() string {
	dir, err := filepath.Abs(filepath.Join("testdata", "fixtures"))
	if err != nil {
		panic(err)
	}
	return dir
}()

// Fixtures returns the directory testdata/fixtures.
func (m2mThroughRegressApp) Fixtures() fs.FS { return os.DirFS(fixturesDir) }
