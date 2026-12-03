package views_test

import (
	"errors"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/oliverhaas/djangogo/csrf"
	"github.com/oliverhaas/djangogo/djangotest"
	"github.com/oliverhaas/djangogo/views"
)

// Ported from Django: tests/view_tests/tests/test_csrf.py::CsrfViewTests.test_custom_template_does_not_exist
//
// An exception is raised if a nonexistent template is supplied.
func TestCSRFFailureCustomTemplateDoesNotExist(t *testing.T) {
	req := httptest.NewRequest(http.MethodPost, "/", nil)
	rec := httptest.NewRecorder()
	err := views.CSRFFailurePage(rec, req, memEngine(t, nil), "", "nonexistent.html", false)
	if !errors.Is(err, views.ErrTemplateDoesNotExist) {
		t.Errorf("error = %v, want ErrTemplateDoesNotExist", err)
	}
	djangotest.AssertEqual(t, rec.Body.Len(), 0)
}

// Ported from Django: tests/view_tests/tests/test_csrf.py::CsrfViewTests.test_template_encoding
func TestCSRFFailureTemplateEncoding(t *testing.T) {
	t.Skip("Go: the built-in page is embedded in the binary, so no file is opened with an encoding")
}

// No Django test exists: the page of the project gets the context of the
// built-in page.
func TestCSRFFailureProjectTemplateContext(t *testing.T) {
	eng := memEngine(t, map[string]string{"403_csrf.html": "{{ title }}: {{ reason }} {{ no_cookie }}"})
	req := httptest.NewRequest(http.MethodPost, "/", nil)
	rec := httptest.NewRecorder()
	if err := views.CSRFFailurePage(rec, req, eng, csrf.ReasonNoCSRFCookie, "", false); err != nil {
		t.Fatal(err)
	}
	djangotest.AssertEqual(t, rec.Code, http.StatusForbidden)
	djangotest.AssertEqual(t, rec.Body.String(), "Forbidden: CSRF cookie not set. True")
}

// No Django test exists: the built-in page escapes the reason, which quotes
// request headers.
func TestCSRFFailureEscapesReason(t *testing.T) {
	req := httptest.NewRequest(http.MethodPost, "/", nil)
	rec := httptest.NewRecorder()
	if err := views.CSRFFailurePage(rec, req, nil, "Origin checking failed - <script> does not match", "", true); err != nil {
		t.Fatal(err)
	}
	djangotest.AssertEqual(t, rec.Code, http.StatusForbidden)
	djangotest.AssertEqual(t, rec.Header().Get("Content-Type"), "text/html; charset=utf-8")
	body := rec.Body.String()
	if want := "Origin checking failed - &lt;script&gt; does not match"; !strings.Contains(body, want) {
		t.Errorf("body lacks %q:\n%s", want, body)
	}
}
