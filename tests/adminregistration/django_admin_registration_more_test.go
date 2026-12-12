package adminregistration_test

import (
	"testing"

	"github.com/oliverhaas/djangogo/contrib/admin"
	"github.com/oliverhaas/djangogo/djangotest"
)

// No Go counterpart: tests/admin_registration/tests.py::TestRegistration.test_iterable_registration: Register takes the model as a type parameter, one model per call.
// No Go counterpart: tests/admin_registration/tests.py::TestRegistration.test_composite_pk_model: djangogo has no composite primary keys.

// TestRegistrationDecorator tests Django's @admin.register class decorator,
// which registers the decorated ModelAdmin class. A Go ModelAdmin is a value
// and not a class, so Register is the only way to register it.
//
// No Go counterpart: tests/admin_registration/tests.py::TestRegistrationDecorator.test_basic_registration: Python class decorator.
// No Go counterpart: tests/admin_registration/tests.py::TestRegistrationDecorator.test_custom_site_registration: Python class decorator.
// No Go counterpart: tests/admin_registration/tests.py::TestRegistrationDecorator.test_multiple_registration: Python class decorator.
// No Go counterpart: tests/admin_registration/tests.py::TestRegistrationDecorator.test_wrapped_class_not_a_model_admin: Python class decorator.
// No Go counterpart: tests/admin_registration/tests.py::TestRegistrationDecorator.test_custom_site_not_an_admin_site: Python class decorator.
// No Go counterpart: tests/admin_registration/tests.py::TestRegistrationDecorator.test_empty_models_list_registration_fails: Python class decorator.

// Ported from Django: tests/admin_registration/tests.py::TestRegistration.test_registration_with_star_star_options
//
// Go: Django builds a ModelAdmin subclass from the keyword options of
// register. A Go ModelAdmin literal takes the options as its fields.
func TestRegistrationWithStarStarOptions(t *testing.T) {
	site := newSite(t)
	admin.Register[Person](site, admin.ModelAdmin{SearchFields: []string{"name"}})
	ma, err := admin.GetModelAdmin[Person](site)
	djangotest.AssertEqual(t, err, nil)
	djangotest.AssertEqual(t, ma.SearchFields, []string{"name"})
}

// Ported from Django: tests/admin_registration/tests.py::TestRegistration.test_star_star_overrides
//
// Go: a copy of nameAdmin with other fields stands in for the keyword
// options that override the attributes of NameAdmin.
func TestRegistrationStarStarOverrides(t *testing.T) {
	site := newSite(t)
	ma := nameAdmin
	ma.SearchFields = []string{"name"}
	ma.ListDisplay = []string{"__str__"}
	admin.Register[Person](site, ma)
	personAdmin, err := admin.GetModelAdmin[Person](site)
	djangotest.AssertEqual(t, err, nil)
	djangotest.AssertEqual(t, personAdmin.SearchFields, []string{"name"})
	djangotest.AssertEqual(t, personAdmin.ListDisplay, []string{"__str__"})
	djangotest.AssertEqual(t, personAdmin.SaveOnTop, true)
	// No Django test exists: the copy leaves nameAdmin as it was.
	djangotest.AssertEqual(t, nameAdmin.ListDisplay, []string{"name"})
}
