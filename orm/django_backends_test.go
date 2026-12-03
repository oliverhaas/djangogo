package orm_test

import (
	"context"
	"fmt"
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

// bkArticle is Django's backends.Article without its proxy relation.
type bkArticle struct {
	ID       int64
	Headline string             `orm:"max_length=100"`
	PubDate  time.Time          `orm:"type=date"`
	Reporter orm.FK[bkReporter] `orm:"on_delete=cascade"`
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
		&bkReporter{}, &bkArticle{}, &bkSQLKeywordsModel{}, &bkPost{}, &bkAuthor{}, &bkBook{},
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

// No Go counterpart: PostgreSQLOperationsTests.test_sql_flush_allow_cascade
// and test_sql_flush_sequences_allow_cascade. SQLFlush has no allow_cascade,
// which only Django's test framework uses.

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

// No Go counterpart: SQLiteOperationsTests.test_sql_flush_allow_cascade and
// test_sql_flush_sequences_allow_cascade. SQLFlush has no allow_cascade.

// Ported from Django: tests/backends/sqlite/test_operations.py::SQLiteOperationsTests.test_sql_flush_sequences
func TestBackendsSQLiteSQLFlushSequences(t *testing.T) {
	db := djangotest.NewDB(t, bkFlushModels()...)
	djangotest.AssertEqual(t, db.SQLFlush(bkFlushTables(t, db), true), []string{
		`DELETE FROM "backends_person";`,
		`DELETE FROM "backends_tag";`,
		`UPDATE "sqlite_sequence" SET "seq" = 0 WHERE "name" IN ('backends_person', 'backends_tag');`,
	})
}
