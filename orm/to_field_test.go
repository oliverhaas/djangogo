package orm_test

import (
	"strings"
	"testing"

	"github.com/oliverhaas/djangogo/djangotest"
	"github.com/oliverhaas/djangogo/orm"
)

// tfTarget is the target of the relations of the to_field tests: a model
// with a unique field besides its primary key.
type tfTarget struct {
	ID   int64
	Name string `orm:"max_length=20;unique"`
}

// tfRef refers to the field name of tfTarget with a foreign key and a
// one-to-one field.
type tfRef struct {
	ID     int64
	Target orm.FK[tfTarget]  `orm:"on_delete=cascade;to_field=name"`
	Single orm.O2O[tfTarget] `orm:"null;on_delete=set_null;to_field=name;related_name=single"`
}

// tfChild is a child of tfTarget under multi-table inheritance.
type tfChild struct {
	tfTarget
	Extra string `orm:"max_length=20;unique"`
}

// tfMembership is a through model whose foreign key to tfTarget names a
// to_field.
type tfMembership struct {
	ID     int64
	Group  orm.FK[tfGroup]  `orm:"on_delete=cascade"`
	Target orm.FK[tfTarget] `orm:"on_delete=cascade;to_field=name"`
}

// tfGroup has an M2M field through tfMembership.
type tfGroup struct {
	ID      int64
	Members orm.M2M[tfTarget] `orm:"through=tfMembership"`
}

// No Django test exists: CreateTables gives a foreign key and a one-to-one
// field with to_field= a column of the type of the target field and a
// FOREIGN KEY constraint that references that field.
func TestToFieldCreateTables(t *testing.T) {
	models := []any{djangotest.App("to_field", &tfTarget{}, &tfRef{})}
	djangotest.EachDB(t, models, func(t *testing.T, db *orm.DB) {
		djangotest.AssertFKExists(t, db, "to_field_tfref", "target_id", "to_field_tftarget", "name")
		djangotest.AssertFKExists(t, db, "to_field_tfref", "single_id", "to_field_tftarget", "name")

		target := create(t, db, &tfTarget{Name: "a"})
		ref := create(t, db, &tfRef{Target: fkOf(target), Single: o2oOf(target)})
		djangotest.AssertEqual(t, ref.Target.Key(), any("a"))
		djangotest.AssertEqual(t, ref.Single.Key(), any("a"))
	})
}

// No Django test exists for a ForeignKey: the registration refuses a
// to_field that names no field of the target with the message of Django's
// check fields.E312, which
// tests/invalid_models_tests/test_relative_fields.py::RelativeFieldTests.test_to_fields_exist
// covers for a ForeignObject. It also refuses an empty to_field, a to_field
// that names a field the target inherits from a parent model, and a foreign
// key with to_field in the through model of an M2M field, which the ORM does
// not support yet.
func TestToFieldRegistrationErrors(t *testing.T) {
	t.Parallel()
	type missing struct {
		ID     int64
		Target orm.FK[tfTarget] `orm:"on_delete=cascade;to_field=bad"`
	}
	type empty struct {
		ID     int64
		Target orm.FK[tfTarget] `orm:"on_delete=cascade;to_field="`
	}
	type inherited struct {
		ID    int64
		Child orm.FK[tfChild] `orm:"on_delete=cascade;to_field=name"`
	}
	cases := []struct {
		name   string
		models []any
		want   string
	}{
		{"missing", []any{&missing{}}, "The to_field 'bad' doesn't exist on the related model"},
		{"empty", []any{&empty{}}, "to_field must not be empty"},
		{"inherited", []any{&tfChild{}, &inherited{}}, "to_field name is a field that tfChild inherits from tfTarget"},
		{"through", []any{&tfGroup{}, &tfMembership{}}, "which a many-to-many relation does not support"},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()
			reg := orm.NewRegistry()
			var err error
			for _, m := range append([]any{&tfTarget{}}, tc.models...) {
				if _, err = reg.Register(m); err != nil {
					break
				}
			}
			if err == nil {
				err = reg.Resolve()
			}
			if err == nil || !strings.Contains(err.Error(), tc.want) {
				t.Fatalf("err = %v, want one that contains %q", err, tc.want)
			}
		})
	}
}
