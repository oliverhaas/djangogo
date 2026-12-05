package orm_test

import (
	"context"
	"iter"
	"strings"
	"testing"
	"time"

	"github.com/oliverhaas/djangogo/djangotest"
	"github.com/oliverhaas/djangogo/orm"
)

// itArticle is Django's queries.Article.
type itArticle struct {
	ID      int64
	Name    string `orm:"max_length=20"`
	Created time.Time
}

// itPerson is Django's backends.Person.
type itPerson struct {
	ID        int64
	FirstName string `orm:"max_length=20"`
	LastName  string `orm:"max_length=20"`
}

// itModels returns the models of the iterator tests.
func itModels() []any {
	return []any{djangotest.App("queries", &itArticle{}, &itPerson{})}
}

// itSetUp creates the rows of QuerySetIteratorTests.setUpTestData.
func itSetUp(t *testing.T, db *orm.DB) {
	t.Helper()
	create(t, db, &itArticle{Name: "Article 1", Created: time.Now()})
	create(t, db, &itArticle{Name: "Article 2", Created: time.Now()})
}

// itCollect returns the rows of seq and the first error.
func itCollect[R any](seq iter.Seq2[R, error]) ([]R, error) {
	var out []R
	for r, err := range seq {
		if err != nil {
			return out, err
		}
		out = append(out, r)
	}
	return out, nil
}

// Ported from Django: tests/queries/test_iterator.py::QuerySetIteratorTests.test_iterator_invalid_chunk_size
//
// Go: chunkSize 0 means the default, as Django's chunk_size=None, so -1 is
// the invalid size.
func TestIteratorInvalidChunkSize(t *testing.T) {
	djangotest.EachDB(t, itModels(), func(t *testing.T, db *orm.DB) {
		itSetUp(t, db)
		_, err := itCollect(orm.Query[itArticle](db).Iterator(context.Background(), -1))
		assertErrorContains(t, err, "Chunk size must be strictly positive.")
	})
}

// No Go counterpart: tests/queries/test_iterator.py::QuerySetIteratorTests.test_default_iterator_chunk_size,
// tests/queries/test_iterator.py::QuerySetIteratorTests.test_iterator_chunk_size and tests/queries/test_iterator.py::QuerySetIteratorTests.test_no_chunked_reads (they mock Django's
// cursor_iter and features; TestPrefetchRelatedM2MPrefetchingIteratorWithChunks
// shows the chunks).

// TestIteratorRows checks that Iterator returns every row in order, with
// chunks smaller than the result and with the default chunk size.
func TestIteratorRows(t *testing.T) {
	djangotest.EachDB(t, itModels(), func(t *testing.T, db *orm.DB) {
		ctx := context.Background()
		for i := range 5 {
			create(t, db, &itPerson{FirstName: string(rune('a' + i))})
		}
		for _, size := range []int{0, 1, 2, 5, 6} {
			people, err := itCollect(orm.Query[itPerson](db).OrderBy("first_name").Iterator(ctx, size))
			if err != nil {
				t.Fatalf("Iterator(%d): %v", size, err)
			}
			var names []string
			for _, p := range people {
				names = append(names, p.FirstName)
			}
			djangotest.AssertEqual(t, strings.Join(names, ""), "abcde")
		}
		rows, err := itCollect(orm.Query[itPerson](db).OrderBy("first_name").ValuesList("first_name").Iterator(ctx, 2))
		if err != nil {
			t.Fatalf("ValuesList.Iterator: %v", err)
		}
		djangotest.AssertEqual(t, len(rows), 5)
		maps, err := itCollect(orm.Query[itPerson](db).Filter("first_name", "c").Values("first_name").Iterator(ctx, 0))
		if err != nil {
			t.Fatalf("Values.Iterator: %v", err)
		}
		djangotest.AssertEqual(t, maps, []map[string]any{{"first_name": "c"}})
		none, err := itCollect(orm.Query[itPerson](db).None().Iterator(ctx, 0))
		if err != nil || len(none) != 0 {
			t.Fatalf("None().Iterator = %v, %v", none, err)
		}
	})
}

// TestIteratorQueriesInLoop checks that the body of a loop over Iterator can
// run queries, outside a transaction and inside one, and that a break ends
// the iteration cleanly.
func TestIteratorQueriesInLoop(t *testing.T) {
	djangotest.EachDB(t, itModels(), func(t *testing.T, db *orm.DB) {
		ctx := context.Background()
		for i := range 3 {
			create(t, db, &itPerson{FirstName: string(rune('a' + i))})
		}
		run := func(ctx context.Context) error {
			seen := 0
			for p, err := range orm.Query[itPerson](db).OrderBy("id").Iterator(ctx, 1) {
				if err != nil {
					return err
				}
				p.LastName = "x"
				if err := orm.Query[itPerson](db).Save(ctx, &p); err != nil {
					return err
				}
				if seen++; seen == 2 {
					break
				}
			}
			return nil
		}
		if err := run(ctx); err != nil {
			t.Fatalf("outside a transaction: %v", err)
		}
		if err := db.Atomic(ctx, run); err != nil {
			t.Fatalf("in a transaction: %v", err)
		}
		n, err := orm.Query[itPerson](db).Filter("last_name", "x").Count(ctx)
		if err != nil || n != 2 {
			t.Fatalf("saved = %d, %v, want 2", n, err)
		}
	})
}

// ssCursor is a row of pg_cursors.
type ssCursor struct {
	name                         string
	holdable, binary, scrollable bool
}

// ssInspectCursors returns the open cursors of the session of ctx, Django's
// ServerSideCursorsPostgres.inspect_cursors. The driver runs the query of
// pg_cursors itself in the unnamed portal, which pg_cursors lists too, so
// the query leaves out the cursor without a name.
func ssInspectCursors(ctx context.Context, t *testing.T, db *orm.DB) []ssCursor {
	t.Helper()
	rows, err := db.QueryRows(ctx, "SELECT name, is_holdable, is_binary, is_scrollable FROM pg_cursors WHERE name <> ''")
	if err != nil {
		t.Fatalf("pg_cursors: %v", err)
	}
	defer func() { _ = rows.Close() }()
	var out []ssCursor
	for rows.Next() {
		var c ssCursor
		if err := rows.Scan(&c.name, &c.holdable, &c.binary, &c.scrollable); err != nil {
			t.Fatalf("pg_cursors: %v", err)
		}
		out = append(out, c)
	}
	return out
}

// ssEachPostgres runs fn in a transaction on PostgreSQL with the rows of
// ServerSideCursorsPostgres.setUpTestData, as Django's TestCase does.
func ssEachPostgres(t *testing.T, fn func(t *testing.T, ctx context.Context, db *orm.DB, p0, p1 *itPerson)) {
	t.Helper()
	djangotest.EachDB(t, itModels(), func(t *testing.T, db *orm.DB) {
		if db.Dialect().Name() != "postgres" {
			t.Skip("PostgreSQL tests")
		}
		p0 := create(t, db, &itPerson{FirstName: "a", LastName: "a"})
		p1 := create(t, db, &itPerson{FirstName: "b", LastName: "b"})
		err := db.Atomic(context.Background(), func(ctx context.Context) error {
			fn(t, ctx, db, p0, p1)
			return nil
		})
		if err != nil {
			t.Fatalf("Atomic: %v", err)
		}
	})
}

// ssAssertUsesCursor takes the first row of seq and asserts that want
// server-side cursors are open, Django's assertUsesCursor.
func ssAssertUsesCursor[R any](ctx context.Context, t *testing.T, db *orm.DB, seq iter.Seq2[R, error], want int) {
	t.Helper()
	next, stop := iter.Pull2(seq)
	defer stop()
	if _, err, ok := next(); !ok || err != nil {
		t.Fatalf("first row: ok=%v err=%v", ok, err)
	}
	cursors := ssInspectCursors(ctx, t, db)
	if len(cursors) != want {
		t.Fatalf("cursors = %v, want %d", cursors, want)
	}
	for _, c := range cursors {
		if !strings.Contains(c.name, "_djangogo_curs_") || c.scrollable || c.holdable || c.binary {
			t.Errorf("cursor %+v", c)
		}
	}
}

// Ported from Django: tests/backends/postgresql/test_server_side_cursors.py::ServerSideCursorsPostgres.test_server_side_cursor
func TestServerSideCursor(t *testing.T) {
	ssEachPostgres(t, func(t *testing.T, ctx context.Context, db *orm.DB, _, _ *itPerson) {
		ssAssertUsesCursor(ctx, t, db, orm.Query[itPerson](db).Iterator(ctx, 0), 1)
	})
}

// Ported from Django: tests/backends/postgresql/test_server_side_cursors.py::ServerSideCursorsPostgres.test_values
func TestServerSideCursorValues(t *testing.T) {
	ssEachPostgres(t, func(t *testing.T, ctx context.Context, db *orm.DB, _, _ *itPerson) {
		ssAssertUsesCursor(ctx, t, db, orm.Query[itPerson](db).Values("first_name").Iterator(ctx, 0), 1)
	})
}

// Ported from Django: tests/backends/postgresql/test_server_side_cursors.py::ServerSideCursorsPostgres.test_values_list
func TestServerSideCursorValuesList(t *testing.T) {
	ssEachPostgres(t, func(t *testing.T, ctx context.Context, db *orm.DB, _, _ *itPerson) {
		ssAssertUsesCursor(ctx, t, db, orm.Query[itPerson](db).ValuesList("first_name").Iterator(ctx, 0), 1)
	})
}

// Ported from Django: tests/backends/postgresql/test_server_side_cursors.py::ServerSideCursorsPostgres.test_values_list_flat
func TestServerSideCursorValuesListFlat(t *testing.T) {
	ssEachPostgres(t, func(t *testing.T, ctx context.Context, db *orm.DB, _, _ *itPerson) {
		ssAssertUsesCursor(ctx, t, db, orm.Query[itPerson](db).ValuesList("first_name").FlatIterator(ctx, 0), 1)
	})
}

// Ported from Django: tests/backends/postgresql/test_server_side_cursors.py::ServerSideCursorsPostgres.test_values_list_fields_not_equal_to_names
func TestServerSideCursorValuesListFieldsNotEqualToNames(t *testing.T) {
	ssEachPostgres(t, func(t *testing.T, ctx context.Context, db *orm.DB, _, _ *itPerson) {
		expr := orm.Count("id")
		qs := orm.Query[itPerson](db).Annotate("id__count", expr).ValuesList(expr, "id__count")
		ssAssertUsesCursor(ctx, t, db, qs.Iterator(ctx, 0), 1)
	})
}

// Ported from Django: tests/backends/postgresql/test_server_side_cursors.py::ServerSideCursorsPostgres.test_server_side_cursor_many_cursors
func TestServerSideCursorManyCursors(t *testing.T) {
	ssEachPostgres(t, func(t *testing.T, ctx context.Context, db *orm.DB, _, _ *itPerson) {
		next, stop := iter.Pull2(orm.Query[itPerson](db).Iterator(ctx, 0))
		defer stop()
		if _, err, ok := next(); !ok || err != nil {
			t.Fatalf("first row: ok=%v err=%v", ok, err)
		}
		ssAssertUsesCursor(ctx, t, db, orm.Query[itPerson](db).Iterator(ctx, 0), 2)
	})
}

// Ported from Django: tests/backends/postgresql/test_server_side_cursors.py::ServerSideCursorsPostgres.test_closed_server_side_cursor
func TestServerSideCursorClosed(t *testing.T) {
	ssEachPostgres(t, func(t *testing.T, ctx context.Context, db *orm.DB, _, _ *itPerson) {
		next, stop := iter.Pull2(orm.Query[itPerson](db).Iterator(ctx, 0))
		if _, err, ok := next(); !ok || err != nil {
			t.Fatalf("first row: ok=%v err=%v", ok, err)
		}
		stop()
		if cursors := ssInspectCursors(ctx, t, db); len(cursors) != 0 {
			t.Fatalf("cursors = %v, want none", cursors)
		}
	})
}

// No Go counterpart: tests/backends/postgresql/test_server_side_cursors.py::ServerSideCursorsPostgres.test_server_side_cursors_setting
// (there is no DISABLE_SERVER_SIDE_CURSORS setting).

// Ported from Django: tests/backends/postgresql/test_server_side_cursors.py::ServerSideCursorsPostgres.test_server_side_binding
//
// Go: the driver always binds parameters on the server; the OPTIONS
// variants have no counterpart.
func TestServerSideCursorBinding(t *testing.T) {
	ssEachPostgres(t, func(t *testing.T, ctx context.Context, db *orm.DB, p0, p1 *itPerson) {
		qs := orm.Query[itPerson](db).OrderBy(orm.Coalesce("first_name", orm.Value(""))).Distinct()
		people, err := itCollect(qs.Iterator(ctx, 0))
		if err != nil {
			t.Fatalf("Iterator: %v", err)
		}
		djangotest.AssertEqual(t, people, []itPerson{*p0, *p1})
	})
}
