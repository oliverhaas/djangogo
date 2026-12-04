package forms_test

import (
	"context"
	"fmt"
	"slices"
	"strconv"
	"testing"
	"time"

	"github.com/oliverhaas/djangogo/djangotest"
	"github.com/oliverhaas/djangogo/files"
	"github.com/oliverhaas/djangogo/forms"
	"github.com/oliverhaas/djangogo/orm"
)

// The tests of tests/model_forms/tests.py on the defaults of
// PublicationDefaults, on uniqueness under model inheritance and on
// one-to-one fields.

// Ported from Django: tests/model_forms/tests.py::ModelFormBaseTest.test_default_splitdatetime_field
// Go: the ORM calls a function of Meta.DefaultFunc when it saves, so the
// default of datetime_published is checked on the saved object.
func TestModelFormDefaultSplitdatetimeField(t *testing.T) {
	eachMF(t, func(t *testing.T, db *orm.DB) {
		ctx := context.Background()
		newForm := func() *forms.ModelForm[PublicationDefaults] {
			return forms.NewModelForm[PublicationDefaults](db, forms.WithFields("datetime_published"),
				forms.WithFormField("datetime_published", forms.NewSplitDateTimeField(forms.Required(false))))
		}
		mf1 := newForm().Bind(vals())
		equal(t, mf1.Errors().Len(), 0)
		m1, err := mf1.Save(ctx)
		if err != nil {
			t.Fatal(err)
		}
		if want := time.Date(2000, 1, 1, 0, 0, 0, 0, time.UTC); !m1.DatetimePublished.Equal(want) {
			t.Errorf("datetime_published = %v, want %v", m1.DatetimePublished, want)
		}

		mf2 := newForm().Bind(vals("datetime_published_0", "2010-01-01", "datetime_published_1", "0:00:00"))
		equal(t, mf2.Errors().Len(), 0)
		equal(t, mf2.Instance().DatetimePublished.Format(time.DateTime), "2010-01-01 00:00:00")
	})
}

// Ported from Django: tests/model_forms/tests.py::ModelFormBaseTest.test_default_filefield
// Go: the instance of the form after validation is the counterpart of
// save(commit=False).
func TestModelFormDefaultFilefield(t *testing.T) {
	eachMF(t, func(t *testing.T, db *orm.DB) {
		newForm := func() *forms.ModelForm[PublicationDefaults] {
			return forms.NewModelForm[PublicationDefaults](db, forms.WithFields("file"))
		}
		mf1 := newForm().Bind(vals())
		equal(t, mf1.Errors().Len(), 0)
		equal(t, mf1.Instance().File.Name, "default.txt")

		mf2 := newForm().BindFiles(vals(), uploads("file", files.NewSimpleUploadedFile("name", []byte("foo"), "")))
		equal(t, mf2.Errors().Len(), 0)
		equal(t, mf2.Instance().File.Name, "name")
	})
}

// Ported from Django: tests/model_forms/tests.py::ModelFormBaseTest.test_default_selectdatewidget
// Go: the ORM calls a function of Meta.DefaultFunc when it saves, so the
// default of date_published is checked on the saved object.
func TestModelFormDefaultSelectdatewidget(t *testing.T) {
	eachMF(t, func(t *testing.T, db *orm.DB) {
		ctx := context.Background()
		newForm := func() *forms.ModelForm[PublicationDefaults] {
			return forms.NewModelForm[PublicationDefaults](db, forms.WithFields("date_published"),
				forms.WithFormField("date_published",
					forms.NewDateField(forms.Required(false), forms.UseWidget(forms.SelectDateWidget{}))))
		}
		mf1 := newForm().Bind(vals())
		equal(t, mf1.Errors().Len(), 0)
		m1, err := mf1.Save(ctx)
		if err != nil {
			t.Fatal(err)
		}
		equal(t, m1.DatePublished, orm.DateFromTime(time.Now()))

		mf2 := newForm().Bind(vals(
			"date_published_year", "2010",
			"date_published_month", "1",
			"date_published_day", "1",
		))
		equal(t, mf2.Errors().Len(), 0)
		equal(t, mf2.Instance().DatePublished, orm.NewDate(2010, 1, 1))
	})
}

// Ported from Django: tests/model_forms/tests.py::OtherModelFormTests.test_callable_field_default
// Go: mode has the tag default "di" (see PublicationDefaults), which is no
// function, so its select has no hidden initial input.
func TestOtherModelFormCallableFieldDefault(t *testing.T) {
	eachMF(t, func(t *testing.T, db *orm.DB) {
		newForm := func() *forms.ModelForm[PublicationDefaults] {
			return forms.NewModelForm[PublicationDefaults](db,
				forms.WithFields("title", "date_published", "mode", "category"))
		}
		todayStr := orm.DateFromTime(time.Now()).String()
		assertHTMLEqual(t, newForm().AsP(), fmt.Sprintf(`
<p><label for="id_title">Title:</label>
<input id="id_title" maxlength="30" name="title" type="text" required>
</p>
<p><label for="id_date_published">Date published:</label>
<input id="id_date_published" name="date_published" type="text" value="%[1]s"
    required>
<input id="initial-id_date_published" name="initial-date_published"
    type="hidden" value="%[1]s">
</p>
<p><label for="id_mode">Mode:</label> <select id="id_mode" name="mode">
<option value="di" selected>direct</option>
<option value="de">delayed</option></select>
</p>
<p>
<label for="id_category">Category:</label>
<select id="id_category" name="category">
<option value="1">Games</option>
<option value="2">Comics</option>
<option value="3" selected>Novel</option></select>
<input id="initial-id_category" name="initial-category" type="hidden"
    value="3">
</p>`, todayStr))
		boundForm := newForm().Bind(vals(
			"title", "",
			"date_published", todayStr,
			"initial-date_published", todayStr,
			"mode", "di",
			"initial-mode", "di",
			"category", "3",
			"initial-category", "3",
		))
		equal(t, boundForm.HasChanged(), false)
	})
}

// createUniqueWriter creates the writer of the setUp of Django's UniqueTest.
func createUniqueWriter(t *testing.T, db *orm.DB) *Writer {
	t.Helper()
	writer := &Writer{Name: "Mike Royko"}
	if err := orm.Query[Writer](db).Create(context.Background(), writer); err != nil {
		t.Fatal(err)
	}
	return writer
}

// derivedBookForm is DerivedBookForm of Django's tests/model_forms/tests.py.
func derivedBookForm(db *orm.DB) *forms.ModelForm[DerivedBook] {
	return forms.NewModelForm[DerivedBook](db, forms.WithFields(forms.AllFields))
}

// Ported from Django: tests/model_forms/tests.py::UniqueTest.test_inherited_unique
func TestUniqueInheritedUnique(t *testing.T) {
	eachMF(t, func(t *testing.T, db *orm.DB) {
		writer := createUniqueWriter(t, db)
		one := 1
		book := &Book{Title: "Boss", SpecialID: &one}
		book.Author.SetPK(writer.ID)
		if err := orm.Query[Book](db).Create(context.Background(), book); err != nil {
			t.Fatal(err)
		}
		form := derivedBookForm(db).Bind(vals(
			"title", "Other",
			"author", strconv.FormatInt(writer.ID, 10),
			"special_id", "1",
			"isbn", "12345",
		))
		equal(t, form.IsValid(), false)
		equal(t, form.Errors().Len(), 1)
		equal(t, form.Errors().Messages()["special_id"], []string{"Book with this Special id already exists."})
	})
}

// Ported from Django: tests/model_forms/tests.py::UniqueTest.test_inherited_unique_together
func TestUniqueInheritedUniqueTogether(t *testing.T) {
	eachMF(t, func(t *testing.T, db *orm.DB) {
		writer := createUniqueWriter(t, db)
		author := strconv.FormatInt(writer.ID, 10)
		form := forms.NewModelForm[Book](db, forms.WithFields(forms.AllFields)).
			Bind(vals("title", "Boss", "author", author))
		equal(t, form.IsValid(), true)
		if _, err := form.Save(context.Background()); err != nil {
			t.Fatal(err)
		}
		derived := derivedBookForm(db).Bind(vals("title", "Boss", "author", author, "isbn", "12345"))
		equal(t, derived.IsValid(), false)
		equal(t, derived.Errors().Len(), 1)
		equal(t, derived.Errors().Messages()["__all__"], []string{"Book with this Title and Author already exists."})
	})
}

// createDerivedBook creates the DerivedBook of the abstract inheritance tests
// of Django's UniqueTest.
func createDerivedBook(t *testing.T, db *orm.DB, writer *Writer) {
	t.Helper()
	book := &DerivedBook{Book: Book{Title: "Boss"}, BookXtra: BookXtra{ISBN: "12345"}}
	book.Author.SetPK(writer.ID)
	if err := orm.Query[DerivedBook](db).Create(context.Background(), book); err != nil {
		t.Fatal(err)
	}
}

// Ported from Django: tests/model_forms/tests.py::UniqueTest.test_abstract_inherited_unique
func TestUniqueAbstractInheritedUnique(t *testing.T) {
	eachMF(t, func(t *testing.T, db *orm.DB) {
		writer := createUniqueWriter(t, db)
		createDerivedBook(t, db, writer)
		form := derivedBookForm(db).Bind(vals(
			"title", "Other",
			"author", strconv.FormatInt(writer.ID, 10),
			"isbn", "12345",
			"suffix1", "1",
			"suffix2", "2",
		))
		equal(t, form.IsValid(), false)
		equal(t, form.Errors().Len(), 1)
		equal(t, form.Errors().Messages()["isbn"], []string{"Derived book with this Isbn already exists."})
	})
}

// Ported from Django: tests/model_forms/tests.py::UniqueTest.test_abstract_inherited_unique_together
func TestUniqueAbstractInheritedUniqueTogether(t *testing.T) {
	eachMF(t, func(t *testing.T, db *orm.DB) {
		writer := createUniqueWriter(t, db)
		createDerivedBook(t, db, writer)
		form := derivedBookForm(db).Bind(vals(
			"title", "Other",
			"author", strconv.FormatInt(writer.ID, 10),
			"isbn", "9876",
			"suffix1", "0",
			"suffix2", "0",
		))
		equal(t, form.IsValid(), false)
		equal(t, form.Errors().Len(), 1)
		equal(t, form.Errors().Messages()["__all__"],
			[]string{"Derived book with this Suffix1 and Suffix2 already exists."})
	})
}

// Ported from Django: tests/model_forms/tests.py::UniqueTest.test_inherited_unique_for_date
// Go: Django binds the last form to the Post p; a DerivedPost form takes a
// *DerivedPost, so the instance is a DerivedPost that holds the fields of p.
func TestUniqueInheritedUniqueForDate(t *testing.T) {
	eachMF(t, func(t *testing.T, db *orm.DB) {
		p := &Post{Title: "Django 1.0 is released", Slug: "Django 1.0", Subtitle: "Finally", Posted: orm.NewDate(2008, 9, 3)}
		if err := orm.Query[Post](db).Create(context.Background(), p); err != nil {
			t.Fatal(err)
		}
		newForm := func() *forms.ModelForm[DerivedPost] {
			return forms.NewModelForm[DerivedPost](db, forms.WithFields(forms.AllFields))
		}
		form := newForm().Bind(vals("title", "Django 1.0 is released", "posted", "2008-09-03"))
		equal(t, form.IsValid(), false)
		equal(t, form.Errors().Len(), 1)
		equal(t, form.Errors().Messages()["title"], []string{"Title must be unique for Posted date."})
		form = newForm().Bind(vals("title", "Work on Django 1.1 begins", "posted", "2008-09-03"))
		equal(t, form.IsValid(), true)
		form = newForm().Bind(vals("title", "Django 1.0 is released", "posted", "2008-09-04"))
		equal(t, form.IsValid(), true)
		form = newForm().Bind(vals("slug", "Django 1.0", "posted", "2008-01-01"))
		equal(t, form.IsValid(), false)
		equal(t, form.Errors().Len(), 1)
		equal(t, form.Errors().Messages()["slug"], []string{"Slug must be unique for Posted year."})
		form = newForm().Bind(vals("subtitle", "Finally", "posted", "2008-09-30"))
		equal(t, form.IsValid(), false)
		equal(t, form.Errors().Messages()["subtitle"], []string{"Subtitle must be unique for Posted month."})
		form = newForm().WithInstance(&DerivedPost{Post: *p}).Bind(vals(
			"subtitle", "Finally",
			"title", "Django 1.0 is released",
			"slug", "Django 1.0",
			"posted", "2008-09-03",
		))
		equal(t, form.IsValid(), true)
	})
}

// articleModels are the models an ImprovedArticle needs.
func articleModels(more ...any) []any {
	return append([]any{&Writer{}, &Category{}, &Article{}}, more...)
}

// Ported from Django: tests/model_forms/tests.py::ModelOneToOneFieldTests.test_modelform_onetoonefield
// Go: the ORM declares a parent link only on the embedded parent of
// multi-table inheritance, so ImprovedArticleWithParentLink, a one-to-one
// field with parent_link=True and no parent, has no counterpart.
// TestModelOneToOneFieldModelformSubclassedModel checks that the parent link
// of BetterWriter gets no form field.
func TestModelOneToOneFieldModelformOnetoonefield(t *testing.T) {
	djangotest.EachDB(t, articleModels(&ImprovedArticle{}), func(t *testing.T, db *orm.DB) {
		form := forms.NewModelForm[ImprovedArticle](db, forms.WithFields(forms.AllFields))
		equal(t, form.FieldNames(), []string{"article"})
	})
}

// Ported from Django: tests/model_forms/tests.py::ModelOneToOneFieldTests.test_modelform_subclassed_model
// Go: InitialFromStruct is model_to_dict. It has no exclude argument, and no
// names select every field, so the calls with fields=[] and exclude are left
// out.
func TestModelOneToOneFieldModelformSubclassedModel(t *testing.T) {
	djangotest.EachDB(t, []any{&Writer{}, &BetterWriter{}}, func(t *testing.T, db *orm.DB) {
		ctx := context.Background()
		newForm := func() *forms.ModelForm[BetterWriter] {
			return forms.NewModelForm[BetterWriter](db, forms.WithFields(forms.AllFields))
		}
		bw := &BetterWriter{Writer: Writer{Name: "Joe Better"}, Score: 10}
		if err := orm.Query[BetterWriter](db).Create(ctx, bw); err != nil {
			t.Fatal(err)
		}
		m := newForm().Model()
		keys := func(d map[string]any) []string {
			out := make([]string, 0, len(d))
			for k := range d {
				out = append(out, k)
			}
			slices.Sort(out)
			return out
		}
		equal(t, keys(forms.InitialFromStruct(m, bw)), []string{"id", "name", "score", "writer_ptr"})
		equal(t, keys(forms.InitialFromStruct(m, bw, "id", "name")), []string{"id", "name"})
		equal(t, newForm().FieldNames(), []string{"name", "score"})

		form := newForm().Bind(vals("name", "Some Name", "score", "12"))
		equal(t, form.IsValid(), true)
		bw2, err := form.Save(ctx)
		if err != nil {
			t.Fatal(err)
		}
		equal(t, bw2.Score, 12)
	})
}

// Ported from Django: tests/model_forms/tests.py::ModelOneToOneFieldTests.test_onetoonefield
// Go: the saved profile holds the key of its writer; Fetch loads the writer
// that __str__ loads in Django.
func TestModelOneToOneFieldOnetoonefield(t *testing.T) {
	djangotest.EachDB(t, []any{&Writer{}, &WriterProfile{}}, func(t *testing.T, db *orm.DB) {
		ctx := context.Background()
		newForm := func() *forms.ModelForm[WriterProfile] {
			return forms.NewModelForm[WriterProfile](db, forms.WithFields(forms.AllFields))
		}
		royko := &Writer{Name: "Mike Royko"}
		woodward := &Writer{Name: "Bob Woodward"}
		for _, w := range []*Writer{royko, woodward} {
			if err := orm.Query[Writer](db).Create(ctx, w); err != nil {
				t.Fatal(err)
			}
		}

		assertHTMLEqual(t, newForm().AsP(), fmt.Sprintf(`
<p><label for="id_writer">Writer:</label>
<select name="writer" id="id_writer" required>
<option value="" selected>---------</option>
<option value="%d">Bob Woodward</option>
<option value="%d">Mike Royko</option>
</select></p>
<p><label for="id_age">Age:</label>
<input type="number" name="age" id="id_age" min="0" required></p>`, woodward.ID, royko.ID))

		form := newForm().Bind(vals("writer", strconv.FormatInt(woodward.ID, 10), "age", "65"))
		instance, err := form.Save(ctx)
		if err != nil {
			t.Fatal(err)
		}
		if _, err := instance.Writer.Fetch(ctx, db); err != nil {
			t.Fatal(err)
		}
		equal(t, fmt.Sprint(instance), "Bob Woodward is 65")

		assertHTMLEqual(t, newForm().WithInstance(instance).AsP(), fmt.Sprintf(`
<p><label for="id_writer">Writer:</label>
<select name="writer" id="id_writer" required>
<option value="">---------</option>
<option value="%d" selected>Bob Woodward</option>
<option value="%d">Mike Royko</option>
</select></p>
<p><label for="id_age">Age:</label>
<input type="number" name="age" value="65" id="id_age" min="0" required>
</p>`, woodward.ID, royko.ID))
	})
}

// createPublication creates the publication of Django's assignment of none
// tests.
func createPublication(t *testing.T, db *orm.DB) *Publication {
	t.Helper()
	publication := &Publication{Title: "Pravda", DatePublished: orm.NewDate(1991, 8, 22)}
	if err := orm.Query[Publication](db).Create(context.Background(), publication); err != nil {
		t.Fatal(err)
	}
	return publication
}

// Ported from Django: tests/model_forms/tests.py::ModelOneToOneFieldTests.test_assignment_of_none
func TestModelOneToOneFieldAssignmentOfNone(t *testing.T) {
	djangotest.EachDB(t, []any{&Publication{}, &Author{}}, func(t *testing.T, db *orm.DB) {
		ctx := context.Background()
		publication := createPublication(t, db)
		author := &Author{FullName: "John Doe"}
		author.Publication.SetPK(publication.ID)
		if err := orm.Query[Author](db).Create(ctx, author); err != nil {
			t.Fatal(err)
		}
		form := forms.NewModelForm[Author](db, forms.WithFields("publication", "full_name")).
			WithInstance(author).Bind(vals("publication", "", "full_name", "John Doe"))
		equal(t, form.IsValid(), true)
		equal(t, form.CleanedData()["publication"], nil)
		saved, err := form.Save(ctx)
		if err != nil {
			t.Fatal(err)
		}
		newAuthor, err := orm.Query[Author](db).Get(ctx, "pk", saved.ID)
		if err != nil {
			t.Fatal(err)
		}
		equal(t, newAuthor.Publication.Key(), nil)
	})
}

// Ported from Django: tests/model_forms/tests.py::ModelOneToOneFieldTests.test_assignment_of_none_null_false
func TestModelOneToOneFieldAssignmentOfNoneNullFalse(t *testing.T) {
	djangotest.EachDB(t, []any{&Publication{}, &Author1{}}, func(t *testing.T, db *orm.DB) {
		publication := createPublication(t, db)
		author := &Author1{FullName: "John Doe"}
		author.Publication.SetPK(publication.ID)
		if err := orm.Query[Author1](db).Create(context.Background(), author); err != nil {
			t.Fatal(err)
		}
		form := forms.NewModelForm[Author1](db, forms.WithFields("publication", "full_name")).
			WithInstance(author).Bind(vals("publication", "", "full_name", "John Doe"))
		equal(t, form.IsValid(), false)
	})
}
