package djangogo

import (
	"io"
	"net/http"
	"strings"
	"testing"

	"github.com/oliverhaas/djangogo/conf"
	"github.com/oliverhaas/djangogo/djangotest"
	"github.com/oliverhaas/djangogo/urls"
	"github.com/oliverhaas/djangogo/views"
)

// explodingPoll is a view that panics.
func explodingPoll(http.ResponseWriter, *http.Request) { panic("poll exploded") }

// malformedPoll is a view that returns a BadRequest error.
func malformedPoll(http.ResponseWriter, *http.Request) error {
	return views.BadRequest("Malformed poll")
}

// No Django test exists: with Debug a view that panics and a view that
// returns views.ErrBadRequest get the technical 500 page, which names the
// view as "Raised during", as Django's technical_500_response does.
func TestDebugErrorShowsTheTechnical500Page(t *testing.T) {
	app := newWiredApp(t, conf.Settings{Debug: true}, routeApp{[]urls.Route{
		urls.PathFunc("explode/", explodingPoll, "explode"),
		urls.Path("malformed/", views.Handler(nil, malformedPoll), "malformed"),
	}})
	app.Err = io.Discard

	rec := request(app, http.MethodGet, "/explode/")
	djangotest.AssertEqual(t, rec.Code, http.StatusInternalServerError)
	body := rec.Body.String()
	for _, want := range []string{
		"<h1>string at /explode/</h1>",
		`<th scope="row">Raised during:</th><td>github.com/oliverhaas/djangogo.explodingPoll</td>`,
	} {
		if !strings.Contains(body, want) {
			t.Errorf("the page of /explode/ lacks %q:\n%s", want, body)
		}
	}

	rec = request(app, http.MethodGet, "/malformed/")
	djangotest.AssertEqual(t, rec.Code, http.StatusBadRequest)
	body = rec.Body.String()
	for _, want := range []string{
		"<h1>BadRequest at /malformed/</h1>",
		`<pre class="exception_value">Malformed poll</pre>`,
		`<th scope="row">Raised during:</th><td>github.com/oliverhaas/djangogo.malformedPoll</td>`,
	} {
		if !strings.Contains(body, want) {
			t.Errorf("the page of /malformed/ lacks %q:\n%s", want, body)
		}
	}
}
