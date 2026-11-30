package orm_test

import (
	"context"
	"strings"
	"testing"

	"github.com/oliverhaas/djangogo/djangotest"
	"github.com/oliverhaas/djangogo/orm"
)

// The ports of Django's tests/distinct_on_fields/tests.py.

type doTag struct {
	ID     int64
	Name   string        `orm:"max_length=10"`
	Parent orm.FK[doTag] `orm:"null;on_delete=set_null;related_name=children"`
}

// Meta orders tags by name, as Django's distinct_on_fields.Tag does.
func (doTag) Meta() orm.Meta { return orm.Meta{Ordering: []string{"name"}} }

type doCelebrity struct {
	ID          int64
	Name        string        `orm:"max_length=20"`
	GreatestFan orm.FK[doFan] `orm:"null;unique;on_delete=set_null"`
}

// doFan names its reverse relation as Django derives it from the model
// name Fan.
type doFan struct {
	ID    int64
	FanOf orm.FK[doCelebrity] `orm:"on_delete=cascade;related_query_name=fan"`
}

type doStaff struct {
	ID           int64            `orm:"pk;type=int"`
	Name         string           `orm:"max_length=50"`
	Organisation string           `orm:"max_length=100"`
	Tags         orm.M2M[doTag]   `orm:"through=doStaffTag"`
	Coworkers    orm.M2M[doStaff] `orm:""`
}

type doStaffTag struct {
	ID    int64
	Staff orm.FK[doStaff] `orm:"on_delete=cascade"`
	Tag   orm.FK[doTag]   `orm:"on_delete=cascade"`
}

// doModels returns the models of the distinct_on_fields app.
func doModels() []any {
	return []any{djangotest.App("distinct_on_fields",
		&doTag{}, &doCelebrity{}, &doFan{}, &doStaff{}, &doStaffTag{},
	)}
}

// doFixture holds the rows of DistinctOnTests.setUpTestData.
type doFixture struct {
	t1, t2, t3, t4, t5     *doTag
	p1o1, p2o1, p3o1, p1o2 *doStaff
	st1                    *doStaffTag
	celeb1, celeb2         *doCelebrity
	fan1, fan2, fan3       *doFan
}

// doDistinctOn reports Django's can_distinct_on_fields.
func doDistinctOn(db *orm.DB) bool {
	fd, ok := db.Dialect().(orm.FeatureDialect)
	return ok && fd.Features().DistinctOnFields
}

// doEach runs fn on every database that can_distinct_on_fields, with the
// rows of DistinctOnTests.setUpTestData.
func doEach(t *testing.T, fn func(t *testing.T, db *orm.DB, f *doFixture)) {
	t.Helper()
	djangotest.EachDB(t, doModels(), func(t *testing.T, db *orm.DB) {
		if !doDistinctOn(db) {
			t.Skip("can_distinct_on_fields")
		}
		ctx := context.Background()
		f := &doFixture{}
		f.t1 = create(t, db, &doTag{Name: "t1"})
		f.t2 = create(t, db, &doTag{Name: "t2", Parent: fkTo[doTag](f.t1.ID)})
		f.t3 = create(t, db, &doTag{Name: "t3", Parent: fkTo[doTag](f.t1.ID)})
		f.t4 = create(t, db, &doTag{Name: "t4", Parent: fkTo[doTag](f.t3.ID)})
		f.t5 = create(t, db, &doTag{Name: "t5", Parent: fkTo[doTag](f.t3.ID)})

		f.p1o1 = create(t, db, &doStaff{ID: 1, Name: "p1", Organisation: "o1"})
		f.p2o1 = create(t, db, &doStaff{ID: 2, Name: "p2", Organisation: "o1"})
		f.p3o1 = create(t, db, &doStaff{ID: 3, Name: "p3", Organisation: "o1"})
		f.p1o2 = create(t, db, &doStaff{ID: 4, Name: "p1", Organisation: "o2"})
		must(t, orm.Many[doStaff](db, f.p1o1, "Coworkers").Add(ctx, f.p2o1, f.p3o1))
		f.st1 = create(t, db, &doStaffTag{Staff: fkTo[doStaff](f.p1o1.ID), Tag: fkTo[doTag](f.t1.ID)})
		create(t, db, &doStaffTag{Staff: fkTo[doStaff](f.p1o1.ID), Tag: fkTo[doTag](f.t1.ID)})

		f.celeb1 = create(t, db, &doCelebrity{Name: "c1"})
		f.celeb2 = create(t, db, &doCelebrity{Name: "c2"})

		f.fan1 = create(t, db, &doFan{FanOf: fkTo[doCelebrity](f.celeb1.ID)})
		f.fan2 = create(t, db, &doFan{FanOf: fkTo[doCelebrity](f.celeb1.ID)})
		f.fan3 = create(t, db, &doFan{FanOf: fkTo[doCelebrity](f.celeb2.ID)})
		fn(t, db, f)
	})
}

// doAssert checks the rows of qs by id against want, and that Count agrees.
func doAssert[T any](t *testing.T, qs *orm.QuerySet[T], want []int64, id func(T) int64) {
	t.Helper()
	djangotest.AssertQuerySetEqual(t, qs, want, id)
	n, err := qs.Count(context.Background())
	if err != nil {
		t.Fatalf("Count: %v", err)
	}
	djangotest.AssertEqual(t, n, int64(len(want)))
}

func doStaffID(s doStaff) int64         { return s.ID }
func doCelebrityID(c doCelebrity) int64 { return c.ID }
func doStaffTagID(s doStaffTag) int64   { return s.ID }
func doTagID(tag doTag) int64           { return tag.ID }

// Ported from Django: tests/distinct_on_fields/tests.py::DistinctOnTests.test_basic_distinct_on
func TestDistinctOnBasic(t *testing.T) {
	doEach(t, func(t *testing.T, db *orm.DB, f *doFixture) {
		staff := orm.Query[doStaff](db)
		doAssert(t, staff.Distinct().OrderBy("name"),
			[]int64{f.p1o1.ID, f.p1o2.ID, f.p2o1.ID, f.p3o1.ID}, doStaffID)
		doAssert(t, staff.Distinct("name").OrderBy("name"),
			[]int64{f.p1o1.ID, f.p2o1.ID, f.p3o1.ID}, doStaffID)
		doAssert(t, staff.Distinct("organisation").OrderBy("organisation", "name"),
			[]int64{f.p1o1.ID, f.p1o2.ID}, doStaffID)
		doAssert(t, staff.Distinct("name", "organisation").OrderBy("name", "organisation"),
			[]int64{f.p1o1.ID, f.p1o2.ID, f.p2o1.ID, f.p3o1.ID}, doStaffID)
		doAssert(t, orm.Query[doCelebrity](db).
			Filter("fan__in", []*doFan{f.fan1, f.fan2, f.fan3}).
			Distinct("name").OrderBy("name"),
			[]int64{f.celeb1.ID, f.celeb2.ID}, doCelebrityID)
		// Does combining querysets work?
		celebs := orm.Query[doCelebrity](db)
		doAssert(t,
			celebs.Filter("fan__in", []*doFan{f.fan1, f.fan2}).Distinct("name").OrderBy("name").Or(
				celebs.Filter("fan__in", []*doFan{f.fan3}).Distinct("name").OrderBy("name")),
			[]int64{f.celeb1.ID, f.celeb2.ID}, doCelebrityID)
		doAssert(t, orm.Query[doStaffTag](db).Distinct("staff", "tag"),
			[]int64{f.st1.ID}, doStaffTagID)
		// PostgreSQL orders NULL last (nulls_order_largest).
		doAssert(t, orm.Query[doTag](db).OrderBy("parent__pk", "pk").Distinct("parent"),
			[]int64{f.t2.ID, f.t4.ID, f.t1.ID}, doTagID)
		doAssert(t, orm.Query[doStaffTag](db).SelectRelated("staff").
			Distinct("staff__name").OrderBy("staff__name"),
			[]int64{f.st1.ID}, doStaffTagID)

		// Fetch the alphabetically first coworker for each worker.
		vl := staff.Distinct("id").OrderBy("id", "coworkers__name").ValuesList("id", "coworkers__name")
		djangotest.AssertSequenceEqual(t, qcLists(t, vl), [][]any{
			{int64(1), "p2"}, {int64(2), "p1"}, {int64(3), "p1"}, {int64(4), nil},
		})
		n, err := vl.Count(context.Background())
		if err != nil {
			t.Fatalf("Count: %v", err)
		}
		djangotest.AssertEqual(t, n, int64(4))

		// Combining queries with non-unique query is not allowed.
		qAssertRunError(t, celebs.Distinct("id").And(celebs),
			"orm: cannot combine a unique query with a non-unique query")
		// Combining queries with different distinct_fields is not allowed.
		qAssertRunError(t, celebs.Distinct("id").And(celebs.Distinct("name")),
			"orm: cannot combine queries with different distinct fields")

		// Test join unreffing.
		c1 := orm.Query[doCelebrity](db).Distinct("greatest_fan__id", "greatest_fan__fan_of")
		sql1, _, err := orm.CompileSelectForTest(c1)
		if err != nil {
			t.Fatalf("compile: %v", err)
		}
		if !strings.Contains(sql1, "OUTER JOIN") {
			t.Errorf("SQL without OUTER JOIN: %s", sql1)
		}
		sql2, _, err := orm.CompileSelectForTest(c1.Distinct("pk"))
		if err != nil {
			t.Fatalf("compile: %v", err)
		}
		if strings.Contains(sql2, "OUTER JOIN") {
			t.Errorf("SQL with OUTER JOIN: %s", sql2)
		}
	})
}

// Ported from Django: tests/distinct_on_fields/tests.py::DistinctOnTests.test_sliced_queryset
func TestDistinctOnSlicedQueryset(t *testing.T) {
	doEach(t, func(t *testing.T, db *orm.DB, _ *doFixture) {
		_, err := orm.Query[doStaff](db).Limit(5).Distinct("name").All(context.Background())
		assertErrorContains(t, err, "cannot create distinct fields once a slice has been taken")
	})
}

// Ported from Django: tests/distinct_on_fields/tests.py::DistinctOnTests.test_transform
func TestDistinctOnTransform(t *testing.T) {
	doEach(t, func(t *testing.T, db *orm.DB, f *doFixture) {
		create(t, db, &doTag{Name: strings.ToUpper(f.t1.Name)})
		unregister := orm.RegisterTransform(orm.KindChar, "lower", func(arg any) orm.Expr { return orm.Lower(arg) })
		defer unregister()
		djangotest.AssertQuerySetEqual(t, orm.Query[doTag](db).OrderBy().Distinct("name__lower"),
			[]int64{f.t1.ID, f.t2.ID, f.t3.ID, f.t4.ID, f.t5.ID}, doTagID, djangotest.Unordered())
	})
}

// Ported from Django: tests/distinct_on_fields/tests.py::DistinctOnTests.test_distinct_not_implemented_checks
func TestDistinctOnNotImplementedChecks(t *testing.T) {
	doEach(t, func(t *testing.T, db *orm.DB, _ *doFixture) {
		ctx := context.Background()
		celebs := orm.Query[doCelebrity](db)
		// distinct + annotate not allowed
		const msg = "annotate() + distinct(fields) is not implemented"
		_, err := celebs.Annotate("id__max", orm.Max("id")).Distinct("id").Limit(1).All(ctx)
		assertErrorContains(t, err, msg)
		_, err = celebs.Distinct("id").Annotate("id__max", orm.Max("id")).Limit(1).All(ctx)
		assertErrorContains(t, err, msg)

		// However this check is done only when the query executes, so you
		// can use distinct() to remove the fields before execution.
		_, err = celebs.Distinct("id").Annotate("id__max", orm.Max("id")).Distinct().Limit(1).All(ctx)
		must(t, err)
		// distinct + aggregate not allowed
		_, err = celebs.Distinct("id").Aggregate(ctx, "id__max", orm.Max("id"))
		assertErrorContains(t, err, "aggregate() + distinct(fields) not implemented")
	})
}

// Ported from Django: tests/distinct_on_fields/tests.py::DistinctOnTests.test_distinct_on_in_ordered_subquery
func TestDistinctOnInOrderedSubquery(t *testing.T) {
	doEach(t, func(t *testing.T, db *orm.DB, f *doFixture) {
		staff := orm.Query[doStaff](db)
		qs := staff.Filter("pk__in", staff.Distinct("name").OrderBy("name", "id")).OrderBy("name")
		djangotest.AssertQuerySetEqual(t, qs, []int64{f.p1o1.ID, f.p2o1.ID, f.p3o1.ID}, doStaffID)
		qs = staff.Filter("pk__in", staff.Distinct("name").OrderBy("name", "-id")).OrderBy("name")
		djangotest.AssertQuerySetEqual(t, qs, []int64{f.p1o2.ID, f.p2o1.ID, f.p3o1.ID}, doStaffID)
	})
}

// Ported from Django: tests/distinct_on_fields/tests.py::DistinctOnTests.test_distinct_on_get_ordering_preserved
func TestDistinctOnGetOrderingPreserved(t *testing.T) {
	doEach(t, func(t *testing.T, db *orm.DB, _ *doFixture) {
		staff, err := orm.Query[doStaff](db).Distinct("name").OrderBy("name", "-organisation").
			Get(context.Background(), "name", "p1")
		must(t, err)
		djangotest.AssertEqual(t, staff.Organisation, "o2")
	})
}

// Ported from Django: tests/distinct_on_fields/tests.py::DistinctOnTests.test_distinct_on_mixed_case_annotation
func TestDistinctOnMixedCaseAnnotation(t *testing.T) {
	doEach(t, func(t *testing.T, db *orm.DB, f *doFixture) {
		qs := orm.Query[doStaff](db).Annotate("nAmEAlIaS", orm.F("name")).
			Distinct("nAmEAlIaS").OrderBy("nAmEAlIaS")
		djangotest.AssertQuerySetEqual(t, qs, []int64{f.p1o1.ID, f.p2o1.ID, f.p3o1.ID}, doStaffID)
	})
}

// Ported from Django: tests/backends/base/test_operations.py::DatabaseOperationTests.test_distinct_on_fields
//
// Django calls distinct_sql of the backend; the port runs a query on a
// database without DISTINCT ON.
func TestDistinctOnNotSupported(t *testing.T) {
	djangotest.EachDB(t, doModels(), func(t *testing.T, db *orm.DB) {
		if doDistinctOn(db) {
			t.Skip("can_distinct_on_fields")
		}
		_, err := orm.Query[doStaff](db).Distinct("name").All(context.Background())
		assertErrorContains(t, err, "DISTINCT ON fields is not supported by this database backend")
	})
}
