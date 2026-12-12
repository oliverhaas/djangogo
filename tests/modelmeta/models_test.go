// Package modelmeta_test ports Django's tests/model_meta. It lives in its own
// package because the expected results name the models, whose names other
// tests use as well.
//
// Django's ForeignObject fields data_not_concrete_abstract,
// data_not_concrete_base and data_not_concrete_inherited have no Go
// counterpart, as djangogo has no ForeignObject, so the models leave them out
// and the expected results leave out them and their reverse relations
// fo_abstract_rel, fo_base_rel and fo_concrete_rel.
package modelmeta_test

import (
	"github.com/oliverhaas/djangogo/contrib/contenttypes"
	"github.com/oliverhaas/djangogo/djangotest"
	"github.com/oliverhaas/djangogo/orm"
)

// Relation is tests/model_meta/models.py::Relation.
//
// Go: a generic relation needs a content type field and an object id field
// on its target, which Django checks only in its system checks, so Relation
// has them for the generic relations of the persons.
type Relation struct {
	ID          int64
	ContentType orm.FK[contenttypes.ContentType] `orm:"on_delete=cascade;related_name=+"`
	ObjectID    uint32
}

// AbstractPerson is tests/model_meta/models.py::AbstractPerson. S is the
// model that embeds it, which Django's "self" names.
//
// Go: Python's test_property and test_instance_only_descriptor have no Go
// counterpart.
type AbstractPerson[S any] struct {
	DataAbstract string            `orm:"max_length=10"`
	FkAbstract   orm.FK[Relation]  `orm:"on_delete=cascade;related_name=fk_abstract_rel"`
	M2mAbstract  orm.M2M[Relation] `orm:"related_name=m2m_abstract_rel"`

	FriendsAbstract   orm.M2M[S] `orm:"symmetrical=true"`
	FollowingAbstract orm.M2M[S] `orm:"related_name=followers_abstract;symmetrical=false"`

	ContentTypeAbstract   orm.FK[contenttypes.ContentType] `orm:"on_delete=cascade;related_name=+"`
	ObjectIDAbstract      uint32
	ContentObjectAbstract contenttypes.GenericForeignKey `orm:"ct_field=content_type_abstract;fk_field=object_id_abstract"`

	GenericRelationAbstract contenttypes.GenericRelation[Relation]
}

// Meta makes AbstractPerson an abstract base.
func (AbstractPerson[S]) Meta() orm.Meta { return orm.Meta{Abstract: true} }

// BasePerson is tests/model_meta/models.py::BasePerson.
type BasePerson struct {
	ID int64
	AbstractPerson[BasePerson]

	DataBase string            `orm:"max_length=10"`
	FkBase   orm.FK[Relation]  `orm:"on_delete=cascade;related_name=fk_base_rel"`
	M2mBase  orm.M2M[Relation] `orm:"related_name=m2m_base_rel"`

	FriendsBase   orm.M2M[BasePerson] `orm:"symmetrical=true"`
	FollowingBase orm.M2M[BasePerson] `orm:"related_name=followers_base;symmetrical=false"`

	ContentTypeBase   orm.FK[contenttypes.ContentType] `orm:"on_delete=cascade;related_name=+"`
	ObjectIDBase      uint32
	ContentObjectBase contenttypes.GenericForeignKey `orm:"ct_field=content_type_base;fk_field=object_id_base"`

	GenericRelationBase contenttypes.GenericRelation[Relation]
}

// Person is tests/model_meta/models.py::Person.
type Person struct {
	BasePerson

	DataInherited string            `orm:"max_length=10"`
	FkInherited   orm.FK[Relation]  `orm:"on_delete=cascade;related_name=fk_concrete_rel"`
	M2mInherited  orm.M2M[Relation] `orm:"related_name=m2m_concrete_rel"`

	FriendsInherited   orm.M2M[Person] `orm:"symmetrical=true"`
	FollowingInherited orm.M2M[Person] `orm:"related_name=followers_concrete;symmetrical=false"`

	ContentTypeConcrete   orm.FK[contenttypes.ContentType] `orm:"on_delete=cascade;related_name=+"`
	ObjectIDConcrete      uint32
	ContentObjectConcrete contenttypes.GenericForeignKey `orm:"ct_field=content_type_concrete;fk_field=object_id_concrete"`

	GenericRelationConcrete contenttypes.GenericRelation[Relation]
}

// Meta sets the verbose name of Person.
func (Person) Meta() orm.Meta { return orm.Meta{VerboseName: "Person"} }

// ProxyPerson is tests/model_meta/models.py::ProxyPerson.
type ProxyPerson struct{ Person }

// Meta makes ProxyPerson a proxy of Person.
func (ProxyPerson) Meta() orm.Meta { return orm.Meta{Proxy: true} }

// PersonThroughProxySubclass is
// tests/model_meta/models.py::PersonThroughProxySubclass.
type PersonThroughProxySubclass struct{ ProxyPerson }

// Relating is tests/model_meta/models.py::Relating.
type Relating struct {
	ID int64

	Baseperson       orm.FK[BasePerson] `orm:"on_delete=cascade;related_name=relating_baseperson"`
	BasepersonHidden orm.FK[BasePerson] `orm:"on_delete=cascade;related_name=+"`

	Person       orm.FK[Person] `orm:"on_delete=cascade;related_name=relating_person"`
	PersonHidden orm.FK[Person] `orm:"on_delete=cascade;related_name=+"`

	Proxyperson       orm.FK[ProxyPerson] `orm:"on_delete=cascade;related_name=relating_proxyperson"`
	ProxypersonHidden orm.FK[ProxyPerson] `orm:"on_delete=cascade;related_name=relating_proxyperson_hidden+"`

	Basepeople       orm.M2M[BasePerson] `orm:"related_name=relating_basepeople"`
	BasepeopleHidden orm.M2M[BasePerson] `orm:"related_name=+"`

	People       orm.M2M[Person] `orm:"related_name=relating_people"`
	PeopleHidden orm.M2M[Person] `orm:"related_name=+"`
}

// CommonAncestor is tests/model_meta/models.py::CommonAncestor.
type CommonAncestor struct {
	ID int64
}

// FirstParent is tests/model_meta/models.py::FirstParent.
type FirstParent struct {
	CommonAncestor `orm:"parent_link=first_ancestor"`
}

// SecondParent is tests/model_meta/models.py::SecondParent.
type SecondParent struct {
	CommonAncestor `orm:"parent_link=second_ancestor"`
}

// Child is tests/model_meta/models.py::Child, a child of FirstParent and
// SecondParent.
type Child struct {
	FirstParent
	SecondParent
}

// models returns the models of Django's model_meta test app.
func models() []any {
	return []any{
		contenttypes.App{},
		djangotest.App("model_meta",
			&Relation{}, &BasePerson{}, &Person{}, &ProxyPerson{},
			&PersonThroughProxySubclass{}, &Relating{},
			&CommonAncestor{}, &FirstParent{}, &SecondParent{}, &Child{}),
	}
}
