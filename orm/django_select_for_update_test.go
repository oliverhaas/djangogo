package orm_test

import (
	"context"
	"errors"
	"strings"
	"testing"
	"time"

	"github.com/oliverhaas/djangogo/djangotest"
	"github.com/oliverhaas/djangogo/orm"
)

// sfuEntity is Entity of Django's tests/select_for_update/models.py.
type sfuEntity struct {
	ID int64
}

// sfuCountry is Country of Django's tests/select_for_update/models.py, a
// child of sfuEntity under multi-table inheritance. Its parent link is
// sfuentity_ptr.
type sfuCountry struct {
	sfuEntity
	Name string `orm:"max_length=30"`
}

// sfuEUCountry is EUCountry of Django's tests/select_for_update/models.py, a
// child of sfuCountry. Its parent link is sfucountry_ptr.
type sfuEUCountry struct {
	sfuCountry
	JoinDate time.Time `orm:"type=date"`
}

// sfuCity is City of Django's tests/select_for_update/models.py.
type sfuCity struct {
	ID      int64
	Name    string             `orm:"max_length=30"`
	Country orm.FK[sfuCountry] `orm:"on_delete=cascade"`
}

// sfuEUCity is EUCity of Django's tests/select_for_update/models.py.
type sfuEUCity struct {
	ID      int64
	Name    string               `orm:"max_length=30"`
	Country orm.FK[sfuEUCountry] `orm:"on_delete=cascade"`
}

// sfuCountryProxy is CountryProxy of Django's
// tests/select_for_update/models.py.
type sfuCountryProxy struct{ sfuCountry }

// Meta makes sfuCountryProxy a proxy of sfuCountry.
func (sfuCountryProxy) Meta() orm.Meta { return orm.Meta{Proxy: true} }

// sfuCountryProxyProxy is CountryProxyProxy of Django's
// tests/select_for_update/models.py.
type sfuCountryProxyProxy struct{ sfuCountryProxy }

// Meta makes sfuCountryProxyProxy a proxy of sfuCountryProxy.
func (sfuCountryProxyProxy) Meta() orm.Meta { return orm.Meta{Proxy: true} }

// sfuCityCountryProxy is CityCountryProxy of Django's
// tests/select_for_update/models.py.
type sfuCityCountryProxy struct {
	ID      int64
	Country orm.FK[sfuCountryProxyProxy] `orm:"on_delete=cascade"`
}

// sfuPerson is Person of Django's tests/select_for_update/models.py. The
// relation cache holds the profile that SelectRelated loads.
type sfuPerson struct {
	orm.RelCache
	ID   int64
	Name string          `orm:"max_length=30"`
	Born orm.FK[sfuCity] `orm:"on_delete=cascade;related_name=+"`
	Died orm.FK[sfuCity] `orm:"on_delete=cascade;related_name=+"`
}

// sfuPersonProfile is PersonProfile of Django's
// tests/select_for_update/models.py.
type sfuPersonProfile struct {
	ID     int64
	Person orm.O2O[sfuPerson] `orm:"on_delete=cascade;related_name=profile"`
}

// sfuModels returns the models of the select_for_update app.
func sfuModels() []any {
	return []any{djangotest.App("select_for_update",
		&sfuEntity{}, &sfuCountry{}, &sfuEUCountry{}, &sfuCity{}, &sfuEUCity{},
		&sfuCountryProxy{}, &sfuCountryProxyProxy{}, &sfuCityCountryProxy{},
		&sfuPerson{}, &sfuPersonProfile{})}
}

// sfuFixture holds the rows of SelectForUpdateTests.setUp.
type sfuFixture struct {
	city1, city2 *sfuCity
	person       *sfuPerson
	profile      *sfuPersonProfile
}

// sfuSetUp creates the rows of SelectForUpdateTests.setUp. EachDB runs in
// autocommit, so another connection sees them.
func sfuSetUp(t *testing.T, db *orm.DB) sfuFixture {
	t.Helper()
	country1 := create(t, db, &sfuCountry{Name: "Belgium"})
	country2 := create(t, db, &sfuCountry{Name: "France"})
	city1 := create(t, db, &sfuCity{Name: "Liberchies", Country: fkOf(country1)})
	city2 := create(t, db, &sfuCity{Name: "Samois-sur-Seine", Country: fkOf(country2)})
	person := create(t, db, &sfuPerson{Name: "Reinhardt", Born: fkOf(city1), Died: fkOf(city2)})
	profile := create(t, db, &sfuPersonProfile{Person: o2oOf(person)})
	return sfuFixture{city1: city1, city2: city2, person: person, profile: profile}
}

// sfuLocking skips the test on a dialect without SELECT ... FOR UPDATE,
// Django's skipUnlessDBFeature("has_select_for_update"). PostgreSQL has
// every option: NOWAIT, SKIP LOCKED, OF, NO KEY and a LIMIT.
func sfuLocking(t *testing.T, db *orm.DB) {
	t.Helper()
	if fd, ok := db.Dialect().(orm.FeatureDialect); !ok || !fd.Features().SelectForUpdate {
		t.Skip("the dialect has no SELECT ... FOR UPDATE")
	}
}

// sfuOf returns the clause FOR UPDATE OF with the quoted tables, Django's
// connection.ops.for_update_sql(of=...).
func sfuOf(db *orm.DB, tables ...string) string {
	quoted := make([]string, len(tables))
	for i, table := range tables {
		quoted[i] = db.Dialect().Quote(table)
	}
	return "FOR UPDATE OF " + strings.Join(quoted, ", ")
}

// sfuHasSQL reports whether one of the captured statements contains the
// locking clause, Django's has_for_update_sql.
func sfuHasSQL(queries []djangotest.CapturedQuery, clause string) bool {
	for _, q := range queries {
		if strings.Contains(q.SQL, clause) {
			return true
		}
	}
	return false
}

// sfuCapture runs fn in a transaction and returns the statements it ran.
func sfuCapture(t *testing.T, db *orm.DB, fn func(ctx context.Context) error) []djangotest.CapturedQuery {
	t.Helper()
	capture := djangotest.CaptureQueries(db)
	err := db.Atomic(context.Background(), fn)
	capture.Stop()
	if err != nil {
		t.Fatal(err)
	}
	return capture.Queries()
}

// sfuList returns a function for sfuCapture that runs qs.
func sfuList[T any](qs *orm.QuerySet[T]) func(ctx context.Context) error {
	return func(ctx context.Context) error {
		_, err := qs.All(ctx)
		return err
	}
}

// sfuAssertSQL checks that one of the statements of qs, run in a
// transaction, contains the locking clause.
func sfuAssertSQL[T any](t *testing.T, db *orm.DB, qs *orm.QuerySet[T], clause string) {
	t.Helper()
	queries := sfuCapture(t, db, sfuList(qs))
	if !sfuHasSQL(queries, clause) {
		t.Errorf("no statement contains %q: %v", clause, queries)
	}
}

// sfuBlock starts a transaction on another connection that locks every
// person, Django's start_blocking_transaction. The returned function rolls
// it back, Django's end_blocking_transaction, and the cleanup calls it too.
func sfuBlock(t *testing.T, db *orm.DB) func() {
	t.Helper()
	ctx := context.Background()
	tx, err := db.SQL().BeginTx(ctx, nil)
	if err != nil {
		t.Fatal(err)
	}
	end := func() { _ = tx.Rollback() }
	t.Cleanup(end)
	if _, err := tx.ExecContext(ctx, "SELECT * FROM "+db.Dialect().Quote("select_for_update_sfuperson")+" FOR UPDATE"); err != nil {
		t.Fatal(err)
	}
	return end
}

// sfuRename runs Django's run_select_for_update: in a transaction it locks
// the only person with the options and renames it to Fred.
func sfuRename(ctx context.Context, db *orm.DB, opts ...orm.LockOption) error {
	return db.Atomic(ctx, func(ctx context.Context) error {
		person, err := orm.Query[sfuPerson](db).SelectForUpdate(opts...).Get(ctx)
		if err != nil {
			return err
		}
		person.Name = "Fred"
		return orm.Query[sfuPerson](db).Save(ctx, &person)
	})
}

// Ported from Django: tests/select_for_update/tests.py::SelectForUpdateTests.test_for_update_sql_generated
func TestSelectForUpdateSQLGenerated(t *testing.T) {
	djangotest.EachDB(t, sfuModels(), func(t *testing.T, db *orm.DB) {
		sfuLocking(t, db)
		sfuSetUp(t, db)
		// The backend's FOR UPDATE variant appears in generated SQL when
		// SelectForUpdate is invoked.
		sfuAssertSQL(t, db, orm.Query[sfuPerson](db).SelectForUpdate(), "FOR UPDATE")
	})
}

// Ported from Django: tests/select_for_update/tests.py::SelectForUpdateTests.test_for_update_sql_generated_nowait
func TestSelectForUpdateSQLGeneratedNoWait(t *testing.T) {
	djangotest.EachDB(t, sfuModels(), func(t *testing.T, db *orm.DB) {
		sfuLocking(t, db)
		sfuSetUp(t, db)
		sfuAssertSQL(t, db, orm.Query[sfuPerson](db).SelectForUpdate(orm.NoWait()), "FOR UPDATE NOWAIT")
	})
}

// Ported from Django: tests/select_for_update/tests.py::SelectForUpdateTests.test_for_update_sql_generated_skip_locked
func TestSelectForUpdateSQLGeneratedSkipLocked(t *testing.T) {
	djangotest.EachDB(t, sfuModels(), func(t *testing.T, db *orm.DB) {
		sfuLocking(t, db)
		sfuSetUp(t, db)
		sfuAssertSQL(t, db, orm.Query[sfuPerson](db).SelectForUpdate(orm.SkipLocked()), "FOR UPDATE SKIP LOCKED")
	})
}

// Ported from Django: tests/select_for_update/tests.py::SelectForUpdateTests.test_update_sql_generated_no_key
func TestSelectForUpdateSQLGeneratedNoKey(t *testing.T) {
	djangotest.EachDB(t, sfuModels(), func(t *testing.T, db *orm.DB) {
		sfuLocking(t, db)
		sfuSetUp(t, db)
		sfuAssertSQL(t, db, orm.Query[sfuPerson](db).SelectForUpdate(orm.NoKey()), "FOR NO KEY UPDATE")
	})
}

// Ported from Django: tests/select_for_update/tests.py::SelectForUpdateTests.test_for_update_sql_generated_of
//
// Go: PostgreSQL locks tables, not columns (select_for_update_of_column is
// false), so the clause names the tables.
func TestSelectForUpdateSQLGeneratedOf(t *testing.T) {
	djangotest.EachDB(t, sfuModels(), func(t *testing.T, db *orm.DB) {
		sfuLocking(t, db)
		sfuSetUp(t, db)
		qs := orm.Query[sfuPerson](db).SelectRelated("born__country").
			SelectForUpdate(orm.LockOf("self", "born__country"))
		sfuAssertSQL(t, db, qs, sfuOf(db, "select_for_update_sfuperson", "select_for_update_sfucountry"))
	})
}

// Ported from Django: tests/select_for_update/tests.py::SelectForUpdateTests.test_for_update_of_values_list
//
// Go: ValuesList takes keys, so the Concat is an annotation, and the filter
// on the primary key takes the place of get().
func TestSelectForUpdateOfValuesList(t *testing.T) {
	djangotest.EachDB(t, sfuModels(), func(t *testing.T, db *orm.DB) {
		sfuLocking(t, db)
		f := sfuSetUp(t, db)
		qs := orm.Query[sfuPerson](db).SelectForUpdate(orm.LockOf("self")).
			Annotate("dr_name", orm.Concat(orm.Value("Dr. "), orm.F("name"))).
			Filter("pk", f.person.ID).ValuesList("dr_name", "born")
		var rows [][]any
		err := db.Atomic(context.Background(), func(ctx context.Context) error {
			var err error
			rows, err = qs.All(ctx)
			return err
		})
		if err != nil {
			t.Fatal(err)
		}
		djangotest.AssertEqual(t, rows, [][]any{{"Dr. Reinhardt", f.city1.ID}})
	})
}

// Ported from Django: tests/select_for_update/tests.py::SelectForUpdateTests.test_for_update_sql_model_inheritance_generated_of
func TestSelectForUpdateSQLModelInheritanceGeneratedOf(t *testing.T) {
	djangotest.EachDB(t, sfuModels(), func(t *testing.T, db *orm.DB) {
		sfuLocking(t, db)
		sfuSetUp(t, db)
		qs := orm.Query[sfuEUCountry](db).SelectForUpdate(orm.LockOf("self"))
		sfuAssertSQL(t, db, qs, sfuOf(db, "select_for_update_sfueucountry"))
	})
}

// Ported from Django: tests/select_for_update/tests.py::SelectForUpdateTests.test_for_update_sql_model_inheritance_ptr_generated_of
func TestSelectForUpdateSQLModelInheritancePtrGeneratedOf(t *testing.T) {
	djangotest.EachDB(t, sfuModels(), func(t *testing.T, db *orm.DB) {
		sfuLocking(t, db)
		sfuSetUp(t, db)
		qs := orm.Query[sfuEUCountry](db).SelectForUpdate(orm.LockOf("self", "sfucountry_ptr"))
		sfuAssertSQL(t, db, qs, sfuOf(db, "select_for_update_sfueucountry", "select_for_update_sfucountry"))
	})
}

// Ported from Django: tests/select_for_update/tests.py::SelectForUpdateTests.test_for_update_sql_related_model_inheritance_generated_of
func TestSelectForUpdateSQLRelatedModelInheritanceGeneratedOf(t *testing.T) {
	djangotest.EachDB(t, sfuModels(), func(t *testing.T, db *orm.DB) {
		sfuLocking(t, db)
		sfuSetUp(t, db)
		qs := orm.Query[sfuEUCity](db).SelectRelated("country").SelectForUpdate(orm.LockOf("self", "country"))
		sfuAssertSQL(t, db, qs, sfuOf(db, "select_for_update_sfueucity", "select_for_update_sfueucountry"))
	})
}

// Ported from Django: tests/select_for_update/tests.py::SelectForUpdateTests.test_for_update_sql_model_inheritance_nested_ptr_generated_of
func TestSelectForUpdateSQLModelInheritanceNestedPtrGeneratedOf(t *testing.T) {
	djangotest.EachDB(t, sfuModels(), func(t *testing.T, db *orm.DB) {
		sfuLocking(t, db)
		sfuSetUp(t, db)
		qs := orm.Query[sfuEUCity](db).SelectRelated("country").
			SelectForUpdate(orm.LockOf("self", "country__sfucountry_ptr"))
		sfuAssertSQL(t, db, qs, sfuOf(db, "select_for_update_sfueucity", "select_for_update_sfucountry"))
	})
}

// Ported from Django: tests/select_for_update/tests.py::SelectForUpdateTests.test_for_update_sql_multilevel_model_inheritance_ptr_generated_of
//
// Go: the primary key of sfuEntity is read from the parent link of
// sfuCountry, so the query does not need the table of sfuEntity. Naming it
// in LockOf joins it.
func TestSelectForUpdateSQLMultilevelModelInheritancePtrGeneratedOf(t *testing.T) {
	djangotest.EachDB(t, sfuModels(), func(t *testing.T, db *orm.DB) {
		sfuLocking(t, db)
		sfuSetUp(t, db)
		qs := orm.Query[sfuEUCountry](db).
			SelectForUpdate(orm.LockOf("sfucountry_ptr", "sfucountry_ptr__sfuentity_ptr"))
		sfuAssertSQL(t, db, qs, sfuOf(db, "select_for_update_sfucountry", "select_for_update_sfuentity"))
	})
}

// Ported from Django: tests/select_for_update/tests.py::SelectForUpdateTests.test_for_update_sql_model_proxy_generated_of
func TestSelectForUpdateSQLModelProxyGeneratedOf(t *testing.T) {
	djangotest.EachDB(t, sfuModels(), func(t *testing.T, db *orm.DB) {
		sfuLocking(t, db)
		sfuSetUp(t, db)
		qs := orm.Query[sfuCityCountryProxy](db).SelectRelated("country").SelectForUpdate(orm.LockOf("country"))
		sfuAssertSQL(t, db, qs, sfuOf(db, "select_for_update_sfucountry"))
	})
}

// Ported from Django: tests/select_for_update/tests.py::SelectForUpdateTests.test_for_update_of_followed_by_values
func TestSelectForUpdateOfFollowedByValues(t *testing.T) {
	djangotest.EachDB(t, sfuModels(), func(t *testing.T, db *orm.DB) {
		sfuLocking(t, db)
		f := sfuSetUp(t, db)
		var rows []map[string]any
		err := db.Atomic(context.Background(), func(ctx context.Context) error {
			var err error
			rows, err = orm.Query[sfuPerson](db).SelectForUpdate(orm.LockOf("self")).Values("pk").All(ctx)
			return err
		})
		if err != nil {
			t.Fatal(err)
		}
		djangotest.AssertEqual(t, rows, []map[string]any{{"pk": f.person.ID}})
	})
}

// Ported from Django: tests/select_for_update/tests.py::SelectForUpdateTests.test_for_update_of_followed_by_values_list
func TestSelectForUpdateOfFollowedByValuesList(t *testing.T) {
	djangotest.EachDB(t, sfuModels(), func(t *testing.T, db *orm.DB) {
		sfuLocking(t, db)
		f := sfuSetUp(t, db)
		var rows [][]any
		err := db.Atomic(context.Background(), func(ctx context.Context) error {
			var err error
			rows, err = orm.Query[sfuPerson](db).SelectForUpdate(orm.LockOf("self")).ValuesList("pk").All(ctx)
			return err
		})
		if err != nil {
			t.Fatal(err)
		}
		djangotest.AssertEqual(t, rows, [][]any{{f.person.ID}})
	})
}

// Ported from Django: tests/select_for_update/tests.py::SelectForUpdateTests.test_for_update_of_self_when_self_is_not_selected
//
// SelectForUpdate(LockOf("self")) when the only columns selected are from
// related tables.
//
// Go: Django leaves OF out when no column of the model is selected, and so
// locks the rows of every table. Go locks the rows of the model, as LockOf
// asks.
func TestSelectForUpdateOfSelfWhenSelfIsNotSelected(t *testing.T) {
	djangotest.EachDB(t, sfuModels(), func(t *testing.T, db *orm.DB) {
		sfuLocking(t, db)
		f := sfuSetUp(t, db)
		var rows []map[string]any
		err := db.Atomic(context.Background(), func(ctx context.Context) error {
			var err error
			rows, err = orm.Query[sfuPerson](db).SelectRelated("born").
				SelectForUpdate(orm.LockOf("self")).Values("born__name").All(ctx)
			return err
		})
		if err != nil {
			t.Fatal(err)
		}
		djangotest.AssertEqual(t, rows, []map[string]any{{"born__name": f.city1.Name}})
	})
}

// Ported from Django: tests/select_for_update/tests.py::SelectForUpdateTests.test_for_update_of_with_exists
func TestSelectForUpdateOfWithExists(t *testing.T) {
	djangotest.EachDB(t, sfuModels(), func(t *testing.T, db *orm.DB) {
		sfuLocking(t, db)
		sfuSetUp(t, db)
		var exists bool
		err := db.Atomic(context.Background(), func(ctx context.Context) error {
			var err error
			exists, err = orm.Query[sfuPerson](db).SelectForUpdate(orm.LockOf("self", "born")).Exists(ctx)
			return err
		})
		if err != nil {
			t.Fatal(err)
		}
		djangotest.AssertEqual(t, exists, true)
	})
}

// Ported from Django: tests/select_for_update/tests.py::SelectForUpdateTests.test_nowait_raises_error_on_block
//
// If NoWait is specified, we expect an error to be raised rather than
// blocking.
//
// Go: the query does not block, so it runs on the goroutine of the test.
func TestSelectForUpdateNoWaitRaisesErrorOnBlock(t *testing.T) {
	djangotest.EachDB(t, sfuModels(), func(t *testing.T, db *orm.DB) {
		sfuLocking(t, db)
		sfuSetUp(t, db)
		end := sfuBlock(t, db)
		err := sfuRename(context.Background(), db, orm.NoWait())
		end()
		assertErrorContains(t, err, "could not obtain lock")
	})
}

// Ported from Django: tests/select_for_update/tests.py::SelectForUpdateTests.test_skip_locked_skips_locked_rows
//
// If SkipLocked is specified, the locked row is skipped resulting in
// ErrDoesNotExist.
func TestSelectForUpdateSkipLockedSkipsLockedRows(t *testing.T) {
	djangotest.EachDB(t, sfuModels(), func(t *testing.T, db *orm.DB) {
		sfuLocking(t, db)
		sfuSetUp(t, db)
		end := sfuBlock(t, db)
		err := sfuRename(context.Background(), db, orm.SkipLocked())
		end()
		if !errors.Is(err, orm.ErrDoesNotExist) {
			t.Errorf("error = %v, want ErrDoesNotExist", err)
		}
	})
}

// Ported from Django: tests/select_for_update/tests.py::SelectForUpdateTests.test_unsupported_nowait_raises_error
func TestSelectForUpdateUnsupportedNoWaitRaisesError(t *testing.T) {
	t.Skip("no supported dialect has FOR UPDATE without NOWAIT")
}

// Ported from Django: tests/select_for_update/tests.py::SelectForUpdateTests.test_unsupported_skip_locked_raises_error
func TestSelectForUpdateUnsupportedSkipLockedRaisesError(t *testing.T) {
	t.Skip("no supported dialect has FOR UPDATE without SKIP LOCKED")
}

// Ported from Django: tests/select_for_update/tests.py::SelectForUpdateTests.test_unsupported_of_raises_error
func TestSelectForUpdateUnsupportedOfRaisesError(t *testing.T) {
	t.Skip("no supported dialect has FOR UPDATE without OF")
}

// Ported from Django: tests/select_for_update/tests.py::SelectForUpdateTests.test_unsuported_no_key_raises_error
func TestSelectForUpdateUnsupportedNoKeyRaisesError(t *testing.T) {
	t.Skip("no supported dialect has FOR UPDATE without NO KEY")
}

// sfuOfError is the message of a LockOf name that the query does not
// follow, with the names and the choices to fill in.
const sfuOfError = "invalid field name(s) given in select_for_update(of=(...)): %s. " +
	"Only relational fields followed in the query are allowed. Choices are: %s."

// sfuGetIn runs Get of qs in a transaction and returns its error.
func sfuGetIn[T any](db *orm.DB, qs *orm.QuerySet[T]) error {
	return db.Atomic(context.Background(), func(ctx context.Context) error {
		_, err := qs.Get(ctx)
		return err
	})
}

// sfuOfMessage fills in sfuOfError.
func sfuOfMessage(names, choices string) string {
	return strings.Replace(strings.Replace(sfuOfError, "%s", names, 1), "%s", choices, 1)
}

// Ported from Django: tests/select_for_update/tests.py::SelectForUpdateTests.test_unrelated_of_argument_raises_error
//
// FieldError is raised if a non-relation field is specified in LockOf.
func TestSelectForUpdateUnrelatedOfArgumentRaisesError(t *testing.T) {
	djangotest.EachDB(t, sfuModels(), func(t *testing.T, db *orm.DB) {
		sfuLocking(t, db)
		sfuSetUp(t, db)
		choices := "self, born, born__country, born__country__sfuentity_ptr"
		for _, of := range [][]string{
			{"nonexistent"},
			{"name"},
			{"born__nonexistent"},
			{"born__name"},
			{"born__nonexistent", "born__name"},
		} {
			t.Run(strings.Join(of, ","), func(t *testing.T) {
				qs := orm.Query[sfuPerson](db).SelectRelated("born__country").SelectForUpdate(orm.LockOf(of...))
				assertFieldError(t, sfuGetIn(db, qs), sfuOfMessage(strings.Join(of, ", "), choices))
			})
		}
	})
}

// Ported from Django: tests/select_for_update/tests.py::SelectForUpdateTests.test_related_but_unselected_of_argument_raises_error
//
// FieldError is raised if a relation field that is not followed in the
// query is specified in LockOf.
func TestSelectForUpdateRelatedButUnselectedOfArgumentRaisesError(t *testing.T) {
	djangotest.EachDB(t, sfuModels(), func(t *testing.T, db *orm.DB) {
		sfuLocking(t, db)
		sfuSetUp(t, db)
		for _, name := range []string{"born__country", "died", "died__country"} {
			t.Run(name, func(t *testing.T) {
				qs := orm.Query[sfuPerson](db).SelectRelated("born", "profile").Exclude("profile", nil).
					SelectForUpdate(orm.LockOf(name))
				assertFieldError(t, sfuGetIn(db, qs), sfuOfMessage(name, "self, born, profile"))
			})
		}
	})
}

// Ported from Django: tests/select_for_update/tests.py::SelectForUpdateTests.test_model_inheritance_of_argument_raises_error_ptr_in_choices
func TestSelectForUpdateModelInheritanceOfArgumentRaisesErrorPtrInChoices(t *testing.T) {
	djangotest.EachDB(t, sfuModels(), func(t *testing.T, db *orm.DB) {
		sfuLocking(t, db)
		sfuSetUp(t, db)
		qs := orm.Query[sfuEUCity](db).SelectRelated("country").SelectForUpdate(orm.LockOf("name"))
		assertFieldError(t, sfuGetIn(db, qs), sfuOfMessage("name",
			"self, country, country__sfucountry_ptr, country__sfucountry_ptr__sfuentity_ptr"))
		countries := orm.Query[sfuEUCountry](db).SelectForUpdate(orm.LockOf("name"))
		assertFieldError(t, sfuGetIn(db, countries), sfuOfMessage("name",
			"self, sfucountry_ptr, sfucountry_ptr__sfuentity_ptr"))
	})
}

// Ported from Django: tests/select_for_update/tests.py::SelectForUpdateTests.test_model_proxy_of_argument_raises_error_proxy_field_in_choices
func TestSelectForUpdateModelProxyOfArgumentRaisesErrorProxyFieldInChoices(t *testing.T) {
	djangotest.EachDB(t, sfuModels(), func(t *testing.T, db *orm.DB) {
		sfuLocking(t, db)
		sfuSetUp(t, db)
		qs := orm.Query[sfuCityCountryProxy](db).SelectRelated("country").SelectForUpdate(orm.LockOf("name"))
		assertFieldError(t, sfuGetIn(db, qs), sfuOfMessage("name", "self, country, country__sfuentity_ptr"))
	})
}

// Ported from Django: tests/select_for_update/tests.py::SelectForUpdateTests.test_reverse_one_to_one_of_arguments
//
// Reverse one-to-one relations may be included in LockOf as long as NULLs
// are excluded because LEFT JOIN isn't allowed in SELECT FOR UPDATE.
func TestSelectForUpdateReverseOneToOneOfArguments(t *testing.T) {
	djangotest.EachDB(t, sfuModels(), func(t *testing.T, db *orm.DB) {
		sfuLocking(t, db)
		f := sfuSetUp(t, db)
		err := db.Atomic(context.Background(), func(ctx context.Context) error {
			person, err := orm.Query[sfuPerson](db).SelectRelated("profile").Exclude("profile", nil).
				SelectForUpdate(orm.LockOf("profile")).Get(ctx)
			if err != nil {
				return err
			}
			capture := djangotest.CaptureQueries(db)
			profile, err := orm.RelatedOne[sfuPersonProfile](ctx, db, &person, "profile")
			capture.Stop()
			if err != nil {
				return err
			}
			djangotest.AssertEqual(t, capture.Len(), 0)
			djangotest.AssertEqual(t, profile.ID, f.profile.ID)
			return nil
		})
		if err != nil {
			t.Fatal(err)
		}
	})
}

// Ported from Django: tests/select_for_update/tests.py::SelectForUpdateTests.test_for_update_after_from
func TestSelectForUpdateForUpdateAfterFrom(t *testing.T) {
	t.Skip("only Oracle writes FOR UPDATE before WHERE, and Oracle is not supported")
}

// Ported from Django: tests/select_for_update/tests.py::SelectForUpdateTests.test_for_update_requires_transaction
//
// An ErrTransactionManagement error is returned when a SelectForUpdate
// query is executed outside of a transaction.
func TestSelectForUpdateRequiresTransaction(t *testing.T) {
	djangotest.EachDB(t, sfuModels(), func(t *testing.T, db *orm.DB) {
		sfuLocking(t, db)
		sfuSetUp(t, db)
		_, err := orm.Query[sfuPerson](db).SelectForUpdate().All(context.Background())
		if !errors.Is(err, orm.ErrTransactionManagement) {
			t.Errorf("error = %v, want ErrTransactionManagement", err)
		}
		assertErrorContains(t, err, "select_for_update cannot be used outside of a transaction.")
		// Go: so does a query of values.
		_, err = orm.Query[sfuPerson](db).SelectForUpdate().Values("pk").All(context.Background())
		assertErrorContains(t, err, "select_for_update cannot be used outside of a transaction.")
	})
}

// Ported from Django: tests/select_for_update/tests.py::SelectForUpdateTests.test_for_update_requires_transaction_only_in_execution
//
// No error is returned when SelectForUpdate is invoked outside of a
// transaction, only when the query is executed.
func TestSelectForUpdateRequiresTransactionOnlyInExecution(t *testing.T) {
	djangotest.EachDB(t, sfuModels(), func(t *testing.T, db *orm.DB) {
		sfuLocking(t, db)
		sfuSetUp(t, db)
		people := orm.Query[sfuPerson](db).SelectForUpdate()
		_, err := people.All(context.Background())
		if !errors.Is(err, orm.ErrTransactionManagement) {
			t.Errorf("error = %v, want ErrTransactionManagement", err)
		}
		assertErrorContains(t, err, "select_for_update cannot be used outside of a transaction.")
	})
}

// Ported from Django: tests/select_for_update/tests.py::SelectForUpdateTests.test_select_for_update_with_limit
func TestSelectForUpdateWithLimit(t *testing.T) {
	djangotest.EachDB(t, sfuModels(), func(t *testing.T, db *orm.DB) {
		sfuLocking(t, db)
		f := sfuSetUp(t, db)
		other := create(t, db, &sfuPerson{Name: "Grappeli", Born: fkOf(f.city1), Died: fkOf(f.city2)})
		err := db.Atomic(context.Background(), func(ctx context.Context) error {
			people, err := orm.Query[sfuPerson](db).OrderBy("pk").SelectForUpdate().Offset(1).Limit(1).All(ctx)
			if err != nil {
				return err
			}
			djangotest.AssertEqual(t, len(people), 1)
			djangotest.AssertEqual(t, people[0].ID, other.ID)
			return nil
		})
		if err != nil {
			t.Fatal(err)
		}
	})
}

// Ported from Django: tests/select_for_update/tests.py::SelectForUpdateTests.test_unsupported_select_for_update_with_limit
func TestSelectForUpdateUnsupportedWithLimit(t *testing.T) {
	t.Skip("every supported dialect with FOR UPDATE supports it with LIMIT")
}

// Ported from Django: tests/select_for_update/tests.py::SelectForUpdateTests.test_block
//
// A goroutine running a SelectForUpdate that accesses rows being touched by
// a similar operation on another connection blocks correctly.
func TestSelectForUpdateBlock(t *testing.T) {
	djangotest.EachDB(t, sfuModels(), func(t *testing.T, db *orm.DB) {
		sfuLocking(t, db)
		f := sfuSetUp(t, db)
		ctx := context.Background()
		// First, start the transaction in this goroutine.
		end := sfuBlock(t, db)

		// Now, try it again using the ORM's SelectForUpdate facility. Do
		// this in a separate goroutine.
		done := make(chan error, 1)
		go func() { done <- sfuRename(ctx, db) }()

		// The goroutine should immediately block, but we'll wait for a bit
		// to make sure.
		select {
		case err := <-done:
			t.Fatalf("SelectForUpdate did not block: %v", err)
		case <-time.After(500 * time.Millisecond):
		}

		// Check the person hasn't been updated. Since this isn't using FOR
		// UPDATE, it won't block.
		djangotest.AssertEqual(t, mustGet(t, orm.Query[sfuPerson](db), "pk", f.person.ID).Name, "Reinhardt")

		// When we end our blocking transaction, our goroutine should be able
		// to continue.
		end()
		select {
		case err := <-done:
			if err != nil {
				t.Fatal(err)
			}
		case <-time.After(5 * time.Second):
			t.Fatal("SelectForUpdate is still blocked")
		}

		// Assuming it has finished, we should find that it has updated the
		// person's name.
		djangotest.AssertEqual(t, mustGet(t, orm.Query[sfuPerson](db), "pk", f.person.ID).Name, "Fred")
	})
}

// Ported from Django: tests/select_for_update/tests.py::SelectForUpdateTests.test_raw_lock_not_available
//
// Running a raw query which can't obtain a FOR UPDATE lock raises the
// correct error.
func TestSelectForUpdateRawLockNotAvailable(t *testing.T) {
	djangotest.EachDB(t, sfuModels(), func(t *testing.T, db *orm.DB) {
		sfuLocking(t, db)
		sfuSetUp(t, db)
		end := sfuBlock(t, db)
		_, err := orm.Raw[sfuPerson](db,
			"SELECT * FROM "+db.Dialect().Quote("select_for_update_sfuperson")+" FOR UPDATE NOWAIT").
			All(context.Background())
		end()
		assertErrorContains(t, err, "could not obtain lock")
	})
}

// Ported from Django: tests/select_for_update/tests.py::SelectForUpdateTests.test_select_for_update_on_multidb
//
// Go: both aliases of the routing handle reach the database of the test.
func TestSelectForUpdateOnMultiDB(t *testing.T) {
	djangotest.EachDB(t, sfuModels(), func(t *testing.T, db *orm.DB) {
		sfuLocking(t, db)
		routing := mdbRouting(t, db, db, mdbTestRouter{})
		query := orm.Query[sfuPerson](routing).SelectForUpdate()
		djangotest.AssertEqual(t, query.DB().Alias(), orm.DefaultAlias)
		// Go: without SelectForUpdate the router reads from "other".
		djangotest.AssertEqual(t, orm.Query[sfuPerson](routing).DB().Alias(), "other")
	})
}

// Ported from Django: tests/select_for_update/tests.py::SelectForUpdateTests.test_select_for_update_with_get
func TestSelectForUpdateWithGet(t *testing.T) {
	djangotest.EachDB(t, sfuModels(), func(t *testing.T, db *orm.DB) {
		sfuLocking(t, db)
		sfuSetUp(t, db)
		var person sfuPerson
		err := db.Atomic(context.Background(), func(ctx context.Context) error {
			var err error
			person, err = orm.Query[sfuPerson](db).SelectForUpdate().Get(ctx, "name", "Reinhardt")
			return err
		})
		if err != nil {
			t.Fatal(err)
		}
		djangotest.AssertEqual(t, person.Name, "Reinhardt")
	})
}

// Ported from Django: tests/select_for_update/tests.py::SelectForUpdateTests.test_nowait_and_skip_locked
//
// Go: the queryset keeps the error, which its execution returns, on every
// dialect.
func TestSelectForUpdateNoWaitAndSkipLocked(t *testing.T) {
	djangotest.EachDB(t, sfuModels(), func(t *testing.T, db *orm.DB) {
		qs := orm.Query[sfuPerson](db).SelectForUpdate(orm.NoWait(), orm.SkipLocked())
		err := db.Atomic(context.Background(), func(ctx context.Context) error {
			_, err := qs.All(ctx)
			return err
		})
		assertErrorContains(t, err, "the nowait option cannot be used with skip_locked.")
	})
}

// Ported from Django: tests/select_for_update/tests.py::SelectForUpdateTests.test_ordered_select_for_update
//
// Subqueries should respect ordering as an ORDER BY clause may be useful to
// specify a row locking order to prevent deadlocks (#27193).
func TestSelectForUpdateOrderedSelectForUpdate(t *testing.T) {
	djangotest.EachDB(t, sfuModels(), func(t *testing.T, db *orm.DB) {
		sfuSetUp(t, db)
		qs := orm.Query[sfuPerson](db).Filter("id__in", orm.Query[sfuPerson](db).OrderBy("-id").SelectForUpdate())
		sql, _, err := orm.CompileSelectForTest(qs)
		if err != nil {
			t.Fatal(err)
		}
		if !strings.Contains(sql, "ORDER BY") {
			t.Errorf("sql = %q, want an ORDER BY", sql)
		}
	})
}
