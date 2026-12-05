// Package dbconn runs a function on each new connection of a database/sql
// pool, for Django's connection_created signal.
package dbconn

import (
	"context"
	"database/sql/driver"
)

// Hook returns a connector that opens its connections with base and then
// calls fn with each new connection. An error of fn closes the connection
// and fails the open.
func Hook(base driver.Connector, fn func(ctx context.Context, conn driver.Conn) error) driver.Connector {
	return hooked{Connector: base, fn: fn}
}

// hooked is the connector of Hook.
type hooked struct {
	driver.Connector
	fn func(ctx context.Context, conn driver.Conn) error
}

// Connect opens a connection with the connector of h and calls the function
// of h with it.
func (h hooked) Connect(ctx context.Context) (driver.Conn, error) {
	conn, err := h.Connector.Connect(ctx)
	if err != nil {
		return nil, err
	}
	if err := h.fn(ctx, conn); err != nil {
		_ = conn.Close()
		return nil, err
	}
	return conn, nil
}
