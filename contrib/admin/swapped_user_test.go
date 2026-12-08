package admin_test

import (
	"context"
	"fmt"
	"net/http"
	"net/http/httptest"
	"net/url"
	"strings"
	"testing"

	"github.com/oliverhaas/djangogo/contrib/admin"
	"github.com/oliverhaas/djangogo/contrib/auth"
	"github.com/oliverhaas/djangogo/contrib/contenttypes"
	"github.com/oliverhaas/djangogo/djangotest"
	"github.com/oliverhaas/djangogo/orm"
	"github.com/oliverhaas/djangogo/urls"
)

// suEmailUser is a user model that the setting AUTH_USER_MODEL names in
// place of auth.User.
type suEmailUser struct {
	ID    int64
	Email string `orm:"max_length=100"`
}

// GetUsername returns the email, the username of the model.
func (u suEmailUser) GetUsername() string { return u.Email }

// No Django test exists: the user of a LogEntry is a row of the model that
// AUTH_USER_MODEL names, and the history view reads its username. Django's
// LogEntry.user is ForeignKey(settings.AUTH_USER_MODEL).
func TestLogEntryUserOfSwappedUserModel(t *testing.T) {
	models := []any{
		djangotest.Swap("AUTH_USER_MODEL", "custom_users.suEmailUser"),
		auth.App{},
		contenttypes.App{},
		admin.App{},
		djangotest.App("custom_users", &suEmailUser{}),
		djangotest.App("admin_utils", &LogSite{}),
	}
	djangotest.EachDB(t, models, func(t *testing.T, db *orm.DB) {
		ctx := context.Background()
		m, _ := db.Registry().ModelOf(admin.LogEntry{})
		f, _ := m.FieldByName("User")
		djangotest.AssertEqual(t, f.Rel.Target.Name(), "suEmailUser")

		u := suEmailUser{Email: "editor@example.com"}
		if err := orm.Query[suEmailUser](db).Create(ctx, &u); err != nil {
			t.Fatal(err)
		}
		site := LogSite{Domain: "example.org"}
		if err := orm.Query[LogSite](db).Create(ctx, &site); err != nil {
			t.Fatal(err)
		}
		if _, err := admin.LogActions(ctx, db, u.ID, []any{&site}, admin.Addition, "Added."); err != nil {
			t.Fatal(err)
		}
		entry, err := orm.Query[admin.LogEntry](db).SelectRelated("user").Get(ctx)
		if err != nil {
			t.Fatal(err)
		}
		obj, loaded := entry.User.Object()
		djangotest.AssertEqual(t, loaded, true)
		djangotest.AssertEqual(t, obj.(*suEmailUser).Email, "editor@example.com")

		site2, err := admin.NewAdminSite(db)
		if err != nil {
			t.Fatal(err)
		}
		admin.Register[LogSite](site2, admin.ModelAdmin{})
		router := urls.NewRouter(site2.Routes()...)
		rec := httptest.NewRecorder()
		path := fmt.Sprintf("/admin/admin_utils/logsite/%d/history/", site.ID)
		staffInjector(router).ServeHTTP(rec, httptest.NewRequest(http.MethodGet, path, nil))
		djangotest.AssertEqual(t, rec.Code, http.StatusOK)
		if !strings.Contains(rec.Body.String(), "editor@example.com") {
			t.Fatalf("the history page does not show the username:\n%s", rec.Body.String())
		}

		// Deleting the user deletes its entries, as on_delete=CASCADE does.
		if _, err := orm.Query[suEmailUser](db).Filter("pk", u.ID).Delete(ctx); err != nil {
			t.Fatal(err)
		}
		n, err := orm.Query[admin.LogEntry](db).Count(ctx)
		if err != nil {
			t.Fatal(err)
		}
		djangotest.AssertEqual(t, n, int64(0))
	})
}

// suStaffMember is a custom user model built from AbstractBaseUser and
// PermissionsMixin, with the email address as the username.
type suStaffMember struct {
	ID int64
	auth.AbstractBaseUser
	auth.PermissionsMixin
	Email    string `orm:"max_length=100;unique"`
	IsActive bool
	IsStaff  bool
}

// UsernameField names the email address as the username.
func (*suStaffMember) UsernameField() string { return "email" }

// No Django test exists: a staff member of a custom user model logs in to
// the admin, sees the models it holds permissions for, and adds an object,
// which the LogEntry records under its primary key.
func TestAdminWithCustomUserModel(t *testing.T) {
	models := []any{
		djangotest.Swap("AUTH_USER_MODEL", "custom_staff.suStaffMember"),
		auth.App{},
		contenttypes.App{},
		admin.App{},
		djangotest.App("custom_staff", &suStaffMember{}),
		djangotest.App("admin_utils", &LogSite{}),
	}
	djangotest.EachDB(t, models, func(t *testing.T, db *orm.DB) {
		ctx := context.Background()
		env := newAdminTestEnv(t, db, func(site *admin.AdminSite) {
			admin.Register[LogSite](site, admin.ModelAdmin{})
		})
		u := &suStaffMember{Email: "staff@example.com", IsActive: true, IsStaff: true}
		if err := u.SetPassword("secret"); err != nil {
			t.Fatal(err)
		}
		if err := orm.Query[suStaffMember](db).Create(ctx, u); err != nil {
			t.Fatal(err)
		}
		for _, codename := range []string{"view_logsite", "add_logsite"} {
			p, err := orm.Query[auth.Permission](db).Get(ctx, "codename", codename)
			if err != nil {
				t.Fatal(err)
			}
			if err := orm.Many[auth.Permission](db, u, "user_permissions").Add(ctx, &p); err != nil {
				t.Fatal(err)
			}
		}
		if !env.client.Login("staff@example.com", "secret") {
			t.Fatal("Login(staff@example.com) failed")
		}

		resp := env.client.Get("/admin/")
		djangotest.AssertStatus(t, resp, http.StatusOK)
		if !strings.Contains(resp.Content(), "/admin/admin_utils/logsite/") {
			t.Fatalf("the index does not link the log sites:\n%s", resp.Content())
		}
		resp = env.client.Post(mustReverse(t, env.router, "admin:admin_utils_logsite_add"),
			url.Values{"domain": {"example.org"}})
		djangotest.AssertStatus(t, resp, http.StatusFound)

		entry, err := orm.Query[admin.LogEntry](db).Get(ctx)
		if err != nil {
			t.Fatal(err)
		}
		djangotest.AssertEqual(t, entry.User.PK(), u.ID)
		djangotest.AssertEqual(t, entry.ActionFlag, admin.Addition)
	})
}
