package views

import (
	"context"
	"errors"
	"fmt"
	"net/http"
	"reflect"
	"strconv"
	"strings"

	"github.com/oliverhaas/djangogo/contenttypes"
	"github.com/oliverhaas/djangogo/orm"
	"github.com/oliverhaas/djangogo/sites"
)

// ContentTypeShortcut returns Django's contenttypes shortcut view
// (django.contrib.contenttypes.views.shortcut): it redirects to the page of
// the object with the primary key "object_id" of the model of the content
// type "content_type_id", as the object's GetAbsoluteURL names it. Mount it
// on a route that captures both values, for example
//
//	urls.Path("r/<int:content_type_id>/<path:object_id>/", views.Handler(engine, views.ContentTypeShortcut(db)), "")
//
// A URL that starts with "http://", "https://" or "//" is used as is. The
// view prefixes any other URL with the scheme of the request and the domain
// of the object, which it looks for as Django does: the domain of the site
// that sites.GetCurrentSite finds, the host of the request without the sites
// app. When sites.Site is a model of db, an object with a many-to-many
// relation to it that does not hold the current site takes the domain of its
// first site, and an object with a foreign key to it the domain of that
// site. Without a domain the URL is used as is. For an unknown content
// type or object, or an object without GetAbsoluteURL, the view returns a
// NotFound error, Django's Http404.
func ContentTypeShortcut(db *orm.DB) HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) error {
		ctID, objectID := r.PathValue("content_type_id"), r.PathValue("object_id")
		missing := NotFound(fmt.Sprintf("Content type %s object %s doesn’t exist", ctID, objectID))
		id, err := strconv.ParseInt(ctID, 10, 64)
		if err != nil {
			return missing
		}
		ct, err := contenttypes.GetForID(r.Context(), db, id)
		if errors.Is(err, orm.ErrDoesNotExist) {
			return missing
		}
		if err != nil {
			return err
		}
		m, ok := contenttypes.ModelClass(db, ct)
		if !ok {
			return NotFound(fmt.Sprintf("Content type %s object has no associated model", ctID))
		}
		// An ID that is not a key of the model is Django's ValueError and
		// ValidationError of get_object_for_this_type.
		pk, err := m.ParsePK(objectID)
		if err != nil {
			return missing
		}
		obj, err := orm.GetByPK(r.Context(), db, m, pk)
		if errors.Is(err, orm.ErrDoesNotExist) {
			return missing
		}
		if err != nil {
			return err
		}
		u, ok := obj.(AbsoluteURLer)
		if !ok {
			return NotFound(fmt.Sprintf("%s objects don’t have a get_absolute_url() method", ct.Name()))
		}
		absURL := u.GetAbsoluteURL()
		for _, prefix := range []string{"http://", "https://", "//"} {
			if strings.HasPrefix(absURL, prefix) {
				http.Redirect(w, r, absURL, http.StatusFound)
				return nil
			}
		}
		domain, err := objectDomain(r, db, m, obj)
		if err != nil {
			return err
		}
		if domain == "" {
			http.Redirect(w, r, absURL, http.StatusFound)
			return nil
		}
		scheme := "http"
		if r.TLS != nil {
			scheme = "https"
		}
		http.Redirect(w, r, scheme+"://"+domain+absURL, http.StatusFound)
		return nil
	}
}

// siteRelation is a foreign key or a one-to-one relation to sites.Site.
type siteRelation interface {
	Key() any
	Fetch(ctx context.Context, db *orm.DB) (*sites.Site, error)
}

// objectDomain returns the domain of obj, an instance of m, for the redirect
// of the shortcut view, or "" when it finds none. It is the search of
// Django's shortcut view: the domain of the current site, then, when Site is
// a model of db, the sites of the many-to-many relations of obj to Site, or
// else its foreign keys to Site.
func objectDomain(r *http.Request, db *orm.DB, m *orm.Model, obj any) (string, error) {
	var domain string
	site, err := sites.GetCurrentSite(r)
	switch {
	case err == nil:
		domain = site.SiteDomain()
	case !errors.Is(err, orm.ErrDoesNotExist):
		return "", err
	}
	siteModel, ok := db.Registry().ModelOf(sites.Site{})
	if !ok {
		return domain, nil
	}
	ctx := r.Context()
	for _, f := range m.ManyToMany() {
		if f.Rel.Target != siteModel {
			continue
		}
		related := orm.Many[sites.Site](db, obj, f.Attr)
		if domain != "" {
			attached, err := related.Filter("domain", domain).Exists(ctx)
			if err != nil || attached {
				return domain, err
			}
		}
		// With several sites the first one in the ordering of Site wins.
		first, err := related.First(ctx)
		switch {
		case err == nil:
			return first.Domain, nil
		case !errors.Is(err, orm.ErrDoesNotExist):
			return "", err
		}
	}
	v := reflect.ValueOf(obj).Elem()
	for _, f := range m.Fields() {
		if f.Rel == nil || f.Rel.Target != siteModel || f.Index == nil {
			continue
		}
		rel, ok := v.FieldByIndex(f.Index).Addr().Interface().(siteRelation)
		if !ok || rel.Key() == nil {
			continue
		}
		site, err := rel.Fetch(ctx, db)
		switch {
		case err == nil:
			return site.Domain, nil
		case !errors.Is(err, orm.ErrDoesNotExist):
			return "", err
		}
	}
	return domain, nil
}
