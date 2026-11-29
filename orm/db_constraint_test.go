package orm_test

import (
	"context"
	"strings"
	"testing"

	"github.com/oliverhaas/djangogo/djangotest"
	"github.com/oliverhaas/djangogo/orm"
)

// dbcTarget is the target of the relations of dbcRef.
type dbcTarget struct {
	ID int64
}

// dbcRef refers to dbcTarget with a foreign key and an M2M field tagged
// db_constraint=false.
type dbcRef struct {
	ID     int64
	Target orm.FK[dbcTarget]  `orm:"on_delete=cascade;db_constraint=false"`
	Tags   orm.M2M[dbcTarget] `orm:"db_constraint=false;related_name=tagged"`
}

// dbcMembership is the through model of dbcGroup.
type dbcMembership struct {
	ID     int64
	Group  orm.FK[dbcGroup]  `orm:"on_delete=cascade"`
	Target orm.FK[dbcTarget] `orm:"on_delete=cascade"`
}

// dbcGroup has an M2M field with both a through model and
// db_constraint=false.
type dbcGroup struct {
	ID      int64
	Members orm.M2M[dbcTarget] `orm:"through=dbcMembership;db_constraint=false"`
}

// No Django test exists: CreateTables gives a foreign key tagged
// db_constraint=false and the columns of the join table of such an M2M field
// no FOREIGN KEY constraint, and the delete of the target still cascades.
func TestDBConstraintFalseCreateTables(t *testing.T) {
	models := []any{djangotest.App("db_constraint", &dbcTarget{}, &dbcRef{})}
	djangotest.EachDB(t, models, func(t *testing.T, db *orm.DB) {
		djangotest.AssertFKNotExists(t, db, "db_constraint_dbcref", "target_id", "db_constraint_dbctarget", "id")
		djangotest.AssertFKNotExists(t, db, "db_constraint_dbcref_tags", "dbcref_id", "db_constraint_dbcref", "id")
		djangotest.AssertFKNotExists(t, db, "db_constraint_dbcref_tags", "dbctarget_id", "db_constraint_dbctarget", "id")

		target := create(t, db, &dbcTarget{})
		create(t, db, &dbcRef{Target: fkTo[dbcTarget](target.ID)})
		if _, err := orm.Query[dbcTarget](db).Filter("pk", target.ID).Delete(context.Background()); err != nil {
			t.Fatalf("Delete: %v", err)
		}
		djangotest.AssertEqual(t, mustCount(t, orm.Query[dbcRef](db)), int64(0))
	})
}

// No Django test exists: the registration refuses a db_constraint value other
// than true or false, and db_constraint=false on an M2M field with a through
// model, Django's "Can't supply a through model and db_constraint=False".
func TestDBConstraintRegistrationErrors(t *testing.T) {
	t.Parallel()
	type badValue struct {
		ID     int64
		Target orm.FK[dbcTarget] `orm:"on_delete=cascade;db_constraint=no"`
	}
	type badM2MValue struct {
		ID      int64
		Targets orm.M2M[dbcTarget] `orm:"db_constraint=no"`
	}
	cases := []struct {
		name   string
		models []any
		want   string
	}{
		{"foreign key value", []any{&badValue{}}, "db_constraint must be true or false"},
		{"M2M value", []any{&badM2MValue{}}, "db_constraint must be true or false"},
		{"through", []any{&dbcGroup{}, &dbcMembership{}}, "cannot specify both through and db_constraint=false"},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()
			reg := orm.NewRegistry()
			var err error
			for _, m := range append([]any{&dbcTarget{}}, tc.models...) {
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
