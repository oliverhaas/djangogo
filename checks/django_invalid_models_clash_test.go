package checks_test

import (
	"fmt"
	"testing"

	"github.com/oliverhaas/djangogo/checks"
	"github.com/oliverhaas/djangogo/orm"
)

// The tests in this file port the clash tests of Django's
// tests/invalid_models_tests/test_relative_fields.py: a reverse accessor or a
// reverse query name that clashes with a field name or with the reverse
// accessor of another relation (fields.E302 to fields.E305).

// fieldNameClash returns Django's error for a reverse accessor (fields.E302)
// or a reverse query name (fields.E303) of field that clashes with the field
// clash of the target. accessor is the reverse accessor "Target.name", or ""
// for a reverse query name.
func fieldNameClash(accessor, field, clash string) checks.Message {
	text := fmt.Sprintf("Reverse query name for '%s' clashes with field name '%s'.", field, clash)
	id := "fields.E303"
	if accessor != "" {
		text = fmt.Sprintf("Reverse accessor '%s' for '%s' clashes with field name '%s'.", accessor, field, clash)
		id = "fields.E302"
	}
	return checks.Error(
		text,
		checks.Hint(fmt.Sprintf("Rename field '%s', or add/change a related_name argument to the definition for field '%s'.", clash, field)),
		checks.Obj(field),
		checks.ID(id),
	)
}

// reverseClash returns Django's error for a reverse accessor (fields.E304) or
// a reverse query name (fields.E305) of field that clashes with the reverse
// accessor of the relation clash. accessor is the reverse accessor
// "Target.name", or "" for a reverse query name.
func reverseClash(accessor, field, clash string) checks.Message {
	text := fmt.Sprintf("Reverse query name for '%s' clashes with reverse query name for '%s'.", field, clash)
	id := "fields.E305"
	if accessor != "" {
		text = fmt.Sprintf("Reverse accessor '%s' for '%s' clashes with reverse accessor for '%s'.", accessor, field, clash)
		id = "fields.E304"
	}
	return checks.Error(
		text,
		checks.Hint(fmt.Sprintf("Add or change a related_name argument to the definition for '%s' or '%s'.", field, clash)),
		checks.Obj(field),
		checks.ID(id),
	)
}

// clashMessages runs the model checks on models, registered in the app
// invalid_models_tests.
func clashMessages(t *testing.T, models ...any) []checks.Message {
	t.Helper()
	return modelMessages(modelRegistry(t, invalidModelsApp, models...))
}

// assertAccessorClash checks the models of AccessorClashTests: the reverse
// accessor of Model.rel clashes with the field Target.model_set.
func assertAccessorClash(t *testing.T, models ...any) {
	t.Helper()
	assertMessages(t, clashMessages(t, models...), fieldNameClash(
		"Target.model_set", "invalid_models_tests.Model.rel", "invalid_models_tests.Target.model_set"))
}

// Ported from Django: tests/invalid_models_tests/test_relative_fields.py::AccessorClashTests.test_fk_to_integer
func TestAccessorClashFKToInteger(t *testing.T) {
	type Another struct{ ID int64 }
	type Target struct {
		ID       int64
		ModelSet int64
	}
	type Model struct {
		ID  int64
		Rel orm.FK[Target] `orm:"on_delete=cascade"`
	}
	assertAccessorClash(t, &Another{}, &Target{}, &Model{})
}

// Ported from Django: tests/invalid_models_tests/test_relative_fields.py::AccessorClashTests.test_fk_to_fk
func TestAccessorClashFKToFK(t *testing.T) {
	type Another struct{ ID int64 }
	type Target struct {
		ID       int64
		ModelSet orm.FK[Another] `orm:"on_delete=cascade"`
	}
	type Model struct {
		ID  int64
		Rel orm.FK[Target] `orm:"on_delete=cascade"`
	}
	assertAccessorClash(t, &Another{}, &Target{}, &Model{})
}

// Ported from Django: tests/invalid_models_tests/test_relative_fields.py::AccessorClashTests.test_fk_to_m2m
func TestAccessorClashFKToM2M(t *testing.T) {
	type Another struct{ ID int64 }
	type Target struct {
		ID       int64
		ModelSet orm.M2M[Another]
	}
	type Model struct {
		ID  int64
		Rel orm.FK[Target] `orm:"on_delete=cascade"`
	}
	assertAccessorClash(t, &Another{}, &Target{}, &Model{})
}

// Ported from Django: tests/invalid_models_tests/test_relative_fields.py::AccessorClashTests.test_m2m_to_integer
func TestAccessorClashM2MToInteger(t *testing.T) {
	type Another struct{ ID int64 }
	type Target struct {
		ID       int64
		ModelSet int64
	}
	type Model struct {
		ID  int64
		Rel orm.M2M[Target]
	}
	assertAccessorClash(t, &Another{}, &Target{}, &Model{})
}

// Ported from Django: tests/invalid_models_tests/test_relative_fields.py::AccessorClashTests.test_m2m_to_fk
func TestAccessorClashM2MToFK(t *testing.T) {
	type Another struct{ ID int64 }
	type Target struct {
		ID       int64
		ModelSet orm.FK[Another] `orm:"on_delete=cascade"`
	}
	type Model struct {
		ID  int64
		Rel orm.M2M[Target]
	}
	assertAccessorClash(t, &Another{}, &Target{}, &Model{})
}

// Ported from Django: tests/invalid_models_tests/test_relative_fields.py::AccessorClashTests.test_m2m_to_m2m
func TestAccessorClashM2MToM2M(t *testing.T) {
	type Another struct{ ID int64 }
	type Target struct {
		ID       int64
		ModelSet orm.M2M[Another]
	}
	type Model struct {
		ID  int64
		Rel orm.M2M[Target]
	}
	assertAccessorClash(t, &Another{}, &Target{}, &Model{})
}

// Ported from Django: tests/invalid_models_tests/test_relative_fields.py::AccessorClashTests.test_clash_between_accessors
func TestAccessorClashBetweenAccessors(t *testing.T) {
	type Target struct{ ID int64 }
	type Model struct {
		ID      int64
		Foreign orm.FK[Target] `orm:"on_delete=cascade"`
		M2m     orm.M2M[Target]
	}
	assertMessages(t, clashMessages(t, &Target{}, &Model{}),
		reverseClash("Target.model_set", "invalid_models_tests.Model.foreign", "invalid_models_tests.Model.m2m"),
		reverseClash("Target.model_set", "invalid_models_tests.Model.m2m", "invalid_models_tests.Model.foreign"),
	)
}

// Ported from Django: tests/invalid_models_tests/test_relative_fields.py::AccessorClashTests.test_m2m_to_m2m_with_inheritance
func TestAccessorClashM2MToM2MWithInheritance(t *testing.T) {
	type Target struct{ ID int64 }
	type Parent struct {
		ID       int64
		M2mClash orm.M2M[Target]
	}
	type Child struct {
		Parent
	}
	type Model struct {
		ID       int64
		Children orm.M2M[Child] `orm:"related_name=m2m_clash;related_query_name=no_clash"`
	}
	assertMessages(t, clashMessages(t, &Target{}, &Model{}, &Parent{}, &Child{}), fieldNameClash(
		"Child.m2m_clash", "invalid_models_tests.Model.children", "invalid_models_tests.Child.m2m_clash"))
}

// Ported from Django: tests/invalid_models_tests/test_relative_fields.py::AccessorClashTests.test_no_clash_for_hidden_related_name
func TestAccessorClashNoClashForHiddenRelatedName(t *testing.T) {
	type Stub struct{ ID int64 }
	type ManyToManyRel struct {
		ID     int64
		Thing1 orm.M2M[Stub] `orm:"related_name=+"`
		Thing2 orm.M2M[Stub] `orm:"related_name=+"`
	}
	type FKRel struct {
		ID     int64
		Thing1 orm.FK[Stub] `orm:"on_delete=cascade;related_name=+"`
		Thing2 orm.FK[Stub] `orm:"on_delete=cascade;related_name=+"`
	}
	assertMessages(t, clashMessages(t, &Stub{}, &ManyToManyRel{}, &FKRel{}))
}

// assertReverseQueryNameClash checks the models of ReverseQueryNameClashTests:
// the reverse query name of Model.rel clashes with the field Target.model.
func assertReverseQueryNameClash(t *testing.T, models ...any) {
	t.Helper()
	assertMessages(t, clashMessages(t, models...), fieldNameClash(
		"", "invalid_models_tests.Model.rel", "invalid_models_tests.Target.model"))
}

// Ported from Django: tests/invalid_models_tests/test_relative_fields.py::ReverseQueryNameClashTests.test_fk_to_integer
func TestReverseQueryNameClashFKToInteger(t *testing.T) {
	type Another struct{ ID int64 }
	type Target struct {
		ID    int64
		Model int64
	}
	type Model struct {
		ID  int64
		Rel orm.FK[Target] `orm:"on_delete=cascade"`
	}
	assertReverseQueryNameClash(t, &Another{}, &Target{}, &Model{})
}

// Ported from Django: tests/invalid_models_tests/test_relative_fields.py::ReverseQueryNameClashTests.test_fk_to_fk
func TestReverseQueryNameClashFKToFK(t *testing.T) {
	type Another struct{ ID int64 }
	type Target struct {
		ID    int64
		Model orm.FK[Another] `orm:"on_delete=cascade"`
	}
	type Model struct {
		ID  int64
		Rel orm.FK[Target] `orm:"on_delete=cascade"`
	}
	assertReverseQueryNameClash(t, &Another{}, &Target{}, &Model{})
}

// Ported from Django: tests/invalid_models_tests/test_relative_fields.py::ReverseQueryNameClashTests.test_fk_to_m2m
func TestReverseQueryNameClashFKToM2M(t *testing.T) {
	type Another struct{ ID int64 }
	type Target struct {
		ID    int64
		Model orm.M2M[Another]
	}
	type Model struct {
		ID  int64
		Rel orm.FK[Target] `orm:"on_delete=cascade"`
	}
	assertReverseQueryNameClash(t, &Another{}, &Target{}, &Model{})
}

// Ported from Django: tests/invalid_models_tests/test_relative_fields.py::ReverseQueryNameClashTests.test_m2m_to_integer
func TestReverseQueryNameClashM2MToInteger(t *testing.T) {
	type Another struct{ ID int64 }
	type Target struct {
		ID    int64
		Model int64
	}
	type Model struct {
		ID  int64
		Rel orm.M2M[Target]
	}
	assertReverseQueryNameClash(t, &Another{}, &Target{}, &Model{})
}

// Ported from Django: tests/invalid_models_tests/test_relative_fields.py::ReverseQueryNameClashTests.test_m2m_to_fk
func TestReverseQueryNameClashM2MToFK(t *testing.T) {
	type Another struct{ ID int64 }
	type Target struct {
		ID    int64
		Model orm.FK[Another] `orm:"on_delete=cascade"`
	}
	type Model struct {
		ID  int64
		Rel orm.M2M[Target]
	}
	assertReverseQueryNameClash(t, &Another{}, &Target{}, &Model{})
}

// Ported from Django: tests/invalid_models_tests/test_relative_fields.py::ReverseQueryNameClashTests.test_m2m_to_m2m
func TestReverseQueryNameClashM2MToM2M(t *testing.T) {
	type Another struct{ ID int64 }
	type Target struct {
		ID    int64
		Model orm.M2M[Another]
	}
	type Model struct {
		ID  int64
		Rel orm.M2M[Target]
	}
	assertReverseQueryNameClash(t, &Another{}, &Target{}, &Model{})
}

// Ported from Django: tests/invalid_models_tests/test_relative_fields.py::ReverseQueryNameClashTests.test_no_clash_across_apps_without_accessor
func TestReverseQueryNameNoClashAcrossAppsWithoutAccessor(t *testing.T) {
	type Target struct{ ID int64 }
	reg := orm.NewRegistry()
	register := func(app string, model any) {
		t.Helper()
		if _, err := reg.RegisterApp(app, model); err != nil {
			t.Fatalf("RegisterApp(%q, %T): %v", app, model, err)
		}
	}
	register(invalidModelsApp, &Target{})
	{
		type Model struct {
			ID  int64
			M2m orm.M2M[Target] `orm:"related_name=+"`
		}
		register("basic", &Model{})
	}
	// Define model with the same name.
	type Model struct {
		ID  int64
		M2m orm.M2M[Target] `orm:"related_name=+"`
	}
	register(invalidModelsApp, &Model{})
	if err := reg.Resolve(); err != nil {
		t.Fatalf("Resolve: %v", err)
	}
	assertMessages(t, modelMessages(reg))
}

// assertExplicitRelatedNameClash checks the models of
// ExplicitRelatedNameClashTests: the reverse accessor and the reverse query
// name of Model.rel, both clash, clash with the field Target.clash.
func assertExplicitRelatedNameClash(t *testing.T, models ...any) {
	t.Helper()
	assertMessages(t, clashMessages(t, models...),
		fieldNameClash("Target.clash", "invalid_models_tests.Model.rel", "invalid_models_tests.Target.clash"),
		fieldNameClash("", "invalid_models_tests.Model.rel", "invalid_models_tests.Target.clash"),
	)
}

// Ported from Django: tests/invalid_models_tests/test_relative_fields.py::ExplicitRelatedNameClashTests.test_fk_to_integer
func TestExplicitRelatedNameClashFKToInteger(t *testing.T) {
	type Another struct{ ID int64 }
	type Target struct {
		ID    int64
		Clash int64
	}
	type Model struct {
		ID  int64
		Rel orm.FK[Target] `orm:"on_delete=cascade;related_name=clash"`
	}
	assertExplicitRelatedNameClash(t, &Another{}, &Target{}, &Model{})
}

// Ported from Django: tests/invalid_models_tests/test_relative_fields.py::ExplicitRelatedNameClashTests.test_fk_to_fk
func TestExplicitRelatedNameClashFKToFK(t *testing.T) {
	type Another struct{ ID int64 }
	type Target struct {
		ID    int64
		Clash orm.FK[Another] `orm:"on_delete=cascade"`
	}
	type Model struct {
		ID  int64
		Rel orm.FK[Target] `orm:"on_delete=cascade;related_name=clash"`
	}
	assertExplicitRelatedNameClash(t, &Another{}, &Target{}, &Model{})
}

// Ported from Django: tests/invalid_models_tests/test_relative_fields.py::ExplicitRelatedNameClashTests.test_fk_to_m2m
func TestExplicitRelatedNameClashFKToM2M(t *testing.T) {
	type Another struct{ ID int64 }
	type Target struct {
		ID    int64
		Clash orm.M2M[Another]
	}
	type Model struct {
		ID  int64
		Rel orm.FK[Target] `orm:"on_delete=cascade;related_name=clash"`
	}
	assertExplicitRelatedNameClash(t, &Another{}, &Target{}, &Model{})
}

// Ported from Django: tests/invalid_models_tests/test_relative_fields.py::ExplicitRelatedNameClashTests.test_m2m_to_integer
func TestExplicitRelatedNameClashM2MToInteger(t *testing.T) {
	type Another struct{ ID int64 }
	type Target struct {
		ID    int64
		Clash int64
	}
	type Model struct {
		ID  int64
		Rel orm.M2M[Target] `orm:"related_name=clash"`
	}
	assertExplicitRelatedNameClash(t, &Another{}, &Target{}, &Model{})
}

// Ported from Django: tests/invalid_models_tests/test_relative_fields.py::ExplicitRelatedNameClashTests.test_m2m_to_fk
func TestExplicitRelatedNameClashM2MToFK(t *testing.T) {
	type Another struct{ ID int64 }
	type Target struct {
		ID    int64
		Clash orm.FK[Another] `orm:"on_delete=cascade"`
	}
	type Model struct {
		ID  int64
		Rel orm.M2M[Target] `orm:"related_name=clash"`
	}
	assertExplicitRelatedNameClash(t, &Another{}, &Target{}, &Model{})
}

// Ported from Django: tests/invalid_models_tests/test_relative_fields.py::ExplicitRelatedNameClashTests.test_m2m_to_m2m
func TestExplicitRelatedNameClashM2MToM2M(t *testing.T) {
	type Another struct{ ID int64 }
	type Target struct {
		ID    int64
		Clash orm.M2M[Another]
	}
	type Model struct {
		ID  int64
		Rel orm.M2M[Target] `orm:"related_name=clash"`
	}
	assertExplicitRelatedNameClash(t, &Another{}, &Target{}, &Model{})
}

// assertExplicitRelatedQueryNameClash checks the models of
// ExplicitRelatedQueryNameClashTests: the reverse query name of Model.rel,
// clash, clashes with the field Target.clash, also when related_name=+ hides
// the reverse accessor.
func assertExplicitRelatedQueryNameClash(t *testing.T, models ...any) {
	t.Helper()
	assertMessages(t, clashMessages(t, models...),
		fieldNameClash("", "invalid_models_tests.Model.rel", "invalid_models_tests.Target.clash"))
}

// Ported from Django: tests/invalid_models_tests/test_relative_fields.py::ExplicitRelatedQueryNameClashTests.test_fk_to_integer
func TestExplicitRelatedQueryNameClashFKToInteger(t *testing.T) {
	type Another struct{ ID int64 }
	type Target struct {
		ID    int64
		Clash int64
	}
	type Model struct {
		ID  int64
		Rel orm.FK[Target] `orm:"on_delete=cascade;related_query_name=clash"`
	}
	assertExplicitRelatedQueryNameClash(t, &Another{}, &Target{}, &Model{})
}

// Ported from Django: tests/invalid_models_tests/test_relative_fields.py::ExplicitRelatedQueryNameClashTests.test_hidden_fk_to_integer
func TestExplicitRelatedQueryNameClashHiddenFKToInteger(t *testing.T) {
	type Another struct{ ID int64 }
	type Target struct {
		ID    int64
		Clash int64
	}
	type Model struct {
		ID  int64
		Rel orm.FK[Target] `orm:"on_delete=cascade;related_name=+;related_query_name=clash"`
	}
	assertExplicitRelatedQueryNameClash(t, &Another{}, &Target{}, &Model{})
}

// Ported from Django: tests/invalid_models_tests/test_relative_fields.py::ExplicitRelatedQueryNameClashTests.test_fk_to_fk
func TestExplicitRelatedQueryNameClashFKToFK(t *testing.T) {
	type Another struct{ ID int64 }
	type Target struct {
		ID    int64
		Clash orm.FK[Another] `orm:"on_delete=cascade"`
	}
	type Model struct {
		ID  int64
		Rel orm.FK[Target] `orm:"on_delete=cascade;related_query_name=clash"`
	}
	assertExplicitRelatedQueryNameClash(t, &Another{}, &Target{}, &Model{})
}

// Ported from Django: tests/invalid_models_tests/test_relative_fields.py::ExplicitRelatedQueryNameClashTests.test_hidden_fk_to_fk
func TestExplicitRelatedQueryNameClashHiddenFKToFK(t *testing.T) {
	type Another struct{ ID int64 }
	type Target struct {
		ID    int64
		Clash orm.FK[Another] `orm:"on_delete=cascade"`
	}
	type Model struct {
		ID  int64
		Rel orm.FK[Target] `orm:"on_delete=cascade;related_name=+;related_query_name=clash"`
	}
	assertExplicitRelatedQueryNameClash(t, &Another{}, &Target{}, &Model{})
}

// Ported from Django: tests/invalid_models_tests/test_relative_fields.py::ExplicitRelatedQueryNameClashTests.test_fk_to_m2m
func TestExplicitRelatedQueryNameClashFKToM2M(t *testing.T) {
	type Another struct{ ID int64 }
	type Target struct {
		ID    int64
		Clash orm.M2M[Another]
	}
	type Model struct {
		ID  int64
		Rel orm.FK[Target] `orm:"on_delete=cascade;related_query_name=clash"`
	}
	assertExplicitRelatedQueryNameClash(t, &Another{}, &Target{}, &Model{})
}

// Ported from Django: tests/invalid_models_tests/test_relative_fields.py::ExplicitRelatedQueryNameClashTests.test_hidden_fk_to_m2m
func TestExplicitRelatedQueryNameClashHiddenFKToM2M(t *testing.T) {
	type Another struct{ ID int64 }
	type Target struct {
		ID    int64
		Clash orm.M2M[Another]
	}
	type Model struct {
		ID  int64
		Rel orm.FK[Target] `orm:"on_delete=cascade;related_name=+;related_query_name=clash"`
	}
	assertExplicitRelatedQueryNameClash(t, &Another{}, &Target{}, &Model{})
}

// Ported from Django: tests/invalid_models_tests/test_relative_fields.py::ExplicitRelatedQueryNameClashTests.test_m2m_to_integer
func TestExplicitRelatedQueryNameClashM2MToInteger(t *testing.T) {
	type Another struct{ ID int64 }
	type Target struct {
		ID    int64
		Clash int64
	}
	type Model struct {
		ID  int64
		Rel orm.M2M[Target] `orm:"related_query_name=clash"`
	}
	assertExplicitRelatedQueryNameClash(t, &Another{}, &Target{}, &Model{})
}

// Ported from Django: tests/invalid_models_tests/test_relative_fields.py::ExplicitRelatedQueryNameClashTests.test_hidden_m2m_to_integer
func TestExplicitRelatedQueryNameClashHiddenM2MToInteger(t *testing.T) {
	type Another struct{ ID int64 }
	type Target struct {
		ID    int64
		Clash int64
	}
	type Model struct {
		ID  int64
		Rel orm.M2M[Target] `orm:"related_name=+;related_query_name=clash"`
	}
	assertExplicitRelatedQueryNameClash(t, &Another{}, &Target{}, &Model{})
}

// Ported from Django: tests/invalid_models_tests/test_relative_fields.py::ExplicitRelatedQueryNameClashTests.test_m2m_to_fk
func TestExplicitRelatedQueryNameClashM2MToFK(t *testing.T) {
	type Another struct{ ID int64 }
	type Target struct {
		ID    int64
		Clash orm.FK[Another] `orm:"on_delete=cascade"`
	}
	type Model struct {
		ID  int64
		Rel orm.M2M[Target] `orm:"related_query_name=clash"`
	}
	assertExplicitRelatedQueryNameClash(t, &Another{}, &Target{}, &Model{})
}

// Ported from Django: tests/invalid_models_tests/test_relative_fields.py::ExplicitRelatedQueryNameClashTests.test_hidden_m2m_to_fk
func TestExplicitRelatedQueryNameClashHiddenM2MToFK(t *testing.T) {
	type Another struct{ ID int64 }
	type Target struct {
		ID    int64
		Clash orm.FK[Another] `orm:"on_delete=cascade"`
	}
	type Model struct {
		ID  int64
		Rel orm.M2M[Target] `orm:"related_name=+;related_query_name=clash"`
	}
	assertExplicitRelatedQueryNameClash(t, &Another{}, &Target{}, &Model{})
}

// Ported from Django: tests/invalid_models_tests/test_relative_fields.py::ExplicitRelatedQueryNameClashTests.test_m2m_to_m2m
func TestExplicitRelatedQueryNameClashM2MToM2M(t *testing.T) {
	type Another struct{ ID int64 }
	type Target struct {
		ID    int64
		Clash orm.M2M[Another]
	}
	type Model struct {
		ID  int64
		Rel orm.M2M[Target] `orm:"related_query_name=clash"`
	}
	assertExplicitRelatedQueryNameClash(t, &Another{}, &Target{}, &Model{})
}

// Ported from Django: tests/invalid_models_tests/test_relative_fields.py::ExplicitRelatedQueryNameClashTests.test_hidden_m2m_to_m2m
func TestExplicitRelatedQueryNameClashHiddenM2MToM2M(t *testing.T) {
	type Another struct{ ID int64 }
	type Target struct {
		ID    int64
		Clash orm.M2M[Another]
	}
	type Model struct {
		ID  int64
		Rel orm.M2M[Target] `orm:"related_name=+;related_query_name=clash"`
	}
	assertExplicitRelatedQueryNameClash(t, &Another{}, &Target{}, &Model{})
}

// No Go counterpart: tests/invalid_models_tests/test_relative_fields.py::RelatedQueryNameClashWithManagerTests.test_clash_between_related_query_name_and_manager
//
// Go: a model declares no managers as attributes, so no related name can
// clash with one (fields.E348).

// Ported from Django: tests/invalid_models_tests/test_relative_fields.py::SelfReferentialM2MClashTests.test_clash_between_accessors
//
// Go: the fields first_m2m and second_m2m are FirstM2m and SecondM2m.
func TestSelfReferentialM2MClashBetweenAccessors(t *testing.T) {
	type Model struct {
		ID        int64
		FirstM2m  orm.M2M[Model] `orm:"symmetrical=false"`
		SecondM2m orm.M2M[Model] `orm:"symmetrical=false"`
	}
	assertMessages(t, clashMessages(t, &Model{}),
		reverseClash("Model.model_set", "invalid_models_tests.Model.first_m2m", "invalid_models_tests.Model.second_m2m"),
		reverseClash("Model.model_set", "invalid_models_tests.Model.second_m2m", "invalid_models_tests.Model.first_m2m"),
	)
}

// Ported from Django: tests/invalid_models_tests/test_relative_fields.py::SelfReferentialM2MClashTests.test_accessor_clash
func TestSelfReferentialM2MAccessorClash(t *testing.T) {
	type Model struct {
		ID       int64
		ModelSet orm.M2M[Model] `orm:"symmetrical=false"`
	}
	assertMessages(t, clashMessages(t, &Model{}), fieldNameClash(
		"Model.model_set", "invalid_models_tests.Model.model_set", "invalid_models_tests.Model.model_set"))
}

// Ported from Django: tests/invalid_models_tests/test_relative_fields.py::SelfReferentialM2MClashTests.test_reverse_query_name_clash
func TestSelfReferentialM2MReverseQueryNameClash(t *testing.T) {
	type Model struct {
		ID    int64
		Model orm.M2M[Model] `orm:"symmetrical=false"`
	}
	assertMessages(t, clashMessages(t, &Model{}), fieldNameClash(
		"", "invalid_models_tests.Model.model", "invalid_models_tests.Model.model"))
}

// Ported from Django: tests/invalid_models_tests/test_relative_fields.py::SelfReferentialM2MClashTests.test_clash_under_explicit_related_name
func TestSelfReferentialM2MClashUnderExplicitRelatedName(t *testing.T) {
	type Model struct {
		ID    int64
		Clash int64
		M2m   orm.M2M[Model] `orm:"symmetrical=false;related_name=clash"`
	}
	assertMessages(t, clashMessages(t, &Model{}),
		fieldNameClash("Model.clash", "invalid_models_tests.Model.m2m", "invalid_models_tests.Model.clash"),
		fieldNameClash("", "invalid_models_tests.Model.m2m", "invalid_models_tests.Model.clash"),
	)
}

// Ported from Django: tests/invalid_models_tests/test_relative_fields.py::SelfReferentialM2MClashTests.test_valid_model
func TestSelfReferentialM2MValidModel(t *testing.T) {
	type Model struct {
		ID     int64
		First  orm.M2M[Model] `orm:"symmetrical=false;related_name=first_accessor"`
		Second orm.M2M[Model] `orm:"symmetrical=false;related_name=second_accessor"`
	}
	assertMessages(t, clashMessages(t, &Model{}))
}

// Ported from Django: tests/invalid_models_tests/test_relative_fields.py::SelfReferentialFKClashTests.test_accessor_clash
func TestSelfReferentialFKAccessorClash(t *testing.T) {
	type Model struct {
		ID       int64
		ModelSet orm.FK[Model] `orm:"on_delete=cascade"`
	}
	assertMessages(t, clashMessages(t, &Model{}), fieldNameClash(
		"Model.model_set", "invalid_models_tests.Model.model_set", "invalid_models_tests.Model.model_set"))
}

// Ported from Django: tests/invalid_models_tests/test_relative_fields.py::SelfReferentialFKClashTests.test_reverse_query_name_clash
func TestSelfReferentialFKReverseQueryNameClash(t *testing.T) {
	type Model struct {
		ID    int64
		Model orm.FK[Model] `orm:"on_delete=cascade"`
	}
	assertMessages(t, clashMessages(t, &Model{}), fieldNameClash(
		"", "invalid_models_tests.Model.model", "invalid_models_tests.Model.model"))
}

// Ported from Django: tests/invalid_models_tests/test_relative_fields.py::SelfReferentialFKClashTests.test_clash_under_explicit_related_name
func TestSelfReferentialFKClashUnderExplicitRelatedName(t *testing.T) {
	type Model struct {
		ID      int64
		Clash   string        `orm:"max_length=10"`
		Foreign orm.FK[Model] `orm:"on_delete=cascade;related_name=clash"`
	}
	assertMessages(t, clashMessages(t, &Model{}),
		fieldNameClash("Model.clash", "invalid_models_tests.Model.foreign", "invalid_models_tests.Model.clash"),
		fieldNameClash("", "invalid_models_tests.Model.foreign", "invalid_models_tests.Model.clash"),
	)
}

// Ported from Django: tests/invalid_models_tests/test_relative_fields.py::ComplexClashTests.test_complex_clash
//
// Go: the fields foreign_1, foreign_2, m2m_1 and m2m_2 are Foreign1,
// Foreign2, M2m1 and M2m2, named foreign1, foreign2, m2m1 and m2m2.
func TestComplexClash(t *testing.T) {
	type Target struct {
		ID        int64
		TgtSafe   string `orm:"max_length=10"`
		Clash     string `orm:"max_length=10"`
		Model     string `orm:"max_length=10"`
		Clash1Set string `orm:"max_length=10"`
	}
	type Model struct {
		ID       int64
		SrcSafe  string          `orm:"max_length=10"`
		Foreign1 orm.FK[Target]  `orm:"on_delete=cascade;related_name=id"`
		Foreign2 orm.FK[Target]  `orm:"on_delete=cascade;related_name=src_safe"`
		M2m1     orm.M2M[Target] `orm:"related_name=id"`
		M2m2     orm.M2M[Target] `orm:"related_name=src_safe"`
	}
	const (
		foreign1 = "invalid_models_tests.Model.foreign1"
		foreign2 = "invalid_models_tests.Model.foreign2"
		m2m1     = "invalid_models_tests.Model.m2m1"
		m2m2     = "invalid_models_tests.Model.m2m2"
		targetID = "invalid_models_tests.Target.id"
	)
	assertMessages(t, clashMessages(t, &Target{}, &Model{}),
		fieldNameClash("Target.id", foreign1, targetID),
		fieldNameClash("", foreign1, targetID),
		reverseClash("Target.id", foreign1, m2m1),
		reverseClash("", foreign1, m2m1),
		reverseClash("Target.src_safe", foreign2, m2m2),
		reverseClash("", foreign2, m2m2),
		fieldNameClash("Target.id", m2m1, targetID),
		fieldNameClash("", m2m1, targetID),
		reverseClash("Target.id", m2m1, foreign1),
		reverseClash("", m2m1, foreign1),
		reverseClash("Target.src_safe", m2m2, foreign2),
		reverseClash("", m2m2, foreign2),
	)
}

// Ported from Django: tests/invalid_models_tests/test_relative_fields.py::ComplexClashTests.test_clash_parent_link
func TestComplexClashParentLink(t *testing.T) {
	type Parent struct{ ID int64 }
	type Child struct {
		Parent
		OtherParent orm.O2O[Parent] `orm:"on_delete=cascade"`
	}
	const (
		parentPtr   = "invalid_models_tests.Child.parent_ptr"
		otherParent = "invalid_models_tests.Child.other_parent"
	)
	assertMessages(t, clashMessages(t, &Parent{}, &Child{}),
		reverseClash("Parent.child", parentPtr, otherParent),
		reverseClash("", parentPtr, otherParent),
		reverseClash("Parent.child", otherParent, parentPtr),
		reverseClash("", otherParent, parentPtr),
	)
}
