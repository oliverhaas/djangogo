package admin

import (
	"net/http"

	"github.com/oliverhaas/djangogo/orm"
	"github.com/oliverhaas/djangogo/templates"
)

// Engine returns the template engine of the site, which renders its pages.
// Apps that extend the admin, such as admindocs, render with it so that
// their pages extend the admin's base templates.
func (s *AdminSite) Engine() *templates.Engine { return s.engine }

// DB returns the database of the site.
func (s *AdminSite) DB() *orm.DB { return s.db }

// writeDB returns the handle of the database that the routers choose for a
// write of m, where Django's admin views run transaction.atomic(using=
// router.db_for_write(model)). The site's handle runs Atomic on its own
// pool, so a change saved on another database would otherwise run outside
// the transaction. A handle without that database returns the site's.
func (s *AdminSite) writeDB(m *orm.Model) *orm.DB {
	if to := s.db.Using(s.db.Router().DBForWrite(m, nil)); to != nil {
		return to
	}
	return s.db
}

// Unwrap returns the view that the handler wraps, so that
// urls.ResolverMatch.FuncPath names the view, as Django's admin_view keeps
// the name of the view it wraps.
func (h adminViewHandler) Unwrap() http.Handler { return h.view }
