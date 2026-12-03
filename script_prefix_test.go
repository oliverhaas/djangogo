package djangogo

import (
	"bytes"
	"fmt"
	"log/slog"
	"net/http"
	"testing"

	"github.com/oliverhaas/djangogo/conf"
	"github.com/oliverhaas/djangogo/djangotest"
	"github.com/oliverhaas/djangogo/manage"
	"github.com/oliverhaas/djangogo/middleware"
	"github.com/oliverhaas/djangogo/templates"
	"github.com/oliverhaas/djangogo/urls"
)

// scriptNameApp builds an application with ForceScriptName name and the
// routes.
func scriptNameApp(t *testing.T, name string, routes ...urls.Route) *Application {
	t.Helper()
	return newWiredApp(t, conf.Settings{ForceScriptName: name, AllowedHosts: []string{djangotest.DefaultHost}}, routeApp{routes})
}

// pathsView writes request.path, the script name and request.path_info.
var pathsView = http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
	fmt.Fprintf(w, "%s|%s|%s", urls.RequestPath(r), urls.ScriptName(r), r.URL.Path)
})

// TestForceScriptName serves a request under FORCE_SCRIPT_NAME, with or
// without a trailing slash (Django ticket 20169): request.path has the script
// name, request.path_info has not. A path with the script name loses it, as in
// Django's ASGI handler; a path without it is the one a proxy that strips the
// prefix sends, which Django's WSGI handler gets.
//
// Go: a request has no SCRIPT_NAME of its own for FORCE_SCRIPT_NAME to take
// precedence over.
//
// Ported from Django: tests/handlers/tests.py::AsyncHandlerRequestTests.test_force_script_name
// Ported from Django: tests/requests_tests/tests.py::RequestsTests.test_wsgirequest_with_force_script_name
// Ported from Django: tests/requests_tests/tests.py::RequestsTests.test_wsgirequest_path_with_force_script_name_trailing_slash
func TestForceScriptName(t *testing.T) {
	for _, name := range []string{"/FORCED_PREFIX/", "/FORCED_PREFIX"} {
		client := djangotest.NewClient(t, scriptNameApp(t, name, urls.Path("somepath/", pathsView, "")).Handler)
		for _, target := range []string{"/FORCED_PREFIX/somepath/", "/somepath/"} {
			resp := client.Get(target)
			djangotest.AssertEqual(t, string(resp.Body), "/FORCED_PREFIX/somepath/|"+name+"|/somepath/")
		}
	}
}

// staticAndMediaURL returns the StaticURL or the MediaURL (setting) of an
// application with that URL set to u and ForceScriptName scriptName.
func staticAndMediaURL(t *testing.T, setting, u, scriptName string) string {
	t.Helper()
	s := conf.Settings{ForceScriptName: scriptName}
	if setting == "STATIC_URL" {
		s.StaticURL = u
		return newWiredApp(t, s).Settings.StaticURL
	}
	s.MediaURL = u
	return newWiredApp(t, s).Settings.MediaURL
}

// Go: an empty setting is unset, Django's None. An empty StaticURL is the
// default "/static/", so the row of None is MEDIA_URL's only.
//
// Ported from Django: tests/settings_tests/tests.py::MediaURLStaticURLPrefixTest.test_not_prefixed
func TestMediaURLStaticURLNotPrefixed(t *testing.T) {
	// Don't add SCRIPT_NAME prefix to absolute paths, URLs, or None.
	tests := []string{"/path/", "http://myhost.com/path/", "http://myhost/path/", "https://myhost/path/"}
	for _, setting := range []string{"MEDIA_URL", "STATIC_URL"} {
		for _, path := range tests {
			for _, scriptName := range []string{"/somesubpath", "/somesubpath/", "/", ""} {
				if got := staticAndMediaURL(t, setting, path, scriptName); got != path {
					t.Errorf("%s %q under %q: got %q", setting, path, scriptName, got)
				}
			}
		}
	}
	if got := staticAndMediaURL(t, "MEDIA_URL", "", "/somesubpath/"); got != "" {
		t.Errorf("empty MEDIA_URL: got %q", got)
	}
}

// Go: the row of a blank setting is left out: an empty setting is unset (see
// TestMediaURLStaticURLNotPrefixed).
//
// Ported from Django: tests/settings_tests/tests.py::MediaURLStaticURLPrefixTest.test_add_script_name_prefix
func TestMediaURLStaticURLAddScriptNamePrefix(t *testing.T) {
	tests := []struct{ scriptName, path, expected string }{
		// Relative paths.
		{"/somesubpath", "path/", "/somesubpath/path/"},
		{"/somesubpath/", "path/", "/somesubpath/path/"},
		{"/", "path/", "/path/"},
		// Invalid URLs.
		{"/somesubpath/", "htp://myhost.com/path/", "/somesubpath/htp://myhost.com/path/"},
	}
	for _, setting := range []string{"MEDIA_URL", "STATIC_URL"} {
		for _, tc := range tests {
			if got := staticAndMediaURL(t, setting, tc.path, tc.scriptName); got != tc.expected {
				t.Errorf("%s %q under %q: got %q, want %q", setting, tc.path, tc.scriptName, got, tc.expected)
			}
		}
	}
}

// reverseURLCommand prints the URL of the route "some_url".
type reverseURLCommand struct{ out *bytes.Buffer }

func (reverseURLCommand) Name() string { return "reverse_url" }
func (reverseURLCommand) Help() string { return "Print the URL of some_url." }

// Run reverses the route with the resolver of the {% url %} tag.
func (c reverseURLCommand) Run([]string) error {
	u, err := templates.URLResolverFunc()("some_url")
	fmt.Fprintln(c.out, u)
	return err
}

// commandRoutesApp is an app with routes and commands.
type commandRoutesApp struct {
	routeApp
	commands []manage.Command
}

func (a commandRoutesApp) Commands() []manage.Command { return a.commands }

// TestScriptPrefixSetInCommands reverses a URL in a command: it has the
// script prefix of FORCE_SCRIPT_NAME.
//
// Ported from Django: tests/user_commands/tests.py::CommandRunTests.test_script_prefix_set_in_commands
func TestScriptPrefixSetInCommands(t *testing.T) {
	var out bytes.Buffer
	app := newWiredApp(t, conf.Settings{ForceScriptName: "/PREFIX/"}, commandRoutesApp{
		routeApp: routeApp{[]urls.Route{urls.Path("some/url/", pathsView, "some_url")}},
		commands: []manage.Command{reverseURLCommand{&out}},
	})
	if err := app.Execute([]string{"reverse_url"}); err != nil {
		t.Fatal(err)
	}
	djangotest.AssertEqual(t, out.String(), "/PREFIX/some/url/\n")
}

// No Django test exists: under FORCE_SCRIPT_NAME the slash redirect, the full
// path and the log of a 404 have the script name.
func TestForceScriptNameRequestPaths(t *testing.T) {
	logs := captureSlog(t)
	fullPath := http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		fmt.Fprint(w, middleware.FullPath(r, false))
	})
	client := djangotest.NewClient(t, scriptNameApp(t, "/app", urls.Path("x/", fullPath, "x")).Handler)

	resp := client.Get("/app/x?q=1")
	djangotest.AssertEqual(t, resp.StatusCode, http.StatusMovedPermanently)
	djangotest.AssertEqual(t, resp.Header.Get("Location"), "/app/x/?q=1")
	djangotest.AssertContains(t, client.Get("/app/x/?q=1"), "/app/x/?q=1")

	client.Get("/app/missing/")
	records := logs.atLeast(slog.LevelWarn)
	messages := make([]string, 0, len(records))
	for _, rec := range records {
		messages = append(messages, rec.Message)
	}
	djangotest.AssertEqual(t, messages, []string{"Not Found: /app/missing/"})
}
