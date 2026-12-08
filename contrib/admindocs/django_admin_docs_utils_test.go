package admindocs_test

import (
	"maps"
	"strings"
	"testing"

	"github.com/oliverhaas/djangogo/contrib/admindocs"
	"github.com/oliverhaas/djangogo/djangotest"
)

// utilsDocstring is the docstring of Django's TestUtils in
// tests/admin_docs/test_utils.py, which the tests parse.
const utilsDocstring = "\n" +
	"    This __doc__ output is required for testing. I copied this example from\n" +
	"    `admindocs` documentation. (TITLE)\n" +
	"\n" +
	"    Display an individual :model:`myapp.MyModel`.\n" +
	"\n" +
	"    **Context**\n" +
	"\n" +
	"    ``RequestContext``\n" +
	"\n" +
	"    ``mymodel``\n" +
	"        An instance of :model:`myapp.MyModel`.\n" +
	"\n" +
	"    **Template:**\n" +
	"\n" +
	"    :template:`myapp/my_template.html` (DESCRIPTION)\n" +
	"\n" +
	"    some_metadata: some data\n" +
	"    "

// docroot is the URL of the documentation root in Django's
// admin_docs.urls, the link base of the reST roles.
const docroot = "/admindocs/"

// Ported from Django: tests/admin_docs/test_utils.py::TestUtils.test_parse_docstring
func TestParseDocstring(t *testing.T) {
	title, description, metadata := admindocs.ParseDocstring(utilsDocstring)
	docstringTitle := "This __doc__ output is required for testing. I copied this example from\n" +
		"`admindocs` documentation. (TITLE)"
	docstringDescription := "Display an individual :model:`myapp.MyModel`.\n\n" +
		"**Context**\n\n``RequestContext``\n\n``mymodel``\n" +
		"    An instance of :model:`myapp.MyModel`.\n\n" +
		"**Template:**\n\n:template:`myapp/my_template.html` " +
		"(DESCRIPTION)"
	if title != docstringTitle {
		t.Errorf("title = %q, want %q", title, docstringTitle)
	}
	if description != docstringDescription {
		t.Errorf("description = %q, want %q", description, docstringDescription)
	}
	if want := map[string]string{"some_metadata": "some data"}; !maps.Equal(metadata, want) {
		t.Errorf("metadata = %v, want %v", metadata, want)
	}
}

// Ported from Django: tests/admin_docs/test_utils.py::TestUtils.test_title_output
func TestTitleOutput(t *testing.T) {
	title, _, _ := admindocs.ParseDocstring(utilsDocstring)
	titleOutput := admindocs.ParseRST(title, "model", "model:admindocs", docroot)
	if !strings.Contains(titleOutput, "TITLE") {
		t.Errorf("ParseRST(title) = %q, want it to contain TITLE", titleOutput)
	}
	titleRendered := "<p>This __doc__ output is required for testing. I copied this " +
		"example from\n<a class=\"reference external\" " +
		"href=\"/admindocs/models/admindocs/\">admindocs</a> documentation. " +
		"(TITLE)</p>\n"
	djangotest.AssertHTMLEqual(t, titleOutput, titleRendered)
}

// Ported from Django: tests/admin_docs/test_utils.py::TestUtils.test_description_output
func TestDescriptionOutput(t *testing.T) {
	_, description, _ := admindocs.ParseDocstring(utilsDocstring)
	descriptionOutput := admindocs.ParseRST(description, "model", "model:admindocs", docroot)
	descriptionRendered := `<p>Display an individual <a class="reference external" ` +
		`href="/admindocs/models/myapp.mymodel/">myapp.MyModel</a>.</p>` + "\n" +
		`<p><strong>Context</strong></p>` + "\n" + `<p><tt class="docutils literal">` +
		`RequestContext</tt></p>` + "\n" + `<dl class="docutils">` + "\n" + `<dt><tt class="` +
		`docutils literal">mymodel</tt></dt>` + "\n" + `<dd>An instance of <a class="` +
		`reference external" href="/admindocs/models/myapp.mymodel/">` +
		`myapp.MyModel</a>.</dd>` + "\n" + `</dl>` + "\n" + `<p><strong>Template:</strong></p>` +
		"\n" + `<p><a class="reference external" href="/admindocs/templates/` +
		`myapp/my_template.html/">myapp/my_template.html</a> (DESCRIPTION)` +
		"</p>\n"
	djangotest.AssertHTMLEqual(t, descriptionOutput, descriptionRendered)
}

// Ported from Django: tests/admin_docs/test_utils.py::TestUtils.test_initial_header_level
func TestInitialHeaderLevel(t *testing.T) {
	header := "should be h3...\n\nHeader\n------\n"
	output := admindocs.ParseRST(header, "header", "", docroot)
	if !strings.Contains(output, "<h3>Header</h3>") {
		t.Errorf("ParseRST(header) = %q, want it to contain <h3>Header</h3>", output)
	}
}

// Ported from Django: tests/admin_docs/test_utils.py::TestUtils.test_parse_rst
func TestParseRST(t *testing.T) {
	markup := func(href string) string {
		return `<p><a class="reference external" href="/admindocs/` + href + `">title</a></p>` + "\n"
	}
	tests := []struct{ context, href string }{
		{"model", "models/title/"},
		{"view", "views/title/"},
		{"template", "templates/title/"},
		{"filter", "filters/#title"},
		{"tag", "tags/#title"},
	}
	for _, tt := range tests {
		if got, want := admindocs.ParseRST("`title`", tt.context, "", docroot), markup(tt.href); got != want {
			t.Errorf("ParseRST(`title`, %q) = %q, want %q", tt.context, got, want)
		}
	}
}

// Ported from Django: tests/admin_docs/test_utils.py::TestUtils.test_parse_rst_with_docstring_no_leading_line_feed
// Go: the reST subset writes nothing to stderr, so there is no stderr to
// check.
func TestParseRSTWithDocstringNoLeadingLineFeed(t *testing.T) {
	title, body, _ := admindocs.ParseDocstring("firstline\n\n    second line")
	if got, want := admindocs.ParseRST(title, "", "", docroot), "<p>firstline</p>\n"; got != want {
		t.Errorf("ParseRST(title) = %q, want %q", got, want)
	}
	if got, want := admindocs.ParseRST(body, "", "", docroot), "<p>second line</p>\n"; got != want {
		t.Errorf("ParseRST(body) = %q, want %q", got, want)
	}
}

// Ported from Django: tests/admin_docs/test_utils.py::TestUtils.test_parse_rst_view_case_sensitive
func TestParseRSTViewCaseSensitive(t *testing.T) {
	source := ":view:`myapp.views.Index`"
	rendered := `<p><a class="reference external" ` +
		`href="/admindocs/views/myapp.views.Index/">myapp.views.Index</a></p>`
	djangotest.AssertHTMLEqual(t, admindocs.ParseRST(source, "view", "", docroot), rendered)
}

// Ported from Django: tests/admin_docs/test_utils.py::TestUtils.test_parse_rst_template_case_sensitive
func TestParseRSTTemplateCaseSensitive(t *testing.T) {
	source := ":template:`Index.html`"
	rendered := `<p><a class="reference external" href="/admindocs/templates/Index.html/">` +
		"Index.html</a></p>"
	djangotest.AssertHTMLEqual(t, admindocs.ParseRST(source, "template", "", docroot), rendered)
}

// No Go counterpart: tests/admin_docs/test_utils.py::TestUtils.test_publish_parts: the test checks that Django leaves the global default role of docutils alone; ParseRST keeps its default role per call and there is no docutils.

// No Django test exists: Trim strips the indentation of a doc string as
// Python's inspect.cleandoc does, and StripPTags drops paragraph tags.
func TestTrimAndStripPTags(t *testing.T) {
	if got, want := admindocs.Trim("\n    first\n      second\n    third\n    "), "first\n  second\nthird"; got != want {
		t.Errorf("Trim = %q, want %q", got, want)
	}
	if got, want := admindocs.StripPTags("<p>Summary with <a>link</a></p>\n"), "Summary with <a>link</a>\n"; got != want {
		t.Errorf("StripPTags = %q, want %q", got, want)
	}
}
