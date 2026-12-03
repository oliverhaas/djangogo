package djangogo

import (
	"io"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/oliverhaas/djangogo/conf"
	"github.com/oliverhaas/djangogo/csp"
	"github.com/oliverhaas/djangogo/djangotest"
	"github.com/oliverhaas/djangogo/urls"
)

// cspNonceTemplate is Django's context_processors/csp_nonce.html.
const cspNonceTemplate = `<!DOCTYPE html>
<html lang="en">
<head>
    <meta charset="UTF-8">
    <title>CSP Nonce Test</title>
</head>
<body>
    <h1>CSP Nonce Test</h1>
    <p>CSP Nonce is present: {{ csp_nonce }}</p>
    <script nonce="{{ csp_nonce }}">
        console.log("This script is allowed to run due to the nonce.");
    </script>
    <script>
        console.log("This script might be blocked by CSP if a nonce is required.");
    </script>
</body>
</html>
`

// cspNonceApp is the setup of Django's CSPContextProcessorTests: the csp
// context processor, the policy script-src 'self' with the nonce, and the
// view csp_nonce_processor, which renders csp_nonce.html.
func cspNonceApp(t *testing.T) *djangotest.Client {
	t.Helper()
	dir := t.TempDir()
	path := filepath.Join(dir, "context_processors", "csp_nonce.html")
	if err := os.MkdirAll(filepath.Dir(path), 0o750); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(path, []byte(cspNonceTemplate), 0o600); err != nil {
		t.Fatal(err)
	}
	var app *Application
	view := func(w http.ResponseWriter, r *http.Request) {
		out, err := app.Templates.RenderRequest(r, "context_processors/csp_nonce.html", nil)
		if err != nil {
			http.Error(w, err.Error(), http.StatusInternalServerError)
			return
		}
		_, _ = io.WriteString(w, out)
	}
	app = newWiredApp(t, conf.Settings{
		Templates: conf.Templates{
			Dirs:              []string{dir},
			ContextProcessors: []string{"django.template.context_processors.csp"},
		},
		AllowedHosts: []string{djangotest.DefaultHost},
		SecureCSP:    csp.Policy{"script-src": {csp.Self, csp.Nonce}},
	}, routeApp{[]urls.Route{urls.PathFunc("GET /csp_nonce/{$}", view, "csp_nonce")}})
	return djangotest.NewClient(t, app.Handler)
}

// cspNonce returns the nonce of the context of resp.
func cspNonce(t *testing.T, resp *djangotest.Response) string {
	t.Helper()
	v, ok := resp.Context("csp_nonce")
	if !ok {
		t.Fatal("csp_nonce is not in the context")
	}
	n, ok := v.(*csp.LazyNonce)
	if !ok {
		t.Fatalf("csp_nonce is %T, want *csp.LazyNonce", v)
	}
	return n.String()
}

// Ported from Django: tests/context_processors/tests.py::CSPContextProcessorTests.test_csp_nonce_in_context
func TestCSPNonceInContext(t *testing.T) {
	resp := cspNonceApp(t).Get("/csp_nonce/")
	djangotest.AssertStatus(t, resp, http.StatusOK)
	if _, ok := resp.Context("csp_nonce"); !ok {
		t.Error("csp_nonce is not in the context")
	}
}

// Go: Middleware is part of the default stack, so the test calls the context
// processor with a request that did not pass through it.
//
// Ported from Django: tests/context_processors/tests.py::CSPContextProcessorTests.test_csp_nonce_in_context_no_middleware
func TestCSPNonceInContextNoMiddleware(t *testing.T) {
	ctx := csp.ContextProcessor(httptest.NewRequest(http.MethodGet, "/", nil))
	v, ok := ctx["csp_nonce"]
	djangotest.AssertEqual(t, ok, true)
	djangotest.AssertEqual(t, v, nil)
}

// Ported from Django: tests/context_processors/tests.py::CSPContextProcessorTests.test_csp_nonce_in_header
func TestCSPNonceInHeader(t *testing.T) {
	resp := cspNonceApp(t).Get("/csp_nonce/")
	header := resp.Header.Get(csp.HeaderEnforce)
	if header == "" {
		t.Fatalf("no %s header", csp.HeaderEnforce)
	}
	nonce := cspNonce(t, resp)
	if !strings.Contains(header, "'nonce-"+nonce+"'") {
		t.Errorf("header %q lacks the nonce %q", header, nonce)
	}
}

// Ported from Django: tests/context_processors/tests.py::CSPContextProcessorTests.test_different_nonce_per_request
func TestCSPDifferentNoncePerRequest(t *testing.T) {
	client := cspNonceApp(t)
	first := cspNonce(t, client.Get("/csp_nonce/"))
	second := cspNonce(t, client.Get("/csp_nonce/"))
	if first == second {
		t.Errorf("both requests got the nonce %q", first)
	}
}

// Ported from Django: tests/context_processors/tests.py::CSPContextProcessorTests.test_csp_nonce_in_template
func TestCSPNonceInTemplate(t *testing.T) {
	resp := cspNonceApp(t).Get("/csp_nonce/")
	nonce := cspNonce(t, resp)
	djangotest.AssertContains(t, resp, `<script nonce="`+nonce+`">`)
}

// Ported from Django: tests/context_processors/tests.py::CSPContextProcessorTests.test_csp_nonce_length
func TestCSPNonceLength(t *testing.T) {
	resp := cspNonceApp(t).Get("/csp_nonce/")
	djangotest.AssertEqual(t, len(cspNonce(t, resp)), 22)
}

// Go: the debug page of Recover is Django's technical_500_response, which
// overrides both policies with empty ones.
//
// Ported from Django: tests/middleware/test_csp.py::CSPMiddlewareTest.test_csp_500_debug_view
//
// Test that the CSP headers are not added to the debug view.
func TestCSP500DebugView(t *testing.T) {
	policy := csp.Policy{"default-src": {csp.Self}}
	fail := func(http.ResponseWriter, *http.Request) { panic("boom") }
	app := newWiredApp(t, conf.Settings{
		Debug: true, AllowedHosts: []string{djangotest.DefaultHost}, SecureCSP: policy, SecureCSPReportOnly: policy,
	},
		routeApp{[]urls.Route{urls.PathFunc("GET /csp-500/{$}", fail, "csp_500")}})
	app.Out, app.Err = io.Discard, io.Discard
	resp := djangotest.NewClient(t, app.Handler).Get("/csp-500/")
	djangotest.AssertStatus(t, resp, http.StatusInternalServerError)
	for _, header := range []string{csp.HeaderEnforce, csp.HeaderReportOnly} {
		if v := resp.Header.Values(header); v != nil {
			t.Errorf("%s = %q, want no header", header, v)
		}
	}
}

// No Django test exists: without Debug, the 500 page passes through the CSP
// middleware as Django's handler500 response does, and has the headers.
func TestCSP500WithoutDebug(t *testing.T) {
	policy := csp.Policy{"default-src": {csp.Self}}
	fail := func(http.ResponseWriter, *http.Request) { panic("boom") }
	app := newWiredApp(t, conf.Settings{AllowedHosts: []string{djangotest.DefaultHost}, SecureCSP: policy},
		routeApp{[]urls.Route{urls.PathFunc("GET /csp-500/{$}", fail, "csp_500")}})
	app.Out, app.Err = io.Discard, io.Discard
	resp := djangotest.NewClient(t, app.Handler).Get("/csp-500/")
	djangotest.AssertStatus(t, resp, http.StatusInternalServerError)
	djangotest.AssertEqual(t, resp.Header.Get(csp.HeaderEnforce), "default-src 'self'")
}
