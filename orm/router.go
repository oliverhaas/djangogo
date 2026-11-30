package orm

import (
	"fmt"
	"strings"
)

// Hints carries the hints of a routing question, Django's **hints. A
// question about a model has "model_name", the lowercase model name, and
// "model": an *orm.Model, or a *migrations.ModelState inside a migration,
// where Django passes the historical model. RunSQL and RunGo pass their own
// hints. A related manager and SaveRaw pass "instance", the instance they
// write for.
type Hints map[string]any

// ReadRouter picks the database of a read query on a model, Django's
// db_for_read. An empty alias leaves the choice to the next router.
type ReadRouter interface {
	DBForRead(m *Model, hints Hints) string
}

// WriteRouter picks the database of a write on a model, Django's
// db_for_write. An empty alias leaves the choice to the next router.
type WriteRouter interface {
	DBForWrite(m *Model, hints Hints) string
}

// MigrateRouter decides whether a migration operation of the app runs on
// the database with the alias db, Django's allow_migrate. ok false leaves the
// choice to the next router, as Django's None does.
type MigrateRouter interface {
	AllowMigrate(db, app string, hints Hints) (allow, ok bool)
}

// ConnectionRouter asks the routers of a project in order, Django's
// ConnectionRouter. A nil *ConnectionRouter has no routers.
type ConnectionRouter struct {
	routers []any
}

// NewConnectionRouter returns a ConnectionRouter that asks routers in
// order. Each router implements one or more of ReadRouter, WriteRouter and
// MigrateRouter. Django skips a router without the method it asks for; a
// router with none of the methods is an error here, as it most likely has a
// method with a wrong name or signature.
func NewConnectionRouter(routers ...any) (*ConnectionRouter, error) {
	for i, r := range routers {
		_, read := r.(ReadRouter)
		_, write := r.(WriteRouter)
		_, migrate := r.(MigrateRouter)
		if !read && !write && !migrate {
			return nil, fmt.Errorf("orm: router %d (%T) has none of the methods DBForRead, DBForWrite and AllowMigrate", i, r)
		}
	}
	return &ConnectionRouter{routers: routers}, nil
}

// Routers returns the routers in the order they are asked.
func (r *ConnectionRouter) Routers() []any {
	if r == nil {
		return nil
	}
	return r.routers
}

// DBForRead returns the alias of the database to read rows of m from: the
// first alias a ReadRouter picks, or DefaultAlias.
func (r *ConnectionRouter) DBForRead(m *Model, hints Hints) string {
	for _, router := range r.Routers() {
		if rr, ok := router.(ReadRouter); ok {
			if alias := rr.DBForRead(m, hints); alias != "" {
				return alias
			}
		}
	}
	return DefaultAlias
}

// DBForWrite returns the alias of the database to write rows of m to: the
// first alias a WriteRouter picks, or DefaultAlias.
func (r *ConnectionRouter) DBForWrite(m *Model, hints Hints) string {
	for _, router := range r.Routers() {
		if wr, ok := router.(WriteRouter); ok {
			if alias := wr.DBForWrite(m, hints); alias != "" {
				return alias
			}
		}
	}
	return DefaultAlias
}

// AllowMigrate reports whether a migration operation of app runs on the
// database with the alias db: the answer of the first MigrateRouter with an
// opinion, or true.
func (r *ConnectionRouter) AllowMigrate(db, app string, hints Hints) bool {
	for _, router := range r.Routers() {
		if mr, ok := router.(MigrateRouter); ok {
			if allow, ok := mr.AllowMigrate(db, app, hints); ok {
				return allow
			}
		}
	}
	return true
}

// AllowMigrateModel reports whether the table of m belongs on the database
// with the alias db, Django's allow_migrate_model.
func (r *ConnectionRouter) AllowMigrateModel(db string, m *Model) bool {
	return r.AllowMigrate(db, m.App(), Hints{"model_name": strings.ToLower(m.Name()), "model": m})
}
