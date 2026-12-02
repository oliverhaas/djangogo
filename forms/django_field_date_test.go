package forms_test

import (
	"net/url"
	"strings"
	"testing"
	"time"

	"github.com/oliverhaas/djangogo/forms"
)

// Cleaned dates are time.Time at midnight UTC in Go, where Django returns a
// datetime.date.

// Ported from Django: tests/forms_tests/field_tests/test_datefield.py::DateFieldTest.test_datefield_1
func TestDatefield1(t *testing.T) {
	f := forms.NewDateField()
	want := date(2006, 10, 25)
	cleans(t, f, date(2006, 10, 25), want)
	cleans(t, f, time.Date(2006, 10, 25, 14, 30, 0, 0, time.UTC), want)
	cleans(t, f, time.Date(2006, 10, 25, 14, 30, 59, 0, time.UTC), want)
	cleans(t, f, time.Date(2006, 10, 25, 14, 30, 59, 200000, time.UTC), want)
	cleans(t, f, "2006-10-25", want)
	cleans(t, f, "10/25/2006", want)
	cleans(t, f, "10/25/06", want)
	cleans(t, f, "Oct 25 2006", want)
	cleans(t, f, "October 25 2006", want)
	cleans(t, f, "October 25, 2006", want)
	cleans(t, f, "25 October 2006", want)
	cleans(t, f, "25 October, 2006", want)
	rejects(t, f, "2006-4-31", "Enter a valid date.")
	rejects(t, f, "200a-10-25", "Enter a valid date.")
	rejects(t, f, "25/10/06", "Enter a valid date.")
	rejects(t, f, "0-0-0", "Enter a valid date.")
	rejects(t, f, nil, "This field is required.")
}

// Ported from Django: tests/forms_tests/field_tests/test_datefield.py::DateFieldTest.test_datefield_2
func TestDatefield2(t *testing.T) {
	f := forms.NewDateField(forms.Required(false))
	cleans(t, f, nil, nil)
	cleans(t, f, "", nil)
}

// Ported from Django: tests/forms_tests/field_tests/test_datefield.py::DateFieldTest.test_datefield_3
func TestDatefield3(t *testing.T) {
	f := forms.NewDateField(forms.InputFormats("%Y %m %d"))
	want := date(2006, 10, 25)
	cleans(t, f, date(2006, 10, 25), want)
	cleans(t, f, time.Date(2006, 10, 25, 14, 30, 0, 0, time.UTC), want)
	cleans(t, f, "2006 10 25", want)
	rejects(t, f, "2006-10-25", "Enter a valid date.")
	rejects(t, f, "10/25/2006", "Enter a valid date.")
	rejects(t, f, "10/25/06", "Enter a valid date.")
}

// Ported from Django: tests/forms_tests/field_tests/test_datefield.py::DateFieldTest.test_datefield_4
func TestDatefield4(t *testing.T) {
	// Test whitespace stripping behavior (#5714)
	f := forms.NewDateField()
	want := date(2006, 10, 25)
	cleans(t, f, " 10/25/2006 ", want)
	cleans(t, f, " 10/25/06 ", want)
	cleans(t, f, " Oct 25   2006 ", want)
	cleans(t, f, " October  25 2006 ", want)
	cleans(t, f, " October 25, 2006 ", want)
	cleans(t, f, " 25 October 2006 ", want)
	rejects(t, f, "   ", "Enter a valid date.")
}

// Ported from Django: tests/forms_tests/field_tests/test_datefield.py::DateFieldTest.test_datefield_5
func TestDatefield5(t *testing.T) {
	// Test null bytes (#18982)
	f := forms.NewDateField()
	rejects(t, f, "a\x00b", "Enter a valid date.")
}

// Ported from Django: tests/forms_tests/field_tests/test_datefield.py::DateFieldTest.test_datefield_changed
func TestDatefieldChanged(t *testing.T) {
	f := forms.NewDateField(forms.InputFormats("%d/%m/%Y"))
	d := date(2007, 9, 17)
	equal(t, f.HasChanged(d, "17/09/2007"), false)
}

// getDate is the form GetDate of Django's test_datefield.py: mydate is a
// DateField with a SelectDateWidget. opts add field options.
func getDate(data url.Values, initial map[string]any, opts ...forms.FieldOption) *forms.Form {
	form := forms.New(forms.F("mydate", forms.NewDateField(append([]forms.FieldOption{forms.UseWidget(forms.SelectDateWidget{})}, opts...)...)))
	form.Initial = initial
	if data != nil {
		return form.Bind(data)
	}
	return form
}

// Ported from Django: tests/forms_tests/field_tests/test_datefield.py::DateFieldTest.test_form_field
func TestDateFieldFormField(t *testing.T) {
	a := getDate(vals("mydate_month", "4", "mydate_day", "1", "mydate_year", "2008"), nil)
	equal(t, a.IsValid(), true)
	equal(t, a.CleanedData()["mydate"], date(2008, 4, 1))

	// As with any widget that implements get_value_from_datadict(), we must
	// accept the input from the "as_hidden" rendering as well.
	assertHTMLEqual(t, a.Field("mydate").AsHidden(nil), `<input type="hidden" name="mydate" value="2008-04-01" id="id_mydate">`)

	b := getDate(vals("mydate", "2008-4-1"), nil)
	equal(t, b.IsValid(), true)
	equal(t, b.CleanedData()["mydate"], date(2008, 4, 1))

	// Invalid dates shouldn't be allowed
	c := getDate(vals("mydate_month", "2", "mydate_day", "31", "mydate_year", "2010"), nil)
	equal(t, c.IsValid(), false)
	equal(t, errorsOf(c, "mydate"), []string{"Enter a valid date."})

	// label tag is correctly associated with month dropdown
	d := getDate(vals("mydate_month", "1", "mydate_day", "1", "mydate_year", "2010"), nil)
	equal(t, strings.Contains(d.AsP(), `<label for="id_mydate_month">`), true)

	// Inputs raising an OverflowError.
	e := getDate(vals("mydate_month", "9223372036854775808", "mydate_day", "31", "mydate_year", "2010"), nil)
	equal(t, e.IsValid(), false)
	equal(t, errorsOf(e, "mydate"), []string{"Enter a valid date."})
}

// Ported from Django: tests/forms_tests/field_tests/test_datefield.py::DateFieldTest.test_l10n_date_changed
//
// Go: djangogo has no locales; the test runs with the default formats.
func TestDateFieldL10nDateChanged(t *testing.T) {
	// DateField.has_changed() with SelectDateWidget works with a localized
	// date format (#17165).
	// With Field.show_hidden_initial=False
	b := getDate(vals("mydate_year", "2008", "mydate_month", "4", "mydate_day", "1"), map[string]any{"mydate": date(2008, 4, 1)})
	equal(t, b.HasChanged(), false)

	b = getDate(vals("mydate_year", "2008", "mydate_month", "4", "mydate_day", "2"), map[string]any{"mydate": date(2008, 4, 1)})
	equal(t, b.HasChanged(), true)

	// With Field.show_hidden_initial=True
	getDateShowHiddenInitial := func(data url.Values, initial map[string]any) *forms.Form {
		return getDate(data, initial, forms.ShowHiddenInitial(true))
	}
	b = getDateShowHiddenInitial(
		vals("mydate_year", "2008", "mydate_month", "4", "mydate_day", "1", "initial-mydate", "2008-04-01"),
		map[string]any{"mydate": date(2008, 4, 1)})
	equal(t, b.HasChanged(), false)

	b = getDateShowHiddenInitial(
		vals("mydate_year", "2008", "mydate_month", "4", "mydate_day", "22", "initial-mydate", "2008-04-01"),
		map[string]any{"mydate": date(2008, 4, 1)})
	equal(t, b.HasChanged(), true)

	b = getDateShowHiddenInitial(
		vals("mydate_year", "2008", "mydate_month", "4", "mydate_day", "22", "initial-mydate", "2008-04-01"),
		map[string]any{"mydate": date(2008, 4, 22)})
	equal(t, b.HasChanged(), true)

	b = getDateShowHiddenInitial(
		vals("mydate_year", "2008", "mydate_month", "4", "mydate_day", "22", "initial-mydate", "2008-04-22"),
		map[string]any{"mydate": date(2008, 4, 1)})
	equal(t, b.HasChanged(), false)
}

// No Go counterpart: tests/forms_tests/field_tests/test_datefield.py::DateFieldTest.test_l10n_invalid_date_in
// checks the Dutch error message; djangogo has no translations.

// Ported from Django: tests/forms_tests/field_tests/test_datefield.py::DateFieldTest.test_form_label_association
//
// Go: DateFormat "j F Y", the DATE_FORMAT of the nl locale, stands in for
// translation.override("nl").
func TestDateFieldFormLabelAssociation(t *testing.T) {
	// label tag is correctly associated with first rendered dropdown
	a := forms.New(forms.F("mydate", forms.NewDateField(forms.UseWidget(forms.SelectDateWidget{DateFormat: "j F Y"}))))
	a = a.Bind(vals("mydate_month", "1", "mydate_day", "1", "mydate_year", "2010"))
	equal(t, strings.Contains(a.AsP(), `<label for="id_mydate_day">`), true)
}
