// Package redirects is the counterpart of django.contrib.redirects: Redirect
// rows in the database send the requests of old paths of a site to new ones.
// FallbackMiddleware looks a path up when the rest of the project answers it
// with a 404:
//
//	mw, err := redirects.FallbackMiddleware(app.Apps, redirects.Options{
//		DB:          app.DB,
//		AppendSlash: app.Settings.AppendSlash,
//	})
//	if err != nil {
//		return err
//	}
//	app.Use(mw)
//
// # Mapping from Django
//
//	"django.contrib.redirects" in INSTALLED_APPS   redirects.App
//	Redirect                                       redirects.Redirect
//	RedirectFallbackMiddleware                     redirects.FallbackMiddleware(reg, opts)
//	response_gone_class                            Options.Gone
//	response_redirect_class                        Options.Redirect
//	RedirectAdmin                                  redirects.Admin()
//
// The redirects need the sites app. Register the admin of the redirects
// from the RegisterAdmin method of a project app:
//
//	admin.Register[redirects.Redirect](site, redirects.Admin())
package redirects

import (
	"errors"
	"fmt"
	"net/http"
	"strings"

	"github.com/oliverhaas/djangogo/admin"
	"github.com/oliverhaas/djangogo/apps"
	"github.com/oliverhaas/djangogo/conf"
	"github.com/oliverhaas/djangogo/internal/fallback"
	"github.com/oliverhaas/djangogo/orm"
	"github.com/oliverhaas/djangogo/sites"
	"github.com/oliverhaas/djangogo/views"
)

// Redirect sends the requests of OldPath on Site to NewPath, Django's
// django.contrib.redirects Redirect. An empty NewPath answers 410 Gone. The
// table and the column names are Django's.
type Redirect struct {
	ID      int64
	Site    orm.FK[sites.Site] `orm:"on_delete=cascade;verbose_name=site"`
	OldPath string             `orm:"max_length=200;index;verbose_name=redirect from;help_text=This should be an absolute path, excluding the domain name. Example: “/events/search/”."`
	NewPath string             `orm:"max_length=200;blank;verbose_name=redirect to;help_text=This can be either an absolute path (as above) or a full URL starting with a scheme such as “https://”."`
}

// Meta names the table, orders the redirects by their old path and allows
// one redirect per old path of a site.
func (Redirect) Meta() orm.Meta {
	return orm.Meta{
		Table:             "django_redirect",
		VerboseName:       "redirect",
		VerboseNamePlural: "redirects",
		UniqueTogether:    [][]string{{"site", "old_path"}},
		Ordering:          []string{"old_path"},
	}
}

// String returns "<old path> ---> <new path>".
func (r Redirect) String() string { return r.OldPath + " ---> " + r.NewPath }

// App is the app config of the redirects app, Django's
// "django.contrib.redirects".
type App struct{}

// Name returns the app label "redirects".
func (App) Name() string { return "redirects" }

// Models returns the Redirect model.
func (App) Models() []any { return []any{&Redirect{}} }

// Admin returns the admin of Redirect, Django's RedirectAdmin: the changelist
// shows both paths, filters by site and searches both paths.
func Admin() admin.ModelAdmin {
	return admin.ModelAdmin{
		ListDisplay:  []string{"old_path", "new_path"},
		ListFilter:   []any{"site"},
		SearchFields: []string{"old_path", "new_path"},
	}
}

// errSitesNotInstalled is the message of FallbackMiddleware without the
// sites app.
const errSitesNotInstalled = "You cannot use RedirectFallbackMiddleware when django.contrib.sites is not installed."

// Options configures FallbackMiddleware.
type Options struct {
	// DB holds the redirects.
	DB *orm.DB
	// AppendSlash also looks up the path with a trailing slash when the path
	// has none, Django's APPEND_SLASH setting.
	AppendSlash bool
	// Gone answers the request of a redirect with an empty NewPath. Nil
	// answers 410 Gone, Django's response_gone_class.
	Gone http.Handler
	// Redirect answers the request of a redirect with its NewPath. Nil
	// answers a permanent redirect (301), Django's response_redirect_class.
	Redirect func(w http.ResponseWriter, r *http.Request, url string) error
}

// FallbackMiddleware answers a 404 response with the Redirect of its path
// on the current site, Django's RedirectFallbackMiddleware. The path
// includes the query string. A response of any other status, and a 404
// without a Redirect, goes out as it is. reg is the app registry of the
// project; without the sites app installed, the error is a
// *conf.ImproperlyConfigured.
func FallbackMiddleware(reg *apps.Registry, opts Options) (func(http.Handler) http.Handler, error) {
	if reg == nil || !reg.IsInstalled(sites.App{}.Name()) {
		return nil, &conf.ImproperlyConfigured{Msg: errSitesNotInstalled}
	}
	return fallback.Middleware(func(w http.ResponseWriter, r *http.Request) bool {
		rd, err := opts.lookup(r)
		if err == nil && rd == nil {
			return false
		}
		if err == nil {
			err = opts.answer(w, r, rd)
		}
		if err != nil {
			views.ServeError(w, r, nil, err)
		}
		return true
	}), nil
}

// lookup returns the Redirect of the path of r on the current site, or nil
// without one.
func (o Options) lookup(r *http.Request) (*Redirect, error) {
	current, err := sites.GetCurrentSite(r)
	if err != nil {
		return nil, err
	}
	site, ok := current.(*sites.Site)
	if !ok {
		// The request did not pass sites.Middleware.
		return nil, &conf.ImproperlyConfigured{Msg: errSitesNotInstalled}
	}
	path := r.URL.EscapedPath()
	paths := []string{withQuery(path, r)}
	if o.AppendSlash && !strings.HasSuffix(path, "/") {
		paths = append(paths, withQuery(path+"/", r))
	}
	for _, p := range paths {
		rd, err := orm.Query[Redirect](o.DB).Get(r.Context(), "site", site.ID, "old_path", p)
		if err == nil {
			return &rd, nil
		}
		if !errors.Is(err, orm.ErrDoesNotExist) {
			return nil, fmt.Errorf("redirects: look up %q: %w", p, err)
		}
	}
	return nil, nil
}

// withQuery returns path with the query string of r, as Django's
// get_full_path does.
func withQuery(path string, r *http.Request) string {
	if r.URL.RawQuery != "" {
		return path + "?" + r.URL.RawQuery
	}
	return path
}

// answer writes the response of rd.
func (o Options) answer(w http.ResponseWriter, r *http.Request, rd *Redirect) error {
	if rd.NewPath == "" {
		if o.Gone != nil {
			o.Gone.ServeHTTP(w, r)
			return nil
		}
		w.Header().Set("Content-Type", "text/html; charset=utf-8")
		w.WriteHeader(http.StatusGone)
		return nil
	}
	if o.Redirect != nil {
		return o.Redirect(w, r, rd.NewPath)
	}
	return views.Redirector{Permanent: true}.ToURL(w, r, rd.NewPath)
}
