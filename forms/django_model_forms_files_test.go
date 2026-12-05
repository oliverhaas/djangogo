package forms_test

import (
	"context"
	"fmt"
	"os"
	"strings"
	"testing"

	"github.com/oliverhaas/djangogo/djangotest"
	"github.com/oliverhaas/djangogo/files"
	"github.com/oliverhaas/djangogo/forms"
	"github.com/oliverhaas/djangogo/orm"
)

// fiStorage is Django's model_forms.models.temp_storage. eachFI points it
// at a new temporary directory for each database, as the setUp of Django's
// FileAndImageFieldTests recreates the directory.
var fiStorage = &files.FileSystemStorage{}

// fiStorages stores the file field name of a model in fiStorage.
func fiStorages(name string) map[string]files.Storage {
	return map[string]files.Storage{name: fiStorage}
}

// customUploadPath is Django's ImageFile.custom_upload_path: the file goes
// into the directory of the path field, "tests" when it is empty.
func customUploadPath(path string, filename string) string {
	if path == "" {
		path = "tests"
	}
	return path + "/" + filename
}

// Document is Django's model_forms.Document.
type Document struct {
	ID     int64
	Myfile orm.FieldFile `orm:"upload_to=unused;blank"`
}

// Meta stores the files of Myfile in fiStorage.
func (*Document) Meta() orm.Meta { return orm.Meta{Storage: fiStorages("Myfile")} }

// TextFile is Django's model_forms.TextFile.
type TextFile struct {
	ID          int64
	Description string        `orm:"max_length=20"`
	File        orm.FieldFile `orm:"upload_to=tests;max_length=15"`
}

// Meta stores the files of File in fiStorage.
func (*TextFile) Meta() orm.Meta { return orm.Meta{Storage: fiStorages("File")} }

// Photo is Django's model_forms.Photo, which counts its saves.
type Photo struct {
	ID        int64
	Title     string        `orm:"max_length=30"`
	Image     orm.FieldFile `orm:"upload_to=tests"`
	saveCount int
}

// Meta stores the files of Image in fiStorage.
func (*Photo) Meta() orm.Meta { return orm.Meta{Storage: fiStorages("Image")} }

// AfterSave counts the saves of the photo, the save override of Django's
// Photo.
func (p *Photo) AfterSave(context.Context, any) error {
	p.saveCount++
	return nil
}

// ImageFile is Django's model_forms.ImageFile. The image field comes after
// its dimension fields on purpose (Django's #10404).
type ImageFile struct {
	ID          int64
	Description string        `orm:"max_length=20"`
	Width       int           `orm:"editable=false"`
	Height      int           `orm:"editable=false"`
	Image       orm.FieldFile `orm:"type=image;width_field=Width;height_field=Height"`
	Path        string        `orm:"max_length=16;blank;default="`
}

// Meta stores the files of Image in fiStorage under custom_upload_path.
func (*ImageFile) Meta() orm.Meta {
	return orm.Meta{
		Storage: fiStorages("Image"),
		UploadTo: map[string]orm.UploadToFunc{"Image": func(instance any, filename string) (string, error) {
			return customUploadPath(instance.(*ImageFile).Path, filename), nil
		}},
	}
}

// OptionalImageFile is Django's model_forms.OptionalImageFile.
type OptionalImageFile struct {
	ID          int64
	Description string         `orm:"max_length=20"`
	Image       *orm.FieldFile `orm:"type=image;width_field=Width;height_field=Height;blank;null"`
	Width       *int           `orm:"editable=false;null"`
	Height      *int           `orm:"editable=false;null"`
	Path        string         `orm:"max_length=16;blank;default="`
}

// Meta stores the files of Image in fiStorage under custom_upload_path.
func (*OptionalImageFile) Meta() orm.Meta {
	return orm.Meta{
		Storage: fiStorages("Image"),
		UploadTo: map[string]orm.UploadToFunc{"Image": func(instance any, filename string) (string, error) {
			return customUploadPath(instance.(*OptionalImageFile).Path, filename), nil
		}},
	}
}

// NoExtensionImageFile is Django's model_forms.NoExtensionImageFile.
type NoExtensionImageFile struct {
	ID          int64
	Description string        `orm:"max_length=20"`
	Image       orm.FieldFile `orm:"type=image"`
}

// Meta stores the files of Image in fiStorage under a name without an
// extension.
func (*NoExtensionImageFile) Meta() orm.Meta {
	return orm.Meta{
		Storage: fiStorages("Image"),
		UploadTo: map[string]orm.UploadToFunc{"Image": func(any, string) (string, error) {
			return "tests/no_extension", nil
		}},
	}
}

// eachFI runs fn on every database with the models of the file field
// tests and fiStorage in a new temporary directory.
func eachFI(t *testing.T, fn func(t *testing.T, db *orm.DB)) {
	t.Helper()
	models := []any{&Document{}, &TextFile{}, &Photo{}, &ImageFile{}, &OptionalImageFile{}, &NoExtensionImageFile{}}
	djangotest.EachDB(t, models, func(t *testing.T, db *orm.DB) {
		fiStorage.Location = t.TempDir()
		fn(t, db)
	})
}

// allFieldsForm returns a model form of T with every field, the forms of
// the file field tests whose Meta has fields = "__all__".
func allFieldsForm[T any](db *orm.DB) *forms.ModelForm[T] {
	return forms.NewModelForm[T](db, forms.WithFields(forms.AllFields))
}

// uploads returns the uploaded files of a submission with the one file
// upload under name.
func uploads(name string, upload *files.UploadedFile) files.UploadedFiles {
	return files.UploadedFiles{name: {upload}}
}

// readTestdata returns the content of the file name of testdata.
func readTestdata(t *testing.T, name string) []byte {
	t.Helper()
	data, err := os.ReadFile("testdata/" + name)
	if err != nil {
		t.Fatal(err)
	}
	return data
}

// saveForm saves a valid model form and returns its instance.
func saveForm[T any](t *testing.T, form *forms.ModelForm[T]) *T {
	t.Helper()
	if !form.IsValid() {
		t.Fatalf("form is not valid: %v", form.Errors().Messages())
	}
	obj, err := form.Save(context.Background())
	if err != nil {
		t.Fatal(err)
	}
	return obj
}

// deleteFile deletes the file of ff and, when save is set, saves obj, as
// Django's FieldFile.delete(save=save) does.
func deleteFile[T any](t *testing.T, db *orm.DB, obj *T, ff *orm.FieldFile, save bool) {
	t.Helper()
	if err := ff.Delete(); err != nil {
		t.Fatal(err)
	}
	if save {
		if err := orm.Query[T](db).Save(context.Background(), obj); err != nil {
			t.Fatal(err)
		}
	}
}

// deleteRow deletes the row of the object with the primary key pk of T.
func deleteRow[T any](t *testing.T, db *orm.DB, pk int64) {
	t.Helper()
	if _, err := orm.Query[T](db).Filter("pk", pk).Delete(context.Background()); err != nil {
		t.Fatal(err)
	}
}

// Ported from Django: tests/model_forms/tests.py::FileAndImageFieldTests.test_clean_false
//
// If the clean method on a non-required FileField receives false as the
// data (meaning clear the field value), it returns false, regardless of the
// value of initial.
func TestModelFormFileFieldCleanFalse(t *testing.T) {
	f := forms.NewFileField(forms.Required(false))
	cleansInitial(t, f, false, nil, false)
	cleansInitial(t, f, false, "initial", false)
}

// Ported from Django: tests/model_forms/tests.py::FileAndImageFieldTests.test_clean_false_required
//
// If the clean method on a required FileField receives false as the data,
// it has the same effect as nil: initial is returned if non-empty,
// otherwise the validation catches the lack of a required value.
func TestModelFormFileFieldCleanFalseRequired(t *testing.T) {
	f := forms.NewFileField(forms.Required(true))
	cleansInitial(t, f, false, "initial", "initial")
	if _, err := f.Clean(false); err == nil {
		t.Error("Clean(false) passed, want a validation error")
	}
}

// Ported from Django: tests/model_forms/tests.py::FileAndImageFieldTests.test_full_clear
//
// Integration happy-path test that a model FileField can actually be set and
// cleared via a ModelForm.
func TestModelFormFileFieldFullClear(t *testing.T) {
	eachFI(t, func(t *testing.T, db *orm.DB) {
		form := allFieldsForm[Document](db)
		djangotest.AssertEqual(t, strings.Contains(form.String(), `name="myfile"`), true)
		djangotest.AssertEqual(t, strings.Contains(form.String(), "myfile-clear"), false)
		form = allFieldsForm[Document](db).
			BindFiles(nil, uploads("myfile", files.NewSimpleUploadedFile("something.txt", []byte("content"), "")))
		djangotest.AssertEqual(t, form.IsValid(), true)
		doc := unsaved(t, form)
		djangotest.AssertEqual(t, doc.Myfile.Name, "something.txt")
		form = allFieldsForm[Document](db).WithInstance(doc)
		djangotest.AssertEqual(t, strings.Contains(form.String(), "myfile-clear"), true)
		form = allFieldsForm[Document](db).WithInstance(doc).Bind(vals("myfile-clear", "true"))
		djangotest.AssertEqual(t, form.IsValid(), true)
		doc = unsaved(t, form)
		djangotest.AssertEqual(t, doc.Myfile.IsZero(), true)
	})
}

// Ported from Django: tests/model_forms/tests.py::FileAndImageFieldTests.test_clear_and_file_contradiction
//
// If the user submits a new file upload AND checks the clear checkbox, they
// get a validation error, and the bound redisplay of the form still includes
// the current file and the clear checkbox.
func TestModelFormFileFieldClearAndFileContradiction(t *testing.T) {
	eachFI(t, func(t *testing.T, db *orm.DB) {
		form := allFieldsForm[Document](db).
			BindFiles(nil, uploads("myfile", files.NewSimpleUploadedFile("something.txt", []byte("content"), "")))
		djangotest.AssertEqual(t, form.IsValid(), true)
		doc := unsaved(t, form)
		form = allFieldsForm[Document](db).WithInstance(doc).BindFiles(
			vals("myfile-clear", "true"),
			uploads("myfile", files.NewSimpleUploadedFile("something.txt", []byte("content"), "")),
		)
		djangotest.AssertEqual(t, form.IsValid(), false)
		djangotest.AssertEqual(t, form.Errors().Messages()["myfile"],
			[]string{"Please either submit a file or check the clear checkbox, not both."})
		rendered := form.String()
		djangotest.AssertEqual(t, strings.Contains(rendered, "something.txt"), true)
		djangotest.AssertEqual(t, strings.Contains(rendered, "myfile-clear"), true)
	})
}

// Ported from Django: tests/model_forms/tests.py::FileAndImageFieldTests.test_render_empty_file_field
func TestModelFormRenderEmptyFileField(t *testing.T) {
	eachFI(t, func(t *testing.T, db *orm.DB) {
		doc := &Document{}
		if err := orm.Query[Document](db).Create(context.Background(), doc); err != nil {
			t.Fatal(err)
		}
		form := allFieldsForm[Document](db).WithInstance(doc)
		assertHTMLEqual(t, form.Field("myfile").String(), `<input id="id_myfile" name="myfile" type="file">`)
	})
}

// Ported from Django: tests/model_forms/tests.py::FileAndImageFieldTests.test_file_field_data
func TestModelFormFileFieldData(t *testing.T) {
	eachFI(t, func(t *testing.T, db *orm.DB) {
		hello := func(name string) files.UploadedFiles {
			return uploads("file", files.NewSimpleUploadedFile(name, []byte("hello world"), ""))
		}
		// Test conditions when files is either not given or empty.
		f := allFieldsForm[TextFile](db).Bind(vals("description", "Assistance"))
		djangotest.AssertEqual(t, f.IsValid(), false)
		f = allFieldsForm[TextFile](db).BindFiles(vals("description", "Assistance"), files.UploadedFiles{})
		djangotest.AssertEqual(t, f.IsValid(), false)

		// Upload a file and ensure it all works as expected.
		f = allFieldsForm[TextFile](db).BindFiles(vals("description", "Assistance"), hello("test1.txt"))
		djangotest.AssertEqual(t, f.IsValid(), true)
		djangotest.AssertEqual(t, fmt.Sprintf("%T", f.CleanedData()["file"]), "*files.UploadedFile")
		instance := saveForm(t, f)
		djangotest.AssertEqual(t, instance.File.Name, "tests/test1.txt")
		deleteFile(t, db, instance, &instance.File, true)

		// If the previous file has been deleted, the file name can be reused.
		f = allFieldsForm[TextFile](db).BindFiles(vals("description", "Assistance"), hello("test1.txt"))
		djangotest.AssertEqual(t, f.IsValid(), true)
		djangotest.AssertEqual(t, fmt.Sprintf("%T", f.CleanedData()["file"]), "*files.UploadedFile")
		instance = saveForm(t, f)
		djangotest.AssertEqual(t, instance.File.Name, "tests/test1.txt")

		// Check if the max_length attribute has been inherited from the model.
		f = allFieldsForm[TextFile](db).BindFiles(vals("description", "Assistance"), hello("test-maxlength.txt"))
		djangotest.AssertEqual(t, f.IsValid(), false)

		// Edit an instance that already has the file defined in the model.
		// This will not save the file again, but leave it exactly as it is.
		f = allFieldsForm[TextFile](db).WithInstance(instance).Bind(vals("description", "Assistance"))
		djangotest.AssertEqual(t, f.IsValid(), true)
		djangotest.AssertEqual(t, fmt.Sprint(f.CleanedData()["file"]), "tests/test1.txt")
		instance = saveForm(t, f)
		djangotest.AssertEqual(t, instance.File.Name, "tests/test1.txt")

		// Delete the current file since this is not done by Django.
		deleteFile(t, db, instance, &instance.File, true)

		// Override the file by uploading a new one.
		f = allFieldsForm[TextFile](db).WithInstance(instance).
			BindFiles(vals("description", "Assistance"), hello("test2.txt"))
		djangotest.AssertEqual(t, f.IsValid(), true)
		instance = saveForm(t, f)
		djangotest.AssertEqual(t, instance.File.Name, "tests/test2.txt")

		// Delete the current file since this is not done by Django.
		deleteFile(t, db, instance, &instance.File, true)
		deleteRow[TextFile](t, db, instance.ID)
	})
}

// Ported from Django: tests/model_forms/tests.py::FileAndImageFieldTests.test_filefield_required_false
func TestModelFormFilefieldRequiredFalse(t *testing.T) {
	eachFI(t, func(t *testing.T, db *orm.DB) {
		optional := func(f *forms.ModelForm[TextFile]) *forms.ModelForm[TextFile] {
			field, _ := f.FieldDef("file")
			field.Base().Required = false
			return f
		}
		// Test the non-required FileField.
		f := optional(allFieldsForm[TextFile](db).Bind(vals("description", "Assistance")))
		djangotest.AssertEqual(t, f.IsValid(), true)
		instance := saveForm(t, f)
		djangotest.AssertEqual(t, instance.File.Name, "")

		f = allFieldsForm[TextFile](db).WithInstance(instance).BindFiles(
			vals("description", "Assistance"),
			uploads("file", files.NewSimpleUploadedFile("test3.txt", []byte("hello world"), "")),
		)
		djangotest.AssertEqual(t, f.IsValid(), true)
		instance = saveForm(t, f)
		djangotest.AssertEqual(t, instance.File.Name, "tests/test3.txt")

		// Instance can be edited w/out re-uploading the file and existing
		// file should be preserved.
		f = optional(allFieldsForm[TextFile](db).WithInstance(instance).Bind(vals("description", "New Description")))
		djangotest.AssertEqual(t, f.IsValid(), true)
		instance = saveForm(t, f)
		djangotest.AssertEqual(t, instance.Description, "New Description")
		djangotest.AssertEqual(t, instance.File.Name, "tests/test3.txt")

		// Delete the current file since this is not done by Django.
		deleteFile(t, db, instance, &instance.File, true)
		deleteRow[TextFile](t, db, instance.ID)
	})
}

// No Go counterpart: tests/model_forms/tests.py::FileAndImageFieldTests.test_custom_file_field_save
// checks that a FileField subclass gets one save_form_data call per save;
// Go has no model field subclasses.

// Ported from Django: tests/model_forms/tests.py::FileAndImageFieldTests.test_file_field_multiple_save
//
// Simulate a file upload and check how many times Model.save() gets called.
// Test for bug #639.
func TestModelFormFileFieldMultipleSave(t *testing.T) {
	eachFI(t, func(t *testing.T, db *orm.DB) {
		img := readTestdata(t, "test.png")
		form := allFieldsForm[Photo](db).BindFiles(vals("title", "Testing"),
			uploads("image", files.NewSimpleUploadedFile("test.png", img, "image/png")))
		p, err := form.Save(context.Background())
		if err != nil {
			t.Fatal(err)
		}
		// Check the save count stored on the object (see the model).
		djangotest.AssertEqual(t, p.saveCount, 1)
		// Delete the "uploaded" file.
		stored, err := orm.Query[Photo](db).Get(context.Background())
		if err != nil {
			t.Fatal(err)
		}
		deleteFile(t, db, &stored, &stored.Image, false)
	})
}

// Ported from Django: tests/model_forms/tests.py::FileAndImageFieldTests.test_image_field
//
// ImageField and FileField are nearly identical, but they differ slightly
// when it comes to validation. This specifically tests that #6302 is fixed
// for both file fields and image fields.
func TestModelFormImageField(t *testing.T) {
	eachFI(t, func(t *testing.T, db *orm.DB) {
		imageData := readTestdata(t, "test.png")
		imageData2 := readTestdata(t, "test2.png")
		image := func(name string, data []byte) files.UploadedFiles {
			return uploads("image", files.NewSimpleUploadedFile(name, data, ""))
		}

		f := allFieldsForm[ImageFile](db).BindFiles(vals("description", "An image"), image("test.png", imageData))
		djangotest.AssertEqual(t, f.IsValid(), true)
		djangotest.AssertEqual(t, fmt.Sprintf("%T", f.CleanedData()["image"]), "*files.UploadedFile")
		instance := saveForm(t, f)
		djangotest.AssertEqual(t, instance.Image.Name, "tests/test.png")
		djangotest.AssertEqual(t, instance.Width, 16)
		djangotest.AssertEqual(t, instance.Height, 16)

		// Delete the current file since this is not done by Django, but
		// don't save because the dimension fields are not null=True.
		deleteFile(t, db, instance, &instance.Image, false)
		f = allFieldsForm[ImageFile](db).BindFiles(vals("description", "An image"), image("test.png", imageData))
		djangotest.AssertEqual(t, f.IsValid(), true)
		djangotest.AssertEqual(t, fmt.Sprintf("%T", f.CleanedData()["image"]), "*files.UploadedFile")
		instance = saveForm(t, f)
		djangotest.AssertEqual(t, instance.Image.Name, "tests/test.png")
		djangotest.AssertEqual(t, instance.Width, 16)
		djangotest.AssertEqual(t, instance.Height, 16)

		// Edit an instance that already has the (required) image defined in
		// the model. This will not save the image again, but leave it
		// exactly as it is.
		f = allFieldsForm[ImageFile](db).WithInstance(instance).Bind(vals("description", "Look, it changed"))
		djangotest.AssertEqual(t, f.IsValid(), true)
		djangotest.AssertEqual(t, fmt.Sprint(f.CleanedData()["image"]), "tests/test.png")
		instance = saveForm(t, f)
		djangotest.AssertEqual(t, instance.Image.Name, "tests/test.png")
		djangotest.AssertEqual(t, instance.Height, 16)
		djangotest.AssertEqual(t, instance.Width, 16)

		// Delete the current file since this is not done by Django, but
		// don't save because the dimension fields are not null=True.
		deleteFile(t, db, instance, &instance.Image, false)
		// Override the file by uploading a new one.
		f = allFieldsForm[ImageFile](db).WithInstance(instance).
			BindFiles(vals("description", "Changed it"), image("test2.png", imageData2))
		djangotest.AssertEqual(t, f.IsValid(), true)
		instance = saveForm(t, f)
		djangotest.AssertEqual(t, instance.Image.Name, "tests/test2.png")
		djangotest.AssertEqual(t, instance.Height, 32)
		djangotest.AssertEqual(t, instance.Width, 48)

		// Delete the current file since this is not done by Django, but
		// don't save because the dimension fields are not null=True.
		deleteFile(t, db, instance, &instance.Image, false)
		deleteRow[ImageFile](t, db, instance.ID)

		f = allFieldsForm[ImageFile](db).BindFiles(vals("description", "Changed it"), image("test2.png", imageData2))
		djangotest.AssertEqual(t, f.IsValid(), true)
		instance = saveForm(t, f)
		djangotest.AssertEqual(t, instance.Image.Name, "tests/test2.png")
		djangotest.AssertEqual(t, instance.Height, 32)
		djangotest.AssertEqual(t, instance.Width, 48)

		// Delete the current file since this is not done by Django, but
		// don't save because the dimension fields are not null=True.
		deleteFile(t, db, instance, &instance.Image, false)
		deleteRow[ImageFile](t, db, instance.ID)

		// Test the non-required ImageField. Django's None is a nil field.
		of := allFieldsForm[OptionalImageFile](db).Bind(vals("description", "Test"))
		djangotest.AssertEqual(t, of.IsValid(), true)
		optional := saveForm(t, of)
		if optional.Image != nil && optional.Image.Name != "" {
			t.Errorf("Image = %q, want no file", optional.Image.Name)
		}
		djangotest.AssertEqual(t, optional.Width == nil, true)
		djangotest.AssertEqual(t, optional.Height == nil, true)

		of = allFieldsForm[OptionalImageFile](db).WithInstance(optional).
			BindFiles(vals("description", "And a final one"), image("test3.png", imageData))
		djangotest.AssertEqual(t, of.IsValid(), true)
		optional = saveForm(t, of)
		assertOptionalImage(t, optional, "tests/test3.png", 16, 16)

		// Editing the instance without re-uploading the image should not
		// affect the image or its width/height properties.
		of = allFieldsForm[OptionalImageFile](db).WithInstance(optional).Bind(vals("description", "New Description"))
		djangotest.AssertEqual(t, of.IsValid(), true)
		optional = saveForm(t, of)
		djangotest.AssertEqual(t, optional.Description, "New Description")
		assertOptionalImage(t, optional, "tests/test3.png", 16, 16)

		// Delete the current file since this is not done by Django.
		deleteFile(t, db, optional, optional.Image, true)
		deleteRow[OptionalImageFile](t, db, optional.ID)

		of = allFieldsForm[OptionalImageFile](db).
			BindFiles(vals("description", "And a final one"), image("test4.png", imageData2))
		djangotest.AssertEqual(t, of.IsValid(), true)
		optional = saveForm(t, of)
		assertOptionalImage(t, optional, "tests/test4.png", 48, 32)
		deleteRow[OptionalImageFile](t, db, optional.ID)

		// Callable upload_to behavior that's dependent on the value of
		// another field in the model.
		f = allFieldsForm[ImageFile](db).
			BindFiles(vals("description", "And a final one", "path", "foo"), image("test4.png", imageData))
		djangotest.AssertEqual(t, f.IsValid(), true)
		instance = saveForm(t, f)
		djangotest.AssertEqual(t, instance.Image.Name, "foo/test4.png")
		deleteRow[ImageFile](t, db, instance.ID)

		// Editing an instance that has an image without an extension
		// shouldn't fail validation. First create:
		nf := allFieldsForm[NoExtensionImageFile](db).
			BindFiles(vals("description", "An image"), image("test.png", imageData))
		djangotest.AssertEqual(t, nf.IsValid(), true)
		noExt := saveForm(t, nf)
		djangotest.AssertEqual(t, noExt.Image.Name, "tests/no_extension")
		// Then edit:
		nf = allFieldsForm[NoExtensionImageFile](db).WithInstance(noExt).Bind(vals("description", "Edited image"))
		djangotest.AssertEqual(t, nf.IsValid(), true)
	})
}

// assertOptionalImage asserts the image name and the dimensions of an
// OptionalImageFile.
func assertOptionalImage(t *testing.T, obj *OptionalImageFile, name string, width, height int) {
	t.Helper()
	if obj.Image == nil || obj.Width == nil || obj.Height == nil {
		t.Fatalf("Image = %v, Width = %v, Height = %v, want %s of %dx%d", obj.Image, obj.Width, obj.Height,
			name, width, height)
	}
	djangotest.AssertEqual(t, obj.Image.Name, name)
	djangotest.AssertEqual(t, *obj.Width, width)
	djangotest.AssertEqual(t, *obj.Height, height)
}
