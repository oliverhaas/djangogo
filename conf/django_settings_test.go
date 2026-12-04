package conf_test

import (
	"context"
	"errors"
	"fmt"
	"slices"
	"testing"

	"github.com/oliverhaas/djangogo/conf"
	"github.com/oliverhaas/djangogo/djangotest"
)

// The tests in this file are ports of Django's tests/settings_tests/tests.py.
// Django's settings are a lazy object with dynamic attributes that tests
// override for a block; here they are a typed struct, and conf.Override makes
// a changed copy active and sends SettingChanged (override_settings and
// setting_changed). A decorator of a test or a class is an override at the
// start of the test function, and modify_settings is a change function that
// edits a list setting. Real settings stand in for the made-up ones of the
// Django tests (TEST, ITEMS, SETTING_PASS). The tests of modify_settings
// itself, of deleting a setting, of is_overridden, of the repr and of the
// settings module import have no counterpart. SecureProxySslHeaderTest is
// ported with the middleware package.

// mustOverride overrides the active settings and returns the function that
// restores them; an error of either fails the test.
func mustOverride(t *testing.T, change func(*conf.Settings)) (restore func()) {
	t.Helper()
	restoreErr, err := conf.Override(context.Background(), change)
	if err != nil {
		t.Fatalf("Override: %v", err)
	}
	return func() {
		t.Helper()
		if err := restoreErr(); err != nil {
			t.Errorf("restore: %v", err)
		}
	}
}

// override overrides the active settings until the end of the test, as
// override_settings decorating a test does.
func override(t *testing.T, change func(*conf.Settings)) {
	t.Helper()
	t.Cleanup(mustOverride(t, change))
}

// TestOverride overrides a setting and restores it. Django overrides for a
// block with self.settings(TEST="override"); here Override makes a changed
// copy active, and restore makes the original active again. The typed
// SessionCookieName stands in for the dynamic TEST.
//
// Ported from Django: tests/settings_tests/tests.py::SettingsTests.test_override
func TestOverride(t *testing.T) {
	base := conf.Defaults()
	base.SessionCookieName = "test"
	activate(t, base)
	djangotest.AssertEqual(t, conf.Active().SessionCookieName, "test")

	restore := mustOverride(t, func(s *conf.Settings) { s.SessionCookieName = "override" })
	djangotest.AssertEqual(t, conf.Active().SessionCookieName, "override")

	restore()
	djangotest.AssertEqual(t, conf.Active().SessionCookieName, "test")
}

// TestOverrideDoesntLeak changes an override and finds the original untouched.
// In Django the setting TEST exists only inside the block. Here every change
// made to a copy (in code, from the environment, to a database, to a settings
// namespace) stays in the copy, also where the two share a map or a slice.
//
// Ported from Django: tests/settings_tests/tests.py::SettingsTests.test_override_doesnt_leak
func TestOverrideDoesntLeak(t *testing.T) {
	type leakSettings struct{ Test string }
	if err := conf.Register("override_leak", leakSettings{}); err != nil {
		t.Fatal(err)
	}
	base := conf.Defaults()
	base.AllowedHosts = []string{"example.com"}
	base.Databases = map[string]conf.Database{
		"replica": {Driver: conf.DriverPostgres, DSN: "postgres://replica/app"},
	}
	if err := base.SetNamespace("override_leak", leakSettings{Test: "base"}); err != nil {
		t.Fatal(err)
	}

	override := base
	err := override.ApplyEnvFunc("T_", mapEnv(map[string]string{
		"T_ALLOWED_HOSTS":         "override.example",
		"T_DATABASE_URL":          "sqlite:///override.db",
		"T_DATABASE_URL_REPLICA":  "postgres://other/app",
		"T_OVERRIDE_LEAK_TEST":    "from the environment",
		"T_SESSION_COOKIE_SECURE": "true",
	}))
	if err != nil {
		t.Fatal(err)
	}
	if err := override.SetNamespace("override_leak", leakSettings{Test: "override"}); err != nil {
		t.Fatal(err)
	}
	djangotest.AssertEqual(t, override.AllowedHosts, []string{"override.example"})
	djangotest.AssertEqual(t, override.Databases["replica"].DSN, "postgres://other/app")

	djangotest.AssertEqual(t, base.AllowedHosts, []string{"example.com"})
	djangotest.AssertEqual(t, base.SessionCookieSecure, false)
	djangotest.AssertEqual(t, base.Database, conf.Database{Driver: conf.DriverSQLite})
	djangotest.AssertEqual(t, base.Databases, map[string]conf.Database{
		"replica": {Driver: conf.DriverPostgres, DSN: "postgres://replica/app"},
	})
	got, err := conf.Get[leakSettings](&base, "override_leak")
	if err != nil {
		t.Fatal(err)
	}
	djangotest.AssertEqual(t, got, leakSettings{Test: "base"})
}

// TestNoSecretKey refuses an empty SECRET_KEY. Django raises on the first
// access to the setting; here Check reports it when the application boots.
//
// Ported from Django: tests/settings_tests/tests.py::SettingsTests.test_no_secret_key
func TestNoSecretKey(t *testing.T) {
	s := conf.Defaults()
	s.SecretKey = ""
	err := s.Check()

	var improperlyConfigured *conf.ImproperlyConfigured
	if !errors.As(err, &improperlyConfigured) {
		t.Fatalf("Check() = %v, want an *ImproperlyConfigured", err)
	}
	djangotest.AssertEqual(t, err.Error(), "The SECRET_KEY setting must not be empty.")

	s.SecretKey = "set"
	djangotest.AssertEqual(t, s.Check(), error(nil))
}

// TestNoSettingsModule reads the settings before they are configured. Django
// raises ImproperlyConfigured and names DJANGO_SETTINGS_MODULE; here there is
// no settings module, and Active panics with a message that names Configure.
//
// Ported from Django: tests/settings_tests/tests.py::SettingsTests.test_no_settings_module
func TestNoSettingsModule(t *testing.T) {
	previous := conf.SwapActive(nil)
	t.Cleanup(func() { conf.SwapActive(previous) })

	defer func() {
		got := fmt.Sprint(recover())
		djangotest.AssertEqual(t, got, "conf: settings not configured; call conf.Configure first")
	}()
	conf.Active()
	t.Error("Active() returned without configured settings")
}

// TestAlreadyConfigured configures the settings twice. Django raises
// RuntimeError("Settings already configured."); here the second call replaces
// the active settings, which is what a test that reconfigures relies on.
//
// Ported from Django: tests/settings_tests/tests.py::SettingsTests.test_already_configured
func TestAlreadyConfigured(t *testing.T) {
	first := activate(t, conf.Settings{SecretKey: "first"})
	second := conf.Configure(conf.Settings{SecretKey: "second"})

	djangotest.AssertEqual(t, conf.Active() == second, true)
	djangotest.AssertEqual(t, conf.Active().SecretKey, "second")
	djangotest.AssertEqual(t, first.SecretKey, "first")
}

// TestIncorrectTimezone sets an unknown time zone. Django raises ValueError
// while it loads the settings; here Validate reports the problem with the same
// message for the system checks, and Location returns an error.
//
// Ported from Django: tests/settings_tests/tests.py::SettingsTests.test_incorrect_timezone
func TestIncorrectTimezone(t *testing.T) {
	s := conf.Defaults()
	s.TimeZone = "test"

	djangotest.AssertEqual(t, s.Validate(), []conf.Problem{
		{Setting: "TIME_ZONE", Msg: "Incorrect timezone setting: test"},
	})
	if _, err := s.Location(); err == nil {
		t.Error("Location() of the time zone \"test\" returned no error")
	}
}

// TestTupleSettings gives a list setting a plain string. Django raises
// ImproperlyConfigured("The ALLOWED_HOSTS setting must be a list or a tuple.")
// because a string would be iterated by character. Here the field type rules
// the mistake out in code, and a plain string in the environment is a list of
// one element. TEMPLATE_DIRS is Templates.Dirs; LOCALE_PATHS has no field.
//
// Ported from Django: tests/settings_tests/tests.py::TestListSettings.test_tuple_settings
func TestTupleSettings(t *testing.T) {
	listSettings := map[string]func(*conf.Settings) []string{
		"ALLOWED_HOSTS":        func(s *conf.Settings) []string { return s.AllowedHosts },
		"INSTALLED_APPS":       func(s *conf.Settings) []string { return s.InstalledApps },
		"TEMPLATES_DIRS":       func(s *conf.Settings) []string { return s.Templates.Dirs },
		"SECRET_KEY_FALLBACKS": func(s *conf.Settings) []string { return s.SecretKeyFallbacks },
	}
	for setting, field := range listSettings {
		t.Run(setting, func(t *testing.T) {
			s := conf.Defaults()
			err := s.ApplyEnvFunc("", mapEnv(map[string]string{setting: "non_list_or_tuple_value"}))
			if err != nil {
				t.Fatal(err)
			}
			djangotest.AssertEqual(t, field(&s), []string{"non_list_or_tuple_value"})
		})
	}
}

// fullyDecorated applies the decorators of FullyDecoratedTranTestCase:
// override_settings first, then modify_settings on top of it. ALLOWED_HOSTS
// stands in for ITEMS, INTERNAL_IPS for ITEMS_OUTER, SESSION_COOKIE_NAME for
// TEST and CSRF_COOKIE_NAME for TEST_OUTER.
func fullyDecorated(t *testing.T) {
	t.Helper()
	override(t, func(s *conf.Settings) {
		s.AllowedHosts = []string{"a", "c", "e"}
		s.InternalIPs = []string{"1", "2", "3"}
		s.SessionCookieName = "override"
		s.CSRFCookieName = "outer"
	})
	// modify_settings(ITEMS={"prepend": ["b"], "append": ["d"], "remove": ["a", "e"]})
	override(t, func(s *conf.Settings) {
		s.AllowedHosts = append([]string{"b"}, s.AllowedHosts...)
		s.AllowedHosts = append(s.AllowedHosts, "d")
		s.AllowedHosts = slices.DeleteFunc(s.AllowedHosts, func(h string) bool { return h == "a" || h == "e" })
	})
}

// Ported from Django: tests/settings_tests/tests.py::FullyDecoratedTranTestCase.test_override
// Ported from Django: tests/settings_tests/tests.py::FullyDecoratedTestCase.test_override
// Go: the decorators of the two classes differ only in ITEMS_OUTER and
// TEST_OUTER, which FullyDecoratedTestCase leaves out; one test covers both.
func TestFullyDecoratedOverride(t *testing.T) {
	activate(t, conf.Defaults())
	fullyDecorated(t)

	s := conf.Active()
	djangotest.AssertEqual(t, s.AllowedHosts, []string{"b", "c", "d"})
	djangotest.AssertEqual(t, s.InternalIPs, []string{"1", "2", "3"})
	djangotest.AssertEqual(t, s.SessionCookieName, "override")
	djangotest.AssertEqual(t, s.CSRFCookieName, "outer")
}

// Ported from Django: tests/settings_tests/tests.py::FullyDecoratedTranTestCase.test_method_override
// Ported from Django: tests/settings_tests/tests.py::FullyDecoratedTestCase.test_method_override
// Go: the decorators of the method of FullyDecoratedTestCase include those of
// FullyDecoratedTranTestCase; one test covers both.
func TestFullyDecoratedMethodOverride(t *testing.T) {
	activate(t, conf.Defaults())
	fullyDecorated(t)
	override(t, func(s *conf.Settings) { s.SessionCookieName = "override2" })
	// modify_settings(ITEMS={"append": "e", "prepend": "a", "remove": "c"})
	override(t, func(s *conf.Settings) {
		s.AllowedHosts = append(s.AllowedHosts, "e")
		s.AllowedHosts = append([]string{"a"}, s.AllowedHosts...)
		s.AllowedHosts = slices.DeleteFunc(s.AllowedHosts, func(h string) bool { return h == "c" })
	})

	s := conf.Active()
	djangotest.AssertEqual(t, s.AllowedHosts, []string{"a", "b", "d", "e"})
	djangotest.AssertEqual(t, s.SessionCookieName, "override2")
	djangotest.AssertEqual(t, s.CSRFCookieName, "outer")
}

// Ported from Django: tests/settings_tests/tests.py::ClassDecoratedTestCase.test_override
// Ported from Django: tests/settings_tests/tests.py::ClassDecoratedTestCase.test_setupclass_override
// Ported from Django: tests/settings_tests/tests.py::ClassDecoratedTestCase.test_method_override
// Go: the class is the test function and its tests are subtests; the code
// before them is setUpClass, which sees the override of the class (#21281).
func TestClassDecoratedOverride(t *testing.T) {
	activate(t, conf.Defaults())
	override(t, func(s *conf.Settings) { s.SessionCookieName = "override" })
	foo := conf.Active().SessionCookieName

	t.Run("override", func(t *testing.T) {
		djangotest.AssertEqual(t, conf.Active().SessionCookieName, "override")
	})
	t.Run("setupclass_override", func(t *testing.T) {
		djangotest.AssertEqual(t, foo, "override")
	})
	t.Run("method_override", func(t *testing.T) {
		override(t, func(s *conf.Settings) { s.SessionCookieName = "override2" })
		djangotest.AssertEqual(t, conf.Active().SessionCookieName, "override2")
	})
	djangotest.AssertEqual(t, conf.Active().SessionCookieName, "override")
}

// Ported from Django: tests/settings_tests/tests.py::ChildDecoratedTestCase.test_override_settings_inheritance
// Go: the decorators of the parent class and then those of the child are
// overrides in that order.
func TestOverrideSettingsInheritance(t *testing.T) {
	activate(t, conf.Defaults())
	// ParentDecoratedTestCase
	override(t, func(s *conf.Settings) {
		s.AllowedHosts = []string{"father"}
		s.SessionCookieName = "override-parent"
	})
	override(t, func(s *conf.Settings) { s.AllowedHosts = append(s.AllowedHosts, "mother") })
	// ChildDecoratedTestCase
	override(t, func(s *conf.Settings) { s.SessionCookieName = "override-child" })
	override(t, func(s *conf.Settings) { s.AllowedHosts = append(s.AllowedHosts, "child") })

	djangotest.AssertEqual(t, conf.Active().AllowedHosts, []string{"father", "mother", "child"})
	djangotest.AssertEqual(t, conf.Active().SessionCookieName, "override-child")
}

// Ported from Django: tests/settings_tests/tests.py::SettingsTests.test_override_change
func TestOverrideChange(t *testing.T) {
	base := conf.Defaults()
	base.SessionCookieName = "test"
	activate(t, base)
	djangotest.AssertEqual(t, conf.Active().SessionCookieName, "test")

	restore := mustOverride(t, func(s *conf.Settings) { s.SessionCookieName = "override" })
	djangotest.AssertEqual(t, conf.Active().SessionCookieName, "override")
	conf.Active().SessionCookieName = "test2"
	restore()

	djangotest.AssertEqual(t, conf.Active().SessionCookieName, "test")
}

// Ported from Django: tests/settings_tests/tests.py::SettingsTests.test_decorator
func TestDecorator(t *testing.T) {
	activate(t, conf.Defaults())
	override(t, func(s *conf.Settings) { s.SessionCookieName = "override" })

	djangotest.AssertEqual(t, conf.Active().SessionCookieName, "override")
}

// Ported from Django: tests/settings_tests/tests.py::SettingsTests.test_context_manager
// Go: TEST does not exist in Django before and after the override; here
// SESSION_COOKIE_NAME has its default then. Making the change function does
// not override anything; Override does.
func TestContextManager(t *testing.T) {
	activate(t, conf.Defaults())
	djangotest.AssertEqual(t, conf.Active().SessionCookieName, "sessionid")
	change := func(s *conf.Settings) { s.SessionCookieName = "override" }
	djangotest.AssertEqual(t, conf.Active().SessionCookieName, "sessionid")

	restore := mustOverride(t, change)
	djangotest.AssertEqual(t, conf.Active().SessionCookieName, "override")
	restore()

	djangotest.AssertEqual(t, conf.Active().SessionCookieName, "sessionid")
}

// signalCallback ports SettingsTests.signal_callback: a receiver of
// SettingChanged, connected until the end of the test, that records the
// value of SESSION_COOKIE_NAME, the TEST of Django.
func signalCallback(t *testing.T) *string {
	t.Helper()
	var testValue string
	t.Cleanup(conf.SettingChanged.Connect(func(_ context.Context, change conf.SettingChange) error {
		if change.Setting == "SESSION_COOKIE_NAME" {
			testValue, _ = change.Value.(string)
		}
		return nil
	}))
	return &testValue
}

// Ported from Django: tests/settings_tests/tests.py::SettingsTests.test_signal_callback_context_manager
// Go: the signal at the end carries the restored value, the default here;
// Django's TEST is gone then, and the signal carries None.
func TestSignalCallbackContextManager(t *testing.T) {
	activate(t, conf.Defaults())
	testValue := signalCallback(t)

	restore := mustOverride(t, func(s *conf.Settings) { s.SessionCookieName = "override" })
	djangotest.AssertEqual(t, *testValue, "override")
	restore()

	djangotest.AssertEqual(t, *testValue, "sessionid")
}

// Ported from Django: tests/settings_tests/tests.py::SettingsTests.test_signal_callback_decorator
func TestSignalCallbackDecorator(t *testing.T) {
	activate(t, conf.Defaults())
	testValue := signalCallback(t)
	override(t, func(s *conf.Settings) { s.SessionCookieName = "override" })

	djangotest.AssertEqual(t, *testValue, "override")
}

// Ported from Django: tests/settings_tests/tests.py::SettingsTests.test_override_settings_nested
// Go: SESSION_COOKIE_NAME stands in for TEST and CSRF_COOKIE_NAME for TEST2.
// The inner change function exists before the outer override starts, and
// the inner override copies the settings active when it starts.
func TestOverrideSettingsNested(t *testing.T) {
	activate(t, conf.Defaults())
	inner := func(s *conf.Settings) { s.CSRFCookieName = "override" }

	restoreOuter := mustOverride(t, func(s *conf.Settings) { s.SessionCookieName = "override" })
	djangotest.AssertEqual(t, conf.Active().SessionCookieName, "override")
	restoreInner := mustOverride(t, inner)
	djangotest.AssertEqual(t, conf.Active().SessionCookieName, "override")
	djangotest.AssertEqual(t, conf.Active().CSRFCookieName, "override")
	restoreInner()
	// The end of the inner override restores the settings of the outer one.
	djangotest.AssertEqual(t, conf.Active().SessionCookieName, "override")
	djangotest.AssertEqual(t, conf.Active().CSRFCookieName, "csrftoken")
	restoreOuter()

	djangotest.AssertEqual(t, conf.Active().SessionCookieName, "sessionid")
	djangotest.AssertEqual(t, conf.Active().CSRFCookieName, "csrftoken")
}

// The settings of OverrideSettingsIsolationOnExceptionTests.
const (
	settingPass  = "SESSION_COOKIE_NAME" // SETTING_PASS
	settingBoth  = "CSRF_COOKIE_NAME"    // SETTING_BOTH
	settingEnter = "CSRF_HEADER_NAME"    // SETTING_ENTER
	settingExit  = "CSRF_COOKIE_PATH"    // SETTING_EXIT
)

// The errors of the failing receiver, Django's SettingChangeEnterException
// and SettingChangeExitException.
var (
	errSettingChangeEnter = errors.New("SettingChangeEnterException")
	errSettingChangeExit  = errors.New("SettingChangeExitException")
)

// isolationReceivers connects the receivers of
// OverrideSettingsIsolationOnExceptionTests until the end of the test: one
// that fails for settingBoth as the override starts and ends, for
// settingEnter as it starts and for settingExit as it ends, and after it a
// spy. It returns the count of the calls of the spy with Enter false and the
// function that disconnects the failing receiver.
func isolationReceivers(t *testing.T) (exitCalls *int, disconnect func()) {
	t.Helper()
	disconnect = conf.SettingChanged.Connect(func(_ context.Context, change conf.SettingChange) error {
		if (change.Setting == settingBoth || change.Setting == settingEnter) && change.Enter {
			return errSettingChangeEnter
		}
		if (change.Setting == settingBoth || change.Setting == settingExit) && !change.Enter {
			return errSettingChangeExit
		}
		return nil
	})
	t.Cleanup(disconnect)
	var calls int
	t.Cleanup(conf.SettingChanged.Connect(func(_ context.Context, change conf.SettingChange) error {
		if !change.Enter {
			calls++
		}
		return nil
	}))
	return &calls, disconnect
}

// Ported from Django: tests/settings_tests/tests.py::OverrideSettingsIsolationOnExceptionTests.test_override_settings_both
func TestOverrideSettingsBoth(t *testing.T) {
	base := activate(t, conf.Defaults())
	exitCalls, _ := isolationReceivers(t)

	_, err := conf.Override(context.Background(), func(s *conf.Settings) {
		s.SessionCookieName = "BOTH"
		s.CSRFCookieName = "BOTH"
	})

	if !errors.Is(err, errSettingChangeEnter) {
		t.Errorf("Override: err = %v, want %v", err, errSettingChangeEnter)
	}
	djangotest.AssertEqual(t, conf.Active() == base, true)
	// Two settings were touched, so expect two calls of the spy.
	djangotest.AssertEqual(t, *exitCalls, 2)
}

// Ported from Django: tests/settings_tests/tests.py::OverrideSettingsIsolationOnExceptionTests.test_override_settings_enter
func TestOverrideSettingsEnter(t *testing.T) {
	base := activate(t, conf.Defaults())
	exitCalls, _ := isolationReceivers(t)

	_, err := conf.Override(context.Background(), func(s *conf.Settings) {
		s.SessionCookieName = "ENTER"
		s.CSRFHeaderName = "ENTER"
	})

	if !errors.Is(err, errSettingChangeEnter) {
		t.Errorf("Override: err = %v, want %v", err, errSettingChangeEnter)
	}
	djangotest.AssertEqual(t, conf.Active() == base, true)
	djangotest.AssertEqual(t, *exitCalls, 2)
}

// Ported from Django: tests/settings_tests/tests.py::OverrideSettingsIsolationOnExceptionTests.test_override_settings_exit
func TestOverrideSettingsExit(t *testing.T) {
	base := activate(t, conf.Defaults())
	exitCalls, _ := isolationReceivers(t)

	restore, err := conf.Override(context.Background(), func(s *conf.Settings) {
		s.SessionCookieName = "EXIT"
		s.CSRFCookiePath = "EXIT"
	})
	if err != nil {
		t.Fatalf("Override: %v", err)
	}
	err = restore()

	if !errors.Is(err, errSettingChangeExit) {
		t.Errorf("restore: err = %v, want %v", err, errSettingChangeExit)
	}
	djangotest.AssertEqual(t, conf.Active() == base, true)
	djangotest.AssertEqual(t, *exitCalls, 2)
}

// Ported from Django: tests/settings_tests/tests.py::OverrideSettingsIsolationOnExceptionTests.test_override_settings_reusable_on_enter
// Go: the decorated function is a change function passed to Override twice.
func TestOverrideSettingsReusableOnEnter(t *testing.T) {
	activate(t, conf.Defaults())
	_, disconnect := isolationReceivers(t)
	decorated := func(s *conf.Settings) { s.CSRFHeaderName = "ENTER" }

	_, err := conf.Override(context.Background(), decorated)
	if !errors.Is(err, errSettingChangeEnter) {
		t.Errorf("Override: err = %v, want %v", err, errSettingChangeEnter)
	}
	disconnect()

	// This call does not fail.
	mustOverride(t, decorated)()
}

// No Go counterpart: tests/settings_tests/tests.py::FullyDecoratedTranTestCase.test_method_list_override: modify_settings's append, prepend and remove; a change function edits the list with the slices package.
// No Go counterpart: tests/settings_tests/tests.py::FullyDecoratedTranTestCase.test_method_list_override_no_ops: modify_settings's append, prepend and remove; a change function edits the list with the slices package.
// No Go counterpart: tests/settings_tests/tests.py::FullyDecoratedTranTestCase.test_method_list_override_strings: modify_settings's single string in place of a list; a change function edits the list with the slices package.
// No Go counterpart: tests/settings_tests/tests.py::FullyDecoratedTranTestCase.test_method_list_override_nested_order: the order of stacked modify_settings decorators; overrides apply in the order of the calls.
// No Go counterpart: tests/settings_tests/tests.py::FullyDecoratedTranTestCase.test_decorated_testcase_name: a class decorator that keeps the name of the class; Python language feature.
// No Go counterpart: tests/settings_tests/tests.py::FullyDecoratedTranTestCase.test_decorated_testcase_module: a class decorator that keeps the module of the class; Python language feature.
// No Go counterpart: tests/settings_tests/tests.py::ClassDecoratedTestCaseSuper.test_max_recursion_error: a call of the overridden method through super() (#17011); Python language feature.
// No Go counterpart: tests/settings_tests/tests.py::ClassDecoratedTestCase.test_max_recursion_error: a call of the overridden method through super() (#17011); Python language feature.
// No Go counterpart: tests/settings_tests/tests.py::SettingsTests.test_class_decorator: override_settings refuses to decorate a class that is no SimpleTestCase; there are no test classes.
// No Go counterpart: tests/settings_tests/tests.py::SettingsTests.test_settings_delete: a setting is a field of a struct and cannot be deleted.
// No Go counterpart: tests/settings_tests/tests.py::SettingsTests.test_settings_delete_wrapped: the _wrapped attribute of LazySettings; Active returns a plain pointer.
// No Go counterpart: tests/settings_tests/tests.py::SettingsTests.test_override_settings_delete: a setting is a field of a struct and cannot be deleted.
// No Go counterpart: tests/settings_tests/tests.py::SettingsTests.test_nonupper_settings_prohibited_in_configure: Configure takes a typed struct; there are no setting names to check.
// No Go counterpart: tests/settings_tests/tests.py::SettingsTests.test_nonupper_settings_ignored_in_default_settings: Configure takes a typed struct; there are no setting names to check.
// No Go counterpart: tests/settings_tests/tests.py::TestComplexSettingOverride.test_complex_override_warning: a Python UserWarning with the file of the caller; Go has no warnings.
// No Go counterpart: tests/settings_tests/tests.py::IsOverriddenTest.test_configure: is_overridden records the names a settings module or configure set; a typed struct has no such record.
// No Go counterpart: tests/settings_tests/tests.py::IsOverriddenTest.test_module: is_overridden records the names a settings module set; a typed struct has no such record.
// No Go counterpart: tests/settings_tests/tests.py::IsOverriddenTest.test_override: is_overridden of an override_settings; a typed struct has no record of the names set.
// No Go counterpart: tests/settings_tests/tests.py::IsOverriddenTest.test_unevaluated_lazysettings_repr: the repr of LazySettings.
// No Go counterpart: tests/settings_tests/tests.py::IsOverriddenTest.test_evaluated_lazysettings_repr: the repr of LazySettings.
// No Go counterpart: tests/settings_tests/tests.py::IsOverriddenTest.test_usersettingsholder_repr: the repr of UserSettingsHolder.
// No Go counterpart: tests/settings_tests/tests.py::IsOverriddenTest.test_settings_repr: the repr of Settings.
