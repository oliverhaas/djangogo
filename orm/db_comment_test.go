package orm_test

import (
	"testing"

	"github.com/oliverhaas/djangogo/djangotest"
	"github.com/oliverhaas/djangogo/orm"
)

// commentedRow has a table comment and a column comment, both with a quote.
type commentedRow struct {
	ID   int64
	Name string `orm:"max_length=20;db_comment=The row's name"`
	Note string `orm:"max_length=20"`
}

// Meta sets the comment of the table.
func (commentedRow) Meta() orm.Meta { return orm.Meta{TableComment: "Bob's rows"} }

// No Django test exists: CreateTables stores the table comment and the column
// comments on PostgreSQL. SQLite has no comments and creates the table
// without them.
func TestCreateTablesComments(t *testing.T) {
	models := []any{djangotest.App("db_comment", &commentedRow{})}
	djangotest.EachDB(t, models, func(t *testing.T, db *orm.DB) {
		const table = "db_comment_commentedrow"
		djangotest.AssertTableExists(t, db, table)
		m, ok := db.Registry().ModelOf(&commentedRow{})
		if !ok {
			t.Fatal("commentedRow is not registered")
		}
		djangotest.AssertEqual(t, m.TableComment(), "Bob's rows")
		if db.Dialect().Name() != "postgres" {
			djangotest.AssertTableCommentNotExists(t, db, table)
			return
		}
		djangotest.AssertTableComment(t, db, table, "Bob's rows")
		djangotest.AssertColumnComment(t, db, table, "name", "The row's name")
		djangotest.AssertColumnComment(t, db, table, "note", "")
	})
}
