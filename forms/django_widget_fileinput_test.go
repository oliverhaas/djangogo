package forms_test

import (
	"errors"
	"net/url"
	"strings"
	"testing"

	"github.com/oliverhaas/djangogo/files"
	"github.com/oliverhaas/djangogo/forms"
)

// fakeFieldFile is FakeFieldFile of Django's ClearableFileInput tests: a
// value with a URL and a string form, like a stored file.
type fakeFieldFile struct {
	url, name string
	err       error
}

// URL returns the URL of the file, or the error of the file.
func (f fakeFieldFile) URL() (string, error) { return f.url, f.err }

// String returns the name of the file.
func (f fakeFieldFile) String() string { return f.name }

// newFakeFieldFile returns Django's FakeFieldFile, whose URL and name are
// "something".
func newFakeFieldFile() fakeFieldFile { return fakeFieldFile{url: "something", name: "something"} }

// noURLFieldFile is a value with a string form and no URL method.
type noURLFieldFile struct{}

// String returns the name of the file.
func (noURLFieldFile) String() string { return "value" }

// Ported from Django: tests/forms_tests/widget_tests/test_fileinput.py::FileInputTest.test_render
func TestFileInputRender(t *testing.T) {
	// FileInput widgets never render the value attribute. The old value
	// isn't useful if a form is updated or an error occurred.
	w := forms.FileInput{}
	widgetCheckHTML(t, w, "email", "test@example.com", nil, `<input type="file" name="email">`)
	widgetCheckHTML(t, w, "email", "", nil, `<input type="file" name="email">`)
	widgetCheckHTML(t, w, "email", nil, nil, `<input type="file" name="email">`)
}

// Ported from Django: tests/forms_tests/widget_tests/test_fileinput.py::FileInputTest.test_value_omitted_from_data
func TestFileInputValueOmittedFromData(t *testing.T) {
	w := forms.FileInput{}
	equal(t, w.ValueOmittedFromFiles(url.Values{}, files.UploadedFiles{}, "field"), true)
	uploaded := files.UploadedFiles{"field": {files.NewSimpleUploadedFile("value", nil, "")}}
	equal(t, w.ValueOmittedFromFiles(url.Values{}, uploaded, "field"), false)
}

// Ported from Django: tests/forms_tests/widget_tests/test_fileinput.py::FileInputTest.test_use_required_attribute
func TestFileInputUseRequiredAttribute(t *testing.T) {
	// False when initial data exists. The file input is left blank by the
	// user to keep the existing, initial value.
	w := forms.FileInput{}
	equal(t, w.UseRequiredAttribute(nil), true)
	equal(t, w.UseRequiredAttribute("resume.txt"), false)
}

// Django renders the form with the template forms_tests/use_fieldset.html;
// the default div layout gives the same markup.
//
// Ported from Django: tests/forms_tests/widget_tests/test_fileinput.py::FileInputTest.test_fieldset
func TestFileInputFieldset(t *testing.T) {
	w := forms.FileInput{}
	form := forms.New(forms.F("field", forms.NewFileField(forms.UseWidget(w))))
	equal(t, w.UseFieldset(), false)
	assertHTMLEqual(t, form.AsDiv(), `<div><label for="id_field">Field:</label><input id="id_field" `+
		`name="field" required type="file"></div>`)
}

// Django raises ValueError when the widget is built; a Go widget is a plain
// value, so the form reports the error through Err when it renders the
// field.
//
// Ported from Django: tests/forms_tests/widget_tests/test_fileinput.py::FileInputTest.test_multiple_error
func TestFileInputMultipleError(t *testing.T) {
	w := forms.FileInput{Attrs: forms.Attrs{"multiple": true}}
	form := forms.New(forms.F("field", forms.NewFileField(forms.UseWidget(w))))
	_ = form.AsDiv()
	if err := form.Err(); err == nil || !strings.Contains(err.Error(), "FileInput doesn't support uploading multiple files.") {
		t.Errorf("Err() = %v", err)
	}
}

// Ported from Django: tests/forms_tests/widget_tests/test_fileinput.py::FileInputTest.test_value_from_datadict_multiple
func TestFileInputValueFromDatadictMultiple(t *testing.T) {
	file1 := files.NewSimpleUploadedFile("something1.txt", []byte("content 1"), "")
	file2 := files.NewSimpleUploadedFile("something2.txt", []byte("content 2"), "")
	data := url.Values{"name": {"Test name"}}
	uploaded := files.UploadedFiles{"myfile": {file1, file2}}
	// Uploading multiple files is allowed.
	w := forms.FileInput{Attrs: forms.Attrs{"multiple": true}, AllowMultipleSelected: true}
	equal(t, w.ValueFromFiles(data, uploaded, "myfile"), []*files.UploadedFile{file1, file2})
	// Uploading multiple files is not allowed.
	equal(t, forms.FileInput{}.ValueFromFiles(data, uploaded, "myfile"), any(file2))
}

// Ported from Django: tests/forms_tests/widget_tests/test_fileinput.py::FileInputTest.test_multiple_default
func TestFileInputMultipleDefault(t *testing.T) {
	tests := []struct {
		attrs forms.Attrs
		want  any
	}{
		{nil, true},
		{forms.Attrs{"class": "myclass"}, true},
		{forms.Attrs{"multiple": false}, false},
	}
	for _, tt := range tests {
		w := forms.FileInput{Attrs: tt.attrs, AllowMultipleSelected: true}
		equal(t, w.Attributes()["multiple"], tt.want)
	}
}

// Ported from Django: tests/forms_tests/widget_tests/test_clearablefileinput.py::ClearableFileInputTest.test_clear_input_renders
func TestClearableFileInputClearInputRenders(t *testing.T) {
	// A ClearableFileInput with IsRequired false and rendered with an
	// initial value that is a file renders a clear checkbox.
	widgetCheckHTML(t, forms.ClearableFileInput{}, "myfile", newFakeFieldFile(), nil, `
		Currently: <a href="something">something</a>
		<input type="checkbox" name="myfile-clear" id="myfile-clear_id">
		<label for="myfile-clear_id">Clear</label><br>
		Change: <input type="file" name="myfile">`)
}

// Ported from Django: tests/forms_tests/widget_tests/test_clearablefileinput.py::ClearableFileInputTest.test_html_escaped
func TestClearableFileInputHTMLEscaped(t *testing.T) {
	// A ClearableFileInput escapes the name, the file name and the URL
	// (#15182).
	strange := fakeFieldFile{
		url:  "something?chapter=1&sect=2&copy=3&lang=en",
		name: `something<div onclick="alert('oops')">.jpg`,
	}
	widgetCheckHTML(t, forms.ClearableFileInput{}, "my<div>file", strange, nil, `
		Currently:
		<a href="something?chapter=1&amp;sect=2&amp;copy=3&amp;lang=en">
		something&lt;div onclick=&quot;alert(&#x27;oops&#x27;)&quot;&gt;.jpg</a>
		<input type="checkbox" name="my&lt;div&gt;file-clear"
			id="my&lt;div&gt;file-clear_id">
		<label for="my&lt;div&gt;file-clear_id">Clear</label><br>
		Change: <input type="file" name="my&lt;div&gt;file">`)
}

// Ported from Django: tests/forms_tests/widget_tests/test_clearablefileinput.py::ClearableFileInputTest.test_clear_input_renders_only_if_not_required
func TestClearableFileInputClearInputRendersOnlyIfNotRequired(t *testing.T) {
	// A ClearableFileInput with IsRequired does not render a clear checkbox.
	widgetCheckHTML(t, forms.ClearableFileInput{IsRequired: true}, "myfile", newFakeFieldFile(), nil, `
		Currently: <a href="something">something</a> <br>
		Change: <input type="file" name="myfile">`)
}

// Ported from Django: tests/forms_tests/widget_tests/test_clearablefileinput.py::ClearableFileInputTest.test_clear_input_renders_only_if_initial
func TestClearableFileInputClearInputRendersOnlyIfInitial(t *testing.T) {
	// A ClearableFileInput without an initial value does not render a clear
	// checkbox.
	widgetCheckHTML(t, forms.ClearableFileInput{}, "myfile", nil, nil, `<input type="file" name="myfile">`)
}

// Ported from Django: tests/forms_tests/widget_tests/test_clearablefileinput.py::ClearableFileInputTest.test_render_disabled
func TestClearableFileInputRenderDisabled(t *testing.T) {
	widgetCheckHTML(t, forms.ClearableFileInput{}, "myfile", newFakeFieldFile(), forms.Attrs{"disabled": true},
		`Currently: <a href="something">something</a>`+
			`<input type="checkbox" name="myfile-clear" id="myfile-clear_id" disabled>`+
			`<label for="myfile-clear_id">Clear</label><br>`+
			`Change: <input type="file" name="myfile" disabled>`)
}

// Ported from Django: tests/forms_tests/widget_tests/test_clearablefileinput.py::ClearableFileInputTest.test_render_checked
func TestClearableFileInputRenderChecked(t *testing.T) {
	widgetCheckHTML(t, forms.ClearableFileInput{Checked: true}, "myfile", newFakeFieldFile(), nil,
		`Currently: <a href="something">something</a>`+
			`<input type="checkbox" name="myfile-clear" id="myfile-clear_id" checked>`+
			`<label for="myfile-clear_id">Clear</label><br>Change: `+
			`<input type="file" name="myfile" checked>`)
}

// Django checks that rendering logs no missing template variable; a Go
// widget renders without a template, so the port checks the markup of the
// clear checkbox instead.
//
// Ported from Django: tests/forms_tests/widget_tests/test_clearablefileinput.py::ClearableFileInputTest.test_render_no_disabled
func TestClearableFileInputRenderNoDisabled(t *testing.T) {
	form := forms.New(forms.F("clearable_file", forms.NewFileField(
		forms.UseWidget(forms.ClearableFileInput{}), forms.Initial(newFakeFieldFile()), forms.Required(false))))
	html := form.AsDiv()
	if err := form.Err(); err != nil {
		t.Fatal(err)
	}
	if strings.Contains(html, "disabled") {
		t.Errorf("AsDiv() = %s", html)
	}
}

// Ported from Django: tests/forms_tests/widget_tests/test_clearablefileinput.py::ClearableFileInputTest.test_render_as_subwidget
func TestClearableFileInputRenderAsSubwidget(t *testing.T) {
	// A ClearableFileInput as a subwidget of MultiWidget.
	w := forms.MultiWidget{Widgets: []forms.Widget{forms.ClearableFileInput{}}}
	widgetCheckHTML(t, w, "myfile", []any{newFakeFieldFile()}, nil, `
		Currently: <a href="something">something</a>
		<input type="checkbox" name="myfile_0-clear" id="myfile_0-clear_id">
		<label for="myfile_0-clear_id">Clear</label><br>
		Change: <input type="file" name="myfile_0">`)
}

// Django's widget records the checked box while it reads the data; a Go
// widget is a value, so WithFieldState returns the widget with Checked set.
//
// Ported from Django: tests/forms_tests/widget_tests/test_clearablefileinput.py::ClearableFileInputTest.test_clear_input_checked_returns_false
func TestClearableFileInputClearInputCheckedReturnsFalse(t *testing.T) {
	// ValueFromFiles returns false if the clear checkbox is checked, if not
	// required.
	data := url.Values{"myfile-clear": {"True"}}
	w := forms.ClearableFileInput{}.WithFieldState(false, data, "myfile").(forms.ClearableFileInput)
	equal(t, w.ValueFromFiles(data, files.UploadedFiles{}, "myfile"), any(false))
	equal(t, w.Checked, true)
}

// Ported from Django: tests/forms_tests/widget_tests/test_clearablefileinput.py::ClearableFileInputTest.test_clear_input_checked_returns_false_only_if_not_required
func TestClearableFileInputClearInputCheckedReturnsFalseOnlyIfNotRequired(t *testing.T) {
	// ValueFromFiles never returns false if the field is required.
	data := url.Values{"myfile-clear": {"True"}}
	field := files.NewSimpleUploadedFile("something.txt", []byte("content"), "")
	w := forms.ClearableFileInput{}.WithFieldState(true, data, "myfile").(forms.ClearableFileInput)
	equal(t, w.ValueFromFiles(data, files.UploadedFiles{"myfile": {field}}, "myfile"), any(field))
	equal(t, w.Checked, true)
}

// Django's render raises the error of the url property; the form reports it
// through Err.
//
// Ported from Django: tests/forms_tests/widget_tests/test_clearablefileinput.py::ClearableFileInputTest.test_html_does_not_mask_exceptions
func TestClearableFileInputHTMLDoesNotMaskExceptions(t *testing.T) {
	failing := fakeFieldFile{name: "value", err: errors.New("Canary")}
	form := forms.New(forms.F("myfile", forms.NewFileField(forms.Initial(failing))))
	_ = form.AsDiv()
	if err := form.Err(); err == nil || !strings.Contains(err.Error(), "Canary") {
		t.Errorf("Err() = %v", err)
	}
}

// Ported from Django: tests/forms_tests/widget_tests/test_clearablefileinput.py::ClearableFileInputTest.test_url_as_property
func TestClearableFileInputURLAsProperty(t *testing.T) {
	html := forms.ClearableFileInput{}.Render("myfile", fakeFieldFile{url: "https://www.python.org/", name: "value"}, nil)
	if !strings.Contains(html, `<a href="https://www.python.org/">value</a>`) {
		t.Errorf("Render() = %s", html)
	}
}

// Ported from Django: tests/forms_tests/widget_tests/test_clearablefileinput.py::ClearableFileInputTest.test_return_false_if_url_does_not_exists
func TestClearableFileInputReturnFalseIfURLDoesNotExists(t *testing.T) {
	assertHTMLEqual(t, forms.ClearableFileInput{}.Render("myfile", noURLFieldFile{}, nil), `<input name="myfile" type="file">`)
}

// Ported from Django: tests/forms_tests/widget_tests/test_clearablefileinput.py::ClearableFileInputTest.test_use_required_attribute
func TestClearableFileInputUseRequiredAttribute(t *testing.T) {
	// False when initial data exists. The file input is left blank by the
	// user to keep the existing, initial value.
	w := forms.ClearableFileInput{}
	equal(t, w.UseRequiredAttribute(nil), true)
	equal(t, w.UseRequiredAttribute("resume.txt"), false)
}

// Ported from Django: tests/forms_tests/widget_tests/test_clearablefileinput.py::ClearableFileInputTest.test_value_omitted_from_data
func TestClearableFileInputValueOmittedFromData(t *testing.T) {
	w := forms.ClearableFileInput{}
	x := files.NewSimpleUploadedFile("x", nil, "")
	equal(t, w.ValueOmittedFromFiles(url.Values{}, files.UploadedFiles{}, "field"), true)
	equal(t, w.ValueOmittedFromFiles(url.Values{}, files.UploadedFiles{"field": {x}}, "field"), false)
	equal(t, w.ValueOmittedFromFiles(url.Values{"field-clear": {"y"}}, files.UploadedFiles{}, "field"), false)
}

// Django renders the form with the template forms_tests/use_fieldset.html;
// the default div layout gives the same markup.
//
// Ported from Django: tests/forms_tests/widget_tests/test_clearablefileinput.py::ClearableFileInputTest.test_fieldset
func TestClearableFileInputFieldset(t *testing.T) {
	w := forms.ClearableFileInput{}
	form := forms.New(
		forms.F("field", forms.NewFileField(forms.UseWidget(w))),
		forms.F("with_file", forms.NewFileField(forms.UseWidget(w), forms.Initial(newFakeFieldFile()))),
		forms.F("clearable_file", forms.NewFileField(
			forms.UseWidget(w), forms.Initial(newFakeFieldFile()), forms.Required(false))),
	)
	equal(t, w.UseFieldset(), false)
	assertHTMLEqual(t, form.AsDiv(),
		`<div><label for="id_field">Field:</label>`+
			`<input id="id_field" name="field" type="file" required></div>`+
			`<div><label for="id_with_file">With file:</label>Currently: `+
			`<a href="something">something</a><br>Change:<input type="file" `+
			`name="with_file" id="id_with_file"></div>`+
			`<div><label for="id_clearable_file">Clearable file:</label>`+
			`Currently: <a href="something">something</a><input `+
			`type="checkbox" name="clearable_file-clear" id="clearable_file-clear_id">`+
			`<label for="clearable_file-clear_id">Clear</label><br>Change:`+
			`<input type="file" name="clearable_file" id="id_clearable_file"></div>`)
}

// Django raises ValueError when the widget is built; the form reports the
// error through Err when it renders the field.
//
// Ported from Django: tests/forms_tests/widget_tests/test_clearablefileinput.py::ClearableFileInputTest.test_multiple_error
func TestClearableFileInputMultipleError(t *testing.T) {
	w := forms.ClearableFileInput{FileInput: forms.FileInput{Attrs: forms.Attrs{"multiple": true}}}
	form := forms.New(forms.F("field", forms.NewFileField(forms.UseWidget(w))))
	_ = form.AsDiv()
	if err := form.Err(); err == nil || !strings.Contains(err.Error(), "ClearableFileInput doesn't support uploading multiple files.") {
		t.Errorf("Err() = %v", err)
	}
}
