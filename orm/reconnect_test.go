package orm_test

import (
	"context"
	"database/sql"
	"slices"
	"testing"

	"github.com/oliverhaas/djangogo/orm"
	"github.com/oliverhaas/djangogo/orm/backends/sqlite"
)

// openReconnectDB opens an in-memory SQLite database of its own name that
// holds one table.
func openReconnectDB(t *testing.T, name, table string) *sql.DB {
	t.Helper()
	sqlDB, err := sqlite.Open("file:" + name + "?mode=memory&cache=shared")
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = sqlDB.Close() })
	if _, err := sqlDB.Exec("CREATE TABLE " + table + " (id integer)"); err != nil {
		t.Fatal(err)
	}
	return sqlDB
}

// No Django test exists: Reconnect moves a handle and the handle that
// Routing made from it to another *sql.DB, and returns the one they ran on.
func TestReconnect(t *testing.T) {
	ctx := context.Background()
	before := openReconnectDB(t, "orm_reconnect_before", "before_table")
	after := openReconnectDB(t, "orm_reconnect_after", "after_table")
	db := orm.NewDB(before, sqlite.New(), orm.NewRegistry())
	routing := db.Routing()
	if old := routing.Reconnect(after); old != before {
		t.Errorf("Reconnect returned %p, want the *sql.DB of before %p", old, before)
	}
	for _, h := range []*orm.DB{db, routing, routing.Using(orm.DefaultAlias)} {
		if h.SQL() != after {
			t.Errorf("SQL() = %p, want the new *sql.DB %p", h.SQL(), after)
		}
		names, err := h.TableNames(ctx)
		if err != nil {
			t.Fatal(err)
		}
		if !slices.Contains(names, "after_table") || slices.Contains(names, "before_table") {
			t.Errorf("TableNames() = %q, want the tables of the new database", names)
		}
	}
}
