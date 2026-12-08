package admin_test

import (
	"net/http"
	"testing"

	"github.com/oliverhaas/djangogo/djangotest"
	"github.com/oliverhaas/djangogo/httpcache"
	"github.com/oliverhaas/djangogo/orm"
)

// assertMaxAge checks the max-age of the Cache-Control header of resp: want
// is the age, or -1 for none (Django's assertIsNone(get_max_age(response))).
func assertMaxAge(t *testing.T, resp *djangotest.Response, want int) {
	t.Helper()
	age, ok := httpcache.GetMaxAge(resp.Header)
	if !ok {
		age = -1
	}
	djangotest.AssertEqual(t, age, want)
}

// neverCacheEnv is NeverCacheTests.setUpTestData and setUp: a logged-in
// superuser and a section.
func neverCacheEnv(t *testing.T, db *orm.DB) (*adminTestEnv, *Section) {
	t.Helper()
	super := createTestUser(t, db, "super", "secret", true, true)
	env := newAdminTestEnv(t, db, registerBasicAdminModels(db))
	s1 := mustCreate(t, db, &Section{Name: "Test section"})
	env.client.ForceLogin(super)
	return env, s1
}

// Ported from Django: tests/admin_views/tests.py::NeverCacheTests.test_admin_index
// Ported from Django: tests/admin_views/tests.py::NeverCacheTests.test_app_index
// Ported from Django: tests/admin_views/tests.py::NeverCacheTests.test_model_index
// Ported from Django: tests/admin_views/tests.py::NeverCacheTests.test_model_add
// Ported from Django: tests/admin_views/tests.py::NeverCacheTests.test_model_view
// Ported from Django: tests/admin_views/tests.py::NeverCacheTests.test_model_history
// Ported from Django: tests/admin_views/tests.py::NeverCacheTests.test_model_delete
//
// Go: the Go admin_views models have no Fabric, so the model index and the
// add page are the ones of Section.
func TestNeverCacheAdminPages(t *testing.T) {
	djangotest.EachDB(t, adminViewsModels(), func(t *testing.T, db *orm.DB) {
		env, s1 := neverCacheEnv(t, db)
		for _, page := range []struct {
			name string
			args []any
		}{
			{"admin:index", nil},
			{"admin:app_list", []any{"admin_views"}},
			{"admin:admin_views_section_changelist", nil},
			{"admin:admin_views_section_add", nil},
			{"admin:admin_views_section_change", []any{s1.ID}},
			{"admin:admin_views_section_history", []any{s1.ID}},
			{"admin:admin_views_section_delete", []any{s1.ID}},
		} {
			t.Run(page.name, func(t *testing.T) {
				resp := env.client.Get(mustReverse(t, env.router, page.name, page.args...))
				djangotest.AssertStatus(t, resp, http.StatusOK)
				assertMaxAge(t, resp, 0)
			})
		}
	})
}

// Ported from Django: tests/admin_views/tests.py::NeverCacheTests.test_login
func TestNeverCacheLogin(t *testing.T) {
	djangotest.EachDB(t, adminViewsModels(), func(t *testing.T, db *orm.DB) {
		env, _ := neverCacheEnv(t, db)
		env.client.Logout()
		assertMaxAge(t, env.client.Get(mustReverse(t, env.router, "admin:index")), 0)
	})
}

// Ported from Django: tests/admin_views/tests.py::NeverCacheTests.test_logout
func TestNeverCacheLogout(t *testing.T) {
	djangotest.EachDB(t, adminViewsModels(), func(t *testing.T, db *orm.DB) {
		env, _ := neverCacheEnv(t, db)
		assertMaxAge(t, env.client.Post(mustReverse(t, env.router, "admin:logout"), nil), 0)
	})
}

// Ported from Django: tests/admin_views/tests.py::NeverCacheTests.test_password_change
func TestNeverCachePasswordChange(t *testing.T) {
	djangotest.EachDB(t, adminViewsModels(), func(t *testing.T, db *orm.DB) {
		env, _ := neverCacheEnv(t, db)
		env.client.Logout()
		assertMaxAge(t, env.client.Get(mustReverse(t, env.router, "admin:password_change")), -1)
	})
}

// Ported from Django: tests/admin_views/tests.py::NeverCacheTests.test_password_change_done
func TestNeverCachePasswordChangeDone(t *testing.T) {
	djangotest.EachDB(t, adminViewsModels(), func(t *testing.T, db *orm.DB) {
		env, _ := neverCacheEnv(t, db)
		assertMaxAge(t, env.client.Get(mustReverse(t, env.router, "admin:password_change_done")), -1)
	})
}

// Ported from Django: tests/admin_views/tests.py::NeverCacheTests.test_JS_i18n
func TestNeverCacheJSI18n(t *testing.T) {
	djangotest.EachDB(t, adminViewsModels(), func(t *testing.T, db *orm.DB) {
		env, _ := neverCacheEnv(t, db)
		assertMaxAge(t, env.client.Get(mustReverse(t, env.router, "admin:jsi18n")), -1)
	})
}
