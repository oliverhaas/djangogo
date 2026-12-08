package auth_test

import (
	"context"
	"testing"
	"time"

	"github.com/oliverhaas/djangogo/contrib/auth"
	"github.com/oliverhaas/djangogo/djangotest"
	"github.com/oliverhaas/djangogo/mail"
	"github.com/oliverhaas/djangogo/orm"
)

// Ported from Django: tests/auth_tests/test_models.py::NaturalKeysTestCase.test_user_natural_key
func TestUserNaturalKey(t *testing.T) {
	eachDB(t, func(t *testing.T, db *orm.DB) {
		staff := createUser(t, db, "staff", "")
		got, err := (*auth.User)(nil).GetByNaturalKey(context.Background(), db, "staff")
		must(t, err)
		djangotest.AssertEqual(t, got.(*auth.User).ID, staff.ID)
		djangotest.AssertSequenceEqual(t, staff.NaturalKey(), []any{"staff"})
	})
}

// Ported from Django: tests/auth_tests/test_models.py::NaturalKeysTestCase.test_group_natural_key
func TestGroupNaturalKey(t *testing.T) {
	eachDB(t, func(t *testing.T, db *orm.DB) {
		users := createGroup(t, db, "users")
		got, err := (*auth.Group)(nil).GetByNaturalKey(context.Background(), db, "users")
		must(t, err)
		djangotest.AssertEqual(t, got.(*auth.Group).ID, users.ID)
		djangotest.AssertSequenceEqual(t, users.NaturalKey(), []any{"users"})
	})
}

// Ported from Django: tests/auth_tests/test_models.py::LoadDataWithNaturalKeysAndMultipleDatabasesTestCase.test_load_data_with_user_permissions
func TestPermissionNaturalKey(t *testing.T) {
	eachDB(t, func(t *testing.T, db *orm.DB) {
		ctx := context.Background()
		_, err := auth.SyncPermissions(ctx, db)
		must(t, err)
		got, err := (*auth.Permission)(nil).GetByNaturalKey(ctx, db, "add_user", "auth", "user")
		must(t, err)
		perm := got.(*auth.Permission)
		nk, err := perm.NaturalKeyContext(ctx, db)
		must(t, err)
		djangotest.AssertSequenceEqual(t, nk, []any{"add_user", "auth", "user"})
		djangotest.AssertSequenceEqual(t, perm.NaturalKeyDependencies(), []string{"contenttypes.contenttype"})
	})
}

// Ported from Django: tests/auth_tests/test_models.py::UserManagerTestCase.test_create_user
func TestCreateUser(t *testing.T) {
	eachDB(t, func(t *testing.T, db *orm.DB) {
		const emailLowercase = "normal@normal.com"
		user, err := auth.CreateUser(context.Background(), db, "user", emailLowercase, "", false, false, true)
		must(t, err)
		djangotest.AssertEqual(t, user.Email, emailLowercase)
		djangotest.AssertEqual(t, user.Username, "user")
		djangotest.AssertEqual(t, user.HasUsablePassword(), false)
	})
}

// Ported from Django: tests/auth_tests/test_models.py::UserManagerTestCase.test_create_user_email_domain_normalize_rfc3696
//
// According to RFC 3696 Section 3 the "@" symbol can be part of the local part
// of an email address.
func TestCreateUserEmailDomainNormalizeRFC3696(t *testing.T) {
	djangotest.AssertEqual(t, auth.NormalizeEmail(`Abc\@DEF@EXAMPLE.com`), `Abc\@DEF@example.com`)
}

// Ported from Django: tests/auth_tests/test_models.py::UserManagerTestCase.test_create_user_email_domain_normalize
func TestCreateUserEmailDomainNormalize(t *testing.T) {
	djangotest.AssertEqual(t, auth.NormalizeEmail("normal@DOMAIN.COM"), "normal@domain.com")
}

// Ported from Django: tests/auth_tests/test_models.py::UserManagerTestCase.test_create_user_email_domain_normalize_with_whitespace
func TestCreateUserEmailDomainNormalizeWithWhitespace(t *testing.T) {
	djangotest.AssertEqual(t, auth.NormalizeEmail(`email\ with_whitespace@D.COM`), `email\ with_whitespace@d.com`)
}

// Ported from Django: tests/auth_tests/test_models.py::UserManagerTestCase.test_empty_username
//
// Django raises ValueError("The given username must be set"); here the caller
// gets the sentinel error ErrEmptyUsername.
func TestCreateUserEmptyUsername(t *testing.T) {
	db := newTestDB(t)
	_, err := auth.CreateUser(context.Background(), db, "", "", "", false, false, true)
	djangotest.AssertErrorIs(t, err, auth.ErrEmptyUsername)
}

// Ported from Django: tests/auth_tests/test_models.py::UserManagerTestCase.test_create_user_is_staff
func TestCreateUserIsStaff(t *testing.T) {
	db := newTestDB(t)
	const email = "normal@normal.com"
	user, err := auth.CreateUser(context.Background(), db, "user", email, "", true, false, true)
	must(t, err)
	djangotest.AssertEqual(t, user.Email, email)
	djangotest.AssertEqual(t, user.Username, "user")
	djangotest.AssertEqual(t, user.IsStaff, true)
}

// Ported from Django: tests/auth_tests/test_models.py::UserManagerTestCase.test_create_super_user_raises_error_on_false_is_superuser
func TestCreateSuperuserRaisesErrorOnFalseIsSuperuser(t *testing.T) {
	assertSuperuserFlagError(t, "is_superuser", "auth: superuser must have is_superuser=True")
}

// Ported from Django: tests/auth_tests/test_models.py::UserManagerTestCase.test_create_superuser_raises_error_on_false_is_staff
func TestCreateSuperuserRaisesErrorOnFalseIsStaff(t *testing.T) {
	assertSuperuserFlagError(t, "is_staff", "auth: superuser must have is_staff=True")
}

// assertSuperuserFlagError checks that CreateModelSuperuser fails with msg
// when flag is false.
func assertSuperuserFlagError(t *testing.T, flag, msg string) {
	t.Helper()
	db := newTestDB(t)
	m, err := auth.GetUserModel(db.Registry())
	must(t, err)
	_, err = auth.CreateModelSuperuser(context.Background(), db, m, map[string]any{
		"username": "test", "email": "test@test.com", "password": "test", flag: false,
	})
	if err == nil {
		t.Fatalf("CreateModelSuperuser with %s false returned no error", flag)
	}
	djangotest.AssertEqual(t, err.Error(), msg)
	n, err := orm.Query[auth.User](db).Count(context.Background())
	must(t, err)
	djangotest.AssertEqual(t, n, int64(0))
}

// No Go counterpart: tests/auth_tests/test_models.py::UserManagerTestCase.test_runpython_manager_methods
// tests the managers of the historical models of a migration; Go migrations
// have no historical models.

// Ported from Django: tests/auth_tests/test_models.py::AbstractBaseUserTests.test_has_usable_password
//
// Passwords are usable even if they don't correspond to a configured hasher.
func TestHasUsablePassword(t *testing.T) {
	user := &auth.User{Password: "some-gibbberish"}
	djangotest.AssertEqual(t, user.HasUsablePassword(), true)
}

// No Go counterpart: tests/auth_tests/test_models.py::AbstractBaseUserTests.test_normalize_username
// passes an int username; NormalizeUsername takes a string.

// Ported from Django: tests/auth_tests/test_models.py::AbstractBaseUserTests.test_clean_normalize_username
//
// Only the auth.User subtest is ported: the Clean of AbstractBaseUser
// cannot reach the username field of a custom model that embeds it.
func TestCleanNormalizeUsername(t *testing.T) {
	const ohmUsername = "iamthe\u2126" // U+2126 OHM SIGN
	user := &auth.User{Username: ohmUsername, Password: "foo"}
	must(t, user.Clean())
	username := user.GetUsername()
	if username == ohmUsername {
		t.Fatalf("username %q is not normalized", username)
	}
	djangotest.AssertEqual(t, username, "iamthe\u03a9") // U+03A9 GREEK CAPITAL LETTER OMEGA
}

// Ported from Django: tests/auth_tests/test_models.py::AbstractBaseUserTests.test_default_email
//
// Django asks AbstractBaseUser itself; a port asks a model that embeds it and
// names no email field.
func TestDefaultEmail(t *testing.T) {
	reg := djangotest.NewRegistry(t, customUserModels(nil)...)
	djangotest.AssertEqual(t, auth.EmailFieldName(userModel(t, reg, &CustomUser{})), "email")
}

// Ported from Django: tests/auth_tests/test_models.py::AbstractBaseUserTests.test_custom_email
func TestCustomEmail(t *testing.T) {
	reg := djangotest.NewRegistry(t, customUserModels(nil)...)
	djangotest.AssertEqual(t, auth.EmailFieldName(userModel(t, reg, &CustomEmailField{})), "email_address")
}

// Ported from Django: tests/auth_tests/test_models.py::AbstractUserTestCase.test_email_user
//
// The keyword arguments of send_mail that the test passes are their
// defaults, so the port passes no options.
func TestEmailUser(t *testing.T) {
	djangotest.LocmemMail(t)
	user := &auth.User{Email: "foo@bar.com"}
	must(t, user.EmailUser("Subject here", "This is a message", "from@domain.com"))
	outbox := mail.Outbox()
	djangotest.AssertEqual(t, len(outbox), 1)
	message := outbox[0]
	djangotest.AssertEqual(t, message.Subject, "Subject here")
	djangotest.AssertEqual(t, message.Body, "This is a message")
	djangotest.AssertEqual(t, message.From, "from@domain.com")
	djangotest.AssertSequenceEqual(t, message.To, []string{user.Email})
}

// Ported from Django: tests/auth_tests/test_models.py::AbstractUserTestCase.test_last_login_default
//
// The users are also loaded again, to check that NULL is read back as nil.
func TestLastLoginDefault(t *testing.T) {
	eachDB(t, func(t *testing.T, db *orm.DB) {
		ctx := context.Background()
		user1 := &auth.User{Username: "user1"}
		must(t, orm.Query[auth.User](db).Create(ctx, user1))
		djangotest.AssertEqual(t, user1.LastLogin, (*time.Time)(nil))
		djangotest.AssertEqual(t, reload(t, db, user1.ID).LastLogin, (*time.Time)(nil))

		user2 := createUser(t, db, "user2", "")
		djangotest.AssertEqual(t, user2.LastLogin, (*time.Time)(nil))
		djangotest.AssertEqual(t, reload(t, db, user2.ID).LastLogin, (*time.Time)(nil))
	})
}

// Ported from Django: tests/auth_tests/test_models.py::AbstractUserTestCase.test_user_clean_normalize_email
func TestUserCleanNormalizeEmail(t *testing.T) {
	user := &auth.User{Username: "user", Password: "foo", Email: "foo@BAR.com"}
	must(t, user.Clean())
	djangotest.AssertEqual(t, user.Email, "foo@bar.com")
}

// Ported from Django: tests/auth_tests/test_models.py::AbstractUserTestCase.test_user_double_save
func TestUserDoubleSave(t *testing.T) {
	eachDB(t, func(t *testing.T, db *orm.DB) {
		ctx := t.Context()
		users := orm.Query[auth.User](db)
		user := createUser(t, db, "user", "foo")
		must(t, user.SetPassword("bar"))
		pwChanged := recordPasswordChanged(t)
		must(t, users.Save(ctx, user))
		djangotest.AssertEqual(t, pwChanged.calls, 1)
		must(t, users.Save(ctx, user))
		djangotest.AssertEqual(t, pwChanged.calls, 1)
	})
}

// Ported from Django: tests/auth_tests/test_models.py::AbstractUserTestCase.test_check_password_upgrade
//
// User.CheckPassword does not upgrade a hash; ModelBackend does when the
// user logs in, so the port authenticates. It also saves the returned user,
// which is no password change either.
func TestCheckPasswordUpgrade(t *testing.T) {
	eachDB(t, func(t *testing.T, db *orm.DB) {
		ctx := t.Context()
		useHashers(t, auth.PBKDF2Hasher{Iterations: 1000})
		user := createUser(t, db, "user", "foo")
		initialPassword := user.Password
		djangotest.AssertEqual(t, user.CheckPassword("foo"), true)
		djangotest.AssertEqual(t, auth.PBKDF2Hasher{}.Algorithm(), "pbkdf2_sha256")

		// Upgrade the password iterations.
		useHashers(t, auth.PBKDF2Hasher{Iterations: 1001})
		pwChanged := recordPasswordChanged(t)
		got, err := auth.Authenticate(ctx, db, "user", "foo")
		must(t, err)
		upgraded := got.(*auth.User)
		djangotest.AssertEqual(t, pwChanged.calls, 0)
		djangotest.AssertNotEqual(t, upgraded.Password, initialPassword)
		must(t, orm.Query[auth.User](db).Save(ctx, upgraded))
		djangotest.AssertEqual(t, pwChanged.calls, 0)
	})
}

// Ported from Django: tests/auth_tests/test_models.py::IsActiveTestCase.test_builtin_user_isactive
//
// Django's is_active defaults to true. A Go struct has no field defaults, so
// the flag is passed to CreateUser; the port checks that it is saved.
func TestBuiltinUserIsActive(t *testing.T) {
	eachDB(t, func(t *testing.T, db *orm.DB) {
		user := createUser(t, db, "foo", "")
		djangotest.AssertEqual(t, user.IsActive, true)
		user.IsActive = false
		saveFlags(t, db, user)
		djangotest.AssertEqual(t, reload(t, db, user.ID).IsActive, false)
	})
}

// Ported from Django: tests/auth_tests/test_models.py::IsActiveTestCase.test_is_active_field_default
//
// Django's AbstractBaseUser has the class attribute is_active = True, which
// an instance shadows without saving it. A Go struct has no attribute to
// set, so the port checks that auth.IsActive reports the model without an
// is_active field as active before the save and after the fetch.
func TestIsActiveFieldDefault(t *testing.T) {
	djangotest.EachDB(t, customUserModels(&IsActiveTestUser1{}), func(t *testing.T, db *orm.DB) {
		ctx := context.Background()
		m, err := auth.GetUserModel(db.Registry())
		must(t, err)
		djangotest.AssertEqual(t, m.Name(), "IsActiveTestUser1")
		user := &IsActiveTestUser1{Username: "foo"}
		djangotest.AssertEqual(t, auth.IsActive(user), true)
		must(t, orm.Query[IsActiveTestUser1](db).Create(ctx, user))
		fetched, err := orm.Query[IsActiveTestUser1](db).Get(ctx, "pk", user.ID)
		must(t, err)
		djangotest.AssertEqual(t, auth.IsActive(&fetched), true)
	})
}

// countUserPostSaves counts the post_save signals of User until the test
// ends (TestCreateSuperUserSignals.post_save_listener).
func countUserPostSaves(t *testing.T) *int {
	t.Helper()
	count := new(int)
	cancel := orm.OnPostSave(func(context.Context, *auth.User) error {
		*count++
		return nil
	})
	t.Cleanup(cancel)
	return count
}

// Ported from Django: tests/auth_tests/test_models.py::TestCreateSuperUserSignals.test_create_user
func TestCreateSuperUserSignalsCreateUser(t *testing.T) {
	db := newTestDB(t)
	count := countUserPostSaves(t)
	_, err := auth.CreateUser(context.Background(), db, "JohnDoe", "", "", false, false, true)
	must(t, err)
	djangotest.AssertEqual(t, *count, 1)
}

// Ported from Django: tests/auth_tests/test_models.py::TestCreateSuperUserSignals.test_create_superuser
func TestCreateSuperUserSignalsCreateSuperuser(t *testing.T) {
	db := newTestDB(t)
	count := countUserPostSaves(t)
	_, err := auth.CreateSuperuser(context.Background(), db, "JohnDoe", "mail@example.com", "1")
	must(t, err)
	djangotest.AssertEqual(t, *count, 1)
}

// Ported from Django: tests/auth_tests/test_models.py::AnonymousUserTests.test_properties
//
// AnonymousUser has no pk, username, groups or user_permissions; the port
// checks the methods that stand for them.
func TestAnonymousUserProperties(t *testing.T) {
	db := newTestDB(t)
	ctx := context.Background()
	user := auth.AnonymousUser{}
	djangotest.AssertEqual(t, user.GetUsername(), "")
	djangotest.AssertEqual(t, user.IsAnonymous(), true)
	djangotest.AssertEqual(t, user.IsAuthenticated(), false)
	djangotest.AssertEqual(t, user.IsStaff(), false)
	djangotest.AssertEqual(t, user.IsActive(), false)
	djangotest.AssertEqual(t, user.IsSuperuser(), false)
	userPerms, err := auth.GetUserPermissions(ctx, db, user)
	must(t, err)
	djangotest.AssertSequenceEqual(t, userPerms, []string{})
	groupPerms, err := auth.GetGroupPermissions(ctx, db, user)
	must(t, err)
	djangotest.AssertSequenceEqual(t, groupPerms, []string{})
}

// Ported from Django: tests/auth_tests/test_models.py::AnonymousUserTests.test_str
func TestAnonymousUserStr(t *testing.T) {
	djangotest.AssertEqual(t, auth.AnonymousUser{}.String(), "AnonymousUser")
}

// Ported from Django: tests/auth_tests/test_models.py::AnonymousUserTests.test_eq
func TestAnonymousUserEq(t *testing.T) {
	var user auth.BaseUser = auth.AnonymousUser{}
	djangotest.AssertEqual(t, user == auth.BaseUser(auth.AnonymousUser{}), true)
	djangotest.AssertEqual(t, user == auth.BaseUser(&auth.User{Username: "super", Email: "super@example.com"}), false)
}

// No Go counterpart: tests/auth_tests/test_models.py::AnonymousUserTests.test_hash: it tests Python's hash(), a Python language feature
// No Go counterpart: tests/auth_tests/test_models.py::AnonymousUserTests.test_int: it tests Python's int(), a Python language feature; converting AnonymousUser to an int does not compile
// No Go counterpart: tests/auth_tests/test_models.py::AnonymousUserTests.test_delete: AnonymousUser is no model and has no Delete method, so there is nothing to refuse
// No Go counterpart: tests/auth_tests/test_models.py::AnonymousUserTests.test_save: AnonymousUser is no model and has no Save method, so there is nothing to refuse
// No Go counterpart: tests/auth_tests/test_models.py::AnonymousUserTests.test_properties_async_versions: async is out of scope
// No Go counterpart: tests/auth_tests/test_models.py::NaturalKeysTestCase.test_auser_natural_key: async is out of scope
// No Go counterpart: tests/auth_tests/test_models.py::NaturalKeysTestCase.test_agroup_natural_key: async is out of scope
// No Go counterpart: tests/auth_tests/test_models.py::UserManagerTestCase.test_acreate_super_user_raises_error_on_false_is_superuser: async is out of scope
// No Go counterpart: tests/auth_tests/test_models.py::UserManagerTestCase.test_acreate_superuser_raises_error_on_false_is_staff: async is out of scope
// No Go counterpart: tests/auth_tests/test_models.py::AbstractUserTestCase.test_acheck_password_upgrade: async is out of scope

// Ported from Django: tests/auth_tests/test_models.py::AnonymousUserTests.test_set_password
//
// Django raises NotImplementedError; SetPassword returns ErrAnonymousUser.
func TestAnonymousUserSetPassword(t *testing.T) {
	djangotest.AssertErrorIs(t, auth.AnonymousUser{}.SetPassword("password"), auth.ErrAnonymousUser)
}

// Ported from Django: tests/auth_tests/test_models.py::AnonymousUserTests.test_check_password
//
// Django raises NotImplementedError; the anonymous user has no password, so
// no password matches.
func TestAnonymousUserCheckPassword(t *testing.T) {
	djangotest.AssertEqual(t, auth.AnonymousUser{}.CheckPassword("password"), false)
}

// Ported from Django: tests/auth_tests/test_models.py::GroupTests.test_str
func TestGroupStr(t *testing.T) {
	djangotest.AssertEqual(t, auth.Group{Name: "Users"}.String(), "Users")
}

// Ported from Django: tests/auth_tests/test_models.py::PermissionTests.test_str
//
// The content type reads from the stored names, "auth | group", where Django
// uses the verbose names of the app and the model.
func TestPermissionStr(t *testing.T) {
	eachDB(t, func(t *testing.T, db *orm.DB) {
		ctx := context.Background()
		_, err := auth.SyncPermissions(ctx, db)
		must(t, err)
		p, err := orm.Query[auth.Permission](db).Get(ctx, "codename", "view_group")
		must(t, err)
		got, err := p.Label(ctx, db)
		must(t, err)
		djangotest.AssertEqual(t, got, "auth | group | Can view group")
	})
}

// Ported from Django: tests/auth_tests/test_models.py::PermissionTests.test_user_perm_str
func TestPermissionUserPermStr(t *testing.T) {
	eachDB(t, func(t *testing.T, db *orm.DB) {
		ctx := context.Background()
		_, err := auth.SyncPermissions(ctx, db)
		must(t, err)
		p, err := orm.Query[auth.Permission](db).Get(ctx, "codename", "view_group")
		must(t, err)
		got, err := p.UserPermStr(ctx, db)
		must(t, err)
		djangotest.AssertEqual(t, got, "auth.view_group")
	})
}

// TestTableNames pins the table of every auth model and of its many-to-many
// relations to Django's name.
func TestTableNames(t *testing.T) {
	db := newTestDB(t)
	want := map[string]any{
		"auth_user":       &auth.User{},
		"auth_group":      &auth.Group{},
		"auth_permission": &auth.Permission{},
	}
	for table, instance := range want {
		m, ok := db.Registry().ModelOf(instance)
		if !ok {
			t.Fatalf("%T is not registered", instance)
		}
		djangotest.AssertEqual(t, m.Table(), table)
	}
	user, _ := db.Registry().ModelOf(&auth.User{})
	group, _ := db.Registry().ModelOf(&auth.Group{})
	through := map[string][]string{}
	for _, f := range append(user.ManyToMany(), group.ManyToMany()...) {
		through[f.Rel.Through.Table()] = f.Rel.Through.Columns()
	}
	djangotest.AssertEqual(t, len(through), 3)
	djangotest.AssertSequenceEqual(t, through["auth_user_groups"], []string{"id", "user_id", "group_id"})
	djangotest.AssertSequenceEqual(t, through["auth_user_user_permissions"], []string{"id", "user_id", "permission_id"})
	djangotest.AssertSequenceEqual(t, through["auth_group_permissions"], []string{"id", "group_id", "permission_id"})
	djangotest.AssertSequenceEqual(t, user.Columns(), []string{
		"id", "password", "last_login", "is_superuser", "username", "first_name",
		"last_name", "email", "is_staff", "is_active", "date_joined",
	})
	perm, _ := db.Registry().ModelOf(&auth.Permission{})
	djangotest.AssertSequenceEqual(t, perm.Columns(), []string{"id", "name", "content_type_id", "codename"})
}
