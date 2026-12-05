package migrations_test

import (
	"context"
	"strings"
	"testing"

	"github.com/oliverhaas/djangogo/migrations"
	"github.com/oliverhaas/djangogo/orm"
	"github.com/oliverhaas/djangogo/orm/backends/postgres"
	"github.com/oliverhaas/djangogo/orm/backends/sqlite"
)

// tsScientistRef is tests/model_options/models/tablespaces.py::ScientistRef.
type tsScientistRef struct {
	ID   int64
	Name string `orm:"max_length=50"`
}

// Meta names the table as Django's.
func (tsScientistRef) Meta() orm.Meta { return orm.Meta{Table: "model_options_scientistref"} }

// tsArticleRef is Django's ArticleRef.
type tsArticleRef struct {
	ID        int64
	Title     string                  `orm:"max_length=50;unique"`
	Code      string                  `orm:"max_length=50;unique"`
	Authors   orm.M2M[tsScientistRef] `orm:"related_name=articles_written_set"`
	Reviewers orm.M2M[tsScientistRef] `orm:"related_name=articles_reviewed_set"`
}

// Meta names the table as Django's.
func (tsArticleRef) Meta() orm.Meta { return orm.Meta{Table: "model_options_articleref"} }

// tsScientist is Django's Scientist: ScientistRef in the tablespace tbl_tbsp.
type tsScientist struct {
	ID   int64
	Name string `orm:"max_length=50"`
}

// Meta puts the table in tbl_tbsp.
func (tsScientist) Meta() orm.Meta {
	return orm.Meta{Table: "model_options_scientistref", DBTablespace: "tbl_tbsp"}
}

// tsArticle is Django's Article: ArticleRef in the tablespace tbl_tbsp, with
// the index of Code and those of the join table of Reviewers in idx_tbsp.
type tsArticle struct {
	ID        int64
	Title     string               `orm:"max_length=50;unique"`
	Code      string               `orm:"max_length=50;unique;db_tablespace=idx_tbsp"`
	Authors   orm.M2M[tsScientist] `orm:"related_name=articles_written_set"`
	Reviewers orm.M2M[tsScientist] `orm:"related_name=articles_reviewed_set;db_tablespace=idx_tbsp"`
}

// Meta puts the table in tbl_tbsp.
func (tsArticle) Meta() orm.Meta {
	return orm.Meta{Table: "model_options_articleref", DBTablespace: "tbl_tbsp"}
}

// tablespaceRegistry registers models in the app model_options of a
// registry whose DEFAULT_INDEX_TABLESPACE is indexDefault.
func tablespaceRegistry(t *testing.T, indexDefault string, models ...any) *orm.Registry {
	t.Helper()
	reg := orm.NewRegistry()
	reg.SetDefaultTablespaces("", indexDefault)
	for _, m := range models {
		if _, err := reg.RegisterApp("model_options", m); err != nil {
			t.Fatalf("RegisterApp %T: %v", m, err)
		}
	}
	if err := reg.Resolve(); err != nil {
		t.Fatalf("Resolve: %v", err)
	}
	reg.Freeze()
	return reg
}

// tablespaceCreateSQL returns the statements that creating model, a model of
// reg, collects for d, Django's create_model with collect_sql.
func tablespaceCreateSQL(t *testing.T, d orm.Dialect, reg *orm.Registry, model string) []string {
	t.Helper()
	state := migrations.StateFromRegistry(reg)
	op := migrations.CreateModel{Name: model}
	stmts, err := migrations.CollectSQLFrom(d, reg, func(e *migrations.SchemaEditor) error {
		return op.DatabaseForwards(context.Background(), "model_options", e, migrations.NewProjectState(), state)
	})
	if err != nil {
		t.Fatalf("collect the SQL of %s: %v", model, err)
	}
	return stmts
}

// sqlForTable returns the CREATE TABLE statement of table in stmts, the
// sql_for_table of Django's test.
func sqlForTable(t *testing.T, stmts []string, table string) string {
	t.Helper()
	for _, s := range stmts {
		if strings.HasPrefix(s, `CREATE TABLE "`+table+`" (`) {
			return s
		}
	}
	t.Fatalf("no CREATE TABLE %s in %q", table, stmts)
	return ""
}

// sqlForIndex returns the CREATE INDEX statements on table in stmts, the
// sql_for_index of Django's test.
func sqlForIndex(stmts []string, table string) string {
	var out []string
	for _, s := range stmts {
		if strings.HasPrefix(s, "CREATE INDEX ") && strings.Contains(s, ` ON "`+table+`" (`) {
			out = append(out, s)
		}
	}
	return strings.Join(out, "\n")
}

// assertNumContains asserts that haystack holds needle count times.
func assertNumContains(t *testing.T, haystack, needle string, count int) {
	t.Helper()
	if got := strings.Count(haystack, needle); got != count {
		t.Errorf("Found %d instances of '%s', expected %d in %s", got, needle, count, haystack)
	}
}

// tablespaceSettings runs fn under each DEFAULT_INDEX_TABLESPACE that the
// branches of Django's tests read: unset and idx_dflt.
//
// Go: Django evaluates the setting when it defines the model class and runs
// one branch per test run; a registry takes the setting, so both run.
func tablespaceSettings(t *testing.T, fn func(t *testing.T, indexDefault string)) {
	for _, indexDefault := range []string{"", "idx_dflt"} {
		t.Run("DEFAULT_INDEX_TABLESPACE="+indexDefault, func(t *testing.T) { fn(t, indexDefault) })
	}
}

// Ported from Django: tests/model_options/test_tablespaces.py::TablespacesTests.test_tablespace_for_model
func TestTablespaceForModel(t *testing.T) {
	tablespaceSettings(t, func(t *testing.T, indexDefault string) {
		reg := tablespaceRegistry(t, indexDefault, &tsScientist{})
		sql := strings.ToLower(sqlForTable(t, tablespaceCreateSQL(t, postgres.New(), reg, "tsScientist"), "model_options_scientistref"))
		if indexDefault != "" {
			// 1 for the table
			assertNumContains(t, sql, "tbl_tbsp", 1)
			// 1 for the index on the primary key
			assertNumContains(t, sql, indexDefault, 1)
		} else {
			// 1 for the table + 1 for the index on the primary key
			assertNumContains(t, sql, "tbl_tbsp", 2)
		}
	})
}

// Ported from Django: tests/model_options/test_tablespaces.py::TablespacesTests.test_tablespace_ignored_for_model
func TestTablespaceIgnoredForModel(t *testing.T) {
	// No tablespace-related SQL
	d := sqlite.New()
	got := sqlForTable(t, tablespaceCreateSQL(t, d, tablespaceRegistry(t, "", &tsScientist{}), "tsScientist"), "model_options_scientistref")
	want := sqlForTable(t, tablespaceCreateSQL(t, d, tablespaceRegistry(t, "", &tsScientistRef{}), "tsScientistRef"), "model_options_scientistref")
	if got != want {
		t.Errorf("got %s, want %s", got, want)
	}
}

// Ported from Django: tests/model_options/test_tablespaces.py::TablespacesTests.test_tablespace_for_indexed_field
func TestTablespaceForIndexedField(t *testing.T) {
	tablespaceSettings(t, func(t *testing.T, indexDefault string) {
		reg := tablespaceRegistry(t, indexDefault, &tsScientist{}, &tsArticle{})
		sql := strings.ToLower(sqlForTable(t, tablespaceCreateSQL(t, postgres.New(), reg, "tsArticle"), "model_options_articleref"))
		if indexDefault != "" {
			// 1 for the table
			assertNumContains(t, sql, "tbl_tbsp", 1)
			// 1 for the primary key + 1 for the index on code
			assertNumContains(t, sql, indexDefault, 2)
		} else {
			// 1 for the table + 1 for the primary key + 1 for the index on code
			assertNumContains(t, sql, "tbl_tbsp", 3)
		}

		// 1 for the index on reference
		assertNumContains(t, sql, "idx_tbsp", 1)
	})
}

// Ported from Django: tests/model_options/test_tablespaces.py::TablespacesTests.test_tablespace_ignored_for_indexed_field
func TestTablespaceIgnoredForIndexedField(t *testing.T) {
	// No tablespace-related SQL
	d := sqlite.New()
	got := sqlForTable(t, tablespaceCreateSQL(t, d, tablespaceRegistry(t, "", &tsScientist{}, &tsArticle{}), "tsArticle"), "model_options_articleref")
	want := sqlForTable(t, tablespaceCreateSQL(t, d, tablespaceRegistry(t, "", &tsScientistRef{}, &tsArticleRef{}), "tsArticleRef"), "model_options_articleref")
	if got != want {
		t.Errorf("got %s, want %s", got, want)
	}
}

// Ported from Django: tests/model_options/test_tablespaces.py::TablespacesTests.test_tablespace_for_many_to_many_field
//
// Go: creating Article creates its join tables, Django's Authors and
// Reviewers, whose statements the test picks out.
func TestTablespaceForManyToManyField(t *testing.T) {
	tablespaceSettings(t, func(t *testing.T, indexDefault string) {
		reg := tablespaceRegistry(t, indexDefault, &tsScientist{}, &tsArticle{})
		stmts := tablespaceCreateSQL(t, postgres.New(), reg, "tsArticle")

		sql := strings.ToLower(sqlForTable(t, stmts, "model_options_articleref_authors"))
		// The join table of the ManyToManyField goes to the model's tablespace,
		// and its indexes too, unless DEFAULT_INDEX_TABLESPACE is set.
		if indexDefault != "" {
			// 1 for the table
			assertNumContains(t, sql, "tbl_tbsp", 1)
			// 1 for the primary key
			assertNumContains(t, sql, indexDefault, 1)
		} else {
			// 1 for the table + 1 for the index on the primary key
			assertNumContains(t, sql, "tbl_tbsp", 2)
		}
		assertNumContains(t, sql, "idx_tbsp", 0)

		sql = strings.ToLower(sqlForIndex(stmts, "model_options_articleref_authors"))
		// The ManyToManyField declares no db_tablespace, its indexes go to
		// the model's tablespace, unless DEFAULT_INDEX_TABLESPACE is set.
		if indexDefault != "" {
			assertNumContains(t, sql, indexDefault, 2)
		} else {
			assertNumContains(t, sql, "tbl_tbsp", 2)
		}
		assertNumContains(t, sql, "idx_tbsp", 0)

		sql = strings.ToLower(sqlForTable(t, stmts, "model_options_articleref_reviewers"))
		// The join table of the ManyToManyField goes to the model's tablespace,
		// and its indexes too, unless DEFAULT_INDEX_TABLESPACE is set.
		if indexDefault != "" {
			// 1 for the table
			assertNumContains(t, sql, "tbl_tbsp", 1)
			// 1 for the primary key
			assertNumContains(t, sql, indexDefault, 1)
		} else {
			// 1 for the table + 1 for the index on the primary key
			assertNumContains(t, sql, "tbl_tbsp", 2)
		}
		assertNumContains(t, sql, "idx_tbsp", 0)

		sql = strings.ToLower(sqlForIndex(stmts, "model_options_articleref_reviewers"))
		// The ManyToManyField declares db_tablespace, its indexes go there.
		assertNumContains(t, sql, "tbl_tbsp", 0)
		assertNumContains(t, sql, "idx_tbsp", 2)
	})
}

// The ORM creates a table, the index of its primary key and its unique
// columns in the tablespaces the schema editor gives them.
//
// No Django test exists: Django creates tables through the schema editor
// only.
func TestTablespaceORMCreateTable(t *testing.T) {
	tablespaceSettings(t, func(t *testing.T, indexDefault string) {
		reg := tablespaceRegistry(t, indexDefault, &tsScientist{}, &tsArticle{})
		stmts := tablespaceCreateSQL(t, postgres.New(), reg, "tsArticle")
		article, _ := reg.ModelOf(&tsArticle{})
		reviewers, _ := article.ManyToManyField("Reviewers")
		for _, m := range []*orm.Model{article, reviewers.Rel.Through} {
			got := strings.ToLower(postgres.New().CreateTableSQL(m))
			want := strings.ToLower(sqlForTable(t, stmts, m.Table()))
			for _, needle := range []string{"tbl_tbsp", "idx_tbsp", "idx_dflt"} {
				assertNumContains(t, got, needle, strings.Count(want, needle))
			}
		}
	})
}
