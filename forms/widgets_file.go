package forms

import (
	"errors"
	"net/url"
	"strings"

	"github.com/oliverhaas/djangogo/files"
)

// FileWidget is a widget whose value comes from the uploaded files of the
// form, such as FileInput. A form reads its value with ValueFromFiles when
// NeedsMultipartForm reports true.
type FileWidget interface {
	Widget
	// ValueFromFiles is ValueFromData with the uploaded files of the form
	// (Django's value_from_datadict with files).
	ValueFromFiles(data url.Values, uploaded files.UploadedFiles, name string) any
	// ValueOmittedFromFiles is ValueOmittedFromData with the uploaded files
	// of the form (Django's value_omitted_from_data with files).
	ValueOmittedFromFiles(data url.Values, uploaded files.UploadedFiles, name string) bool
	// NeedsMultipartForm reports whether the form must be sent as
	// multipart/form-data (Django's needs_multipart_form).
	NeedsMultipartForm() bool
}

// FieldStateWidget is a widget that depends on the state of its bound field,
// as Django's widgets read is_required and ClearableFileInput sets checked
// while it reads the data. A bound field calls WithFieldState before it reads
// the value of the widget or renders it.
type FieldStateWidget interface {
	Widget
	// WithFieldState returns the widget for a field that is required or
	// not, whose form submitted data under name; data is nil for an unbound
	// form.
	WithFieldState(required bool, data url.Values, name string) Widget
}

// renderChecker is a widget that cannot render some values or attributes,
// where Django raises an error. A bound field reports the error through
// Form.Err.
type renderChecker interface {
	renderError(value any) error
}

// fileInputContradiction is the type of FileInputContradiction.
type fileInputContradiction struct{}

// FileInputContradiction is the value of a ClearableFileInput that got a
// file and the clear checkbox together (Django's FILE_INPUT_CONTRADICTION).
// FileField rejects it with the code "contradiction".
var FileInputContradiction any = fileInputContradiction{}

// isFileWidget reports whether w takes its value from the uploaded files.
func isFileWidget(w Widget) (FileWidget, bool) {
	fw, ok := w.(FileWidget)
	return fw, ok && fw.NeedsMultipartForm()
}

// widgetValue returns the value of w from the data and the uploaded files.
func widgetValue(w Widget, data url.Values, uploaded files.UploadedFiles, name string) any {
	if fw, ok := isFileWidget(w); ok {
		return fw.ValueFromFiles(data, uploaded, name)
	}
	return w.ValueFromData(data, name)
}

// widgetOmitted reports whether the data and the uploaded files hold no value
// for w.
func widgetOmitted(w Widget, data url.Values, uploaded files.UploadedFiles, name string) bool {
	if fw, ok := isFileWidget(w); ok {
		return fw.ValueOmittedFromFiles(data, uploaded, name)
	}
	return w.ValueOmittedFromData(data, name)
}

// FileInput is <input type="file">. It never renders a value: the browser
// cannot fill in a file, and the old one is of no use after an error.
type FileInput struct {
	widgetDefaults
	// Attrs are the widget's HTML attributes.
	Attrs Attrs
	// AllowMultipleSelected accepts several files under the name, and the
	// value is then a []*files.UploadedFile (Django's
	// allow_multiple_selected). The attribute multiple is rendered unless
	// Attrs sets it. Without it the attribute multiple is an error.
	AllowMultipleSelected bool
}

// Render implements Widget.
func (w FileInput) Render(name string, _ any, attrs Attrs) string {
	return renderInput("file", name, nil, w.attrs(), attrs)
}

// attrs returns the attributes of the widget with multiple set when it
// accepts several files and Attrs does not set it.
func (w FileInput) attrs() Attrs {
	if !w.AllowMultipleSelected {
		return w.Attrs
	}
	if _, ok := w.Attrs["multiple"]; ok {
		return w.Attrs
	}
	return mergeAttrs(w.Attrs, Attrs{"multiple": true})
}

// Attributes implements Widget.
func (w FileInput) Attributes() Attrs { return w.attrs() }

// ValueFromData returns nil: the value comes from the uploaded files.
func (FileInput) ValueFromData(url.Values, string) any { return nil }

// ValueOmittedFromData reports true: the value comes from the uploaded files.
func (FileInput) ValueOmittedFromData(url.Values, string) bool { return true }

// ValueFromFiles implements FileWidget: the last file of name, or nil, and
// with AllowMultipleSelected every file of name.
func (w FileInput) ValueFromFiles(_ url.Values, uploaded files.UploadedFiles, name string) any {
	if w.AllowMultipleSelected {
		return uploaded[name]
	}
	if f := uploaded.Get(name); f != nil {
		return f
	}
	return nil
}

// ValueOmittedFromFiles implements FileWidget: no file has the name.
func (FileInput) ValueOmittedFromFiles(_ url.Values, uploaded files.UploadedFiles, name string) bool {
	_, ok := uploaded[name]
	return !ok
}

// NeedsMultipartForm implements FileWidget.
func (FileInput) NeedsMultipartForm() bool { return true }

// UseRequiredAttribute allows the required attribute only without an initial
// value: a user keeps the initial file by leaving the input empty.
func (FileInput) UseRequiredAttribute(initial any) bool { return !pyTruth(initial) }

// renderError implements renderChecker.
func (w FileInput) renderError(any) error { return w.multipleError("FileInput") }

// multipleError returns Django's error for the attribute multiple without
// AllowMultipleSelected; kind is the name of the widget type.
func (w FileInput) multipleError(kind string) error {
	if !w.AllowMultipleSelected && pyTruth(w.Attrs["multiple"]) {
		return errors.New(kind + " doesn't support uploading multiple files.")
	}
	return nil
}

// ClearableFileInput is a FileInput that also shows the initial file, with a
// link to its URL, and a checkbox that clears it when the field is not
// required. The checkbox is named after the input with the suffix "-clear".
// A checked box gives the value false, and a file with a checked box gives
// FileInputContradiction.
type ClearableFileInput struct {
	FileInput
	// IsRequired leaves out the clear checkbox (Django's is_required). A
	// bound field sets it from the field.
	IsRequired bool
	// Checked renders the clear checkbox checked. A bound field sets it when
	// the form submitted the checkbox.
	Checked bool
}

// clearCheckboxName returns the name of the clear checkbox of the input of
// name.
func clearCheckboxName(name string) string { return name + "-clear" }

// initialURL returns the URL of value when the widget shows it as the
// initial file: a value that is not empty and has a URL method (Django's
// is_initial). An error of the URL method is returned.
func initialURL(value any) (string, bool, error) {
	if !fileTruth(value) {
		return "", false, nil
	}
	u, ok := value.(interface{ URL() (string, error) })
	if !ok {
		return "", false, nil
	}
	s, err := u.URL()
	if err != nil {
		return "", false, err
	}
	return s, s != "", nil
}

// ClearableFileContext holds what a ClearableFileInput shows, the context of
// Django's clearable_file_input.html, for a widget that renders it in its
// own markup, such as the admin's AdminFileWidget.
type ClearableFileContext struct {
	// IsInitial reports that the value is a file with a URL, which the
	// widget shows as a link (Django's is_initial).
	IsInitial bool
	// URL is the URL of the initial file and Value its text, the name of
	// the file.
	URL, Value string
	// Required leaves out the clear checkbox.
	Required bool
	// CheckboxName and CheckboxID are the name and the id of the clear
	// checkbox.
	CheckboxName, CheckboxID string
	// Disabled and Checked are the states of the clear checkbox, from the
	// attributes of the widget.
	Disabled, Checked bool
	// Input is the HTML of the file input.
	Input string
}

// Checkbox returns the HTML of the clear checkbox and its label "Clear".
func (c ClearableFileContext) Checkbox() string {
	var b strings.Builder
	b.WriteString(`<input type="checkbox" name="` + escape(c.CheckboxName) + `" id="` + escape(c.CheckboxID) + `"`)
	if c.Disabled {
		b.WriteString(" disabled")
	}
	if c.Checked {
		b.WriteString(" checked")
	}
	b.WriteString(">\n" + `<label for="` + escape(c.CheckboxID) + `">Clear</label>`)
	return b.String()
}

// Context returns what the widget shows for value under name, with attrs
// over the attributes of the widget (Django's get_context). The file input
// gets the attribute checked of the clear checkbox, as in Django.
func (w ClearableFileInput) Context(name string, value any, attrs Attrs) ClearableFileContext {
	final := mergeAttrs(w.attrs(), attrs)
	if _, ok := final["disabled"]; !ok {
		final["disabled"] = false
	}
	final["checked"] = w.Checked
	checkboxName := clearCheckboxName(name)
	c := ClearableFileContext{
		Required:     w.IsRequired,
		CheckboxName: checkboxName,
		CheckboxID:   checkboxName + "_id",
		Disabled:     pyTruth(final["disabled"]),
		Checked:      w.Checked,
		Input:        renderInput("file", name, nil, final),
	}
	if href, ok, _ := initialURL(value); ok {
		c.IsInitial, c.URL, c.Value = true, href, pyString(value)
	}
	return c
}

// Render implements Widget. An initial value is shown as a link to its URL,
// followed by the clear checkbox unless IsRequired is set.
func (w ClearableFileInput) Render(name string, value any, attrs Attrs) string {
	c := w.Context(name, value, attrs)
	if !c.IsInitial {
		return c.Input
	}
	var b strings.Builder
	b.WriteString(`Currently: <a href="` + escape(c.URL) + `">` + escape(c.Value) + `</a>`)
	if !c.Required {
		b.WriteString("\n" + c.Checkbox())
	}
	b.WriteString("<br>\nChange:" + c.Input)
	return b.String()
}

// ValueFromFiles implements FileWidget. A checked clear box of a field that
// is not required gives false, or FileInputContradiction with a file.
func (w ClearableFileInput) ValueFromFiles(data url.Values, uploaded files.UploadedFiles, name string) any {
	upload := w.FileInput.ValueFromFiles(data, uploaded, name)
	if !w.IsRequired && (CheckboxInput{}).ValueFromData(data, clearCheckboxName(name)) == true {
		if pyTruth(upload) {
			return FileInputContradiction
		}
		return false
	}
	return upload
}

// ValueOmittedFromFiles implements FileWidget: neither a file nor the clear
// checkbox was submitted.
func (w ClearableFileInput) ValueOmittedFromFiles(data url.Values, uploaded files.UploadedFiles, name string) bool {
	_, cleared := data[clearCheckboxName(name)]
	return w.FileInput.ValueOmittedFromFiles(data, uploaded, name) && !cleared
}

// WithFieldState implements FieldStateWidget: IsRequired from the field and,
// for a bound form, Checked from the data.
func (w ClearableFileInput) WithFieldState(required bool, data url.Values, name string) Widget {
	w.IsRequired = required
	if data != nil {
		_, w.Checked = data[clearCheckboxName(name)]
	}
	return w
}

// renderError implements renderChecker: the attribute multiple without
// AllowMultipleSelected, and an error of the URL method of the value.
func (w ClearableFileInput) renderError(value any) error {
	if err := w.multipleError("ClearableFileInput"); err != nil {
		return err
	}
	_, _, err := initialURL(value)
	return err
}
