package checks_test

import (
	"testing"

	"github.com/oliverhaas/djangogo/checks"
	"github.com/oliverhaas/djangogo/conf"
	"github.com/oliverhaas/djangogo/orm"
)

// commentedTable is the Model of DbTableCommentTests.test_db_table_comment.
type commentedTable struct {
	ID int64
}

// Meta sets the comment of the table.
func (commentedTable) Meta() orm.Meta { return orm.Meta{TableComment: "Table comment"} }

// Ported from Django: tests/invalid_models_tests/test_models.py::DbTableCommentTests.test_db_table_comment
//
// Go: the port runs the checks with a SQLite and a PostgreSQL database
// default. Without databases, the check does not run.
func TestDBTableComment(t *testing.T) {
	reg := modelRegistry(t, invalidModelsApp, &commentedTable{})
	assertMessages(t, databaseMessages(reg, conf.DriverSQLite), checks.Warning(
		"SQLite does not support comments on tables (db_table_comment).",
		checks.Obj(model(t, reg, &commentedTable{})),
		checks.ID("models.W046"),
	))
	assertMessages(t, databaseMessages(reg, conf.DriverPostgres))
	assertMessages(t, modelMessages(reg))
}

// No Go counterpart: tests/invalid_models_tests/test_models.py::DbTableCommentTests.test_db_table_comment_required_db_features
// No Go counterpart: tests/invalid_models_tests/test_ordinary_fields.py::DbCommentTests.test_db_comment_required_db_features
//
// Go: Meta has no required_db_features.

// Ported from Django: tests/invalid_models_tests/test_ordinary_fields.py::DbCommentTests.test_db_comment
//
// Go: the port runs the checks with a SQLite and a PostgreSQL database
// default. Without databases, the check does not run.
func TestDBComment(t *testing.T) {
	type Model struct {
		ID    int64
		Field int64 `orm:"db_comment=Column comment"`
	}
	reg := modelRegistry(t, invalidModelsApp, &Model{})
	assertMessages(t, databaseMessages(reg, conf.DriverSQLite), checks.Warning(
		"SQLite does not support comments on columns (db_comment).",
		checks.Obj("invalid_models_tests.Model.field"),
		checks.ID("fields.W163"),
	))
	assertMessages(t, databaseMessages(reg, conf.DriverPostgres))
	assertMessages(t, modelMessages(reg))
}

// No Django test exists: a many-to-many field refuses db_comment, where
// Django warns that it has no effect (fields.W346), as it refuses null.
func TestDBCommentOnManyToManyRefused(t *testing.T) {
	type Target struct {
		ID int64
	}
	type Model struct {
		ID  int64
		M2M orm.M2M[Target] `orm:"db_comment=Column comment"`
	}
	assertRegisterError(t, `"db_comment=Column comment" is not valid on a many-to-many field`, &Target{}, &Model{})
}
