package flatpages_test

import (
	"net/url"
	"testing"

	"github.com/oliverhaas/djangogo/contrib/flatpages"
	"github.com/oliverhaas/djangogo/contrib/sites"
	"github.com/oliverhaas/djangogo/djangotest"
	"github.com/oliverhaas/djangogo/forms"
	"github.com/oliverhaas/djangogo/orm"
)

// formTests runs fn on each database with the example.com site, the site of
// SITE_ID 1, as FlatpageAdminFormTests.setUpTestData creates it.
func formTests(t *testing.T, fn func(t *testing.T, db *orm.DB)) {
	t.Helper()
	djangotest.EachDB(t, []any{sites.App{}, flatpages.App{}}, func(t *testing.T, db *orm.DB) {
		if err := sites.CreateDefaultSite(t.Context(), db, sites.DefaultSiteOptions{}); err != nil {
			t.Fatal(err)
		}
		fn(t, db)
	})
}

// formData returns the form data of FlatpageAdminFormTests.setUp with the
// URL u.
func formData(u string) url.Values {
	return url.Values{"url": {u}, "title": {"A test page"}, "content": {"This is a test"}, "sites": {"1"}}
}

// newForm returns a FlatpageForm of data, bound for t.
func newForm(t *testing.T, db *orm.DB, page *flatpages.FlatPage, trailingSlash bool, data url.Values) *forms.ModelForm[flatpages.FlatPage] {
	t.Helper()
	f := flatpages.NewForm(db, page, trailingSlash).Bind(data)
	f.SetContext(t.Context())
	return f
}

// Ported from Django: tests/flatpages_tests/test_forms.py::FlatpageAdminFormTests.test_flatpage_admin_form_url_validation
func TestFlatpageAdminFormURLValidation(t *testing.T) {
	formTests(t, func(t *testing.T, db *orm.DB) {
		for _, u := range []string{"/new_flatpage/", "/some.special~chars/", "/some.very_special~chars-here/"} {
			if f := newForm(t, db, nil, false, formData(u)); !f.IsValid() {
				t.Errorf("%q: the form is not valid: %v", u, f.Errors())
			}
		}
		for _, u := range []string{"/a space/", "/a % char/", "/a ! char/", "/a & char/", "/a ? char/"} {
			if newForm(t, db, nil, false, formData(u)).IsValid() {
				t.Errorf("%q: the form is valid", u)
			}
		}
	})
}

// Ported from Django: tests/flatpages_tests/test_forms.py::FlatpageAdminFormTests.test_flatpage_requires_leading_slash
func TestFlatpageRequiresLeadingSlash(t *testing.T) {
	formTests(t, func(t *testing.T, db *orm.DB) {
		form := newForm(t, db, nil, false, formData("no_leading_slash/"))
		djangotest.AssertEqual(t, form.IsValid(), false)
		djangotest.AssertFormError(t, form, "url", []string{"URL is missing a leading slash."})
	})
}

// Ported from Django: tests/flatpages_tests/test_forms.py::FlatpageAdminFormTests.test_flatpage_requires_trailing_slash_with_append_slash
func TestFlatpageRequiresTrailingSlashWithAppendSlash(t *testing.T) {
	formTests(t, func(t *testing.T, db *orm.DB) {
		form := newForm(t, db, nil, true, formData("/no_trailing_slash"))
		djangotest.AssertEqual(t, form.Field("url").HelpText(),
			"Example: “/about/contact/”. Make sure to have leading and trailing slashes.")
		djangotest.AssertEqual(t, form.IsValid(), false)
		djangotest.AssertFormError(t, form, "url", []string{"URL is missing a trailing slash."})
	})
}

// Ported from Django: tests/flatpages_tests/test_forms.py::FlatpageAdminFormTests.test_flatpage_doesnt_requires_trailing_slash_without_append_slash
func TestFlatpageDoesntRequiresTrailingSlashWithoutAppendSlash(t *testing.T) {
	formTests(t, func(t *testing.T, db *orm.DB) {
		form := newForm(t, db, nil, false, formData("/no_trailing_slash"))
		djangotest.AssertEqual(t, form.IsValid(), true)
		djangotest.AssertEqual(t, form.Field("url").HelpText(),
			"Example: “/about/contact”. Make sure to have a leading slash.")
	})
}

// Ported from Django: tests/flatpages_tests/test_forms.py::FlatpageAdminFormTests.test_flatpage_admin_form_url_uniqueness_validation
func TestFlatpageAdminFormURLUniquenessValidation(t *testing.T) {
	formTests(t, func(t *testing.T, db *orm.DB) {
		data := formData("/myflatpage1/")
		if _, err := newForm(t, db, nil, false, data).Save(t.Context()); err != nil {
			t.Fatal(err)
		}
		f := newForm(t, db, nil, false, data)
		djangotest.AssertEqual(t, f.IsValid(), false)
		djangotest.AssertEqual(t, f.Errors().Len(), 1)
		djangotest.AssertFormError(t, f, "", []string{"Flatpage with url /myflatpage1/ already exists for site example.com"})
	})
}

// Ported from Django: tests/flatpages_tests/test_forms.py::FlatpageAdminFormTests.test_flatpage_admin_form_edit
func TestFlatpageAdminFormEdit(t *testing.T) {
	formTests(t, func(t *testing.T, db *orm.DB) {
		ctx := t.Context()
		existing := flatpages.FlatPage{URL: "/myflatpage1/", Title: "Some page", Content: "The content"}
		if err := orm.Query[flatpages.FlatPage](db).Create(ctx, &existing); err != nil {
			t.Fatal(err)
		}
		if err := orm.Many[sites.Site](db, &existing, "sites").AddPKs(ctx, int64(1)); err != nil {
			t.Fatal(err)
		}
		f := newForm(t, db, &existing, false, formData("/myflatpage1/"))
		if !f.IsValid() {
			t.Fatalf("the form is not valid: %v", f.Errors())
		}
		updated, err := f.Save(ctx)
		if err != nil {
			t.Fatal(err)
		}
		djangotest.AssertEqual(t, updated.Title, "A test page")
	})
}

// Ported from Django: tests/flatpages_tests/test_forms.py::FlatpageAdminFormTests.test_flatpage_nosites
func TestFlatpageNosites(t *testing.T) {
	formTests(t, func(t *testing.T, db *orm.DB) {
		data := formData("/myflatpage1/")
		// The value "" of the test selects no site: no values in url.Values.
		// A list of one empty string is an invalid primary key.
		data["sites"] = nil
		f := newForm(t, db, nil, false, data)
		djangotest.AssertEqual(t, f.IsValid(), false)
		djangotest.AssertEqual(t, f.Errors().Len(), 1)
		djangotest.AssertFormError(t, f, "sites", []string{"This field is required."})
	})
}
