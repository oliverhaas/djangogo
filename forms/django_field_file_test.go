package forms_test

import (
	"strings"
	"testing"

	"github.com/oliverhaas/djangogo/files"
	"github.com/oliverhaas/djangogo/forms"
)

// rejectsInitial asserts that the field rejects data with initial value
// initial with exactly the messages.
func rejectsInitial(t *testing.T, f *forms.FileField, data, initial any, want ...string) {
	t.Helper()
	_, err := f.CleanInitial(data, initial)
	if err == nil {
		t.Errorf("CleanInitial(%#v, %#v) passed, want %q", data, initial, want)
		return
	}
	equal(t, forms.ValidationErrors(err).Messages(), want)
}

// cleansInitial asserts that the field cleans data with initial value
// initial to want.
func cleansInitial(t *testing.T, f *forms.FileField, data, initial, want any) {
	t.Helper()
	got, err := f.CleanInitial(data, initial)
	if err != nil {
		t.Errorf("CleanInitial(%#v, %#v) failed: %v", data, initial, err)
		return
	}
	equal(t, got, want)
}

// upload returns an uploaded file with the name and the content.
func upload(name, content string) *files.UploadedFile {
	return files.NewSimpleUploadedFile(name, []byte(content), "")
}

// Ported from Django: tests/forms_tests/field_tests/test_filefield.py::FileFieldTest.test_filefield_1
func TestFilefield1(t *testing.T) {
	f := forms.NewFileField()
	rejects(t, f, "", "This field is required.")
	rejectsInitial(t, f, "", "", "This field is required.")
	cleansInitial(t, f, "", "files/test1.pdf", "files/test1.pdf")
	rejects(t, f, nil, "This field is required.")
	rejectsInitial(t, f, nil, "", "This field is required.")
	cleansInitial(t, f, nil, "files/test2.pdf", "files/test2.pdf")
	noFileMsg := "No file was submitted. Check the encoding type on the form."
	file := upload("", "")
	rejects(t, f, file, noFileMsg)
	rejectsInitial(t, f, file, "", noFileMsg)
	cleansInitial(t, f, nil, "files/test3.pdf", "files/test3.pdf")
	rejects(t, f, "some content that is not a file", noFileMsg)
	rejects(t, f, files.NewSimpleUploadedFile("name", nil, ""), "The submitted file is empty.")
	rejects(t, f, upload("name", ""), "The submitted file is empty.")
	file = upload("name", "Some File Content")
	cleans(t, f, file, file)
	file = upload("我隻氣墊船裝滿晒鱔.txt", "मेरी मँडराने वाली नाव सर्पमीनों से भरी ह")
	cleans(t, f, file, file)
	file = upload("name", "Some File Content")
	cleansInitial(t, f, file, "files/test4.pdf", file)
}

// Ported from Django: tests/forms_tests/field_tests/test_filefield.py::FileFieldTest.test_filefield_2
func TestFilefield2(t *testing.T) {
	f := forms.NewFileField(forms.MaxLength(5))
	rejects(t, f, upload("test_maxlength.txt", "hello world"),
		"Ensure this filename has at most 5 characters (it has 18).")
	cleansInitial(t, f, "", "files/test1.pdf", "files/test1.pdf")
	cleansInitial(t, f, nil, "files/test2.pdf", "files/test2.pdf")
	file := upload("name", "Some File Content")
	cleans(t, f, file, file)
}

// No Django test exists: the singular form of the max_length message.
func TestFileFieldMaxLengthSingular(t *testing.T) {
	f := forms.NewFileField(forms.MaxLength(1))
	rejects(t, f, upload("ab", "x"), "Ensure this filename has at most 1 character (it has 2).")
}

// Ported from Django: tests/forms_tests/field_tests/test_filefield.py::FileFieldTest.test_filefield_3
func TestFilefield3(t *testing.T) {
	f := forms.NewFileField(forms.AllowEmptyFile())
	file := upload("name", "")
	cleans(t, f, file, file)
}

// Ported from Django: tests/forms_tests/field_tests/test_filefield.py::FileFieldTest.test_filefield_changed
func TestFilefieldChanged(t *testing.T) {
	// The value of data will more than likely come from the uploaded files.
	// The value of initial data will likely be a filename stored in the
	// database. Since its value is of no use to a FileField it is ignored.
	f := forms.NewFileField()
	resume := map[string]any{"filename": "resume.txt", "content": "My resume"}
	// No file was uploaded and no initial data.
	equal(t, f.HasChanged("", nil), false)
	// A file was uploaded and no initial data.
	equal(t, f.HasChanged("", resume), true)
	// A file was not uploaded, but there is initial data.
	equal(t, f.HasChanged("resume.txt", nil), false)
	// A file was uploaded and there is initial data (file identity is not
	// dealt with here).
	equal(t, f.HasChanged("resume.txt", resume), true)
}

// Ported from Django: tests/forms_tests/field_tests/test_filefield.py::FileFieldTest.test_disabled_has_changed
func TestFileFieldDisabledHasChanged(t *testing.T) {
	f := forms.NewFileField(forms.Disabled())
	equal(t, f.HasChanged("x", "y"), false)
}

// tests/forms_tests/field_tests/test_filefield.py::FileFieldTest.test_file_picklable
// has no Go counterpart: Go has no pickle.

// multipleFileField is MultipleFileField of Django's FileField tests: a
// FileField that cleans each of several uploaded files.
type multipleFileField struct {
	*forms.FileField
}

// newMultipleFileField returns a multipleFileField with a FileInput that
// takes several files.
func newMultipleFileField(opts ...forms.FieldOption) *multipleFileField {
	widget := forms.UseWidget(forms.FileInput{AllowMultipleSelected: true})
	return &multipleFileField{forms.NewFileField(append([]forms.FieldOption{widget}, opts...)...)}
}

// CleanInitial cleans each file of a list, or a single value.
func (f *multipleFileField) CleanInitial(data, initial any) (any, error) {
	list, ok := data.([]*files.UploadedFile)
	if !ok {
		return f.FileField.CleanInitial(data, initial)
	}
	out := make([]*files.UploadedFile, len(list))
	for i, d := range list {
		v, err := f.FileField.CleanInitial(d, initial)
		if err != nil {
			return nil, err
		}
		out[i], _ = v.(*files.UploadedFile)
	}
	return out, nil
}

// Clean cleans data without an initial value.
func (f *multipleFileField) Clean(data any) (any, error) { return f.CleanInitial(data, nil) }

// Ported from Django: tests/forms_tests/field_tests/test_filefield.py::MultipleFileFieldTest.test_file_multiple
func TestFileMultiple(t *testing.T) {
	f := newMultipleFileField()
	list := []*files.UploadedFile{upload("name1", "Content 1"), upload("name2", "Content 2")}
	cleans(t, f, list, list)
}

// Ported from Django: tests/forms_tests/field_tests/test_filefield.py::MultipleFileFieldTest.test_file_multiple_empty
func TestFileMultipleEmpty(t *testing.T) {
	f := newMultipleFileField()
	list := []*files.UploadedFile{upload("empty", ""), upload("nonempty", "Some Content")}
	rejects(t, f, list, "The submitted file is empty.")
	rejects(t, f, []*files.UploadedFile{list[1], list[0]}, "The submitted file is empty.")
}

// Ported from Django: tests/forms_tests/field_tests/test_filefield.py::MultipleFileFieldTest.test_file_multiple_validation
func TestFileMultipleValidation(t *testing.T) {
	f := newMultipleFileField(forms.Validators(forms.ValidateImageFileExtension))
	goodFiles := []*files.UploadedFile{
		upload("image1.jpg", "fake JPEG"),
		upload("image2.png", "faux image"),
		upload("image3.bmp", "fraudulent bitmap"),
	}
	cleans(t, f, goodFiles, goodFiles)

	evilFiles := []*files.UploadedFile{
		upload("image1.sh", "#!/bin/bash -c 'echo pwned!'\n"),
		upload("image2.png", "faux image"),
		upload("image3.jpg", "fake JPEG"),
	}
	msg := "File extension “sh” is not allowed. Allowed extensions are: "
	for i := range evilFiles {
		// Rotate by i.
		rotated := append(append([]*files.UploadedFile{}, evilFiles[i:]...), evilFiles[:i]...)
		got := cleanErr(f, rotated)
		if len(got) != 1 || !strings.HasPrefix(got[0], msg) {
			t.Errorf("rotation %d: errors = %q", i, got)
		}
	}
}

// No Django test exists: a form with a multiple file field cleans every
// uploaded file of the name.
func TestFileMultipleForm(t *testing.T) {
	list := []*files.UploadedFile{upload("name1", "Content 1"), upload("name2", "Content 2")}
	form := forms.New(forms.F("docs", newMultipleFileField())).
		BindFiles(nil, files.UploadedFiles{"docs": list})
	if !form.IsValid() {
		t.Fatalf("errors = %v", form.Errors())
	}
	equal(t, form.CleanedData()["docs"], list)
}

// fileForm is FileForm of Django's form tests: a required file field.
func fileForm(opts ...forms.FieldOption) *forms.Form {
	form := forms.New(forms.F("file1", forms.NewFileField(opts...)))
	form.AutoID = ""
	return form
}

// Django also binds a string as a file, which the field rejects as
// invalid; files.UploadedFiles holds only uploaded files.
//
// Ported from Django: tests/forms_tests/tests/test_forms.py::FormsTestCase.test_forms_with_file_fields
func TestFormsWithFileFields(t *testing.T) {
	// FileFields are a special case because they take their data from the
	// uploaded files, not from the posted data.
	f := fileForm()
	assertHTMLEqual(t, f.AsTable(), `<tr><th>File1:</th><td>`+
		`<input type="file" name="file1" required></td></tr>`)

	f = fileForm().BindFiles(nil, nil)
	assertHTMLEqual(t, f.AsTable(), `<tr><th>File1:</th><td>`+
		`<ul class="errorlist"><li>This field is required.</li></ul>`+
		`<input type="file" name="file1" aria-invalid="true" required></td></tr>`)

	f = fileForm().BindFiles(nil, files.UploadedFiles{"file1": {upload("name", "")}})
	assertHTMLEqual(t, f.AsTable(), `<tr><th>File1:</th><td>`+
		`<ul class="errorlist"><li>The submitted file is empty.</li></ul>`+
		`<input type="file" name="file1" aria-invalid="true" required></td></tr>`)

	f = fileForm().BindFiles(nil, files.UploadedFiles{"file1": {upload("name", "some content")}})
	assertHTMLEqual(t, f.AsTable(), `<tr><th>File1:</th><td>`+
		`<input type="file" name="file1" required></td></tr>`)
	equal(t, f.IsValid(), true)

	file1 := upload("我隻氣墊船裝滿晒鱔.txt", "मेरी मँडराने वाली नाव सर्पमीनों से भरी ह")
	f = fileForm().BindFiles(nil, files.UploadedFiles{"file1": {file1}})
	assertHTMLEqual(t, f.AsTable(), `<tr><th>File1:</th><td>`+
		`<input type="file" name="file1" required></td></tr>`)

	// A required file field with initial data does not contain the
	// required HTML attribute. The file input is left blank by the user to
	// keep the existing, initial value.
	f = fileForm()
	f.Initial = map[string]any{"file1": "resume.txt"}
	assertHTMLEqual(t, f.AsTable(), `<tr><th>File1:</th><td><input type="file" name="file1"></td></tr>`)
}

// Ported from Django: tests/forms_tests/tests/test_forms.py::FormsTestCase.test_filefield_initial_callable
func TestFilefieldInitialCallable(t *testing.T) {
	f := fileForm(forms.Initial(func() any { return "resume.txt" })).Bind(nil)
	equal(t, f.Errors().Len(), 0)
	equal(t, f.CleanedData()["file1"], any("resume.txt"))
}

// Ported from Django: tests/forms_tests/tests/test_forms.py::FormsTestCase.test_filefield_with_fileinput_required
func TestFilefieldWithFileinputRequired(t *testing.T) {
	f := fileForm(forms.UseWidget(forms.FileInput{}))
	assertHTMLEqual(t, f.AsTable(), `<tr><th>File1:</th><td>`+
		`<input type="file" name="file1" required></td></tr>`)
	// A required file field with initial data does not contain the required
	// HTML attribute. The file input is left blank by the user to keep the
	// existing, initial value.
	f = fileForm(forms.UseWidget(forms.FileInput{}))
	f.Initial = map[string]any{"file1": "resume.txt"}
	assertHTMLEqual(t, f.AsTable(), `<tr><th>File1:</th><td><input type="file" name="file1"></td></tr>`)
}

// Ported from Django: tests/forms_tests/tests/test_forms.py::FormsTestCase.test_multipart_encoded_form
func TestMultipartEncodedForm(t *testing.T) {
	withoutFile := forms.New(forms.F("username", forms.NewCharField()))
	withFile := forms.New(forms.F("username", forms.NewCharField()), forms.F("file", forms.NewFileField()))
	withImage := forms.New(forms.F("image", forms.NewImageField()))
	equal(t, withoutFile.IsMultipart(), false)
	equal(t, withFile.IsMultipart(), true)
	equal(t, withImage.IsMultipart(), true)
}

// No Django test exists: the clear checkbox of a field that is not required
// cleans to false, and a file with the checkbox is a contradiction.
func TestFileFieldClearCheckbox(t *testing.T) {
	newForm := func() *forms.Form {
		return forms.New(forms.F("doc", forms.NewFileField(forms.Required(false), forms.Initial(newFakeFieldFile()))))
	}
	f := newForm().BindFiles(vals("doc-clear", "on"), nil)
	if !f.IsValid() {
		t.Fatalf("errors = %v", f.Errors())
	}
	equal(t, f.CleanedData()["doc"], any(false))
	equal(t, f.HasChanged(), true)

	f = newForm().BindFiles(vals("doc-clear", "on"), files.UploadedFiles{"doc": {upload("a.txt", "x")}})
	equal(t, errorsOf(f, "doc"), []string{"Please either submit a file or check the clear checkbox, not both."})

	f = newForm().BindFiles(nil, nil)
	if !f.IsValid() {
		t.Fatalf("errors = %v", f.Errors())
	}
	equal(t, f.CleanedData()["doc"], any(newFakeFieldFile()))
	equal(t, f.HasChanged(), false)
}
