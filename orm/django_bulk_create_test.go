package orm_test

import (
	"context"
	"errors"
	"strconv"
	"strings"
	"testing"
	"time"

	"github.com/oliverhaas/djangogo/djangotest"
	"github.com/oliverhaas/djangogo/orm"
)

// The models of Django's tests/bulk_create/models.py that the ported tests
// use. NullableFields keeps the nullable foreign keys and the datetime field.
// Restaurant is a plain model; in Django it inherits the abstract Place.

type bcCountry struct {
	orm.RelCache
	ID           int64
	Name         string `orm:"max_length=255"`
	IsoTwoLetter string `orm:"max_length=2"`
	Description  string `orm:"type=text"`
}

// Meta holds the unique constraint of Django's Country.Meta.
func (bcCountry) Meta() orm.Meta {
	return orm.Meta{Constraints: []orm.Constraint{
		orm.UniqueConstraint{Fields: []string{"iso_two_letter", "name"}, Name: "country_name_iso_unique"},
	}}
}

// bcProxyCountry is tests/bulk_create/models.py::ProxyCountry.
type bcProxyCountry struct{ bcCountry }

// Meta makes bcProxyCountry a proxy model.
func (bcProxyCountry) Meta() orm.Meta { return orm.Meta{Proxy: true} }

// bcProxyProxyCountry is tests/bulk_create/models.py::ProxyProxyCountry.
type bcProxyProxyCountry struct{ bcProxyCountry }

// Meta makes bcProxyProxyCountry a proxy model.
func (bcProxyProxyCountry) Meta() orm.Meta { return orm.Meta{Proxy: true} }

// bcProxyMultiCountry is tests/bulk_create/models.py::ProxyMultiCountry, a
// multi-table child of a proxy model.
type bcProxyMultiCountry struct{ bcProxyCountry }

// Meta keeps bcProxyMultiCountry from taking the proxy Meta of its parent.
func (bcProxyMultiCountry) Meta() orm.Meta { return orm.Meta{} }

// bcProxyMultiProxyCountry is
// tests/bulk_create/models.py::ProxyMultiProxyCountry.
type bcProxyMultiProxyCountry struct{ bcProxyMultiCountry }

// Meta makes bcProxyMultiProxyCountry a proxy model.
func (bcProxyMultiProxyCountry) Meta() orm.Meta { return orm.Meta{Proxy: true} }

type bcRestaurant struct {
	ID   int64
	Name string `orm:"max_length=100"`
}

// bcPizzeria is tests/bulk_create/models.py::Pizzeria, a multi-table child
// of Restaurant.
type bcPizzeria struct{ bcRestaurant }

type bcState struct {
	orm.RelCache
	TwoLetterCode string `orm:"pk;max_length=2"`
}

type bcTwoFields struct {
	ID   int64
	F1   int64  `orm:"unique"`
	F2   int64  `orm:"unique"`
	Name string `orm:"max_length=15;null"`
}

type bcNoFields struct {
	ID int64
}

type bcBigAutoFieldModel struct {
	ID int64
}

type bcNullableFields struct {
	ID            int64
	AutoField     orm.FK[bcNoFields]          `orm:"null"`
	BigAutoField  orm.FK[bcBigAutoFieldModel] `orm:"null"`
	DatetimeField *time.Time                  `orm:"null"`
}

// bcFieldsWithDBColumns is tests/bulk_create/models.py::FieldsWithDbColumns.
type bcFieldsWithDBColumns struct {
	ID   int64
	Rank int64  `orm:"unique;column=rAnK"`
	Name string `orm:"max_length=15;null;column=oTheRNaMe"`
}

// bcUpsertConflict is tests/bulk_create/models.py::UpsertConflict.
type bcUpsertConflict struct {
	ID     int64
	Number int64 `orm:"unique"`
	Rank   int64
	Name   string `orm:"max_length=15"`
}

// bcRelatedModel is tests/bulk_create/models.py::RelatedModel, with Django's
// reverse name "relatedmodel".
type bcRelatedModel struct {
	Name          string             `orm:"max_length=15;null"`
	Country       orm.O2O[bcCountry] `orm:"pk;on_delete=cascade;related_name=relatedmodel"`
	BigAutoFields orm.M2M[bcBigAutoFieldModel]
}

// bcModels returns the models of the bulk_create app.
func bcModels() []any {
	return []any{djangotest.App("bulk_create",
		&bcCountry{}, &bcProxyCountry{}, &bcProxyProxyCountry{}, &bcProxyMultiCountry{},
		&bcProxyMultiProxyCountry{}, &bcRestaurant{}, &bcPizzeria{}, &bcState{}, &bcTwoFields{},
		&bcFieldsWithDBColumns{}, &bcUpsertConflict{}, &bcNoFields{}, &bcBigAutoFieldModel{},
		&bcNullableFields{}, &bcRelatedModel{})}
}

// bcData returns the countries of BulkCreateTests.setUp.
func bcData() []*bcCountry {
	return []*bcCountry{
		{Name: "United States of America", IsoTwoLetter: "US"},
		{Name: "The Netherlands", IsoTwoLetter: "NL"},
		{Name: "Germany", IsoTwoLetter: "DE"},
		{Name: "Czech Republic", IsoTwoLetter: "CZ"},
	}
}

// bcCreate runs BulkCreate and fails the test when it fails.
func bcCreate[T any](t *testing.T, db *orm.DB, objs []*T, opts ...orm.BulkOption) {
	t.Helper()
	if err := orm.Query[T](db).BulkCreate(context.Background(), objs, opts...); err != nil {
		t.Fatalf("BulkCreate: %v", err)
	}
}

// bcTwoFieldsRange returns one object per number in [low, high), with f1 set
// to the number and f2 to the number plus offset.
func bcTwoFieldsRange(low, high, offset int64) []*bcTwoFields {
	objs := make([]*bcTwoFields, 0, high-low)
	for i := low; i < high; i++ {
		objs = append(objs, &bcTwoFields{F1: i, F2: i + offset})
	}
	return objs
}

// bcMixed returns the objects of the large mixed batch: every other one
// carries a primary key.
func bcMixed() []*bcTwoFields {
	objs := bcTwoFieldsRange(100000, 101000, 1)
	for _, obj := range objs {
		if obj.F1%2 == 0 {
			obj.ID = obj.F1
		}
	}
	return objs
}

// bcMaxBatch returns the number of rows of ncols columns that fit into one
// statement of the database, or n when nothing limits it.
func bcMaxBatch(db *orm.DB, ncols, n int) int {
	features, ok := db.Dialect().(orm.FeatureDialect)
	if !ok || features.Features().MaxQueryParams == 0 {
		return n
	}
	return max(features.Features().MaxQueryParams/ncols, 1)
}

// Ported from Django: tests/bulk_create/tests.py::BulkCreateTests.test_simple
//
// Django returns the created objects; BulkCreate fills in the ones it is
// given.
func TestBulkCreateSimple(t *testing.T) {
	djangotest.EachDB(t, bcModels(), func(t *testing.T, db *orm.DB) {
		bcCreate(t, db, bcData())
		countries := orm.Query[bcCountry](db)
		djangotest.AssertQuerySetEqual(t, countries.OrderBy("-name"),
			[]string{"United States of America", "The Netherlands", "Germany", "Czech Republic"},
			func(c bcCountry) string { return c.Name })

		bcCreate(t, db, []*bcCountry{})
		djangotest.AssertEqual(t, mustCount(t, countries), 4)
	})
}

// Ported from Django: tests/bulk_create/tests.py::BulkCreateTests.test_efficiency
func TestBulkCreateEfficiency(t *testing.T) {
	djangotest.EachDB(t, bcModels(), func(t *testing.T, db *orm.DB) {
		djangotest.AssertNumQueries(t, db, 1, func() { bcCreate(t, db, bcData()) })
	})
}

// Ported from Django: tests/bulk_create/tests.py::BulkCreateTests.test_long_non_ascii_text
func TestBulkCreateLongNonASCIIText(t *testing.T) {
	djangotest.EachDB(t, bcModels(), func(t *testing.T, db *orm.DB) {
		bcCreate(t, db, []*bcCountry{{Description: strings.Repeat("Ж", 3000)}})
		djangotest.AssertEqual(t, mustCount(t, orm.Query[bcCountry](db)), 1)
	})
}

// Ported from Django: tests/bulk_create/tests.py::BulkCreateTests.test_long_and_short_text
func TestBulkCreateLongAndShortText(t *testing.T) {
	djangotest.EachDB(t, bcModels(), func(t *testing.T, db *orm.DB) {
		bcCreate(t, db, []*bcCountry{
			{Description: strings.Repeat("a", 4001), IsoTwoLetter: "A"},
			{Description: "a", IsoTwoLetter: "B"},
			{Description: strings.Repeat("Ж", 2001), IsoTwoLetter: "C"},
			{Description: "Ж", IsoTwoLetter: "D"},
		})
		djangotest.AssertEqual(t, mustCount(t, orm.Query[bcCountry](db)), 4)
	})
}

// bcStates returns one state per code.
func bcStates(codes ...string) []*bcState {
	objs := make([]*bcState, len(codes))
	for i, code := range codes {
		objs[i] = &bcState{TwoLetterCode: code}
	}
	return objs
}

// Ported from Django: tests/bulk_create/tests.py::BulkCreateTests.test_non_auto_increment_pk
func TestBulkCreateNonAutoIncrementPK(t *testing.T) {
	djangotest.EachDB(t, bcModels(), func(t *testing.T, db *orm.DB) {
		bcCreate(t, db, bcStates("IL", "NY", "CA", "ME"))
		djangotest.AssertQuerySetEqual(t, orm.Query[bcState](db).OrderBy("two_letter_code"),
			[]string{"CA", "IL", "ME", "NY"}, func(s bcState) string { return s.TwoLetterCode })
	})
}

// Ported from Django: tests/bulk_create/tests.py::BulkCreateTests.test_non_auto_increment_pk_efficiency
func TestBulkCreateNonAutoIncrementPKEfficiency(t *testing.T) {
	djangotest.EachDB(t, bcModels(), func(t *testing.T, db *orm.DB) {
		djangotest.AssertNumQueries(t, db, 1, func() { bcCreate(t, db, bcStates("IL", "NY", "CA", "ME")) })
		djangotest.AssertQuerySetEqual(t, orm.Query[bcState](db).OrderBy("two_letter_code"),
			[]string{"CA", "IL", "ME", "NY"}, func(s bcState) string { return s.TwoLetterCode })
	})
}

// Ported from Django: tests/bulk_create/tests.py::BulkCreateTests.test_batch_same_vals
func TestBulkCreateBatchSameVals(t *testing.T) {
	djangotest.EachDB(t, bcModels(), func(t *testing.T, db *orm.DB) {
		// Rows with the same values are not collapsed into one.
		bcCreate(t, db, []*bcRestaurant{{Name: "foo"}, {Name: "foo"}})
		djangotest.AssertEqual(t, mustCount(t, orm.Query[bcRestaurant](db)), 2)
	})
}

// Ported from Django: tests/bulk_create/tests.py::BulkCreateTests.test_large_batch
func TestBulkCreateLargeBatch(t *testing.T) {
	djangotest.EachDB(t, bcModels(), func(t *testing.T, db *orm.DB) {
		bcCreate(t, db, bcTwoFieldsRange(0, 1001, 1))
		rows := orm.Query[bcTwoFields](db)
		djangotest.AssertEqual(t, mustCount(t, rows), 1001)
		djangotest.AssertEqual(t, mustCount(t, rows.Filter("f1__gte", 450, "f1__lte", 550)), 101)
		djangotest.AssertEqual(t, mustCount(t, rows.Filter("f2__gte", 901)), 101)
	})
}

// Ported from Django: tests/bulk_create/tests.py::BulkCreateTests.test_large_single_field_batch
func TestBulkCreateLargeSingleFieldBatch(t *testing.T) {
	djangotest.EachDB(t, bcModels(), func(t *testing.T, db *orm.DB) {
		objs := make([]*bcRestaurant, 501)
		for i := range objs {
			objs[i] = &bcRestaurant{}
		}
		bcCreate(t, db, objs)
		djangotest.AssertEqual(t, mustCount(t, orm.Query[bcRestaurant](db)), 501)
	})
}

// Ported from Django: tests/bulk_create/tests.py::BulkCreateTests.test_large_batch_efficiency
func TestBulkCreateLargeBatchEfficiency(t *testing.T) {
	djangotest.EachDB(t, bcModels(), func(t *testing.T, db *orm.DB) {
		capture := djangotest.CaptureQueries(db)
		bcCreate(t, db, bcTwoFieldsRange(0, 1001, 1))
		capture.Stop()
		if capture.Len() >= 10 {
			t.Errorf("%d queries, want fewer than 10", capture.Len())
		}
	})
}

// Ported from Django: tests/bulk_create/tests.py::BulkCreateTests.test_large_batch_mixed
func TestBulkCreateLargeBatchMixed(t *testing.T) {
	djangotest.EachDB(t, bcModels(), func(t *testing.T, db *orm.DB) {
		bcCreate(t, db, bcMixed())
		rows := orm.Query[bcTwoFields](db)
		djangotest.AssertEqual(t, mustCount(t, rows), 1000)
		// Nothing is known about the generated keys, but the given ones exist.
		given := make([]int64, 0, 500)
		for id := int64(100000); id < 101000; id += 2 {
			given = append(given, id)
		}
		djangotest.AssertEqual(t, mustCount(t, rows.Filter("id__in", given)), 500)
		djangotest.AssertEqual(t, mustCount(t, rows.Exclude("id__in", given)), 500)
	})
}

// Ported from Django: tests/bulk_create/tests.py::BulkCreateTests.test_large_batch_mixed_efficiency
func TestBulkCreateLargeBatchMixedEfficiency(t *testing.T) {
	djangotest.EachDB(t, bcModels(), func(t *testing.T, db *orm.DB) {
		capture := djangotest.CaptureQueries(db)
		bcCreate(t, db, bcMixed())
		capture.Stop()
		if capture.Len() >= 10 {
			t.Errorf("%d queries, want fewer than 10", capture.Len())
		}
	})
}

// Ported from Django: tests/bulk_create/tests.py::BulkCreateTests.test_explicit_batch_size
func TestBulkCreateExplicitBatchSize(t *testing.T) {
	djangotest.EachDB(t, bcModels(), func(t *testing.T, db *orm.DB) {
		objs := bcTwoFieldsRange(0, 4, 0)
		rows := orm.Query[bcTwoFields](db)
		for _, size := range []int{1, 2, 3, len(objs)} {
			bcCreate(t, db, objs, orm.BatchSize(size))
			djangotest.AssertEqual(t, mustCount(t, rows), int64(len(objs)))
			if _, err := rows.Delete(context.Background()); err != nil {
				t.Fatalf("Delete: %v", err)
			}
		}
	})
}

// Ported from Django: tests/bulk_create/tests.py::BulkCreateTests.test_empty_model
func TestBulkCreateEmptyModel(t *testing.T) {
	djangotest.EachDB(t, bcModels(), func(t *testing.T, db *orm.DB) {
		objs := []*bcNoFields{{}, {}}
		bcCreate(t, db, objs)
		djangotest.AssertEqual(t, mustCount(t, orm.Query[bcNoFields](db)), 2)
		if objs[0].ID == 0 || objs[1].ID == 0 || objs[0].ID == objs[1].ID {
			t.Errorf("primary keys = %d and %d, want two generated keys", objs[0].ID, objs[1].ID)
		}
	})
}

// Ported from Django: tests/bulk_create/tests.py::BulkCreateTests.test_explicit_batch_size_efficiency
func TestBulkCreateExplicitBatchSizeEfficiency(t *testing.T) {
	djangotest.EachDB(t, bcModels(), func(t *testing.T, db *orm.DB) {
		objs := bcTwoFieldsRange(0, 100, 0)
		djangotest.AssertNumQueries(t, db, 2, func() { bcCreate(t, db, objs, orm.BatchSize(50)) })
		if _, err := orm.Query[bcTwoFields](db).Delete(context.Background()); err != nil {
			t.Fatalf("Delete: %v", err)
		}
		djangotest.AssertNumQueries(t, db, 1, func() { bcCreate(t, db, objs, orm.BatchSize(len(objs))) })
	})
}

// bcManyCountries returns a thousand countries.
func bcManyCountries() []*bcCountry {
	objs := make([]*bcCountry, 1000)
	for i := range objs {
		objs[i] = &bcCountry{Name: "Country " + strconv.Itoa(i)}
	}
	return objs
}

// Ported from Django: tests/bulk_create/tests.py::BulkCreateTests.test_explicit_batch_size_respects_max_batch_size
func TestBulkCreateExplicitBatchSizeRespectsMaxBatchSize(t *testing.T) {
	djangotest.EachDB(t, bcModels(), func(t *testing.T, db *orm.DB) {
		objs := bcManyCountries()
		// A country has three columns besides its generated key.
		maxBatch := bcMaxBatch(db, 3, len(objs))
		want := (len(objs) + maxBatch - 1) / maxBatch
		djangotest.AssertNumQueries(t, db, want, func() { bcCreate(t, db, objs, orm.BatchSize(maxBatch+1)) })
	})
}

// Ported from Django: tests/bulk_create/tests.py::BulkCreateTests.test_max_batch_size
func TestBulkCreateMaxBatchSize(t *testing.T) {
	djangotest.EachDB(t, bcModels(), func(t *testing.T, db *orm.DB) {
		objs := bcManyCountries()
		maxBatch := bcMaxBatch(db, 3, len(objs))
		want := (len(objs) + maxBatch - 1) / maxBatch
		djangotest.AssertNumQueries(t, db, want, func() { bcCreate(t, db, objs) })
	})
}

// Ported from Django: tests/bulk_create/tests.py::BulkCreateTests.test_bulk_insert_expressions
//
// Go: a struct field cannot hold an expression, so AssignTo gives the
// second object its name. BulkCreate writes the stored value back.
func TestBulkCreateBulkInsertExpressions(t *testing.T) {
	djangotest.EachDB(t, bcModels(), func(t *testing.T, db *orm.DB) {
		objs := []*bcRestaurant{{Name: "Sam's Shake Shack"}, {}}
		bcCreate(t, db, objs, orm.AssignTo(objs[1], "name", orm.Lower(orm.Value("Betty's Beetroot Bar"))))
		djangotest.AssertEqual(t, mustCount(t, orm.Query[bcRestaurant](db).Filter("name", "betty's beetroot bar")), 1)
		djangotest.AssertEqual(t, objs[1].Name, "betty's beetroot bar")
	})
}

// Ported from Django: tests/bulk_create/tests.py::BulkCreateTests.test_bulk_insert_now
//
// Go: AssignTo holds the expression that Django sets on the attribute.
func TestBulkCreateBulkInsertNow(t *testing.T) {
	djangotest.EachDB(t, bcModels(), func(t *testing.T, db *orm.DB) {
		objs := []*bcNullableFields{{}, {}}
		bcCreate(t, db, objs, orm.AssignTo(objs[0], "datetime_field", orm.Now()),
			orm.AssignTo(objs[1], "datetime_field", orm.Now()))
		djangotest.AssertEqual(t,
			mustCount(t, orm.Query[bcNullableFields](db).Filter("datetime_field__isnull", false)), 2)
	})
}

// Ported from Django: tests/bulk_create/tests.py::BulkCreateTests.test_bulk_insert_nullable_fields
//
// Only a foreign key can hold NULL in a Go model, so the port has the two
// nullable foreign keys of the Django model.
func TestBulkCreateNullableFields(t *testing.T) {
	djangotest.EachDB(t, bcModels(), func(t *testing.T, db *orm.DB) {
		auto := create(t, db, &bcNoFields{})
		bigAuto := create(t, db, &bcBigAutoFieldModel{})
		// NULL can be mixed with other values in a nullable column: each object
		// leaves one of the fields empty.
		bcCreate(t, db, []*bcNullableFields{
			{BigAutoField: fkTo[bcBigAutoFieldModel](bigAuto.ID)},
			{AutoField: fkTo[bcNoFields](auto.ID)},
		})
		rows := orm.Query[bcNullableFields](db)
		djangotest.AssertEqual(t, mustCount(t, rows), 2)
		for _, key := range []string{"auto_field", "big_auto_field"} {
			djangotest.AssertEqual(t, mustCount(t, rows.Filter(key, nil)), 1)
		}
	})
}

// bcFKObject returns a foreign key that holds parent, saved or not.
func bcFKObject(parent *bcNoFields) orm.FK[bcNoFields] {
	var fk orm.FK[bcNoFields]
	fk.SetObject(parent, parent.ID)
	return fk
}

// Ported from Django: tests/bulk_create/tests.py::BulkCreateTests.test_nullable_fk_after_parent
//
// The child is read back by primary key: the port of NullableFields has no
// integer_field.
func TestBulkCreateNullableFKAfterParent(t *testing.T) {
	djangotest.EachDB(t, bcModels(), func(t *testing.T, db *orm.DB) {
		parent := &bcNoFields{}
		child := &bcNullableFields{AutoField: bcFKObject(parent)}
		create(t, db, parent)
		bcCreate(t, db, []*bcNullableFields{child})
		got, err := orm.Query[bcNullableFields](db).Get(context.Background(), "pk", child.ID)
		djangotest.AssertEqual(t, err, nil)
		djangotest.AssertEqual(t, got.AutoField.PK(), parent.ID)
	})
}

// Ported from Django: tests/bulk_create/tests.py::BulkCreateTests.test_nullable_fk_after_parent_bulk_create
func TestBulkCreateNullableFKAfterParentBulkCreate(t *testing.T) {
	djangotest.EachDB(t, bcModels(), func(t *testing.T, db *orm.DB) {
		parent := &bcNoFields{}
		child := &bcNullableFields{AutoField: bcFKObject(parent)}
		bcCreate(t, db, []*bcNoFields{parent})
		bcCreate(t, db, []*bcNullableFields{child})
		got, err := orm.Query[bcNullableFields](db).Get(context.Background(), "pk", child.ID)
		djangotest.AssertEqual(t, err, nil)
		djangotest.AssertEqual(t, got.AutoField.PK(), parent.ID)
	})
}

// Ported from Django: tests/bulk_create/tests.py::BulkCreateTests.test_unsaved_parent
func TestBulkCreateUnsavedParent(t *testing.T) {
	djangotest.EachDB(t, bcModels(), func(t *testing.T, db *orm.DB) {
		parent := &bcNoFields{}
		err := orm.Query[bcNullableFields](db).BulkCreate(context.Background(),
			[]*bcNullableFields{{AutoField: bcFKObject(parent)}})
		if err == nil || !strings.Contains(err.Error(),
			"bulk_create() prohibited to prevent data loss due to unsaved related object 'auto_field'") {
			t.Fatalf("BulkCreate error = %v, want the unsaved related object error", err)
		}
	})
}

// bcAssertSaved checks that the row with the primary key of want holds the
// values of want.
func bcAssertSaved(t *testing.T, db *orm.DB, want *bcCountry) {
	t.Helper()
	got, err := orm.Query[bcCountry](db).Get(context.Background(), "pk", want.ID)
	djangotest.AssertEqual(t, err, nil)
	djangotest.AssertEqual(t, got, *want)
}

// Ported from Django: tests/bulk_create/tests.py::BulkCreateTests.test_set_pk_and_insert_single_item
func TestBulkCreateSetPKAndInsertSingleItem(t *testing.T) {
	djangotest.EachDB(t, bcModels(), func(t *testing.T, db *orm.DB) {
		countries := bcData()[:1]
		djangotest.AssertNumQueries(t, db, 1, func() { bcCreate(t, db, countries) })
		bcAssertSaved(t, db, countries[0])
	})
}

// Ported from Django: tests/bulk_create/tests.py::BulkCreateTests.test_set_pk_and_query_efficiency
func TestBulkCreateSetPKAndQueryEfficiency(t *testing.T) {
	djangotest.EachDB(t, bcModels(), func(t *testing.T, db *orm.DB) {
		countries := bcData()
		djangotest.AssertNumQueries(t, db, 1, func() { bcCreate(t, db, countries) })
		for _, country := range countries {
			bcAssertSaved(t, db, country)
		}
	})
}

// Ported from Django: tests/bulk_create/tests.py::BulkCreateTests.test_ignore_conflicts_ignore
func TestBulkCreateIgnoreConflicts(t *testing.T) {
	djangotest.EachDB(t, bcModels(), func(t *testing.T, db *orm.DB) {
		bcCreate(t, db, bcTwoFieldsRange(1, 4, 0))
		rows := orm.Query[bcTwoFields](db)
		djangotest.AssertEqual(t, mustCount(t, rows), 3)

		// With IgnoreConflicts the conflicting rows are skipped, and no primary
		// key is written back.
		conflicting := bcTwoFieldsRange(2, 4, 0)
		bcCreate(t, db, conflicting[:1], orm.IgnoreConflicts())
		bcCreate(t, db, conflicting, orm.IgnoreConflicts())
		djangotest.AssertEqual(t, mustCount(t, rows), 3)
		djangotest.AssertEqual(t, conflicting[0].ID, int64(0))
		djangotest.AssertEqual(t, conflicting[1].ID, int64(0))

		// New objects are created and the conflicts are skipped.
		fresh := &bcTwoFields{F1: 4, F2: 4}
		bcCreate(t, db, append(conflicting, fresh), orm.IgnoreConflicts())
		djangotest.AssertEqual(t, mustCount(t, rows), 4)
		djangotest.AssertEqual(t, fresh.ID, int64(0))

		// Without the option a conflict is an error.
		err := rows.BulkCreate(context.Background(), conflicting)
		if !errors.Is(err, orm.ErrIntegrity) || !errors.Is(err, orm.ErrUniqueViolation) {
			t.Errorf("error = %v, want a unique violation", err)
		}
	})
}

// Ported from Django: tests/bulk_create/tests.py::BulkCreateTests.test_invalid_batch_size_exception
func TestBulkCreateInvalidBatchSize(t *testing.T) {
	djangotest.EachDB(t, bcModels(), func(t *testing.T, db *orm.DB) {
		err := orm.Query[bcCountry](db).BulkCreate(context.Background(), nil, orm.BatchSize(-1))
		assertErrorContains(t, err, "atch size must be a positive integer")
	})
}

// No Go counterpart: tests/bulk_create/tests.py::BulkCreateTests.test_zero_as_autoval
//
// Go: SQLite and PostgreSQL accept 0 as an automatic primary key
// (allows_auto_pk_0), so Django runs the test on MySQL only.

// Ported from Django: tests/bulk_create/tests.py::BulkCreateTests.test_set_state
func TestBulkCreateSetState(t *testing.T) {
	djangotest.EachDB(t, bcModels(), func(t *testing.T, db *orm.DB) {
		countryNL := &bcCountry{Name: "Netherlands", IsoTwoLetter: "NL"}
		countryBE := &bcCountry{Name: "Belgium", IsoTwoLetter: "BE"}
		bcCreate(t, db, []*bcCountry{countryNL})
		if err := orm.Query[bcCountry](db).Save(context.Background(), countryBE); err != nil {
			t.Fatal(err)
		}
		// Objects save via bulk_create() and save() should have equal state.
		bcAssertSameState(t, countryNL, countryBE)
	})
}

// Ported from Django: tests/bulk_create/tests.py::BulkCreateTests.test_set_state_with_pk_specified
func TestBulkCreateSetStateWithPKSpecified(t *testing.T) {
	djangotest.EachDB(t, bcModels(), func(t *testing.T, db *orm.DB) {
		stateCA := &bcState{TwoLetterCode: "CA"}
		stateNY := &bcState{TwoLetterCode: "NY"}
		bcCreate(t, db, []*bcState{stateCA})
		if err := orm.Query[bcState](db).Save(context.Background(), stateNY); err != nil {
			t.Fatal(err)
		}
		// Objects save via bulk_create() and save() should have equal state.
		bcAssertSameState(t, stateCA, stateNY)
	})
}

// bcAssertSameState checks that a and b record the same state, and that
// they record one.
func bcAssertSameState(t *testing.T, a, b any) {
	t.Helper()
	sa, ok := orm.State(a)
	if !ok {
		t.Fatalf("%T records no state", a)
	}
	sb, _ := orm.State(b)
	djangotest.AssertEqual(t, sa.Adding, sb.Adding)
	djangotest.AssertEqual(t, sa.DB, sb.DB)
}

// No Go counterpart: tests/bulk_create/tests.py::BulkCreateTests.test_ignore_conflicts_value_error
// No Go counterpart: tests/bulk_create/tests.py::BulkCreateTests.test_update_conflicts_unsupported
// No Go counterpart: tests/bulk_create/tests.py::BulkCreateTests.test_update_conflicts_unique_field_unsupported
// No Go counterpart: tests/bulk_create/tests.py::BulkCreateTests.test_update_conflicts_two_fields_no_unique_fields
// No Go counterpart: tests/bulk_create/tests.py::BulkCreateTests.test_update_conflicts_unique_two_fields_unique_no_unique_fields
// No Go counterpart: tests/bulk_create/tests.py::BulkCreateTests.test_update_conflicts_no_unique_fields
//
// Go: SQLite and PostgreSQL both ignore conflicts and update conflicts on
// the given unique fields, so Django skips these tests on both.

// Ported from Django: tests/bulk_create/tests.py::BulkCreateTests.test_multi_table_inheritance_unsupported
func TestBulkCreateMultiTableInheritanceUnsupported(t *testing.T) {
	djangotest.EachDB(t, bcModels(), func(t *testing.T, db *orm.DB) {
		ctx := context.Background()
		const msg = "can't bulk create a multi-table inherited model"
		err := orm.Query[bcPizzeria](db).BulkCreate(ctx, []*bcPizzeria{
			{bcRestaurant{Name: "The Art of Pizza"}},
		})
		assertErrorContains(t, err, msg)
		err = orm.Query[bcProxyMultiCountry](db).BulkCreate(ctx, []*bcProxyMultiCountry{
			{bcProxyCountry{bcCountry{Name: "Fillory", IsoTwoLetter: "FL"}}},
		})
		assertErrorContains(t, err, msg)
		err = orm.Query[bcProxyMultiProxyCountry](db).BulkCreate(ctx, []*bcProxyMultiProxyCountry{
			{bcProxyMultiCountry{bcProxyCountry{bcCountry{Name: "Fillory", IsoTwoLetter: "FL"}}}},
		})
		assertErrorContains(t, err, msg)
	})
}

// Ported from Django: tests/bulk_create/tests.py::BulkCreateTests.test_proxy_inheritance_supported
//
// Go: a slice holds the objects of one model, so the proxy country and the
// concrete one are created by two calls.
func TestBulkCreateProxyInheritanceSupported(t *testing.T) {
	djangotest.EachDB(t, bcModels(), func(t *testing.T, db *orm.DB) {
		bcCreate(t, db, []*bcProxyCountry{{bcCountry{Name: "Qwghlm", IsoTwoLetter: "QW"}}})
		bcCreate(t, db, []*bcCountry{{Name: "Tortall", IsoTwoLetter: "TA"}})
		djangotest.AssertQuerySetEqual(t, orm.Query[bcProxyCountry](db), []string{"Qwghlm", "Tortall"},
			func(c bcProxyCountry) string { return c.Name }, djangotest.Unordered())

		bcCreate(t, db, []*bcProxyProxyCountry{{bcProxyCountry{bcCountry{Name: "Netherlands", IsoTwoLetter: "NT"}}}})
		djangotest.AssertQuerySetEqual(t, orm.Query[bcProxyProxyCountry](db), []string{"Qwghlm", "Tortall", "Netherlands"},
			func(c bcProxyProxyCountry) string { return c.Name }, djangotest.Unordered())
	})
}

// Ported from Django: tests/bulk_create/tests.py::BulkCreateTests.test_ignore_update_conflicts_exclusive
func TestBulkCreateIgnoreUpdateConflictsExclusive(t *testing.T) {
	djangotest.EachDB(t, bcModels(), func(t *testing.T, db *orm.DB) {
		err := orm.Query[bcCountry](db).BulkCreate(context.Background(), bcData(),
			orm.IgnoreConflicts(), orm.UpdateConflicts(nil))
		assertErrorContains(t, err, "IgnoreConflicts and UpdateConflicts are mutually exclusive")
	})
}

// Ported from Django: tests/bulk_create/tests.py::BulkCreateTests.test_update_conflicts_no_update_fields
func TestBulkCreateUpdateConflictsNoUpdateFields(t *testing.T) {
	djangotest.EachDB(t, bcModels(), func(t *testing.T, db *orm.DB) {
		err := orm.Query[bcCountry](db).BulkCreate(context.Background(), bcData(), orm.UpdateConflicts(nil))
		assertErrorContains(t, err, "fields that will be updated when a row insertion fails on conflicts must be provided")
	})
}

// bcTwoFieldsPair returns two TwoFields objects, the first with f1 and f2 of
// 1, the second of 2.
func bcTwoFieldsPair(first, second string) []*bcTwoFields {
	return []*bcTwoFields{{F1: 1, F2: 1, Name: first}, {F1: 2, F2: 2, Name: second}}
}

// Ported from Django: tests/bulk_create/tests.py::BulkCreateTests.test_update_conflicts_nonexistent_update_fields
func TestBulkCreateUpdateConflictsNonexistentUpdateFields(t *testing.T) {
	djangotest.EachDB(t, bcModels(), func(t *testing.T, db *orm.DB) {
		err := orm.Query[bcTwoFields](db).BulkCreate(context.Background(), bcTwoFieldsPair("", ""),
			orm.UpdateConflicts([]string{"f1"}, "nonexistent"))
		var fieldErr *orm.FieldError
		if !errors.As(err, &fieldErr) {
			t.Fatalf("error = %v, want a FieldError", err)
		}
		assertErrorContains(t, err, "bcTwoFields: has no field named 'nonexistent'")
	})
}

// Ported from Django: tests/bulk_create/tests.py::BulkCreateTests.test_update_conflicts_unique_fields_required
func TestBulkCreateUpdateConflictsUniqueFieldsRequired(t *testing.T) {
	djangotest.EachDB(t, bcModels(), func(t *testing.T, db *orm.DB) {
		err := orm.Query[bcTwoFields](db).BulkCreate(context.Background(), bcTwoFieldsPair("", ""),
			orm.UpdateConflicts(nil, "f1"))
		assertErrorContains(t, err, "unique fields that can trigger the upsert must be provided")
	})
}

// Ported from Django: tests/bulk_create/tests.py::BulkCreateTests.test_update_conflicts_invalid_update_fields
func TestBulkCreateUpdateConflictsInvalidUpdateFields(t *testing.T) {
	djangotest.EachDB(t, bcModels(), func(t *testing.T, db *orm.DB) {
		ctx := context.Background()
		const msg = "bulk_create() can only be used with concrete fields in update_fields"
		// Reverse one-to-one relationship.
		err := orm.Query[bcCountry](db).BulkCreate(ctx, bcData(),
			orm.UpdateConflicts([]string{"pk"}, "relatedmodel"))
		assertErrorContains(t, err, msg)
		// Many-to-many relationship.
		err = orm.Query[bcRelatedModel](db).BulkCreate(ctx, []*bcRelatedModel{{Country: o2oOf(bcData()[0])}},
			orm.UpdateConflicts([]string{"country"}, "big_auto_fields"))
		assertErrorContains(t, err, msg)
	})
}

// Ported from Django: tests/bulk_create/tests.py::BulkCreateTests.test_update_conflicts_pk_in_update_fields
func TestBulkCreateUpdateConflictsPKInUpdateFields(t *testing.T) {
	djangotest.EachDB(t, bcModels(), func(t *testing.T, db *orm.DB) {
		err := orm.Query[bcBigAutoFieldModel](db).BulkCreate(context.Background(), []*bcBigAutoFieldModel{{}},
			orm.UpdateConflicts([]string{"id"}, "id"))
		assertErrorContains(t, err, "bulk_create() cannot be used with primary keys in update_fields")
	})
}

// Ported from Django: tests/bulk_create/tests.py::BulkCreateTests.test_update_conflicts_invalid_unique_fields
func TestBulkCreateUpdateConflictsInvalidUniqueFields(t *testing.T) {
	djangotest.EachDB(t, bcModels(), func(t *testing.T, db *orm.DB) {
		ctx := context.Background()
		const msg = "bulk_create() can only be used with concrete fields in unique_fields"
		// Reverse one-to-one relationship.
		err := orm.Query[bcCountry](db).BulkCreate(ctx, bcData(),
			orm.UpdateConflicts([]string{"relatedmodel"}, "name"))
		assertErrorContains(t, err, msg)
		// Many-to-many relationship.
		err = orm.Query[bcRelatedModel](db).BulkCreate(ctx, []*bcRelatedModel{{Country: o2oOf(bcData()[0])}},
			orm.UpdateConflicts([]string{"big_auto_fields"}, "name"))
		assertErrorContains(t, err, msg)
	})
}

// bcAssertKeysSet checks that BulkCreate wrote a primary key back into each
// object, as Django checks with can_return_rows_from_bulk_insert, which
// SQLite and PostgreSQL both have.
func bcAssertKeysSet[T any](t *testing.T, objs []*T, id func(*T) int64) {
	t.Helper()
	for i, obj := range objs {
		if id(obj) == 0 {
			t.Errorf("object %d has no primary key", i)
		}
	}
}

// bcTwoFieldsRow is a TwoFields row without its primary key.
type bcTwoFieldsRow struct {
	F1, F2 int64
	Name   string
}

// bcTwoFieldsRowOf returns the row of o without its primary key.
func bcTwoFieldsRowOf(o bcTwoFields) bcTwoFieldsRow { return bcTwoFieldsRow{o.F1, o.F2, o.Name} }

// bcUpdateConflictsTwoFields is _test_update_conflicts_two_fields. It returns
// the error of the conflicting BulkCreate.
func bcUpdateConflictsTwoFields(t *testing.T, db *orm.DB, unique ...string) error {
	t.Helper()
	rows := orm.Query[bcTwoFields](db)
	bcCreate(t, db, bcTwoFieldsPair("a", "b"))
	djangotest.AssertEqual(t, mustCount(t, rows), 2)

	conflicting := bcTwoFieldsPair("c", "d")
	if err := rows.BulkCreate(context.Background(), conflicting, orm.UpdateConflicts(unique, "name")); err != nil {
		return err
	}
	bcAssertKeysSet(t, conflicting, func(o *bcTwoFields) int64 { return o.ID })
	djangotest.AssertEqual(t, mustCount(t, rows), 2)
	djangotest.AssertQuerySetEqual(t, rows, []bcTwoFieldsRow{{1, 1, "c"}, {2, 2, "d"}},
		bcTwoFieldsRowOf, djangotest.Unordered())
	return nil
}

// Ported from Django: tests/bulk_create/tests.py::BulkCreateTests.test_update_conflicts_two_fields_unique_fields_first
func TestBulkCreateUpdateConflictsTwoFieldsUniqueFieldsFirst(t *testing.T) {
	djangotest.EachDB(t, bcModels(), func(t *testing.T, db *orm.DB) {
		if err := bcUpdateConflictsTwoFields(t, db, "f1"); err != nil {
			t.Fatal(err)
		}
	})
}

// Ported from Django: tests/bulk_create/tests.py::BulkCreateTests.test_update_conflicts_two_fields_unique_fields_second
func TestBulkCreateUpdateConflictsTwoFieldsUniqueFieldsSecond(t *testing.T) {
	djangotest.EachDB(t, bcModels(), func(t *testing.T, db *orm.DB) {
		if err := bcUpdateConflictsTwoFields(t, db, "f2"); err != nil {
			t.Fatal(err)
		}
	})
}

// Ported from Django: tests/bulk_create/tests.py::BulkCreateTests.test_update_conflicts_unique_fields_pk
func TestBulkCreateUpdateConflictsUniqueFieldsPK(t *testing.T) {
	djangotest.EachDB(t, bcModels(), func(t *testing.T, db *orm.DB) {
		rows := orm.Query[bcTwoFields](db)
		bcCreate(t, db, bcTwoFieldsPair("a", "b"))
		obj1 := mustGet(t, rows, "f1", 1)
		obj2 := mustGet(t, rows, "f1", 2)

		// The rows conflict on their primary keys; only the name is updated.
		conflicting := []*bcTwoFields{
			{ID: obj1.ID, F1: 3, F2: 3, Name: "c"},
			{ID: obj2.ID, F1: 4, F2: 4, Name: "d"},
		}
		bcCreate(t, db, conflicting, orm.UpdateConflicts([]string{"pk"}, "name"))
		bcAssertKeysSet(t, conflicting, func(o *bcTwoFields) int64 { return o.ID })
		djangotest.AssertEqual(t, mustCount(t, rows), 2)
		djangotest.AssertQuerySetEqual(t, rows, []bcTwoFieldsRow{{1, 1, "c"}, {2, 2, "d"}},
			bcTwoFieldsRowOf, djangotest.Unordered())
	})
}

// Ported from Django: tests/bulk_create/tests.py::BulkCreateTests.test_update_conflicts_two_fields_unique_fields_both
//
// Go: f1 and f2 are unique each, and no constraint covers both, so the
// database rejects the conflict target.
func TestBulkCreateUpdateConflictsTwoFieldsUniqueFieldsBoth(t *testing.T) {
	djangotest.EachDB(t, bcModels(), func(t *testing.T, db *orm.DB) {
		err := bcUpdateConflictsTwoFields(t, db, "f1", "f2")
		if err == nil || errors.Is(err, orm.ErrIntegrity) {
			t.Errorf("error = %v, want a database error that is not an integrity error", err)
		}
	})
}

// bcCountryRow is a Country row by its code and description.
type bcCountryRow struct{ IsoTwoLetter, Description string }

// bcUpdateConflictsUniqueTwoFields is _test_update_conflicts_unique_two_fields.
// It returns the error of the conflicting BulkCreate.
func bcUpdateConflictsUniqueTwoFields(t *testing.T, db *orm.DB, unique ...string) error {
	t.Helper()
	rows := orm.Query[bcCountry](db)
	bcCreate(t, db, bcData())
	djangotest.AssertEqual(t, mustCount(t, rows), 4)

	newData := []*bcCountry{
		// Conflicting countries.
		{Name: "Germany", IsoTwoLetter: "DE", Description: "Germany is a country in Central Europe."},
		{
			Name: "Czech Republic", IsoTwoLetter: "CZ",
			Description: "The Czech Republic is a landlocked country in Central Europe.",
		},
		// New countries.
		{Name: "Australia", IsoTwoLetter: "AU"},
		{Name: "Japan", IsoTwoLetter: "JP", Description: "Japan is an island country in East Asia."},
	}
	if err := rows.BulkCreate(context.Background(), newData, orm.UpdateConflicts(unique, "description")); err != nil {
		return err
	}
	bcAssertKeysSet(t, newData, func(c *bcCountry) int64 { return c.ID })
	djangotest.AssertEqual(t, mustCount(t, rows), 6)
	djangotest.AssertQuerySetEqual(t, rows, []bcCountryRow{
		{"US", ""},
		{"NL", ""},
		{"DE", "Germany is a country in Central Europe."},
		{"CZ", "The Czech Republic is a landlocked country in Central Europe."},
		{"AU", ""},
		{"JP", "Japan is an island country in East Asia."},
	}, func(c bcCountry) bcCountryRow { return bcCountryRow{c.IsoTwoLetter, c.Description} }, djangotest.Unordered())
	return nil
}

// Ported from Django: tests/bulk_create/tests.py::BulkCreateTests.test_update_conflicts_unique_two_fields_unique_fields_both
func TestBulkCreateUpdateConflictsUniqueTwoFieldsUniqueFieldsBoth(t *testing.T) {
	djangotest.EachDB(t, bcModels(), func(t *testing.T, db *orm.DB) {
		if err := bcUpdateConflictsUniqueTwoFields(t, db, "iso_two_letter", "name"); err != nil {
			t.Fatal(err)
		}
	})
}

// Ported from Django: tests/bulk_create/tests.py::BulkCreateTests.test_update_conflicts_unique_two_fields_unique_fields_one
//
// Go: the unique constraint covers the code and the name, so the database
// rejects a conflict target of the code alone.
func TestBulkCreateUpdateConflictsUniqueTwoFieldsUniqueFieldsOne(t *testing.T) {
	djangotest.EachDB(t, bcModels(), func(t *testing.T, db *orm.DB) {
		err := bcUpdateConflictsUniqueTwoFields(t, db, "iso_two_letter")
		if err == nil || errors.Is(err, orm.ErrIntegrity) {
			t.Errorf("error = %v, want a database error that is not an integrity error", err)
		}
	})
}

// bcUpsertRow is an UpsertConflict row without its primary key.
type bcUpsertRow struct {
	Number, Rank int64
	Name         string
}

// Ported from Django: tests/bulk_create/tests.py::BulkCreateTests.test_update_conflicts_unique_fields
//
// Go: the test inlines _test_update_conflicts with unique_fields=["number"].
func TestBulkCreateUpdateConflictsUniqueFields(t *testing.T) {
	djangotest.EachDB(t, bcModels(), func(t *testing.T, db *orm.DB) {
		rows := orm.Query[bcUpsertConflict](db)
		upsert := orm.UpdateConflicts([]string{"number"}, "name", "rank")
		rowOf := func(u bcUpsertConflict) bcUpsertRow { return bcUpsertRow{u.Number, u.Rank, u.Name} }
		id := func(u *bcUpsertConflict) int64 { return u.ID }
		bcCreate(t, db, []*bcUpsertConflict{
			{Number: 1, Rank: 1, Name: "John"},
			{Number: 2, Rank: 2, Name: "Mary"},
			{Number: 3, Rank: 3, Name: "Hannah"},
		})
		djangotest.AssertEqual(t, mustCount(t, rows), 3)

		conflicting := []*bcUpsertConflict{
			{Number: 1, Rank: 4, Name: "Steve"},
			{Number: 2, Rank: 2, Name: "Olivia"},
			{Number: 3, Rank: 1, Name: "Hannah"},
		}
		bcCreate(t, db, conflicting, upsert)
		bcAssertKeysSet(t, conflicting, id)
		djangotest.AssertEqual(t, mustCount(t, rows), 3)
		djangotest.AssertQuerySetEqual(t, rows, []bcUpsertRow{{1, 4, "Steve"}, {2, 2, "Olivia"}, {3, 1, "Hannah"}},
			rowOf, djangotest.Unordered())

		// Django passes the same objects again, which now carry the keys of
		// the rows they updated, and a new one.
		more := []*bcUpsertConflict{conflicting[0], conflicting[1], conflicting[2], {Number: 4, Rank: 4, Name: "Mark"}}
		bcCreate(t, db, more, upsert)
		bcAssertKeysSet(t, more, id)
		djangotest.AssertEqual(t, mustCount(t, rows), 4)
		djangotest.AssertQuerySetEqual(t, rows,
			[]bcUpsertRow{{1, 4, "Steve"}, {2, 2, "Olivia"}, {3, 1, "Hannah"}, {4, 4, "Mark"}},
			rowOf, djangotest.Unordered())
	})
}

// Ported from Django: tests/bulk_create/tests.py::BulkCreateTests.test_update_conflicts_unique_fields_update_fields_db_column
func TestBulkCreateUpdateConflictsUniqueFieldsUpdateFieldsDBColumn(t *testing.T) {
	djangotest.EachDB(t, bcModels(), func(t *testing.T, db *orm.DB) {
		rows := orm.Query[bcFieldsWithDBColumns](db)
		bcCreate(t, db, []*bcFieldsWithDBColumns{{Rank: 1, Name: "a"}, {Rank: 2, Name: "b"}})
		djangotest.AssertEqual(t, mustCount(t, rows), 2)

		conflicting := []*bcFieldsWithDBColumns{{Rank: 1, Name: "c"}, {Rank: 2, Name: "d"}}
		bcCreate(t, db, conflicting, orm.UpdateConflicts([]string{"rank"}, "name"))
		bcAssertKeysSet(t, conflicting, func(o *bcFieldsWithDBColumns) int64 { return o.ID })
		djangotest.AssertEqual(t, mustCount(t, rows), 2)
		type rankName struct {
			Rank int64
			Name string
		}
		djangotest.AssertQuerySetEqual(t, rows, []rankName{{1, "c"}, {2, "d"}},
			func(o bcFieldsWithDBColumns) rankName { return rankName{o.Rank, o.Name} }, djangotest.Unordered())
	})
}

// bcDBDefaultModel is tests/bulk_create/models.py::DbDefaultModel.
type bcDBDefaultModel struct {
	ID        int64
	Name      string `orm:"max_length=10"`
	CreatedAt time.Time
}

// Meta gives created_at its database default, Django's db_default=Now().
func (bcDBDefaultModel) Meta() orm.Meta {
	return orm.Meta{DBDefault: map[string]orm.Expr{"created_at": orm.Now()}}
}

// bcDBDefaultPrimaryKey is tests/bulk_create/models.py::DbDefaultPrimaryKey.
type bcDBDefaultPrimaryKey struct {
	ID time.Time `orm:"pk"`
}

// Meta gives the primary key its database default, Django's
// db_default=Now().
func (bcDBDefaultPrimaryKey) Meta() orm.Meta {
	return orm.Meta{DBDefault: map[string]orm.Expr{"id": orm.Now()}}
}

// Ported from Django: tests/bulk_create/tests.py::BulkCreateTests.test_db_default_field_excluded
func TestBulkCreateDBDefaultFieldExcluded(t *testing.T) {
	models := []any{djangotest.App("bulk_create", &bcDBDefaultModel{})}
	djangotest.EachDB(t, models, func(t *testing.T, db *orm.DB) {
		createdAt := db.Dialect().Quote("created_at")
		// created_at is excluded when no db_default override is provided.
		// Both dialects return the rows of a bulk insert, which names it.
		capture := djangotest.CaptureQueries(db)
		bcCreate(t, db, []*bcDBDefaultModel{{Name: "foo"}, {Name: "bar"}})
		capture.Stop()
		djangotest.AssertEqual(t, capture.Len(), 1)
		djangotest.AssertEqual(t, strings.Count(capture.Queries()[0].SQL, createdAt), 1)
		// created_at is included when a db_default override is provided.
		capture = djangotest.CaptureQueries(db)
		bcCreate(t, db, []*bcDBDefaultModel{{Name: "foo", CreatedAt: time.Now()}, {Name: "bar"}})
		capture.Stop()
		djangotest.AssertEqual(t, capture.Len(), 1)
		djangotest.AssertEqual(t, strings.Count(capture.Queries()[0].SQL, createdAt), 2)
	})
}

// Ported from Django: tests/bulk_create/tests.py::BulkCreateTests.test_db_default_primary_key
func TestBulkCreateDBDefaultPrimaryKey(t *testing.T) {
	models := []any{djangotest.App("bulk_create", &bcDBDefaultPrimaryKey{})}
	djangotest.EachDB(t, models, func(t *testing.T, db *orm.DB) {
		obj := &bcDBDefaultPrimaryKey{}
		bcCreate(t, db, []*bcDBDefaultPrimaryKey{obj})
		djangotest.AssertEqual(t, obj.ID.IsZero(), false)
	})
}

// bcUnusedCountryID returns a primary key far enough above the used ones that
// the keys generated next do not reach it.
func bcUnusedCountryID(t *testing.T, db *orm.DB) int64 {
	t.Helper()
	last, err := orm.Query[bcCountry](db).Last(context.Background())
	if errors.Is(err, orm.ErrDoesNotExist) {
		return 110
	}
	djangotest.AssertEqual(t, err, nil)
	return last.ID + 100
}

// Ported from Django: tests/bulk_create/tests.py::BulkCreateTransactionTests.test_no_unnecessary_transaction
func TestBulkCreateNoUnnecessaryTransaction(t *testing.T) {
	djangotest.EachDB(t, bcModels(), func(t *testing.T, db *orm.DB) {
		unused := bcUnusedCountryID(t, db)
		djangotest.AssertNumQueries(t, db, 1, func() {
			bcCreate(t, db, []*bcCountry{{ID: unused, Name: "France", IsoTwoLetter: "FR"}})
		})
		djangotest.AssertNumQueries(t, db, 1, func() {
			bcCreate(t, db, []*bcCountry{{Name: "Canada", IsoTwoLetter: "CA"}})
		})
	})
}

// Ported from Django: tests/bulk_create/tests.py::BulkCreateTransactionTests.test_objs_with_and_without_pk
//
// Django counts four queries: the two INSERT statements and the BEGIN and
// COMMIT around them. The query hooks do not see the BEGIN and COMMIT of the
// outermost transaction, so two are counted here.
func TestBulkCreateObjsWithAndWithoutPK(t *testing.T) {
	djangotest.EachDB(t, bcModels(), func(t *testing.T, db *orm.DB) {
		unused := bcUnusedCountryID(t, db)
		djangotest.AssertNumQueries(t, db, 2, func() {
			bcCreate(t, db, []*bcCountry{
				{ID: unused, Name: "France", IsoTwoLetter: "FR"},
				{Name: "Canada", IsoTwoLetter: "CA"},
			})
		})
		djangotest.AssertEqual(t, mustCount(t, orm.Query[bcCountry](db)), 2)
	})
}

// Ported from Django: tests/bulk_create/tests.py::BulkCreateTransactionTests.test_multiple_batches
//
// As in the test above, the BEGIN and COMMIT that Django counts are not seen
// here.
func TestBulkCreateMultipleBatches(t *testing.T) {
	djangotest.EachDB(t, bcModels(), func(t *testing.T, db *orm.DB) {
		djangotest.AssertNumQueries(t, db, 2, func() {
			bcCreate(t, db, []*bcCountry{
				{Name: "France", IsoTwoLetter: "FR"},
				{Name: "Canada", IsoTwoLetter: "CA"},
			}, orm.BatchSize(1))
		})
	})
}

// TestBulkCreateRollsBackEveryBatch has no Django counterpart: when a later
// batch fails, the rows of the earlier ones are not kept.
func TestBulkCreateRollsBackEveryBatch(t *testing.T) {
	djangotest.EachDB(t, bcModels(), func(t *testing.T, db *orm.DB) {
		objs := []*bcTwoFields{{F1: 1, F2: 1}, {F1: 2, F2: 2}, {F1: 1, F2: 3}}
		err := orm.Query[bcTwoFields](db).BulkCreate(context.Background(), objs, orm.BatchSize(1))
		if !errors.Is(err, orm.ErrUniqueViolation) {
			t.Errorf("error = %v, want a unique violation", err)
		}
		djangotest.AssertEqual(t, mustCount(t, orm.Query[bcTwoFields](db)), 0)
	})
}

// TestBulkCreateAppliesDefaultsAndStamps has no Django counterpart in this
// test module: a bulk insert fills in the defaults and the auto_now fields
// like Create.
func TestBulkCreateAppliesDefaultsAndStamps(t *testing.T) {
	type stamped struct {
		ID      int64
		Status  string    `orm:"max_length=10;default=new"`
		Created time.Time `orm:"auto_now_add"`
	}
	djangotest.EachDB(t, []any{djangotest.App("bulk_create", &stamped{})}, func(t *testing.T, db *orm.DB) {
		objs := []*stamped{{}, {Status: "done"}}
		bcCreate(t, db, objs)
		djangotest.AssertEqual(t, objs[0].Status, "new")
		rows := mustAll(t, orm.Query[stamped](db).OrderBy("id"))
		djangotest.AssertEqual(t, len(rows), 2)
		djangotest.AssertEqual(t, rows[0].Status, "new")
		djangotest.AssertEqual(t, rows[1].Status, "done")
		djangotest.AssertEqual(t, rows[0].Created.IsZero(), false)
	})
}
