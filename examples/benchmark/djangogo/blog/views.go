package blog

import (
	"net/http"
	"strconv"

	"github.com/oliverhaas/djangogo/files"
	"github.com/oliverhaas/djangogo/forms"
	"github.com/oliverhaas/djangogo/orm"
	"github.com/oliverhaas/djangogo/views"
)

const (
	// pageSize is the number of posts on a page of the list and of the API.
	pageSize = 20
	// detailComments is the number of comments on the page of a post.
	detailComments = 10
	// isoFormat is Python's datetime.isoformat() of an aware datetime.
	isoFormat = "2006-01-02T15:04:05.999999-07:00"
)

// hello answers with a fixed text.
func hello(w http.ResponseWriter, _ *http.Request) {
	w.Header().Set("Content-Type", "text/plain")
	_, _ = w.Write([]byte("Hello, world!"))
}

// apiPost is a post in the JSON of apiPosts.
type apiPost struct {
	ID        int64    `json:"id"`
	Title     string   `json:"title"`
	Slug      string   `json:"slug"`
	Author    string   `json:"author"`
	Tags      []string `json:"tags"`
	CreatedAt string   `json:"created_at"`
}

// apiPosts answers with the newest published posts as JSON.
func (a *App) apiPosts(w http.ResponseWriter, r *http.Request) error {
	posts, err := orm.Query[Post](a.db).Filter("published", true).
		SelectRelated("author").PrefetchRelated("tags").Limit(pageSize).All(r.Context())
	if err != nil {
		return err
	}
	data := make([]apiPost, len(posts))
	for i := range posts {
		post := &posts[i]
		author, _ := post.Author.Object()
		tags, _ := orm.Prefetched[Tag](post, "tags")
		names := make([]string, len(tags))
		for j, tag := range tags {
			names[j] = tag.Name
		}
		data[i] = apiPost{
			ID:        post.ID,
			Title:     post.Title,
			Slug:      post.Slug,
			Author:    author.Name,
			Tags:      names,
			CreatedAt: post.CreatedAt.Format(isoFormat),
		}
	}
	return views.JSONResponse(w, map[string]any{"posts": data})
}

// topAuthor is an author in the JSON of stats.
type topAuthor struct {
	Name  string `json:"name"`
	Posts int64  `json:"posts"`
}

// statsResponse is the JSON of stats.
type statsResponse struct {
	TopAuthors []topAuthor `json:"top_authors"`
	Posts      int64       `json:"posts"`
	Published  int64       `json:"published"`
	Comments   int64       `json:"comments"`
}

// stats answers with the authors with the most published posts and the
// totals as JSON.
func (a *App) stats(w http.ResponseWriter, r *http.Request) error {
	ctx := r.Context()
	authors, err := orm.Query[Author](a.db).
		Annotate("post_count", orm.Count("posts").Filter("posts__published", true)).
		OrderBy("-post_count", "name").Limit(10).AllAnnotated(ctx)
	if err != nil {
		return err
	}
	totals, err := orm.Query[Post](a.db).Aggregate(ctx,
		"posts", orm.Count("id"),
		"published", orm.Count("id").Filter("published", true),
	)
	if err != nil {
		return err
	}
	comments, err := orm.Query[Comment](a.db).Count(ctx)
	if err != nil {
		return err
	}
	out := statsResponse{
		TopAuthors: make([]topAuthor, len(authors)),
		Posts:      totals["posts"].(int64),
		Published:  totals["published"].(int64),
		Comments:   comments,
	}
	for i, author := range authors {
		out.TopAuthors[i] = topAuthor{Name: author.Object.Name, Posts: author.Annotations["post_count"].(int64)}
	}
	return views.JSONResponse(w, out)
}

// postList shows the published posts, a page at a time.
func (a *App) postList() http.Handler {
	return views.ListView[Post]{
		DB:                a.db,
		Engine:            a.templates,
		TemplateName:      "blog/post_list.html",
		ContextObjectName: "posts",
		PaginateBy:        pageSize,
		GetQueryset: func(*http.Request) (*orm.QuerySet[Post], error) {
			return orm.Query[Post](a.db).Filter("published", true).SelectRelated("author"), nil
		},
	}
}

// postDetail shows a post with its tags, its newest comments and the comment
// form.
func (a *App) postDetail() http.Handler {
	return views.DetailView[Post]{
		DB:                a.db,
		Engine:            a.templates,
		TemplateName:      "blog/post_detail.html",
		ContextObjectName: "post",
		Queryset:          orm.Query[Post](a.db).SelectRelated("author").PrefetchRelated("tags"),
		GetContextData: func(r *http.Request, ctx map[string]any) (map[string]any, error) {
			comments, err := a.comments(r, r.PathValue("pk"))
			if err != nil {
				return nil, err
			}
			ctx["comments"] = comments
			ctx["form"] = a.commentForm()
			return ctx, nil
		},
	}
}

// addComment saves a comment on a post and redirects to the post. An invalid
// comment shows the page of the post again with the errors.
func (a *App) addComment(w http.ResponseWriter, r *http.Request) error {
	pk, err := strconv.ParseInt(r.PathValue("pk"), 10, 64)
	if err != nil {
		return views.NotFound("No post matches the given query.")
	}
	ctx := r.Context()
	post, err := views.GetObjectOr404(ctx,
		orm.Query[Post](a.db).SelectRelated("author").PrefetchRelated("tags"), "pk", pk)
	if err != nil {
		return err
	}
	data, _, err := files.ParseForm(r)
	if err != nil {
		return err
	}
	comment := &Comment{}
	comment.Post.SetPK(post.ID)
	form := a.commentForm().WithInstance(comment).Bind(data)
	form.SetContext(ctx)
	if form.IsValid() {
		if _, err := form.Save(ctx); err != nil {
			return err
		}
		return views.RedirectTo(w, r, "blog:post_detail", post.ID)
	}
	comments, err := a.comments(r, post.ID)
	if err != nil {
		return err
	}
	context := map[string]any{"post": post, "comments": comments, "form": form}
	return views.Render(w, r, a.templates, "blog/post_detail.html", context, views.WithStatus(http.StatusBadRequest))
}

// comments returns the newest comments of the post pk.
func (a *App) comments(r *http.Request, pk any) ([]Comment, error) {
	return orm.Query[Comment](a.db).Filter("post", pk).Limit(detailComments).All(r.Context())
}

// commentForm returns the comment form, Django's CommentForm.
func (a *App) commentForm() *forms.ModelForm[Comment] {
	return forms.NewModelForm[Comment](a.db, forms.WithFields("name", "body"))
}
