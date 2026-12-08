package djangogo

import (
	"bytes"
	"context"
	"fmt"
	"strings"
	"testing"
	"time"

	"github.com/oliverhaas/djangogo/contrib/auth"
	"github.com/oliverhaas/djangogo/djangotest"
	"github.com/oliverhaas/djangogo/orm"
)

// withCreatesuperuserValidators is the class decorator of
// CreatesuperuserManagementCommandTestCase: the numeric validator only.
func withCreatesuperuserValidators(t *testing.T) {
	t.Helper()
	withPasswordValidators(t, auth.NumericPasswordValidator{})
}

// Ported from Django: tests/auth_tests/test_management.py::CreatesuperuserManagementCommandTestCase.test_no_email_argument
func TestCreatesuperuserNoEmailArgument(t *testing.T) {
	withCreatesuperuserValidators(t)
	c, _ := newCreatesuperuser(t, nil)
	assertCommandError(t, c.Run([]string{"--noinput", "--username", "joe"}), "You must use --email with --noinput.")
}

// Ported from Django: tests/auth_tests/test_management.py::CreatesuperuserManagementCommandTestCase.test_basic_usage
//
// Check the operation of the createsuperuser management command.
func TestCreatesuperuserBasicUsage(t *testing.T) {
	withCreatesuperuserValidators(t)
	c, out := newCreatesuperuser(t, nil)
	if err := c.Run([]string{"--noinput", "--username", "joe", "--email", "joe@somewhere.org"}); err != nil {
		t.Fatal(err)
	}
	assertTrimmed(t, out, "Superuser created successfully.")
	u := loadUser(t, c.app, "joe")
	if u.Email != "joe@somewhere.org" {
		t.Errorf("email = %q", u.Email)
	}
	// created password should be unusable
	if u.HasUsablePassword() {
		t.Error("the password should be unusable")
	}
}

// Ported from Django: tests/auth_tests/test_management.py::CreatesuperuserManagementCommandTestCase.test_validate_username
func TestCreatesuperuserValidateUsername(t *testing.T) {
	withCreatesuperuserValidators(t)
	c, _ := newCreatesuperuser(t, nil)
	err := c.Run([]string{"--noinput", "--username", "\U0001F920", "--email", "joe@somewhere.org"})
	assertCommandError(t, err, "Enter a valid username. This value may contain only letters, numbers, "+
		"and @/./+/-/_ characters.")
}

// Ported from Django: tests/auth_tests/test_management.py::CreatesuperuserManagementCommandTestCase.test_non_ascii_verbose_name
func TestCreatesuperuserNonASCIIVerboseName(t *testing.T) {
	t.Skip("Djan-Go-Go has no translatable verbose names; the username prompt is fixed")
}

// Ported from Django: tests/auth_tests/test_management.py::CreatesuperuserManagementCommandTestCase.test_verbosity_zero
//
// Output of the management command can be suppressed.
func TestCreatesuperuserVerbosityZero(t *testing.T) {
	withCreatesuperuserValidators(t)
	c, out := newCreatesuperuser(t, nil)
	if err := c.Run([]string{"--noinput", "--username", "joe2", "--email", "joe2@somewhere.org", "--verbosity", "0"}); err != nil {
		t.Fatal(err)
	}
	assertTrimmed(t, out, "")
	u := loadUser(t, c.app, "joe2")
	if u.Email != "joe2@somewhere.org" {
		t.Errorf("email = %q", u.Email)
	}
	if u.HasUsablePassword() {
		t.Error("the password should be unusable")
	}
}

// Ported from Django: tests/auth_tests/test_management.py::CreatesuperuserManagementCommandTestCase.test_email_in_username
func TestCreatesuperuserEmailInUsername(t *testing.T) {
	withCreatesuperuserValidators(t)
	c, _ := newCreatesuperuser(t, nil)
	err := c.Run([]string{"--noinput", "--username", "joe+admin@somewhere.org", "--email", "joe@somewhere.org", "--verbosity", "0"})
	if err != nil {
		t.Fatal(err)
	}
	u := loadUser(t, c.app, "joe+admin@somewhere.org")
	if u.Email != "joe@somewhere.org" {
		t.Errorf("email = %q", u.Email)
	}
	if u.HasUsablePassword() {
		t.Error("the password should be unusable")
	}
}

// Ported from Django: tests/auth_tests/test_management.py::CreatesuperuserManagementCommandTestCase.test_skip_if_not_in_TTY
func TestCreatesuperuserSkipIfNotInTTY(t *testing.T) {
	t.Skip("Djan-Go-Go reads answers line by line when the input is not a terminal")
}

// Ported from Django: tests/auth_tests/test_management.py::CreatesuperuserManagementCommandTestCase.test_passing_stdin
func TestCreatesuperuserPassingStdin(t *testing.T) {
	t.Skip("Djan-Go-Go commands have no stdin option; the input is the In field of the application")
}

// Ported from Django: tests/auth_tests/test_management.py::CreatesuperuserManagementCommandTestCase.test_default_username
//
// createsuperuser uses a default username when one isn't provided. Django
// sets a custom user model here without need; the port uses the user model.
func TestCreatesuperuserDefaultUsername(t *testing.T) {
	withCreatesuperuserValidators(t)
	c, out := newCreatesuperuser(t, mockInputs{
		"password": popper("password", "password"), "username": "", "email": "",
	})
	// Get the default username before creating a user.
	defaultUsername, err := auth.DefaultUsername(context.Background(), c.app.DB, auth.SystemUsername())
	if err != nil {
		t.Fatal(err)
	}
	if defaultUsername == "" {
		t.Skip("the system username gives no default username")
	}
	if err := c.Run(nil); err != nil {
		t.Fatal(err)
	}
	assertTrimmed(t, out, "Superuser created successfully.")
	loadUser(t, c.app, defaultUsername)
}

// Ported from Django: tests/auth_tests/test_management.py::CreatesuperuserManagementCommandTestCase.test_password_validation
//
// Creation should fail if the password fails validation.
func TestCreatesuperuserPasswordValidation(t *testing.T) {
	withCreatesuperuserValidators(t)
	c, out := newCreatesuperuser(t, mockInputs{
		"password": popper("1234567890", "1234567890", "password", "password"),
		"username": "joe1234567890", "email": "", "bypass": "n",
	})
	if err := c.Run(nil); err != nil {
		t.Fatal(err)
	}
	assertTrimmed(t, out, "This password is entirely numeric.\nSuperuser created successfully.")
}

// Ported from Django: tests/auth_tests/test_management.py::CreatesuperuserManagementCommandTestCase.test_validate_password_against_username
func TestCreatesuperuserValidatePasswordAgainstUsername(t *testing.T) {
	withPasswordValidators(t, auth.UserAttributeSimilarityValidator{})
	username := "supremelycomplex"
	c, out := newCreatesuperuser(t, mockInputs{
		"password": popper(username, username, "superduperunguessablepassword", "superduperunguessablepassword"),
		"username": username, "email": "", "bypass": "n",
	})
	if err := c.Run(nil); err != nil {
		t.Fatal(err)
	}
	assertTrimmed(t, out, "The password is too similar to the username.\nSuperuser created successfully.")
}

// Ported from Django: tests/auth_tests/test_management.py::CreatesuperuserManagementCommandTestCase.test_blank_username
//
// Creation fails if --username is blank.
func TestCreatesuperuserBlankUsername(t *testing.T) {
	withCreatesuperuserValidators(t)
	c, _ := newCreatesuperuser(t, nil)
	assertCommandError(t, c.Run([]string{"--username", ""}), "Username cannot be blank.")
}

// Ported from Django: tests/auth_tests/test_management.py::CreatesuperuserManagementCommandTestCase.test_blank_username_non_interactive
func TestCreatesuperuserBlankUsernameNonInteractive(t *testing.T) {
	withCreatesuperuserValidators(t)
	c, _ := newCreatesuperuser(t, nil)
	assertCommandError(t, c.Run([]string{"--username", "", "--noinput"}), "Username cannot be blank.")
}

// Ported from Django: tests/auth_tests/test_management.py::CreatesuperuserManagementCommandTestCase.test_blank_email_allowed_non_interactive
func TestCreatesuperuserBlankEmailAllowedNonInteractive(t *testing.T) {
	withCreatesuperuserValidators(t)
	c, out := newCreatesuperuser(t, nil)
	if err := c.Run([]string{"--email", "", "--username", "joe", "--noinput"}); err != nil {
		t.Fatal(err)
	}
	assertTrimmed(t, out, "Superuser created successfully.")
	if u := loadUser(t, c.app, "joe"); u.Email != "" {
		t.Errorf("email = %q, want empty", u.Email)
	}
}

// Ported from Django: tests/auth_tests/test_management.py::CreatesuperuserManagementCommandTestCase.test_blank_email_allowed_non_interactive_environment_variable
func TestCreatesuperuserBlankEmailAllowedNonInteractiveEnvironmentVariable(t *testing.T) {
	withCreatesuperuserValidators(t)
	c, out := newCreatesuperuser(t, nil)
	t.Setenv("DJANGO_SUPERUSER_EMAIL", "")
	if err := c.Run([]string{"--username", "joe", "--noinput"}); err != nil {
		t.Fatal(err)
	}
	assertTrimmed(t, out, "Superuser created successfully.")
	if u := loadUser(t, c.app, "joe"); u.Email != "" {
		t.Errorf("email = %q, want empty", u.Email)
	}
}

// Ported from Django: tests/auth_tests/test_management.py::CreatesuperuserManagementCommandTestCase.test_password_validation_bypass
//
// Password validation can be bypassed by entering 'y' at the prompt.
func TestCreatesuperuserPasswordValidationBypass(t *testing.T) {
	withCreatesuperuserValidators(t)
	c, out := newCreatesuperuser(t, mockInputs{
		"password": "1234567890", "username": "joe1234567890", "email": "", "bypass": "y",
	})
	if err := c.Run(nil); err != nil {
		t.Fatal(err)
	}
	assertTrimmed(t, out, "This password is entirely numeric.\nSuperuser created successfully.")
}

// Ported from Django: tests/auth_tests/test_management.py::CreatesuperuserManagementCommandTestCase.test_invalid_username
//
// Creation fails if the username fails validation.
func TestCreatesuperuserInvalidUsername(t *testing.T) {
	withCreatesuperuserValidators(t)
	// Enter an invalid (too long) username first and then a valid one.
	invalidUsername := strings.Repeat("x", auth.UsernameMaxLength) + "y"
	c, out := newCreatesuperuser(t, mockInputs{
		"password": popper("password", "password"),
		"username": popper(invalidUsername, "janet"), "email": "",
	})
	if err := c.Run(nil); err != nil {
		t.Fatal(err)
	}
	assertTrimmed(t, out, fmt.Sprintf("Error: Ensure this value has at most %d characters (it has %d).\n"+
		"Superuser created successfully.", auth.UsernameMaxLength, len(invalidUsername)))
}

// Ported from Django: tests/auth_tests/test_management.py::CreatesuperuserManagementCommandTestCase.test_keyboard_interrupt
func TestCreatesuperuserKeyboardInterrupt(t *testing.T) {
	t.Skip("Go has no KeyboardInterrupt; the end of the input stops the command with an error")
}

// Ported from Django: tests/auth_tests/test_management.py::CreatesuperuserManagementCommandTestCase.test_existing_username
//
// Creation fails if the username already exists.
func TestCreatesuperuserExistingUsername(t *testing.T) {
	withCreatesuperuserValidators(t)
	c, out := newCreatesuperuser(t, mockInputs{
		"password": popper("password", "password"),
		"username": popper("janet", "joe"), "email": "",
	})
	if _, err := auth.CreateUser(context.Background(), c.app.DB, "janet", "", "", false, false, true); err != nil {
		t.Fatal(err)
	}
	if err := c.Run(nil); err != nil {
		t.Fatal(err)
	}
	assertTrimmed(t, out, "Error: That username is already taken.\nSuperuser created successfully.")
}

// Ported from Django: tests/auth_tests/test_management.py::CreatesuperuserManagementCommandTestCase.test_existing_username_non_interactive
//
// Creation fails if the username already exists. Django sets a custom user
// model with a unique constraint here; the port uses the user model.
func TestCreatesuperuserExistingUsernameNonInteractive(t *testing.T) {
	withCreatesuperuserValidators(t)
	c, _ := newCreatesuperuser(t, nil)
	if _, err := auth.CreateUser(context.Background(), c.app.DB, "janet", "", "", false, false, true); err != nil {
		t.Fatal(err)
	}
	err := c.Run([]string{"--username", "janet", "--email", "", "--noinput"})
	assertCommandError(t, err, "Error: That username is already taken.")
}

// Ported from Django: tests/auth_tests/test_management.py::CreatesuperuserManagementCommandTestCase.test_existing_username_provided_via_option_and_interactive
//
// The command gets --username janet and runs interactively.
func TestCreatesuperuserExistingUsernameProvidedViaOptionAndInteractive(t *testing.T) {
	withCreatesuperuserValidators(t)
	c, out := newCreatesuperuser(t, mockInputs{
		"password": popper("password", "password"), "username": "janet1", "email": "test@test.com",
	})
	if _, err := auth.CreateUser(context.Background(), c.app.DB, "janet", "", "", false, false, true); err != nil {
		t.Fatal(err)
	}
	if err := c.Run([]string{"--username", "janet"}); err != nil {
		t.Fatal(err)
	}
	assertTrimmed(t, out, "Error: That username is already taken.\nSuperuser created successfully.")
}

// Ported from Django: tests/auth_tests/test_management.py::CreatesuperuserManagementCommandTestCase.test_validation_mismatched_passwords
//
// Creation should fail if the user enters mismatched passwords.
func TestCreatesuperuserValidationMismatchedPasswords(t *testing.T) {
	withCreatesuperuserValidators(t)
	// The first two passwords do not match, but the second two do match and
	// are valid.
	c, out := newCreatesuperuser(t, mockInputs{
		"password": popper("password", "not password", "password2", "password2"),
		"username": "joe1234567890", "email": "",
	})
	if err := c.Run(nil); err != nil {
		t.Fatal(err)
	}
	assertTrimmed(t, out, "Error: Your passwords didn't match.\nSuperuser created successfully.")
}

// Ported from Django: tests/auth_tests/test_management.py::CreatesuperuserManagementCommandTestCase.test_validation_blank_password_entered
//
// Creation should fail if the user enters blank passwords.
func TestCreatesuperuserValidationBlankPasswordEntered(t *testing.T) {
	withCreatesuperuserValidators(t)
	// The first two passwords are empty strings, but the second two are
	// valid.
	c, out := newCreatesuperuser(t, mockInputs{
		"password": popper("", "", "password2", "password2"),
		"username": "joe1234567890", "email": "",
	})
	if err := c.Run(nil); err != nil {
		t.Fatal(err)
	}
	assertTrimmed(t, out, "Error: Blank passwords aren't allowed.\nSuperuser created successfully.")
}

// Ported from Django: tests/auth_tests/test_management.py::CreatesuperuserManagementCommandTestCase.test_ignore_environment_variable_non_interactive
//
// Environment variables are ignored in non-interactive mode, if provided by
// command line arguments.
func TestCreatesuperuserIgnoreEnvironmentVariableNonInteractive(t *testing.T) {
	withCreatesuperuserValidators(t)
	c, _ := newCreatesuperuser(t, nil)
	t.Setenv("DJANGO_SUPERUSER_USERNAME", "test_superuser")
	t.Setenv("DJANGO_SUPERUSER_EMAIL", "joe@somewhere.org")
	err := c.Run([]string{"--noinput", "--username", "cmd_superuser", "--email", "cmd@somewhere.org", "--verbosity", "0"})
	if err != nil {
		t.Fatal(err)
	}
	u := loadUser(t, c.app, "cmd_superuser")
	if u.Email != "cmd@somewhere.org" {
		t.Errorf("email = %q", u.Email)
	}
	if u.HasUsablePassword() {
		t.Error("the password should be unusable")
	}
}

// Ported from Django: tests/auth_tests/test_management.py::CreatesuperuserManagementCommandTestCase.test_ignore_environment_variable_interactive
//
// Environment variables are ignored in interactive mode.
func TestCreatesuperuserIgnoreEnvironmentVariableInteractive(t *testing.T) {
	withCreatesuperuserValidators(t)
	c, _ := newCreatesuperuser(t, mockInputs{"password": "cmd_password"})
	t.Setenv("DJANGO_SUPERUSER_PASSWORD", "test_password")
	t.Setenv("DJANGO_SUPERUSER_USERNAME", "test_superuser")
	t.Setenv("DJANGO_SUPERUSER_EMAIL", "joe@somewhere.org")
	err := c.Run([]string{"--username", "cmd_superuser", "--email", "cmd@somewhere.org", "--verbosity", "0"})
	if err != nil {
		t.Fatal(err)
	}
	u := loadUser(t, c.app, "cmd_superuser")
	if u.Email != "cmd@somewhere.org" {
		t.Errorf("email = %q", u.Email)
	}
	if !u.CheckPassword("cmd_password") {
		t.Error("the password of the prompt was not set")
	}
}

// Ported from Django: tests/auth_tests/test_management.py::MultiDBCreatesuperuserTestCase.test_createsuperuser_command_with_database_option
//
// createsuperuser --database should operate on the specified DB.
func TestCreatesuperuserCommandWithDatabaseOption(t *testing.T) {
	clearSuperuserEnv(t)
	app := newMultiDBSuperuserApp(t)
	out := app.Out.(*bytes.Buffer)
	c := &createsuperuserCommand{app: app, stderr: out}
	err := c.Run([]string{"--noinput", "--username", "joe", "--email", "joe@somewhere.org", "--database", "other"})
	if err != nil {
		t.Fatal(err)
	}
	assertTrimmed(t, out, "Superuser created successfully.")
	user, err := orm.Query[auth.User](app.Database("other")).Get(context.Background(), "username", "joe")
	if err != nil {
		t.Fatal(err)
	}
	djangotest.AssertEqual(t, user.Email, "joe@somewhere.org")
}

// Ported from Django: tests/auth_tests/test_management.py::MultiDBCreatesuperuserTestCase.test_createsuperuser_command_suggested_username_with_database_option
func TestCreatesuperuserCommandSuggestedUsernameWithDatabaseOption(t *testing.T) {
	clearSuperuserEnv(t)
	app := newMultiDBSuperuserApp(t)
	other := app.Database("other")
	ctx := context.Background()
	defaultUsername, err := auth.DefaultUsername(ctx, other, auth.SystemUsername())
	if err != nil {
		t.Fatal(err)
	}
	if defaultUsername == "" {
		t.Skip("the system username gives no default username")
	}
	exists := func(username string) bool {
		t.Helper()
		ok, err := orm.Query[auth.User](other).Filter("username", username).Exists(ctx)
		if err != nil {
			t.Fatal(err)
		}
		return ok
	}

	// test_other_create_with_suggested_username
	c := &createsuperuserCommand{app: app, stderr: app.Out}
	mockInputs{"password": "nopasswd", "username": "", "email": ""}.install(t, c, nil)
	if err := c.Run([]string{"--verbosity", "0", "--database", "other"}); err != nil {
		t.Fatal(err)
	}
	djangotest.AssertEqual(t, exists(defaultUsername), true)

	// test_other_no_suggestion
	c = &createsuperuserCommand{app: app, stderr: app.Out}
	mockInputs{"password": "nopasswd", "Username: ": "other", "email": ""}.install(t, c, nil)
	if err := c.Run([]string{"--verbosity", "0", "--database", "other"}); err != nil {
		t.Fatal(err)
	}
	djangotest.AssertEqual(t, exists("other"), true)
}

// Ported from Django: tests/auth_tests/test_management.py::CreatesuperuserManagementCommandTestCase.test_swappable_user
//
// A superuser can be created when a custom user model is in use.
func TestCreatesuperuserSwappableUser(t *testing.T) {
	withCreatesuperuserValidators(t)
	c, out := newCustomCreatesuperuser(t, "CustomUser", nil)
	err := c.Run([]string{
		"--noinput", "--email", "joe@somewhere.org", "--date_of_birth", "1976-04-01", "--first_name", "Joe",
	})
	if err != nil {
		t.Fatal(err)
	}
	assertTrimmed(t, out, "Superuser created successfully.")
	u, err := orm.Query[CustomUser](c.app.DB).Get(context.Background(), "email", "joe@somewhere.org")
	if err != nil {
		t.Fatal(err)
	}
	if want := (orm.Date{Year: 1976, Month: time.April, Day: 1}); u.DateOfBirth != want {
		t.Errorf("date of birth = %v, want %v", u.DateOfBirth, want)
	}
	// created password should be unusable
	if u.HasUsablePassword() {
		t.Error("the password should be unusable")
	}
	// The create_superuser of the manager of CustomUser makes an admin.
	if !u.IsAdmin {
		t.Error("the superuser is no admin")
	}
}

// Ported from Django: tests/auth_tests/test_management.py::CreatesuperuserManagementCommandTestCase.test_swappable_user_missing_required_field
//
// A custom superuser won't be created when a required field isn't provided.
func TestCreatesuperuserSwappableUserMissingRequiredField(t *testing.T) {
	withCreatesuperuserValidators(t)
	c, _ := newCustomCreatesuperuser(t, "CustomUser", nil)
	assertCommandError(t, c.Run([]string{"--noinput"}), "You must use --email with --noinput.")
	n, err := orm.Query[CustomUser](c.app.DB).Count(context.Background())
	if err != nil {
		t.Fatal(err)
	}
	if n != 0 {
		t.Errorf("count = %d, want 0", n)
	}
}

// Ported from Django: tests/auth_tests/test_management.py::CreatesuperuserManagementCommandTestCase.test_swappable_user_username_non_unique
//
// Django also sets AUTHENTICATION_BACKENDS, which silences the system check
// of the username that is not unique; the command runs no checks.
func TestCreatesuperuserSwappableUserUsernameNonUnique(t *testing.T) {
	withCreatesuperuserValidators(t)
	c, out := newCustomCreatesuperuser(t, "CustomUserNonUniqueUsername", mockInputs{
		"username": "joe", "password": "nopasswd",
	})
	for range 2 {
		out.Reset()
		if err := c.Run([]string{"--email", "joe@somewhere.org"}); err != nil {
			t.Fatal(err)
		}
		assertTrimmed(t, out, "Superuser created successfully.")
	}
	n, err := orm.Query[CustomUserNonUniqueUsername](c.app.DB).Filter("username", "joe").Count(context.Background())
	if err != nil {
		t.Fatal(err)
	}
	if n != 2 {
		t.Errorf("count = %d, want 2", n)
	}
}

// Ported from Django: tests/auth_tests/test_management.py::CreatesuperuserManagementCommandTestCase.test_fields_with_fk
func TestCreatesuperuserFieldsWithFK(t *testing.T) {
	withCreatesuperuserValidators(t)
	c, out := newCustomCreatesuperuser(t, "CustomUserWithFK", nil)
	group := mustCreate(t, c.app, &auth.Group{Name: "mygroup"})
	email := mustCreate(t, c.app, &Email{Email: "mymail@gmail.com"})
	err := c.Run([]string{
		"--noinput", "--username", fmt.Sprint(email.ID), "--email", email.Email, "--group", fmt.Sprint(group.ID),
	})
	if err != nil {
		t.Fatal(err)
	}
	assertTrimmed(t, out, "Superuser created successfully.")
	assertUserWithFK(t, c.app, email, group)

	nonExistentEmail := "mymail2@gmail.com"
	err = c.Run([]string{"--noinput", "--username", fmt.Sprint(email.ID), "--email", nonExistentEmail})
	assertCommandError(t, err, fmt.Sprintf("email instance with email '%s' is not a valid choice.", nonExistentEmail))
}

// Ported from Django: tests/auth_tests/test_management.py::CreatesuperuserManagementCommandTestCase.test_fields_with_fk_interactive
func TestCreatesuperuserFieldsWithFKInteractive(t *testing.T) {
	withCreatesuperuserValidators(t)
	c, out := newCustomCreatesuperuser(t, "CustomUserWithFK", nil)
	group := mustCreate(t, c.app, &auth.Group{Name: "mygroup"})
	email := mustCreate(t, c.app, &Email{Email: "mymail@gmail.com"})
	mockInputs{
		"password":              "nopasswd",
		"Username (Email.id): ": fmt.Sprint(email.ID),
		"Email (Email.email): ": email.Email,
		"Group (Group.id): ":    fmt.Sprint(group.ID),
	}.install(t, c, nil)
	if err := c.Run(nil); err != nil {
		t.Fatal(err)
	}
	assertTrimmed(t, out, "Superuser created successfully.")
	assertUserWithFK(t, c.app, email, group)
}

// Ported from Django: tests/auth_tests/test_management.py::CreatesuperuserManagementCommandTestCase.test_fields_with_fk_via_option_interactive
func TestCreatesuperuserFieldsWithFKViaOptionInteractive(t *testing.T) {
	withCreatesuperuserValidators(t)
	c, out := newCustomCreatesuperuser(t, "CustomUserWithFK", mockInputs{"password": "nopasswd"})
	group := mustCreate(t, c.app, &auth.Group{Name: "mygroup"})
	email := mustCreate(t, c.app, &Email{Email: "mymail@gmail.com"})
	err := c.Run([]string{"--username", fmt.Sprint(email.ID), "--email", email.Email, "--group", fmt.Sprint(group.ID)})
	if err != nil {
		t.Fatal(err)
	}
	assertTrimmed(t, out, "Superuser created successfully.")
	assertUserWithFK(t, c.app, email, group)
}

// Ported from Django: tests/auth_tests/test_management.py::CreatesuperuserManagementCommandTestCase.test_validate_fk
//
// The new database has no groups, as after Django's
// Group.objects.all().delete().
func TestCreatesuperuserValidateFK(t *testing.T) {
	withCreatesuperuserValidators(t)
	c, _ := newCustomCreatesuperuser(t, "CustomUserWithFK", nil)
	email := mustCreate(t, c.app, &Email{Email: "mymail@gmail.com"})
	nonexistentGroupID := 1
	err := c.Run([]string{
		"--noinput", "--username", fmt.Sprint(email.ID), "--email", email.Email,
		"--group", fmt.Sprint(nonexistentGroupID), "--verbosity", "0",
	})
	assertCommandError(t, err, fmt.Sprintf("group instance with id %d is not a valid choice.", nonexistentGroupID))
}

// Ported from Django: tests/auth_tests/test_management.py::CreatesuperuserManagementCommandTestCase.test_validate_fk_environment_variable
func TestCreatesuperuserValidateFKEnvironmentVariable(t *testing.T) {
	withCreatesuperuserValidators(t)
	c, _ := newCustomCreatesuperuser(t, "CustomUserWithFK", nil)
	email := mustCreate(t, c.app, &Email{Email: "mymail@gmail.com"})
	nonexistentGroupID := 1
	t.Setenv("DJANGO_SUPERUSER_GROUP", fmt.Sprint(nonexistentGroupID))
	err := c.Run([]string{"--noinput", "--username", fmt.Sprint(email.ID), "--email", email.Email, "--verbosity", "0"})
	assertCommandError(t, err, fmt.Sprintf("group instance with id %d is not a valid choice.", nonexistentGroupID))
}

// Ported from Django: tests/auth_tests/test_management.py::CreatesuperuserManagementCommandTestCase.test_validate_fk_via_option_interactive
func TestCreatesuperuserValidateFKViaOptionInteractive(t *testing.T) {
	withCreatesuperuserValidators(t)
	c, _ := newCustomCreatesuperuser(t, "CustomUserWithFK", nil)
	email := mustCreate(t, c.app, &Email{Email: "mymail@gmail.com"})
	nonexistentGroupID := 1
	mockInputs{
		"password":              "nopasswd",
		"Username (Email.id): ": fmt.Sprint(email.ID),
		"Email (Email.email): ": email.Email,
	}.install(t, c, nil)
	err := c.Run([]string{"--group", fmt.Sprint(nonexistentGroupID), "--verbosity", "0"})
	assertCommandError(t, err, fmt.Sprintf("group instance with id %d is not a valid choice.", nonexistentGroupID))
}

// Ported from Django: tests/auth_tests/test_management.py::CreatesuperuserManagementCommandTestCase.test_fields_with_m2m
func TestCreatesuperuserFieldsWithM2M(t *testing.T) {
	withCreatesuperuserValidators(t)
	c, out := newCustomCreatesuperuser(t, "CustomUserWithM2m", nil)
	orgID1 := mustCreate(t, c.app, &Organization{Name: "Organization 1"}).ID
	orgID2 := mustCreate(t, c.app, &Organization{Name: "Organization 2"}).ID
	err := c.Run([]string{"--noinput", "--username", "joe", "--orgs", fmt.Sprint(orgID1), "--orgs", fmt.Sprint(orgID2)})
	if err != nil {
		t.Fatal(err)
	}
	assertTrimmed(t, out, "Superuser created successfully.")
	assertOrgCount(t, c.app, "joe", 2)
}

// Ported from Django: tests/auth_tests/test_management.py::CreatesuperuserManagementCommandTestCase.test_fields_with_m2m_interactive
func TestCreatesuperuserFieldsWithM2MInteractive(t *testing.T) {
	withCreatesuperuserValidators(t)
	c, out := newCustomCreatesuperuser(t, "CustomUserWithM2M", nil)
	orgID1 := mustCreate(t, c.app, &Organization{Name: "Organization 1"}).ID
	orgID2 := mustCreate(t, c.app, &Organization{Name: "Organization 2"}).ID
	mockInputs{
		"password":                 "nopasswd",
		"Username: ":               "joe",
		"Orgs (Organization.id): ": fmt.Sprintf("%d, %d", orgID1, orgID2),
	}.install(t, c, nil)
	if err := c.Run(nil); err != nil {
		t.Fatal(err)
	}
	assertTrimmed(t, out, "Superuser created successfully.")
	assertOrgCount(t, c.app, "joe", 2)
}

// Ported from Django: tests/auth_tests/test_management.py::CreatesuperuserManagementCommandTestCase.test_fields_with_m2m_interactive_blank
func TestCreatesuperuserFieldsWithM2MInteractiveBlank(t *testing.T) {
	withCreatesuperuserValidators(t)
	c, out := newCustomCreatesuperuser(t, "CustomUserWithM2M", nil)
	orgID := mustCreate(t, c.app, &Organization{Name: "Organization"}).ID
	mockInputs{
		"password":   "nopasswd",
		"Username: ": "joe",
		// Django pops the entered organizations from the end.
		"Orgs (Organization.id): ": popper(" ", fmt.Sprint(orgID)),
	}.install(t, c, nil)
	if err := c.Run(nil); err != nil {
		t.Fatal(err)
	}
	assertTrimmed(t, out, "Error: This field cannot be blank.\nSuperuser created successfully.")
}

// Ported from Django: tests/auth_tests/test_management.py::CreatesuperuserManagementCommandTestCase.test_fields_with_m2m_and_through
func TestCreatesuperuserFieldsWithM2MAndThrough(t *testing.T) {
	c, _ := newCustomCreatesuperuser(t, "CustomUserWithM2MThrough", nil)
	assertCommandError(t, c.Run(nil),
		"Required field 'orgs' specifies a many-to-many relation through model, which is not supported.")
}

// Ported from Django: tests/auth_tests/test_management.py::CreatesuperuserManagementCommandTestCase.test_validate_password_against_required_fields
func TestCreatesuperuserValidatePasswordAgainstRequiredFields(t *testing.T) {
	withPasswordValidators(t, auth.UserAttributeSimilarityValidator{})
	firstName := "josephine"
	c, out := newCustomCreatesuperuser(t, "CustomUser", mockInputs{
		"password":   popper(firstName, firstName, "superduperunguessablepassword", "superduperunguessablepassword"),
		"username":   "whatever",
		"first_name": firstName, "date_of_birth": "1970-01-01", "email": "joey@example.com", "bypass": "n",
	})
	if err := c.Run(nil); err != nil {
		t.Fatal(err)
	}
	assertTrimmed(t, out, "The password is too similar to the first name.\nSuperuser created successfully.")
}

// Ported from Django: tests/auth_tests/test_management.py::CreatesuperuserManagementCommandTestCase.test_validate_password_against_required_fields_via_option
func TestCreatesuperuserValidatePasswordAgainstRequiredFieldsViaOption(t *testing.T) {
	withPasswordValidators(t, auth.UserAttributeSimilarityValidator{})
	firstName := "josephine"
	c, out := newCustomCreatesuperuser(t, "CustomUser", mockInputs{
		"password": popper(firstName, firstName, "superduperunguessablepassword", "superduperunguessablepassword"),
		"bypass":   "n",
	})
	err := c.Run([]string{"--first_name", firstName, "--date_of_birth", "1970-01-01", "--email", "joey@example.com"})
	if err != nil {
		t.Fatal(err)
	}
	assertTrimmed(t, out, "The password is too similar to the first name.\nSuperuser created successfully.")
}

// Ported from Django: tests/auth_tests/test_management.py::CreatesuperuserManagementCommandTestCase.test_existing_username_meta_unique_constraint
//
// Creation fails if the username already exists and a custom user model has
// UniqueConstraint.
func TestCreatesuperuserExistingUsernameMetaUniqueConstraint(t *testing.T) {
	withCreatesuperuserValidators(t)
	c, out := newCustomCreatesuperuser(t, "CustomUserWithUniqueConstraint", nil)
	user := mustCreate(t, c.app, &CustomUserWithUniqueConstraint{Username: "janet"})
	// Enter the existing username first and then a new one.
	mockInputs{"password": popper("password", "password"), "username": popper(user.Username, "joe")}.install(t, c, nil)
	if err := c.Run(nil); err != nil {
		t.Fatal(err)
	}
	assertTrimmed(t, out, "Error: That username is already taken.\nSuperuser created successfully.")
}

// Ported from Django: tests/auth_tests/test_management.py::CreatesuperuserManagementCommandTestCase.test_usermodel_without_password
func TestCreatesuperuserUsermodelWithoutPassword(t *testing.T) {
	t.Skip("Djan-Go-Go user models always have the password field of AbstractBaseUser")
}

// Ported from Django: tests/auth_tests/test_management.py::CreatesuperuserManagementCommandTestCase.test_usermodel_without_password_interactive
func TestCreatesuperuserUsermodelWithoutPasswordInteractive(t *testing.T) {
	t.Skip("Djan-Go-Go user models always have the password field of AbstractBaseUser")
}

// Ported from Django: tests/auth_tests/test_management.py::CreatesuperuserManagementCommandTestCase.test_environment_variable_non_interactive
func TestCreatesuperuserEnvironmentVariableNonInteractive(t *testing.T) {
	withCreatesuperuserValidators(t)
	c, _ := newCreatesuperuser(t, nil)
	t.Setenv("DJANGO_SUPERUSER_PASSWORD", "test_password")
	t.Setenv("DJANGO_SUPERUSER_USERNAME", "test_superuser")
	t.Setenv("DJANGO_SUPERUSER_EMAIL", "joe@somewhere.org")
	t.Setenv("DJANGO_SUPERUSER_FIRST_NAME", "ignored_first_name")
	if err := c.Run([]string{"--noinput", "--verbosity", "0"}); err != nil {
		t.Fatal(err)
	}
	u := loadUser(t, c.app, "test_superuser")
	if u.Email != "joe@somewhere.org" {
		t.Errorf("email = %q", u.Email)
	}
	if !u.CheckPassword("test_password") {
		t.Error("the password of DJANGO_SUPERUSER_PASSWORD was not set")
	}
	// Environment variables are ignored for non-required fields.
	if u.FirstName != "" {
		t.Errorf("first name = %q, want empty", u.FirstName)
	}
}

// Ported from Django: tests/auth_tests/test_management.py::CreatesuperuserManagementCommandTestCase.test_environment_variable_m2m_non_interactive
func TestCreatesuperuserEnvironmentVariableM2MNonInteractive(t *testing.T) {
	withCreatesuperuserValidators(t)
	c, out := newCustomCreatesuperuser(t, "CustomUserWithM2m", nil)
	orgID1 := mustCreate(t, c.app, &Organization{Name: "Organization 1"}).ID
	orgID2 := mustCreate(t, c.app, &Organization{Name: "Organization 2"}).ID
	t.Setenv("DJANGO_SUPERUSER_ORGS", fmt.Sprintf("%d,%d", orgID1, orgID2))
	if err := c.Run([]string{"--noinput", "--username", "joe"}); err != nil {
		t.Fatal(err)
	}
	assertTrimmed(t, out, "Superuser created successfully.")
	assertOrgCount(t, c.app, "joe", 2)
}
