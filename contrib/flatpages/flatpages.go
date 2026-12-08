// Package flatpages is the counterpart of django.contrib.flatpages: FlatPage
// rows in the database hold the title and the HTML content of simple pages
// of a site. View serves a page under a URL prefix, and FallbackMiddleware
// serves a page for a path that the rest of the project answers with a 404:
//
//	opts := flatpages.Options{
//		DB:          app.DB,
//		Engine:      app.Templates,
//		AppendSlash: app.Settings.AppendSlash,
//	}
//	routes = append(routes, urls.Include("pages/", "", flatpages.URLs(opts)...)...)
//	app.Use(flatpages.FallbackMiddleware(opts))
//
// The project provides the template "flatpages/default.html", which gets the
// page as "flatpage". The title and the content of the page are marked safe.
//
// # Mapping from Django
//
//	"django.contrib.flatpages" in INSTALLED_APPS   flatpages.App
//	FlatPage                                       flatpages.FlatPage
//	views.flatpage                                 flatpages.View(opts)
//	django.contrib.flatpages.urls                  flatpages.URLs(opts)
//	FlatpageFallbackMiddleware                     flatpages.FallbackMiddleware(opts)
//
// The flat pages need the sites app.
package flatpages

import (
	"context"
	"errors"
	"fmt"
	"io"
	"log/slog"
	"net/http"
	"strings"

	"github.com/oliverhaas/djangogo/conf"
	"github.com/oliverhaas/djangogo/contrib/auth"
	"github.com/oliverhaas/djangogo/contrib/sites"
	"github.com/oliverhaas/djangogo/internal/fallback"
	"github.com/oliverhaas/djangogo/internal/iri"
	"github.com/oliverhaas/djangogo/orm"
	"github.com/oliverhaas/djangogo/templates"
	"github.com/oliverhaas/djangogo/urls"
	"github.com/oliverhaas/djangogo/views"
)

// DefaultTemplate is the template of a flat page without a template name.
const DefaultTemplate = "flatpages/default.html"

// ViewName is the URL name of the flat page view. GetAbsoluteURL reverses
// it with the "url" argument.
const ViewName = "django.contrib.flatpages.views.flatpage"

// FlatPage is a simple page of one or more sites, Django's
// django.contrib.flatpages FlatPage. The table and the column names are
// Django's.
type FlatPage struct {
	ID                   int64
	URL                  string              `orm:"max_length=100;index;verbose_name=URL"`
	Title                string              `orm:"max_length=200;verbose_name=title"`
	Content              string              `orm:"type=text;blank;verbose_name=content"`
	EnableComments       bool                `orm:"verbose_name=enable comments"`
	TemplateName         string              `orm:"max_length=70;blank;verbose_name=template name;help_text=Example: “flatpages/contact_page.html”. If this isn’t provided, the system will use “flatpages/default.html”."`
	RegistrationRequired bool                `orm:"verbose_name=registration required;help_text=If this is checked, only logged-in users will be able to view the page."`
	Sites                orm.M2M[sites.Site] `orm:"verbose_name=sites"`
}

// Meta names the table and orders the pages by their URL.
func (FlatPage) Meta() orm.Meta {
	return orm.Meta{
		Table:             "django_flatpage",
		VerboseName:       "flat page",
		VerboseNamePlural: "flat pages",
		Ordering:          []string{"url"},
	}
}

// String returns "<url> -- <title>".
func (f FlatPage) String() string { return f.URL + " -- " + f.Title }

// GetAbsoluteURL returns the URL of the page: the flat page route of the
// project's URLconf (see templates.SetURLResolver) with the URL of the page,
// or the URL of the page after the script prefix (urls.ScriptPrefix) when
// no route fits. Characters outside ASCII are percent-encoded.
func (f FlatPage) GetAbsoluteURL() string {
	if reverse := templates.URLResolverFunc(); reverse != nil {
		for _, u := range []string{strings.TrimLeft(f.URL, "/"), f.URL} {
			if s, err := reverse(ViewName, urls.Kwargs{"url": u}); err == nil {
				return s
			}
		}
	}
	return iri.ToURI(strings.TrimSuffix(urls.ScriptPrefix(), "/") + f.URL)
}

// App is the app config of the flatpages app, Django's
// "django.contrib.flatpages".
type App struct{}

// Name returns the app label "flatpages".
func (App) Name() string { return "flatpages" }

// Models returns the FlatPage model.
func (App) Models() []any { return []any{&FlatPage{}} }

// Options configures View, URLs and FallbackMiddleware.
type Options struct {
	// DB holds the flat pages.
	DB *orm.DB
	// Engine renders the pages and the error pages.
	Engine *templates.Engine
	// AppendSlash redirects a URL without a trailing slash to the URL with
	// one when only that URL has a page, Django's APPEND_SLASH setting.
	AppendSlash bool
	// LoginURL is the login page for a page that requires registration. An
	// empty LoginURL is the login URL of the auth configuration.
	LoginURL string
	// Debug makes FallbackMiddleware answer an error with the 500 page.
	// Without Debug, the 404 goes out and the error is logged.
	Debug bool
}

// View serves the flat page of the "url" argument of its route on the
// current site, Django's flatpage view. A page that requires registration
// redirects an anonymous user to the login page.
func View(opts Options) http.Handler {
	return views.Handler(opts.Engine, func(w http.ResponseWriter, r *http.Request) error {
		url, _ := urls.StringParam(r, "url")
		return opts.serve(w, r, url)
	})
}

// URLs returns the URL patterns of the flat pages, Django's
// django.contrib.flatpages.urls: View for every path, named ViewName.
func URLs(opts Options) []urls.Route {
	return []urls.Route{urls.Path("<path:url>", View(opts), ViewName)}
}

// FallbackMiddleware answers a 404 response with the flat page of its path
// on the current site, Django's FlatpageFallbackMiddleware. A response of
// any other status, and a 404 without a page, goes out as it is.
func FallbackMiddleware(opts Options) func(http.Handler) http.Handler {
	return fallback.Middleware(func(w http.ResponseWriter, r *http.Request) bool {
		err := opts.serve(w, r, r.URL.Path)
		switch {
		case err == nil:
			return true
		case errors.Is(err, views.ErrNotFound):
			return false
		case opts.Debug:
			views.ServeError(w, r, opts.Engine, err)
			return true
		}
		slog.ErrorContext(r.Context(), "flatpages: serve "+r.URL.Path, "error", err)
		return false
	})
}

// requestSite returns the current Site of r. A request that did not pass
// sites.Middleware has none.
func requestSite(r *http.Request) (*sites.Site, error) {
	current, err := sites.GetCurrentSite(r)
	if err != nil {
		return nil, err
	}
	site, ok := current.(*sites.Site)
	if !ok {
		return nil, &conf.ImproperlyConfigured{Msg: "flatpages: the request has no current site of the sites framework"}
	}
	return site, nil
}

// serve answers the request with the flat page of url. It writes nothing
// when the error is views.ErrNotFound or another error.
func (o Options) serve(w http.ResponseWriter, r *http.Request, url string) error {
	if !strings.HasPrefix(url, "/") {
		url = "/" + url
	}
	site, err := requestSite(r)
	if err != nil {
		return err
	}
	f, err := o.get(r.Context(), url, site.ID)
	if errors.Is(err, views.ErrNotFound) && o.AppendSlash && !strings.HasSuffix(url, "/") {
		if _, err := o.get(r.Context(), url+"/", site.ID); err != nil {
			return err
		}
		return views.Redirector{Permanent: true}.ToURL(w, r, iri.Quote(urls.RequestPath(r), "/:@&+$,!*'()")+"/")
	}
	if err != nil {
		return err
	}
	return o.render(w, r, &f)
}

// get returns the flat page of url on the site siteID. The error is a
// views.ErrNotFound without one.
func (o Options) get(ctx context.Context, url string, siteID int64) (FlatPage, error) {
	f, err := orm.Query[FlatPage](o.DB).Get(ctx, "url", url, "sites", siteID)
	if errors.Is(err, orm.ErrDoesNotExist) {
		return f, views.NotFound("No FlatPage matches the given query.")
	}
	if err != nil {
		return f, fmt.Errorf("flatpages: look up %q: %w", url, err)
	}
	return f, nil
}

// render answers with the template of f, or with a redirect to the login
// page when f requires registration and the user is anonymous.
func (o Options) render(w http.ResponseWriter, r *http.Request, f *FlatPage) error {
	if f.RegistrationRequired {
		user, err := auth.RequestUser(r)
		if err != nil {
			return err
		}
		if !user.IsAuthenticated() {
			auth.RedirectToLogin(w, urls.RequestPath(r), o.LoginURL)
			return nil
		}
	}
	names := []string{DefaultTemplate}
	if f.TemplateName != "" {
		names = []string{f.TemplateName, DefaultTemplate}
	}
	name, err := o.Engine.SelectTemplate(names...)
	if err != nil {
		return err
	}
	m, ok := o.DB.Registry().ModelOf(f)
	if !ok {
		return errors.New("flatpages: the FlatPage model is not registered")
	}
	page := templates.ModelContext(m, f)
	// The title and the content are HTML.
	page["title"] = templates.MarkSafe(f.Title)
	page["content"] = templates.MarkSafe(f.Content)
	body, err := views.RenderToString(r, o.Engine, name, map[string]any{"flatpage": page})
	if err != nil {
		return err
	}
	w.Header().Set("Content-Type", "text/html; charset=utf-8")
	_, err = io.WriteString(w, body)
	return err
}
