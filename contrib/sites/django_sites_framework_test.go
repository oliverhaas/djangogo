package sites_test

import (
	"slices"
	"testing"

	"github.com/oliverhaas/djangogo/checks"
	"github.com/oliverhaas/djangogo/contrib/sites"
	"github.com/oliverhaas/djangogo/djangotest"
	"github.com/oliverhaas/djangogo/orm"
)

// syndicatedArticle appears on several sites, Django's SyndicatedArticle of
// tests/sites_framework.
type syndicatedArticle struct {
	ID    int64
	Title string `orm:"max_length=50"`
	Sites orm.M2M[sites.Site]
}

// syndicatedOnSite is the on_site manager of syndicatedArticle.
var syndicatedOnSite = sites.NewCurrentSiteManager[syndicatedArticle]("on_site", "")

// Meta declares the objects and on_site managers.
func (syndicatedArticle) Meta() orm.Meta {
	return orm.Meta{Managers: []orm.AnyManager{
		orm.NewManager[syndicatedArticle]("objects", nil), syndicatedOnSite,
	}}
}

// exclusiveArticle appears on one site, Django's ExclusiveArticle.
type exclusiveArticle struct {
	ID    int64
	Title string             `orm:"max_length=50"`
	Site  orm.FK[sites.Site] `orm:"on_delete=cascade"`
}

// exclusiveOnSite is the on_site manager of exclusiveArticle.
var exclusiveOnSite = sites.NewCurrentSiteManager[exclusiveArticle]("on_site", "")

// Meta declares the objects and on_site managers.
func (exclusiveArticle) Meta() orm.Meta {
	return orm.Meta{Managers: []orm.AnyManager{
		orm.NewManager[exclusiveArticle]("objects", nil), exclusiveOnSite,
	}}
}

// customArticle names its relation to Site, Django's CustomArticle.
type customArticle struct {
	ID                            int64
	Title                         string             `orm:"max_length=50"`
	PlacesThisArticleShouldAppear orm.FK[sites.Site] `orm:"on_delete=cascade"`
}

// customOnSite is the on_site manager of customArticle.
var customOnSite = sites.NewCurrentSiteManager[customArticle]("on_site", "places_this_article_should_appear")

// Meta declares the objects and on_site managers.
func (customArticle) Meta() orm.Meta {
	return orm.Meta{Managers: []orm.AnyManager{
		orm.NewManager[customArticle]("objects", nil), customOnSite,
	}}
}

// sitesFrameworkTestCase is Django's SitesFrameworkTestCase: it creates the
// sites siteID and siteID+1, sets the SiteID and runs fn on each database.
func sitesFrameworkTestCase(t *testing.T, fn func(t *testing.T, db *orm.DB)) {
	t.Helper()
	t.Cleanup(sites.Configure(sites.Config{SiteID: siteID}))
	models := []any{djangotest.App("sites_framework", &sites.Site{},
		&syndicatedArticle{}, &exclusiveArticle{}, &customArticle{})}
	djangotest.EachDB(t, models, func(t *testing.T, db *orm.DB) {
		for _, site := range []sites.Site{
			{ID: siteID, Domain: "example.com", Name: "example.com"},
			{ID: siteID + 1, Domain: "example2.com", Name: "example2.com"},
		} {
			if err := orm.Query[sites.Site](db).Create(t.Context(), &site); err != nil {
				t.Fatal(err)
			}
		}
		fn(t, db)
	})
}

// Ported from Django: tests/sites_framework/tests.py::SitesFrameworkTestCase.test_site_fk
func TestCurrentSiteManagerSiteFK(t *testing.T) {
	sitesFrameworkTestCase(t, func(t *testing.T, db *orm.DB) {
		article := &exclusiveArticle{Title: "Breaking News!"}
		article.Site.SetPK(siteID)
		if err := orm.Query[exclusiveArticle](db).Create(t.Context(), article); err != nil {
			t.Fatal(err)
		}
		got, err := exclusiveOnSite.Query(db).Get(t.Context())
		if err != nil {
			t.Fatal(err)
		}
		djangotest.AssertEqual(t, got.ID, article.ID)
	})
}

// Ported from Django: tests/sites_framework/tests.py::SitesFrameworkTestCase.test_sites_m2m
func TestCurrentSiteManagerSitesM2M(t *testing.T) {
	sitesFrameworkTestCase(t, func(t *testing.T, db *orm.DB) {
		ctx := t.Context()
		article := &syndicatedArticle{Title: "Fresh News!"}
		if err := orm.Query[syndicatedArticle](db).Create(ctx, article); err != nil {
			t.Fatal(err)
		}
		if err := orm.Many[sites.Site](db, article, "sites").AddPKs(ctx, siteID, siteID+1); err != nil {
			t.Fatal(err)
		}
		article2 := &syndicatedArticle{Title: "More News!"}
		if err := orm.Query[syndicatedArticle](db).Create(ctx, article2); err != nil {
			t.Fatal(err)
		}
		if err := orm.Many[sites.Site](db, article2, "sites").AddPKs(ctx, siteID+1); err != nil {
			t.Fatal(err)
		}
		got, err := syndicatedOnSite.Query(db).Get(ctx)
		if err != nil {
			t.Fatal(err)
		}
		djangotest.AssertEqual(t, got.ID, article.ID)
	})
}

// Ported from Django: tests/sites_framework/tests.py::SitesFrameworkTestCase.test_custom_named_field
func TestCurrentSiteManagerCustomNamedField(t *testing.T) {
	sitesFrameworkTestCase(t, func(t *testing.T, db *orm.DB) {
		article := &customArticle{Title: "Tantalizing News!"}
		article.PlacesThisArticleShouldAppear.SetPK(siteID)
		if err := orm.Query[customArticle](db).Create(t.Context(), article); err != nil {
			t.Fatal(err)
		}
		got, err := customOnSite.Query(db).Get(t.Context())
		if err != nil {
			t.Fatal(err)
		}
		djangotest.AssertEqual(t, got.ID, article.ID)
	})
}

// siteManagerMessages runs the checks tagged models on the models, registered
// in the app sites_framework, and returns the messages of the sites app.
func siteManagerMessages(t *testing.T, models ...any) []checks.Message {
	t.Helper()
	reg := orm.NewRegistry()
	for _, m := range models {
		if _, err := reg.RegisterApp("sites_framework", m); err != nil {
			t.Fatal(err)
		}
	}
	if err := reg.Resolve(); err != nil {
		t.Fatal(err)
	}
	msgs := checks.Default.Run(&checks.Context{Models: reg}, checks.RunOptions{Tags: []string{checks.TagModels}})
	return slices.DeleteFunc(msgs, func(m checks.Message) bool {
		return m.ID != "sites.E001" && m.ID != "sites.E002"
	})
}

// InvalidArticle names a field it lacks for its CurrentSiteManager.
type InvalidArticle struct {
	ID int64
}

// invalidOnSite is the on_site manager of InvalidArticle.
var invalidOnSite = sites.NewCurrentSiteManager[InvalidArticle]("on_site", "places_this_article_should_appear")

// Meta declares the on_site manager.
func (InvalidArticle) Meta() orm.Meta {
	return orm.Meta{Managers: []orm.AnyManager{invalidOnSite}}
}

// Ported from Django: tests/sites_framework/tests.py::CurrentSiteManagerChecksTests.test_invalid_name
func TestCurrentSiteManagerInvalidName(t *testing.T) {
	djangotest.AssertEqual(t, siteManagerMessages(t, &InvalidArticle{}), []checks.Message{{
		Level: checks.LevelError,
		Msg:   "CurrentSiteManager could not find a field named 'places_this_article_should_appear'.",
		Obj:   invalidOnSite,
		ID:    "sites.E001",
	}})
}

// ConfusedArticle holds the site in a field that is not a relation.
type ConfusedArticle struct {
	ID   int64
	Site int64
}

// confusedOnSite is the on_site manager of ConfusedArticle.
var confusedOnSite = sites.NewCurrentSiteManager[ConfusedArticle]("on_site", "")

// Meta declares the on_site manager.
func (ConfusedArticle) Meta() orm.Meta {
	return orm.Meta{Managers: []orm.AnyManager{confusedOnSite}}
}

// Ported from Django: tests/sites_framework/tests.py::CurrentSiteManagerChecksTests.test_invalid_field_type
func TestCurrentSiteManagerInvalidFieldType(t *testing.T) {
	djangotest.AssertEqual(t, siteManagerMessages(t, &ConfusedArticle{}), []checks.Message{{
		Level: checks.LevelError,
		Msg:   "CurrentSiteManager cannot use 'ConfusedArticle.site' as it is not a foreign key or a many-to-many field.",
		Obj:   confusedOnSite,
		ID:    "sites.E002",
	}})
}

// No Django test exists: the models of the framework tests, whose managers
// name valid relations, pass the check.
func TestCurrentSiteManagerValidFields(t *testing.T) {
	msgs := siteManagerMessages(t, &sites.Site{}, &syndicatedArticle{}, &exclusiveArticle{}, &customArticle{})
	djangotest.AssertEqual(t, len(msgs), 0)
}
