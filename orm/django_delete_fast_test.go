package orm_test

import (
	"context"
	"errors"
	"fmt"
	"strings"
	"testing"

	"github.com/oliverhaas/djangogo/contrib/contenttypes"
	"github.com/oliverhaas/djangogo/djangotest"
	"github.com/oliverhaas/djangogo/orm"
)

// Ports of Django's tests/delete/tests.py that count queries or deleted
// rows. Go deletes through querysets: a Delete that needs the collector
// selects the primary keys of the rows of its queryset first, one query
// more than Django's Model.delete, which has the instance.

// deleteCounted runs Delete on qs with CountDeleted and returns the number
// of deleted rows and the counts of the models.
func deleteCounted[X any](t *testing.T, qs *orm.QuerySet[X]) (int64, map[string]int64) {
	t.Helper()
	var counts map[string]int64
	n, err := qs.Delete(context.Background(), orm.CountDeleted(&counts))
	if err != nil {
		t.Fatalf("Delete: %v", err)
	}
	return n, counts
}

// deleteThrough returns the queryset of the rows of the through model of the
// many-to-many field name of M.
func deleteThrough(t *testing.T, db *orm.DB, name string) *orm.ModelQuerySet {
	t.Helper()
	m, _ := db.Registry().ModelOf(&M{})
	f, ok := m.ManyToManyField(name)
	if !ok {
		t.Fatalf("M has no many-to-many field %q", name)
	}
	return orm.QueryModel(db, f.Rel.Through)
}

// deleteModelCount returns the number of rows of qs.
func deleteModelCount(t *testing.T, qs *orm.ModelQuerySet) int64 {
	t.Helper()
	n, err := qs.Count(context.Background())
	if err != nil {
		t.Fatalf("Count: %v", err)
	}
	return n
}

// Ported from Django: tests/delete/tests.py::OnDeleteTests.test_restrict_gfk_no_fast_delete
func TestDeleteRestrictGFKNoFastDelete(t *testing.T) {
	djangotest.EachDB(t, deleteModels(), func(t *testing.T, db *orm.DB) {
		ctx := context.Background()
		deleteTop := create(t, db, &DeleteTop{})
		genericB1 := &GenericB1{}
		if err := contenttypes.SetObject(ctx, db, genericB1, "generic_delete_top", deleteTop); err != nil {
			t.Fatal(err)
		}
		create(t, db, genericB1)
		genericB2 := &GenericB2{}
		if err := contenttypes.SetObject(ctx, db, genericB2, "generic_delete_top", deleteTop); err != nil {
			t.Fatal(err)
		}
		create(t, db, genericB2)
		bottom := &GenericDeleteBottom{GenericB1: fkTo[GenericB1](genericB1.ID)}
		if err := contenttypes.SetObject(ctx, db, bottom, "generic_b2", genericB2); err != nil {
			t.Fatal(err)
		}
		create(t, db, bottom)

		_, err := orm.Query[GenericB1](db).Filter("pk", genericB1.ID).Delete(ctx)
		var re *orm.RestrictedError
		if !errors.As(err, &re) {
			t.Fatalf("Delete error = %v, want a RestrictedError", err)
		}
		djangotest.AssertEqual(t, re.Message,
			"Cannot delete some instances of model 'GenericB1' because they are referenced through restricted foreign keys: 'GenericDeleteBottom.generic_b1'.")
		djangotest.AssertEqual(t, len(re.RestrictedObjects), 1)
		djangotest.AssertEqual(t, re.RestrictedObjects[0].(GenericDeleteBottom).ID, bottom.ID)
		djangotest.AssertEqual(t, mustExists(t, orm.Query[DeleteTop](db)), true)
		djangotest.AssertEqual(t, mustExists(t, orm.Query[GenericB1](db)), true)
		djangotest.AssertEqual(t, mustExists(t, orm.Query[GenericB2](db)), true)
		djangotest.AssertEqual(t, mustExists(t, orm.Query[GenericDeleteBottom](db)), true)
		// Object referenced also with CASCADE relationship can be deleted.
		mustDelete(t, orm.Query[DeleteTop](db).Filter("pk", deleteTop.ID))
		djangotest.AssertEqual(t, mustExists(t, orm.Query[DeleteTop](db)), false)
		djangotest.AssertEqual(t, mustExists(t, orm.Query[GenericB1](db)), false)
		djangotest.AssertEqual(t, mustExists(t, orm.Query[GenericB2](db)), false)
		djangotest.AssertEqual(t, mustExists(t, orm.Query[GenericDeleteBottom](db)), false)
	})
}

// No Go counterpart: tests/delete/tests.py::DeletionTests.test_pk_none
// and tests/delete/tests.py::FastDeleteTests.test_fast_delete_instance_set_pk_none:
// Delete runs on a queryset, so there is no instance to delete without a
// primary key or to clear the primary key of, and the Collector is
// internal.

// Ported from Django: tests/delete/tests.py::DeletionTests.test_m2m
func TestDeleteM2M(t *testing.T) {
	djangotest.EachDB(t, deleteModels(), func(t *testing.T, db *orm.DB) {
		ctx := context.Background()
		m := create(t, db, &M{})
		r := create(t, db, &R{})
		create(t, db, &MR{M: fkTo[M](m.ID), R: fkTo[R](r.ID)})
		mustDelete(t, orm.Query[R](db).Filter("pk", r.ID))
		djangotest.AssertEqual(t, mustExists(t, orm.Query[MR](db)), false)

		r = create(t, db, &R{})
		create(t, db, &MR{M: fkTo[M](m.ID), R: fkTo[R](r.ID)})
		mustDelete(t, orm.Query[M](db).Filter("pk", m.ID))
		djangotest.AssertEqual(t, mustExists(t, orm.Query[MR](db)), false)

		m = create(t, db, &M{})
		r = create(t, db, &R{})
		if err := orm.Many[R](db, m, "m2m").Add(ctx, r); err != nil {
			t.Fatalf("Add: %v", err)
		}
		mustDelete(t, orm.Query[R](db).Filter("pk", r.ID))
		djangotest.AssertEqual(t, deleteModelCount(t, deleteThrough(t, db, "m2m")), int64(0))

		r = create(t, db, &R{})
		if err := orm.Many[R](db, m, "m2m").Add(ctx, r); err != nil {
			t.Fatalf("Add: %v", err)
		}
		mustDelete(t, orm.Query[M](db).Filter("pk", m.ID))
		djangotest.AssertEqual(t, deleteModelCount(t, deleteThrough(t, db, "m2m")), int64(0))

		m = create(t, db, &M{})
		r = create(t, db, &R{})
		create(t, db, &MRNull{M: fkTo[M](m.ID), R: fkTo[R](r.ID)})
		mustDelete(t, orm.Query[R](db).Filter("pk", r.ID))
		djangotest.AssertEqual(t, mustExists(t, orm.Query[MRNull](db)), true)
		exists, err := orm.Many[R](db, m, "m2m_through_null").Exists(ctx)
		if err != nil {
			t.Fatalf("Exists: %v", err)
		}
		djangotest.AssertEqual(t, exists, false)
	})
}

// Ported from Django: tests/delete/tests.py::DeletionTests.test_instance_update
//
// Go: Delete runs on a queryset, so there is no instance whose primary key
// becomes nil. The rows that a SET_NULL foreign key referred to keep the
// relation as NULL.
func TestDeleteInstanceUpdate(t *testing.T) {
	djangotest.EachDB(t, deleteModels(), func(t *testing.T, db *orm.DB) {
		var setNullSets [][]int64
		cancel := orm.OnPreDelete[R](func(ctx context.Context, obj *R) error {
			pks, err := orm.Query[A](db).Filter("set_null", obj.ID).ValuesList("pk").Flat(ctx)
			if err != nil {
				return err
			}
			var ids []int64
			for _, pk := range pks {
				ids = append(ids, pk.(int64))
			}
			setNullSets = append(setNullSets, ids)
			return nil
		})
		defer cancel()

		a := createA(t, db, "update_setnull")
		mustDelete(t, orm.Query[R](db).Filter("pk", a.SetNull.PK()))
		a = createA(t, db, "update_cascade")
		mustDelete(t, orm.Query[R](db).Filter("pk", a.Cascade.PK()))

		djangotest.AssertEqual(t, len(setNullSets) > 0, true)
		for _, ids := range setNullSets {
			rows, err := orm.Query[A](db).Filter("id__in", ids).All(context.Background())
			if err != nil {
				t.Fatalf("All: %v", err)
			}
			for _, row := range rows {
				if key := row.SetNull.Key(); key != nil {
					t.Errorf("A %d: set_null = %v, want NULL", row.ID, key)
				}
			}
		}
	})
}

// Ported from Django: tests/delete/tests.py::DeletionTests.test_deletion_order
//
// Go: Django's test appends the post_delete calls to pre_delete_order and
// the pre_delete calls to post_delete_order. Here each list holds the calls
// of its own signal.
func TestDeleteDeletionOrder(t *testing.T) {
	djangotest.EachDB(t, deleteModels(), func(t *testing.T, db *orm.DB) {
		var preOrder, postOrder []string
		logPre := func(model string, pk int64) { preOrder = append(preOrder, fmt.Sprintf("%s %d", model, pk)) }
		logPost := func(model string, pk int64) { postOrder = append(postOrder, fmt.Sprintf("%s %d", model, pk)) }
		cancels := []func(){
			orm.OnPreDelete[T](func(_ context.Context, o *T) error { logPre("T", o.ID); return nil }),
			orm.OnPreDelete[RChild](func(_ context.Context, o *RChild) error { logPre("RChild", o.ID); return nil }),
			orm.OnPreDelete[S](func(_ context.Context, o *S) error { logPre("S", o.ID); return nil }),
			orm.OnPreDelete[R](func(_ context.Context, o *R) error { logPre("R", o.ID); return nil }),
			orm.OnPostDelete[T](func(_ context.Context, o *T) error { logPost("T", o.ID); return nil }),
			orm.OnPostDelete[RChild](func(_ context.Context, o *RChild) error { logPost("RChild", o.ID); return nil }),
			orm.OnPostDelete[S](func(_ context.Context, o *S) error { logPost("S", o.ID); return nil }),
			orm.OnPostDelete[R](func(_ context.Context, o *R) error { logPost("R", o.ID); return nil }),
		}
		defer func() {
			for _, cancel := range cancels {
				cancel()
			}
		}()

		r := create(t, db, &R{})
		s1 := create(t, db, &S{R: fkTo[R](r.ID)})
		s2 := create(t, db, &S{R: fkTo[R](r.ID)})
		t1 := create(t, db, &T{S: fkTo[S](s1.ID)})
		t2 := create(t, db, &T{S: fkTo[S](s2.ID)})
		// SaveRaw inserts the row of RChild for the row of R, as Django's
		// RChild.objects.create(r_ptr=r) does.
		rchild := &RChild{R: *r}
		if err := orm.SaveRaw(context.Background(), db, rchild); err != nil {
			t.Fatalf("SaveRaw: %v", err)
		}
		mustDelete(t, orm.Query[R](db).Filter("pk", r.ID))
		djangotest.AssertEqual(t, postOrder, []string{
			fmt.Sprintf("T %d", t2.ID),
			fmt.Sprintf("T %d", t1.ID),
			fmt.Sprintf("RChild %d", rchild.ID),
			fmt.Sprintf("S %d", s2.ID),
			fmt.Sprintf("S %d", s1.ID),
			fmt.Sprintf("R %d", r.ID),
		})
		djangotest.AssertEqual(t, preOrder, []string{
			fmt.Sprintf("T %d", t1.ID),
			fmt.Sprintf("T %d", t2.ID),
			fmt.Sprintf("RChild %d", rchild.ID),
			fmt.Sprintf("S %d", s1.ID),
			fmt.Sprintf("S %d", s2.ID),
			fmt.Sprintf("R %d", r.ID),
		})
	})
}

// Ported from Django: tests/delete/tests.py::DeletionTests.test_can_defer_constraint_checks
//
// Go: 5 queries, Django's 3 plus the primary keys of the avatar and the
// load of the users for the PostDelete handler, which Django's collector
// loads with their primary keys. As in Django, no UPDATE nulls the avatar of
// the user.
func TestDeleteCanDeferConstraintChecks(t *testing.T) {
	djangotest.EachDB(t, deleteModels(), func(t *testing.T, db *orm.DB) {
		a := create(t, db, &Avatar{})
		create(t, db, &User{Avatar: fkTo[Avatar](a.ID)})
		calls := 0
		cancel := orm.OnPostDelete[User](func(context.Context, *User) error { calls++; return nil })
		defer cancel()
		qc := djangotest.CaptureQueries(db)
		mustDelete(t, orm.Query[Avatar](db).Filter("pk", a.ID))
		qc.Stop()
		djangotest.AssertEqual(t, qc.Len(), 5)
		for _, q := range qc.Queries() {
			if strings.HasPrefix(q.SQL, "UPDATE") {
				t.Errorf("unexpected update: %s", q.SQL)
			}
		}
		djangotest.AssertEqual(t, mustExists(t, orm.Query[User](db)), false)
		djangotest.AssertEqual(t, mustExists(t, orm.Query[Avatar](db)), false)
		djangotest.AssertEqual(t, calls, 1)
	})
}

// No Go counterpart: tests/delete/tests.py::DeletionTests.test_cannot_defer_constraint_checks:
// SQLite and PostgreSQL both defer constraint checks.

// Ported from Django: tests/delete/tests.py::DeletionTests.test_hidden_related
func TestDeleteHiddenRelated(t *testing.T) {
	djangotest.EachDB(t, deleteModels(), func(t *testing.T, db *orm.DB) {
		r := create(t, db, &R{})
		h := create(t, db, &HiddenUser{R: fkTo[R](r.ID)})
		create(t, db, &HiddenUserProfile{User: fkTo[HiddenUser](h.ID)})
		mustDelete(t, orm.Query[R](db).Filter("pk", r.ID))
		djangotest.AssertEqual(t, mustCount(t, orm.Query[HiddenUserProfile](db)), int64(0))
	})
}

// ceilDiv returns n divided by d, rounded up.
func ceilDiv(n, d int) int { return (n + d - 1) / d }

// Ported from Django: tests/delete/tests.py::DeletionTests.test_large_delete
//
// Go: the primary keys of the avatars, then per batch of the parameter limit
// one fast delete of the users and one delete of the avatars. Django deletes
// the avatars in batches of GET_ITERATOR_CHUNK_SIZE.
func TestDeleteLargeDelete(t *testing.T) {
	djangotest.EachDB(t, deleteModels(), func(t *testing.T, db *orm.DB) {
		const testSize = 2000
		objs := make([]*Avatar, testSize)
		for i := range objs {
			objs[i] = &Avatar{}
		}
		if err := orm.Query[Avatar](db).BulkCreate(context.Background(), objs); err != nil {
			t.Fatalf("BulkCreate: %v", err)
		}
		batches := ceilDiv(testSize, bcMaxBatch(db, 1, testSize))
		djangotest.AssertNumQueries(t, db, 1+2*batches, func() { mustDelete(t, orm.Query[Avatar](db)) })
		djangotest.AssertEqual(t, mustExists(t, orm.Query[Avatar](db)), false)
	})
}

// Ported from Django: tests/delete/tests.py::DeletionTests.test_large_delete_related
//
// Go: the primary key of s and the primary keys of the T rows, then per
// batch of the parameter limit one fast delete of the U rows and one delete
// of the T rows, then the delete of s.
func TestDeleteLargeDeleteRelated(t *testing.T) {
	djangotest.EachDB(t, deleteModels(), func(t *testing.T, db *orm.DB) {
		const testSize = 2000
		s := create(t, db, &S{R: fkTo[R](create(t, db, &R{}).ID)})
		objs := make([]*T, testSize)
		for i := range objs {
			objs[i] = &T{S: fkTo[S](s.ID)}
		}
		if err := orm.Query[T](db).BulkCreate(context.Background(), objs); err != nil {
			t.Fatalf("BulkCreate: %v", err)
		}
		batches := ceilDiv(testSize, bcMaxBatch(db, 1, testSize))
		djangotest.AssertNumQueries(t, db, 3+2*batches, func() { mustDelete(t, orm.Query[S](db).Filter("pk", s.ID)) })
		djangotest.AssertEqual(t, mustExists(t, orm.Query[S](db)), false)
		djangotest.AssertEqual(t, mustExists(t, orm.Query[T](db)), false)
	})
}

// Ported from Django: tests/delete/tests.py::DeletionTests.test_model_delete_returns_num_rows
func TestDeleteModelDeleteReturnsNumRows(t *testing.T) {
	djangotest.EachDB(t, deleteModels(), func(t *testing.T, db *orm.DB) {
		ctx := context.Background()
		r := create(t, db, &R{})
		h1 := create(t, db, &HiddenUser{R: fkTo[R](r.ID)})
		h2 := create(t, db, &HiddenUser{R: fkTo[R](r.ID)})
		create(t, db, &HiddenUser{R: fkTo[R](r.ID)})
		create(t, db, &HiddenUserProfile{User: fkTo[HiddenUser](h1.ID)})
		create(t, db, &HiddenUserProfile{User: fkTo[HiddenUser](h2.ID)})
		m1 := create(t, db, &M{})
		m2 := create(t, db, &M{})
		create(t, db, &MR{R: fkTo[R](r.ID), M: fkTo[M](m1.ID)})
		if err := orm.Many[M](db, r, "m_set").Add(ctx, m1, m2); err != nil {
			t.Fatalf("Add: %v", err)
		}
		existed := map[string]int64{
			"delete.R":                 mustCount(t, orm.Query[R](db)),
			"delete.HiddenUser":        mustCount(t, orm.Query[HiddenUser](db)),
			"delete.MR":                mustCount(t, orm.Query[MR](db)),
			"delete.HiddenUserProfile": mustCount(t, orm.Query[HiddenUserProfile](db)),
			"delete.M_m2m":             deleteModelCount(t, deleteThrough(t, db, "m2m")),
		}
		var sum int64
		for _, v := range existed {
			sum += v
		}
		deleted, counts := deleteCounted(t, orm.Query[R](db).Filter("pk", r.ID))
		djangotest.AssertEqual(t, deleted, sum)
		djangotest.AssertEqual(t, counts, existed)
	})
}

// Ported from Django: tests/delete/tests.py::DeletionTests.test_proxied_model_duplicate_queries
//
// Go: 3 queries, Django's 2 plus the primary keys of the avatar.
func TestDeleteProxiedModelDuplicateQueries(t *testing.T) {
	djangotest.EachDB(t, deleteModels(), func(t *testing.T, db *orm.DB) {
		avatar := create(t, db, &Avatar{})
		djangotest.AssertNumQueries(t, db, 3, func() { mustDelete(t, orm.Query[Avatar](db).Filter("pk", avatar.ID)) })
	})
}

// Ported from Django: tests/delete/tests.py::DeletionTests.test_only_referenced_fields_selected
//
// Go: 3 queries, Django's 2 plus the primary keys of the origin. The
// collector selects the primary keys of the referrers only, also when
// delete handlers are connected: Delete loads the rows of a model with
// handlers before it fires them, and there are none here.
func TestDeleteOnlyReferencedFieldsSelected(t *testing.T) {
	djangotest.EachDB(t, deleteModels(), func(t *testing.T, db *orm.DB) {
		check := func(t *testing.T) {
			t.Helper()
			origin := create(t, db, &Origin{})
			qc := djangotest.CaptureQueries(db)
			mustDelete(t, orm.Query[Origin](db).Filter("pk", origin.ID))
			qc.Stop()
			queries := qc.Queries()
			djangotest.AssertEqual(t, len(queries), 3)
			if sql := queries[1].SQL; !strings.Contains(sql, "referrer") || strings.Contains(sql, "large_field") {
				t.Errorf("collection query = %s, want the primary keys of the referrers only", sql)
			}
		}
		check(t)
		for _, signal := range []string{"pre_delete", "post_delete"} {
			t.Run(signal, func(t *testing.T) {
				receiver := func(context.Context, *Referrer) error { return nil }
				var cancel func()
				if signal == "pre_delete" {
					cancel = orm.OnPreDelete[Referrer](receiver)
				} else {
					cancel = orm.OnPostDelete[Referrer](receiver)
				}
				defer cancel()
				check(t)
			})
		}
	})
}

// Ported from Django: tests/delete/tests.py::FastDeleteTests.test_fast_delete_all
func TestDeleteFastDeleteAll(t *testing.T) {
	djangotest.EachDB(t, deleteModels(), func(t *testing.T, db *orm.DB) {
		qc := djangotest.CaptureQueries(db)
		mustDelete(t, orm.Query[User](db))
		qc.Stop()
		queries := qc.Queries()
		djangotest.AssertEqual(t, len(queries), 1)
		// No subqueries is used when performing a full delete.
		if strings.Contains(queries[0].SQL, "SELECT") {
			t.Errorf("full delete uses a subquery: %s", queries[0].SQL)
		}
	})
}

// Ported from Django: tests/delete/tests.py::FastDeleteTests.test_fast_delete_fk
//
// Go: 3 queries, Django's 2 plus the primary keys of the avatar.
func TestDeleteFastDeleteFK(t *testing.T) {
	djangotest.EachDB(t, deleteModels(), func(t *testing.T, db *orm.DB) {
		a := create(t, db, &Avatar{})
		create(t, db, &User{Avatar: fkTo[Avatar](a.ID)})
		// 1 query to fast-delete the user
		// 1 query to delete the avatar
		djangotest.AssertNumQueries(t, db, 3, func() { mustDelete(t, orm.Query[Avatar](db).Filter("pk", a.ID)) })
		djangotest.AssertEqual(t, mustExists(t, orm.Query[User](db)), false)
		djangotest.AssertEqual(t, mustExists(t, orm.Query[Avatar](db)), false)
	})
}

// deleteM2MFrom checks that deleting an M2MFrom with a related M2MTo fast
// deletes the rows of the through model: 3 queries, Django's 2 plus the
// primary keys of the M2MFrom.
func deleteM2MFrom(t *testing.T, db *orm.DB) {
	t.Helper()
	to := create(t, db, &M2MTo{})
	from := create(t, db, &M2MFrom{})
	if err := orm.Many[M2MTo](db, from, "m2m").Add(context.Background(), to); err != nil {
		t.Fatalf("Add: %v", err)
	}
	// 1 to delete f, 1 to fast-delete m2m for f
	djangotest.AssertNumQueries(t, db, 3, func() { mustDelete(t, orm.Query[M2MFrom](db).Filter("pk", from.ID)) })
}

// Ported from Django: tests/delete/tests.py::FastDeleteTests.test_fast_delete_m2m
func TestDeleteFastDeleteM2M(t *testing.T) {
	djangotest.EachDB(t, deleteModels(), deleteM2MFrom)
}

// Ported from Django: tests/delete/tests.py::FastDeleteTests.test_fast_delete_revm2m
//
// Go: Django's test deletes the M2MFrom as test_fast_delete_m2m does.
func TestDeleteFastDeleteRevM2M(t *testing.T) {
	djangotest.EachDB(t, deleteModels(), deleteM2MFrom)
}

// Ported from Django: tests/delete/tests.py::FastDeleteTests.test_fast_delete_qs
func TestDeleteFastDeleteQS(t *testing.T) {
	djangotest.EachDB(t, deleteModels(), func(t *testing.T, db *orm.DB) {
		u1 := create(t, db, &User{})
		u2 := create(t, db, &User{})
		djangotest.AssertNumQueries(t, db, 1, func() { mustDelete(t, orm.Query[User](db).Filter("pk", u1.ID)) })
		djangotest.AssertEqual(t, mustCount(t, orm.Query[User](db)), int64(1))
		djangotest.AssertEqual(t, mustExists(t, orm.Query[User](db).Filter("pk", u2.ID)), true)
	})
}

// Ported from Django: tests/delete/tests.py::FastDeleteTests.test_fast_delete_joined_qs
func TestDeleteFastDeleteJoinedQS(t *testing.T) {
	djangotest.EachDB(t, deleteModels(), func(t *testing.T, db *orm.DB) {
		desc := "a"
		a := create(t, db, &Avatar{Desc: &desc})
		create(t, db, &User{Avatar: fkTo[Avatar](a.ID)})
		u2 := create(t, db, &User{})
		djangotest.AssertNumQueries(t, db, 1, func() { mustDelete(t, orm.Query[User](db).Filter("avatar__desc", "a")) })
		djangotest.AssertEqual(t, mustCount(t, orm.Query[User](db)), int64(1))
		djangotest.AssertEqual(t, mustExists(t, orm.Query[User](db).Filter("pk", u2.ID)), true)
	})
}

// Ported from Django: tests/delete/tests.py::FastDeleteTests.test_fast_delete_large_batch
//
// Go: 3 queries for the avatar, Django's 2 plus its primary key.
func TestDeleteFastDeleteLargeBatch(t *testing.T) {
	djangotest.EachDB(t, deleteModels(), func(t *testing.T, db *orm.DB) {
		ctx := context.Background()
		users := make([]*User, 2000)
		for i := range users {
			users[i] = &User{}
		}
		if err := orm.Query[User](db).BulkCreate(ctx, users); err != nil {
			t.Fatalf("BulkCreate: %v", err)
		}
		// No problems here - we aren't going to cascade, so we will fast
		// delete the objects in a single query.
		djangotest.AssertNumQueries(t, db, 1, func() { mustDelete(t, orm.Query[User](db)) })
		desc := "a"
		a := create(t, db, &Avatar{Desc: &desc})
		users = make([]*User, 2000)
		for i := range users {
			users[i] = &User{Avatar: fkTo[Avatar](a.ID)}
		}
		if err := orm.Query[User](db).BulkCreate(ctx, users); err != nil {
			t.Fatalf("BulkCreate: %v", err)
		}
		// We don't hit parameter amount limits for a, so just one query for
		// that + fast delete of the related objs.
		djangotest.AssertNumQueries(t, db, 3, func() { mustDelete(t, orm.Query[Avatar](db).Filter("pk", a.ID)) })
		djangotest.AssertEqual(t, mustCount(t, orm.Query[User](db)), int64(0))
	})
}

// Ported from Django: tests/delete/tests.py::FastDeleteTests.test_fast_delete_empty_no_update_can_self_select
func TestDeleteFastDeleteEmptyNoUpdateCanSelfSelect(t *testing.T) {
	djangotest.EachDB(t, deleteModels(), func(t *testing.T, db *orm.DB) {
		djangotest.AssertNumQueries(t, db, 1, func() {
			n, counts := deleteCounted(t, orm.Query[User](db).Filter("avatar__desc", "missing"))
			djangotest.AssertEqual(t, n, int64(0))
			djangotest.AssertEqual(t, counts, map[string]int64{})
		})
	})
}

// Ported from Django: tests/delete/tests.py::FastDeleteTests.test_fast_delete_combined_relationships
//
// Go: 4 queries, Django's 2 plus the primary keys of the referrer and the
// values of unique_field, the target of other_referrer. One DELETE removes
// the SecondReferrer rows of both foreign keys.
func TestDeleteFastDeleteCombinedRelationships(t *testing.T) {
	djangotest.EachDB(t, deleteModels(), func(t *testing.T, db *orm.DB) {
		origin := create(t, db, &Origin{})
		referrer := create(t, db, &Referrer{Origin: fkTo[Origin](origin.ID), UniqueField: 42})
		qc := djangotest.CaptureQueries(db)
		mustDelete(t, orm.Query[Referrer](db).Filter("pk", referrer.ID))
		qc.Stop()
		djangotest.AssertEqual(t, qc.Len(), 4)
		var combined int
		for _, q := range qc.Queries() {
			if strings.Contains(q.SQL, "secondreferrer") {
				combined++
				if !strings.Contains(q.SQL, " OR ") {
					t.Errorf("fast delete = %s, want both foreign keys in one statement", q.SQL)
				}
			}
		}
		djangotest.AssertEqual(t, combined, 1)
	})
}

// Ported from Django: tests/delete/tests.py::FastDeleteTests.test_fast_delete_aggregation
func TestDeleteFastDeleteAggregation(t *testing.T) {
	djangotest.EachDB(t, deleteModels(), func(t *testing.T, db *orm.DB) {
		create(t, db, &Base{})
		djangotest.AssertNumQueries(t, db, 1, func() {
			n, counts := deleteCounted(t, orm.Query[Base](db).Annotate("rels_count", orm.Count("rels")).Filter("rels_count", 0))
			djangotest.AssertEqual(t, n, int64(1))
			djangotest.AssertEqual(t, counts, map[string]int64{"delete.Base": 1})
		})
		djangotest.AssertEqual(t, mustExists(t, orm.Query[Base](db)), false)
	})
}

// Ported from Django: tests/delete/tests.py::FastDeleteTests.test_fast_delete_empty_result_set
func TestDeleteFastDeleteEmptyResultSet(t *testing.T) {
	djangotest.EachDB(t, deleteModels(), func(t *testing.T, db *orm.DB) {
		user := create(t, db, &User{})
		djangotest.AssertNumQueries(t, db, 0, func() {
			n, counts := deleteCounted(t, orm.Query[User](db).Filter("pk__in", []int64{}))
			djangotest.AssertEqual(t, n, int64(0))
			djangotest.AssertEqual(t, counts, map[string]int64{})
		})
		users, err := orm.Query[User](db).All(context.Background())
		if err != nil {
			t.Fatalf("All: %v", err)
		}
		djangotest.AssertEqual(t, len(users), 1)
		djangotest.AssertEqual(t, users[0].ID, user.ID)
	})
}

// Ported from Django: tests/delete/tests.py::FastDeleteTests.test_fast_delete_full_match
func TestDeleteFastDeleteFullMatch(t *testing.T) {
	djangotest.EachDB(t, deleteModels(), func(t *testing.T, db *orm.DB) {
		desc := "bar"
		avatar := create(t, db, &Avatar{Desc: &desc})
		create(t, db, &User{Avatar: fkTo[Avatar](avatar.ID)})
		djangotest.AssertNumQueries(t, db, 1, func() {
			mustDelete(t, orm.Query[User](db).Filter(orm.Not(orm.Q("pk__in", []int64{})).Or(orm.Q("avatar__desc", "foo"))))
		})
		djangotest.AssertEqual(t, mustExists(t, orm.Query[User](db)), false)
	})
}
