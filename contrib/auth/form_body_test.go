package auth_test

import (
	"net/http"
	"net/url"
	"testing"

	"github.com/oliverhaas/djangogo/contrib/auth"
	"github.com/oliverhaas/djangogo/djangotest"
	"github.com/oliverhaas/djangogo/files"
	"github.com/oliverhaas/djangogo/mail"
	"github.com/oliverhaas/djangogo/orm"
)

// No Django test exists: Django's test client posts multipart form data, and
// the ports post url-encoded data. The login, password change and logout
// views read a multipart form too.
func TestViewsReadMultipartForms(t *testing.T) {
	eachDB(t, func(t *testing.T, db *orm.DB) {
		s := newViewsSite(t, db)
		s.Post("/login/", djangotest.Multipart{Values: url.Values{"username": {"testclient"}, "password": {"password"}}})
		if _, ok := s.Session().Get(auth.SessionKey); !ok {
			t.Fatal("the multipart login left no user in the session")
		}
		resp := s.Post("/password_change/", djangotest.Multipart{Values: passwordChangeData})
		djangotest.AssertRedirects(t, resp, "/password_change/done/", djangotest.FetchRedirectResponse(false))
		resp = s.Post("/logout/", djangotest.Multipart{Values: url.Values{"next": {"/somewhere/"}}})
		djangotest.AssertRedirects(t, resp, "/somewhere/", djangotest.FetchRedirectResponse(false))
		s.assertLoggedOut(t)
	})
}

// No Django test exists: the password reset view and its confirm page read a
// multipart form, as Django's test client posts one.
func TestResetViewsReadMultipartForms(t *testing.T) {
	resetViewsTest(t, func(t *testing.T, c *resetClient) {
		resp := c.Post("/password_reset/", djangotest.Multipart{Values: url.Values{"email": {"staffmember@example.com"}}})
		djangotest.AssertStatus(t, resp, http.StatusFound)
		outbox := mail.Outbox()
		if len(outbox) != 1 {
			t.Fatalf("the outbox holds %d messages, want 1", len(outbox))
		}
		_, path := readSignupEmail(t, outbox[0])
		c.Post(path, djangotest.Multipart{Values: newPasswordData})
		if !staffUser(t, c).CheckPassword("anewpassword") {
			t.Error("the password did not change")
		}
	})
}

// No Django test exists: the login view reads the form with files.ParseForm,
// so a form over DATA_UPLOAD_MAX_NUMBER_FIELDS gets 400, as Django answers
// the TooManyFieldsSent that request.POST raises.
func TestLoginFormOverUploadLimits(t *testing.T) {
	eachDB(t, func(t *testing.T, db *orm.DB) {
		s := newViewsSite(t, db)
		cfg := files.CurrentConfig()
		cfg.DataUploadMaxNumberFields = 1
		t.Cleanup(files.Configure(cfg))
		resp := s.Post("/login/", url.Values{"username": {"testclient"}, "password": {"password"}})
		djangotest.AssertStatus(t, resp, http.StatusBadRequest)
		s.assertLoggedOut(t)
	})
}
