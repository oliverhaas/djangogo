package modelinheritance_test

import (
	"strings"
	"testing"

	"github.com/oliverhaas/djangogo/checks"
	"github.com/oliverhaas/djangogo/contrib/contenttypes"
	"github.com/oliverhaas/djangogo/djangotest"
	"github.com/oliverhaas/djangogo/orm"
)

// The models of tests/model_inheritance/test_abstract_inheritance.py. Go
// declares no methods on the types of a function, so the abstract bases are
// package types with a prefix for each test.

// spAbstractBase is the AbstractBase of test_single_parent.
type spAbstractBase struct {
	Name string `orm:"max_length=30"`
}

// Meta makes spAbstractBase abstract.
func (spAbstractBase) Meta() orm.Meta { return orm.Meta{Abstract: true} }

// spAbstractDescendant is the AbstractDescendant of test_single_parent.
type spAbstractDescendant struct {
	spAbstractBase
	Name string `orm:"max_length=50"`
}

// Meta makes spAbstractDescendant abstract.
func (spAbstractDescendant) Meta() orm.Meta { return orm.Meta{Abstract: true} }

// miParentA is the ParentA of test_multiple_inheritance_allows_inherited_field.
type miParentA struct {
	Name string `orm:"max_length=255"`
}

// Meta makes miParentA abstract.
func (miParentA) Meta() orm.Meta { return orm.Meta{Abstract: true} }

// miParentB is the ParentB of test_multiple_inheritance_allows_inherited_field.
type miParentB struct {
	Name int
}

// Meta makes miParentB abstract.
func (miParentB) Meta() orm.Meta { return orm.Meta{Abstract: true} }

// dmRoot is the Root of test_diamond_shaped_multiple_inheritance_is_depth_first
// and test_target_field_may_be_pushed_down.
type dmRoot struct {
	Name string `orm:"max_length=255"`
}

// Meta makes dmRoot abstract.
func (dmRoot) Meta() orm.Meta { return orm.Meta{Abstract: true} }

// dmParentA is the ParentA of the diamond tests.
type dmParentA struct{ dmRoot }

// Meta makes dmParentA abstract.
func (dmParentA) Meta() orm.Meta { return orm.Meta{Abstract: true} }

// dmParentB is the ParentB of the diamond tests.
type dmParentB struct {
	dmRoot
	Name int
}

// Meta makes dmParentB abstract.
func (dmParentB) Meta() orm.Meta { return orm.Meta{Abstract: true} }

// vfRelationModel is the RelationModel of test_virtual_field.
type vfRelationModel struct {
	ID            int64
	ContentType   orm.FK[contenttypes.ContentType]
	ObjectID      int64 `orm:"type=positive_int"`
	ContentObject contenttypes.GenericForeignKey
}

// vfRelatedModelAbstract is the RelatedModelAbstract of test_virtual_field.
type vfRelatedModelAbstract struct {
	Field contenttypes.GenericRelation[vfRelationModel]
}

// Meta makes vfRelatedModelAbstract abstract.
func (vfRelatedModelAbstract) Meta() orm.Meta { return orm.Meta{Abstract: true} }

// vfModelAbstract is the ModelAbstract of test_virtual_field.
type vfModelAbstract struct {
	Field string `orm:"max_length=100"`
}

// Meta makes vfModelAbstract abstract.
func (vfModelAbstract) Meta() orm.Meta { return orm.Meta{Abstract: true} }

// pfAbstractBase is the AbstractBase of test_override_private_field_with_attr.
type pfAbstractBase struct {
	ContentType   orm.FK[contenttypes.ContentType] `orm:"null;blank;on_delete=set_null"`
	ObjectID      *int64                           `orm:"type=positive_int;blank"`
	RelatedObject contenttypes.GenericForeignKey
}

// Meta makes pfAbstractBase abstract.
func (pfAbstractBase) Meta() orm.Meta { return orm.Meta{Abstract: true} }

// pfDescendant is the Descendant of test_override_private_field_with_attr.
// The field tagged orm:"-" is Django's related_object = None.
type pfDescendant struct {
	ID int64
	pfAbstractBase
	RelatedObject struct{} `orm:"-"`
}

// ofAbstractBase is the AbstractBase of test_override_field_with_attr.
type ofAbstractBase struct {
	FirstName  string `orm:"max_length=50"`
	LastName   string `orm:"max_length=50"`
	MiddleName string `orm:"max_length=30"`
	FullName   string `orm:"max_length=150"`
}

// Meta makes ofAbstractBase abstract.
func (ofAbstractBase) Meta() orm.Meta { return orm.Meta{Abstract: true} }

// ofDescendant is the Descendant of test_override_field_with_attr. The field
// tagged orm:"-" is Django's middle_name = None, and the method FullName
// replaces the field of the same name.
type ofDescendant struct {
	ID int64
	ofAbstractBase
	MiddleName struct{} `orm:"-"`
}

// FullName returns the first and the last name.
func (d ofDescendant) FullName() string { return d.FirstName + d.LastName }

// skFoo is the Foo of test_shadowed_fkey_id.
type skFoo struct{ ID int64 }

// skAbstractBase is the AbstractBase of test_shadowed_fkey_id.
type skAbstractBase struct {
	Foo orm.FK[skFoo]
}

// Meta makes skAbstractBase abstract.
func (skAbstractBase) Meta() orm.Meta { return orm.Meta{Abstract: true} }

// skDescendant is the Descendant of test_shadowed_fkey_id.
type skDescendant struct {
	ID int64
	skAbstractBase
	FooID int
}

// srAbstractBase is the AbstractBase of
// test_shadow_related_name_when_set_to_none.
type srAbstractBase struct {
	Bar int
}

// Meta makes srAbstractBase abstract.
func (srAbstractBase) Meta() orm.Meta { return orm.Meta{Abstract: true} }

// srFoo is the Foo of test_shadow_related_name_when_set_to_none.
type srFoo struct {
	ID int64
	srAbstractBase
	Bar struct{} `orm:"-"`
	Foo int
}

// srBar is the Bar of test_shadow_related_name_when_set_to_none.
type srBar struct {
	ID  int64
	Bar orm.FK[srFoo] `orm:"related_name=bar"`
}

// inheritanceModel registers models in the app model_inheritance and returns
// the model of the last one.
func inheritanceModel(t *testing.T, models ...any) *orm.Model {
	t.Helper()
	reg := djangotest.NewRegistry(t, contenttypes.App{}, djangotest.App("model_inheritance", models...))
	m, ok := reg.ModelOf(models[len(models)-1])
	if !ok {
		t.Fatalf("%T is not registered", models[len(models)-1])
	}
	return m
}

// field returns the field of m with the attribute name attr.
func field(t *testing.T, m *orm.Model, attr string) *orm.Field {
	t.Helper()
	f, ok := m.FieldByAttr(attr)
	if !ok {
		t.Fatalf("%s has no field %s", m.Name(), attr)
	}
	return f
}

// Ported from Django: tests/model_inheritance/test_abstract_inheritance.py::AbstractInheritanceTests.test_single_parent
//
// An abstract base is not a model in Go, so the field of AbstractDescendant
// is checked through DerivedGrandChild only.
func TestAbstractSingleParent(t *testing.T) {
	type DerivedChild struct {
		ID int64
		spAbstractBase
		Name string `orm:"max_length=50"`
	}
	type DerivedGrandChild struct {
		ID int64
		spAbstractDescendant
	}
	djangotest.AssertEqual(t, field(t, inheritanceModel(t, &DerivedChild{}), "name").MaxLength, 50)
	djangotest.AssertEqual(t, field(t, inheritanceModel(t, &DerivedGrandChild{}), "name").MaxLength, 50)
}

// Ported from Django: tests/model_inheritance/test_abstract_inheritance.py::AbstractInheritanceTests.test_multiple_inheritance_allows_inherited_field
//
// Of two fields at the same depth the first one wins, as the first base in
// Django.
func TestAbstractMultipleInheritanceAllowsInheritedField(t *testing.T) {
	type Child struct {
		ID int64
		miParentA
		miParentB
	}
	f := field(t, inheritanceModel(t, &Child{}), "name")
	djangotest.AssertEqual(t, f.Kind, orm.KindChar)
	djangotest.AssertEqual(t, f.MaxLength, 255)
}

// Ported from Django: tests/model_inheritance/test_abstract_inheritance.py::AbstractInheritanceTests.test_diamond_shaped_multiple_inheritance_is_depth_first
//
// Go deviates: the field nearest to the model struct wins, as Go's
// selector rules decide which field child.Name names. Child gets the field
// of ParentB, not the one of Root that Django's depth-first resolution
// picks.
func TestAbstractDiamondShapedMultipleInheritance(t *testing.T) {
	type Child struct {
		ID int64
		dmParentA
		dmParentB
	}
	djangotest.AssertEqual(t, field(t, inheritanceModel(t, &Child{}), "name").Kind, orm.KindInt)
}

// Ported from Django: tests/model_inheritance/test_abstract_inheritance.py::AbstractInheritanceTests.test_target_field_may_be_pushed_down
func TestAbstractTargetFieldMayBePushedDown(t *testing.T) {
	type Child struct {
		ID int64
		dmParentA
		dmParentB
		Name int
	}
	f := field(t, inheritanceModel(t, &Child{}), "name")
	djangotest.AssertEqual(t, f.Kind, orm.KindInt)
	djangotest.AssertEqual(t, f.Index, []int{3})
}

// Ported from Django: tests/model_inheritance/test_abstract_inheritance.py::AbstractInheritanceTests.test_virtual_field
func TestAbstractVirtualField(t *testing.T) {
	type OverrideRelatedModelAbstract struct {
		ID int64
		vfRelatedModelAbstract
		Field string `orm:"max_length=100"`
	}
	type ExtendModelAbstract struct {
		ID int64
		vfModelAbstract
		Field contenttypes.GenericRelation[vfRelationModel]
	}
	override := inheritanceModel(t, &vfRelationModel{}, &OverrideRelatedModelAbstract{})
	djangotest.AssertEqual(t, field(t, override, "field").Kind, orm.KindChar)
	if _, ok := override.GenericRelation("field"); ok {
		t.Fatal("OverrideRelatedModelAbstract has the generic relation field")
	}
	extend := inheritanceModel(t, &vfRelationModel{}, &ExtendModelAbstract{})
	if _, ok := extend.GenericRelation("field"); !ok {
		t.Fatal("ExtendModelAbstract has no generic relation field")
	}
	if _, ok := extend.FieldByAttr("field"); ok {
		t.Fatal("ExtendModelAbstract has the char field of ModelAbstract")
	}
}

// Ported from Django: tests/model_inheritance/test_abstract_inheritance.py::AbstractInheritanceTests.test_override_private_field_with_attr
//
// The MultiDescendant part has no Go counterpart: a plain struct is no
// mixin of a model, so a model cannot embed one.
func TestAbstractOverridePrivateFieldWithAttr(t *testing.T) {
	m := inheritanceModel(t, &pfDescendant{})
	if _, ok := m.PrivateField("related_object"); ok {
		t.Fatal("Descendant has the field related_object")
	}
}

// Ported from Django: tests/model_inheritance/test_abstract_inheritance.py::AbstractInheritanceTests.test_override_field_with_attr
func TestAbstractOverrideFieldWithAttr(t *testing.T) {
	m := inheritanceModel(t, &ofDescendant{})
	for _, attr := range []string{"middle_name", "full_name"} {
		if _, ok := m.FieldByAttr(attr); ok {
			t.Errorf("Descendant has the field %s", attr)
		}
	}
	field(t, m, "first_name")
}

// Ported from Django: tests/model_inheritance/test_abstract_inheritance.py::AbstractInheritanceTests.test_shadowed_fkey_id
//
// Django's check reports models.E006; Go rejects the model when it is
// registered.
func TestAbstractShadowedFKeyID(t *testing.T) {
	reg := orm.NewRegistry()
	if _, err := reg.RegisterApp("model_inheritance", &skFoo{}); err != nil {
		t.Fatal(err)
	}
	_, err := reg.RegisterApp("model_inheritance", &skDescendant{})
	const msg = "the field 'foo_id' clashes with the field 'foo' from model 'model_inheritance.skdescendant'"
	if err == nil || !strings.Contains(err.Error(), msg) {
		t.Fatalf("Register(&skDescendant{}): %v, want an error containing %q", err, msg)
	}
}

// Ported from Django: tests/model_inheritance/test_abstract_inheritance.py::AbstractInheritanceTests.test_shadow_related_name_when_set_to_none
//
// Go has no check for a reverse accessor that clashes with a field, so the
// test checks that Foo has the reverse relation bar and no field bar.
func TestAbstractShadowRelatedNameWhenSetToNone(t *testing.T) {
	reg := djangotest.NewRegistry(t, contenttypes.App{}, djangotest.App("model_inheritance", &srFoo{}, &srBar{}))
	foo, _ := reg.ModelOf(&srFoo{})
	if _, ok := foo.FieldByAttr("bar"); ok {
		t.Fatal("Foo has the field bar")
	}
	if _, ok := foo.ReverseRelation("bar"); !ok {
		t.Fatal("Foo has no reverse relation bar")
	}
}

// rfAbstractBase is the AbstractBase of test_reverse_foreign_key.
type rfAbstractBase struct {
	Foo string `orm:"max_length=100"`
}

// Meta makes rfAbstractBase abstract.
func (rfAbstractBase) Meta() orm.Meta { return orm.Meta{Abstract: true} }

// rfDescendant is the Descendant of test_reverse_foreign_key.
type rfDescendant struct {
	ID int64
	rfAbstractBase
}

// rfFoo is the Foo of test_reverse_foreign_key.
type rfFoo struct {
	ID  int64
	Foo orm.FK[rfDescendant] `orm:"on_delete=cascade;related_name=foo"`
}

// Ported from Django: tests/model_inheritance/test_abstract_inheritance.py::AbstractInheritanceTests.test_reverse_foreign_key
func TestAbstractReverseForeignKey(t *testing.T) {
	reg := djangotest.NewRegistry(t, contenttypes.App{}, djangotest.App("model_inheritance", &rfDescendant{}, &rfFoo{}))
	var got []checks.Message
	for _, m := range checks.Default.Run(&checks.Context{Models: reg}, checks.RunOptions{Tags: []string{checks.TagModels}}) {
		if m.ID == "fields.E302" || m.ID == "fields.E303" {
			got = append(got, m)
		}
	}
	hint := checks.Hint("Rename field 'model_inheritance.rfDescendant.foo', or add/change a related_name " +
		"argument to the definition for field 'model_inheritance.rfFoo.foo'.")
	djangotest.AssertEqual(t, got, []checks.Message{
		checks.Error(
			"Reverse accessor 'rfDescendant.foo' for 'model_inheritance.rfFoo.foo' clashes with field name "+
				"'model_inheritance.rfDescendant.foo'.",
			hint, checks.Obj("model_inheritance.rfFoo.foo"), checks.ID("fields.E302"),
		),
		checks.Error(
			"Reverse query name for 'model_inheritance.rfFoo.foo' clashes with field name "+
				"'model_inheritance.rfDescendant.foo'.",
			hint, checks.Obj("model_inheritance.rfFoo.foo"), checks.ID("fields.E303"),
		),
	})
}

// csConcreteParent is the ConcreteParent of
// test_multiple_inheritance_cannot_shadow_concrete_inherited_field and
// test_override_one2one_relation_auto_field_clashes.
type csConcreteParent struct {
	ID   int64
	Name string `orm:"max_length=255"`
}

// csAbstractParent is the AbstractParent of the same tests.
type csAbstractParent struct {
	Name int
}

// Meta makes csAbstractParent abstract.
func (csAbstractParent) Meta() orm.Meta { return orm.Meta{Abstract: true} }

// Ported from Django: tests/model_inheritance/test_abstract_inheritance.py::AbstractInheritanceTests.test_multiple_inheritance_cannot_shadow_concrete_inherited_field
//
// Of two fields at the same depth the first one wins, as the first base in
// Django. Go reports the clash of the second order at registration, where
// Django's check reports it.
func TestAbstractMultipleInheritanceCannotShadowConcreteInheritedField(t *testing.T) {
	type FirstChild struct {
		csConcreteParent
		csAbstractParent
	}
	type AnotherChild struct {
		csAbstractParent
		csConcreteParent
	}
	reg := orm.NewRegistry()
	if _, err := reg.RegisterApp("model_inheritance", &csConcreteParent{}); err != nil {
		t.Fatal(err)
	}
	first, err := reg.RegisterApp("model_inheritance", &FirstChild{})
	if err != nil {
		t.Fatal(err)
	}
	f, _ := first.FieldByAttr("name")
	djangotest.AssertEqual(t, f.Kind, orm.KindChar)
	_, err = reg.RegisterApp("model_inheritance", &AnotherChild{})
	const msg = "the field 'name' clashes with the field 'name' from model 'model_inheritance.csconcreteparent'"
	if err == nil || !strings.Contains(err.Error(), msg) {
		t.Fatalf("Register(&AnotherChild{}): %v, want an error containing %q", err, msg)
	}
}

// ciAbstractBase is the AbstractBase of
// test_cannot_override_indirect_abstract_field.
type ciAbstractBase struct {
	Name string `orm:"max_length=30"`
}

// Meta makes ciAbstractBase abstract.
func (ciAbstractBase) Meta() orm.Meta { return orm.Meta{Abstract: true} }

// ciConcreteDescendant is the ConcreteDescendant of
// test_cannot_override_indirect_abstract_field.
type ciConcreteDescendant struct {
	ID int64
	ciAbstractBase
}

// Ported from Django: tests/model_inheritance/test_abstract_inheritance.py::AbstractInheritanceTests.test_cannot_override_indirect_abstract_field
func TestAbstractCannotOverrideIndirectAbstractField(t *testing.T) {
	type Descendant struct {
		ciConcreteDescendant
		Name int
	}
	reg := orm.NewRegistry()
	if _, err := reg.RegisterApp("model_inheritance", &ciConcreteDescendant{}); err != nil {
		t.Fatal(err)
	}
	_, err := reg.RegisterApp("model_inheritance", &Descendant{})
	const msg = "local field 'name' in class 'Descendant' clashes with field of the same name " +
		"from base class 'ciConcreteDescendant'"
	if err == nil || !strings.Contains(err.Error(), msg) {
		t.Fatalf("Register(&Descendant{}): %v, want an error containing %q", err, msg)
	}
}

// No Go counterpart: tests/model_inheritance/test_abstract_inheritance.py::AbstractInheritanceTests.test_overriding_field_removed_by_concrete_model
// removes a field of an abstract base with "foo = None"; a Go struct cannot
// remove a field of a struct it embeds.

// mfAbstractBase is the AbstractBase of test_multi_inheritance_field_clashes.
type mfAbstractBase struct {
	Name string `orm:"max_length=30"`
}

// Meta makes mfAbstractBase abstract.
func (mfAbstractBase) Meta() orm.Meta { return orm.Meta{Abstract: true} }

// mfConcreteBase is the ConcreteBase of test_multi_inheritance_field_clashes.
type mfConcreteBase struct {
	ID int64
	mfAbstractBase
}

// mfAbstractDescendant is the AbstractDescendant of
// test_multi_inheritance_field_clashes, an abstract child of a concrete
// model.
type mfAbstractDescendant struct {
	mfConcreteBase
}

// Meta makes mfAbstractDescendant abstract.
func (mfAbstractDescendant) Meta() orm.Meta { return orm.Meta{Abstract: true} }

// Ported from Django: tests/model_inheritance/test_abstract_inheritance.py::AbstractInheritanceTests.test_multi_inheritance_field_clashes
//
// Go reports the clash at registration, where Django's check reports it.
func TestAbstractMultiInheritanceFieldClashes(t *testing.T) {
	type ConcreteDescendant struct {
		mfAbstractDescendant
		Name string `orm:"max_length=100"`
	}
	reg := orm.NewRegistry()
	if _, err := reg.RegisterApp("model_inheritance", &mfConcreteBase{}); err != nil {
		t.Fatal(err)
	}
	_, err := reg.RegisterApp("model_inheritance", &ConcreteDescendant{})
	const msg = "the field 'name' clashes with the field 'name' from model 'model_inheritance.mfconcretebase'"
	if err == nil || !strings.Contains(err.Error(), msg) {
		t.Fatalf("Register(&ConcreteDescendant{}): %v, want an error containing %q", err, msg)
	}
}

// Ported from Django: tests/model_inheritance/test_abstract_inheritance.py::AbstractInheritanceTests.test_override_one2one_relation_auto_field_clashes
func TestAbstractOverrideOne2OneRelationAutoFieldClashes(t *testing.T) {
	type Descendant struct {
		csConcreteParent
		csAbstractParent
		CsconcreteparentPtr string `orm:"max_length=30"`
	}
	reg := orm.NewRegistry()
	if _, err := reg.RegisterApp("model_inheritance", &csConcreteParent{}); err != nil {
		t.Fatal(err)
	}
	_, err := reg.RegisterApp("model_inheritance", &Descendant{})
	const msg = "auto-generated field 'csconcreteparent_ptr' in class 'Descendant' for parent_link " +
		"to base class 'csConcreteParent' clashes with declared field of the same name"
	if err == nil || !strings.Contains(err.Error(), msg) {
		t.Fatalf("Register(&Descendant{}): %v, want an error containing %q", err, msg)
	}
}

// No Go counterpart: tests/model_inheritance/test_abstract_inheritance.py::AbstractInheritanceTests.test_abstract_model_with_regular_python_mixin_mro
// checks how Python's method resolution order treats the attributes of
// plain mixin classes.

// foStatusBase is an abstract base that declares the choices of its field
// Status in its Meta.
type foStatusBase struct {
	Status string `orm:"max_length=10"`
}

// Meta makes foStatusBase abstract and declares the choices of Status.
func (foStatusBase) Meta() orm.Meta {
	return orm.Meta{Abstract: true, Choices: map[string][]orm.Choice{
		"Status": {{Value: "draft", Label: "Draft"}, {Value: "done", Label: "Done"}},
	}}
}

// foTask embeds foStatusBase and declares a Meta of its own.
type foTask struct {
	ID int64
	foStatusBase
}

// Meta orders tasks by status.
func (foTask) Meta() orm.Meta { return orm.Meta{Ordering: []string{"status"}} }

// foNote embeds foStatusBase and replaces its field Status.
type foNote struct {
	ID int64
	foStatusBase
	Status string `orm:"max_length=20"`
}

// No Django test exists: Django declares the choices on the field of the
// base, which Go declares in the Meta of the base.
func TestAbstractBaseFieldOptions(t *testing.T) {
	task := inheritanceModel(t, &foTask{})
	djangotest.AssertEqual(t, len(field(t, task, "status").Choices), 2)
	djangotest.AssertEqual(t, task.Ordering(), []any{"status"})
	// The field of foNote replaces the one of the base, and the choices of
	// the base do not apply to it.
	djangotest.AssertEqual(t, len(field(t, inheritanceModel(t, &foNote{}), "status").Choices), 0)
}

// peMixin is a plain struct that declares no Meta.
type peMixin struct {
	Note string
}

// peModel embeds the plain struct peMixin.
type peModel struct {
	ID int64
	peMixin
}

// No Django test exists: a Python mixin without fields of a model has no Go
// counterpart, so a plain embedded struct is an error that names the fix.
func TestAbstractEmbedsPlainStruct(t *testing.T) {
	_, err := orm.NewRegistry().RegisterApp("model_inheritance", &peModel{})
	const msg = "which is neither a registered model nor an abstract base"
	if err == nil || !strings.Contains(err.Error(), msg) {
		t.Fatalf("Register(&peModel{}): %v, want an error containing %q", err, msg)
	}
}
