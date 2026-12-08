package commands

import (
	"bufio"
	"context"
	"errors"
	"flag"
	"fmt"
	"io"
	"os"
	"reflect"
	"strings"
	"unicode"
	"unicode/utf8"

	"golang.org/x/term"

	"github.com/oliverhaas/djangogo/conf"
	"github.com/oliverhaas/djangogo/contrib/auth"
	"github.com/oliverhaas/djangogo/forms"
	"github.com/oliverhaas/djangogo/manage"
	"github.com/oliverhaas/djangogo/orm"
)

// commandInput reads the answers of an interactive command: lines from the
// application's input, and passwords without echo when the input is a
// terminal.
type commandInput struct {
	out    io.Writer
	in     io.Reader
	reader *bufio.Reader
}

// newCommandInput returns the input of app.
func newCommandInput(app Host) *commandInput {
	in := app.In()
	return &commandInput{out: app.Out(), in: in, reader: bufio.NewReader(in)}
}

// input writes prompt and returns the next line without its line break
// (Python's input). The end of the input before any character is an error
// that wraps io.EOF.
func (c *commandInput) input(prompt string) (string, error) {
	_, _ = fmt.Fprint(c.out, prompt)
	line, err := c.reader.ReadString('\n')
	if err != nil && (line == "" || !errors.Is(err, io.EOF)) {
		return "", fmt.Errorf("djangogo: read input: %w", err)
	}
	line = strings.TrimSuffix(line, "\n")
	return strings.TrimSuffix(line, "\r"), nil
}

// getpass writes prompt and reads a password (Python's getpass.getpass). On a
// terminal the typed characters are not shown; any other input is read line
// by line.
func (c *commandInput) getpass(prompt string) (string, error) {
	f, ok := c.in.(*os.File)
	if !ok || !term.IsTerminal(int(f.Fd())) {
		return c.input(prompt)
	}
	_, _ = fmt.Fprint(c.out, prompt)
	raw, err := term.ReadPassword(int(f.Fd()))
	_, _ = fmt.Fprintln(c.out)
	if err != nil {
		return "", fmt.Errorf("djangogo: read password: %w", err)
	}
	return string(raw), nil
}

// optionalString is a string flag that remembers whether it was given, as
// Django's options are None when absent. A flag with many set collects the
// values of every use, as an argparse option with action="append".
type optionalString struct {
	value  string
	values []string
	set    bool
	many   bool
}

// String returns the value.
func (o *optionalString) String() string { return o.value }

// Set stores the value given on the command line.
func (o *optionalString) Set(v string) error {
	o.value, o.set = v, true
	o.values = append(o.values, v)
	return nil
}

// option returns the value as Django's options dict holds it: nil when the
// flag was not given, the values of a flag with many set, else the value.
func (o *optionalString) option() any {
	switch {
	case !o.set:
		return nil
	case o.many:
		return o.values
	}
	return o.value
}

// createsuperuserCommand creates a superuser of the user model (Django's
// createsuperuser). It prompts for the USERNAME_FIELD, the REQUIRED_FIELDS
// and the password, or takes them from flags named after the fields and from
// the DJANGO_SUPERUSER_* environment variables with --noinput. Unlike Django
// it does not stop when the input is not a terminal: it reads the answers
// line by line then.
type createsuperuserCommand struct {
	app Host
	// stderr receives the error messages of the prompts; nil means os.Stderr.
	stderr io.Writer
	// input and getpass replace the line and password reading in tests (the
	// mock_inputs of Django's tests); nil means the application's input.
	input   func(prompt string) (string, error)
	getpass func(prompt string) (string, error)
	// systemUsername replaces auth.SystemUsername in tests.
	systemUsername func() string
	// db is the database of the --database option during a run.
	db *orm.DB
}

// Name returns "createsuperuser".
func (*createsuperuserCommand) Name() string { return "createsuperuser" }

// Help returns Django's help text of the command.
func (*createsuperuserCommand) Help() string { return "Used to create a superuser." }

// superuserModel is the user model with the fields that createsuperuser
// asks for.
type superuserModel struct {
	model    *orm.Model
	username *orm.Field
	required []*orm.Field
}

// newSuperuserModel returns the user model of the application with its
// USERNAME_FIELD and REQUIRED_FIELDS. A required many-to-many field with a
// through model is a command error, as in Django.
func (c *createsuperuserCommand) newSuperuserModel() (*superuserModel, error) {
	m, err := auth.GetUserModel(c.app.Models())
	if err != nil {
		return nil, err
	}
	name := auth.UsernameFieldName(m)
	username, ok := m.FieldByAttr(name)
	if !ok {
		return nil, fmt.Errorf("createsuperuser: the user model %s has no field %s", m.Name(), name)
	}
	sm := &superuserModel{model: m, username: username}
	for _, name := range auth.RequiredFields(m) {
		f, ok := m.FieldByAttr(name)
		if !ok {
			f, ok = m.ManyToManyField(name)
		}
		if !ok {
			return nil, fmt.Errorf("createsuperuser: the user model %s has no field %s", m.Name(), name)
		}
		if isManyToMany(f) && f.Rel.Through != nil && !f.Rel.AutoCreated {
			return nil, &manage.CommandError{Msg: fmt.Sprintf(
				"Required field '%s' specifies a many-to-many relation through model, which is not supported.", name)}
		}
		sm.required = append(sm.required, f)
	}
	return sm, nil
}

// hasDatabase reports whether an alias of Settings.Databases has a database.
func hasDatabase(h Host) bool {
	for _, alias := range databaseAliases(h.Settings()) {
		if h.Database(alias) != nil {
			return true
		}
	}
	return false
}

// Run creates the superuser from args, the prompts and the environment.
func (c *createsuperuserCommand) Run(args []string) error {
	if c.app.DB() == nil && !hasDatabase(c.app) {
		return errNoDatabase
	}
	sm, err := c.newSuperuserModel()
	if err != nil {
		return err
	}
	usernameName := sm.username.Attr
	fs := flag.NewFlagSet("createsuperuser", flag.ContinueOnError)
	fs.SetOutput(c.app.Out())
	var username optionalString
	fs.Var(&username, usernameName, "Specifies the login for the superuser.")
	var noInput bool
	noInputHelp := "Tells Django to NOT prompt the user for input of any kind. You must use " +
		"--" + usernameName + " with --noinput, along with an option for any other required field. " +
		"Superusers created with --noinput will not be able to log in until they're given a valid password."
	fs.BoolVar(&noInput, "noinput", false, noInputHelp)
	fs.BoolVar(&noInput, "no-input", false, noInputHelp)
	options := make(map[string]*optionalString, len(sm.required))
	for _, f := range sm.required {
		o := &optionalString{many: isManyToMany(f)}
		help := fmt.Sprintf("Specifies the %s for the superuser.", f.Attr)
		if o.many {
			help += " Can be used multiple times."
		}
		fs.Var(o, f.Attr, help)
		options[f.Attr] = o
	}
	database := fs.String("database", conf.DefaultDatabaseAlias, "Specifies the database to use. Default is \"default\".")
	verbosity := fs.Int("verbosity", 1, "Verbosity level; 0=minimal output, 1=normal output.")
	fs.IntVar(verbosity, "v", 1, "Verbosity level (short form).")
	if err := fs.Parse(args); err != nil {
		return err
	}
	if fs.NArg() > 0 {
		return fmt.Errorf("createsuperuser: unrecognized arguments: %s", strings.Join(fs.Args(), " "))
	}
	if c.db, err = commandDB(c.app, *database); err != nil {
		return err
	}

	ctx := c.app.Context()
	var data map[string]any
	if noInput {
		data, err = c.collectNoInput(ctx, sm, username, options)
	} else {
		data, err = c.collectInteractive(ctx, sm, username, options)
	}
	if err == nil {
		_, err = auth.CreateModelSuperuser(ctx, c.db, sm.model, data)
	}
	if err != nil {
		var ve *orm.ValidationError
		if errors.As(err, &ve) {
			return &manage.CommandError{Msg: strings.Join(ve.Messages(), "; ")}
		}
		return err
	}
	if *verbosity >= 1 {
		_, _ = fmt.Fprintln(c.app.Out(), "Superuser created successfully.")
	}
	return nil
}

// collectNoInput reads the values of --noinput from the flags and the
// environment. The username stays the text it was given as; a value of a
// required field is cleaned as the model field cleans it.
func (c *createsuperuserCommand) collectNoInput(ctx context.Context, sm *superuserModel, username optionalString, options map[string]*optionalString) (map[string]any, error) {
	data := map[string]any{"password": nil}
	if p, ok := os.LookupEnv("DJANGO_SUPERUSER_PASSWORD"); ok {
		data["password"] = p
	}
	name := sm.username.Attr
	if !username.set {
		username.value, username.set = os.LookupEnv("DJANGO_SUPERUSER_" + strings.ToUpper(name))
	}
	if !username.set {
		return nil, &manage.CommandError{Msg: fmt.Sprintf("You must use --%s with --noinput.", name)}
	}
	msg, err := c.validateUsername(ctx, sm, username.value)
	if err != nil {
		return nil, err
	}
	if msg != "" {
		return nil, &manage.CommandError{Msg: msg}
	}
	data[name] = username.value

	for _, f := range sm.required {
		o := options[f.Attr]
		env, envSet := os.LookupEnv("DJANGO_SUPERUSER_" + strings.ToUpper(f.Attr))
		value := o.option()
		if !truthy(value) && envSet {
			value = env
		}
		if !truthy(value) {
			if f.Blank && ((o.set && o.value == "") || (envSet && env == "")) {
				continue
			}
			return nil, &manage.CommandError{Msg: fmt.Sprintf("You must use --%s with --noinput.", f.Attr)}
		}
		cleaned, err := c.cleanField(ctx, f, value)
		if err != nil {
			return nil, err
		}
		if s, ok := cleaned.(string); ok && isManyToMany(f) {
			cleaned = splitKeys(s)
		}
		data[f.Attr] = cleaned
	}
	return data, nil
}

// collectInteractive asks for every value that the flags do not give.
func (c *createsuperuserCommand) collectInteractive(ctx context.Context, sm *superuserModel, username optionalString, options map[string]*optionalString) (map[string]any, error) {
	// fake holds the values that the user gets before it is saved, for the
	// password validators: data without the many-to-many fields.
	data := map[string]any{"password": nil}
	fake := map[string]any{}
	in := c.inputs()
	defaultUsername, err := c.defaultUsername(ctx, sm.model)
	if err != nil {
		return nil, err
	}
	verbose := fieldVerboseName(sm.username)
	var name any
	switch {
	case username.set && username.value == "":
		return nil, &manage.CommandError{Msg: capfirst(verbose) + " cannot be blank."}
	case username.set:
		msg, err := c.validateUsername(ctx, sm, username.value)
		if err != nil {
			return nil, err
		}
		if msg != "" {
			c.printErr(msg)
		} else {
			name = username.value
		}
	}
	for name == nil {
		value, ok, err := c.inputData(ctx, in.input, sm.username, inputMessage(sm.username, defaultUsername), defaultUsername)
		if err != nil {
			return nil, err
		}
		if !ok {
			continue
		}
		if truthy(value) {
			msg, err := c.validateUsername(ctx, sm, value)
			if err != nil {
				return nil, err
			}
			if msg != "" {
				c.printErr(msg)
				continue
			}
		}
		name = value
	}
	data[sm.username.Attr] = name
	fake[sm.username.Attr] = name

	for _, f := range sm.required {
		value := options[f.Attr].option()
		if value != nil {
			if value, err = c.cleanField(ctx, f, value); err != nil {
				return nil, err
			}
		}
		for value == nil {
			input, ok, err := c.inputData(ctx, in.input, f, inputMessage(f, ""), "")
			if err != nil {
				return nil, err
			}
			if !ok {
				continue
			}
			value = input
			if s, isString := input.(string); isString && isManyToMany(f) && s != "" {
				if strings.TrimSpace(s) == "" {
					value = nil
					c.printErr("Error: This field cannot be blank.")
					continue
				}
				value = splitKeys(s)
			}
		}
		data[f.Attr] = value
		if !isManyToMany(f) {
			fake[f.Attr] = value
		}
	}

	user, err := newUnsavedUser(sm.model, fake)
	if err != nil {
		return nil, err
	}
	password, err := c.promptPassword(in, user)
	if err != nil {
		return nil, err
	}
	data["password"] = password
	return data, nil
}

// newUnsavedUser returns a user of m with the values, which the password
// validators compare the password with (Django's self.UserModel(**fake_user_data)).
func newUnsavedUser(m *orm.Model, values map[string]any) (auth.BaseUser, error) {
	obj := reflect.New(m.GoType()).Interface()
	if err := forms.PopulateStruct(m, values, obj); err != nil {
		return nil, err
	}
	user, ok := obj.(auth.BaseUser)
	if !ok {
		return nil, fmt.Errorf("createsuperuser: %s is not a user model", m.Name())
	}
	return user, nil
}

// promptPassword asks for the password twice until both match, are not
// blank and pass the password validators, or the user bypasses the
// validators.
func (c *createsuperuserCommand) promptPassword(in promptFuncs, user auth.BaseUser) (string, error) {
	for {
		p1, err := in.getpass("Password: ")
		if err != nil {
			return "", err
		}
		p2, err := in.getpass("Password (again): ")
		if err != nil {
			return "", err
		}
		if p1 != p2 {
			c.printErr("Error: Your passwords didn't match.")
			continue
		}
		if strings.TrimSpace(p1) == "" {
			c.printErr("Error: Blank passwords aren't allowed.")
			continue
		}
		var perrs auth.PasswordErrors
		if err := auth.ValidatePassword(p2, user, nil); errors.As(err, &perrs) {
			c.printErr(strings.Join(perrs.Messages(), "\n"))
			answer, err := in.input("Bypass password validation and create user anyway? [y/N]: ")
			if err != nil {
				return "", err
			}
			if strings.ToLower(answer) != "y" {
				continue
			}
		} else if err != nil {
			return "", err
		}
		return p1, nil
	}
}

// inputData asks for the value of f (Django's get_input_data): an empty
// answer takes def when def is not empty, and the answer is cleaned as the
// model field cleans it. A value that fails is reported as
// "Error: <messages>" and gives ok false.
func (c *createsuperuserCommand) inputData(ctx context.Context, input func(string) (string, error), f *orm.Field, prompt, def string) (value any, ok bool, err error) {
	raw, err := input(prompt)
	if err != nil {
		return nil, false, err
	}
	if def != "" && raw == "" {
		raw = def
	}
	value, err = c.cleanField(ctx, f, raw)
	var ve *orm.ValidationError
	if errors.As(err, &ve) {
		c.printErr("Error: " + strings.Join(ve.Messages(), "; "))
		return nil, false, nil
	}
	if err != nil {
		return nil, false, err
	}
	return value, true, nil
}

// cleanField converts and checks value for f as Django's field.clean(value,
// None) does, with the check of a foreign key against the database. A
// many-to-many field only refuses an empty value without blank.
func (c *createsuperuserCommand) cleanField(ctx context.Context, f *orm.Field, value any) (any, error) {
	if isManyToMany(f) {
		if !f.Blank && !truthy(value) {
			return nil, orm.NewValidationError(f.ErrorMessage("blank"), "blank")
		}
		return value, nil
	}
	value, err := f.ToPython(value)
	if err != nil {
		return nil, err
	}
	if value, err = f.Clean(value, nil); err != nil {
		return nil, err
	}
	if err := f.ValidateRelated(ctx, c.db, value); err != nil {
		return nil, err
	}
	return value, nil
}

// inputMessage returns the prompt for f (Django's _get_input_message): the
// verbose name, the default and, for a relation, the model and the field
// that the value refers to, such as "Group (Group.id): ".
func inputMessage(f *orm.Field, def string) string {
	msg := capfirst(fieldVerboseName(f))
	if def != "" {
		msg += fmt.Sprintf(" (leave blank to use '%s')", def)
	}
	if f.Rel != nil && f.Rel.Target != nil {
		if key := f.Rel.TargetKey(); key != nil {
			msg += fmt.Sprintf(" (%s.%s)", f.Rel.Target.Name(), key.Attr)
		}
	}
	return msg + ": "
}

// validateUsername returns the message for a username that is taken, blank
// or invalid, and "" for a username that can be created (Django's
// _validate_username). Only a unique username can be taken.
func (c *createsuperuserCommand) validateUsername(ctx context.Context, sm *superuserModel, username any) (string, error) {
	verbose := fieldVerboseName(sm.username)
	if usernameIsUnique(sm) {
		taken, err := c.usernameTaken(ctx, sm, username)
		if err != nil {
			return "", err
		}
		if taken {
			return fmt.Sprintf("Error: That %s is already taken.", verbose), nil
		}
	}
	if !truthy(username) {
		return capfirst(verbose) + " cannot be blank.", nil
	}
	_, err := c.cleanField(ctx, sm.username, username)
	var ve *orm.ValidationError
	if errors.As(err, &ve) {
		return strings.Join(ve.Messages(), "; "), nil
	}
	return "", err
}

// usernameIsUnique reports whether the username field is unique, by itself
// or by a unique constraint on it alone that holds for every row.
func usernameIsUnique(sm *superuserModel) bool {
	if sm.username.Unique {
		return true
	}
	for _, check := range sm.model.UniqueChecksWithConstraints() {
		if len(check) == 1 && check[0] == sm.username.Attr {
			return true
		}
	}
	return false
}

// usernameTaken reports whether a user with exactly this username exists
// (Django's get_by_natural_key). A username that is no value of the field
// is not taken.
func (c *createsuperuserCommand) usernameTaken(ctx context.Context, sm *superuserModel, username any) (bool, error) {
	key, err := sm.username.ToPython(username)
	if err != nil {
		return false, nil //nolint:nilerr // A value of another type matches no user.
	}
	n, err := orm.DefaultQueryModel(c.db, sm.model).Filter(sm.username.Attr, key).Count(ctx)
	if err != nil {
		return false, fmt.Errorf("djangogo: look up %s: %w", sm.username.Attr, err)
	}
	return n > 0, nil
}

// defaultUsername returns the username that the prompt offers: the one of
// auth.DefaultUsername for auth.User, and none for another user model, as
// Django makes no assumption about it.
func (c *createsuperuserCommand) defaultUsername(ctx context.Context, m *orm.Model) (string, error) {
	if m.GoType() != reflect.TypeFor[auth.User]() {
		return "", nil
	}
	system := auth.SystemUsername
	if c.systemUsername != nil {
		system = c.systemUsername
	}
	return auth.DefaultUsername(ctx, c.db, system())
}

// isManyToMany reports whether f is a many-to-many field.
func isManyToMany(f *orm.Field) bool {
	return f.Rel != nil && f.Rel.Kind == orm.RelM2M
}

// fieldVerboseName returns the verbose name of f: its tag, or its attribute
// name with spaces for underscores, as Django derives it.
func fieldVerboseName(f *orm.Field) string {
	if f.VerboseName != "" {
		return f.VerboseName
	}
	return strings.ReplaceAll(f.Attr, "_", " ")
}

// capfirst returns s with its first letter in upper case (Django's
// capfirst).
func capfirst(s string) string {
	r, size := utf8.DecodeRuneInString(s)
	if size == 0 {
		return s
	}
	return string(unicode.ToUpper(r)) + s[size:]
}

// truthy reports whether value is true in Python: not None, not empty and
// not zero.
func truthy(value any) bool {
	switch v := value.(type) {
	case nil:
		return false
	case string:
		return v != ""
	case []string:
		return len(v) > 0
	case int64:
		return v != 0
	}
	return true
}

// splitKeys splits the comma-separated keys s of a many-to-many field.
func splitKeys(s string) []string {
	keys := strings.Split(s, ",")
	for i, k := range keys {
		keys[i] = strings.TrimSpace(k)
	}
	return keys
}

// promptFuncs are the two ways of reading an answer.
type promptFuncs struct {
	input, getpass func(prompt string) (string, error)
}

// inputs returns the reading functions, with the test replacements when set.
func (c *createsuperuserCommand) inputs() promptFuncs {
	return commandPrompts(c.app, c.input, c.getpass)
}

// commandPrompts returns input and getpass, falling back to the input of app
// for a nil one.
func commandPrompts(app Host, input, getpass func(string) (string, error)) promptFuncs {
	if input != nil && getpass != nil {
		return promptFuncs{input: input, getpass: getpass}
	}
	ci := newCommandInput(app)
	if input == nil {
		input = ci.input
	}
	if getpass == nil {
		getpass = ci.getpass
	}
	return promptFuncs{input: input, getpass: getpass}
}

// printErr writes msg and a line break to the command's error output.
func (c *createsuperuserCommand) printErr(msg string) {
	_, _ = fmt.Fprintln(stderrOr(c.stderr), msg)
}

// stderrOr returns w, or os.Stderr when w is nil.
func stderrOr(w io.Writer) io.Writer {
	if w != nil {
		return w
	}
	return os.Stderr
}
