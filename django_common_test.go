package djangogo

import (
	"net/http"
	"regexp"
	"testing"

	"github.com/oliverhaas/djangogo/conf"
	"github.com/oliverhaas/djangogo/djangotest"
	"github.com/oliverhaas/djangogo/urls"
)

// commonClient returns a client of an application with the routes slash/ and
// noslash, the host testserver and www.testserver, and the settings s.
func commonClient(t *testing.T, s conf.Settings) *djangotest.Client {
	t.Helper()
	s.AllowedHosts = []string{djangotest.DefaultHost, "www." + djangotest.DefaultHost}
	s.AppendSlash = true
	ok := func(w http.ResponseWriter, _ *http.Request) { _, _ = w.Write([]byte("OK")) }
	app := newWiredApp(t, s, routeApp{[]urls.Route{
		urls.PathFunc("slash/", ok, "slash"),
		urls.PathFunc("noslash", ok, "noslash"),
	}})
	return djangotest.NewClient(t, app.Handler)
}

// No Django test exists: the default middleware stack of the application
// makes the PREPEND_WWW redirect of CommonMiddleware, with the slash of
// APPEND_SLASH in the same redirect, and leaves a host with "www." alone.
func TestApplicationPrependWWW(t *testing.T) {
	client := commonClient(t, conf.Settings{PrependWWW: true})
	djangotest.AssertRedirects(t, client.Get("/slash?a=1"), "http://www.testserver/slash/?a=1",
		djangotest.StatusCode(http.StatusMovedPermanently), djangotest.FetchRedirectResponse(false))
	djangotest.AssertRedirects(t, client.Get("/noslash"), "http://www.testserver/noslash",
		djangotest.StatusCode(http.StatusMovedPermanently), djangotest.FetchRedirectResponse(false))
	djangotest.AssertContains(t, client.Get("/slash/", djangotest.Header("Host", "www.testserver")), "OK")
}

// No Django test exists: the default middleware stack of the application
// answers a request with a user agent of DISALLOWED_USER_AGENTS with the 403
// page of PermissionDenied.
func TestApplicationDisallowedUserAgents(t *testing.T) {
	client := commonClient(t, conf.Settings{DisallowedUserAgents: []*regexp.Regexp{regexp.MustCompile(`^BadBot`)}})
	djangotest.AssertContains(t, client.Get("/slash/", djangotest.Header("User-Agent", "BadBot/1.0")),
		"403 Forbidden", djangotest.StatusCode(http.StatusForbidden))
	djangotest.AssertContains(t, client.Get("/slash/", djangotest.Header("User-Agent", "GoodBot/1.0")), "OK")
}
