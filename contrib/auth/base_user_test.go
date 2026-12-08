package auth_test

import (
	"context"
	"errors"
	"testing"

	"github.com/oliverhaas/djangogo/contrib/auth"
	"github.com/oliverhaas/djangogo/djangotest"
	"github.com/oliverhaas/djangogo/orm"
)

// No Django test exists: a model that embeds AbstractUser gets the fields of
// auth.User, with the validator and the unique message of the username, and
// the methods of BaseUser work on it. A ModelQuerySet creates, saves and
// updates it without its Go type.
func TestAbstractUserModel(t *testing.T) {
	djangotest.EachDB(t, customUserModels(&ExtensionUser{}), func(t *testing.T, db *orm.DB) {
		ctx := context.Background()
		m, err := auth.GetUserModel(db.Registry())
		must(t, err)
		djangotest.AssertEqual(t, m.Name(), "ExtensionUser")
		attrs := make([]string, 0, len(m.Fields()))
		for _, f := range m.Fields() {
			attrs = append(attrs, f.Attr)
		}
		djangotest.AssertEqual(t, attrs, []string{
			"id", "password", "last_login", "is_superuser", "username", "first_name", "last_name",
			"email", "is_staff", "is_active", "date_joined", "date_of_birth",
		})
		djangotest.AssertEqual(t, len(m.ManyToMany()), 2)
		djangotest.AssertEqual(t, auth.UsernameFieldName(m), "username")
		djangotest.AssertEqual(t, auth.RequiredFields(m), []string{"email", "date_of_birth"})

		var u auth.BaseUser = &ExtensionUser{
			AbstractUser: auth.AbstractUser{Username: "joe", IsActive: true},
			DateOfBirth:  orm.MustDate("1976-11-08"),
		}
		must(t, u.SetPassword("secret"))
		qs := orm.DefaultQueryModel(db, m)
		must(t, qs.Create(ctx, u))
		djangotest.AssertEqual(t, auth.GetUsername(u), "joe")
		djangotest.AssertEqual(t, u.IsAuthenticated(), true)
		djangotest.AssertEqual(t, u.IsAnonymous(), false)
		pk, ok := m.PKOf(u)
		djangotest.AssertEqual(t, ok, true)

		g := createGroup(t, db, "editors")
		must(t, orm.Many[auth.Group](db, u, "groups").Add(ctx, g))

		n, err := qs.Filter("pk", pk).Update(ctx, "first_name", "Joe")
		must(t, err)
		djangotest.AssertEqual(t, n, int64(1))
		got, err := orm.GetByPK(ctx, db, m, pk)
		must(t, err)
		loaded := got.(*ExtensionUser)
		djangotest.AssertEqual(t, loaded.FirstName, "Joe")
		djangotest.AssertEqual(t, loaded.CheckPassword("secret"), true)
		djangotest.AssertEqual(t, loaded.SessionAuthHash(), u.SessionAuthHash())
		groups, err := orm.Many[auth.Group](db, loaded, "groups").All(ctx)
		must(t, err)
		djangotest.AssertEqual(t, len(groups), 1)
		users, err := orm.Query[ExtensionUser](db).Filter("groups__name", "editors").Count(ctx)
		must(t, err)
		djangotest.AssertEqual(t, users, int64(1))

		loaded.LastName = "Doe"
		must(t, qs.Save(ctx, loaded))
		got, err = orm.GetByPK(ctx, db, m, pk)
		must(t, err)
		djangotest.AssertEqual(t, got.(*ExtensionUser).LastName, "Doe")

		dup := &ExtensionUser{AbstractUser: auth.AbstractUser{Username: "joe"}}
		err = orm.FullClean(ctx, db, dup, orm.WithExclude("date_of_birth", "date_joined", "password"))
		var verr *orm.ValidationError
		if !errors.As(err, &verr) {
			t.Fatalf("FullClean = %v", err)
		}
		djangotest.AssertEqual(t, verr.MessageDict()["username"], []string{"A user with that username already exists."})
		bad := &ExtensionUser{AbstractUser: auth.AbstractUser{Username: "a b"}}
		err = orm.CleanFields(m, bad, orm.WithExclude("date_of_birth", "date_joined", "password"))
		if !errors.As(err, &verr) || len(verr.MessageDict()["username"]) != 1 {
			t.Fatalf("CleanFields = %v", err)
		}
	})
}

// No Django test exists: a model that embeds AbstractBaseUser takes its
// username from the field that UsernameField names, and Create of a
// ModelQuerySet refuses a value of another model.
func TestAbstractBaseUserModel(t *testing.T) {
	db := djangotest.NewDB(t, customUserModels(&CustomUser{})...)
	m, err := auth.GetUserModel(db.Registry())
	must(t, err)
	u := &CustomUser{Email: "joe@example.com", DateOfBirth: orm.MustDate("1976-11-08")}
	djangotest.AssertEqual(t, auth.GetUsername(u), "joe@example.com")
	djangotest.AssertEqual(t, auth.UsernameFieldName(m), "email")
	djangotest.AssertEqual(t, auth.EmailFieldName(m), "email")
	err = orm.DefaultQueryModel(db, m).Create(context.Background(), &auth.User{})
	if err == nil {
		t.Fatal("Create took a value of another model")
	}
}

// No Django test exists: IsActive, IsStaff and IsSuperuser read a method or
// a field of the user model, as getattr does in Django, and fall back to
// the defaults of AbstractBaseUser.
func TestUserFlags(t *testing.T) {
	admin := &CustomUser{IsActive: true, IsAdmin: true}
	djangotest.AssertEqual(t, auth.IsActive(admin), true)
	djangotest.AssertEqual(t, auth.IsStaff(admin), true)
	djangotest.AssertEqual(t, auth.IsSuperuser(admin), false)

	inactive := &CustomUser{}
	djangotest.AssertEqual(t, auth.IsActive(inactive), false)
	djangotest.AssertEqual(t, auth.IsStaff(inactive), false)

	bare := &CustomUserWithoutIsActiveField{}
	djangotest.AssertEqual(t, auth.IsActive(bare), true)
	djangotest.AssertEqual(t, auth.IsStaff(bare), false)

	ext := &ExtensionUser{}
	ext.IsStaff, ext.IsSuperuser = true, true
	djangotest.AssertEqual(t, auth.IsActive(ext), false)
	djangotest.AssertEqual(t, auth.IsStaff(ext), true)
	djangotest.AssertEqual(t, auth.IsSuperuser(ext), true)

	djangotest.AssertEqual(t, auth.IsActive(auth.AnonymousUser{}), false)
}
