package orm_test

import (
	"context"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/oliverhaas/djangogo/djangotest"
	"github.com/oliverhaas/djangogo/orm"
)

// qAssertRunError checks that running qs fails with the error want, the
// counterpart of Django's assertRaisesMessage around a queryset operator.
func qAssertRunError[T any](t *testing.T, qs *orm.QuerySet[T], want string) {
	t.Helper()
	_, err := qs.All(context.Background())
	if err == nil || err.Error() != want {
		t.Errorf("error = %v, want %q", err, want)
	}
}

// qIDs returns the primary keys of the rows of qs, through id.
func qIDs[T any](t *testing.T, qs *orm.QuerySet[T], id func(T) int64) []int64 {
	t.Helper()
	rows := mustAll(t, qs)
	out := make([]int64, len(rows))
	for i, r := range rows {
		out[i] = id(r)
	}
	return out
}

// Ported from Django: tests/queries/tests.py::Queries1Tests.test_ticket1801
func TestQueriesTicket1801(t *testing.T) {
	djangotest.EachDB(t, qModels(), func(t *testing.T, db *orm.DB) {
		f := qSetUp(t, db)
		authors := orm.Query[qAuthor](db)
		djangotest.AssertQuerySetEqual(t, authors.Filter("qitem", f.i2.ID), []string{"a2"}, qAuthorName)
		djangotest.AssertQuerySetEqual(t, authors.Filter("qitem", f.i3.ID), []string{"a2"}, qAuthorName)
		djangotest.AssertQuerySetEqual(t,
			authors.Filter("qitem", f.i2.ID).And(authors.Filter("qitem", f.i3.ID)), []string{"a2"}, qAuthorName)
	})
}

// Ported from Django: tests/queries/tests.py::Queries1Tests.test_tickets_2080_3592
func TestQueriesTickets20803592(t *testing.T) {
	djangotest.EachDB(t, qModels(), func(t *testing.T, db *orm.DB) {
		qSetUp(t, db)
		authors := orm.Query[qAuthor](db)
		want := []string{"a1", "a3"}
		djangotest.AssertQuerySetEqual(t,
			authors.Filter("qitem__name", "one").Or(authors.Filter("name", "a3")).OrderBy("name"),
			want, qAuthorName)
		djangotest.AssertQuerySetEqual(t,
			authors.Filter(orm.Q("qitem__name", "one").Or(orm.Q("name", "a3"))).OrderBy("name"),
			want, qAuthorName)
		djangotest.AssertQuerySetEqual(t,
			authors.Filter(orm.Q("name", "a3").Or(orm.Q("qitem__name", "one"))).OrderBy("name"),
			want, qAuthorName)
		djangotest.AssertQuerySetEqual(t,
			authors.Filter(orm.Q("qitem__name", "three").Or(orm.Q("qreport__name", "r3"))).OrderBy("name"),
			[]string{"a2"}, qAuthorName)
	})
}

// No Go counterpart: tests/queries/tests.py::Queries1Tests.test_heterogeneous_qs_combination
// combines querysets of two models; And, Or and Xor take a queryset of the
// same model type, so Go rejects the combination when it compiles.

// q4Fixture holds the rows of Queries4Tests.setUpTestData that the ports read.
type q4Fixture struct {
	a1, a3     *qAuthor
	r1, r2, r3 *qReport
	i1, i2     *qItem
}

// qSetUp4 creates the rows of Queries4Tests.setUpTestData.
func qSetUp4(t *testing.T, db *orm.DB) *q4Fixture {
	t.Helper()
	f := &q4Fixture{}
	generic := create(t, db, &qNamedCategory{Name: "Generic"})
	create(t, db, &qTag{Name: "t1", Category: fkTo[qNamedCategory](generic.ID)})
	n1 := create(t, db, &qNote{Note: "n1", Misc: "foo"})
	n2 := create(t, db, &qNote{Note: "n2", Misc: "bar"})
	e1 := create(t, db, &qExtraInfo{Info: "e1", Note: fkTo[qNote](n1.ID)})
	e2 := create(t, db, &qExtraInfo{Info: "e2", Note: fkTo[qNote](n2.ID)})
	f.a1 = create(t, db, &qAuthor{Name: "a1", Num: 1001, Extra: fkTo[qExtraInfo](e1.ID)})
	f.a3 = create(t, db, &qAuthor{Name: "a3", Num: 3003, Extra: fkTo[qExtraInfo](e2.ID)})
	f.r1 = create(t, db, &qReport{Name: "r1", Creator: fkOf(f.a1)})
	f.r2 = create(t, db, &qReport{Name: "r2", Creator: fkOf(f.a3)})
	f.r3 = create(t, db, &qReport{Name: "r3"})
	now := time.Now()
	f.i1 = create(t, db, &qItem{Name: "i1", Created: now, Note: fkTo[qNote](n1.ID), Creator: fkTo[qAuthor](f.a1.ID)})
	f.i2 = create(t, db, &qItem{Name: "i2", Created: now, Note: fkTo[qNote](n1.ID), Creator: fkTo[qAuthor](f.a3.ID)})
	return f
}

// qAssertSameSQL checks that q1 and q2 compile to the same SELECT, the
// counterpart of comparing Django's str(qs.query).
func qAssertSameSQL[T any](t *testing.T, q1, q2 *orm.QuerySet[T]) {
	t.Helper()
	sql1, args1, err1 := orm.CompileSelectForTest(q1)
	sql2, args2, err2 := orm.CompileSelectForTest(q2)
	if err1 != nil || err2 != nil {
		t.Fatalf("compile: %v, %v", err1, err2)
	}
	djangotest.AssertEqual(t, sql2, sql1)
	djangotest.AssertSequenceEqual(t, args2, args1)
}

// Ported from Django: tests/queries/tests.py::Queries4Tests.test_ticket14876
func TestQueriesTicket14876(t *testing.T) {
	djangotest.EachDB(t, qModels(), func(t *testing.T, db *orm.DB) {
		f := qSetUp4(t, db)
		reports := orm.Query[qReport](db)
		items := orm.Query[qItem](db)

		q1 := reports.Filter(orm.Q("creator__isnull", true).Or(orm.Q("creator__extra__info", "e1")))
		q2 := reports.Filter(orm.Q("creator__isnull", true)).Or(reports.Filter(orm.Q("creator__extra__info", "e1")))
		djangotest.AssertQuerySetEqual(t, q1, []string{"r1", "r3"}, qReportName, djangotest.Unordered())
		qAssertSameSQL(t, q1, q2)

		q1 = reports.Filter(orm.Q("creator__extra__info", "e1").Or(orm.Q("creator__isnull", true)))
		q2 = reports.Filter(orm.Q("creator__extra__info", "e1")).Or(reports.Filter(orm.Q("creator__isnull", true)))
		djangotest.AssertQuerySetEqual(t, q1, []string{"r1", "r3"}, qReportName, djangotest.Unordered())
		qAssertSameSQL(t, q1, q2)

		i1 := items.Filter(orm.Q("creator", f.a1.ID).Or(orm.Q("creator__qreport__name", "r1"))).OrderBy()
		i2 := items.Filter(orm.Q("creator", f.a1.ID)).OrderBy().Or(
			items.Filter(orm.Q("creator__qreport__name", "r1")).OrderBy())
		djangotest.AssertQuerySetEqual(t, i1, []string{"i1"}, qItemName, djangotest.Unordered())
		qAssertSameSQL(t, i1, i2)

		i1 = items.Filter(orm.Q("creator__qreport__name", "e1").Or(orm.Q("creator", f.a1.ID))).OrderBy()
		i2 = items.Filter(orm.Q("creator__qreport__name", "e1")).OrderBy().Or(
			items.Filter(orm.Q("creator", f.a1.ID)).OrderBy())
		djangotest.AssertQuerySetEqual(t, i1, []string{"i1"}, qItemName, djangotest.Unordered())
		qAssertSameSQL(t, i1, i2)
	})
}

// Ported from Django: tests/queries/tests.py::Queries4Tests.test_combine_join_reuse
func TestQueriesCombineJoinReuse(t *testing.T) {
	djangotest.EachDB(t, qModels(), func(t *testing.T, db *orm.DB) {
		f := qSetUp4(t, db)
		// Joins having identical connections are correctly recreated in the
		// rhs query, in case the query is ORed together (#18748).
		create(t, db, &qReport{Name: "r4", Creator: fkOf(f.a1)})
		authors := orm.Query[qAuthor](db)
		q1 := authors.Filter("qreport__name", "r5")
		q2 := authors.Filter("qreport__name", "r4").Filter("qreport__name", "r1")
		combined := q1.Or(q2)
		sql, _, err := orm.CompileSelectForTest(combined)
		if err != nil {
			t.Fatal(err)
		}
		djangotest.AssertEqual(t, strings.Count(sql, "JOIN"), 2)
		djangotest.AssertQuerySetEqual(t, combined, []string{"a1"}, qAuthorName)
	})
}

// Ported from Django: tests/queries/tests.py::Queries4Tests.test_combine_or_filter_reuse
func TestQueriesCombineOrFilterReuse(t *testing.T) {
	djangotest.EachDB(t, qModels(), func(t *testing.T, db *orm.DB) {
		f := qSetUp4(t, db)
		authors := orm.Query[qAuthor](db)
		combined := authors.Filter("name", "a1").Or(authors.Filter("name", "a3"))
		got, err := combined.Get(t.Context(), "name", "a1")
		if err != nil {
			t.Fatal(err)
		}
		djangotest.AssertEqual(t, got.ID, f.a1.ID)
	})
}

// Ported from Django: tests/queries/tests.py::Queries4Tests.test_join_reuse_order
func TestQueriesJoinReuseOrder(t *testing.T) {
	djangotest.EachDB(t, bwModels(), func(t *testing.T, db *orm.DB) {
		ctx := context.Background()
		// Join aliases are reused in order. This shouldn't raise AssertionError
		// because change_map contains a circular reference (#26522).
		s1 := create(t, db, &bwSchool{})
		s2 := create(t, db, &bwSchool{})
		s3 := create(t, db, &bwSchool{})
		t1 := create(t, db, &bwTeacher{})
		otherTeachers := orm.Query[bwTeacher](db).Exclude("pk", t1.ID).Exclude("friends", t1.ID)
		qs1 := otherTeachers.Filter("schools", s1.ID).Filter("schools", s2.ID)
		qs2 := otherTeachers.Filter("schools", s1.ID).Filter("schools", s3.ID)
		teacherID := func(x bwTeacher) int64 { return x.ID }
		djangotest.AssertQuerySetEqual(t, qs1.Or(qs2), []int64{}, teacherID)

		// Go: a teacher at s1 and s2 meets qs1, which Django's test does not
		// check.
		t2 := create(t, db, &bwTeacher{})
		if err := orm.Many[bwSchool](db, t2, "schools").Add(ctx, s1, s2); err != nil {
			t.Fatal(err)
		}
		djangotest.AssertQuerySetEqual(t, qs1.Or(qs2), []int64{t2.ID}, teacherID)
	})
}

// Ported from Django: tests/queries/tests.py::DisjunctiveFilterTests.test_ticket8283
func TestQueriesTicket8283(t *testing.T) {
	djangotest.EachDB(t, qModels(), func(t *testing.T, db *orm.DB) {
		n1 := create(t, db, &qNote{Note: "n1", Misc: "foo"})
		e1 := create(t, db, &qExtraInfo{Info: "e1", Note: fkTo[qNote](n1.ID)})
		// Checking that applying filters after a disjunction works correctly.
		infos := orm.Query[qExtraInfo](db)
		infoID := func(x qExtraInfo) int64 { return x.ID }
		djangotest.AssertQuerySetEqual(t,
			infos.Filter("note", n1.ID).Or(infos.Filter("info", "e2")).Filter("note", n1.ID),
			[]int64{e1.ID}, infoID)
		djangotest.AssertQuerySetEqual(t,
			infos.Filter("info", "e2").Or(infos.Filter("note", n1.ID)).Filter("note", n1.ID),
			[]int64{e1.ID}, infoID)
	})
}

// Ported from Django: tests/queries/tests.py::QuerySetSupportsPythonIdioms.test_slicing_cannot_combine_queries_once_sliced
func TestQueriesSlicingCannotCombineQueriesOnceSliced(t *testing.T) {
	djangotest.EachDB(t, qModels(), func(t *testing.T, db *orm.DB) {
		articles := orm.Query[qArticle](db)
		qAssertRunError(t, articles.Limit(1).And(articles.Offset(4).Limit(1)),
			"orm: cannot combine queries once a slice has been taken")
	})
}

// Ported from Django: tests/queries/tests.py::Ticket20101Tests.test_ticket_20101
func TestQueriesTicket20101(t *testing.T) {
	djangotest.EachDB(t, qModels(), func(t *testing.T, db *orm.DB) {
		// Tests QuerySet ORed combining in exclude subquery case.
		tag := create(t, db, &qTag{Name: "foo"})
		a1 := create(t, db, &qAnnotation{Tag: fkTo[qTag](tag.ID), Name: "a1"})
		a2 := create(t, db, &qAnnotation{Tag: fkTo[qTag](tag.ID), Name: "a2"})
		a3 := create(t, db, &qAnnotation{Tag: fkTo[qTag](tag.ID), Name: "a3"})
		n := create(t, db, &qNote{Note: "foo", Misc: "bar"})
		notes := orm.Query[qNote](db)
		qs1 := notes.Exclude("qannotation__in", []int64{a1.ID, a2.ID})
		qs2 := notes.Filter("qannotation__in", []int64{a3.ID})
		noteID := func(x qNote) int64 { return x.ID }
		if !slices.Contains(qIDs(t, qs1, noteID), n.ID) {
			t.Errorf("note not in qs1")
		}
		if slices.Contains(qIDs(t, qs2, noteID), n.ID) {
			t.Errorf("note in qs2")
		}
		if !slices.Contains(qIDs(t, qs1.Or(qs2), noteID), n.ID) {
			t.Errorf("note not in qs1 | qs2")
		}
	})
}

// Ported from Django: tests/queries/tests.py::ExcludeTests.test_exclude_subquery
func TestQueriesExcludeSubquery(t *testing.T) {
	djangotest.EachDB(t, mvModels(), func(t *testing.T, db *orm.DB) {
		j1 := create(t, db, &mvJob{Name: "Manager"})
		r1 := create(t, db, &mvResponsibility{Description: "Playing golf"})
		j2 := create(t, db, &mvJob{Name: "Programmer"})
		r2 := create(t, db, &mvResponsibility{Description: "Programming"})
		create(t, db, &mvJobResponsibilities{Job: fkOf(j1), Responsibility: fkOf(r1)})
		create(t, db, &mvJobResponsibilities{Job: fkOf(j2), Responsibility: fkOf(r2)})

		links := orm.Query[mvJobResponsibilities](db)
		subquery := links.Filter("responsibility__description", "bar").Or(
			links.Exclude("job__responsibilities__description", "foo"))
		jobs := orm.Query[mvJob](db).Annotate("responsibility",
			orm.Subquery(subquery.Filter("job", orm.OuterRef("name")).Values("id").Limit(1)))
		jobID := func(x mvJob) int64 { return x.ID }
		djangotest.AssertQuerySetEqual(t, jobs, []int64{j1.ID, j2.ID}, jobID, djangotest.Unordered())
	})
}
