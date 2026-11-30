package orm_test

import (
	"context"
	"fmt"
	"testing"

	"github.com/oliverhaas/djangogo/djangotest"
	"github.com/oliverhaas/djangogo/orm"
)

// nfSystemDetails is SystemDetails of Django's tests/null_fk/models.py.
type nfSystemDetails struct {
	ID      int64
	Details string
}

// nfSystemInfo is SystemInfo.
type nfSystemInfo struct {
	ID            int64
	SystemDetails orm.FK[nfSystemDetails] `orm:"on_delete=cascade"`
	SystemName    string                  `orm:"max_length=32"`
}

// nfForum is Forum.
type nfForum struct {
	ID         int64
	SystemInfo orm.FK[nfSystemInfo] `orm:"on_delete=cascade"`
	ForumName  string               `orm:"max_length=32"`
}

// nfPost is Post.
type nfPost struct {
	ID    int64
	Forum orm.FK[nfForum] `orm:"null;on_delete=set_null"`
	Title string          `orm:"max_length=32"`
}

// nfComment is Comment.
type nfComment struct {
	ID          int64
	Post        orm.FK[nfPost] `orm:"null;on_delete=set_null"`
	CommentText string         `orm:"max_length=250"`
}

// Meta orders the comments by their text.
func (nfComment) Meta() orm.Meta { return orm.Meta{Ordering: []string{"comment_text"}} }

// nfItem is Item.
type nfItem struct {
	ID    int64
	Title string `orm:"max_length=100"`
}

// nfPropertyValue is PropertyValue.
type nfPropertyValue struct {
	ID    int64
	Label string `orm:"max_length=100"`
}

// nfProperty is Property.
type nfProperty struct {
	ID    int64
	Item  orm.FK[nfItem]          `orm:"on_delete=cascade;related_name=props"`
	Key   string                  `orm:"max_length=100"`
	Value orm.FK[nfPropertyValue] `orm:"null;on_delete=set_null"`
}

// nfModels returns the models of the null_fk app.
func nfModels() []any {
	return []any{djangotest.App("null_fk",
		&nfSystemDetails{}, &nfSystemInfo{}, &nfForum{}, &nfPost{}, &nfComment{},
		&nfItem{}, &nfPropertyValue{}, &nfProperty{},
	)}
}

// nfCommentPost is the transform of test_null_fk: the id and the text of a
// comment and the title of its selected post, or "None".
func nfCommentPost(c nfComment) string {
	post := "None"
	if p, ok := c.Post.Object(); ok && p != nil {
		post = p.Title
	}
	return fmt.Sprintf("%d %s %s", c.ID, c.CommentText, post)
}

// Ported from Django: tests/null_fk/tests.py::NullFkTests.test_null_fk
//
// Go: select_related() without arguments, which Django 6.1 deprecates, has no
// counterpart; the port fetches the post of a comment.
func TestNullFkNullFk(t *testing.T) {
	djangotest.EachDB(t, nfModels(), func(t *testing.T, db *orm.DB) {
		ctx := context.Background()
		d := create(t, db, &nfSystemDetails{Details: "First details"})
		s := create(t, db, &nfSystemInfo{SystemDetails: fkTo[nfSystemDetails](d.ID), SystemName: "First forum"})
		f := create(t, db, &nfForum{SystemInfo: fkTo[nfSystemInfo](s.ID), ForumName: "First forum"})
		p := create(t, db, &nfPost{Forum: fkTo[nfForum](f.ID), Title: "First Post"})
		c1 := create(t, db, &nfComment{Post: fkTo[nfPost](p.ID), CommentText: "My first comment"})
		c2 := create(t, db, &nfComment{CommentText: "My second comment"})

		comments := orm.Query[nfComment](db)
		c, err := comments.Get(ctx, "id", c1.ID)
		if err != nil {
			t.Fatal(err)
		}
		post, err := c.Post.Fetch(ctx, db)
		if err != nil {
			t.Fatal(err)
		}
		if post.ID != p.ID {
			t.Errorf("post of c1 = %d, want %d", post.ID, p.ID)
		}
		c, err = comments.Get(ctx, "id", c2.ID)
		if err != nil {
			t.Fatal(err)
		}
		if c.Post.Key() != nil {
			t.Errorf("post of c2 = %v, want none", c.Post.Key())
		}

		want := []string{
			fmt.Sprintf("%d My first comment First Post", c1.ID),
			fmt.Sprintf("%d My second comment None", c2.ID),
		}
		djangotest.AssertQuerySetEqual(t, comments.SelectRelated("post__forum__system_info"), want, nfCommentPost)

		// Regression test for #7530, #7716.
		got, err := comments.SelectRelated("post").Filter("post__isnull", true).Limit(1).All(ctx)
		if err != nil {
			t.Fatal(err)
		}
		if len(got) != 1 {
			t.Fatalf("got %d comments, want 1", len(got))
		}
		if p, _ := got[0].Post.Object(); p != nil {
			t.Errorf("post = %v, want none", p)
		}

		djangotest.AssertQuerySetEqual(t,
			comments.SelectRelated("post__forum__system_info__system_details"), want, nfCommentPost)
	})
}

// Ported from Django: tests/null_fk/tests.py::NullFkTests.test_combine_isnull
func TestNullFkCombineIsnull(t *testing.T) {
	djangotest.EachDB(t, nfModels(), func(t *testing.T, db *orm.DB) {
		ctx := context.Background()
		item := create(t, db, &nfItem{Title: "Some Item"})
		pv := create(t, db, &nfPropertyValue{Label: "Some Value"})
		create(t, db, &nfProperty{Item: fkTo[nfItem](item.ID), Key: "a", Value: fkTo[nfPropertyValue](pv.ID)})
		create(t, db, &nfProperty{Item: fkTo[nfItem](item.ID), Key: "b"}) // value=NULL
		q1 := orm.Q("props__key", "a").And(orm.Q("props__value", pv.ID))
		q2 := orm.Q("props__key", "b").And(orm.Q("props__value__isnull", true))

		// Each of these individually should return the item.
		items := orm.Query[nfItem](db)
		for _, q := range []orm.Cond{q1, q2} {
			got, err := items.Get(ctx, q)
			if err != nil {
				t.Fatal(err)
			}
			if got.ID != item.ID {
				t.Errorf("Get(%v) = %d, want %d", q, got.ID, item.ID)
			}
		}

		// Logically, qs1 and qs2, and qs3 and qs4 should be the same.
		qs1 := items.Filter(q1).And(items.Filter(q2))
		qs2 := items.Filter(q2).And(items.Filter(q1))
		qs3 := items.Filter(q1).Or(items.Filter(q2))
		qs4 := items.Filter(q2).Or(items.Filter(q1))

		// Regression test for #15823.
		ids := func(qs *orm.QuerySet[nfItem]) []int64 {
			t.Helper()
			rows, err := qs.All(ctx)
			if err != nil {
				t.Fatal(err)
			}
			out := make([]int64, len(rows))
			for i, r := range rows {
				out[i] = r.ID
			}
			return out
		}
		djangotest.AssertSequenceEqual(t, ids(qs1), ids(qs2))
		djangotest.AssertSequenceEqual(t, ids(qs3), ids(qs4))
	})
}
