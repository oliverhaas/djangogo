package orm_test

import (
	"context"
	"errors"
	"slices"
	"testing"

	"github.com/oliverhaas/djangogo/djangotest"
	"github.com/oliverhaas/djangogo/orm"
)

// uofAccount is tests/update_only_fields/models.py::Account.
type uofAccount struct {
	ID  int64
	Num int64
}

// uofPerson is tests/update_only_fields/models.py::Person.
type uofPerson struct {
	ID     int64
	Name   string `orm:"max_length=20"`
	Gender string `orm:"max_length=1"`
	Pid    *int64
	orm.RelCache
}

// Meta holds the choices of gender, Django's Person.GENDER_CHOICES.
func (uofPerson) Meta() orm.Meta {
	return orm.Meta{Choices: map[string][]orm.Choice{"Gender": {{Value: "M", Label: "Male"}, {Value: "F", Label: "Female"}}}}
}

// uofEmployee is tests/update_only_fields/models.py::Employee: a
// multi-table child of uofPerson.
type uofEmployee struct {
	uofPerson
	EmployeeNum int64               `orm:"default=0"`
	Profile     orm.FK[uofProfile]  `orm:"null;on_delete=set_null;related_name=profiles"`
	Accounts    orm.M2M[uofAccount] `orm:"blank;related_name=employees"`
}

// uofProfile is tests/update_only_fields/models.py::Profile without the
// field non_concrete, whose type NonConcreteField has no column.
type uofProfile struct {
	ID     int64
	Name   string  `orm:"max_length=200"`
	Salary float64 `orm:"default=1000.0"`
	orm.RelCache
}

// uofProxyEmployee is tests/update_only_fields/models.py::ProxyEmployee.
type uofProxyEmployee struct{ uofEmployee }

// Meta makes uofProxyEmployee a proxy model.
func (uofProxyEmployee) Meta() orm.Meta { return orm.Meta{Proxy: true} }

// uofModels returns the model list for the update_only_fields test app.
func uofModels() []any {
	return []any{djangotest.App("update_only_fields",
		&uofAccount{}, &uofPerson{}, &uofEmployee{}, &uofProfile{}, &uofProxyEmployee{})}
}

// uofMsg is UpdateOnlyFieldsTests.msg.
const uofMsg = "the following fields do not exist in this model, are m2m fields, primary keys, or are non-concrete fields: "

// uofSave saves obj with opts and fails the test on an error.
func uofSave[T any](t *testing.T, db *orm.DB, obj *T, opts ...orm.SaveOption) {
	t.Helper()
	if err := orm.Query[T](db).Save(context.Background(), obj, opts...); err != nil {
		t.Fatalf("save %T: %v", obj, err)
	}
}

// uofPid returns a pointer to pid.
func uofPid(pid int64) *int64 { return &pid }

// Ported from Django: tests/update_only_fields/tests.py::UpdateOnlyFieldsTests.test_update_fields_basic
func TestUpdateOnlyFieldsBasic(t *testing.T) {
	djangotest.EachDB(t, uofModels(), func(t *testing.T, db *orm.DB) {
		s := create(t, db, &uofPerson{Name: "Sara", Gender: "F"})
		djangotest.AssertEqual(t, s.Gender, "F")

		s.Gender = "M"
		s.Name = "Ian"
		uofSave(t, db, s, orm.UpdateFields("name"))

		got := mustGet(t, orm.Query[uofPerson](db), "pk", s.ID)
		djangotest.AssertEqual(t, got.Gender, "F")
		djangotest.AssertEqual(t, got.Name, "Ian")
	})
}

// Ported from Django: tests/update_only_fields/tests.py::UpdateOnlyFieldsTests.test_update_fields_deferred
func TestUpdateOnlyFieldsDeferred(t *testing.T) {
	djangotest.EachDB(t, uofModels(), func(t *testing.T, db *orm.DB) {
		s := create(t, db, &uofPerson{Name: "Sara", Gender: "F", Pid: uofPid(22)})
		djangotest.AssertEqual(t, s.Gender, "F")

		s1 := mustGet(t, orm.Query[uofPerson](db).Defer("gender", "pid"), "pk", s.ID)
		s1.Name = "Emily"
		s1.Gender = "M"

		djangotest.AssertNumQueries(t, db, 1, func() { uofSave(t, db, &s1) })

		s2 := mustGet(t, orm.Query[uofPerson](db), "pk", s1.ID)
		djangotest.AssertEqual(t, s2.Name, "Emily")
		djangotest.AssertEqual(t, s2.Gender, "M")
	})
}

// Ported from Django: tests/update_only_fields/tests.py::UpdateOnlyFieldsTests.test_update_fields_only_1
func TestUpdateOnlyFieldsOnly1(t *testing.T) {
	djangotest.EachDB(t, uofModels(), func(t *testing.T, db *orm.DB) {
		s := create(t, db, &uofPerson{Name: "Sara", Gender: "F"})
		djangotest.AssertEqual(t, s.Gender, "F")

		s1 := mustGet(t, orm.Query[uofPerson](db).Only("name"), "pk", s.ID)
		s1.Name = "Emily"
		s1.Gender = "M"

		djangotest.AssertNumQueries(t, db, 1, func() { uofSave(t, db, &s1) })

		s2 := mustGet(t, orm.Query[uofPerson](db), "pk", s1.ID)
		djangotest.AssertEqual(t, s2.Name, "Emily")
		djangotest.AssertEqual(t, s2.Gender, "M")
	})
}

// Ported from Django: tests/update_only_fields/tests.py::UpdateOnlyFieldsTests.test_update_fields_only_2
//
// Go: a deferred field is not loaded when the save reads it, so the save is
// one query, not two, and it writes the zero value that pid holds.
func TestUpdateOnlyFieldsOnly2(t *testing.T) {
	djangotest.EachDB(t, uofModels(), func(t *testing.T, db *orm.DB) {
		s := create(t, db, &uofPerson{Name: "Sara", Gender: "F", Pid: uofPid(22)})
		djangotest.AssertEqual(t, s.Gender, "F")

		s1 := mustGet(t, orm.Query[uofPerson](db).Only("name"), "pk", s.ID)
		s1.Name = "Emily"
		s1.Gender = "M"

		djangotest.AssertNumQueries(t, db, 1, func() { uofSave(t, db, &s1, orm.UpdateFields("pid")) })

		s2 := mustGet(t, orm.Query[uofPerson](db), "pk", s1.ID)
		djangotest.AssertEqual(t, s2.Name, "Sara")
		djangotest.AssertEqual(t, s2.Gender, "F")
	})
}

// Ported from Django: tests/update_only_fields/tests.py::UpdateOnlyFieldsTests.test_update_fields_only_repeated
func TestUpdateOnlyFieldsOnlyRepeated(t *testing.T) {
	djangotest.EachDB(t, uofModels(), func(t *testing.T, db *orm.DB) {
		s := create(t, db, &uofPerson{Name: "Sara", Gender: "F"})
		djangotest.AssertEqual(t, s.Gender, "F")

		s1 := mustGet(t, orm.Query[uofPerson](db).Only("name"), "pk", s.ID)
		s1.Gender = "M"
		djangotest.AssertNumQueries(t, db, 1, func() { uofSave(t, db, &s1) })
		// Save does not fetch deferred fields.
		s1 = mustGet(t, orm.Query[uofPerson](db).Only("name"), "pk", s.ID)
		djangotest.AssertNumQueries(t, db, 1, func() { uofSave(t, db, &s1) })
	})
}

// Ported from Django: tests/update_only_fields/tests.py::UpdateOnlyFieldsTests.test_update_fields_inheritance_defer
func TestUpdateOnlyFieldsInheritanceDefer(t *testing.T) {
	djangotest.EachDB(t, uofModels(), func(t *testing.T, db *orm.DB) {
		profileBoss := create(t, db, &uofProfile{Name: "Boss", Salary: 3000})
		e1 := create(t, db, &uofEmployee{
			uofPerson: uofPerson{Name: "Sara", Gender: "F"}, EmployeeNum: 1,
			Profile: fkOf(profileBoss),
		})
		got := mustGet(t, orm.Query[uofEmployee](db).Only("name"), "pk", e1.ID)
		got.Name = "Linda"
		djangotest.AssertNumQueries(t, db, 1, func() { uofSave(t, db, &got) })
		djangotest.AssertEqual(t, mustGet(t, orm.Query[uofEmployee](db), "pk", e1.ID).Name, "Linda")
	})
}

// Ported from Django: tests/update_only_fields/tests.py::UpdateOnlyFieldsTests.test_update_fields_fk_defer
func TestUpdateOnlyFieldsFKDefer(t *testing.T) {
	djangotest.EachDB(t, uofModels(), func(t *testing.T, db *orm.DB) {
		profileBoss := create(t, db, &uofProfile{Name: "Boss", Salary: 3000})
		profileReceptionist := create(t, db, &uofProfile{Name: "Receptionist", Salary: 1000})
		e1 := create(t, db, &uofEmployee{
			uofPerson: uofPerson{Name: "Sara", Gender: "F"}, EmployeeNum: 1,
			Profile: fkOf(profileBoss),
		})
		got := mustGet(t, orm.Query[uofEmployee](db).Only("profile"), "pk", e1.ID)
		got.Profile = fkOf(profileReceptionist)
		djangotest.AssertNumQueries(t, db, 1, func() { uofSave(t, db, &got) })
		djangotest.AssertEqual(t, mustGet(t, orm.Query[uofEmployee](db), "pk", e1.ID).Profile.PK(), profileReceptionist.ID)
		got.Profile.SetPK(profileBoss.ID)
		djangotest.AssertNumQueries(t, db, 1, func() { uofSave(t, db, &got) })
		djangotest.AssertEqual(t, mustGet(t, orm.Query[uofEmployee](db), "pk", e1.ID).Profile.PK(), profileBoss.ID)
	})
}

// Ported from Django: tests/update_only_fields/tests.py::UpdateOnlyFieldsTests.test_select_related_only_interaction
func TestUpdateOnlyFieldsSelectRelatedOnlyInteraction(t *testing.T) {
	djangotest.EachDB(t, uofModels(), func(t *testing.T, db *orm.DB) {
		ctx := context.Background()
		profileBoss := create(t, db, &uofProfile{Name: "Boss", Salary: 3000})
		e1 := create(t, db, &uofEmployee{
			uofPerson: uofPerson{Name: "Sara", Gender: "F"}, EmployeeNum: 1,
			Profile: fkOf(profileBoss),
		})
		got := mustGet(t, orm.Query[uofEmployee](db).Only("profile__salary").SelectRelated("profile"), "pk", e1.ID)
		profileBoss.Name = "Clerk"
		profileBoss.Salary = 1000
		if err := orm.Query[uofProfile](db).Save(ctx, profileBoss); err != nil {
			t.Fatal(err)
		}
		profile, ok := got.Profile.Object()
		if !ok {
			t.Fatal("select_related did not load the profile")
		}
		// The loaded salary of 3000 gets saved, the name of 'Clerk' isn't
		// overwritten.
		djangotest.AssertNumQueries(t, db, 1, func() { uofSave(t, db, profile) })
		reloaded := mustGet(t, orm.Query[uofProfile](db), "pk", profileBoss.ID)
		djangotest.AssertEqual(t, reloaded.Name, profileBoss.Name)
		djangotest.AssertEqual(t, reloaded.Salary, 3000.0)
	})
}

// Ported from Django: tests/update_only_fields/tests.py::UpdateOnlyFieldsTests.test_update_fields_m2m
func TestUpdateOnlyFieldsM2M(t *testing.T) {
	djangotest.EachDB(t, uofModels(), func(t *testing.T, db *orm.DB) {
		ctx := context.Background()
		profileBoss := create(t, db, &uofProfile{Name: "Boss", Salary: 3000})
		e1 := create(t, db, &uofEmployee{
			uofPerson: uofPerson{Name: "Sara", Gender: "F"}, EmployeeNum: 1,
			Profile: fkOf(profileBoss),
		})
		a1 := create(t, db, &uofAccount{Num: 1})
		a2 := create(t, db, &uofAccount{Num: 2})
		if err := orm.Many[uofAccount](db, e1, "accounts").Set(ctx, []*uofAccount{a1, a2}); err != nil {
			t.Fatal(err)
		}
		err := orm.Query[uofEmployee](db).Save(ctx, e1, orm.UpdateFields("accounts"))
		assertErrorContains(t, err, uofMsg+"accounts")
	})
}

// Ported from Django: tests/update_only_fields/tests.py::UpdateOnlyFieldsTests.test_update_fields_inheritance
func TestUpdateOnlyFieldsInheritance(t *testing.T) {
	djangotest.EachDB(t, uofModels(), func(t *testing.T, db *orm.DB) {
		profileBoss := create(t, db, &uofProfile{Name: "Boss", Salary: 3000})
		profileReceptionist := create(t, db, &uofProfile{Name: "Receptionist", Salary: 1000})
		e1 := create(t, db, &uofEmployee{
			uofPerson: uofPerson{Name: "Sara", Gender: "F"}, EmployeeNum: 1,
			Profile: fkOf(profileBoss),
		})

		e1.Name = "Ian"
		e1.Gender = "M"
		uofSave(t, db, e1, orm.UpdateFields("name"))

		e2 := mustGet(t, orm.Query[uofEmployee](db), "pk", e1.ID)
		djangotest.AssertEqual(t, e2.Name, "Ian")
		djangotest.AssertEqual(t, e2.Gender, "F")
		djangotest.AssertEqual(t, e2.Profile.PK(), profileBoss.ID)

		e2.Profile = fkOf(profileReceptionist)
		e2.Name = "Sara"
		uofSave(t, db, &e2, orm.UpdateFields("profile"))

		e3 := mustGet(t, orm.Query[uofEmployee](db), "pk", e1.ID)
		djangotest.AssertEqual(t, e3.Name, "Ian")
		djangotest.AssertEqual(t, e3.Profile.PK(), profileReceptionist.ID)

		djangotest.AssertNumQueries(t, db, 1, func() {
			e3.Profile = fkOf(profileBoss)
			uofSave(t, db, &e3, orm.UpdateFields("profile_id"))
		})

		e4 := mustGet(t, orm.Query[uofEmployee](db), "pk", e3.ID)
		djangotest.AssertEqual(t, e4.Profile.PK(), profileBoss.ID)
	})
}

// Ported from Django: tests/update_only_fields/tests.py::UpdateOnlyFieldsTests.test_update_fields_inheritance_with_proxy_model
func TestUpdateOnlyFieldsInheritanceWithProxyModel(t *testing.T) {
	djangotest.EachDB(t, uofModels(), func(t *testing.T, db *orm.DB) {
		profileBoss := create(t, db, &uofProfile{Name: "Boss", Salary: 3000})
		profileReceptionist := create(t, db, &uofProfile{Name: "Receptionist", Salary: 1000})
		e1 := create(t, db, &uofProxyEmployee{uofEmployee{
			uofPerson:   uofPerson{Name: "Sara", Gender: "F"},
			EmployeeNum: 1, Profile: fkOf(profileBoss),
		}})

		e1.Name = "Ian"
		e1.Gender = "M"
		uofSave(t, db, e1, orm.UpdateFields("name"))

		e2 := mustGet(t, orm.Query[uofProxyEmployee](db), "pk", e1.ID)
		djangotest.AssertEqual(t, e2.Name, "Ian")
		djangotest.AssertEqual(t, e2.Gender, "F")
		djangotest.AssertEqual(t, e2.Profile.PK(), profileBoss.ID)

		e2.Profile = fkOf(profileReceptionist)
		e2.Name = "Sara"
		uofSave(t, db, &e2, orm.UpdateFields("profile"))

		e3 := mustGet(t, orm.Query[uofProxyEmployee](db), "pk", e1.ID)
		djangotest.AssertEqual(t, e3.Name, "Ian")
		djangotest.AssertEqual(t, e3.Profile.PK(), profileReceptionist.ID)
	})
}

// Ported from Django: tests/update_only_fields/tests.py::UpdateOnlyFieldsTests.test_update_fields_signals
func TestUpdateOnlyFieldsSignals(t *testing.T) {
	djangotest.EachDB(t, uofModels(), func(t *testing.T, db *orm.DB) {
		p := create(t, db, &uofPerson{Name: "Sara", Gender: "F"})
		var preSaveData, postSaveData [][]string
		cancelPre := orm.OnPreSave(func(ctx context.Context, _ *uofPerson) error {
			preSaveData = append(preSaveData, orm.SavedFields(ctx))
			return nil
		})
		defer cancelPre()
		cancelPost := orm.OnPostSave(func(ctx context.Context, _ *uofPerson) error {
			postSaveData = append(postSaveData, orm.SavedFields(ctx))
			return nil
		})
		defer cancelPost()
		uofSave(t, db, p, orm.UpdateFields("name"))
		djangotest.AssertEqual(t, len(preSaveData), 1)
		djangotest.AssertEqual(t, len(preSaveData[0]), 1)
		djangotest.AssertEqual(t, slices.Contains(preSaveData[0], "name"), true)
		djangotest.AssertEqual(t, len(postSaveData), 1)
		djangotest.AssertEqual(t, len(postSaveData[0]), 1)
		djangotest.AssertEqual(t, slices.Contains(postSaveData[0], "name"), true)
	})
}

// Ported from Django: tests/update_only_fields/tests.py::UpdateOnlyFieldsTests.test_update_fields_incorrect_params
//
// Go: UpdateFields takes the names as arguments, so the second part, which
// passes a string as the iterable of names, has no counterpart.
func TestUpdateOnlyFieldsIncorrectParams(t *testing.T) {
	djangotest.EachDB(t, uofModels(), func(t *testing.T, db *orm.DB) {
		s := create(t, db, &uofPerson{Name: "Sara", Gender: "F"})
		err := orm.Query[uofPerson](db).Save(context.Background(), s, orm.UpdateFields("first_name"))
		assertErrorContains(t, err, uofMsg+"first_name")
	})
}

// Ported from Django: tests/update_only_fields/tests.py::UpdateOnlyFieldsTests.test_empty_update_fields
func TestUpdateOnlyFieldsEmptyUpdateFields(t *testing.T) {
	djangotest.EachDB(t, uofModels(), func(t *testing.T, db *orm.DB) {
		s := create(t, db, &uofPerson{Name: "Sara", Gender: "F"})
		var preSaveData, postSaveData int
		cancelPre := orm.OnPreSave(func(context.Context, *uofPerson) error { preSaveData++; return nil })
		defer cancelPre()
		cancelPost := orm.OnPostSave(func(context.Context, *uofPerson) error { postSaveData++; return nil })
		defer cancelPost()
		// Save is skipped.
		djangotest.AssertNumQueries(t, db, 0, func() { uofSave(t, db, s, orm.UpdateFields()) })
		// Signals were skipped, too.
		djangotest.AssertEqual(t, preSaveData, 0)
		djangotest.AssertEqual(t, postSaveData, 0)
	})
}

// Ported from Django: tests/update_only_fields/tests.py::UpdateOnlyFieldsTests.test_num_queries_inheritance
func TestUpdateOnlyFieldsNumQueriesInheritance(t *testing.T) {
	djangotest.EachDB(t, uofModels(), func(t *testing.T, db *orm.DB) {
		s := create(t, db, &uofEmployee{uofPerson: uofPerson{Name: "Sara", Gender: "F"}})
		s.EmployeeNum = 1
		s.Name = "Emily"
		djangotest.AssertNumQueries(t, db, 1, func() { uofSave(t, db, s, orm.UpdateFields("employee_num")) })
		got := mustGet(t, orm.Query[uofEmployee](db), "pk", s.ID)
		djangotest.AssertEqual(t, got.EmployeeNum, int64(1))
		djangotest.AssertEqual(t, got.Name, "Sara")
		got.EmployeeNum = 2
		got.Name = "Emily"
		djangotest.AssertNumQueries(t, db, 1, func() { uofSave(t, db, &got, orm.UpdateFields("name")) })
		got = mustGet(t, orm.Query[uofEmployee](db), "pk", s.ID)
		djangotest.AssertEqual(t, got.Name, "Emily")
		djangotest.AssertEqual(t, got.EmployeeNum, int64(1))
		// A little sanity check that we actually did updates.
		djangotest.AssertEqual(t, mustCount(t, orm.Query[uofEmployee](db)), int64(1))
		djangotest.AssertEqual(t, mustCount(t, orm.Query[uofPerson](db)), int64(1))
		djangotest.AssertNumQueries(t, db, 2, func() {
			uofSave(t, db, &got, orm.UpdateFields("name", "employee_num"))
		})
	})
}

// No Go counterpart: tests/update_only_fields/tests.py::UpdateOnlyFieldsTests.test_update_non_concrete_field:
// it saves a field of type NonConcreteField, a field without a column. A Go
// model has no such field.

// Ported from Django: tests/update_only_fields/tests.py::UpdateOnlyFieldsTests.test_update_pk_field
func TestUpdateOnlyFieldsUpdatePKField(t *testing.T) {
	djangotest.EachDB(t, uofModels(), func(t *testing.T, db *orm.DB) {
		personBoss := create(t, db, &uofPerson{Name: "Boss", Gender: "F"})
		err := orm.Query[uofPerson](db).Save(context.Background(), personBoss, orm.UpdateFields("id"))
		assertErrorContains(t, err, uofMsg+"id")
	})
}

// Ported from Django: tests/update_only_fields/tests.py::UpdateOnlyFieldsTests.test_update_inherited_pk_field
func TestUpdateOnlyFieldsUpdateInheritedPKField(t *testing.T) {
	djangotest.EachDB(t, uofModels(), func(t *testing.T, db *orm.DB) {
		employeeBoss := create(t, db, &uofEmployee{uofPerson: uofPerson{Name: "Boss", Gender: "F"}})
		err := orm.Query[uofEmployee](db).Save(context.Background(), employeeBoss, orm.UpdateFields("id"))
		assertErrorContains(t, err, uofMsg+"id")
	})
}

// Ported from Django: tests/update_only_fields/tests.py::UpdateOnlyFieldsTests.test_update_fields_not_updated
//
// Go: the error wraps orm.ErrNotUpdated, Django's ObjectNotUpdated and
// Person.NotUpdated.
func TestUpdateOnlyFieldsNotUpdated(t *testing.T) {
	djangotest.EachDB(t, uofModels(), func(t *testing.T, db *orm.DB) {
		ctx := context.Background()
		obj := create(t, db, &uofPerson{Name: "Sara", Gender: "F"})
		if _, err := orm.Query[uofPerson](db).Filter("pk", obj.ID).Delete(ctx); err != nil {
			t.Fatal(err)
		}
		err := orm.Query[uofPerson](db).Save(ctx, obj, orm.UpdateFields("name"))
		assertErrorContains(t, err, "save with update_fields did not affect any rows")
		djangotest.AssertEqual(t, errors.Is(err, orm.ErrNotUpdated), true)
	})
}

// Ported from Django: tests/update_only_fields/tests.py::UpdateOnlyFieldsTests.test_update_fields_expression
//
// Go: Assign gives the expression to one save, so the save that names only
// gender takes no Assign and leaves pid alone. The UPDATE returns the stored
// value into the struct, so reading it runs no query.
func TestUpdateOnlyFieldsExpression(t *testing.T) {
	djangotest.EachDB(t, uofModels(), func(t *testing.T, db *orm.DB) {
		obj := create(t, db, &uofPerson{Name: "Valerie", Gender: "F", Pid: uofPid(42)})
		uofSave(t, db, obj, orm.UpdateFields("gender"))
		djangotest.AssertEqual(t, *obj.Pid, int64(42))
		uofSave(t, db, obj, orm.UpdateFields("pid"), orm.Assign("pid", orm.F("pid").Add(1)))
		djangotest.AssertEqual(t, *obj.Pid, int64(43))
		djangotest.AssertEqual(t, *mustGet(t, orm.Query[uofPerson](db), "pk", obj.ID).Pid, int64(43))
	})
}
