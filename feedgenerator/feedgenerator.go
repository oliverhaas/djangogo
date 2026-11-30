// Package feedgenerator writes RSS and Atom feeds, the counterpart of
// django.utils.feedgenerator. The syndication package builds its feeds with
// it; it also works alone:
//
//	feed := feedgenerator.New(feedgenerator.Rss201rev2Feed{}, feedgenerator.Feed{
//		Title:       "Poynter E-Media Tidbits",
//		Link:        "http://www.poynter.org/column.asp?id=31",
//		Description: "A group blog by the sharpest minds in online journalism.",
//		Language:    "en",
//	})
//	feed.AddItem(feedgenerator.Item{
//		Title:       "Hello",
//		Link:        "http://www.holovaty.com/test/",
//		Description: "Testing.",
//	})
//	err := feed.Write(w)
//
// # Mapping from Django
//
//	SyndicationFeed(title, link, ...)  feedgenerator.New(format, Feed{...})
//	feed.add_item(...)                 feed.AddItem(Item{...})
//	feed.feed                          feed.Feed
//	feed.items                         feed.Items
//	feed.write(outfile, "utf-8")       feed.Write(w)
//	feed.writeString("utf-8")          feed.WriteString()
//	feed.content_type                  feed.ContentType()
//	feed.latest_post_date()            feed.LatestPostDate()
//	Rss201rev2Feed, Atom1Feed, ...     the Format values of the same names
//	DefaultFeed                        DefaultFeed
//	**kwargs of the feed and items     Feed.Extra, Item.Extra
//
// A format of its own embeds one of the formats and replaces the hooks
// RootAttributes, AddRootElements, ItemAttributes and AddItemElements, as a
// subclass of Django's formats overrides root_attributes, add_root_elements,
// item_attributes and add_item_elements.
//
// # Differences from Django
//
// An empty string stands for Django's None: an empty Language, AuthorName
// or Description of an item leaves the element out. A zero time.Time is no
// date. A Go time always has a zone, so there is no naive datetime: the
// dates show the offset of their zone.
package feedgenerator

import (
	"fmt"
	"io"
	"mime"
	"net/url"
	"path"
	"strings"
	"time"

	"github.com/oliverhaas/djangogo/internal/iri"
	"github.com/oliverhaas/djangogo/internal/xmlutil"
)

// Handler writes the XML of a feed, Django's SimplerXMLGenerator. The hooks
// of a format add their elements with it.
type Handler = xmlutil.Generator

// Attr is an attribute of an element.
type Attr = xmlutil.Attr

// ErrUnserializableContent is the error of a text that holds a control
// character, which XML 1.0 does not allow.
var ErrUnserializableContent = xmlutil.ErrUnserializableContent

// Feed is the data of a feed, the feed dict of Django's SyndicationFeed.
// An empty field leaves its element out, except Title, Link and
// Description, which every feed has.
type Feed struct {
	// Title is the title of the feed.
	Title string
	// Link is the URL of the web page of the feed.
	Link string
	// Description describes the feed.
	Description string
	// Language is the language code of the feed, such as "en".
	Language string
	// AuthorEmail is the email address of the author.
	AuthorEmail string
	// AuthorName is the name of the author.
	AuthorName string
	// AuthorLink is the URL of the author.
	AuthorLink string
	// Subtitle is the subtitle of an Atom feed.
	Subtitle string
	// Categories are the categories of the feed.
	Categories []string
	// FeedURL is the URL of the feed itself.
	FeedURL string
	// FeedCopyright is the copyright notice.
	FeedCopyright string
	// FeedGUID is the ID of an Atom feed. Empty means Link.
	FeedGUID string
	// TTL is how many minutes a reader caches the feed.
	TTL string
	// Stylesheets are the stylesheets of an RSS feed.
	Stylesheets []Stylesheet
	// Extra holds more data for a format of its own, Django's **kwargs.
	Extra map[string]any
}

// Item is an item of a feed, the dict of Django's SyndicationFeed.add_item.
// Title and Link are always written; an empty field leaves its element out.
type Item struct {
	// Title is the title of the item.
	Title string
	// Link is the URL of the item.
	Link string
	// Description describes the item.
	Description string
	// AuthorEmail is the email address of the author.
	AuthorEmail string
	// AuthorName is the name of the author.
	AuthorName string
	// AuthorLink is the URL of the author.
	AuthorLink string
	// Pubdate is the time the item was published.
	Pubdate time.Time
	// Updateddate is the time the item last changed.
	Updateddate time.Time
	// Comments is the URL of the comments of the item.
	Comments string
	// UniqueID is the GUID of the item. An Atom item without one gets a tag
	// URI from its link and its Pubdate.
	UniqueID string
	// UniqueIDIsPermalink, when set, writes the isPermaLink attribute of
	// the RSS guid.
	UniqueIDIsPermalink *bool
	// Categories are the categories of the item.
	Categories []string
	// ItemCopyright is the copyright notice of an Atom item.
	ItemCopyright string
	// TTL is how many minutes a reader caches the item.
	TTL string
	// Enclosures are the media files of the item. An RSS item has one at
	// most.
	Enclosures []Enclosure
	// Extra holds more data for a format of its own, Django's **kwargs.
	Extra map[string]any
}

// Enclosure is a media file of an item, Django's Enclosure.
type Enclosure struct {
	// URL is the URL of the file.
	URL string
	// Length is the size of the file in bytes.
	Length string
	// MimeType is the MIME type of the file.
	MimeType string
}

// Format writes a feed in one syndication format: Rss201rev2Feed,
// RssUserland091Feed, Atom1Feed or a format that embeds one of them.
type Format interface {
	// ContentType returns the content type of the feed.
	ContentType() string
	// WriteFeed writes the document. It calls the hooks below through
	// feed.Format, so that the hooks of an embedding format apply.
	WriteFeed(h *Handler, feed *SyndicationFeed) error
	// RootAttributes returns the attributes of the feed or channel element.
	RootAttributes(feed *SyndicationFeed) []Attr
	// AddRootElements writes the elements of the feed or channel element
	// before the items.
	AddRootElements(h *Handler, feed *SyndicationFeed) error
	// ItemAttributes returns the attributes of an item or entry element.
	ItemAttributes(item *Item) []Attr
	// AddItemElements writes the elements of an item or entry element.
	AddItemElements(h *Handler, item *Item) error
}

// DefaultFeed is the format of Django's DefaultFeed, RSS 2.0.
var DefaultFeed Format = Rss201rev2Feed{}

// SyndicationFeed is a feed with its items, Django's SyndicationFeed.
type SyndicationFeed struct {
	// Feed is the data of the feed.
	Feed
	// Items are the items, in order.
	Items []Item
	// Format writes the feed. Nil means DefaultFeed.
	Format Format
}

// New returns a feed of format with the data of feed. It turns the URLs of
// feed into URIs, as Django's iri_to_uri does, and sets the empty FeedGUID
// to the link.
func New(format Format, feed Feed) *SyndicationFeed {
	feed.Link = iri.ToURI(feed.Link)
	feed.AuthorLink = iri.ToURI(feed.AuthorLink)
	feed.FeedURL = iri.ToURI(feed.FeedURL)
	if feed.FeedGUID == "" {
		feed.FeedGUID = feed.Link
	}
	return &SyndicationFeed{Feed: feed, Format: format}
}

// AddItem adds an item. It turns the URLs of item into URIs, as Django's
// iri_to_uri does.
func (f *SyndicationFeed) AddItem(item Item) {
	item.Link = iri.ToURI(item.Link)
	item.AuthorLink = iri.ToURI(item.AuthorLink)
	if len(item.Enclosures) > 0 {
		enclosures := make([]Enclosure, len(item.Enclosures))
		for i, e := range item.Enclosures {
			e.URL = iri.ToURI(e.URL)
			enclosures[i] = e
		}
		item.Enclosures = enclosures
	}
	f.Items = append(f.Items, item)
}

// NumItems returns the number of items.
func (f *SyndicationFeed) NumItems() int { return len(f.Items) }

// format returns the format of the feed.
func (f *SyndicationFeed) format() Format {
	if f.Format == nil {
		return DefaultFeed
	}
	return f.Format
}

// ContentType returns the content type of the format.
func (f *SyndicationFeed) ContentType() string { return f.format().ContentType() }

// WriteString returns the feed as a UTF-8 document.
func (f *SyndicationFeed) WriteString() (string, error) {
	h := &Handler{ShortEmptyElements: true}
	if err := f.format().WriteFeed(h, f); err != nil {
		return "", err
	}
	return h.String(), nil
}

// Write writes the feed to w as a UTF-8 document. Nothing is written when
// the feed fails, such as on a control character in a text.
func (f *SyndicationFeed) Write(w io.Writer) error {
	s, err := f.WriteString()
	if err != nil {
		return err
	}
	_, err = io.WriteString(w, s)
	return err
}

// LatestPostDate returns the latest Pubdate or Updateddate of the items, or
// the current time in UTC when no item has a date.
func (f *SyndicationFeed) LatestPostDate() time.Time {
	var latest time.Time
	for _, item := range f.Items {
		for _, t := range [...]time.Time{item.Updateddate, item.Pubdate} {
			if !t.IsZero() && (latest.IsZero() || t.After(latest)) {
				latest = t
			}
		}
	}
	if latest.IsZero() {
		return time.Now().UTC()
	}
	return latest
}

// RFC2822Date formats t for RSS, such as "Fri, 14 Nov 2008 13:37:00 +0100",
// Django's rfc2822_date.
func RFC2822Date(t time.Time) string {
	return t.Format("Mon, 02 Jan 2006 15:04:05 -0700")
}

// RFC3339Date formats t for Atom, such as "2008-11-14T13:37:00+02:00",
// Django's rfc3339_date. Microseconds show when they are not zero, as in
// Python's isoformat.
func RFC3339Date(t time.Time) string {
	if t.Nanosecond()/1000 != 0 {
		return t.Format("2006-01-02T15:04:05.000000-07:00")
	}
	return t.Format("2006-01-02T15:04:05-07:00")
}

// GetTagURI returns the tag URI of the item at link published at date, the
// default ID of an Atom entry, Django's get_tag_uri. A zero date leaves the
// date out.
func GetTagURI(link string, date time.Time) string {
	var host, urlPath, fragment string
	if u, err := url.Parse(link); err == nil {
		host = strings.ToLower(u.Hostname())
		urlPath = u.EscapedPath()
		fragment = u.EscapedFragment()
	}
	d := ""
	if !date.IsZero() {
		d = "," + date.Format("2006-01-02")
	}
	return fmt.Sprintf("tag:%s%s:%s/%s", host, d, urlPath, fragment)
}

// Stylesheet is a stylesheet of an RSS feed, Django's Stylesheet. The feed
// links it with an xml-stylesheet processing instruction. An empty MimeType
// or Media leaves its attribute out; NewStylesheet fills them in.
type Stylesheet struct {
	// URL is the URL of the stylesheet.
	URL string
	// MimeType is the type of the stylesheet, such as "text/xsl".
	MimeType string
	// Media is the media of the stylesheet, such as "screen".
	Media string
}

// NewStylesheet returns the stylesheet at url with the media "screen" and
// the type that the extension of url gives: "text/xsl" for .xsl and .xslt
// files, as browsers expect, else the system's MIME type of the extension.
func NewStylesheet(url string) Stylesheet {
	return Stylesheet{URL: url, MimeType: guessStylesheetMimeType(iri.ToURI(url)), Media: "screen"}
}

// guessStylesheetMimeType returns the MIME type of the stylesheet at uri
// without parameters, or "" for an unknown extension.
func guessStylesheetMimeType(uri string) string {
	p := uri
	if u, err := url.Parse(uri); err == nil {
		p = u.Path
	}
	ext := strings.ToLower(path.Ext(p))
	switch ext {
	case "":
		return ""
	case ".xsl", ".xslt":
		return "text/xsl"
	}
	t, _, _ := strings.Cut(mime.TypeByExtension(ext), ";")
	return strings.TrimSpace(t)
}

// htmlEscaper escapes an attribute value as Django's escape() does.
var htmlEscaper = strings.NewReplacer("&", "&amp;", "<", "&lt;", ">", "&gt;", `"`, "&quot;", "'", "&#x27;")

// String returns the attributes of the processing instruction, such as
// `href="/feed.xsl" media="screen" type="text/xsl"`, with the URL turned
// into a URI.
func (s Stylesheet) String() string {
	attrs := []string{`href="` + htmlEscaper.Replace(iri.ToURI(s.URL)) + `"`}
	if s.Media != "" {
		attrs = append(attrs, `media="`+htmlEscaper.Replace(s.Media)+`"`)
	}
	if s.MimeType != "" {
		attrs = append(attrs, `type="`+htmlEscaper.Replace(s.MimeType)+`"`)
	}
	return strings.Join(attrs, " ")
}
