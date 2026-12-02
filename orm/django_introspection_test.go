package orm_test

import (
	"context"
	"slices"
	"testing"
	"time"

	"github.com/oliverhaas/djangogo/djangotest"
	"github.com/oliverhaas/djangogo/orm"
)

// ixReporter is Django's introspection.Reporter.
type ixReporter struct {
	ID             int64
	FirstName      string `orm:"max_length=30"`
	LastName       string `orm:"max_length=30"`
	Email          string `orm:"type=email"`
	FacebookUserID *int64 `orm:"type=bigint;null"`
	RawData        []byte `orm:"null"`
	SmallInt       int16  `orm:"type=smallint"`
	Interval       time.Duration
}

// Meta sets the unique fields of ixReporter.
func (ixReporter) Meta() orm.Meta {
	return orm.Meta{UniqueTogether: [][]string{{"first_name", "last_name"}}}
}

// ixArticle is Django's introspection.Article.
type ixArticle struct {
	ID                 int64
	Headline           string `orm:"max_length=100"`
	PubDate            orm.Date
	Body               string              `orm:"type=text;default="`
	Reporter           orm.FK[ixReporter]  `orm:"on_delete=cascade"`
	ResponseTo         orm.FK[ixArticle]   `orm:"null;on_delete=set_null"`
	UnmanagedReporters orm.M2M[ixReporter] `orm:"through=ixArticleReporter;related_name=+"`
}

// Meta sets the ordering and the indexes of ixArticle.
func (ixArticle) Meta() orm.Meta {
	return orm.Meta{
		Ordering: []string{"headline"},
		Indexes: []orm.Index{
			{Fields: []string{"headline", "pub_date"}},
			{Fields: []string{"headline", "response_to", "pub_date", "reporter"}},
		},
	}
}

// ixArticleReporter is Django's introspection.ArticleReporter, an unmanaged
// model.
type ixArticleReporter struct {
	ID       int64
	Article  orm.FK[ixArticle]  `orm:"on_delete=cascade"`
	Reporter orm.FK[ixReporter] `orm:"on_delete=cascade"`
}

// Meta makes ixArticleReporter unmanaged.
func (ixArticleReporter) Meta() orm.Meta { return orm.Meta{Unmanaged: true} }

// ixModels returns the models of Django's introspection test app.
func ixModels() []any {
	return []any{djangotest.App("introspection", &ixReporter{}, &ixArticle{}, &ixArticleReporter{})}
}

// Ported from Django: tests/introspection/tests.py::IntrospectionTests.test_table_names
func TestIntrospectionTableNames(t *testing.T) {
	djangotest.EachDB(t, ixModels(), func(t *testing.T, db *orm.DB) {
		tl, err := db.TableNames(context.Background())
		if err != nil {
			t.Fatal(err)
		}
		djangotest.AssertEqual(t, slices.IsSorted(tl), true)
		djangotest.AssertEqual(t, slices.Contains(tl, "introspection_ixreporter"), true)
		djangotest.AssertEqual(t, slices.Contains(tl, "introspection_ixarticle"), true)
	})
}

// Ported from Django: tests/introspection/tests.py::IntrospectionTests.test_get_table_description_names
func TestIntrospectionGetTableDescriptionNames(t *testing.T) {
	djangotest.EachDB(t, ixModels(), func(t *testing.T, db *orm.DB) {
		m, _ := db.Registry().ModelOf(&ixReporter{})
		desc, err := db.ColumnNames(context.Background(), m.Table())
		if err != nil {
			t.Fatal(err)
		}
		columns := make([]string, 0, len(m.Fields()))
		for _, f := range m.Fields() {
			columns = append(columns, f.Column)
		}
		djangotest.AssertEqual(t, desc, columns)
	})
}
