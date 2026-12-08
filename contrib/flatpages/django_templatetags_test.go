package flatpages_test

import (
	"strings"
	"testing"

	"github.com/oliverhaas/djangogo/contrib/auth"
	"github.com/oliverhaas/djangogo/contrib/flatpages"
	"github.com/oliverhaas/djangogo/contrib/sites"
	"github.com/oliverhaas/djangogo/djangotest"
	"github.com/oliverhaas/djangogo/orm"
	"github.com/oliverhaas/djangogo/templates"
)

// tagTests runs fn on each database with the pages of flatpageTests, the
// SITE_ID 1 and the flat pages library registered.
func tagTests(t *testing.T, fn func(t *testing.T, db *orm.DB)) {
	t.Helper()
	flatpageTests(t, func(t *testing.T, db *orm.DB) {
		t.Cleanup(sites.Configure(sites.Config{SiteID: 1}))
		t.Cleanup(templates.Register(flatpages.Library(db)))
		fn(t, db)
	})
}

// renderTag renders src without a request.
func renderTag(t *testing.T, src string, ctx map[string]any) string {
	t.Helper()
	out, err := templates.New().RenderString(src, ctx)
	if err != nil {
		t.Fatal(err)
	}
	return out
}

// createTestUser saves the user of the tests that need one.
func createTestUser(t *testing.T, db *orm.DB) *auth.User {
	t.Helper()
	me, err := auth.CreateUser(t.Context(), db, "testuser", "test@example.com", "s3krit", false, false, true)
	if err != nil {
		t.Fatal(err)
	}
	return me
}

// Ported from Django: tests/flatpages_tests/test_templatetags.py::FlatpageTemplateTagTests.test_get_flatpages_tag
func TestGetFlatpagesTag(t *testing.T) {
	tagTests(t, func(t *testing.T, _ *orm.DB) {
		out := renderTag(t, "{% load flatpages %}{% get_flatpages as flatpages %}"+
			"{% for page in flatpages %}{{ page.title }},{% endfor %}", nil)
		djangotest.AssertEqual(t, out, "A Flatpage,A Nested Flatpage,")
	})
}

// Ported from Django: tests/flatpages_tests/test_templatetags.py::FlatpageTemplateTagTests.test_get_flatpages_tag_for_anon_user
func TestGetFlatpagesTagForAnonUser(t *testing.T) {
	tagTests(t, func(t *testing.T, _ *orm.DB) {
		out := renderTag(t, "{% load flatpages %}{% get_flatpages for anonuser as flatpages %}"+
			"{% for page in flatpages %}{{ page.title }},{% endfor %}",
			map[string]any{"anonuser": auth.AnonymousUser{}})
		djangotest.AssertEqual(t, out, "A Flatpage,A Nested Flatpage,")
	})
}

// Ported from Django: tests/flatpages_tests/test_templatetags.py::FlatpageTemplateTagTests.test_get_flatpages_tag_for_user
func TestGetFlatpagesTagForUser(t *testing.T) {
	tagTests(t, func(t *testing.T, db *orm.DB) {
		out := renderTag(t, "{% load flatpages %}{% get_flatpages for me as flatpages %}"+
			"{% for page in flatpages %}{{ page.title }},{% endfor %}",
			map[string]any{"me": createTestUser(t, db)})
		djangotest.AssertEqual(t, out, "A Flatpage,A Nested Flatpage,Sekrit Nested Flatpage,Sekrit Flatpage,")
	})
}

// Ported from Django: tests/flatpages_tests/test_templatetags.py::FlatpageTemplateTagTests.test_get_flatpages_with_prefix
func TestGetFlatpagesWithPrefix(t *testing.T) {
	tagTests(t, func(t *testing.T, _ *orm.DB) {
		out := renderTag(t, "{% load flatpages %}{% get_flatpages '/location/' as location_flatpages %}"+
			"{% for page in location_flatpages %}{{ page.title }},{% endfor %}", nil)
		djangotest.AssertEqual(t, out, "A Nested Flatpage,")
	})
}

// Ported from Django: tests/flatpages_tests/test_templatetags.py::FlatpageTemplateTagTests.test_get_flatpages_with_prefix_for_anon_user
func TestGetFlatpagesWithPrefixForAnonUser(t *testing.T) {
	tagTests(t, func(t *testing.T, _ *orm.DB) {
		out := renderTag(t, "{% load flatpages %}{% get_flatpages '/location/' for anonuser as location_flatpages %}"+
			"{% for page in location_flatpages %}{{ page.title }},{% endfor %}",
			map[string]any{"anonuser": auth.AnonymousUser{}})
		djangotest.AssertEqual(t, out, "A Nested Flatpage,")
	})
}

// Ported from Django: tests/flatpages_tests/test_templatetags.py::FlatpageTemplateTagTests.test_get_flatpages_with_prefix_for_user
func TestGetFlatpagesWithPrefixForUser(t *testing.T) {
	tagTests(t, func(t *testing.T, db *orm.DB) {
		out := renderTag(t, "{% load flatpages %}{% get_flatpages '/location/' for me as location_flatpages %}"+
			"{% for page in location_flatpages %}{{ page.title }},{% endfor %}",
			map[string]any{"me": createTestUser(t, db)})
		djangotest.AssertEqual(t, out, "A Nested Flatpage,Sekrit Nested Flatpage,")
	})
}

// Ported from Django: tests/flatpages_tests/test_templatetags.py::FlatpageTemplateTagTests.test_get_flatpages_with_variable_prefix
func TestGetFlatpagesWithVariablePrefix(t *testing.T) {
	tagTests(t, func(t *testing.T, _ *orm.DB) {
		out := renderTag(t, "{% load flatpages %}{% get_flatpages location_prefix as location_flatpages %}"+
			"{% for page in location_flatpages %}{{ page.title }},{% endfor %}",
			map[string]any{"location_prefix": "/location/"})
		djangotest.AssertEqual(t, out, "A Nested Flatpage,")
	})
}

// Ported from Django: tests/flatpages_tests/test_templatetags.py::FlatpageTemplateTagTests.test_parsing_errors
func TestGetFlatpagesParsingErrors(t *testing.T) {
	tagTests(t, func(t *testing.T, _ *orm.DB) {
		const msg = "get_flatpages expects a syntax of get_flatpages ['url_starts_with'] [for user] as context_name"
		for _, src := range []string{
			"{% load flatpages %}{% get_flatpages %}",
			"{% load flatpages %}{% get_flatpages as %}",
			"{% load flatpages %}{% get_flatpages cheesecake flatpages %}",
			"{% load flatpages %}{% get_flatpages as flatpages asdf %}",
			"{% load flatpages %}{% get_flatpages cheesecake user as flatpages %}",
			"{% load flatpages %}{% get_flatpages for user as flatpages asdf %}",
			"{% load flatpages %}{% get_flatpages prefix for user as flatpages asdf %}",
		} {
			_, err := templates.New().RenderString(src, nil)
			if err == nil || !strings.Contains(err.Error(), msg) {
				t.Errorf("%s: got %v, want the syntax error", src, err)
			}
		}
	})
}
