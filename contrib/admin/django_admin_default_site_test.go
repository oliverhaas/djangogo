package admin_test

import (
	"testing"

	"github.com/oliverhaas/djangogo/contrib/admin"
	"github.com/oliverhaas/djangogo/contrib/auth"
	"github.com/oliverhaas/djangogo/contrib/contenttypes"
	"github.com/oliverhaas/djangogo/djangotest"
)

// No Go counterpart: tests/admin_default_site/tests.py::CustomAdminSiteTests.test_use_custom_admin_site: the test sets AdminConfig.default_site to a subclass of AdminSite. A Go site is an *admin.AdminSite without subclasses, and an app configures the site of the application in RegisterAdmin.
// No Go counterpart: tests/admin_default_site/tests.py::DefaultAdminSiteTests.test_use_default_admin_site: the test checks the class of admin.site. A Go site is always an *admin.AdminSite.

// newDefaultSite returns a site with the defaults of NewAdminSite.
func newDefaultSite(t *testing.T) *admin.AdminSite {
	t.Helper()
	db := djangotest.NewDB(t, auth.App{}, contenttypes.App{}, admin.App{})
	site, err := admin.NewAdminSite(db)
	if err != nil {
		t.Fatalf("NewAdminSite: %v", err)
	}
	return site
}

// Ported from Django: tests/admin_default_site/tests.py::DefaultAdminSiteTests.test_repr
//
// Go: String stands in for both str() and repr().
func TestDefaultAdminSiteRepr(t *testing.T) {
	djangotest.AssertEqual(t, newDefaultSite(t).String(), "AdminSite(name='admin')")
}

// Ported from Django: tests/admin_default_site/tests.py::AdminSiteTests.test_repr
//
// Go: a site has no subclasses, so a site named "other" stands in for
// CustomAdminSite(name="other"), and the class name stays AdminSite.
func TestAdminSiteRepr(t *testing.T) {
	site := newDefaultSite(t)
	site.Name = "other"
	djangotest.AssertEqual(t, site.String(), "AdminSite(name='other')")
}
