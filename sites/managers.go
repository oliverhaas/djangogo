package sites

import (
	"fmt"
	"slices"
	"sync/atomic"

	"github.com/oliverhaas/djangogo/checks"
	"github.com/oliverhaas/djangogo/orm"
)

// Config is the configuration of the sites framework that a
// CurrentSiteManager reads.
type Config struct {
	// SiteID is the SITE_ID setting; zero leaves it unset.
	SiteID int64
}

// current is the active configuration, replaced as a whole.
var current atomic.Pointer[Config]

// Configure replaces the configuration and returns a function that puts the
// previous one back. The application calls it with the SiteID of its
// settings. A test that changes the configuration defers the restore
// function and must not run in parallel with other tests.
func Configure(cfg Config) (restore func()) {
	next := cfg
	prev := current.Swap(&next)
	return func() { current.Store(prev) }
}

// CurrentConfig returns the configuration passed to Configure, or the zero
// Config before the first call.
func CurrentConfig() Config {
	if cfg := current.Load(); cfg != nil {
		return *cfg
	}
	return Config{}
}

// CurrentSiteManager is a manager of model T that limits the rows to those of
// the current site, Django's CurrentSiteManager. The site is the SiteID of
// CurrentConfig, and the field is a foreign key or a many-to-many field of T
// to Site. Declare it in Meta.Managers next to a plain manager:
//
//	var articlesOnSite = sites.NewCurrentSiteManager[Article]("on_site", "")
//
//	func (Article) Meta() orm.Meta {
//		return orm.Meta{Managers: []orm.AnyManager{
//			orm.NewManager[Article]("objects", nil), articlesOnSite,
//		}}
//	}
//
// The check command reports a field that T lacks (sites.E001) or that is not
// a relation to Site (sites.E002).
type CurrentSiteManager[T any] struct {
	*orm.Manager[T]
	field string
}

// NewCurrentSiteManager returns the CurrentSiteManager named name. field
// names the relation to Site; empty picks "site", or "sites" when T has no
// field named "site", as Django does.
func NewCurrentSiteManager[T any](name, field string) *CurrentSiteManager[T] {
	m := &CurrentSiteManager[T]{field: field}
	m.Manager = orm.NewManager(name, func(qs *orm.QuerySet[T]) *orm.QuerySet[T] {
		return qs.Filter(m.siteField(qs.Model())+"__id", CurrentConfig().SiteID)
	})
	return m
}

// siteField returns the name of the field of model that holds the site.
func (m *CurrentSiteManager[T]) siteField(model *orm.Model) string {
	if m.field != "" {
		return m.field
	}
	if _, ok := modelField(model, "site"); ok {
		return "site"
	}
	return "sites"
}

// modelField returns the field or many-to-many field of model named name.
func modelField(model *orm.Model, name string) (*orm.Field, bool) {
	if model == nil {
		return nil, false
	}
	if f, ok := model.FieldByAttr(name); ok {
		return f, true
	}
	return model.ManyToManyField(name)
}

// siteManager is a CurrentSiteManager of any model.
type siteManager interface {
	orm.AnyManager
	siteField(model *orm.Model) string
}

// checkCurrentSiteManagers reports a CurrentSiteManager whose field the model
// lacks (sites.E001) or whose field is not a foreign key or a many-to-many
// field (sites.E002), Django's CurrentSiteManager.check.
func checkCurrentSiteManagers(ctx *checks.Context) []checks.Message {
	if ctx.Models == nil {
		return nil
	}
	var messages []checks.Message
	for _, model := range ctx.Models.Models() {
		if len(ctx.Apps) > 0 && !slices.Contains(ctx.Apps, model.App()) {
			continue
		}
		for _, mgr := range model.Managers() {
			sm, ok := mgr.(siteManager)
			if !ok {
				continue
			}
			name := sm.siteField(model)
			f, ok := modelField(model, name)
			switch {
			case !ok:
				messages = append(messages, checks.Message{
					Level: checks.LevelError,
					Msg:   fmt.Sprintf("CurrentSiteManager could not find a field named '%s'.", name),
					Obj:   mgr,
					ID:    "sites.E001",
				})
			case f.Rel == nil || f.Rel.Kind == orm.RelNone:
				messages = append(messages, checks.Message{
					Level: checks.LevelError,
					Msg: fmt.Sprintf("CurrentSiteManager cannot use '%s.%s' as it is not a foreign key "+
						"or a many-to-many field.", model.Name(), name),
					Obj: mgr,
					ID:  "sites.E002",
				})
			}
		}
	}
	return messages
}

func init() {
	checks.Register(checkCurrentSiteManagers, checks.TagModels)
}
