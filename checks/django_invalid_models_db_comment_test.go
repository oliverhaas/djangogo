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

// commentedTableRequired is the Model of
// DbTableCommentTests.test_db_table_comment_required_db_features.
type commentedTableRequired struct {
	ID int64
}

// Meta sets the comment of the table and requires comments.
func (commentedTableRequired) Meta() orm.Meta {
	return orm.Meta{
		TableComment:       "Table comment",
		RequiredDBFeatures: []orm.Feature{orm.FeatureComments},
	}
}

// Ported from Django: tests/invalid_models_tests/test_models.py::DbTableCommentTests.test_db_table_comment_required_db_features
//
// Go: SQLite, which has no comments, gets no models.W046 either.
func TestDBTableCommentRequiredDBFeatures(t *testing.T) {
	assertNoDatabaseMessages(t, modelRegistry(t, invalidModelsApp, &commentedTableRequired{}))
}

// commentedColumnRequired is the Model of
// DbCommentTests.test_db_comment_required_db_features.
type commentedColumnRequired struct {
	ID    int64
	Field int64 `orm:"db_comment=Column comment"`
}

// Meta requires comments.
func (commentedColumnRequired) Meta() orm.Meta {
	return orm.Meta{RequiredDBFeatures: []orm.Feature{orm.FeatureComments}}
}

// Ported from Django: tests/invalid_models_tests/test_ordinary_fields.py::DbCommentTests.test_db_comment_required_db_features
//
// Go: SQLite, which has no comments, gets no fields.W163 either.
func TestDBCommentRequiredDBFeatures(t *testing.T) {
	assertNoDatabaseMessages(t, modelRegistry(t, invalidModelsApp, &commentedColumnRequired{}))
}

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
