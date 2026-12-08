package auth_test

// Ports of AuthTemplateTests of tests/auth_tests/test_templates.py. Django's
// auth tests install the admin before auth, so the views render the
// registration templates of the admin; adminTemplateViews does the same.

import (
	"fmt"
	"net/http"
	"net/url"
	"strconv"
	"testing"

	"github.com/oliverhaas/djangogo/contrib/admin"
	"github.com/oliverhaas/djangogo/contrib/auth"
	"github.com/oliverhaas/djangogo/csrf"
	"github.com/oliverhaas/djangogo/djangotest"
	"github.com/oliverhaas/djangogo/orm"
	"github.com/oliverhaas/djangogo/templates"
)

// adminTemplateURLs is the path of each URL name that the registration
// templates of the admin reverse.
var adminTemplateURLs = map[string]string{
	"admin:index":           "/admin/",
	"admin:logout":          "/admin/logout/",
	"admin:password_change": "/admin/password_change/",
}

// adminTemplateViews returns the password views of auth_tests.urls, rendered
// with the templates of the admin over those of auth.
func adminTemplateViews(t *testing.T) *http.ServeMux {
	t.Helper()
	engine := templates.New(
		templates.FSSource("admin", admin.Templates()),
		templates.FSSource("auth", auth.Templates()),
	)
	engine.AddContextProcessor(csrf.ContextProcessor, auth.ContextProcessor)
	engine.SetResolver(templates.Resolver(func(name string, _ ...any) (string, error) {
		if path, ok := adminTemplateURLs[name]; ok {
			return path, nil
		}
		return "", fmt.Errorf("no URL named %q", name)
	}))
	mux := http.NewServeMux()
	mux.Handle("/password_reset/{$}", &auth.PasswordResetView{Templates: engine, SuccessURL: "dummy/"})
	mux.Handle("/password_reset/done/{$}", &auth.PasswordResetDoneView{Templates: engine})
	mux.Handle("/reset/{uidb64}/{token}/{$}", &auth.PasswordResetConfirmView{Templates: engine})
	mux.Handle("/reset/done/{$}", &auth.PasswordResetCompleteView{Templates: engine})
	mux.Handle("/password_change/{$}", &auth.PasswordChangeView{Templates: engine, SuccessURL: "dummy/"})
	mux.Handle("/password_change/done/{$}", &auth.PasswordChangeDoneView{Templates: engine})
	return mux
}

// authTemplateTest runs fn on each database with a client of
// adminTemplateViews, logged in as the user jsmith of the setUpTestData of
// AuthTemplateTests.
func authTemplateTest(t *testing.T, fn func(t *testing.T, c *resetClient, user *auth.User)) {
	t.Helper()
	eachDB(t, func(t *testing.T, db *orm.DB) {
		noValidators(t)
		user := createUserWithEmail(t, db, "jsmith", "pass", "jsmith@example.com")
		c := &resetClient{viewsSite: &viewsSite{site: newSite(t, db, adminTemplateViews(t))}, resetURLToken: auth.DefaultResetURLToken}
		c.ForceLogin(user)
		fn(t, c, user)
	})
}

// resetConfirmPath returns the path of the reset link of user.
func resetConfirmPath(t *testing.T, db *orm.DB, user auth.BaseUser, pk any) string {
	t.Helper()
	token, err := (&auth.PasswordResetTokenGenerator{}).MakeToken(db, user)
	must(t, err)
	return "/reset/" + auth.URLSafeBase64Encode([]byte(fmt.Sprint(pk))) + "/" + token + "/"
}

// Ported from Django: tests/auth_tests/test_templates.py::AuthTemplateTests.test_password_reset_view
func TestDjangoAuthTemplatePasswordResetView(t *testing.T) {
	authTemplateTest(t, func(t *testing.T, c *resetClient, _ *auth.User) {
		resp := c.Get("/password_reset/")
		djangotest.AssertContains(t, resp, "<title>Password reset | Django site admin</title>")
		djangotest.AssertContains(t, resp, "<h1>Password reset</h1>")
	})
}

// Ported from Django: tests/auth_tests/test_templates.py::AuthTemplateTests.test_password_reset_view_error_title
func TestDjangoAuthTemplatePasswordResetViewErrorTitle(t *testing.T) {
	authTemplateTest(t, func(t *testing.T, c *resetClient, _ *auth.User) {
		resp := c.Post("/password_reset/", url.Values{})
		djangotest.AssertContains(t, resp, "<title>Error: Password reset | Django site admin</title>")
	})
}

// Ported from Django: tests/auth_tests/test_templates.py::AuthTemplateTests.test_password_reset_done_view
func TestDjangoAuthTemplatePasswordResetDoneView(t *testing.T) {
	authTemplateTest(t, func(t *testing.T, c *resetClient, _ *auth.User) {
		resp := c.Get("/password_reset/done/")
		djangotest.AssertContains(t, resp, "<title>Password reset sent | Django site admin</title>")
		djangotest.AssertContains(t, resp, "<h1>Password reset sent</h1>")
	})
}

// Ported from Django: tests/auth_tests/test_templates.py::AuthTemplateTests.test_password_reset_confirm_view_invalid_token
func TestDjangoAuthTemplatePasswordResetConfirmViewInvalidToken(t *testing.T) {
	authTemplateTest(t, func(t *testing.T, c *resetClient, _ *auth.User) {
		resp := c.Get("/reset/Bad/Bad-Token/")
		djangotest.AssertContains(t, resp, "<title>Password reset unsuccessful | Django site admin</title>")
		djangotest.AssertContains(t, resp, "<h1>Password reset unsuccessful</h1>")
	})
}

// Ported from Django: tests/auth_tests/test_templates.py::AuthTemplateTests.test_password_reset_confirm_view_valid_token
func TestDjangoAuthTemplatePasswordResetConfirmViewValidToken(t *testing.T) {
	authTemplateTest(t, func(t *testing.T, c *resetClient, user *auth.User) {
		resp := c.Get(resetConfirmPath(t, c.db, user, user.ID))
		djangotest.AssertContains(t, resp, "<title>Enter new password | Django site admin</title>")
		djangotest.AssertContains(t, resp, "<h1>Enter new password</h1>")
		// The username is added to the password reset confirmation form to
		// help browser's password managers.
		djangotest.AssertContains(t, resp, `<input class="hidden" autocomplete="username" value="jsmith">`)
	})
}

// Ported from Django: tests/auth_tests/test_templates.py::AuthTemplateTests.test_password_reset_confirm_view_error_title
func TestDjangoAuthTemplatePasswordResetConfirmViewErrorTitle(t *testing.T) {
	authTemplateTest(t, func(t *testing.T, c *resetClient, user *auth.User) {
		resp := c.Post(resetConfirmPath(t, c.db, user, user.ID), url.Values{})
		djangotest.AssertContains(t, resp, "<title>Error: Enter new password | Django site admin</title>")
	})
}

// Ported from Django: tests/auth_tests/test_templates.py::AuthTemplateTests.test_password_reset_confirm_view_custom_username_hint
func TestDjangoAuthTemplatePasswordResetConfirmViewCustomUsernameHint(t *testing.T) {
	djangotest.EachDB(t, customUserModels(&CustomUser{}), func(t *testing.T, db *orm.DB) {
		noValidators(t)
		user := &CustomUser{Email: "joe@example.com", IsActive: true, DateOfBirth: orm.NewDate(1986, 11, 11), FirstName: "Joe"}
		user.SetUnusablePassword()
		must(t, orm.Query[CustomUser](db).Create(t.Context(), user))
		c := &resetClient{viewsSite: &viewsSite{site: newSite(t, db, adminTemplateViews(t))}, resetURLToken: auth.DefaultResetURLToken}
		resp := c.Get(resetConfirmPath(t, db, user, strconv.FormatInt(user.ID, 10)))
		djangotest.AssertContains(t, resp, "<title>Enter new password | Django site admin</title>")
		djangotest.AssertContains(t, resp, "<h1>Enter new password</h1>")
		// The username field is added to the password reset confirmation
		// form to help browser's password managers.
		djangotest.AssertContains(t, resp, `<input class="hidden" autocomplete="username" value="joe@example.com">`)
	})
}

// Ported from Django: tests/auth_tests/test_templates.py::AuthTemplateTests.test_password_reset_complete_view
func TestDjangoAuthTemplatePasswordResetCompleteView(t *testing.T) {
	authTemplateTest(t, func(t *testing.T, c *resetClient, _ *auth.User) {
		resp := c.Get("/reset/done/")
		djangotest.AssertContains(t, resp, "<title>Password reset complete | Django site admin</title>")
		djangotest.AssertContains(t, resp, "<h1>Password reset complete</h1>")
	})
}

// Ported from Django: tests/auth_tests/test_templates.py::AuthTemplateTests.test_password_reset_change_view
func TestDjangoAuthTemplatePasswordResetChangeView(t *testing.T) {
	authTemplateTest(t, func(t *testing.T, c *resetClient, _ *auth.User) {
		resp := c.Get("/password_change/")
		djangotest.AssertContains(t, resp, "<title>Password change | Django site admin</title>")
		djangotest.AssertContains(t, resp, "<h1>Password change</h1>")
	})
}

// Ported from Django: tests/auth_tests/test_templates.py::AuthTemplateTests.test_password_change_done_view
func TestDjangoAuthTemplatePasswordChangeDoneView(t *testing.T) {
	authTemplateTest(t, func(t *testing.T, c *resetClient, _ *auth.User) {
		resp := c.Get("/password_change/done/")
		djangotest.AssertContains(t, resp, "<title>Password change successful | Django site admin</title>")
		djangotest.AssertContains(t, resp, "<h1>Password change successful</h1>")
	})
}
