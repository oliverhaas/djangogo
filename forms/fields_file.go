package forms

import (
	"unicode/utf8"

	"github.com/oliverhaas/djangogo/files"
	"github.com/oliverhaas/djangogo/orm"
)

// InitialCleaner is a field whose cleaning depends on the initial value, as
// Django's FileField.clean takes initial. A form cleans such a field with
// CleanInitial instead of Clean.
type InitialCleaner interface {
	// CleanInitial cleans data, the value of the widget, for a field whose
	// initial value is initial.
	CleanInitial(data, initial any) (any, error)
}

// The messages of the code "max_length" of a FileField, singular and plural
// (Django's ngettext_lazy).
const (
	fileMaxLengthSingular = "Ensure this filename has at most %(max)d character (it has %(length)d)."
	fileMaxLengthPlural   = "Ensure this filename has at most %(max)d characters (it has %(length)d)."
)

// FileField takes an uploaded file (Django's forms.FileField). The cleaned
// value is the *files.UploadedFile; without an upload it is the initial
// value, and false when the clear checkbox of a field that is not required
// was checked. The widget is a ClearableFileInput.
type FileField struct {
	BaseField
	// MaxLength limits the length of the file name in characters; zero
	// means no limit.
	MaxLength int
	// AllowEmptyFile accepts a file without content.
	AllowEmptyFile bool
}

// NewFileField returns a FileField. It reads the options MaxLength and
// AllowEmptyFile beside the common ones.
func NewFileField(opts ...FieldOption) *FileField {
	f := &FileField{}
	f.setup(f, collectOptions(opts))
	return f
}

// setup applies the options to a FileField or to a field that embeds one;
// self is that field.
func (f *FileField) setup(self Field, o *fieldOptions) {
	f.MaxLength, f.AllowEmptyFile = o.maxLength, o.allowEmptyFile
	f.init(self, ClearableFileInput{}, map[string]string{
		"invalid":       "No file was submitted. Check the encoding type on the form.",
		"missing":       "No file was submitted.",
		"empty":         "The submitted file is empty.",
		"max_length":    fileMaxLengthPlural,
		"contradiction": "Please either submit a file or check the clear checkbox, not both.",
	}, o)
}

// AllowEmptyFile makes a FileField accept a file without content.
func AllowEmptyFile() FieldOption {
	return func(o *fieldOptions) { o.allowEmptyFile = true }
}

// fileTruth reports the truth of a file value: an uploaded file or the file
// of a model field is true when it has a name, as Django's File.__bool__
// and FieldFile.__bool__ are.
func fileTruth(v any) bool {
	switch f := v.(type) {
	case *files.UploadedFile:
		return f != nil && f.Name != ""
	case orm.FieldFile:
		return f.Name != ""
	case *orm.FieldFile:
		return f != nil && f.Name != ""
	}
	return pyTruth(v)
}

// ToGo returns the uploaded file, or nil for an empty value. A value that is
// no uploaded file, or one without a name, is invalid; a file whose name is
// longer than MaxLength, or without content unless AllowEmptyFile is set,
// is rejected.
func (f *FileField) ToGo(data any) (any, error) {
	if isEmpty(data) {
		return nil, nil
	}
	file, ok := data.(*files.UploadedFile)
	if !ok || file == nil {
		return nil, f.Error("invalid")
	}
	if length := utf8.RuneCountInString(file.Name); f.MaxLength > 0 && length > f.MaxLength {
		err := f.Error("max_length", map[string]any{"max": f.MaxLength, "length": length})
		if err.Message == fileMaxLengthPlural && f.MaxLength == 1 {
			err.Message = fileMaxLengthSingular
		}
		return nil, err
	}
	if file.Name == "" {
		return nil, f.Error("invalid")
	}
	if !f.AllowEmptyFile && file.Size == 0 {
		return nil, f.Error("empty")
	}
	return file, nil
}

// Clean implements Field: CleanInitial without an initial value.
func (f *FileField) Clean(data any) (any, error) {
	return f.CleanInitial(data, nil)
}

// CleanInitial implements InitialCleaner. FileInputContradiction is an
// error, false clears the field when it is not required, and without a file
// the initial value is kept.
func (f *FileField) CleanInitial(data, initial any) (any, error) {
	if data == FileInputContradiction {
		return nil, f.Error("contradiction")
	}
	if data == false {
		if !f.Required {
			return false, nil
		}
		data = nil
	}
	if !fileTruth(data) && fileTruth(initial) {
		return initial, nil
	}
	return f.BaseField.Clean(data)
}

// BoundData returns initial: a file input shows no submitted value.
func (f *FileField) BoundData(_, initial any) any { return initial }

// HasChanged reports whether a file or the clear checkbox was submitted.
func (f *FileField) HasChanged(_, data any) bool {
	return !f.Disabled && data != nil
}
