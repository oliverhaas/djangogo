package orm_test

import (
	"bytes"
	"context"
	"errors"
	"image"
	"image/png"
	"io"
	"reflect"
	"strings"
	"testing"

	"github.com/oliverhaas/djangogo/djangotest"
	"github.com/oliverhaas/djangogo/files"
	"github.com/oliverhaas/djangogo/orm"
)

// ifStorage is the temp_storage of Django's image field tests. It keeps the
// files in memory and counts the files it opens, where Django's
// TestImageFieldFile records was_opened.
var ifStorage = &ifCountingStorage{}

// ifCountingStorage is a storage that counts the files it opens.
type ifCountingStorage struct {
	files.Storage
	opened int
}

// Open counts the file and opens it.
func (s *ifCountingStorage) Open(name string) (io.ReadSeekCloser, error) {
	s.opened++
	return s.Storage.Open(name)
}

// ifNoRead is the storage of ifPersonNoReadImage.
var ifNoRead = &ifNoReadStorage{}

// ifNoReadStorage is Django's NoReadFileSystemStorage, in memory: a storage
// that does not read files.
type ifNoReadStorage struct{ files.Storage }

// Open fails, as NoReadFileSystemStorage.open does.
func (*ifNoReadStorage) Open(string) (io.ReadSeekCloser, error) {
	return nil, errors.New("This storage class does not support reading.") //nolint:revive,staticcheck // Django's message
}

// ifStorageMeta stores the files of the fields named names in ifStorage.
func ifStorageMeta(names ...string) orm.Meta {
	s := make(map[string]files.Storage, len(names))
	for _, name := range names {
		s[name] = ifStorage
	}
	return orm.Meta{Storage: s}
}

// ifPerson is Django's model_fields.Person: an image field without
// dimension fields.
type ifPerson struct {
	ID      int64
	Name    string        `orm:"max_length=50"`
	Mugshot orm.FieldFile `orm:"type=image;upload_to=tests"`
}

// Meta stores the files of Mugshot in ifStorage.
func (*ifPerson) Meta() orm.Meta { return ifStorageMeta("Mugshot") }

// ifAbstractPersonWithHeight is Django's AbstractPersonWithHeight: an
// abstract model with an image field and one dimension field.
type ifAbstractPersonWithHeight struct {
	Mugshot       orm.FieldFile `orm:"type=image;upload_to=tests;height_field=MugshotHeight"`
	MugshotHeight uint16
}

// Meta makes ifAbstractPersonWithHeight abstract and stores the files of
// Mugshot in ifStorage.
func (ifAbstractPersonWithHeight) Meta() orm.Meta {
	m := ifStorageMeta("Mugshot")
	m.Abstract = true
	return m
}

// ifPersonWithHeight is Django's PersonWithHeight, a concrete model of
// ifAbstractPersonWithHeight.
type ifPersonWithHeight struct {
	ID int64
	ifAbstractPersonWithHeight
	Name string `orm:"max_length=50"`
}

// ifPersonWithHeightAndWidth is Django's PersonWithHeightAndWidth: the
// dimension fields follow the image field. The embedded RelCache records
// the deferred fields of test_defer.
type ifPersonWithHeightAndWidth struct {
	orm.RelCache
	ID            int64
	Name          string        `orm:"max_length=50"`
	Mugshot       orm.FieldFile `orm:"type=image;upload_to=tests;height_field=MugshotHeight;width_field=MugshotWidth"`
	MugshotHeight uint16
	MugshotWidth  uint16
}

// Meta stores the files of Mugshot in ifStorage.
func (*ifPersonWithHeightAndWidth) Meta() orm.Meta { return ifStorageMeta("Mugshot") }

// ifPersonDimensionsFirst is Django's PersonDimensionsFirst: the dimension
// fields precede the image field.
type ifPersonDimensionsFirst struct {
	ID            int64
	Name          string `orm:"max_length=50"`
	MugshotHeight uint16
	MugshotWidth  uint16
	Mugshot       orm.FieldFile `orm:"type=image;upload_to=tests;height_field=MugshotHeight;width_field=MugshotWidth"`
}

// Meta stores the files of Mugshot in ifStorage.
func (*ifPersonDimensionsFirst) Meta() orm.Meta { return ifStorageMeta("Mugshot") }

// ifPersonTwoImages is Django's PersonTwoImages: two image fields, the
// second one nullable.
type ifPersonTwoImages struct {
	ID             int64
	Name           string `orm:"max_length=50"`
	MugshotHeight  uint16
	MugshotWidth   uint16
	Mugshot        orm.FieldFile  `orm:"type=image;upload_to=tests;height_field=MugshotHeight;width_field=MugshotWidth"`
	HeadshotHeight *uint16        `orm:"null;blank"`
	HeadshotWidth  *uint16        `orm:"null;blank"`
	Headshot       *orm.FieldFile `orm:"null;blank;type=image;upload_to=tests;height_field=HeadshotHeight;width_field=HeadshotWidth"`
}

// Meta stores the files of Mugshot and Headshot in ifStorage.
func (*ifPersonTwoImages) Meta() orm.Meta { return ifStorageMeta("Mugshot", "Headshot") }

// ifPersonNoReadImage is Django's PersonNoReadImage: an image field whose
// storage does not read files.
type ifPersonNoReadImage struct {
	ID            int64
	Mugshot       orm.FieldFile `orm:"type=image;upload_to=tests;width_field=MugshotWidth;height_field=MugshotHeight"`
	MugshotWidth  int
	MugshotHeight int
}

// Meta stores the files of Mugshot in ifNoRead.
func (*ifPersonNoReadImage) Meta() orm.Meta {
	return orm.Meta{Storage: map[string]files.Storage{"Mugshot": ifNoRead}}
}

// ifFixture is the state of Django's ImageFieldTestMixin.setUp: empty
// storages and the images 4x8.png and 8x4.png.
type ifFixture struct {
	png1, png2 []byte
	// plain makes the content a plain reader, where ImageFieldUsingFileTests
	// assigns a File instead of an ImageFile.
	plain bool
}

// ifSetUp is ImageFieldTestMixin.setUp. Django reads the images from files;
// the port draws them.
func ifSetUp(t *testing.T, plain bool) *ifFixture {
	t.Helper()
	ifStorage.Storage = &files.InMemoryStorage{}
	ifStorage.opened = 0
	ifNoRead.Storage = &files.InMemoryStorage{}
	return &ifFixture{png1: ifPNG(t, 4, 8), png2: ifPNG(t, 8, 4), plain: plain}
}

// ifPNG returns a PNG image of width by height pixels.
func ifPNG(t *testing.T, width, height int) []byte {
	t.Helper()
	var buf bytes.Buffer
	if err := png.Encode(&buf, image.NewGray(image.Rect(0, 0, width, height))); err != nil {
		t.Fatal(err)
	}
	return buf.Bytes()
}

// content returns new content of data under name.
func (fx *ifFixture) content(name string, data []byte) orm.FieldFile {
	var r io.Reader = bytes.NewReader(data)
	if fx.plain {
		r = struct{ io.Reader }{r}
	}
	return orm.FileContent(name, r)
}

// file1 is Django's self.file1, the 4x8 image.
func (fx *ifFixture) file1() orm.FieldFile { return fx.content("4x8.png", fx.png1) }

// file2 is Django's self.file2, the 8x4 image.
func (fx *ifFixture) file2() orm.FieldFile { return fx.content("8x4.png", fx.png2) }

// ifModel is a person model of the tests, the PersonModel of a Django test
// class, for tests that run with several models.
type ifModel struct {
	// class is the Django test class.
	class string
	// plain is ImageFieldUsingFileTests' File = File.
	plain bool
	// newPerson returns a new person with the name, where the model has one.
	newPerson func(name string) any
	// save saves the person p.
	save func(t *testing.T, db *orm.DB, p any)
	// reload returns the person p as loaded from the database.
	reload func(t *testing.T, db *orm.DB, p any) any
}

// ifModelOf returns the ifModel of the person model T.
func ifModelOf[T any](class string, plain bool) ifModel {
	return ifModel{
		class: class,
		plain: plain,
		newPerson: func(name string) any {
			p := new(T)
			if f := reflect.ValueOf(p).Elem().FieldByName("Name"); f.IsValid() {
				f.SetString(name)
			}
			return p
		},
		save: func(t *testing.T, db *orm.DB, p any) {
			t.Helper()
			if err := orm.Query[T](db).Save(context.Background(), p.(*T)); err != nil {
				t.Fatalf("Save: %v", err)
			}
		},
		reload: func(t *testing.T, db *orm.DB, p any) any {
			t.Helper()
			id := reflect.ValueOf(p).Elem().FieldByName("ID").Int()
			row := mustGet(t, orm.Query[T](db), "pk", id)
			return &row
		},
	}
}

// ifDimensionsModels returns the models of ImageFieldTwoDimensionsTests and
// of its subclasses, which run its tests with other models.
func ifDimensionsModels() []ifModel {
	return []ifModel{
		ifModelOf[ifPersonWithHeightAndWidth]("ImageFieldTwoDimensionsTests", false),
		ifModelOf[ifPerson]("ImageFieldNoDimensionsTests", false),
		ifModelOf[ifPersonWithHeight]("ImageFieldOneDimensionTests", false),
		ifModelOf[ifPersonDimensionsFirst]("ImageFieldDimensionsFirstTests", false),
		ifModelOf[ifPersonDimensionsFirst]("ImageFieldUsingFileTests", true),
	}
}

// ifEachDimensionsModel runs fn with each model of ifDimensionsModels and
// m, its registered model.
func ifEachDimensionsModel(t *testing.T, fn func(t *testing.T, pm ifModel, m *orm.Model, fx *ifFixture)) {
	for _, pm := range ifDimensionsModels() {
		t.Run(pm.class, func(t *testing.T) {
			m, err := orm.NewRegistry().RegisterApp("model_fields", pm.newPerson(""))
			if err != nil {
				t.Fatal(err)
			}
			fn(t, pm, m, ifSetUp(t, pm.plain))
		})
	}
}

// ifEachDimensionsModelDB is ifEachDimensionsModel on each database.
func ifEachDimensionsModelDB(t *testing.T, fn func(t *testing.T, db *orm.DB, pm ifModel, m *orm.Model, fx *ifFixture)) {
	for _, pm := range ifDimensionsModels() {
		t.Run(pm.class, func(t *testing.T) {
			djangotest.EachDB(t, []any{pm.newPerson("")}, func(t *testing.T, db *orm.DB) {
				m, ok := db.Registry().ModelOf(pm.newPerson(""))
				if !ok {
					t.Fatal("the person model is not registered")
				}
				fn(t, db, pm, m, ifSetUp(t, pm.plain))
			})
		})
	}
}

// ifModelOfDB returns the registered model of p.
func ifModelOfDB(t *testing.T, db *orm.DB, p any) *orm.Model {
	t.Helper()
	m, ok := db.Registry().ModelOf(p)
	if !ok {
		t.Fatalf("%T is not registered", p)
	}
	return m
}

// ifField returns the field name of m.
func ifField(t *testing.T, m *orm.Model, name string) *orm.Field {
	t.Helper()
	f, ok := m.FieldByName(name)
	if !ok {
		t.Fatalf("model %s has no field %s", m.Name(), name)
	}
	return f
}

// ifAssign assigns ff to the image field name of p: nil to a nullable field
// for a FieldFile without a name.
func ifAssign(p any, name string, ff orm.FieldFile) {
	fv := reflect.ValueOf(p).Elem().FieldByName(name)
	switch {
	case fv.Kind() != reflect.Pointer:
		fv.Set(reflect.ValueOf(ff))
	case ff.Name == "":
		fv.SetZero()
	default:
		fv.Set(reflect.ValueOf(&ff))
	}
}

// ifSet assigns ff to the image field name of p and updates its dimension
// fields, as Django's ImageFileDescriptor.__set__ does.
func ifSet(t *testing.T, m *orm.Model, p any, name string, ff orm.FieldFile) {
	t.Helper()
	ifAssign(p, name, ff)
	if err := ifField(t, m, name).UpdateDimensionFields(p, true); err != nil {
		t.Fatalf("UpdateDimensionFields: %v", err)
	}
}

// ifInit updates the dimension fields of the image fields of the new
// person p, as the post_init handler of Django's ImageField does.
func ifInit(t *testing.T, m *orm.Model, p any) {
	t.Helper()
	for _, name := range []string{"Mugshot", "Headshot"} {
		if f, ok := m.FieldByName(name); ok {
			if err := f.UpdateDimensionFields(p, false); err != nil {
				t.Fatalf("UpdateDimensionFields: %v", err)
			}
		}
	}
}

// ifCheckDimensions is Django's check_dimensions: the image of the image
// field name of p and the dimension fields of p named after it, where p has
// them, have the width and height; 0 stands for None.
func ifCheckDimensions(t *testing.T, m *orm.Model, p any, width, height int, name string) {
	t.Helper()
	ff, err := m.File(p, name)
	if err != nil {
		t.Fatal(err)
	}
	if width == 0 && height == 0 {
		if _, err := ff.Width(); err == nil {
			t.Errorf("%s.Width(): no error for no file", name)
		}
		if _, err := ff.Height(); err == nil {
			t.Errorf("%s.Height(): no error for no file", name)
		}
	} else {
		w, err := ff.Width()
		if err != nil {
			t.Fatalf("%s.Width(): %v", name, err)
		}
		h, err := ff.Height()
		if err != nil {
			t.Fatalf("%s.Height(): %v", name, err)
		}
		if w != width || h != height {
			t.Errorf("%s: size %dx%d, want %dx%d", name, w, h, width, height)
		}
	}
	v := reflect.ValueOf(p).Elem()
	for _, d := range []struct {
		suffix string
		want   int
	}{{"Width", width}, {"Height", height}} {
		fv := v.FieldByName(name + d.suffix)
		if !fv.IsValid() {
			continue
		}
		got := 0
		if fv.Kind() == reflect.Pointer {
			if fv.IsNil() {
				fv = reflect.Value{}
			} else {
				fv = fv.Elem()
			}
		}
		if fv.IsValid() {
			got = int(fv.Convert(reflect.TypeFor[int64]()).Int())
		}
		if got != d.want {
			t.Errorf("%s%s = %d, want %d", name, d.suffix, got, d.want)
		}
	}
}

// Django also checks that equal files hash alike; a Go FieldFile has no
// hash.
//
// Ported from Django: tests/model_fields/test_imagefield.py::ImageFieldTests.test_equal_notequal_hash
func TestImageFieldEqualNotequalHash(t *testing.T) {
	djangotest.EachDB(t, []any{&ifPersonWithHeightAndWidth{}}, func(t *testing.T, db *orm.DB) {
		fx := ifSetUp(t, false)
		p1 := create(t, db, &ifPersonWithHeightAndWidth{Name: "Joe", Mugshot: fx.content("mug", fx.png1)})
		p2 := create(t, db, &ifPersonWithHeightAndWidth{Name: "Bob", Mugshot: fx.content("mug", fx.png2)})
		djangotest.AssertEqual(t, p1.Mugshot.Name == p2.Mugshot.Name, false)

		p1DB := mustGet(t, orm.Query[ifPersonWithHeightAndWidth](db), "name", "Joe")
		djangotest.AssertEqual(t, p1DB.Mugshot.Name == p2.Mugshot.Name, false)
		djangotest.AssertEqual(t, p1DB.Mugshot.Name, p1.Mugshot.Name)
	})
}

// Django moves the file away; the in-memory storage has no paths, so the
// port deletes it.
//
// Ported from Django: tests/model_fields/test_imagefield.py::ImageFieldTests.test_instantiate_missing
func TestImageFieldInstantiateMissing(t *testing.T) {
	djangotest.EachDB(t, []any{&ifPersonWithHeightAndWidth{}}, func(t *testing.T, db *orm.DB) {
		fx := ifSetUp(t, false)
		create(t, db, &ifPersonWithHeightAndWidth{Name: "Joan", Mugshot: fx.content("shot", fx.png1)})
		p := mustGet(t, orm.Query[ifPersonWithHeightAndWidth](db), "name", "Joan")
		if err := ifStorage.Delete(p.Mugshot.Name); err != nil {
			t.Fatal(err)
		}
		mustGet(t, orm.Query[ifPersonWithHeightAndWidth](db), "name", "Joan")
	})
}

// Ported from Django: tests/model_fields/test_imagefield.py::ImageFieldTests.test_delete_when_missing
func TestImageFieldDeleteWhenMissing(t *testing.T) {
	djangotest.EachDB(t, []any{&ifPersonWithHeightAndWidth{}}, func(t *testing.T, db *orm.DB) {
		fx := ifSetUp(t, false)
		p := create(t, db, &ifPersonWithHeightAndWidth{Name: "Fred", Mugshot: fx.content("shot", fx.png1)})
		if err := ifStorage.Delete(p.Mugshot.Name); err != nil {
			t.Fatal(err)
		}
		if _, err := orm.Query[ifPersonWithHeightAndWidth](db).Filter("pk", p.ID).Delete(context.Background()); err != nil {
			t.Fatalf("Delete: %v", err)
		}
	})
}

// Django checks that the file stays closed; a Go FieldFile holds no open
// file, so the port checks that Size does not open the file.
//
// Ported from Django: tests/model_fields/test_imagefield.py::ImageFieldTests.test_size_method
func TestImageFieldSizeMethod(t *testing.T) {
	djangotest.EachDB(t, []any{&ifPersonWithHeightAndWidth{}}, func(t *testing.T, db *orm.DB) {
		fx := ifSetUp(t, false)
		create(t, db, &ifPersonWithHeightAndWidth{Name: "Joan", Mugshot: fx.content("shot", fx.png1)})
		p := mustGet(t, orm.Query[ifPersonWithHeightAndWidth](db), "name", "Joan")
		opened := ifStorage.opened
		size, err := p.Mugshot.Size()
		if err != nil {
			t.Fatal(err)
		}
		djangotest.AssertEqual(t, size, int64(len(fx.png1)))
		djangotest.AssertEqual(t, ifStorage.opened, opened)
	})
}

// No Go counterpart: tests/model_fields/test_imagefield.py::ImageFieldTests.test_pickle
// pickles a model instance and its ImageFieldFile.

// Django also checks that reading the name runs no query; reading a Go
// struct field runs none.
//
// Ported from Django: tests/model_fields/test_imagefield.py::ImageFieldTests.test_defer
func TestImageFieldDefer(t *testing.T) {
	djangotest.EachDB(t, []any{&ifPersonWithHeightAndWidth{}}, func(t *testing.T, db *orm.DB) {
		fx := ifSetUp(t, false)
		create(t, db, &ifPersonWithHeightAndWidth{Name: "Joe", Mugshot: fx.file1()})
		var qs []ifPersonWithHeightAndWidth
		djangotest.AssertNumQueries(t, db, 1, func() {
			qs = mustAll(t, orm.Query[ifPersonWithHeightAndWidth](db).Defer("mugshot"))
		})
		djangotest.AssertEqual(t, qs[0].Name, "Joe")
	})
}

// Go has no post_init hook; the port updates the dimension fields of the
// new person as Django's post_init handler does.
//
// Ported from Django: tests/model_fields/test_imagefield.py::ImageFieldTwoDimensionsTests.test_constructor
// Ported from Django: tests/model_fields/test_imagefield.py::ImageFieldNoDimensionsTests.test_constructor
// Ported from Django: tests/model_fields/test_imagefield.py::ImageFieldOneDimensionTests.test_constructor
// Ported from Django: tests/model_fields/test_imagefield.py::ImageFieldDimensionsFirstTests.test_constructor
// Ported from Django: tests/model_fields/test_imagefield.py::ImageFieldUsingFileTests.test_constructor
func TestImageFieldTwoDimensionsConstructor(t *testing.T) {
	ifEachDimensionsModelDB(t, func(t *testing.T, db *orm.DB, pm ifModel, m *orm.Model, fx *ifFixture) {
		p := pm.newPerson("Joe")
		ifAssign(p, "Mugshot", fx.file1())
		ifInit(t, m, p)
		ifCheckDimensions(t, m, p, 4, 8, "Mugshot")
		pm.save(t, db, p)
		ifCheckDimensions(t, m, p, 4, 8, "Mugshot")
	})
}

// Django also checks the class of the file; a Go image field holds an
// orm.FieldFile.
//
// Ported from Django: tests/model_fields/test_imagefield.py::ImageFieldTwoDimensionsTests.test_image_after_constructor
// Ported from Django: tests/model_fields/test_imagefield.py::ImageFieldNoDimensionsTests.test_image_after_constructor
// Ported from Django: tests/model_fields/test_imagefield.py::ImageFieldOneDimensionTests.test_image_after_constructor
// Ported from Django: tests/model_fields/test_imagefield.py::ImageFieldDimensionsFirstTests.test_image_after_constructor
// Ported from Django: tests/model_fields/test_imagefield.py::ImageFieldUsingFileTests.test_image_after_constructor
func TestImageFieldTwoDimensionsImageAfterConstructor(t *testing.T) {
	ifEachDimensionsModel(t, func(t *testing.T, pm ifModel, m *orm.Model, fx *ifFixture) {
		p := pm.newPerson("Joe")
		ff, err := m.File(p, "Mugshot")
		if err != nil {
			t.Fatal(err)
		}
		djangotest.AssertEqual(t, ff.IsZero(), true)

		p = pm.newPerson("Joe")
		ifSet(t, m, p, "Mugshot", fx.file1())
		ifCheckDimensions(t, m, p, 4, 8, "Mugshot")
	})
}

// Ported from Django: tests/model_fields/test_imagefield.py::ImageFieldTwoDimensionsTests.test_create
// Ported from Django: tests/model_fields/test_imagefield.py::ImageFieldNoDimensionsTests.test_create
// Ported from Django: tests/model_fields/test_imagefield.py::ImageFieldOneDimensionTests.test_create
// Ported from Django: tests/model_fields/test_imagefield.py::ImageFieldDimensionsFirstTests.test_create
// Ported from Django: tests/model_fields/test_imagefield.py::ImageFieldUsingFileTests.test_create
func TestImageFieldTwoDimensionsCreate(t *testing.T) {
	ifEachDimensionsModelDB(t, func(t *testing.T, db *orm.DB, pm ifModel, m *orm.Model, fx *ifFixture) {
		p := pm.newPerson("Joe")
		ifAssign(p, "Mugshot", fx.file1())
		pm.save(t, db, p)
		ifCheckDimensions(t, m, p, 4, 8, "Mugshot")
	})
}

// Django also checks the class of the file; a Go image field holds an
// orm.FieldFile.
//
// Ported from Django: tests/model_fields/test_imagefield.py::ImageFieldTwoDimensionsTests.test_default_value
// Ported from Django: tests/model_fields/test_imagefield.py::ImageFieldNoDimensionsTests.test_default_value
// Ported from Django: tests/model_fields/test_imagefield.py::ImageFieldOneDimensionTests.test_default_value
// Ported from Django: tests/model_fields/test_imagefield.py::ImageFieldDimensionsFirstTests.test_default_value
// Ported from Django: tests/model_fields/test_imagefield.py::ImageFieldUsingFileTests.test_default_value
func TestImageFieldTwoDimensionsDefaultValue(t *testing.T) {
	ifEachDimensionsModel(t, func(t *testing.T, pm ifModel, m *orm.Model, _ *ifFixture) {
		ff, err := m.File(pm.newPerson(""), "Mugshot")
		if err != nil {
			t.Fatal(err)
		}
		djangotest.AssertEqual(t, ff.IsZero(), true)
	})
}

// Ported from Django: tests/model_fields/test_imagefield.py::ImageFieldTwoDimensionsTests.test_assignment_to_None
// Ported from Django: tests/model_fields/test_imagefield.py::ImageFieldNoDimensionsTests.test_assignment_to_None
// Ported from Django: tests/model_fields/test_imagefield.py::ImageFieldOneDimensionTests.test_assignment_to_None
// Ported from Django: tests/model_fields/test_imagefield.py::ImageFieldDimensionsFirstTests.test_assignment_to_None
// Ported from Django: tests/model_fields/test_imagefield.py::ImageFieldUsingFileTests.test_assignment_to_None
func TestImageFieldTwoDimensionsAssignmentToNone(t *testing.T) {
	ifEachDimensionsModel(t, func(t *testing.T, pm ifModel, m *orm.Model, fx *ifFixture) {
		p := pm.newPerson("Joe")
		ifAssign(p, "Mugshot", fx.file1())
		ifInit(t, m, p)
		ifCheckDimensions(t, m, p, 4, 8, "Mugshot")

		ifSet(t, m, p, "Mugshot", orm.FieldFile{})
		ifCheckDimensions(t, m, p, 0, 0, "Mugshot")

		ifSet(t, m, p, "Mugshot", fx.file2())
		ifCheckDimensions(t, m, p, 8, 4, "Mugshot")
	})
}

// Django's FieldFile.save stores the file and saves the object; the port
// assigns the content and saves the object. Django's delete assigns the
// cleared name, which updates the dimension fields; the port updates them
// after FieldFile.Delete.
//
// Ported from Django: tests/model_fields/test_imagefield.py::ImageFieldTwoDimensionsTests.test_field_save_and_delete_methods
// Ported from Django: tests/model_fields/test_imagefield.py::ImageFieldNoDimensionsTests.test_field_save_and_delete_methods
// Ported from Django: tests/model_fields/test_imagefield.py::ImageFieldOneDimensionTests.test_field_save_and_delete_methods
// Ported from Django: tests/model_fields/test_imagefield.py::ImageFieldDimensionsFirstTests.test_field_save_and_delete_methods
// Ported from Django: tests/model_fields/test_imagefield.py::ImageFieldUsingFileTests.test_field_save_and_delete_methods
func TestImageFieldTwoDimensionsFieldSaveAndDeleteMethods(t *testing.T) {
	ifEachDimensionsModelDB(t, func(t *testing.T, db *orm.DB, pm ifModel, m *orm.Model, fx *ifFixture) {
		p := pm.newPerson("Joe")
		ifAssign(p, "Mugshot", fx.content("mug", fx.png1))
		pm.save(t, db, p)
		ifCheckDimensions(t, m, p, 4, 8, "Mugshot")

		// A new file updates the dimensions.
		ifAssign(p, "Mugshot", fx.content("mug", fx.png2))
		pm.save(t, db, p)
		ifCheckDimensions(t, m, p, 8, 4, "Mugshot")

		// The delete clears the field and the dimensions.
		ff, err := m.File(p, "Mugshot")
		if err != nil {
			t.Fatal(err)
		}
		if err := ff.Delete(); err != nil {
			t.Fatal(err)
		}
		djangotest.AssertEqual(t, ff.Name, "")
		if err := ifField(t, m, "Mugshot").UpdateDimensionFields(p, true); err != nil {
			t.Fatal(err)
		}
		ifCheckDimensions(t, m, p, 0, 0, "Mugshot")
	})
}

// Django's TestImageFieldFile records whether the file was opened; the port
// counts the files that the storage opens. Go reads the size of new content
// from the content, so the port does not check that the assignment opens
// the file.
//
// Ported from Django: tests/model_fields/test_imagefield.py::ImageFieldTwoDimensionsTests.test_dimensions
// Ported from Django: tests/model_fields/test_imagefield.py::ImageFieldNoDimensionsTests.test_dimensions
// Ported from Django: tests/model_fields/test_imagefield.py::ImageFieldOneDimensionTests.test_dimensions
// Ported from Django: tests/model_fields/test_imagefield.py::ImageFieldDimensionsFirstTests.test_dimensions
// Ported from Django: tests/model_fields/test_imagefield.py::ImageFieldUsingFileTests.test_dimensions
func TestImageFieldTwoDimensionsDimensions(t *testing.T) {
	ifEachDimensionsModelDB(t, func(t *testing.T, db *orm.DB, pm ifModel, m *orm.Model, fx *ifFixture) {
		p := pm.newPerson("Joe")
		ifAssign(p, "Mugshot", fx.content("mug", fx.png1))
		pm.save(t, db, p)
		ifCheckDimensions(t, m, p, 4, 8, "Mugshot")

		// Bug 11084: loading the object does not read the file.
		opened := ifStorage.opened
		p = pm.reload(t, db, p)
		djangotest.AssertEqual(t, ifStorage.opened, opened)
		ifCheckDimensions(t, m, p, 4, 8, "Mugshot")
		djangotest.AssertEqual(t, ifStorage.opened, opened+1)
		// The dimensions are cached now.
		ifCheckDimensions(t, m, p, 4, 8, "Mugshot")
		djangotest.AssertEqual(t, ifStorage.opened, opened+1)

		// A new image updates the dimensions.
		ifSet(t, m, p, "Mugshot", fx.file2())
		ifCheckDimensions(t, m, p, 8, 4, "Mugshot")
	})
}

// No Go counterpart: tests/model_fields/test_imagefield.py::ImageFieldNoDimensionsTests.test_post_init_not_connected
// checks that a model without dimension fields connects no post_init
// handler; Go has no post_init hook.

// No Go counterpart: tests/model_fields/test_imagefield.py::ImageFieldNoDimensionsTests.test_save_does_not_close_file
// checks the position of the open file object of a FieldFile, which a Go
// FieldFile does not hold.

// Ported from Django: tests/model_fields/test_imagefield.py::TwoImageFieldTests.test_constructor
func TestTwoImageFieldConstructor(t *testing.T) {
	djangotest.EachDB(t, []any{&ifPersonTwoImages{}}, func(t *testing.T, db *orm.DB) {
		fx := ifSetUp(t, false)
		head := fx.file2()
		p := &ifPersonTwoImages{Mugshot: fx.file1(), Headshot: &head}
		m := ifModelOfDB(t, db, p)
		ifInit(t, m, p)
		ifCheckDimensions(t, m, p, 4, 8, "Mugshot")
		ifCheckDimensions(t, m, p, 8, 4, "Headshot")
		create(t, db, p)
		ifCheckDimensions(t, m, p, 4, 8, "Mugshot")
		ifCheckDimensions(t, m, p, 8, 4, "Headshot")
	})
}

// Ported from Django: tests/model_fields/test_imagefield.py::TwoImageFieldTests.test_create
func TestTwoImageFieldCreate(t *testing.T) {
	djangotest.EachDB(t, []any{&ifPersonTwoImages{}}, func(t *testing.T, db *orm.DB) {
		fx := ifSetUp(t, false)
		head := fx.file2()
		p := create(t, db, &ifPersonTwoImages{Mugshot: fx.file1(), Headshot: &head})
		m := ifModelOfDB(t, db, p)
		ifCheckDimensions(t, m, p, 4, 8, "Mugshot")
		ifCheckDimensions(t, m, p, 8, 4, "Headshot")
	})
}

// Ported from Django: tests/model_fields/test_imagefield.py::TwoImageFieldTests.test_assignment
func TestTwoImageFieldAssignment(t *testing.T) {
	fx := ifSetUp(t, false)
	m, err := orm.NewRegistry().RegisterApp("model_fields", &ifPersonTwoImages{})
	if err != nil {
		t.Fatal(err)
	}
	p := &ifPersonTwoImages{}
	ifCheckDimensions(t, m, p, 0, 0, "Mugshot")
	ifCheckDimensions(t, m, p, 0, 0, "Headshot")

	ifSet(t, m, p, "Mugshot", fx.file1())
	ifCheckDimensions(t, m, p, 4, 8, "Mugshot")
	ifCheckDimensions(t, m, p, 0, 0, "Headshot")
	ifSet(t, m, p, "Headshot", fx.file2())
	ifCheckDimensions(t, m, p, 4, 8, "Mugshot")
	ifCheckDimensions(t, m, p, 8, 4, "Headshot")

	// Clear the image fields one at a time.
	ifSet(t, m, p, "Mugshot", orm.FieldFile{})
	ifCheckDimensions(t, m, p, 0, 0, "Mugshot")
	ifCheckDimensions(t, m, p, 8, 4, "Headshot")
	ifSet(t, m, p, "Headshot", orm.FieldFile{})
	ifCheckDimensions(t, m, p, 0, 0, "Mugshot")
	ifCheckDimensions(t, m, p, 0, 0, "Headshot")
	djangotest.AssertEqual(t, p.HeadshotWidth == nil && p.HeadshotHeight == nil, true)
}

// Django's FieldFile.save stores the file and saves the object; the port
// assigns the content and saves the object. Django's delete assigns the
// cleared name, which updates the dimension fields; the port saves the
// object or updates them after FieldFile.Delete.
//
// Ported from Django: tests/model_fields/test_imagefield.py::TwoImageFieldTests.test_field_save_and_delete_methods
func TestTwoImageFieldFieldSaveAndDeleteMethods(t *testing.T) {
	djangotest.EachDB(t, []any{&ifPersonTwoImages{}}, func(t *testing.T, db *orm.DB) {
		ctx := context.Background()
		fx := ifSetUp(t, false)
		p := &ifPersonTwoImages{Name: "Joe", Mugshot: fx.content("mug", fx.png1)}
		m := ifModelOfDB(t, db, p)
		if err := orm.Query[ifPersonTwoImages](db).Save(ctx, p); err != nil {
			t.Fatal(err)
		}
		ifCheckDimensions(t, m, p, 4, 8, "Mugshot")
		ifCheckDimensions(t, m, p, 0, 0, "Headshot")
		head := fx.content("head", fx.png2)
		p.Headshot = &head
		if err := orm.Query[ifPersonTwoImages](db).Save(ctx, p); err != nil {
			t.Fatal(err)
		}
		ifCheckDimensions(t, m, p, 4, 8, "Mugshot")
		ifCheckDimensions(t, m, p, 8, 4, "Headshot")

		// The save after the delete of the image field with nullable
		// dimension fields clears them while the other field keeps its image.
		if err := p.Headshot.Delete(); err != nil {
			t.Fatal(err)
		}
		if err := orm.Query[ifPersonTwoImages](db).Save(ctx, p); err != nil {
			t.Fatal(err)
		}
		ifCheckDimensions(t, m, p, 4, 8, "Mugshot")
		ifCheckDimensions(t, m, p, 0, 0, "Headshot")
		if err := p.Mugshot.Delete(); err != nil {
			t.Fatal(err)
		}
		if err := ifField(t, m, "Mugshot").UpdateDimensionFields(p, true); err != nil {
			t.Fatal(err)
		}
		ifCheckDimensions(t, m, p, 0, 0, "Mugshot")
		ifCheckDimensions(t, m, p, 0, 0, "Headshot")
	})
}

// Django's TestImageFieldFile records whether the file was opened; the port
// counts the files that the storage opens. Go reads the size of new content
// from the content, so the port does not check that the assignment opens
// the files.
//
// Ported from Django: tests/model_fields/test_imagefield.py::TwoImageFieldTests.test_dimensions
func TestTwoImageFieldDimensions(t *testing.T) {
	djangotest.EachDB(t, []any{&ifPersonTwoImages{}}, func(t *testing.T, db *orm.DB) {
		fx := ifSetUp(t, false)
		head := fx.content("head", fx.png2)
		p := create(t, db, &ifPersonTwoImages{Name: "Joe", Mugshot: fx.content("mug", fx.png1), Headshot: &head})
		m := ifModelOfDB(t, db, p)
		ifCheckDimensions(t, m, p, 4, 8, "Mugshot")
		ifCheckDimensions(t, m, p, 8, 4, "Headshot")

		// Bug 11084: loading the object does not read the files.
		opened := ifStorage.opened
		loaded := mustGet(t, orm.Query[ifPersonTwoImages](db), "name", "Joe")
		p = &loaded
		djangotest.AssertEqual(t, ifStorage.opened, opened)
		ifCheckDimensions(t, m, p, 4, 8, "Mugshot")
		ifCheckDimensions(t, m, p, 8, 4, "Headshot")
		djangotest.AssertEqual(t, ifStorage.opened, opened+2)
		// The dimensions are cached now.
		ifCheckDimensions(t, m, p, 4, 8, "Mugshot")
		ifCheckDimensions(t, m, p, 8, 4, "Headshot")
		djangotest.AssertEqual(t, ifStorage.opened, opened+2)

		// New images update the dimensions.
		ifSet(t, m, p, "Mugshot", fx.file2())
		ifSet(t, m, p, "Headshot", fx.file1())
		ifCheckDimensions(t, m, p, 8, 4, "Mugshot")
		ifCheckDimensions(t, m, p, 4, 8, "Headshot")
	})
}

// Django's FieldFile.save stores the file and saves the object; the port
// assigns the content and saves the object.
//
// Ported from Django: tests/model_fields/test_imagefield.py::NoReadTests.test_width_height_correct_name_mangling_correct
func TestImageFieldNoReadWidthHeightCorrectNameManglingCorrect(t *testing.T) {
	djangotest.EachDB(t, []any{&ifPersonNoReadImage{}}, func(t *testing.T, db *orm.DB) {
		ctx := context.Background()
		fx := ifSetUp(t, false)
		instance1 := &ifPersonNoReadImage{Mugshot: fx.content("mug", fx.png1)}
		if err := orm.Query[ifPersonNoReadImage](db).Save(ctx, instance1); err != nil {
			t.Fatal(err)
		}
		djangotest.AssertEqual(t, instance1.MugshotWidth, 4)
		djangotest.AssertEqual(t, instance1.MugshotHeight, 8)

		if err := orm.Query[ifPersonNoReadImage](db).Save(ctx, instance1); err != nil {
			t.Fatal(err)
		}
		djangotest.AssertEqual(t, instance1.MugshotWidth, 4)
		djangotest.AssertEqual(t, instance1.MugshotHeight, 8)

		instance2 := &ifPersonNoReadImage{Mugshot: fx.content("mug", fx.png1)}
		if err := orm.Query[ifPersonNoReadImage](db).Save(ctx, instance2); err != nil {
			t.Fatal(err)
		}
		if err := orm.Query[ifPersonNoReadImage](db).Save(ctx, instance2); err != nil {
			t.Fatal(err)
		}
		djangotest.AssertEqual(t, instance1.Mugshot.Name != instance2.Mugshot.Name, true)
		djangotest.AssertEqual(t, instance1.MugshotWidth, instance2.MugshotWidth)
		djangotest.AssertEqual(t, instance1.MugshotHeight, instance2.MugshotHeight)
	})
}

// No Django test exists: get_image_dimensions gives (None, None) for
// content that Pillow does not read, so the save clears the dimension
// fields.
func TestImageFieldContentThatIsNoImage(t *testing.T) {
	djangotest.EachDB(t, []any{&ifPersonTwoImages{}}, func(t *testing.T, db *orm.DB) {
		ifSetUp(t, false)
		text := orm.FileContent("notes.txt", strings.NewReader("no image"))
		w, h := uint16(3), uint16(5)
		p := create(t, db, &ifPersonTwoImages{Headshot: &text, HeadshotWidth: &w, HeadshotHeight: &h})
		djangotest.AssertEqual(t, p.HeadshotWidth == nil && p.HeadshotHeight == nil, true)
		if _, err := p.Headshot.Width(); err == nil {
			t.Error("Width(): no error for content that is no image")
		}
	})
}

// No Django test exists: Django sets any attribute that width_field and
// height_field name; Go reports a name of no field at registration, and
// the options on a field that is no image field.
func TestImageFieldDimensionFieldOptions(t *testing.T) {
	type missing struct {
		ID      int64
		Mugshot orm.FieldFile `orm:"type=image;width_field=Missing"`
	}
	_, err := orm.NewRegistry().RegisterApp("model_fields", &missing{})
	if err == nil || !strings.Contains(err.Error(), `width_field "Missing" names no field of the model`) {
		t.Errorf("RegisterApp: %v, want an error about width_field", err)
	}
	type noImage struct {
		ID      int64
		Doc     orm.FieldFile `orm:"height_field=DocHeight"`
		DocSize int
	}
	_, err = orm.NewRegistry().RegisterApp("model_fields", &noImage{})
	if err == nil || !strings.Contains(err.Error(), "only valid for image fields") {
		t.Errorf("RegisterApp: %v, want an error about image fields", err)
	}
}
