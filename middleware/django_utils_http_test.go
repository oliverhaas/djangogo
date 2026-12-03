package middleware_test

import (
	"testing"

	"github.com/oliverhaas/djangogo/middleware"
)

// Ported from Django: tests/utils_tests/test_http.py::IsSameDomainTests.test_good
func TestIsSameDomainGood(t *testing.T) {
	for _, pair := range [][2]string{
		{"example.com", "example.com"},
		{"example.com", ".example.com"},
		{"foo.example.com", ".example.com"},
		{"example.com:8888", "example.com:8888"},
		{"example.com:8888", ".example.com:8888"},
		{"foo.example.com:8888", ".example.com:8888"},
	} {
		if !middleware.IsSameDomain(pair[0], pair[1]) {
			t.Errorf("IsSameDomain(%q, %q) = false, want true", pair[0], pair[1])
		}
	}
}

// Ported from Django: tests/utils_tests/test_http.py::IsSameDomainTests.test_bad
func TestIsSameDomainBad(t *testing.T) {
	for _, pair := range [][2]string{
		{"example2.com", "example.com"},
		{"foo.example.com", "example.com"},
		{"example.com:9999", "example.com:8888"},
		{"foo.example.com:8888", ""},
	} {
		if middleware.IsSameDomain(pair[0], pair[1]) {
			t.Errorf("IsSameDomain(%q, %q) = true, want false", pair[0], pair[1])
		}
	}
}
