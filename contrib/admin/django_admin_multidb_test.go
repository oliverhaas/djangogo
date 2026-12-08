package admin_test

import (
	"context"
	"fmt"
	"net/http"
	"net/url"
	"regexp"
	"slices"
	"strings"
	"sync"
	"testing"

	"github.com/oliverhaas/djangogo/contrib/admin"
	"github.com/oliverhaas/djangogo/contrib/auth"
	"github.com/oliverhaas/djangogo/contrib/contenttypes"
	"github.com/oliverhaas/djangogo/djangotest"
	"github.com/oliverhaas/djangogo/orm"
)

// Django patches transaction.atomic with a mock to see the database of the
// transaction of a view. The Go tests watch the queries of both databases
// instead: every write of a request that saves must run inside a
// transaction of the database the router picks, and a request that only
// reads runs no query inside a transaction.

// multiDBRouter is the Router of tests/admin_views/test_multidb.py and
// tests/auth_tests/test_admin_multidb.py: reads and writes go to target, and
// every relation is allowed. An empty target leaves the choice to the
// default database, Django's None.
type multiDBRouter struct{ target string }

func (r *multiDBRouter) DBForRead(*orm.Model, orm.Hints) string  { return r.target }
func (r *multiDBRouter) DBForWrite(*orm.Model, orm.Hints) string { return r.target }
func (*multiDBRouter) AllowRelation(any, any, orm.Hints) (allow, ok bool) {
	return true, true
}

// multiDBAliases are the databases of the tests, Django's databases =
// {"default", "other"}.
var multiDBAliases = []string{orm.DefaultAlias, "other"}

// eachMultiDB runs fn on every dialect with the databases "default" and
// "other", each with the tables of models, and with a handle that asks
// routers among them. def and oth run on their database without routing.
func eachMultiDB(t *testing.T, models []any, routers []any, fn func(t *testing.T, db, def, oth *orm.DB)) {
	t.Helper()
	otherModels := slices.Concat(models, []any{djangotest.Alias("other")})
	run := func(t *testing.T, db, other *orm.DB) {
		t.Helper()
		r, err := orm.NewConnectionRouter(routers...)
		if err != nil {
			t.Fatal(err)
		}
		def := orm.NewDB(db.SQL(), db.Dialect(), db.Registry(), orm.WithRouter(r))
		oth := orm.NewDB(other.SQL(), other.Dialect(), db.Registry(), orm.WithAlias("other"), orm.WithRouter(r))
		fn(t, def.Routing(oth), def, oth)
	}
	t.Run("sqlite", func(t *testing.T) {
		run(t, djangotest.NewDB(t, models...), djangotest.NewDB(t, otherModels...))
	})
	t.Run("postgres", func(t *testing.T) {
		run(t, djangotest.NewPostgresDB(t, models...), djangotest.NewPostgresDB(t, otherModels...))
	})
}

// atomicWatch records the queries of the databases of a test: the writes
// with whether each ran inside a transaction of its database, and the
// aliases of every query that ran inside one.
type atomicWatch struct {
	mu       sync.Mutex
	writes   []atomicWrite
	inAtomic []string
}

// atomicWrite is an INSERT, UPDATE or DELETE seen by an atomicWatch.
type atomicWrite struct {
	alias, query string
	atomic       bool
}

// watchAtomic returns an atomicWatch over the queries of dbs.
func watchAtomic(t *testing.T, dbs ...*orm.DB) *atomicWatch {
	t.Helper()
	w := &atomicWatch{}
	for _, db := range dbs {
		remove := db.AddQueryHook(func(ctx context.Context, query string, _ []any) {
			atomic := db.InAtomicBlock(ctx)
			verb, _, _ := strings.Cut(strings.TrimSpace(query), " ")
			w.mu.Lock()
			defer w.mu.Unlock()
			if atomic {
				w.inAtomic = append(w.inAtomic, db.Alias())
			}
			switch strings.ToUpper(verb) {
			case "INSERT", "UPDATE", "DELETE":
				w.writes = append(w.writes, atomicWrite{alias: db.Alias(), query: query, atomic: atomic})
			}
		})
		t.Cleanup(remove)
	}
	return w
}

// reset forgets the queries seen so far, Django's mock_reset.
func (w *atomicWatch) reset() {
	w.mu.Lock()
	defer w.mu.Unlock()
	w.writes, w.inAtomic = nil, nil
}

// assertAtomicOn checks that the request wrote, and that each write ran
// inside a transaction of the database alias, Django's
// atomic.assert_called_with(using=alias).
func (w *atomicWatch) assertAtomicOn(t *testing.T, alias string) {
	t.Helper()
	w.mu.Lock()
	defer w.mu.Unlock()
	if len(w.writes) == 0 {
		t.Errorf("no write ran, want writes in a transaction on %s", alias)
	}
	for _, wr := range w.writes {
		if wr.alias != alias || !wr.atomic {
			t.Errorf("write on %s (in a transaction: %t), want it in a transaction on %s: %s", wr.alias, wr.atomic, alias, wr.query)
		}
	}
}

// assertNoAtomic checks that no query ran inside a transaction, Django's
// atomic.assert_not_called.
func (w *atomicWatch) assertNoAtomic(t *testing.T) {
	t.Helper()
	w.mu.Lock()
	defer w.mu.Unlock()
	if len(w.inAtomic) > 0 {
		t.Errorf("queries ran in a transaction on %v, want none", w.inAtomic)
	}
}

// readOnlyMethods are Django's READ_ONLY_METHODS of the multidb tests.
var readOnlyMethods = []string{http.MethodGet, http.MethodOptions, http.MethodHead, http.MethodTrace}

// sendReadOnly sends a request with the read-only method to path, with
// data in the query string.
func sendReadOnly(c *djangotest.Client, method, path string, data url.Values) *djangotest.Response {
	var opts []djangotest.RequestOption
	if data != nil {
		opts = append(opts, djangotest.Query(data))
	}
	switch method {
	case http.MethodOptions:
		return c.Options(path, opts...)
	case http.MethodHead:
		return c.Head(path, opts...)
	case http.MethodTrace:
		return c.Trace(path, opts...)
	}
	return c.Get(path, opts...)
}

// adminMultiDB holds the setUpTestData of the MultiDatabaseTests of
// tests/admin_views/test_multidb.py.
type adminMultiDB struct {
	env        *adminTestEnv
	router     *multiDBRouter
	watch      *atomicWatch
	superusers map[string]*auth.User
	bookIDs    map[string]int64
}

// eachAdminMultiDB runs fn with the site "test_adminsite" that registers
// Book, and on each database a superuser "admin" and the book "Test Book".
func eachAdminMultiDB(t *testing.T, fn func(t *testing.T, d *adminMultiDB)) {
	t.Helper()
	models := []any{auth.App{}, contenttypes.App{}, admin.App{}, djangotest.App("admin_views", &Book{})}
	router := &multiDBRouter{}
	eachMultiDB(t, models, []any{router}, func(t *testing.T, db, def, oth *orm.DB) {
		t.Cleanup(func() { router.target = "" })
		d := &adminMultiDB{router: router, superusers: map[string]*auth.User{}, bookIDs: map[string]int64{}}
		for _, h := range []*orm.DB{def, oth} {
			if _, err := auth.SyncPermissions(context.Background(), h); err != nil {
				t.Fatalf("SyncPermissions(%s): %v", h.Alias(), err)
			}
			d.superusers[h.Alias()] = createTestUser(t, h, "admin", "something", true, true)
			d.bookIDs[h.Alias()] = mustCreate(t, h, &Book{Name: "Test Book"}).ID
		}
		d.env = newAdminTestEnv(t, db, func(site *admin.AdminSite) {
			site.Name = "test_adminsite"
			admin.Register[Book](site, admin.ModelAdmin{})
		})
		d.watch = watchAtomic(t, def, oth)
		fn(t, d)
	})
}

// login routes to alias and logs in its superuser, then forgets the
// queries of the login.
func (d *adminMultiDB) login(t *testing.T, alias string) {
	t.Helper()
	d.router.target = alias
	d.env.client.ForceLogin(d.superusers[alias])
	d.watch.reset()
}

// Ported from Django: tests/admin_views/test_multidb.py::MultiDatabaseTests.test_add_view
func TestAdminMultiDatabaseAddView(t *testing.T) {
	eachAdminMultiDB(t, func(t *testing.T, d *adminMultiDB) {
		for _, alias := range multiDBAliases {
			t.Run(alias, func(t *testing.T) {
				d.login(t, alias)
				resp := d.env.client.Post(mustReverse(t, d.env.router, "test_adminsite:admin_views_book_add"),
					url.Values{"name": {"Foobar: 5th edition"}})
				djangotest.AssertEqual(t, resp.StatusCode, http.StatusFound)
				djangotest.AssertEqual(t, resp.URL(), mustReverse(t, d.env.router, "test_adminsite:admin_views_book_changelist"))
				d.watch.assertAtomicOn(t, alias)
			})
		}
	})
}

// Ported from Django: tests/admin_views/test_multidb.py::MultiDatabaseTests.test_read_only_methods_add_view
func TestAdminMultiDatabaseReadOnlyMethodsAddView(t *testing.T) {
	eachAdminMultiDB(t, func(t *testing.T, d *adminMultiDB) {
		for _, alias := range multiDBAliases {
			for _, method := range readOnlyMethods {
				t.Run(alias+"/"+method, func(t *testing.T) {
					d.login(t, alias)
					resp := sendReadOnly(d.env.client, method, mustReverse(t, d.env.router, "test_adminsite:admin_views_book_add"), nil)
					djangotest.AssertEqual(t, resp.StatusCode, http.StatusOK)
					d.watch.assertNoAtomic(t)
				})
			}
		}
	})
}

// Ported from Django: tests/admin_views/test_multidb.py::MultiDatabaseTests.test_change_view
func TestAdminMultiDatabaseChangeView(t *testing.T) {
	eachAdminMultiDB(t, func(t *testing.T, d *adminMultiDB) {
		for _, alias := range multiDBAliases {
			t.Run(alias, func(t *testing.T) {
				d.login(t, alias)
				resp := d.env.client.Post(mustReverse(t, d.env.router, "test_adminsite:admin_views_book_change", d.bookIDs[alias]),
					url.Values{"name": {"Test Book 2: Test more"}})
				djangotest.AssertEqual(t, resp.StatusCode, http.StatusFound)
				djangotest.AssertEqual(t, resp.URL(), mustReverse(t, d.env.router, "test_adminsite:admin_views_book_changelist"))
				d.watch.assertAtomicOn(t, alias)
			})
		}
	})
}

// Ported from Django: tests/admin_views/test_multidb.py::MultiDatabaseTests.test_read_only_methods_change_view
//
// Go: the data goes into the query string for every method, where Django's
// client sends it as the body of OPTIONS and TRACE.
func TestAdminMultiDatabaseReadOnlyMethodsChangeView(t *testing.T) {
	eachAdminMultiDB(t, func(t *testing.T, d *adminMultiDB) {
		for _, alias := range multiDBAliases {
			for _, method := range readOnlyMethods {
				t.Run(alias+"/"+method, func(t *testing.T) {
					d.login(t, alias)
					resp := sendReadOnly(d.env.client, method,
						mustReverse(t, d.env.router, "test_adminsite:admin_views_book_change", d.bookIDs[alias]),
						url.Values{"name": {"Test Book 2: Test more"}})
					djangotest.AssertEqual(t, resp.StatusCode, http.StatusOK)
					d.watch.assertNoAtomic(t)
				})
			}
		}
	})
}

// Ported from Django: tests/admin_views/test_multidb.py::MultiDatabaseTests.test_delete_view
func TestAdminMultiDatabaseDeleteView(t *testing.T) {
	eachAdminMultiDB(t, func(t *testing.T, d *adminMultiDB) {
		for _, alias := range multiDBAliases {
			t.Run(alias, func(t *testing.T) {
				d.login(t, alias)
				resp := d.env.client.Post(mustReverse(t, d.env.router, "test_adminsite:admin_views_book_delete", d.bookIDs[alias]),
					url.Values{"post": {"yes"}})
				djangotest.AssertEqual(t, resp.StatusCode, http.StatusFound)
				djangotest.AssertEqual(t, resp.URL(), mustReverse(t, d.env.router, "test_adminsite:admin_views_book_changelist"))
				d.watch.assertAtomicOn(t, alias)
			})
		}
	})
}

// Ported from Django: tests/admin_views/test_multidb.py::MultiDatabaseTests.test_read_only_methods_delete_view
func TestAdminMultiDatabaseReadOnlyMethodsDeleteView(t *testing.T) {
	eachAdminMultiDB(t, func(t *testing.T, d *adminMultiDB) {
		for _, alias := range multiDBAliases {
			for _, method := range readOnlyMethods {
				t.Run(alias+"/"+method, func(t *testing.T) {
					d.login(t, alias)
					resp := sendReadOnly(d.env.client, method,
						mustReverse(t, d.env.router, "test_adminsite:admin_views_book_delete", d.bookIDs[alias]), nil)
					djangotest.AssertEqual(t, resp.StatusCode, http.StatusOK)
					d.watch.assertNoAtomic(t)
				})
			}
		}
	})
}

// viewOnSiteRouter is the ViewOnSiteRouter of
// tests/admin_views/test_multidb.py: the models of auth, sessions and
// contenttypes live on "default", every other model on "other".
type viewOnSiteRouter struct{}

// db returns the alias of the database of m.
func (viewOnSiteRouter) db(m *orm.Model) string {
	switch m.App() {
	case "auth", "sessions", "contenttypes":
		return orm.DefaultAlias
	}
	return "other"
}

func (r viewOnSiteRouter) DBForRead(m *orm.Model, _ orm.Hints) string  { return r.db(m) }
func (r viewOnSiteRouter) DBForWrite(m *orm.Model, _ orm.Hints) string { return r.db(m) }
func (viewOnSiteRouter) AllowRelation(any, any, orm.Hints) (allow, ok bool) {
	return true, true
}

func (viewOnSiteRouter) AllowMigrate(string, string, orm.Hints) (allow, ok bool) {
	return true, true
}

// Ported from Django: tests/admin_views/test_multidb.py::ViewOnSiteTests.test_contenttype_in_separate_db
//
// Go: Django deletes the content types that its test setup created on
// "other"; here they are never created there.
func TestAdminViewOnSiteContenttypeInSeparateDB(t *testing.T) {
	models := []any{auth.App{}, contenttypes.App{}, admin.App{}, djangotest.App("admin_views", &Book{})}
	eachMultiDB(t, models, []any{viewOnSiteRouter{}}, func(t *testing.T, db, def, oth *orm.DB) {
		ctx := context.Background()
		book := mustCreate(t, oth, &Book{Name: "other book"})
		user := createTestUser(t, def, "super", "secret", true, true)
		env := newAdminTestEnv(t, db, nil)
		bookModel, _ := db.Registry().ModelOf(&Book{})
		bookType, err := contenttypes.GetForModel(ctx, db, bookModel)
		if err != nil {
			t.Fatal(err)
		}
		n, err := orm.Query[contenttypes.ContentType](oth).Count(ctx)
		if err != nil {
			t.Fatal(err)
		}
		djangotest.AssertEqual(t, n, int64(0))

		env.client.ForceLogin(user)
		resp := env.client.Get(mustReverse(t, env.router, "admin:view_on_site", bookType.ID, book.ID))
		djangotest.AssertEqual(t, resp.StatusCode, http.StatusFound)
		want := regexp.MustCompile(fmt.Sprintf("http://(testserver|example.com)/books/%d/", book.ID))
		if !want.MatchString(resp.URL()) {
			t.Errorf("redirect to %q, want a match of %s", resp.URL(), want)
		}
	})
}

// Ported from Django: tests/auth_tests/test_admin_multidb.py::MultiDatabaseTests.test_add_view
func TestAuthAdminMultiDatabaseAddView(t *testing.T) {
	eachAuthAdminMultiDB(t, func(t *testing.T, d *adminMultiDB) {
		for _, alias := range multiDBAliases {
			t.Run(alias, func(t *testing.T) {
				d.login(t, alias)
				resp := d.env.client.Post(mustReverse(t, d.env.router, "test_adminsite:auth_user_add"), url.Values{
					"username":  {"some_user"},
					"password1": {"helloworld"},
					"password2": {"helloworld"},
				})
				djangotest.AssertEqual(t, resp.StatusCode, http.StatusFound)
				d.watch.assertAtomicOn(t, alias)
			})
		}
	})
}

// Ported from Django: tests/auth_tests/test_admin_multidb.py::MultiDatabaseTests.test_read_only_methods_add_view
func TestAuthAdminMultiDatabaseReadOnlyMethodsAddView(t *testing.T) {
	eachAuthAdminMultiDB(t, func(t *testing.T, d *adminMultiDB) {
		for _, alias := range multiDBAliases {
			for _, method := range readOnlyMethods {
				t.Run(alias+"/"+method, func(t *testing.T) {
					d.login(t, alias)
					resp := sendReadOnly(d.env.client, method, mustReverse(t, d.env.router, "test_adminsite:auth_user_add"), nil)
					djangotest.AssertEqual(t, resp.StatusCode, http.StatusOK)
					d.watch.assertNoAtomic(t)
				})
			}
		}
	})
}

// eachAuthAdminMultiDB runs fn with the site "test_adminsite" that
// registers User with UserAdmin, and a superuser "admin" on each database,
// the setUpTestData of tests/auth_tests/test_admin_multidb.py.
func eachAuthAdminMultiDB(t *testing.T, fn func(t *testing.T, d *adminMultiDB)) {
	t.Helper()
	withoutPasswordValidators(t)
	router := &multiDBRouter{}
	eachMultiDB(t, []any{auth.App{}, contenttypes.App{}, admin.App{}}, []any{router}, func(t *testing.T, db, def, oth *orm.DB) {
		t.Cleanup(func() { router.target = "" })
		d := &adminMultiDB{router: router, superusers: map[string]*auth.User{}}
		for _, h := range []*orm.DB{def, oth} {
			if _, err := auth.SyncPermissions(context.Background(), h); err != nil {
				t.Fatalf("SyncPermissions(%s): %v", h.Alias(), err)
			}
			d.superusers[h.Alias()] = createTestUser(t, h, "admin", "something", true, true)
		}
		d.env = newAdminTestEnv(t, db, func(site *admin.AdminSite) {
			site.Name = "test_adminsite"
			admin.Register[auth.User](site, admin.UserAdmin(db))
		})
		d.watch = watchAtomic(t, def, oth)
		fn(t, d)
	})
}
