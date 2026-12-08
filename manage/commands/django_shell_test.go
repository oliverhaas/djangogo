package commands_test

import (
	"bytes"
	"strings"
	"testing"

	"github.com/oliverhaas/djangogo"
	"github.com/oliverhaas/djangogo/apps"
	"github.com/oliverhaas/djangogo/conf"
	"github.com/oliverhaas/djangogo/contrib/auth"
	"github.com/oliverhaas/djangogo/contrib/contenttypes"
	"github.com/oliverhaas/djangogo/djangotest"
)

// The tests in this file port Django's tests/shell/tests.py. The shell of
// djangogo is a query shell over the models (see shell.go), not a Python
// interpreter: it runs statements such as "Phone.count()" and "fields
// Phone", and it reaches every model by name without imports. The tests of
// the Python code that a statement runs, of the interactive interpreters and
// of the automatic imports have no counterpart.

// No Go counterpart: tests/shell/tests.py::ShellCommandTestCase.test_no_settings: an application always has settings, and the shell imports nothing, so there are no automatic imports to disable.
// No Go counterpart: tests/shell/tests.py::ShellCommandTestCase.test_ipython: Go has no IPython; the shell has no --interface option.
// No Go counterpart: tests/shell/tests.py::ShellCommandTestCase.test_shell_with_ipython_not_installed: Go has no IPython; the shell has no --interface option.
// No Go counterpart: tests/shell/tests.py::ShellCommandTestCase.test_bpython: Go has no bpython; the shell has no --interface option.
// No Go counterpart: tests/shell/tests.py::ShellCommandTestCase.test_shell_with_bpython_not_installed: Go has no bpython; the shell has no --interface option.
// No Go counterpart: tests/shell/tests.py::ShellCommandTestCase.test_python: the shell has one interpreter, the query shell, and no --interface option.
// No Go counterpart: tests/shell/tests.py::ShellCommandAutoImportsTestCase.test_get_namespace_overridden: the shell imports nothing and has no get_auto_imports to override.
// No Go counterpart: tests/shell/tests.py::ShellCommandAutoImportsTestCase.test_no_imports_flag: the shell imports nothing, so it has no --no-imports option.
// No Go counterpart: tests/shell/tests.py::ShellCommandAutoImportsTestCase.test_verbosity_zero: the shell imports nothing and prints no list of imports.
// No Go counterpart: tests/shell/tests.py::ShellCommandAutoImportsTestCase.test_verbosity_one: the shell imports nothing and prints no list of imports.
// No Go counterpart: tests/shell/tests.py::ShellCommandAutoImportsTestCase.test_message_with_stdout_listing_objects_with_isort_not_installed: the shell imports nothing and prints no list of imports.
// No Go counterpart: tests/shell/tests.py::ShellCommandAutoImportsTestCase.test_message_with_stdout_one_object: the shell imports nothing and prints no list of imports.
// No Go counterpart: tests/shell/tests.py::ShellCommandAutoImportsTestCase.test_message_with_stdout_zero_object: the shell imports nothing and prints no list of imports.
// No Go counterpart: tests/shell/tests.py::ShellCommandAutoImportsTestCase.test_message_with_stdout_no_installed_apps: the shell imports nothing and prints no list of imports.
// No Go counterpart: tests/shell/tests.py::ShellCommandAutoImportsTestCase.test_message_with_stdout_overriden_none_result: the shell imports nothing and has no get_auto_imports to override.
// No Go counterpart: tests/shell/tests.py::ShellCommandAutoImportsTestCase.test_message_with_stdout_listing_objects_with_isort: the shell imports nothing and prints no list of imports.
// No Go counterpart: tests/shell/tests.py::ShellCommandAutoImportsTestCase.test_override_get_auto_imports: the shell imports nothing and has no get_auto_imports to override.
// No Go counterpart: tests/shell/tests.py::ShellCommandAutoImportsTestCase.test_override_get_auto_imports_one_error: the shell imports nothing, so no import can fail.
// No Go counterpart: tests/shell/tests.py::ShellCommandAutoImportsTestCase.test_override_get_auto_imports_many_errors: the shell imports nothing, so no import can fail.

// Marker is the Marker model of Django's tests/shell app.
type Marker struct {
	ID int64
}

// Phone is the Phone model of Django's tests/shell app.
type Phone struct {
	ID   int64
	Name string `orm:"max_length=50"`
}

// shellTestsApp returns an application over a test database with the
// models of the shell app, and buffers for its streams.
func shellTestsApp(t *testing.T) (app *djangogo.Application, out, errOut *bytes.Buffer) {
	t.Helper()
	return shellApp(t, djangotest.NewDB(t, djangotest.App("shell", &Phone{}, &Marker{})))
}

// shellBanner is the first line of the interactive shell.
func shellBanner() string {
	return "Djan-Go-Go " + djangogo.Version + " query shell. Type 'help' for the statements, 'exit' to leave.\n"
}

// runShellInput runs the interactive shell with input as its standard input
// and fails the test when the command fails.
func runShellInput(t *testing.T, app *djangogo.Application, input string) {
	t.Helper()
	app.In = strings.NewReader(input)
	if err := app.Execute([]string{"shell"}); err != nil {
		t.Fatalf("shell: %v", err)
	}
}

// TestShellCommandOption: --command runs its statement and prints only its
// result, without the banner of the interactive shell.
//
// Go: Django runs Python code that logs the version. The query shell runs
// statements, so the statement counts the rows of a model.
//
// Ported from Django: tests/shell/tests.py::ShellCommandTestCase.test_command_option
func TestShellCommandOption(t *testing.T) {
	app, out, errOut := shellTestsApp(t)

	if err := app.Execute([]string{"shell", "--command", "Marker.count()"}); err != nil {
		t.Fatalf("shell --command: %v", err)
	}

	djangotest.AssertEqual(t, errOut.String(), "")
	djangotest.AssertEqual(t, out.String(), "0\n")
}

// TestShellCommandOptionGlobals: a statement of --command names a model of
// an installed app without importing it.
//
// Go: Django checks that Phone is in the globals of the code. The query
// shell has no globals; it finds Phone by name.
//
// Ported from Django: tests/shell/tests.py::ShellCommandTestCase.test_command_option_globals
func TestShellCommandOptionGlobals(t *testing.T) {
	app, out, errOut := shellTestsApp(t)

	runShell(t, app, "fields Phone")

	djangotest.AssertEqual(t, errOut.String(), "")
	djangotest.AssertEqual(t, out.String(), "id    Auto  id    primary key\nname  Char  name  \n")
}

// TestShellCommandOptionInlineFunctionCall: the lines of --command run in
// order, and a later line sees what an earlier one did.
//
// Go: Django defines a function on one line and calls it on a later one. The
// query shell has no functions; one line inserts a row that the next line
// finds.
//
// Ported from Django: tests/shell/tests.py::ShellCommandTestCase.test_command_option_inline_function_call
func TestShellCommandOptionInlineFunctionCall(t *testing.T) {
	app, out, errOut := shellTestsApp(t)

	runShell(t, app, "sql INSERT INTO shell_phone (name) VALUES ('Nokia')\nPhone.filter(name='Nokia')")

	djangotest.AssertEqual(t, errOut.String(), "")
	djangotest.AssertEqual(t, out.String(), "OK\nid  name\n1   Nokia\n")
}

// TestShellStdinRead: without --command the shell runs the statements of
// its standard input.
//
// Go: Django runs the input without a prompt when it is no terminal. The
// query shell prints its banner and prompts for every input.
//
// Ported from Django: tests/shell/tests.py::ShellCommandTestCase.test_stdin_read
func TestShellStdinRead(t *testing.T) {
	app, out, errOut := shellTestsApp(t)

	runShellInput(t, app, "Marker.count()\n")

	djangotest.AssertEqual(t, errOut.String(), "")
	djangotest.AssertEqual(t, out.String(), shellBanner()+">>> 0\n>>> \n")
}

// TestShellStdinReadGlobals: a statement of the standard input names a
// model without importing it.
//
// Go: as TestShellStdinRead, with the banner and prompts, and as
// TestShellCommandOptionGlobals, Phone is found by name.
//
// Ported from Django: tests/shell/tests.py::ShellCommandTestCase.test_stdin_read_globals
func TestShellStdinReadGlobals(t *testing.T) {
	app, out, errOut := shellTestsApp(t)

	runShellInput(t, app, "fields Phone\n")

	djangotest.AssertEqual(t, errOut.String(), "")
	djangotest.AssertEqual(t, out.String(),
		shellBanner()+">>> id    Auto  id    primary key\nname  Char  name  \n>>> \n")
}

// TestShellStdinReadInlineFunctionCall: the statements of the standard
// input run in order, and a later one sees what an earlier one did.
//
// Go: as TestShellCommandOptionInlineFunctionCall, a row inserted on one
// line is counted on the next.
//
// Ported from Django: tests/shell/tests.py::ShellCommandTestCase.test_stdin_read_inline_function_call
func TestShellStdinReadInlineFunctionCall(t *testing.T) {
	app, out, errOut := shellTestsApp(t)

	runShellInput(t, app, "sql INSERT INTO shell_phone (name) VALUES ('Nokia')\nPhone.count()\n")

	djangotest.AssertEqual(t, errOut.String(), "")
	djangotest.AssertEqual(t, out.String(), shellBanner()+">>> OK\n>>> 1\n>>> \n")
}

// namespaceApp returns an application built with configs and no database.
func namespaceApp(t *testing.T, configs ...apps.Config) *djangogo.Application {
	t.Helper()
	app, err := djangogo.New(conf.Settings{SecretKey: "k"}, configs...)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = app.Close() })
	return app
}

// shellModels runs the statement models in app and returns the labels it
// lists, the models the shell reaches by name.
func shellModels(t *testing.T, app *djangogo.Application) []string {
	t.Helper()
	var out bytes.Buffer
	app.Out = &out
	runShell(t, app, "models")
	var labels []string
	for line := range strings.Lines(out.String()) {
		labels = append(labels, strings.Fields(line)[0])
	}
	return labels
}

// TestShellGetNamespace: the shell reaches the models of every installed
// app.
//
// Go: Django's namespace also holds settings, connection, reset_queries,
// models, functions and timezone. The query shell imports nothing; its
// namespace is the models, which the statement models lists.
//
// Ported from Django: tests/shell/tests.py::ShellCommandAutoImportsTestCase.test_get_namespace
func TestShellGetNamespace(t *testing.T) {
	app := namespaceApp(t, djangotest.App("shell", &Phone{}, &Marker{}), auth.App{}, contenttypes.App{})

	djangotest.AssertEqual(t, strings.Join(shellModels(t, app), " "),
		"auth.Group auth.Permission auth.User contenttypes.ContentType shell.Marker shell.Phone")
}

// TestShellGetNamespaceDefaultImports: without installed apps the shell
// reaches no model.
//
// Go: Django's namespace still holds its default imports; the query shell
// imports nothing, so models lists nothing.
//
// Ported from Django: tests/shell/tests.py::ShellCommandAutoImportsTestCase.test_get_namespace_default_imports
func TestShellGetNamespaceDefaultImports(t *testing.T) {
	app := namespaceApp(t)

	djangotest.AssertEqual(t, len(shellModels(t, app)), 0)
}

// ShellArticle stands for the Article models of the apps model_forms,
// contenttypes_tests and forms_tests, which share a name. It is generic so
// that each app has a model of its own named ShellArticle; the kind of
// Featured tells them apart.
type ShellArticle[T bool | int64 | float64] struct {
	ID       int64
	Featured T
}

// TestShellGetNamespacePrecedence: when the models of several apps share a
// name, the name stands for the model of the app installed first.
//
// Go: the statement fields describes the model a name stands for, so the
// kind of Featured shows which app won.
//
// Ported from Django: tests/shell/tests.py::ShellCommandAutoImportsTestCase.test_get_namespace_precedence
func TestShellGetNamespacePrecedence(t *testing.T) {
	app := namespaceApp(t,
		djangotest.App("model_forms", &ShellArticle[bool]{}),
		djangotest.App("contenttypes_tests", &ShellArticle[int64]{}),
		djangotest.App("forms_tests", &ShellArticle[float64]{}),
	)
	var out, errOut bytes.Buffer
	app.Out, app.Err = &out, &errOut

	runShell(t, app, "fields ShellArticle")

	djangotest.AssertEqual(t, errOut.String(), "")
	checkContains(t, out.String(), "featured  Bool")
	if strings.Contains(out.String(), "Int") || strings.Contains(out.String(), "Float") {
		t.Errorf("fields ShellArticle describes the model of a later app:\n%s", out.String())
	}
}
