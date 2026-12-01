package orm_test

import (
	"testing"

	"github.com/oliverhaas/djangogo/djangotest"
	"github.com/oliverhaas/djangogo/orm"
)

// nfoAuthor is Django's null_fk_ordering.Author.
type nfoAuthor struct {
	ID   int64
	Name string `orm:"max_length=150"`
}

// nfoArticle is Django's null_fk_ordering.Article, ordered across its
// nullable author.
type nfoArticle struct {
	ID     int64
	Title  string            `orm:"max_length=150"`
	Author orm.FK[nfoAuthor] `orm:"null;on_delete=set_null"`
}

// Meta orders the articles by the name of their author.
func (nfoArticle) Meta() orm.Meta { return orm.Meta{Ordering: []string{"author__name"}} }

// nfoSystemInfo is Django's null_fk_ordering.SystemInfo.
type nfoSystemInfo struct {
	ID         int64
	SystemName string `orm:"max_length=32"`
}

// nfoForum is Django's null_fk_ordering.Forum.
type nfoForum struct {
	ID         int64
	SystemInfo orm.FK[nfoSystemInfo] `orm:"on_delete=cascade"`
	ForumName  string                `orm:"max_length=32"`
}

// nfoPost is Django's null_fk_ordering.Post.
type nfoPost struct {
	ID    int64
	Forum orm.FK[nfoForum] `orm:"null;on_delete=set_null"`
	Title string           `orm:"max_length=32"`
}

// nfoComment is Django's null_fk_ordering.Comment, ordered across a chain
// of foreign keys that starts with a nullable one.
type nfoComment struct {
	ID          int64
	Post        orm.FK[nfoPost] `orm:"null;on_delete=set_null"`
	CommentText string          `orm:"max_length=250"`
}

// Meta orders the comments by the system name of their forum, then by text.
func (nfoComment) Meta() orm.Meta {
	return orm.Meta{Ordering: []string{"post__forum__system_info__system_name", "comment_text"}}
}

// Ported from Django: tests/null_fk_ordering/tests.py::NullFkOrderingTests.test_ordering_across_null_fk
func TestNullFkOrderingAcrossNullFk(t *testing.T) {
	models := []any{djangotest.App("null_fk_ordering",
		&nfoAuthor{}, &nfoArticle{}, &nfoSystemInfo{}, &nfoForum{}, &nfoPost{}, &nfoComment{})}
	djangotest.EachDB(t, models, func(t *testing.T, db *orm.DB) {
		author1 := create(t, db, &nfoAuthor{Name: "Tom Jones"})
		author2 := create(t, db, &nfoAuthor{Name: "Bob Smith"})
		create(t, db, &nfoArticle{Title: "No author on this article"})
		create(t, db, &nfoArticle{Author: fkTo[nfoAuthor](author1.ID), Title: "This article written by Tom Jones"})
		create(t, db, &nfoArticle{Author: fkTo[nfoAuthor](author2.ID), Title: "This article written by Bob Smith"})

		// The databases sort NULL values to different ends, so the test
		// checks that every row is returned.
		djangotest.AssertEqual(t, len(mustAll(t, orm.Query[nfoArticle](db))), 3)

		s := create(t, db, &nfoSystemInfo{SystemName: "System Info"})
		f := create(t, db, &nfoForum{SystemInfo: fkTo[nfoSystemInfo](s.ID), ForumName: "First forum"})
		p := create(t, db, &nfoPost{Forum: fkTo[nfoForum](f.ID), Title: "First Post"})
		create(t, db, &nfoComment{Post: fkTo[nfoPost](p.ID), CommentText: "My first comment"})
		create(t, db, &nfoComment{CommentText: "My second comment"})
		s2 := create(t, db, &nfoSystemInfo{SystemName: "More System Info"})
		f2 := create(t, db, &nfoForum{SystemInfo: fkTo[nfoSystemInfo](s2.ID), ForumName: "Second forum"})
		p2 := create(t, db, &nfoPost{Forum: fkTo[nfoForum](f2.ID), Title: "Second Post"})
		create(t, db, &nfoComment{CommentText: "Another first comment"})
		create(t, db, &nfoComment{Post: fkTo[nfoPost](p2.ID), CommentText: "Another second comment"})

		djangotest.AssertEqual(t, len(mustAll(t, orm.Query[nfoComment](db))), 4)
	})
}
