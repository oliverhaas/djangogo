package urls_test

import (
	"testing"

	"github.com/oliverhaas/djangogo/djangotest"
	"github.com/oliverhaas/djangogo/urls"
)

// Ported from Django: tests/utils_tests/test_http.py::EscapeLeadingSlashesTests.test
func TestEscapeLeadingSlashes(t *testing.T) {
	for _, tc := range []struct{ url, want string }{
		{"//example.com", "/%2Fexample.com"},
		{"//", "/%2F"},
	} {
		t.Run(tc.url, func(t *testing.T) {
			djangotest.AssertEqual(t, urls.EscapeLeadingSlashes(tc.url), tc.want)
		})
	}
}
