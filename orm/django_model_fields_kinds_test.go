package orm_test

import (
	"bytes"
	"context"
	"errors"
	"math"
	"strings"
	"testing"
	"time"

	"github.com/oliverhaas/djangogo/djangotest"
	"github.com/oliverhaas/djangogo/orm"
)

// mfEvent is the Go counterpart of Django's Event(models.TextChoices) of
// test_assignment_from_choice_enum: a named string type with constants.
type mfEvent string

// The values of Django's Event choices.
const (
	mfEventC mfEvent = "Carnival!"
	mfEventF mfEvent = "Festival!"
)

// mfEventPost is Django's model_fields Post with fields of the named string
// type mfEvent.
type mfEventPost struct {
	ID    int64
	Title mfEvent `orm:"max_length=100"`
	Body  mfEvent `orm:"type=text"`
}

// Ported from Django: tests/model_fields/test_charfield.py::TestCharField.test_assignment_from_choice_enum
func TestCharFieldAssignmentFromChoiceEnum(t *testing.T) {
	djangotest.EachDB(t, []any{&mfEventPost{}}, func(t *testing.T, db *orm.DB) {
		ctx := context.Background()
		p1 := mfEventPost{Title: mfEventC, Body: mfEventF}
		djangotest.AssertEqual(t, orm.Query[mfEventPost](db).Create(ctx, &p1), nil)
		djangotest.AssertEqual(t, orm.Query[mfEventPost](db).RefreshFromDB(ctx, &p1), nil)
		djangotest.AssertEqual(t, string(p1.Title), "Carnival!")
		djangotest.AssertEqual(t, string(p1.Body), "Festival!")
		djangotest.AssertEqual(t, p1.Title, mfEventC)
		djangotest.AssertEqual(t, p1.Body, mfEventF)
		p2, err := orm.Query[mfEventPost](db).Get(ctx, "title", "Carnival!")
		djangotest.AssertEqual(t, err, nil)
		djangotest.AssertEqual(t, p2, p1)
		djangotest.AssertEqual(t, p2.Title, mfEventC)
	})
}

// mfLetter is the Go counterpart of Django's Choices(models.TextChoices) of
// ValidationTests: a named string type whose constants are the choices.
type mfLetter string

// mfLetterC is the one value of Django's Choices.
const mfLetterC mfLetter = "c"

// mfEnumChoices has the field models.CharField(choices=Choices, max_length=1).
type mfEnumChoices struct {
	ID    int64
	Field mfLetter `orm:"max_length=1"`
}

// Meta gives Field the choices of mfLetter.
func (mfEnumChoices) Meta() orm.Meta {
	return orm.Meta{Choices: map[string][]orm.Choice{"Field": {orm.ChoiceOf(mfLetterC, "C")}}}
}

// Go has no TextChoices; the choices list the constants of a named string
// type.
//
// Ported from Django: tests/model_fields/test_charfield.py::ValidationTests.test_enum_choices_cleans_valid_string
func TestCharFieldEnumChoicesCleansValidString(t *testing.T) {
	got, err := mfField(t, &mfEnumChoices{}, "Field").Clean("c", nil)
	djangotest.AssertEqual(t, err, nil)
	djangotest.AssertEqual(t, got, any("c"))
}

// Ported from Django: tests/model_fields/test_charfield.py::ValidationTests.test_enum_choices_invalid_input
func TestCharFieldEnumChoicesInvalidInput(t *testing.T) {
	_, err := mfField(t, &mfEnumChoices{}, "Field").Clean("a", nil)
	assertErrorContains(t, err, "Value 'a' is not a valid choice.")
}

// Ported from Django: tests/model_fields/test_textfield.py::TextFieldTests.test_to_python
func TestTextFieldToPython(t *testing.T) {
	got, err := mfField(t, &charTextPost{}, "Body").ToPython(1)
	djangotest.AssertEqual(t, err, nil)
	djangotest.AssertEqual(t, got, any("1"))
}

// No Go counterpart: tests/model_fields/test_autofield.py::AutoFieldInheritanceTests.test_isinstance_of_autofield
// and tests/model_fields/test_autofield.py::AutoFieldInheritanceTests.test_issubclass_of_autofield check the Python class hierarchy of
// AutoField, BigAutoField and SmallAutoField; a Go field has a Kind.

// No Go counterpart: tests/model_fields/test_autofield.py::AutoFieldTests and
// SmallAutoFieldTests run the integer field tests on an AutoField and a
// SmallAutoField; orm.KindAuto, Django's BigAutoField, is the only auto field.

// mfBigAutoModel is Django's model_fields.BigAutoModel.
type mfBigAutoModel struct {
	Value int64 `orm:"pk"`
}

// Go: the other integer field tests of BigAutoFieldTests check the range
// validators, which the int64 range of a BigAutoField leaves out.
//
// Ported from Django: tests/model_fields/test_autofield.py::BigAutoFieldTests.test_backend_range_save
func TestBigAutoFieldBackendRangeSave(t *testing.T) {
	djangotest.EachDB(t, []any{&mfBigAutoModel{}}, func(t *testing.T, db *orm.DB) {
		ctx := context.Background()
		for _, c := range []struct {
			value  int64
			lookup string
		}{{math.MinInt64, "value__lte"}, {math.MaxInt64, "value__gte"}} {
			inst := mfBigAutoModel{Value: c.value}
			djangotest.AssertEqual(t, orm.FullClean(ctx, db, &inst), nil)
			djangotest.AssertEqual(t, orm.Query[mfBigAutoModel](db).Create(ctx, &inst), nil)
			rows := mustAll(t, orm.Query[mfBigAutoModel](db).Filter(c.lookup, c.value))
			djangotest.AssertEqual(t, len(rows), 1)
			djangotest.AssertEqual(t, rows[0].Value, c.value)
		}
	})
}

// Ported from Django: tests/model_fields/test_binaryfield.py::BinaryFieldTests.test_max_length
func TestBinaryFieldMaxLength(t *testing.T) {
	djangotest.EachDB(t, []any{&dataModel{}}, func(t *testing.T, db *orm.DB) {
		binaryData := []byte{0x00, 0x46, 0xfe}
		dm := dataModel{ShortData: bytes.Repeat(binaryData, 4)}
		var ve *orm.ValidationError
		if err := orm.FullClean(context.Background(), db, &dm); !errors.As(err, &ve) {
			t.Fatalf("FullClean = %v, want *ValidationError", err)
		}
	})
}

// No Go counterpart: tests/model_fields/test_binaryfield.py::BinaryFieldTests.test_filter_bytearray
// and tests/model_fields/test_binaryfield.py::BinaryFieldTests.test_filter_memoryview filter with Python's bytearray and memoryview;
// Go has only []byte, which TestBinaryField filters with.

// Ported from Django: tests/model_fields/test_durationfield.py::TestValidation.test_invalid_string
func TestDurationFieldInvalidString(t *testing.T) {
	_, err := mfField(t, &durationModel{}, "Field").Clean("not a datetime", nil)
	var ve *orm.ValidationError
	if !errors.As(err, &ve) {
		t.Fatalf("Clean = %v, want *ValidationError", err)
	}
	djangotest.AssertEqual(t, ve.Code, "invalid")
	djangotest.AssertEqual(t, ve.Messages(), []string{
		"“not a datetime” value has an invalid format. It must be in [DD] [[HH:]MM:]ss[.uuuuuu] format.",
	})
}

// Ported from Django: tests/model_fields/test_datetimefield.py::DateTimeFieldTests.test_datetimefield_to_python_microseconds
func TestDateTimeFieldToPythonMicroseconds(t *testing.T) {
	f := mfField(t, &dateTimeAllModel{}, "DT")
	for _, c := range []struct {
		value string
		want  time.Time
	}{
		{"2001-01-02 03:04:05.000006", time.Date(2001, 1, 2, 3, 4, 5, 6000, time.UTC)},
		{"2001-01-02 03:04:05.999999", time.Date(2001, 1, 2, 3, 4, 5, 999999000, time.UTC)},
	} {
		got, err := f.ToPython(c.value)
		djangotest.AssertEqual(t, err, nil)
		if gt, ok := got.(time.Time); !ok || !gt.Equal(c.want) {
			t.Errorf("ToPython(%q) = %#v, want %v", c.value, got, c.want)
		}
	}
}

// Ported from Django: tests/model_fields/test_datetimefield.py::DateTimeFieldTests.test_datefield_cleans_date
func TestDateFieldCleansDate(t *testing.T) {
	got, err := mfField(t, &dateTimeAllModel{}, "D").Clean("2008-10-10", nil)
	djangotest.AssertEqual(t, err, nil)
	djangotest.AssertEqual(t, got, any(orm.NewDate(2008, time.October, 10)))
}

// No Go counterpart: tests/model_fields/test_manytomanyfield.py::ManyToManyFieldTests.test_abstract_model_pending_operations
// and tests/model_fields/test_manytomanyfield.py::ManyToManyFieldTests.test_abstract_model_app_relative_foreign_key check the lazy relations
// of Python's app registry for abstract models; a Go registry resolves the
// relations of the registered models in Resolve, and an embedded struct is
// not registered.

// No Go counterpart: tests/model_fields/test_manytomanyfield.py::ManyToManyFieldTests.test_invalid_to_parameter
// passes ManyToManyField(1); the Go type parameter of orm.M2M is the target
// model.

// mfThroughChild and mfThroughLink are the Child and Through models of
// Django's test_through_db_table_mutually_exclusive.
type mfThroughChild struct {
	ID int64
}

// mfThroughLink is the Through model.
type mfThroughLink struct {
	ID       int64
	Referred orm.FK[mfThroughChild] `orm:"on_delete=cascade"`
	Referent orm.FK[mfThroughChild] `orm:"on_delete=cascade;related_name=+"`
}

// mfThroughDBTable is MyModel with m2m = ManyToManyField(Child,
// through="Through", db_table="custom_name").
type mfThroughDBTable struct {
	ID  int64
	M2M orm.M2M[mfThroughChild] `orm:"through=mfThroughLink;db_table=custom_name"`
}

// Ported from Django: tests/model_fields/test_manytomanyfield.py::ManyToManyFieldTests.test_through_db_table_mutually_exclusive
func TestManyToManyFieldThroughDBTableMutuallyExclusive(t *testing.T) {
	reg := orm.NewRegistry()
	for _, obj := range []any{&mfThroughChild{}, &mfThroughLink{}, &mfThroughDBTable{}} {
		_, err := reg.RegisterApp("model_fields", obj)
		djangotest.AssertEqual(t, err, nil)
	}
	assertErrorContains(t, reg.Resolve(), "Cannot specify a db_table if an intermediary model is used.")
}

// mfManyToMany is Django's model_fields.ManyToMany, with m2m =
// ManyToManyField("self").
type mfManyToMany struct {
	ID  int64
	M2M orm.M2M[mfManyToMany]
}

// Go: orm.ManyValues is value_from_object and returns the primary keys of the
// related objects.
//
// Ported from Django: tests/model_fields/test_manytomanyfield.py::ManyToManyFieldDBTests.test_value_from_object_instance_without_pk
// Ported from Django: tests/model_fields/test_manytomanyfield.py::ManyToManyFieldDBTests.test_value_from_object_instance_with_pk
func TestManyToManyFieldValueFromObject(t *testing.T) {
	djangotest.EachDB(t, []any{djangotest.App("model_fields", &mfManyToMany{})}, func(t *testing.T, db *orm.DB) {
		ctx := context.Background()
		m, _ := db.Registry().ModelOf(&mfManyToMany{})
		f, _ := m.ManyToManyField("M2M")
		got, err := orm.ManyValues(ctx, db, &mfManyToMany{}, f)
		djangotest.AssertEqual(t, err, nil)
		djangotest.AssertEqual(t, got, []any{})

		obj, related := mfManyToMany{}, mfManyToMany{}
		djangotest.AssertEqual(t, orm.Query[mfManyToMany](db).Create(ctx, &obj), nil)
		djangotest.AssertEqual(t, orm.Query[mfManyToMany](db).Create(ctx, &related), nil)
		djangotest.AssertEqual(t, orm.Many[mfManyToMany](db, &obj, "M2M").Add(ctx, &related), nil)
		got, err = orm.ManyValues(ctx, db, &obj, f)
		djangotest.AssertEqual(t, err, nil)
		djangotest.AssertEqual(t, got, []any{related.ID})
	})
}

// mfUnlimitedChar has the field models.CharField(), a CharField without
// max_length.
type mfUnlimitedChar struct {
	ID    int64
	Field string `orm:"max_length=none"`
}

// A CharField without max_length saves and loads a value longer than the
// default length of 255.
func TestCharFieldUnlimitedSaveLoad(t *testing.T) {
	djangotest.EachDB(t, []any{&mfUnlimitedChar{}}, func(t *testing.T, db *orm.DB) {
		ctx := context.Background()
		long := strings.Repeat("x", 1000)
		obj := mfUnlimitedChar{Field: long}
		djangotest.AssertEqual(t, orm.FullClean(ctx, db, &obj), nil)
		djangotest.AssertEqual(t, orm.Query[mfUnlimitedChar](db).Create(ctx, &obj), nil)
		got, err := orm.Query[mfUnlimitedChar](db).Get(ctx, "pk", obj.ID)
		djangotest.AssertEqual(t, err, nil)
		djangotest.AssertEqual(t, got.Field, long)
	})
}
