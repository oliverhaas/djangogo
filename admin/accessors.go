package admin

import (
	"github.com/oliverhaas/djangogo/orm"
	"github.com/oliverhaas/djangogo/templates"
)

// Engine returns the template engine of the site, which renders its pages.
// Apps that extend the admin, such as admindocs, render with it so that
// their pages extend the admin's base templates.
func (s *AdminSite) Engine() *templates.Engine { return s.engine }

// DB returns the database of the site.
func (s *AdminSite) DB() *orm.DB { return s.db }
