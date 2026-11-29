package orm_test

import (
	"context"
	"testing"
	"time"

	"github.com/oliverhaas/djangogo/djangotest"
	"github.com/oliverhaas/djangogo/orm"
)

// Models ported from Django's tests/field_defaults/models.py. DBArticle,
// DBDefaults, DBDefaultsFunction, DBDefaultsPK and DBDefaultsFK are left
// out: they need db_default, which the ORM does not have.

// fdArticle is tests/field_defaults/models.py::Article.
type fdArticle struct {
	ID       int64
	Headline string `orm:"max_length=100;default=Default headline"`
	PubDate  time.Time
}

// Meta sets the default of pub_date to the current time, Django's
// default=datetime.now.
func (fdArticle) Meta() orm.Meta {
	return orm.Meta{DefaultFunc: map[string]orm.ValueFunc{
		"pub_date": func(context.Context) (any, error) { return time.Now(), nil },
	}}
}

// fieldDefaultsModels is the registry of the ported field_defaults tests.
func fieldDefaultsModels() []any {
	return []any{djangotest.App("field_defaults", &fdArticle{})}
}

// Ported from Django: tests/field_defaults/tests.py::DefaultTests.test_field_defaults
func TestFieldDefaultsFieldDefaults(t *testing.T) {
	djangotest.EachDB(t, fieldDefaultsModels(), func(t *testing.T, db *orm.DB) {
		ctx := context.Background()
		a := &fdArticle{}
		now := time.Now()
		if err := orm.Query[fdArticle](db).Create(ctx, a); err != nil {
			t.Fatalf("Create: %v", err)
		}
		if a.ID == 0 {
			t.Fatalf("ID = 0, want the primary key of the saved row")
		}
		djangotest.AssertEqual(t, a.Headline, "Default headline")
		if d := a.PubDate.Sub(now); d < 0 || d > 5*time.Second {
			t.Errorf("PubDate = %v, want within 5s after %v", a.PubDate, now)
		}
		got := mustGet(t, orm.Query[fdArticle](db), "pk", a.ID)
		if d := got.PubDate.Sub(a.PubDate); d < -time.Millisecond || d > time.Millisecond {
			t.Errorf("stored PubDate = %v, want %v", got.PubDate, a.PubDate)
		}
	})
}

// Ported from Django: tests/field_defaults/tests.py::DefaultTests.test_field_db_defaults_returning
func TestFieldDefaultsFieldDBDefaultsReturning(t *testing.T) {
	t.Skip("FIXME-PORT: needs db_default, which the ORM does not have")
}

// Ported from Django: tests/field_defaults/tests.py::DefaultTests.test_field_db_defaults_refresh
func TestFieldDefaultsFieldDBDefaultsRefresh(t *testing.T) {
	t.Skip("FIXME-PORT: needs db_default, which the ORM does not have")
}

// Ported from Django: tests/field_defaults/tests.py::DefaultTests.test_null_db_default
func TestFieldDefaultsNullDBDefault(t *testing.T) {
	t.Skip("FIXME-PORT: needs db_default, which the ORM does not have")
}

// Ported from Django: tests/field_defaults/tests.py::DefaultTests.test_db_default_function
func TestFieldDefaultsDBDefaultFunction(t *testing.T) {
	t.Skip("FIXME-PORT: needs db_default, which the ORM does not have")
}

// Ported from Django: tests/field_defaults/tests.py::DefaultTests.test_both_default
func TestFieldDefaultsBothDefault(t *testing.T) {
	t.Skip("FIXME-PORT: needs db_default, which the ORM does not have")
}

// Ported from Django: tests/field_defaults/tests.py::DefaultTests.test_pk_db_default
func TestFieldDefaultsPKDBDefault(t *testing.T) {
	t.Skip("FIXME-PORT: needs db_default, which the ORM does not have")
}

// Ported from Django: tests/field_defaults/tests.py::DefaultTests.test_foreign_key_db_default
func TestFieldDefaultsForeignKeyDBDefault(t *testing.T) {
	t.Skip("FIXME-PORT: needs db_default, which the ORM does not have")
}

// Ported from Django: tests/field_defaults/tests.py::DefaultTests.test_case_when_db_default_returning
func TestFieldDefaultsCaseWhenDBDefaultReturning(t *testing.T) {
	t.Skip("FIXME-PORT: needs db_default, which the ORM does not have")
}

// Ported from Django: tests/field_defaults/tests.py::DefaultTests.test_case_when_db_default_no_returning
func TestFieldDefaultsCaseWhenDBDefaultNoReturning(t *testing.T) {
	t.Skip("FIXME-PORT: needs db_default, which the ORM does not have")
}

// Ported from Django: tests/field_defaults/tests.py::DefaultTests.test_bulk_create_all_db_defaults
func TestFieldDefaultsBulkCreateAllDBDefaults(t *testing.T) {
	t.Skip("FIXME-PORT: needs db_default, which the ORM does not have")
}

// Ported from Django: tests/field_defaults/tests.py::DefaultTests.test_bulk_create_all_db_defaults_one_field
func TestFieldDefaultsBulkCreateAllDBDefaultsOneField(t *testing.T) {
	t.Skip("FIXME-PORT: needs db_default, which the ORM does not have")
}

// Ported from Django: tests/field_defaults/tests.py::DefaultTests.test_bulk_create_mixed_db_defaults
func TestFieldDefaultsBulkCreateMixedDBDefaults(t *testing.T) {
	t.Skip("FIXME-PORT: needs db_default, which the ORM does not have")
}

// Ported from Django: tests/field_defaults/tests.py::DefaultTests.test_bulk_create_mixed_db_defaults_function
func TestFieldDefaultsBulkCreateMixedDBDefaultsFunction(t *testing.T) {
	t.Skip("FIXME-PORT: needs db_default, which the ORM does not have")
}

// Ported from Django: tests/field_defaults/tests.py::DefaultTests.test_full_clean
func TestFieldDefaultsFullClean(t *testing.T) {
	t.Skip("FIXME-PORT: needs db_default, which the ORM does not have")
}

// Ported from Django: tests/field_defaults/tests.py::AllowedDefaultTests.test_allowed
func TestFieldDefaultsAllowed(t *testing.T) {
	t.Skip("FIXME-PORT: needs db_default, which the ORM does not have")
}

// Ported from Django: tests/field_defaults/tests.py::AllowedDefaultTests.test_disallowed
func TestFieldDefaultsDisallowed(t *testing.T) {
	t.Skip("FIXME-PORT: needs db_default, which the ORM does not have")
}
