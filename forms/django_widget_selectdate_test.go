package forms_test

import (
	"net/url"
	"strconv"
	"strings"
	"testing"
	"time"

	"github.com/oliverhaas/djangogo/djangotest"
	"github.com/oliverhaas/djangogo/forms"
)

// sdwWidget is SelectDateWidgetTest.widget.
var sdwWidget = forms.SelectDateWidget{Years: []int{2007, 2008, 2009, 2010, 2011, 2012, 2013, 2014, 2015, 2016}}

// sdwMonthNames are the English month names, Django's MONTHS.
var sdwMonthNames = []string{
	"January", "February", "March", "April", "May", "June", "July", "August", "September", "October",
	"November", "December",
}

// sdwSelect returns the HTML of one select of a SelectDateWidget: named name,
// with the id id_<name>, the attributes attrs after the name, and the options
// choices of value and label. The option of the value selected is selected.
func sdwSelect(name, selected, attrs string, choices [][2]string) string {
	var b strings.Builder
	b.WriteString(`<select name="` + name + `"` + attrs + ` id="id_` + name + `">`)
	for _, c := range choices {
		sel := ""
		if c[0] == selected {
			sel = " selected"
		}
		b.WriteString(`<option value="` + c[0] + `"` + sel + `>` + c[1] + `</option>`)
	}
	b.WriteString("</select>")
	return b.String()
}

// sdwChoices returns the choices of the labels, valued 1, 2 and so on, after
// an empty choice labeled empty unless empty is nil.
func sdwChoices(empty *string, labels ...string) [][2]string {
	var out [][2]string
	if empty != nil {
		out = append(out, [2]string{"", *empty})
	}
	for i, l := range labels {
		out = append(out, [2]string{strconv.Itoa(i + 1), l})
	}
	return out
}

// sdwNumbers returns the choices of the numbers from to to, after an empty
// choice labeled empty unless empty is nil.
func sdwNumbers(empty *string, from, to int) [][2]string {
	var out [][2]string
	if empty != nil {
		out = append(out, [2]string{"", *empty})
	}
	for i := from; i <= to; i++ {
		s := strconv.Itoa(i)
		out = append(out, [2]string{s, s})
	}
	return out
}

// sdwDashes is the default empty label.
var sdwDashes = new("---")

// sdwHTML returns the HTML of sdwWidget for the month, the day and the year
// selected, each "" for the empty option.
func sdwHTML(name, month, day, year string) string {
	return sdwSelect(name+"_month", month, "", sdwChoices(sdwDashes, sdwMonthNames...)) +
		sdwSelect(name+"_day", day, "", sdwNumbers(sdwDashes, 1, 31)) +
		sdwSelect(name+"_year", year, "", sdwNumbers(sdwDashes, 2007, 2016))
}

// Ported from Django: tests/forms_tests/widget_tests/test_selectdatewidget.py::SelectDateWidgetTest.test_render_empty
func TestSelectDateWidgetRenderEmpty(t *testing.T) {
	widgetCheckHTML(t, sdwWidget, "mydate", "", nil, sdwHTML("mydate", "", "", ""))
}

// Ported from Django: tests/forms_tests/widget_tests/test_selectdatewidget.py::SelectDateWidgetTest.test_render_none
func TestSelectDateWidgetRenderNone(t *testing.T) {
	// Rendering the None or '' values should yield the same output.
	assertHTMLEqual(t, sdwWidget.Render("mydate", nil, nil), sdwWidget.Render("mydate", "", nil))
}

// Ported from Django: tests/forms_tests/widget_tests/test_selectdatewidget.py::SelectDateWidgetTest.test_render_string
func TestSelectDateWidgetRenderString(t *testing.T) {
	widgetCheckHTML(t, sdwWidget, "mydate", "2010-04-15", nil, sdwHTML("mydate", "4", "15", "2010"))
}

// Ported from Django: tests/forms_tests/widget_tests/test_selectdatewidget.py::SelectDateWidgetTest.test_render_datetime
func TestSelectDateWidgetRenderDatetime(t *testing.T) {
	assertHTMLEqual(t, sdwWidget.Render("mydate", time.Date(2010, 4, 15, 0, 0, 0, 0, time.UTC), nil),
		sdwWidget.Render("mydate", "2010-04-15", nil))
}

// Ported from Django: tests/forms_tests/widget_tests/test_selectdatewidget.py::SelectDateWidgetTest.test_render_invalid_date
func TestSelectDateWidgetRenderInvalidDate(t *testing.T) {
	// Invalid dates should still render the failed date.
	widgetCheckHTML(t, sdwWidget, "mydate", "2010-02-31", nil, sdwHTML("mydate", "2", "31", "2010"))
}

// Ported from Django: tests/forms_tests/widget_tests/test_selectdatewidget.py::SelectDateWidgetTest.test_custom_months
//
// Go: the test lists the months of Django's MONTHS_AP.
func TestSelectDateWidgetCustomMonths(t *testing.T) {
	monthsAP := sdwChoices(nil, "Jan.", "Feb.", "March", "April", "May", "June", "July", "Aug.", "Sept.", "Oct.",
		"Nov.", "Dec.")
	months := make([]forms.Choice, len(monthsAP))
	for i, c := range monthsAP {
		months[i] = forms.Choice{Value: c[0], Label: c[1]}
	}
	widget := forms.SelectDateWidget{Months: months, Years: []int{2013}}
	widgetCheckHTML(t, widget, "mydate", "", nil,
		sdwSelect("mydate_month", "", "", append(sdwChoices(sdwDashes), monthsAP...))+
			sdwSelect("mydate_day", "", "", sdwNumbers(sdwDashes, 1, 31))+
			sdwSelect("mydate_year", "", "", sdwNumbers(sdwDashes, 2013, 2013)))
}

// Ported from Django: tests/forms_tests/widget_tests/test_selectdatewidget.py::SelectDateWidgetTest.test_selectdate_required
//
// Go: the bound field sets IsRequired of the widget when it renders, so the
// test checks the empty options that only an optional field renders.
func TestSelectDateWidgetSelectdateRequired(t *testing.T) {
	getNotRequiredDate := forms.New(forms.F("mydate", forms.NewDateField(forms.UseWidget(forms.SelectDateWidget{}), forms.Required(false))))
	getRequiredDate := forms.New(forms.F("mydate", forms.NewDateField(forms.UseWidget(forms.SelectDateWidget{}), forms.Required(true))))
	djangotest.AssertEqual(t, strings.Count(getNotRequiredDate.Field("mydate").String(), `<option value=""`), 3)
	djangotest.AssertEqual(t, strings.Count(getRequiredDate.Field("mydate").String(), `<option value=""`), 0)
}

// Ported from Django: tests/forms_tests/widget_tests/test_selectdatewidget.py::SelectDateWidgetTest.test_selectdate_empty_label
//
// No Go counterpart: the check that an empty_label tuple has three
// elements; EmptyLabels is an array of three.
func TestSelectDateWidgetSelectdateEmptyLabel(t *testing.T) {
	w := forms.SelectDateWidget{Years: []int{2014}, EmptyLabel: "empty_label"}

	// Rendering the default state with empty_label set as string.
	djangotest.AssertEqual(t, strings.Count(w.Render("mydate", "", nil), `<option value="" selected>empty_label</option>`), 3)

	w = forms.SelectDateWidget{Years: []int{2014}, EmptyLabels: [3]string{"empty_year", "empty_month", "empty_day"}}

	// Rendering the default state with empty_label tuple.
	assertHTMLEqual(t, w.Render("mydate", "", nil),
		sdwSelect("mydate_month", "", "", sdwChoices(new("empty_month"), sdwMonthNames...))+
			sdwSelect("mydate_day", "", "", sdwNumbers(new("empty_day"), 1, 31))+
			sdwSelect("mydate_year", "", "", sdwNumbers(new("empty_year"), 2014, 2014)))
}

// Ported from Django: tests/forms_tests/widget_tests/test_selectdatewidget.py::SelectDateWidgetTest.test_l10n
//
// Go: djangogo has no locales. DateFormat "j F Y", InputFormat "%d-%m-%Y"
// and the Dutch month names, the formats of the nl locale, stand in for
// translation.override("nl").
func TestSelectDateWidgetL10n(t *testing.T) {
	dutch := []string{
		"januari", "februari", "maart", "april", "mei", "juni", "juli", "augustus", "september", "oktober",
		"november", "december",
	}
	months := make([]forms.Choice, len(dutch))
	for i, l := range dutch {
		months[i] = forms.Choice{Value: strconv.Itoa(i + 1), Label: l}
	}
	nl := func(years ...int) forms.SelectDateWidget {
		return forms.SelectDateWidget{Years: years, Months: months, DateFormat: "j F Y", InputFormat: "%d-%m-%Y"}
	}
	w := nl(2007, 2008, 2009, 2010, 2011, 2012, 2013, 2014, 2015, 2016)
	djangotest.AssertEqual(t, w.ValueFromData(url.Values{"date_year": {"2010"}, "date_month": {"8"}, "date_day": {"13"}}, "date"),
		any("13-08-2010"))

	assertHTMLEqual(t, w.Render("date", "13-08-2010", nil),
		sdwSelect("date_day", "13", "", sdwNumbers(sdwDashes, 1, 31))+
			sdwSelect("date_month", "8", "", sdwChoices(sdwDashes, dutch...))+
			sdwSelect("date_year", "2010", "", sdwNumbers(sdwDashes, 2007, 2016)))

	// Even with an invalid date, the widget should reflect the entered
	// value.
	djangotest.AssertEqual(t, strings.Count(w.Render("mydate", "2010-02-30", nil), "selected"), 3)

	// Years before 1900 should work.
	w = nl(1899)
	djangotest.AssertEqual(t, w.ValueFromData(url.Values{"date_year": {"1899"}, "date_month": {"8"}, "date_day": {"13"}}, "date"),
		any("13-08-1899"))
	// And years before 1000 (demonstrating the need for
	// sanitize_strftime_format).
	w = nl(1)
	djangotest.AssertEqual(t, w.ValueFromData(url.Values{"date_year": {"0001"}, "date_month": {"8"}, "date_day": {"13"}}, "date"),
		any("13-08-0001"))
}

// Ported from Django: tests/forms_tests/widget_tests/test_selectdatewidget.py::SelectDateWidgetTest.test_custom_input_format
//
// Go: InputFormat stands in for the setting DATE_INPUT_FORMATS.
func TestSelectDateWidgetCustomInputFormat(t *testing.T) {
	w := forms.SelectDateWidget{Years: []int{1, 1899, 2009, 2010}, InputFormat: "%d.%m.%Y"}
	for _, tc := range []struct {
		values   [3]string
		expected string
	}{
		{[3]string{"0001", "8", "13"}, "13.08.0001"},
		{[3]string{"1899", "7", "11"}, "11.07.1899"},
		{[3]string{"2009", "3", "7"}, "07.03.2009"},
	} {
		t.Run(tc.expected, func(t *testing.T) {
			data := url.Values{"field_year": {tc.values[0]}, "field_month": {tc.values[1]}, "field_day": {tc.values[2]}}
			djangotest.AssertEqual(t, w.ValueFromData(data, "field"), any(tc.expected))
			year, month, day := w.FormatValue(tc.expected)
			want := [3]int{}
			for i, v := range tc.values {
				want[i], _ = strconv.Atoi(v)
			}
			djangotest.AssertEqual(t, [3]int{year, month, day}, want)
		})
	}
}

// Ported from Django: tests/forms_tests/widget_tests/test_selectdatewidget.py::SelectDateWidgetTest.test_format_value
//
// Go: FormatValue returns 0 for a part that Django gives as "" or None.
func TestSelectDateWidgetFormatValue(t *testing.T) {
	validFormats := []string{
		"2000-1-1", "2000-10-15", "2000-01-01", "2000-01-0", "2000-0-01", "2000-0-0", "0-01-01", "0-01-0",
		"0-0-01", "0-0-0",
	}
	for _, value := range validFormats {
		t.Run(value, func(t *testing.T) {
			var want [3]int
			for i, x := range strings.Split(value, "-") {
				want[i], _ = strconv.Atoi(x)
			}
			year, month, day := sdwWidget.FormatValue(value)
			djangotest.AssertEqual(t, [3]int{year, month, day}, want)
		})
	}

	invalidFormats := []string{"2000-01-001", "2000-001-01", "2-01-01", "20-01-01", "200-01-01", "20000-01-01"}
	for _, value := range invalidFormats {
		t.Run(value, func(t *testing.T) {
			year, month, day := sdwWidget.FormatValue(value)
			djangotest.AssertEqual(t, [3]int{year, month, day}, [3]int{})
		})
	}
}

// Ported from Django: tests/forms_tests/widget_tests/test_selectdatewidget.py::SelectDateWidgetTest.test_value_from_datadict
//
// Go: a part outside the range of a 32-bit integer stands in for one that
// raises OverflowError.
func TestSelectDateWidgetValueFromDatadict(t *testing.T) {
	str := func(s string) *string { return &s }
	tests := []struct {
		values   [3]*string
		expected any
	}{
		{[3]*string{str("2000"), str("12"), str("1")}, "2000-12-01"},
		{[3]*string{str(""), str("12"), str("1")}, "0-12-1"},
		{[3]*string{str("2000"), str(""), str("1")}, "2000-0-1"},
		{[3]*string{str("2000"), str("12"), str("")}, "2000-12-0"},
		{[3]*string{str(""), str(""), str("")}, nil},
		{[3]*string{nil, str("12"), str("1")}, nil},
		{[3]*string{str("2000"), nil, str("1")}, nil},
		{[3]*string{str("2000"), str("12"), nil}, nil},
		{[3]*string{str("9223372036854775808"), str("12"), str("1")}, "0-0-0"},
	}
	for _, tc := range tests {
		data := url.Values{}
		for i, part := range []string{"year", "month", "day"} {
			if tc.values[i] != nil {
				data.Set("field_"+part, *tc.values[i])
			}
		}
		t.Run(data.Encode(), func(t *testing.T) {
			djangotest.AssertEqual(t, sdwWidget.ValueFromData(data, "field"), tc.expected)
		})
	}
}

// Ported from Django: tests/forms_tests/widget_tests/test_selectdatewidget.py::SelectDateWidgetTest.test_value_omitted_from_data
func TestSelectDateWidgetValueOmittedFromData(t *testing.T) {
	djangotest.AssertEqual(t, sdwWidget.ValueOmittedFromData(url.Values{}, "field"), true)
	djangotest.AssertEqual(t, sdwWidget.ValueOmittedFromData(url.Values{"field_month": {"12"}}, "field"), false)
	djangotest.AssertEqual(t, sdwWidget.ValueOmittedFromData(url.Values{"field_year": {"2000"}}, "field"), false)
	djangotest.AssertEqual(t, sdwWidget.ValueOmittedFromData(url.Values{"field_day": {"1"}}, "field"), false)
	data := url.Values{"field_day": {"1"}, "field_month": {"12"}, "field_year": {"2000"}}
	djangotest.AssertEqual(t, sdwWidget.ValueOmittedFromData(data, "field"), false)
}

// Ported from Django: tests/forms_tests/widget_tests/test_selectdatewidget.py::SelectDateWidgetTest.test_years_rendered_without_separator
//
// Go: djangogo has no USE_THOUSAND_SEPARATOR; the years render as numbers.
func TestSelectDateWidgetYearsRenderedWithoutSeparator(t *testing.T) {
	widget := forms.SelectDateWidget{Years: []int{2007}}
	widgetCheckHTML(t, widget, "mydate", "", nil,
		sdwSelect("mydate_month", "", "", sdwChoices(sdwDashes, sdwMonthNames...))+
			sdwSelect("mydate_day", "", "", sdwNumbers(sdwDashes, 1, 31))+
			sdwSelect("mydate_year", "", "", sdwNumbers(sdwDashes, 2007, 2007)))
}

// Ported from Django: tests/forms_tests/widget_tests/test_selectdatewidget.py::SelectDateWidgetTest.test_fieldset
//
// Go: a legend has no for attribute, which HTML does not allow on it.
func TestSelectDateWidgetFieldset(t *testing.T) {
	djangotest.AssertEqual(t, sdwWidget.UseFieldset(), true)
	form := forms.New(forms.F("field", forms.NewDateField(forms.UseWidget(sdwWidget))))
	assertHTMLEqual(t, form.String(),
		`<div><fieldset><legend>Field:</legend>`+
			sdwSelect("field_month", "-", " required", sdwChoices(nil, sdwMonthNames...))+
			sdwSelect("field_day", "-", " required", sdwNumbers(nil, 1, 31))+
			sdwSelect("field_year", "-", " required", sdwNumbers(nil, 2007, 2016))+
			`</fieldset></div>`)
}
