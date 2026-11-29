package admin_test

import (
	"context"
	"fmt"
	"net/http"
	"net/url"
	"strings"
	"testing"

	"github.com/oliverhaas/djangogo/admin"
	"github.com/oliverhaas/djangogo/auth"
	"github.com/oliverhaas/djangogo/contenttypes"
	"github.com/oliverhaas/djangogo/djangotest"
	"github.com/oliverhaas/djangogo/forms"
	"github.com/oliverhaas/djangogo/orm"
)

// ModelWithStringPrimaryKey stands in for
// tests/admin_views/models.py::ModelWithStringPrimaryKey.
type ModelWithStringPrimaryKey struct {
	StringPK string `orm:"pk;max_length=255"`
}

// String returns the primary key.
func (m ModelWithStringPrimaryKey) String() string { return m.StringPK }

// GetAbsoluteURL returns the URL of the object on the site.
func (m ModelWithStringPrimaryKey) GetAbsoluteURL() string {
	return fmt.Sprintf("/dummy/%s/", m.StringPK)
}

// stringPKValue is the primary key of the object of stringPKEnv, with every
// character that the admin URLs escape.
const stringPKValue = "abcdefghijklmnopqrstuvwxyz ABCDEFGHIJKLMNOPQRSTUVWXYZ 1234567890 " +
	`-_.!~*'() ;/?:@&=+$, <>#%" {}|\^[]` + "`"

// stringPKModels returns the models of the string primary key tests.
func stringPKModels() []any {
	return []any{
		auth.App{},
		contenttypes.App{},
		admin.App{},
		djangotest.App("admin_views", &ModelWithStringPrimaryKey{}),
	}
}

// stringPKEnv registers ModelWithStringPrimaryKey, creates the object with
// stringPKValue as its key and three log entries for it, and logs in the
// superuser, as AdminViewStringPrimaryKeyTest.setUpTestData and setUp do.
// The Section, Article and PrePopulatedPost rows of Django's setUpTestData
// play no part in the tests.
func stringPKEnv(t *testing.T, db *orm.DB) *adminTestEnv {
	t.Helper()
	ctx := context.Background()
	env := newAdminTestEnv(t, db, func(site *admin.AdminSite) {
		admin.Register[ModelWithStringPrimaryKey](site, admin.ModelAdmin{})
	})
	superuser := createTestUser(t, db, "super", "secret", true, true)
	m1 := mustCreate(t, db, &ModelWithStringPrimaryKey{StringPK: stringPKValue})
	for _, entry := range []struct {
		flag int16
		msg  string
	}{
		{admin.Change, "Changed something"},
		{admin.Addition, "Added something"},
		{admin.Deletion, "Deleted something"},
	} {
		if _, err := admin.LogActions(ctx, db, superuser.ID, []any{m1}, entry.flag, entry.msg); err != nil {
			t.Fatalf("LogActions: %v", err)
		}
	}
	env.client.ForceLogin(superuser)
	return env
}

// iriToURI percent-encodes iri as Django's django.utils.encoding.iri_to_uri.
func iriToURI(iri string) string {
	const safe = "/#%[]=:;$&()+,!?*@'~"
	var b strings.Builder
	for i := 0; i < len(iri); i++ {
		c := iri[i]
		if 'a' <= c && c <= 'z' || 'A' <= c && c <= 'Z' || '0' <= c && c <= '9' ||
			strings.IndexByte("_.-"+safe, c) >= 0 {
			b.WriteByte(c)
			continue
		}
		fmt.Fprintf(&b, "%%%02X", c)
	}
	return b.String()
}

// stringPKChangeURL returns the URL of the change page for pk, as the tests
// build it: the reversed URL of a placeholder with the quoted, encoded and
// escaped key in its place.
func stringPKChangeURL(t *testing.T, env *adminTestEnv, pk string) string {
	t.Helper()
	u := mustReverse(t, env.router, "admin:admin_views_modelwithstringprimarykey_change", "__fk__")
	return strings.Replace(u, "__fk__", forms.Escape(iriToURI(admin.Quote(pk))), 1)
}

// Ported from Django: tests/admin_views/tests.py::AdminViewStringPrimaryKeyTest.test_get_history_view
func TestStringPKGetHistoryView(t *testing.T) {
	djangotest.EachDB(t, stringPKModels(), func(t *testing.T, db *orm.DB) {
		env := stringPKEnv(t, db)
		resp := env.client.Get(mustReverse(t, env.router,
			"admin:admin_views_modelwithstringprimarykey_history", stringPKValue))
		djangotest.AssertContains(t, resp, forms.Escape(stringPKValue))
		djangotest.AssertContains(t, resp, "Changed something")
	})
}

// Ported from Django: tests/admin_views/tests.py::AdminViewStringPrimaryKeyTest.test_get_change_view
func TestStringPKGetChangeView(t *testing.T) {
	djangotest.EachDB(t, stringPKModels(), func(t *testing.T, db *orm.DB) {
		env := stringPKEnv(t, db)
		resp := env.client.Get(mustReverse(t, env.router,
			"admin:admin_views_modelwithstringprimarykey_change", stringPKValue))
		djangotest.AssertContains(t, resp, forms.Escape(stringPKValue))
	})
}

// Ported from Django: tests/admin_views/tests.py::AdminViewStringPrimaryKeyTest.test_changelist_to_changeform_link
func TestStringPKChangelistToChangeformLink(t *testing.T) {
	djangotest.EachDB(t, stringPKModels(), func(t *testing.T, db *orm.DB) {
		env := stringPKEnv(t, db)
		resp := env.client.Get(mustReverse(t, env.router, "admin:admin_views_modelwithstringprimarykey_changelist"))
		shouldContain := fmt.Sprintf(`<th class="field-__str__"><a href="%s">%s</a></th>`,
			stringPKChangeURL(t, env, stringPKValue), forms.Escape(stringPKValue))
		djangotest.AssertContains(t, resp, shouldContain)
	})
}

// Ported from Django: tests/admin_views/tests.py::AdminViewStringPrimaryKeyTest.test_recentactions_link
func TestStringPKRecentActionsLink(t *testing.T) {
	djangotest.EachDB(t, stringPKModels(), func(t *testing.T, db *orm.DB) {
		env := stringPKEnv(t, db)
		resp := env.client.Get(mustReverse(t, env.router, "admin:index"))
		link := mustReverse(t, env.router, "admin:admin_views_modelwithstringprimarykey_change",
			admin.Quote(stringPKValue))
		shouldContain := fmt.Sprintf(`<a href="%s">%s</a>`, forms.Escape(link), forms.Escape(stringPKValue))
		djangotest.AssertContains(t, resp, shouldContain)
	})
}

// Ported from Django: tests/admin_views/tests.py::AdminViewStringPrimaryKeyTest.test_recentactions_description
func TestStringPKRecentActionsDescription(t *testing.T) {
	djangotest.EachDB(t, stringPKModels(), func(t *testing.T, db *orm.DB) {
		env := stringPKEnv(t, db)
		resp := env.client.Get(mustReverse(t, env.router, "admin:index"))
		for _, operation := range []string{"Added", "Changed", "Deleted"} {
			t.Run(operation, func(t *testing.T) {
				djangotest.AssertContains(t, resp, fmt.Sprintf(`<span class="visually-hidden">%s:`, operation))
			})
		}
	})
}

// Ported from Django: tests/admin_views/tests.py::AdminViewStringPrimaryKeyTest.test_deleteconfirmation_link
func TestStringPKDeleteConfirmationLink(t *testing.T) {
	djangotest.EachDB(t, stringPKModels(), func(t *testing.T, db *orm.DB) {
		env := stringPKEnv(t, db)
		resp := env.client.Get(mustReverse(t, env.router,
			"admin:admin_views_modelwithstringprimarykey_delete", admin.Quote(stringPKValue)))
		shouldContain := fmt.Sprintf(`<a href="%s">%s</a>`,
			stringPKChangeURL(t, env, stringPKValue), forms.Escape(stringPKValue))
		djangotest.AssertContains(t, resp, shouldContain)
	})
}

// Ported from Django: tests/admin_views/tests.py::AdminViewStringPrimaryKeyTest.test_url_conflicts_with_add
func TestStringPKURLConflictsWithAdd(t *testing.T) {
	djangotest.EachDB(t, stringPKModels(), func(t *testing.T, db *orm.DB) {
		env := stringPKEnv(t, db)
		addModel := mustCreate(t, db, &ModelWithStringPrimaryKey{StringPK: "i have something to add"})
		resp := env.client.Get(mustReverse(t, env.router,
			"admin:admin_views_modelwithstringprimarykey_change", admin.Quote(addModel.StringPK)))
		djangotest.AssertContains(t, resp, "<h1>Change model with string primary key</h1>")

		addModel2 := mustCreate(t, db, &ModelWithStringPrimaryKey{StringPK: "add"})
		addURL := mustReverse(t, env.router, "admin:admin_views_modelwithstringprimarykey_add")
		changeURL := mustReverse(t, env.router,
			"admin:admin_views_modelwithstringprimarykey_change", admin.Quote(addModel2.StringPK))
		if addURL == changeURL {
			t.Fatalf("add URL and change URL are both %q", addURL)
		}
	})
}

// Ported from Django: tests/admin_views/tests.py::AdminViewStringPrimaryKeyTest.test_url_conflicts_with_delete
func TestStringPKURLConflictsWithDelete(t *testing.T) {
	djangotest.EachDB(t, stringPKModels(), func(t *testing.T, db *orm.DB) {
		env := stringPKEnv(t, db)
		deleteModel := mustCreate(t, db, &ModelWithStringPrimaryKey{StringPK: "delete"})
		resp := env.client.Get(mustReverse(t, env.router,
			"admin:admin_views_modelwithstringprimarykey_change", admin.Quote(deleteModel.StringPK)))
		djangotest.AssertContains(t, resp, "<h1>Change model with string primary key</h1>")
	})
}

// Ported from Django: tests/admin_views/tests.py::AdminViewStringPrimaryKeyTest.test_url_conflicts_with_history
func TestStringPKURLConflictsWithHistory(t *testing.T) {
	djangotest.EachDB(t, stringPKModels(), func(t *testing.T, db *orm.DB) {
		env := stringPKEnv(t, db)
		historyModel := mustCreate(t, db, &ModelWithStringPrimaryKey{StringPK: "history"})
		resp := env.client.Get(mustReverse(t, env.router,
			"admin:admin_views_modelwithstringprimarykey_change", admin.Quote(historyModel.StringPK)))
		djangotest.AssertContains(t, resp, "<h1>Change model with string primary key</h1>")
	})
}

// Ported from Django: tests/admin_views/tests.py::AdminViewStringPrimaryKeyTest.test_shortcut_view_with_escaping
func TestStringPKShortcutViewWithEscaping(t *testing.T) {
	djangotest.EachDB(t, stringPKModels(), func(t *testing.T, db *orm.DB) {
		env := stringPKEnv(t, db)
		model := mustCreate(t, db, &ModelWithStringPrimaryKey{StringPK: "abc_123"})
		resp := env.client.Get(mustReverse(t, env.router,
			"admin:admin_views_modelwithstringprimarykey_change", admin.Quote(model.StringPK)))
		djangotest.AssertContains(t, resp, fmt.Sprintf(`/%s/" class="viewsitelink">`, model.StringPK))
	})
}

// Ported from Django: tests/admin_views/tests.py::AdminViewStringPrimaryKeyTest.test_change_view_history_link
func TestStringPKChangeViewHistoryLink(t *testing.T) {
	djangotest.EachDB(t, stringPKModels(), func(t *testing.T, db *orm.DB) {
		env := stringPKEnv(t, db)
		resp := env.client.Get(mustReverse(t, env.router,
			"admin:admin_views_modelwithstringprimarykey_change", admin.Quote(stringPKValue)))
		djangotest.AssertStatus(t, resp, http.StatusOK)
		expectedLink := mustReverse(t, env.router,
			"admin:admin_views_modelwithstringprimarykey_history", admin.Quote(stringPKValue))
		djangotest.AssertContains(t, resp, fmt.Sprintf(`<a href="%s" class="historylink"`, forms.Escape(expectedLink)))
	})
}

// Ported from Django: tests/admin_views/tests.py::AdminViewStringPrimaryKeyTest.test_redirect_on_add_view_continue_button
func TestStringPKRedirectOnAddViewContinueButton(t *testing.T) {
	djangotest.EachDB(t, stringPKModels(), func(t *testing.T, db *orm.DB) {
		env := stringPKEnv(t, db)
		resp := env.client.Post(mustReverse(t, env.router, "admin:admin_views_modelwithstringprimarykey_add"),
			url.Values{
				"string_pk": {"123/history"},
				"_continue": {"1"}, // Save and continue editing
			})
		djangotest.AssertStatus(t, resp, http.StatusFound)
		if loc := resp.Header.Get("Location"); !strings.Contains(loc, "/123_2Fhistory/") {
			t.Fatalf("Location %q does not quote the primary key", loc)
		}
	})
}
