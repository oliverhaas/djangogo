package forms

import "github.com/oliverhaas/djangogo/files"

// ImageField is a FileField that takes only images (Django's
// forms.ImageField). It checks the extension of the file name and reads the
// image header with files.ReadImage; the cleaned file then has its Image set
// and its ContentType taken from the image format.
type ImageField struct {
	FileField
}

// NewImageField returns an ImageField. It reads the options of a FileField.
func NewImageField(opts ...FieldOption) *ImageField {
	o := collectOptions(opts)
	f := &ImageField{}
	f.setup(f, o)
	if _, ok := o.errorMessages["invalid_image"]; !ok {
		f.ErrorMessages["invalid_image"] = "Upload a valid image. The file you uploaded was either not an image or a corrupted image."
	}
	f.Validators = append([]Validator{ValidateImageFileExtension}, f.Validators...)
	return f
}

// ToGo cleans the file as a FileField does, then reads the image header. A
// file that is no image in a format that files.ReadImage reads is rejected
// with the code "invalid_image".
func (f *ImageField) ToGo(data any) (any, error) {
	v, err := f.FileField.ToGo(data)
	if v == nil || err != nil {
		return v, err
	}
	file := v.(*files.UploadedFile)
	img, err := readUploadedImage(file)
	if err != nil {
		return nil, f.Error("invalid_image")
	}
	file.Image = img
	file.ContentType = img.ContentType()
	return file, nil
}

// readUploadedImage reads the image header of an uploaded file.
func readUploadedImage(file *files.UploadedFile) (*files.Image, error) {
	r, err := file.Open()
	if err != nil {
		return nil, err
	}
	defer func() { _ = r.Close() }()
	return files.ReadImage(r)
}

// fileInputWidget is a FileInput or a widget that embeds one.
type fileInputWidget interface {
	multipleError(kind string) error
}

// WidgetAttrs adds accept="image/*" to a file input whose attributes do not
// set accept.
func (f *ImageField) WidgetAttrs(w Widget) Attrs {
	attrs := Attrs{}
	if _, ok := w.(fileInputWidget); !ok {
		return attrs
	}
	if _, ok := w.Attributes()["accept"]; !ok {
		attrs["accept"] = "image/*"
	}
	return attrs
}
