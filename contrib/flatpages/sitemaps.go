package flatpages

import (
	"github.com/oliverhaas/djangogo/contrib/sitemaps"
	"github.com/oliverhaas/djangogo/orm"
	"github.com/oliverhaas/djangogo/views"
)

// Sitemap returns the sitemap section of the pages of the site siteID that
// do not require registration, Django's FlatPageSitemap. The location of a
// page is its GetAbsoluteURL.
func Sitemap(db *orm.DB, siteID int64) *sitemaps.Sitemap[FlatPage] {
	qs := orm.Query[FlatPage](db).Filter("sites", siteID, "registration_required", false)
	return &sitemaps.Sitemap[FlatPage]{Items: views.QuerySetList(qs)}
}
