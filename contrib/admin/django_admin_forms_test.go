package admin_test

import (
	"context"
	"net/url"
	"testing"
	"time"

	"github.com/oliverhaas/djangogo/contrib/admin"
	"github.com/oliverhaas/djangogo/contrib/auth"
	"github.com/oliverhaas/djangogo/djangotest"
	"github.com/oliverhaas/djangogo/orm"
)

// Ported from Django: tests/admin_views/test_forms.py::AdminAuthenticationFormTests.test_inactive_user
func TestAdminAuthenticationFormInactiveUser(t *testing.T) {
	// To verify that the login form rejects inactive users, use an
	// authentication backend that allows them.
	cfg := auth.CurrentConfig()
	cfg.Backends = []auth.Backend{auth.AllowAllUsersModelBackend{}}
	t.Cleanup(auth.Configure(cfg))
	djangotest.EachDB(t, adminViewsModels(), func(t *testing.T, db *orm.DB) {
		u := &auth.User{Username: "inactive", IsActive: false, DateJoined: time.Now().UTC()}
		if err := u.SetPassword("password"); err != nil {
			t.Fatal(err)
		}
		if err := orm.Query[auth.User](db).Create(context.Background(), u); err != nil {
			t.Fatal(err)
		}
		form := admin.NewAdminAuthenticationForm(nil, db).Bind(url.Values{
			"username": {"inactive"},
			"password": {"password"},
		})
		djangotest.AssertSequenceEqual(t, form.NonFieldErrors().Messages(), []string{"This account is inactive."})
	})
}

// No Go counterpart: tests/admin_views/test_forms.py::AdminFormTests.test_repr
// tests the Python repr of AdminForm.
