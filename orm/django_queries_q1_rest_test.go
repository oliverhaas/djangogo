package orm_test

import (
	"context"
	"testing"

	"github.com/oliverhaas/djangogo/djangotest"
	"github.com/oliverhaas/djangogo/orm"
)

// Ported from Django: tests/queries/tests.py::Queries1Tests.test_ticket1050
func TestQueriesTicket1050(t *testing.T) {
	djangotest.EachDB(t, qModels(), func(t *testing.T, db *orm.DB) {
		f := qSetUp(t, db)
		items := orm.Query[qItem](db)
		djangotest.AssertSequenceEqual(t, qItemIDs(t, items.Filter("tags__isnull", true)), []int64{f.i3.ID})
		djangotest.AssertSequenceEqual(t, qItemIDs(t, items.Filter("tags__id__isnull", true)), []int64{f.i3.ID})
	})
}

// Ported from Django: tests/queries/tests.py::Queries1Tests.test_double_exclude
func TestQueriesDoubleExclude(t *testing.T) {
	djangotest.EachDB(t, qModels(), func(t *testing.T, db *orm.DB) {
		qSetUp(t, db)
		items := orm.Query[qItem](db)
		t4 := orm.Q("tags__name", "t4")
		djangotest.AssertSequenceEqual(t, qItemIDs(t, items.Filter(t4)),
			qItemIDs(t, items.Filter(orm.Not(orm.Not(t4)))))
	})
}

// qMixedCaseFieldCategoryItem is Django's MixedCaseFieldCategoryItem. Go
// names the field ca_te_go_ry; the column keeps Django's CaTeGoRy_id, which
// differs from category_id only by case.
type qMixedCaseFieldCategoryItem struct {
	ID       int64
	CaTeGoRy orm.FK[qSimpleCategory] `orm:"on_delete=cascade;column=CaTeGoRy_id"`
}

// qMixedCaseDbColumnCategoryItem is Django's MixedCaseDbColumnCategoryItem.
type qMixedCaseDbColumnCategoryItem struct {
	ID       int64
	Category orm.FK[qSimpleCategory] `orm:"on_delete=cascade;column=CaTeGoRy_Id"`
}

// qCommonMixedCaseForeignKeys is Django's CommonMixedCaseForeignKeys.
type qCommonMixedCaseForeignKeys struct {
	ID                        int64
	Category                  orm.FK[qCategoryItem]                  `orm:"on_delete=cascade"`
	MixedCaseFieldCategory    orm.FK[qMixedCaseFieldCategoryItem]    `orm:"on_delete=cascade"`
	MixedCaseDbColumnCategory orm.FK[qMixedCaseDbColumnCategoryItem] `orm:"on_delete=cascade"`
}

// Ported from Django: tests/queries/tests.py::Queries1Tests.test_common_mixed_case_foreign_keys
//
// Go: the models have their own app list, as the rest of the queries models
// do not take part.
func TestQueriesCommonMixedCaseForeignKeys(t *testing.T) {
	models := []any{djangotest.App("queries",
		&qSimpleCategory{}, &qCategoryItem{}, &qMixedCaseFieldCategoryItem{},
		&qMixedCaseDbColumnCategoryItem{}, &qCommonMixedCaseForeignKeys{},
	)}
	djangotest.EachDB(t, models, func(t *testing.T, db *orm.DB) {
		c1 := create(t, db, &qSimpleCategory{Name: "c1"})
		c2 := create(t, db, &qSimpleCategory{Name: "c2"})
		c3 := create(t, db, &qSimpleCategory{Name: "c3"})
		category := create(t, db, &qCategoryItem{Category: fkOf(c1)})
		mixedField := create(t, db, &qMixedCaseFieldCategoryItem{CaTeGoRy: fkOf(c2)})
		mixedColumn := create(t, db, &qMixedCaseDbColumnCategoryItem{Category: fkOf(c3)})
		create(t, db, &qCommonMixedCaseForeignKeys{
			Category:                  fkOf(category),
			MixedCaseFieldCategory:    fkOf(mixedField),
			MixedCaseDbColumnCategory: fkOf(mixedColumn),
		})
		row, err := orm.Query[qCommonMixedCaseForeignKeys](db).Values(
			"category",
			"mixed_case_field_category",
			"mixed_case_db_column_category",
			"category__category",
			"mixed_case_field_category__ca_te_go_ry",
			"mixed_case_db_column_category__category",
		).First(context.Background())
		if err != nil {
			t.Fatalf("First: %v", err)
		}
		djangotest.AssertEqual(t, row["category__category"], any(c1.ID))
		djangotest.AssertEqual(t, row["mixed_case_field_category__ca_te_go_ry"], any(c2.ID))
		djangotest.AssertEqual(t, row["mixed_case_db_column_category__category"], any(c3.ID))
	})
}
