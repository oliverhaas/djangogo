package blog

import (
	"context"
	"flag"
	"fmt"
	"strings"
	"time"

	"github.com/oliverhaas/djangogo/contrib/auth"
	"github.com/oliverhaas/djangogo/orm"
)

const (
	seedAuthors         = 100
	seedTags            = 20
	seedPosts           = 5000
	seedCommentsPerPost = 4
	paragraph           = "The quick brown fox jumps over the lazy dog while the benchmark measures how long the " +
		"framework takes to turn a request into a response. Each post carries a few paragraphs of " +
		"plain text, so the templates have real work to do when they truncate and format the body."
)

// seedStart is the creation time of post 0; post k is k minutes later.
var seedStart = time.Date(2026, 1, 1, 0, 0, 0, 0, time.UTC)

// seedCommand writes the data set of the benchmark, the same rows as the
// seed command of the Django project.
type seedCommand struct {
	app           *App
	adminPassword string
}

// Name returns the name of the command.
func (*seedCommand) Name() string { return "seed" }

// Help returns the help text of the command.
func (*seedCommand) Help() string {
	return "Replace the blog data with the fixed benchmark data set and create the admin user."
}

// Flags declares --admin-password.
func (c *seedCommand) Flags(fs *flag.FlagSet) {
	fs.StringVar(&c.adminPassword, "admin-password", "admin-bench", "password of the user admin")
}

// Run replaces the data in one transaction.
func (c *seedCommand) Run([]string) error {
	db := c.app.db
	err := db.Atomic(context.Background(), func(ctx context.Context) error {
		for _, del := range []func(context.Context, ...orm.DeleteOption) (int64, error){
			orm.Query[Comment](db).Delete,
			orm.Query[Post](db).Delete,
			orm.Query[Tag](db).Delete,
			orm.Query[Author](db).Delete,
		} {
			if _, err := del(ctx); err != nil {
				return err
			}
		}

		authors := make([]*Author, seedAuthors)
		for i := range authors {
			n := i + 1
			authors[i] = &Author{Name: fmt.Sprintf("Author %03d", n), Email: fmt.Sprintf("author%d@example.com", n)}
		}
		if err := orm.Query[Author](db).BulkCreate(ctx, authors); err != nil {
			return err
		}
		tags := make([]*Tag, seedTags)
		for j := range tags {
			tags[j] = &Tag{Name: fmt.Sprintf("tag-%02d", j+1)}
		}
		if err := orm.Query[Tag](db).BulkCreate(ctx, tags); err != nil {
			return err
		}

		posts := make([]*Post, seedPosts)
		for i := range posts {
			k := i + 1
			post := &Post{
				Title:     fmt.Sprintf("Post %d", k),
				Slug:      fmt.Sprintf("post-%d", k),
				Body:      strings.Repeat(paragraph+"\n\n", k%3) + paragraph,
				Published: k%10 != 0,
				CreatedAt: seedStart.Add(time.Duration(k) * time.Minute),
			}
			post.Author.SetPK(authors[i%seedAuthors].ID)
			posts[i] = post
		}
		if err := orm.Query[Post](db).BulkCreate(ctx, posts, orm.BatchSize(1000)); err != nil {
			return err
		}
		for i, post := range posts {
			err := orm.Many[Tag](db, post, "tags").AddPKs(ctx,
				tags[i%seedTags].ID, tags[(i+7)%seedTags].ID, tags[(i+13)%seedTags].ID)
			if err != nil {
				return err
			}
		}

		comments := make([]*Comment, 0, seedPosts*seedCommentsPerPost)
		for _, post := range posts {
			for n := 1; n <= seedCommentsPerPost; n++ {
				comment := &Comment{Name: fmt.Sprintf("Reader %d", n), Body: "A comment on " + post.Title + "."}
				comment.Post.SetPK(post.ID)
				comments = append(comments, comment)
			}
		}
		if err := orm.Query[Comment](db).BulkCreate(ctx, comments, orm.BatchSize(5000)); err != nil {
			return err
		}

		if _, err := orm.Query[auth.User](db).Filter("username", "admin").Delete(ctx); err != nil {
			return err
		}
		_, err := auth.CreateSuperuser(ctx, db, "admin", "admin@example.com", c.adminPassword)
		return err
	})
	if err != nil {
		return err
	}
	fmt.Printf("Seeded %d authors, %d tags, %d posts and %d comments.\n",
		seedAuthors, seedTags, seedPosts, seedPosts*seedCommentsPerPost)
	return nil
}
