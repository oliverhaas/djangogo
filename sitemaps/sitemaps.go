// Package sitemaps is the counterpart of django.contrib.sitemaps: XML
// sitemaps (https://www.sitemaps.org/) of the URLs of a site, split into
// sections and pages, and the index that links the sections.
//
// # Mapping from Django
//
//	Sitemap subclass                  sitemaps.Sitemap[T]{...}
//	Sitemap.items()                   Sitemap.Items, a views.ObjectList[T]
//	Sitemap.location (method)         Sitemap.Location
//	Sitemap.lastmod (attribute)       Sitemap.Lastmod
//	Sitemap.lastmod (method)          Sitemap.LastmodFunc
//	Sitemap.changefreq                Sitemap.Changefreq, Sitemap.ChangefreqFunc
//	Sitemap.priority                  Sitemap.Priority, Sitemap.PriorityFunc
//	Sitemap.protocol                  Sitemap.Protocol
//	Sitemap.limit                     Sitemap.Limit (zero means Limit)
//	Sitemap.get_latest_lastmod()      Sitemap.GetLatestLastmod(ctx)
//	Sitemap.get_urls(page, site, p)   Sitemap.GetURLs(ctx, page, site, p)
//	Sitemap.get_protocol(p)           Sitemap.GetProtocol(p)
//	Sitemap.paginator.num_pages       Sitemap.NumPages(ctx)
//	GenericSitemap(info_dict, ...)    sitemaps.GenericSitemap[T]{QuerySet: qs, ...}
//	views.index                       sitemaps.Index{Sitemaps: ...}
//	views.sitemap                     sitemaps.View{Sitemaps: ...}
//
// A sitemaps dict of Django is a map[string]Section. The views list the
// sections in the order of their names, because a Go map has no order.
//
// Mount the views with Django's URL names, so that the index finds the
// sections:
//
//	sections := map[string]sitemaps.Section{"blog": blogSitemap}
//	urls.Path("sitemap.xml", sitemaps.Index{Sitemaps: sections}, ""),
//	urls.Path("sitemap-<section>.xml", sitemaps.View{Sitemaps: sections},
//		"django.contrib.sitemaps.views.sitemap"),
//
// Install App to let the template engine of the application find the
// templates "sitemap.xml" and "sitemap_index.xml". A project template of the
// same name replaces them.
//
// # Differences from Django
//
// The sitemaps of the i18n option (i18n, languages, alternates, x_default)
// have no counterpart, as djangogo has no translation. A lastmod is a
// time.Time or an orm.Date. A Go time always carries a zone, so the index
// shows its offset, where Django leaves it out for a naive datetime.
// GetURLs needs the site: Django's get_urls also finds the site of SITE_ID
// without one.
package sitemaps

import (
	"context"
	"errors"
	"fmt"
	"io/fs"
	"reflect"
	"time"

	"github.com/oliverhaas/djangogo/orm"
	"github.com/oliverhaas/djangogo/sites"
	"github.com/oliverhaas/djangogo/views"
)

// Limit is the most URLs a page of a sitemap holds, Django's Sitemap.limit.
// It is the limit of the sitemaps protocol.
const Limit = 50000

// errNoSite is the error of GetURLs without a site, with Django's message.
//
//nolint:staticcheck // Django's message
var errNoSite = fmt.Errorf("%w: To use sitemaps, either enable the sites framework or pass a "+
	"Site/RequestSite object in your view.", views.ErrImproperlyConfigured)

// Section is one section of a sitemap: the URLs that View lists and that
// Index links to. *Sitemap and *GenericSitemap implement it.
type Section interface {
	// GetProtocol returns the protocol of the URLs: the protocol of the
	// section, else protocol, else "https".
	GetProtocol(protocol string) string
	// NumPages returns the number of pages of the section.
	NumPages(ctx context.Context) (int, error)
	// GetURLs returns the URLs of the 1-based page, on the domain of site
	// and with the protocol that GetProtocol(protocol) returns. A page out of
	// range is an error of kind views.ErrEmptyPage.
	GetURLs(ctx context.Context, page int, site sites.Current, protocol string) ([]URL, error)
	// GetLatestLastmod returns the latest time an item of the section
	// changed, a time.Time or an orm.Date, or nil when it is unknown. The
	// index shows it.
	GetLatestLastmod(ctx context.Context) (any, error)
}

// URL is one entry of a sitemap, the url_info of Django's Sitemap.get_urls.
// The template sees it as a map with the keys item, location, lastmod,
// changefreq, priority and alternates.
type URL struct {
	// Item is the item of the section.
	Item any
	// Location is the absolute URL of the item.
	Location string
	// Lastmod is the time the item last changed, a time.Time or an orm.Date,
	// or nil when it is unknown.
	Lastmod any
	// Changefreq is how often the item changes, empty when it is unknown.
	Changefreq string
	// Priority is the priority of the item, empty when it is unknown.
	Priority string
}

// TemplateValue returns the URL with Django's names.
func (u URL) TemplateValue() any {
	return map[string]any{
		"item":       u.Item,
		"location":   u.Location,
		"lastmod":    u.Lastmod,
		"changefreq": u.Changefreq,
		"priority":   u.Priority,
		"alternates": []any{},
	}
}

// Sitemap is a section of items of type T, Django's Sitemap. Each item gets
// one URL. The constant fields apply to every item, and a function field,
// when set, replaces its constant for each item:
//
//	var blogSitemap = &sitemaps.Sitemap[Entry]{
//		Items:       views.QuerySetList(orm.Query[Entry](db).OrderBy("pk")),
//		LastmodFunc: func(e Entry) any { return e.PubDate },
//		Changefreq:  "never",
//		Priority:    "0.5",
//	}
//
// The values of a Sitemap are read on each request, so one Sitemap serves
// concurrent requests.
type Sitemap[T any] struct {
	// Items are the items of the section. Nil means no items. A
	// views.QuerySetList is counted and paged by the database.
	Items views.ObjectList[T]
	// Location returns the path of an item, such as "/blog/1/". Nil calls the
	// GetAbsoluteURL method of the item.
	Location func(item T) (string, error)
	// Lastmod is the time every item last changed, a time.Time or an
	// orm.Date. Nil leaves it out.
	Lastmod any
	// LastmodFunc returns the time an item last changed, a time.Time or an
	// orm.Date, or nil to leave it out. It replaces Lastmod.
	LastmodFunc func(item T) any
	// Changefreq is how often every item changes: "always", "hourly",
	// "daily", "weekly", "monthly", "yearly" or "never". Empty leaves it out.
	Changefreq string
	// ChangefreqFunc returns how often an item changes. It replaces
	// Changefreq.
	ChangefreqFunc func(item T) string
	// Priority is the priority of every item relative to the other URLs of
	// the site, from "0.0" to "1.0". Empty leaves it out.
	Priority string
	// PriorityFunc returns the priority of an item. It replaces Priority.
	PriorityFunc func(item T) string
	// Protocol is the protocol of the URLs, "http" or "https". Empty uses the
	// protocol of the request.
	Protocol string
	// Limit is the most URLs a page holds. Zero means Limit.
	Limit int
	// LatestLastmod returns the latest time an item changed, for the index.
	// Nil returns Lastmod, or the latest of LastmodFunc over all items.
	LatestLastmod func(ctx context.Context) (any, error)
}

var _ Section = (*Sitemap[any])(nil)

// GetProtocol returns the protocol of the URLs: Protocol, else protocol, else
// "https".
func (s *Sitemap[T]) GetProtocol(protocol string) string {
	switch {
	case s.Protocol != "":
		return s.Protocol
	case protocol != "":
		return protocol
	default:
		return "https"
	}
}

// paginator returns a new paginator over the items, Django's
// Sitemap.paginator.
func (s *Sitemap[T]) paginator() *views.Paginator[T] {
	items := s.Items
	if items == nil {
		items = views.SliceList[T](nil)
	}
	limit := s.Limit
	if limit <= 0 {
		limit = Limit
	}
	return views.NewPaginator(items, limit)
}

// NumPages returns the number of pages. A section without items has one
// empty page.
func (s *Sitemap[T]) NumPages(ctx context.Context) (int, error) {
	return s.paginator().NumPages(ctx)
}

// GetURLs returns the URLs of the 1-based page, on the domain of site. A nil
// site is an error of kind views.ErrImproperlyConfigured, and a page out of
// range an error of kind views.ErrEmptyPage.
func (s *Sitemap[T]) GetURLs(ctx context.Context, page int, site sites.Current, protocol string) ([]URL, error) {
	if site == nil {
		return nil, errNoSite
	}
	protocol = s.GetProtocol(protocol)
	domain := site.SiteDomain()
	p, err := s.paginator().Page(ctx, page)
	if err != nil {
		return nil, err
	}
	urls := make([]URL, 0, len(p.ObjectList))
	for _, item := range p.ObjectList {
		path, err := s.location(item)
		if err != nil {
			return nil, err
		}
		lastmod, err := s.lastmod(item)
		if err != nil {
			return nil, err
		}
		urls = append(urls, URL{
			Item:       item,
			Location:   protocol + "://" + domain + path,
			Lastmod:    lastmod,
			Changefreq: s.changefreq(item),
			Priority:   s.priority(item),
		})
	}
	return urls, nil
}

// GetLatestLastmod returns the latest time an item changed: the result of
// LatestLastmod when it is set, else the latest result of LastmodFunc over all
// items, else Lastmod. It is nil when an item has no lastmod.
func (s *Sitemap[T]) GetLatestLastmod(ctx context.Context) (any, error) {
	switch {
	case s.LatestLastmod != nil:
		v, err := s.LatestLastmod(ctx)
		if err != nil {
			return nil, err
		}
		return lastmodValue(v)
	case s.LastmodFunc != nil:
		return s.latestOfItems(ctx)
	default:
		return lastmodValue(s.Lastmod)
	}
}

// latestOfItems returns the latest result of LastmodFunc over all items, or
// nil when there are no items or an item has no lastmod. Django's max over
// the items fails on a None then and returns None.
func (s *Sitemap[T]) latestOfItems(ctx context.Context) (any, error) {
	list := s.paginator().ObjectList
	n, err := list.Count(ctx)
	if err != nil || n == 0 {
		return nil, err
	}
	items, err := list.Slice(ctx, 0, n)
	if err != nil {
		return nil, err
	}
	var latest any
	for _, item := range items {
		v, err := lastmodValue(s.LastmodFunc(item))
		if err != nil || v == nil {
			return nil, err
		}
		if latest == nil || lastmodTime(v).After(lastmodTime(latest)) {
			latest = v
		}
	}
	return latest, nil
}

// location returns the path of item.
func (s *Sitemap[T]) location(item T) (string, error) {
	if s.Location != nil {
		return s.Location(item)
	}
	if u, ok := any(&item).(views.AbsoluteURLer); ok {
		return u.GetAbsoluteURL(), nil
	}
	return "", fmt.Errorf("sitemaps: %T has no GetAbsoluteURL method; set Sitemap.Location", item)
}

// lastmod returns the lastmod of item.
func (s *Sitemap[T]) lastmod(item T) (any, error) {
	if s.LastmodFunc != nil {
		return lastmodValue(s.LastmodFunc(item))
	}
	return lastmodValue(s.Lastmod)
}

// changefreq returns the changefreq of item.
func (s *Sitemap[T]) changefreq(item T) string {
	if s.ChangefreqFunc != nil {
		return s.ChangefreqFunc(item)
	}
	return s.Changefreq
}

// priority returns the priority of item.
func (s *Sitemap[T]) priority(item T) string {
	if s.PriorityFunc != nil {
		return s.PriorityFunc(item)
	}
	return s.Priority
}

// lastmodValue returns v as a time.Time or an orm.Date. A nil value, a nil
// pointer and a zero time or date are nil. Any other type is an error.
func lastmodValue(v any) (any, error) {
	switch t := v.(type) {
	case nil:
		return nil, nil
	case time.Time:
		if t.IsZero() {
			return nil, nil
		}
		return t, nil
	case orm.Date:
		if t.IsZero() {
			return nil, nil
		}
		return t, nil
	case *time.Time:
		if t == nil {
			return nil, nil
		}
		return lastmodValue(*t)
	case *orm.Date:
		if t == nil {
			return nil, nil
		}
		return lastmodValue(*t)
	default:
		return nil, fmt.Errorf("sitemaps: a lastmod of type %T is not a time.Time or an orm.Date", v)
	}
}

// lastmodTime returns a lastmod as a time: a date is its midnight in UTC, as
// in Django's Last-Modified header.
func lastmodTime(v any) time.Time {
	switch t := v.(type) {
	case time.Time:
		return t
	case orm.Date:
		return time.Date(t.Year, t.Month, t.Day, 0, 0, 0, 0, time.UTC)
	default:
		return time.Time{}
	}
}

// GenericSitemap is a section of the rows of a queryset, Django's
// GenericSitemap. The rows give their paths with their GetAbsoluteURL method:
//
//	sitemaps.GenericSitemap[Entry]{
//		QuerySet:  orm.Query[Entry](db).OrderBy("pk"),
//		DateField: "pub_date",
//		Priority:  "0.6",
//	}
type GenericSitemap[T any] struct {
	// QuerySet selects the rows. Order it, so that the pages do not overlap.
	QuerySet *orm.QuerySet[T]
	// DateField names the date or datetime field of T that holds the lastmod
	// of a row, by its Django name ("pub_date"). Empty leaves the lastmod out.
	DateField string
	// Priority is the priority of every row, from "0.0" to "1.0". Empty
	// leaves it out.
	Priority string
	// Changefreq is how often every row changes. Empty leaves it out.
	Changefreq string
	// Protocol is the protocol of the URLs. Empty uses the protocol of the
	// request.
	Protocol string
}

var _ Section = (*GenericSitemap[any])(nil)

// sitemap returns the Sitemap of the rows.
func (g *GenericSitemap[T]) sitemap() (*Sitemap[T], error) {
	s := &Sitemap[T]{
		Priority:   g.Priority,
		Changefreq: g.Changefreq,
		Protocol:   g.Protocol,
	}
	if g.QuerySet != nil {
		s.Items = views.QuerySetList(g.QuerySet)
	}
	if g.DateField == "" {
		return s, nil
	}
	index, err := g.dateFieldIndex()
	if err != nil {
		return nil, err
	}
	s.LastmodFunc = func(item T) any {
		return reflect.ValueOf(item).FieldByIndex(index).Interface()
	}
	s.LatestLastmod = func(ctx context.Context) (any, error) {
		row, err := g.QuerySet.OrderBy("-" + g.DateField).First(ctx)
		if errors.Is(err, orm.ErrDoesNotExist) {
			return nil, nil
		}
		if err != nil {
			return nil, err
		}
		return s.LastmodFunc(row), nil
	}
	return s, nil
}

// dateFieldIndex returns the struct index of DateField in T.
func (g *GenericSitemap[T]) dateFieldIndex() ([]int, error) {
	if g.QuerySet == nil || g.QuerySet.Model() == nil {
		return nil, fmt.Errorf("sitemaps: GenericSitemap[%T] needs a QuerySet of a model for its DateField", *new(T))
	}
	m := g.QuerySet.Model()
	f, ok := m.FieldByAttr(g.DateField)
	if !ok || f.Index == nil {
		return nil, fmt.Errorf("sitemaps: %s has no field %q", m.Name(), g.DateField)
	}
	return f.Index, nil
}

// GetProtocol returns the protocol of the URLs: Protocol, else protocol, else
// "https".
func (g *GenericSitemap[T]) GetProtocol(protocol string) string {
	return (&Sitemap[T]{Protocol: g.Protocol}).GetProtocol(protocol)
}

// NumPages returns the number of pages, with one COUNT query.
func (g *GenericSitemap[T]) NumPages(ctx context.Context) (int, error) {
	s, err := g.sitemap()
	if err != nil {
		return 0, err
	}
	return s.NumPages(ctx)
}

// GetURLs returns the URLs of the rows of the 1-based page, as
// Sitemap.GetURLs does.
func (g *GenericSitemap[T]) GetURLs(ctx context.Context, page int, site sites.Current, protocol string) ([]URL, error) {
	s, err := g.sitemap()
	if err != nil {
		return nil, err
	}
	return s.GetURLs(ctx, page, site, protocol)
}

// GetLatestLastmod returns the DateField of the row that changed last, or nil
// without a DateField or rows.
func (g *GenericSitemap[T]) GetLatestLastmod(ctx context.Context) (any, error) {
	s, err := g.sitemap()
	if err != nil {
		return nil, err
	}
	return s.GetLatestLastmod(ctx)
}

// App is the sitemaps app, "django.contrib.sitemaps" in INSTALLED_APPS. It
// has no models; it gives the template engine of the application the
// templates of the views.
type App struct{}

// Name returns the label of the app, "sitemaps".
func (App) Name() string { return "sitemaps" }

// Templates returns the templates of the views, as Templates does.
func (App) Templates() fs.FS { return Templates() }
