package orm_test

import (
	"testing"

	"github.com/oliverhaas/djangogo/djangotest"
	"github.com/oliverhaas/djangogo/orm"
)

// Django's model_package app keeps its models in a models package with
// submodules and one more model in tests.py. The package of a Go model plays
// no part in registration: the app label groups the models.
//
// No Go counterpart: tests/model_package/tests.py::ModelPackageTests.test_m2m_tables_in_subpackage_models: Python module layout
// No Go counterpart: tests/model_package/tests.py::ModelPackageTests.test_models_in_the_test_package: Python module layout

// Ported from Django: tests/model_package/tests.py::ModelPackageTests.test_automatic_m2m_column_names
//
// Go: Django names the target by the dotted string
// "model_package.Publication"; a Go M2M names it by type. The Go names of the
// through fields are the model names, and Attr is Django's field name.
func TestModelPackageAutomaticM2MColumnNames(t *testing.T) {
	type Publication struct {
		ID    int64
		Title string `orm:"max_length=30"`
	}
	type Article struct {
		ID           int64
		Headline     string               `orm:"max_length=100"`
		Publications orm.M2M[Publication] `orm:"blank"`
	}
	reg := djangotest.NewRegistry(t, djangotest.App("model_package", &Publication{}, &Article{}))
	article, ok := reg.ModelOf(Article{})
	if !ok {
		t.Fatal("Article is not registered")
	}
	f, ok := article.ManyToManyField("publications")
	if !ok {
		t.Fatal("Article has no many-to-many field publications")
	}
	fields := f.Rel.Through.Fields()
	djangotest.AssertEqual(t, len(fields), 3)
	djangotest.AssertEqual(t, fields[1].Attr, "article")
	djangotest.AssertEqual(t, fields[1].Column, "article_id")
	djangotest.AssertEqual(t, fields[2].Attr, "publication")
	djangotest.AssertEqual(t, fields[2].Column, "publication_id")

	djangotest.AssertEqual(t, f.Rel.Through.Table(), "model_package_article_publications")
	djangotest.AssertEqual(t, f.Rel.SourceField.Column, "article_id")
	djangotest.AssertEqual(t, f.Rel.TargetField.Column, "publication_id")
}
