package orm_test

import (
	"strings"
	"testing"

	"github.com/oliverhaas/djangogo/djangotest"
	"github.com/oliverhaas/djangogo/orm"
	"github.com/oliverhaas/djangogo/orm/backends/postgres"
	"github.com/oliverhaas/djangogo/orm/backends/sqlite"
)

// The tests in this file port Django's tests/model_indexes/tests.py. Django
// checks the options of an index when it builds an Index; Go checks them
// when it registers a model or renders an index with orm.IndexSQL.

// miBook mirrors Django's model_indexes.Book.
type miBook struct {
	ID       int64
	Title    string `orm:"max_length=50"`
	Author   string `orm:"max_length=50"`
	Pages    int    `orm:"column=page_count"`
	Shortcut string `orm:"max_length=50;db_tablespace=idx_tbls"`
	Isbn     string `orm:"max_length=50;db_tablespace=idx_tbls"`
	Barcode  string `orm:"max_length=31"`
}

// Meta keeps Django's table, so the default index names match Django's, and
// declares the indexes of Django's Book.
func (miBook) Meta() orm.Meta {
	return orm.Meta{
		Table: "model_indexes_book",
		Indexes: []orm.Index{
			{Fields: []string{"title"}},
			{Fields: []string{"isbn", "id"}},
			{Fields: []string{"barcode"}, Name: "%(app_label)s_%(class)s_barcode_idx"},
		},
	}
}

// miNamedBook is miBook with the unnamed indexes of
// test_name_auto_generation.
type miNamedBook struct {
	ID     int64
	Author string `orm:"max_length=50"`
	Pages  int    `orm:"column=page_count"`
}

// Meta keeps Django's table of Book and declares the unnamed indexes.
func (miNamedBook) Meta() orm.Meta {
	return orm.Meta{
		Table: "model_indexes_book",
		Indexes: []orm.Index{
			{Fields: []string{"author"}},
			{Fields: []string{"-author"}},
			{Fields: []string{"pages"}},
		},
	}
}

// miAbstractModel mirrors Django's model_indexes.AbstractModel.
type miAbstractModel struct {
	Name     string `orm:"max_length=50"`
	Shortcut string `orm:"max_length=3"`
}

// Meta makes miAbstractModel abstract with an unnamed index and an index
// named after the app and the model.
func (miAbstractModel) Meta() orm.Meta {
	return orm.Meta{
		Abstract: true,
		Indexes: []orm.Index{
			{Fields: []string{"name"}},
			{Fields: []string{"shortcut"}, Name: "%(app_label)s_%(class)s_idx"},
		},
	}
}

// miChildModel1 mirrors Django's model_indexes.ChildModel1.
type miChildModel1 struct {
	ID int64
	miAbstractModel
}

// miChildModel2 mirrors Django's model_indexes.ChildModel2.
type miChildModel2 struct {
	ID int64
	miAbstractModel
}

// miModel registers m in the app model_indexes and returns it.
func miModel(t *testing.T, m any) *orm.Model {
	t.Helper()
	model, err := orm.NewRegistry().RegisterApp("model_indexes", m)
	if err != nil {
		t.Fatalf("register: %v", err)
	}
	return model
}

// miIndexError returns the error of rendering idx on Django's Book, which
// stands in for Django's ValueError of Index().
func miIndexError(t *testing.T, idx orm.Index) error {
	t.Helper()
	_, err := orm.IndexSQL(sqlite.New(), miModel(t, &miBook{}), idx)
	return err
}

// miIndexNames returns the names of the indexes of m.
func miIndexNames(m *orm.Model) []string {
	indexes := m.Indexes()
	names := make([]string, len(indexes))
	for i, idx := range indexes {
		names[i] = idx.Name
	}
	return names
}

// No Go counterpart: tests/model_indexes/tests.py::SimpleIndexesTests.test_suffix
// No Go counterpart: tests/model_indexes/tests.py::SimpleIndexesTests.test_repr
// No Go counterpart: tests/model_indexes/tests.py::SimpleIndexesTests.test_eq
// No Go counterpart: tests/model_indexes/tests.py::SimpleIndexesTests.test_eq_func
// No Go counterpart: tests/model_indexes/tests.py::SimpleIndexesTests.test_clone
// No Go counterpart: tests/model_indexes/tests.py::SimpleIndexesTests.test_clone_with_expressions
//
// Go: orm.Index is a plain struct value. Its name always ends in "_idx", Go
// prints it with %v, compares it with reflect.DeepEqual and copies it on
// assignment; the autodetector compares indexes by their migration source.

// No Go counterpart: tests/model_indexes/tests.py::SimpleIndexesTests.test_index_fields_type
// No Go counterpart: tests/model_indexes/tests.py::SimpleIndexesTests.test_index_fields_strings
// No Go counterpart: tests/model_indexes/tests.py::SimpleIndexesTests.test_fields_tuple
// No Go counterpart: tests/model_indexes/tests.py::SimpleIndexesTests.test_opclasses_requires_list_or_tuple
// No Go counterpart: tests/model_indexes/tests.py::SimpleIndexesTests.test_condition_must_be_q
// No Go counterpart: tests/model_indexes/tests.py::SimpleIndexesTests.test_include_requires_list_or_tuple
//
// Go: the types of the fields of orm.Index rule these values out at compile
// time.

// Ported from Django: tests/model_indexes/tests.py::SimpleIndexesTests.test_requires_field_or_expression
func TestModelIndexesRequiresFieldOrExpression(t *testing.T) {
	err := miIndexError(t, orm.Index{})
	assertErrorContains(t, err, "At least one field or expression is required to define an index.")
}

// Ported from Django: tests/model_indexes/tests.py::SimpleIndexesTests.test_expressions_and_fields_mutually_exclusive
func TestModelIndexesExpressionsAndFieldsMutuallyExclusive(t *testing.T) {
	err := miIndexError(t, orm.Index{Expressions: []orm.Expr{orm.Upper("foo")}, Fields: []string{"field"}})
	assertErrorContains(t, err, "Index.fields and expressions are mutually exclusive.")
}

// Ported from Django: tests/model_indexes/tests.py::SimpleIndexesTests.test_opclasses_requires_index_name
func TestModelIndexesOpClassesRequiresIndexName(t *testing.T) {
	err := miIndexError(t, orm.Index{OpClasses: []string{"jsonb_path_ops"}})
	assertErrorContains(t, err, "An index must be named to use opclasses.")
}

// Ported from Django: tests/model_indexes/tests.py::SimpleIndexesTests.test_opclasses_and_fields_same_length
func TestModelIndexesOpClassesAndFieldsSameLength(t *testing.T) {
	err := miIndexError(t, orm.Index{
		Name: "test_opclass", Fields: []string{"field", "other"}, OpClasses: []string{"jsonb_path_ops"},
	})
	assertErrorContains(t, err, "Index.fields and Index.opclasses must have the same number of elements.")
}

// Ported from Django: tests/model_indexes/tests.py::SimpleIndexesTests.test_condition_requires_index_name
func TestModelIndexesConditionRequiresIndexName(t *testing.T) {
	err := miIndexError(t, orm.Index{Condition: orm.Q("pages__gt", 400)})
	assertErrorContains(t, err, "An index must be named to use condition.")
}

// Ported from Django: tests/model_indexes/tests.py::SimpleIndexesTests.test_expressions_requires_index_name
func TestModelIndexesExpressionsRequiresIndexName(t *testing.T) {
	err := miIndexError(t, orm.Index{Expressions: []orm.Expr{orm.Lower("field")}})
	assertErrorContains(t, err, "An index must be named to use expressions.")
}

// Ported from Django: tests/model_indexes/tests.py::SimpleIndexesTests.test_expressions_with_opclasses
//
// Go: the message leaves out Django's hint at OpClass(), which Go lacks.
func TestModelIndexesExpressionsWithOpClasses(t *testing.T) {
	err := miIndexError(t, orm.Index{
		Expressions: []orm.Expr{orm.Lower("field")}, Name: "test_func_opclass", OpClasses: []string{"jsonb_path_ops"},
	})
	assertErrorContains(t, err, "Index.opclasses cannot be used with expressions.")
}

// Ported from Django: tests/model_indexes/tests.py::SimpleIndexesTests.test_include_requires_index_name
func TestModelIndexesIncludeRequiresIndexName(t *testing.T) {
	err := miIndexError(t, orm.Index{Fields: []string{"field"}, Include: []string{"other"}})
	assertErrorContains(t, err, "A covering index must be named.")
}

// Ported from Django: tests/model_indexes/tests.py::SimpleIndexesTests.test_name_auto_generation
//
// Go: the registry names the unnamed indexes of a model. Go has no
// Index.suffix to make too long.
func TestModelIndexesNameAutoGeneration(t *testing.T) {
	names := miIndexNames(miModel(t, &miNamedBook{}))
	djangotest.AssertEqual(t, names, []string{
		"model_index_author_0f5565_idx",
		// '-' for DESC columns is accounted for in the index name.
		"model_index_author_708765_idx",
		// Fields are truncated in the name, which uses the db_column.
		"model_index_page_co_69235a_idx",
	})
}

// No Go counterpart: tests/model_indexes/tests.py::SimpleIndexesTests.test_name_auto_generation_with_quoted_db_table
//
// Go: Meta.Table is a bare table name; Go has no quoted or schema-qualified
// table names to split.

// Ported from Django: tests/model_indexes/tests.py::SimpleIndexesTests.test_name_set
//
// Go: "%(class)s" is the lowercased name of the Go type, miBook.
func TestModelIndexesNameSet(t *testing.T) {
	djangotest.AssertEqual(t, miIndexNames(miModel(t, &miBook{})), []string{
		"model_index_title_196f42_idx",
		"model_index_isbn_34f975_idx",
		"model_indexes_mibook_barcode_idx",
	})
}

// Ported from Django: tests/model_indexes/tests.py::SimpleIndexesTests.test_abstract_children
//
// Go: the Go type names give the tables model_indexes_michildmodel1 and
// model_indexes_michildmodel2, so the hashes of the default names differ from
// Django's. The expected names follow Django's names_digest for these tables.
func TestModelIndexesAbstractChildren(t *testing.T) {
	djangotest.AssertEqual(t, miIndexNames(miModel(t, &miChildModel1{})), []string{
		"model_index_name_22ea3a_idx", "model_indexes_michildmodel1_idx",
	})
	djangotest.AssertEqual(t, miIndexNames(miModel(t, &miChildModel2{})), []string{
		"model_index_name_9a3006_idx", "model_indexes_michildmodel2_idx",
	})
}

// miIndexSQL renders idx on Django's Book for PostgreSQL, a database with
// tablespaces, under the DEFAULT_INDEX_TABLESPACE indexDefault, Django's
// index.create_sql(Book, editor).
func miIndexSQL(t *testing.T, indexDefault string, idx orm.Index) string {
	t.Helper()
	reg := orm.NewRegistry()
	reg.SetDefaultTablespaces("", indexDefault)
	m, err := reg.RegisterApp("model_indexes", &miBook{})
	if err != nil {
		t.Fatalf("register: %v", err)
	}
	sql, err := orm.IndexSQL(postgres.New(), m, idx)
	if err != nil {
		t.Fatalf("render the index: %v", err)
	}
	return sql
}

// miAssertIn asserts that sql contains part, Django's assertIn.
func miAssertIn(t *testing.T, part, sql string) {
	t.Helper()
	if !strings.Contains(sql, part) {
		t.Errorf("%s lacks %s", sql, part)
	}
}

// miAssertNotIn asserts that sql does not contain part, Django's assertNotIn.
func miAssertNotIn(t *testing.T, part, sql string) {
	t.Helper()
	if strings.Contains(sql, part) {
		t.Errorf("%s contains %s", sql, part)
	}
}

// Ported from Django: tests/model_indexes/tests.py::IndexesTests.test_db_tablespace
//
// Go: Django evaluates DEFAULT_INDEX_TABLESPACE when it defines the model
// class and runs one branch per test run; a registry takes the setting, so
// both run.
func TestModelIndexesDBTablespace(t *testing.T) {
	for _, indexDefault := range []string{"", "idx_dflt"} {
		t.Run("DEFAULT_INDEX_TABLESPACE="+indexDefault, func(t *testing.T) {
			// Index with db_tablespace attribute.
			for _, fields := range [][]string{
				// Field with db_tablespace specified on model.
				{"shortcut"},
				// Field without db_tablespace specified on model.
				{"author"},
				// Multi-column with db_tablespaces specified on model.
				{"shortcut", "isbn"},
				// Multi-column without db_tablespace specified on model.
				{"title", "author"},
			} {
				sql := strings.ToLower(miIndexSQL(t, indexDefault, orm.Index{Fields: fields, DBTablespace: "idx_tbls2"}))
				miAssertIn(t, `"idx_tbls2"`, sql)
			}
			// Indexes without db_tablespace attribute.
			for _, fields := range [][]string{{"author"}, {"shortcut", "isbn"}, {"title", "author"}} {
				sql := miIndexSQL(t, indexDefault, orm.Index{Fields: fields})
				if indexDefault != "" {
					miAssertIn(t, `"`+indexDefault+`"`, strings.ToLower(sql))
				} else {
					miAssertNotIn(t, "TABLESPACE", sql)
				}
			}
			// Field with db_tablespace specified on the model and an index without
			// db_tablespace.
			sql := strings.ToLower(miIndexSQL(t, indexDefault, orm.Index{Fields: []string{"shortcut"}}))
			miAssertIn(t, `"idx_tbls"`, sql)
		})
	}
}

// Ported from Django: tests/model_indexes/tests.py::IndexesTests.test_func_with_tablespace
func TestModelIndexesFuncWithTablespace(t *testing.T) {
	for _, indexDefault := range []string{"", "idx_dflt"} {
		t.Run("DEFAULT_INDEX_TABLESPACE="+indexDefault, func(t *testing.T) {
			// Functional index with db_tablespace attribute.
			sql := miIndexSQL(t, indexDefault, orm.Index{
				Expressions: []orm.Expr{orm.OrderBy(orm.Lower("shortcut").Desc())}, Name: "functional_tbls", DBTablespace: "idx_tbls2",
			})
			miAssertIn(t, postgres.New().Quote("idx_tbls2"), sql)
			// Functional index without db_tablespace attribute.
			sql = miIndexSQL(t, indexDefault, orm.Index{
				Expressions: []orm.Expr{orm.OrderBy(orm.Lower("shortcut").Desc())}, Name: "functional_no_tbls",
			})
			if indexDefault != "" {
				miAssertIn(t, postgres.New().Quote(indexDefault), sql)
			} else {
				miAssertNotIn(t, "TABLESPACE", sql)
			}
		})
	}
}
