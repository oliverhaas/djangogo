package checks_test

import (
	"testing"

	"github.com/oliverhaas/djangogo/checks"
	"github.com/oliverhaas/djangogo/orm"
)

// The tests in this file port the primary key, many-to-many and one-to-one
// tests of the OtherModelTests of Django's
// tests/invalid_models_tests/test_models.py.

// No Go counterpart: tests/invalid_models_tests/test_models.py::OtherModelTests.test_property_and_related_field_accessor_clash
// No Go counterpart: tests/invalid_models_tests/test_models.py::OtherModelTests.test_inherited_overriden_property_no_clash
//
// Go: a model reads the key of a relation from its FK field, not from an
// attribute that a property could replace, and a type cannot declare a
// method with the name of one of its fields (models.E025).

// No Go counterpart: tests/invalid_models_tests/test_models.py::OtherModelTests.test_onetoone_with_explicit_parent_link_parent_model
//
// Go: the embedded parent struct is the parent link; djangogo has no
// parent_link tag.

// Ported from Django: tests/invalid_models_tests/test_models.py::OtherModelTests.test_unique_primary_key
//
// Go: Code is the primary key, so ID is a plain field named id.
func TestOtherModelUniquePrimaryKey(t *testing.T) {
	type Model struct {
		Code string `orm:"pk;max_length=10"`
		ID   int64
	}
	reg := modelRegistry(t, invalidModelsApp, &Model{})
	assertMessages(t, modelMessages(reg), checks.Error(
		"'id' can only be used as a field name if the field also sets 'primary_key=True'.",
		checks.Obj(model(t, reg, &Model{})),
		checks.ID("models.E004"),
	))
}

// Ported from Django: tests/invalid_models_tests/test_models.py::OtherModelTests.test_single_primary_key
//
// Go: the registry refuses the model.
func TestOtherModelSinglePrimaryKey(t *testing.T) {
	type Model struct {
		Foo int64 `orm:"pk"`
		Bar int64 `orm:"pk"`
	}
	assertRegisterError(t, "the model cannot have more than one field with 'primary_key=True'", &Model{})
}

// Ported from Django: tests/invalid_models_tests/test_models.py::OtherModelTests.test_two_m2m_through_same_relationship
func TestOtherModelTwoM2MThroughSameRelationship(t *testing.T) {
	type Person struct {
		ID int64
	}
	type Group struct {
		ID        int64
		Primary   orm.M2M[Person] `orm:"through=Membership;related_name=primary"`
		Secondary orm.M2M[Person] `orm:"through=Membership;related_name=secondary"`
	}
	type Membership struct {
		ID     int64
		Person orm.FK[Person] `orm:"on_delete=cascade"`
		Group  orm.FK[Group]  `orm:"on_delete=cascade"`
	}
	reg := modelRegistry(t, invalidModelsApp, &Person{}, &Group{}, &Membership{})
	assertMessages(t, modelMessages(reg), checks.Error(
		"The model has two identical many-to-many relations through the intermediate model 'invalid_models_tests.Membership'.",
		checks.Obj(model(t, reg, &Group{})),
		checks.ID("models.E003"),
	))
}

// Ported from Django: tests/invalid_models_tests/test_models.py::OtherModelTests.test_two_m2m_through_same_model_with_different_through_fields
func TestOtherModelTwoM2MThroughSameModelWithDifferentThroughFields(t *testing.T) {
	type Country struct {
		ID int64
	}
	type ShippingMethod struct {
		ID            int64
		ToCountries   orm.M2M[Country] `orm:"through=ShippingMethodPrice;through_fields=method,to_country"`
		FromCountries orm.M2M[Country] `orm:"through=ShippingMethodPrice;through_fields=method,from_country;related_name=+"`
	}
	type ShippingMethodPrice struct {
		ID          int64
		Method      orm.FK[ShippingMethod] `orm:"on_delete=cascade"`
		ToCountry   orm.FK[Country]        `orm:"on_delete=cascade"`
		FromCountry orm.FK[Country]        `orm:"on_delete=cascade"`
	}
	reg := modelRegistry(t, invalidModelsApp, &Country{}, &ShippingMethod{}, &ShippingMethodPrice{})
	assertMessages(t, modelMessages(reg))
}

// Ported from Django: tests/invalid_models_tests/test_models.py::OtherModelTests.test_onetoone_with_parent_model
func TestOtherModelOneToOneWithParentModel(t *testing.T) {
	type Place struct {
		ID int64
	}
	type ParkingLot struct {
		Place
		OtherPlace orm.O2O[Place] `orm:"on_delete=cascade;related_name=other_parking"`
	}
	reg := modelRegistry(t, invalidModelsApp, &Place{}, &ParkingLot{})
	assertMessages(t, modelMessages(reg))
}
