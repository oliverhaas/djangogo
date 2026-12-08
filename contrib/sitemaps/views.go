package sitemaps

import (
	"cmp"
	"embed"
	"errors"
	"fmt"
	"io/fs"
	"maps"
	"net/http"
	"slices"
	"strconv"
	"strings"
	"sync"
	"time"

	"github.com/oliverhaas/djangogo/contrib/sites"
	"github.com/oliverhaas/djangogo/templates"
	"github.com/oliverhaas/djangogo/urls"
	"github.com/oliverhaas/djangogo/views"
)

// Defaults of the views, as in Django.
const (
	// IndexTemplate is the template of Index.
	IndexTemplate = "sitemap_index.xml"
	// SitemapTemplate is the template of View.
	SitemapTemplate = "sitemap.xml"
	// ContentType is the content type of both views.
	ContentType = "application/xml"
	// SitemapURLName is the URL name of View that Index reverses.
	SitemapURLName = "django.contrib.sitemaps.views.sitemap"
)

// robotsTag keeps search engines from indexing a sitemap itself, Django's
// x_robots_tag decorator.
const robotsTag = "noindex, noodp, noarchive"

// embeddedTemplates holds the templates of the views.
//
//go:embed templates
var embeddedTemplates embed.FS

// Templates returns the templates "sitemap.xml" and "sitemap_index.xml" of
// the views. A project that renders the views with an engine of its own adds
// this file system as its last template source, so that its own templates of
// the same names take precedence.
func Templates() fs.FS {
	sub, err := fs.Sub(embeddedTemplates, "templates")
	if err != nil {
		// fs.Sub fails only for an invalid directory name, and the name is a
		// constant.
		return embeddedTemplates
	}
	return sub
}

// defaultEngine renders the templates of the views without an Engine.
var defaultEngine = sync.OnceValues(func() (*templates.Engine, error) {
	return templates.NewEngineFS(Templates())
})

// engineOrDefault returns e, or the engine of the embedded templates.
func engineOrDefault(e *templates.Engine) (*templates.Engine, error) {
	if e != nil {
		return e, nil
	}
	return defaultEngine()
}

// requestProtocol returns the protocol of r, Django's request.scheme.
func requestProtocol(r *http.Request, isSecure func(*http.Request) bool) string {
	secure := r.TLS != nil
	if isSecure != nil {
		secure = isSecure(r)
	}
	if secure {
		return "https"
	}
	return "http"
}

// sortedNames returns the section names in order.
func sortedNames(sections map[string]Section) []string {
	return slices.Sorted(maps.Keys(sections))
}

// latest returns the later of current and the lastmod v, Django's
// _get_latest_lastmod.
func latest(current time.Time, v any) time.Time {
	t := lastmodTime(v)
	if current.IsZero() || t.After(current) {
		return t
	}
	return current
}

// setLastModified sets the Last-Modified header to t.
func setLastModified(w http.ResponseWriter, t time.Time) {
	w.Header().Set("Last-Modified", t.UTC().Format(http.TimeFormat))
}

// Index serves the sitemap index, Django's django.contrib.sitemaps.views.index.
// It links the URL of each section, reversed as SitemapURLName with the
// keyword argument "section", and its pages 2 and up with the query parameter
// "p". The template sees the list "sitemaps" of maps with the keys location
// and last_mod.
//
// When every section has a latest lastmod, the response has the header
// Last-Modified, so that ConditionalGetMiddleware can answer 304.
type Index struct {
	// Sitemaps are the sections by name.
	Sitemaps map[string]Section
	// TemplateName is the template. Empty means IndexTemplate.
	TemplateName string
	// ContentType is the content type. Empty means ContentType.
	ContentType string
	// SitemapURLName is the URL name of the sections. Empty means
	// SitemapURLName.
	SitemapURLName string
	// Engine renders the template and the error pages. Nil renders the
	// templates of the package and Django's default error pages.
	Engine *templates.Engine
	// Resolver reverses SitemapURLName. Nil uses templates.URLResolverFunc.
	Resolver templates.Resolver
	// IsSecure reports whether a request came over HTTPS. Nil checks
	// r.TLS; behind a proxy, pass a function that applies
	// SECURE_PROXY_SSL_HEADER.
	IsSecure func(r *http.Request) bool
}

// ServeHTTP renders the index.
func (v Index) ServeHTTP(w http.ResponseWriter, r *http.Request) {
	if err := v.serve(w, r); err != nil {
		views.ServeError(w, r, v.Engine, err)
	}
}

// serve renders the index or returns the error.
func (v Index) serve(w http.ResponseWriter, r *http.Request) error {
	ctx := r.Context()
	protocol := requestProtocol(r, v.IsSecure)
	site, err := sites.GetCurrentSite(r)
	if err != nil {
		return err
	}
	resolver := v.Resolver
	if resolver == nil {
		resolver = templates.URLResolverFunc()
	}
	urlName := cmp.Or(v.SitemapURLName, SitemapURLName)
	var (
		items     []any
		lastMod   time.Time
		allLatest = true
	)
	for _, name := range sortedNames(v.Sitemaps) {
		section := v.Sitemaps[name]
		path, err := resolver(urlName, urls.Kwargs{"section": name})
		if err != nil {
			return fmt.Errorf("sitemaps: reverse %q: %w", urlName, err)
		}
		location := section.GetProtocol(protocol) + "://" + site.SiteDomain() + path
		sectionLastmod, err := section.GetLatestLastmod(ctx)
		if err != nil {
			return err
		}
		if allLatest {
			if sectionLastmod != nil {
				lastMod = latest(lastMod, sectionLastmod)
			} else {
				allLatest = false
			}
		}
		items = append(items, map[string]any{"location": location, "last_mod": sectionLastmod})
		pages, err := section.NumPages(ctx)
		if err != nil {
			return err
		}
		for page := 2; page <= pages; page++ {
			items = append(items, map[string]any{
				"location": location + "?p=" + strconv.Itoa(page),
				"last_mod": sectionLastmod,
			})
		}
	}
	engine, err := engineOrDefault(v.Engine)
	if err != nil {
		return err
	}
	if allLatest && !lastMod.IsZero() {
		setLastModified(w, lastMod)
	}
	w.Header().Set("X-Robots-Tag", robotsTag)
	return views.Render(w, r, engine, cmp.Or(v.TemplateName, IndexTemplate),
		map[string]any{"sitemaps": items}, views.WithContentType(cmp.Or(v.ContentType, ContentType)))
}

// View serves a sitemap, Django's django.contrib.sitemaps.views.sitemap. The
// path value "section" selects one section, and without it the sitemap lists
// the URLs of all sections. The query parameter "p" selects the page. The
// template sees the list "urlset" of URLs.
//
// When every section has a lastmod for each URL of the page, the response has
// the header Last-Modified with the latest one.
type View struct {
	// Sitemaps are the sections by name.
	Sitemaps map[string]Section
	// TemplateName is the template. Empty means SitemapTemplate.
	TemplateName string
	// ContentType is the content type. Empty means ContentType.
	ContentType string
	// Engine renders the template and the error pages. Nil renders the
	// templates of the package and Django's default error pages.
	Engine *templates.Engine
	// IsSecure reports whether a request came over HTTPS. Nil checks
	// r.TLS; behind a proxy, pass a function that applies
	// SECURE_PROXY_SSL_HEADER.
	IsSecure func(r *http.Request) bool
}

// ServeHTTP renders the sitemap, or the 404 page for an unknown section or
// page.
func (v View) ServeHTTP(w http.ResponseWriter, r *http.Request) {
	if err := v.serve(w, r); err != nil {
		views.ServeError(w, r, v.Engine, err)
	}
}

// serve renders the sitemap or returns the error.
func (v View) serve(w http.ResponseWriter, r *http.Request) error {
	ctx := r.Context()
	protocol := requestProtocol(r, v.IsSecure)
	site, err := sites.GetCurrentSite(r)
	if err != nil {
		return err
	}
	names := sortedNames(v.Sitemaps)
	if section := r.PathValue("section"); section != "" {
		if _, ok := v.Sitemaps[section]; !ok {
			return views.NotFound(fmt.Sprintf("No sitemap available for section: '%s'", section))
		}
		names = []string{section}
	}
	rawPage := "1"
	if ps := r.URL.Query()["p"]; len(ps) > 0 {
		rawPage = ps[len(ps)-1]
	}
	page, pageErr := strconv.Atoi(strings.TrimSpace(rawPage))
	var (
		urlset    []any
		lastMod   time.Time
		allLatest = true
	)
	for _, name := range names {
		if pageErr != nil {
			return views.NotFound(fmt.Sprintf("No page '%s'", rawPage))
		}
		sectionURLs, err := v.Sitemaps[name].GetURLs(ctx, page, site, protocol)
		if errors.Is(err, views.ErrEmptyPage) {
			return views.NotFound(fmt.Sprintf("Page %s empty", rawPage))
		}
		if err != nil {
			return err
		}
		for _, u := range sectionURLs {
			urlset = append(urlset, u.TemplateValue())
		}
		if allLatest {
			if pageLastmod, ok := latestOfURLs(sectionURLs); ok {
				lastMod = latest(lastMod, pageLastmod)
			} else {
				allLatest = false
			}
		}
	}
	engine, err := engineOrDefault(v.Engine)
	if err != nil {
		return err
	}
	if allLatest && !lastMod.IsZero() {
		setLastModified(w, lastMod)
	}
	w.Header().Set("X-Robots-Tag", robotsTag)
	return views.Render(w, r, engine, cmp.Or(v.TemplateName, SitemapTemplate),
		map[string]any{"urlset": urlset}, views.WithContentType(cmp.Or(v.ContentType, ContentType)))
}

// latestOfURLs returns the latest lastmod of urls. It reports false when
// there are no URLs or a URL has no lastmod, as Django's Sitemap.latest_lastmod
// is then unset.
func latestOfURLs(urls []URL) (any, bool) {
	var newest any
	for _, u := range urls {
		if u.Lastmod == nil {
			return nil, false
		}
		if newest == nil || lastmodTime(u.Lastmod).After(lastmodTime(newest)) {
			newest = u.Lastmod
		}
	}
	return newest, newest != nil
}
