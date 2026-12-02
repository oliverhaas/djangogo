package orm_test

import (
	"context"
	"testing"

	"github.com/oliverhaas/djangogo/djangotest"
	"github.com/oliverhaas/djangogo/orm"
)

// ccAuthor is tests/custom_columns/models.py::Author: its columns and table
// have names of their own, one with a space.
type ccAuthor struct {
	AuthorID  int64  `orm:"pk;column=Author ID"`
	FirstName string `orm:"max_length=30;column=firstname"`
	LastName  string `orm:"max_length=30;column=last"`
}

// Meta names the table and orders authors as Django's Author.
func (ccAuthor) Meta() orm.Meta {
	return orm.Meta{Table: "my_author_table", Ordering: []string{"last_name", "first_name"}}
}

// String returns the full name, as Django's Author.__str__.
func (a ccAuthor) String() string { return a.FirstName + " " + a.LastName }

// ccArticle is tests/custom_columns/models.py::Article: a many-to-many table
// with a name of its own and a foreign key whose column has the name of the
// primary key column of Author.
type ccArticle struct {
	ArticleID     int64             `orm:"pk;column=Article ID"`
	Headline      string            `orm:"max_length=100"`
	Authors       orm.M2M[ccAuthor] `orm:"db_table=my_m2m_table"`
	PrimaryAuthor orm.FK[ccAuthor]  `orm:"null;on_delete=set_null;column=Author ID;related_name=primary_set"`
}

// Meta orders articles by headline as Django's Article.
func (ccArticle) Meta() orm.Meta { return orm.Meta{Ordering: []string{"headline"}} }

// String returns the headline, as Django's Article.__str__.
func (a ccArticle) String() string { return a.Headline }

// ccModels returns the model list for the custom_columns test app.
func ccModels() []any {
	return []any{djangotest.App("custom_columns", &ccAuthor{}, &ccArticle{})}
}

// ccData holds the objects of CustomColumnsTests.setUpTestData.
type ccData struct {
	a1, a2  *ccAuthor
	article *ccArticle
}

// ccSetUp creates John Smith and Peter Jones and an article by both.
func ccSetUp(t *testing.T, db *orm.DB) ccData {
	t.Helper()
	d := ccData{
		a1: create(t, db, &ccAuthor{FirstName: "John", LastName: "Smith"}),
		a2: create(t, db, &ccAuthor{FirstName: "Peter", LastName: "Jones"}),
	}
	d.article = create(t, db, &ccArticle{
		Headline:      "Django lets you build web apps easily",
		PrimaryAuthor: fkOf(d.a1),
	})
	if err := orm.Many[ccAuthor](db, d.article, "authors").Set(context.Background(), []*ccAuthor{d.a1, d.a2}); err != nil {
		t.Fatalf("article.authors.set: %v", err)
	}
	return d
}

// ccAuthorNames runs qs and returns the full names of its authors.
func ccAuthorNames(t *testing.T, qs *orm.QuerySet[ccAuthor]) []string {
	t.Helper()
	rows, err := qs.All(context.Background())
	if err != nil {
		t.Fatalf("authors: %v", err)
	}
	out := make([]string, len(rows))
	for i, r := range rows {
		out[i] = r.String()
	}
	return out
}

// Ported from Django: tests/custom_columns/tests.py::CustomColumnsTests.test_query_all_available_authors
func TestCustomColumnsQueryAllAvailableAuthors(t *testing.T) {
	djangotest.EachDB(t, ccModels(), func(t *testing.T, db *orm.DB) {
		ccSetUp(t, db)
		djangotest.AssertSequenceEqual(t, ccAuthorNames(t, orm.Query[ccAuthor](db)),
			[]string{"Peter Jones", "John Smith"})
	})
}

// Ported from Django: tests/custom_columns/tests.py::CustomColumnsTests.test_get_first_name
// Ported from Django: tests/custom_columns/tests.py::CustomColumnsTests.test_author_get
func TestCustomColumnsGetFirstName(t *testing.T) {
	djangotest.EachDB(t, ccModels(), func(t *testing.T, db *orm.DB) {
		d := ccSetUp(t, db)
		got, err := orm.Query[ccAuthor](db).Get(context.Background(), "first_name__exact", "John")
		if err != nil {
			t.Fatalf("get: %v", err)
		}
		djangotest.AssertEqual(t, got.AuthorID, d.a1.AuthorID)
	})
}

// Ported from Django: tests/custom_columns/tests.py::CustomColumnsTests.test_filter_first_name
// Ported from Django: tests/custom_columns/tests.py::CustomColumnsTests.test_author_filtering
func TestCustomColumnsFilterFirstName(t *testing.T) {
	djangotest.EachDB(t, ccModels(), func(t *testing.T, db *orm.DB) {
		ccSetUp(t, db)
		djangotest.AssertSequenceEqual(t,
			ccAuthorNames(t, orm.Query[ccAuthor](db).Filter("first_name__exact", "John")),
			[]string{"John Smith"})
	})
}

// Ported from Django: tests/custom_columns/tests.py::CustomColumnsTests.test_field_error
// Ported from Django: tests/custom_columns/tests.py::CustomColumnsTests.test_filter_on_nonexistent_field
//
// Go: the choices name the primary key author_id, the Go attribute of the
// field, and the reverse relation ccarticle, after the Go type of Article.
func TestCustomColumnsFieldError(t *testing.T) {
	djangotest.EachDB(t, ccModels(), func(t *testing.T, db *orm.DB) {
		ccSetUp(t, db)
		_, err := orm.Query[ccAuthor](db).Filter("firstname__exact", "John").All(context.Background())
		assertFieldError(t, err, "annot resolve keyword 'firstname' into field. Choices are: "+
			"author_id, ccarticle, first_name, last_name, primary_set")
	})
}

// No Go counterpart: tests/custom_columns/tests.py::CustomColumnsTests.test_attribute_error
//
// Go: the struct of a model has no field named after a column, which the
// compiler checks.

// Ported from Django: tests/custom_columns/tests.py::CustomColumnsTests.test_get_all_authors_for_an_article
func TestCustomColumnsGetAllAuthorsForAnArticle(t *testing.T) {
	djangotest.EachDB(t, ccModels(), func(t *testing.T, db *orm.DB) {
		d := ccSetUp(t, db)
		djangotest.AssertSequenceEqual(t,
			ccAuthorNames(t, orm.Many[ccAuthor](db, d.article, "authors").QuerySet()),
			[]string{"Peter Jones", "John Smith"})
	})
}

// Ported from Django: tests/custom_columns/tests.py::CustomColumnsTests.test_get_all_articles_for_an_author
//
// Go: the reverse relation is ccarticle_set, after the Go type of Article.
func TestCustomColumnsGetAllArticlesForAnAuthor(t *testing.T) {
	djangotest.EachDB(t, ccModels(), func(t *testing.T, db *orm.DB) {
		d := ccSetUp(t, db)
		djangotest.AssertQuerySetEqual(t, orm.Many[ccArticle](db, d.a1, "ccarticle_set").QuerySet(),
			[]string{"Django lets you build web apps easily"},
			func(a ccArticle) string { return a.Headline })
	})
}

// Ported from Django: tests/custom_columns/tests.py::CustomColumnsTests.test_get_author_m2m_relation
func TestCustomColumnsGetAuthorM2MRelation(t *testing.T) {
	djangotest.EachDB(t, ccModels(), func(t *testing.T, db *orm.DB) {
		d := ccSetUp(t, db)
		djangotest.AssertSequenceEqual(t,
			ccAuthorNames(t, orm.Many[ccAuthor](db, d.article, "authors").Filter("last_name", "Jones")),
			[]string{"Peter Jones"})
	})
}

// Ported from Django: tests/custom_columns/tests.py::CustomColumnsTests.test_author_querying
func TestCustomColumnsAuthorQuerying(t *testing.T) {
	djangotest.EachDB(t, ccModels(), func(t *testing.T, db *orm.DB) {
		ccSetUp(t, db)
		djangotest.AssertSequenceEqual(t,
			ccAuthorNames(t, orm.Query[ccAuthor](db).OrderBy("last_name")),
			[]string{"Peter Jones", "John Smith"})
	})
}

// Ported from Django: tests/custom_columns/tests.py::CustomColumnsTests.test_author_get_attributes
//
// Go: the struct has no field named after the columns firstname and last,
// which the compiler checks in place of Django's AttributeError.
func TestCustomColumnsAuthorGetAttributes(t *testing.T) {
	djangotest.EachDB(t, ccModels(), func(t *testing.T, db *orm.DB) {
		ccSetUp(t, db)
		a, err := orm.Query[ccAuthor](db).Get(context.Background(), "last_name__exact", "Smith")
		if err != nil {
			t.Fatalf("get: %v", err)
		}
		djangotest.AssertEqual(t, a.FirstName, "John")
		djangotest.AssertEqual(t, a.LastName, "Smith")
	})
}

// Ported from Django: tests/custom_columns/tests.py::CustomColumnsTests.test_m2m_table
func TestCustomColumnsM2MTable(t *testing.T) {
	djangotest.EachDB(t, ccModels(), func(t *testing.T, db *orm.DB) {
		d := ccSetUp(t, db)
		authors := orm.Many[ccAuthor](db, d.article, "authors")
		djangotest.AssertSequenceEqual(t, ccAuthorNames(t, authors.OrderBy("last_name")),
			[]string{"Peter Jones", "John Smith"})
		djangotest.AssertQuerySetEqual(t, orm.Many[ccArticle](db, d.a1, "ccarticle_set").QuerySet(),
			[]int64{d.article.ArticleID}, func(a ccArticle) int64 { return a.ArticleID })
		djangotest.AssertSequenceEqual(t, ccAuthorNames(t, authors.Filter("last_name", "Jones")),
			[]string{"Peter Jones"})
	})
}
