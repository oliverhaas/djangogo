package orm_test

import (
	"context"
	"testing"

	"github.com/oliverhaas/djangogo/djangotest"
	"github.com/oliverhaas/djangogo/orm"
)

// Models ported from Django's tests/select_related_onetoone/models.py.

type sroUser struct {
	orm.RelCache
	ID       int64
	Username string `orm:"max_length=100"`
	Email    string `orm:"type=email"`
}

type sroUserProfile struct {
	ID    int64
	User  orm.O2O[sroUser] `orm:"on_delete=cascade;related_name=userprofile"`
	City  string           `orm:"max_length=100"`
	State string           `orm:"max_length=2"`
}

type sroUserStatResult struct {
	ID      int64
	Results string `orm:"max_length=50"`
}

type sroUserStat struct {
	orm.RelCache
	User    orm.O2O[sroUser] `orm:"pk;on_delete=cascade;related_name=userstat"`
	Posts   int64
	Results orm.FK[sroUserStatResult] `orm:"on_delete=cascade"`
}

type sroStatDetails struct {
	ID        int64
	BaseStats orm.O2O[sroUserStat] `orm:"on_delete=cascade;related_name=statdetails"`
	Comments  int64
}

// sroAdvancedUserStat mirrors Django's AdvancedUserStat, a multi-table
// child of UserStat.
type sroAdvancedUserStat struct {
	sroUserStat
	Karma int64
}

type sroImage struct {
	orm.RelCache
	ID   int64
	Name string `orm:"max_length=100"`
}

type sroProduct struct {
	ID    int64
	Name  string            `orm:"max_length=100"`
	Image orm.O2O[sroImage] `orm:"null;on_delete=set_null;related_name=product"`
}

// sroParent1 mirrors Django's Parent1.
type sroParent1 struct {
	orm.RelCache
	ID    int64
	Name1 string `orm:"max_length=50"`
}

// sroParent2 mirrors Django's Parent2.
type sroParent2 struct {
	orm.RelCache
	ID2   int64  `orm:"pk"`
	Name2 string `orm:"max_length=50"`
}

// sroChild1 mirrors Django's Child1, a multi-table child of Parent1 and
// Parent2. Go promotes neither RelCache of the two parents, so it has its own.
type sroChild1 struct {
	orm.RelCache
	sroParent1
	sroParent2
	Value int64
}

// sroChild4 mirrors Django's Child4, a multi-table child of Child1.
type sroChild4 struct {
	sroChild1
	Value4 int64
}

// sroChild2 mirrors Django's Child2, a multi-table child of Parent1.
type sroChild2 struct {
	sroParent1
	Parent2 orm.O2O[sroParent2] `orm:"on_delete=cascade;related_name=child2"`
	Value   int64
}

// sroChild3 mirrors Django's Child3, a multi-table child of Child2.
type sroChild3 struct {
	sroChild2
	Value3 int64
}

type sroLinkedList struct {
	orm.RelCache
	ID           int64
	Name         string                 `orm:"max_length=50"`
	PreviousItem orm.O2O[sroLinkedList] `orm:"null;blank;on_delete=cascade;related_name=next_item"`
}

// sroModels returns the model list for the select_related_onetoone test app.
func sroModels() []any {
	return []any{djangotest.App("select_related_onetoone",
		&sroUser{}, &sroUserProfile{}, &sroUserStatResult{}, &sroUserStat{},
		&sroStatDetails{}, &sroAdvancedUserStat{}, &sroImage{}, &sroProduct{},
		&sroParent1{}, &sroParent2{}, &sroChild1{}, &sroChild2{}, &sroChild3{}, &sroChild4{}, &sroLinkedList{},
	)}
}

// sroSetUp creates the shared fixtures from ReverseSelectRelatedTestCase.setUpTestData.
func sroSetUp(t *testing.T, db *orm.DB) {
	t.Helper()
	user := create(t, db, &sroUser{Username: "test", Email: "test@example.com"})
	create(t, db, &sroUserProfile{User: o2oTo[sroUser](user.ID), State: "KS", City: "Lawrence"})
	results := create(t, db, &sroUserStatResult{Results: "first results"})
	userstat := create(t, db, &sroUserStat{
		User:    o2oTo[sroUser](user.ID),
		Posts:   150,
		Results: fkTo[sroUserStatResult](results.ID),
	})
	create(t, db, &sroStatDetails{BaseStats: o2oTo[sroUserStat](userstat.User.PK()), Comments: 259})

	user2 := create(t, db, &sroUser{Username: "bob", Email: "bob@example.com"})
	results2 := create(t, db, &sroUserStatResult{Results: "moar results"})
	advstat := create(t, db, &sroAdvancedUserStat{sroUserStat: sroUserStat{
		User:    o2oTo[sroUser](user2.ID),
		Posts:   200,
		Results: fkTo[sroUserStatResult](results2.ID),
	}, Karma: 5})
	create(t, db, &sroStatDetails{BaseStats: o2oTo[sroUserStat](advstat.User.PK()), Comments: 250})
	create(t, db, &sroParent1{Name1: "Only Parent1"})
	create(t, db, &sroChild1{
		sroParent1: sroParent1{Name1: "Child1 Parent1"},
		sroParent2: sroParent2{Name2: "Child1 Parent2"},
		Value:      1,
	})
	p2 := create(t, db, &sroParent2{Name2: "Child2 Parent2"})
	create(t, db, &sroChild2{
		sroParent1: sroParent1{Name1: "Child2 Parent1"},
		Parent2:    o2oTo[sroParent2](p2.ID2),
		Value:      2,
	})
}

// sroRelatedOne returns the object of the reverse one-to-one relation name of
// owner and fails the test on an error.
func sroRelatedOne[T any](t *testing.T, db *orm.DB, owner any, name string) *T {
	t.Helper()
	obj, err := orm.RelatedOne[T](context.Background(), db, owner, name)
	if err != nil {
		t.Fatalf("RelatedOne %s: %v", name, err)
	}
	return obj
}

// Ported from Django: tests/select_related_onetoone/tests.py::ReverseSelectRelatedTestCase.test_basic
func TestSelectRelatedO2OBasic(t *testing.T) {
	djangotest.EachDB(t, sroModels(), func(t *testing.T, db *orm.DB) {
		ctx := context.Background()
		sroSetUp(t, db)
		djangotest.AssertNumQueries(t, db, 1, func() {
			u, err := orm.Query[sroUser](db).SelectRelated("userprofile").Get(ctx, "username", "test")
			if err != nil {
				t.Fatalf("Get: %v", err)
			}
			prof, err := orm.RelatedOne[sroUserProfile](ctx, db, &u, "userprofile")
			if err != nil {
				t.Fatalf("RelatedOne userprofile: %v", err)
			}
			djangotest.AssertEqual(t, prof.State, "KS")
		})
	})
}

// Ported from Django: tests/select_related_onetoone/tests.py::ReverseSelectRelatedTestCase.test_follow_next_level
func TestSelectRelatedO2OFollowNextLevel(t *testing.T) {
	djangotest.EachDB(t, sroModels(), func(t *testing.T, db *orm.DB) {
		ctx := context.Background()
		sroSetUp(t, db)
		djangotest.AssertNumQueries(t, db, 1, func() {
			u, err := orm.Query[sroUser](db).SelectRelated("userstat__results").Get(ctx, "username", "test")
			if err != nil {
				t.Fatalf("Get: %v", err)
			}
			stat, err := orm.RelatedOne[sroUserStat](ctx, db, &u, "userstat")
			if err != nil {
				t.Fatalf("RelatedOne userstat: %v", err)
			}
			djangotest.AssertEqual(t, stat.Posts, int64(150))
			res, err := stat.Results.Fetch(ctx, db)
			if err != nil {
				t.Fatalf("Results.Fetch: %v", err)
			}
			djangotest.AssertEqual(t, res.Results, "first results")
		})
	})
}

// Ported from Django: tests/select_related_onetoone/tests.py::ReverseSelectRelatedTestCase.test_follow_two
func TestSelectRelatedO2OFollowTwo(t *testing.T) {
	djangotest.EachDB(t, sroModels(), func(t *testing.T, db *orm.DB) {
		ctx := context.Background()
		sroSetUp(t, db)
		djangotest.AssertNumQueries(t, db, 1, func() {
			u, err := orm.Query[sroUser](db).SelectRelated("userprofile", "userstat").Get(ctx, "username", "test")
			if err != nil {
				t.Fatalf("Get: %v", err)
			}
			prof, err := orm.RelatedOne[sroUserProfile](ctx, db, &u, "userprofile")
			if err != nil {
				t.Fatalf("userprofile: %v", err)
			}
			stat, err := orm.RelatedOne[sroUserStat](ctx, db, &u, "userstat")
			if err != nil {
				t.Fatalf("userstat: %v", err)
			}
			djangotest.AssertEqual(t, prof.State, "KS")
			djangotest.AssertEqual(t, stat.Posts, int64(150))
		})
	})
}

// Ported from Django: tests/select_related_onetoone/tests.py::ReverseSelectRelatedTestCase.test_follow_two_next_level
func TestSelectRelatedO2OFollowTwoNextLevel(t *testing.T) {
	djangotest.EachDB(t, sroModels(), func(t *testing.T, db *orm.DB) {
		ctx := context.Background()
		sroSetUp(t, db)
		djangotest.AssertNumQueries(t, db, 1, func() {
			u, err := orm.Query[sroUser](db).SelectRelated("userstat__results", "userstat__statdetails").Get(ctx, "username", "test")
			if err != nil {
				t.Fatalf("Get: %v", err)
			}
			stat, err := orm.RelatedOne[sroUserStat](ctx, db, &u, "userstat")
			if err != nil {
				t.Fatalf("userstat: %v", err)
			}
			res, err := stat.Results.Fetch(ctx, db)
			if err != nil {
				t.Fatalf("results: %v", err)
			}
			details, err := orm.RelatedOne[sroStatDetails](ctx, db, stat, "statdetails")
			if err != nil {
				t.Fatalf("statdetails: %v", err)
			}
			djangotest.AssertEqual(t, res.Results, "first results")
			djangotest.AssertEqual(t, details.Comments, int64(259))
		})
	})
}

// Ported from Django: tests/select_related_onetoone/tests.py::ReverseSelectRelatedTestCase.test_forward_and_back
func TestSelectRelatedO2OForwardAndBack(t *testing.T) {
	djangotest.EachDB(t, sroModels(), func(t *testing.T, db *orm.DB) {
		ctx := context.Background()
		sroSetUp(t, db)
		djangotest.AssertNumQueries(t, db, 1, func() {
			stat, err := orm.Query[sroUserStat](db).SelectRelated("user__userprofile").Get(ctx, "user__username", "test")
			if err != nil {
				t.Fatalf("Get: %v", err)
			}
			u, err := stat.User.Fetch(ctx, db)
			if err != nil {
				t.Fatalf("stat.User.Fetch: %v", err)
			}
			prof, err := orm.RelatedOne[sroUserProfile](ctx, db, u, "userprofile")
			if err != nil {
				t.Fatalf("u.userprofile: %v", err)
			}
			backStat, err := orm.RelatedOne[sroUserStat](ctx, db, u, "userstat")
			if err != nil {
				t.Fatalf("u.userstat: %v", err)
			}
			djangotest.AssertEqual(t, prof.State, "KS")
			djangotest.AssertEqual(t, backStat.Posts, int64(150))
		})
	})
}

// Ported from Django: tests/select_related_onetoone/tests.py::ReverseSelectRelatedTestCase.test_back_and_forward
func TestSelectRelatedO2OBackAndForward(t *testing.T) {
	djangotest.EachDB(t, sroModels(), func(t *testing.T, db *orm.DB) {
		ctx := context.Background()
		sroSetUp(t, db)
		djangotest.AssertNumQueries(t, db, 1, func() {
			u, err := orm.Query[sroUser](db).SelectRelated("userstat").Get(ctx, "username", "test")
			if err != nil {
				t.Fatalf("Get: %v", err)
			}
			stat, err := orm.RelatedOne[sroUserStat](ctx, db, &u, "userstat")
			if err != nil {
				t.Fatalf("u.userstat: %v", err)
			}
			backUser, err := stat.User.Fetch(ctx, db)
			if err != nil {
				t.Fatalf("stat.User.Fetch: %v", err)
			}
			djangotest.AssertEqual(t, backUser.Username, "test")
		})
	})
}

// Ported from Django: tests/select_related_onetoone/tests.py::ReverseSelectRelatedTestCase.test_not_followed_by_default
func TestSelectRelatedO2ONotFollowedByDefault(t *testing.T) {
	djangotest.EachDB(t, sroModels(), func(t *testing.T, db *orm.DB) {
		ctx := context.Background()
		sroSetUp(t, db)
		djangotest.AssertNumQueries(t, db, 2, func() {
			u, err := orm.Query[sroUser](db).SelectRelated().Get(ctx, "username", "test")
			if err != nil {
				t.Fatalf("Get: %v", err)
			}
			stat, err := orm.RelatedOne[sroUserStat](ctx, db, &u, "userstat")
			if err != nil {
				t.Fatalf("userstat: %v", err)
			}
			djangotest.AssertEqual(t, stat.Posts, int64(150))
		})
	})
}

// Ported from Django: tests/select_related_onetoone/tests.py::ReverseSelectRelatedTestCase.test_follow_from_child_class
func TestSelectRelatedO2OFollowFromChildClass(t *testing.T) {
	djangotest.EachDB(t, sroModels(), func(t *testing.T, db *orm.DB) {
		ctx := context.Background()
		sroSetUp(t, db)
		djangotest.AssertNumQueries(t, db, 1, func() {
			stat := mustGet(t, orm.Query[sroAdvancedUserStat](db).SelectRelated("user", "statdetails"), "posts", 200)
			djangotest.AssertEqual(t, sroRelatedOne[sroStatDetails](t, db, &stat, "statdetails").Comments, int64(250))
			user, err := stat.User.Fetch(ctx, db)
			if err != nil {
				t.Fatalf("User.Fetch: %v", err)
			}
			djangotest.AssertEqual(t, user.Username, "bob")
		})
	})
}

// Ported from Django: tests/select_related_onetoone/tests.py::ReverseSelectRelatedTestCase.test_follow_inheritance
func TestSelectRelatedO2OFollowInheritance(t *testing.T) {
	djangotest.EachDB(t, sroModels(), func(t *testing.T, db *orm.DB) {
		ctx := context.Background()
		sroSetUp(t, db)
		var stat sroUserStat
		// The reverse name of the parent link is the one of the Go type.
		djangotest.AssertNumQueries(t, db, 1, func() {
			stat = mustGet(t, orm.Query[sroUserStat](db).SelectRelated("user", "sroadvanceduserstat"), "posts", 200)
			adv := sroRelatedOne[sroAdvancedUserStat](t, db, &stat, "sroadvanceduserstat")
			djangotest.AssertEqual(t, adv.Posts, int64(200))
			user, err := stat.User.Fetch(ctx, db)
			if err != nil {
				t.Fatalf("User.Fetch: %v", err)
			}
			djangotest.AssertEqual(t, user.Username, "bob")
		})
		djangotest.AssertNumQueries(t, db, 0, func() {
			adv := sroRelatedOne[sroAdvancedUserStat](t, db, &stat, "sroadvanceduserstat")
			user, err := adv.User.Fetch(ctx, db)
			if err != nil {
				t.Fatalf("User.Fetch: %v", err)
			}
			djangotest.AssertEqual(t, user.Username, "bob")
		})
	})
}

// Ported from Django: tests/select_related_onetoone/tests.py::ReverseSelectRelatedTestCase.test_nullable_relation
func TestSelectRelatedO2ONullableRelation(t *testing.T) {
	djangotest.EachDB(t, sroModels(), func(t *testing.T, db *orm.DB) {
		ctx := context.Background()
		im := create(t, db, &sroImage{Name: "imag1"})
		create(t, db, &sroProduct{Name: "Django Plushie", Image: o2oTo[sroImage](im.ID)})
		create(t, db, &sroProduct{Name: "Talking Django Plushie"})

		djangotest.AssertNumQueries(t, db, 1, func() {
			rows := mustAll(t, orm.Query[sroProduct](db).SelectRelated("image").OrderBy("name"))
			djangotest.AssertEqual(t, len(rows), 2)
			djangotest.AssertEqual(t, rows[0].Name, "Django Plushie")
			djangotest.AssertEqual(t, rows[1].Name, "Talking Django Plushie")

			img0, err := rows[0].Image.Fetch(ctx, db)
			if err != nil {
				t.Fatalf("rows[0].Image.Fetch: %v", err)
			}
			djangotest.AssertEqual(t, img0.Name, "imag1")

			img1, loaded := rows[1].Image.Object()
			djangotest.AssertEqual(t, loaded, false)
			djangotest.AssertEqual(t, img1, nil)
			djangotest.AssertEqual(t, rows[1].Image.PK(), int64(0))
		})
	})
}

// Ported from Django: tests/select_related_onetoone/tests.py::ReverseSelectRelatedTestCase.test_missing_reverse
func TestSelectRelatedO2OMissingReverse(t *testing.T) {
	djangotest.EachDB(t, sroModels(), func(t *testing.T, db *orm.DB) {
		ctx := context.Background()
		sroSetUp(t, db)
		djangotest.AssertNumQueries(t, db, 1, func() {
			u, err := orm.Query[sroUser](db).SelectRelated("userprofile").Get(ctx, "username", "bob")
			if err != nil {
				t.Fatalf("Get bob: %v", err)
			}
			_, err = orm.RelatedOne[sroUserProfile](ctx, db, &u, "userprofile")
			djangotest.AssertErrorIs(t, err, orm.ErrDoesNotExist)
		})
	})
}

// Ported from Django: tests/select_related_onetoone/tests.py::ReverseSelectRelatedTestCase.test_nullable_missing_reverse
func TestSelectRelatedO2ONullableMissingReverse(t *testing.T) {
	djangotest.EachDB(t, sroModels(), func(t *testing.T, db *orm.DB) {
		ctx := context.Background()
		create(t, db, &sroImage{Name: "imag1"})
		djangotest.AssertNumQueries(t, db, 1, func() {
			img, err := orm.Query[sroImage](db).SelectRelated("product").Get(ctx)
			if err != nil {
				t.Fatalf("Get image: %v", err)
			}
			_, err = orm.RelatedOne[sroProduct](ctx, db, &img, "product")
			djangotest.AssertErrorIs(t, err, orm.ErrDoesNotExist)
		})
	})
}

// Ported from Django: tests/select_related_onetoone/tests.py::ReverseSelectRelatedTestCase.test_parent_only
func TestSelectRelatedO2OParentOnly(t *testing.T) {
	djangotest.EachDB(t, sroModels(), func(t *testing.T, db *orm.DB) {
		ctx := context.Background()
		sroSetUp(t, db)
		// The reverse name of the parent link is the one of the Go type,
		// srochild1 for Django's child1.
		var p sroParent1
		djangotest.AssertNumQueries(t, db, 1, func() {
			p = mustGet(t, orm.Query[sroParent1](db).SelectRelated("srochild1"), "name1", "Only Parent1")
		})
		djangotest.AssertNumQueries(t, db, 0, func() {
			_, err := orm.RelatedOne[sroChild1](ctx, db, &p, "srochild1")
			djangotest.AssertErrorIs(t, err, orm.ErrDoesNotExist)
		})
	})
}

// Ported from Django: tests/select_related_onetoone/tests.py::ReverseSelectRelatedTestCase.test_multiple_subclass
func TestSelectRelatedO2OMultipleSubclass(t *testing.T) {
	djangotest.EachDB(t, sroModels(), func(t *testing.T, db *orm.DB) {
		sroSetUp(t, db)
		djangotest.AssertNumQueries(t, db, 1, func() {
			p := mustGet(t, orm.Query[sroParent1](db).SelectRelated("srochild1"), "name1", "Child1 Parent1")
			djangotest.AssertEqual(t, sroRelatedOne[sroChild1](t, db, &p, "srochild1").Name2, "Child1 Parent2")
		})
	})
}

// Ported from Django: tests/select_related_onetoone/tests.py::ReverseSelectRelatedTestCase.test_onetoone_with_subclass
func TestSelectRelatedO2OOneToOneWithSubclass(t *testing.T) {
	djangotest.EachDB(t, sroModels(), func(t *testing.T, db *orm.DB) {
		sroSetUp(t, db)
		djangotest.AssertNumQueries(t, db, 1, func() {
			p := mustGet(t, orm.Query[sroParent2](db).SelectRelated("child2"), "name2", "Child2 Parent2")
			djangotest.AssertEqual(t, sroRelatedOne[sroChild2](t, db, &p, "child2").Name1, "Child2 Parent1")
		})
	})
}

// Ported from Django: tests/select_related_onetoone/tests.py::ReverseSelectRelatedTestCase.test_onetoone_with_two_subclasses
func TestSelectRelatedO2OOneToOneWithTwoSubclasses(t *testing.T) {
	djangotest.EachDB(t, sroModels(), func(t *testing.T, db *orm.DB) {
		ctx := context.Background()
		sroSetUp(t, db)
		// The reverse name of the parent link is the one of the Go type.
		qs := orm.Query[sroParent2](db).SelectRelated("child2", "child2__srochild3")
		djangotest.AssertNumQueries(t, db, 1, func() {
			p := mustGet(t, qs, "name2", "Child2 Parent2")
			child2 := sroRelatedOne[sroChild2](t, db, &p, "child2")
			djangotest.AssertEqual(t, child2.Name1, "Child2 Parent1")
			_, err := orm.RelatedOne[sroChild3](ctx, db, child2, "srochild3")
			djangotest.AssertErrorIs(t, err, orm.ErrDoesNotExist)
		})
		p3 := create(t, db, &sroParent2{Name2: "Child3 Parent2"})
		create(t, db, &sroChild3{sroChild2: sroChild2{
			sroParent1: sroParent1{Name1: "Child3 Parent1"},
			Parent2:    o2oTo[sroParent2](p3.ID2),
			Value:      2,
		}, Value3: 3})
		djangotest.AssertNumQueries(t, db, 1, func() {
			p := mustGet(t, qs, "name2", "Child3 Parent2")
			child2 := sroRelatedOne[sroChild2](t, db, &p, "child2")
			djangotest.AssertEqual(t, child2.Name1, "Child3 Parent1")
			child3 := sroRelatedOne[sroChild3](t, db, child2, "srochild3")
			djangotest.AssertEqual(t, child3.Value3, int64(3))
			djangotest.AssertEqual(t, child3.Value, child2.Value)
			djangotest.AssertEqual(t, child2.Name1, child3.Name1)
		})
	})
}

// Ported from Django: tests/select_related_onetoone/tests.py::ReverseSelectRelatedTestCase.test_multiinheritance_two_subclasses
func TestSelectRelatedO2OMultiinheritanceTwoSubclasses(t *testing.T) {
	djangotest.EachDB(t, sroModels(), func(t *testing.T, db *orm.DB) {
		ctx := context.Background()
		sroSetUp(t, db)
		djangotest.AssertNumQueries(t, db, 1, func() {
			p := mustGet(t, orm.Query[sroParent1](db).SelectRelated("srochild1", "srochild1__srochild4"),
				"name1", "Child1 Parent1")
			child1 := sroRelatedOne[sroChild1](t, db, &p, "srochild1")
			djangotest.AssertEqual(t, child1.Name2, "Child1 Parent2")
			djangotest.AssertEqual(t, child1.Name1, p.Name1)
			_, err := orm.RelatedOne[sroChild4](ctx, db, child1, "srochild4")
			djangotest.AssertErrorIs(t, err, orm.ErrDoesNotExist)
		})
		create(t, db, &sroChild4{sroChild1: sroChild1{
			sroParent1: sroParent1{Name1: "n1"},
			sroParent2: sroParent2{Name2: "n2"},
			Value:      1,
		}, Value4: 4})
		djangotest.AssertNumQueries(t, db, 1, func() {
			p := mustGet(t, orm.Query[sroParent2](db).SelectRelated("srochild1", "srochild1__srochild4"), "name2", "n2")
			djangotest.AssertEqual(t, p.Name2, "n2")
			child1 := sroRelatedOne[sroChild1](t, db, &p, "srochild1")
			djangotest.AssertEqual(t, child1.Name1, "n1")
			djangotest.AssertEqual(t, child1.Name2, p.Name2)
			djangotest.AssertEqual(t, child1.Value, int64(1))
			child4 := sroRelatedOne[sroChild4](t, db, child1, "srochild4")
			djangotest.AssertEqual(t, child4.Name1, child1.Name1)
			djangotest.AssertEqual(t, child4.Name2, child1.Name2)
			djangotest.AssertEqual(t, child4.Value, child1.Value)
			djangotest.AssertEqual(t, child4.Value4, int64(4))
		})
	})
}

// sroRefresh loads the fields keys of obj, which Django loads when a
// deferred field is read.
func sroRefresh[T any](t *testing.T, db *orm.DB, obj *T, keys ...string) {
	t.Helper()
	if err := orm.Query[T](db).RefreshFromDB(context.Background(), obj, keys...); err != nil {
		t.Fatalf("RefreshFromDB: %v", err)
	}
}

// Ported from Django: tests/select_related_onetoone/tests.py::ReverseSelectRelatedTestCase.test_inheritance_deferred
// Go: Django loads a deferred field when it is read, Go with RefreshFromDB.
func TestSelectRelatedO2OInheritanceDeferred(t *testing.T) {
	djangotest.EachDB(t, sroModels(), func(t *testing.T, db *orm.DB) {
		sroSetUp(t, db)
		c := create(t, db, &sroChild4{sroChild1: sroChild1{
			sroParent1: sroParent1{Name1: "n1"},
			sroParent2: sroParent2{Name2: "n2"},
			Value:      1,
		}, Value4: 4})
		qs := orm.Query[sroParent2](db).SelectRelated("srochild1").Only("id2", "srochild1__value")
		djangotest.AssertNumQueries(t, db, 1, func() {
			p := mustGet(t, qs, "name2", "n2")
			djangotest.AssertEqual(t, p.ID2, c.ID2)
			djangotest.AssertEqual(t, sroRelatedOne[sroChild1](t, db, &p, "srochild1").Value, int64(1))
		})
		p := mustGet(t, qs, "name2", "n2")
		djangotest.AssertNumQueries(t, db, 1, func() {
			sroRefresh(t, db, &p, "name2")
			djangotest.AssertEqual(t, p.Name2, "n2")
		})
		p = mustGet(t, qs, "name2", "n2")
		child1 := sroRelatedOne[sroChild1](t, db, &p, "srochild1")
		djangotest.AssertNumQueries(t, db, 1, func() {
			sroRefresh(t, db, child1, "name2")
			djangotest.AssertEqual(t, child1.Name2, "n2")
		})
	})
}

// Ported from Django: tests/select_related_onetoone/tests.py::ReverseSelectRelatedTestCase.test_inheritance_deferred2
// Go: Django loads a deferred field when it is read, Go with RefreshFromDB.
func TestSelectRelatedO2OInheritanceDeferred2(t *testing.T) {
	djangotest.EachDB(t, sroModels(), func(t *testing.T, db *orm.DB) {
		sroSetUp(t, db)
		c := create(t, db, &sroChild4{sroChild1: sroChild1{
			sroParent1: sroParent1{Name1: "n1"},
			sroParent2: sroParent2{Name2: "n2"},
			Value:      1,
		}, Value4: 4})
		qs := orm.Query[sroParent2](db).SelectRelated("srochild1", "srochild1__srochild4").
			Only("id2", "srochild1__value", "srochild1__srochild4__value4")
		djangotest.AssertNumQueries(t, db, 1, func() {
			p := mustGet(t, qs, "name2", "n2")
			djangotest.AssertEqual(t, p.ID2, c.ID2)
			child1 := sroRelatedOne[sroChild1](t, db, &p, "srochild1")
			djangotest.AssertEqual(t, child1.Value, int64(1))
			child4 := sroRelatedOne[sroChild4](t, db, child1, "srochild4")
			djangotest.AssertEqual(t, child4.Value4, int64(4))
			djangotest.AssertEqual(t, child4.ID2, c.ID2)
		})
		p := mustGet(t, qs, "name2", "n2")
		child1 := sroRelatedOne[sroChild1](t, db, &p, "srochild1")
		djangotest.AssertNumQueries(t, db, 1, func() {
			sroRefresh(t, db, child1, "name2")
			djangotest.AssertEqual(t, child1.Name2, "n2")
		})
		p = mustGet(t, qs, "name2", "n2")
		var child4 *sroChild4
		djangotest.AssertNumQueries(t, db, 0, func() {
			child1 = sroRelatedOne[sroChild1](t, db, &p, "srochild1")
			djangotest.AssertEqual(t, child1.Value, int64(1))
			child4 = sroRelatedOne[sroChild4](t, db, child1, "srochild4")
			djangotest.AssertEqual(t, child4.Value4, int64(4))
		})
		djangotest.AssertNumQueries(t, db, 2, func() {
			sroRefresh(t, db, child1, "name1")
			djangotest.AssertEqual(t, child1.Name1, "n1")
			sroRefresh(t, db, child4, "name1")
			djangotest.AssertEqual(t, child4.Name1, "n1")
		})
	})
}

// Ported from Django: tests/select_related_onetoone/tests.py::ReverseSelectRelatedTestCase.test_self_relation
func TestSelectRelatedO2OSelfRelation(t *testing.T) {
	djangotest.EachDB(t, sroModels(), func(t *testing.T, db *orm.DB) {
		ctx := context.Background()
		item1 := create(t, db, &sroLinkedList{Name: "item1"})
		create(t, db, &sroLinkedList{Name: "item2", PreviousItem: o2oTo[sroLinkedList](item1.ID)})

		djangotest.AssertNumQueries(t, db, 1, func() {
			item1DB, err := orm.Query[sroLinkedList](db).SelectRelated("next_item").Get(ctx, "name", "item1")
			if err != nil {
				t.Fatalf("Get item1: %v", err)
			}
			next, err := orm.RelatedOne[sroLinkedList](ctx, db, &item1DB, "next_item")
			if err != nil {
				t.Fatalf("RelatedOne next_item: %v", err)
			}
			djangotest.AssertEqual(t, next.Name, "item2")
		})
	})
}

// Ported from Django: tests/select_related_onetoone/tests.py::ReverseSelectRelatedValidationTests.test_reverse_related_validation
func TestSelectRelatedO2OValidation(t *testing.T) {
	djangotest.EachDB(t, sroModels(), func(t *testing.T, db *orm.DB) {
		selAssertSelectRelatedError[sroUser](t, db, "foobar", selInv("foobar", "userprofile, userstat"))
		selAssertSelectRelatedError[sroUser](t, db, "username", selNonRel("username", "userprofile, userstat"))
	})
}

// Ported from Django: tests/select_related_onetoone/tests.py::ReverseSelectRelatedValidationTests.test_reverse_related_validation_with_filtered_relation
func TestSelectRelatedO2OValidationWithFilteredRelation(t *testing.T) {
	djangotest.EachDB(t, sroModels(), func(t *testing.T, db *orm.DB) {
		_, err := orm.Query[sroUser](db).Annotate("relation", orm.FilteredRelation("userprofile")).
			SelectRelated("foobar").All(context.Background())
		assertFieldError(t, err, selInv("foobar", "userprofile, userstat, relation"))
	})
}
