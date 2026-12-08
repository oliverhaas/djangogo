package admin_test

// Ports of tests/proxy_models/tests.py::ProxyModelAdminTests, which reach
// the admin and so live in the admin test package.

import (
	"context"
	"fmt"
	"reflect"
	"strings"
	"testing"

	"github.com/oliverhaas/djangogo/contrib/admin"
	"github.com/oliverhaas/djangogo/contrib/auth"
	"github.com/oliverhaas/djangogo/contrib/contenttypes"
	"github.com/oliverhaas/djangogo/djangotest"
	"github.com/oliverhaas/djangogo/orm"
)

// BaseUser stands in for tests/proxy_models/models.py::BaseUser.
type BaseUser struct {
	ID   int64
	Name string `orm:"max_length=255"`
}

// String returns the class name and the name, Django's __str__.
func (u BaseUser) String() string { return "BaseUser:" + u.Name }

// TrackerUser stands in for tests/proxy_models/models.py::TrackerUser.
type TrackerUser struct {
	BaseUser
	Status string `orm:"max_length=50"`
}

// String returns the class name and the name, Django's __str__.
func (u TrackerUser) String() string { return "TrackerUser:" + u.Name }

// ProxyTrackerUser stands in for
// tests/proxy_models/models.py::ProxyTrackerUser.
type ProxyTrackerUser struct{ TrackerUser }

// Meta makes ProxyTrackerUser a proxy.
func (ProxyTrackerUser) Meta() orm.Meta { return orm.Meta{Proxy: true} }

// String returns the class name and the name, Django's __str__.
func (u ProxyTrackerUser) String() string { return "ProxyTrackerUser:" + u.Name }

// Issue stands in for tests/proxy_models/models.py::Issue.
type Issue struct {
	ID       int64
	Summary  string                   `orm:"max_length=255"`
	Assignee orm.FK[ProxyTrackerUser] `orm:"on_delete=cascade;related_name=issues"`
}

// String returns the class name and the summary, Django's __str__.
func (i Issue) String() string { return "Issue:" + i.Summary }

// proxyAdminModels returns the models of ProxyModelAdminTests.
func proxyAdminModels() []any {
	return []any{auth.App{}, contenttypes.App{}, admin.App{}, djangotest.App("proxy_models",
		&BaseUser{}, &TrackerUser{}, &ProxyTrackerUser{}, &Issue{},
	)}
}

// proxyAdminEnv returns the site admin_proxy of tests/proxy_models/admin.py
// with the rows of setUpTestData, logged in as the superuser.
func proxyAdminEnv(t *testing.T, db *orm.DB) (*adminTestEnv, *ProxyTrackerUser) {
	t.Helper()
	env := newAdminTestEnv(t, db, func(site *admin.AdminSite) {
		site.Name = "admin_proxy"
		admin.Register[TrackerUser](site, admin.ModelAdmin{})
		admin.Register[ProxyTrackerUser](site, admin.ModelAdmin{})
	})
	env.client.ForceLogin(createTestUser(t, db, "super", "secret", true, true))
	tu1 := mustCreate(t, db, &ProxyTrackerUser{TrackerUser{BaseUser: BaseUser{Name: "Django Pony"}, Status: "emperor"}})
	i1 := &Issue{Summary: "Pony's Issue"}
	i1.Assignee.SetPK(tu1.ID)
	mustCreate(t, db, i1)
	return env, tu1
}

// Ported from Django: tests/proxy_models/tests.py::ProxyModelAdminTests.test_cascade_delete_proxy_model_admin_warning
//
// Django's NestedObjects.edges is the Tree of orm.CollectDelete: the roots
// are edges[None]. Go collects the rows with 4 queries where Django's
// collector runs 6.
func TestProxyCascadeDeleteProxyModelAdminWarning(t *testing.T) {
	// Test if admin gives warning about cascade deleting models referenced
	// to concrete model by deleting proxy object.
	djangotest.EachDB(t, proxyAdminModels(), func(t *testing.T, db *orm.DB) {
		ctx := context.Background()
		_, tu1 := proxyAdminEnv(t, db)
		reg := db.Registry()
		model := func(obj any) *orm.Model {
			m, ok := reg.ModelOf(obj)
			if !ok {
				t.Fatalf("%T is not registered", obj)
			}
			return m
		}
		// key names an object by its concrete model and its primary key, as
		// Django's Model.__eq__ compares them.
		key := func(m *orm.Model, obj any) string {
			return fmt.Sprintf("%s:%v", m.ConcreteModel().Label(), reflect.ValueOf(obj).Elem().FieldByName("ID"))
		}
		node := func(n orm.DeleteNode) string { return key(n.Model, n.Object) }
		trackerUser := key(model(&TrackerUser{}), &tu1.TrackerUser)
		baseUser := key(model(&BaseUser{}), &tu1.BaseUser)
		issue, err := orm.Query[Issue](db).Get(ctx)
		if err != nil {
			t.Fatal(err)
		}
		issueKey := key(model(&Issue{}), &issue)

		var plan *orm.DeletePlan
		djangotest.AssertNumQueries(t, db, 4, func() {
			var err error
			plan, err = orm.CollectDelete(ctx, db, model(&ProxyTrackerUser{}), []any{tu1.ID})
			if err != nil {
				t.Fatal(err)
			}
		})
		roots := map[string]orm.DeleteNode{}
		for _, n := range plan.Tree {
			roots[node(n)] = n
		}
		_, ok := roots[trackerUser]
		djangotest.AssertEqual(t, ok, true)
		_, ok = roots[baseUser]
		djangotest.AssertEqual(t, ok, true)
		children := make([]string, 0, len(roots[trackerUser].Children))
		for _, c := range roots[trackerUser].Children {
			children = append(children, node(c))
		}
		djangotest.AssertEqual(t, children, []string{issueKey})
	})
}

// Ported from Django: tests/proxy_models/tests.py::ProxyModelAdminTests.test_delete_str_in_model_admin
func TestProxyDeleteStrInModelAdmin(t *testing.T) {
	// Test if the admin delete page shows the correct string representation
	// for a proxy model.
	djangotest.EachDB(t, proxyAdminModels(), func(t *testing.T, db *orm.DB) {
		env, _ := proxyAdminEnv(t, db)
		ctx := context.Background()
		user, err := orm.Query[TrackerUser](db).Get(ctx, "name", "Django Pony")
		if err != nil {
			t.Fatal(err)
		}
		proxy, err := orm.Query[ProxyTrackerUser](db).Get(ctx, "name", "Django Pony")
		if err != nil {
			t.Fatal(err)
		}

		userStr := fmt.Sprintf(`Tracker user: <a href="%s">%s</a>`,
			mustReverse(t, env.router, "admin_proxy:proxy_models_trackeruser_change", user.ID), user)
		proxyStr := fmt.Sprintf(`Proxy tracker user: <a href="%s">%s</a>`,
			mustReverse(t, env.router, "admin_proxy:proxy_models_proxytrackeruser_change", proxy.ID), proxy)

		// firstDeleted returns the HTML of the first deleted object,
		// Django's response.context["deleted_objects"][0].
		firstDeleted := func(url string) string {
			t.Helper()
			resp := env.client.Get(url)
			html := strings.TrimSpace(fmt.Sprint(ctxVal(t, resp, "deleted_objects_html")))
			item, _, _ := strings.Cut(strings.TrimPrefix(html, "<li>"), "\n")
			return strings.TrimSuffix(item, "</li>")
		}
		djangotest.AssertEqual(t,
			firstDeleted(mustReverse(t, env.router, "admin_proxy:proxy_models_trackeruser_delete", user.ID)), userStr)
		djangotest.AssertEqual(t,
			firstDeleted(mustReverse(t, env.router, "admin_proxy:proxy_models_proxytrackeruser_delete", proxy.ID)),
			proxyStr)
	})
}
