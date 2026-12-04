package djangotest_test

import (
	"context"
	"errors"
	"io"
	"log"
	"log/slog"
	"net/http"
	"net/url"
	"reflect"
	"slices"
	"strings"
	"sync"
	"testing"
	"testing/fstest"

	"github.com/oliverhaas/djangogo/djangotest"
	"github.com/oliverhaas/djangogo/forms"
	"github.com/oliverhaas/djangogo/orm"
	"github.com/oliverhaas/djangogo/templates"
)

// The tests in this file are ports of the tests of Django's
// tests/test_utils/tests.py for the assertions that take a block of code
// (assertTemplateUsed as a context manager, assertRaisesMessage,
// assertWarnsMessage, captureOnCommitCallbacks) and for assertFieldOutput
// and assertFormSetError.

// templateUsedEngine is an engine over Django's
// tests/test_utils/templates/template_used.
func templateUsedEngine(t *testing.T) *templates.Engine {
	t.Helper()
	eng, err := templates.NewEngineFS(fstest.MapFS{
		"template_used/base.html":        {Data: []byte("")},
		"template_used/alternative.html": {Data: []byte("")},
		"template_used/include.html":     {Data: []byte(`{% include "template_used/base.html" %}` + "\n")},
		"template_used/extends.html":     {Data: []byte(`{% extends "template_used/base.html" %}` + "\n")},
		"template_used/partials.html":    {Data: []byte("{% partialdef hello %}\n<p>Hello</p>\n{% endpartialdef %}\n")},
	})
	if err != nil {
		t.Fatalf("NewEngineFS: %v", err)
	}
	return eng
}

// renderer returns Django's render_to_string on eng.
func renderer(t *testing.T, eng *templates.Engine) func(name string) {
	return func(name string) {
		t.Helper()
		if _, err := eng.Render(name, nil); err != nil {
			t.Fatalf("render %s: %v", name, err)
		}
	}
}

// Ported from Django: tests/test_utils/tests.py::AssertTemplateUsedContextManagerTests.test_usage
func TestAssertTemplateUsedInUsage(t *testing.T) {
	eng := templateUsedEngine(t)
	render := renderer(t, eng)

	djangotest.AssertTemplateUsedIn(t, eng, "template_used/base.html", func() {
		render("template_used/base.html")
	})
	djangotest.AssertTemplateUsedIn(t, eng, "template_used/base.html", func() {
		render("template_used/include.html")
	})
	djangotest.AssertTemplateUsedIn(t, eng, "template_used/base.html", func() {
		render("template_used/extends.html")
	})
	djangotest.AssertTemplateUsedIn(t, eng, "template_used/base.html", func() {
		render("template_used/base.html")
		render("template_used/base.html")
	})
}

// Ported from Django: tests/test_utils/tests.py::AssertTemplateUsedContextManagerTests.test_nested_usage
func TestAssertTemplateUsedInNestedUsage(t *testing.T) {
	eng := templateUsedEngine(t)
	render := renderer(t, eng)

	djangotest.AssertTemplateUsedIn(t, eng, "template_used/base.html", func() {
		djangotest.AssertTemplateUsedIn(t, eng, "template_used/include.html", func() {
			render("template_used/include.html")
		})
	})
	djangotest.AssertTemplateUsedIn(t, eng, "template_used/extends.html", func() {
		djangotest.AssertTemplateUsedIn(t, eng, "template_used/base.html", func() {
			render("template_used/extends.html")
		})
	})
	djangotest.AssertTemplateUsedIn(t, eng, "template_used/base.html", func() {
		djangotest.AssertTemplateUsedIn(t, eng, "template_used/alternative.html", func() {
			render("template_used/alternative.html")
		})
		render("template_used/base.html")
	})
	djangotest.AssertTemplateUsedIn(t, eng, "template_used/base.html", func() {
		render("template_used/extends.html")
		djangotest.AssertTemplateNotUsedIn(t, eng, "template_used/base.html", func() {
			render("template_used/alternative.html")
		})
		render("template_used/base.html")
	})
}

// Ported from Django: tests/test_utils/tests.py::AssertTemplateUsedContextManagerTests.test_not_used
func TestAssertTemplateNotUsedInNotUsed(t *testing.T) {
	eng := templateUsedEngine(t)
	djangotest.AssertTemplateNotUsedIn(t, eng, "template_used/base.html", func() {})
	djangotest.AssertTemplateNotUsedIn(t, eng, "template_used/alternative.html", func() {})
}

// TestAssertTemplateUsedInNoTemplateUsed checks the message when nothing is
// rendered. The view of Django's test renders a template given as a string,
// which has no name, as RenderString does here.
//
// Ported from Django: tests/test_utils/tests.py::AssertTemplateUsedContextManagerTests.test_error_message_no_template_used
func TestAssertTemplateUsedInNoTemplateUsed(t *testing.T) {
	eng := templateUsedEngine(t)
	noTemplateUsed := http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		out, err := eng.RenderString("This is a string-based template", nil)
		if err != nil {
			http.Error(w, err.Error(), http.StatusInternalServerError)
			return
		}
		_, _ = io.WriteString(w, out)
	})
	c := djangotest.NewClient(t, noTemplateUsed)
	msg := "No templates used to render the response"

	mustFail(t, msg, func(ft djangotest.TB) {
		djangotest.AssertTemplateUsedIn(ft, eng, "template_used/base.html", func() {})
	})
	mustFail(t, msg, func(ft djangotest.TB) {
		djangotest.AssertTemplateUsed(ft, c.Get("/test_utils/no_template_used/"), "template_used/base.html")
	})
	mustFail(t, msg, func(ft djangotest.TB) {
		djangotest.AssertTemplateUsedIn(ft, eng, "template_used/base.html", func() {
			c.Get("/test_utils/no_template_used/")
		})
	})
	mustFail(t, msg, func(ft djangotest.TB) {
		djangotest.AssertTemplateUsedIn(ft, eng, "template_used/base.html", func() {
			if _, err := eng.RenderString("template_used/alternative.html", nil); err != nil {
				t.Fatal(err)
			}
		})
	})
}

// Ported from Django: tests/test_utils/tests.py::AssertTemplateUsedContextManagerTests.test_error_message_unexpected_template_used
func TestAssertTemplateUsedInUnexpectedTemplateUsed(t *testing.T) {
	eng := templateUsedEngine(t)
	render := renderer(t, eng)
	msg := "Template 'template_used/base.html' was not a template used to render " +
		"the response. Actual template(s) used: template_used/alternative.html"
	mustFail(t, msg, func(ft djangotest.TB) {
		djangotest.AssertTemplateUsedIn(ft, eng, "template_used/base.html", func() {
			render("template_used/alternative.html")
		})
	})
}

// Ported from Django: tests/test_utils/tests.py::AssertTemplateUsedContextManagerTests.test_msg_prefix
func TestAssertTemplateUsedInMsgPrefix(t *testing.T) {
	eng := templateUsedEngine(t)
	render := renderer(t, eng)
	prefix := djangotest.MsgPrefix("Prefix")

	mustFail(t, "Prefix: No templates used to render the response", func(ft djangotest.TB) {
		djangotest.AssertTemplateUsedIn(ft, eng, "template_used/base.html", func() {}, prefix)
	})
	msg := "Prefix: Template 'template_used/base.html' was not a " +
		"template used to render the response. Actual template(s) used: " +
		"template_used/alternative.html"
	mustFail(t, msg, func(ft djangotest.TB) {
		djangotest.AssertTemplateUsedIn(ft, eng, "template_used/base.html", func() {
			render("template_used/alternative.html")
		}, prefix)
	})
}

// Ported from Django: tests/test_utils/tests.py::AssertTemplateUsedContextManagerTests.test_count
func TestAssertTemplateUsedInCount(t *testing.T) {
	eng := templateUsedEngine(t)
	render := renderer(t, eng)

	djangotest.AssertTemplateUsedIn(t, eng, "template_used/base.html", func() {
		render("template_used/base.html")
		render("template_used/base.html")
	}, djangotest.Count(2))

	msg := "Template 'template_used/base.html' was expected to be rendered " +
		"3 time(s) but was actually rendered 2 time(s)."
	mustFail(t, msg, func(ft djangotest.TB) {
		djangotest.AssertTemplateUsedIn(ft, eng, "template_used/base.html", func() {
			render("template_used/base.html")
			render("template_used/base.html")
		}, djangotest.Count(3))
	})
}

// TestAssertTemplateUsedInFailure checks the failures of odd arguments.
//
// Go: Django's TypeError for a call without a template name has no
// counterpart, as the name is a required argument. The empty name is a name
// like any other here, so a render of base.html lists the templates used.
//
// Ported from Django: tests/test_utils/tests.py::AssertTemplateUsedContextManagerTests.test_failure
func TestAssertTemplateUsedInFailure(t *testing.T) {
	eng := templateUsedEngine(t)
	render := renderer(t, eng)

	mustFail(t, "No templates used to render the response", func(ft djangotest.TB) {
		djangotest.AssertTemplateUsedIn(ft, eng, "", func() {})
	})
	mustFail(t, "Template '' was not a template used to render the response. "+
		"Actual template(s) used: template_used/base.html", func(ft djangotest.TB) {
		djangotest.AssertTemplateUsedIn(ft, eng, "", func() { render("template_used/base.html") })
	})
	msg := "Template 'template_used/base.html' was not a template used to " +
		"render the response. Actual template(s) used: " +
		"template_used/alternative.html"
	mustFail(t, msg, func(ft djangotest.TB) {
		djangotest.AssertTemplateUsedIn(ft, eng, "template_used/base.html", func() {
			render("template_used/alternative.html")
		})
	})
}

// TestAssertTemplateUsedOnHandBuiltResponse checks that the response
// assertions refuse a response that no Client fetched, as it has no record of
// the templates.
//
// Go: Django's HttpResponse is a Response built by hand.
//
// Ported from Django: tests/test_utils/tests.py::AssertTemplateUsedContextManagerTests.test_assert_used_on_http_response
func TestAssertTemplateUsedOnHandBuiltResponse(t *testing.T) {
	resp := &djangotest.Response{StatusCode: http.StatusOK}
	msg := "%s() is only usable on responses fetched using the djangotest Client."
	mustFail(t, strings.Replace(msg, "%s", "AssertTemplateUsed", 1), func(ft djangotest.TB) {
		djangotest.AssertTemplateUsed(ft, resp, "template.html")
	})
	mustFail(t, strings.Replace(msg, "%s", "AssertTemplateNotUsed", 1), func(ft djangotest.TB) {
		djangotest.AssertTemplateNotUsed(ft, resp, "template.html")
	})
}

// Ported from Django: tests/test_utils/tests.py::AssertTemplateUsedPartialTests.test_template_used_pass
func TestAssertTemplateUsedInPartialPass(t *testing.T) {
	eng := templateUsedEngine(t)
	render := renderer(t, eng)
	djangotest.AssertTemplateUsedIn(t, eng, "template_used/partials.html#hello", func() {
		render("template_used/partials.html#hello")
	})
}

// Ported from Django: tests/test_utils/tests.py::AssertTemplateUsedPartialTests.test_template_not_used_pass
func TestAssertTemplateNotUsedInPartialPass(t *testing.T) {
	eng := templateUsedEngine(t)
	render := renderer(t, eng)
	djangotest.AssertTemplateNotUsedIn(t, eng, "hello", func() {
		render("template_used/partials.html#hello")
	})
}

// Ported from Django: tests/test_utils/tests.py::AssertTemplateUsedPartialTests.test_template_used_fail
func TestAssertTemplateUsedInPartialFail(t *testing.T) {
	eng := templateUsedEngine(t)
	render := renderer(t, eng)
	mustFail(t, "Template 'hello' was not a template used to render the response.", func(ft djangotest.TB) {
		djangotest.AssertTemplateUsedIn(ft, eng, "hello", func() { render("template_used/base.html") })
	})
}

// Ported from Django: tests/test_utils/tests.py::AssertTemplateUsedPartialTests.test_template_not_used_fail
func TestAssertTemplateNotUsedInPartialFail(t *testing.T) {
	eng := templateUsedEngine(t)
	render := renderer(t, eng)
	msg := "Template 'template_used/partials.html#hello' was used " +
		"unexpectedly in rendering the response"
	mustFail(t, msg, func(ft djangotest.TB) {
		djangotest.AssertTemplateNotUsedIn(ft, eng, "template_used/partials.html#hello", func() {
			render("template_used/partials.html#hello")
		})
	})
}

// Ported from Django: tests/test_utils/tests.py::AssertTemplateUsedPartialTests.test_template_not_used_pass_non_partial
func TestAssertTemplateNotUsedInNonPartialPass(t *testing.T) {
	eng := templateUsedEngine(t)
	render := renderer(t, eng)
	djangotest.AssertTemplateNotUsedIn(t, eng, "template_used/base.html#template_used/base.html", func() {
		render("template_used/base.html")
	})
}

// Ported from Django: tests/test_utils/tests.py::AssertTemplateUsedPartialTests.test_template_used_fail_non_partial
func TestAssertTemplateUsedInNonPartialFail(t *testing.T) {
	eng := templateUsedEngine(t)
	render := renderer(t, eng)
	msg := "Template 'template_used/base.html#template_used/base.html' was not a " +
		"template used to render the response."
	mustFail(t, msg, func(ft djangotest.TB) {
		djangotest.AssertTemplateUsedIn(ft, eng, "template_used/base.html#template_used/base.html", func() {
			render("template_used/base.html")
		})
	})
}

// TestAssertErrorContainsMessage checks the failure message.
//
// Go: Django's assertRaisesMessage checks a raised exception, in a context
// manager or around a callable; AssertErrorContains checks a returned error,
// so both forms are the same call.
//
// Ported from Django: tests/test_utils/tests.py::AssertRaisesMsgTest.test_assert_raises_message
func TestAssertErrorContainsMessage(t *testing.T) {
	msg := "'Expected message' not found in 'Unexpected message'"
	mustFail(t, msg, func(ft djangotest.TB) {
		djangotest.AssertErrorContains(ft, errors.New("Unexpected message"), "Expected message") //nolint:revive,staticcheck // The text is Django's message.
	})
	fn := func() error { return errors.New("Unexpected message") } //nolint:revive,staticcheck // The text is Django's message.
	mustFail(t, msg, func(ft djangotest.TB) {
		djangotest.AssertErrorContains(ft, fn(), "Expected message")
	})
}

// TestAssertErrorContainsSpecialChars checks that the message is not read as
// a pattern.
//
// Ported from Django: tests/test_utils/tests.py::AssertRaisesMsgTest.test_special_re_chars
func TestAssertErrorContainsSpecialChars(t *testing.T) {
	djangotest.AssertErrorContains(t, errors.New("[.*x+]y?"), "[.*x+]y?")
}

// Go: a Python warning is a slog record at level Warn.
//
// Ported from Django: tests/test_utils/tests.py::AssertWarnsMessageTests.test_context_manager
func TestAssertWarnsMessageContextManager(t *testing.T) {
	djangotest.AssertWarnsMessage(t, "Expected message", func() {
		slog.Warn("Expected message")
	})
}

// Ported from Django: tests/test_utils/tests.py::AssertWarnsMessageTests.test_context_manager_failure
func TestAssertWarnsMessageContextManagerFailure(t *testing.T) {
	msg := "Expected message' not found in 'Unexpected message'"
	mustFail(t, msg, func(ft djangotest.TB) {
		djangotest.AssertWarnsMessage(ft, "Expected message", func() {
			slog.Warn("Unexpected message")
		})
	})
}

// Go: the context manager and the callable form are the same call.
//
// Ported from Django: tests/test_utils/tests.py::AssertWarnsMessageTests.test_callable
func TestAssertWarnsMessageCallable(t *testing.T) {
	fn := func() { slog.Warn("Expected message") }
	djangotest.AssertWarnsMessage(t, "Expected message", fn)
}

// Ported from Django: tests/test_utils/tests.py::AssertWarnsMessageTests.test_special_re_chars
func TestAssertWarnsMessageSpecialChars(t *testing.T) {
	fn := func() { slog.Warn("[.*x+]y?") }
	djangotest.AssertWarnsMessage(t, "[.*x+]y?", fn)
}

// No Django test exists: a block that logs no warning fails, as
// assertWarns does.
func TestAssertWarnsMessageNoWarning(t *testing.T) {
	mustFail(t, "no warning logged, want one containing 'Expected message'", func(ft djangotest.TB) {
		djangotest.AssertWarnsMessage(ft, "Expected message", func() {
			slog.Info("Expected message")
		})
	})
}

// Ported from Django: tests/test_utils/tests.py::AssertFieldOutputTests.test_assert_field_output
func TestAssertFieldOutput(t *testing.T) {
	errorInvalid := []string{"Enter a valid email address."}
	valid := map[string]any{"a@a.com": "a@a.com"}
	djangotest.AssertFieldOutput(t, forms.NewEmailField, valid, map[string][]string{"aaa": errorInvalid}, "")

	mustFail(t, "", func(ft djangotest.TB) {
		djangotest.AssertFieldOutput(ft, forms.NewEmailField, valid,
			map[string][]string{"aaa": append(slices.Clone(errorInvalid), "Another error")}, "")
	})
	mustFail(t, "", func(ft djangotest.TB) {
		djangotest.AssertFieldOutput(ft, forms.NewEmailField, map[string]any{"a@a.com": "Wrong output"},
			map[string][]string{"aaa": errorInvalid}, "")
	})
	mustFail(t, "", func(ft djangotest.TB) {
		djangotest.AssertFieldOutput(ft, forms.NewEmailField, valid,
			map[string][]string{"aaa": {"Come on, gimme some well formatted data, dude."}}, "")
	})
}

// TestAssertFieldOutputCustomRequiredMessage checks that the required
// message comes from the field.
//
// Go: Django's subclass with its own default_error_messages is a constructor
// that passes ErrorMessages.
//
// Ported from Django: tests/test_utils/tests.py::AssertFieldOutputTests.test_custom_required_message
func TestAssertFieldOutputCustomRequiredMessage(t *testing.T) {
	newMyCustomField := func(opts ...forms.FieldOption) *forms.IntegerField {
		custom := forms.ErrorMessages(map[string]string{"required": "This is really required."})
		return forms.NewIntegerField(append([]forms.FieldOption{custom}, opts...)...)
	}
	djangotest.AssertFieldOutput(t, newMyCustomField, map[string]any{}, map[string][]string{}, nil)
}

// testFormSet is Django's TestFormset: a formset of the TestForm of
// assertFormErrorForm, unbound.
func testFormSet() *forms.FormSet {
	return forms.NewFormSet(assertFormErrorForm)
}

// cleanedFormSet is TestFormset._get_cleaned_formset: the formset with one
// form bound to value, validated.
func cleanedFormSet(value string) *forms.FormSet {
	fs := testFormSet().Bind(url.Values{
		"form-TOTAL_FORMS":   {"1"},
		"form-INITIAL_FORMS": {"0"},
		"form-0-field":       {value},
	})
	fs.Errors()
	return fs
}

// nonFormInvalidFormSet is TestFormset.invalid(nonform=True): a formset
// without its management form, whose error says "error".
func nonFormInvalidFormSet() *forms.FormSet {
	fs := testFormSet()
	fs.ErrorMessages = map[string]string{"missing_management_form": "error"}
	fs = fs.Bind(url.Values{})
	fs.Errors()
	return fs
}

// Go: a single message is a list of one, so this test and the next check the
// same thing.
//
// Ported from Django: tests/test_utils/tests.py::AssertFormSetErrorTests.test_single_error
func TestAssertFormSetErrorSingleError(t *testing.T) {
	djangotest.AssertFormSetError(t, cleanedFormSet("invalid"), 0, "field", []string{"invalid value"})
}

// Ported from Django: tests/test_utils/tests.py::AssertFormSetErrorTests.test_error_list
func TestAssertFormSetErrorErrorList(t *testing.T) {
	djangotest.AssertFormSetError(t, cleanedFormSet("invalid"), 0, "field", []string{"invalid value"})
}

// Ported from Django: tests/test_utils/tests.py::AssertFormSetErrorTests.test_empty_errors_valid_formset
func TestAssertFormSetErrorEmptyErrorsValidFormSet(t *testing.T) {
	djangotest.AssertFormSetError(t, cleanedFormSet("valid"), 0, "field", nil)
}

// Ported from Django: tests/test_utils/tests.py::AssertFormSetErrorTests.test_multiple_forms
func TestAssertFormSetErrorMultipleForms(t *testing.T) {
	fs := testFormSet().Bind(url.Values{
		"form-TOTAL_FORMS":   {"2"},
		"form-INITIAL_FORMS": {"0"},
		"form-0-field":       {"valid"},
		"form-1-field":       {"invalid"},
	})
	fs.Errors()
	djangotest.AssertFormSetError(t, fs, 0, "field", nil)
	djangotest.AssertFormSetError(t, fs, 1, "field", []string{"invalid value"})
}

// The tests of the failures below describe the formset as forms.FormSet.Repr
// does, with "FormSet" where Django shows the class name, "TestFormset".

// Ported from Django: tests/test_utils/tests.py::AssertFormSetErrorTests.test_field_not_in_form
func TestAssertFormSetErrorFieldNotInForm(t *testing.T) {
	msg := "The form 0 of formset <FormSet: bound=True valid=False total_forms=1> " +
		"does not contain the field 'other_field'."
	mustFailPrefixed(t, msg, func(ft djangotest.TB, opts ...djangotest.AssertOption) {
		djangotest.AssertFormSetError(ft, cleanedFormSet("invalid"), 0, "other_field", []string{"invalid value"}, opts...)
	})
}

// Ported from Django: tests/test_utils/tests.py::AssertFormSetErrorTests.test_field_with_no_errors
func TestAssertFormSetErrorFieldWithNoErrors(t *testing.T) {
	msg := "The errors of field 'field' on form 0 of formset <FormSet: bound=True " +
		"valid=True total_forms=1> don't match."
	mustFailPrefixed(t, msg, func(ft djangotest.TB, opts ...djangotest.AssertOption) {
		djangotest.AssertFormSetError(ft, cleanedFormSet("valid"), 0, "field", []string{"invalid value"}, opts...)
	})
	mustFail(t, "[] != ['invalid value']", func(ft djangotest.TB) {
		djangotest.AssertFormSetError(ft, cleanedFormSet("valid"), 0, "field", []string{"invalid value"})
	})
}

// Ported from Django: tests/test_utils/tests.py::AssertFormSetErrorTests.test_field_with_different_error
func TestAssertFormSetErrorFieldWithDifferentError(t *testing.T) {
	msg := "The errors of field 'field' on form 0 of formset <FormSet: bound=True " +
		"valid=False total_forms=1> don't match."
	mustFailPrefixed(t, msg, func(ft djangotest.TB, opts ...djangotest.AssertOption) {
		djangotest.AssertFormSetError(ft, cleanedFormSet("invalid"), 0, "field", []string{"other error"}, opts...)
	})
	mustFail(t, "['invalid value'] != ['other error']", func(ft djangotest.TB) {
		djangotest.AssertFormSetError(ft, cleanedFormSet("invalid"), 0, "field", []string{"other error"})
	})
}

// Ported from Django: tests/test_utils/tests.py::AssertFormSetErrorTests.test_unbound_formset
func TestAssertFormSetErrorUnboundFormSet(t *testing.T) {
	msg := "The formset <FormSet: bound=False valid=Unknown total_forms=1> is not " +
		"bound, it will never have any errors."
	mustFail(t, msg, func(ft djangotest.TB) {
		djangotest.AssertFormSetError(ft, testFormSet(), 0, "field", nil)
	})
}

// Ported from Django: tests/test_utils/tests.py::AssertFormSetErrorTests.test_empty_errors_invalid_formset
func TestAssertFormSetErrorEmptyErrorsInvalidFormSet(t *testing.T) {
	msg := "The errors of field 'field' on form 0 of formset <FormSet: bound=True " +
		"valid=False total_forms=1> don't match."
	mustFail(t, msg, func(ft djangotest.TB) {
		djangotest.AssertFormSetError(ft, cleanedFormSet("invalid"), 0, "field", nil)
	})
	mustFail(t, "['invalid value'] != []", func(ft djangotest.TB) {
		djangotest.AssertFormSetError(ft, cleanedFormSet("invalid"), 0, "field", nil)
	})
}

// Go: the empty field name stands for Django's field=None.
//
// Ported from Django: tests/test_utils/tests.py::AssertFormSetErrorTests.test_non_field_errors
func TestAssertFormSetErrorNonFieldErrors(t *testing.T) {
	djangotest.AssertFormSetError(t, cleanedFormSet("invalid_non_field"), 0, "", []string{"non-field error"})
}

// Ported from Django: tests/test_utils/tests.py::AssertFormSetErrorTests.test_different_non_field_errors
func TestAssertFormSetErrorDifferentNonFieldErrors(t *testing.T) {
	msg := "The non-field errors of form 0 of formset <FormSet: bound=True " +
		"valid=False total_forms=1> don't match."
	mustFailPrefixed(t, msg, func(ft djangotest.TB, opts ...djangotest.AssertOption) {
		djangotest.AssertFormSetError(ft, cleanedFormSet("invalid_non_field"), 0, "", []string{"other non-field error"}, opts...)
	})
	mustFail(t, "['non-field error'] != ['other non-field error']", func(ft djangotest.TB) {
		djangotest.AssertFormSetError(ft, cleanedFormSet("invalid_non_field"), 0, "", []string{"other non-field error"})
	})
}

// Ported from Django: tests/test_utils/tests.py::AssertFormSetErrorTests.test_no_non_field_errors
func TestAssertFormSetErrorNoNonFieldErrors(t *testing.T) {
	msg := "The non-field errors of form 0 of formset <FormSet: bound=True " +
		"valid=False total_forms=1> don't match."
	mustFailPrefixed(t, msg, func(ft djangotest.TB, opts ...djangotest.AssertOption) {
		djangotest.AssertFormSetError(ft, cleanedFormSet("invalid"), 0, "", []string{"non-field error"}, opts...)
	})
	mustFail(t, "[] != ['non-field error']", func(ft djangotest.TB) {
		djangotest.AssertFormSetError(ft, cleanedFormSet("invalid"), 0, "", []string{"non-field error"})
	})
}

// Go: the form index -1 stands for Django's form_index=None.
//
// Ported from Django: tests/test_utils/tests.py::AssertFormSetErrorTests.test_non_form_errors
func TestAssertFormSetErrorNonFormErrors(t *testing.T) {
	djangotest.AssertFormSetError(t, nonFormInvalidFormSet(), -1, "", []string{"error"})
}

// Ported from Django: tests/test_utils/tests.py::AssertFormSetErrorTests.test_different_non_form_errors
func TestAssertFormSetErrorDifferentNonFormErrors(t *testing.T) {
	msg := "The non-form errors of formset <FormSet: bound=True valid=False " +
		"total_forms=0> don't match."
	mustFailPrefixed(t, msg, func(ft djangotest.TB, opts ...djangotest.AssertOption) {
		djangotest.AssertFormSetError(ft, nonFormInvalidFormSet(), -1, "", []string{"other error"}, opts...)
	})
	mustFail(t, "['error'] != ['other error']", func(ft djangotest.TB) {
		djangotest.AssertFormSetError(ft, nonFormInvalidFormSet(), -1, "", []string{"other error"})
	})
}

// Ported from Django: tests/test_utils/tests.py::AssertFormSetErrorTests.test_no_non_form_errors
func TestAssertFormSetErrorNoNonFormErrors(t *testing.T) {
	msg := "The non-form errors of formset <FormSet: bound=True valid=False " +
		"total_forms=1> don't match."
	mustFailPrefixed(t, msg, func(ft djangotest.TB, opts ...djangotest.AssertOption) {
		djangotest.AssertFormSetError(ft, cleanedFormSet("invalid"), -1, "", []string{"error"}, opts...)
	})
	mustFail(t, "[] != ['error']", func(ft djangotest.TB) {
		djangotest.AssertFormSetError(ft, cleanedFormSet("invalid"), -1, "", []string{"error"})
	})
}

// Go: Django raises a ValueError; the misuse stops the test.
//
// Ported from Django: tests/test_utils/tests.py::AssertFormSetErrorTests.test_non_form_errors_with_field
func TestAssertFormSetErrorNonFormErrorsWithField(t *testing.T) {
	mustFail(t, "You must use field=None with form_index=None.", func(ft djangotest.TB) {
		djangotest.AssertFormSetError(ft, nonFormInvalidFormSet(), -1, "field", []string{"error"})
	})
}

// Ported from Django: tests/test_utils/tests.py::AssertFormSetErrorTests.test_form_index_too_big
func TestAssertFormSetErrorFormIndexTooBig(t *testing.T) {
	msg := "The formset <FormSet: bound=True valid=False total_forms=1> only has " +
		"1 form."
	mustFail(t, msg, func(ft djangotest.TB) {
		djangotest.AssertFormSetError(ft, cleanedFormSet("invalid"), 2, "field", []string{"error"})
	})
}

// Ported from Django: tests/test_utils/tests.py::AssertFormSetErrorTests.test_form_index_too_big_plural
func TestAssertFormSetErrorFormIndexTooBigPlural(t *testing.T) {
	fs := testFormSet().Bind(url.Values{
		"form-TOTAL_FORMS":   {"2"},
		"form-INITIAL_FORMS": {"0"},
		"form-0-field":       {"valid"},
		"form-1-field":       {"valid"},
	})
	fs.Errors()
	msg := "The formset <FormSet: bound=True valid=True total_forms=2> only has 2 " +
		"forms."
	mustFail(t, msg, func(ft djangotest.TB) {
		djangotest.AssertFormSetError(ft, fs, 2, "field", []string{"error"})
	})
}

// errRollback makes Atomic roll back the transaction of an on-commit test,
// as Django's TestCase rolls back the transaction of each test.
var errRollback = errors.New("roll back")

// inRolledBackAtomic runs fn inside a transaction of db that rolls back.
func inRolledBackAtomic(t *testing.T, db *orm.DB, fn func(ctx context.Context)) {
	t.Helper()
	err := db.Atomic(context.Background(), func(ctx context.Context) error {
		fn(ctx)
		return errRollback
	})
	if !errors.Is(err, errRollback) {
		t.Fatalf("Atomic = %v, want the rollback error", err)
	}
}

// enqueueCallback is CaptureOnCommitCallbacksTests.enqueue_callback: it
// registers a callback on db that sets *called.
func enqueueCallback(ctx context.Context, t *testing.T, db *orm.DB, called *bool) {
	t.Helper()
	err := db.OnCommit(ctx, func(context.Context) error {
		*called = true
		return nil
	})
	if err != nil {
		t.Fatalf("OnCommit: %v", err)
	}
}

// otherDB returns a second database with the alias "other", Django's
// databases = {"default", "other"}.
func otherDB(t *testing.T) *orm.DB {
	t.Helper()
	return djangotest.NewDB(t, append([]any{djangotest.Alias("other")}, utilsModels...)...)
}

// funcPointers returns the code pointers of fns, which compare as Django
// compares the callbacks.
func funcPointers(fns ...func(context.Context) error) []uintptr {
	out := make([]uintptr, len(fns))
	for i, fn := range fns {
		out[i] = reflect.ValueOf(fn).Pointer()
	}
	return out
}

// Ported from Django: tests/test_utils/tests.py::CaptureOnCommitCallbacksTests.test_no_arguments
func TestCaptureOnCommitCallbacksNoArguments(t *testing.T) {
	db := djangotest.NewDB(t, utilsModels...)
	inRolledBackAtomic(t, db, func(ctx context.Context) {
		var called bool
		callbacks := djangotest.CaptureOnCommitCallbacks(ctx, t, db, func() {
			enqueueCallback(ctx, t, db, &called)
		})
		djangotest.AssertEqual(t, len(callbacks), 1)
		djangotest.AssertEqual(t, called, false)
		if err := callbacks[0](ctx); err != nil {
			t.Fatal(err)
		}
		djangotest.AssertEqual(t, called, true)
	})
}

// Go: Django's using="other" is the handle of the database with that alias.
//
// Ported from Django: tests/test_utils/tests.py::CaptureOnCommitCallbacksTests.test_using
func TestCaptureOnCommitCallbacksUsing(t *testing.T) {
	db, other := djangotest.NewDB(t, utilsModels...), otherDB(t)
	inRolledBackAtomic(t, db, func(context.Context) {
		inRolledBackAtomic(t, other, func(octx context.Context) {
			var called bool
			callbacks := djangotest.CaptureOnCommitCallbacks(octx, t, other, func() {
				enqueueCallback(octx, t, other, &called)
			})
			djangotest.AssertEqual(t, len(callbacks), 1)
			djangotest.AssertEqual(t, called, false)
			if err := callbacks[0](octx); err != nil {
				t.Fatal(err)
			}
			djangotest.AssertEqual(t, called, true)
		})
	})
}

// Ported from Django: tests/test_utils/tests.py::CaptureOnCommitCallbacksTests.test_different_using
func TestCaptureOnCommitCallbacksDifferentUsing(t *testing.T) {
	db, other := djangotest.NewDB(t, utilsModels...), otherDB(t)
	err := db.Atomic(context.Background(), func(ctx context.Context) error {
		return other.Atomic(ctx, func(ctx context.Context) error {
			var called bool
			callbacks := djangotest.CaptureOnCommitCallbacks(ctx, t, db, func() {
				enqueueCallback(ctx, t, other, &called)
			})
			djangotest.AssertEqual(t, len(callbacks), 0)
			return errRollback
		})
	})
	if !errors.Is(err, errRollback) {
		t.Fatalf("Atomic = %v, want the rollback error", err)
	}
}

// Ported from Django: tests/test_utils/tests.py::CaptureOnCommitCallbacksTests.test_execute
func TestCaptureOnCommitCallbacksExecute(t *testing.T) {
	db := djangotest.NewDB(t, utilsModels...)
	inRolledBackAtomic(t, db, func(ctx context.Context) {
		var called bool
		callbacks := djangotest.CaptureOnCommitCallbacks(ctx, t, db, func() {
			enqueueCallback(ctx, t, db, &called)
		}, djangotest.Execute())
		djangotest.AssertEqual(t, len(callbacks), 1)
		djangotest.AssertEqual(t, called, true)
	})
}

// Ported from Django: tests/test_utils/tests.py::CaptureOnCommitCallbacksTests.test_pre_callback
func TestCaptureOnCommitCallbacksPreCallback(t *testing.T) {
	db := djangotest.NewDB(t, utilsModels...)
	inRolledBackAtomic(t, db, func(ctx context.Context) {
		preHook := func(context.Context) error { return nil }
		if err := db.OnCommit(ctx, preHook); err != nil {
			t.Fatal(err)
		}
		var called bool
		callbacks := djangotest.CaptureOnCommitCallbacks(ctx, t, db, func() {
			enqueueCallback(ctx, t, db, &called)
		})
		djangotest.AssertEqual(t, len(callbacks), 1)
		djangotest.AssertNotEqual(t, funcPointers(callbacks...), funcPointers(preHook))
	})
}

// Ported from Django: tests/test_utils/tests.py::CaptureOnCommitCallbacksTests.test_with_rolled_back_savepoint
func TestCaptureOnCommitCallbacksWithRolledBackSavepoint(t *testing.T) {
	db := djangotest.NewDB(t, utilsModels...)
	errIntegrity := errors.New("integrity error")
	inRolledBackAtomic(t, db, func(ctx context.Context) {
		var called bool
		callbacks := djangotest.CaptureOnCommitCallbacks(ctx, t, db, func() {
			err := db.Atomic(ctx, func(ctx context.Context) error {
				enqueueCallback(ctx, t, db, &called)
				return errIntegrity
			})
			// The inner Atomic has been rolled back.
			if !errors.Is(err, errIntegrity) {
				t.Fatalf("Atomic = %v, want the integrity error", err)
			}
		})
		djangotest.AssertEqual(t, len(callbacks), 0)
	})
}

// Go: the callback that registers another one gets the context of the
// transaction, as Django's on_commit inside a callback reaches the same
// connection.
//
// Ported from Django: tests/test_utils/tests.py::CaptureOnCommitCallbacksTests.test_execute_recursive
func TestCaptureOnCommitCallbacksExecuteRecursive(t *testing.T) {
	db := djangotest.NewDB(t, utilsModels...)
	inRolledBackAtomic(t, db, func(ctx context.Context) {
		var called bool
		callbacks := djangotest.CaptureOnCommitCallbacks(ctx, t, db, func() {
			err := db.OnCommit(ctx, func(ctx context.Context) error {
				enqueueCallback(ctx, t, db, &called)
				return nil
			})
			if err != nil {
				t.Fatal(err)
			}
		}, djangotest.Execute())
		djangotest.AssertEqual(t, len(callbacks), 2)
		djangotest.AssertEqual(t, called, true)
	})
}

// TestCaptureOnCommitCallbacksExecuteTree checks that each node of this tree
// of callbacks runs once:
//
//	└─branch1
//	  ├─branch2
//	  │ ├─leaf1
//	  │ └─leaf2
//	  └─leaf3
//
// Ported from Django: tests/test_utils/tests.py::CaptureOnCommitCallbacksTests.test_execute_tree
func TestCaptureOnCommitCallbacksExecuteTree(t *testing.T) {
	db := djangotest.NewDB(t, utilsModels...)
	inRolledBackAtomic(t, db, func(ctx context.Context) {
		calls := map[string]int{}
		onCommit := func(ctx context.Context, fn func(context.Context) error) {
			if err := db.OnCommit(ctx, fn); err != nil {
				t.Fatal(err)
			}
		}
		leaf1 := func(context.Context) error { calls["leaf1"]++; return nil }
		leaf2 := func(context.Context) error { calls["leaf2"]++; return nil }
		leaf3 := func(context.Context) error { calls["leaf3"]++; return nil }
		branch2 := func(ctx context.Context) error {
			calls["branch2"]++
			onCommit(ctx, leaf1)
			onCommit(ctx, leaf2)
			return nil
		}
		branch1 := func(ctx context.Context) error {
			calls["branch1"]++
			onCommit(ctx, branch2)
			onCommit(ctx, leaf3)
			return nil
		}

		callbacks := djangotest.CaptureOnCommitCallbacks(ctx, t, db, func() {
			onCommit(ctx, branch1)
		}, djangotest.Execute())

		djangotest.AssertEqual(t, calls, map[string]int{"branch1": 1, "branch2": 1, "leaf1": 1, "leaf2": 1, "leaf3": 1})
		djangotest.AssertEqual(t, funcPointers(callbacks...), funcPointers(branch1, branch2, leaf3, leaf1, leaf2))
	})
}

// slogRecords collects the records logged through the default slog logger,
// the counterpart of assertLogs.
type slogRecords struct {
	mu      sync.Mutex
	records []slog.Record
}

// Enabled accepts every level.
func (l *slogRecords) Enabled(context.Context, slog.Level) bool { return true }

// Handle keeps the record.
func (l *slogRecords) Handle(_ context.Context, r slog.Record) error {
	l.mu.Lock()
	defer l.mu.Unlock()
	l.records = append(l.records, r.Clone())
	return nil
}

// WithAttrs returns the collector itself.
func (l *slogRecords) WithAttrs([]slog.Attr) slog.Handler { return l }

// WithGroup returns the collector itself.
func (l *slogRecords) WithGroup(string) slog.Handler { return l }

// captureSlog routes the default slog logger into the returned collector
// for the rest of the test.
func captureSlog(t *testing.T) *slogRecords {
	t.Helper()
	previous := slog.Default()
	// slog.SetDefault also points the log package at the collector, and
	// restoring the default logger does not point it back.
	logOutput, logFlags := log.Writer(), log.Flags()
	logs := &slogRecords{}
	slog.SetDefault(slog.New(logs))
	t.Cleanup(func() {
		slog.SetDefault(previous)
		log.SetOutput(logOutput)
		log.SetFlags(logFlags)
	})
	return logs
}

// TestCaptureOnCommitCallbacksExecuteRobust checks that the error of a
// robust callback is logged, with the callback and the error.
//
// Go: Django's logger django.test is the default slog logger, its
// __qualname__ the name the runtime gives the closure, and its exc_info the
// "error" attribute.
//
// Ported from Django: tests/test_utils/tests.py::CaptureOnCommitCallbacksTests.test_execute_robust
func TestCaptureOnCommitCallbacksExecuteRobust(t *testing.T) {
	db := djangotest.NewDB(t, utilsModels...)
	errMy := errors.New("robust callback")
	logs := captureSlog(t)
	inRolledBackAtomic(t, db, func(ctx context.Context) {
		var called bool
		hook := func(context.Context) error {
			called = true
			return errMy
		}
		callbacks := djangotest.CaptureOnCommitCallbacks(ctx, t, db, func() {
			if err := db.OnCommitRobust(ctx, hook); err != nil {
				t.Fatal(err)
			}
		}, djangotest.Execute())
		djangotest.AssertEqual(t, len(callbacks), 1)
		djangotest.AssertEqual(t, called, true)
	})

	logs.mu.Lock()
	defer logs.mu.Unlock()
	if len(logs.records) != 1 {
		t.Fatalf("logged %d records, want 1", len(logs.records))
	}
	r := logs.records[0]
	djangotest.AssertEqual(t, r.Level, slog.LevelError)
	if !strings.HasPrefix(r.Message, "Error calling ") ||
		!strings.Contains(r.Message, "TestCaptureOnCommitCallbacksExecuteRobust") ||
		!strings.HasSuffix(r.Message, " in OnCommit() (robust callback).") {
		t.Errorf("message = %q, want Django's message for the hook", r.Message)
	}
	var logged error
	r.Attrs(func(a slog.Attr) bool {
		if a.Key == "error" {
			logged, _ = a.Value.Any().(error)
		}
		return true
	})
	djangotest.AssertErrorIs(t, logged, errMy)
}

// No Django test exists: outside a transaction OnCommit runs a callback at
// once, so the helper stops the test instead of returning nothing.
func TestCaptureOnCommitCallbacksOutsideTransaction(t *testing.T) {
	db := djangotest.NewDB(t, utilsModels...)
	mustFail(t, "CaptureOnCommitCallbacks needs a context inside a transaction", func(ft djangotest.TB) {
		djangotest.CaptureOnCommitCallbacks(context.Background(), ft, db, func() {})
	})
}
