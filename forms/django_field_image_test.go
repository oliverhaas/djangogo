package forms_test

import (
	"os"
	"strings"
	"testing"

	"github.com/oliverhaas/djangogo/files"
	"github.com/oliverhaas/djangogo/forms"
)

// testImage returns an uploaded file named name with the content of the
// image file testdata/path, Django's get_img_path.
func testImage(t *testing.T, path, name string) *files.UploadedFile {
	t.Helper()
	data, err := os.ReadFile("testdata/" + path)
	if err != nil {
		t.Fatal(err)
	}
	return files.NewSimpleUploadedFile(name, data, "")
}

// cleanedImage cleans the file with a new ImageField and returns the cleaned
// file.
func cleanedImage(t *testing.T, file *files.UploadedFile) *files.UploadedFile {
	t.Helper()
	v, err := forms.NewImageField().Clean(file)
	if err != nil {
		t.Fatal(err)
	}
	return v.(*files.UploadedFile)
}

// The format names are those of Go's image package, in lower case, where
// Pillow's are upper case.
//
// Ported from Django: tests/forms_tests/field_tests/test_imagefield.py::ImageFieldTest.test_imagefield_annotate_with_image_after_clean
func TestImagefieldAnnotateWithImageAfterClean(t *testing.T) {
	imgFile := testImage(t, "1x1.png", "1x1.png")
	imgFile.ContentType = "text/plain"
	uploaded := cleanedImage(t, imgFile)
	equal(t, uploaded.Image.Format, "png")
	equal(t, uploaded.ContentType, "image/png")
}

// Pillow knows no media type for some formats, and Django then sets the
// content type to None; the Go field builds it from the format name, so a
// bitmap gets "image/bmp".
//
// Ported from Django: tests/forms_tests/field_tests/test_imagefield.py::ImageFieldTest.test_imagefield_annotate_with_bitmap_image_after_clean
func TestImagefieldAnnotateWithBitmapImageAfterClean(t *testing.T) {
	imgFile := testImage(t, "1x1.bmp", "1x1.bmp")
	imgFile.ContentType = "text/plain"
	uploaded := cleanedImage(t, imgFile)
	equal(t, uploaded.Image.Format, "bmp")
	equal(t, uploaded.ContentType, "image/bmp")
}

// Ported from Django: tests/forms_tests/field_tests/test_imagefield.py::ImageFieldTest.test_file_extension_validation
func TestImageFileExtensionValidation(t *testing.T) {
	f := forms.NewImageField()
	got := cleanErr(f, testImage(t, "1x1.png", "1x1.txt"))
	if len(got) != 1 || !strings.HasPrefix(got[0], "File extension “txt” is not allowed.") {
		t.Errorf("errors = %q", got)
	}
}

// Ported from Django: tests/forms_tests/field_tests/test_imagefield.py::ImageFieldTest.test_corrupted_image
func TestCorruptedImage(t *testing.T) {
	f := forms.NewImageField()
	const msg = "Upload a valid image. The file you uploaded was either not an image or a corrupted image."
	imgFile := upload("not_an_image.jpg", "not an image")
	rejects(t, f, imgFile, msg)
	tmpFile, err := files.NewTemporaryUploadedFile("not_an_image_tmp.png", nil, "text/plain")
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = tmpFile.Close() }()
	// Django passes the size 1 for the empty file, which passes the check
	// for empty files.
	tmpFile.Size = 1
	rejects(t, f, tmpFile, msg)
}

// Ported from Django: tests/forms_tests/field_tests/test_imagefield.py::ImageFieldTest.test_widget_attrs_default_accept
func TestImageWidgetAttrsDefaultAccept(t *testing.T) {
	f := forms.NewImageField()
	// Nothing added for non-FileInput widgets.
	equal(t, len(f.WidgetAttrs(forms.TextInput{})), 0)
	equal(t, f.WidgetAttrs(forms.FileInput{}), forms.Attrs{"accept": "image/*"})
	equal(t, f.WidgetAttrs(forms.ClearableFileInput{}), forms.Attrs{"accept": "image/*"})
	rendersTo(t, f, `<input type="file" name="f" accept="image/*" required id="id_f" />`)
}

// Ported from Django: tests/forms_tests/field_tests/test_imagefield.py::ImageFieldTest.test_widget_attrs_accept_specified
func TestImageWidgetAttrsAcceptSpecified(t *testing.T) {
	f := forms.NewImageField(forms.UseWidget(forms.FileInput{Attrs: forms.Attrs{"accept": "image/png"}}))
	equal(t, len(f.WidgetAttrs(f.Widget)), 0)
	rendersTo(t, f, `<input type="file" name="f" accept="image/png" required id="id_f" />`)
}

// Ported from Django: tests/forms_tests/field_tests/test_imagefield.py::ImageFieldTest.test_widget_attrs_accept_false
func TestImageWidgetAttrsAcceptFalse(t *testing.T) {
	f := forms.NewImageField(forms.UseWidget(forms.FileInput{Attrs: forms.Attrs{"accept": false}}))
	equal(t, len(f.WidgetAttrs(f.Widget)), 0)
	rendersTo(t, f, `<input type="file" name="f" required id="id_f" />`)
}

// No Django test exists: a form cleans an uploaded image, and the clear
// checkbox of an ImageField clears it as for a FileField.
func TestImageFieldForm(t *testing.T) {
	newForm := func() *forms.Form {
		return forms.New(forms.F("img", forms.NewImageField(forms.Required(false), forms.Initial(newFakeFieldFile()))))
	}
	img := testImage(t, "1x1.png", "1x1.png")
	f := newForm().BindFiles(nil, files.UploadedFiles{"img": {img}})
	if !f.IsValid() {
		t.Fatalf("errors = %v", f.Errors())
	}
	equal(t, f.CleanedData()["img"], any(img))
	equal(t, img.Image.Width, 1)
	equal(t, img.Image.Height, 1)

	f = newForm().BindFiles(vals("img-clear", "on"), nil)
	if !f.IsValid() {
		t.Fatalf("errors = %v", f.Errors())
	}
	equal(t, f.CleanedData()["img"], any(false))
}
