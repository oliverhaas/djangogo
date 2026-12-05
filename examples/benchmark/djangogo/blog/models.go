package blog

import (
	"time"

	"github.com/oliverhaas/djangogo/orm"
)

// Author writes posts.
type Author struct {
	ID    int64
	Name  string `orm:"max_length=100"`
	Email string `orm:"type=email"`
}

// Meta orders the authors by name.
func (Author) Meta() orm.Meta { return orm.Meta{Ordering: []string{"name"}} }

// String returns the label of the author.
func (a Author) String() string { return a.Name }

// Tag labels posts.
type Tag struct {
	ID   int64
	Name string `orm:"max_length=50;unique"`
}

// Meta orders the tags by name.
func (Tag) Meta() orm.Meta { return orm.Meta{Ordering: []string{"name"}} }

// String returns the label of the tag.
func (t Tag) String() string { return t.Name }

// Post is a blog post. RelCache keeps the tags that PrefetchRelated loads.
type Post struct {
	orm.RelCache
	ID        int64
	Title     string         `orm:"max_length=200"`
	Slug      string         `orm:"type=slug;max_length=200;unique"`
	Author    orm.FK[Author] `orm:"on_delete=cascade;related_name=posts"`
	Tags      orm.M2M[Tag]   `orm:"related_name=posts"`
	Body      string         `orm:"type=text"`
	Published bool           `orm:"default=false"`
	CreatedAt time.Time
}

// Meta orders the posts newest first and indexes the published posts by
// date.
func (Post) Meta() orm.Meta {
	return orm.Meta{
		Ordering: []string{"-created_at"},
		Indexes:  []orm.Index{{Name: "post_published_created", Fields: []string{"published", "-created_at"}}},
	}
}

// String returns the label of the post.
func (p Post) String() string { return p.Title }

// Comment is a reader comment on a post.
type Comment struct {
	ID        int64
	Post      orm.FK[Post] `orm:"on_delete=cascade;related_name=comments"`
	Name      string       `orm:"max_length=80"`
	Body      string       `orm:"type=text"`
	CreatedAt time.Time    `orm:"auto_now_add"`
}

// Meta orders the comments newest first.
func (Comment) Meta() orm.Meta { return orm.Meta{Ordering: []string{"-id"}} }

// String returns the label of the comment.
func (c Comment) String() string { return "Comment by " + c.Name }
