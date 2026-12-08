package syndication_test

import (
	"context"
	"encoding/xml"
	"errors"
	"fmt"
	"io"
	"maps"
	"net/http"
	"net/http/httptest"
	"slices"
	"strconv"
	"strings"
	"testing"
	"testing/fstest"
	"time"

	"github.com/oliverhaas/djangogo/contrib/sites"
	"github.com/oliverhaas/djangogo/contrib/syndication"
	"github.com/oliverhaas/djangogo/djangotest"
	"github.com/oliverhaas/djangogo/feedgenerator"
	"github.com/oliverhaas/djangogo/orm"
	"github.com/oliverhaas/djangogo/templates"
	"github.com/oliverhaas/djangogo/urls"
	"github.com/oliverhaas/djangogo/views"
)

// Entry is the model Entry of tests/syndication_tests/models.py.
type Entry struct {
	ID        int64
	Title     string `orm:"max_length=200"`
	Updated   time.Time
	Published time.Time
}

// Meta orders the entries by their update time.
func (Entry) Meta() orm.Meta { return orm.Meta{Ordering: []string{"updated"}} }

// String returns the title.
func (e Entry) String() string { return e.Title }

// GetAbsoluteURL returns "/blog/<id>/".
func (e Entry) GetAbsoluteURL() string { return fmt.Sprintf("/blog/%d/", e.ID) }

// Article is the model Article of tests/syndication_tests/models.py. It has
// no GetAbsoluteURL.
type Article struct {
	ID        int64
	Title     string        `orm:"max_length=200"`
	Entry     orm.FK[Entry] `orm:"on_delete=cascade"`
	Updated   time.Time
	Published time.Time
}

// Meta orders the articles by their update time.
func (Article) Meta() orm.Meta { return orm.Meta{Ordering: []string{"updated"}} }

// testTemplates are the templates of tests/syndication_tests/templates.
var testTemplates = fstest.MapFS{
	"syndication/title.html":               {Data: []byte("Title in your templates: {{ obj }}\n")},
	"syndication/description.html":         {Data: []byte("Description in your templates: {{ obj }}\n")},
	"syndication/title_context.html":       {Data: []byte("{{ obj }} (foo is {{ foo }})\n")},
	"syndication/description_context.html": {Data: []byte("{{ obj }} (foo is {{ foo }})\n")},
}

// testEngine renders the templates of the tests.
var testEngine = templates.New(templates.FSSource("syndication_tests", testTemplates))

// feedEnv is the setup of Django's FeedTestCase: the entries e1 to e5, the
// article a1, the example.com site and the URLconf syndication_tests.urls.
type feedEnv struct {
	db                 *orm.DB
	manager            sites.Manager
	router             *urls.Router
	e1, e2, e3, e4, e5 Entry
	a1                 Article
}

// client returns a test client of the URLconf with the sites framework.
func (e *feedEnv) client(t *testing.T) *djangotest.Client {
	t.Helper()
	return djangotest.NewClient(t, sites.Middleware(e.manager)(e.router))
}

// utc returns the time in UTC, a naive datetime of Django's tests.
func utc(year int, month time.Month, day, hour, minute, sec int) time.Time {
	return time.Date(year, month, day, hour, minute, sec, 0, time.UTC)
}

// feedTests runs fn on each database with the setup of FeedTestCase.
func feedTests(t *testing.T, fn func(t *testing.T, e *feedEnv)) {
	t.Helper()
	models := []any{djangotest.App("syndication_tests", &sites.Site{}, &Entry{}, &Article{})}
	djangotest.EachDB(t, models, func(t *testing.T, db *orm.DB) {
		ctx := t.Context()
		if err := sites.CreateDefaultSite(ctx, db, sites.DefaultSiteOptions{}); err != nil {
			t.Fatal(err)
		}
		e := &feedEnv{db: db, manager: sites.Manager{DB: db, SiteID: 1}}
		e.manager.ClearCache()
		t.Cleanup(e.manager.ClearCache)
		entries := []*Entry{&e.e1, &e.e2, &e.e3, &e.e4, &e.e5}
		data := []Entry{
			{Title: "My first entry", Updated: utc(1980, 1, 1, 12, 30, 0), Published: utc(1986, 9, 25, 20, 15, 0)},
			{Title: "My second entry", Updated: utc(2008, 1, 2, 12, 30, 0), Published: utc(2006, 3, 17, 18, 0, 0)},
			{Title: "My third entry", Updated: utc(2008, 1, 2, 13, 30, 0), Published: utc(2005, 6, 14, 10, 45, 0)},
			{Title: "A & B < C > D", Updated: utc(2008, 1, 3, 13, 30, 0), Published: utc(2005, 11, 25, 12, 11, 23)},
			{Title: "My last entry", Updated: utc(2013, 1, 20, 0, 0, 0), Published: utc(2013, 3, 25, 20, 0, 0)},
		}
		for i, entry := range entries {
			*entry = data[i]
			if err := orm.Query[Entry](db).Create(ctx, entry); err != nil {
				t.Fatal(err)
			}
		}
		e.a1 = Article{Title: "My first article", Updated: utc(1986, 11, 21, 9, 12, 18), Published: utc(1986, 10, 21, 9, 12, 18)}
		e.a1.Entry.SetPK(e.e1.ID)
		if err := orm.Query[Article](db).Create(ctx, &e.a1); err != nil {
			t.Fatal(err)
		}
		router, err := urls.NewRouterChecked(e.routes()...)
		if err != nil {
			t.Fatal(err)
		}
		e.router = router
		fn(t, e)
	})
}

// rss2Channel is the channel of TestRss2Feed.
var rss2Channel = feedgenerator.Feed{
	Title:         "My blog",
	Description:   "A more thorough description of my blog.",
	Link:          "/blog/",
	FeedGUID:      "/foo/bar/1234",
	AuthorName:    "Sally Smith",
	AuthorEmail:   "test@example.com",
	AuthorLink:    "http://www.example.com/",
	Categories:    []string{"python", "django"},
	FeedCopyright: "Copyright (c) 2007, Sally Smith",
	TTL:           "600",
}

// channelOf returns a Channel function that returns ch.
func channelOf[O any](ch feedgenerator.Feed) func(context.Context, O) (feedgenerator.Feed, error) {
	return func(context.Context, O) (feedgenerator.Feed, error) { return ch, nil }
}

// rss2Item returns the item of TestRss2Feed for an entry.
func rss2Item(_ context.Context, e Entry) (feedgenerator.Item, error) {
	return feedgenerator.Item{
		Description:   "Overridden description: " + e.String(),
		Pubdate:       e.Published,
		Updateddate:   e.Updated,
		Comments:      e.GetAbsoluteURL() + "comments",
		AuthorName:    "Sally Smith",
		AuthorEmail:   "test@example.com",
		AuthorLink:    "http://www.example.com/",
		Categories:    []string{"python", "testing"},
		ItemCopyright: "Copyright (c) 2007, Sally Smith",
	}, nil
}

// itemWith returns an Item function that changes the item of TestRss2Feed
// with change.
func itemWith(change func(e Entry, item *feedgenerator.Item)) func(context.Context, Entry) (feedgenerator.Item, error) {
	return func(ctx context.Context, e Entry) (feedgenerator.Item, error) {
		item, err := rss2Item(ctx, e)
		change(e, &item)
		return item, err
	}
}

// rss2Feed returns TestRss2Feed.
func (e *feedEnv) rss2Feed() syndication.Feed[any, Entry] {
	return syndication.Feed[any, Entry]{
		Engine:  testEngine,
		Channel: channelOf[any](rss2Channel),
		Items: func(ctx context.Context, _ any) ([]Entry, error) {
			return orm.Query[Entry](e.db).All(ctx)
		},
		Item: rss2Item,
	}
}

// atomFeed returns TestAtomFeed.
func (e *feedEnv) atomFeed() syndication.Feed[any, Entry] {
	f := e.rss2Feed()
	f.FeedType = feedgenerator.Atom1Feed{}
	ch := rss2Channel
	ch.Subtitle = rss2Channel.Description
	f.Channel = channelOf[any](ch)
	return f
}

// twoEnclosures are the enclosures of TestMultipleEnclosureRSSFeed.
var twoEnclosures = []feedgenerator.Enclosure{
	{URL: "http://example.com/hello.png", Length: "0", MimeType: "image/png"},
	{URL: "http://example.com/goodbye.png", Length: "0", MimeType: "image/png"},
}

// oneEnclosure is the enclosure of TestSingleEnclosureRSSFeed.
var oneEnclosure = []feedgenerator.Enclosure{{URL: "http://example.com", Length: "0", MimeType: "image/png"}}

// customAtomFeed is MyCustomAtom1Feed: it adds an attribute and an element
// to the feed and to every entry.
type customAtomFeed struct{ feedgenerator.Atom1Feed }

// RootAttributes adds django="rocks".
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

// ItemAttributes adds bacon="yum".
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

// routes returns the URLconf of syndication_tests.urls with the feeds of
// syndication_tests.feeds.
func (e *feedEnv) routes() []urls.Route {
	permalinkTrue := e.rss2Feed()
	permalinkTrue.Item = itemWith(func(_ Entry, item *feedgenerator.Item) {
		v := true
		item.UniqueIDIsPermalink = &v
	})
	permalinkFalse := e.rss2Feed()
	permalinkFalse.Item = itemWith(func(entry Entry, item *feedgenerator.Item) {
		v := false
		item.UniqueID = strconv.FormatInt(entry.ID, 10)
		item.UniqueIDIsPermalink = &v
	})
	rss091 := e.rss2Feed()
	rss091.FeedType = feedgenerator.RssUserland091Feed{}
	noPubdate := syndication.Feed[any, Entry]{
		Channel: channelOf[any](feedgenerator.Feed{Title: "Test feed", Link: "/feed/"}),
		Items:   e.rss2Feed().Items,
	}
	latest := e.atomFeed()
	latest.Items = func(ctx context.Context, _ any) ([]Entry, error) {
		return orm.Query[Entry](e.db).Exclude("title", "My last entry").All(ctx)
	}
	custom := e.atomFeed()
	custom.FeedType = customAtomFeed{}
	language := e.rss2Feed()
	languageChannel := rss2Channel
	languageChannel.Language = "de"
	language.Channel = channelOf[any](languageChannel)
	awareDates := e.atomFeed()
	awareDates.Item = itemWith(func(entry Entry, item *feedgenerator.Item) {
		// A weird offset, so that the test knows that it gets this one.
		p := entry.Published.UTC()
		item.Pubdate = time.Date(p.Year(), p.Month(), p.Day(), p.Hour(), p.Minute(), p.Second(), 0, time.FixedZone("", 42*60))
	})
	feedURL := e.atomFeed()
	feedURLChannel := rss2Channel
	feedURLChannel.Subtitle = rss2Channel.Description
	feedURLChannel.FeedURL = "http://example.com/customfeedurl/"
	feedURL.Channel = channelOf[any](feedURLChannel)
	articles := syndication.Feed[any, Article]{
		Channel: channelOf[any](rss2Channel),
		Items: func(ctx context.Context, _ any) ([]Article, error) {
			return orm.Query[Article](e.db).All(ctx)
		},
	}
	template := e.rss2Feed()
	template.TitleTemplate = "syndication/title.html"
	template.DescriptionTemplate = "syndication/description.html"
	templateContext := e.rss2Feed()
	templateContext.TitleTemplate = "syndication/title_context.html"
	templateContext.DescriptionTemplate = "syndication/description_context.html"
	templateContext.ContextData = func(Entry, sites.Current, any, *http.Request) map[string]any {
		return map[string]any{"foo": "bar"}
	}
	stylesheet := e.rss2Feed()
	stylesheetChannel := rss2Channel
	stylesheetChannel.Stylesheets = []feedgenerator.Stylesheet{
		feedgenerator.NewStylesheet("/stylesheet1.xsl"),
		feedgenerator.NewStylesheet("/stylesheet2.xsl"),
	}
	stylesheet.Channel = channelOf[any](stylesheetChannel)
	withEnclosures := func(f syndication.Feed[any, Entry], enclosures []feedgenerator.Enclosure) syndication.Feed[any, Entry] {
		f.Item = itemWith(func(_ Entry, item *feedgenerator.Item) { item.Enclosures = enclosures })
		return f
	}

	return []urls.Route{
		urls.Path("syndication/rss2/", e.rss2Feed(), ""),
		urls.Path("syndication/rss2/articles/<int:entry_id>/", e.getObjectFeed(), ""),
		urls.Path("syndication/rss2/guid_ispermalink_true/", permalinkTrue, ""),
		urls.Path("syndication/rss2/guid_ispermalink_false/", permalinkFalse, ""),
		urls.Path("syndication/rss091/", rss091, ""),
		urls.Path("syndication/no_pubdate/", noPubdate, ""),
		urls.Path("syndication/atom/", e.atomFeed(), ""),
		urls.Path("syndication/latest/", latest, ""),
		urls.Path("syndication/custom/", custom, ""),
		urls.Path("syndication/language/", language, ""),
		urls.Path("syndication/naive-dates/", e.atomFeed(), ""),
		urls.Path("syndication/aware-dates/", awareDates, ""),
		urls.Path("syndication/feedurl/", feedURL, ""),
		urls.Path("syndication/articles/", articles, ""),
		urls.Path("syndication/template/", template, ""),
		urls.Path("syndication/template_context/", templateContext, ""),
		urls.Path("syndication/stylesheet/", stylesheet, ""),
		urls.Path("syndication/rss2/single-enclosure/", withEnclosures(e.rss2Feed(), oneEnclosure), ""),
		urls.Path("syndication/rss2/multiple-enclosure/", withEnclosures(e.rss2Feed(), twoEnclosures), ""),
		urls.Path("syndication/atom/single-enclosure/", withEnclosures(e.atomFeed(), oneEnclosure), ""),
		urls.Path("syndication/atom/multiple-enclosure/", withEnclosures(e.atomFeed(), twoEnclosures), ""),
	}
}

// getObjectFeed returns TestGetObjectFeed: the articles of an entry.
func (e *feedEnv) getObjectFeed() syndication.Feed[Entry, Article] {
	link := func(a Article) string { return fmt.Sprintf("/blog/%d/article/%d/", a.Entry.PK(), a.ID) }
	return syndication.Feed[Entry, Article]{
		GetObject: func(r *http.Request) (Entry, error) {
			id, _ := urls.IntParam(r, "entry_id")
			return orm.Query[Entry](e.db).Get(r.Context(), "id", id)
		},
		Channel: channelOf[Entry](rss2Channel),
		Items: func(ctx context.Context, obj Entry) ([]Article, error) {
			return orm.Query[Article](e.db).Filter("entry", obj.ID).All(ctx)
		},
		Item: func(_ context.Context, a Article) (feedgenerator.Item, error) {
			return feedgenerator.Item{
				Title:         "Title: " + a.Title,
				Link:          link(a),
				Description:   "Article description: " + a.Title,
				Pubdate:       a.Published,
				Updateddate:   a.Updated,
				Comments:      link(a) + "comments",
				AuthorName:    "Sally Smith",
				AuthorEmail:   "test@example.com",
				AuthorLink:    "http://www.example.com/",
				Categories:    []string{"python", "testing"},
				ItemCopyright: "Copyright (c) 2007, Sally Smith",
			}, nil
		},
	}
}

// node is an element of a parsed document, a minidom Element. Its name keeps
// the prefix, such as "atom:link".
type node struct {
	name     string
	attrs    map[string]string
	children []*node
	text     strings.Builder
}

// attr returns the value of the attribute name, and false without one.
func (n *node) attr(name string) (string, bool) {
	v, ok := n.attrs[name]
	return v, ok
}

// document is a parsed document: the processing instructions before the
// root element, without the XML declaration, and the root element.
type document struct {
	instructions []xml.ProcInst
	root         *node
}

// parse parses the body of a response as minidom.parseString does.
func parse(t *testing.T, resp *djangotest.Response) *document {
	t.Helper()
	djangotest.AssertStatus(t, resp, http.StatusOK)
	doc := &document{}
	var stack []*node
	dec := xml.NewDecoder(strings.NewReader(resp.Content()))
	for {
		tok, err := dec.RawToken()
		if errors.Is(err, io.EOF) {
			break
		}
		if err != nil {
			t.Fatalf("parse %s: %v", resp.Content(), err)
		}
		switch tok := tok.(type) {
		case xml.ProcInst:
			if tok.Target != "xml" && doc.root == nil {
				doc.instructions = append(doc.instructions, tok.Copy())
			}
		case xml.StartElement:
			n := &node{name: qualified(tok.Name), attrs: map[string]string{}}
			for _, a := range tok.Attr {
				n.attrs[qualified(a.Name)] = a.Value
			}
			if len(stack) > 0 {
				parent := stack[len(stack)-1]
				parent.children = append(parent.children, n)
			} else {
				doc.root = n
			}
			stack = append(stack, n)
		case xml.EndElement:
			stack = stack[:len(stack)-1]
		case xml.CharData:
			if len(stack) > 0 {
				stack[len(stack)-1].text.Write(tok)
			}
		}
	}
	if doc.root == nil {
		t.Fatalf("no root element in %s", resp.Content())
	}
	return doc
}

// qualified returns the name with its prefix, as minidom's nodeName.
func qualified(name xml.Name) string {
	if name.Space == "" {
		return name.Local
	}
	return name.Space + ":" + name.Local
}

// byTag returns the elements below n named name, in document order, as
// getElementsByTagName does.
func (n *node) byTag(name string) []*node {
	var out []*node
	for _, c := range n.children {
		if c.name == name {
			out = append(out, c)
		}
		out = append(out, c.byTag(name)...)
	}
	return out
}

// first returns the first element below n named name.
func (n *node) first(t *testing.T, name string) *node {
	t.Helper()
	found := n.byTag(name)
	if len(found) == 0 {
		t.Fatalf("no element %s in %s", name, n.name)
	}
	return found[0]
}

// assertChildNodes asserts the set of the names of the children of n.
func assertChildNodes(t *testing.T, n *node, want ...string) {
	t.Helper()
	got := map[string]bool{}
	for _, c := range n.children {
		got[c.name] = true
	}
	gotNames := slices.Sorted(maps.Keys(got))
	slices.Sort(want)
	djangotest.AssertEqual(t, gotNames, slices.Compact(want))
}

// assertChildNodeContent asserts the text of the first element of each name
// below n.
func assertChildNodeContent(t *testing.T, n *node, want map[string]string) {
	t.Helper()
	for _, name := range slices.Sorted(maps.Keys(want)) {
		if got := n.first(t, name).text.String(); got != want[name] {
			t.Errorf("%s: got %q, want %q", name, got, want[name])
		}
	}
}

// assertCategories asserts the set of the texts of the category children
// of n.
func assertCategories(t *testing.T, n *node, want ...string) {
	t.Helper()
	got := []string{}
	for _, c := range n.children {
		if c.name == "category" {
			got = append(got, c.text.String())
		}
	}
	slices.Sort(got)
	want = slices.Clone(want)
	slices.Sort(want)
	if want == nil {
		want = []string{}
	}
	djangotest.AssertEqual(t, got, want)
}

// channel returns the channel of an RSS document.
func channel(t *testing.T, doc *document) *node {
	t.Helper()
	return doc.root.first(t, "channel")
}

// Ported from Django: tests/syndication_tests/tests.py::SyndicationFeedTest.test_rss2_feed
// with the language "en-us": Django's test settings set LANGUAGE_CODE to
// "en", and djangogo has Django's default.
func TestRSS2Feed(t *testing.T) {
	feedTests(t, func(t *testing.T, e *feedEnv) {
		doc := parse(t, e.client(t).Get("/syndication/rss2/"))

		// There is only one rss element, with the right RSS version.
		feed := doc.root
		djangotest.AssertEqual(t, feed.name, "rss")
		djangotest.AssertEqual(t, feed.attrs["version"], "2.0")
		djangotest.AssertEqual(t, feed.first(t, "language").text.String(), "en-us")

		// There is only one channel element in the rss element.
		channels := feed.byTag("channel")
		djangotest.AssertEqual(t, len(channels), 1)
		ch := channels[0]

		// The last build date.
		lastBuildDate := feedgenerator.RFC2822Date(e.e5.Published)

		assertChildNodes(t, ch, "title", "link", "description", "language", "lastBuildDate", "item",
			"atom:link", "ttl", "copyright", "category")
		assertChildNodeContent(t, ch, map[string]string{
			"title":         "My blog",
			"description":   "A more thorough description of my blog.",
			"link":          "http://example.com/blog/",
			"language":      "en-us",
			"lastBuildDate": lastBuildDate,
			"ttl":           "600",
			"copyright":     "Copyright (c) 2007, Sally Smith",
		})
		assertCategories(t, ch, "python", "django")

		// The feed URL is passed.
		href, _ := ch.first(t, "atom:link").attr("href")
		djangotest.AssertEqual(t, href, "http://example.com/syndication/rss2/")

		// The pubdate of the first item.
		pubDate := feedgenerator.RFC2822Date(e.e1.Published)

		items := ch.byTag("item")
		djangotest.AssertEqual(t, len(items), 5)
		assertChildNodeContent(t, items[0], map[string]string{
			"title":       "My first entry",
			"description": "Overridden description: My first entry",
			"link":        fmt.Sprintf("http://example.com/blog/%d/", e.e1.ID),
			"guid":        fmt.Sprintf("http://example.com/blog/%d/", e.e1.ID),
			"pubDate":     pubDate,
			"author":      "test@example.com (Sally Smith)",
			"comments":    fmt.Sprintf("/blog/%d/comments", e.e1.ID),
		})
		assertCategories(t, items[0], "python", "testing")
		for _, item := range items {
			assertChildNodes(t, item, "title", "link", "description", "guid", "category", "pubDate", "author", "comments")
			// The guid has no isPermaLink attribute.
			if _, ok := item.first(t, "guid").attr("isPermaLink"); ok {
				t.Errorf("guid has isPermaLink")
			}
		}
	})
}

// No Go counterpart: tests/syndication_tests/tests.py::SyndicationFeedTest.test_rss2_feed_with_callable_object
// gives the TTL as a callable object; Feed.Channel is always a function.

// No Go counterpart: tests/syndication_tests/tests.py::SyndicationFeedTest.test_rss2_feed_with_decorated_methods
// checks methods decorated with functools.wraps.

// No Go counterpart: tests/syndication_tests/tests.py::SyndicationFeedTest.test_rss2_feed_with_wrong_decorated_methods
// checks the argument count of a decorated method.

// Ported from Django: tests/syndication_tests/tests.py::SyndicationFeedTest.test_rss2_feed_guid_permalink_false
func TestRSS2FeedGUIDPermalinkFalse(t *testing.T) {
	feedTests(t, func(t *testing.T, e *feedEnv) {
		doc := parse(t, e.client(t).Get("/syndication/rss2/guid_ispermalink_false/"))
		for _, item := range channel(t, doc).byTag("item") {
			v, _ := item.first(t, "guid").attr("isPermaLink")
			djangotest.AssertEqual(t, v, "false")
		}
	})
}

// Ported from Django: tests/syndication_tests/tests.py::SyndicationFeedTest.test_rss2_feed_guid_permalink_true
func TestRSS2FeedGUIDPermalinkTrue(t *testing.T) {
	feedTests(t, func(t *testing.T, e *feedEnv) {
		doc := parse(t, e.client(t).Get("/syndication/rss2/guid_ispermalink_true/"))
		for _, item := range channel(t, doc).byTag("item") {
			v, _ := item.first(t, "guid").attr("isPermaLink")
			djangotest.AssertEqual(t, v, "true")
		}
	})
}

// Ported from Django: tests/syndication_tests/tests.py::SyndicationFeedTest.test_rss2_single_enclosure
func TestRSS2SingleEnclosure(t *testing.T) {
	feedTests(t, func(t *testing.T, e *feedEnv) {
		doc := parse(t, e.client(t).Get("/syndication/rss2/single-enclosure/"))
		for _, item := range channel(t, doc).byTag("item") {
			djangotest.AssertEqual(t, len(item.byTag("enclosure")), 1)
		}
	})
}

// Ported from Django: tests/syndication_tests/tests.py::SyndicationFeedTest.test_rss2_multiple_enclosures
// through GetFeed and WriteString, where Django's test client raises the
// error of the view; the view answers 500.
func TestRSS2MultipleEnclosures(t *testing.T) {
	feedTests(t, func(t *testing.T, e *feedEnv) {
		resp := e.client(t).Get("/syndication/rss2/multiple-enclosure/")
		djangotest.AssertStatus(t, resp, http.StatusInternalServerError)

		f := e.rss2Feed()
		f.Item = itemWith(func(_ Entry, item *feedgenerator.Item) { item.Enclosures = twoEnclosures })
		feed, err := f.GetFeed(nil, httptest.NewRequestWithContext(t.Context(), http.MethodGet, "/", nil))
		if err != nil {
			t.Fatal(err)
		}
		_, err = feed.WriteString()
		const msg = "RSS feed items may only have one enclosure, see " +
			"http://www.rssboard.org/rss-profile#element-channel-item-enclosure"
		if err == nil || err.Error() != msg {
			t.Errorf("got error %v, want %q", err, msg)
		}
	})
}

// Ported from Django: tests/syndication_tests/tests.py::SyndicationFeedTest.test_rss091_feed
func TestRSS091Feed(t *testing.T) {
	feedTests(t, func(t *testing.T, e *feedEnv) {
		doc := parse(t, e.client(t).Get("/syndication/rss091/"))

		// There is only one rss element, with the right RSS version.
		feed := doc.root
		djangotest.AssertEqual(t, feed.name, "rss")
		djangotest.AssertEqual(t, feed.attrs["version"], "0.91")

		// There is only one channel element in the rss element.
		channels := feed.byTag("channel")
		djangotest.AssertEqual(t, len(channels), 1)
		ch := channels[0]
		assertChildNodes(t, ch, "title", "link", "description", "language", "lastBuildDate", "item",
			"atom:link", "ttl", "copyright", "category")

		// The content of the channel is right.
		assertChildNodeContent(t, ch, map[string]string{"title": "My blog", "link": "http://example.com/blog/"})
		assertCategories(t, ch, "python", "django")

		// The feed URL is passed.
		href, _ := ch.first(t, "atom:link").attr("href")
		djangotest.AssertEqual(t, href, "http://example.com/syndication/rss091/")

		items := ch.byTag("item")
		djangotest.AssertEqual(t, len(items), 5)
		assertChildNodeContent(t, items[0], map[string]string{
			"title":       "My first entry",
			"description": "Overridden description: My first entry",
			"link":        fmt.Sprintf("http://example.com/blog/%d/", e.e1.ID),
		})
		for _, item := range items {
			assertChildNodes(t, item, "title", "link", "description")
			assertCategories(t, item)
		}
	})
}

// Ported from Django: tests/syndication_tests/tests.py::SyndicationFeedTest.test_atom_feed
func TestAtomFeed(t *testing.T) {
	feedTests(t, func(t *testing.T, e *feedEnv) {
		feed := parse(t, e.client(t).Get("/syndication/atom/")).root

		djangotest.AssertEqual(t, feed.name, "feed")
		djangotest.AssertEqual(t, feed.attrs["xmlns"], "http://www.w3.org/2005/Atom")
		assertChildNodes(t, feed, "title", "subtitle", "link", "id", "updated", "entry", "rights", "category", "author")
		for _, link := range feed.byTag("link") {
			if link.attrs["rel"] == "self" {
				djangotest.AssertEqual(t, link.attrs["href"], "http://example.com/syndication/atom/")
			}
		}

		entries := feed.byTag("entry")
		djangotest.AssertEqual(t, len(entries), 5)
		for _, entry := range entries {
			assertChildNodes(t, entry, "title", "link", "id", "summary", "category", "updated", "published", "rights", "author")
			djangotest.AssertEqual(t, entry.first(t, "summary").attrs["type"], "html")
		}
	})
}

// Ported from Django: tests/syndication_tests/tests.py::SyndicationFeedTest.test_atom_feed_published_and_updated_elements
func TestAtomFeedPublishedAndUpdatedElements(t *testing.T) {
	feedTests(t, func(t *testing.T, e *feedEnv) {
		entries := parse(t, e.client(t).Get("/syndication/atom/")).root.byTag("entry")
		published := entries[0].first(t, "published").text.String()
		updated := entries[0].first(t, "updated").text.String()
		if published == updated {
			t.Errorf("published and updated are both %q", published)
		}
	})
}

// Ported from Django: tests/syndication_tests/tests.py::SyndicationFeedTest.test_atom_single_enclosure
func TestAtomSingleEnclosure(t *testing.T) {
	feedTests(t, func(t *testing.T, e *feedEnv) {
		for _, entry := range parse(t, e.client(t).Get("/syndication/atom/single-enclosure/")).root.byTag("entry") {
			djangotest.AssertEqual(t, len(enclosureLinks(entry)), 1)
		}
	})
}

// Ported from Django: tests/syndication_tests/tests.py::SyndicationFeedTest.test_atom_multiple_enclosures
func TestAtomMultipleEnclosures(t *testing.T) {
	feedTests(t, func(t *testing.T, e *feedEnv) {
		for _, entry := range parse(t, e.client(t).Get("/syndication/atom/multiple-enclosure/")).root.byTag("entry") {
			djangotest.AssertEqual(t, len(enclosureLinks(entry)), 2)
		}
	})
}

// enclosureLinks returns the links of an entry with rel="enclosure".
func enclosureLinks(entry *node) []*node {
	var out []*node
	for _, link := range entry.byTag("link") {
		if link.attrs["rel"] == "enclosure" {
			out = append(out, link)
		}
	}
	return out
}

// Ported from Django: tests/syndication_tests/tests.py::SyndicationFeedTest.test_latest_post_date
func TestLatestPostDate(t *testing.T) {
	feedTests(t, func(t *testing.T, e *feedEnv) {
		// This feed has a published element with the latest date.
		feed := parse(t, e.client(t).Get("/syndication/atom/")).root
		updated := feed.first(t, "updated").text.String()
		djangotest.AssertEqual(t, updated, feedgenerator.RFC3339Date(e.e5.Published))

		// This feed has an updated element with the latest date.
		feed = parse(t, e.client(t).Get("/syndication/latest/")).root
		updated = feed.first(t, "updated").text.String()
		djangotest.AssertEqual(t, updated, feedgenerator.RFC3339Date(e.e4.Updated))
	})
}

// Ported from Django: tests/syndication_tests/tests.py::SyndicationFeedTest.test_custom_feed_generator
func TestCustomFeedGenerator(t *testing.T) {
	feedTests(t, func(t *testing.T, e *feedEnv) {
		feed := parse(t, e.client(t).Get("/syndication/custom/")).root

		djangotest.AssertEqual(t, feed.name, "feed")
		djangotest.AssertEqual(t, feed.attrs["django"], "rocks")
		assertChildNodes(t, feed, "title", "subtitle", "link", "id", "updated", "entry", "spam", "rights", "category", "author")

		entries := feed.byTag("entry")
		djangotest.AssertEqual(t, len(entries), 5)
		for _, entry := range entries {
			djangotest.AssertEqual(t, entry.attrs["bacon"], "yum")
			assertChildNodes(t, entry, "title", "link", "id", "summary", "ministry", "rights", "author", "updated",
				"published", "category")
			djangotest.AssertEqual(t, entry.first(t, "summary").attrs["type"], "html")
		}
	})
}

// Ported from Django: tests/syndication_tests/tests.py::SyndicationFeedTest.test_feed_generator_language_attribute
func TestFeedGeneratorLanguageAttribute(t *testing.T) {
	feedTests(t, func(t *testing.T, e *feedEnv) {
		feed := parse(t, e.client(t).Get("/syndication/language/")).root
		djangotest.AssertEqual(t, feed.children[0].first(t, "language").text.String(), "de")
	})
}

// Ported from Django: tests/syndication_tests/tests.py::SyndicationFeedTest.test_title_escaping
func TestTitleEscaping(t *testing.T) {
	feedTests(t, func(t *testing.T, e *feedEnv) {
		doc := parse(t, e.client(t).Get("/syndication/rss2/"))
		found := false
		for _, item := range doc.root.byTag("item") {
			if item.first(t, "link").text.String() == fmt.Sprintf("http://example.com/blog/%d/", e.e4.ID) {
				found = true
				djangotest.AssertEqual(t, item.first(t, "title").text.String(), "A &amp; B &lt; C &gt; D")
			}
		}
		if !found {
			t.Error("no item of e4")
		}
	})
}

// Ported from Django: tests/syndication_tests/tests.py::SyndicationFeedTest.test_naive_datetime_conversion
// with dates in UTC: Go has no naive datetime, and the times read from the
// database are in UTC.
func TestNaiveDatetimeConversion(t *testing.T) {
	feedTests(t, func(t *testing.T, e *feedEnv) {
		doc := parse(t, e.client(t).Get("/syndication/naive-dates/"))
		updated := doc.root.first(t, "updated").text.String()
		djangotest.AssertEqual(t, updated, feedgenerator.RFC3339Date(e.e5.Published))
	})
}

// Ported from Django: tests/syndication_tests/tests.py::SyndicationFeedTest.test_aware_datetime_conversion
func TestAwareDatetimeConversion(t *testing.T) {
	feedTests(t, func(t *testing.T, e *feedEnv) {
		doc := parse(t, e.client(t).Get("/syndication/aware-dates/"))
		published := doc.root.first(t, "published").text.String()
		djangotest.AssertEqual(t, published[len(published)-6:], "+00:42")
	})
}

// Ported from Django: tests/syndication_tests/tests.py::SyndicationFeedTest.test_stylesheets_instructions_are_at_the_top
func TestStylesheetsInstructionsAreAtTheTop(t *testing.T) {
	feedTests(t, func(t *testing.T, e *feedEnv) {
		doc := parse(t, e.client(t).Get("/syndication/stylesheet/"))
		if len(doc.instructions) != 2 {
			t.Fatalf("got %d processing instructions, want 2", len(doc.instructions))
		}
		djangotest.AssertEqual(t, doc.instructions[0].Target, "xml-stylesheet")
		djangotest.AssertEqual(t, string(doc.instructions[0].Inst), `href="/stylesheet1.xsl" media="screen" type="text/xsl"`)
		djangotest.AssertEqual(t, doc.instructions[1].Target, "xml-stylesheet")
		djangotest.AssertEqual(t, string(doc.instructions[1].Inst), `href="/stylesheet2.xsl" media="screen" type="text/xsl"`)
	})
}

// Ported from Django: tests/syndication_tests/tests.py::SyndicationFeedTest.test_feed_last_modified_time_naive_date
// with dates in UTC: Go has no naive datetime, and TIME_ZONE is UTC, where
// Django's test settings use America/Chicago.
func TestFeedLastModifiedTimeNaiveDate(t *testing.T) {
	feedTests(t, func(t *testing.T, e *feedEnv) {
		resp := e.client(t).Get("/syndication/naive-dates/")
		djangotest.AssertEqual(t, resp.Header.Get("Last-Modified"), "Mon, 25 Mar 2013 20:00:00 GMT")
	})
}

// Ported from Django: tests/syndication_tests/tests.py::SyndicationFeedTest.test_feed_last_modified_time
func TestFeedLastModifiedTime(t *testing.T) {
	feedTests(t, func(t *testing.T, e *feedEnv) {
		resp := e.client(t).Get("/syndication/aware-dates/")
		djangotest.AssertEqual(t, resp.Header.Get("Last-Modified"), "Mon, 25 Mar 2013 19:18:00 GMT")

		// No Last-Modified when the items have no dates.
		resp = e.client(t).Get("/syndication/no_pubdate/")
		if _, ok := resp.Header["Last-Modified"]; ok {
			t.Errorf("Last-Modified is %q", resp.Header.Get("Last-Modified"))
		}
	})
}

// Ported from Django: tests/syndication_tests/tests.py::SyndicationFeedTest.test_feed_url
func TestFeedURL(t *testing.T) {
	feedTests(t, func(t *testing.T, e *feedEnv) {
		doc := parse(t, e.client(t).Get("/syndication/feedurl/"))
		found := false
		for _, link := range doc.root.byTag("link") {
			if link.attrs["rel"] == "self" {
				found = true
				djangotest.AssertEqual(t, link.attrs["href"], "http://example.com/customfeedurl/")
			}
		}
		if !found {
			t.Error("no self link")
		}
	})
}

// Ported from Django: tests/syndication_tests/tests.py::SyndicationFeedTest.test_secure_urls
func TestSecureURLs(t *testing.T) {
	feedTests(t, func(t *testing.T, e *feedEnv) {
		doc := parse(t, e.client(t).Get("/syndication/rss2/", djangotest.Secure()))
		ch := channel(t, doc)
		djangotest.AssertEqual(t, ch.first(t, "link").text.String()[0:5], "https")
		djangotest.AssertEqual(t, ch.first(t, "atom:link").attrs["href"][0:5], "https")
		for _, link := range doc.root.byTag("link") {
			if link.attrs["rel"] == "self" {
				djangotest.AssertEqual(t, link.attrs["href"][0:5], "https")
			}
		}
	})
}

// Ported from Django: tests/syndication_tests/tests.py::SyndicationFeedTest.test_item_link_error
// through GetFeed, where Django's test client raises the error of the view;
// the view answers 500.
func TestItemLinkError(t *testing.T) {
	feedTests(t, func(t *testing.T, e *feedEnv) {
		resp := e.client(t).Get("/syndication/articles/")
		djangotest.AssertStatus(t, resp, http.StatusInternalServerError)

		f := syndication.Feed[any, Article]{
			Items: func(ctx context.Context, _ any) ([]Article, error) { return orm.Query[Article](e.db).All(ctx) },
		}
		_, err := f.GetFeed(nil, httptest.NewRequestWithContext(t.Context(), http.MethodGet, "/", nil))
		djangotest.AssertErrorIs(t, err, views.ErrImproperlyConfigured)
		const msg = "Give your Article class a get_absolute_url() method, or define " +
			"an item_link() method in your Feed class."
		if err == nil || !strings.Contains(err.Error(), msg) {
			t.Errorf("got error %v, want %q", err, msg)
		}
	})
}

// Ported from Django: tests/syndication_tests/tests.py::SyndicationFeedTest.test_template_feed
func TestTemplateFeed(t *testing.T) {
	feedTests(t, func(t *testing.T, e *feedEnv) {
		items := channel(t, parse(t, e.client(t).Get("/syndication/template/"))).byTag("item")
		assertChildNodeContent(t, items[0], map[string]string{
			"title":       "Title in your templates: My first entry\n",
			"description": "Description in your templates: My first entry\n",
			"link":        fmt.Sprintf("http://example.com/blog/%d/", e.e1.ID),
		})
	})
}

// Ported from Django: tests/syndication_tests/tests.py::SyndicationFeedTest.test_template_context_feed
func TestTemplateContextFeed(t *testing.T) {
	feedTests(t, func(t *testing.T, e *feedEnv) {
		items := channel(t, parse(t, e.client(t).Get("/syndication/template_context/"))).byTag("item")
		assertChildNodeContent(t, items[0], map[string]string{
			"title":       "My first entry (foo is bar)\n",
			"description": "My first entry (foo is bar)\n",
		})
	})
}

// Ported from Django: tests/syndication_tests/tests.py::SyndicationFeedTest.test_add_domain
func TestAddDomain(t *testing.T) {
	tests := []struct {
		domain, url string
		secure      bool
		want        string
	}{
		{"example.com", "/foo/?arg=value", false, "http://example.com/foo/?arg=value"},
		{"example.com", "/foo/?arg=value", true, "https://example.com/foo/?arg=value"},
		{"example.com", "http://djangoproject.com/doc/", false, "http://djangoproject.com/doc/"},
		{"example.com", "https://djangoproject.com/doc/", false, "https://djangoproject.com/doc/"},
		{"example.com", "mailto:uhoh@djangoproject.com", false, "mailto:uhoh@djangoproject.com"},
		{"example.com", "//example.com/foo/?arg=value", false, "http://example.com/foo/?arg=value"},
	}
	for _, tt := range tests {
		t.Run(tt.url, func(t *testing.T) {
			djangotest.AssertEqual(t, syndication.AddDomain(tt.domain, tt.url, tt.secure), tt.want)
		})
	}
}

// Ported from Django: tests/syndication_tests/tests.py::SyndicationFeedTest.test_get_object
func TestGetObject(t *testing.T) {
	feedTests(t, func(t *testing.T, e *feedEnv) {
		doc := parse(t, e.client(t).Get(fmt.Sprintf("/syndication/rss2/articles/%d/", e.e1.ID)))
		items := channel(t, doc).byTag("item")
		assertChildNodeContent(t, items[0], map[string]string{
			"comments":    fmt.Sprintf("/blog/%d/article/%d/comments", e.e1.ID, e.a1.ID),
			"description": "Article description: My first article",
			"link":        fmt.Sprintf("http://example.com/blog/%d/article/%d/", e.e1.ID, e.a1.ID),
			"title":       "Title: My first article",
			"pubDate":     feedgenerator.RFC2822Date(e.a1.Published),
		})
	})
}

// Ported from Django: tests/syndication_tests/tests.py::SyndicationFeedTest.test_get_non_existent_object
func TestGetNonExistentObject(t *testing.T) {
	feedTests(t, func(t *testing.T, e *feedEnv) {
		resp := e.client(t).Get("/syndication/rss2/articles/0/")
		djangotest.AssertStatus(t, resp, http.StatusNotFound)
	})
}
