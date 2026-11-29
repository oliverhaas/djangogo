// Package modelinheritance_test ports Django's tests/model_inheritance. It
// lives in its own package because the tests declare models with names that
// the orm tests use as well.
package modelinheritance_test

import (
	"github.com/oliverhaas/djangogo/djangotest"
	"github.com/oliverhaas/djangogo/orm"
)

// CommonInfo is tests/model_inheritance/models.py::CommonInfo, an abstract
// base.
type CommonInfo struct {
	Name string `orm:"max_length=50"`
	Age  int    `orm:"type=positive_int"`
}

// Meta makes CommonInfo abstract and orders by name.
func (CommonInfo) Meta() orm.Meta {
	return orm.Meta{Abstract: true, Ordering: []string{"name"}}
}

// String returns the name. Django's __str__ also writes the class name, which
// a method of the embedded struct cannot see.
func (c CommonInfo) String() string { return c.Name }

// Worker is tests/model_inheritance/models.py::Worker. It declares no Meta
// method and gets the one of CommonInfo.
type Worker struct {
	ID int64
	CommonInfo
	Job string `orm:"max_length=50"`
}

// Student is tests/model_inheritance/models.py::Student.
type Student struct {
	ID int64
	CommonInfo
	SchoolClass string `orm:"max_length=10"`
}

// Meta replaces the Meta of CommonInfo, Django's "class Meta: pass".
func (Student) Meta() orm.Meta { return orm.Meta{} }

// Post is tests/model_inheritance/models.py::Post.
type Post struct {
	ID    int64
	Title string `orm:"max_length=50"`
}

// Attachment is tests/model_inheritance/models.py::Attachment, an abstract
// base with a foreign key whose related names depend on the model.
type Attachment struct {
	Post    orm.FK[Post] `orm:"related_name=attached_%(class)s_set;related_query_name=attached_%(app_label)s_%(class)ss"`
	Content string       `orm:"type=text"`
}

// Meta makes Attachment abstract.
func (Attachment) Meta() orm.Meta { return orm.Meta{Abstract: true} }

// Comment is tests/model_inheritance/models.py::Comment.
type Comment struct {
	ID int64
	Attachment
	IsSpam bool
}

// Link is tests/model_inheritance/models.py::Link.
type Link struct {
	ID int64
	Attachment
	URL string `orm:"type=url"`
}

// inheritanceModels is the registry of the ported model inheritance tests.
func inheritanceModels() []any {
	return []any{djangotest.App("model_inheritance",
		&Worker{}, &Student{}, &Post{}, &Comment{}, &Link{})}
}
