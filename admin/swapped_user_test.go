package admin_test

import (
	"context"
	"fmt"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/oliverhaas/djangogo/admin"
	"github.com/oliverhaas/djangogo/auth"
	"github.com/oliverhaas/djangogo/contenttypes"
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
