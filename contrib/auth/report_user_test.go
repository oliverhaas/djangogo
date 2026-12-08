package auth_test

import (
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/oliverhaas/djangogo/contrib/auth"
	"github.com/oliverhaas/djangogo/middleware"
)

// No Django test exists: Middleware gives the technical 500 page of the
// request the user, Django's str(request.user): AnonymousUser without a
// login, else the username.
func TestMiddlewareReportUser(t *testing.T) {
	db := newTestDB(t)
	handler := middleware.Recover(middleware.RecoverOptions{Debug: true, Log: io.Discard})(
		auth.Middleware(db)(http.HandlerFunc(func(http.ResponseWriter, *http.Request) {
			panic("poll exploded")
		})))
	for _, tt := range []struct {
		user auth.BaseUser
		want string
	}{
		{nil, "<p>AnonymousUser</p>"},
		{createUser(t, db, "jacob", "pw"), "<p>jacob</p>"},
	} {
		r := httptest.NewRequest(http.MethodGet, "/", nil)
		if tt.user != nil {
			r = r.WithContext(auth.WithUser(r.Context(), tt.user))
		}
		rec := httptest.NewRecorder()
		handler.ServeHTTP(rec, r)
		if body := rec.Body.String(); !strings.Contains(body, tt.want) {
			t.Errorf("the page lacks %q:\n%s", tt.want, body)
		}
	}
}
