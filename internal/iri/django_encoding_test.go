package iri_test

import (
	"net/url"
	"testing"

	"github.com/oliverhaas/djangogo/djangotest"
	"github.com/oliverhaas/djangogo/internal/iri"
)

// Ported from Django: tests/utils_tests/test_encoding.py::TestRFC3987IEncodingUtils.test_iri_to_uri
// without the lazy string: Go has no lazy object.
func TestIRIToURI(t *testing.T) {
	cases := []struct{ iri, uri string }{
		// Valid UTF-8 sequences are encoded.
		{"red%09rosé#red", "red%09ros%C3%A9#red"},
		{"/blog/for/Jürgen Münster/", "/blog/for/J%C3%BCrgen%20M%C3%BCnster/"},
		{"locations/" + url.QueryEscape("Paris & Orléans"), "locations/Paris+%26+Orl%C3%A9ans"},
		// Reserved chars remain unescaped.
		{"%&", "%&"},
		{"red&♥ros%#red", "red&%E2%99%A5ros%#red"},
	}
	for _, c := range cases {
		t.Run(c.iri, func(t *testing.T) {
			djangotest.AssertEqual(t, iri.ToURI(c.iri), c.uri)
			// Test idempotency.
			djangotest.AssertEqual(t, iri.ToURI(iri.ToURI(c.iri)), c.uri)
		})
	}
}
