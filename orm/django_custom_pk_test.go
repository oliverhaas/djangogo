package orm_test

import (
	"context"
	"database/sql/driver"
	"math/rand/v2"
	"testing"

	"github.com/oliverhaas/djangogo/djangotest"
	"github.com/oliverhaas/djangogo/orm"
)

// cpkEmployee is Django's custom_pk.Employee.
type cpkEmployee struct {
	EmployeeCode int64  `orm:"pk;type=int;column=code"`
	FirstName    string `orm:"max_length=20"`
	LastName     string `orm:"max_length=20"`
}

// Meta returns the model metadata for cpkEmployee.
func (cpkEmployee) Meta() orm.Meta {
	return orm.Meta{Ordering: []string{"last_name", "first_name"}}
}

// String returns the employee's full name.
func (e cpkEmployee) String() string {
	return e.FirstName + " " + e.LastName
}

// cpkBusiness is Django's custom_pk.Business.
type cpkBusiness struct {
	Name      string `orm:"pk;max_length=20"`
	Employees orm.M2M[cpkEmployee]
}

// Meta returns the model metadata for cpkBusiness.
func (cpkBusiness) Meta() orm.Meta {
	return orm.Meta{VerboseNamePlural: "businesses"}
}

// cpkMyWrapper is tests/custom_pk/fields.py::MyWrapper, the value of
// MyWrapperField.
type cpkMyWrapper struct {
	value string
}

// String returns the wrapped text.
func (w cpkMyWrapper) String() string { return w.value }

// Scan wraps the text of the column, MyWrapperField.from_db_value.
func (w *cpkMyWrapper) Scan(src any) error {
	s, _ := src.(string)
	w.value = s
	return nil
}

// Value returns the wrapped text, MyWrapperField.get_db_prep_value, and NULL
// for an empty one.
func (w cpkMyWrapper) Value() (driver.Value, error) {
	if w.value == "" {
		return nil, nil
	}
	return w.value, nil
}

// PreSave gives an empty value ten random lowercase letters,
// MyWrapperField.pre_save.
func (w *cpkMyWrapper) PreSave(bool) error {
	if w.value == "" {
		const letters = "abcdefghijklmnopqrstuvwxyz"
		b := make([]byte, 10)
		for i, j := range rand.Perm(len(letters))[:10] {
			b[i] = letters[j]
		}
		w.value = string(b)
	}
	return nil
}

// cpkBar is Django's custom_pk.Bar: a primary key of a custom field type.
// The tag gives the base field and the options of MyWrapperField.
type cpkBar struct {
	ID cpkMyWrapper `orm:"pk;type=char;max_length=10;index"`
}

// cpkFoo is Django's custom_pk.Foo.
type cpkFoo struct {
	ID  int64
	Bar orm.FK[cpkBar] `orm:"on_delete=cascade"`
}

// cpkMyAutoID is the value of tests/custom_pk/fields.py::MyAutoField: a
// MyWrapper of the generated key.
type cpkMyAutoID struct {
	value int64
}

// Scan wraps the key of the column, MyAutoField.from_db_value.
func (w *cpkMyAutoID) Scan(src any) error {
	n, _ := src.(int64)
	w.value = n
	return nil
}

// Value returns the key, MyAutoField.get_prep_value.
func (w cpkMyAutoID) Value() (driver.Value, error) { return w.value, nil }

// cpkCustomAutoFieldModel is Django's custom_pk.CustomAutoFieldModel.
type cpkCustomAutoFieldModel struct {
	ID cpkMyAutoID `orm:"pk;type=auto"`
}

// cpkModels returns the models of Django's custom_pk test app.
func cpkModels() []any {
	return []any{djangotest.App("custom_pk",
		&cpkEmployee{}, &cpkBusiness{}, &cpkBar{}, &cpkFoo{}, &cpkCustomAutoFieldModel{})}
}

// cpkFixture holds the rows created by BasicCustomPKTests.setUpTestData.
type cpkFixture struct {
	dan      *cpkEmployee
	fran     *cpkEmployee
	business *cpkBusiness
}

// cpkSetUp creates the rows of BasicCustomPKTests.setUpTestData.
func cpkSetUp(t *testing.T, db *orm.DB) cpkFixture {
	t.Helper()
	dan := create(t, db, &cpkEmployee{
		EmployeeCode: 123,
		FirstName:    "Dan",
		LastName:     "Jones",
	})
	fran := create(t, db, &cpkEmployee{
		EmployeeCode: 456,
		FirstName:    "Fran",
		LastName:     "Bones",
	})
	business := create(t, db, &cpkBusiness{Name: "Sears"})
	if err := orm.Many[cpkEmployee](db, business, "employees").Add(context.Background(), dan, fran); err != nil {
		t.Fatalf("business.employees.Add: %v", err)
	}
	return cpkFixture{dan: dan, fran: fran, business: business}
}

// cpkBusinessName returns the Name of a cpkBusiness row for AssertQuerySetEqual.
func cpkBusinessName(b cpkBusiness) string { return b.Name }

// Ported from Django: tests/custom_pk/tests.py::BasicCustomPKTests.test_querysets
func TestBasicCustomPKQuerysets(t *testing.T) {
	djangotest.EachDB(t, cpkModels(), func(t *testing.T, db *orm.DB) {
		fx := cpkSetUp(t, db)

		djangotest.AssertSequenceEqual(t,
			mustAll(t, orm.Query[cpkEmployee](db).Filter("pk", 123)),
			[]cpkEmployee{*fx.dan})
		djangotest.AssertSequenceEqual(t,
			mustAll(t, orm.Query[cpkEmployee](db).Filter("employee_code", 123)),
			[]cpkEmployee{*fx.dan})
		djangotest.AssertSequenceEqual(t,
			mustAll(t, orm.Query[cpkEmployee](db).Filter("pk__in", []int64{123, 456})),
			[]cpkEmployee{*fx.fran, *fx.dan})
		djangotest.AssertSequenceEqual(t,
			mustAll(t, orm.Query[cpkEmployee](db)),
			[]cpkEmployee{*fx.fran, *fx.dan})

		djangotest.AssertQuerySetEqual(t,
			orm.Query[cpkBusiness](db).Filter("name", "Sears"),
			[]string{"Sears"}, cpkBusinessName)
		djangotest.AssertQuerySetEqual(t,
			orm.Query[cpkBusiness](db).Filter("pk", "Sears"),
			[]string{"Sears"}, cpkBusinessName)
	})
}

// Ported from Django: tests/custom_pk/tests.py::BasicCustomPKTests.test_querysets_related_name
func TestBasicCustomPKQuerysetsRelatedName(t *testing.T) {
	djangotest.EachDB(t, cpkModels(), func(t *testing.T, db *orm.DB) {
		fx := cpkSetUp(t, db)

		djangotest.AssertSequenceEqual(t,
			mustAll(t, orm.Many[cpkEmployee](db, fx.business, "employees").QuerySet()),
			[]cpkEmployee{*fx.fran, *fx.dan})
		djangotest.AssertQuerySetEqual(t,
			orm.Many[cpkBusiness](db, fx.fran, "cpkbusiness_set").QuerySet(),
			[]string{"Sears"}, cpkBusinessName)
	})
}

// Ported from Django: tests/custom_pk/tests.py::BasicCustomPKTests.test_querysets_relational
func TestBasicCustomPKQuerysetsRelational(t *testing.T) {
	djangotest.EachDB(t, cpkModels(), func(t *testing.T, db *orm.DB) {
		fx := cpkSetUp(t, db)

		djangotest.AssertSequenceEqual(t,
			mustAll(t, orm.Query[cpkEmployee](db).Filter("cpkbusiness__name", "Sears")),
			[]cpkEmployee{*fx.fran, *fx.dan})
		djangotest.AssertSequenceEqual(t,
			mustAll(t, orm.Query[cpkEmployee](db).Filter("cpkbusiness__pk", "Sears")),
			[]cpkEmployee{*fx.fran, *fx.dan})

		djangotest.AssertQuerySetEqual(t,
			orm.Query[cpkBusiness](db).Filter("employees__employee_code", 123),
			[]string{"Sears"}, cpkBusinessName)
		djangotest.AssertQuerySetEqual(t,
			orm.Query[cpkBusiness](db).Filter("employees__pk", 123),
			[]string{"Sears"}, cpkBusinessName)

		djangotest.AssertQuerySetEqual(t,
			orm.Query[cpkBusiness](db).Filter("employees__first_name__startswith", "Fran"),
			[]string{"Sears"}, cpkBusinessName)
	})
}

// Ported from Django: tests/custom_pk/tests.py::BasicCustomPKTests.test_get
func TestBasicCustomPKGet(t *testing.T) {
	djangotest.EachDB(t, cpkModels(), func(t *testing.T, db *orm.DB) {
		ctx := context.Background()
		fx := cpkSetUp(t, db)

		got, err := orm.Query[cpkEmployee](db).Get(ctx, "pk", 123)
		if err != nil {
			t.Fatalf("Get(pk=123): %v", err)
		}
		djangotest.AssertEqual(t, got, *fx.dan)

		got, err = orm.Query[cpkEmployee](db).Get(ctx, "pk", 456)
		if err != nil {
			t.Fatalf("Get(pk=456): %v", err)
		}
		djangotest.AssertEqual(t, got, *fx.fran)

		_, err = orm.Query[cpkEmployee](db).Get(ctx, "pk", 42)
		djangotest.AssertErrorIs(t, err, orm.ErrDoesNotExist)

		// Use the name of the primary key, rather than pk.
		got, err = orm.Query[cpkEmployee](db).Get(ctx, "employee_code", 123)
		if err != nil {
			t.Fatalf("Get(employee_code=123): %v", err)
		}
		djangotest.AssertEqual(t, got, *fx.dan)
	})
}

// Ported from Django: tests/custom_pk/tests.py::BasicCustomPKTests.test_pk_attributes
func TestBasicCustomPKPkAttributes(t *testing.T) {
	djangotest.EachDB(t, cpkModels(), func(t *testing.T, db *orm.DB) {
		ctx := context.Background()
		cpkSetUp(t, db)

		// pk can be used as a substitute for the primary key.
		e, err := orm.Query[cpkEmployee](db).Get(ctx, "pk", 123)
		if err != nil {
			t.Fatalf("Get(pk=123): %v", err)
		}
		djangotest.AssertEqual(t, e.EmployeeCode, int64(123))

		// No default id field is added to the model.
		m, _ := db.Registry().ModelOf(e)
		_, hasID := m.FieldByAttr("id")
		djangotest.AssertEqual(t, hasID, false)
		_, err = orm.Query[cpkEmployee](db).Get(ctx, "id", 123)
		assertFieldError(t, err, "cannot resolve keyword 'id' into field")
	})
}

// Ported from Django: tests/custom_pk/tests.py::BasicCustomPKTests.test_in_bulk
func TestBasicCustomPKInBulk(t *testing.T) {
	djangotest.EachDB(t, cpkModels(), func(t *testing.T, db *orm.DB) {
		ctx := context.Background()
		fx := cpkSetUp(t, db)

		emps, err := orm.InBulk(ctx, orm.Query[cpkEmployee](db), []int64{123, 456})
		if err != nil {
			t.Fatalf("InBulk(Employee): %v", err)
		}
		djangotest.AssertEqual(t, emps[123], *fx.dan)

		businesses, err := orm.InBulk(ctx, orm.Query[cpkBusiness](db), []string{"Sears"})
		if err != nil {
			t.Fatalf("InBulk(Business): %v", err)
		}
		djangotest.AssertEqual(t, businesses, map[string]cpkBusiness{"Sears": *fx.business})
	})
}

// Ported from Django: tests/custom_pk/tests.py::BasicCustomPKTests.test_save
func TestBasicCustomPKSave(t *testing.T) {
	djangotest.EachDB(t, cpkModels(), func(t *testing.T, db *orm.DB) {
		ctx := context.Background()
		fx := cpkSetUp(t, db)

		fran, err := orm.Query[cpkEmployee](db).Get(ctx, "pk", 456)
		if err != nil {
			t.Fatalf("Get(pk=456): %v", err)
		}
		fran.LastName = "Jones"
		if err := orm.Query[cpkEmployee](db).Save(ctx, &fran); err != nil {
			t.Fatalf("Save: %v", err)
		}

		djangotest.AssertSequenceEqual(t,
			mustAll(t, orm.Query[cpkEmployee](db).Filter("last_name", "Jones")),
			[]cpkEmployee{*fx.dan, fran})
	})
}

// Ported from Django: tests/custom_pk/tests.py::CustomPKTests.test_custom_pk_create
//
// A Go struct has no pk alias for its primary key field, so the creates
// with Django's pk keyword go through GetOrCreate, which takes it.
func TestCustomPKCustomPkCreate(t *testing.T) {
	djangotest.EachDB(t, cpkModels(), func(t *testing.T, db *orm.DB) {
		ctx := context.Background()
		create(t, db, &cpkEmployee{EmployeeCode: 1234, FirstName: "Foo", LastName: "Bar"})
		if _, _, err := orm.Query[cpkEmployee](db).GetOrCreate(
			ctx, orm.Defaults{"first_name": "Foo", "last_name": "Baz"}, "pk", int64(1235),
		); err != nil {
			t.Fatalf("GetOrCreate(Employee pk=1235): %v", err)
		}
		create(t, db, &cpkBusiness{Name: "Bears"})
		if _, _, err := orm.Query[cpkBusiness](db).GetOrCreate(ctx, nil, "pk", "Tears"); err != nil {
			t.Fatalf("GetOrCreate(Business pk=Tears): %v", err)
		}
	})
}

// Ported from Django: tests/custom_pk/tests.py::CustomPKTests.test_unicode_pk
func TestCustomPKUnicodePk(t *testing.T) {
	djangotest.EachDB(t, cpkModels(), func(t *testing.T, db *orm.DB) {
		create(t, db, &cpkBusiness{Name: "jaźń"})
	})
}

// Ported from Django: tests/custom_pk/tests.py::CustomPKTests.test_unique_pk
func TestCustomPKUniquePk(t *testing.T) {
	djangotest.EachDB(t, cpkModels(), func(t *testing.T, db *orm.DB) {
		ctx := context.Background()
		create(t, db, &cpkEmployee{EmployeeCode: 123, FirstName: "Frank", LastName: "Jones"})
		err := db.Atomic(ctx, func(txCtx context.Context) error {
			return orm.Query[cpkEmployee](db).Create(txCtx, &cpkEmployee{
				EmployeeCode: 123, FirstName: "Fred", LastName: "Jones",
			})
		})
		djangotest.AssertErrorIs(t, err, orm.ErrIntegrity)
	})
}

// Ported from Django: tests/custom_pk/tests.py::CustomPKTests.test_zero_non_autoincrement_pk
func TestCustomPKZeroNonAutoincrementPk(t *testing.T) {
	djangotest.EachDB(t, cpkModels(), func(t *testing.T, db *orm.DB) {
		ctx := context.Background()
		create(t, db, &cpkEmployee{EmployeeCode: 0, FirstName: "Frank", LastName: "Jones"})
		employee, err := orm.Query[cpkEmployee](db).Get(ctx, "pk", 0)
		if err != nil {
			t.Fatalf("Get(pk=0): %v", err)
		}
		djangotest.AssertEqual(t, employee.EmployeeCode, int64(0))
	})
}

// No Django test exists: Save of a new object whose primary key is no auto
// field and holds 0 inserts the row, a second Save updates that row, and
// PKOf reports the key as set, as Django treats only None as an unset key.
func TestCustomPKZeroNonAutoincrementPkSave(t *testing.T) {
	djangotest.EachDB(t, cpkModels(), func(t *testing.T, db *orm.DB) {
		ctx := context.Background()
		qs := orm.Query[cpkEmployee](db)
		employee := &cpkEmployee{EmployeeCode: 0, FirstName: "Frank", LastName: "Jones"}
		if err := qs.Save(ctx, employee); err != nil {
			t.Fatalf("Save: %v", err)
		}
		employee.LastName = "Smith"
		if err := qs.Save(ctx, employee); err != nil {
			t.Fatalf("second Save: %v", err)
		}
		n, err := qs.Count(ctx)
		if err != nil {
			t.Fatalf("Count: %v", err)
		}
		djangotest.AssertEqual(t, n, int64(1))
		got := mustGet(t, qs, "pk", 0)
		djangotest.AssertEqual(t, got.EmployeeCode, int64(0))
		djangotest.AssertEqual(t, got.LastName, "Smith")
		m, _ := db.Registry().ModelOf(employee)
		pk, ok := m.PKOf(employee)
		djangotest.AssertEqual(t, ok, true)
		djangotest.AssertEqual(t, pk, any(int64(0)))
	})
}

// Go: the related bar loads with SelectRelated, where Django loads f.bar on
// access.
//
// Ported from Django: tests/custom_pk/tests.py::CustomPKTests.test_custom_field_pk
func TestCustomPKCustomFieldPk(t *testing.T) {
	djangotest.EachDB(t, cpkModels(), func(t *testing.T, db *orm.DB) {
		newBar := create(t, db, &cpkBar{})
		djangotest.AssertEqual(t, len(newBar.ID.String()), 10)
		newFoo := create(t, db, &cpkFoo{Bar: fkOf(newBar)})

		for _, value := range []any{newBar.ID, newBar} {
			f := mustGet(t, orm.Query[cpkFoo](db).SelectRelated("bar"), "bar", value)
			djangotest.AssertEqual(t, f.ID, newFoo.ID)
			djangotest.AssertEqual(t, f.Bar.Key(), any(newBar.ID))
			bar, ok := f.Bar.Object()
			djangotest.AssertEqual(t, ok, true)
			djangotest.AssertEqual(t, *bar, *newBar)
		}
	})
}

// No Go counterpart: tests/custom_pk/tests.py::CustomPKTests.test_required_pk
// creates an Employee without employee_code, which leaves the Python
// attribute None (SQL NULL). A Go int64 field holds 0, which is a valid
// primary key that is not generated.

// Go: the field type makes the key a cpkMyAutoID; the test checks that the
// generated key reaches it.
//
// Ported from Django: tests/custom_pk/tests.py::CustomPKTests.test_auto_field_subclass_create
func TestCustomPKAutoFieldSubclassCreate(t *testing.T) {
	djangotest.EachDB(t, cpkModels(), func(t *testing.T, db *orm.DB) {
		obj := create(t, db, &cpkCustomAutoFieldModel{})
		djangotest.AssertEqual(t, obj.ID.value > 0, true)
		got := mustGet(t, orm.Query[cpkCustomAutoFieldModel](db), "pk", obj.ID)
		djangotest.AssertEqual(t, got.ID, obj.ID)
	})
}

// Ported from Django: tests/custom_pk/tests.py::CustomPKTests.test_auto_field_subclass_bulk_create
func TestCustomPKAutoFieldSubclassBulkCreate(t *testing.T) {
	djangotest.EachDB(t, cpkModels(), func(t *testing.T, db *orm.DB) {
		obj := &cpkCustomAutoFieldModel{}
		if err := orm.Query[cpkCustomAutoFieldModel](db).BulkCreate(context.Background(), []*cpkCustomAutoFieldModel{obj}); err != nil {
			t.Fatal(err)
		}
		djangotest.AssertEqual(t, obj.ID.value > 0, true)
	})
}

// cpkTypedID has an integer field named ID with a type= tag but no pk tag.
type cpkTypedID struct {
	ID int64 `orm:"type=int"`
}

// No Django test exists: a field tagged pk with a type= tag is a key that
// the application sets, while a field named ID without the pk tag stays an
// autoincrement key whatever its type= tag says.
func TestCustomPKExplicitTypeKeyKinds(t *testing.T) {
	reg := djangotest.NewRegistry(t, djangotest.App("custom_pk", &cpkEmployee{}, &cpkBusiness{}, &cpkTypedID{}))
	for _, tc := range []struct {
		model any
		want  orm.Kind
	}{
		{cpkEmployee{}, orm.KindInt},
		{cpkTypedID{}, orm.KindAuto},
	} {
		m, ok := reg.ModelOf(tc.model)
		if !ok {
			t.Fatalf("%T is not registered", tc.model)
		}
		djangotest.AssertEqual(t, m.PrimaryKey().Kind, tc.want)
	}
}
