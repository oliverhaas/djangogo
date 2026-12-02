package orm_test

import (
	"context"
	"testing"

	"github.com/oliverhaas/djangogo/djangotest"
	"github.com/oliverhaas/djangogo/orm"
)

// emptyEmpty is tests/empty/models.py::Empty, a model without fields.
type emptyEmpty struct {
	ID int64
}

// Ported from Django: tests/empty/tests.py::EmptyModelTests.test_empty
func TestEmptyModel(t *testing.T) {
	djangotest.EachDB(t, []any{djangotest.App("empty", &emptyEmpty{})}, func(t *testing.T, db *orm.DB) {
		ctx := context.Background()
		m := &emptyEmpty{}
		djangotest.AssertEqual(t, m.ID, int64(0))
		if err := orm.Query[emptyEmpty](db).Save(ctx, m); err != nil {
			t.Fatal(err)
		}
		create(t, db, &emptyEmpty{})
		djangotest.AssertEqual(t, len(mustAll(t, orm.Query[emptyEmpty](db))), 2)
		if m.ID == 0 {
			t.Error("Save left the primary key unset")
		}
		existing := &emptyEmpty{ID: m.ID}
		if err := orm.Query[emptyEmpty](db).Save(ctx, existing); err != nil {
			t.Fatal(err)
		}
	})
}
