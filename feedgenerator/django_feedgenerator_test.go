package feedgenerator_test

import (
	"strings"
	"testing"
	"time"

	"github.com/oliverhaas/djangogo/djangotest"
	"github.com/oliverhaas/djangogo/feedgenerator"
)

// writeString returns the document of feed and fails the test on an error.
func writeString(t *testing.T, feed *feedgenerator.SyndicationFeed) string {
	t.Helper()
	doc, err := feed.WriteString()
	if err != nil {
		t.Fatalf("WriteString: %v", err)
	}
	return doc
}

// assertIn fails the test when doc does not hold want.
func assertIn(t *testing.T, doc, want string) {
	t.Helper()
	if !strings.Contains(doc, want) {
		t.Errorf("%q not in %s", want, doc)
	}
}

// assertNotIn fails the test when doc holds unwanted.
func assertNotIn(t *testing.T, doc, unwanted string) {
	t.Helper()
	if strings.Contains(doc, unwanted) {
		t.Errorf("%q in %s", unwanted, doc)
	}
}

// Ported from Django: tests/utils_tests/test_feedgenerator.py::FeedgeneratorTests.test_get_tag_uri
func TestGetTagURI(t *testing.T) {
	got := feedgenerator.GetTagURI("http://example.org/foo/bar#headline", time.Date(2004, 10, 25, 0, 0, 0, 0, time.UTC))
	djangotest.AssertEqual(t, got, "tag:example.org,2004-10-25:/foo/bar/headline")
}

// Ported from Django: tests/utils_tests/test_feedgenerator.py::FeedgeneratorTests.test_get_tag_uri_with_port
func TestGetTagURIWithPort(t *testing.T) {
	got := feedgenerator.GetTagURI("http://www.example.org:8000/2008/11/14/django#headline",
		time.Date(2008, 11, 14, 13, 37, 0, 0, time.UTC))
	djangotest.AssertEqual(t, got, "tag:www.example.org,2008-11-14:/2008/11/14/django/headline")
}

// Ported from Django: tests/utils_tests/test_feedgenerator.py::FeedgeneratorTests.test_rfc2822_date
// with a time in UTC: Go has no naive datetime, for which Django writes the
// offset -0000.
func TestRFC2822Date(t *testing.T) {
	got := feedgenerator.RFC2822Date(time.Date(2008, 11, 14, 13, 37, 0, 0, time.UTC))
	djangotest.AssertEqual(t, got, "Fri, 14 Nov 2008 13:37:00 +0000")
}

// Ported from Django: tests/utils_tests/test_feedgenerator.py::FeedgeneratorTests.test_rfc2822_date_with_timezone
func TestRFC2822DateWithTimezone(t *testing.T) {
	got := feedgenerator.RFC2822Date(time.Date(2008, 11, 14, 13, 37, 0, 0, time.FixedZone("", 60*60)))
	djangotest.AssertEqual(t, got, "Fri, 14 Nov 2008 13:37:00 +0100")
}

// Ported from Django: tests/utils_tests/test_feedgenerator.py::FeedgeneratorTests.test_rfc2822_date_without_time
// with midnight in UTC: Go has no date without a time and no naive
// datetime.
func TestRFC2822DateWithoutTime(t *testing.T) {
	got := feedgenerator.RFC2822Date(time.Date(2008, 11, 14, 0, 0, 0, 0, time.UTC))
	djangotest.AssertEqual(t, got, "Fri, 14 Nov 2008 00:00:00 +0000")
}

// Ported from Django: tests/utils_tests/test_feedgenerator.py::FeedgeneratorTests.test_rfc3339_date
// with a time in UTC: Go has no naive datetime, for which Django writes "Z".
// Django writes "+00:00" for an aware time in UTC, as here.
func TestRFC3339Date(t *testing.T) {
	got := feedgenerator.RFC3339Date(time.Date(2008, 11, 14, 13, 37, 0, 0, time.UTC))
	djangotest.AssertEqual(t, got, "2008-11-14T13:37:00+00:00")
}

// Ported from Django: tests/utils_tests/test_feedgenerator.py::FeedgeneratorTests.test_rfc3339_date_with_timezone
func TestRFC3339DateWithTimezone(t *testing.T) {
	got := feedgenerator.RFC3339Date(time.Date(2008, 11, 14, 13, 37, 0, 0, time.FixedZone("", 120*60)))
	djangotest.AssertEqual(t, got, "2008-11-14T13:37:00+02:00")
}

// Ported from Django: tests/utils_tests/test_feedgenerator.py::FeedgeneratorTests.test_rfc3339_date_without_time
// with midnight in UTC: Go has no date without a time and no naive
// datetime.
func TestRFC3339DateWithoutTime(t *testing.T) {
	got := feedgenerator.RFC3339Date(time.Date(2008, 11, 14, 0, 0, 0, 0, time.UTC))
	djangotest.AssertEqual(t, got, "2008-11-14T00:00:00+00:00")
}

// No Django test exists: Python's isoformat shows the microseconds of a
// time, and RFC3339Date does the same.
func TestRFC3339DateWithMicroseconds(t *testing.T) {
	got := feedgenerator.RFC3339Date(time.Date(2008, 11, 14, 13, 37, 0, 123456789, time.UTC))
	djangotest.AssertEqual(t, got, "2008-11-14T13:37:00.123456+00:00")
}

// Ported from Django: tests/utils_tests/test_feedgenerator.py::FeedgeneratorTests.test_atom1_mime_type
func TestAtom1MimeType(t *testing.T) {
	feed := feedgenerator.New(feedgenerator.Atom1Feed{}, feedgenerator.Feed{Title: "title", Link: "link", Description: "description"})
	djangotest.AssertEqual(t, feed.ContentType(), "application/atom+xml; charset=utf-8")
}

// Ported from Django: tests/utils_tests/test_feedgenerator.py::FeedgeneratorTests.test_rss_mime_type
func TestRSSMimeType(t *testing.T) {
	feed := feedgenerator.New(feedgenerator.Rss201rev2Feed{}, feedgenerator.Feed{Title: "title", Link: "link", Description: "description"})
	djangotest.AssertEqual(t, feed.ContentType(), "application/rss+xml; charset=utf-8")
}

// Ported from Django: tests/utils_tests/test_feedgenerator.py::FeedgeneratorTests.test_feed_without_feed_url_gets_rendered_without_atom_link
func TestFeedWithoutFeedURLGetsRenderedWithoutAtomLink(t *testing.T) {
	feed := feedgenerator.New(feedgenerator.Rss201rev2Feed{}, feedgenerator.Feed{Title: "title", Link: "/link/", Description: "descr"})
	djangotest.AssertEqual(t, feed.FeedURL, "")
	doc := writeString(t, feed)
	assertNotIn(t, doc, "<atom:link")
	assertNotIn(t, doc, `href="/feed/"`)
	assertNotIn(t, doc, `rel="self"`)
}

// Ported from Django: tests/utils_tests/test_feedgenerator.py::FeedgeneratorTests.test_feed_with_feed_url_gets_rendered_with_atom_link
func TestFeedWithFeedURLGetsRenderedWithAtomLink(t *testing.T) {
	feed := feedgenerator.New(feedgenerator.Rss201rev2Feed{},
		feedgenerator.Feed{Title: "title", Link: "/link/", Description: "descr", FeedURL: "/feed/"})
	djangotest.AssertEqual(t, feed.FeedURL, "/feed/")
	doc := writeString(t, feed)
	assertIn(t, doc, "<atom:link")
	assertIn(t, doc, `href="/feed/"`)
	assertIn(t, doc, `rel="self"`)
}

// Ported from Django: tests/utils_tests/test_feedgenerator.py::FeedgeneratorTests.test_atom_add_item
func TestAtomAddItem(t *testing.T) {
	// An item without any of the optional fields.
	feed := feedgenerator.New(feedgenerator.Atom1Feed{}, feedgenerator.Feed{Title: "title", Link: "/link/", Description: "descr"})
	feed.AddItem(feedgenerator.Item{Title: "item_title", Link: "item_link", Description: "item_description"})
	writeString(t, feed)
}

// Ported from Django: tests/utils_tests/test_feedgenerator.py::FeedgeneratorTests.test_deterministic_attribute_order
func TestDeterministicAttributeOrder(t *testing.T) {
	feed := feedgenerator.New(feedgenerator.Atom1Feed{}, feedgenerator.Feed{Title: "title", Link: "/link/", Description: "desc"})
	assertIn(t, writeString(t, feed), `href="/link/" rel="alternate"`)
}

// Ported from Django: tests/utils_tests/test_feedgenerator.py::FeedgeneratorTests.test_latest_post_date_returns_utc_time
// without USE_TZ: Go has no naive datetime, so the setting does not apply.
func TestLatestPostDateReturnsUTCTime(t *testing.T) {
	feed := feedgenerator.New(feedgenerator.Rss201rev2Feed{}, feedgenerator.Feed{Title: "title", Link: "link", Description: "description"})
	djangotest.AssertEqual(t, feed.LatestPostDate().Location(), time.UTC)
}

// Ported from Django: tests/utils_tests/test_feedgenerator.py::FeedgeneratorTests.test_stylesheet_keeps_lazy_urls
// for the string only: Go has no lazy object.
func TestStylesheetKeepsLazyURLs(t *testing.T) {
	djangotest.AssertEqual(t, feedgenerator.NewStylesheet("test.css").String(), `href="test.css" media="screen" type="text/css"`)
}

// Ported from Django: tests/utils_tests/test_feedgenerator.py::FeedgeneratorTests.test_stylesheet_attribute_escaping
func TestStylesheetAttributeEscaping(t *testing.T) {
	style := feedgenerator.Stylesheet{
		URL:      `http://example.com/style.css?foo="bar"&baz=<>`,
		MimeType: `text/css; charset="utf-8"`,
		Media:    `screen and (max-width: "600px")`,
	}
	djangotest.AssertEqual(t, style.String(),
		`href="http://example.com/style.css?foo=%22bar%22&amp;baz=%3C%3E" `+
			`media="screen and (max-width: &quot;600px&quot;)" `+
			`type="text/css; charset=&quot;utf-8&quot;"`)
}

// Ported from Django: tests/syndication_tests/tests.py::SyndicationFeedTest.test_feed_no_content_self_closing_tag
func TestFeedNoContentSelfClosingTag(t *testing.T) {
	tests := []struct {
		name   string
		format feedgenerator.Format
		tag    string
	}{
		{"Atom1Feed", feedgenerator.Atom1Feed{}, "link"},
		{"Rss201rev2Feed", feedgenerator.Rss201rev2Feed{}, "atom:link"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			feed := feedgenerator.New(tt.format, feedgenerator.Feed{
				Title:       "title",
				Link:        "https://example.com",
				Description: "self closing tags test",
				FeedURL:     "https://feed.url.com",
			})
			assertIn(t, writeString(t, feed), `<`+tt.tag+` href="https://feed.url.com" rel="self"/>`)
		})
	}
}

// Ported from Django: tests/syndication_tests/tests.py::SyndicationFeedTest.test_stylesheets_none
func TestStylesheetsNone(t *testing.T) {
	feed := feedgenerator.New(feedgenerator.Rss201rev2Feed{},
		feedgenerator.Feed{Title: "test", Link: "https://example.com", Description: "test"})
	assertNotIn(t, writeString(t, feed), "xml-stylesheet")
}

// Ported from Django: tests/syndication_tests/tests.py::SyndicationFeedTest.test_stylesheets
// with the paths that static() and reverse() return in Django's test as
// literal strings, and NewStylesheet for a plain string.
func TestStylesheets(t *testing.T) {
	tests := []struct {
		stylesheet feedgenerator.Stylesheet
		want       string
	}{
		// Plain strings.
		{feedgenerator.NewStylesheet("/test.xsl"), `href="/test.xsl" media="screen" type="text/xsl"`},
		{feedgenerator.NewStylesheet("/test.xslt"), `href="/test.xslt" media="screen" type="text/xsl"`},
		{feedgenerator.NewStylesheet("/test.css"), `href="/test.css" media="screen" type="text/css"`},
		{feedgenerator.NewStylesheet("/test"), `href="/test" media="screen"`},
		{
			feedgenerator.NewStylesheet("https://example.com/test.xsl"),
			`href="https://example.com/test.xsl" media="screen" type="text/xsl"`,
		},
		{
			feedgenerator.NewStylesheet("https://example.com/test.css"),
			`href="https://example.com/test.css" media="screen" type="text/css"`,
		},
		{feedgenerator.NewStylesheet("https://example.com/test"), `href="https://example.com/test" media="screen"`},
		{feedgenerator.NewStylesheet("/♥.xsl"), `href="/%E2%99%A5.xsl" media="screen" type="text/xsl"`},
		{
			feedgenerator.NewStylesheet("/static/stylesheet.xsl"),
			`href="/static/stylesheet.xsl" media="screen" type="text/xsl"`,
		},
		{
			feedgenerator.NewStylesheet("/static/stylesheet.css"),
			`href="/static/stylesheet.css" media="screen" type="text/css"`,
		},
		{feedgenerator.NewStylesheet("/static/stylesheet"), `href="/static/stylesheet" media="screen"`},
		{
			feedgenerator.NewStylesheet("/syndication/stylesheet.xsl"),
			`href="/syndication/stylesheet.xsl" media="screen" type="text/xsl"`,
		},
		// Stylesheet values.
		{feedgenerator.Stylesheet{URL: "/test.xsl", MimeType: "text/xsl", Media: "screen"}, `href="/test.xsl" media="screen" type="text/xsl"`},
		{feedgenerator.Stylesheet{URL: "/test.xsl", Media: "screen"}, `href="/test.xsl" media="screen"`},
		{feedgenerator.Stylesheet{URL: "/test.xsl", MimeType: "text/xsl"}, `href="/test.xsl" type="text/xsl"`},
		{feedgenerator.Stylesheet{URL: "/test.xsl"}, `href="/test.xsl"`},
		{feedgenerator.Stylesheet{URL: "/test.xsl", MimeType: "text/xml", Media: "screen"}, `href="/test.xsl" media="screen" type="text/xml"`},
	}
	for _, tt := range tests {
		t.Run(tt.want, func(t *testing.T) {
			feed := feedgenerator.New(feedgenerator.Rss201rev2Feed{}, feedgenerator.Feed{
				Title:       "test",
				Link:        "https://example.com",
				Description: "test",
				Stylesheets: []feedgenerator.Stylesheet{tt.stylesheet},
			})
			assertIn(t, writeString(t, feed), "<?xml-stylesheet "+tt.want+"?>")
		})
	}
}

// No Go counterpart: tests/syndication_tests/tests.py::SyndicationFeedTest.test_stylesheets_typeerror_if_str_or_stylesheet
// checks the type of the stylesheets argument at run time; Feed.Stylesheets
// is a slice of Stylesheet, so the compiler rejects a string.

// No Go counterpart: tests/syndication_tests/tests.py::SyndicationFeedTest.test_stylesheets_repr
// checks Python's repr of a Stylesheet.

// No Django test exists: a control character in a text fails the feed with
// ErrUnserializableContent, as in the XML serializer.
func TestFeedControlCharacter(t *testing.T) {
	feed := feedgenerator.New(feedgenerator.Rss201rev2Feed{},
		feedgenerator.Feed{Title: "a\x0bb", Link: "https://example.com", Description: "test"})
	_, err := feed.WriteString()
	djangotest.AssertErrorIs(t, err, feedgenerator.ErrUnserializableContent)
}

// No Django test exists: Rss201rev2Feed writes the elements of an item in
// Django's order, and RssUserland091Feed writes only the title, link and
// description.
func TestRSSItemElements(t *testing.T) {
	permalink := false
	item := feedgenerator.Item{
		Title:               "Title",
		Link:                "/blog/1/",
		Description:         "Desc",
		AuthorName:          "Sally Smith",
		AuthorEmail:         "test@example.com",
		Pubdate:             time.Date(2008, 11, 14, 13, 37, 0, 0, time.UTC),
		Comments:            "/blog/1/#comments",
		UniqueID:            "id-1",
		UniqueIDIsPermalink: &permalink,
		TTL:                 "600",
		Enclosures:          []feedgenerator.Enclosure{{URL: "http://example.com/a.png", Length: "0", MimeType: "image/png"}},
		Categories:          []string{"python", "django"},
	}
	data := feedgenerator.Feed{Title: "t", Link: "https://example.com", Description: "d", Language: "en"}

	rss2 := feedgenerator.New(feedgenerator.Rss201rev2Feed{}, data)
	rss2.AddItem(item)
	assertIn(t, writeString(t, rss2), `<item><title>Title</title><link>/blog/1/</link><description>Desc</description>`+
		`<author>test@example.com (Sally Smith)</author><pubDate>Fri, 14 Nov 2008 13:37:00 +0000</pubDate>`+
		`<comments>/blog/1/#comments</comments><guid isPermaLink="false">id-1</guid><ttl>600</ttl>`+
		`<enclosure length="0" type="image/png" url="http://example.com/a.png"/>`+
		`<category>python</category><category>django</category></item>`)

	rss091 := feedgenerator.New(feedgenerator.RssUserland091Feed{}, data)
	rss091.AddItem(item)
	doc := writeString(t, rss091)
	assertIn(t, doc, `<rss version="0.91" xmlns:atom="http://www.w3.org/2005/Atom">`)
	assertIn(t, doc, `<item><title>Title</title><link>/blog/1/</link><description>Desc</description></item>`)
}

// No Django test exists: an RSS item with more than one enclosure is an
// error, while Atom writes each one.
func TestMultipleEnclosures(t *testing.T) {
	item := feedgenerator.Item{Title: "Title", Link: "/blog/1/", Enclosures: []feedgenerator.Enclosure{
		{URL: "http://example.com/a.png", Length: "0", MimeType: "image/png"},
		{URL: "http://example.com/b.png", Length: "0", MimeType: "image/png"},
	}}
	data := feedgenerator.Feed{Title: "t", Link: "https://example.com", Description: "d"}

	rss := feedgenerator.New(feedgenerator.Rss201rev2Feed{}, data)
	rss.AddItem(item)
	if _, err := rss.WriteString(); err == nil || !strings.Contains(err.Error(), "RSS feed items may only have one enclosure") {
		t.Errorf("got error %v, want the one-enclosure error", err)
	}

	atom := feedgenerator.New(feedgenerator.Atom1Feed{}, data)
	atom.AddItem(item)
	doc := writeString(t, atom)
	assertIn(t, doc, `<link href="http://example.com/a.png" length="0" rel="enclosure" type="image/png"/>`)
	assertIn(t, doc, `<link href="http://example.com/b.png" length="0" rel="enclosure" type="image/png"/>`)
}

// customAtomFeed adds an attribute and an element to the feed and to every
// entry, as Django's MyCustomAtom1Feed in tests/syndication_tests/feeds.py.
type customAtomFeed struct{ feedgenerator.Atom1Feed }

// RootAttributes adds the attribute django="rocks".
func (f customAtomFeed) RootAttributes(feed *feedgenerator.SyndicationFeed) []feedgenerator.Attr {
	return append(f.Atom1Feed.RootAttributes(feed), feedgenerator.Attr{Name: "django", Value: "rocks"})
}

// AddRootElements adds the element spam.
func (f customAtomFeed) AddRootElements(h *feedgenerator.Handler, feed *feedgenerator.SyndicationFeed) error {
	if err := f.Atom1Feed.AddRootElements(h, feed); err != nil {
		return err
	}
	return h.AddQuickElement("spam", "eggs")
}

// ItemAttributes adds the attribute bacon="yum".
func (f customAtomFeed) ItemAttributes(item *feedgenerator.Item) []feedgenerator.Attr {
	return append(f.Atom1Feed.ItemAttributes(item), feedgenerator.Attr{Name: "bacon", Value: "yum"})
}

// AddItemElements adds the element ministry.
func (f customAtomFeed) AddItemElements(h *feedgenerator.Handler, item *feedgenerator.Item) error {
	if err := f.Atom1Feed.AddItemElements(h, item); err != nil {
		return err
	}
	return h.AddQuickElement("ministry", "silly walks")
}

// No Django test exists at this level: a format that embeds Atom1Feed and
// replaces its hooks changes the document, as a subclass in Django does.
// tests/syndication_tests/tests.py::SyndicationFeedTest.test_custom_feed_generator
// checks the same through the feed view.
func TestCustomFormat(t *testing.T) {
	feed := feedgenerator.New(customAtomFeed{}, feedgenerator.Feed{Title: "t", Link: "https://example.com", Description: "d"})
	feed.AddItem(feedgenerator.Item{Title: "Title", Link: "/blog/1/"})
	doc := writeString(t, feed)
	assertIn(t, doc, `<feed django="rocks" xmlns="http://www.w3.org/2005/Atom">`)
	assertIn(t, doc, `<spam>eggs</spam>`)
	assertIn(t, doc, `<entry bacon="yum">`)
	assertIn(t, doc, `<ministry>silly walks</ministry></entry>`)
}
