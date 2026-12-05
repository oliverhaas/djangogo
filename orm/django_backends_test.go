package orm_test

import (
	"context"
	"fmt"
	"log/slog"
	"strings"
	"testing"
	"time"

	"github.com/oliverhaas/djangogo/djangotest"
	"github.com/oliverhaas/djangogo/orm"
)

// bkReporter is Django's backends.Reporter.
type bkReporter struct {
	ID        int64
	FirstName string `orm:"max_length=30"`
	LastName  string `orm:"max_length=30"`
}

// bkReporterProxy is Django's backends.ReporterProxy.
type bkReporterProxy struct{ bkReporter }

// Meta makes bkReporterProxy a proxy of bkReporter.
func (bkReporterProxy) Meta() orm.Meta { return orm.Meta{Proxy: true} }

// bkArticle is Django's backends.Article.
type bkArticle struct {
	ID            int64
	Headline      string                  `orm:"max_length=100"`
	PubDate       time.Time               `orm:"type=date"`
	Reporter      orm.FK[bkReporter]      `orm:"on_delete=cascade"`
	ReporterProxy orm.FK[bkReporterProxy] `orm:"null;on_delete=set_null;related_name=reporter_proxy"`
}

// bkSQLKeywordsModel is Django's backends.SQLKeywordsModel.
type bkSQLKeywordsModel struct {
	ID       int64              `orm:"column=select"`
	Reporter orm.FK[bkReporter] `orm:"on_delete=cascade;column=where"`
}

// Meta sets the SQL keyword table name of Django's backends.SQLKeywordsModel.
func (bkSQLKeywordsModel) Meta() orm.Meta { return orm.Meta{Table: "order"} }

// bkPost is Django's backends.Post.
type bkPost struct {
	ID   int64
	Name string `orm:"max_length=30"`
	Text string `orm:"type=text"`
}

// Meta sets the mixed-case table name of Django's backends.Post.
func (bkPost) Meta() orm.Meta { return orm.Meta{Table: "CaseSensitive_Post"} }

// bkAuthor is Django's backends.Author.
type bkAuthor struct {
	ID   int64
	Name string `orm:"max_length=255;unique"`
}

// bkBook is Django's backends.Book with a primary-key foreign key to bkAuthor.
type bkBook struct {
	ID     int64
	Author orm.FK[bkAuthor] `orm:"on_delete=cascade"`
}

// bkModels returns the models of Django's backends test app.
func bkModels() []any {
	return []any{djangotest.App("backends",
		&bkReporter{}, &bkReporterProxy{}, &bkArticle{}, &bkSQLKeywordsModel{}, &bkPost{}, &bkAuthor{}, &bkBook{},
	)}
}

// Ported from Django: tests/backends/tests.py::FkConstraintsTests.test_check_constraints
// Check that CheckForeignKeys reports a row whose foreign key refers to a missing row inside Atomic.
func TestBackendsCheckConstraints(t *testing.T) {
	djangotest.EachDB(t, bkModels(), func(t *testing.T, db *orm.DB) {
		ctx := context.Background()
		r := create(t, db, &bkReporter{FirstName: "John", LastName: "Smith"})

		err := db.Atomic(ctx, func(txCtx context.Context) error {
			err := orm.Query[bkArticle](db).Create(txCtx, &bkArticle{
				Headline: "Test article",
				PubDate:  day(2010, 9, 4),
				Reporter: fkTo[bkReporter](r.ID),
			})
			if err != nil {
				t.Fatalf("Create: %v", err)
			}
			a, err := orm.Query[bkArticle](db).Get(txCtx, "headline", "Test article")
			if err != nil {
				t.Fatalf("Get: %v", err)
			}
			a.Reporter = fkTo[bkReporter](30)
			if err := orm.Query[bkArticle](db).Save(txCtx, &a); err != nil {
				t.Fatalf("Save inside Atomic: %v", err)
			}
			checkErr := orm.CheckForeignKeys(txCtx, db, "backends_bkarticle")
			djangotest.AssertErrorIs(t, checkErr, orm.ErrIntegrity)
			djangotest.AssertErrorIs(t, checkErr, orm.ErrForeignKeyViolation)
			if db.Dialect().Name() == "sqlite" && checkErr != nil {
				want := "The row in table 'backends_bkarticle' with primary key '1' has an invalid foreign key: " +
					"backends_bkarticle.reporter_id contains a value '30' that does not have a corresponding value in backends_bkreporter.id."
				djangotest.AssertEqual(t, checkErr.Error(), want)
			}
			return db.SetRollback(txCtx, true)
		})
		if err != nil {
			t.Fatalf("Atomic: %v", err)
		}
	})
}

// Ported from Django: tests/backends/tests.py::FkConstraintsTests.test_check_constraints_sql_keywords
// Check that CheckForeignKeys quotes table and column names that are SQL keywords.
func TestBackendsCheckConstraintsSQLKeywords(t *testing.T) {
	djangotest.EachDB(t, bkModels(), func(t *testing.T, db *orm.DB) {
		ctx := context.Background()
		r := create(t, db, &bkReporter{FirstName: "John", LastName: "Smith"})

		err := db.Atomic(ctx, func(txCtx context.Context) error {
			obj := &bkSQLKeywordsModel{Reporter: fkTo[bkReporter](r.ID)}
			if err := orm.Query[bkSQLKeywordsModel](db).Create(txCtx, obj); err != nil {
				t.Fatalf("Create: %v", err)
			}
			loaded, err := orm.Query[bkSQLKeywordsModel](db).Get(txCtx, "pk", obj.ID)
			if err != nil {
				t.Fatalf("Get: %v", err)
			}
			loaded.Reporter = fkTo[bkReporter](30)
			if err := orm.Query[bkSQLKeywordsModel](db).Save(txCtx, &loaded); err != nil {
				t.Fatalf("Save inside Atomic: %v", err)
			}
			checkErr := orm.CheckForeignKeys(txCtx, db, "order")
			djangotest.AssertErrorIs(t, checkErr, orm.ErrIntegrity)
			djangotest.AssertErrorIs(t, checkErr, orm.ErrForeignKeyViolation)
			if db.Dialect().Name() == "sqlite" && checkErr != nil {
				want := "The row in table 'order' with primary key '1' has an invalid foreign key: " +
					"order.where contains a value '30' that does not have a corresponding value in backends_bkreporter.id."
				djangotest.AssertEqual(t, checkErr.Error(), want)
			}
			return db.SetRollback(txCtx, true)
		})
		if err != nil {
			t.Fatalf("Atomic: %v", err)
		}
	})
}

// Ported from Django: tests/backends/tests.py::SequenceResetTest.test_generic_relation
// Check that ResetSequences advances the primary-key sequence past an explicit key on a mixed-case table.
func TestBackendsSequenceResetGenericRelation(t *testing.T) {
	djangotest.EachDB(t, bkModels(), func(t *testing.T, db *orm.DB) {
		ctx := context.Background()
		create(t, db, &bkPost{ID: 10, Name: "1st post", Text: "hello world"})

		postModel, ok := db.Registry().ModelOf(bkPost{})
		if !ok {
			t.Fatal("bkPost not registered")
		}
		if err := orm.ResetSequences(ctx, db, postModel); err != nil {
			t.Fatalf("ResetSequences: %v", err)
		}

		obj := create(t, db, &bkPost{Name: "New post", Text: "goodbye world"})
		djangotest.AssertEqual(t, obj.ID, int64(11))
	})
}

// Ported from Django: tests/backends/base/test_operations.py::SqlFlushTests.test_sql_flush_no_tables
// Check that Flush with no tables does nothing and leaves existing rows intact.
func TestBackendsSQLFlushNoTables(t *testing.T) {
	djangotest.EachDB(t, bkModels(), func(t *testing.T, db *orm.DB) {
		djangotest.AssertEqual(t, len(db.SQLFlush(nil, false)), 0)
		ctx := context.Background()
		create(t, db, &bkAuthor{Name: "George Orwell"})
		if err := orm.Flush(ctx, db); err != nil {
			t.Fatalf("Flush(): %v", err)
		}
		djangotest.AssertEqual(t, mustCount(t, orm.Query[bkAuthor](db)), int64(1))
	})
}

// Ported from Django: tests/backends/base/test_operations.py::SqlFlushTests.test_execute_sql_flush_statements
// Check that Flush empties the named tables and restarts their auto primary keys at 1.
func TestBackendsExecuteSQLFlushStatements(t *testing.T) {
	djangotest.EachDB(t, bkModels(), func(t *testing.T, db *orm.DB) {
		ctx := context.Background()
		err := db.Atomic(ctx, func(txCtx context.Context) error {
			orwell := &bkAuthor{Name: "George Orwell"}
			if err := orm.Query[bkAuthor](db).Create(txCtx, orwell); err != nil {
				return err
			}
			if err := orm.Query[bkBook](db).Create(txCtx, &bkBook{Author: fkTo[bkAuthor](orwell.ID)}); err != nil {
				return err
			}
			lee := &bkAuthor{Name: "Harper Lee"}
			if err := orm.Query[bkAuthor](db).Create(txCtx, lee); err != nil {
				return err
			}
			if err := orm.Query[bkBook](db).Create(txCtx, &bkBook{Author: fkTo[bkAuthor](lee.ID)}); err != nil {
				return err
			}
			if err := orm.Query[bkBook](db).Create(txCtx, &bkBook{Author: fkTo[bkAuthor](lee.ID)}); err != nil {
				return err
			}
			return nil
		})
		if err != nil {
			t.Fatalf("seed Atomic: %v", err)
		}
		djangotest.AssertEqual(t, mustCount(t, orm.Query[bkAuthor](db)), int64(2))
		djangotest.AssertEqual(t, mustCount(t, orm.Query[bkBook](db)), int64(3))

		err = db.Atomic(ctx, func(txCtx context.Context) error {
			return orm.Flush(txCtx, db, "backends_bkauthor", "backends_bkbook")
		})
		if err != nil {
			t.Fatalf("Flush: %v", err)
		}

		err = db.Atomic(ctx, func(txCtx context.Context) error {
			nAuthors, err := orm.Query[bkAuthor](db).Count(txCtx)
			if err != nil {
				return err
			}
			djangotest.AssertEqual(t, nAuthors, int64(0))
			nBooks, err := orm.Query[bkBook](db).Count(txCtx)
			if err != nil {
				return err
			}
			djangotest.AssertEqual(t, nBooks, int64(0))

			author := &bkAuthor{Name: "F. Scott Fitzgerald"}
			if err := orm.Query[bkAuthor](db).Create(txCtx, author); err != nil {
				return err
			}
			djangotest.AssertEqual(t, author.ID, int64(1))
			book := &bkBook{Author: fkTo[bkAuthor](author.ID)}
			if err := orm.Query[bkBook](db).Create(txCtx, book); err != nil {
				return err
			}
			djangotest.AssertEqual(t, book.ID, int64(1))
			return nil
		})
		if err != nil {
			t.Fatalf("verify Atomic: %v", err)
		}
	})
}

// bkObject is Django's backends.Object.
type bkObject struct {
	ID             int64
	RelatedObjects orm.M2M[bkObject]         `orm:"db_constraint=false;symmetrical=false"`
	ObjRef         orm.FK[bkObjectReference] `orm:"null;on_delete=cascade"`
}

// bkObjectReference is Django's backends.ObjectReference.
type bkObjectReference struct {
	ID  int64
	Obj orm.FK[bkObject] `orm:"on_delete=cascade;db_constraint=false"`
}

// bkDBConstraintModels returns the models of Django's DBConstraintTestCase.
func bkDBConstraintModels() []any {
	return []any{djangotest.App("backends", &bkObject{}, &bkObjectReference{})}
}

// Ported from Django: tests/backends/tests.py::DBConstraintTestCase.test_can_reference_existent
func TestBackendsDBConstraintCanReferenceExistent(t *testing.T) {
	djangotest.EachDB(t, bkDBConstraintModels(), func(t *testing.T, db *orm.DB) {
		ctx := context.Background()
		obj := create(t, db, &bkObject{})
		ref := create(t, db, &bkObjectReference{Obj: fkTo[bkObject](obj.ID)})
		got, err := ref.Obj.Fetch(ctx, db)
		if err != nil {
			t.Fatalf("ref.obj: %v", err)
		}
		djangotest.AssertEqual(t, got.ID, obj.ID)

		fetched := mustGet(t, orm.Query[bkObjectReference](db), "obj", obj.ID)
		got, err = fetched.Obj.Fetch(ctx, db)
		if err != nil {
			t.Fatalf("ref.obj: %v", err)
		}
		djangotest.AssertEqual(t, got.ID, obj.ID)
	})
}

// Ported from Django: tests/backends/tests.py::DBConstraintTestCase.test_can_reference_non_existent
func TestBackendsDBConstraintCanReferenceNonExistent(t *testing.T) {
	djangotest.EachDB(t, bkDBConstraintModels(), func(t *testing.T, db *orm.DB) {
		ctx := context.Background()
		exists, err := orm.Query[bkObject](db).Filter("id", 12345).Exists(ctx)
		if err != nil {
			t.Fatalf("Exists: %v", err)
		}
		djangotest.AssertEqual(t, exists, false)
		ref := create(t, db, &bkObjectReference{Obj: fkTo[bkObject](12345)})
		refNew := mustGet(t, orm.Query[bkObjectReference](db), "obj_id", 12345)
		djangotest.AssertEqual(t, refNew.ID, ref.ID)

		_, err = ref.Obj.Fetch(ctx, db)
		djangotest.AssertErrorIs(t, err, orm.ErrDoesNotExist)
	})
}

// Ported from Django: tests/backends/tests.py::DBConstraintTestCase.test_many_to_many
func TestBackendsDBConstraintManyToMany(t *testing.T) {
	djangotest.EachDB(t, bkDBConstraintModels(), func(t *testing.T, db *orm.DB) {
		ctx := context.Background()
		obj := create(t, db, &bkObject{})
		related := orm.Many[bkObject](db, obj, "related_objects")
		if err := related.Create(ctx, &bkObject{}); err != nil {
			t.Fatalf("obj.related_objects.create: %v", err)
		}
		djangotest.AssertEqual(t, mustCount(t, orm.Query[bkObject](db)), int64(2))
		count := func() int64 {
			t.Helper()
			n, err := related.Count(ctx)
			if err != nil {
				t.Fatalf("obj.related_objects.count: %v", err)
			}
			return n
		}
		djangotest.AssertEqual(t, count(), int64(1))

		// The intermediary model has no Go type, so the row goes in with SQL.
		through := "backends_bkobject_related_objects"
		insert := fmt.Sprintf("INSERT INTO %s (from_bkobject_id, to_bkobject_id) VALUES (%d, 12345)", through, obj.ID)
		if _, err := db.SQL().ExecContext(ctx, insert); err != nil {
			t.Fatalf("create the intermediary row: %v", err)
		}
		djangotest.AssertEqual(t, count(), int64(1))
		var rows int64
		if err := db.SQL().QueryRowContext(ctx, "SELECT COUNT(*) FROM "+through).Scan(&rows); err != nil {
			t.Fatalf("count the intermediary rows: %v", err)
		}
		djangotest.AssertEqual(t, rows, int64(2))
	})
}

// bkPerson is Django's backends.Person.
type bkPerson struct {
	ID        int64
	FirstName string `orm:"max_length=20"`
	LastName  string `orm:"max_length=20"`
}

// Meta sets the table name of Django's backends.Person.
func (bkPerson) Meta() orm.Meta { return orm.Meta{Table: "backends_person"} }

// bkTag is Django's backends.Tag without its generic foreign key.
type bkTag struct {
	ID   int64
	Name string `orm:"max_length=30"`
}

// Meta sets the table name of Django's backends.Tag.
func (bkTag) Meta() orm.Meta { return orm.Meta{Table: "backends_tag"} }

// bkFlushTables returns the tables of bkPerson and bkTag on db.
func bkFlushTables(t *testing.T, db *orm.DB) []string {
	t.Helper()
	models := []any{bkPerson{}, bkTag{}}
	tables := make([]string, 0, len(models))
	for _, v := range models {
		m, ok := db.Registry().ModelOf(v)
		if !ok {
			t.Fatalf("%T not registered", v)
		}
		tables = append(tables, m.Table())
	}
	return tables
}

// bkFlushModels returns the models of the sql_flush tests.
func bkFlushModels() []any {
	return []any{djangotest.App("backends", &bkPerson{}, &bkTag{})}
}

// Ported from Django: tests/backends/postgresql/test_operations.py::PostgreSQLOperationsTests.test_sql_flush
func TestBackendsPostgreSQLSQLFlush(t *testing.T) {
	db := djangotest.NewPostgresDB(t, bkFlushModels()...)
	djangotest.AssertEqual(t, db.SQLFlush(bkFlushTables(t, db), false),
		[]string{`TRUNCATE "backends_person", "backends_tag";`})
}

// No Go counterpart: tests/backends/postgresql/test_operations.py::PostgreSQLOperationsTests.test_sql_flush_allow_cascade: SQLFlush has no allow_cascade, which only Django's test framework uses.
// No Go counterpart: tests/backends/postgresql/test_operations.py::PostgreSQLOperationsTests.test_sql_flush_sequences_allow_cascade: SQLFlush has no allow_cascade, which only Django's test framework uses.

// Ported from Django: tests/backends/postgresql/test_operations.py::PostgreSQLOperationsTests.test_sql_flush_sequences
func TestBackendsPostgreSQLSQLFlushSequences(t *testing.T) {
	db := djangotest.NewPostgresDB(t, bkFlushModels()...)
	djangotest.AssertEqual(t, db.SQLFlush(bkFlushTables(t, db), true),
		[]string{`TRUNCATE "backends_person", "backends_tag" RESTART IDENTITY;`})
}

// Ported from Django: tests/backends/sqlite/test_operations.py::SQLiteOperationsTests.test_sql_flush
func TestBackendsSQLiteSQLFlush(t *testing.T) {
	db := djangotest.NewDB(t, bkFlushModels()...)
	djangotest.AssertEqual(t, db.SQLFlush(bkFlushTables(t, db), false), []string{
		`DELETE FROM "backends_person";`,
		`DELETE FROM "backends_tag";`,
	})
}

// No Go counterpart: tests/backends/sqlite/test_operations.py::SQLiteOperationsTests.test_sql_flush_allow_cascade: SQLFlush has no allow_cascade, which only Django's test framework uses.
// No Go counterpart: tests/backends/sqlite/test_operations.py::SQLiteOperationsTests.test_sql_flush_sequences_allow_cascade: SQLFlush has no allow_cascade, which only Django's test framework uses.

// Ported from Django: tests/backends/sqlite/test_operations.py::SQLiteOperationsTests.test_sql_flush_sequences
func TestBackendsSQLiteSQLFlushSequences(t *testing.T) {
	db := djangotest.NewDB(t, bkFlushModels()...)
	djangotest.AssertEqual(t, db.SQLFlush(bkFlushTables(t, db), true), []string{
		`DELETE FROM "backends_person";`,
		`DELETE FROM "backends_tag";`,
		`UPDATE "sqlite_sequence" SET "seq" = 0 WHERE "name" IN ('backends_person', 'backends_tag');`,
	})
}

// bkQueryRow runs query with args on db and scans its first row into dest.
func bkQueryRow(t *testing.T, db *orm.DB, query string, args []any, dest ...any) {
	t.Helper()
	rows, err := db.QueryRows(context.Background(), query, args...)
	if err != nil {
		t.Fatalf("%s: %v", query, err)
	}
	defer rows.Close()
	if !rows.Next() {
		t.Fatalf("%s: no row: %v", query, rows.Err())
	}
	if err := rows.Scan(dest...); err != nil {
		t.Fatalf("%s: scan: %v", query, err)
	}
}

// bkSchoolClass is Django's backends.SchoolClass without its manager, which
// the ported tests do not use.
type bkSchoolClass struct {
	ID          int64
	Year        int    `orm:"type=positive_int"`
	Day         string `orm:"max_length=9;blank"`
	LastUpdated time.Time
}

// Meta sets the table name of Django's backends.SchoolClass.
func (bkSchoolClass) Meta() orm.Meta { return orm.Meta{Table: "backends_schoolclass"} }

// bkSchoolClassModels returns the models of Django's DateQuotingTest.
func bkSchoolClassModels() []any {
	return []any{djangotest.App("backends", &bkSchoolClass{})}
}

// Ported from Django: tests/backends/tests.py::DateQuotingTest.test_django_date_trunc
func TestBackendsDateQuotingDjangoDateTrunc(t *testing.T) {
	djangotest.EachDB(t, bkSchoolClassModels(), func(t *testing.T, db *orm.DB) {
		create(t, db, &bkSchoolClass{Year: 2009, LastUpdated: day(2010, 2, 20)})
		years, err := orm.Query[bkSchoolClass](db).Dates(context.Background(), "last_updated", "year", "ASC")
		if err != nil {
			t.Fatalf("Dates: %v", err)
		}
		djangotest.AssertEqual(t, years, []orm.Date{orm.NewDate(2010, time.January, 1)})
	})
}

// Ported from Django: tests/backends/tests.py::DateQuotingTest.test_django_date_extract
func TestBackendsDateQuotingDjangoDateExtract(t *testing.T) {
	djangotest.EachDB(t, bkSchoolClassModels(), func(t *testing.T, db *orm.DB) {
		create(t, db, &bkSchoolClass{Year: 2009, LastUpdated: day(2010, 2, 20)})
		djangotest.AssertEqual(t, mustCount(t, orm.Query[bkSchoolClass](db).Filter("last_updated__day", 20)), int64(1))
	})
}

// No Go counterpart: tests/backends/tests.py::LastExecutedQueryTest.test_last_executed_query_without_previous_query: database/sql sends the SQL and its arguments apart, so Go has no last_executed_query.
// No Go counterpart: tests/backends/tests.py::LastExecutedQueryTest.test_query_encoding: database/sql sends the SQL and its arguments apart, so Go has no last_executed_query.
// No Go counterpart: tests/backends/tests.py::LastExecutedQueryTest.test_last_executed_query: database/sql sends the SQL and its arguments apart, so Go has no last_executed_query.
// No Go counterpart: tests/backends/tests.py::LastExecutedQueryTest.test_last_executed_query_dict: database/sql sends the SQL and its arguments apart, so Go has no last_executed_query.
// No Go counterpart: tests/backends/tests.py::LastExecutedQueryTest.test_last_executed_query_dict_overlap_keys: database/sql sends the SQL and its arguments apart, so Go has no last_executed_query.
// No Go counterpart: tests/backends/tests.py::LastExecutedQueryTest.test_last_executed_query_with_duplicate_params: database/sql sends the SQL and its arguments apart, so Go has no last_executed_query.

// Ported from Django: tests/backends/tests.py::LastExecutedQueryTest.test_debug_sql
// Go: CaptureQueries stands in for connection.queries, which needs no DEBUG.
func TestBackendsLastExecutedQueryDebugSQL(t *testing.T) {
	djangotest.EachDB(t, bkModels(), func(t *testing.T, db *orm.DB) {
		qc := djangotest.CaptureQueries(db)
		mustAll(t, orm.Query[bkReporter](db).Filter("first_name", "test"))
		qc.Stop()
		queries := qc.Queries()
		if len(queries) == 0 {
			t.Fatal("no query captured")
		}
		reporter, ok := db.Registry().ModelOf(bkReporter{})
		if !ok {
			t.Fatal("bkReporter not registered")
		}
		sql := strings.ToLower(queries[len(queries)-1].SQL)
		if !strings.Contains(sql, "select") || !strings.Contains(sql, reporter.Table()) {
			t.Errorf("last query %q, want a select of %s", sql, reporter.Table())
		}
	})
}

// bkSquare is Django's backends.Square.
type bkSquare struct {
	ID     int64
	Root   int
	Square int `orm:"type=positive_int;db_default=9"`
}

// Meta sets the table name of Django's backends.Square.
func (bkSquare) Meta() orm.Meta { return orm.Meta{Table: "backends_square"} }

// bkSquareModels returns the models of the tests of Django's backends.Square.
func bkSquareModels() []any {
	return []any{djangotest.App("backends", &bkSquare{})}
}

// Ported from Django: tests/backends/tests.py::ParameterHandlingTest.test_bad_parameter_count
// Go: database/sql has no executemany, so Exec runs the statement once. The
// SQLite driver ignores extra arguments, so only PostgreSQL checks too many.
func TestBackendsBadParameterCount(t *testing.T) {
	djangotest.EachDB(t, bkSquareModels(), func(t *testing.T, db *orm.DB) {
		ctx := context.Background()
		query := `INSERT INTO "backends_square" ("root", "square") VALUES (?, ?)`
		if db.Dialect().Name() == "postgres" {
			if _, err := db.Exec(ctx, query, 1, 2, 3); err == nil {
				t.Error("Exec of two parameters with three arguments succeeded")
			}
		}
		if _, err := db.Exec(ctx, query, 1); err == nil {
			t.Error("Exec of two parameters with one argument succeeded")
		}
	})
}

// VeryLongModelNameZZZZZZZZZZZZZZZZZZZZZZZZZZZZZZZZZZZZZZZZZZ is Django's
// backends model of the same name. It keeps Django's model name, since the
// columns of its join table are named after it. Go does not shorten long
// names, so the model sets the table names that Django's truncate_name gives
// on PostgreSQL.
type VeryLongModelNameZZZZZZZZZZZZZZZZZZZZZZZZZZZZZZZZZZZZZZZZZZ struct {
	PrimaryKeyIsQuiteLong int64             `orm:"pk;column=primary_key_is_quite_long_zzzzzzzzzzzzzzzzzzzzzzzzzzzzzzzzzzzzz"`
	CharfieldIsQuiteLong  string            `orm:"max_length=100;column=charfield_is_quite_long_zzzzzzzzzzzzzzzzzzzzzzzzzzzzzzzzzzzzzzz"`
	M2MAlsoQuiteLong      orm.M2M[bkPerson] `orm:"blank;db_table=backends_verylongmodelnamezzzzzzzzzzzzzzzzzzzzzzzzzzzzzzzzzf2e9"`
}

// Meta sets the table name that Django's truncate_name gives on PostgreSQL.
func (VeryLongModelNameZZZZZZZZZZZZZZZZZZZZZZZZZZZZZZZZZZZZZZZZZZ) Meta() orm.Meta {
	return orm.Meta{Table: "backends_verylongmodelnamezzzzzzzzzzzzzzzzzzzzzzzzzzzzzzzzza71e"}
}

// bkLongNameModels returns the models of Django's LongNameTest.
func bkLongNameModels() []any {
	return []any{djangotest.App("backends", &bkPerson{}, &VeryLongModelNameZZZZZZZZZZZZZZZZZZZZZZZZZZZZZZZZZZZZZZZZZZ{})}
}

// Ported from Django: tests/backends/tests.py::LongNameTest.test_sequence_name_length_limits_create
// Go: the model names its tables, see its doc.
func TestBackendsSequenceNameLengthLimitsCreate(t *testing.T) {
	djangotest.EachDB(t, bkLongNameModels(), func(t *testing.T, db *orm.DB) {
		create(t, db, &VeryLongModelNameZZZZZZZZZZZZZZZZZZZZZZZZZZZZZZZZZZZZZZZZZZ{})
	})
}

// Ported from Django: tests/backends/tests.py::LongNameTest.test_sequence_name_length_limits_m2m
// Go: the model names its tables, see its doc.
func TestBackendsSequenceNameLengthLimitsM2M(t *testing.T) {
	djangotest.EachDB(t, bkLongNameModels(), func(t *testing.T, db *orm.DB) {
		obj := create(t, db, &VeryLongModelNameZZZZZZZZZZZZZZZZZZZZZZZZZZZZZZZZZZZZZZZZZZ{})
		relObj := create(t, db, &bkPerson{FirstName: "Django", LastName: "Reinhardt"})
		if err := orm.Many[bkPerson](db, obj, "M2MAlsoQuiteLong").Add(context.Background(), relObj); err != nil {
			t.Fatalf("Add: %v", err)
		}
	})
}

// Ported from Django: tests/backends/tests.py::LongNameTest.test_sequence_name_length_limits_flush
// Go: the model names its tables, see its doc.
func TestBackendsSequenceNameLengthLimitsFlush(t *testing.T) {
	djangotest.EachDB(t, bkLongNameModels(), func(t *testing.T, db *orm.DB) {
		m, ok := db.Registry().ModelOf(VeryLongModelNameZZZZZZZZZZZZZZZZZZZZZZZZZZZZZZZZZZZZZZZZZZ{})
		if !ok {
			t.Fatal("VeryLongModelNameZZZZZZZZZZZZZZZZZZZZZZZZZZZZZZZZZZZZZZZZZZ not registered")
		}
		tables := make([]string, 0, 1+len(m.ManyToMany()))
		tables = append(tables, m.Table())
		for _, f := range m.ManyToMany() {
			tables = append(tables, f.Rel.Through.Table())
		}
		err := db.Atomic(context.Background(), func(ctx context.Context) error {
			return orm.Flush(ctx, db, tables...)
		})
		if err != nil {
			t.Fatalf("Flush: %v", err)
		}
	})
}

// Go: tests/backends/tests.py::ConnectionCreatedSignalTest.test_signal is TestConnectionCreatedSignal in django_backends_signals_test.go of the root package, with Application.ConnectionCreated.

// Ported from Django: tests/backends/tests.py::EscapingChecks.test_paramless_no_escaping
// Go: a "?" inside quotes is no parameter either.
func TestBackendsParamlessNoEscaping(t *testing.T) {
	djangotest.EachDB(t, nil, func(t *testing.T, db *orm.DB) {
		var got string
		bkQueryRow(t, db, "SELECT '%s'", nil, &got)
		djangotest.AssertEqual(t, got, "%s")
		bkQueryRow(t, db, "SELECT '?'", nil, &got)
		djangotest.AssertEqual(t, got, "?")
	})
}

// Ported from Django: tests/backends/tests.py::EscapingChecks.test_parameter_escaping
// Go: the parameter is "?", so "%" needs no escape. The cast gives the
// parameter a type, which PostgreSQL needs to prepare the statement.
func TestBackendsParameterEscaping(t *testing.T) {
	djangotest.EachDB(t, nil, func(t *testing.T, db *orm.DB) {
		var percent, param string
		bkQueryRow(t, db, "SELECT '%', CAST(? AS TEXT)", []any{"%d"}, &percent, &param)
		djangotest.AssertEqual(t, [2]string{percent, param}, [2]string{"%", "%d"})
	})
}

// No Go counterpart: tests/backends/tests.py::EscapingChecksDebug.test_paramless_no_escaping: DEBUG adds no cursor wrapper in Go, so EscapingChecks covers it.
// No Go counterpart: tests/backends/tests.py::EscapingChecksDebug.test_parameter_escaping: DEBUG adds no cursor wrapper in Go, so EscapingChecks covers it.

// No Go counterpart: tests/backends/tests.py::BackendTestCase.test_cursor_executemany: database/sql has no executemany.
// No Go counterpart: tests/backends/tests.py::BackendTestCase.test_cursor_executemany_with_empty_params_list: database/sql has no executemany.
// No Go counterpart: tests/backends/tests.py::BackendTestCase.test_cursor_executemany_with_iterator: database/sql has no executemany.
// No Go counterpart: tests/backends/tests.py::BackendTestCase.test_cursor_execute_with_pyformat: database/sql has no pyformat parameters.
// No Go counterpart: tests/backends/tests.py::BackendTestCase.test_cursor_executemany_with_pyformat: database/sql has no executemany or pyformat parameters.
// No Go counterpart: tests/backends/tests.py::BackendTestCase.test_cursor_executemany_with_pyformat_iterator: database/sql has no executemany or pyformat parameters.

// Ported from Django: tests/backends/tests.py::BackendTestCase.test_unicode_fetches
// Go: database/sql reads the rows one by one, so Next and Scan stand in for
// fetchone, fetchmany and fetchall.
func TestBackendsUnicodeFetches(t *testing.T) {
	djangotest.EachDB(t, bkFlushModels(), func(t *testing.T, db *orm.DB) {
		for _, name := range [][2]string{{"John", "Doe"}, {"Jane", "Doe"}, {"Mary", "Agnelline"}, {"Peter", "Parker"}, {"Clark", "Kent"}} {
			create(t, db, &bkPerson{FirstName: name[0], LastName: name[1]})
		}
		rows, err := db.QueryRows(context.Background(), `SELECT "first_name", "last_name" FROM "backends_person" ORDER BY "first_name"`)
		if err != nil {
			t.Fatalf("QueryRows: %v", err)
		}
		defer rows.Close()
		var got [][2]string
		for rows.Next() {
			var first, last string
			if err := rows.Scan(&first, &last); err != nil {
				t.Fatalf("Scan: %v", err)
			}
			got = append(got, [2]string{first, last})
		}
		if err := rows.Err(); err != nil {
			t.Fatalf("rows: %v", err)
		}
		djangotest.AssertEqual(t, got, [][2]string{
			{"Clark", "Kent"}, {"Jane", "Doe"}, {"John", "Doe"}, {"Mary", "Agnelline"}, {"Peter", "Parker"},
		})
	})
}

// No Go counterpart: tests/backends/tests.py::BackendTestCase.test_unicode_password: the driver takes the password from the DSN, and Go strings are UTF-8.
// No Go counterpart: tests/backends/tests.py::BackendTestCase.test_database_operations_helper_class: Go has no connection.ops object.
// No Go counterpart: tests/backends/tests.py::BackendTestCase.test_database_operations_init: Go has no connection.ops object.
// No Go counterpart: tests/backends/tests.py::BackendTestCase.test_cached_db_features: Features is a struct of the dialect, not cached properties.

// Ported from Django: tests/backends/tests.py::BackendTestCase.test_duplicate_table_error
func TestBackendsDuplicateTableError(t *testing.T) {
	djangotest.EachDB(t, bkModels(), func(t *testing.T, db *orm.DB) {
		article, ok := db.Registry().ModelOf(bkArticle{})
		if !ok {
			t.Fatal("bkArticle not registered")
		}
		if _, err := db.Exec(context.Background(), "CREATE TABLE "+article.Table()+" (id INTEGER);"); err == nil {
			t.Error("CREATE TABLE of an existing table succeeded")
		}
	})
}

// No Go counterpart: tests/backends/tests.py::BackendTestCase.test_cursor_contextmanager: Go has no cursor objects; database/sql closes its rows and statements.
// No Go counterpart: tests/backends/tests.py::BackendTestCase.test_cursor_contextmanager_closing: Go has no cursor objects; database/sql closes its rows and statements.
// No Go counterpart: tests/backends/tests.py::BackendTestCase.test_is_usable_after_database_disconnects: database/sql checks and replaces the connections of its pool.

// Ported from Django: tests/backends/tests.py::BackendTestCase.test_queries
// Go: CaptureQueries stands in for connection.queries. The half on
// executemany has no counterpart, since database/sql has no executemany.
func TestBackendsQueries(t *testing.T) {
	djangotest.EachDB(t, nil, func(t *testing.T, db *orm.DB) {
		qc := djangotest.CaptureQueries(db)
		var one int
		bkQueryRow(t, db, "SELECT 1", nil, &one)
		qc.Stop()
		queries := qc.Queries()
		djangotest.AssertEqual(t, len(queries), 1)
		if len(queries) == 1 {
			djangotest.AssertEqual(t, queries[0].SQL, "SELECT 1")
		}
	})
}

// No Go counterpart: tests/backends/tests.py::BackendTestCase.test_queries_limit: the orm.QueryLog keeps the last 9000 statements and warns of none it drops; the test lowers Django's queries_limit, a class attribute, to 3.

// Ported from Django: tests/backends/tests.py::BackendTestCase.test_queries_logger
// Go: the record is a slog.Record at the level Debug, to the logger of
// SetQueryLogger. Its message is Django's message with the arguments
// filled in, and its attributes are Django's extra. Go has no
// format_debug_sql.
func TestBackendsQueriesLogger(t *testing.T) {
	djangotest.EachDB(t, nil, func(t *testing.T, db *orm.DB) {
		logs := logQueries(db)
		const query = "select 1"
		if _, err := db.Exec(context.Background(), query); err != nil {
			t.Fatalf("Exec: %v", err)
		}
		if len(logs.records) < 1 {
			t.Fatalf("Wrong number of records (expected at least 1, got %d).", len(logs.records))
		}
		record := logs.records[len(logs.records)-1]
		attrs := map[string]slog.Value{}
		record.Attrs(func(a slog.Attr) bool {
			attrs[a.Key] = a.Value
			return true
		})
		djangotest.AssertEqual(t, record.Level, slog.LevelDebug)
		djangotest.AssertEqual(t, len(attrs), 4)
		// Duration is hard to test without mocking time, expect under 1 second.
		duration := attrs["duration"].Float64()
		if duration >= 1 {
			t.Errorf("duration %v, want under 1 second", duration)
		}
		djangotest.AssertEqual(t, record.Message, fmt.Sprintf("(%.3f) %s; args=None; alias=default", duration, query))
		djangotest.AssertEqual(t, attrs["sql"].String(), query)
		djangotest.AssertEqual(t, attrs["params"].Any(), nil)
		djangotest.AssertEqual(t, attrs["alias"].String(), db.Alias())
	})
}

// Ported from Django: tests/backends/tests.py::BackendTestCase.test_queries_bare_where
func TestBackendsQueriesBareWhere(t *testing.T) {
	djangotest.EachDB(t, nil, func(t *testing.T, db *orm.DB) {
		var one int
		bkQueryRow(t, db, "SELECT 1 WHERE 1=1", nil, &one)
		djangotest.AssertEqual(t, one, 1)
	})
}

// No Go counterpart: tests/backends/tests.py::BackendTestCase.test_timezone_none_use_tz_false: Go has no init_connection_state; the ORM converts time zones itself.

// Ported from Django: tests/backends/tests.py::FkConstraintsTests.test_integrity_checks_on_creation
// Go: both backends enforce foreign keys, so the test needs no skip.
func TestBackendsIntegrityChecksOnCreation(t *testing.T) {
	djangotest.EachDB(t, bkModels(), func(t *testing.T, db *orm.DB) {
		ctx := context.Background()
		r := create(t, db, &bkReporter{FirstName: "John", LastName: "Smith"})
		a1 := &bkArticle{Headline: "This is a test", PubDate: day(2005, 7, 27), Reporter: fkTo[bkReporter](30)}
		djangotest.AssertErrorIs(t, orm.Query[bkArticle](db).Create(ctx, a1), orm.ErrIntegrity)
		// The constraints of a foreign key to a proxy model hold too, Django's #17519.
		a2 := &bkArticle{
			Headline:      "This is another test",
			Reporter:      fkTo[bkReporter](r.ID),
			PubDate:       day(2012, 8, 3),
			ReporterProxy: fkTo[bkReporterProxy](30),
		}
		djangotest.AssertErrorIs(t, orm.Query[bkArticle](db).Create(ctx, a2), orm.ErrIntegrity)
	})
}

// Ported from Django: tests/backends/tests.py::FkConstraintsTests.test_integrity_checks_on_update
// Go: both backends enforce foreign keys, so the test needs no skip.
func TestBackendsIntegrityChecksOnUpdate(t *testing.T) {
	djangotest.EachDB(t, bkModels(), func(t *testing.T, db *orm.DB) {
		ctx := context.Background()
		r := create(t, db, &bkReporter{FirstName: "John", LastName: "Smith"})
		articles := orm.Query[bkArticle](db)
		create(t, db, &bkArticle{Headline: "Test article", PubDate: day(2010, 9, 4), Reporter: fkTo[bkReporter](r.ID)})
		a1 := mustGet(t, articles, "headline", "Test article")
		a1.Reporter = fkTo[bkReporter](30)
		djangotest.AssertErrorIs(t, articles.Save(ctx, &a1), orm.ErrIntegrity)

		// The constraints of a foreign key to a proxy model hold too, Django's #17519.
		rProxy := mustGet(t, orm.Query[bkReporterProxy](db), "pk", r.ID)
		create(t, db, &bkArticle{
			Headline:      "Another article",
			PubDate:       day(1988, 5, 15),
			Reporter:      fkTo[bkReporter](r.ID),
			ReporterProxy: fkTo[bkReporterProxy](rProxy.ID),
		})
		a2 := mustGet(t, articles, "headline", "Another article")
		a2.ReporterProxy = fkTo[bkReporterProxy](30)
		djangotest.AssertErrorIs(t, articles.Save(ctx, &a2), orm.ErrIntegrity)
	})
}

// bkSaveBadReporterInAtomic saves an article with a reporter that does not
// exist inside Atomic and fails the test when the save reports an error.
func bkSaveBadReporterInAtomic(t *testing.T, db *orm.DB) {
	t.Helper()
	r := create(t, db, &bkReporter{FirstName: "John", LastName: "Smith"})
	err := db.Atomic(context.Background(), func(ctx context.Context) error {
		articles := orm.Query[bkArticle](db)
		err := articles.Create(ctx, &bkArticle{Headline: "Test article", PubDate: day(2010, 9, 4), Reporter: fkTo[bkReporter](r.ID)})
		if err != nil {
			return err
		}
		a, err := articles.Get(ctx, "headline", "Test article")
		if err != nil {
			return err
		}
		a.Reporter = fkTo[bkReporter](30)
		if err := articles.Save(ctx, &a); err != nil {
			t.Errorf("Save: %v, want no error", err)
		}
		return db.SetRollback(ctx, true)
	})
	if err != nil {
		t.Fatalf("Atomic: %v", err)
	}
}

// Ported from Django: tests/backends/tests.py::FkConstraintsTests.test_disable_constraint_checks_manually
// Go: DB has no disable_constraint_checking. Both backends defer the checks
// of foreign keys to the commit, so the save inside Atomic gets no error, as
// on Django's PostgreSQL, where disabling the checks does nothing.
func TestBackendsDisableConstraintChecksManually(t *testing.T) {
	djangotest.EachDB(t, bkModels(), bkSaveBadReporterInAtomic)
}

// Ported from Django: tests/backends/tests.py::FkConstraintsTests.test_disable_constraint_checks_context_manager
// Go: DB has no constraint_checks_disabled. Both backends defer the checks
// of foreign keys to the commit, so the save inside Atomic gets no error, as
// on Django's PostgreSQL, where disabling the checks does nothing.
func TestBackendsDisableConstraintChecksContextManager(t *testing.T) {
	djangotest.EachDB(t, bkModels(), bkSaveBadReporterInAtomic)
}

// No Go counterpart: tests/backends/tests.py::ThreadTests.test_default_connection_thread_local: *orm.DB is a pool for concurrent use, with no connection per thread.
// No Go counterpart: tests/backends/tests.py::ThreadTests.test_connections_thread_local: *orm.DB is a pool for concurrent use, with no connection per thread.
// No Go counterpart: tests/backends/tests.py::ThreadTests.test_pass_connection_between_threads: *orm.DB is a pool for concurrent use, with no connection per thread.
// No Go counterpart: tests/backends/tests.py::ThreadTests.test_closing_non_shared_connections: *orm.DB is a pool for concurrent use, with no connection per thread.
// No Go counterpart: tests/backends/tests.py::ThreadTests.test_thread_sharing_count: *orm.DB is a pool for concurrent use, with no connection per thread.
// No Go counterpart: tests/backends/tests.py::MySQLPKZeroTests.test_zero_as_autoval: MySQL is out of scope.
