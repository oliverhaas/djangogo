package djangogo

import (
	"net/http"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/oliverhaas/djangogo/conf"
	"github.com/oliverhaas/djangogo/djangotest"
	"github.com/oliverhaas/djangogo/urls"
	"github.com/oliverhaas/djangogo/views"
)

// noPoll is a view that returns a NotFound error.
func noPoll(http.ResponseWriter, *http.Request) error { return views.NotFound("No poll matches.") }

// No Django test exists: with Debug the application answers a path that no
// route matches, and a view that returns views.ErrNotFound, with the technical
// 404 page in place of the 404.html of the project, as Django's
// response_for_exception does with DEBUG. The page lists the routes and names
// the view.
func TestDebugNotFoundShowsTheTechnical404Page(t *testing.T) {
	dir := t.TempDir()
	if err := os.WriteFile(filepath.Join(dir, "404.html"), []byte("Missing {{ request_path }}"), 0o600); err != nil {
		t.Fatal(err)
	}
	s := conf.Settings{Debug: true, Templates: conf.Templates{Dirs: []string{dir}, AppDirs: true}}
	app := newWiredApp(t, s, routeApp{[]urls.Route{urls.Path("polls/", views.Handler(nil, noPoll), "polls")}})

	rec := request(app, http.MethodGet, "/nope/")
	djangotest.AssertEqual(t, rec.Code, http.StatusNotFound)
	body := rec.Body.String()
	for _, want := range []string{
		"<title>Page not found at /nope/</title>",
		"<td>GET</td>",
		"<td>http://example.com/nope/</td>",
		"[name='polls']",
		"The current path, <code>nope/</code>,",
	} {
		if !strings.Contains(body, want) {
			t.Errorf("the page of /nope/ lacks %q:\n%s", want, body)
		}
	}

	rec = request(app, http.MethodGet, "/polls/")
	djangotest.AssertEqual(t, rec.Code, http.StatusNotFound)
	body = rec.Body.String()
	for _, want := range []string{
		`<pre class="exception_value">No poll matches.</pre>`,
		"<td>github.com/oliverhaas/djangogo.noPoll</td>",
		"matched the last one.",
	} {
		if !strings.Contains(body, want) {
			t.Errorf("the page of /polls/ lacks %q:\n%s", want, body)
		}
	}
	if strings.Contains(body, "Missing") {
		t.Errorf("the page of /polls/ is the 404.html of the project:\n%s", body)
	}
}
