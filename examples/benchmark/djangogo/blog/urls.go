package blog

import (
	"net/http"

	"github.com/oliverhaas/djangogo/urls"
	"github.com/oliverhaas/djangogo/views"
)

// URLs returns the routes of the app at the root, Django's
// path("", include("blog.urls")) with app_name "blog".
func (a *App) URLs() []urls.Route {
	return urls.Include("", "blog",
		urls.Path("GET /hello/{$}", http.HandlerFunc(hello), "hello"),
		urls.Path("GET /api/posts/{$}", views.Handler(a.templates, a.apiPosts), "api_posts"),
		urls.Path("GET /stats/{$}", views.Handler(a.templates, a.stats), "stats"),
		urls.Path("GET /posts/{$}", a.postList(), "post_list"),
		urls.Path("GET /posts/{pk}/{$}", a.postDetail(), "post_detail"),
		urls.Path("POST /posts/{pk}/comments/{$}", views.Handler(a.templates, a.addComment), "add_comment"),
	)
}
