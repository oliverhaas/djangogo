package admin_test

import (
	"context"
	"fmt"
	"net/http"
	"net/url"
	"testing"
	"time"

	"github.com/oliverhaas/djangogo/contrib/admin"
	"github.com/oliverhaas/djangogo/contrib/auth"
	"github.com/oliverhaas/djangogo/contrib/contenttypes"
	"github.com/oliverhaas/djangogo/contrib/messages"
	"github.com/oliverhaas/djangogo/djangotest"
	"github.com/oliverhaas/djangogo/orm"
)

// EmptyModel stands in for tests/admin_views/models.py::EmptyModel.
type EmptyModel struct {
	ID int64
}

// String returns the label of Django's EmptyModel.__str__.
func (e EmptyModel) String() string { return fmt.Sprintf("Primary key = %d", e.ID) }

// filteredManagerPKGt1 is the pk_gt_1 manager of Django's FilteredManager,
// the _Manager that hides the row with the primary key 1.
var filteredManagerPKGt1 = orm.NewManager("pk_gt_1",
	func(qs *orm.QuerySet[FilteredManager]) *orm.QuerySet[FilteredManager] {
		return qs.Filter("pk__gt", 1)
	})

// filteredManagerObjects is the plain objects manager of Django's
// FilteredManager.
var filteredManagerObjects = orm.NewManager[FilteredManager]("objects", nil)

// FilteredManager stands in for tests/admin_views/models.py::FilteredManager.
type FilteredManager struct {
	ID int64
}

// Meta declares pk_gt_1 first, so that it is the default manager.
func (FilteredManager) Meta() orm.Meta {
	return orm.Meta{Managers: []orm.AnyManager{filteredManagerPKGt1, filteredManagerObjects}}
}

// String returns the label of Django's FilteredManager.__str__.
func (f FilteredManager) String() string { return fmt.Sprintf("PK=%d", f.ID) }

// ShortMessage stands in for tests/admin_views/models.py::ShortMessage. It
// embeds orm.RelCache to record the field that ShortMessageAdmin defers.
type ShortMessage struct {
	orm.RelCache

	ID        int64
	Content   string     `orm:"max_length=140"`
	Timestamp *time.Time `orm:"null;blank"`
}

// Telegram stands in for tests/admin_views/models.py::Telegram. It embeds
// orm.RelCache to record the fields that TelegramAdmin defers.
type Telegram struct {
	orm.RelCache

	ID       int64
	Title    string    `orm:"max_length=30"`
	DateSent *orm.Date `orm:"null;blank"`
}

// String returns the title.
func (t Telegram) String() string { return t.Title }

// Paper stands in for tests/admin_views/models.py::Paper. It embeds
// orm.RelCache to record the fields that PaperAdmin defers.
type Paper struct {
	orm.RelCache

	ID     int64
	Title  string  `orm:"max_length=30"`
	Author *string `orm:"max_length=30;blank;null"`
}

// customQuerysetModels returns the models of AdminCustomQuerysetTest.
func customQuerysetModels() []any {
	return []any{
		auth.App{},
		contenttypes.App{},
		admin.App{},
		djangotest.App("admin_views",
			&EmptyModel{}, &FilteredManager{}, &CoverLetter{}, &ShortMessage{},
			&Telegram{}, &Paper{}, &Person{},
		),
	}
}

// customQuerysetEnv registers the admins of tests/admin_views/admin.py that
// AdminCustomQuerysetTest uses, creates the three empty models and logs in
// the superuser, as setUpTestData and setUp do. It returns the primary keys
// of the empty models.
func customQuerysetEnv(t *testing.T, db *orm.DB) (*adminTestEnv, []int64) {
	t.Helper()
	env := newAdminTestEnv(t, db, func(site *admin.AdminSite) {
		admin.Register[EmptyModel](site, admin.ModelAdmin{
			GetQueryset: func(*http.Request) orm.AnyQuerySet {
				return orm.DefaultQuery[EmptyModel](db).Filter("pk__gt", 1)
			},
		})
		admin.Register[FilteredManager](site, admin.ModelAdmin{
			GetQueryset: func(*http.Request) orm.AnyQuerySet {
				return filteredManagerObjects.Query(db)
			},
		})
		admin.Register[CoverLetter](site, admin.ModelAdmin{
			GetQueryset: func(*http.Request) orm.AnyQuerySet {
				return orm.DefaultQuery[CoverLetter](db).Defer("date_written")
			},
		})
		admin.Register[Paper](site, admin.ModelAdmin{
			GetQueryset: func(*http.Request) orm.AnyQuerySet {
				return orm.DefaultQuery[Paper](db).Only("title")
			},
		})
		admin.Register[ShortMessage](site, admin.ModelAdmin{
			GetQueryset: func(*http.Request) orm.AnyQuerySet {
				return orm.DefaultQuery[ShortMessage](db).Defer("timestamp")
			},
		})
		admin.Register[Telegram](site, admin.ModelAdmin{
			GetQueryset: func(*http.Request) orm.AnyQuerySet {
				return orm.DefaultQuery[Telegram](db).Only("title")
			},
		})
		admin.Register[Person](site, personAdmin(db))
	})
	env.client.ForceLogin(createTestUser(t, db, "super", "secret", true, true))
	pks := make([]int64, 3)
	for i := range pks {
		pks[i] = mustCreate(t, db, &EmptyModel{}).ID
	}
	return env, pks
}

// Ported from Django: tests/admin_views/tests.py::AdminCustomQuerysetTest.test_changelist_view
func TestCustomQuerysetChangelistView(t *testing.T) {
	djangotest.EachDB(t, customQuerysetModels(), func(t *testing.T, db *orm.DB) {
		env, pks := customQuerysetEnv(t, db)
		resp := env.client.Get(mustReverse(t, env.router, "admin:admin_views_emptymodel_changelist"))
		for _, i := range pks {
			if i > 1 {
				djangotest.AssertContains(t, resp, fmt.Sprintf("Primary key = %d", i))
			} else {
				djangotest.AssertNotContains(t, resp, fmt.Sprintf("Primary key = %d", i))
			}
		}
	})
}

// Django counts the queries of the session and the user: 5. The signed
// cookie store of the Go test reads no session row, so the Go count is 4:
// the user, the two counts and the objects of the page.
//
// Ported from Django: tests/admin_views/tests.py::AdminCustomQuerysetTest.test_changelist_view_count_queries
func TestCustomQuerysetChangelistViewCountQueries(t *testing.T) {
	djangotest.EachDB(t, customQuerysetModels(), func(t *testing.T, db *orm.DB) {
		env, _ := customQuerysetEnv(t, db)
		// create 2 Person objects
		mustCreate(t, db, &Person{Name: "person1", Gender: 1})
		mustCreate(t, db, &Person{Name: "person2", Gender: 2})
		changelistURL := mustReverse(t, env.router, "admin:admin_views_person_changelist")

		for _, tc := range []struct {
			extra     url.Values
			note, all string
		}{
			{nil, "0 of 2 selected", "All 2 selected"},
			{url.Values{"q": {"not_in_name"}}, "0 of 0 selected", "All 0 selected"},
			{url.Values{"q": {"person"}}, "0 of 2 selected", "All 2 selected"},
			{url.Values{"gender__exact": {"1"}}, "0 of 1 selected", "1 selected"},
		} {
			var resp *djangotest.Response
			djangotest.AssertNumQueries(t, db, 4, func() {
				resp = env.client.Get(changelistURL, djangotest.Query(tc.extra))
			})
			djangotest.AssertEqual(t, ctxVal(t, resp, "selection_note"), any(tc.note))
			djangotest.AssertEqual(t, ctxVal(t, resp, "selection_note_all"), any(tc.all))
		}
	})
}

// Ported from Django: tests/admin_views/tests.py::AdminCustomQuerysetTest.test_change_view
func TestCustomQuerysetChangeView(t *testing.T) {
	djangotest.EachDB(t, customQuerysetModels(), func(t *testing.T, db *orm.DB) {
		env, pks := customQuerysetEnv(t, db)
		for _, i := range pks {
			u := mustReverse(t, env.router, "admin:admin_views_emptymodel_change", i)
			resp := env.client.Get(u, djangotest.Follow())
			if i > 1 {
				djangotest.AssertStatus(t, resp, http.StatusOK)
			} else {
				djangotest.AssertRedirects(t, resp, mustReverse(t, env.router, "admin:index"))
				djangotest.AssertMessages(t, resp, []messages.Message{
					{Level: messages.LevelWarning, Message: "empty model with ID “1” doesn’t exist. Perhaps it was deleted?"},
				})
			}
		}
	})
}

// assertSaveMessage asserts that resp, the page after an add or a change
// with follow, shows the success message of the object pk of the model slug
// with label, verb "added" or "changed".
func assertSaveMessage(t *testing.T, env *adminTestEnv, resp *djangotest.Response, verbose, slug string, pk int64, label, verb string) {
	t.Helper()
	djangotest.AssertStatus(t, resp, http.StatusOK)
	djangotest.AssertContains(t, resp, fmt.Sprintf(
		`<li class="success">The %s “<a href="%s">%s</a>” was %s successfully.</li>`,
		verbose, mustReverse(t, env.router, "admin:admin_views_"+slug+"_change", pk), label, verb),
		djangotest.HTML())
}

// mustCountRows returns the number of rows of T.
func mustCountRows[T any](t *testing.T, db *orm.DB) int64 {
	t.Helper()
	n, err := orm.Query[T](db).Count(context.Background())
	if err != nil {
		t.Fatalf("Count %T: %v", *new(T), err)
	}
	return n
}

// mustFirst returns the row of T with the lowest primary key.
func mustFirst[T any](t *testing.T, db *orm.DB) T {
	t.Helper()
	obj, err := orm.Query[T](db).OrderBy("pk").First(context.Background())
	if err != nil {
		t.Fatalf("First %T: %v", obj, err)
	}
	return obj
}

// Ported from Django: tests/admin_views/tests.py::AdminCustomQuerysetTest.test_add_model_modeladmin_defer_qs
func TestCustomQuerysetAddModelModelAdminDeferQS(t *testing.T) {
	djangotest.EachDB(t, customQuerysetModels(), func(t *testing.T, db *orm.DB) {
		env, _ := customQuerysetEnv(t, db)
		// Test for #14529. defer() is used in ModelAdmin.get_queryset()

		// model has __str__ method
		djangotest.AssertEqual(t, mustCountRows[CoverLetter](t, db), 0)
		// Emulate model instance creation via the admin
		resp := env.client.Post(mustReverse(t, env.router, "admin:admin_views_coverletter_add"),
			url.Values{"author": {"Candidate, Best"}, "_save": {"Save"}}, djangotest.Follow())
		djangotest.AssertEqual(t, mustCountRows[CoverLetter](t, db), 1)
		// Message should contain non-ugly model verbose name
		cl := mustFirst[CoverLetter](t, db)
		assertSaveMessage(t, env, resp, "cover letter", "coverletter", cl.ID, "Candidate, Best", "added")

		// model has no __str__ method
		djangotest.AssertEqual(t, mustCountRows[ShortMessage](t, db), 0)
		// Emulate model instance creation via the admin
		resp = env.client.Post(mustReverse(t, env.router, "admin:admin_views_shortmessage_add"),
			url.Values{"content": {"What's this SMS thing?"}, "_save": {"Save"}}, djangotest.Follow())
		djangotest.AssertEqual(t, mustCountRows[ShortMessage](t, db), 1)
		// Message should contain non-ugly model verbose name
		sm := mustFirst[ShortMessage](t, db)
		assertSaveMessage(t, env, resp, "short message", "shortmessage", sm.ID,
			fmt.Sprintf("ShortMessage object (%d)", sm.ID), "added")
	})
}

// Ported from Django: tests/admin_views/tests.py::AdminCustomQuerysetTest.test_add_model_modeladmin_only_qs
func TestCustomQuerysetAddModelModelAdminOnlyQS(t *testing.T) {
	djangotest.EachDB(t, customQuerysetModels(), func(t *testing.T, db *orm.DB) {
		env, _ := customQuerysetEnv(t, db)
		// Test for #14529. only() is used in ModelAdmin.get_queryset()

		// model has __str__ method
		djangotest.AssertEqual(t, mustCountRows[Telegram](t, db), 0)
		// Emulate model instance creation via the admin
		resp := env.client.Post(mustReverse(t, env.router, "admin:admin_views_telegram_add"),
			url.Values{"title": {"Urgent telegram"}, "_save": {"Save"}}, djangotest.Follow())
		djangotest.AssertEqual(t, mustCountRows[Telegram](t, db), 1)
		// Message should contain non-ugly model verbose name
		tg := mustFirst[Telegram](t, db)
		assertSaveMessage(t, env, resp, "telegram", "telegram", tg.ID, "Urgent telegram", "added")

		// model has no __str__ method
		djangotest.AssertEqual(t, mustCountRows[Paper](t, db), 0)
		// Emulate model instance creation via the admin
		resp = env.client.Post(mustReverse(t, env.router, "admin:admin_views_paper_add"),
			url.Values{"title": {"My Modified Paper Title"}, "_save": {"Save"}}, djangotest.Follow())
		djangotest.AssertEqual(t, mustCountRows[Paper](t, db), 1)
		// Message should contain non-ugly model verbose name
		p := mustFirst[Paper](t, db)
		assertSaveMessage(t, env, resp, "paper", "paper", p.ID, fmt.Sprintf("Paper object (%d)", p.ID), "added")
	})
}

// Ported from Django: tests/admin_views/tests.py::AdminCustomQuerysetTest.test_edit_model_modeladmin_defer_qs
func TestCustomQuerysetEditModelModelAdminDeferQS(t *testing.T) {
	djangotest.EachDB(t, customQuerysetModels(), func(t *testing.T, db *orm.DB) {
		env, _ := customQuerysetEnv(t, db)
		// Test for #14529. defer() is used in ModelAdmin.get_queryset()

		// model has __str__ method
		written := orm.NewDate(2008, time.March, 18)
		cl := mustCreate(t, db, &CoverLetter{Author: "John Doe", DateWritten: &written})
		djangotest.AssertEqual(t, mustCountRows[CoverLetter](t, db), 1)
		u := mustReverse(t, env.router, "admin:admin_views_coverletter_change", cl.ID)
		djangotest.AssertStatus(t, env.client.Get(u), http.StatusOK)
		// Emulate model instance edit via the admin
		resp := env.client.Post(u, url.Values{"author": {"John Doe II"}, "_save": {"Save"}}, djangotest.Follow())
		djangotest.AssertEqual(t, mustCountRows[CoverLetter](t, db), 1)
		// Message should contain non-ugly model verbose name. Instance
		// representation is set by model's __str__()
		assertSaveMessage(t, env, resp, "cover letter", "coverletter", cl.ID, "John Doe II", "changed")
		// The deferred field keeps its value.
		got := mustFirst[CoverLetter](t, db)
		if got.DateWritten == nil || *got.DateWritten != written {
			t.Errorf("date_written = %v, want %v", got.DateWritten, written)
		}

		// model has no __str__ method
		sm := mustCreate(t, db, &ShortMessage{Content: "This is expensive"})
		djangotest.AssertEqual(t, mustCountRows[ShortMessage](t, db), 1)
		u = mustReverse(t, env.router, "admin:admin_views_shortmessage_change", sm.ID)
		djangotest.AssertStatus(t, env.client.Get(u), http.StatusOK)
		// Emulate model instance edit via the admin
		resp = env.client.Post(u, url.Values{"content": {"Too expensive"}, "_save": {"Save"}}, djangotest.Follow())
		djangotest.AssertEqual(t, mustCountRows[ShortMessage](t, db), 1)
		// Message should contain non-ugly model verbose name. The ugly(!)
		// instance representation is set by __str__().
		assertSaveMessage(t, env, resp, "short message", "shortmessage", sm.ID,
			fmt.Sprintf("ShortMessage object (%d)", sm.ID), "changed")
	})
}

// Ported from Django: tests/admin_views/tests.py::AdminCustomQuerysetTest.test_edit_model_modeladmin_only_qs
func TestCustomQuerysetEditModelModelAdminOnlyQS(t *testing.T) {
	djangotest.EachDB(t, customQuerysetModels(), func(t *testing.T, db *orm.DB) {
		env, _ := customQuerysetEnv(t, db)
		// Test for #14529. only() is used in ModelAdmin.get_queryset()

		// model has __str__ method
		tg := mustCreate(t, db, &Telegram{Title: "First Telegram"})
		djangotest.AssertEqual(t, mustCountRows[Telegram](t, db), 1)
		u := mustReverse(t, env.router, "admin:admin_views_telegram_change", tg.ID)
		djangotest.AssertStatus(t, env.client.Get(u), http.StatusOK)
		// Emulate model instance edit via the admin
		resp := env.client.Post(u, url.Values{"title": {"Telegram without typo"}, "_save": {"Save"}}, djangotest.Follow())
		djangotest.AssertEqual(t, mustCountRows[Telegram](t, db), 1)
		// Message should contain non-ugly model verbose name. The instance
		// representation is set by model's __str__()
		assertSaveMessage(t, env, resp, "telegram", "telegram", tg.ID, "Telegram without typo", "changed")

		// model has no __str__ method
		author := "Ann"
		p := mustCreate(t, db, &Paper{Title: "My Paper Title", Author: &author})
		djangotest.AssertEqual(t, mustCountRows[Paper](t, db), 1)
		u = mustReverse(t, env.router, "admin:admin_views_paper_change", p.ID)
		djangotest.AssertStatus(t, env.client.Get(u), http.StatusOK)
		// Emulate model instance edit via the admin
		resp = env.client.Post(u, url.Values{"title": {"My Modified Paper Title"}, "_save": {"Save"}}, djangotest.Follow())
		djangotest.AssertEqual(t, mustCountRows[Paper](t, db), 1)
		// Message should contain non-ugly model verbose name. The ugly(!)
		// instance representation is set by __str__().
		assertSaveMessage(t, env, resp, "paper", "paper", p.ID, fmt.Sprintf("Paper object (%d)", p.ID), "changed")
		// The deferred field keeps its value.
		got := mustFirst[Paper](t, db)
		if got.Author == nil || *got.Author != author {
			t.Errorf("author = %v, want %q", got.Author, author)
		}
	})
}

// Ported from Django: tests/admin_views/tests.py::AdminCustomQuerysetTest.test_history_view_custom_qs
func TestCustomQuerysetHistoryViewCustomQS(t *testing.T) {
	djangotest.EachDB(t, customQuerysetModels(), func(t *testing.T, db *orm.DB) {
		env, _ := customQuerysetEnv(t, db)
		mustCreate(t, db, &FilteredManager{ID: 1})
		mustCreate(t, db, &FilteredManager{ID: 2})
		resp := env.client.Get(mustReverse(t, env.router, "admin:admin_views_filteredmanager_changelist"))
		djangotest.AssertContains(t, resp, "PK=1")
		djangotest.AssertContains(t, resp, "PK=2")
		djangotest.AssertStatus(t,
			env.client.Get(mustReverse(t, env.router, "admin:admin_views_filteredmanager_history", 1)), http.StatusOK)
		djangotest.AssertStatus(t,
			env.client.Get(mustReverse(t, env.router, "admin:admin_views_filteredmanager_history", 2)), http.StatusOK)
	})
}

// Ported from Django: tests/admin_views/tests.py::AdminViewBasicTest.test_change_list_sorting_preserve_queryset_ordering
func TestChangeListSortingPreserveQuerysetOrdering(t *testing.T) {
	djangotest.EachDB(t, customQuerysetModels(), func(t *testing.T, db *orm.DB) {
		env, _ := customQuerysetEnv(t, db)
		p1 := mustCreate(t, db, &Person{Name: "Amy", Gender: 1, Alive: true, Age: 80})
		p2 := mustCreate(t, db, &Person{Name: "Bob", Gender: 1, Alive: true, Age: 70})
		p3 := mustCreate(t, db, &Person{Name: "Chris", Gender: 2, Alive: false, Age: 60})
		link1 := mustReverse(t, env.router, "admin:admin_views_person_change", p1.ID)
		link2 := mustReverse(t, env.router, "admin:admin_views_person_change", p2.ID)
		link3 := mustReverse(t, env.router, "admin:admin_views_person_change", p3.ID)

		resp := env.client.Get(mustReverse(t, env.router, "admin:admin_views_person_changelist"))
		assertContentBefore(t, resp.Body, link3, link2, "")
		assertContentBefore(t, resp.Body, link2, link1, "")
	})
}
