package views_test

import (
	"errors"
	"net/http"
	"net/http/httptest"
	"testing"

	"github.com/oliverhaas/djangogo/djangotest"
	"github.com/oliverhaas/djangogo/views"
)

// TestTrackErrors checks that TrackErrors keeps the first error that
// ServeError got for the request or a request derived from it.
//
// No Django test exists: Django sees the exception of a view in the handler.
func TestTrackErrors(t *testing.T) {
	r, first := views.TrackErrors(httptest.NewRequest(http.MethodGet, "/", nil))
	djangotest.AssertEqual(t, first(), error(nil))

	missing := views.NotFound("gone")
	views.ServeError(httptest.NewRecorder(), r.WithContext(r.Context()), nil, missing)
	views.ServeError(httptest.NewRecorder(), r, nil, views.PermissionDenied("no"))
	if !errors.Is(first(), missing) {
		t.Errorf("first() = %v, want %v", first(), missing)
	}
}
