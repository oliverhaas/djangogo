package djangogo_test

import (
	"sync"
	"testing"

	"github.com/oliverhaas/djangogo/conf"
	"github.com/oliverhaas/djangogo/djangotest"
)

// dsSettings is the settings namespace of the diffsettings tests, a setting
// that the defaults do not have, as Django's FOO.
type dsSettings struct {
	Foo string
}

// registerDiffNamespace registers dsSettings under "diffsettings_foo" once per
// process, since the registry of namespaces is process-wide.
var registerDiffNamespace = sync.OnceValue(func() error {
	return conf.Register("diffsettings_foo", dsSettings{})
})

// newDiffCommand returns a command runner whose settings set the namespace
// of the tests to Foo "bar".
func newDiffCommand(t *testing.T) *command {
	t.Helper()
	if err := registerDiffNamespace(); err != nil {
		t.Fatal(err)
	}
	c := newCommand(t, nil, nil)
	if err := c.app.Settings.SetNamespace("diffsettings_foo", dsSettings{Foo: "bar"}); err != nil {
		t.Fatal(err)
	}
	return c
}

// diffFoo is the line of the namespace of the tests in the hash format.
const diffFoo = `DIFFSETTINGS_FOO = djangogo_test.dsSettings{Foo:"bar"}`

// Go: the custom setting is a settings namespace; the unexported fields of
// conf.Settings and its Database field, the "default" entry of DATABASES, do
// not appear.
//
// Ported from Django: tests/admin_scripts/tests.py::DiffSettings.test_basic
func TestDiffSettingsBasic(t *testing.T) {
	c := newDiffCommand(t)
	out := c.call("diffsettings")
	assertIn(t, out, diffFoo+"  ###")
	assertNotIn(t, out, "defaulted")
	assertNotIn(t, out, "\nDATABASE = ")
}

// Ported from Django: tests/admin_scripts/tests.py::DiffSettings.test_settings_configured
func TestDiffSettingsSettingsConfigured(t *testing.T) {
	c := newDiffCommand(t)
	c.app.Settings.Debug = true
	out := c.call("diffsettings")
	assertIn(t, out, "DEBUG = true\n")
	assertNotIn(t, out, "namespaces")
}

// No Go counterpart: tests/admin_scripts/tests.py::DiffSettings.test_custom_default: diffsettings has no --default, since settings are a Go value and there is no other settings module to compare with.

// dsDynamicSettings is the namespace of TestDiffSettingsDynamicSettingsConfigured:
// a setting that only its registered defaults give a value.
type dsDynamicSettings struct {
	Foo string
}

// registerDynamicNamespace registers dsDynamicSettings with Foo "bar" once
// per process.
var registerDynamicNamespace = sync.OnceValue(func() error {
	return conf.Register("diffsettings_dynamic", dsDynamicSettings{Foo: "bar"})
})

// TestDiffSettingsDynamicSettingsConfigured: a custom setting that the
// project does not set itself appears with its value.
//
// Go: Django's settings object computes FOO in __getattr__. Here the value
// comes from the defaults a settings namespace is registered with; the
// project never sets it, and the defaults of conf.Defaults lack it, so it is
// marked "###".
//
// Ported from Django: tests/admin_scripts/tests.py::DiffSettings.test_dynamic_settings_configured
func TestDiffSettingsDynamicSettingsConfigured(t *testing.T) {
	if err := registerDynamicNamespace(); err != nil {
		t.Fatal(err)
	}
	c := newCommand(t, nil, nil)
	out := c.call("diffsettings")
	assertIn(t, out, `DIFFSETTINGS_DYNAMIC = djangogo_test.dsDynamicSettings{Foo:"bar"}  ###`)
}

// Ported from Django: tests/admin_scripts/tests.py::DiffSettings.test_all
func TestDiffSettingsAll(t *testing.T) {
	c := newDiffCommand(t)
	c.app.Settings.StaticURL = "/static/"
	assertNotIn(t, c.call("diffsettings"), "STATIC_URL")
	assertIn(t, c.call("diffsettings", "--all"), `### STATIC_URL = "/static/"`)
}

// Ported from Django: tests/admin_scripts/tests.py::DiffSettings.test_unified
func TestDiffSettingsUnified(t *testing.T) {
	c := newDiffCommand(t)
	out := c.call("diffsettings", "--output=unified")
	assertIn(t, out, "+ "+diffFoo)
	assertIn(t, out, `- SECRET_KEY = ""`)
	assertIn(t, out, `+ SECRET_KEY = "k"`)
	assertNotIn(t, out, "  APPEND_SLASH = true")
}

// Ported from Django: tests/admin_scripts/tests.py::DiffSettings.test_unified_all
func TestDiffSettingsUnifiedAll(t *testing.T) {
	c := newDiffCommand(t)
	out := c.call("diffsettings", "--output=unified", "--all")
	assertIn(t, out, "  APPEND_SLASH = true")
	assertIn(t, out, "+ "+diffFoo)
	assertIn(t, out, `- SECRET_KEY = ""`)
}

// No Django test exists: argparse rejects a format that --output does not
// offer.
func TestDiffSettingsInvalidOutput(t *testing.T) {
	c := newDiffCommand(t)
	_, err := c.fail("diffsettings", "--output=json")
	djangotest.AssertEqual(t, err.Error(),
		"manage.py diffsettings: error: argument --output: invalid choice: 'json' (choose from 'hash', 'unified')")
}

// No Django test exists: a value is written as Go syntax, a duration as its
// String and a file mode in octal.
func TestDiffSettingsValues(t *testing.T) {
	c := newDiffCommand(t)
	c.app.Settings.AllowedHosts = []string{"example.com"}
	c.app.Settings.PasswordResetTimeout = 0
	c.app.Settings.FileUploadPermissions = 0o600
	out := c.call("diffsettings")
	assertIn(t, out, `ALLOWED_HOSTS = []string{"example.com"}`+"\n")
	assertIn(t, out, "FILE_UPLOAD_PERMISSIONS = 0600\n")
	assertIn(t, out, "PASSWORD_RESET_TIMEOUT = 0s\n")
}
