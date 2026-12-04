package checks_test

import (
	"os"
	"testing"

	"github.com/oliverhaas/djangogo/checks"
	"github.com/oliverhaas/djangogo/conf"
	"github.com/oliverhaas/djangogo/djangotest"
)

// No Go counterpart: tests/check_framework/test_async_checks.py::AsyncCheckTests.test_no_allowed_async_unsafe: async is out of scope.
// No Go counterpart: tests/check_framework/test_async_checks.py::AsyncCheckTests.test_allowed_async_unsafe_set: async is out of scope.
// No Go counterpart: tests/check_framework/test_caches.py::CheckCacheSettingsAppDirsTest.test_default_cache_included: the cache checks read the CACHES setting; caching backends are out of scope.
// No Go counterpart: tests/check_framework/test_caches.py::CheckCacheSettingsAppDirsTest.test_default_cache_not_included: see CheckCacheSettingsAppDirsTest.test_default_cache_included.
// No Go counterpart: tests/check_framework/test_caches.py::CheckCacheLocationTest.test_cache_path_matches_media_static_setting: see CheckCacheSettingsAppDirsTest.test_default_cache_included.
// No Go counterpart: tests/check_framework/test_caches.py::CheckCacheLocationTest.test_cache_path_inside_media_static_setting: see CheckCacheSettingsAppDirsTest.test_default_cache_included.
// No Go counterpart: tests/check_framework/test_caches.py::CheckCacheLocationTest.test_cache_path_contains_media_static_setting: see CheckCacheSettingsAppDirsTest.test_default_cache_included.
// No Go counterpart: tests/check_framework/test_caches.py::CheckCacheLocationTest.test_cache_path_not_conflict: see CheckCacheSettingsAppDirsTest.test_default_cache_included.
// No Go counterpart: tests/check_framework/test_caches.py::CheckCacheLocationTest.test_staticfiles_dirs_prefix: see CheckCacheSettingsAppDirsTest.test_default_cache_included.
// No Go counterpart: tests/check_framework/test_caches.py::CheckCacheLocationTest.test_staticfiles_dirs_prefix_not_conflict: see CheckCacheSettingsAppDirsTest.test_default_cache_included.
// No Go counterpart: tests/check_framework/test_caches.py::CheckCacheAbsolutePath.test_absolute_path: see CheckCacheSettingsAppDirsTest.test_default_cache_included.
// No Go counterpart: tests/check_framework/test_caches.py::CheckCacheAbsolutePath.test_relative_path: see CheckCacheSettingsAppDirsTest.test_default_cache_included.
// No Go counterpart: tests/check_framework/test_commands.py::CommandCheckTests.test_migrate_and_makemigrations_autodetector_different: a command has no autodetector attribute that a project overrides; migrate and makemigrations share the autodetector of the migrations package.
// No Go counterpart: tests/check_framework/test_database.py::DatabaseCheckTests.test_database_checks_called: Django's database checks exist for MySQL only (the SQL mode), and MySQL is out of scope; the test mocks the validation of the backend.
// No Go counterpart: tests/check_framework/test_database.py::DatabaseCheckTests.test_mysql_strict_mode: MySQL is out of scope.
// TODO-PORT: tests/check_framework/test_model_field_deprecation.py::TestDeprecatedField.test_default_details: a field type that reports itself as deprecated (fields.WXXX) or removed (fields.EXXX), Django's system_check_deprecated_details and system_check_removed_details.
// TODO-PORT: tests/check_framework/test_model_field_deprecation.py::TestDeprecatedField.test_user_specified_details: see TestDeprecatedField.test_default_details.
// TODO-PORT: tests/check_framework/test_model_field_deprecation.py::TestRemovedField.test_default_details: see TestDeprecatedField.test_default_details.
// TODO-PORT: tests/check_framework/test_model_field_deprecation.py::TestRemovedField.test_user_specified_details: see TestDeprecatedField.test_default_details.
// No Go counterpart: tests/check_framework/test_multi_db.py::TestMultiDBChecks.test_checks_called_on_the_default_database: the field checks of a database backend that the test mocks exist for MySQL and Oracle only, which are out of scope.
// No Go counterpart: tests/check_framework/test_multi_db.py::TestMultiDBChecks.test_checks_called_on_the_other_database: see TestMultiDBChecks.test_checks_called_on_the_default_database.
// No Go counterpart: tests/check_framework/test_security.py::CheckSessionCookieSecureTest.test_session_cookie_secure_with_installed_app: the session middleware is always installed, so the variants of the cookie checks for a project without it (W010, W011, W013, W014) do not exist, see the doc comment of package checks.
// No Go counterpart: tests/check_framework/test_security.py::CheckSessionCookieSecureTest.test_session_cookie_secure_with_installed_app_truthy: SESSION_COOKIE_SECURE is a bool, so there is no other true value.
// No Go counterpart: tests/check_framework/test_security.py::CheckSessionCookieSecureTest.test_session_cookie_secure_with_middleware: see CheckSessionCookieSecureTest.test_session_cookie_secure_with_installed_app.
// No Go counterpart: tests/check_framework/test_security.py::CheckSessionCookieHttpOnlyTest.test_session_cookie_httponly_with_installed_app: see CheckSessionCookieSecureTest.test_session_cookie_secure_with_installed_app.
// No Go counterpart: tests/check_framework/test_security.py::CheckSessionCookieHttpOnlyTest.test_session_cookie_httponly_with_installed_app_truthy: SESSION_COOKIE_HTTPONLY is a bool, so there is no other true value.
// No Go counterpart: tests/check_framework/test_security.py::CheckSessionCookieHttpOnlyTest.test_session_cookie_httponly_with_middleware: see CheckSessionCookieSecureTest.test_session_cookie_secure_with_installed_app.
// No Go counterpart: tests/check_framework/test_security.py::CheckCSRFMiddlewareTest.test_no_csrf_middleware: the CSRF middleware is always installed, so its check (W003) does not exist.
// No Go counterpart: tests/check_framework/test_security.py::CheckCSRFCookieSecureTest.test_with_csrf_cookie_secure_truthy: CSRF_COOKIE_SECURE is a bool, so there is no other true value.
// No Go counterpart: tests/check_framework/test_security.py::CheckCSRFCookieSecureTest.test_with_csrf_cookie_secure_false_no_middleware: the CSRF middleware is always installed.
// No Go counterpart: tests/check_framework/test_security.py::CheckSecurityMiddlewareTest.test_no_security_middleware: the security middleware is always installed, so its check (W001) does not exist.
// No Go counterpart: tests/check_framework/test_security.py::CheckStrictTransportSecurityTest.test_no_sts_no_middleware: the security middleware is always installed.
// No Go counterpart: tests/check_framework/test_security.py::CheckStrictTransportSecuritySubdomainsTest.test_no_sts_subdomains_no_middleware: the security middleware is always installed.
// No Go counterpart: tests/check_framework/test_security.py::CheckStrictTransportSecurityPreloadTest.test_no_sts_preload_no_middleware: the security middleware is always installed.
// No Go counterpart: tests/check_framework/test_security.py::CheckXFrameOptionsMiddlewareTest.test_middleware_not_installed: the clickjacking middleware is always installed, so its check (W002) does not exist.
// No Go counterpart: tests/check_framework/test_security.py::CheckXFrameOptionsDenyTest.test_middleware_not_installed: the clickjacking middleware is always installed.
// No Go counterpart: tests/check_framework/test_security.py::CheckContentTypeNosniffTest.test_no_content_type_nosniff_no_middleware: the security middleware is always installed.
// No Go counterpart: tests/check_framework/test_security.py::CheckSSLRedirectTest.test_no_ssl_redirect_no_middleware: the security middleware is always installed.
// No Go counterpart: tests/check_framework/test_security.py::CheckSecretKeyTest.test_none_secret_key: SECRET_KEY is a string, so None is the empty string of CheckSecretKeyTest.test_empty_secret_key.
// No Go counterpart: tests/check_framework/test_security.py::CheckReferrerPolicyTest.test_no_referrer_policy_no_middleware: the security middleware is always installed.
// No Go counterpart: tests/check_framework/test_security.py::CSRFFailureViewTest.test_failure_view_import_error: Application.CSRFFailureView is a Go function, not a dotted path to import (E102).
// No Go counterpart: tests/check_framework/test_security.py::CSRFFailureViewTest.test_failure_view_invalid_signature: the Go compiler checks the signature of Application.CSRFFailureView (E101).
// No Go counterpart: tests/check_framework/test_security.py::CSRFFailureViewTest.test_failure_view_valid_class_based: Go has no class-based views to check.
// No Go counterpart: tests/check_framework/test_security.py::CSRFFailureViewTest.test_failure_view_valid_deferred_annotations: Python annotations have no Go counterpart.
// No Go counterpart: tests/check_framework/test_security.py::CheckSecureCSPTests.test_secure_csp_allowed_values: SECURE_CSP and SECURE_CSP_REPORT_ONLY are maps, so the check of their type (E026) does not exist.
// No Go counterpart: tests/check_framework/test_security.py::CheckSecureCSPTests.test_secure_csp_invalid_values: see CheckSecureCSPTests.test_secure_csp_allowed_values.
// No Go counterpart: tests/check_framework/test_templates.py::CheckTemplatesTests.test_errors_aggregated: there is one template engine, not a TEMPLATES list of backends.
// No Go counterpart: tests/check_framework/test_templates.py::CheckTemplateStringIfInvalidTest.test_string_if_invalid_not_string: there is no string_if_invalid option; a missing variable renders as the empty string.
// No Go counterpart: tests/check_framework/test_templates.py::CheckTemplateStringIfInvalidTest.test_string_if_invalid_first_is_string: see CheckTemplateStringIfInvalidTest.test_string_if_invalid_not_string.
// No Go counterpart: tests/check_framework/test_templates.py::CheckTemplateStringIfInvalidTest.test_string_if_invalid_both_are_strings: see CheckTemplateStringIfInvalidTest.test_string_if_invalid_not_string.
// No Go counterpart: tests/check_framework/test_templates.py::CheckTemplateStringIfInvalidTest.test_string_if_invalid_not_specified: see CheckTemplateStringIfInvalidTest.test_string_if_invalid_not_string.
// No Go counterpart: tests/check_framework/test_templates.py::CheckTemplateTagLibrariesWithSameName.test_template_tags_with_same_name: the tests check Python templatetags modules of the same name (W003); a Go Library registers its tags and filters by name, and {% load %} names no module.
// No Go counterpart: tests/check_framework/test_templates.py::CheckTemplateTagLibrariesWithSameName.test_template_tags_for_separate_backends: see CheckTemplateTagLibrariesWithSameName.test_template_tags_with_same_name.
// No Go counterpart: tests/check_framework/test_templates.py::CheckTemplateTagLibrariesWithSameName.test_template_tags_same_library_in_installed_apps_libraries: see CheckTemplateTagLibrariesWithSameName.test_template_tags_with_same_name.
// No Go counterpart: tests/check_framework/test_templates.py::CheckTemplateTagLibrariesWithSameName.test_template_tags_with_same_library_name_and_module_name: see CheckTemplateTagLibrariesWithSameName.test_template_tags_with_same_name.
// No Go counterpart: tests/check_framework/test_templates.py::CheckTemplateTagLibrariesWithSameName.test_template_tags_with_different_library_name: see CheckTemplateTagLibrariesWithSameName.test_template_tags_with_same_name.
// No Go counterpart: tests/check_framework/test_templates.py::CheckTemplateTagLibrariesWithSameName.test_template_tags_with_different_name: see CheckTemplateTagLibrariesWithSameName.test_template_tags_with_same_name.
// No Go counterpart: tests/check_framework/test_translation.py::TranslationCheckTests.test_valid_language_code: translation is out of scope.
// No Go counterpart: tests/check_framework/test_translation.py::TranslationCheckTests.test_invalid_language_code: translation is out of scope.
// No Go counterpart: tests/check_framework/test_translation.py::TranslationCheckTests.test_valid_languages: translation is out of scope.
// No Go counterpart: tests/check_framework/test_translation.py::TranslationCheckTests.test_invalid_languages: translation is out of scope.
// No Go counterpart: tests/check_framework/test_translation.py::TranslationCheckTests.test_valid_languages_bidi: translation is out of scope.
// No Go counterpart: tests/check_framework/test_translation.py::TranslationCheckTests.test_invalid_languages_bidi: translation is out of scope.
// No Go counterpart: tests/check_framework/test_translation.py::TranslationCheckTests.test_inconsistent_language_settings: translation is out of scope.
// No Go counterpart: tests/check_framework/test_translation.py::TranslationCheckTests.test_valid_variant_consistent_language_settings: translation is out of scope.
// TODO-PORT: tests/check_framework/test_urls.py::CheckUrlConfigTests.test_no_warnings: Django's checks of the URL patterns (urls.W001, W002, W003, W005, W010 and 2_0.W001); the check Context has no router to walk.
// No Go counterpart: tests/check_framework/test_urls.py::CheckUrlConfigTests.test_no_warnings_i18n: i18n_patterns are out of scope.
// TODO-PORT: tests/check_framework/test_urls.py::CheckUrlConfigTests.test_check_resolver_recursive: see CheckUrlConfigTests.test_no_warnings.
// TODO-PORT: tests/check_framework/test_urls.py::CheckUrlConfigTests.test_include_with_dollar: see CheckUrlConfigTests.test_no_warnings.
// No Go counterpart: tests/check_framework/test_urls.py::CheckUrlConfigTests.test_contains_tuple_not_url_instance: urlpatterns hold urls.Route values, so a tuple in them (E004) does not compile.
// No Go counterpart: tests/check_framework/test_urls.py::CheckUrlConfigTests.test_contains_included_tuple: see CheckUrlConfigTests.test_contains_tuple_not_url_instance.
// TODO-PORT: tests/check_framework/test_urls.py::CheckUrlConfigTests.test_beginning_with_slash: see CheckUrlConfigTests.test_no_warnings.
// TODO-PORT: tests/check_framework/test_urls.py::CheckUrlConfigTests.test_beginning_with_slash_append_slash: see CheckUrlConfigTests.test_no_warnings.
// TODO-PORT: tests/check_framework/test_urls.py::CheckUrlConfigTests.test_name_with_colon: see CheckUrlConfigTests.test_no_warnings.
// No Go counterpart: tests/check_framework/test_urls.py::CheckUrlConfigTests.test_no_root_urlconf_in_settings: there is no ROOT_URLCONF setting; the application holds its router.
// No Go counterpart: tests/check_framework/test_urls.py::CheckUrlConfigTests.test_get_warning_for_invalid_pattern_string: see CheckUrlConfigTests.test_contains_tuple_not_url_instance.
// No Go counterpart: tests/check_framework/test_urls.py::CheckUrlConfigTests.test_get_warning_for_invalid_pattern_tuple: see CheckUrlConfigTests.test_contains_tuple_not_url_instance.
// No Go counterpart: tests/check_framework/test_urls.py::CheckUrlConfigTests.test_get_warning_for_invalid_pattern_other: see CheckUrlConfigTests.test_contains_tuple_not_url_instance.
// TODO-PORT: tests/check_framework/test_urls.py::CheckUrlConfigTests.test_check_non_unique_namespaces: see CheckUrlConfigTests.test_no_warnings.
// TODO-PORT: tests/check_framework/test_urls.py::CheckUrlConfigTests.test_check_unique_namespaces: see CheckUrlConfigTests.test_no_warnings.
// No Go counterpart: tests/check_framework/test_urls.py::CheckUrlConfigTests.test_check_view_not_class: Go has no view classes to pass in place of as_view() (E009).
// TODO-PORT: tests/check_framework/test_urls.py::CheckUrlConfigTests.test_no_warnings_matched_angle_brackets: see CheckUrlConfigTests.test_no_warnings.
// TODO-PORT: tests/check_framework/test_urls.py::CheckUrlConfigTests.test_warning_unmatched_angle_brackets: see CheckUrlConfigTests.test_no_warnings.
// TODO-PORT: tests/check_framework/test_urls.py::UpdatedToPathTests.test_contains_re_named_group: see CheckUrlConfigTests.test_no_warnings.
// TODO-PORT: tests/check_framework/test_urls.py::UpdatedToPathTests.test_beginning_with_caret: see CheckUrlConfigTests.test_no_warnings.
// TODO-PORT: tests/check_framework/test_urls.py::UpdatedToPathTests.test_ending_with_dollar: see CheckUrlConfigTests.test_no_warnings.
// No Go counterpart: tests/check_framework/test_urls.py::CheckCustomErrorHandlersTests.test_bad_function_based_handlers: the error handlers are Go functions whose signature the compiler checks (E007).
// No Go counterpart: tests/check_framework/test_urls.py::CheckCustomErrorHandlersTests.test_bad_class_based_handlers: see CheckCustomErrorHandlersTests.test_bad_function_based_handlers.
// No Go counterpart: tests/check_framework/test_urls.py::CheckCustomErrorHandlersTests.test_bad_handlers_invalid_path: the error handlers are Go functions, not dotted paths to import (E008).
// No Go counterpart: tests/check_framework/test_urls.py::CheckCustomErrorHandlersTests.test_good_function_based_handlers: see CheckCustomErrorHandlersTests.test_bad_function_based_handlers.
// No Go counterpart: tests/check_framework/test_urls.py::CheckCustomErrorHandlersTests.test_good_function_based_handlers_deferred_annotations: Python annotations have no Go counterpart.
// No Go counterpart: tests/check_framework/test_urls.py::CheckCustomErrorHandlersTests.test_good_class_based_handlers: see CheckCustomErrorHandlersTests.test_bad_function_based_handlers.
// No Go counterpart: tests/check_framework/tests.py::SystemCheckFrameworkTests.test_register_no_kwargs_error: a check is a checks.Func, so the compiler checks its signature.
// No Go counterpart: tests/check_framework/tests.py::SystemCheckFrameworkTests.test_register_run_checks_non_iterable: a checks.Func returns a slice of messages, so the compiler rejects one that returns a single message.
// No Go counterpart: tests/check_framework/tests.py::MessageTests.test_printing_manager_error: there are no manager objects to name in a message.
// No Go counterpart: tests/check_framework/tests.py::MessageTests.test_not_equal_to_non_check: Go's types keep a Message from being compared with a string.
// No Go counterpart: tests/check_framework/tests.py::MessageTests.test_invalid_level: the level is a checks.Level, so the compiler rejects a string.
// No Go counterpart: tests/check_framework/tests.py::CheckFrameworkReservedNamesTests.test_model_check_method_not_shadowed: checks are not methods of the model, so a field or attribute named check shadows nothing.
// No Go counterpart: tests/check_framework/tests.py::ChecksRunDuringTests.test_registered_check_did_run: the Go test runner runs no system checks before the tests.

// TestFileUploadTempDir accepts an unset FILE_UPLOAD_TEMP_DIR and one that
// names a directory.
//
// Ported from Django: tests/check_framework/test_files.py::FilesCheckTests.test_file_upload_temp_dir
// Go: the setting is a string, so Django's None and Path cases are the empty
// string and the path as a string.
func TestFileUploadTempDir(t *testing.T) {
	cwd, err := os.Getwd()
	if err != nil {
		t.Fatal(err)
	}
	for _, dir := range []string{"", cwd} {
		s := conf.Defaults()
		s.FileUploadTempDir = dir
		assertMessages(t, taggedMessages(s, checks.TagFiles))
	}
}

// Ported from Django: tests/check_framework/test_files.py::FilesCheckTests.test_file_upload_temp_dir_nonexistent
func TestFileUploadTempDirNonexistent(t *testing.T) {
	s := conf.Defaults()
	s.FileUploadTempDir = "nonexistent"
	assertMessages(t, taggedMessages(s, checks.TagFiles), checks.Error(
		"The FILE_UPLOAD_TEMP_DIR setting refers to the nonexistent directory 'nonexistent'.",
		checks.ID("files.E001"),
	))
}

// TestMiddlewareChecksDoNotExist checks that the always installed CSRF,
// security and clickjacking middleware raise none of Django's warnings for
// a missing middleware.
//
// Ported from Django: tests/check_framework/test_security.py::CheckCSRFMiddlewareTest.test_with_csrf_middleware
// Ported from Django: tests/check_framework/test_security.py::CheckSecurityMiddlewareTest.test_with_security_middleware
// Ported from Django: tests/check_framework/test_security.py::CheckXFrameOptionsMiddlewareTest.test_middleware_installed
func TestMiddlewareChecksDoNotExist(t *testing.T) {
	assertMessages(t, deployMessages(conf.Defaults(), "security.W001", "security.W002", "security.W003"))
}

// Ported from Django: tests/check_framework/test_security.py::CheckSecretKeyFallbacksTest.test_no_secret_key_fallbacks
func TestNoSecretKeyFallbacks(t *testing.T) {
	s := conf.Defaults()
	s.SecretKeyFallbacks = nil
	assertMessages(t, deployMessages(s, "security.W025"))
}

// Ported from Django: tests/check_framework/tests.py::MessageTests.test_equal_to_self
func TestEqualToSelf(t *testing.T) {
	reg := modelRegistry(t, "check_framework", &SimpleModel{})
	model, _ := reg.ModelOf(&SimpleModel{})
	e := checks.Error("Error", checks.Obj(model))
	djangotest.AssertEqual(t, e, e)
}
