// Package sites is the counterpart of django.contrib.sites: the Site model,
// one row per web site that a project serves, and the lookup of the current
// site by the SiteID setting or by the host of a request.
//
// # Mapping from Django
//
//	Site                                     sites.Site
//	Site.objects.get_current()               sites.Manager{DB: db, SiteID: id}.GetCurrent(ctx, nil)
//	Site.objects.get_current(request)        m.GetCurrent(ctx, r)
//	Site.objects.get_by_natural_key(d)       m.GetByNaturalKey(ctx, d)
//	Site.objects.clear_cache()               m.ClearCache()
//	clear_site_cache(Site, instance, using)  sites.ClearSiteCache(ctx, db, site)
//	site.natural_key()                       site.NaturalKey()
//	get_current_site(request)                sites.GetCurrentSite(r)
//	RequestSite(request)                     sites.NewRequestSite(r)
//	CurrentSiteMiddleware                    sites.CurrentSiteMiddleware
//	request.site                             sites.FromRequest(r)
//	create_default_site (post_migrate)       sites.CreateDefaultSite(ctx, db, opts)
//	CurrentSiteManager(field_name)           sites.NewCurrentSiteManager[T](name, field)
//	SITE_ID                                  conf.Settings.SiteID, sites.CurrentConfig().SiteID
//
// "django.contrib.sites" in INSTALLED_APPS is sites.App passed to
// djangogo.New. The application then serves every request with
// sites.Middleware, so GetCurrentSite finds the Site of the request, and the
// migrate command creates the example.com site. djangogo.New also passes the
// SiteID of the settings to Configure, for the CurrentSiteManagers.
//
// # Differences from Django
//
// The cache of the sites is kept per database handle, not per process. A
// saved or deleted Site leaves the cache of every handle. The SITE_ID setting
// is an integer, so Django's check sites.E101 has no counterpart.
package sites

import (
	"context"
	"errors"
	"net/http"
	"runtime"
	"strings"
	"sync"
	"weak"

	"github.com/oliverhaas/djangogo/conf"
	"github.com/oliverhaas/djangogo/middleware"
	"github.com/oliverhaas/djangogo/orm"
)

// Site is one web site of the project, Django's django.contrib.sites Site.
// The table and the column names are Django's.
type Site struct {
	ID     int64
	Domain string `orm:"max_length=100;unique;verbose_name=domain name"`
	Name   string `orm:"max_length=50;verbose_name=display name"`
}

// Meta names the table, orders the sites by domain and rejects a domain with
// white space, as Django does.
func (Site) Meta() orm.Meta {
	return orm.Meta{
		Table:             "django_site",
		VerboseName:       "site",
		VerboseNamePlural: "sites",
		Ordering:          []string{"domain"},
		Validators:        map[string][]orm.Validator{"domain": {validateDomainName}},
	}
}

// String returns the domain, as Django's __str__ does.
func (s Site) String() string { return s.Domain }

// NaturalKey returns [domain], which identifies the site independently of
// its primary key (Django's natural_key).
func (s Site) NaturalKey() []any { return []any{s.Domain} }

// GetByNaturalKey looks up a site by its domain, Django's
// SiteManager.get_by_natural_key, for the serializers.
func (*Site) GetByNaturalKey(ctx context.Context, db *orm.DB, key ...any) (any, error) {
	if len(key) != 1 {
		return nil, orm.ErrDoesNotExist
	}
	domain, ok := key[0].(string)
	if !ok {
		return nil, orm.ErrDoesNotExist
	}
	site, err := orm.Query[Site](db).Get(ctx, "domain", domain)
	if err != nil {
		return nil, err
	}
	return &site, nil
}

// SiteDomain returns the domain, for the Current interface.
func (s *Site) SiteDomain() string { return s.Domain }

// SiteName returns the name, for the Current interface.
func (s *Site) SiteName() string { return s.Name }

// validateDomainName rejects a domain with white space, Django's
// _simple_domain_name_validator, which catches common typos.
func validateDomainName(value any) error {
	// The characters of Python's string.whitespace.
	if s, ok := value.(string); ok && strings.ContainsAny(s, " \t\n\r\v\f") {
		return orm.NewValidationError("The domain name cannot contain any spaces or tabs.", "invalid")
	}
	return nil
}

// App is the app config of the sites app, Django's "django.contrib.sites".
type App struct{}

// Name returns the app label "sites".
func (App) Name() string { return "sites" }

// Models returns the Site model.
func (App) Models() []any { return []any{&Site{}} }

// Manager looks up the sites of DB, Django's SiteManager (Site.objects).
// SiteID is the SITE_ID setting; zero leaves it unset.
type Manager struct {
	DB     *orm.DB
	SiteID int64
}

// errNoSiteID is Django's message for a lookup of the current site without
// SITE_ID and without a request.
const errNoSiteID = `You're using the Django "sites framework" without having set the SITE_ID setting. ` +
	"Create a site in your database and set the SITE_ID setting or pass a request to " +
	"Site.objects.get_current() to fix this error."

// GetCurrent returns the current site: the site with the SiteID, or without
// one the site whose domain is the host of r, compared without regard to
// case. A host with a port that no domain matches is looked up again without
// the port. Without SiteID and r, the error is a *conf.ImproperlyConfigured.
// A site that no row matches gives an error that matches orm.ErrDoesNotExist.
// A site is read from the database once and then kept in the cache of DB.
func (m Manager) GetCurrent(ctx context.Context, r *http.Request) (*Site, error) {
	switch {
	case m.SiteID != 0:
		return m.cached(ctx, m.SiteID, "id", m.SiteID)
	case r != nil:
		return m.byRequest(ctx, r)
	}
	return nil, &conf.ImproperlyConfigured{Msg: errNoSiteID}
}

// byRequest returns the site whose domain is the host of r, or the host
// without its port.
func (m Manager) byRequest(ctx context.Context, r *http.Request) (*Site, error) {
	host := requestHost(r)
	site, err := m.cached(ctx, host, "domain__iexact", host)
	if !errors.Is(err, orm.ErrDoesNotExist) {
		return site, err
	}
	domain, _ := middleware.SplitDomainPort(host)
	return m.cached(ctx, domain, "domain__iexact", domain)
}

// requestHost returns the host that the AllowedHosts middleware validated for
// r, Django's request.get_host(), and the Host header otherwise.
func requestHost(r *http.Request) string {
	if host, ok := middleware.ValidatedHost(r); ok {
		return host
	}
	return r.Host
}

// cached returns the site cached under key, or reads the site where field is
// value and caches it under key.
func (m Manager) cached(ctx context.Context, key any, field string, value any) (*Site, error) {
	c := cacheFor(m.DB)
	if site, ok := c.get(key); ok {
		return &site, nil
	}
	site, err := orm.Query[Site](m.DB).Get(ctx, field, value)
	if err != nil {
		return nil, err
	}
	c.put(key, site)
	return &site, nil
}

// GetByNaturalKey returns the site with the domain, Django's
// get_by_natural_key.
func (m Manager) GetByNaturalKey(ctx context.Context, domain string) (*Site, error) {
	site, err := orm.Query[Site](m.DB).Get(ctx, "domain", domain)
	if err != nil {
		return nil, err
	}
	return &site, nil
}

// ClearCache forgets the cached sites of DB, Django's clear_cache.
func (m Manager) ClearCache() {
	cacheFor(m.DB).clear()
}

// ClearSiteCache removes site from the cache of db: its entry under its ID
// and the entry under the domain that db stores for it. It is Django's
// clear_site_cache, which runs before a site is saved or deleted; this
// package runs it the same way, so call it only after changing a site behind
// the ORM's back, such as with QuerySet.Update.
func ClearSiteCache(ctx context.Context, db *orm.DB, site *Site) error {
	c := cacheFor(db)
	c.remove(site.ID)
	stored, err := orm.Query[Site](db).Get(ctx, "pk", site.ID)
	switch {
	case errors.Is(err, orm.ErrDoesNotExist):
		return nil
	case err != nil:
		return err
	}
	c.remove(stored.Domain)
	return nil
}

// cache holds the sites of one database under their IDs (int64) and under
// the hosts (string) that found them, Django's SITE_CACHE.
type cache struct {
	mu    sync.Mutex
	sites map[any]Site
}

// get returns the site cached under key.
func (c *cache) get(key any) (Site, bool) {
	c.mu.Lock()
	defer c.mu.Unlock()
	site, ok := c.sites[key]
	return site, ok
}

// put caches site under key.
func (c *cache) put(key any, site Site) {
	c.mu.Lock()
	defer c.mu.Unlock()
	c.sites[key] = site
}

// remove drops the entry under key.
func (c *cache) remove(key any) {
	c.mu.Lock()
	defer c.mu.Unlock()
	delete(c.sites, key)
}

// removeSite drops every entry of the site with the ID.
func (c *cache) removeSite(id int64) {
	c.mu.Lock()
	defer c.mu.Unlock()
	for key, site := range c.sites {
		if site.ID == id {
			delete(c.sites, key)
		}
	}
}

// clear drops every entry.
func (c *cache) clear() {
	c.mu.Lock()
	defer c.mu.Unlock()
	clear(c.sites)
}

// caches maps a database handle to its cache. The keys are weak pointers, so a
// handle that is no longer used (every test builds its own) does not keep its
// cache alive.
var caches sync.Map // weak.Pointer[orm.DB] -> *cache

// cacheFor returns the cache of db, creating it on first use. A handle made
// by orm.DB.Routing shares the cache of the database its routers choose for
// a read of Site.
func cacheFor(db *orm.DB) *cache {
	db = orm.Query[Site](db).DB()
	key := weak.Make(db)
	if c, ok := caches.Load(key); ok {
		return c.(*cache)
	}
	c, loaded := caches.LoadOrStore(key, &cache{sites: make(map[any]Site)})
	if !loaded {
		runtime.AddCleanup(db, func(k weak.Pointer[orm.DB]) { caches.Delete(k) }, key)
	}
	return c.(*cache)
}

// forgetSite drops the site from the cache of every database before it is
// saved or deleted. A signal handler does not know the database of the
// change, so the entries of a site with the same ID in another database go
// too, which costs one more read.
func forgetSite(_ context.Context, site *Site) error {
	if site.ID == 0 {
		return nil
	}
	caches.Range(func(_, c any) bool {
		c.(*cache).removeSite(site.ID)
		return true
	})
	return nil
}

func init() {
	orm.OnPreSave(forgetSite)
	orm.OnPreDelete(forgetSite)
}
