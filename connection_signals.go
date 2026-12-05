package djangogo

import (
	"context"
	"database/sql/driver"
	"fmt"

	"github.com/oliverhaas/djangogo/dispatch"
)

// ConnectionEvent is the argument of Application.ConnectionCreated: a new
// connection of the database under Alias (Django's connection_created
// signal with its connection).
type ConnectionEvent struct {
	// Alias is the alias of the database in Settings.Databases.
	Alias string
	// Conn is the connection of the driver, Django's connection.connection:
	// a *stdlib.Conn of pgx on PostgreSQL, a connection of modernc.org/sqlite
	// on SQLite.
	Conn driver.Conn
}

// Exec runs query with args on the connection of e, such as a statement that
// sets up its session.
func (e ConnectionEvent) Exec(ctx context.Context, query string, args ...any) error {
	ex, ok := e.Conn.(driver.ExecerContext)
	if !ok {
		return fmt.Errorf("djangogo: the connection %T of database %q cannot run statements", e.Conn, e.Alias)
	}
	named := make([]driver.NamedValue, len(args))
	for i, arg := range args {
		named[i] = driver.NamedValue{Ordinal: i + 1, Value: arg}
	}
	_, err := ex.ExecContext(ctx, query, named)
	return err
}

// connectionHook returns the function that sends created for each new
// connection of the database under alias.
func connectionHook(created *dispatch.Signal[ConnectionEvent], alias string) func(context.Context, driver.Conn) error {
	return func(ctx context.Context, conn driver.Conn) error {
		return created.Send(ctx, ConnectionEvent{Alias: alias, Conn: conn})
	}
}
