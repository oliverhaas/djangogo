package djangogo

import (
	"net/http"
	"slices"
	"testing"

	"github.com/oliverhaas/djangogo/conf"
	"github.com/oliverhaas/djangogo/djangotest"
	"github.com/oliverhaas/djangogo/urls"
)

// Ported from Django: tests/project_template/test_settings.py::TestStartProjectSettings.test_middleware_headers
//
// The headers that the default middleware sends do not change by accident.
// For example, "Vary: Cookie" never appears, since it prevents the caching
// of responses.
//
// Go: the default middleware stack of an Application is the MIDDLEWARE of
// Django's project template. The view sets the content type of Django's
// empty HttpResponse. The test leaves out Content-Length, which the Go
// server and not the middleware adds.
func TestStartProjectSettingsMiddlewareHeaders(t *testing.T) {
	empty := func(w http.ResponseWriter, _ *http.Request) {
		w.Header().Set("Content-Type", "text/html; charset=utf-8")
	}
	app := newWiredApp(t, conf.Settings{AllowedHosts: []string{djangotest.DefaultHost}},
		routeApp{[]urls.Route{urls.PathFunc("GET /empty/{$}", empty, "empty")}})
	resp := djangotest.NewClient(t, app.Handler).Get("/empty/")
	var headers []string
	for name, values := range resp.Header {
		if name == "Content-Length" {
			continue
		}
		for _, v := range values {
			headers = append(headers, name+": "+v)
		}
	}
	slices.Sort(headers)
	djangotest.AssertEqual(t, headers, []string{
		"Content-Type: text/html; charset=utf-8",
		"Cross-Origin-Opener-Policy: same-origin",
		"Referrer-Policy: same-origin",
		"X-Content-Type-Options: nosniff",
		"X-Frame-Options: DENY",
	})
}
