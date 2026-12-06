package orm

import (
	"bytes"
	"errors"
	"fmt"
	"io"
	"reflect"
	"strconv"
	"strings"
	"time"

	"github.com/oliverhaas/djangogo/files"
)

// FieldFile is the value of a model file field (Django's FieldFile): the
// name of a file in the storage of the field, "" for none. The column holds
// the name. A file field is a struct field of this type, or of *FieldFile
// for a nullable column:
//
//	type Document struct {
//		ID     int64
//		MyFile orm.FieldFile `orm:"upload_to=documents/%Y"`
//	}
//
// To store new content, assign the result of FileContent or FileUpload:
// Create and Save store the content in the storage first, under a name that
// upload_to and the storage derive from its name, and write that name.
//
// The methods that reach the storage work on a FieldFile that is bound to
// its field: one that a query loaded, that Create or Save stored, or that
// Model.File returns.
//
// A field of type FieldFile with the tag type=image is an image field
// (Django's ImageField): it takes images that files.ReadImage reads, and its
// width_field= and height_field= tags name integer fields of the model that
// keep the size of the image. Go has no hook on the assignment of a field,
// so Create and Save set them, as UpdateDimensionFields does: to the size of
// new content, to nil or zero when the field names no file, and to the size
// of the stored file when one of them is unset. After assigning the name of
// another stored file, call UpdateDimensionFields with force.
type FieldFile struct {
	// Name is the name of the file in the storage, "" for no file.
	Name string

	field   *Field
	pending *pendingFile
	// image caches what readImage read.
	image *imageRead
}

// imageRead is the result of FieldFile.readImage: the format and size of an
// image, or the error of content that is no image.
type imageRead struct {
	img *files.Image
	err error
}

// pendingFile is content that a FieldFile stores when its object is saved
// (Django's uncommitted file).
type pendingFile struct {
	content io.Reader
	upload  *files.UploadedFile
}

// FileContent returns a FieldFile that stores content under name when its
// object is saved, Django's assignment of a File or a ContentFile. An empty
// name takes the one that the Name method of content returns, as the
// name of an *os.File or a files.ContentFile.
func FileContent(name string, content io.Reader) FieldFile {
	if name == "" {
		if n, ok := content.(interface{ Name() string }); ok {
			name = n.Name()
		}
	}
	return FieldFile{Name: name, pending: &pendingFile{content: content}}
}

// FileUpload returns a FieldFile that stores the uploaded file f under its
// name when its object is saved, Django's assignment of an UploadedFile.
func FileUpload(f *files.UploadedFile) FieldFile {
	return FieldFile{Name: f.Name, pending: &pendingFile{upload: f}}
}

// String returns the name, as str() of a Django FieldFile does.
func (ff FieldFile) String() string { return ff.Name }

// IsZero reports whether ff names no file, Django's bool(FieldFile).
func (ff FieldFile) IsZero() bool { return ff.Name == "" }

// Field returns the model field that ff is bound to, nil for one that is not
// bound.
func (ff FieldFile) Field() *Field { return ff.field }

// Storage returns the storage of the field of ff.
func (ff FieldFile) Storage() (files.Storage, error) {
	if ff.field == nil {
		return nil, errors.New("orm: the FieldFile is not bound to a file field; read it with Model.File")
	}
	return ff.field.FileStorage()
}

// requireFile returns the storage of ff, or an error when ff names no file
// (Django's _require_file).
func (ff FieldFile) requireFile() (files.Storage, error) {
	if ff.Name == "" {
		name := "file"
		if ff.field != nil {
			name = ff.field.Attr
		}
		return nil, fmt.Errorf("The '%s' attribute has no file associated with it.", name) //nolint:revive,staticcheck // Django's message
	}
	return ff.Storage()
}

// URL returns the URL of the file in its storage.
func (ff FieldFile) URL() (string, error) {
	s, err := ff.requireFile()
	if err != nil {
		return "", err
	}
	return s.URL(ff.Name)
}

// Path returns the absolute path of the file in the local file system. A
// storage without local paths gives an error, as Django's Storage.path
// raises NotImplementedError.
func (ff FieldFile) Path() (string, error) {
	s, err := ff.requireFile()
	if err != nil {
		return "", err
	}
	local, ok := s.(files.LocalStorage)
	if !ok {
		return "", errors.New("This backend doesn't support absolute paths.") //nolint:revive,staticcheck // Django's message
	}
	return local.Path(ff.Name)
}

// Size returns the size of the file in bytes: that of the content that a
// save stores when it reports one, and that of the stored file otherwise.
func (ff FieldFile) Size() (int64, error) {
	s, err := ff.requireFile()
	if p := ff.pending; p != nil && ff.Name != "" {
		if p.upload != nil {
			return p.upload.Size, nil
		}
		if sized, ok := p.content.(interface{ Size() int64 }); ok {
			return sized.Size(), nil
		}
	}
	if err != nil {
		return 0, err
	}
	return s.Size(ff.Name)
}

// Open opens the stored file for reading.
func (ff FieldFile) Open() (io.ReadSeekCloser, error) {
	s, err := ff.requireFile()
	if err != nil {
		return nil, err
	}
	return s.Open(ff.Name)
}

// Create opens the stored file for writing, Django's FieldFile.open("wb"):
// it empties the file, and what is written replaces its content. The storage
// of the field must be a files.Creator, as FileSystemStorage and
// InMemoryStorage are.
func (ff *FieldFile) Create() (io.WriteCloser, error) {
	s, err := ff.requireFile()
	if err != nil {
		return nil, err
	}
	c, ok := s.(files.Creator)
	if !ok {
		return nil, fmt.Errorf("orm: the storage %T of %s opens files for reading only", s, ff.field.Attr)
	}
	ff.image = nil
	return c.Create(ff.Name)
}

// Width returns the width in pixels of the image of the file: of the
// content that a save stores, or of the stored file (Django's
// ImageFieldFile.width). The result is cached.
func (ff *FieldFile) Width() (int, error) {
	img, err := ff.readImage()
	if err != nil {
		return 0, err
	}
	return img.Width, nil
}

// Height returns the height in pixels of the image of the file, as Width
// does (Django's ImageFieldFile.height).
func (ff *FieldFile) Height() (int, error) {
	img, err := ff.readImage()
	if err != nil {
		return 0, err
	}
	return img.Height, nil
}

// notImageError reports content that files.ReadImage does not read, where
// Django's get_image_dimensions returns (None, None).
type notImageError struct{ err error }

// Error returns the message of the error of files.ReadImage.
func (e *notImageError) Error() string { return "orm: the file is not an image: " + e.err.Error() }

// Unwrap returns the error of files.ReadImage.
func (e *notImageError) Unwrap() error { return e.err }

// readImage returns the format and size of the image of ff, read from the
// pending content or from the stored file, and caches them. Content that
// is no image gives a *notImageError.
func (ff *FieldFile) readImage() (*files.Image, error) {
	if ff.image != nil {
		return ff.image.img, ff.image.err
	}
	var r io.Reader
	if p := ff.pending; p != nil && ff.Name != "" {
		switch {
		case p.upload != nil:
			f, err := p.upload.Open()
			if err != nil {
				return nil, err
			}
			defer func() { _ = f.Close() }()
			r = f
		case p.content != nil:
			// Keep what ReadImage reads, for the save of the content.
			var buf bytes.Buffer
			r = io.TeeReader(p.content, &buf)
			defer func(content io.Reader) { p.content = io.MultiReader(&buf, content) }(p.content)
		}
	}
	if r == nil {
		f, err := ff.Open()
		if err != nil {
			return nil, err
		}
		defer func() { _ = f.Close() }()
		r = f
	}
	img, err := files.ReadImage(r)
	if err != nil {
		ff.image = &imageRead{err: &notImageError{err}}
	} else {
		ff.image = &imageRead{img: img}
	}
	return ff.image.img, ff.image.err
}

// Delete removes the file from its storage and clears Name. It does nothing
// for a FieldFile that names no file. Unlike Django's FieldFile.delete it
// does not save the object; save it to write the cleared name.
func (ff *FieldFile) Delete() error {
	if ff.Name == "" {
		return nil
	}
	s, err := ff.Storage()
	if err != nil {
		return err
	}
	if err := s.Delete(ff.Name); err != nil {
		return err
	}
	ff.Name, ff.pending, ff.image = "", nil, nil
	return nil
}

// UploadToFunc returns the name under which a file field stores a file,
// Django's callable upload_to. instance is a pointer to the object being
// saved and filename the name of the new content. The storage makes the
// last element of the result a valid name.
type UploadToFunc func(instance any, filename string) (string, error)

// FileStorage returns the storage of the file field f: the one of
// Meta.Storage, the one of the alias of its storage= tag, or the default
// storage (Django's FileField.storage).
func (f *Field) FileStorage() (files.Storage, error) {
	if f.Storage != nil {
		return f.Storage, nil
	}
	if f.StorageAlias != "" {
		return files.Get(f.StorageAlias)
	}
	return files.Default()
}

// GenerateFilename returns the name under which the file field f stores
// content named filename for instance (Django's FileField.generate_filename):
// the result of UploadToFunc, or filename in the directory that UploadTo
// gives as a strftime format of the current time, passed through the
// GenerateFilename method of the storage. A name that leaves the directory of
// the storage gives an error that matches files.ErrSuspiciousFileOperation.
func (f *Field) GenerateFilename(instance any, filename string) (string, error) {
	if f.UploadToFunc != nil {
		name, err := f.UploadToFunc(instance, filename)
		if err != nil {
			return "", err
		}
		filename = name
	} else {
		filename = joinPosix(strftime(uploadTime(), f.UploadTo), filename)
	}
	if err := files.ValidateFileName(filename, true); err != nil {
		return "", err
	}
	s, err := f.FileStorage()
	if err != nil {
		return "", err
	}
	return s.GenerateFilename(filename)
}

// SaveFormData stores data, the cleaned value of a form field, in the file
// field f of instance, a pointer to an object (Django's
// FileField.save_form_data). nil keeps the value, false and "" clear it, a
// *files.UploadedFile is stored when the object is saved, and a name or a
// FieldFile replaces the value. An image field updates its dimension fields,
// as UpdateDimensionFields with force does.
func (f *Field) SaveFormData(instance any, data any) error {
	if data == nil {
		return nil
	}
	ff, err := fileOf(f, instance, true)
	if err != nil {
		return err
	}
	switch d := data.(type) {
	case bool:
		if d {
			return fmt.Errorf("orm: field %s: true is no file", f.Name)
		}
		*ff = FieldFile{field: f}
	case string:
		*ff = FieldFile{Name: d, field: f}
	case *files.UploadedFile:
		*ff = FileUpload(d)
		ff.field = f
	case FieldFile:
		*ff = d
		ff.field = f
	default:
		return fmt.Errorf("orm: field %s: cannot store %T in a file field", f.Name, data)
	}
	return f.UpdateDimensionFields(instance, true)
}

// UpdateDimensionFields sets the dimension fields of the image field f of
// instance, a pointer to an object, to the width and height of its image
// (Django's ImageField.update_dimension_fields): to nil or zero when the
// field names no file or content that is no image. Without force it keeps
// them when the field names no file or when each of them is set. It does
// nothing for a field without dimension fields.
func (f *Field) UpdateDimensionFields(instance any, force bool) error {
	if f.Kind != KindImage || (f.widthField == nil && f.heightField == nil) {
		return nil
	}
	ff, err := fileOf(f, instance, false)
	if err != nil {
		return err
	}
	if ff.Name == "" && !force {
		return nil
	}
	v := reflect.ValueOf(instance).Elem()
	if !force && dimensionSet(v, f.widthField) && dimensionSet(v, f.heightField) {
		return nil
	}
	var size []any
	if ff.Name != "" {
		img, err := ff.readImage()
		var notImage *notImageError
		switch {
		case err == nil:
			size = []any{int64(img.Width), int64(img.Height)}
		case !errors.As(err, &notImage):
			return err
		}
	}
	for i, d := range []*Field{f.widthField, f.heightField} {
		if d == nil {
			continue
		}
		var n any
		if size != nil {
			n = size[i]
		}
		if err := setDimension(v.FieldByIndex(d.Index), n); err != nil {
			return fmt.Errorf("orm: field %s: %w", d.Name, err)
		}
	}
	return nil
}

// dimensionSet reports whether the dimension field d of the struct v holds a
// value other than nil and zero, which Django's update_dimension_fields
// takes for a set one. A missing d counts as set.
func dimensionSet(v reflect.Value, d *Field) bool {
	if d == nil {
		return true
	}
	fv := v.FieldByIndex(d.Index)
	if fv.Kind() == reflect.Pointer {
		return !fv.IsNil() && !fv.Elem().IsZero()
	}
	return !fv.IsZero()
}

// setDimension sets dst, a dimension field, to n, an int64, or to nil or
// zero for a nil n.
func setDimension(dst reflect.Value, n any) error {
	if dst.Kind() != reflect.Pointer {
		return assignScanned(dst, n)
	}
	if n == nil {
		dst.SetZero()
		return nil
	}
	p := reflect.New(dst.Type().Elem())
	if err := assignScanned(p.Elem(), n); err != nil {
		return err
	}
	dst.Set(p)
	return nil
}

// resolveDimensionFields resolves the dimension fields of the image fields
// of m, and reports a name that names no field of m.
func resolveDimensionFields(m *Model) error {
	for _, f := range m.fields {
		if f.Kind != KindImage {
			continue
		}
		for _, d := range []struct {
			option, name string
			dst          **Field
		}{{"width_field", f.WidthField, &f.widthField}, {"height_field", f.HeightField, &f.heightField}} {
			*d.dst = nil
			if d.name == "" {
				continue
			}
			df, ok := resolveMetaField(d.name, m.byName, m.byAttr, m.byColumn)
			if !ok || df.Index == nil {
				return fmt.Errorf("orm: model %s: field %s: %s %q names no field of the model", m.name, f.Name, d.option, d.name)
			}
			*d.dst = df
		}
	}
	return nil
}

// BindFile returns ff bound to the file field f, so that its methods use
// the storage of f, as Django's FileDescriptor binds the value of the
// attribute. For a field that is no file field ff is returned unchanged.
func (f *Field) BindFile(ff FieldFile) FieldFile {
	if f.Kind.IsFile() {
		ff.field = f
	}
	return ff
}

// File returns the value of the file field named name of instance, a
// pointer to an object of m, bound to its field (Django's access of the
// attribute of a FileField). The result points into instance; for a nullable
// field that holds nil it is a new FieldFile that names no file.
func (m *Model) File(instance any, name string) (*FieldFile, error) {
	f, ok := resolveMetaField(name, m.byName, m.byAttr, m.byColumn)
	if !ok {
		return nil, fmt.Errorf("orm: model %s has no field %q", m.name, name)
	}
	return fileOf(f, instance, false)
}

// fileOf returns a pointer to the FieldFile of the file field f in instance,
// bound to f. A nullable field that holds nil gets a new FieldFile when
// create is set; otherwise the result is a FieldFile outside instance.
func fileOf(f *Field, instance any, create bool) (*FieldFile, error) {
	if !f.Kind.IsFile() {
		return nil, fmt.Errorf("orm: field %s is not a file field", f.Name)
	}
	rv := reflect.ValueOf(instance)
	if rv.Kind() != reflect.Pointer || rv.IsNil() || rv.Elem().Kind() != reflect.Struct {
		return nil, fmt.Errorf("orm: field %s: expected a pointer to an object, got %T", f.Name, instance)
	}
	fv := rv.Elem().FieldByIndex(f.Index)
	var ff *FieldFile
	switch p := fv.Addr().Interface().(type) {
	case *FieldFile:
		ff = p
	case **FieldFile:
		if *p == nil {
			if !create {
				return &FieldFile{field: f}, nil
			}
			*p = &FieldFile{}
		}
		ff = *p
	default:
		return nil, fmt.Errorf("orm: field %s: %s is not a FieldFile", f.Name, fv.Type())
	}
	ff.field = f
	return ff, nil
}

// commitFiles stores the pending content of the file fields among fields of
// the struct v, an instance of m, in their storages and writes the names
// they get, as Django's FileField.pre_save does. It binds every file field
// to its field, and sets the dimension fields of the image fields (see
// FieldFile).
func commitFiles(m *Model, v reflect.Value, fields []*Field) error {
	instance := v.Addr().Interface()
	for _, f := range fields {
		if !f.Kind.IsFile() || f.Index == nil {
			continue
		}
		ff, err := fileOf(f, instance, false)
		if err != nil {
			return err
		}
		pending := ff.pending != nil
		if err := ff.commit(m, instance); err != nil {
			return err
		}
		if err := f.UpdateDimensionFields(instance, pending || ff.Name == ""); err != nil {
			return err
		}
	}
	return nil
}

// commit stores the pending content of ff for instance, an object of m, and
// sets Name to the name that the storage gives it (Django's FieldFile.save
// without saving the object).
func (ff *FieldFile) commit(m *Model, instance any) error {
	p := ff.pending
	if p == nil {
		return nil
	}
	f := ff.field
	if ff.Name == "" {
		return &FieldError{
			Model:   m.Name(),
			Message: fmt.Sprintf("file for %s must have the name attribute specified to be saved.", f.Attr),
		}
	}
	name, err := f.GenerateFilename(instance, ff.Name)
	if err != nil {
		return err
	}
	s, err := f.FileStorage()
	if err != nil {
		return err
	}
	if f.Kind == KindImage && (f.widthField != nil || f.heightField != nil) {
		// Read the size from the content, as Django's ImageFieldFile does,
		// so that a storage that does not read files keeps it.
		var notImage *notImageError
		if _, err := ff.readImage(); err != nil && !errors.As(err, &notImage) {
			return err
		}
	}
	content := p.content
	if p.upload != nil {
		r, err := p.upload.Open()
		if err != nil {
			return err
		}
		defer func() { _ = r.Close() }()
		content = r
	}
	saved, err := s.Save(name, content, f.MaxLength)
	if err != nil {
		return err
	}
	ff.Name, ff.pending = saved, nil
	return nil
}

// uploadTime returns the current time in the time zone of the file
// settings, the naive datetime.now() of Django's upload_to.
func uploadTime() time.Time {
	if loc := files.CurrentConfig().Location; loc != nil {
		return time.Now().In(loc)
	}
	return time.Now()
}

// joinPosix joins a directory and a name as Python's posixpath.join does: a
// name that starts with a slash replaces the directory.
func joinPosix(dir, name string) string {
	switch {
	case dir == "" || strings.HasPrefix(name, "/"):
		return name
	case strings.HasSuffix(dir, "/"):
		return dir + name
	}
	return dir + "/" + name
}

// strftime formats t as Python's strftime does with format for the
// directives of the C standard, and keeps any other text as it is.
func strftime(t time.Time, format string) string {
	if !strings.Contains(format, "%") {
		return format
	}
	var b strings.Builder
	for i := 0; i < len(format); i++ {
		if format[i] != '%' || i+1 == len(format) {
			b.WriteByte(format[i])
			continue
		}
		i++
		b.WriteString(strftimeDirective(t, format[i]))
	}
	return b.String()
}

// strftimeDirective returns the text of the strftime directive c for t, or
// the directive itself when it is not one of the C standard.
func strftimeDirective(t time.Time, c byte) string {
	pad := func(n, width int) string {
		s := strconv.Itoa(n)
		for len(s) < width {
			s = "0" + s
		}
		return s
	}
	switch c {
	case 'Y':
		return strconv.Itoa(t.Year())
	case 'y':
		return pad(t.Year()%100, 2)
	case 'm':
		return pad(int(t.Month()), 2)
	case 'd':
		return pad(t.Day(), 2)
	case 'H':
		return pad(t.Hour(), 2)
	case 'I':
		return pad((t.Hour()+11)%12+1, 2)
	case 'M':
		return pad(t.Minute(), 2)
	case 'S':
		return pad(t.Second(), 2)
	case 'f':
		return pad(t.Nanosecond()/1000, 6)
	case 'j':
		return pad(t.YearDay(), 3)
	case 'w':
		return strconv.Itoa(int(t.Weekday()))
	case 'a':
		return t.Format("Mon")
	case 'A':
		return t.Format("Monday")
	case 'b':
		return t.Format("Jan")
	case 'B':
		return t.Format("January")
	case 'p':
		return t.Format("PM")
	case 'z':
		return t.Format("-0700")
	case 'Z':
		return t.Format("MST")
	case '%':
		return "%"
	}
	return "%" + string(c)
}

// FilePath returns the directory of a KindFilePath field: the result of
// PathFunc, or Path. Django's FilePathField.formfield calls a callable path
// the same way.
func (f *Field) FilePath() string {
	if f.PathFunc != nil {
		return f.PathFunc()
	}
	return f.Path
}
