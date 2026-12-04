package csp_test

import (
	"io"
	"net/http"
	"slices"
	"strings"
	"testing"

	"github.com/oliverhaas/djangogo/csp"
	"github.com/oliverhaas/djangogo/djangotest"
)

// basicConfig and basicPolicy are the basic_config and basic_policy of
// Django's tests/utils_tests/test_csp.py.
var basicConfig = csp.Policy{"default-src": {csp.Self}}

const basicPolicy = "default-src 'self'"

// assertPolicyEqual is Django's assertPolicyEqual: it compares two policies
// with their directives in any order.
func assertPolicyEqual(t *testing.T, a, b string) {
	t.Helper()
	partsA, partsB := strings.Split(a, "; "), strings.Split(b, "; ")
	slices.Sort(partsA)
	slices.Sort(partsB)
	if !slices.Equal(partsA, partsB) {
		t.Errorf("Policies not equal: %q != %q", a, b)
	}
}

// Ported from Django: tests/utils_tests/test_csp.py::CSPConstantsTests.test_constants
func TestConstants(t *testing.T) {
	djangotest.AssertEqual(t, csp.None, "'none'")
	djangotest.AssertEqual(t, csp.ReportSample, "'report-sample'")
	djangotest.AssertEqual(t, csp.Self, "'self'")
	djangotest.AssertEqual(t, csp.StrictDynamic, "'strict-dynamic'")
	djangotest.AssertEqual(t, csp.UnsafeEval, "'unsafe-eval'")
	djangotest.AssertEqual(t, csp.UnsafeHashes, "'unsafe-hashes'")
	djangotest.AssertEqual(t, csp.UnsafeInline, "'unsafe-inline'")
	djangotest.AssertEqual(t, csp.WasmUnsafeEval, "'wasm-unsafe-eval'")
	djangotest.AssertEqual(t, csp.Nonce, "<CSP_NONCE_SENTINEL>")
}

// Ported from Django: tests/utils_tests/test_csp.py::CSPBuildPolicyTest.test_config_empty
func TestConfigEmpty(t *testing.T) {
	assertPolicyEqual(t, csp.BuildPolicy(csp.Policy{}, ""), "")
}

// Ported from Django: tests/utils_tests/test_csp.py::CSPBuildPolicyTest.test_config_basic
func TestConfigBasic(t *testing.T) {
	assertPolicyEqual(t, csp.BuildPolicy(basicConfig, ""), basicPolicy)
}

// Ported from Django: tests/utils_tests/test_csp.py::CSPBuildPolicyTest.test_config_multiple_directives
func TestConfigMultipleDirectives(t *testing.T) {
	policy := csp.Policy{
		"default-src": {csp.Self},
		"script-src":  {csp.None},
	}
	assertPolicyEqual(t, csp.BuildPolicy(policy, ""), "default-src 'self'; script-src 'none'")
}

// Go: the values of a directive are a slice, so Django's single string is a
// slice of one value.
//
// Ported from Django: tests/utils_tests/test_csp.py::CSPBuildPolicyTest.test_config_value_as_string
func TestConfigValueAsString(t *testing.T) {
	policy := csp.Policy{"default-src": {csp.Self}}
	assertPolicyEqual(t, csp.BuildPolicy(policy, ""), "default-src 'self'")
}

// Ported from Django: tests/utils_tests/test_csp.py::CSPBuildPolicyTest.test_config_value_as_tuple
func TestConfigValueAsTuple(t *testing.T) {
	policy := csp.Policy{"default-src": {csp.Self, "foo.com"}}
	assertPolicyEqual(t, csp.BuildPolicy(policy, ""), "default-src 'self' foo.com")
}

// Ported from Django: tests/utils_tests/test_csp.py::CSPBuildPolicyTest.test_config_value_as_set
func TestConfigValueAsSet(t *testing.T) {
	t.Skip("Go has no set type: the values are a slice, whose order the policy keeps")
}

// Go: nil is Django's None.
//
// Ported from Django: tests/utils_tests/test_csp.py::CSPBuildPolicyTest.test_config_value_none
//
// Test that `None` removes the directive from the policy.
//
// Useful in cases where the CSP config is scripted in some way or
// explicitly not wanting to set a directive.
func TestConfigValueNone(t *testing.T) {
	policy := csp.Policy{"default-src": {csp.Self}, "script-src": nil}
	assertPolicyEqual(t, csp.BuildPolicy(policy, ""), basicPolicy)
}

// Go: the empty string is Django's True.
//
// Ported from Django: tests/utils_tests/test_csp.py::CSPBuildPolicyTest.test_config_value_boolean_true
func TestConfigValueBooleanTrue(t *testing.T) {
	policy := csp.Policy{"default-src": {csp.Self}, "block-all-mixed-content": {""}}
	assertPolicyEqual(t, csp.BuildPolicy(policy, ""), "default-src 'self'; block-all-mixed-content")
}

// Go: an empty slice is Django's False.
//
// Ported from Django: tests/utils_tests/test_csp.py::CSPBuildPolicyTest.test_config_value_boolean_false
func TestConfigValueBooleanFalse(t *testing.T) {
	policy := csp.Policy{"default-src": {csp.Self}, "block-all-mixed-content": {}}
	assertPolicyEqual(t, csp.BuildPolicy(policy, ""), basicPolicy)
}

// Ported from Django: tests/utils_tests/test_csp.py::CSPBuildPolicyTest.test_config_value_multiple_boolean
func TestConfigValueMultipleBoolean(t *testing.T) {
	policy := csp.Policy{
		"default-src":               {csp.Self},
		"block-all-mixed-content":   {""},
		"upgrade-insecure-requests": {""},
	}
	assertPolicyEqual(t, csp.BuildPolicy(policy, ""),
		"default-src 'self'; block-all-mixed-content; upgrade-insecure-requests")
}

// Ported from Django: tests/utils_tests/test_csp.py::CSPBuildPolicyTest.test_config_with_nonce_arg
//
// Test when the `CSP.NONCE` is not in the defined policy, the nonce
// argument has no effect.
func TestConfigWithNonceArg(t *testing.T) {
	assertPolicyEqual(t, csp.BuildPolicy(basicConfig, "abc123"), basicPolicy)
}

// Ported from Django: tests/utils_tests/test_csp.py::CSPBuildPolicyTest.test_config_with_nonce
func TestConfigWithNonce(t *testing.T) {
	policy := csp.Policy{"default-src": {csp.Self, csp.Nonce}}
	assertPolicyEqual(t, csp.BuildPolicy(policy, "abc123"), "default-src 'self' 'nonce-abc123'")
}

// Ported from Django: tests/utils_tests/test_csp.py::CSPBuildPolicyTest.test_config_with_multiple_nonces
func TestConfigWithMultipleNonces(t *testing.T) {
	policy := csp.Policy{
		"default-src": {csp.Self, csp.Nonce},
		"script-src":  {csp.Self, csp.Nonce},
	}
	assertPolicyEqual(t, csp.BuildPolicy(policy, "abc123"),
		"default-src 'self' 'nonce-abc123'; script-src 'self' 'nonce-abc123'")
}

// Ported from Django: tests/utils_tests/test_csp.py::CSPBuildPolicyTest.test_config_with_empty_directive
func TestConfigWithEmptyDirective(t *testing.T) {
	policy := csp.Policy{"default-src": {}}
	assertPolicyEqual(t, csp.BuildPolicy(policy, ""), "")
}

// No Django test exists: Django keeps the order of the dict. A Go map has
// none, so the directives are sorted by name, the same on every call.
func TestBuildPolicySortsDirectives(t *testing.T) {
	policy := csp.Policy{"script-src": {csp.None}, "default-src": {csp.Self}, "img-src": {csp.Self, "data:"}}
	djangotest.AssertEqual(t, csp.BuildPolicy(policy, ""), "default-src 'self'; img-src 'self' data:; script-src 'none'")
}

// No Django test exists: Django drops the placeholder when the nonce is
// missing.
func TestBuildPolicyDropsNonceWithoutValue(t *testing.T) {
	policy := csp.Policy{"script-src": {csp.Self, csp.Nonce}, "style-src": {csp.Nonce}}
	djangotest.AssertEqual(t, csp.BuildPolicy(policy, ""), "script-src 'self'")
}

// Go: the nonce is made on the first call of String; Generated is the truth
// value of Django's LazyNonce. The value is the 22 characters of
// secrets.token_urlsafe(16).
//
// Ported from Django: tests/utils_tests/test_csp.py::LazyNonceTests.test_generates_on_usage
func TestGeneratesOnUsage(t *testing.T) {
	var nonce csp.LazyNonce
	djangotest.AssertEqual(t, nonce.Generated(), false)
	val := nonce.String()
	djangotest.AssertEqual(t, nonce.Generated(), true)
	djangotest.AssertEqual(t, len(val), 22)
	djangotest.AssertEqual(t, nonce.String(), val)
	if strings.ContainsAny(val, "+/=") {
		t.Errorf("nonce %q is not URL-safe base64 without padding", val)
	}
}

// Ported from Django: tests/utils_tests/test_csp.py::LazyNonceTests.test_returns_same_value
func TestReturnsSameValue(t *testing.T) {
	var nonce csp.LazyNonce
	first := nonce.String()
	second := nonce.String()
	djangotest.AssertEqual(t, first, second)
}

// Ported from Django: tests/utils_tests/test_csp.py::LazyNonceTests.test_repr
func TestLazyNonceRepr(t *testing.T) {
	t.Skip("Go has no repr")
}

// No Django test exists: two nonces differ.
func TestGenerateNonceDiffers(t *testing.T) {
	first, second := csp.GenerateNonce(), csp.GenerateNonce()
	if first == second {
		t.Errorf("two nonces are both %q", first)
	}
}

// emptyView is Django's empty_view of tests/middleware/views.py.
var emptyView = http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
	w.WriteHeader(http.StatusOK)
})

// nonceView is Django's csp_nonce view: it answers with the nonce.
var nonceView = http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
	_, _ = io.WriteString(w, csp.GetNonce(r).String())
})

// overridePolicy is the csp_policy_override of tests/middleware/views.py.
var overridePolicy = csp.Policy{
	"default-src": {csp.Self},
	"img-src":     {csp.Self, "data:"},
}

// get sends a GET through the middleware with opts to handler.
func get(t *testing.T, opts csp.Options, handler http.Handler) *djangotest.Response {
	t.Helper()
	resp := djangotest.NewClient(t, csp.Middleware(opts)(handler)).Get("/")
	djangotest.AssertStatus(t, resp, http.StatusOK)
	return resp
}

// assertNoHeader fails when resp has the header.
func assertNoHeader(t *testing.T, resp *djangotest.Response, header string) {
	t.Helper()
	if v := resp.Header.Values(header); v != nil {
		t.Errorf("%s = %q, want no header", header, v)
	}
}

// Go: the settings are the options of Middleware.
//
// Ported from Django: tests/middleware/test_csp.py::CSPMiddlewareTest.test_csp_defaults_off
func TestCSPDefaultsOff(t *testing.T) {
	resp := get(t, csp.Options{}, emptyView)
	assertNoHeader(t, resp, csp.HeaderEnforce)
	assertNoHeader(t, resp, csp.HeaderReportOnly)
}

// Ported from Django: tests/middleware/test_csp.py::CSPMiddlewareTest.test_csp_basic
//
// With SECURE_CSP set to a valid value, the middleware adds a
// "Content-Security-Policy" header to the response.
func TestCSPBasic(t *testing.T) {
	resp := get(t, csp.Options{Policy: basicConfig}, emptyView)
	djangotest.AssertEqual(t, resp.Header.Get(csp.HeaderEnforce), basicPolicy)
	assertNoHeader(t, resp, csp.HeaderReportOnly)
}

// Ported from Django: tests/middleware/test_csp.py::CSPMiddlewareTest.test_csp_basic_with_nonce
//
// Test the nonce is added to the header and matches what is in the view.
func TestCSPBasicWithNonce(t *testing.T) {
	resp := get(t, csp.Options{Policy: csp.Policy{"default-src": {csp.Self, csp.Nonce}}}, nonceView)
	nonce := resp.Content()
	if nonce == "" {
		t.Fatal("the view returned no nonce")
	}
	djangotest.AssertEqual(t, resp.Header.Get(csp.HeaderEnforce), "default-src 'self' 'nonce-"+nonce+"'")
}

// Ported from Django: tests/middleware/test_csp.py::CSPMiddlewareTest.test_csp_basic_with_nonce_but_unused
//
// Test if `request.csp_nonce` is never accessed, it is not added to the
// header.
func TestCSPBasicWithNonceButUnused(t *testing.T) {
	resp := get(t, csp.Options{Policy: csp.Policy{"default-src": {csp.Self, csp.Nonce}}}, emptyView)
	djangotest.AssertEqual(t, resp.Header.Get(csp.HeaderEnforce), basicPolicy)
}

// Ported from Django: tests/middleware/test_csp.py::CSPMiddlewareTest.test_csp_report_only_basic
//
// With SECURE_CSP_REPORT_ONLY set to a valid value, the middleware adds a
// "Content-Security-Policy-Report-Only" header to the response.
func TestCSPReportOnlyBasic(t *testing.T) {
	resp := get(t, csp.Options{ReportOnly: basicConfig}, emptyView)
	djangotest.AssertEqual(t, resp.Header.Get(csp.HeaderReportOnly), basicPolicy)
	assertNoHeader(t, resp, csp.HeaderEnforce)
}

// Ported from Django: tests/middleware/test_csp.py::CSPMiddlewareTest.test_csp_both
//
// If both SECURE_CSP and SECURE_CSP_REPORT_ONLY are set, the middleware
// adds both headers to the response.
func TestCSPBoth(t *testing.T) {
	resp := get(t, csp.Options{Policy: basicConfig, ReportOnly: basicConfig}, emptyView)
	djangotest.AssertEqual(t, resp.Header.Get(csp.HeaderEnforce), basicPolicy)
	djangotest.AssertEqual(t, resp.Header.Get(csp.HeaderReportOnly), basicPolicy)
}

// Ported from Django: tests/middleware/test_csp.py::CSPMiddlewareTest.test_csp_404_debug_view
func TestCSP404DebugView(t *testing.T) {
	t.Skip("djangogo has no technical 404 page: a 404 in Debug mode is plain text")
}

// No Django test exists: Django's middleware does not overwrite a header
// that the response has already.
func TestCSPKeepsHeaderOfHandler(t *testing.T) {
	handler := http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		w.Header().Set(csp.HeaderEnforce, "default-src 'none'")
		w.WriteHeader(http.StatusOK)
	})
	resp := get(t, csp.Options{Policy: basicConfig, ReportOnly: basicConfig}, handler)
	djangotest.AssertEqual(t, resp.Header.Get(csp.HeaderEnforce), "default-src 'none'")
	djangotest.AssertEqual(t, resp.Header.Get(csp.HeaderReportOnly), basicPolicy)
}

// No Django test exists: a handler that writes nothing gets the headers
// too.
func TestCSPHandlerWithoutWrite(t *testing.T) {
	resp := get(t, csp.Options{Policy: basicConfig}, http.HandlerFunc(func(http.ResponseWriter, *http.Request) {}))
	djangotest.AssertEqual(t, resp.Header.Get(csp.HeaderEnforce), basicPolicy)
}

// decoratedOptions are the settings of CSPMiddlewareWithDecoratedViewsTest.
var decoratedOptions = csp.Options{Policy: basicConfig, ReportOnly: basicConfig}

// Ported from Django: tests/middleware/test_csp.py::CSPMiddlewareWithDecoratedViewsTest.test_no_decorators
func TestNoDecorators(t *testing.T) {
	resp := get(t, decoratedOptions, emptyView)
	djangotest.AssertEqual(t, resp.Header.Get(csp.HeaderEnforce), basicPolicy)
	djangotest.AssertEqual(t, resp.Header.Get(csp.HeaderReportOnly), basicPolicy)
}

// Ported from Django: tests/middleware/test_csp.py::CSPMiddlewareWithDecoratedViewsTest.test_csp_disabled_enforced
//
// `csp_override({})` only disables the enforced CSP header.
func TestCSPDisabledEnforced(t *testing.T) {
	resp := get(t, decoratedOptions, csp.Override(csp.Policy{})(emptyView))
	assertNoHeader(t, resp, csp.HeaderEnforce)
	djangotest.AssertEqual(t, resp.Header.Get(csp.HeaderReportOnly), basicPolicy)
}

// Ported from Django: tests/middleware/test_csp.py::CSPMiddlewareWithDecoratedViewsTest.test_csp_report_only_disabled
//
// `csp_report_only_override({})` only disables the report-only header.
func TestCSPReportOnlyDisabled(t *testing.T) {
	resp := get(t, decoratedOptions, csp.ReportOnlyOverride(csp.Policy{})(emptyView))
	assertNoHeader(t, resp, csp.HeaderReportOnly)
	djangotest.AssertEqual(t, resp.Header.Get(csp.HeaderEnforce), basicPolicy)
}

// Ported from Django: tests/middleware/test_csp.py::CSPMiddlewareWithDecoratedViewsTest.test_csp_disabled_both
//
// Using both CSP decorators with empty mappings will clear both headers.
func TestCSPDisabledBoth(t *testing.T) {
	resp := get(t, decoratedOptions, csp.Override(csp.Policy{})(csp.ReportOnlyOverride(csp.Policy{})(emptyView)))
	assertNoHeader(t, resp, csp.HeaderEnforce)
	assertNoHeader(t, resp, csp.HeaderReportOnly)
}

// Ported from Django: tests/middleware/test_csp.py::CSPMiddlewareWithDecoratedViewsTest.test_csp_override_enforced
//
// `csp_override` only overrides the enforced header.
func TestCSPOverrideEnforced(t *testing.T) {
	resp := get(t, decoratedOptions, csp.Override(overridePolicy)(emptyView))
	djangotest.AssertEqual(t, resp.Header.Get(csp.HeaderEnforce), "default-src 'self'; img-src 'self' data:")
	djangotest.AssertEqual(t, resp.Header.Get(csp.HeaderReportOnly), basicPolicy)
}

// Ported from Django: tests/middleware/test_csp.py::CSPMiddlewareWithDecoratedViewsTest.test_csp_report_only_override
//
// `csp_report_only_override` only overrides the report-only header.
func TestCSPReportOnlyOverride(t *testing.T) {
	resp := get(t, decoratedOptions, csp.ReportOnlyOverride(overridePolicy)(emptyView))
	djangotest.AssertEqual(t, resp.Header.Get(csp.HeaderReportOnly), "default-src 'self'; img-src 'self' data:")
	djangotest.AssertEqual(t, resp.Header.Get(csp.HeaderEnforce), basicPolicy)
}

// Ported from Django: tests/middleware/test_csp.py::CSPMiddlewareWithDecoratedViewsTest.test_csp_override_both_decorator
//
// Using both CSP decorators overrides both CSP Django settings.
func TestCSPOverrideBothDecorator(t *testing.T) {
	resp := get(t, decoratedOptions, csp.Override(overridePolicy)(csp.ReportOnlyOverride(overridePolicy)(emptyView)))
	djangotest.AssertEqual(t, resp.Header.Get(csp.HeaderEnforce), "default-src 'self'; img-src 'self' data:")
	djangotest.AssertEqual(t, resp.Header.Get(csp.HeaderReportOnly), "default-src 'self'; img-src 'self' data:")
}

// No Django test exists: Django's outer decorator sets its attribute last,
// so it wins over an inner one.
func TestCSPNestedOverrideOuterWins(t *testing.T) {
	resp := get(t, decoratedOptions, csp.Override(overridePolicy)(csp.Override(csp.Policy{})(emptyView)))
	djangotest.AssertEqual(t, resp.Header.Get(csp.HeaderEnforce), "default-src 'self'; img-src 'self' data:")
}

// Ported from Django: tests/middleware/test_csp.py::CSPSeleniumTestCase.test_reports_are_generated
func TestReportsAreGenerated(t *testing.T) {
	t.Skip("needs a browser")
}

// Go: a Go handler has no response attributes; the decorated handler runs
// behind Middleware without policies, and the headers show the policies.
//
// Ported from Django: tests/decorators/test_csp.py::CSPOverrideDecoratorTest.test_csp_override
func TestDecoratorCSPOverride(t *testing.T) {
	resp := get(t, csp.Options{}, csp.Override(basicConfig)(emptyView))
	djangotest.AssertEqual(t, resp.Header.Get(csp.HeaderEnforce), basicPolicy)
	assertNoHeader(t, resp, csp.HeaderReportOnly)
}

// Go: see TestDecoratorCSPOverride.
//
// Ported from Django: tests/decorators/test_csp.py::CSPOverrideDecoratorTest.test_csp_report_only_override
func TestDecoratorCSPReportOnlyOverride(t *testing.T) {
	resp := get(t, csp.Options{}, csp.ReportOnlyOverride(basicConfig)(emptyView))
	djangotest.AssertEqual(t, resp.Header.Get(csp.HeaderReportOnly), basicPolicy)
	assertNoHeader(t, resp, csp.HeaderEnforce)
}

// Go: see TestDecoratorCSPOverride.
//
// Ported from Django: tests/decorators/test_csp.py::CSPOverrideDecoratorTest.test_csp_override_both
func TestDecoratorCSPOverrideBoth(t *testing.T) {
	resp := get(t, csp.Options{}, csp.Override(basicConfig)(csp.ReportOnlyOverride(basicConfig)(emptyView)))
	djangotest.AssertEqual(t, resp.Header.Get(csp.HeaderEnforce), basicPolicy)
	djangotest.AssertEqual(t, resp.Header.Get(csp.HeaderReportOnly), basicPolicy)
}

// No Django test exists: an override without Middleware does nothing.
func TestDecoratorWithoutMiddleware(t *testing.T) {
	resp := djangotest.NewClient(t, csp.Override(basicConfig)(emptyView)).Get("/")
	assertNoHeader(t, resp, csp.HeaderEnforce)
}

// The Django tests below have no Go counterpart: Go has no coroutine
// functions, and the type of a policy is checked by the compiler.
//
// Ported from Django: tests/decorators/test_csp.py::CSPOverrideDecoratorTest.test_decorator_requires_mapping
func TestDecoratorRequiresMapping(t *testing.T) {
	t.Skip("the compiler checks the type of the policy")
}

// Async views are out of scope: a Go handler is never a coroutine function,
// and a goroutine serves each request.
//
// No Go counterpart: tests/decorators/test_csp.py::CSPOverrideDecoratorTest.test_wrapped_sync_function_is_not_coroutine_function: async
// No Go counterpart: tests/decorators/test_csp.py::CSPOverrideDecoratorTest.test_wrapped_async_function_is_coroutine_function: async
// No Go counterpart: tests/decorators/test_csp.py::CSPOverrideDecoratorTest.test_csp_override_async_view: async
// No Go counterpart: tests/decorators/test_csp.py::CSPOverrideDecoratorTest.test_csp_report_only_override_async_view: async
// No Go counterpart: tests/decorators/test_csp.py::CSPOverrideDecoratorTest.test_csp_override_both_async_view: async
