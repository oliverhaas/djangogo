package flatpages

import (
	"errors"
	"fmt"

	"github.com/oliverhaas/djangogo/contrib/sites"
	"github.com/oliverhaas/djangogo/orm"
	"github.com/oliverhaas/djangogo/templates"
)

// Library returns the template library of the flat pages, Django's
// flatpages template tag library, with pages read from db. Register it
// with templates.Register. Its tag
//
//	{% get_flatpages ['url_starts_with'] [for user] as context_name %}
//
// stores the pages of the current site under context_name, ordered by
// URL: the pages whose URL starts with url_starts_with, a string or a
// variable, and only the pages without RegistrationRequired unless user,
// a variable, is authenticated. The current site is the one of the
// request with a request and the SiteID of sites.Configure without one.
func Library(db *orm.DB) *templates.Library {
	lib := templates.NewLibrary()
	lib.Tag("get_flatpages", func(p *templates.TagParser) (templates.TagFunc, error) {
		return parseGetFlatpages(db, p)
	})
	return lib
}

// parseGetFlatpages compiles {% get_flatpages %}.
func parseGetFlatpages(db *orm.DB, p *templates.TagParser) (templates.TagFunc, error) {
	syntax := p.Errorf("%[1]s expects a syntax of %[1]s ['url_starts_with'] [for user] as context_name", p.TagName())
	var prefix, user *templates.Expr
	var err error
	if p.Remaining() > 0 && !p.PeekWord("for") && !p.PeekWord("as") {
		if prefix, err = p.Expr(); err != nil {
			return nil, err
		}
	}
	if p.Word("for") {
		if p.PeekWord("as") {
			return nil, syntax
		}
		if user, err = p.Expr(); err != nil {
			return nil, err
		}
	}
	if !p.Word("as") {
		return nil, syntax
	}
	name, ok := p.Name()
	if !ok || p.Remaining() > 0 {
		return nil, syntax
	}
	return func(c *templates.TagContext) (string, error) {
		pages, err := visiblePages(db, c, prefix, user)
		if err != nil {
			return "", err
		}
		c.Set(name, pages)
		return "", nil
	}, nil
}

// visiblePages returns the pages that {% get_flatpages %} stores.
func visiblePages(db *orm.DB, c *templates.TagContext, prefix, user *templates.Expr) ([]templates.ModelMap, error) {
	siteID, err := currentSiteID(c)
	if err != nil {
		return nil, err
	}
	qs := orm.Query[FlatPage](db).Filter("sites", siteID)
	if prefix != nil {
		v, err := c.Eval(prefix)
		if err != nil {
			return nil, err
		}
		if v != nil {
			qs = qs.Filter("url__startswith", fmt.Sprint(v))
		}
	}
	public := true
	if user != nil {
		v, err := c.Eval(user)
		if err != nil {
			return nil, err
		}
		u, ok := v.(interface{ IsAuthenticated() bool })
		public = !ok || !u.IsAuthenticated()
	}
	if public {
		qs = qs.Filter("registration_required", false)
	}
	rows, err := qs.All(c.Context())
	if err != nil {
		return nil, fmt.Errorf("flatpages: get_flatpages: %w", err)
	}
	m, ok := db.Registry().ModelOf(&FlatPage{})
	if !ok {
		return nil, errors.New("flatpages: the FlatPage model is not registered")
	}
	pages := make([]templates.ModelMap, len(rows))
	for i := range rows {
		pages[i] = templates.ModelContext(m, &rows[i])
	}
	return pages, nil
}

// currentSiteID returns the ID of the current site of a render: the site
// of the request, or the SiteID of sites.Configure without a request.
func currentSiteID(c *templates.TagContext) (int64, error) {
	r := c.Request()
	if r == nil {
		return sites.CurrentConfig().SiteID, nil
	}
	site, err := requestSite(r)
	if err != nil {
		return 0, err
	}
	return site.ID, nil
}
