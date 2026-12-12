package adminregistration_test

import (
	"errors"
	"testing"

	"github.com/oliverhaas/djangogo/contrib/admin"
	"github.com/oliverhaas/djangogo/contrib/auth"
	"github.com/oliverhaas/djangogo/contrib/contenttypes"
	"github.com/oliverhaas/djangogo/djangotest"
)

// nameAdmin is Django's NameAdmin.
var nameAdmin = admin.ModelAdmin{ListDisplay: []string{"name"}, SaveOnTop: true}

// newSite is TestRegistration.setUp: an empty admin site over the models of
// the app admin_registration.
func newSite(t *testing.T) *admin.AdminSite {
	t.Helper()
	db := djangotest.NewDB(t, auth.App{}, contenttypes.App{}, admin.App{},
		djangotest.App("admin_registration", &Person{}, &Traveler{}, &Place{}))
	site, err := admin.NewAdminSite(db)
	if err != nil {
		t.Fatal(err)
	}
	return site
}

// recoverPanic runs fn and returns the value it panicked with, or nil.
func recoverPanic(fn func()) (v any) {
	defer func() { v = recover() }()
	fn()
	return nil
}

// assertNotRegistered asserts that err is a *admin.NotRegistered with msg.
func assertNotRegistered(t *testing.T, err error, msg string) {
	t.Helper()
	var notRegistered *admin.NotRegistered
	if !errors.As(err, &notRegistered) {
		t.Fatalf("error = %v, want an *admin.NotRegistered", err)
	}
	djangotest.AssertEqual(t, notRegistered.Msg, msg)
}

// Ported from Django: tests/admin_registration/tests.py::TestRegistration.test_bare_registration
func TestRegistrationBareRegistration(t *testing.T) {
	site := newSite(t)
	admin.Register[Person](site, admin.ModelAdmin{})
	ma, err := admin.GetModelAdmin[Person](site)
	djangotest.AssertEqual(t, err, nil)
	djangotest.AssertEqual(t, len(ma.ListDisplay), 0)
	djangotest.AssertEqual(t, admin.Unregister[Person](site), nil)
	djangotest.AssertEqual(t, admin.IsRegistered[Person](site), false)
}

// Ported from Django: tests/admin_registration/tests.py::TestRegistration.test_registration_with_model_admin
func TestRegistrationWithModelAdmin(t *testing.T) {
	site := newSite(t)
	admin.Register[Person](site, nameAdmin)
	ma, err := admin.GetModelAdmin[Person](site)
	djangotest.AssertEqual(t, err, nil)
	djangotest.AssertEqual(t, ma.ListDisplay, []string{"name"})
	djangotest.AssertEqual(t, ma.SaveOnTop, true)
	djangotest.AssertEqual(t, admin.Unregister[Person](site), nil)
	djangotest.AssertEqual(t, admin.IsRegistered[Person](site), false)
}

// Ported from Django: tests/admin_registration/tests.py::TestRegistration.test_prevent_double_registration
// Ported from Django: tests/admin_registration/tests.py::TestRegistration.test_prevent_double_registration_for_custom_admin
//
// Go: a ModelAdmin has no class, so the message for a custom admin names the
// app as for the default one.
func TestRegistrationPreventDoubleRegistration(t *testing.T) {
	for _, ma := range []admin.ModelAdmin{{}, nameAdmin} {
		site := newSite(t)
		admin.Register[Person](site, ma)
		v := recoverPanic(func() { admin.Register[Person](site, ma) })
		alreadyRegistered, ok := v.(*admin.AlreadyRegistered)
		if !ok {
			t.Fatalf("second Register panicked with %v, want an *admin.AlreadyRegistered", v)
		}
		djangotest.AssertEqual(t, alreadyRegistered.Msg,
			"The model Person is already registered in app 'admin_registration'.")
	}
}

// Ported from Django: tests/admin_registration/tests.py::TestRegistration.test_unregister_unregistered_model
func TestRegistrationUnregisterUnregisteredModel(t *testing.T) {
	assertNotRegistered(t, admin.Unregister[Person](newSite(t)), "The model Person is not registered")
}

// Ported from Django: tests/admin_registration/tests.py::TestRegistration.test_get_model_admin_unregister_model
func TestRegistrationGetModelAdminUnregisterModel(t *testing.T) {
	_, err := admin.GetModelAdmin[Person](newSite(t))
	assertNotRegistered(t, err, "The model Person is not registered.")
}

// Ported from Django: tests/admin_registration/tests.py::TestRegistration.test_abstract_model
func TestRegistrationAbstractModel(t *testing.T) {
	site := newSite(t)
	v := recoverPanic(func() { admin.Register[Location](site, admin.ModelAdmin{}) })
	djangotest.AssertEqual(t, v, any("The model Location is abstract, so it cannot be registered with admin."))
}

// Ported from Django: tests/admin_registration/tests.py::TestRegistration.test_is_registered_model
func TestRegistrationIsRegisteredModel(t *testing.T) {
	site := newSite(t)
	admin.Register[Person](site, admin.ModelAdmin{})
	djangotest.AssertEqual(t, admin.IsRegistered[Person](site), true)
}

// Ported from Django: tests/admin_registration/tests.py::TestRegistration.test_is_registered_not_registered_model
func TestRegistrationIsRegisteredNotRegisteredModel(t *testing.T) {
	djangotest.AssertEqual(t, admin.IsRegistered[Person](newSite(t)), false)
}

// No Django test exists: a model that inherits from a registered one is a
// model of its own, and unregistering one leaves the other.
func TestRegistrationMultiTableChildIsSeparate(t *testing.T) {
	site := newSite(t)
	admin.Register[Person](site, admin.ModelAdmin{})
	admin.Register[Traveler](site, nameAdmin)
	djangotest.AssertEqual(t, admin.Unregister[Person](site), nil)
	djangotest.AssertEqual(t, admin.IsRegistered[Person](site), false)
	djangotest.AssertEqual(t, admin.IsRegistered[Traveler](site), true)
}
