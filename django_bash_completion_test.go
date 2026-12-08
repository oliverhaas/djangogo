package djangogo_test

import (
	"bytes"
	"flag"
	"os"
	"slices"
	"strconv"
	"strings"
	"testing"

	"github.com/oliverhaas/djangogo"
	"github.com/oliverhaas/djangogo/conf"
	"github.com/oliverhaas/djangogo/contrib/admin"
	"github.com/oliverhaas/djangogo/contrib/auth"
	"github.com/oliverhaas/djangogo/contrib/contenttypes"
	"github.com/oliverhaas/djangogo/djangotest"
	"github.com/oliverhaas/djangogo/manage"
)

// completionTestCommand ports management/commands/test_command.py of
// tests/bash_completion: a command with one boolean option.
type completionTestCommand struct {
	list bool
}

func (*completionTestCommand) Name() string { return "test_command" }
func (*completionTestCommand) Help() string { return "" }

func (c *completionTestCommand) Flags(fs *flag.FlagSet) {
	fs.BoolVar(&c.list, "list", false, "Print all options")
}

func (*completionTestCommand) Run([]string) error { return nil }

// bashCompletionApp is the bash_completion app of Django's tests, which
// holds test_command.
type bashCompletionApp struct{}

func (bashCompletionApp) Name() string { return "bash_completion" }

func (bashCompletionApp) Commands() []manage.Command {
	return []manage.Command{&completionTestCommand{}}
}

// completionApp returns an application with the apps of the completion
// tests.
func completionApp(t *testing.T) *djangogo.Application {
	t.Helper()
	app, err := djangogo.New(conf.Settings{SecretKey: "k"},
		admin.App{}, auth.App{}, contenttypes.App{}, bashCompletionApp{})
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = app.Close() })
	return app
}

// autocomplete sets the environment as bash does for the input and returns
// the lines the application prints, BashCompletionTests._user_input and
// _run_autocomplete. COMP_CWORD is the index of the last word, plus one when
// the input ends in a space, as the Django helper computes it.
func autocomplete(t *testing.T, app *djangogo.Application, input string) []string {
	t.Helper()
	t.Setenv(manage.AutoCompleteEnv, "1")
	t.Setenv("COMP_WORDS", input)
	cword := len(strings.Split(input, " ")) - 1
	if strings.HasSuffix(input, " ") {
		cword++
	}
	t.Setenv("COMP_CWORD", strconv.Itoa(cword))

	var out bytes.Buffer
	app.Out = &out
	if code := app.Run(strings.Fields(input)[1:]); code != 0 {
		t.Errorf("exit code %d, want 0", code)
	}
	return strings.Split(strings.TrimSpace(out.String()), "\n")
}

// TestBashCompletionDjangoAdmin: the options of a command are completed, an
// option that takes a value with "=".
//
// Go: sqlmigrate parses its own arguments and has no --verbosity; dumpdata
// declares its options with Flags, so the completion knows them.
//
// Ported from Django: tests/bash_completion/tests.py::BashCompletionTests.test_django_admin_py
func TestBashCompletionDjangoAdmin(t *testing.T) {
	output := autocomplete(t, completionApp(t), "djangogo dumpdata --verb")
	djangotest.AssertEqual(t, strings.Join(output, "|"), "--verbosity=")
}

// TestBashCompletionManage: the program of a project completes the options
// the same way.
//
// Go: as TestBashCompletionDjangoAdmin, dumpdata stands in for sqlmigrate.
//
// Ported from Django: tests/bash_completion/tests.py::BashCompletionTests.test_manage_py
func TestBashCompletionManage(t *testing.T) {
	output := autocomplete(t, completionApp(t), "manage.py dumpdata --verb")
	djangotest.AssertEqual(t, strings.Join(output, "|"), "--verbosity=")
}

// TestBashCompletionCustomCommand: the options of a command of an app are
// completed; a boolean option gets no "=".
//
// Ported from Django: tests/bash_completion/tests.py::BashCompletionTests.test_custom_command
func TestBashCompletionCustomCommand(t *testing.T) {
	output := autocomplete(t, completionApp(t), "djangogo test_command --l")
	djangotest.AssertEqual(t, strings.Join(output, "|"), "--list")
}

// TestBashCompletionSubcommands: the command names are completed on one
// line.
//
// Ported from Django: tests/bash_completion/tests.py::BashCompletionTests.test_subcommands
func TestBashCompletionSubcommands(t *testing.T) {
	output := autocomplete(t, completionApp(t), "djangogo sql")
	djangotest.AssertEqual(t, strings.Join(output, "|"), "sqlflush sqlmigrate sqlsequencereset")
}

// TestBashCompletionCompletedSubcommand: after a complete command name the
// options of the command are offered.
//
// Ported from Django: tests/bash_completion/tests.py::BashCompletionTests.test_completed_subcommand
func TestBashCompletionCompletedSubcommand(t *testing.T) {
	output := autocomplete(t, completionApp(t), "djangogo startproject ")
	for _, item := range output {
		if !strings.HasPrefix(item, "--") {
			t.Errorf("%q does not start with --", item)
		}
	}
}

// TestBashCompletionHelp: help has no options, so nothing is offered.
//
// Ported from Django: tests/bash_completion/tests.py::BashCompletionTests.test_help
func TestBashCompletionHelp(t *testing.T) {
	output := autocomplete(t, completionApp(t), "djangogo help --")
	djangotest.AssertEqual(t, strings.Join(output, "|"), "")
}

// TestBashCompletionAppCompletion: the labels of the installed apps are
// offered for sqlmigrate.
//
// Ported from Django: tests/bash_completion/tests.py::BashCompletionTests.test_app_completion
func TestBashCompletionAppCompletion(t *testing.T) {
	app := completionApp(t)
	output := autocomplete(t, app, "djangogo sqlmigrate a")
	var labels []string
	for _, label := range app.Apps.Labels() {
		if strings.HasPrefix(label, "a") {
			labels = append(labels, label)
		}
	}
	slices.Sort(labels)
	djangotest.AssertEqual(t, strings.Join(output, "|"), strings.Join(labels, "|"))
	djangotest.AssertEqual(t, strings.Join(output, "|"), "admin|auth")
}

// No Django test exists: an option given before the word under the cursor is
// not offered again, also when it is given with its value.
func TestBashCompletionSkipsGivenOptions(t *testing.T) {
	output := autocomplete(t, completionApp(t), "djangogo dumpdata --format=json --indent 2 --")
	if slices.Contains(output, "--format=") || slices.Contains(output, "--indent=") {
		t.Errorf("given options offered again: %q", output)
	}
	if !slices.Contains(output, "--database=") || !slices.Contains(output, "--help") {
		t.Errorf("--database= and --help not offered: %q", output)
	}
}

// No Django test exists: without DJANGO_AUTO_COMPLETE the command line runs
// as usual and the completion variables are ignored.
func TestBashCompletionOff(t *testing.T) {
	// Setenv restores the variable at the end of the test; Unsetenv then
	// removes it for the test.
	t.Setenv(manage.AutoCompleteEnv, "")
	if err := os.Unsetenv(manage.AutoCompleteEnv); err != nil {
		t.Fatal(err)
	}
	t.Setenv("COMP_WORDS", "djangogo sql")
	t.Setenv("COMP_CWORD", "1")
	app := completionApp(t)
	var out bytes.Buffer
	app.Out = &out
	djangotest.AssertEqual(t, app.Run([]string{"version"}), 0)
	djangotest.AssertEqual(t, out.String(), djangogo.Version+"\n")
}
