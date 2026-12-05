package manage

import (
	"errors"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"slices"
	"sort"
	"strings"
)

// builtinApp is the help group of the commands added with Register, where
// Django says "django".
const builtinApp = "djangogo"

// entry is a registered command with the help group it is listed under, or
// a subcommand of one.
type entry struct {
	name string // for a subcommand, the names from the command on: "cmd sub"
	cmd  Command
	app  string
	// sub marks a subcommand: it has no common options and runs no checks of
	// its own, since the command it belongs to runs them.
	sub bool
}

// Registry holds management commands and dispatches them by name, the
// counterpart of Django's ManagementUtility. A registry is not safe for
// concurrent use; separate registries are independent.
type Registry struct {
	Out io.Writer // stdout of the commands and of help; default os.Stdout
	Err io.Writer // stderr; default os.Stderr
	// Prog is the program name shown in help and usage texts (Django's
	// "manage.py"); default: the base name of os.Args[0].
	Prog string
	// Version is what --version prints.
	Version string
	// SystemChecks, when set, runs before a command that requires the system
	// checks: every command except those that implement CheckSkipper (returning
	// true), those named with ExemptFromChecks, and a run with --skip-checks.
	// A non-nil error stops the command. It gets the command named on the
	// command line and the color style of the run, which Django's
	// BaseCommand.check uses for the report.
	SystemChecks func(c Command, style Style) error
	// MigrationChecks, when set, runs after the system checks before a
	// command that implements MigrationChecker and returns true (Django's
	// check_migrations), also with --skip-checks. It gets the command named
	// on the command line. A non-nil error stops the command.
	MigrationChecks func(c Command) error
	// NoColor and ForceColor are what --no-color and --force-color give when
	// the command line gives neither, the no_color and force_color arguments
	// of Django's BaseCommand. With both set, every command fails.
	NoColor, ForceColor bool

	commands map[string]entry
	exempt   map[string]bool
}

// NewRegistry returns an empty registry that writes to the streams of the
// process.
func NewRegistry() *Registry {
	return &Registry{Out: os.Stdout, Err: os.Stderr, commands: make(map[string]entry)}
}

// Register adds a built-in command (help group "djangogo"). It errors on a
// duplicate name.
func (r *Registry) Register(c Command) error {
	name := c.Name()
	if _, dup := r.commands[name]; dup {
		return fmt.Errorf("manage: duplicate command %q", name)
	}
	r.add(entry{name: name, cmd: c, app: builtinApp})
	return nil
}

// RegisterApp adds the command of an app (help group: the app label). It
// replaces a command of the same name, whoever registered it: an app may
// override a built-in command, and the caller registers the apps in reverse
// INSTALLED_APPS order so that the app listed first wins, as in Django.
func (r *Registry) RegisterApp(app string, c Command) {
	r.add(entry{name: c.Name(), cmd: c, app: app})
}

// add stores a command under its name.
func (r *Registry) add(e entry) {
	if r.commands == nil {
		r.commands = make(map[string]entry)
	}
	r.commands[e.name] = e
}

// ExemptFromChecks names commands that never run the system checks.
func (r *Registry) ExemptFromChecks(names ...string) {
	if r.exempt == nil {
		r.exempt = make(map[string]bool)
	}
	for _, name := range names {
		r.exempt[name] = true
	}
}

// Get returns the command registered under name.
func (r *Registry) Get(name string) (Command, bool) {
	e, ok := r.commands[name]
	return e.cmd, ok
}

// App returns the help group of a command ("djangogo" for a built-in one) and
// "" for a name that is not registered.
func (r *Registry) App(name string) string {
	return r.commands[name].app
}

// Names returns the registered command names, sorted.
func (r *Registry) Names() []string {
	out := make([]string, 0, len(r.commands))
	for n := range r.commands {
		out = append(out, n)
	}
	sort.Strings(out)
	return out
}

// Execute dispatches the arguments and returns the command's error. args[0]
// names the command and the rest are its arguments.
//
// As Django's ManagementUtility does, it prints the main help for no
// arguments, for "help", "--help" and "-h", the help of a command for
// "help <command>" and for a command given --help or -h, the list of
// commands for "help --commands", and Version for "--version" and for
// "version" unless a command of that name is registered. All of these go to
// Out and return nil.
//
// The error for an unknown command matches ErrUnknownCommand, a mistake in
// the arguments is a *UsageError, and a failure of the system checks is the
// error of SystemChecks.
func (r *Registry) Execute(args []string) error {
	if len(args) == 0 {
		r.print(r.MainHelp(false) + "\n")
		return nil
	}
	name, rest := args[0], args[1:]
	e, registered := r.commands[name]
	switch {
	case name == "help":
		return r.help(rest)
	case name == "--help" || name == "-h":
		r.print(r.MainHelp(false) + "\n")
		return nil
	case name == "--version" || (name == "version" && !registered):
		r.print(r.Version + "\n")
		return nil
	case !registered:
		return r.unknownCommand(name)
	}
	return r.runCommand(e, rest)
}

// Run is Execute for a main function: it prints an error to Err the way
// Django does and returns the process exit code (see ExitCode).
//
// A *CommandError is printed as "CommandError: <msg>", a *UsageError as the
// usage line of the command followed by the message, and an unknown command
// as Django's message followed by "Type 'prog help' for usage.". An error
// that implements interface{ Quiet() bool } and returns true is not printed:
// its source has reported it already. An error that implements
// interface{ Formatted() string } is printed as that text. Any other error
// is printed as "error: <msg>".
//
// When the environment variable AutoCompleteEnv is set, Run prints the
// suggestions of a shell completion instead and returns 0, whatever args are
// (see AutoCompleteEnv).
func (r *Registry) Run(args []string) int {
	if r.autocomplete() {
		return 0
	}
	err := r.Execute(args)
	if err != nil {
		r.report(err)
	}
	return ExitCode(err)
}

// report prints an error of Execute to Err.
func (r *Registry) report(err error) {
	var quiet interface{ Quiet() bool }
	if errors.As(err, &quiet) && quiet.Quiet() {
		return
	}
	w := r.stderr()
	var (
		formatted interface{ Formatted() string }
		unknown   *unknownCommandError
		usageErr  *UsageError
		cmdErr    *CommandError
	)
	switch {
	case errors.As(err, &formatted):
		_, _ = io.WriteString(w, formatted.Formatted())
	case errors.As(err, &unknown):
		_, _ = fmt.Fprintf(w, "%s\nType '%s help' for usage.\n", unknown.Error(), r.prog())
	case errors.As(err, &usageErr):
		if usageErr.usage != "" {
			_, _ = fmt.Fprintln(w, usageErr.usage)
		}
		_, _ = fmt.Fprintln(w, usageErr.Msg)
	case errors.As(err, &cmdErr):
		_, _ = fmt.Fprintf(w, "CommandError: %s\n", err.Error())
	default:
		_, _ = fmt.Fprintf(w, "error: %s\n", err.Error())
	}
}

// help runs the help subcommand: the list of commands for --commands, the
// help of the first command named, the main help otherwise.
func (r *Registry) help(args []string) error {
	if slices.Contains(args, "--commands") {
		r.print(r.MainHelp(true) + "\n")
		return nil
	}
	for _, arg := range args {
		if strings.HasPrefix(arg, "-") {
			continue
		}
		text, err := r.CommandHelp(arg)
		if err != nil {
			return err
		}
		r.print(text)
		return nil
	}
	r.print(r.MainHelp(false) + "\n")
	return nil
}

// runCommand parses the arguments of a command, runs the system checks it
// requires and runs it, or the subcommand the arguments name.
func (r *Registry) runCommand(e entry, args []string) error {
	p, err := r.parseCommand(e, args)
	if err != nil || p.help {
		return err
	}

	style, err := r.style(p.noColor, p.forceColor)
	if err != nil {
		return err
	}
	for _, c := range []Command{e.cmd, p.e.cmd} {
		if s, ok := c.(StreamSetter); ok {
			s.SetStreams(r.stdout(), r.stderr())
		}
		if s, ok := c.(StyleSetter); ok {
			s.SetStyle(style)
		}
	}
	if r.requiresChecks(e) && !p.skipChecks && r.SystemChecks != nil {
		if err := r.SystemChecks(e.cmd, style); err != nil {
			return err
		}
	}
	if m, ok := e.cmd.(MigrationChecker); ok && m.RequiresMigrationsChecks() && r.MigrationChecks != nil {
		if err := r.MigrationChecks(e.cmd); err != nil {
			return err
		}
	}
	return r.completeUsageError(p.e, p.cf, p.e.cmd.Run(p.args))
}

// parsedCommand is a command line parsed down to the command that runs: the
// command named, or the subcommand its arguments name.
type parsedCommand struct {
	e    entry
	cf   *commandFlags
	args []string // the positional arguments of the command that runs
	// skipChecks reports --skip-checks, an option of the command named.
	skipChecks bool
	// noColor and forceColor report --no-color and --force-color, options of
	// the command named.
	noColor, forceColor bool
	// help reports that the help of a command was printed; nothing runs.
	help bool
}

// parseCommand parses the arguments of a command: its options, the checks of
// required and exclusive options, and for a Subcommander the subcommand,
// whose arguments are parsed in turn.
func (r *Registry) parseCommand(e entry, args []string) (parsedCommand, error) {
	cf := r.newCommandFlags(e)
	p := parsedCommand{e: e, cf: cf}
	subcommander, hasSubcommands := e.cmd.(Subcommander)
	if _, ok := e.cmd.(Flagger); ok {
		_, takesArgs := e.cmd.(Usager)
		positional, help, err := cf.parse(args, takesArgs || hasSubcommands, hasSubcommands)
		switch {
		case err != nil:
			return p, r.completeUsageError(e, cf, err)
		case help:
			r.print(r.commandHelp(e, cf))
			p.help = true
			return p, nil
		}
		if err := cf.checkGiven(e.cmd); err != nil {
			return p, r.completeUsageError(e, cf, err)
		}
		args = positional
		p.skipChecks = cf.skipChecks != nil && *cf.skipChecks
		p.noColor = cf.noColor != nil && *cf.noColor
		p.forceColor = cf.forceColor != nil && *cf.forceColor
	} else {
		// A command without Flags parses its own arguments; only the help
		// request and the common flags are taken out.
		if len(args) > 0 && (args[0] == "--help" || args[0] == "-h") {
			r.print(r.commandHelp(e, cf))
			p.help = true
			return p, nil
		}
		args, p.skipChecks, p.noColor, p.forceColor = cf.cutCommonFlags(args)
	}
	if !hasSubcommands {
		p.args = args
		return p, nil
	}

	sub, rest, err := subcommander.Subcommands().find(args)
	switch {
	case err != nil:
		return p, r.completeUsageError(e, cf, err)
	case sub == nil:
		// No subcommand is given and none is required: the command runs.
		return p, nil
	}
	subParsed, err := r.parseCommand(entry{name: e.name + " " + sub.Name(), cmd: sub, app: e.app, sub: true}, rest)
	subParsed.skipChecks = p.skipChecks
	subParsed.noColor, subParsed.forceColor = p.noColor, p.forceColor
	return subParsed, err
}

// style returns the color style of a run, as Django's BaseCommand builds it
// from the arguments of its constructor (NoColor and ForceColor of the
// registry) and then from the options of execute (the command line). The
// style has colors with --force-color, or when the output of the registry is
// a terminal and colors are not turned off.
func (r *Registry) style(noColor, forceColor bool) (Style, error) {
	switch {
	case r.NoColor && r.ForceColor:
		return Style{}, &CommandError{Msg: "'no_color' and 'force_color' can't be used together."}
	case noColor && forceColor:
		return Style{}, &CommandError{Msg: "The --no-color and --force-color options can't be used together."}
	case forceColor:
		return ColorStyle(r.stdout(), true), nil
	case noColor, r.NoColor:
		return NoStyle(), nil
	}
	return ColorStyle(r.stdout(), r.ForceColor), nil
}

// requiresChecks reports whether a command runs the system checks.
func (r *Registry) requiresChecks(e entry) bool {
	if e.sub {
		return false
	}
	if s, ok := e.cmd.(CheckSkipper); ok && s.SkipSystemChecks() {
		return false
	}
	return !r.exempt[e.name]
}

// completeUsageError turns a usage error of a command into the form argparse
// prints: the message gets the prefix "prog name: error: " unless it has it,
// and the usage line of the command is attached for Run. Another error, and a
// usage error that was completed already (by a command that runs another
// one), is returned as it is. The result is a new error, so a command may
// return the same *UsageError from several runs.
func (r *Registry) completeUsageError(e entry, cf *commandFlags, err error) error {
	var usageErr *UsageError
	if !errors.As(err, &usageErr) || usageErr.usage != "" {
		return err
	}
	msg := usageErr.Msg
	if prefix := r.prog() + " " + e.name + ": error: "; !strings.HasPrefix(msg, prefix) {
		msg = prefix + msg
	}
	return &UsageError{Msg: msg, usage: r.usageLine(e, cf)}
}

// unknownCommand builds the error for a name that is not registered, with
// the suggestion Django gives for a name close to a registered one.
func (r *Registry) unknownCommand(name string) error {
	suggestion, _ := closeMatch(name, r.Names())
	return &unknownCommandError{name: name, suggestion: suggestion}
}

// prog returns the program name for the help and usage texts.
func (r *Registry) prog() string {
	if r.Prog != "" {
		return r.Prog
	}
	if len(os.Args) == 0 {
		return ""
	}
	return filepath.Base(os.Args[0])
}

// stdout returns the writer for the output of the commands and of help.
func (r *Registry) stdout() io.Writer {
	if r.Out == nil {
		return os.Stdout
	}
	return r.Out
}

// stderr returns the writer for errors.
func (r *Registry) stderr() io.Writer {
	if r.Err == nil {
		return os.Stderr
	}
	return r.Err
}

// print writes a help or version text to Out. A failed write is not
// reported: there is no better place to report it to.
func (r *Registry) print(text string) {
	_, _ = io.WriteString(r.stdout(), text)
}
