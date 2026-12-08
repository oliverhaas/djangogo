// Package syndication serves RSS and Atom feeds, the counterpart of
// django.contrib.syndication. A Feed is an http.Handler that builds a
// feedgenerator.SyndicationFeed from a channel and its items:
//
//	latest := syndication.Feed[any, *Entry]{
//		Channel: func(ctx context.Context, _ any) (feedgenerator.Feed, error) {
//			return feedgenerator.Feed{
//				Title:       "Latest entries",
//				Link:        "/blog/",
//				Description: "The latest entries of the blog.",
//			}, nil
//		},
//		Items: func(ctx context.Context, _ any) ([]*Entry, error) {
//			return orm.Query[Entry](db).OrderBy("-published").Limit(10).All(ctx)
//		},
//		Item: func(ctx context.Context, e *Entry) (feedgenerator.Item, error) {
//			return feedgenerator.Item{Pubdate: e.Published}, nil
//		},
//	}
//	urls.Path("blog/feed/", latest, "")
//
// # Mapping from Django
//
//	Feed subclass                      syndication.Feed[O, T]{...}
//	Feed.feed_type                     Feed.FeedType
//	Feed.title_template                Feed.TitleTemplate
//	Feed.description_template          Feed.DescriptionTemplate
//	Feed.get_object(request, ...)      Feed.GetObject(r)
//	Feed.title, link, description,     Feed.Channel(ctx, obj), which returns
//	  language, feed_url, ...            the feedgenerator.Feed of obj
//	Feed.items(obj)                    Feed.Items(ctx, obj)
//	Feed.item_title, item_link, ...    Feed.Item(ctx, item), which returns
//	                                     the feedgenerator.Item of item
//	Feed.feed_extra_kwargs(obj)        feedgenerator.Feed.Extra
//	Feed.item_extra_kwargs(item)       feedgenerator.Item.Extra
//	Feed.get_context_data(**kwargs)    Feed.ContextData
//	Feed.get_feed(obj, request)        Feed.GetFeed(obj, r)
//	FeedDoesNotExist                   ErrFeedDoesNotExist
//	add_domain(domain, url, secure)    AddDomain(domain, url, secure)
//
// O is the type of the object of the request, the result of GetObject; a
// feed without an object uses any. T is the type of the items.
//
// # Defaults of an item
//
// An empty field of the Item that Feed.Item returns gets Django's default:
// the title is the escaped string of the item, the description its string,
// the link its GetAbsoluteURL, and the GUID the link. The string of an item
// is its fmt form, the String method of a model. The author email and link
// apply only with an author name, as in Django.
//
// # Differences from Django
//
// The language of a feed without one is "en-us", Django's default
// LANGUAGE_CODE, as djangogo has no translation. The response has the
// header Last-Modified when an item has a publication or update date, where
// Django checks whether the feed defines item_pubdate or item_updateddate.
// A Go time always carries a zone, so a date needs no conversion to the
// current time zone.
package syndication

import (
	"cmp"
	"context"
	"errors"
	"fmt"
	"io"
	"net/http"
	"reflect"
	"strings"

	"github.com/oliverhaas/djangogo/contrib/sites"
	"github.com/oliverhaas/djangogo/feedgenerator"
	"github.com/oliverhaas/djangogo/forms"
	"github.com/oliverhaas/djangogo/internal/iri"
	"github.com/oliverhaas/djangogo/orm"
	"github.com/oliverhaas/djangogo/templates"
	"github.com/oliverhaas/djangogo/urls"
	"github.com/oliverhaas/djangogo/views"
)

// DefaultLanguage is the language of a feed without one, Django's default
// LANGUAGE_CODE.
const DefaultLanguage = "en-us"

// ErrFeedDoesNotExist is Django's FeedDoesNotExist: GetObject or Channel
// returns it for invalid parameters, and the view answers 404. It is an
// orm.ErrDoesNotExist, as FeedDoesNotExist is an ObjectDoesNotExist.
var ErrFeedDoesNotExist = fmt.Errorf("syndication: feed does not exist: %w", orm.ErrDoesNotExist)

// AddDomain returns url as an absolute URL on domain, Django's add_domain.
// A URL that starts with "http://", "https://" or "mailto:" stays; a
// network-path reference such as "//example.com/feed/" gets the protocol;
// any other URL gets the protocol and domain and is turned into a URI.
func AddDomain(domain, url string, secure bool) string {
	protocol := "http"
	if secure {
		protocol = "https"
	}
	switch {
	case strings.HasPrefix(url, "//"):
		// RSS needs a protocol.
		return protocol + ":" + url
	case strings.HasPrefix(url, "http://"), strings.HasPrefix(url, "https://"), strings.HasPrefix(url, "mailto:"):
		return url
	}
	return iri.ToURI(protocol + "://" + domain + url)
}

// Feed serves a feed, Django's django.contrib.syndication.views.Feed.
type Feed[O, T any] struct {
	// FeedType writes the feed. Nil means feedgenerator.DefaultFeed, RSS 2.0.
	FeedType feedgenerator.Format
	// TitleTemplate renders the title of each item when Engine has it. The
	// template sees the item as obj and the current site as site.
	TitleTemplate string
	// DescriptionTemplate renders the description of each item when Engine
	// has it, with the context of TitleTemplate.
	DescriptionTemplate string
	// Engine renders TitleTemplate, DescriptionTemplate and the error
	// pages. Nil uses no templates and Django's default error pages.
	Engine *templates.Engine
	// IsSecure reports whether a request came over HTTPS, which makes the
	// URLs of the feed https URLs. Nil checks r.TLS.
	IsSecure func(r *http.Request) bool

	// GetObject returns the object of the request, such as the category of
	// a feed of its entries. Nil gives the zero O. An orm.ErrDoesNotExist,
	// ErrFeedDoesNotExist among them, answers 404.
	GetObject func(r *http.Request) (O, error)
	// Channel returns the data of the feed of obj. A relative Link gets the
	// domain of the current site. An empty FeedURL is the path of the
	// request, and an empty Language is DefaultLanguage.
	Channel func(ctx context.Context, obj O) (feedgenerator.Feed, error)
	// Items returns the items of the feed of obj, in order.
	Items func(ctx context.Context, obj O) ([]T, error)
	// Item returns the data of an item. An empty field gets the default of
	// Django; see the package documentation. Nil gives every item the
	// defaults.
	Item func(ctx context.Context, item T) (feedgenerator.Item, error)
	// ContextData returns more entries for the context of TitleTemplate and
	// DescriptionTemplate, Django's get_context_data. They replace the
	// entries obj and site of the same name.
	ContextData func(item T, site sites.Current, obj O, r *http.Request) map[string]any
}

// ServeHTTP writes the feed.
func (f Feed[O, T]) ServeHTTP(w http.ResponseWriter, r *http.Request) {
	if err := f.serve(w, r); err != nil {
		views.ServeError(w, r, f.Engine, err)
	}
}

// serve writes the feed or returns the error.
func (f Feed[O, T]) serve(w http.ResponseWriter, r *http.Request) error {
	var obj O
	if f.GetObject != nil {
		var err error
		obj, err = f.GetObject(r)
		if errors.Is(err, orm.ErrDoesNotExist) {
			return views.NotFound("Feed object does not exist.")
		}
		if err != nil {
			return err
		}
	}
	feed, err := f.GetFeed(obj, r)
	if err != nil {
		return err
	}
	doc, err := feed.WriteString()
	if err != nil {
		return err
	}
	w.Header().Set("Content-Type", feed.ContentType())
	if hasDates(feed.Items) {
		// The header lets ConditionalGetMiddleware answer 304.
		w.Header().Set("Last-Modified", feed.LatestPostDate().UTC().Format(http.TimeFormat))
	}
	_, err = io.WriteString(w, doc)
	return err
}

// hasDates reports whether an item has a publication or update date.
func hasDates(items []feedgenerator.Item) bool {
	for _, item := range items {
		if !item.Pubdate.IsZero() || !item.Updateddate.IsZero() {
			return true
		}
	}
	return false
}

// isSecure reports whether r came over HTTPS.
func (f Feed[O, T]) isSecure(r *http.Request) bool {
	if f.IsSecure != nil {
		return f.IsSecure(r)
	}
	return r.TLS != nil
}

// GetFeed returns the feed of obj with its items, Django's get_feed.
func (f Feed[O, T]) GetFeed(obj O, r *http.Request) (*feedgenerator.SyndicationFeed, error) {
	ctx := r.Context()
	site, err := sites.GetCurrentSite(r)
	if err != nil {
		return nil, err
	}
	domain := site.SiteDomain()
	secure := f.isSecure(r)

	var channel feedgenerator.Feed
	if f.Channel != nil {
		if channel, err = f.Channel(ctx, obj); err != nil {
			return nil, err
		}
	}
	channel.Link = AddDomain(domain, channel.Link, secure)
	channel.Language = cmp.Or(channel.Language, DefaultLanguage)
	channel.FeedURL = AddDomain(domain, cmp.Or(channel.FeedURL, urls.RequestPath(r)), secure)
	feed := feedgenerator.New(f.FeedType, channel)

	titleTemplate, err := f.template(f.TitleTemplate)
	if err != nil {
		return nil, err
	}
	descriptionTemplate, err := f.template(f.DescriptionTemplate)
	if err != nil {
		return nil, err
	}

	var items []T
	if f.Items != nil {
		if items, err = f.Items(ctx, obj); err != nil {
			return nil, err
		}
	}
	for _, it := range items {
		var item feedgenerator.Item
		if f.Item != nil {
			if item, err = f.Item(ctx, it); err != nil {
				return nil, err
			}
		}
		var data map[string]any
		if titleTemplate != "" || descriptionTemplate != "" {
			data = f.contextData(it, site, obj, r)
		}
		switch {
		case titleTemplate != "":
			if item.Title, err = views.RenderToString(r, f.Engine, titleTemplate, data); err != nil {
				return nil, err
			}
		case item.Title == "":
			// Titles are escaped twice, Django's #6533.
			item.Title = forms.Escape(fmt.Sprint(it))
		}
		switch {
		case descriptionTemplate != "":
			if item.Description, err = views.RenderToString(r, f.Engine, descriptionTemplate, data); err != nil {
				return nil, err
			}
		case item.Description == "":
			item.Description = fmt.Sprint(it)
		}
		if item.Link == "" {
			if item.Link, err = absoluteURL(it); err != nil {
				return nil, err
			}
		}
		item.Link = AddDomain(domain, item.Link, secure)
		item.UniqueID = cmp.Or(item.UniqueID, item.Link)
		if item.AuthorName == "" {
			item.AuthorEmail, item.AuthorLink = "", ""
		}
		feed.AddItem(item)
	}
	return feed, nil
}

// template returns name when Engine has the template, and "" for an empty
// name or a missing template, as Django ignores a missing title_template or
// description_template.
func (f Feed[O, T]) template(name string) (string, error) {
	if name == "" || f.Engine == nil {
		return "", nil
	}
	if _, err := f.Engine.SelectTemplate(name); err != nil {
		var miss *templates.TemplateDoesNotExist
		if errors.As(err, &miss) && miss.Name == name {
			return "", nil
		}
		return "", err
	}
	return name, nil
}

// contextData returns the context of the templates of item: obj and site,
// and the entries of ContextData.
func (f Feed[O, T]) contextData(item T, site sites.Current, obj O, r *http.Request) map[string]any {
	data := map[string]any{"obj": item, "site": site}
	if f.ContextData != nil {
		for k, v := range f.ContextData(item, site, obj, r) {
			data[k] = v
		}
	}
	return data
}

// absoluteURL returns the GetAbsoluteURL of item, or Django's
// ImproperlyConfigured when item has none.
func absoluteURL(item any) (string, error) {
	if u, ok := orm.AbsoluteURL(item); ok {
		return u, nil
	}
	name := "nil"
	if t := reflect.TypeOf(item); t != nil {
		for t.Kind() == reflect.Pointer {
			t = t.Elem()
		}
		name = t.Name()
	}
	//nolint:staticcheck // Django's message
	return "", fmt.Errorf("%w: Give your %s class a get_absolute_url() method, or define an "+
		"item_link() method in your Feed class.", views.ErrImproperlyConfigured, name)
}
