package urls_test

import (
	"net/http"
	"net/http/httptest"
	"testing"

	"github.com/oliverhaas/djangogo/urls"
)

// Go: the attribute should_append_slash is the method ShouldAppendSlash of
// urls.SlashOptOut.
//
// Ported from Django: tests/decorators/test_common.py::NoAppendSlashTests.test_no_append_slash_decorator
func TestNoAppendSlashDecorator(t *testing.T) {
	view := urls.NoAppendSlash(http.HandlerFunc(func(http.ResponseWriter, *http.Request) {}))
	opt, ok := view.(urls.SlashOptOut)
	if !ok {
		t.Fatalf("%T is not a urls.SlashOptOut", view)
	}
	if opt.ShouldAppendSlash() {
		t.Error("ShouldAppendSlash = true, want false")
	}
	rec := httptest.NewRecorder()
	view.ServeHTTP(rec, httptest.NewRequest(http.MethodGet, "/", nil))
	if rec.Code != http.StatusOK {
		t.Errorf("status = %d, want 200", rec.Code)
	}
}
