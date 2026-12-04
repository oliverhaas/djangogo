package djangogo_test

import (
	"bytes"
	"flag"
	"fmt"
	"testing"

	"github.com/oliverhaas/djangogo"
	"github.com/oliverhaas/djangogo/admin"
	"github.com/oliverhaas/djangogo/apps"
	"github.com/oliverhaas/djangogo/auth"
	"github.com/oliverhaas/djangogo/checks"
	"github.com/oliverhaas/djangogo/conf"
	"github.com/oliverhaas/djangogo/contenttypes"
	"github.com/oliverhaas/djangogo/djangotest"
	"github.com/oliverhaas/djangogo/manage"
	"github.com/oliverhaas/djangogo/orm"
	"github.com/oliverhaas/djangogo/sessions"
	"github.com/oliverhaas/djangogo/sites"
)

// The tests in this file port the Manage* classes of Django's
// tests/admin_scripts/tests.py and the tests of that file that need an
// application. Django writes a settings module and runs manage.py in a
// subprocess. The counterpart of manage.py is the main function of a new
// project (main.go of the project template): it builds the settings in Go,
// overlays the DJANGOGO_ environment variables, builds the application with
// the apps compiled into it and runs the command line. runManage does the
// same in process.
//
// A settings module named with --settings or DJANGO_SETTINGS_MODULE has no
// counterpart: the settings are Go code of the main package. The tests "with
// environment" are ported with settings that take their secret key from the
// environment, and the tests "with bad environment" with a malformed
// environment variable.

// No Go counterpart: tests/admin_scripts/tests.py::ManageNoSettings.test_builtin_with_bad_settings: the main function of a project has no --settings option.
// No Go counterpart: tests/admin_scripts/tests.py::ManageDefaultSettings.test_builtin_with_settings: the main function of a project has no --settings option.
// No Go counterpart: tests/admin_scripts/tests.py::ManageDefaultSettings.test_builtin_with_bad_settings: the main function of a project has no --settings option.
// No Go counterpart: tests/admin_scripts/tests.py::ManageDefaultSettings.test_custom_command_with_settings: the main function of a project has no --settings option.
// No Go counterpart: tests/admin_scripts/tests.py::ManageFullPathDefaultSettings.test_builtin_with_settings: the main function of a project has no --settings option.
// No Go counterpart: tests/admin_scripts/tests.py::ManageFullPathDefaultSettings.test_builtin_with_bad_settings: the main function of a project has no --settings option.
// No Go counterpart: tests/admin_scripts/tests.py::ManageFullPathDefaultSettings.test_custom_command_with_settings: the main function of a project has no --settings option.
// No Go counterpart: tests/admin_scripts/tests.py::ManageMinimalSettings.test_builtin_with_settings: the main function of a project has no --settings option.
// No Go counterpart: tests/admin_scripts/tests.py::ManageMinimalSettings.test_builtin_with_bad_settings: the main function of a project has no --settings option.
// No Go counterpart: tests/admin_scripts/tests.py::ManageMinimalSettings.test_custom_command_with_settings: the main function of a project has no --settings option.
// No Go counterpart: tests/admin_scripts/tests.py::ManageAlternateSettings.test_builtin_with_settings: the main function of a project has no --settings option.
// No Go counterpart: tests/admin_scripts/tests.py::ManageAlternateSettings.test_builtin_with_bad_settings: the main function of a project has no --settings option.
// No Go counterpart: tests/admin_scripts/tests.py::ManageAlternateSettings.test_custom_command_with_settings: the main function of a project has no --settings option.
// No Go counterpart: tests/admin_scripts/tests.py::ManageMultipleSettings.test_builtin_with_settings: the main function of a project has no --settings option.
// No Go counterpart: tests/admin_scripts/tests.py::ManageMultipleSettings.test_builtin_with_bad_settings: the main function of a project has no --settings option.
// No Go counterpart: tests/admin_scripts/tests.py::ManageMultipleSettings.test_custom_command_with_settings: the main function of a project has no --settings option.
// No Go counterpart: tests/admin_scripts/tests.py::ManageSettingsWithSettingsErrors.test_import_error: an import of a missing package in the settings code is a compile error of the main package.
// No Go counterpart: tests/admin_scripts/tests.py::ManageSettingsWithSettingsErrors.test_attribute_error: the AttributeError of Python code in a settings module; Go settings code that reads a missing field does not compile.
// No Go counterpart: tests/admin_scripts/tests.py::ManageSettingsWithSettingsErrors.test_key_error: the KeyError of Python code in a settings module; a Go map gives the zero value for a missing key.
// No Go counterpart: tests/admin_scripts/tests.py::ManageSettingsWithSettingsErrors.test_help: the main function of a project stops when its settings fail and lists no commands; there is no help of the core commands without settings.
// No Go counterpart: tests/admin_scripts/tests.py::ManageCheck.test_nonexistent_app: an installed app is a Go value given to djangogo.New; a missing package is a compile error.
// No Go counterpart: tests/admin_scripts/tests.py::ManageCheck.test_broken_app: the ImportError of a models module; a Go app whose models do not build is a compile error.
// TODO-PORT: tests/admin_scripts/tests.py::ManageTestserver.test_testserver_handle_params: djangogo has no testserver command. Django's create_test_db points the one connection of the process at the test database; an Application opens its databases in New and the apps keep the *orm.DB from Wire, so a command cannot move it to another database. testserver needs a second Application from the same app configs or a run of the program again with the test DSN, and Django's test database name (TEST NAME: shared in-memory SQLite, test_<name> on PostgreSQL).
// TODO-PORT: tests/admin_scripts/tests.py::ManageTestserver.test_params_to_runserver: see ManageTestserver.test_testserver_handle_params.

// settingsFunc builds the settings of a project, the settings function of
// the project template (Django's settings.py).
type settingsFunc func() (conf.Settings, error)

// projectSettings is the settings.py of Django's write_settings: the
// defaults, a secret key and the DJANGOGO_ environment variables over both,
// as the settings function of a new project builds them.
func projectSettings() (conf.Settings, error) {
	s := conf.Defaults()
	s.SecretKey = "django_tests_secret_key"
	s.Debug = true
	err := s.ApplyEnv("DJANGOGO_")
	return s, err
}

// environmentSettings are settings that only the environment completes: the
// secret key comes from DJANGOGO_SECRET_KEY, as Django's settings come from
// the module that DJANGO_SETTINGS_MODULE names.
func environmentSettings() (conf.Settings, error) {
	s := conf.Defaults()
	err := s.ApplyEnv("DJANGOGO_")
	return s, err
}

// noSettings is a project whose settings function sets nothing, the
// counterpart of a project without settings.py.
func noSettings() (conf.Settings, error) { return conf.Settings{}, nil }

// runManage runs args as the main function of a new project does and returns
// stdout and stderr, Django's run_manage. It prints an error of the settings
// or of djangogo.New to stderr and runs no command then, as the main
// function does.
func runManage(t *testing.T, settings settingsFunc, configs []apps.Config, args ...string) (out, errOut string) {
	t.Helper()
	var o, e bytes.Buffer
	s, err := settings()
	if err != nil {
		_, _ = fmt.Fprintln(&e, err)
		return o.String(), e.String()
	}
	app, err := djangogo.New(s, configs...)
	if err != nil {
		_, _ = fmt.Fprintln(&e, err)
		return o.String(), e.String()
	}
	defer func() { _ = app.Close() }()
	app.Commands.Prog = "manage.py"
	app.Out, app.Err = &o, &e
	app.Run(args)
	return o.String(), e.String()
}

// asNoargsCommand ports noargs_command.py of tests/admin_scripts: a command
// without arguments that prints its options. It has none: the registry keeps
// the common options --no-color and --force-color to itself.
type asNoargsCommand struct{ manage.Base }

func (*asNoargsCommand) Name() string           { return "noargs_command" }
func (*asNoargsCommand) Help() string           { return "Test No-args commands" }
func (*asNoargsCommand) SkipSystemChecks() bool { return true }
func (*asNoargsCommand) Flags(_ *flag.FlagSet)  {}

func (c *asNoargsCommand) Run([]string) error {
	_, err := fmt.Fprintln(c.Stdout(), "EXECUTE: noargs_command options=[]")
	return err
}

// asAppCommand ports app_command.py of tests/admin_scripts, an AppCommand.
// djangogo has no AppCommand type; the command does what AppCommand.handle
// does: it looks up every label first and then handles one app after the
// other.
type asAppCommand struct {
	manage.Base
	// registry holds the installed apps; the test sets it after New.
	registry *apps.Registry
}

func (*asAppCommand) Name() string           { return "app_command" }
func (*asAppCommand) Help() string           { return "Test Application-based commands" }
func (*asAppCommand) Usage() string          { return "app_label [app_label ...]" }
func (*asAppCommand) SkipSystemChecks() bool { return true }
func (*asAppCommand) Flags(_ *flag.FlagSet)  {}

func (c *asAppCommand) Run(labels []string) error {
	if len(labels) == 0 {
		return &manage.UsageError{Msg: "Enter at least one application label."}
	}
	configs := make([]apps.Config, 0, len(labels))
	for _, label := range labels {
		config, err := c.registry.ByLabel(label)
		if err != nil {
			// Go: Django formats "%s. Are you sure", which doubles the
			// period that ends the error of the lookup.
			return manage.Errorf("%s Are you sure your INSTALLED_APPS setting is correct?", err)
		}
		configs = append(configs, config)
	}
	for _, config := range configs {
		if _, err := fmt.Fprintf(c.Stdout(), "EXECUTE:AppCommand name=%s, options=[]\n", config.Name()); err != nil {
			return err
		}
	}
	return nil
}

// adminScriptsApp is the admin_scripts app of Django's tests with the
// commands of its management/commands package.
type adminScriptsApp struct {
	appCommand *asAppCommand
}

func (adminScriptsApp) Name() string { return "admin_scripts" }

func (a adminScriptsApp) Commands() []manage.Command {
	commands := []manage.Command{&asNoargsCommand{}}
	if a.appCommand != nil {
		commands = append(commands, a.appCommand)
	}
	return commands
}

// defaultApps are the INSTALLED_APPS of Django's write_settings.
func defaultApps() []apps.Config {
	return []apps.Config{auth.App{}, contenttypes.App{}, adminScriptsApp{}}
}

// minimalApps are the INSTALLED_APPS of the minimal settings, without
// admin_scripts.
func minimalApps() []apps.Config {
	return []apps.Config{auth.App{}, contenttypes.App{}}
}

// systemCheckMsg is Django's SYSTEM_CHECK_MSG.
const systemCheckMsg = "System check identified no issues"

// TestManageNoSettings: commands fail with an error when the project has no
// settings.
//
// Go: a project without settings is one whose settings function sets
// nothing. djangogo.New refuses the empty SECRET_KEY, where Django cannot
// import the settings module.
//
// Ported from Django: tests/admin_scripts/tests.py::ManageNoSettings.test_builtin_command
// Ported from Django: tests/admin_scripts/tests.py::ManageAlternateSettings.test_builtin_command
// Ported from Django: tests/admin_scripts/tests.py::ManageAlternateSettings.test_custom_command
func TestManageNoSettings(t *testing.T) {
	for _, args := range [][]string{{"check", "admin_scripts"}, {"noargs_command"}} {
		out, errOut := runManage(t, noSettings, defaultApps(), args...)
		assertNoOutput(t, out)
		assertIn(t, errOut, "The SECRET_KEY setting must not be empty.")
	}
}

// TestManageBuiltinWithBadEnvironment: commands fail with an error naming
// the variable when the environment holds a malformed setting.
//
// Go: Django names a settings module that does not exist in
// DJANGO_SETTINGS_MODULE. Here a DJANGOGO_ variable cannot be parsed, so the
// settings function of the project fails before any command runs.
//
// Ported from Django: tests/admin_scripts/tests.py::ManageNoSettings.test_builtin_with_bad_environment
// Ported from Django: tests/admin_scripts/tests.py::ManageDefaultSettings.test_builtin_with_bad_environment
// Ported from Django: tests/admin_scripts/tests.py::ManageFullPathDefaultSettings.test_builtin_with_bad_environment
// Ported from Django: tests/admin_scripts/tests.py::ManageMinimalSettings.test_builtin_with_bad_environment
// Ported from Django: tests/admin_scripts/tests.py::ManageAlternateSettings.test_builtin_with_bad_environment
// Ported from Django: tests/admin_scripts/tests.py::ManageMultipleSettings.test_builtin_with_bad_environment
func TestManageBuiltinWithBadEnvironment(t *testing.T) {
	t.Setenv("DJANGOGO_DEBUG", "maybe")

	out, errOut := runManage(t, projectSettings, defaultApps(), "check", "admin_scripts")

	assertNoOutput(t, out)
	assertIn(t, errOut, `DJANGOGO_DEBUG: invalid boolean "maybe"`)
}

// TestManageDefaultSettingsBuiltinCommand: built-in commands succeed with
// the settings of the project.
//
// Go: the settings of a project are always given in full, so the default
// and the full path settings are the same case.
//
// Ported from Django: tests/admin_scripts/tests.py::ManageDefaultSettings.test_builtin_command
// Ported from Django: tests/admin_scripts/tests.py::ManageFullPathDefaultSettings.test_builtin_command
func TestManageDefaultSettingsBuiltinCommand(t *testing.T) {
	out, errOut := runManage(t, projectSettings, defaultApps(), "check", "admin_scripts")

	assertNoOutput(t, errOut)
	assertIn(t, out, systemCheckMsg)
}

// TestManageBuiltinWithEnvironment: built-in commands succeed with settings
// that the environment completes.
//
// Ported from Django: tests/admin_scripts/tests.py::ManageDefaultSettings.test_builtin_with_environment
// Ported from Django: tests/admin_scripts/tests.py::ManageFullPathDefaultSettings.test_builtin_with_environment
// Ported from Django: tests/admin_scripts/tests.py::ManageAlternateSettings.test_builtin_with_environment
// Ported from Django: tests/admin_scripts/tests.py::ManageMultipleSettings.test_builtin_with_environment
func TestManageBuiltinWithEnvironment(t *testing.T) {
	t.Setenv("DJANGOGO_SECRET_KEY", "alternate_secret_key")

	out, errOut := runManage(t, environmentSettings, defaultApps(), "check", "admin_scripts")

	assertNoOutput(t, errOut)
	assertIn(t, out, systemCheckMsg)
}

// TestManageDefaultSettingsCustomCommand: the commands of an installed app
// run with the settings of the project.
//
// Ported from Django: tests/admin_scripts/tests.py::ManageDefaultSettings.test_custom_command
// Ported from Django: tests/admin_scripts/tests.py::ManageFullPathDefaultSettings.test_custom_command
func TestManageDefaultSettingsCustomCommand(t *testing.T) {
	out, errOut := runManage(t, projectSettings, defaultApps(), "noargs_command")

	assertNoOutput(t, errOut)
	assertIn(t, out, "EXECUTE: noargs_command")
}

// TestManageCustomCommandWithEnvironment: the commands of an installed app
// run with settings that the environment completes.
//
// Go: the output has no options, where Django lists the defaults of the
// common options and ('settings', None).
//
// Ported from Django: tests/admin_scripts/tests.py::ManageDefaultSettings.test_custom_command_with_environment
// Ported from Django: tests/admin_scripts/tests.py::ManageFullPathDefaultSettings.test_custom_command_with_environment
// Ported from Django: tests/admin_scripts/tests.py::ManageAlternateSettings.test_custom_command_with_environment
// Ported from Django: tests/admin_scripts/tests.py::ManageMultipleSettings.test_custom_command_with_environment
func TestManageCustomCommandWithEnvironment(t *testing.T) {
	t.Setenv("DJANGOGO_SECRET_KEY", "alternate_secret_key")

	out, errOut := runManage(t, environmentSettings, defaultApps(), "noargs_command")

	assertNoOutput(t, errOut)
	assertIn(t, out, "EXECUTE: noargs_command options=[]")
}

// TestManageCustomCommandOutputColor: the color of the output of a custom
// command can be turned off with --no-color.
//
// Go: the command lists no options, where Django shows ('no_color', True);
// the registry applies the option to the style of the command. The main
// function of a project has no --settings option, so the environment
// completes the settings.
//
// Ported from Django: tests/admin_scripts/tests.py::ManageAlternateSettings.test_custom_command_output_color
func TestManageCustomCommandOutputColor(t *testing.T) {
	t.Setenv("DJANGOGO_SECRET_KEY", "alternate_secret_key")

	out, errOut := runManage(t, environmentSettings, defaultApps(), "noargs_command", "--no-color")

	assertNoOutput(t, errOut)
	assertIn(t, out, "EXECUTE: noargs_command options=[]")
}

// TestManageMinimalSettingsBuiltinCommand: a built-in command fails for an
// app that is not installed.
//
// Ported from Django: tests/admin_scripts/tests.py::ManageMinimalSettings.test_builtin_command
// Ported from Django: tests/admin_scripts/tests.py::ManageMinimalSettings.test_builtin_with_environment
// Ported from Django: tests/admin_scripts/tests.py::ManageMultipleSettings.test_builtin_command
func TestManageMinimalSettingsBuiltinCommand(t *testing.T) {
	out, errOut := runManage(t, projectSettings, minimalApps(), "check", "admin_scripts")
	assertNoOutput(t, out)
	assertIn(t, errOut, "No installed app with label 'admin_scripts'.")

	t.Setenv("DJANGOGO_SECRET_KEY", "alternate_secret_key")
	out, errOut = runManage(t, environmentSettings, minimalApps(), "check", "admin_scripts")
	assertNoOutput(t, out)
	assertIn(t, errOut, "No installed app with label 'admin_scripts'.")
}

// TestManageMinimalSettingsCustomCommand: the commands of an app that is not
// installed are unknown.
//
// Ported from Django: tests/admin_scripts/tests.py::ManageMinimalSettings.test_custom_command
// Ported from Django: tests/admin_scripts/tests.py::ManageMinimalSettings.test_custom_command_with_environment
// Ported from Django: tests/admin_scripts/tests.py::ManageMultipleSettings.test_custom_command
func TestManageMinimalSettingsCustomCommand(t *testing.T) {
	out, errOut := runManage(t, projectSettings, minimalApps(), "noargs_command")
	assertNoOutput(t, out)
	assertIn(t, errOut, "Unknown command: 'noargs_command'")

	t.Setenv("DJANGOGO_SECRET_KEY", "alternate_secret_key")
	out, errOut = runManage(t, environmentSettings, minimalApps(), "noargs_command")
	assertNoOutput(t, out)
	assertIn(t, errOut, "Unknown command: 'noargs_command'")
}

// ComplexAppBar is the Bar model of complex_app in tests/admin_scripts.
type ComplexAppBar struct {
	ID   int64
	Name string `orm:"max_length=5"`
}

// ComplexAppFoo is the Foo model of complex_app in tests/admin_scripts.
type ComplexAppFoo struct {
	ID   int64
	Name string `orm:"max_length=5"`
}

// complexApp is complex_app of tests/admin_scripts, an app whose models
// live in a package of several modules.
type complexApp struct{}

func (complexApp) Name() string  { return "complex_app" }
func (complexApp) Models() []any { return []any{&ComplexAppBar{}, &ComplexAppFoo{}} }

// simpleApp is simple_app of tests/admin_scripts, whose models module
// imports a model of complex_app.
type simpleApp struct{}

func (simpleApp) Name() string { return "simple_app" }

// TestManageCheckComplexApp: check validates a project of several apps with
// the contrib apps.
//
// Go: Django checks that nested calls to load_app raise no ImportError. A Go
// app is a value; the test keeps the set of apps and the exact output. The
// project has no messages app, since djangogo's messages framework is no
// app.
//
// Ported from Django: tests/admin_scripts/tests.py::ManageCheck.test_complex_app
func TestManageCheckComplexApp(t *testing.T) {
	out, errOut := runManage(t, projectSettings, []apps.Config{
		complexApp{}, simpleApp{}, admin.App{}, auth.App{}, contenttypes.App{}, sessions.App{},
	}, "check")

	assertNoOutput(t, errOut)
	djangotest.AssertEqual(t, out, "System check identified no issues (0 silenced).\n")
}

// UserProfile is the model of app_with_import in tests/admin_scripts: its
// primary key is a one-to-one relation to the user model of auth.
type UserProfile struct {
	User orm.O2O[auth.User] `orm:"pk;on_delete=cascade"`
}

// appWithImport is app_with_import of tests/admin_scripts.
type appWithImport struct{}

func (appWithImport) Name() string  { return "app_with_import" }
func (appWithImport) Models() []any { return []any{&UserProfile{}} }

// TestManageCheckAppWithImport: check accepts a model related to a model of
// another app.
//
// Go: Django's regression is about importing a model whose base class has an
// abstract base; Go has no import order of models. The test keeps the apps
// and the exact output.
//
// Ported from Django: tests/admin_scripts/tests.py::ManageCheck.test_app_with_import
func TestManageCheckAppWithImport(t *testing.T) {
	out, errOut := runManage(t, projectSettings, []apps.Config{
		appWithImport{}, auth.App{}, contenttypes.App{}, sites.App{},
	}, "check")

	assertNoOutput(t, errOut)
	djangotest.AssertEqual(t, out, "System check identified no issues (0 silenced).\n")
}

// appRaisingMessages is app_raising_messages of tests/admin_scripts. Django
// returns the messages from the check method of a model; here the app
// provides a check that returns them.
type appRaisingMessages struct{}

func (appRaisingMessages) Name() string { return "app_raising_messages" }

func (appRaisingMessages) Checks() []checks.Check {
	return []checks.Check{{Run: func(*checks.Context) []checks.Message {
		return []checks.Message{
			checks.Warning("First warning", checks.Hint("Hint"), checks.Obj("obj")),
			checks.Warning("Second warning", checks.Obj("a")),
			checks.Error("An error", checks.Hint("Error hint")),
		}
	}}}
}

// TestManageCheckOutputFormat: the messages are sorted by level and by text.
//
// Ported from Django: tests/admin_scripts/tests.py::ManageCheck.test_output_format
func TestManageCheckOutputFormat(t *testing.T) {
	out, errOut := runManage(t, projectSettings, []apps.Config{
		appRaisingMessages{}, auth.App{}, contenttypes.App{},
	}, "check")

	djangotest.AssertEqual(t, errOut, ""+
		"SystemCheckError: System check identified some issues:\n"+
		"\n"+
		"ERRORS:\n"+
		"?: An error\n"+
		"\tHINT: Error hint\n"+
		"\n"+
		"WARNINGS:\n"+
		"a: Second warning\n"+
		"obj: First warning\n"+
		"\tHINT: Hint\n"+
		"\n"+
		"System check identified 3 issues (0 silenced).\n")
	assertNoOutput(t, out)
}

// appRaisingWarning is app_raising_warning of tests/admin_scripts, with
// the message as the check of the app.
type appRaisingWarning struct{}

func (appRaisingWarning) Name() string { return "app_raising_warning" }

func (appRaisingWarning) Checks() []checks.Check {
	return []checks.Check{{Run: func(*checks.Context) []checks.Message {
		return []checks.Message{checks.Warning("A warning")}
	}}}
}

// TestManageCheckWarningDoesNotHalt: warnings alone do not fail check, so
// the report has no "SystemCheckError: " prefix.
//
// Ported from Django: tests/admin_scripts/tests.py::ManageCheck.test_warning_does_not_halt
func TestManageCheckWarningDoesNotHalt(t *testing.T) {
	out, errOut := runManage(t, projectSettings, []apps.Config{
		appRaisingWarning{}, auth.App{}, contenttypes.App{},
	}, "check")

	djangotest.AssertEqual(t, errOut, ""+
		"System check identified some issues:\n"+
		"\n"+
		"WARNINGS:\n"+
		"?: A warning\n"+
		"\n"+
		"System check identified 1 issue (0 silenced).\n")
	assertNoOutput(t, out)
}

// TestManageRunserverHelpSuppressedOptions: the help of runserver has no
// --verbosity and no --traceback.
//
// Go: Django checks that the common --settings stays; djangogo has no
// --settings, so the test checks the common --skip-checks and --no-color.
//
// Ported from Django: tests/admin_scripts/tests.py::ManageRunserverHelpOutput.test_suppressed_options
func TestManageRunserverHelpSuppressedOptions(t *testing.T) {
	out, _ := runManage(t, projectSettings, defaultApps(), "runserver", "--help")

	assertNotIn(t, out, "--verbosity")
	assertNotIn(t, out, "--trackback")
	assertIn(t, out, "--skip-checks")
	assertIn(t, out, "--no-color")
}

// runAppCommand runs app_command with args in a project with the default
// apps and returns stdout and stderr.
func runAppCommand(t *testing.T, args ...string) (out, errOut string) {
	t.Helper()
	command := &asAppCommand{}
	app, err := djangogo.New(conf.Settings{SecretKey: "k"},
		auth.App{}, contenttypes.App{}, adminScriptsApp{appCommand: command})
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = app.Close() })
	command.registry = app.Apps
	var o, e bytes.Buffer
	app.Commands.Prog = "manage.py"
	app.Out, app.Err = &o, &e
	app.Run(append([]string{"app_command"}, args...))
	return o.String(), e.String()
}

// TestAppCommand: an app command runs for one app label.
//
// Go: the name of an app is what its Name method returns, "auth" for
// auth.App, where Django prints django.contrib.auth; there are no common
// options to list.
//
// Ported from Django: tests/admin_scripts/tests.py::CommandTypes.test_app_command
func TestAppCommand(t *testing.T) {
	out, errOut := runAppCommand(t, "auth")

	assertNoOutput(t, errOut)
	assertIn(t, out, "EXECUTE:AppCommand name=auth, options=")
	assertIn(t, out, ", options=[]")
}

// TestAppCommandNoApps: an app command needs at least one label.
//
// Ported from Django: tests/admin_scripts/tests.py::CommandTypes.test_app_command_no_apps
func TestAppCommandNoApps(t *testing.T) {
	_, errOut := runAppCommand(t)

	assertIn(t, errOut, "error: Enter at least one application label.")
}

// TestAppCommandMultipleApps: an app command runs once for each label.
//
// Ported from Django: tests/admin_scripts/tests.py::CommandTypes.test_app_command_multiple_apps
func TestAppCommandMultipleApps(t *testing.T) {
	out, errOut := runAppCommand(t, "auth", "contenttypes")

	assertNoOutput(t, errOut)
	assertIn(t, out, "EXECUTE:AppCommand name=auth, options=[]")
	assertIn(t, out, "EXECUTE:AppCommand name=contenttypes, options=[]")
}

// TestAppCommandInvalidAppLabel: an app command fails for a label that names
// no installed app.
//
// Ported from Django: tests/admin_scripts/tests.py::CommandTypes.test_app_command_invalid_app_label
func TestAppCommandInvalidAppLabel(t *testing.T) {
	_, errOut := runAppCommand(t, "NOT_AN_APP")

	assertIn(t, errOut, "No installed app with label 'NOT_AN_APP'.")
}

// TestAppCommandSomeInvalidAppLabels: an app command fails when one of the
// labels names no installed app, and handles no app then.
//
// Ported from Django: tests/admin_scripts/tests.py::CommandTypes.test_app_command_some_invalid_app_labels
func TestAppCommandSomeInvalidAppLabels(t *testing.T) {
	out, errOut := runAppCommand(t, "auth", "NOT_AN_APP")

	assertIn(t, errOut, "No installed app with label 'NOT_AN_APP'.")
	assertNoOutput(t, out)
}

// TestDumpdataPksParsing: --pks without an app label is an error message, not
// a crash.
//
// Ported from Django: tests/admin_scripts/tests.py::Dumpdata.test_pks_parsing
func TestDumpdataPksParsing(t *testing.T) {
	withDatabase := func() (conf.Settings, error) {
		s, err := projectSettings()
		s.Database = conf.Database{Driver: "sqlite", DSN: "file:" + t.Name() + "?mode=memory&cache=shared"}
		return s, err
	}

	out, errOut := runManage(t, withDatabase, defaultApps(), "dumpdata", "--pks=1")

	assertIn(t, errOut, "You can only use --pks option with one model")
	assertNoOutput(t, out)
}
