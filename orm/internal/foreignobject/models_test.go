// Package foreignobject_test ports the single-column cases of Django's
// tests/foreign_object. It lives in its own package because the tests
// declare models with names that the orm tests use as well.
//
// Django builds most of these tests on ForeignObject, a relation over one or
// more columns that it keeps out of its public API. Go has no ForeignObject:
// a relation of one column is an orm.FK, and multi-column relations are out
// of scope like composite primary keys. The models here keep the fields that
// the single-column tests use.
package foreignobject_test

import (
	"github.com/oliverhaas/djangogo/djangotest"
	"github.com/oliverhaas/djangogo/orm"
)

// Country is tests/foreign_object/models/person.py::Country.
type Country struct {
	ID   int64
	Name string `orm:"max_length=50"`
}

// String returns the name, Django's __str__.
func (c Country) String() string { return c.Name }

// Person is tests/foreign_object/models/person.py::Person. Django's
// person_country is a ForeignObject from person_country_id to the id of
// Country. Go: a foreign key with the same column. The friends relation
// through Friendship has two columns and is left out.
type Person struct {
	ID            int64
	Name          string          `orm:"max_length=128"`
	PersonCountry orm.FK[Country] `orm:"on_delete=cascade"`
}

// Meta orders people by name.
func (Person) Meta() orm.Meta { return orm.Meta{Ordering: []string{"name"}} }

// String returns the name, Django's __str__.
func (p Person) String() string { return p.Name }

// Article is tests/foreign_object/models/article.py::Article. Django's
// active_translation and active_translation_q are ForeignObject subclasses
// that join on the active language; Go has neither the custom relation
// classes nor translations, so they are left out.
type Article struct {
	ID      int64
	PubDate orm.Date
}

// NewsArticle is tests/foreign_object/models/article.py::NewsArticle, a
// child of Article under multi-table inheritance.
type NewsArticle struct {
	Article
}

// ArticleTranslation is
// tests/foreign_object/models/article.py::ArticleTranslation.
type ArticleTranslation struct {
	ID       int64
	Article  orm.FK[Article] `orm:"on_delete=cascade"`
	Lang     string          `orm:"max_length=2"`
	Title    string          `orm:"max_length=100"`
	Body     string          `orm:"type=text"`
	Abstract *string         `orm:"type=text;null"`
}

// Meta makes the article and the language unique together.
func (ArticleTranslation) Meta() orm.Meta {
	return orm.Meta{UniqueTogether: [][]string{{"article", "lang"}}}
}

// ArticleTag is tests/foreign_object/models/article.py::ArticleTag.
type ArticleTag struct {
	ID      int64
	Article orm.FK[Article] `orm:"on_delete=cascade;related_name=tags;related_query_name=tag"`
	Name    string          `orm:"max_length=255"`
}

// ArticleIdea is tests/foreign_object/models/article.py::ArticleIdea.
type ArticleIdea struct {
	ID       int64
	Articles orm.M2M[Article] `orm:"related_name=ideas;related_query_name=idea_things"`
	Name     string           `orm:"max_length=255"`
}

// Customer is tests/foreign_object/models/customers.py::Customer. Django's
// address is a ForeignObject over two columns and is left out.
type Customer struct {
	ID         int64
	Company    string `orm:"max_length=1"`
	CustomerID int
}

// Meta makes the company and the customer id unique together.
func (Customer) Meta() orm.Meta {
	return orm.Meta{UniqueTogether: [][]string{{"company", "customer_id"}}}
}

// CustomerTab is tests/foreign_object/models/customers.py::CustomerTab.
// Django's customer is a ForeignObject from customer_id to the id of
// Customer. Go: a foreign key with the same column.
type CustomerTab struct {
	ID       int64
	Customer orm.FK[Customer] `orm:"on_delete=cascade"`
}

// Meta limits the customer key with a check constraint.
func (CustomerTab) Meta() orm.Meta {
	return orm.Meta{
		Constraints: []orm.Constraint{
			orm.CheckConstraint{
				Condition: orm.Q("customer__lt", 1000),
				Name:      "customer_id_limit",
			},
		},
	}
}

// models returns the models of the tests, under the app label
// foreign_object.
func models() []any {
	return []any{djangotest.App("foreign_object",
		&Country{}, &Person{},
		&Article{}, &NewsArticle{}, &ArticleTranslation{}, &ArticleTag{}, &ArticleIdea{},
		&Customer{}, &CustomerTab{})}
}
