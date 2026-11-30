package feedgenerator

import (
	"errors"
	"strconv"
)

// errMultipleEnclosures is the error of an RSS item with more than one
// enclosure.
var errMultipleEnclosures = errors.New("RSS feed items may only have one enclosure, see " +
	"http://www.rssboard.org/rss-profile#element-channel-item-enclosure")

// quick writes the elements of a format and keeps the first error, so that
// a hook reads as Django's sequence of addQuickElement calls.
type quick struct {
	h   *Handler
	err error
}

// add writes an element with contents as its text.
func (q *quick) add(name, contents string, attrs ...Attr) {
	if q.err == nil {
		q.err = q.h.AddQuickElement(name, contents, attrs...)
	}
}

// RssFeed is the part that the RSS formats share, Django's RssFeed. A
// format that embeds it gives its version with a Version method and adds
// the elements of its items with AddItemElements.
type RssFeed struct{}

// ContentType returns the content type of RSS.
func (RssFeed) ContentType() string { return "application/rss+xml; charset=utf-8" }

// RootAttributes returns no attributes for the channel element.
func (RssFeed) RootAttributes(*SyndicationFeed) []Attr { return nil }

// ItemAttributes returns no attributes for an item element.
func (RssFeed) ItemAttributes(*Item) []Attr { return nil }

// versioner is a format that gives its RSS version.
type versioner interface{ Version() string }

// WriteFeed writes the stylesheets, the rss element with its version and
// the channel with its elements and items.
func (RssFeed) WriteFeed(h *Handler, feed *SyndicationFeed) error {
	format := feed.format()
	version := ""
	if v, ok := format.(versioner); ok {
		version = v.Version()
	}
	h.StartDocument()
	// A stylesheet comes after the declaration and before any element.
	for _, s := range feed.Stylesheets {
		h.ProcessingInstruction("xml-stylesheet", s.String())
	}
	h.StartElement("rss", Attr{Name: "version", Value: version},
		Attr{Name: "xmlns:atom", Value: "http://www.w3.org/2005/Atom"})
	h.StartElement("channel", format.RootAttributes(feed)...)
	if err := format.AddRootElements(h, feed); err != nil {
		return err
	}
	for i := range feed.Items {
		item := &feed.Items[i]
		h.StartElement("item", format.ItemAttributes(item)...)
		if err := format.AddItemElements(h, item); err != nil {
			return err
		}
		h.EndElement("item")
	}
	h.EndElement("channel")
	h.EndElement("rss")
	return nil
}

// AddRootElements writes the title, link, description, self link,
// language, categories, copyright, last build date and TTL of the channel.
func (RssFeed) AddRootElements(h *Handler, feed *SyndicationFeed) error {
	q := quick{h: h}
	q.add("title", feed.Title)
	q.add("link", feed.Link)
	q.add("description", feed.Description)
	if feed.FeedURL != "" {
		q.add("atom:link", "", Attr{Name: "rel", Value: "self"}, Attr{Name: "href", Value: feed.FeedURL})
	}
	if feed.Language != "" {
		q.add("language", feed.Language)
	}
	for _, c := range feed.Categories {
		q.add("category", c)
	}
	if feed.FeedCopyright != "" {
		q.add("copyright", feed.FeedCopyright)
	}
	q.add("lastBuildDate", RFC2822Date(feed.LatestPostDate()))
	if feed.TTL != "" {
		q.add("ttl", feed.TTL)
	}
	return q.err
}

// RssUserland091Feed is RSS 0.91, Django's RssUserland091Feed.
type RssUserland091Feed struct{ RssFeed }

// Version returns "0.91".
func (RssUserland091Feed) Version() string { return "0.91" }

// AddItemElements writes the title, link and description of an item.
func (RssUserland091Feed) AddItemElements(h *Handler, item *Item) error {
	q := quick{h: h}
	q.add("title", item.Title)
	q.add("link", item.Link)
	if item.Description != "" {
		q.add("description", item.Description)
	}
	return q.err
}

// Rss201rev2Feed is RSS 2.0, Django's Rss201rev2Feed and DefaultFeed.
type Rss201rev2Feed struct{ RssFeed }

// Version returns "2.0".
func (Rss201rev2Feed) Version() string { return "2.0" }

// AddItemElements writes the title, link, description, author, date,
// comments, GUID, TTL, enclosure and categories of an item. An item with
// more than one enclosure is an error.
func (Rss201rev2Feed) AddItemElements(h *Handler, item *Item) error {
	q := quick{h: h}
	q.add("title", item.Title)
	q.add("link", item.Link)
	if item.Description != "" {
		q.add("description", item.Description)
	}
	switch {
	case item.AuthorName != "" && item.AuthorEmail != "":
		q.add("author", item.AuthorEmail+" ("+item.AuthorName+")")
	case item.AuthorEmail != "":
		q.add("author", item.AuthorEmail)
	case item.AuthorName != "":
		q.add("dc:creator", item.AuthorName, Attr{Name: "xmlns:dc", Value: "http://purl.org/dc/elements/1.1/"})
	}
	if !item.Pubdate.IsZero() {
		q.add("pubDate", RFC2822Date(item.Pubdate))
	}
	if item.Comments != "" {
		q.add("comments", item.Comments)
	}
	if item.UniqueID != "" {
		var attrs []Attr
		if item.UniqueIDIsPermalink != nil {
			attrs = append(attrs, Attr{Name: "isPermaLink", Value: strconv.FormatBool(*item.UniqueIDIsPermalink)})
		}
		q.add("guid", item.UniqueID, attrs...)
	}
	if item.TTL != "" {
		q.add("ttl", item.TTL)
	}
	if len(item.Enclosures) > 1 {
		return errMultipleEnclosures
	}
	for _, e := range item.Enclosures {
		q.add("enclosure", "", Attr{Name: "url", Value: e.URL}, Attr{Name: "length", Value: e.Length},
			Attr{Name: "type", Value: e.MimeType})
	}
	for _, c := range item.Categories {
		q.add("category", c)
	}
	return q.err
}

// atomNS is the namespace of Atom.
const atomNS = "http://www.w3.org/2005/Atom"

// Atom1Feed is Atom 1.0, Django's Atom1Feed.
type Atom1Feed struct{}

// ContentType returns the content type of Atom.
func (Atom1Feed) ContentType() string { return "application/atom+xml; charset=utf-8" }

// WriteFeed writes the feed element with its elements and entries.
func (Atom1Feed) WriteFeed(h *Handler, feed *SyndicationFeed) error {
	format := feed.format()
	h.StartDocument()
	h.StartElement("feed", format.RootAttributes(feed)...)
	if err := format.AddRootElements(h, feed); err != nil {
		return err
	}
	for i := range feed.Items {
		item := &feed.Items[i]
		h.StartElement("entry", format.ItemAttributes(item)...)
		if err := format.AddItemElements(h, item); err != nil {
			return err
		}
		h.EndElement("entry")
	}
	h.EndElement("feed")
	return nil
}

// RootAttributes returns the namespace of Atom and the language of the
// feed as xml:lang.
func (Atom1Feed) RootAttributes(feed *SyndicationFeed) []Attr {
	attrs := []Attr{{Name: "xmlns", Value: atomNS}}
	if feed.Language != "" {
		attrs = append(attrs, Attr{Name: "xml:lang", Value: feed.Language})
	}
	return attrs
}

// AddRootElements writes the title, links, ID, update time, author,
// subtitle, categories and rights of the feed.
func (Atom1Feed) AddRootElements(h *Handler, feed *SyndicationFeed) error {
	q := quick{h: h}
	q.add("title", feed.Title)
	q.add("link", "", Attr{Name: "rel", Value: "alternate"}, Attr{Name: "href", Value: feed.Link})
	if feed.FeedURL != "" {
		q.add("link", "", Attr{Name: "rel", Value: "self"}, Attr{Name: "href", Value: feed.FeedURL})
	}
	q.add("id", feed.FeedGUID)
	q.add("updated", RFC3339Date(feed.LatestPostDate()))
	if feed.AuthorName != "" {
		writeAtomAuthor(&q, feed.AuthorName, feed.AuthorEmail, feed.AuthorLink)
	}
	if feed.Subtitle != "" {
		q.add("subtitle", feed.Subtitle)
	}
	for _, c := range feed.Categories {
		q.add("category", "", Attr{Name: "term", Value: c})
	}
	if feed.FeedCopyright != "" {
		q.add("rights", feed.FeedCopyright)
	}
	return q.err
}

// ItemAttributes returns no attributes for an entry element.
func (Atom1Feed) ItemAttributes(*Item) []Attr { return nil }

// AddItemElements writes the title, link, dates, author, ID, summary,
// enclosures, categories and rights of an entry.
func (Atom1Feed) AddItemElements(h *Handler, item *Item) error {
	q := quick{h: h}
	q.add("title", item.Title)
	q.add("link", "", Attr{Name: "href", Value: item.Link}, Attr{Name: "rel", Value: "alternate"})
	if !item.Pubdate.IsZero() {
		q.add("published", RFC3339Date(item.Pubdate))
	}
	if !item.Updateddate.IsZero() {
		q.add("updated", RFC3339Date(item.Updateddate))
	}
	if item.AuthorName != "" {
		writeAtomAuthor(&q, item.AuthorName, item.AuthorEmail, item.AuthorLink)
	}
	id := item.UniqueID
	if id == "" {
		id = GetTagURI(item.Link, item.Pubdate)
	}
	q.add("id", id)
	if item.Description != "" {
		q.add("summary", item.Description, Attr{Name: "type", Value: "html"})
	}
	for _, e := range item.Enclosures {
		q.add("link", "", Attr{Name: "rel", Value: "enclosure"}, Attr{Name: "href", Value: e.URL},
			Attr{Name: "length", Value: e.Length}, Attr{Name: "type", Value: e.MimeType})
	}
	for _, c := range item.Categories {
		q.add("category", "", Attr{Name: "term", Value: c})
	}
	if item.ItemCopyright != "" {
		q.add("rights", item.ItemCopyright)
	}
	return q.err
}

// writeAtomAuthor writes an author element with a name and, when given, an
// email and a URI.
func writeAtomAuthor(q *quick, name, email, link string) {
	q.h.StartElement("author")
	q.add("name", name)
	if email != "" {
		q.add("email", email)
	}
	if link != "" {
		q.add("uri", link)
	}
	q.h.EndElement("author")
}
