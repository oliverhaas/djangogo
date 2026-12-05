package checks_test

import (
	"testing"

	"github.com/oliverhaas/djangogo/checks"
	"github.com/oliverhaas/djangogo/orm"
)

// The tests in this file port the ShadowingFieldsTests of Django's
// tests/invalid_models_tests/test_models.py. The registry refuses a field
// that clashes with a field of the model or of its ancestors; check reports
// a field that clashes with a reverse relation of an ancestor.

// Ported from Django: tests/invalid_models_tests/test_models.py::ShadowingFieldsTests.test_multiinheritance_clash
func TestShadowingMultiinheritanceClash(t *testing.T) {
	type Mother struct {
		ID    int64
		Clash int64 `orm:"type=int"`
	}
	type Father struct {
		ID    int64
		Clash int64 `orm:"type=int"`
	}
	// Here we have two clashes: id (automatic field) and clash, because
	// both parents define these fields.
	type Child struct {
		Mother
		Father
	}
	reg := modelRegistry(t, invalidModelsApp, &Mother{}, &Father{}, &Child{})
	child := model(t, reg, &Child{})
	assertMessages(t, modelMessages(reg),
		checks.Error(
			"The field 'id' from parent model 'invalid_models_tests.mother' clashes with the field 'id' "+
				"from parent model 'invalid_models_tests.father'.",
			checks.Obj(child),
			checks.ID("models.E005"),
		),
		checks.Error(
			"The field 'clash' from parent model 'invalid_models_tests.mother' clashes with the field 'clash' "+
				"from parent model 'invalid_models_tests.father'.",
			checks.Obj(child),
			checks.ID("models.E005"),
		),
	)
}

// Ported from Django: tests/invalid_models_tests/test_models.py::ShadowingFieldsTests.test_diamond_mti_common_parent
func TestShadowingDiamondMTICommonParent(t *testing.T) {
	type GrandParent struct {
		ID int64
	}
	type Parent struct{ GrandParent }
	type Child struct{ Parent }
	type MTICommonParentModel struct {
		Child
		GrandParent
	}
	reg := modelRegistry(t, invalidModelsApp, &GrandParent{}, &Parent{}, &Child{}, &MTICommonParentModel{})
	assertMessages(t, modelMessages(reg), checks.Error(
		"The field 'grandparent_ptr' clashes with the field 'grandparent_ptr' from model 'invalid_models_tests.parent'.",
		checks.Obj(model(t, reg, &MTICommonParentModel{})),
		checks.ID("models.E006"),
	))
}

// Ported from Django: tests/invalid_models_tests/test_models.py::ShadowingFieldsTests.test_field_name_clash_with_child_accessor
func TestShadowingFieldNameClashWithChildAccessor(t *testing.T) {
	type Parent struct {
		ID int64
	}
	type Child struct {
		Parent
		Child string `orm:"max_length=100"`
	}
	reg := modelRegistry(t, invalidModelsApp, &Parent{}, &Child{})
	assertMessages(t, modelMessages(reg), checks.Error(
		"The field 'child' clashes with the field 'child' from model 'invalid_models_tests.parent'.",
		checks.Obj("invalid_models_tests.Child.child"),
		checks.ID("models.E006"),
	))
}

// Ported from Django: tests/invalid_models_tests/test_models.py::ShadowingFieldsTests.test_field_name_clash_with_m2m_through
//
// Go: the registry refuses Child.
func TestShadowingFieldNameClashWithM2MThrough(t *testing.T) {
	type Parent struct {
		ID      int64
		ClashID int64
	}
	type Child struct {
		Parent
		Clash orm.FK[Child] `orm:"on_delete=cascade"`
	}
	type Model struct {
		ID      int64
		Parents orm.M2M[Parent] `orm:"through=Through;through_fields=parent,model"`
	}
	type Through struct {
		ID     int64
		Parent orm.FK[Parent] `orm:"on_delete=cascade"`
		Model  orm.FK[Model]  `orm:"on_delete=cascade"`
	}
	assertRegisterError(t,
		"the field 'clash' clashes with the field 'clash_id' from model 'invalid_models_tests.parent'",
		&Parent{}, &Model{}, &Through{}, &Child{})
}

// Ported from Django: tests/invalid_models_tests/test_models.py::ShadowingFieldsTests.test_inheritance_clash
//
// Go: the registry refuses Child. FId gives the attribute name f_id.
func TestShadowingInheritanceClash(t *testing.T) {
	type Parent struct {
		ID  int64
		FId int64 //nolint:revive // The attribute name is f_id.
	}
	// Target's f_id does not clash.
	type Target struct {
		ID  int64
		FId int64 //nolint:revive // The attribute name is f_id.
	}
	type Child struct {
		Parent
		F orm.FK[Target] `orm:"on_delete=cascade"`
	}
	assertRegisterError(t,
		"the field 'f' clashes with the field 'f_id' from model 'invalid_models_tests.parent'",
		&Parent{}, &Target{}, &Child{})
}

// Ported from Django: tests/invalid_models_tests/test_models.py::ShadowingFieldsTests.test_multigeneration_inheritance
//
// Go: the registry refuses GrandChild.
func TestShadowingMultigenerationInheritance(t *testing.T) {
	type GrandParent struct {
		ID    int64
		Clash int64
	}
	type Parent struct {
		GrandParent
	}
	type Child struct {
		Parent
	}
	type GrandChild struct {
		Child
		Clash int64
	}
	assertRegisterError(t,
		"the field 'clash' clashes with the field 'clash' from model 'invalid_models_tests.grandparent'",
		&GrandParent{}, &Parent{}, &Child{}, &GrandChild{})
}

// Ported from Django: tests/invalid_models_tests/test_models.py::ShadowingFieldsTests.test_id_clash
//
// Go: the registry refuses Model.
func TestShadowingIDClash(t *testing.T) {
	type Target struct {
		ID int64
	}
	type Model struct {
		ID   int64
		Fk   orm.FK[Target] `orm:"on_delete=cascade"`
		FkID int64
	}
	assertRegisterError(t,
		"the field 'fk_id' clashes with the field 'fk' from model 'invalid_models_tests.model'",
		&Target{}, &Model{})
}
