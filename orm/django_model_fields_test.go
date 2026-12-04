package orm_test

import (
	"context"
	"fmt"
	"net/netip"
	"testing"
	"time"

	"github.com/oliverhaas/djangogo/djangotest"
	"github.com/oliverhaas/djangogo/orm"
)

// No Go counterpart: tests/model_fields/tests.py::BasicFieldTests.test_field_repr
// and tests/model_fields/tests.py::BasicFieldTests.test_field_repr_nested check the repr of a field class; Go prints an
// *orm.Field as a struct.

// No Go counterpart: tests/model_fields/tests.py::BasicFieldTests.test_field_name
// gives a field a name= that differs from its attribute. The attribute name
// of a field is the snake case of its Go struct field name, and there is no
// second name.

// vnfModel is Django's VerboseNameField in tests/model_fields/models.py: a
// field of every kind with a verbose name.
type vnfModel struct {
	ID      int64         `orm:"verbose_name=verbose pk"`
	Field1  int64         `orm:"type=bigint;verbose_name=verbose field1"`
	Field2  bool          `orm:"default=false;verbose_name=verbose field2"`
	Field3  string        `orm:"max_length=10;verbose_name=verbose field3"`
	Field4  orm.Date      `orm:"verbose_name=verbose field4"`
	Field5  time.Time     `orm:"verbose_name=verbose field5"`
	Field6  orm.Decimal   `orm:"max_digits=6;decimal_places=1;verbose_name=verbose field6"`
	Field7  string        `orm:"type=email;verbose_name=verbose field7"`
	Field8  orm.FieldFile `orm:"upload_to=unused;verbose_name=verbose field8"`
	Field9  string        `orm:"type=filepath;verbose_name=verbose field9"`
	Field10 float64       `orm:"verbose_name=verbose field10"`
	Field11 int           `orm:"verbose_name=verbose field11"`
	Field12 netip.Addr    `orm:"protocol=ipv4;verbose_name=verbose field12"`
	Field13 uint32        `orm:"verbose_name=verbose field13"`
	Field14 uint16        `orm:"verbose_name=verbose field14"`
	Field15 string        `orm:"type=slug;verbose_name=verbose field15"`
	Field16 int16         `orm:"verbose_name=verbose field16"`
	Field17 string        `orm:"type=text;verbose_name=verbose field17"`
	Field18 orm.Time      `orm:"verbose_name=verbose field18"`
	Field19 string        `orm:"type=url;verbose_name=verbose field19"`
	Field20 orm.UUID      `orm:"verbose_name=verbose field20"`
	Field21 time.Duration `orm:"verbose_name=verbose field21"`
}

// Ported from Django: tests/model_fields/tests.py::BasicFieldTests.test_field_verbose_name
func TestFieldVerboseName(t *testing.T) {
	reg := djangotest.NewRegistry(t, djangotest.App("model_fields", &vnfModel{}))
	m, _ := reg.ModelOf(&vnfModel{})
	for i := 1; i < 22; i++ {
		f, ok := m.FieldByName(fmt.Sprintf("Field%d", i))
		if !ok {
			t.Fatalf("no field field%d", i)
		}
		djangotest.AssertEqual(t, f.VerboseName, fmt.Sprintf("verbose field%d", i))
	}
	djangotest.AssertEqual(t, m.PrimaryKey().VerboseName, "verbose pk")
}

// No Go counterpart: tests/model_fields/tests.py::BasicFieldTests.test_field_str
// prints a field as "app_label.Model.field". An *orm.Field has no String
// method; the checks name a field as Model.Label() + "." + Attr.

// No Go counterpart: tests/model_fields/tests.py::BasicFieldTests.test_field_ordering
// orders fields by their creation counter. The fields of a model keep the
// order of its struct, and fields are not compared.

// No Go counterpart: tests/model_fields/tests.py::BasicFieldTests.test_field_instance_is_picklable,
// tests/model_fields/tests.py::BasicFieldTests.test_deconstruct_nested_field and tests/model_fields/tests.py::BasicFieldTests.test_hash_immutability check pickling,
// the import path of a nested field class and hashing.

// afAbstract is the abstract AbstractModel of Django's
// test_abstract_inherited_fields.
type afAbstract struct {
	Field int
}

// Meta marks afAbstract abstract.
func (afAbstract) Meta() orm.Meta { return orm.Meta{Abstract: true} }

// afInherit1 is InheritAbstractModel1.
type afInherit1 struct {
	afAbstract
	ID int64
}

// afInherit2 is InheritAbstractModel2.
type afInherit2 struct {
	afAbstract
	ID int64
}

// Ported from Django: tests/model_fields/tests.py::BasicFieldTests.test_abstract_inherited_fields
//
// Go: an abstract model registers nothing, so only the fields of the two
// concrete models are compared, and fields have no order.
func TestAbstractInheritedFields(t *testing.T) {
	// Field instances from abstract models are not equal.
	reg := djangotest.NewRegistry(t, djangotest.App("model_fields", &afInherit1{}, &afInherit2{}))
	m1, _ := reg.ModelOf(&afInherit1{})
	m2, _ := reg.ModelOf(&afInherit2{})
	inherit1ModelField, _ := m1.FieldByName("Field")
	inherit2ModelField, _ := m2.FieldByName("Field")
	if inherit1ModelField == nil || inherit1ModelField == inherit2ModelField {
		t.Fatalf("the inherited fields are the same *orm.Field %p", inherit1ModelField)
	}
}

// No Go counterpart: tests/model_fields/tests.py::ChoicesTests.test_choices_slice
// and tests/model_fields/tests.py::ChoicesTests.test_choices_negative_index slice the choices of a field, including a
// CallableChoiceIterator. Field.Choices is a Go slice.

// meChoiceful has the field choices_from_enum of
// tests/model_fields/models.py::Choiceful.
type meChoiceful struct {
	ID              int64
	ChoicesFromEnum meSuit
}

// Meta gives ChoicesFromEnum the choices of meSuits.
func (meChoiceful) Meta() orm.Meta {
	return orm.Meta{Choices: map[string][]orm.Choice{"ChoicesFromEnum": meSuits.Choices()}}
}

// Go: Meta.Choices takes the choices of an Enum from its Choices method.
//
// Ported from Django: tests/model_fields/tests.py::ChoicesTests.test_choices_from_enum
func TestChoicesFromEnum(t *testing.T) {
	reg := djangotest.NewRegistry(t, djangotest.App("model_fields", &meChoiceful{}))
	m, ok := reg.ModelOf(&meChoiceful{})
	djangotest.AssertEqual(t, ok, true)
	f, ok := m.FieldByName("ChoicesFromEnum")
	djangotest.AssertEqual(t, ok, true)
	djangotest.AssertEqual(t, f.EffectiveChoices(), meSuits.Choices())
}

// Ported from Django: tests/model_fields/tests.py::GetFieldDisplayTests.test_get_FIELD_display_translated
//
// Go: a label is a string; there are no lazy translations.
func TestGetFieldDisplayTranslated(t *testing.T) {
	// A translated display value is coerced to str.
	reg := djangotest.NewRegistry(t, djangotest.App("model_fields", &whizModel{}))
	m, _ := reg.ModelOf(&whizModel{})
	c := 5
	val := orm.GetDisplay(m, &whizModel{C: &c}, "C")
	if _, ok := val.(string); !ok {
		t.Fatalf("display is %T, want a string", val)
	}
	djangotest.AssertEqual(t, val, any("translated"))
}

// oifdBase is the abstract Base of Django's
// test_overriding_inherited_FIELD_display.
type oifdBase struct {
	Foo string `orm:"max_length=254"`
}

// Meta marks oifdBase abstract and gives Foo the choice "Base A".
func (oifdBase) Meta() orm.Meta {
	return orm.Meta{Abstract: true, Choices: map[string][]orm.Choice{"Foo": {orm.ChoiceOf("A", "Base A")}}}
}

// oifdChild is Child: it declares Foo again with its own choices.
type oifdChild struct {
	oifdBase
	ID  int64
	Foo string `orm:"max_length=254"`
}

// Meta gives Foo the choices of the child.
func (oifdChild) Meta() orm.Meta {
	return orm.Meta{Choices: map[string][]orm.Choice{"Foo": {orm.ChoiceOf("A", "Child A"), orm.ChoiceOf("B", "Child B")}}}
}

// Ported from Django: tests/model_fields/tests.py::GetFieldDisplayTests.test_overriding_inherited_FIELD_display
func TestOverridingInheritedFieldDisplay(t *testing.T) {
	reg := djangotest.NewRegistry(t, djangotest.App("model_fields", &oifdChild{}))
	m, _ := reg.ModelOf(&oifdChild{})
	djangotest.AssertEqual(t, orm.GetDisplay(m, &oifdChild{Foo: "A"}, "foo"), any("Child A"))
	djangotest.AssertEqual(t, orm.GetDisplay(m, &oifdChild{Foo: "B"}, "foo"), any("Child B"))
}

// No Go counterpart: tests/model_fields/tests.py::GetFieldDisplayTests.test_iterator_choices
// and tests/model_fields/tests.py::GetFieldDisplayTests.test_empty_iterator_choices declare choices with a Python iterator.

// No Go counterpart: tests/model_fields/tests.py::GetChoicesTests.test_lazy_strings_not_evaluated
// checks that get_choices() does not evaluate a lazy group label.

// gcoFoo is Django's Foo in tests/model_fields/models.py.
type gcoFoo struct {
	ID int64
	A  string      `orm:"max_length=10"`
	D  orm.Decimal `orm:"max_digits=5;decimal_places=3"`
}

// gcoBar is Django's Bar.
type gcoBar struct {
	ID int64
	B  string         `orm:"max_length=10"`
	A  orm.FK[gcoFoo] `orm:"on_delete=cascade;related_name=bars"`
}

// gcoFooByD reads the table of gcoFoo with the ordering d that
// test_get_choices_default_ordering sets on Foo.
type gcoFooByD struct {
	ID int64
	A  string      `orm:"max_length=10"`
	D  orm.Decimal `orm:"max_digits=5;decimal_places=3"`
}

// Meta shares the table of gcoFoo and orders by d.
func (gcoFooByD) Meta() orm.Meta {
	return orm.Meta{Table: "model_fields_gcofoo", Unmanaged: true, Ordering: []string{"d"}}
}

// gcoBarByB reads the table of gcoBar with the ordering b that
// test_get_choices_reverse_related_field_default_ordering sets on Bar.
type gcoBarByB struct {
	ID int64
	B  string         `orm:"max_length=10"`
	A  orm.FK[gcoFoo] `orm:"on_delete=cascade;related_name=+"`
}

// Meta shares the table of gcoBar and orders by b.
func (gcoBarByB) Meta() orm.Meta {
	return orm.Meta{Table: "model_fields_gcobar", Unmanaged: true, Ordering: []string{"b"}}
}

// gcoData holds the rows of GetChoicesOrderingTests and
// GetChoicesLimitChoicesToTests.
type gcoData struct {
	foo1, foo2 *gcoFoo
	bar1, bar2 *gcoBar
	// field is Bar.a.
	field *orm.Field
	// bar is the model of the field, whose rows are the choices of the
	// reverse relation, Django's field.remote_field.get_choices().
	bar *orm.Model
}

// gcoSetUp creates the rows with the decimals d1 and d2 of foo1 and foo2.
func gcoSetUp(t *testing.T, db *orm.DB, d1, d2 string) gcoData {
	t.Helper()
	var d gcoData
	d.foo1 = create(t, db, &gcoFoo{A: "a", D: orm.MustDecimal(d1)})
	d.foo2 = create(t, db, &gcoFoo{A: "b", D: orm.MustDecimal(d2)})
	d.bar1 = create(t, db, &gcoBar{A: fkOf(d.foo1), B: "b"})
	d.bar2 = create(t, db, &gcoBar{A: fkOf(d.foo2), B: "a"})
	d.bar, _ = db.Registry().ModelOf(&gcoBar{})
	d.field, _ = d.bar.FieldByName("A")
	return d
}

// gcoModels returns the models of the get_choices tests.
func gcoModels() []any {
	return []any{djangotest.App("model_fields", &gcoFoo{}, &gcoBar{}, &gcoFooByD{}, &gcoBarByB{})}
}

// gcoChoices returns the choices of the rows of m that match where, in the
// order of ordering, Django's get_choices(include_blank=False, ...).
func gcoChoices(t *testing.T, db *orm.DB, m *orm.Model, where orm.Cond, ordering ...any) [][2]string {
	t.Helper()
	rows, err := orm.LabeledRowsWhere(context.Background(), db, m, where, ordering, nil)
	if err != nil {
		t.Fatal(err)
	}
	return rows
}

// gcoObjs returns the choices of the objects of the model name with the
// primary keys ids, Django's [(obj.pk, str(obj)) for obj in objs].
func gcoObjs(name string, ids ...int64) [][2]string {
	out := make([][2]string, len(ids))
	for i, id := range ids {
		out[i] = [2]string{fmt.Sprint(id), fmt.Sprintf("%s object (%d)", name, id)}
	}
	return out
}

// Ported from Django: tests/model_fields/tests.py::GetChoicesOrderingTests.test_get_choices
func TestGetChoicesOrderingGetChoices(t *testing.T) {
	djangotest.EachDB(t, gcoModels(), func(t *testing.T, db *orm.DB) {
		d := gcoSetUp(t, db, "12.35", "12.34")
		djangotest.AssertEqual(t, gcoChoices(t, db, d.field.Rel.Target, orm.Cond{}, "a"),
			gcoObjs("gcoFoo", d.foo1.ID, d.foo2.ID))
		djangotest.AssertEqual(t, gcoChoices(t, db, d.field.Rel.Target, orm.Cond{}, "-a"),
			gcoObjs("gcoFoo", d.foo2.ID, d.foo1.ID))
	})
}

// Ported from Django: tests/model_fields/tests.py::GetChoicesOrderingTests.test_get_choices_default_ordering
//
// Go: the ordering of a registered model is fixed, so the model gcoFooByD
// reads the rows of Foo with the ordering that the test sets.
func TestGetChoicesOrderingDefaultOrdering(t *testing.T) {
	djangotest.EachDB(t, gcoModels(), func(t *testing.T, db *orm.DB) {
		d := gcoSetUp(t, db, "12.35", "12.34")
		fooByD, _ := db.Registry().ModelOf(&gcoFooByD{})
		djangotest.AssertEqual(t, gcoChoices(t, db, fooByD, orm.Cond{}),
			gcoObjs("gcoFooByD", d.foo2.ID, d.foo1.ID))
	})
}

// Ported from Django: tests/model_fields/tests.py::GetChoicesOrderingTests.test_get_choices_reverse_related_field
func TestGetChoicesOrderingReverseRelatedField(t *testing.T) {
	djangotest.EachDB(t, gcoModels(), func(t *testing.T, db *orm.DB) {
		d := gcoSetUp(t, db, "12.35", "12.34")
		djangotest.AssertEqual(t, gcoChoices(t, db, d.bar, orm.Cond{}, "a"),
			gcoObjs("gcoBar", d.bar1.ID, d.bar2.ID))
		djangotest.AssertEqual(t, gcoChoices(t, db, d.bar, orm.Cond{}, "-a"),
			gcoObjs("gcoBar", d.bar2.ID, d.bar1.ID))
	})
}

// Ported from Django: tests/model_fields/tests.py::GetChoicesOrderingTests.test_get_choices_reverse_related_field_default_ordering
//
// Go: the model gcoBarByB reads the rows of Bar with the ordering that the
// test sets.
func TestGetChoicesOrderingReverseRelatedFieldDefaultOrdering(t *testing.T) {
	djangotest.EachDB(t, gcoModels(), func(t *testing.T, db *orm.DB) {
		d := gcoSetUp(t, db, "12.35", "12.34")
		barByB, _ := db.Registry().ModelOf(&gcoBarByB{})
		djangotest.AssertEqual(t, gcoChoices(t, db, barByB, orm.Cond{}),
			gcoObjs("gcoBarByB", d.bar2.ID, d.bar1.ID))
	})
}

// Ported from Django: tests/model_fields/tests.py::GetChoicesLimitChoicesToTests.test_get_choices
func TestGetChoicesLimitChoicesTo(t *testing.T) {
	djangotest.EachDB(t, gcoModels(), func(t *testing.T, db *orm.DB) {
		d := gcoSetUp(t, db, "12.34", "12.34")
		djangotest.AssertEqual(t, gcoChoices(t, db, d.field.Rel.Target, orm.Q("a", "a"), "pk"),
			gcoObjs("gcoFoo", d.foo1.ID))
		djangotest.AssertEqual(t, gcoChoices(t, db, d.field.Rel.Target, orm.Cond{}, "pk"),
			gcoObjs("gcoFoo", d.foo1.ID, d.foo2.ID))
	})
}

// Ported from Django: tests/model_fields/tests.py::GetChoicesLimitChoicesToTests.test_get_choices_reverse_related_field
func TestGetChoicesLimitChoicesToReverseRelatedField(t *testing.T) {
	djangotest.EachDB(t, gcoModels(), func(t *testing.T, db *orm.DB) {
		d := gcoSetUp(t, db, "12.34", "12.34")
		djangotest.AssertEqual(t, gcoChoices(t, db, d.bar, orm.Q("b", "b"), "pk"),
			gcoObjs("gcoBar", d.bar1.ID))
		djangotest.AssertEqual(t, gcoChoices(t, db, d.bar, orm.Cond{}, "pk"),
			gcoObjs("gcoBar", d.bar1.ID, d.bar2.ID))
	})
}

// FieldCacheMixin is the private cache protocol of Django's related fields.
// Go keeps cached related objects in orm.RelCache by relation name, and the
// related-object tests cover that cache.
//
// No Go counterpart: tests/model_fields/test_mixins.py::FieldCacheMixinTests.test_cache_name_not_implemented: FieldCacheMixin
// No Go counterpart: tests/model_fields/test_mixins.py::FieldCacheMixinTests.test_cache_name: FieldCacheMixin
// No Go counterpart: tests/model_fields/test_mixins.py::FieldCacheMixinTests.test_get_cached_value_missing: FieldCacheMixin
// No Go counterpart: tests/model_fields/test_mixins.py::FieldCacheMixinTests.test_get_cached_value_default: FieldCacheMixin
// No Go counterpart: tests/model_fields/test_mixins.py::FieldCacheMixinTests.test_get_cached_value_after_set: FieldCacheMixin
// No Go counterpart: tests/model_fields/test_mixins.py::FieldCacheMixinTests.test_is_cached_false: FieldCacheMixin
// No Go counterpart: tests/model_fields/test_mixins.py::FieldCacheMixinTests.test_is_cached_true: FieldCacheMixin
// No Go counterpart: tests/model_fields/test_mixins.py::FieldCacheMixinTests.test_delete_cached_value: FieldCacheMixin

// PromiseTest passes lazy() proxies, as the i18n machinery makes them, to
// get_prep_value. Go has no lazy proxy values: a field gets a plain Go value.
//
// No Go counterpart: tests/model_fields/test_promises.py::PromiseTest.test_AutoField: Python laziness
// No Go counterpart: tests/model_fields/test_promises.py::PromiseTest.test_BinaryField: Python laziness
// No Go counterpart: tests/model_fields/test_promises.py::PromiseTest.test_BooleanField: Python laziness
// No Go counterpart: tests/model_fields/test_promises.py::PromiseTest.test_CharField: Python laziness
// No Go counterpart: tests/model_fields/test_promises.py::PromiseTest.test_DateField: Python laziness
// No Go counterpart: tests/model_fields/test_promises.py::PromiseTest.test_DateTimeField: Python laziness
// No Go counterpart: tests/model_fields/test_promises.py::PromiseTest.test_DecimalField: Python laziness
// No Go counterpart: tests/model_fields/test_promises.py::PromiseTest.test_EmailField: Python laziness
// No Go counterpart: tests/model_fields/test_promises.py::PromiseTest.test_FileField: Python laziness
// No Go counterpart: tests/model_fields/test_promises.py::PromiseTest.test_FilePathField: Python laziness
// No Go counterpart: tests/model_fields/test_promises.py::PromiseTest.test_FloatField: Python laziness
// No Go counterpart: tests/model_fields/test_promises.py::PromiseTest.test_ImageField: Python laziness
// No Go counterpart: tests/model_fields/test_promises.py::PromiseTest.test_IntegerField: Python laziness
// No Go counterpart: tests/model_fields/test_promises.py::PromiseTest.test_IPAddressField: Python laziness
// No Go counterpart: tests/model_fields/test_promises.py::PromiseTest.test_GenericIPAddressField: Python laziness
// No Go counterpart: tests/model_fields/test_promises.py::PromiseTest.test_PositiveIntegerField: Python laziness
// No Go counterpart: tests/model_fields/test_promises.py::PromiseTest.test_PositiveSmallIntegerField: Python laziness
// No Go counterpart: tests/model_fields/test_promises.py::PromiseTest.test_PositiveBigIntegerField: Python laziness
// No Go counterpart: tests/model_fields/test_promises.py::PromiseTest.test_SlugField: Python laziness
// No Go counterpart: tests/model_fields/test_promises.py::PromiseTest.test_SmallIntegerField: Python laziness
// No Go counterpart: tests/model_fields/test_promises.py::PromiseTest.test_TextField: Python laziness
// No Go counterpart: tests/model_fields/test_promises.py::PromiseTest.test_TimeField: Python laziness
// No Go counterpart: tests/model_fields/test_promises.py::PromiseTest.test_URLField: Python laziness
