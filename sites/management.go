package sites

import (
	"context"
	"fmt"
	"io"

	"github.com/oliverhaas/djangogo/orm"
)

// DefaultSiteOptions are the options of CreateDefaultSite.
type DefaultSiteOptions struct {
	// SiteID is the ID of the new site, the SITE_ID setting; zero gives 1.
	SiteID int64
	// Out receives the progress lines at Verbosity 2 or more.
	Out io.Writer
	// Verbosity is the verbosity of the migrate command.
	Verbosity int
}

// CreateDefaultSite creates the site example.com when db has no site,
// Django's create_default_site, which runs after migrate. The site gets the
// ID of opts.SiteID, and on PostgreSQL the sequence of the IDs is reset
// after it, so the next site that the database numbers does not collide with
// it. It does nothing when the Site model is not registered on db or the
// routers of db keep it off the database.
func CreateDefaultSite(ctx context.Context, db *orm.DB, opts DefaultSiteOptions) error {
	m, ok := db.Registry().ModelOf(&Site{})
	if !ok || !db.Router().AllowMigrateModel(db.Alias(), m) {
		return nil
	}
	exists, err := orm.Query[Site](db).Exists(ctx)
	if err != nil || exists {
		return err
	}
	if opts.Verbosity >= 2 && opts.Out != nil {
		_, _ = fmt.Fprintln(opts.Out, "Creating example.com Site object")
	}
	id := opts.SiteID
	if id == 0 {
		id = 1
	}
	if err := orm.Query[Site](db).Create(ctx, &Site{ID: id, Domain: "example.com", Name: "example.com"}); err != nil {
		return err
	}
	if db.Dialect().Name() == "postgres" && opts.Verbosity >= 2 && opts.Out != nil {
		_, _ = fmt.Fprintln(opts.Out, "Resetting sequence")
	}
	return orm.ResetSequences(ctx, db, m)
}
