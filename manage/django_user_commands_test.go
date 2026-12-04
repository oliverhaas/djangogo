package manage_test

import (
	"errors"
	"flag"
	"fmt"
	"slices"
	"strconv"
	"strings"
	"testing"

	"github.com/oliverhaas/djangogo/manage"
)

// The tests in this file are ports of Django's tests/user_commands/tests.py.
// Django calls most of them through call_command, which takes options as
// keyword arguments and skips the system checks by default. There is one
// entry point here, the command line: a test passes the options as arguments
// to Registry.Execute or Registry.Run, and the system checks run unless
// --skip-checks is given. The keyword options of call_command have no
// counterpart, so a test that passes an option by its destination passes it
// on the command line.

// noSystemChecksCommand ports
// user_commands/management/commands/no_system_checks.py.
type noSystemChecksCommand struct{}

func (noSystemChecksCommand) Name() string           { return "no_system_checks" }
func (noSystemChecksCommand) Help() string           { return "" }
func (noSystemChecksCommand) SkipSystemChecks() bool { return true }
func (noSystemChecksCommand) Flags(_ *flag.FlagSet)  {}
func (noSystemChecksCommand) Run(_ []string) error   { return nil }

// specificSystemChecksCommand ports
// user_commands/management/commands/specific_system_checks.py: the command
// names the tags of the checks it requires.
type specificSystemChecksCommand struct{}

func (specificSystemChecksCommand) Name() string         { return "specific_system_checks" }
func (specificSystemChecksCommand) Help() string         { return "" }
func (specificSystemChecksCommand) CheckTags() []string  { return []string{"staticfiles", "models"} }
func (specificSystemChecksCommand) Run(_ []string) error { return nil }

// commonArgsCommand ports user_commands/management/commands/common_args.py:
// it finds the common option defined when it declares its own. The common
// option of Django is --version, the one here is --skip-checks.
type commonArgsCommand struct {
	manage.Base
	exists bool
}

func (*commonArgsCommand) Name() string { return "common_args" }
func (*commonArgsCommand) Help() string { return "" }

func (c *commonArgsCommand) Flags(fs *flag.FlagSet) {
	c.exists = fs.Lookup("skip-checks") != nil
}

func (c *commonArgsCommand) Run(_ []string) error {
	if !c.exists {
		return manage.Errorf("--skip-checks argument does no yet exist")
	}
	_, err := fmt.Fprintln(c.Stdout(), "Detected that --skip-checks already exists")
	return err
}

// danceRegistry returns a registry with the commands of the user_commands
// app and a hook that counts the system checks.
func danceRegistry(t *testing.T) (*manage.Registry, *checkCounter) {
	t.Helper()
	r := newRegistry()
	checks := &checkCounter{}
	r.SystemChecks = checks.hook
	for _, c := range []manage.Command{
		&danceCommand{},
		&halCommand{},
		&setOptionCommand{},
		&commonArgsCommand{},
		noSystemChecksCommand{},
		specificSystemChecksCommand{},
		&requiredOptionCommand{},
		&requiredListOptionCommand{},
		&requiredConstantOptionCommand{},
		&mutuallyExclusiveRequiredCommand{},
		&sameDestCommand{},
		subparserCommand{name: "subparser"},
		subparserCommand{name: "subparser_vanilla"},
		subparserDestCommand{},
		subparserRequiredCommand{},
	} {
		r.RegisterApp("user_commands", c)
	}
	return r, checks
}

// Ported from Django: tests/user_commands/tests.py::CommandTests.test_command
func TestCommand(t *testing.T) {
	r, _ := danceRegistry(t)

	got := run(r, "dance")

	assertOutput(t, got.out, "I don't feel like dancing Rock'n'Roll.\n")
}

// TestCommandStyle passes the option as arguments; the keyword form of
// call_command has no counterpart.
//
// Ported from Django: tests/user_commands/tests.py::CommandTests.test_command_style
func TestCommandStyle(t *testing.T) {
	r, _ := danceRegistry(t)

	got := run(r, "dance", "--style", "Jive")

	assertOutput(t, got.out, "I don't feel like dancing Jive.\n")
}

// TestExplode: an unknown command is an error. Django raises CommandError;
// here the error matches ErrUnknownCommand and carries Django's message.
//
// Ported from Django: tests/user_commands/tests.py::CommandTests.test_explode
func TestExplode(t *testing.T) {
	r, _ := danceRegistry(t)

	err := r.Execute([]string{"explode"})

	if !errors.Is(err, manage.ErrUnknownCommand) {
		t.Fatalf("Execute error = %v, want ErrUnknownCommand", err)
	}
	assertOutput(t, err.Error(), "Unknown command: 'explode'")
}

// TestSystemExit: an error of a command is returned by Execute as a
// CommandError with its exit code, and Run turns it into that exit code and a
// message on stderr.
//
// Ported from Django: tests/user_commands/tests.py::CommandTests.test_system_exit
func TestSystemExit(t *testing.T) {
	r, _ := danceRegistry(t)

	err := r.Execute([]string{"dance", "--example=raise"})

	var cmdErr *manage.CommandError
	if !errors.As(err, &cmdErr) {
		t.Fatalf("Execute error = %v, want a *manage.CommandError", err)
	}
	assertEqual(t, cmdErr.Code, 3)

	got := run(r, "dance", "--example=raise")

	assertEqual(t, got.code, 3)
	assertOutput(t, got.err, "CommandError")
}

// TestCallCommandOptionParsing: the command reads an option under its
// destination, not under the name of the flag (#22985).
//
// Ported from Django: tests/user_commands/tests.py::CommandTests.test_call_command_option_parsing
func TestCallCommandOptionParsing(t *testing.T) {
	r, _ := danceRegistry(t)

	got := run(r, "dance", "--opt-3")

	assertOutput(t, got.out, "option3")
	assertNotInOutput(t, got.out, "opt_3")
	assertNotInOutput(t, got.out, "opt-3")
}

// TestCallCommandOptionParsingNonStringArg: a positional argument reaches the
// command. Arguments are strings here, so the command converts the integer.
//
// Ported from Django: tests/user_commands/tests.py::CommandTests.test_call_command_option_parsing_non_string_arg
func TestCallCommandOptionParsingNonStringArg(t *testing.T) {
	r, _ := danceRegistry(t)

	got := run(r, "dance", "1")

	assertOutput(t, got.out, "You passed 1 as a positional argument.")
}

// Ported from Django: tests/user_commands/tests.py::CommandTests.test_calling_a_command_with_only_empty_parameter_should_ends_gracefully
func TestCallingACommandWithOnlyEmptyParameterShouldEndsGracefully(t *testing.T) {
	r, _ := danceRegistry(t)

	got := run(r, "hal", "--empty")

	assertEqual(t, got.out, "\nDave, I can't do that.\n")
}

// Ported from Django: tests/user_commands/tests.py::CommandTests.test_calling_command_with_app_labels_and_parameters_should_be_ok
func TestCallingCommandWithAppLabelsAndParametersShouldBeOk(t *testing.T) {
	r, _ := danceRegistry(t)

	got := run(r, "hal", "myapp", "--verbosity", "3")

	assertOutput(t, got.out, "Dave, my mind is going. I can feel it. I can feel it.\n")
}

// Ported from Django: tests/user_commands/tests.py::CommandTests.test_calling_command_with_parameters_and_app_labels_at_the_end_should_be_ok
func TestCallingCommandWithParametersAndAppLabelsAtTheEndShouldBeOk(t *testing.T) {
	r, _ := danceRegistry(t)

	got := run(r, "hal", "--verbosity", "3", "myapp")

	assertOutput(t, got.out, "Dave, my mind is going. I can feel it. I can feel it.\n")
}

// Ported from Django: tests/user_commands/tests.py::CommandTests.test_calling_a_command_with_no_app_labels_and_parameters_raise_command_error
func TestCallingACommandWithNoAppLabelsAndParametersRaiseCommandError(t *testing.T) {
	r, _ := danceRegistry(t)

	err := r.Execute([]string{"hal"})

	var cmdErr *manage.CommandError
	if !errors.As(err, &cmdErr) {
		t.Fatalf("Execute error = %v, want a *manage.CommandError", err)
	}
}

// TestCallCommandNoChecks asserts the Go rule, which is the one of Django's
// command line and the opposite of call_command's default: the system checks
// run once per command unless --skip-checks is given.
//
// Ported from Django: tests/user_commands/tests.py::CommandTests.test_call_command_no_checks
func TestCallCommandNoChecks(t *testing.T) {
	r, checks := danceRegistry(t)

	got := run(r, "dance", "--skip-checks")
	assertEqual(t, got.code, 0)
	assertEqual(t, len(checks.calls), 0)

	got = run(r, "dance")
	assertEqual(t, got.code, 0)
	assertEqual(t, len(checks.calls), 1)
	assertEqual(t, checks.calls[0].Name(), "dance")
}

// Ported from Django: tests/user_commands/tests.py::CommandTests.test_requires_system_checks_empty
func TestRequiresSystemChecksEmpty(t *testing.T) {
	r, checks := danceRegistry(t)

	got := run(r, "no_system_checks")

	assertEqual(t, got.code, 0)
	assertEqual(t, len(checks.calls), 0)
}

// TestRequiresSystemChecksSpecific: Django passes the tags of the command to
// its check method. The hook gets the command and reads the tags from it.
//
// Ported from Django: tests/user_commands/tests.py::CommandTests.test_requires_system_checks_specific
func TestRequiresSystemChecksSpecific(t *testing.T) {
	r, checks := danceRegistry(t)

	got := run(r, "specific_system_checks")

	assertEqual(t, got.code, 0)
	if len(checks.calls) != 1 {
		t.Fatalf("system checks ran %d times, want once", len(checks.calls))
	}
	tagged, ok := checks.calls[0].(interface{ CheckTags() []string })
	if !ok {
		t.Fatalf("the hook got %T, want the command with its tags", checks.calls[0])
	}
	if got, want := tagged.CheckTags(), []string{"staticfiles", "models"}; !slices.Equal(got, want) {
		t.Errorf("tags = %v, want %v", got, want)
	}
}

// TestCallCommandUnrecognizedOption asserts the Go behavior: an unknown
// option is a usage error with argparse's message, where call_command lists
// the valid keyword arguments in a TypeError.
//
// Ported from Django: tests/user_commands/tests.py::CommandTests.test_call_command_unrecognized_option
func TestCallCommandUnrecognizedOption(t *testing.T) {
	r, _ := danceRegistry(t)

	err := r.Execute([]string{"dance", "--unrecognized=1"})

	var usageErr *manage.UsageError
	if !errors.As(err, &usageErr) {
		t.Fatalf("Execute error = %v, want a *manage.UsageError", err)
	}
	assertEqual(t, err.Error(), "manage.py dance: error: unrecognized arguments: --unrecognized=1")

	err = r.Execute([]string{"dance", "--unrecognized=1", "--unrecognized2=1"})

	if !errors.As(err, &usageErr) {
		t.Fatalf("Execute error = %v, want a *manage.UsageError", err)
	}
	assertEqual(t, err.Error(),
		"manage.py dance: error: unrecognized arguments: --unrecognized=1 --unrecognized2=1")
}

// TestCommandAddArgumentsAfterCommonArguments: the common options exist when
// the command declares its own.
//
// Ported from Django: tests/user_commands/tests.py::CommandTests.test_command_add_arguments_after_common_arguments
func TestCommandAddArgumentsAfterCommonArguments(t *testing.T) {
	r, _ := danceRegistry(t)

	got := run(r, "common_args")

	assertOutput(t, got.out, "Detected that --skip-checks already exists")
}

// TestDisallowedAbbreviatedOptions: an option is found by its full name only,
// so --set is the option of the command and not an abbreviation of another
// one.
//
// Ported from Django: tests/user_commands/tests.py::CommandRunTests.test_disallowed_abbreviated_options
func TestDisallowedAbbreviatedOptions(t *testing.T) {
	r, _ := danceRegistry(t)

	got := run(r, "set_option", "--set", "foo")

	assertNoOutput(t, got.err)
	assertEqual(t, got.out, "Set foo\n")
}

// TestSkipChecks: --skip-checks runs a command of a project whose system
// checks fail. The failing check of Django is staticfiles.E001; here the hook
// fails for every command.
//
// Ported from Django: tests/user_commands/tests.py::CommandRunTests.test_skip_checks
func TestSkipChecks(t *testing.T) {
	r, checks := danceRegistry(t)
	checks.err = manage.Errorf("System check identified some issues")

	got := run(r, "set_option", "--skip-checks", "--set", "foo")

	assertNoOutput(t, got.err)
	assertEqual(t, got.out, "Set foo\n")
	assertEqual(t, len(checks.calls), 0)

	got = run(r, "set_option", "--set", "foo")

	assertNoOutput(t, got.out)
	assertEqual(t, got.err, "CommandError: System check identified some issues\n")
	assertEqual(t, got.code, 1)
}

// assertUsageError asserts that err is a usage error with the message msg.
func assertUsageError(t *testing.T, err error, msg string) {
	t.Helper()
	var usageErr *manage.UsageError
	if !errors.As(err, &usageErr) {
		t.Fatalf("Execute error = %v, want a *manage.UsageError", err)
	}
	assertEqual(t, err.Error(), msg)
}

// pyInts renders integers as Python prints a list of them; nil is None.
func pyInts(l []int) string {
	if l == nil {
		return "None"
	}
	parts := make([]string, len(l))
	for i, n := range l {
		parts[i] = strconv.Itoa(n)
	}
	return "[" + strings.Join(parts, ", ") + "]"
}

// pyBool renders b as Python prints a bool.
func pyBool(b bool) string {
	if b {
		return "True"
	}
	return "False"
}

// intList collects the integers of a repeated flag, the counterpart of an
// option with nargs="+" and type=int.
type intList []int

func (l *intList) String() string {
	if l == nil {
		return "None"
	}
	return pyInts(*l)
}

func (l *intList) Set(s string) error {
	n, err := strconv.Atoi(s)
	if err != nil {
		return err
	}
	*l = append(*l, n)
	return nil
}

// optionalInt is an integer option that the command line gives with or
// without a value (nargs="?"); nil is None.
type optionalInt struct{ n *int }

func (o *optionalInt) String() string {
	if o == nil || o.n == nil {
		return "None"
	}
	return strconv.Itoa(*o.n)
}

func (o *optionalInt) Set(s string) error {
	if s == "" {
		o.n = nil
		return nil
	}
	n, err := strconv.Atoi(s)
	if err != nil {
		return err
	}
	o.n = &n
	return nil
}

// NoValue makes the option given alone None, the const of nargs="?".
func (*optionalInt) NoValue() string { return "" }

// constOptions are the options without a value of required_constant_option
// and mutually_exclusive_required, one per argparse action: append_const,
// store_const, count, store_false and store_true.
type constOptions struct {
	appendConst []int
	constant    int // 0 is None
	count       int // 0 is None
	flagFalse   bool
	flagTrue    bool
}

// flags declares the options and resets their values to argparse's
// defaults; each option stores what its action stores.
func (o *constOptions) flags(fs *flag.FlagSet) {
	*o = constOptions{flagFalse: true}
	fs.BoolFunc("append_const", "", func(string) error { o.appendConst = append(o.appendConst, 42); return nil })
	fs.BoolFunc("const", "", func(string) error { o.constant = 31; return nil })
	fs.BoolFunc("count", "", func(string) error { o.count++; return nil })
	fs.BoolFunc("flag_false", "", func(string) error { o.flagFalse = false; return nil })
	fs.BoolFunc("flag_true", "", func(string) error { o.flagTrue = true; return nil })
}

// lines returns "name=value" for every option that is not None, in the
// order Django's commands declare them.
func (o *constOptions) lines() []string {
	var lines []string
	if o.appendConst != nil {
		lines = append(lines, "append_const="+pyInts(o.appendConst))
	}
	if o.constant != 0 {
		lines = append(lines, "const="+strconv.Itoa(o.constant))
	}
	if o.count != 0 {
		lines = append(lines, "count="+strconv.Itoa(o.count))
	}
	return append(lines, "flag_false="+pyBool(o.flagFalse), "flag_true="+pyBool(o.flagTrue))
}

// requiredOptionCommand ports
// user_commands/management/commands/required_option.py.
type requiredOptionCommand struct {
	manage.Base
	needMe, needme2 string
}

func (*requiredOptionCommand) Name() string            { return "required_option" }
func (*requiredOptionCommand) Help() string            { return "" }
func (*requiredOptionCommand) RequiredFlags() []string { return []string{"need-me", "need-me-too"} }

func (c *requiredOptionCommand) Flags(fs *flag.FlagSet) {
	fs.StringVar(&c.needMe, "need-me", "", "")
	fs.StringVar(&c.needMe, "n", "", "")
	fs.StringVar(&c.needme2, "need-me-too", "", "")
	fs.StringVar(&c.needme2, "t", "", "")
}

func (c *requiredOptionCommand) Run(_ []string) error {
	// Django prints the keys of the options dictionary, the destinations.
	_, err := fmt.Fprintf(c.Stdout(), "need_me=%s,needme2=%s\n", c.needMe, c.needme2)
	return err
}

// requiredListOptionCommand ports
// user_commands/management/commands/required_list_option.py.
type requiredListOptionCommand struct {
	manage.Base
	fooList intList
}

func (*requiredListOptionCommand) Name() string            { return "required_list_option" }
func (*requiredListOptionCommand) Help() string            { return "" }
func (*requiredListOptionCommand) RequiredFlags() []string { return []string{"foo-list"} }

func (c *requiredListOptionCommand) Flags(fs *flag.FlagSet) {
	c.fooList = nil
	fs.Var(&c.fooList, "foo-list", "")
}

func (c *requiredListOptionCommand) Run(_ []string) error {
	_, err := fmt.Fprintln(c.Stdout(), "foo_list="+pyInts(c.fooList))
	return err
}

// requiredConstantOptionCommand ports
// user_commands/management/commands/required_constant_option.py.
type requiredConstantOptionCommand struct {
	manage.Base
	constOptions
}

func (*requiredConstantOptionCommand) Name() string { return "required_constant_option" }
func (*requiredConstantOptionCommand) Help() string { return "" }

func (*requiredConstantOptionCommand) RequiredFlags() []string {
	return []string{"append_const", "const", "count", "flag_false", "flag_true"}
}

func (c *requiredConstantOptionCommand) Flags(fs *flag.FlagSet) { c.constOptions.flags(fs) }

func (c *requiredConstantOptionCommand) Run(_ []string) error {
	_, err := fmt.Fprintln(c.Stdout(), strings.Join(c.lines(), "\n"))
	return err
}

// mutuallyExclusiveRequiredCommand ports
// user_commands/management/commands/mutually_exclusive_required.py.
type mutuallyExclusiveRequiredCommand struct {
	manage.Base
	constOptions
	fooID   optionalInt
	fooName string
	fooList intList
}

func (*mutuallyExclusiveRequiredCommand) Name() string { return "mutually_exclusive_required" }
func (*mutuallyExclusiveRequiredCommand) Help() string { return "" }

func (*mutuallyExclusiveRequiredCommand) ExclusiveGroups() []manage.ExclusiveGroup {
	return []manage.ExclusiveGroup{{
		Flags: []string{
			"foo-id", "foo-name", "foo-list", "append_const", "const", "count", "flag_false", "flag_true",
		},
		Required: true,
	}}
}

func (c *mutuallyExclusiveRequiredCommand) Flags(fs *flag.FlagSet) {
	c.constOptions.flags(fs)
	c.fooID, c.fooList = optionalInt{}, nil
	fs.Var(&c.fooID, "foo-id", "")
	fs.StringVar(&c.fooName, "foo-name", "", "")
	fs.Var(&c.fooList, "foo-list", "")
}

func (c *mutuallyExclusiveRequiredCommand) Run(_ []string) error {
	var lines []string
	if c.fooID.n != nil {
		lines = append(lines, "foo_id="+c.fooID.String())
	}
	if c.fooName != "" {
		lines = append(lines, "foo_name="+c.fooName)
	}
	if c.fooList != nil {
		lines = append(lines, "foo_list="+pyInts(c.fooList))
	}
	lines = append(lines, c.lines()...)
	_, err := fmt.Fprintln(c.Stdout(), strings.Join(lines, "\n"))
	return err
}

// sameDestCommand ports
// user_commands/management/commands/mutually_exclusive_required_with_same_dest.py:
// --for stores into the destination of --until, so here both flags are bound
// to one variable.
type sameDestCommand struct {
	manage.Base
	until string
}

func (*sameDestCommand) Name() string { return "mutually_exclusive_required_with_same_dest" }
func (*sameDestCommand) Help() string { return "" }

func (*sameDestCommand) ExclusiveGroups() []manage.ExclusiveGroup {
	return []manage.ExclusiveGroup{{Flags: []string{"for", "until"}, Required: true}}
}

func (c *sameDestCommand) Flags(fs *flag.FlagSet) {
	fs.StringVar(&c.until, "for", "", "")
	fs.StringVar(&c.until, "until", "", "")
}

func (c *sameDestCommand) Run(_ []string) error {
	_, err := fmt.Fprintln(c.Stdout(), "until="+c.until)
	return err
}

// subparserCommand ports user_commands/management/commands/subparser.py and,
// named subparser_vanilla, subparser_vanilla.py, whose subparser is a plain
// ArgumentParser: there is one kind of subcommand here.
type subparserCommand struct{ name string }

func (c subparserCommand) Name() string       { return c.name }
func (subparserCommand) Help() string         { return "" }
func (subparserCommand) Run(_ []string) error { return nil }

func (subparserCommand) Subcommands() manage.Subcommands {
	return manage.Subcommands{Commands: []manage.Command{&fooBarCommand{}}}
}

// fooBarCommand is the subcommand foo of subparser, with the integer
// argument bar.
type fooBarCommand struct{ manage.Base }

func (*fooBarCommand) Name() string  { return "foo" }
func (*fooBarCommand) Help() string  { return "" }
func (*fooBarCommand) Usage() string { return "bar" }

func (c *fooBarCommand) Run(args []string) error {
	if len(args) == 0 {
		return &manage.UsageError{Msg: "the following arguments are required: bar"}
	}
	// argparse converts the argument (type=int); the command does it here.
	bar, err := strconv.Atoi(args[0])
	if err != nil {
		return &manage.UsageError{Msg: "argument bar: invalid int value: '" + args[0] + "'"}
	}
	_, err = fmt.Fprintf(c.Stdout(), "bar=%d\n", bar)
	return err
}

// subparserDestCommand ports
// user_commands/management/commands/subparser_dest.py.
type subparserDestCommand struct{}

func (subparserDestCommand) Name() string         { return "subparser_dest" }
func (subparserDestCommand) Help() string         { return "" }
func (subparserDestCommand) Run(_ []string) error { return nil }

func (subparserDestCommand) Subcommands() manage.Subcommands {
	return manage.Subcommands{
		Dest:     "subcommand",
		Required: true,
		Commands: []manage.Command{&fooOptionCommand{name: "foo"}},
	}
}

// subparserRequiredCommand ports
// user_commands/management/commands/subparser_required.py: the subcommand
// foo_1 has the subcommand foo_2, which requires --bar.
type subparserRequiredCommand struct{}

func (subparserRequiredCommand) Name() string         { return "subparser_required" }
func (subparserRequiredCommand) Help() string         { return "" }
func (subparserRequiredCommand) Run(_ []string) error { return nil }

func (subparserRequiredCommand) Subcommands() manage.Subcommands {
	return manage.Subcommands{Dest: "subcommand_1", Commands: []manage.Command{foo1Command{}}}
}

// foo1Command is the subcommand foo_1 of subparser_required.
type foo1Command struct{}

func (foo1Command) Name() string         { return "foo_1" }
func (foo1Command) Help() string         { return "" }
func (foo1Command) Run(_ []string) error { return nil }

func (foo1Command) Subcommands() manage.Subcommands {
	return manage.Subcommands{
		Dest:     "subcommand_2",
		Commands: []manage.Command{&fooOptionCommand{name: "foo_2", required: true}},
	}
}

// fooOptionCommand is a subcommand with the option --bar.
type fooOptionCommand struct {
	manage.Base
	name     string
	required bool
	bar      string
}

func (c *fooOptionCommand) Name() string { return c.name }
func (*fooOptionCommand) Help() string   { return "" }

func (c *fooOptionCommand) RequiredFlags() []string {
	if c.required {
		return []string{"bar"}
	}
	return nil
}

func (c *fooOptionCommand) Flags(fs *flag.FlagSet) {
	fs.StringVar(&c.bar, "bar", "", "")
}

func (c *fooOptionCommand) Run(_ []string) error {
	_, err := fmt.Fprintln(c.Stdout(), "bar="+c.bar)
	return err
}

// Ported from Django: tests/user_commands/tests.py::CommandTests.test_check_migrations
// Go: Django patches BaseCommand.check_migrations; here the hook
// Registry.MigrationChecks counts its calls. Django's call_command skips the
// system checks, so the run gives --skip-checks: the migration checks run
// all the same.
func TestCheckMigrations(t *testing.T) {
	r, _ := danceRegistry(t)
	var calls []manage.Command
	r.MigrationChecks = func(c manage.Command) error {
		calls = append(calls, c)
		return nil
	}
	cmd, _ := r.Get("dance")
	dance := cmd.(*danceCommand)
	assertEqual(t, dance.RequiresMigrationsChecks(), false)

	run(r, "dance", "--skip-checks")
	assertEqual(t, len(calls), 0)

	dance.migrationsChecks = true
	got := run(r, "dance", "--skip-checks")
	assertEqual(t, got.code, 0)
	if len(calls) != 1 || calls[0] != cmd {
		t.Errorf("migration checks ran for %v, want once for dance", calls)
	}
}

// Ported from Django: tests/user_commands/tests.py::CommandTests.test_call_command_with_required_parameters_in_options
// Go: the options Django passes by their destinations are given on the
// command line by their long names.
func TestCallCommandWithRequiredParametersInOptions(t *testing.T) {
	r, _ := danceRegistry(t)

	got := run(r, "required_option", "--need-me=foo", "--need-me-too=bar")

	assertOutput(t, got.out, "need_me")
	assertOutput(t, got.out, "needme2")
	assertOutput(t, got.out, "need_me=foo,needme2=bar")
}

// Ported from Django: tests/user_commands/tests.py::CommandTests.test_call_command_with_required_parameters_in_mixed_options
// Go: the option Django passes by its destination needme2 is given by its
// short name.
func TestCallCommandWithRequiredParametersInMixedOptions(t *testing.T) {
	r, _ := danceRegistry(t)

	got := run(r, "required_option", "--need-me=foo", "-t", "bar")

	assertOutput(t, got.out, "need_me=foo,needme2=bar")
}

// No Django test exists: missing required options are one usage error that
// names them all, as argparse reports them.
func TestRequiredOptionsMissing(t *testing.T) {
	r, _ := danceRegistry(t)

	assertUsageError(t, r.Execute([]string{"required_option"}),
		"manage.py required_option: error: the following arguments are required: -n/--need-me, -t/--need-me-too")
	assertUsageError(t, r.Execute([]string{"required_option", "-n", "foo"}),
		"manage.py required_option: error: the following arguments are required: -t/--need-me-too")

	got := run(r, "required_option")
	assertEqual(t, got.code, 2)
	assertEqual(t, got.err, "usage: manage.py required_option [options]\n"+
		"manage.py required_option: error: the following arguments are required: -n/--need-me, -t/--need-me-too\n")
}

// Ported from Django: tests/user_commands/tests.py::CommandTests.test_mutually_exclusive_group_required_options
// Go: the options Django passes by their destinations are given on the
// command line, and the error is argparse's usage error, where call_command
// raises it as a CommandError starting with "Error: ".
func TestMutuallyExclusiveGroupRequiredOptions(t *testing.T) {
	r, _ := danceRegistry(t)

	got := run(r, "mutually_exclusive_required", "--foo-id=1")
	assertOutput(t, got.out, "foo_id=1")
	got = run(r, "mutually_exclusive_required", "--foo-name=foo")
	assertOutput(t, got.out, "foo_name=foo")

	assertUsageError(t, r.Execute([]string{"mutually_exclusive_required"}),
		"manage.py mutually_exclusive_required: error: one of the arguments --foo-id --foo-name --foo-list "+
			"--append_const --const --count --flag_false --flag_true is required")
}

// No Django test exists: a second option of an exclusive group is argparse's
// usage error; the option given first given again is not.
func TestMutuallyExclusiveGroupConflict(t *testing.T) {
	r, _ := danceRegistry(t)

	assertUsageError(t, r.Execute([]string{"mutually_exclusive_required", "--foo-id=1", "--foo-name=foo"}),
		"manage.py mutually_exclusive_required: error: argument --foo-name: not allowed with argument --foo-id")
	assertUsageError(t, r.Execute([]string{"mutually_exclusive_required", "--count", "--const"}),
		"manage.py mutually_exclusive_required: error: argument --const: not allowed with argument --count")

	got := run(r, "mutually_exclusive_required", "--count", "--count")
	assertOutput(t, got.out, "count=2")
}

// Ported from Django: tests/user_commands/tests.py::CommandTests.test_mutually_exclusive_group_required_const_options
// Go: the second half of the Django test passes the options as keyword
// arguments, which have no counterpart.
func TestMutuallyExclusiveGroupRequiredConstOptions(t *testing.T) {
	r, _ := danceRegistry(t)
	tests := []struct{ arg, value string }{
		{"append_const", "[42]"},
		{"const", "31"},
		{"count", "1"},
		{"flag_false", "False"},
		{"flag_true", "True"},
	}
	for _, tc := range tests {
		t.Run(tc.arg, func(t *testing.T) {
			got := run(r, "mutually_exclusive_required", "--"+tc.arg)

			assertEqual(t, got.code, 0)
			assertOutput(t, got.out, tc.arg+"="+tc.value)
		})
	}
}

// Ported from Django: tests/user_commands/tests.py::CommandTests.test_mutually_exclusive_group_required_with_same_dest_args
func TestMutuallyExclusiveGroupRequiredWithSameDestArgs(t *testing.T) {
	r, _ := danceRegistry(t)
	for _, args := range [][]string{{"--until=1"}, {"--until", "1"}, {"--for=1"}, {"--for", "1"}} {
		t.Run(strings.Join(args, " "), func(t *testing.T) {
			got := run(r, append([]string{"mutually_exclusive_required_with_same_dest"}, args...)...)

			assertEqual(t, got.code, 0)
			assertOutput(t, got.out, "until=1")
		})
	}
}

// Ported from Django: tests/user_commands/tests.py::CommandTests.test_required_list_option
// Go: an option of argparse's nargs="+" is a repeated flag here, and the
// keyword form of call_command has no counterpart.
func TestRequiredListOption(t *testing.T) {
	r, _ := danceRegistry(t)
	for _, command := range []string{"mutually_exclusive_required", "required_list_option"} {
		t.Run(command, func(t *testing.T) {
			got := run(r, command, "--foo-list", "1", "--foo-list", "2")

			assertEqual(t, got.code, 0)
			assertOutput(t, got.out, "foo_list=[1, 2]")
		})
	}
}

// Ported from Django: tests/user_commands/tests.py::CommandTests.test_required_const_options
// Go: the keyword form of call_command has no counterpart.
func TestRequiredConstOptions(t *testing.T) {
	r, _ := danceRegistry(t)
	expected := "append_const=[42]\nconst=31\ncount=1\nflag_false=False\nflag_true=True"

	got := run(r, "required_constant_option", "--append_const", "--const", "--count", "--flag_false", "--flag_true")

	assertEqual(t, got.code, 0)
	assertOutput(t, got.out, expected)
}

// Ported from Django: tests/user_commands/tests.py::CommandTests.test_subparser
func TestSubparser(t *testing.T) {
	r, _ := danceRegistry(t)

	got := run(r, "subparser", "foo", "12")

	assertOutput(t, got.out, "bar=12")
}

// Ported from Django: tests/user_commands/tests.py::CommandTests.test_subparser_dest_args
func TestSubparserDestArgs(t *testing.T) {
	r, _ := danceRegistry(t)

	got := run(r, "subparser_dest", "foo", "--bar=12")

	assertOutput(t, got.out, "bar=12")
}

// Ported from Django: tests/user_commands/tests.py::CommandTests.test_subparser_dest_required_args
func TestSubparserDestRequiredArgs(t *testing.T) {
	r, _ := danceRegistry(t)

	got := run(r, "subparser_required", "foo_1", "foo_2", "--bar=12")

	assertOutput(t, got.out, "bar=12")
	assertUsageError(t, r.Execute([]string{"subparser_required", "foo_1", "foo_2"}),
		"manage.py subparser_required foo_1 foo_2: error: the following arguments are required: --bar")
}

// Ported from Django: tests/user_commands/tests.py::CommandTests.test_subparser_invalid_option
// Go: Django passes the subcommand as a keyword option, which does not count
// as the positional argument; here the subcommand is left out.
func TestSubparserInvalidOption(t *testing.T) {
	r, _ := danceRegistry(t)

	assertUsageError(t, r.Execute([]string{"subparser", "test", "12"}),
		"manage.py subparser: error: argument {foo}: invalid choice: 'test' (choose from 'foo')")
	assertUsageError(t, r.Execute([]string{"subparser_dest"}),
		"manage.py subparser_dest: error: the following arguments are required: subcommand")
}

// Ported from Django: tests/user_commands/tests.py::CommandRunTests.test_subparser_error_formatting
// Ported from Django: tests/user_commands/tests.py::CommandRunTests.test_subparser_non_django_error_formatting
// Go: the subparser of Django's subparser_vanilla is a plain ArgumentParser;
// every subcommand here reports its errors the same way.
func TestSubparserErrorFormatting(t *testing.T) {
	r, _ := danceRegistry(t)
	for _, tc := range []struct{ command, value string }{{"subparser", "twelve"}, {"subparser_vanilla", "seven"}} {
		t.Run(tc.command, func(t *testing.T) {
			got := run(r, tc.command, "foo", tc.value)

			assertNoOutput(t, got.out)
			errLines := strings.Split(strings.TrimSuffix(got.err, "\n"), "\n")
			if len(errLines) != 2 {
				t.Fatalf("stderr = %q, want two lines", got.err)
			}
			assertEqual(t, errLines[0], "usage: manage.py "+tc.command+" foo bar")
			assertEqual(t, errLines[1],
				"manage.py "+tc.command+" foo: error: argument bar: invalid int value: '"+tc.value+"'")
		})
	}
}

// No Go counterpart: tests/user_commands/tests.py::OutputWrapperTests.test_unhandled_exceptions: the finalizer of Python's OutputWrapper on a closed stream; Base hands a command the writer it was given.
// No Go counterpart: tests/user_commands/tests.py::CommandTests.test_language_preserved: translations are out of scope.
// No Go counterpart: tests/user_commands/tests.py::CommandTests.test_no_translations_deactivate_translations: translations are out of scope.
// No Go counterpart: tests/user_commands/tests.py::CommandTests.test_find_command_without_PATH: find_command searches PATH; Go has exec.LookPath.
// No Go counterpart: tests/user_commands/tests.py::CommandTests.test_discover_commands_in_eggs: commands are Go values that an app returns, not modules in Python eggs.
// No Go counterpart: tests/user_commands/tests.py::CommandTests.test_output_transaction: Run returns no output to wrap; the commands that print SQL (sqlflush, sqlmigrate) write BEGIN and COMMIT themselves.
// No Go counterpart: tests/user_commands/tests.py::CommandTests.test_requires_system_checks_invalid: the TypeError of a requires_system_checks that is no list; CheckSkipper and the check tags are typed.
// No Go counterpart: tests/user_commands/tests.py::CommandTests.test_mutually_exclusive_group_required_with_same_dest_options: call_command's TypeError for a keyword option whose destination two options share; there are no keyword options.
// No Go counterpart: tests/user_commands/tests.py::CommandTests.test_create_parser_kwargs: argparse's parser options (epilog, formatter_class).
// No Go counterpart: tests/user_commands/tests.py::CommandTests.test_outputwrapper_flush: an io.Writer has no flush; a command writes straight to the writer of the registry.
// No Go counterpart: tests/user_commands/tests.py::CommandTests.test_color_enabled_by_default: the colors of argparse in Python 3.14.
// No Go counterpart: tests/user_commands/tests.py::CommandTests.test_color_disabled_with_django_colors_nocolor: the colors of argparse in Python 3.14.
// No Go counterpart: tests/user_commands/tests.py::CommandTests.test_force_color_does_not_affect_argparse_color: the colors of argparse in Python 3.14.
// No Go counterpart: tests/user_commands/tests.py::CommandTests.test_no_color_flag_disables_color: the colors of argparse in Python 3.14.
// No Go counterpart: tests/user_commands/tests.py::UtilsTests.test_no_existent_external_program: popen_wrapper wraps subprocess; os/exec reports a missing program itself.
// No Go counterpart: tests/user_commands/tests.py::UtilsTests.test_is_ignored_path_true: is_ignored_path serves makemessages and compilemessages; translations are out of scope.
// No Go counterpart: tests/user_commands/tests.py::UtilsTests.test_is_ignored_path_false: is_ignored_path serves makemessages and compilemessages; translations are out of scope.
// No Go counterpart: tests/user_commands/tests.py::UtilsTests.test_normalize_path_patterns_truncates_wildcard_base: normalize_path_patterns serves makemessages and compilemessages; translations are out of scope.
// No Go counterpart: tests/user_commands/tests.py::UtilsTests.test_run_formatters_handles_oserror_for_black_path: run_formatters runs black on generated Python files; Go formats generated files with go/format in the process.
