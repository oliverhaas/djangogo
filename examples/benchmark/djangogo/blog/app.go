// Package blog is the blog app of the benchmark, the counterpart of the
// Django app in ../../django/blog.
package blog

import (
	"embed"
	"io/fs"

	"github.com/oliverhaas/djangogo/apps"
	"github.com/oliverhaas/djangogo/manage"
	"github.com/oliverhaas/djangogo/orm"
	"github.com/oliverhaas/djangogo/templates"
)

// assets holds the templates of the app, compiled into the binary.
//
//go:embed templates
var assets embed.FS

// App is the configuration of the app, Django's AppConfig.
type App struct {
	db        *orm.DB
	templates *templates.Engine
}

// Name returns the name of the app, which is also its label.
func (*App) Name() string { return "blog" }

// Models returns the models of the app.
func (*App) Models() []any { return []any{&Author{}, &Tag{}, &Post{}, &Comment{}} }

// Templates returns the templates of the app: templates/blog/post_list.html
// is the template "blog/post_list.html".
func (*App) Templates() fs.FS {
	tree, _ := fs.Sub(assets, "templates")
	return tree
}

// Wire keeps the database and the template engine for the views and the
// commands.
func (a *App) Wire(ctx *apps.Context) error {
	a.db, a.templates = ctx.DB, ctx.Templates
	return nil
}

// Commands returns the management commands of the app.
func (a *App) Commands() []manage.Command {
	return []manage.Command{&seedCommand{app: a}}
}
