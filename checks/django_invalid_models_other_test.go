package checks_test

import (
	"encoding/json"
	"testing"

	"github.com/oliverhaas/djangogo/checks"
	"github.com/oliverhaas/djangogo/conf"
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
// Go: the registry refuses the model. The type= tags make the fields
// Django's IntegerField(primary_key=True); without them they are
// AutoFields, which MultipleAutoFieldsTests covers.
func TestOtherModelSinglePrimaryKey(t *testing.T) {
	type Model struct {
		Foo int64 `orm:"pk;type=int"`
		Bar int64 `orm:"pk;type=int"`
	}
	assertRegisterError(t, "the model cannot have more than one field with 'primary_key=True'", &Model{})
}

// Ported from Django: tests/invalid_models_tests/test_models.py::MultipleAutoFieldsTests.test_multiple_autofields
//
// Go: an integer field tagged pk without type= is an AutoField. The
// registry refuses the model.
func TestMultipleAutofields(t *testing.T) {
	type MultipleAutoFields struct {
		Auto1 int64 `orm:"pk"`
		Auto2 int64 `orm:"pk"`
	}
	assertRegisterError(t,
		"Model invalid_models_tests.MultipleAutoFields can't have more than one auto-generated field.",
		&MultipleAutoFields{})
}

// Ported from Django: tests/invalid_models_tests/test_models.py::JSONFieldTests.test_check_jsonfield
//
// Go: SQLite and PostgreSQL both support JSON fields, so no database
// reports models.E180.
func TestCheckJSONField(t *testing.T) {
	type Model struct {
		ID    int64
		Field json.RawMessage
	}
	reg := modelRegistry(t, invalidModelsApp, &Model{})
	for _, driver := range []string{conf.DriverSQLite, conf.DriverPostgres} {
		assertMessages(t, databaseMessages(reg, driver))
	}
}

// jsonRequired is the Model of
// JSONFieldTests.test_check_jsonfield_required_db_features.
type jsonRequired struct {
	ID    int64
	Field json.RawMessage
}

// Meta requires JSON fields.
func (jsonRequired) Meta() orm.Meta {
	return orm.Meta{RequiredDBFeatures: []orm.Feature{orm.FeatureJSONField}}
}

// Ported from Django: tests/invalid_models_tests/test_models.py::JSONFieldTests.test_check_jsonfield_required_db_features
func TestCheckJSONFieldRequiredDBFeatures(t *testing.T) {
	assertNoDatabaseMessages(t, modelRegistry(t, invalidModelsApp, &jsonRequired{}))
}

// No Go counterpart: tests/invalid_models_tests/test_custom_fields.py::CustomFieldTest.test_none_column
// declares a field whose db_type() is None, a field without a column. A Go
// field has no db_type() to override: its kind gives its column type.

// No Go counterpart: tests/invalid_models_tests/test_backend_specific.py::BackendSpecificChecksTests.test_check_field
// mocks the field checks of a database backend, check_field(). Django's
// SQLite and PostgreSQL backends have none; only MySQL and Oracle do.

// No Go counterpart: tests/invalid_models_tests/test_deprecated_fields.py::DeprecatedFieldsTests.test_IPAddressField_deprecated
// No Go counterpart: tests/invalid_models_tests/test_deprecated_fields.py::DeprecatedFieldsTests.test_CommaSeparatedIntegerField_deprecated
// No Go counterpart: tests/invalid_models_tests/test_deprecated_fields.py::DeprecatedFieldsTests.test_nullbooleanfield_deprecated
// No Go counterpart: tests/invalid_models_tests/test_deprecated_fields.py::DeprecatedFieldsTests.test_postgres_jsonfield_deprecated
// No Go counterpart: tests/invalid_models_tests/test_deprecated_fields.py::DeprecatedFieldsTests.test_postgres_ci_fields_deprecated
//
// Go: djangogo never had these field types, so there are no historical
// migrations that keep them.

// No Go counterpart: tests/invalid_models_tests/test_models.py::OtherModelTests.test_lazy_reference_checks
// checks references by name that never resolve. A Go relation names its
// model by type, which the compiler resolves; a through= name that names
// no registered model fails Resolve. Signals connect to a model type, and
// there is no lazy_model_operation.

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
//
// Go: the port checks every model, where Django's test checks ShippingMethod
// only. The two foreign keys of ShippingMethodPrice to Country get related
// names, as their reverse accessors clash otherwise (fields.E304).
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
		ToCountry   orm.FK[Country]        `orm:"on_delete=cascade;related_name=to_prices"`
		FromCountry orm.FK[Country]        `orm:"on_delete=cascade;related_name=from_prices"`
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

// Ported from Django: tests/invalid_models_tests/test_models.py::OtherModelTests.test_onetoone_with_explicit_parent_link_parent_model
func TestOtherModelOneToOneWithExplicitParentLinkParentModel(t *testing.T) {
	type Place struct {
		ID int64
	}
	type ParkingLot struct {
		Place      `orm:"parent_link=place"`
		OtherPlace orm.O2O[Place] `orm:"on_delete=cascade;related_name=other_parking"`
	}
	reg := modelRegistry(t, invalidModelsApp, &Place{}, &ParkingLot{})
	assertMessages(t, modelMessages(reg))
}
