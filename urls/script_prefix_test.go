package urls_test

import (
	"net/http"
	"net/http/httptest"
	"testing"

	"github.com/oliverhaas/djangogo/urls"
)

// pathsOf serves target under urls.WithScriptName(name) and returns what the
// view sees: the script name, request.path and request.path_info, and the
// escaped path.
func pathsOf(name, target string) (scriptName, path, pathInfo, escaped string) {
	view := http.HandlerFunc(func(_ http.ResponseWriter, r *http.Request) {
		scriptName, path, pathInfo, escaped = urls.ScriptName(r), urls.RequestPath(r), r.URL.Path, r.URL.EscapedPath()
	})
	urls.WithScriptName(name)(view).ServeHTTP(httptest.NewRecorder(), httptest.NewRequest(http.MethodGet, target, nil))
	return scriptName, path, pathInfo, escaped
}

// TestWithScriptNamePath assembles request.path from the script name and the
// path below it, whether or not the script name has a trailing slash (Django
// ticket 20169). The path is the one a proxy that strips the prefix sends.
//
// Ported from Django: tests/requests_tests/tests.py::RequestsTests.test_wsgirequest_with_script_name
func TestWithScriptNamePath(t *testing.T) {
	for _, name := range []string{"/PREFIX/", "/PREFIX"} {
		_, path, pathInfo, _ := pathsOf(name, "/somepath/")
		if path != "/PREFIX/somepath/" || pathInfo != "/somepath/" {
			t.Errorf("%s: path %q, path_info %q", name, path, pathInfo)
		}
	}
}

// TestWithScriptNameRootPath strips the script name from a path that has it.
//
// Ported from Django: tests/handlers/tests.py::AsyncHandlerRequestTests.test_root_path
func TestWithScriptNameRootPath(t *testing.T) {
	scriptName, path, pathInfo, _ := pathsOf("/root", "/root/somepath/")
	if path != "/root/somepath/" || scriptName != "/root" || pathInfo != "/somepath/" {
		t.Errorf("path %q, script name %q, path_info %q", path, scriptName, pathInfo)
	}
}

// No Django test exists: the script name is stripped only up to a slash, an
// escaped path keeps its escapes below the script name, and the path of the
// script name alone is "/". Without a script name nothing changes.
func TestWithScriptNameEdges(t *testing.T) {
	for _, tc := range []struct {
		name, target                        string
		scriptName, path, pathInfo, escaped string
	}{
		{"/app", "/apple/", "/app", "/app/apple/", "/apple/", "/apple/"},
		{"/app/", "/app", "/app/", "/app/", "/", "/"},
		{"/app", "/app/a%2Fb/", "/app", "/app/a/b/", "/a/b/", "/a%2Fb/"},
		{"/後台", "/%E5%BE%8C%E5%8F%B0/x/", "/後台", "/後台/x/", "/x/", "/x/"},
		{"", "/x/", "", "/x/", "/x/", "/x/"},
		{"/", "/x/", "", "/x/", "/x/", "/x/"},
	} {
		scriptName, path, pathInfo, escaped := pathsOf(tc.name, tc.target)
		if scriptName != tc.scriptName || path != tc.path || pathInfo != tc.pathInfo || escaped != tc.escaped {
			t.Errorf("%q under %q: script name %q, path %q, path_info %q, escaped %q; want %q, %q, %q, %q",
				tc.target, tc.name, scriptName, path, pathInfo, escaped, tc.scriptName, tc.path, tc.pathInfo, tc.escaped)
		}
	}
}

// No Django test exists: SetScriptPrefix adds the trailing slash that
// set_script_prefix adds, and ClearScriptPrefix brings back "/".
func TestScriptPrefix(t *testing.T) {
	t.Cleanup(urls.ClearScriptPrefix)
	urls.SetScriptPrefix("/app")
	if got := urls.ScriptPrefix(); got != "/app/" {
		t.Errorf("ScriptPrefix() = %q, want /app/", got)
	}
	urls.ClearScriptPrefix()
	if got := urls.ScriptPrefix(); got != "/" {
		t.Errorf("ScriptPrefix() = %q, want /", got)
	}
}
