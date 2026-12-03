package forms_test

import (
	"context"
	"net/url"
	"testing"
	"time"

	"github.com/oliverhaas/djangogo/djangotest"
	"github.com/oliverhaas/djangogo/forms"
	"github.com/oliverhaas/djangogo/orm"
)

// The tests in this file are ports of the ModelFormsTests of Django's
// tests/validation/tests.py.

// vfAuthor is tests/validation/models.py::Author.
type vfAuthor struct {
	ID   int64
	Name string `orm:"max_length=100"`
}

// vfArticle is tests/validation/models.py::Article.
type vfArticle struct {
	ID      int64
	Title   string           `orm:"max_length=100"`
	Author  orm.FK[vfAuthor] `orm:"on_delete=cascade"`
	PubDate time.Time        `orm:"blank"`
}

// Clean is Article.clean: an article without a pub_date is published now.
func (a *vfArticle) Clean() error {
	if a.PubDate.IsZero() {
		a.PubDate = time.Now()
	}
	return nil
}

// eachValidationForms runs fn on each database with the validation models
// and the author of setUpTestData.
func eachValidationForms(t *testing.T, fn func(t *testing.T, db *orm.DB, author *vfAuthor)) {
	t.Helper()
	djangotest.EachDB(t, []any{djangotest.App("validation", &vfAuthor{}, &vfArticle{})}, func(t *testing.T, db *orm.DB) {
		author := &vfAuthor{Name: "Joseph Kocherhans"}
		if err := orm.Query[vfAuthor](db).Create(context.Background(), author); err != nil {
			t.Fatal(err)
		}
		fn(t, db, author)
	})
}

// vfArticleForm is ArticleForm, every field of Article but author, for
// instance when it is not nil.
func vfArticleForm(db *orm.DB, instance *vfArticle, data url.Values) *forms.ModelForm[vfArticle] {
	form := forms.NewModelForm[vfArticle](db, forms.WithExclude("author"))
	if instance != nil {
		form = form.WithInstance(instance)
	}
	return form.Bind(data)
}

// Go: the instance of a valid form is the counterpart of save(commit=False).
//
// Ported from Django: tests/validation/tests.py::ModelFormsTests.test_partial_validation
func TestValidationModelFormsPartialValidation(t *testing.T) {
	eachValidationForms(t, func(t *testing.T, db *orm.DB, author *vfAuthor) {
		// Make sure the "commit=False and set field values later" idiom still
		// works with model validation.
		form := vfArticleForm(db, nil, vals(
			"title", "The state of model validation",
			"pub_date", "2010-1-10 14:49:00",
		))
		djangotest.AssertEqual(t, form.Errors().Fields(), []string(nil))
		article := form.Instance()
		article.Author.SetKey(author.ID)
		if err := orm.Query[vfArticle](db).Save(context.Background(), article); err != nil {
			t.Fatal(err)
		}
	})
}

// Ported from Django: tests/validation/tests.py::ModelFormsTests.test_validation_with_empty_blank_field
func TestValidationModelFormsValidationWithEmptyBlankField(t *testing.T) {
	eachValidationForms(t, func(t *testing.T, db *orm.DB, author *vfAuthor) {
		// Since a value for pub_date wasn't provided and the field is
		// blank=True, model-validation should pass.
		// Also, Article.clean() should be run, so pub_date will be filled after
		// validation, so the form should save cleanly even though pub_date is
		// not allowed to be null.
		article := &vfArticle{}
		article.Author.SetKey(author.ID)
		form := vfArticleForm(db, article, vals("title", "The state of model validation"))
		djangotest.AssertEqual(t, form.Errors().Fields(), []string(nil))
		djangotest.AssertEqual(t, form.Instance().PubDate.IsZero(), false)
		if _, err := form.Save(context.Background()); err != nil {
			t.Fatal(err)
		}
	})
}

// Ported from Django: tests/validation/tests.py::ModelFormsTests.test_validation_with_invalid_blank_field
func TestValidationModelFormsValidationWithInvalidBlankField(t *testing.T) {
	eachValidationForms(t, func(t *testing.T, db *orm.DB, author *vfAuthor) {
		// Even though pub_date is set to blank=True, an invalid value was
		// provided, so it should fail validation.
		article := &vfArticle{}
		article.Author.SetKey(author.ID)
		form := vfArticleForm(db, article, vals("title", "The state of model validation", "pub_date", "never"))
		djangotest.AssertEqual(t, form.Errors().Fields(), []string{"pub_date"})
	})
}
