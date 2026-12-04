package apps_test

import (
	"errors"
	"strings"
	"testing"

	"github.com/oliverhaas/djangogo/apps"
	"github.com/oliverhaas/djangogo/djangotest"
	"github.com/oliverhaas/djangogo/orm"
)

// The tests in this file are ports of Django's tests/apps/tests.py. Django
// installs an app by its dotted path and imports its modules; here an
// installed app is a Go value handed to Registry.Register. The tests of what
// follows from the import (finding the AppConfig class of a module, the
// filesystem path of an app, namespace packages, the model cache, lazy model
// operations, queries during app loading) have no counterpart and are not
// ported.

// myAdmin ports apps.apps.MyAdmin. It owns LogEntry, as django.contrib.admin
// does.
type myAdmin struct{}

// Name returns the dotted name of the app.
func (myAdmin) Name() string { return "django.contrib.admin" }

// VerboseName returns the human-readable name.
func (myAdmin) VerboseName() string { return "Admin sweet admin." }

// Models returns the models of the app.
func (myAdmin) Models() []any { return []any{&LogEntry{}} }

// LogEntry stands in for django.contrib.admin.models.LogEntry.
type LogEntry struct {
	ID         int64
	ObjectRepr string `orm:"max_length=200"`
}

// myAuth ports apps.apps.MyAuth.
type myAuth struct{}

// Name returns the dotted name of the app.
func (myAuth) Name() string { return "django.contrib.auth" }

// Label returns the label that replaces the default "auth".
func (myAuth) Label() string { return "myauth" }

// VerboseName returns the human-readable name.
func (myAuth) VerboseName() string { return "All your password are belong to us." }

// badConfig ports apps.apps.BadConfig: it does not supply the mandatory name.
type badConfig struct{}

// Name returns no name.
func (badConfig) Name() string { return "" }

// noSuchApp ports apps.apps.NoSuchApp.
type noSuchApp struct{}

// Name returns a name that is not the path of an app.
func (noSuchApp) Name() string { return "there is no such app" }

// plainAppsConfig ports apps.apps.PlainAppsConfig. It owns TotallyNormal, the
// model of tests/apps/models.py.
type plainAppsConfig struct{}

// Name returns the app name.
func (plainAppsConfig) Name() string { return "apps" }

// Models returns the models of the app.
func (plainAppsConfig) Models() []any { return []any{&TotallyNormal{}} }

// relabeledAppsConfig ports apps.apps.RelabeledAppsConfig.
type relabeledAppsConfig struct{}

// Name returns the app name.
func (relabeledAppsConfig) Name() string { return "apps" }

// Label returns the label that replaces the default "apps".
func (relabeledAppsConfig) Label() string { return "relabeled" }

// alternativeAppsConfig is the app "apps" of the second registry of
// tests/apps/models.py (new_apps), which holds SoAlternative.
type alternativeAppsConfig struct{}

// Name returns the app name.
func (alternativeAppsConfig) Name() string { return "apps" }

// Models returns the models of the app.
func (alternativeAppsConfig) Models() []any { return []any{&SoAlternative{}} }

// TotallyNormal ports the model of the same name in tests/apps/models.py.
type TotallyNormal struct {
	ID   int64
	Name string `orm:"max_length=255"`
}

// SoAlternative ports the model of the same name in tests/apps/models.py,
// which belongs to a registry of its own.
type SoAlternative struct {
	ID   int64
	Name string `orm:"max_length=255"`
}

// invalidLabelConfig ports the MyAppConfig of test_invalid_label.
type invalidLabelConfig struct{}

// Name returns the app name.
func (invalidLabelConfig) Name() string { return "test_app" }

// Label returns a label that is not an identifier.
func (invalidLabelConfig) Label() string { return "invalid.label" }

// someInstalledApps ports SOME_INSTALLED_APPS: a short list with a variety of
// cases, intentionally not in alphabetical order to check that the order is
// preserved.
func someInstalledApps() []apps.Config {
	return []apps.Config{
		myAdmin{},
		myAuth{},
		plainApp{"django.contrib.contenttypes"},
		plainApp{"django.contrib.sessions"},
		plainApp{"django.contrib.messages"},
		plainApp{"django.contrib.staticfiles"},
	}
}

// someInstalledAppsNames ports SOME_INSTALLED_APPS_NAMES.
var someInstalledAppsNames = []string{
	"django.contrib.admin",
	"django.contrib.auth",
	"django.contrib.contenttypes",
	"django.contrib.sessions",
	"django.contrib.messages",
	"django.contrib.staticfiles",
}

// modelRegistry registers the models of the apps under their labels, as the
// root package does, and returns the model registry (the part of Django's
// apps registry that get_model reads).
func modelRegistry(t *testing.T, reg *apps.Registry) *orm.Registry {
	t.Helper()
	models := orm.NewRegistry()
	for _, app := range reg.Models() {
		for _, m := range app.Models {
			if _, err := models.RegisterApp(app.App, m); err != nil {
				t.Fatalf("RegisterApp(%s): %v", app.App, err)
			}
		}
	}
	return models
}

// assertLookupError asserts that err is the error of a failed app lookup and
// that its message contains msg (assertRaisesMessage(LookupError, msg)).
func assertLookupError(t *testing.T, err error, msg string) {
	t.Helper()
	var le *apps.LookupError
	if !errors.As(err, &le) {
		t.Fatalf("error = %v (%T), want a *apps.LookupError", err, err)
	}
	if !strings.Contains(err.Error(), msg) {
		t.Errorf("message = %q, want it to contain %q", err.Error(), msg)
	}
}

// TestReady tests the ready flag of a registry. Django populates a registry in
// its constructor; a Go registry is ready when Ready has returned, so the flag
// is false before. The ready_event of Django's registry serves its
// autoreloader and has no counterpart.
//
// Ported from Django: tests/apps/tests.py::AppsTests.test_ready
func TestReady(t *testing.T) {
	reg := newRegistry(t, someInstalledApps()...)
	djangotest.AssertEqual(t, reg.IsReady(), false)
	if err := reg.Ready(); err != nil {
		t.Fatalf("Ready: %v", err)
	}
	djangotest.AssertEqual(t, reg.IsReady(), true)

	// A registry without apps (Apps()) becomes ready as well.
	empty := apps.NewRegistry()
	if err := empty.Ready(); err != nil {
		t.Fatalf("Ready of an empty registry: %v", err)
	}
	djangotest.AssertEqual(t, empty.IsReady(), true)
}

// TestBadAppConfig tests an app config that does not supply a name. Django
// names the dotted path of the class in the message; the Go message names the
// type of the config.
//
// Ported from Django: tests/apps/tests.py::AppsTests.test_bad_app_config
func TestBadAppConfig(t *testing.T) {
	err := apps.NewRegistry().Register(badConfig{})
	assertImproperlyConfigured(t, err, "'apps_test.badConfig' must supply a name attribute.")
}

// TestNoSuchApp tests an entry that names no app. Django fails to import such
// an entry, given directly or as the name of an app config. An installed app
// is a Go value here, so the entry that does not exist is a nil config, and
// the name Django cannot import is rejected because its last component is not
// a valid label.
//
// Ported from Django: tests/apps/tests.py::AppsTests.test_no_such_app
func TestNoSuchApp(t *testing.T) {
	if err := apps.NewRegistry().Register(nil); err == nil {
		t.Error("Register(nil) = nil, want an error")
	}
	err := apps.NewRegistry().Register(noSuchApp{})
	assertImproperlyConfigured(t, err, "The app label 'there is no such app' is not a valid Python identifier.")
}

// TestGetAppConfigs tests apps.get_app_configs(), which is Registry.Configs.
//
// Ported from Django: tests/apps/tests.py::AppsTests.test_get_app_configs
func TestGetAppConfigs(t *testing.T) {
	reg := newRegistry(t, someInstalledApps()...)
	djangotest.AssertSequenceEqual(t, configNames(reg.Configs()), someInstalledAppsNames)
	djangotest.AssertSequenceEqual(t, reg.Names(), someInstalledAppsNames)
}

// TestGetAppConfig tests apps.get_app_config(), which is Registry.ByLabel.
//
// Ported from Django: tests/apps/tests.py::AppsTests.test_get_app_config
func TestGetAppConfig(t *testing.T) {
	reg := newRegistry(t, someInstalledApps()...)

	appConfig, err := reg.ByLabel("admin")
	if err != nil {
		t.Fatalf("ByLabel(admin): %v", err)
	}
	djangotest.AssertEqual(t, appConfig.Name(), "django.contrib.admin")

	appConfig, err = reg.ByLabel("staticfiles")
	if err != nil {
		t.Fatalf("ByLabel(staticfiles): %v", err)
	}
	djangotest.AssertEqual(t, appConfig.Name(), "django.contrib.staticfiles")

	_, err = reg.ByLabel("admindocs")
	assertLookupError(t, err, "No installed app with label 'admindocs'.")

	_, err = reg.ByLabel("django.contrib.auth")
	assertLookupError(t, err, "No installed app with label 'django.contrib.auth'. Did you mean 'myauth'")
}

// TestIsInstalled tests apps.is_installed().
//
// Ported from Django: tests/apps/tests.py::AppsTests.test_is_installed
func TestIsInstalled(t *testing.T) {
	reg := newRegistry(t, someInstalledApps()...)
	djangotest.AssertEqual(t, reg.IsInstalled("django.contrib.admin"), true)
	djangotest.AssertEqual(t, reg.IsInstalled("django.contrib.auth"), true)
	djangotest.AssertEqual(t, reg.IsInstalled("django.contrib.staticfiles"), true)
	djangotest.AssertEqual(t, reg.IsInstalled("django.contrib.admindocs"), false)
}

// TestGetModel tests the part of apps.get_model() that the app registry
// decides: the models of an app are handed out under its label, and a model
// registry built from them finds a model by "<label>.<Model>" with a
// case-sensitive label. The lookup itself is orm.Registry.Get, whose model
// name is case-sensitive and which reports a missing model with false, so the
// "loGentrY" and ValueError assertions of the Django test are not ported.
//
// Ported from Django: tests/apps/tests.py::AppsTests.test_get_model
func TestGetModel(t *testing.T) {
	reg := newRegistry(t, someInstalledApps()...)
	djangotest.AssertEqual(t, reg.Models(), []apps.AppModels{{App: "admin", Models: []any{&LogEntry{}}}})

	models := modelRegistry(t, reg)
	model, ok := models.Get("admin.LogEntry")
	if !ok {
		t.Fatal(`Get("admin.LogEntry") found no model`)
	}
	want, _ := models.ModelOf(&LogEntry{})
	djangotest.AssertEqual(t, model, want)

	_, ok = models.Get("admin.LogExit")
	djangotest.AssertEqual(t, ok, false)

	// App label is case-sensitive.
	_, ok = models.Get("Admin.LogEntry")
	djangotest.AssertEqual(t, ok, false)
}

// Ported from Django: tests/apps/tests.py::AppsTests.test_relabeling
func TestRelabeling(t *testing.T) {
	reg := newRegistry(t, relabeledAppsConfig{})
	appConfig, err := reg.ByLabel("relabeled")
	if err != nil {
		t.Fatalf("ByLabel(relabeled): %v", err)
	}
	djangotest.AssertEqual(t, appConfig.Name(), "apps")
}

// Ported from Django: tests/apps/tests.py::AppsTests.test_duplicate_labels
func TestDuplicateLabels(t *testing.T) {
	err := registerAll(apps.NewRegistry(), plainAppsConfig{}, plainApp{"apps"})
	assertImproperlyConfigured(t, err, "Application labels aren't unique")
	assertImproperlyConfigured(t, err, "Application labels aren't unique, duplicates: apps")
}

// Ported from Django: tests/apps/tests.py::AppsTests.test_duplicate_names
func TestDuplicateNames(t *testing.T) {
	err := registerAll(apps.NewRegistry(), relabeledAppsConfig{}, plainApp{"apps"})
	assertImproperlyConfigured(t, err, "Application names aren't unique")
	assertImproperlyConfigured(t, err, "Application names aren't unique, duplicates: apps")
}

// TestModelsPy tests that the models of an app are loaded into the registry
// the app is installed in and into no other: TotallyNormal belongs to the app
// "apps" of one registry, SoAlternative to the app "apps" of a second one
// (new_apps in tests/apps/models.py).
//
// Ported from Django: tests/apps/tests.py::AppsTests.test_models_py
func TestModelsPy(t *testing.T) {
	mainModels := modelRegistry(t, newRegistry(t, plainAppsConfig{}))
	newModels := modelRegistry(t, newRegistry(t, alternativeAppsConfig{}))

	model, ok := mainModels.Get("apps.TotallyNormal")
	if !ok {
		t.Fatal(`Get("apps.TotallyNormal") found no model`)
	}
	want, _ := mainModels.ModelOf(&TotallyNormal{})
	djangotest.AssertEqual(t, model, want)
	_, ok = mainModels.Get("apps.SoAlternative")
	djangotest.AssertEqual(t, ok, false)

	_, ok = newModels.Get("apps.TotallyNormal")
	djangotest.AssertEqual(t, ok, false)
	model, ok = newModels.Get("apps.SoAlternative")
	if !ok {
		t.Fatal(`Get("apps.SoAlternative") found no model`)
	}
	want, _ = newModels.ModelOf(&SoAlternative{})
	djangotest.AssertEqual(t, model, want)
}

// TestInvalidLabel tests a label that is not an identifier. Django validates
// the label when the AppConfig is instantiated; a Go config is validated when
// it is registered.
//
// Ported from Django: tests/apps/tests.py::AppConfigTests.test_invalid_label
func TestInvalidLabel(t *testing.T) {
	msg := "The app label 'invalid.label' is not a valid Python identifier."
	err := apps.NewRegistry().Register(invalidLabelConfig{})
	assertImproperlyConfigured(t, err, msg)
}

// SouthPonies is the model that test_dynamic_load and test_model_clash build
// at run time.
type SouthPonies struct {
	ID   int64
	Name string `orm:"max_length=255"`
}

// TestDynamicLoad tests that a model registered in a registry of its own goes
// into that registry and leaves the models of the main one alone.
//
// Ported from Django: tests/apps/tests.py::AppsTests.test_dynamic_load
// Go: Django builds the model class at run time; here it is a struct type of
// the test, registered in a second registry.
func TestDynamicLoad(t *testing.T) {
	mainModels := modelRegistry(t, newRegistry(t, plainAppsConfig{}))
	oldModels := mainModels.AppModels("apps")

	newModels := orm.NewRegistry()
	tempModel, err := newModels.RegisterApp("apps", &SouthPonies{})
	if err != nil {
		t.Fatalf("RegisterApp: %v", err)
	}

	djangotest.AssertEqual(t, mainModels.AppModels("apps"), oldModels)
	if _, err := mainModels.GetModel("apps.SouthPonies"); !errors.Is(err, orm.ErrModelNotFound) {
		t.Errorf("GetModel on the main registry: err = %v, want ErrModelNotFound", err)
	}
	got, err := newModels.GetModel("apps.SouthPonies")
	if err != nil {
		t.Fatalf("GetModel: %v", err)
	}
	djangotest.AssertEqual(t, got, tempModel)
}

// TestModelClash tests two models with the same name in one app.
//
// Ported from Django: tests/apps/tests.py::AppsTests.test_model_clash
// Go: registering the same type again is an error, where Django warns that a
// module was reloaded. The models clash by their lowercased names, as in
// Django, so a name that differs only in case clashes too.
func TestModelClash(t *testing.T) {
	newModels := orm.NewRegistry()
	if _, err := newModels.RegisterApp("apps", &SouthPonies{}); err != nil {
		t.Fatalf("RegisterApp: %v", err)
	}

	_, err := newModels.RegisterApp("apps", &SouthPonies{})
	if err == nil || err.Error() != "orm: model apps.SouthPonies already registered" {
		t.Errorf("same type: err = %v, want already registered", err)
	}

	// The type of another package in Django's test.
	type SouthPonies struct{ ID int64 }
	_, err = newModels.RegisterApp("apps", &SouthPonies{})
	if err == nil || !strings.Contains(err.Error(), "Conflicting 'southponies' models in application 'apps':") {
		t.Errorf("other type: err = %v, want a conflict", err)
	}

	type Southponies struct{ ID int64 }
	_, err = newModels.RegisterApp("apps", &Southponies{})
	if err == nil || !strings.Contains(err.Error(), "Conflicting 'southponies' models in application 'apps':") {
		t.Errorf("name in another case: err = %v, want a conflict", err)
	}

	// Another app has a model of that name of its own.
	if _, err := newModels.RegisterApp("other", &SouthPonies{}); err != nil {
		t.Errorf("RegisterApp(other): %v", err)
	}
}

// No Go counterpart: tests/apps/tests.py::AppsTests.test_singleton_main: a registry is a value, and a program holds as many as it builds.
// No Go counterpart: tests/apps/tests.py::AppsTests.test_clear_cache: the registry builds no caches from imported modules, so there is nothing to clear.
// No Go counterpart: tests/apps/tests.py::AppsTests.test_models_not_loaded: the models are registered explicitly before use, not imported while the registry populates.
// No Go counterpart: tests/apps/tests.py::AppsTests.test_lazy_model_operation: a relation names its target by a label that Registry.Resolve resolves once all models are registered; there are no pending operations to run.
//
// The tests below find the AppConfig class in the module of a dotted path,
// which is Python import machinery; an installed app here is a Go value.
//
// No Go counterpart: tests/apps/tests.py::AppsTests.test_not_an_app_config: import machinery (the class at a dotted path).
// No Go counterpart: tests/apps/tests.py::AppsTests.test_no_such_app_config: import machinery (a module without the named class).
// No Go counterpart: tests/apps/tests.py::AppsTests.test_no_such_app_config_with_choices: import machinery (the AppConfig classes of a module).
// No Go counterpart: tests/apps/tests.py::AppsTests.test_no_config_app: import machinery (the default AppConfig of a module).
// No Go counterpart: tests/apps/tests.py::AppsTests.test_one_config_app: import machinery (the one AppConfig of a module).
// No Go counterpart: tests/apps/tests.py::AppsTests.test_two_configs_app: import machinery (two AppConfig classes in a module).
// No Go counterpart: tests/apps/tests.py::AppsTests.test_two_default_configs_app: import machinery (two AppConfig classes marked default).
// No Go counterpart: tests/apps/tests.py::AppsTests.test_two_configs_one_default_app: import machinery (the AppConfig class marked default).
// No Go counterpart: tests/apps/tests.py::AppsTests.test_import_exception_is_not_masked: import machinery (an ImportError inside the apps module).
// No Go counterpart: tests/apps/tests.py::AppsTests.test_get_containing_app_config_apps_not_ready: get_containing_app_config maps a Python module to its app; there are no modules.
//
// The tests below set the filesystem path of an app from its module; an app
// here has no path, its templates and static files are embedded file systems.
//
// No Go counterpart: tests/apps/tests.py::AppConfigTests.test_path_set_explicitly: no app path.
// No Go counterpart: tests/apps/tests.py::AppConfigTests.test_explicit_path_overrides: no app path.
// No Go counterpart: tests/apps/tests.py::AppConfigTests.test_dunder_path: no app path (__path__).
// No Go counterpart: tests/apps/tests.py::AppConfigTests.test_no_dunder_path_fallback_to_dunder_file: no app path (__file__).
// No Go counterpart: tests/apps/tests.py::AppConfigTests.test_empty_dunder_path_fallback_to_dunder_file: no app path (__file__).
// No Go counterpart: tests/apps/tests.py::AppConfigTests.test_multiple_dunder_path_fallback_to_dunder_file: no app path (__file__).
// No Go counterpart: tests/apps/tests.py::AppConfigTests.test_no_dunder_path_or_dunder_file: no app path.
// No Go counterpart: tests/apps/tests.py::AppConfigTests.test_empty_dunder_path_no_dunder_file: no app path.
// No Go counterpart: tests/apps/tests.py::AppConfigTests.test_multiple_dunder_path_no_dunder_file: no app path.
// No Go counterpart: tests/apps/tests.py::AppConfigTests.test_duplicate_dunder_path_no_dunder_file: no app path.
// No Go counterpart: tests/apps/tests.py::NamespacePackageAppTests.test_single_path: namespace packages are Python import machinery.
// No Go counterpart: tests/apps/tests.py::NamespacePackageAppTests.test_multiple_paths: namespace packages are Python import machinery.
// No Go counterpart: tests/apps/tests.py::NamespacePackageAppTests.test_multiple_paths_explicit_path: namespace packages are Python import machinery.
//
// No Go counterpart: tests/apps/tests.py::AppConfigTests.test_repr: the repr of Django's AppConfig class; a Config here is a type of the app, which formats itself.
// No Go counterpart: tests/apps/tests.py::AppConfigTests.test_app_default_auto_field: a model declares its primary key as a field of its struct, whose Go type picks the auto field; there is no default_auto_field.
// No Go counterpart: tests/apps/tests.py::AppConfigTests.test_default_auto_field_setting: a model declares its primary key as a field of its struct; DEFAULT_AUTO_FIELD has nothing to choose.
//
// The tests below check Django's warning about queries in AppConfig.ready,
// given because the test database is not set up while the apps load; a
// Ready hook here runs after the databases are open.
//
// No Go counterpart: tests/apps/tests.py::QueryPerformingAppTests.test_query_default_database_using_model: no queries during app loading.
// No Go counterpart: tests/apps/tests.py::QueryPerformingAppTests.test_query_other_database_using_model: no queries during app loading.
// No Go counterpart: tests/apps/tests.py::QueryPerformingAppTests.test_query_default_database_using_cursor: no queries during app loading.
// No Go counterpart: tests/apps/tests.py::QueryPerformingAppTests.test_query_other_database_using_cursor: no queries during app loading.
// No Go counterpart: tests/apps/tests.py::QueryPerformingAppTests.test_query_many_default_database_using_cursor: no queries during app loading.
// No Go counterpart: tests/apps/tests.py::QueryPerformingAppTests.test_query_many_other_database_using_cursor: no queries during app loading.
// No Go counterpart: tests/apps/tests.py::QueryPerformingAppTests.test_query_default_database_using_stored_procedure: no queries during app loading.
// No Go counterpart: tests/apps/tests.py::QueryPerformingAppTests.test_query_other_database_using_stored_procedure: no queries during app loading.
