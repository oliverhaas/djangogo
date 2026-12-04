package orm_test

import (
	"context"
	"encoding/json"
	"encoding/xml"
	"fmt"
	"strings"
	"testing"

	"github.com/oliverhaas/djangogo/djangotest"
	"github.com/oliverhaas/djangogo/orm"
)

// exTag is Django's queries.Tag with its name and parent.
type exTag struct {
	ID     int64
	Name   string        `orm:"max_length=10"`
	Parent orm.FK[exTag] `orm:"null;on_delete=set_null;related_name=children"`
}

// exModels returns the models of the ExplainTests.
func exModels() []any {
	return []any{djangotest.App("queries", &exTag{})}
}

// exPrefix returns the EXPLAIN prefix of db, Django's
// connection.ops.explain_prefix.
func exPrefix(db *orm.DB) string {
	if db.Dialect().Name() == "postgres" {
		return "EXPLAIN"
	}
	return "EXPLAIN QUERY PLAN"
}

// exFormats returns the EXPLAIN formats of db, Django's
// connection.features.supported_explain_formats.
func exFormats(db *orm.DB) []string {
	if db.Dialect().Name() == "postgres" {
		return []string{"JSON", "TEXT", "XML", "YAML"}
	}
	return nil
}

// exPostgresVersion returns the server_version_num of the PostgreSQL
// database db.
func exPostgresVersion(t *testing.T, db *orm.DB) int {
	t.Helper()
	rows, err := db.QueryRows(context.Background(), "SELECT current_setting('server_version_num')::int")
	if err != nil {
		t.Fatalf("server_version_num: %v", err)
	}
	defer func() { _ = rows.Close() }()
	var version int
	if !rows.Next() || rows.Scan(&version) != nil {
		t.Fatalf("server_version_num: no row")
	}
	return version
}

// exExplainer is the Explain method of a queryset of any kind.
type exExplainer func(ctx context.Context, format string, options map[string]any) (string, error)

// Ported from Django: tests/queries/test_explain.py::ExplainTests.test_basic
func TestExplainBasic(t *testing.T) {
	djangotest.EachDB(t, exModels(), func(t *testing.T, db *orm.DB) {
		tags := func() *orm.QuerySet[exTag] { return orm.Query[exTag](db) }
		querysets := []exExplainer{
			tags().Filter("name", "test").Explain,
			tags().Filter("name", "test").SelectRelated("parent").Explain,
			tags().Filter("name", "test").PrefetchRelated("children").Explain,
			tags().Filter("name", "test").Annotate(orm.Count("children")).Explain,
			tags().Filter("name", "test").ValuesList("name").Explain,
			tags().OrderBy().Union(tags().OrderBy().Filter("name", "test")).Explain,
		}
		locking := db.Dialect().Name() == "postgres"
		if locking {
			querysets = append(querysets, tags().SelectForUpdate().Filter("name", "test").Explain)
		}
		formats := make([]string, 0, 1+2*len(exFormats(db)))
		formats = append(formats, "")
		for _, f := range exFormats(db) {
			formats = append(formats, f, strings.ToLower(f))
		}
		for idx, explain := range querysets {
			for _, format := range formats {
				t.Run(fmt.Sprintf("queryset=%d/format=%s", idx, format), func(t *testing.T) {
					capture := djangotest.CaptureQueries(db)
					var result string
					err := db.Atomic(context.Background(), func(ctx context.Context) error {
						var err error
						result, err = explain(ctx, format, nil)
						return err
					})
					queries := capture.Queries()
					capture.Stop()
					if err != nil {
						t.Fatalf("Explain: %v", err)
					}
					if len(queries) != 1 {
						t.Fatalf("queries = %d, want 1: %v", len(queries), queries)
					}
					if !strings.HasPrefix(queries[0].SQL, exPrefix(db)) {
						t.Fatalf("query %q does not start with %q", queries[0].SQL, exPrefix(db))
					}
					if result == "" {
						t.Fatal("Explain returned an empty plan")
					}
					switch strings.ToLower(format) {
					case "xml":
						var doc struct{}
						if err := xml.Unmarshal([]byte(result), &doc); err != nil {
							t.Fatalf("QuerySet.explain() result is not valid XML: %v", err)
						}
					case "json":
						var doc any
						if err := json.Unmarshal([]byte(result), &doc); err != nil {
							t.Fatalf("QuerySet.explain() result is not valid JSON: %v", err)
						}
					}
				})
			}
		}
	})
}

// Ported from Django: tests/queries/test_explain.py::ExplainTests.test_unknown_options
func TestExplainUnknownOptions(t *testing.T) {
	djangotest.EachDB(t, exModels(), func(t *testing.T, db *orm.DB) {
		_, err := orm.Query[exTag](db).Explain(context.Background(), "", map[string]any{"TEST": 1, "TEST2": 1})
		assertErrorContains(t, err, "Unknown options: TEST, TEST2")
	})
}

// Ported from Django: tests/queries/test_explain.py::ExplainTests.test_unknown_format
func TestExplainUnknownFormat(t *testing.T) {
	djangotest.EachDB(t, exModels(), func(t *testing.T, db *orm.DB) {
		msg := "DOES NOT EXIST is not a recognized format."
		if formats := exFormats(db); len(formats) > 0 {
			msg += " Allowed formats: " + strings.Join(formats, ", ")
		} else {
			msg += " SQLite does not support any formats."
		}
		_, err := orm.Query[exTag](db).Explain(context.Background(), "does not exist", nil)
		assertErrorContains(t, err, msg)
	})
}

// Ported from Django: tests/queries/test_explain.py::ExplainTests.test_postgres_options
func TestExplainPostgresOptions(t *testing.T) {
	djangotest.EachDB(t, exModels(), func(t *testing.T, db *orm.DB) {
		if db.Dialect().Name() != "postgres" {
			t.Skip("PostgreSQL specific")
		}
		qs := orm.Query[exTag](db).Filter("name", "test")
		testOptions := []map[string]any{
			{"COSTS": false, "BUFFERS": true, "ANALYZE": true},
			{"costs": false, "buffers": true, "analyze": true},
			{"verbose": true, "timing": true, "analyze": true},
			{"verbose": false, "timing": false, "analyze": true},
			{"summary": true},
			{"settings": true},
			{"analyze": true, "wal": true},
		}
		version := exPostgresVersion(t, db)
		if version >= 160000 {
			testOptions = append(testOptions, map[string]any{"generic_plan": true})
		}
		if version >= 170000 {
			testOptions = append(testOptions,
				map[string]any{"memory": true},
				map[string]any{"serialize": "TEXT", "analyze": true},
				map[string]any{"serialize": "text", "analyze": true},
				map[string]any{"serialize": "BINARY", "analyze": true},
				map[string]any{"serialize": "binary", "analyze": true},
			)
		}
		for _, options := range testOptions {
			t.Run(fmt.Sprint(options), func(t *testing.T) {
				capture := djangotest.CaptureQueries(db)
				err := db.Atomic(context.Background(), func(ctx context.Context) error {
					_, err := qs.Explain(ctx, "text", options)
					return err
				})
				queries := capture.Queries()
				capture.Stop()
				if err != nil {
					t.Fatalf("Explain: %v", err)
				}
				if len(queries) != 1 {
					t.Fatalf("queries = %d, want 1: %v", len(queries), queries)
				}
				for name, value := range options {
					var option string
					if s, ok := value.(string); ok {
						option = strings.ToUpper(name) + " " + strings.ToUpper(s)
					} else {
						option = strings.ToUpper(name) + " " + fmt.Sprint(value)
					}
					if !strings.Contains(queries[0].SQL, option) {
						t.Errorf("query %q does not contain %q", queries[0].SQL, option)
					}
				}
			})
		}
	})
}

// Ported from Django: tests/queries/test_explain.py::ExplainTests.test_multi_page_text_explain
func TestExplainMultiPageTextExplain(t *testing.T) {
	djangotest.EachDB(t, exModels(), func(t *testing.T, db *orm.DB) {
		if !strings.Contains(strings.Join(exFormats(db), " "), "TEXT") {
			t.Skip("This backend does not support TEXT format.")
		}
		base := func() *orm.QuerySet[exTag] { return orm.Query[exTag](db).OrderBy() }
		others := make([]orm.AnyQuerySet, 100)
		for i := range others {
			others[i] = base()
		}
		result, err := base().Filter("name", "test").Union(others...).Explain(context.Background(), "text", nil)
		if err != nil {
			t.Fatalf("Explain: %v", err)
		}
		if n := strings.Count(result, "\n"); n < 100 {
			t.Fatalf("lines = %d, want at least 100", n)
		}
	})
}

// Ported from Django: tests/queries/test_explain.py::ExplainTests.test_option_sql_injection
func TestExplainOptionSQLInjection(t *testing.T) {
	djangotest.EachDB(t, exModels(), func(t *testing.T, db *orm.DB) {
		qs := orm.Query[exTag](db).Filter("name", "test")
		_, err := qs.Explain(context.Background(), "", map[string]any{"SUMMARY true) SELECT 1; --": true})
		assertErrorContains(t, err, "Invalid option name: 'SUMMARY true) SELECT 1; --'")
	})
}

// Ported from Django: tests/queries/test_explain.py::ExplainTests.test_invalid_option_names
func TestExplainInvalidOptionNames(t *testing.T) {
	djangotest.EachDB(t, exModels(), func(t *testing.T, db *orm.DB) {
		qs := orm.Query[exTag](db).Filter("name", "test")
		tests := []struct{ option, repr string }{
			{`opt"ion`, `'opt"ion'`},
			{"o'ption", `"o'ption"`},
			{"op`tion", "'op`tion'"},
			{"opti on", "'opti on'"},
			{"option--", "'option--'"},
			{"optio\tn", `'optio\tn'`},
			{"o\nption", `'o\nption'`},
			{"option;", "'option;'"},
			{"你 好", "'你 好'"},
			// [] are used by MSSQL.
			{"option[", "'option['"},
			{"option]", "'option]'"},
		}
		for _, tc := range tests {
			t.Run(tc.option, func(t *testing.T) {
				_, err := qs.Explain(context.Background(), "", map[string]any{tc.option: true})
				assertErrorContains(t, err, "Invalid option name: "+tc.repr)
			})
		}
	})
}

// No Go counterpart: tests/queries/test_explain.py::ExplainTests.test_mysql_text_to_traditional
// and tests/queries/test_explain.py::ExplainTests.test_mysql_analyze (MySQL is not supported).

// No Go counterpart: tests/queries/test_explain.py::ExplainUnsupportedTests.test_message
// (SQLite and PostgreSQL both explain a query).
