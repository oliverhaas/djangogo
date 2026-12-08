package orm_test

import (
	"net/netip"
	"testing"
	"time"

	"github.com/oliverhaas/djangogo/contrib/contenttypes"
	"github.com/oliverhaas/djangogo/djangotest"
	"github.com/oliverhaas/djangogo/orm"
)

// ffDataModel is Django's model_fields DataModel, the target of the generic
// relation of ffAllFields.
//
// Go: a generic relation needs a content type field and an object id field
// on its target, which Django checks only in its system checks.
type ffDataModel struct {
	ID          int64
	Data        []byte                           `orm:"null"`
	ContentType orm.FK[contenttypes.ContentType] `orm:"on_delete=cascade;related_name=+"`
	ObjectID    uint32
}

// ffAllFields is Django's model_fields AllFieldsModel.
//
// Go: the ForeignObject field fo has no Go counterpart, as djangogo has no
// ForeignObject.
type ffAllFields struct {
	ID                   int64
	BigInteger           int64 `orm:"type=bigint"`
	Binary               []byte
	Boolean              bool
	Char                 string `orm:"max_length=10"`
	Date                 orm.Date
	Datetime             time.Time
	Decimal              orm.Decimal `orm:"max_digits=2;decimal_places=2"`
	Duration             time.Duration
	Email                string `orm:"type=email"`
	FilePath             string `orm:"type=filepath"`
	Floatf               float64
	Integer              int32
	GenericIP            netip.Addr
	PositiveInteger      uint32
	PositiveSmallInteger uint16
	Slug                 string `orm:"type=slug"`
	SmallInteger         int16
	Text                 string `orm:"type=text"`
	Time                 orm.Time
	URL                  string `orm:"type=url"`
	UUID                 orm.UUID

	FK  orm.FK[ffAllFields] `orm:"on_delete=cascade;related_name=reverse2"`
	M2m orm.M2M[ffAllFields]
	Oto orm.O2O[ffAllFields] `orm:"on_delete=cascade"`

	ObjectID    uint32
	ContentType orm.FK[contenttypes.ContentType] `orm:"on_delete=cascade"`
	GFK         contenttypes.GenericForeignKey
	GR          contenttypes.GenericRelation[ffDataModel]
}

// ffModel returns the registered ffAllFields.
func ffModel(t *testing.T) *orm.Model {
	t.Helper()
	reg := djangotest.NewRegistry(t, contenttypes.App{},
		djangotest.App("model_fields", &ffAllFields{}, &ffDataModel{}))
	m, ok := reg.ModelOf(&ffAllFields{})
	if !ok {
		t.Fatal("ffAllFields is not registered")
	}
	return m
}

// ffEntries returns the lists of Django's FieldFlagsTests.setUpClass: fields
// (Options.fields with the private fields), all_fields (with the
// many-to-many fields and the private fields again) and
// fields_and_reverse_objects (with Options.related_objects: the reverse
// relations that are not hidden or lead from a many-to-many field).
func ffEntries(m *orm.Model) (fields, all, withReverse []orm.MetaField) {
	var private, related []orm.MetaField
	for _, e := range m.GetFields(orm.IncludeHidden(true)) {
		switch e := e.(type) {
		case *orm.PrivateField, *orm.GenericRelation:
			private = append(private, e)
		case *orm.ReverseRelation:
			if !e.Hidden || e.Kind == orm.RelM2M {
				related = append(related, e)
			}
		}
	}
	for _, f := range m.Fields() {
		fields = append(fields, f)
	}
	fields = append(fields, private...)
	all = append([]orm.MetaField(nil), fields...)
	for _, f := range m.ManyToMany() {
		all = append(all, f)
	}
	all = append(all, private...)
	withReverse = append(append([]orm.MetaField(nil), all...), related...)
	return fields, all, withReverse
}

// ffClass names the Django class of entry e: ForeignKey, OneToOneField,
// ManyToManyField, Field for another field, GenericForeignKey,
// GenericRelation, or ForeignObjectRel for a reverse relation.
func ffClass(e orm.MetaField) string {
	switch e := e.(type) {
	case *orm.Field:
		if e.Rel == nil {
			return "Field"
		}
		switch e.Rel.Kind {
		case orm.RelM2M:
			return "ManyToManyField"
		case orm.RelO2O:
			return "OneToOneField"
		default:
			return "ForeignKey"
		}
	case *orm.PrivateField:
		return "GenericForeignKey"
	case *orm.GenericRelation:
		return "GenericRelation"
	default:
		return "ForeignObjectRel"
	}
}

// ffClasses returns the set of ffClass of the entries of es whose flags pass
// keep.
func ffClasses(es []orm.MetaField, keep func(orm.FieldFlags) bool) map[string]bool {
	out := map[string]bool{}
	for _, e := range es {
		if keep(e.Flags()) {
			out[ffClass(e)] = true
		}
	}
	return out
}

// ffReverse returns the reverse relation of the forward relation field f,
// Django's f.remote_field.
func ffReverse(t *testing.T, f *orm.Field) *orm.ReverseRelation {
	t.Helper()
	for _, e := range f.Rel.Target.GetFields(orm.IncludeHidden(true)) {
		if rev, ok := e.(*orm.ReverseRelation); ok && rev.Field == f {
			return rev
		}
	}
	t.Fatalf("field %s has no reverse relation", f.Attr)
	return nil
}

// No Go counterpart: tests/model_fields/test_field_flags.py::FieldFlagsTests.test_each_field_should_have_a_concrete_attribute,
// tests/model_fields/test_field_flags.py::FieldFlagsTests.test_each_field_should_have_an_editable_attribute,
// tests/model_fields/test_field_flags.py::FieldFlagsTests.test_each_field_should_have_a_has_rel_attribute and
// tests/model_fields/test_field_flags.py::FieldFlagsTests.test_each_object_should_have_auto_created check the Python type of an
// attribute; the fields of orm.FieldFlags are bools.

// Go: the ForeignObject field is left out (see ffAllFields).
//
// Ported from Django: tests/model_fields/test_field_flags.py::FieldFlagsTests.test_non_concrete_fields
func TestFieldFlagsNonConcreteFields(t *testing.T) {
	fields, _, _ := ffEntries(ffModel(t))
	for _, e := range fields {
		class := ffClass(e)
		want := class != "ManyToManyField" && class != "GenericForeignKey" && class != "GenericRelation"
		if got := e.Flags().Concrete; got != want {
			t.Errorf("%s (%s) Concrete = %v, want %v", e.Flags().Name, class, got, want)
		}
	}
}

// Ported from Django: tests/model_fields/test_field_flags.py::FieldFlagsTests.test_non_editable_fields
func TestFieldFlagsNonEditableFields(t *testing.T) {
	_, all, _ := ffEntries(ffModel(t))
	for _, e := range all {
		class := ffClass(e)
		binary := false
		if f, ok := e.(*orm.Field); ok {
			binary = f.Kind == orm.KindBinary
		}
		want := !binary && class != "GenericForeignKey" && class != "GenericRelation"
		if got := e.Flags().Editable; got != want {
			t.Errorf("%s (%s) Editable = %v, want %v", e.Flags().Name, class, got, want)
		}
	}
}

// Ported from Django: tests/model_fields/test_field_flags.py::FieldFlagsTests.test_related_fields
func TestFieldFlagsRelatedFields(t *testing.T) {
	_, all, _ := ffEntries(ffModel(t))
	for _, e := range all {
		class := ffClass(e)
		want := class != "Field"
		if got := e.Flags().IsRelation; got != want {
			t.Errorf("%s (%s) IsRelation = %v, want %v", e.Flags().Name, class, got, want)
		}
	}
}

// Ported from Django: tests/model_fields/test_field_flags.py::FieldFlagsTests.test_field_names_should_always_be_available
func TestFieldFlagsFieldNamesAlwaysAvailable(t *testing.T) {
	_, _, withReverse := ffEntries(ffModel(t))
	for _, e := range withReverse {
		if e.Flags().Name == "" {
			t.Errorf("%s has no name", ffClass(e))
		}
	}
}

// Ported from Django: tests/model_fields/test_field_flags.py::FieldFlagsTests.test_all_field_types_should_have_flags
func TestFieldFlagsAllFieldTypesHaveFlags(t *testing.T) {
	_, _, withReverse := ffEntries(ffModel(t))
	for _, e := range withReverse {
		flags := e.Flags()
		if !flags.IsRelation {
			continue
		}
		n := 0
		for _, set := range []bool{flags.OneToMany, flags.ManyToOne, flags.ManyToMany, flags.OneToOne} {
			if set {
				n++
			}
		}
		if n != 1 {
			t.Errorf("%s has %d cardinality flags, want 1", flags.Name, n)
		}
	}
}

// Ported from Django: tests/model_fields/test_field_flags.py::FieldFlagsTests.test_cardinality_m2m
func TestFieldFlagsCardinalityM2M(t *testing.T) {
	_, all, _ := ffEntries(ffModel(t))
	m2m := func(f orm.FieldFlags) bool { return f.IsRelation && f.ManyToMany }
	djangotest.AssertEqual(t, ffClasses(all, m2m), map[string]bool{"ManyToManyField": true})
	for _, e := range all {
		if !m2m(e.Flags()) {
			continue
		}
		rev := ffReverse(t, e.(*orm.Field)).Flags()
		if !rev.IsRelation || !rev.ManyToMany || rev.RelatedModel == nil {
			t.Errorf("reverse of %s = %+v, want a many-to-many relation", e.Flags().Name, rev)
		}
	}
}

// Go: the reverse relation of the ForeignObject is left out (see
// ffAllFields), and no entry with OneToMany is concrete.
//
// Ported from Django: tests/model_fields/test_field_flags.py::FieldFlagsTests.test_cardinality_o2m
func TestFieldFlagsCardinalityO2M(t *testing.T) {
	_, _, withReverse := ffEntries(ffModel(t))
	o2m := func(f orm.FieldFlags) bool { return f.IsRelation && f.OneToMany }
	djangotest.AssertEqual(t, ffClasses(withReverse, o2m), map[string]bool{"ForeignObjectRel": true, "GenericRelation": true})
	for _, e := range withReverse {
		if f := e.Flags(); o2m(f) && f.Concrete {
			t.Errorf("%s is concrete", f.Name)
		}
	}
}

// Go: the ForeignObject field is left out (see ffAllFields). No reverse
// relation has ManyToOne, so the check of the field of one has nothing to
// check.
//
// Ported from Django: tests/model_fields/test_field_flags.py::FieldFlagsTests.test_cardinality_m2o
func TestFieldFlagsCardinalityM2O(t *testing.T) {
	_, _, withReverse := ffEntries(ffModel(t))
	m2o := func(f orm.FieldFlags) bool { return f.IsRelation && f.ManyToOne }
	djangotest.AssertEqual(t, ffClasses(withReverse, m2o), map[string]bool{"ForeignKey": true, "GenericForeignKey": true})
}

// Ported from Django: tests/model_fields/test_field_flags.py::FieldFlagsTests.test_cardinality_o2o
func TestFieldFlagsCardinalityO2O(t *testing.T) {
	_, all, _ := ffEntries(ffModel(t))
	o2o := func(f orm.FieldFlags) bool { return f.IsRelation && f.OneToOne }
	djangotest.AssertEqual(t, ffClasses(all, o2o), map[string]bool{"OneToOneField": true})
}

// Ported from Django: tests/model_fields/test_field_flags.py::FieldFlagsTests.test_hidden_flag
func TestFieldFlagsHiddenFlag(t *testing.T) {
	m := ffModel(t)
	noHidden := map[orm.MetaField]bool{}
	for _, e := range m.GetFields() {
		noHidden[e] = true
	}
	for _, e := range m.GetFields(orm.IncludeHidden(true)) {
		if got, want := e.Flags().Hidden, !noHidden[e]; got != want {
			t.Errorf("%s Hidden = %v, want %v", e.Flags().Name, got, want)
		}
	}
}

// Ported from Django: tests/model_fields/test_field_flags.py::FieldFlagsTests.test_model_and_reverse_model_should_equal_on_relations
func TestFieldFlagsModelAndReverseModelEqualOnRelations(t *testing.T) {
	for _, e := range ffModel(t).GetFields() {
		flags := e.Flags()
		f, ok := e.(*orm.Field)
		if !ok || (!flags.Concrete || flags.RelatedModel == nil) && !flags.ManyToMany {
			continue
		}
		rev := ffReverse(t, f).Flags()
		if flags.Model != rev.RelatedModel || flags.RelatedModel != rev.Model {
			t.Errorf("%s: model %v related %v, reverse model %v related %v",
				flags.Name, flags.Model, flags.RelatedModel, rev.Model, rev.RelatedModel)
		}
	}
}

// Ported from Django: tests/model_fields/test_field_flags.py::FieldFlagsTests.test_null
func TestFieldFlagsNull(t *testing.T) {
	m := ffModel(t)
	m2m, err := m.GetField("m2m")
	djangotest.AssertEqual(t, err, nil)
	djangotest.AssertEqual(t, m2m.Flags().Null, false)
	reverse2, err := m.GetField("reverse2")
	djangotest.AssertEqual(t, err, nil)
	djangotest.AssertEqual(t, reverse2.Flags().Null, true)
}
