package orm

import (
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
type FieldFile struct {
	// Name is the name of the file in the storage, "" for no file.
	Name string

	field   *Field
	pending *pendingFile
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
	ff.Name, ff.pending = "", nil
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
// FieldFile replaces the value.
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
	return nil
}

// BindFile returns ff bound to the file field f, so that its methods use
// the storage of f, as Django's FileDescriptor binds the value of the
// attribute. For a field that is no file field ff is returned unchanged.
func (f *Field) BindFile(ff FieldFile) FieldFile {
	if f.Kind == KindFile {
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
	if f.Kind != KindFile {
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
// to its field.
func commitFiles(m *Model, v reflect.Value, fields []*Field) error {
	for _, f := range fields {
		if f.Kind != KindFile || f.Index == nil {
			continue
		}
		ff, err := fileOf(f, v.Addr().Interface(), false)
		if err != nil {
			return err
		}
		if err := ff.commit(m, v.Addr().Interface()); err != nil {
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
