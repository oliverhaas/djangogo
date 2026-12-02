package orm_test

import (
	"context"
	"errors"
	"slices"
	"strconv"
	"strings"
	"testing"

	"github.com/oliverhaas/djangogo/djangotest"
	"github.com/oliverhaas/djangogo/orm"
)

// Models ported from Django's tests/many_to_many/models.py.

type m2mPublication struct {
	ID    int64
	Title string `orm:"max_length=30"`
}

// Meta sets default title ordering as in Django's many_to_many.Publication.
func (m2mPublication) Meta() orm.Meta { return orm.Meta{Ordering: []string{"title"}} }

type m2mTag struct {
	ID   int64
	Name string `orm:"max_length=50"`
}

type m2mArticle struct {
	orm.RelCache
	ID           int64
	Headline     string `orm:"max_length=100"`
	Publications orm.M2M[m2mPublication]
	Tags         orm.M2M[m2mTag]  `orm:"related_name=tags"`
	Authors      orm.M2M[m2mUser] `orm:"through=m2mUserArticle"`
}

// String returns the headline, as Django's Article.__str__ does.
func (a m2mArticle) String() string { return a.Headline }

// Meta sets the headline ordering and the default manager of Django's
// many_to_many.Article.
func (m2mArticle) Meta() orm.Meta {
	return orm.Meta{Ordering: []string{"headline"}, Managers: []orm.AnyManager{m2mNoDeletedArticles}}
}

// m2mNoDeletedArticles is Django's NoDeletedArticleManager, the default
// manager of many_to_many.Article: it leaves out the articles with the
// headline "deleted".
var m2mNoDeletedArticles = orm.NewManager("objects", func(qs *orm.QuerySet[m2mArticle]) *orm.QuerySet[m2mArticle] {
	return qs.Exclude("headline", "deleted")
})

type m2mHiddenArticleA struct {
	ID           int64
	Publications orm.M2M[m2mPublication] `orm:"related_name=+"`
}

type m2mHiddenArticleB struct {
	ID           int64
	Publications orm.M2M[m2mPublication] `orm:"related_name=+"`
}

type m2mNullableTargetArticle struct {
	ID           int64
	Headline     string                  `orm:"max_length=100"`
	Publications orm.M2M[m2mPublication] `orm:"through=m2mNullablePublicationThrough"`
}

type m2mNullablePublicationThrough struct {
	ID          int64
	Article     orm.FK[m2mNullableTargetArticle] `orm:"on_delete=cascade"`
	Publication orm.FK[m2mPublication]           `orm:"null;on_delete=cascade"`
}

type m2mUser struct {
	orm.RelCache
	ID       int64
	Username string `orm:"max_length=20;unique"`
}

func (u m2mUser) String() string { return u.Username }

type m2mUserArticle struct {
	ID      int64
	User    orm.FK[m2mUser]    `orm:"on_delete=cascade;to_field=username"`
	Article orm.FK[m2mArticle] `orm:"on_delete=cascade"`
}

// m2mModels returns the model list for the many_to_many test app.
func m2mModels() []any {
	return []any{djangotest.App("many_to_many",
		&m2mPublication{}, &m2mTag{}, &m2mArticle{},
		&m2mHiddenArticleA{}, &m2mHiddenArticleB{},
		&m2mNullableTargetArticle{}, &m2mNullablePublicationThrough{},
		&m2mUser{}, &m2mUserArticle{},
	)}
}

// usernames returns the usernames of users.
func usernames(users []m2mUser) []string {
	out := make([]string, len(users))
	for i, u := range users {
		out[i] = u.Username
	}
	return out
}

// allOf returns every row of the related manager mgr and fails the test on
// an error.
func allOf[T any](t *testing.T, mgr *orm.ManyManager[T]) []T {
	t.Helper()
	rows, err := mgr.All(context.Background())
	if err != nil {
		t.Fatalf("All: %v", err)
	}
	return rows
}

// m2mFixture holds the shared setUpTestData rows for ManyToManyTests.
type m2mFixture struct {
	p1, p2, p3, p4 *m2mPublication
	a1, a2, a3, a4 *m2mArticle
}

// m2mSetUp populates the base publications and articles from ManyToManyTests.setUpTestData.
func m2mSetUp(t *testing.T, db *orm.DB) m2mFixture {
	t.Helper()
	ctx := context.Background()
	p1 := create(t, db, &m2mPublication{Title: "The Python Journal"})
	p2 := create(t, db, &m2mPublication{Title: "Science News"})
	p3 := create(t, db, &m2mPublication{Title: "Science Weekly"})
	p4 := create(t, db, &m2mPublication{Title: "Highlights for Children"})

	a1 := create(t, db, &m2mArticle{Headline: "Django lets you build web apps easily"})
	if err := orm.Many[m2mPublication](db, a1, "publications").Add(ctx, p1); err != nil {
		t.Fatalf("add a1.publications: %v", err)
	}

	a2 := create(t, db, &m2mArticle{Headline: "NASA uses Python"})
	if err := orm.Many[m2mPublication](db, a2, "publications").Add(ctx, p1, p2, p3, p4); err != nil {
		t.Fatalf("add a2.publications: %v", err)
	}

	a3 := create(t, db, &m2mArticle{Headline: "NASA finds intelligent life on Earth"})
	if err := orm.Many[m2mPublication](db, a3, "publications").Add(ctx, p2); err != nil {
		t.Fatalf("add a3.publications: %v", err)
	}

	a4 := create(t, db, &m2mArticle{Headline: "Oxygen-free diet works wonders"})
	if err := orm.Many[m2mPublication](db, a4, "publications").Add(ctx, p2); err != nil {
		t.Fatalf("add a4.publications: %v", err)
	}

	return m2mFixture{p1: p1, p2: p2, p3: p3, p4: p4, a1: a1, a2: a2, a3: a3, a4: a4}
}

// pubTitles extracts titles from a publication slice for assertions.
func pubTitles(pubs []m2mPublication) []string {
	out := make([]string, len(pubs))
	for i, p := range pubs {
		out[i] = p.Title
	}
	return out
}

// articleHeadlines extracts headlines from an article slice for assertions.
func articleHeadlines(articles []m2mArticle) []string {
	out := make([]string, len(articles))
	for i, a := range articles {
		out[i] = a.Headline
	}
	return out
}

// Ported from Django: tests/many_to_many/tests.py::ManyToManyTests.test_add
func TestManyToManyAdd(t *testing.T) {
	djangotest.EachDB(t, m2mModels(), func(t *testing.T, db *orm.DB) {
		ctx := context.Background()
		f := m2mSetUp(t, db)

		// Unsaved instance cannot use M2M relationship.
		a5 := &m2mArticle{Headline: "Django lets you create web apps easily"}
		err := orm.Many[m2mPublication](db, a5, "publications").Add(ctx, f.p1)
		assertErrorContains(t, err, `"<m2mArticle: Django lets you create web apps easily>" needs to have `+
			`a value for field "id" before this many-to-many relationship can be used`)

		// Save and associate.
		if err := orm.Query[m2mArticle](db).Save(ctx, a5); err != nil {
			t.Fatalf("save a5: %v", err)
		}
		if err := orm.Many[m2mPublication](db, a5, "publications").Add(ctx, f.p1); err != nil {
			t.Fatalf("add p1: %v", err)
		}
		pubs, err := orm.Many[m2mPublication](db, a5, "publications").All(ctx)
		if err != nil {
			t.Fatalf("all a5.publications: %v", err)
		}
		djangotest.AssertSequenceEqual(t, pubTitles(pubs), []string{f.p1.Title})

		// Adding multiple and duplicates is idempotent.
		a6 := create(t, db, &m2mArticle{Headline: "ESA uses Python"})
		if err := orm.Many[m2mPublication](db, a6, "publications").Add(ctx, f.p1, f.p2); err != nil {
			t.Fatalf("add p1, p2: %v", err)
		}
		if err := orm.Many[m2mPublication](db, a6, "publications").Add(ctx, f.p3); err != nil {
			t.Fatalf("add p3: %v", err)
		}
		if err := orm.Many[m2mPublication](db, a6, "publications").Add(ctx, f.p3); err != nil {
			t.Fatalf("re-add p3: %v", err)
		}
		pubs, err = orm.Many[m2mPublication](db, a6, "publications").All(ctx)
		if err != nil {
			t.Fatalf("all a6.publications: %v", err)
		}
		djangotest.AssertSequenceEqual(t, pubTitles(pubs), []string{f.p2.Title, f.p3.Title, f.p1.Title})

		// Wrong target type is rejected at runtime when constructing the manager.
		if _, err := orm.Many[m2mArticle](db, a6, "publications").All(ctx); err == nil {
			t.Fatal("expected error for mismatched target type")
		}

		// Create directly through the M2M manager.
		p5 := &m2mPublication{Title: "Highlights for Adults"}
		if err := orm.Many[m2mPublication](db, a6, "publications").Create(ctx, p5); err != nil {
			t.Fatalf("create p5: %v", err)
		}
		pubs, err = orm.Many[m2mPublication](db, a6, "publications").All(ctx)
		if err != nil {
			t.Fatalf("all after create: %v", err)
		}
		djangotest.AssertSequenceEqual(t, pubTitles(pubs), []string{p5.Title, f.p2.Title, f.p3.Title, f.p1.Title})
	})
}

// Ported from Django: tests/many_to_many/tests.py::ManyToManyTests.test_add_remove_set_by_pk
func TestManyToManyAddRemoveSetByPK(t *testing.T) {
	djangotest.EachDB(t, m2mModels(), func(t *testing.T, db *orm.DB) {
		ctx := context.Background()
		f := m2mSetUp(t, db)

		a5 := create(t, db, &m2mArticle{Headline: "Django lets you create web apps easily"})
		mgr := orm.Many[m2mPublication](db, a5, "publications")
		if err := mgr.AddPKs(ctx, f.p1.ID); err != nil {
			t.Fatalf("AddPKs: %v", err)
		}
		pubs, err := mgr.All(ctx)
		if err != nil {
			t.Fatalf("All: %v", err)
		}
		djangotest.AssertSequenceEqual(t, pubTitles(pubs), []string{f.p1.Title})

		if err := mgr.SetPKs(ctx, []any{f.p2.ID}); err != nil {
			t.Fatalf("SetPKs: %v", err)
		}
		pubs, err = mgr.All(ctx)
		if err != nil {
			t.Fatalf("All after SetPKs: %v", err)
		}
		djangotest.AssertSequenceEqual(t, pubTitles(pubs), []string{f.p2.Title})

		if err := mgr.RemovePKs(ctx, f.p2.ID); err != nil {
			t.Fatalf("RemovePKs: %v", err)
		}
		pubs, err = mgr.All(ctx)
		if err != nil {
			t.Fatalf("All after RemovePKs: %v", err)
		}
		djangotest.AssertEqual(t, len(pubs), 0)
	})
}

// Ported from Django: tests/many_to_many/tests.py::ManyToManyTests.test_add_remove_set_by_to_field
func TestManyToManyAddRemoveSetByToField(t *testing.T) {
	djangotest.EachDB(t, m2mModels(), func(t *testing.T, db *orm.DB) {
		ctx := context.Background()
		m2mSetUp(t, db)
		user1 := create(t, db, &m2mUser{Username: "Jean"})
		user2 := create(t, db, &m2mUser{Username: "Joe"})
		a5 := create(t, db, &m2mArticle{Headline: "Django lets you create web apps easily"})
		mgr := orm.Many[m2mUser](db, a5, "authors")
		if err := mgr.AddPKs(ctx, user1.Username); err != nil {
			t.Fatalf("AddPKs: %v", err)
		}
		djangotest.AssertSequenceEqual(t, usernames(allOf(t, mgr)), []string{"Jean"})
		if err := mgr.SetPKs(ctx, []any{user2.Username}); err != nil {
			t.Fatalf("SetPKs: %v", err)
		}
		djangotest.AssertSequenceEqual(t, usernames(allOf(t, mgr)), []string{"Joe"})
		if err := mgr.RemovePKs(ctx, user2.Username); err != nil {
			t.Fatalf("RemovePKs: %v", err)
		}
		djangotest.AssertEqual(t, len(allOf(t, mgr)), 0)
	})
}

// Ported from Django: tests/many_to_many/tests.py::ManyToManyTests.test_related_manager_refresh
//
// A Go related manager reads the key of its owner when Many builds it, so
// each step builds a new one, as each Django access of user.article_set does.
func TestManyToManyRelatedManagerRefresh(t *testing.T) {
	djangotest.EachDB(t, m2mModels(), func(t *testing.T, db *orm.DB) {
		ctx := context.Background()
		f := m2mSetUp(t, db)
		user1 := create(t, db, &m2mUser{Username: "Jean"})
		user2 := create(t, db, &m2mUser{Username: "Joe"})
		if err := orm.Many[m2mUser](db, f.a3, "authors").AddPKs(ctx, user1.Username); err != nil {
			t.Fatalf("AddPKs: %v", err)
		}
		articles := func(u *m2mUser) []string {
			return articleHeadlines(allOf(t, orm.Many[m2mArticle](db, u, "m2marticle_set")))
		}
		djangotest.AssertSequenceEqual(t, articles(user1), []string{f.a3.Headline})
		// Change the username on a different instance of the same user.
		user1FromDB, err := orm.Query[m2mUser](db).Get(ctx, "pk", user1.ID)
		if err != nil {
			t.Fatalf("Get: %v", err)
		}
		djangotest.AssertSequenceEqual(t, articles(&user1FromDB), []string{f.a3.Headline})
		user1FromDB.Username = "Paul"
		if err := orm.Many[m2mUser](db, f.a3, "authors").SetPKs(ctx, []any{user2.Username}); err != nil {
			t.Fatalf("SetPKs: %v", err)
		}
		if err := orm.Query[m2mUser](db).Save(ctx, &user1FromDB); err != nil {
			t.Fatalf("Save: %v", err)
		}
		// Assign a different article.
		if err := orm.Many[m2mUser](db, f.a4, "authors").AddPKs(ctx, user1FromDB.Username); err != nil {
			t.Fatalf("AddPKs: %v", err)
		}
		djangotest.AssertSequenceEqual(t, articles(&user1FromDB), []string{f.a4.Headline})
		// Refresh the instance with an evaluated related manager.
		if err := orm.Query[m2mUser](db).RefreshFromDB(ctx, user1); err != nil {
			t.Fatalf("RefreshFromDB: %v", err)
		}
		djangotest.AssertEqual(t, user1.Username, "Paul")
		djangotest.AssertSequenceEqual(t, articles(user1), []string{f.a4.Headline})
	})
}

// No Django test exists: the objects that Add, Set and Remove take, the
// filters across the relation, PrefetchRelated in both directions, Count and
// the primary keys of ManyValues and SetManyPKs go through the username
// that the through model refers to.
func TestManyToManyToFieldObjects(t *testing.T) {
	djangotest.EachDB(t, m2mModels(), func(t *testing.T, db *orm.DB) {
		ctx := context.Background()
		f := m2mSetUp(t, db)
		jean := create(t, db, &m2mUser{Username: "Jean"})
		joe := create(t, db, &m2mUser{Username: "Joe"})
		mgr := orm.Many[m2mUser](db, f.a1, "authors")
		if err := mgr.Add(ctx, jean, joe); err != nil {
			t.Fatalf("Add: %v", err)
		}
		rows, err := orm.Query[m2mUserArticle](db).OrderBy("id").All(ctx)
		if err != nil {
			t.Fatalf("through rows: %v", err)
		}
		djangotest.AssertEqual(t, len(rows), 2)
		djangotest.AssertEqual(t, rows[0].User.Key(), any("Jean"))
		count, err := mgr.Count(ctx)
		if err != nil {
			t.Fatalf("Count: %v", err)
		}
		djangotest.AssertEqual(t, count, int64(2))
		if err := mgr.Remove(ctx, jean); err != nil {
			t.Fatalf("Remove: %v", err)
		}
		djangotest.AssertSequenceEqual(t, usernames(allOf(t, mgr)), []string{"Joe"})
		if err := orm.Many[m2mArticle](db, jean, "m2marticle_set").Set(ctx, []*m2mArticle{f.a2}); err != nil {
			t.Fatalf("reverse Set: %v", err)
		}

		djangotest.AssertQuerySetEqual(t,
			orm.Query[m2mArticle](db).Filter("authors__username", "Jean"),
			[]string{f.a2.Headline}, func(a m2mArticle) string { return a.Headline })
		djangotest.AssertQuerySetEqual(t,
			orm.Query[m2mUser](db).Filter("m2marticle__headline", f.a1.Headline),
			[]string{"Joe"}, func(u m2mUser) string { return u.Username })

		articles, err := orm.Query[m2mArticle](db).Filter("pk__in", []any{f.a1.ID, f.a2.ID}).
			PrefetchRelated("authors").OrderBy("id").All(ctx)
		if err != nil {
			t.Fatalf("prefetch authors: %v", err)
		}
		for i, want := range [][]string{{"Joe"}, {"Jean"}} {
			got, ok := orm.Prefetched[m2mUser](&articles[i], "authors")
			djangotest.AssertEqual(t, ok, true)
			djangotest.AssertSequenceEqual(t, usernames(got), want)
		}
		users, err := orm.Query[m2mUser](db).PrefetchRelated("m2marticle_set").OrderBy("id").All(ctx)
		if err != nil {
			t.Fatalf("prefetch articles: %v", err)
		}
		for i, want := range [][]string{{f.a2.Headline}, {f.a1.Headline}} {
			got, ok := orm.Prefetched[m2mArticle](&users[i], "m2marticle_set")
			djangotest.AssertEqual(t, ok, true)
			djangotest.AssertSequenceEqual(t, articleHeadlines(got), want)
		}

		model, _ := db.Registry().ModelOf(&m2mArticle{})
		field, _ := model.ManyToManyField("authors")
		pks, err := orm.ManyValues(ctx, db, f.a1, field)
		if err != nil {
			t.Fatalf("ManyValues: %v", err)
		}
		djangotest.AssertSequenceEqual(t, pks, []any{joe.ID})
		if err := orm.SetManyPKs(ctx, db, f.a1, field, []any{jean.ID}); err != nil {
			t.Fatalf("SetManyPKs: %v", err)
		}
		djangotest.AssertSequenceEqual(t, usernames(allOf(t, mgr)), []string{"Jean"})
	})
}

// Ported from Django: tests/many_to_many/tests.py::ManyToManyTests.test_add_remove_invalid_type
func TestManyToManyAddRemoveInvalidType(t *testing.T) {
	djangotest.EachDB(t, m2mModels(), func(t *testing.T, db *orm.DB) {
		ctx := context.Background()
		f := m2mSetUp(t, db)
		mgr := orm.Many[m2mPublication](db, f.a1, "publications")

		if err := mgr.AddPKs(ctx, "invalid"); err == nil || !strings.Contains(err.Error(), "Field 'id' expected a number but got 'invalid'") {
			t.Errorf("AddPKs(invalid) = %v, want number conversion error", err)
		}
		if err := mgr.RemovePKs(ctx, "invalid"); err == nil || !strings.Contains(err.Error(), "Field 'id' expected a number but got 'invalid'") {
			t.Errorf("RemovePKs(invalid) = %v, want number conversion error", err)
		}
	})
}

// Ported from Django: tests/many_to_many/tests.py::ManyToManyTests.test_reverse_add
func TestManyToManyReverseAdd(t *testing.T) {
	djangotest.EachDB(t, m2mModels(), func(t *testing.T, db *orm.DB) {
		ctx := context.Background()
		f := m2mSetUp(t, db)

		a5 := create(t, db, &m2mArticle{Headline: "NASA finds intelligent life on Mars"})
		if err := orm.Many[m2mArticle](db, f.p2, "m2marticle_set").Add(ctx, a5); err != nil {
			t.Fatalf("reverse Add: %v", err)
		}
		arts, err := orm.Many[m2mArticle](db, f.p2, "m2marticle_set").All(ctx)
		if err != nil {
			t.Fatalf("reverse All: %v", err)
		}
		djangotest.AssertSequenceEqual(t, articleHeadlines(arts), []string{
			f.a3.Headline, a5.Headline, f.a2.Headline, f.a4.Headline,
		})
		pubs, err := orm.Many[m2mPublication](db, a5, "publications").All(ctx)
		if err != nil {
			t.Fatalf("a5.publications: %v", err)
		}
		djangotest.AssertSequenceEqual(t, pubTitles(pubs), []string{f.p2.Title})

		// Reverse Create.
		a6 := &m2mArticle{Headline: "Carbon-free diet works wonders"}
		if err := orm.Many[m2mArticle](db, f.p2, "m2marticle_set").Create(ctx, a6); err != nil {
			t.Fatalf("reverse Create: %v", err)
		}
		arts, err = orm.Many[m2mArticle](db, f.p2, "m2marticle_set").All(ctx)
		if err != nil {
			t.Fatalf("reverse All after Create: %v", err)
		}
		djangotest.AssertSequenceEqual(t, articleHeadlines(arts), []string{
			a6.Headline, f.a3.Headline, a5.Headline, f.a2.Headline, f.a4.Headline,
		})
		pubs, err = orm.Many[m2mPublication](db, &arts[3], "publications").All(ctx)
		if err != nil {
			t.Fatalf("arts[3].publications: %v", err)
		}
		djangotest.AssertSequenceEqual(t, pubTitles(pubs), []string{f.p4.Title, f.p2.Title, f.p3.Title, f.p1.Title})
	})
}

// Ported from Django: tests/many_to_many/tests.py::ManyToManyTests.test_fast_add_ignore_conflicts
func TestManyToManyFastAddIgnoreConflicts(t *testing.T) {
	djangotest.EachDB(t, m2mModels(), func(t *testing.T, db *orm.DB) {
		ctx := context.Background()
		f := m2mSetUp(t, db)

		djangotest.AssertNumQueries(t, db, 1, func() {
			if err := orm.Many[m2mPublication](db, f.a1, "publications").Add(ctx, f.p1, f.p2); err != nil {
				t.Fatalf("fast Add: %v", err)
			}
		})
	})
}

// Ported from Django: tests/many_to_many/tests.py::ManyToManyTests.test_related_sets
func TestManyToManyRelatedSets(t *testing.T) {
	djangotest.EachDB(t, m2mModels(), func(t *testing.T, db *orm.DB) {
		ctx := context.Background()
		f := m2mSetUp(t, db)

		pubs, err := orm.Many[m2mPublication](db, f.a1, "publications").All(ctx)
		if err != nil {
			t.Fatalf("a1.publications: %v", err)
		}
		djangotest.AssertSequenceEqual(t, pubTitles(pubs), []string{f.p1.Title})

		pubs, err = orm.Many[m2mPublication](db, f.a2, "publications").All(ctx)
		if err != nil {
			t.Fatalf("a2.publications: %v", err)
		}
		djangotest.AssertSequenceEqual(t, pubTitles(pubs), []string{f.p4.Title, f.p2.Title, f.p3.Title, f.p1.Title})

		arts, err := orm.Many[m2mArticle](db, f.p2, "m2marticle_set").All(ctx)
		if err != nil {
			t.Fatalf("p2.m2marticle_set: %v", err)
		}
		djangotest.AssertSequenceEqual(t, articleHeadlines(arts), []string{f.a3.Headline, f.a2.Headline, f.a4.Headline})

		arts, err = orm.Many[m2mArticle](db, f.p1, "m2marticle_set").All(ctx)
		if err != nil {
			t.Fatalf("p1.m2marticle_set: %v", err)
		}
		djangotest.AssertSequenceEqual(t, articleHeadlines(arts), []string{f.a1.Headline, f.a2.Headline})

		p4Reloaded, err := orm.Query[m2mPublication](db).Get(ctx, "id", f.p4.ID)
		if err != nil {
			t.Fatalf("get p4: %v", err)
		}
		arts, err = orm.Many[m2mArticle](db, &p4Reloaded, "m2marticle_set").All(ctx)
		if err != nil {
			t.Fatalf("p4.m2marticle_set: %v", err)
		}
		djangotest.AssertSequenceEqual(t, articleHeadlines(arts), []string{f.a2.Headline})
	})
}

// Ported from Django: tests/many_to_many/tests.py::ManyToManyTests.test_selects
func TestManyToManySelects(t *testing.T) {
	djangotest.EachDB(t, m2mModels(), func(t *testing.T, db *orm.DB) {
		ctx := context.Background()
		f := m2mSetUp(t, db)

		for _, tc := range []struct {
			key string
			val any
		}{
			{"publications__id__exact", f.p1.ID},
			{"publications__pk", f.p1.ID},
			{"publications", f.p1.ID},
			{"publications", f.p1},
		} {
			arts, err := orm.Query[m2mArticle](db).Filter(tc.key, tc.val).All(ctx)
			if err != nil {
				t.Fatalf("filter %s: %v", tc.key, err)
			}
			djangotest.AssertSequenceEqual(t, articleHeadlines(arts), []string{f.a1.Headline, f.a2.Headline})
		}

		// Multi-valued filter without and with Distinct.
		arts, err := orm.Query[m2mArticle](db).Filter("publications__title__startswith", "Science").All(ctx)
		if err != nil {
			t.Fatalf("filter startswith Science: %v", err)
		}
		djangotest.AssertSequenceEqual(t, articleHeadlines(arts), []string{
			f.a3.Headline, f.a2.Headline, f.a2.Headline, f.a4.Headline,
		})

		arts, err = orm.Query[m2mArticle](db).Filter("publications__title__startswith", "Science").Distinct().All(ctx)
		if err != nil {
			t.Fatalf("filter startswith Science distinct: %v", err)
		}
		djangotest.AssertSequenceEqual(t, articleHeadlines(arts), []string{
			f.a3.Headline, f.a2.Headline, f.a4.Headline,
		})

		// Count respects Distinct.
		n, err := orm.Query[m2mArticle](db).Filter("publications__title__startswith", "Science").Count(ctx)
		if err != nil {
			t.Fatalf("count: %v", err)
		}
		djangotest.AssertEqual(t, n, int64(4))

		n, err = orm.Query[m2mArticle](db).Filter("publications__title__startswith", "Science").Distinct().Count(ctx)
		if err != nil {
			t.Fatalf("distinct count: %v", err)
		}
		djangotest.AssertEqual(t, n, int64(3))

		// IN lookup with IDs, mixed IDs/objects, and objects.
		for _, inVals := range []any{
			[]int64{f.p1.ID, f.p2.ID},
			[]any{f.p1.ID, f.p2},
			[]*m2mPublication{f.p1, f.p2},
		} {
			arts, err = orm.Query[m2mArticle](db).Filter("publications__in", inVals).Distinct().All(ctx)
			if err != nil {
				t.Fatalf("filter publications__in: %v", err)
			}
			djangotest.AssertSequenceEqual(t, articleHeadlines(arts), []string{
				f.a1.Headline, f.a3.Headline, f.a2.Headline, f.a4.Headline,
			})
		}

		// Exclude across M2M uses correlated EXISTS.
		arts, err = orm.Query[m2mArticle](db).Exclude("publications", f.p2).All(ctx)
		if err != nil {
			t.Fatalf("exclude publications=p2: %v", err)
		}
		djangotest.AssertSequenceEqual(t, articleHeadlines(arts), []string{f.a1.Headline})
	})
}

// Ported from Django: tests/many_to_many/tests.py::ManyToManyTests.test_reverse_selects
func TestManyToManyReverseSelects(t *testing.T) {
	djangotest.EachDB(t, m2mModels(), func(t *testing.T, db *orm.DB) {
		ctx := context.Background()
		f := m2mSetUp(t, db)

		pubs, err := orm.Query[m2mPublication](db).Filter("m2marticle__headline__startswith", "NASA").All(ctx)
		if err != nil {
			t.Fatalf("reverse filter startswith NASA: %v", err)
		}
		djangotest.AssertSequenceEqual(t, pubTitles(pubs), []string{
			f.p4.Title, f.p2.Title, f.p2.Title, f.p3.Title, f.p1.Title,
		})

		for _, tc := range []struct {
			key string
			val any
		}{
			{"m2marticle__id__exact", f.a1.ID},
			{"m2marticle__pk", f.a1.ID},
			{"m2marticle", f.a1.ID},
			{"m2marticle", f.a1},
		} {
			pubs, err = orm.Query[m2mPublication](db).Filter(tc.key, tc.val).All(ctx)
			if err != nil {
				t.Fatalf("reverse filter %s: %v", tc.key, err)
			}
			djangotest.AssertSequenceEqual(t, pubTitles(pubs), []string{f.p1.Title})
		}

		for _, inVals := range []any{
			[]int64{f.a1.ID, f.a2.ID},
			[]any{f.a1.ID, f.a2},
			[]*m2mArticle{f.a1, f.a2},
		} {
			pubs, err = orm.Query[m2mPublication](db).Filter("m2marticle__in", inVals).Distinct().All(ctx)
			if err != nil {
				t.Fatalf("reverse filter in: %v", err)
			}
			djangotest.AssertSequenceEqual(t, pubTitles(pubs), []string{
				f.p4.Title, f.p2.Title, f.p3.Title, f.p1.Title,
			})
		}
	})
}

// Ported from Django: tests/many_to_many/tests.py::ManyToManyTests.test_delete
func TestManyToManyDelete(t *testing.T) {
	djangotest.EachDB(t, m2mModels(), func(t *testing.T, db *orm.DB) {
		ctx := context.Background()
		f := m2mSetUp(t, db)

		if _, err := orm.Query[m2mPublication](db).Filter("pk", f.p1.ID).Delete(ctx); err != nil {
			t.Fatalf("delete p1: %v", err)
		}
		pubs, err := orm.Query[m2mPublication](db).All(ctx)
		if err != nil {
			t.Fatalf("all pubs: %v", err)
		}
		djangotest.AssertSequenceEqual(t, pubTitles(pubs), []string{f.p4.Title, f.p2.Title, f.p3.Title})

		a1Pubs, err := orm.Many[m2mPublication](db, f.a1, "publications").All(ctx)
		if err != nil {
			t.Fatalf("a1.publications: %v", err)
		}
		djangotest.AssertEqual(t, len(a1Pubs), 0)

		if _, err := orm.Query[m2mArticle](db).Filter("pk", f.a2.ID).Delete(ctx); err != nil {
			t.Fatalf("delete a2: %v", err)
		}
		arts, err := orm.Query[m2mArticle](db).All(ctx)
		if err != nil {
			t.Fatalf("all articles: %v", err)
		}
		djangotest.AssertSequenceEqual(t, articleHeadlines(arts), []string{f.a1.Headline, f.a3.Headline, f.a4.Headline})

		p2Arts, err := orm.Many[m2mArticle](db, f.p2, "m2marticle_set").All(ctx)
		if err != nil {
			t.Fatalf("p2.m2marticle_set: %v", err)
		}
		djangotest.AssertSequenceEqual(t, articleHeadlines(p2Arts), []string{f.a3.Headline, f.a4.Headline})
	})
}

// Ported from Django: tests/many_to_many/tests.py::ManyToManyTests.test_bulk_delete
func TestManyToManyBulkDelete(t *testing.T) {
	djangotest.EachDB(t, m2mModels(), func(t *testing.T, db *orm.DB) {
		ctx := context.Background()
		f := m2mSetUp(t, db)

		if _, err := orm.Query[m2mPublication](db).Filter("title__startswith", "Science").Delete(ctx); err != nil {
			t.Fatalf("bulk delete pubs: %v", err)
		}
		pubs, err := orm.Query[m2mPublication](db).All(ctx)
		if err != nil {
			t.Fatalf("all pubs: %v", err)
		}
		djangotest.AssertSequenceEqual(t, pubTitles(pubs), []string{f.p4.Title, f.p1.Title})

		a2Pubs, err := orm.Many[m2mPublication](db, f.a2, "publications").All(ctx)
		if err != nil {
			t.Fatalf("a2.publications: %v", err)
		}
		djangotest.AssertSequenceEqual(t, pubTitles(a2Pubs), []string{f.p4.Title, f.p1.Title})

		q := orm.Query[m2mArticle](db).Filter("headline__startswith", "Django")
		if _, err := q.Delete(ctx); err != nil {
			t.Fatalf("bulk delete articles: %v", err)
		}
		rem, err := q.All(ctx)
		if err != nil {
			t.Fatalf("re-query: %v", err)
		}
		djangotest.AssertEqual(t, len(rem), 0)

		p1Arts, err := orm.Many[m2mArticle](db, f.p1, "m2marticle_set").All(ctx)
		if err != nil {
			t.Fatalf("p1.m2marticle_set: %v", err)
		}
		djangotest.AssertSequenceEqual(t, articleHeadlines(p1Arts), []string{f.a2.Headline})
	})
}

// Ported from Django: tests/many_to_many/tests.py::ManyToManyTests.test_remove
func TestManyToManyRemove(t *testing.T) {
	djangotest.EachDB(t, m2mModels(), func(t *testing.T, db *orm.DB) {
		ctx := context.Background()
		f := m2mSetUp(t, db)

		if err := orm.Many[m2mPublication](db, f.a4, "publications").Remove(ctx, f.p2); err != nil {
			t.Fatalf("forward Remove: %v", err)
		}
		arts, err := orm.Many[m2mArticle](db, f.p2, "m2marticle_set").All(ctx)
		if err != nil {
			t.Fatalf("p2.m2marticle_set: %v", err)
		}
		djangotest.AssertSequenceEqual(t, articleHeadlines(arts), []string{f.a3.Headline, f.a2.Headline})

		pubs, err := orm.Many[m2mPublication](db, f.a4, "publications").All(ctx)
		if err != nil {
			t.Fatalf("a4.publications: %v", err)
		}
		djangotest.AssertEqual(t, len(pubs), 0)

		// Reverse remove.
		if err := orm.Many[m2mArticle](db, f.p2, "m2marticle_set").Remove(ctx, f.a3); err != nil {
			t.Fatalf("reverse Remove: %v", err)
		}
		arts, err = orm.Many[m2mArticle](db, f.p2, "m2marticle_set").All(ctx)
		if err != nil {
			t.Fatalf("p2.m2marticle_set after reverse remove: %v", err)
		}
		djangotest.AssertSequenceEqual(t, articleHeadlines(arts), []string{f.a2.Headline})
	})
}

// Ported from Django: tests/many_to_many/tests.py::ManyToManyTests.test_set
func TestManyToManySet(t *testing.T) {
	djangotest.EachDB(t, m2mModels(), func(t *testing.T, db *orm.DB) {
		ctx := context.Background()
		f := m2mSetUp(t, db)

		p2Mgr := orm.Many[m2mArticle](db, f.p2, "m2marticle_set")
		a4Mgr := orm.Many[m2mPublication](db, f.a4, "publications")

		if err := p2Mgr.Set(ctx, []*m2mArticle{f.a4, f.a3}); err != nil {
			t.Fatalf("p2.Set: %v", err)
		}
		arts, _ := p2Mgr.All(ctx)
		djangotest.AssertSequenceEqual(t, articleHeadlines(arts), []string{f.a3.Headline, f.a4.Headline})

		if err := a4Mgr.SetPKs(ctx, []any{f.p3.ID}); err != nil {
			t.Fatalf("a4.SetPKs: %v", err)
		}
		arts, _ = p2Mgr.All(ctx)
		djangotest.AssertSequenceEqual(t, articleHeadlines(arts), []string{f.a3.Headline})
		pubs, _ := a4Mgr.All(ctx)
		djangotest.AssertSequenceEqual(t, pubTitles(pubs), []string{f.p3.Title})

		// Empty set clears.
		if err := p2Mgr.Set(ctx, nil); err != nil {
			t.Fatalf("p2.Set(nil): %v", err)
		}
		arts, _ = p2Mgr.All(ctx)
		djangotest.AssertEqual(t, len(arts), 0)

		// With SetClear() option.
		if err := p2Mgr.Set(ctx, []*m2mArticle{f.a4, f.a3}, orm.SetClear()); err != nil {
			t.Fatalf("p2.Set(clear): %v", err)
		}
		arts, _ = p2Mgr.All(ctx)
		djangotest.AssertSequenceEqual(t, articleHeadlines(arts), []string{f.a3.Headline, f.a4.Headline})

		if err := a4Mgr.SetPKs(ctx, []any{f.p3.ID}, orm.SetClear()); err != nil {
			t.Fatalf("a4.SetPKs(clear): %v", err)
		}
		pubs, _ = a4Mgr.All(ctx)
		djangotest.AssertSequenceEqual(t, pubTitles(pubs), []string{f.p3.Title})
	})
}

// Ported from Django: tests/many_to_many/tests.py::ManyToManyTests.test_clear
func TestManyToManyClear(t *testing.T) {
	djangotest.EachDB(t, m2mModels(), func(t *testing.T, db *orm.DB) {
		ctx := context.Background()
		f := m2mSetUp(t, db)

		p2Mgr := orm.Many[m2mArticle](db, f.p2, "m2marticle_set")
		a4Mgr := orm.Many[m2mPublication](db, f.a4, "publications")

		if err := p2Mgr.Clear(ctx); err != nil {
			t.Fatalf("p2.Clear: %v", err)
		}
		arts, _ := p2Mgr.All(ctx)
		djangotest.AssertEqual(t, len(arts), 0)
		pubs, _ := a4Mgr.All(ctx)
		djangotest.AssertEqual(t, len(pubs), 0)

		if err := p2Mgr.Add(ctx, f.a3, f.a4); err != nil {
			t.Fatalf("p2.Add: %v", err)
		}
		if err := a4Mgr.Clear(ctx); err != nil {
			t.Fatalf("a4.Clear: %v", err)
		}
		pubs, _ = a4Mgr.All(ctx)
		djangotest.AssertEqual(t, len(pubs), 0)
		arts, _ = p2Mgr.All(ctx)
		djangotest.AssertSequenceEqual(t, articleHeadlines(arts), []string{f.a3.Headline})
	})
}

// Ported from Django: tests/many_to_many/tests.py::ManyToManyTests.test_inherited_models_selects
func TestManyToManyHiddenReverseSelects(t *testing.T) {
	djangotest.EachDB(t, m2mModels(), func(t *testing.T, db *orm.DB) {
		ctx := context.Background()
		f := m2mSetUp(t, db)

		a := create(t, db, &m2mHiddenArticleA{})
		b := create(t, db, &m2mHiddenArticleB{})
		if err := orm.Many[m2mPublication](db, a, "publications").Add(ctx, f.p1, f.p2); err != nil {
			t.Fatalf("a.publications.Add: %v", err)
		}
		pubs, err := orm.Many[m2mPublication](db, a, "publications").All(ctx)
		if err != nil {
			t.Fatalf("a.publications.All: %v", err)
		}
		djangotest.AssertSequenceEqual(t, pubTitles(pubs), []string{f.p2.Title, f.p1.Title})

		bPubs, err := orm.Many[m2mPublication](db, b, "publications").All(ctx)
		if err != nil {
			t.Fatalf("b.publications.All: %v", err)
		}
		djangotest.AssertEqual(t, len(bPubs), 0)

		if err := orm.Many[m2mPublication](db, b, "publications").Add(ctx, f.p3); err != nil {
			t.Fatalf("b.publications.Add: %v", err)
		}
		bPubs, err = orm.Many[m2mPublication](db, b, "publications").All(ctx)
		if err != nil {
			t.Fatalf("b.publications.All after add: %v", err)
		}
		djangotest.AssertSequenceEqual(t, pubTitles(bPubs), []string{f.p3.Title})
	})
}

// Ported from Django: tests/many_to_many/tests.py::ManyToManyQueryTests.test_count_join_optimization
// Ported from Django: tests/many_to_many/tests.py::ManyToManyQueryTests.test_exists_join_optimization
func TestManyToManyCountAndExistsOptimization(t *testing.T) {
	djangotest.EachDB(t, m2mModels(), func(t *testing.T, db *orm.DB) {
		ctx := context.Background()
		art := create(t, db, &m2mArticle{Headline: "Django lets you build Web apps easily"})
		nullableArt := create(t, db, &m2mNullableTargetArticle{Headline: "The python is good"})
		create(t, db, &m2mNullablePublicationThrough{Article: fkTo[m2mNullableTargetArticle](nullableArt.ID)})

		qc := djangotest.CaptureQueries(db)
		n, err := orm.Many[m2mPublication](db, art, "publications").Count(ctx)
		qc.Stop()
		if err != nil {
			t.Fatalf("Count: %v", err)
		}
		djangotest.AssertEqual(t, n, int64(0))
		djangotest.AssertEqual(t, len(qc.Queries()), 1)
		if strings.Contains(qc.Queries()[0].SQL, "JOIN") {
			t.Errorf("Count SQL unexpectedly contains JOIN: %s", qc.Queries()[0].SQL)
		}

		// Nullable target FK row with NULL publication must not be counted.
		n, err = orm.Many[m2mPublication](db, nullableArt, "publications").Count(ctx)
		if err != nil {
			t.Fatalf("nullable Count: %v", err)
		}
		djangotest.AssertEqual(t, n, int64(0))

		qc = djangotest.CaptureQueries(db)
		ok, err := orm.Many[m2mPublication](db, art, "publications").Exists(ctx)
		qc.Stop()
		if err != nil {
			t.Fatalf("Exists: %v", err)
		}
		djangotest.AssertEqual(t, ok, false)
		djangotest.AssertEqual(t, len(qc.Queries()), 1)
		if strings.Contains(qc.Queries()[0].SQL, "JOIN") {
			t.Errorf("Exists SQL unexpectedly contains JOIN: %s", qc.Queries()[0].SQL)
		}

		ok, err = orm.Many[m2mPublication](db, nullableArt, "publications").Exists(ctx)
		if err != nil {
			t.Fatalf("nullable Exists: %v", err)
		}
		djangotest.AssertEqual(t, ok, false)

		// Verify SelectRelated rejects M2M fields.
		_, err = orm.Query[m2mArticle](db).SelectRelated("publications").All(ctx)
		if !errors.Is(err, orm.ErrFieldError) {
			t.Errorf("SelectRelated(publications) error = %v, want ErrFieldError", err)
		}
	})
}

// m2mPublicationsThrough returns the through model of Article.publications
// and its columns of the article and the publication.
func m2mPublicationsThrough(t *testing.T, db *orm.DB) (table, articleCol, publicationCol string) {
	t.Helper()
	m, _ := db.Registry().ModelOf(&m2mArticle{})
	f, ok := m.ManyToManyField("publications")
	if !ok {
		t.Fatal("no field publications")
	}
	through := f.Rel.Through
	article, _ := through.FieldByAttr("m2marticle")
	publication, _ := through.FieldByAttr("m2mpublication")
	return through.Table(), article.Column, publication.Column
}

// m2mThroughIDs returns the sorted ids of the through rows of
// Article.publications that point at the publication pub and, when
// articles holds ids, at one of those articles.
func m2mThroughIDs(t *testing.T, db *orm.DB, pub int64, articles ...int64) []int64 {
	t.Helper()
	table, articleCol, publicationCol := m2mPublicationsThrough(t, db)
	query := "SELECT id FROM " + table + " WHERE " + publicationCol + " = ?"
	args := []any{pub}
	if len(articles) > 0 {
		query += " AND " + articleCol + " IN (?" + strings.Repeat(", ?", len(articles)-1) + ")"
		for _, a := range articles {
			args = append(args, a)
		}
	}
	rows, err := db.QueryRows(context.Background(), query, args...)
	if err != nil {
		t.Fatal(err)
	}
	defer rows.Close()
	var ids []int64
	for rows.Next() {
		var id int64
		if err := rows.Scan(&id); err != nil {
			t.Fatal(err)
		}
		ids = append(ids, id)
	}
	if err := rows.Err(); err != nil {
		t.Fatal(err)
	}
	slices.Sort(ids)
	return ids
}

// pointersTo returns pointers to the elements of rows.
func pointersTo[T any](rows []T) []*T {
	out := make([]*T, len(rows))
	for i := range rows {
		out[i] = &rows[i]
	}
	return out
}

// mustM2M fails the test on err, the error of a related manager call.
func mustM2M(t *testing.T, err error) {
	t.Helper()
	if err != nil {
		t.Fatal(err)
	}
}

// countOf returns the number of rows of the related manager mgr and fails
// the test on an error.
func countOf[T any](t *testing.T, mgr *orm.ManyManager[T]) int64 {
	t.Helper()
	n, err := mgr.Count(context.Background())
	if err != nil {
		t.Fatalf("Count: %v", err)
	}
	return n
}

// Ported from Django: tests/many_to_many/tests.py::ManyToManyTests.test_add_existing_different_type
func TestManyToManyAddExistingDifferentType(t *testing.T) {
	djangotest.EachDB(t, m2mModels(), func(t *testing.T, db *orm.DB) {
		ctx := context.Background()
		f := m2mSetUp(t, db)
		pubs := orm.Many[m2mPublication](db, f.a1, "publications")
		// One query, and no second row for the existing pair.
		djangotest.AssertNumQueries(t, db, 1, func() {
			mustM2M(t, pubs.AddPKs(ctx, strconv.FormatInt(f.p1.ID, 10)))
		})
		got, err := pubs.Get(ctx)
		if err != nil {
			t.Fatal(err)
		}
		djangotest.AssertEqual(t, got.ID, f.p1.ID)
	})
}

// Ported from Django: tests/many_to_many/tests.py::ManyToManyTests.test_slow_add_ignore_conflicts
//
// Go: Django mocks the manager to take the slow path and to report a row as
// missing that exists. The port takes the slow path with an m2m_changed
// receiver, which inserts the row in pre_add, after the read of the missing
// rows, as a concurrent writer would.
func TestManyToManySlowAddIgnoreConflicts(t *testing.T) {
	djangotest.EachDB(t, m2mModels(), func(t *testing.T, db *orm.DB) {
		ctx := context.Background()
		f := m2mSetUp(t, db)
		table, articleCol, publicationCol := m2mPublicationsThrough(t, db)
		calls := 0
		cancel := orm.OnM2MChanged[m2mArticle]("publications", func(ctx context.Context, ev orm.M2MChangedEvent) error {
			if ev.Action != orm.M2MPreAdd {
				return nil
			}
			calls++
			_, err := db.Exec(ctx, "INSERT INTO "+table+" ("+articleCol+", "+publicationCol+") VALUES (?, ?)", f.a1.ID, f.p2.ID)
			return err
		})
		t.Cleanup(cancel)
		mustM2M(t, orm.Many[m2mPublication](db, f.a1, "publications").Add(ctx, f.p2))
		djangotest.AssertEqual(t, calls, 1)
		djangotest.AssertEqual(t, len(m2mThroughIDs(t, db, f.p2.ID, f.a1.ID)), 1)
	})
}

// Ported from Django: tests/many_to_many/tests.py::ManyToManyTests.test_set_existing_different_type
func TestManyToManySetExistingDifferentType(t *testing.T) {
	djangotest.EachDB(t, m2mModels(), func(t *testing.T, db *orm.DB) {
		ctx := context.Background()
		f := m2mSetUp(t, db)
		// The existing rows stay for values of a different type.
		ids := m2mThroughIDs(t, db, f.p2.ID, f.a4.ID, f.a3.ID)
		mustM2M(t, orm.Many[m2mArticle](db, f.p2, "m2marticle_set").SetPKs(ctx, []any{
			strconv.FormatInt(f.a4.ID, 10), strconv.FormatInt(f.a3.ID, 10),
		}))
		djangotest.AssertEqual(t, m2mThroughIDs(t, db, f.p2.ID), ids)
	})
}

// No Go counterpart: tests/many_to_many/tests.py::ManyToManyTests.test_assign_forward
// and tests/many_to_many/tests.py::ManyToManyTests.test_assign_reverse: an
// orm.M2M field holds no rows, so there is no assignment to refuse, and a
// reverse relation is no struct field.

// Ported from Django: tests/many_to_many/tests.py::ManyToManyTests.test_assign
func TestManyToManyAssign(t *testing.T) {
	djangotest.EachDB(t, m2mModels(), func(t *testing.T, db *orm.DB) {
		ctx := context.Background()
		f := m2mSetUp(t, db)
		p2Articles := orm.Many[m2mArticle](db, f.p2, "m2marticle_set")
		a4Pubs := orm.Many[m2mPublication](db, f.a4, "publications")
		// Relation sets can be assigned with Set.
		mustM2M(t, p2Articles.Set(ctx, []*m2mArticle{f.a4, f.a3}))
		djangotest.AssertSequenceEqual(t, articleHeadlines(allOf(t, p2Articles)), []string{f.a3.Headline, f.a4.Headline})
		djangotest.AssertSequenceEqual(t, pubTitles(allOf(t, a4Pubs)), []string{f.p2.Title})
		mustM2M(t, a4Pubs.SetPKs(ctx, []any{f.p3.ID}))
		djangotest.AssertSequenceEqual(t, articleHeadlines(allOf(t, p2Articles)), []string{f.a3.Headline})
		djangotest.AssertSequenceEqual(t, pubTitles(allOf(t, a4Pubs)), []string{f.p3.Title})

		// An alternative to Clear is to set an empty set.
		mustM2M(t, p2Articles.Set(ctx, nil))
		djangotest.AssertSequenceEqual(t, articleHeadlines(allOf(t, p2Articles)), []string{})
		mustM2M(t, a4Pubs.Set(ctx, nil))
		djangotest.AssertSequenceEqual(t, pubTitles(allOf(t, a4Pubs)), []string{})
	})
}

// Ported from Django: tests/many_to_many/tests.py::ManyToManyTests.test_assign_ids
func TestManyToManyAssignIDs(t *testing.T) {
	djangotest.EachDB(t, m2mModels(), func(t *testing.T, db *orm.DB) {
		ctx := context.Background()
		f := m2mSetUp(t, db)
		p2Articles := orm.Many[m2mArticle](db, f.p2, "m2marticle_set")
		a4Pubs := orm.Many[m2mPublication](db, f.a4, "publications")
		// Relation sets can also be set with primary key values.
		mustM2M(t, p2Articles.SetPKs(ctx, []any{f.a4.ID, f.a3.ID}))
		djangotest.AssertSequenceEqual(t, articleHeadlines(allOf(t, p2Articles)), []string{f.a3.Headline, f.a4.Headline})
		djangotest.AssertSequenceEqual(t, pubTitles(allOf(t, a4Pubs)), []string{f.p2.Title})
		mustM2M(t, a4Pubs.SetPKs(ctx, []any{f.p3.ID}))
		djangotest.AssertSequenceEqual(t, articleHeadlines(allOf(t, p2Articles)), []string{f.a3.Headline})
		djangotest.AssertSequenceEqual(t, pubTitles(allOf(t, a4Pubs)), []string{f.p3.Title})
	})
}

// Ported from Django: tests/many_to_many/tests.py::ManyToManyTests.test_forward_assign_with_queryset
//
// Go: Set takes rows, so the caller reads the queryset before Set clears
// the relation (#19816).
func TestManyToManyForwardAssignWithQuerySet(t *testing.T) {
	djangotest.EachDB(t, m2mModels(), func(t *testing.T, db *orm.DB) {
		ctx := context.Background()
		f := m2mSetUp(t, db)
		pubs := orm.Many[m2mPublication](db, f.a1, "publications")
		mustM2M(t, pubs.Set(ctx, []*m2mPublication{f.p1, f.p2}))

		qs := pubs.Filter("title", "The Python Journal")
		mustM2M(t, pubs.Set(ctx, pointersTo(mustAll(t, qs))))

		djangotest.AssertEqual(t, countOf(t, pubs), int64(1))
		djangotest.AssertEqual(t, mustCount(t, qs), int64(1))
	})
}

// Ported from Django: tests/many_to_many/tests.py::ManyToManyTests.test_reverse_assign_with_queryset
//
// Go: Set takes rows, so the caller reads the queryset before Set clears
// the relation (#19816).
func TestManyToManyReverseAssignWithQuerySet(t *testing.T) {
	djangotest.EachDB(t, m2mModels(), func(t *testing.T, db *orm.DB) {
		ctx := context.Background()
		f := m2mSetUp(t, db)
		articles := orm.Many[m2mArticle](db, f.p1, "m2marticle_set")
		mustM2M(t, articles.Set(ctx, []*m2mArticle{f.a1, f.a2}))

		qs := articles.Filter("headline", "Django lets you build web apps easily")
		mustM2M(t, articles.Set(ctx, pointersTo(mustAll(t, qs))))

		djangotest.AssertEqual(t, countOf(t, articles), int64(1))
		djangotest.AssertEqual(t, mustCount(t, qs), int64(1))
	})
}

// prefetchedA4 reads the article a4 of f with its publications prefetched
// and returns the related manager of those publications.
func prefetchedA4(t *testing.T, db *orm.DB, f m2mFixture) *orm.ManyManager[m2mPublication] {
	t.Helper()
	a4, err := orm.Query[m2mArticle](db).PrefetchRelated("publications").Get(context.Background(), "id", f.a4.ID)
	if err != nil {
		t.Fatal(err)
	}
	return orm.Many[m2mPublication](db, &a4, "publications")
}

// Ported from Django: tests/many_to_many/tests.py::ManyToManyTests.test_clear_after_prefetch
func TestManyToManyClearAfterPrefetch(t *testing.T) {
	djangotest.EachDB(t, m2mModels(), func(t *testing.T, db *orm.DB) {
		f := m2mSetUp(t, db)
		pubs := prefetchedA4(t, db, f)
		djangotest.AssertSequenceEqual(t, pubTitles(allOf(t, pubs)), []string{f.p2.Title})
		mustM2M(t, pubs.Clear(context.Background()))
		djangotest.AssertSequenceEqual(t, pubTitles(allOf(t, pubs)), []string{})
	})
}

// Ported from Django: tests/many_to_many/tests.py::ManyToManyTests.test_remove_after_prefetch
func TestManyToManyRemoveAfterPrefetch(t *testing.T) {
	djangotest.EachDB(t, m2mModels(), func(t *testing.T, db *orm.DB) {
		f := m2mSetUp(t, db)
		pubs := prefetchedA4(t, db, f)
		djangotest.AssertSequenceEqual(t, pubTitles(allOf(t, pubs)), []string{f.p2.Title})
		mustM2M(t, pubs.Remove(context.Background(), f.p2))
		djangotest.AssertSequenceEqual(t, pubTitles(allOf(t, pubs)), []string{})
	})
}

// Ported from Django: tests/many_to_many/tests.py::ManyToManyTests.test_add_after_prefetch
func TestManyToManyAddAfterPrefetch(t *testing.T) {
	djangotest.EachDB(t, m2mModels(), func(t *testing.T, db *orm.DB) {
		f := m2mSetUp(t, db)
		pubs := prefetchedA4(t, db, f)
		djangotest.AssertEqual(t, countOf(t, pubs), int64(1))
		mustM2M(t, pubs.Add(context.Background(), f.p1))
		djangotest.AssertEqual(t, countOf(t, pubs), int64(2))
	})
}

// Ported from Django: tests/many_to_many/tests.py::ManyToManyTests.test_create_after_prefetch
func TestManyToManyCreateAfterPrefetch(t *testing.T) {
	djangotest.EachDB(t, m2mModels(), func(t *testing.T, db *orm.DB) {
		f := m2mSetUp(t, db)
		pubs := prefetchedA4(t, db, f)
		djangotest.AssertSequenceEqual(t, pubTitles(allOf(t, pubs)), []string{f.p2.Title})
		p5 := &m2mPublication{Title: "Django beats"}
		mustM2M(t, pubs.Create(context.Background(), p5))
		got := pubTitles(allOf(t, pubs))
		slices.Sort(got)
		djangotest.AssertEqual(t, got, []string{p5.Title, f.p2.Title})
	})
}

// Ported from Django: tests/many_to_many/tests.py::ManyToManyTests.test_set_after_prefetch
func TestManyToManySetAfterPrefetch(t *testing.T) {
	djangotest.EachDB(t, m2mModels(), func(t *testing.T, db *orm.DB) {
		ctx := context.Background()
		f := m2mSetUp(t, db)
		pubs := prefetchedA4(t, db, f)
		djangotest.AssertEqual(t, countOf(t, pubs), int64(1))
		mustM2M(t, pubs.Set(ctx, []*m2mPublication{f.p2, f.p1}))
		djangotest.AssertEqual(t, countOf(t, pubs), int64(2))
		mustM2M(t, pubs.Set(ctx, []*m2mPublication{f.p1}))
		djangotest.AssertEqual(t, countOf(t, pubs), int64(1))
	})
}

// Ported from Django: tests/many_to_many/tests.py::ManyToManyTests.test_add_then_remove_after_prefetch
func TestManyToManyAddThenRemoveAfterPrefetch(t *testing.T) {
	djangotest.EachDB(t, m2mModels(), func(t *testing.T, db *orm.DB) {
		ctx := context.Background()
		f := m2mSetUp(t, db)
		pubs := prefetchedA4(t, db, f)
		djangotest.AssertEqual(t, countOf(t, pubs), int64(1))
		mustM2M(t, pubs.Add(ctx, f.p1))
		djangotest.AssertEqual(t, countOf(t, pubs), int64(2))
		mustM2M(t, pubs.Remove(ctx, f.p1))
		djangotest.AssertSequenceEqual(t, pubTitles(allOf(t, pubs)), []string{f.p2.Title})
	})
}

// Ported from Django: tests/many_to_many/tests.py::ManyToManyTests.test_custom_default_manager_exists_count
func TestManyToManyCustomDefaultManagerExistsCount(t *testing.T) {
	djangotest.EachDB(t, m2mModels(), func(t *testing.T, db *orm.DB) {
		ctx := context.Background()
		f := m2mSetUp(t, db)
		a5 := create(t, db, &m2mArticle{Headline: "deleted"})
		mustM2M(t, orm.Many[m2mPublication](db, a5, "publications").Add(ctx, f.p2))

		p2Articles := orm.Many[m2mArticle](db, f.p2, "m2marticle_set")
		qc := djangotest.CaptureQueries(db)
		n := countOf(t, p2Articles)
		all := mustCount(t, p2Articles.QuerySet())
		qc.Stop()
		djangotest.AssertEqual(t, n, all)
		djangotest.AssertEqual(t, qc.Len(), 2)
		djangotest.AssertEqual(t, strings.Contains(qc.Queries()[0].SQL, "JOIN"), true)

		p3Articles := orm.Many[m2mArticle](db, f.p3, "m2marticle_set")
		qc = djangotest.CaptureQueries(db)
		exists, err := p3Articles.Exists(ctx)
		if err != nil {
			t.Fatal(err)
		}
		allExists, err := p3Articles.QuerySet().Exists(ctx)
		if err != nil {
			t.Fatal(err)
		}
		qc.Stop()
		djangotest.AssertEqual(t, exists, allExists)
		djangotest.AssertEqual(t, qc.Len(), 2)
		djangotest.AssertEqual(t, strings.Contains(qc.Queries()[0].SQL, "JOIN"), true)
	})
}

// No Go counterpart: tests/many_to_many/tests.py::ManyToManyTests.test_get_prefetch_querysets_invalid_querysets_length
// (Django's get_prefetch_querysets internals),
// tests/many_to_many/tests.py::ManyToManyQueryTests.test_count_join_optimization_disabled
// and tests/many_to_many/tests.py::ManyToManyQueryTests.test_exists_join_optimization_disabled
// (both backends support foreign keys, and no feature flag turns them off).

// Ported from Django: tests/many_to_many/tests.py::ManyToManyQueryTests.test_prefetch_related_no_queries_optimization_disabled
func TestManyToManyPrefetchRelatedNoQueries(t *testing.T) {
	djangotest.EachDB(t, m2mModels(), func(t *testing.T, db *orm.DB) {
		ctx := context.Background()
		create(t, db, &m2mArticle{Headline: "Django lets you build Web apps easily"})
		article, err := orm.Query[m2mArticle](db).PrefetchRelated("publications").Get(ctx)
		if err != nil {
			t.Fatal(err)
		}
		pubs := orm.Many[m2mPublication](db, &article, "publications")
		djangotest.AssertNumQueries(t, db, 0, func() { countOf(t, pubs) })
		djangotest.AssertNumQueries(t, db, 0, func() {
			if _, err := pubs.Exists(ctx); err != nil {
				t.Fatal(err)
			}
		})
	})
}
