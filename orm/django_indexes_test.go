package orm_test

import (
	"context"
	"sort"
	"strings"
	"testing"
	"time"

	"github.com/oliverhaas/djangogo/djangotest"
	"github.com/oliverhaas/djangogo/orm"
)

// idxArticle mirrors Django's indexes.Article with an unnamed composite index.
type idxArticle struct {
	ID        int64
	Headline  string `orm:"max_length=100"`
	PubDate   time.Time
	Published bool `orm:"default=false"`
}

// Meta declares the composite index from Django's indexes.Article.
func (idxArticle) Meta() orm.Meta {
	return orm.Meta{
		Table:   "indexes_article",
		Indexes: []orm.Index{{Fields: []string{"headline", "pub_date"}}},
	}
}

// idxDescArticle declares an explicit descending index as in
// SchemaIndexesTests.test_descending_columns_list_sql.
type idxDescArticle struct {
	ID       int64
	Headline string `orm:"max_length=100"`
}

// Meta declares a named descending index.
func (idxDescArticle) Meta() orm.Meta {
	return orm.Meta{
		Table:   "indexes_desc_article",
		Indexes: []orm.Index{{Name: "whitespace_idx", Fields: []string{"-headline"}}},
	}
}

// idxUniqueItem declares Meta.UniqueTogether for database enforcement checks.
type idxUniqueItem struct {
	ID   int64
	Code string `orm:"max_length=20"`
	Kind string `orm:"max_length=20"`
}

// Meta declares a unique_together constraint over Code and Kind.
func (idxUniqueItem) Meta() orm.Meta {
	return orm.Meta{
		UniqueTogether: [][]string{{"code", "kind"}},
	}
}

// Ported from Django: tests/indexes/tests.py::SchemaIndexesTests.test_index_name_hash
func TestIndexesNameHash(t *testing.T) {
	got := orm.CreateIndexName("indexes_article", []string{"c1"}, "123", 200)
	djangotest.AssertEqual(t, got, "indexes_article_c1_a52bd80b123")
}

// Ported from Django: tests/indexes/tests.py::SchemaIndexesTests.test_index_name
func TestIndexesNameTruncation(t *testing.T) {
	longName := "l" + strings.Repeat("o", 100) + "ng"
	pgGot := orm.CreateIndexName("indexes_article", []string{"c1", "c2", longName}, "ix", 63)
	djangotest.AssertEqual(t, pgGot, "indexes_article_c1_c2_loooooooooooooooooo_255179b2ix")

	sqliteGot := orm.CreateIndexName("indexes_article", []string{"c1", "c2", longName}, "ix", 200)
	djangotest.AssertEqual(t, sqliteGot, "indexes_article_c1_c2_"+longName+"_255179b2ix")
}

// Ported from Django: tests/indexes/tests.py::SchemaIndexesTests.test_quoted_index_name
func TestIndexesQuotedIndexName(t *testing.T) {
	djangotest.EachDB(t, []any{djangotest.App("indexes", &idxArticle{})}, func(t *testing.T, db *orm.DB) {
		m, _ := db.Registry().ModelOf(&idxArticle{})
		indexes := m.Indexes()
		djangotest.AssertEqual(t, len(indexes), 1)
		// Matches Django's Index.set_name_with_model for indexes_article(headline, pub_date).
		djangotest.AssertEqual(t, indexes[0].Name, "indexes_art_headlin_64bb9e_idx")
		djangotest.AssertIndexExists(t, db, "indexes_article", "headline", "pub_date")
		djangotest.AssertIndexNameExists(t, db, "indexes_article", "indexes_art_headlin_64bb9e_idx")
	})
}

// Ported from Django: tests/indexes/tests.py::SchemaIndexesTests.test_columns_list_sql
func TestIndexesColumnsList(t *testing.T) {
	type singleCol struct {
		ID       int64
		Headline string `orm:"max_length=100"`
	}
	// Verify IndexName matches Django for descending vs ascending columns.
	djangotest.AssertEqual(t, orm.IndexName("indexes_article", []string{"headline", "pub_date"}), "indexes_art_headlin_64bb9e_idx")
	djangotest.AssertEqual(t, orm.IndexName("indexes_article", []string{"-headline"}), "indexes_art_headlin_c9ade5_idx")

	djangotest.EachDB(t, []any{djangotest.App("indexes", &singleCol{}, &idxArticle{})}, func(t *testing.T, db *orm.DB) {
		djangotest.AssertIndexExists(t, db, "indexes_article", "headline", "pub_date")
	})
}

// Ported from Django: tests/indexes/tests.py::SchemaIndexesTests.test_descending_columns_list_sql
func TestIndexesDescendingColumns(t *testing.T) {
	djangotest.EachDB(t, []any{djangotest.App("indexes", &idxDescArticle{})}, func(t *testing.T, db *orm.DB) {
		djangotest.AssertIndexExists(t, db, "indexes_desc_article", "headline")
		djangotest.AssertIndexNameExists(t, db, "indexes_desc_article", "whitespace_idx")
	})
}

// idxArticleTranslation mirrors Django's indexes.ArticleTranslation to verify
// automatic FK column indexing with Django's naming.
type idxArticleTranslation struct {
	ID       int64
	Article  orm.FK[idxArticle] `orm:"on_delete=cascade"`
	UniqueFK orm.FK[idxArticle] `orm:"null;unique;on_delete=set_null"`
	Language string             `orm:"max_length=10;unique"`
	Content  string             `orm:"type=text"`
}

// Meta pins the table name to Django's indexes_articletranslation.
func (idxArticleTranslation) Meta() orm.Meta {
	return orm.Meta{Table: "indexes_articletranslation"}
}

// TestForeignKeyAutoIndex checks that CreateTable creates a Django-named index
// on every non-unique FK column and skips unique FKs.
func TestForeignKeyAutoIndex(t *testing.T) {
	models := []any{djangotest.App("indexes", &idxArticle{}, &idxArticleTranslation{})}
	djangotest.EachDB(t, models, func(t *testing.T, db *orm.DB) {
		// Matches Django: indexes_articletranslation_article_id_8d800880.
		wantName := "indexes_articletranslation_article_id_8d800880"
		djangotest.AssertIndexExists(t, db, "indexes_articletranslation", "article_id")
		djangotest.AssertIndexNameExists(t, db, "indexes_articletranslation", wantName)

		// A unique FK already has a unique index; no extra non-unique index is created.
		uniqueIdxName := orm.CreateIndexName("indexes_articletranslation", []string{"unique_fk_id"}, "", 200)
		if db.Dialect().Name() == "postgres" {
			uniqueIdxName = orm.CreateIndexName("indexes_articletranslation", []string{"unique_fk_id"}, "", 63)
		}
		djangotest.AssertIndexNameNotExists(t, db, "indexes_articletranslation", uniqueIdxName)
	})
}

// TestUniqueTogetherEnforcedByCreateTable checks that Meta.UniqueTogether
// creates a unique constraint that rejects duplicate pairs on both dialects.
func TestUniqueTogetherEnforcedByCreateTable(t *testing.T) {
	djangotest.EachDB(t, []any{djangotest.App("indexes", &idxUniqueItem{})}, func(t *testing.T, db *orm.DB) {
		ctx := context.Background()
		djangotest.AssertUniqueConstraintExists(t, db, "indexes_idxuniqueitem", "code", "kind")
		create(t, db, &idxUniqueItem{Code: "a", Kind: "x"})
		create(t, db, &idxUniqueItem{Code: "a", Kind: "y"})
		err := orm.Query[idxUniqueItem](db).Create(ctx, &idxUniqueItem{Code: "a", Kind: "x"})
		djangotest.AssertErrorIs(t, err, orm.ErrUniqueViolation)
	})
}

// idxIndexedArticle2 mirrors Django's indexes.IndexedArticle2.
type idxIndexedArticle2 struct {
	ID       int64
	Headline string `orm:"max_length=100"`
	Body     string `orm:"type=text"`
}

// Meta pins the table name to Django's indexes_indexedarticle2.
func (idxIndexedArticle2) Meta() orm.Meta { return orm.Meta{Table: "indexes_indexedarticle2"} }

// idxModels are the models of the index option tests.
func idxModels() []any {
	return []any{djangotest.App("indexes", &idxArticle{}, &idxIndexedArticle2{})}
}

// idxAddIndex renders idx on the model of obj, Django's Index.create_sql,
// checks that the statement contains each of want and runs it, Django's
// schema_editor.add_index. It returns the statement.
func idxAddIndex(t *testing.T, db *orm.DB, obj any, idx orm.Index, want ...string) string {
	t.Helper()
	m, _ := db.Registry().ModelOf(obj)
	stmt, err := orm.IndexSQL(db.Dialect(), m, idx)
	if err != nil {
		t.Fatalf("render the index: %v", err)
	}
	for _, w := range want {
		if !strings.Contains(stmt, w) {
			t.Errorf("%s lacks %s", stmt, w)
		}
	}
	if _, err := db.Exec(context.Background(), stmt); err != nil {
		t.Fatalf("create the index: %v\n%s", err, stmt)
	}
	return stmt
}

// idxRemoveIndex drops the index named name, Django's
// schema_editor.remove_index.
func idxRemoveIndex(t *testing.T, db *orm.DB, name string) {
	t.Helper()
	if _, err := db.Exec(context.Background(), "DROP INDEX "+db.Dialect().Quote(name)); err != nil {
		t.Fatalf("drop the index: %v", err)
	}
}

// idxOpClasses returns the sorted operator classes of the PostgreSQL index
// named name, Django's get_opclass_query.
func idxOpClasses(t *testing.T, db *orm.DB, name string) []string {
	t.Helper()
	rows, err := db.SQL().QueryContext(context.Background(), `SELECT opcname FROM pg_opclass AS oc
		JOIN pg_index AS i ON oc.oid = ANY(i.indclass)
		JOIN pg_class AS c ON c.oid = i.indexrelid
		WHERE c.relname = $1`, name)
	if err != nil {
		t.Fatalf("query the operator classes: %v", err)
	}
	defer rows.Close()
	var out []string
	for rows.Next() {
		var opc string
		if err := rows.Scan(&opc); err != nil {
			t.Fatalf("scan: %v", err)
		}
		out = append(out, opc)
	}
	if err := rows.Err(); err != nil {
		t.Fatalf("rows: %v", err)
	}
	sort.Strings(out)
	return out
}

// idxEachPostgres runs fn on PostgreSQL only, Django's
// skipUnless(connection.vendor == "postgresql").
func idxEachPostgres(t *testing.T, fn func(t *testing.T, db *orm.DB)) {
	djangotest.EachDB(t, idxModels(), func(t *testing.T, db *orm.DB) {
		if db.Dialect().Name() != "postgres" {
			t.Skip("PostgreSQL tests")
		}
		fn(t, db)
	})
}

// No Go counterpart: tests/indexes/tests.py::SchemaIndexesTests.test_alter_field_unique_false_removes_deferred_sql
//
// Go: the schema editor runs the statements of an operation at once and
// keeps no deferred SQL.

// Ported from Django: tests/indexes/tests.py::SchemaIndexesNotPostgreSQLTests.test_create_index_ignores_opclasses
func TestIndexesCreateIndexIgnoresOpClasses(t *testing.T) {
	djangotest.EachDB(t, idxModels(), func(t *testing.T, db *orm.DB) {
		if db.Dialect().Name() == "postgres" {
			t.Skip("PostgreSQL supports operator classes")
		}
		// This would error if opclasses weren't ignored.
		idxAddIndex(t, db, &idxIndexedArticle2{}, orm.Index{
			Name: "test_ops_class", Fields: []string{"headline"}, OpClasses: []string{"varchar_pattern_ops"},
		})
	})
}

// No Go counterpart: tests/indexes/tests.py::PartialIndexConditionIgnoredTests.test_condition_ignored
//
// Go: SQLite and PostgreSQL both support partial indexes.

// idxIndexedArticle mirrors Django's indexes.IndexedArticle.
type idxIndexedArticle struct {
	ID       int64
	Headline string `orm:"max_length=100;index"`
	Body     string `orm:"type=text;index"`
	Slug     string `orm:"max_length=40;unique"`
}

// Meta pins the table name to Django's indexes_indexedarticle.
func (idxIndexedArticle) Meta() orm.Meta { return orm.Meta{Table: "indexes_indexedarticle"} }

// Ported from Django: tests/indexes/tests.py::SchemaIndexesPostgreSQLTests.test_text_indexes
//
// Go: CreateTable runs its index statements and returns none, so the test
// reads the indexes of each column from the catalog.
func TestIndexesTextIndexes(t *testing.T) {
	models := []any{djangotest.App("indexes", &idxIndexedArticle{})}
	djangotest.EachDB(t, models, func(t *testing.T, db *orm.DB) {
		if db.Dialect().Name() != "postgres" {
			t.Skip("PostgreSQL tests")
		}
		const table = "indexes_indexedarticle"
		for _, c := range []struct{ column, opclass string }{
			{"headline", "varchar_pattern_ops"},
			{"body", "text_pattern_ops"},
			// unique=True and db_index=True should only create the
			// varchar-specific index (#19441).
			{"slug", "varchar_pattern_ops"},
		} {
			names := djangotest.ConstraintsForColumn(t, db, table, c.column)
			if len(names) != 2 {
				t.Errorf("%s: got indexes %v, want the plain or unique one and the _like one", c.column, names)
			}
			like := orm.LikeIndexName(db.Dialect(), table, c.column)
			djangotest.AssertIn(t, like, names)
			djangotest.AssertEqual(t, djangotest.ConstraintOpclasses(t, db, like), []string{c.opclass})
		}
	})
}

// No Go counterpart: tests/indexes/tests.py::SchemaIndexesPostgreSQLTests.test_virtual_relation_indexes
//
// Go: djangogo has no ForeignObject relations.

// Ported from Django: tests/indexes/tests.py::SchemaIndexesPostgreSQLTests.test_ops_class
func TestIndexesOpsClass(t *testing.T) {
	idxEachPostgres(t, func(t *testing.T, db *orm.DB) {
		idxAddIndex(t, db, &idxIndexedArticle2{}, orm.Index{
			Name: "test_ops_class", Fields: []string{"headline"}, OpClasses: []string{"varchar_pattern_ops"},
		})
		djangotest.AssertEqual(t, idxOpClasses(t, db, "test_ops_class"), []string{"varchar_pattern_ops"})
	})
}

// Ported from Django: tests/indexes/tests.py::SchemaIndexesPostgreSQLTests.test_ops_class_multiple_columns
func TestIndexesOpsClassMultipleColumns(t *testing.T) {
	idxEachPostgres(t, func(t *testing.T, db *orm.DB) {
		idxAddIndex(t, db, &idxIndexedArticle2{}, orm.Index{
			Name:      "test_ops_class_multiple",
			Fields:    []string{"headline", "body"},
			OpClasses: []string{"varchar_pattern_ops", "text_pattern_ops"},
		})
		djangotest.AssertEqual(t, idxOpClasses(t, db, "test_ops_class_multiple"),
			[]string{"text_pattern_ops", "varchar_pattern_ops"})
	})
}

// Ported from Django: tests/indexes/tests.py::SchemaIndexesPostgreSQLTests.test_ops_class_partial
func TestIndexesOpsClassPartial(t *testing.T) {
	idxEachPostgres(t, func(t *testing.T, db *orm.DB) {
		idxAddIndex(t, db, &idxIndexedArticle2{}, orm.Index{
			Name:      "test_ops_class_partial",
			Fields:    []string{"body"},
			OpClasses: []string{"text_pattern_ops"},
			Condition: orm.Q("headline__contains", "China"),
		})
		djangotest.AssertEqual(t, idxOpClasses(t, db, "test_ops_class_partial"), []string{"text_pattern_ops"})
	})
}

// Ported from Django: tests/indexes/tests.py::SchemaIndexesPostgreSQLTests.test_ops_class_partial_tablespace
func TestIndexesOpsClassPartialTablespace(t *testing.T) {
	idxEachPostgres(t, func(t *testing.T, db *orm.DB) {
		idxAddIndex(t, db, &idxIndexedArticle2{}, orm.Index{
			Name:         "test_ops_class_tblspace",
			Fields:       []string{"body"},
			OpClasses:    []string{"text_pattern_ops"},
			Condition:    orm.Q("headline__contains", "China"),
			DBTablespace: "pg_default",
		}, `TABLESPACE "pg_default" `)
		djangotest.AssertEqual(t, idxOpClasses(t, db, "test_ops_class_tblspace"), []string{"text_pattern_ops"})
	})
}

// Ported from Django: tests/indexes/tests.py::SchemaIndexesPostgreSQLTests.test_ops_class_descending
func TestIndexesOpsClassDescending(t *testing.T) {
	idxEachPostgres(t, func(t *testing.T, db *orm.DB) {
		idxAddIndex(t, db, &idxIndexedArticle2{}, orm.Index{
			Name: "test_ops_class_ordered", Fields: []string{"-body"}, OpClasses: []string{"text_pattern_ops"},
		})
		djangotest.AssertEqual(t, idxOpClasses(t, db, "test_ops_class_ordered"), []string{"text_pattern_ops"})
	})
}

// Ported from Django: tests/indexes/tests.py::SchemaIndexesPostgreSQLTests.test_ops_class_descending_partial
func TestIndexesOpsClassDescendingPartial(t *testing.T) {
	idxEachPostgres(t, func(t *testing.T, db *orm.DB) {
		idxAddIndex(t, db, &idxIndexedArticle2{}, orm.Index{
			Name:      "test_ops_class_ordered_partial",
			Fields:    []string{"-body"},
			OpClasses: []string{"text_pattern_ops"},
			Condition: orm.Q("headline__contains", "China"),
		})
		djangotest.AssertEqual(t, idxOpClasses(t, db, "test_ops_class_ordered_partial"), []string{"text_pattern_ops"})
	})
}

// Ported from Django: tests/indexes/tests.py::SchemaIndexesPostgreSQLTests.test_ops_class_include
func TestIndexesOpsClassInclude(t *testing.T) {
	idxEachPostgres(t, func(t *testing.T, db *orm.DB) {
		idxAddIndex(t, db, &idxIndexedArticle2{}, orm.Index{
			Name:      "test_ops_class_include",
			Fields:    []string{"body"},
			OpClasses: []string{"text_pattern_ops"},
			Include:   []string{"headline"},
		})
		djangotest.AssertEqual(t, idxOpClasses(t, db, "test_ops_class_include"), []string{"text_pattern_ops"})
	})
}

// Ported from Django: tests/indexes/tests.py::SchemaIndexesPostgreSQLTests.test_ops_class_include_tablespace
func TestIndexesOpsClassIncludeTablespace(t *testing.T) {
	idxEachPostgres(t, func(t *testing.T, db *orm.DB) {
		idxAddIndex(t, db, &idxIndexedArticle2{}, orm.Index{
			Name:         "test_ops_class_include_tblspace",
			Fields:       []string{"body"},
			OpClasses:    []string{"text_pattern_ops"},
			Include:      []string{"headline"},
			DBTablespace: "pg_default",
		}, `TABLESPACE "pg_default"`)
		djangotest.AssertEqual(t, idxOpClasses(t, db, "test_ops_class_include_tblspace"), []string{"text_pattern_ops"})
	})
}

// Ported from Django: tests/indexes/tests.py::SchemaIndexesPostgreSQLTests.test_ops_class_columns_lists_sql
// Ported from Django: tests/indexes/tests.py::SchemaIndexesPostgreSQLTests.test_ops_class_descending_columns_list_sql
func TestIndexesOpsClassColumnsListSQL(t *testing.T) {
	idxEachPostgres(t, func(t *testing.T, db *orm.DB) {
		m, _ := db.Registry().ModelOf(&idxArticle{})
		for fields, want := range map[string]string{
			"headline":  `("headline" text_pattern_ops)`,
			"-headline": `("headline" text_pattern_ops DESC)`,
		} {
			stmt, err := orm.IndexSQL(db.Dialect(), m, orm.Index{
				Fields: []string{fields}, Name: "whitespace_idx", OpClasses: []string{"text_pattern_ops"},
			})
			if err != nil {
				t.Fatal(err)
			}
			if !strings.Contains(stmt, want) {
				t.Errorf("%s lacks %s", stmt, want)
			}
		}
	})
}

// No Go counterpart: tests/indexes/tests.py::SchemaIndexesMySQLTests.test_no_index_for_foreignkey
//
// Go: djangogo has no MySQL backend.

// idxPartialIndex creates idx on indexes_article, checks that the statement
// contains each of want and that the index exists, and drops it again: the
// steps of Django's PartialIndexTests.
func idxPartialIndex(t *testing.T, db *orm.DB, idx orm.Index, want ...string) string {
	t.Helper()
	stmt := idxAddIndex(t, db, &idxArticle{}, idx, want...)
	djangotest.AssertIndexNameExists(t, db, "indexes_article", idx.Name)
	idxRemoveIndex(t, db, idx.Name)
	djangotest.AssertIndexNameNotExists(t, db, "indexes_article", idx.Name)
	return stmt
}

// Ported from Django: tests/indexes/tests.py::PartialIndexTests.test_partial_index
func TestIndexesPartialIndex(t *testing.T) {
	djangotest.EachDB(t, idxModels(), func(t *testing.T, db *orm.DB) {
		idxPartialIndex(t, db, orm.Index{
			Name:      "recent_article_idx",
			Fields:    []string{"pub_date"},
			Condition: orm.Q("pub_date__gt", time.Date(2015, 1, 1, 0, 0, 0, 0, time.UTC)),
		}, `WHERE "pub_date"`)
	})
}

// Ported from Django: tests/indexes/tests.py::PartialIndexTests.test_integer_restriction_partial
func TestIndexesIntegerRestrictionPartial(t *testing.T) {
	djangotest.EachDB(t, idxModels(), func(t *testing.T, db *orm.DB) {
		idxPartialIndex(t, db, orm.Index{
			Name: "recent_article_idx", Fields: []string{"id"}, Condition: orm.Q("pk__gt", 1),
		}, `WHERE "id"`)
	})
}

// Ported from Django: tests/indexes/tests.py::PartialIndexTests.test_boolean_restriction_partial
func TestIndexesBooleanRestrictionPartial(t *testing.T) {
	djangotest.EachDB(t, idxModels(), func(t *testing.T, db *orm.DB) {
		idxPartialIndex(t, db, orm.Index{
			Name: "published_index", Fields: []string{"published"}, Condition: orm.Q("published", true),
		}, `WHERE "published"`)
	})
}

// Ported from Django: tests/indexes/tests.py::PartialIndexTests.test_multiple_conditions
func TestIndexesMultipleConditions(t *testing.T) {
	djangotest.EachDB(t, idxModels(), func(t *testing.T, db *orm.DB) {
		stmt := idxPartialIndex(t, db, orm.Index{
			Name:   "recent_article_idx",
			Fields: []string{"pub_date", "headline"},
			Condition: orm.Q("pub_date__gt", time.Date(2015, 1, 1, 0, 0, 0, 0, time.UTC)).
				And(orm.Q("headline__contains", "China")),
		}, `WHERE ("pub_date"`)
		// Each backend has its own syntax for the operators: check only that
		// headline follows WHERE.
		if strings.LastIndex(stmt, "headline") < strings.Index(stmt, "WHERE") {
			t.Errorf("%s has no headline in the condition", stmt)
		}
	})
}

// Ported from Django: tests/indexes/tests.py::PartialIndexTests.test_is_null_condition
func TestIndexesIsNullCondition(t *testing.T) {
	djangotest.EachDB(t, idxModels(), func(t *testing.T, db *orm.DB) {
		idxPartialIndex(t, db, orm.Index{
			Name: "recent_article_idx", Fields: []string{"pub_date"}, Condition: orm.Q("pub_date__isnull", false),
		}, `WHERE "pub_date" IS NOT NULL`)
	})
}

// Ported from Django: tests/indexes/tests.py::PartialIndexTests.test_partial_func_index
func TestIndexesPartialFuncIndex(t *testing.T) {
	djangotest.EachDB(t, idxModels(), func(t *testing.T, db *orm.DB) {
		stmt := idxPartialIndex(t, db, orm.Index{
			Name:        "partial_func_idx",
			Expressions: []orm.Expr{orm.OrderBy(orm.Lower("headline").Desc())},
			Condition:   orm.Q("pub_date__isnull", false),
		}, `LOWER("headline")`, `WHERE "pub_date" IS NOT NULL`)
		if strings.Index(stmt, "WHERE") < strings.Index(stmt, "LOWER") {
			t.Errorf("%s has the condition before the expression", stmt)
		}
	})
}

// idxEachCovering runs fn on the databases with covering indexes, Django's
// skipUnlessDBFeature("supports_covering_indexes"): PostgreSQL.
func idxEachCovering(t *testing.T, fn func(t *testing.T, db *orm.DB)) {
	djangotest.EachDB(t, idxModels(), func(t *testing.T, db *orm.DB) {
		if db.Dialect().Name() != "postgres" {
			t.Skip("Database has feature(s) supports_covering_indexes")
		}
		fn(t, db)
	})
}

// Ported from Django: tests/indexes/tests.py::CoveringIndexTests.test_covering_index
func TestIndexesCoveringIndex(t *testing.T) {
	idxEachCovering(t, func(t *testing.T, db *orm.DB) {
		idx := orm.Index{
			Name: "covering_headline_idx", Fields: []string{"headline"}, Include: []string{"pub_date", "published"},
		}
		idxAddIndex(t, db, &idxArticle{}, idx, `("headline") INCLUDE ("pub_date", "published")`)
		djangotest.AssertIndexNameExists(t, db, "indexes_article", idx.Name)
		djangotest.AssertIndexExists(t, db, "indexes_article", "headline", "pub_date", "published")
		idxRemoveIndex(t, db, idx.Name)
		djangotest.AssertIndexNameNotExists(t, db, "indexes_article", idx.Name)
	})
}

// Ported from Django: tests/indexes/tests.py::CoveringIndexTests.test_covering_partial_index
func TestIndexesCoveringPartialIndex(t *testing.T) {
	idxEachCovering(t, func(t *testing.T, db *orm.DB) {
		idx := orm.Index{
			Name:      "covering_partial_headline_idx",
			Fields:    []string{"headline"},
			Include:   []string{"pub_date"},
			Condition: orm.Q("pub_date__isnull", false),
		}
		idxAddIndex(t, db, &idxArticle{}, idx, `("headline") INCLUDE ("pub_date") WHERE "pub_date" `)
		djangotest.AssertIndexNameExists(t, db, "indexes_article", idx.Name)
		djangotest.AssertIndexExists(t, db, "indexes_article", "headline", "pub_date")
		idxRemoveIndex(t, db, idx.Name)
		djangotest.AssertIndexNameNotExists(t, db, "indexes_article", idx.Name)
	})
}

// Ported from Django: tests/indexes/tests.py::CoveringIndexTests.test_covering_func_index
func TestIndexesCoveringFuncIndex(t *testing.T) {
	idxEachCovering(t, func(t *testing.T, db *orm.DB) {
		idx := orm.Index{
			Name: "covering_func_headline_idx", Expressions: []orm.Expr{orm.Lower("headline")}, Include: []string{"pub_date"},
		}
		stmt := idxAddIndex(t, db, &idxArticle{}, idx, `LOWER("headline")`, `INCLUDE ("pub_date")`)
		if strings.Index(stmt, "INCLUDE") < strings.Index(stmt, "LOWER") {
			t.Errorf("%s has INCLUDE before the expression", stmt)
		}
		djangotest.AssertIndexNameExists(t, db, "indexes_article", idx.Name)
		idxRemoveIndex(t, db, idx.Name)
		djangotest.AssertIndexNameNotExists(t, db, "indexes_article", idx.Name)
	})
}

// Ported from Django: tests/indexes/tests.py::CoveringIndexIgnoredTests.test_covering_ignored
func TestIndexesCoveringIgnored(t *testing.T) {
	djangotest.EachDB(t, idxModels(), func(t *testing.T, db *orm.DB) {
		if db.Dialect().Name() == "postgres" {
			t.Skip("Database has feature(s) supports_covering_indexes")
		}
		stmt := idxAddIndex(t, db, &idxArticle{}, orm.Index{
			Name: "test_covering_ignored", Fields: []string{"headline"}, Include: []string{"pub_date"},
		})
		if strings.Contains(stmt, "INCLUDE") {
			t.Errorf("%s has an INCLUDE clause", stmt)
		}
	})
}
