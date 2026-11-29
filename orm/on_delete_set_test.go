package orm_test

import (
	"context"
	"errors"
	"strings"
	"testing"

	"github.com/oliverhaas/djangogo/djangotest"
	"github.com/oliverhaas/djangogo/orm"
)

// odsTarget is the target of the foreign keys of odsRef, keyed by a code so
// that the tags can name a row.
type odsTarget struct {
	Code string `orm:"pk;max_length=10"`
}

// odsRef refers to odsTarget with the constant forms of on_delete=set and
// on_delete=set_default.
type odsRef struct {
	ID         int64
	SetValue   orm.FK[odsTarget] `orm:"on_delete=set(fallback);related_name=+"`
	SetNone    orm.FK[odsTarget] `orm:"null;on_delete=set();related_name=+"`
	SetDefault orm.FK[odsTarget] `orm:"default=fallback;on_delete=set_default;related_name=+"`
}

// errNoValue is the error of odsFailingValue.
var errNoValue = errors.New("no value")

// odsFailing refers to odsTarget with an on_delete=set whose function
// fails.
type odsFailing struct {
	ID     int64
	Target orm.FK[odsTarget] `orm:"on_delete=set;related_name=+"`
}

// Meta sets the value of target to odsFailingValue.
func (odsFailing) Meta() orm.Meta {
	return orm.Meta{OnDeleteSet: map[string]orm.ValueFunc{"target": odsFailingValue}}
}

// odsFailingValue fails with errNoValue.
func odsFailingValue(context.Context) (any, error) { return nil, errNoValue }

// odsSetFuncOnCascade names a foreign key tagged on_delete=cascade in
// Meta.OnDeleteSet.
type odsSetFuncOnCascade struct {
	ID     int64
	Target orm.FK[odsTarget] `orm:"on_delete=cascade"`
}

// Meta names target in OnDeleteSet.
func (odsSetFuncOnCascade) Meta() orm.Meta {
	return orm.Meta{OnDeleteSet: map[string]orm.ValueFunc{"target": odsFailingValue}}
}

// odsDefaultTagAndFunc gives name both a default= tag and a function of
// Meta.DefaultFunc.
type odsDefaultTagAndFunc struct {
	ID   int64
	Name string `orm:"max_length=10;default=x"`
}

// Meta names name in DefaultFunc.
func (odsDefaultTagAndFunc) Meta() orm.Meta {
	return orm.Meta{DefaultFunc: map[string]orm.ValueFunc{"name": odsFailingValue}}
}

// odsModels is the registry of the on_delete=set tests.
func odsModels() []any {
	return []any{djangotest.App("on_delete_set", &odsTarget{}, &odsRef{})}
}

// No Django test exists: on_delete=set(<value>) and the default= tag of a
// foreign key take the primary key of the target as text; the delete of the
// target gives the rows that refer to it that key, or NULL for set().
func TestOnDeleteSetConstant(t *testing.T) {
	djangotest.EachDB(t, odsModels(), func(t *testing.T, db *orm.DB) {
		ctx := context.Background()
		for _, code := range []string{"fallback", "gone"} {
			if err := orm.Query[odsTarget](db).Create(ctx, &odsTarget{Code: code}); err != nil {
				t.Fatalf("Create %s: %v", code, err)
			}
		}
		gone := func() orm.FK[odsTarget] {
			var fk orm.FK[odsTarget]
			fk.SetKey("gone")
			return fk
		}
		ref := &odsRef{SetValue: gone(), SetNone: gone()}
		if err := orm.Query[odsRef](db).Create(ctx, ref); err != nil {
			t.Fatalf("Create: %v", err)
		}
		djangotest.AssertEqual[any](t, ref.SetDefault.Key(), "fallback")
		other := &odsRef{SetValue: gone(), SetNone: gone(), SetDefault: gone()}
		if err := orm.Query[odsRef](db).Create(ctx, other); err != nil {
			t.Fatalf("Create: %v", err)
		}

		if _, err := orm.Query[odsTarget](db).Filter("pk", "gone").Delete(ctx); err != nil {
			t.Fatalf("Delete: %v", err)
		}
		for _, id := range []int64{ref.ID, other.ID} {
			got := mustGet(t, orm.Query[odsRef](db), "pk", id)
			djangotest.AssertEqual[any](t, got.SetValue.Key(), "fallback")
			djangotest.AssertEqual(t, got.SetNone.Key(), nil)
			djangotest.AssertEqual[any](t, got.SetDefault.Key(), "fallback")
		}
	})
}

// No Django test exists: an error of the function of Meta.OnDeleteSet stops
// the delete and rolls it back.
func TestOnDeleteSetFuncError(t *testing.T) {
	models := []any{djangotest.App("on_delete_set", &odsTarget{}, &odsFailing{})}
	djangotest.EachDB(t, models, func(t *testing.T, db *orm.DB) {
		ctx := context.Background()
		if err := orm.Query[odsTarget](db).Create(ctx, &odsTarget{Code: "gone"}); err != nil {
			t.Fatalf("Create: %v", err)
		}
		var fk orm.FK[odsTarget]
		fk.SetKey("gone")
		if err := orm.Query[odsFailing](db).Create(ctx, &odsFailing{Target: fk}); err != nil {
			t.Fatalf("Create: %v", err)
		}
		_, err := orm.Query[odsTarget](db).Filter("pk", "gone").Delete(ctx)
		djangotest.AssertErrorIs(t, err, errNoValue)
		djangotest.AssertEqual(t, mustCount(t, orm.Query[odsTarget](db)), int64(1))
	})
}

// No Django test exists: the registration refuses an on_delete=set or
// on_delete=set_default without a value and a Meta entry that does not fit
// its field.
func TestOnDeleteSetRegistrationErrors(t *testing.T) {
	t.Parallel()
	type setDefaultWithoutDefault struct {
		ID     int64
		Target orm.FK[odsTarget] `orm:"on_delete=set_default"`
	}
	type setWithoutValue struct {
		ID     int64
		Target orm.FK[odsTarget] `orm:"on_delete=set"`
	}
	cases := []struct {
		name  string
		model any
		want  string
	}{
		{"set_default without default", &setDefaultWithoutDefault{}, "on_delete=set_default requires a default"},
		{"set without value", &setWithoutValue{}, "on_delete=set requires a value"},
		{"OnDeleteSet on cascade", &odsSetFuncOnCascade{}, "which is not tagged on_delete=set"},
		{"default tag and DefaultFunc", &odsDefaultTagAndFunc{}, "cannot have both a default= tag and Meta.DefaultFunc"},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()
			reg := orm.NewRegistry()
			if _, err := reg.Register(&odsTarget{}); err != nil {
				t.Fatalf("Register(odsTarget): %v", err)
			}
			_, err := reg.Register(tc.model)
			if err == nil {
				err = reg.Resolve()
			}
			if err == nil || !strings.Contains(err.Error(), tc.want) {
				t.Fatalf("err = %v, want one that contains %q", err, tc.want)
			}
		})
	}
}
