// Package adminregistration_test ports Django's tests/admin_registration. It
// lives in its own package so that the models keep the names of Django's
// models, which the messages name.
//
// Go: Django's test_registration_with_star_star_options,
// test_star_star_overrides and test_iterable_registration have no
// counterpart, because the options of a ModelAdmin are the fields of its
// literal and Register takes one model. TestRegistrationDecorator tests the
// register decorator, which Go has no counterpart of, and
// test_composite_pk_model needs a composite primary key, which djangogo
// does not support.
package adminregistration_test

import "github.com/oliverhaas/djangogo/orm"

// Person is tests/admin_registration/models.py::Person.
type Person struct {
	ID   int64
	Name string `orm:"max_length=200"`
}

// Traveler is tests/admin_registration/models.py::Traveler, a multi-table
// child of Person.
type Traveler struct {
	Person `orm:"parent_link=person_ptr"`
}

// Location is tests/admin_registration/models.py::Location, an abstract
// base.
type Location struct{}

// Meta makes Location abstract.
func (Location) Meta() orm.Meta { return orm.Meta{Abstract: true} }

// Place is tests/admin_registration/models.py::Place.
type Place struct {
	ID int64
	Location
	Name string `orm:"max_length=200"`
}
