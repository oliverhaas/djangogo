package djangotest_test

import (
	"context"
	"errors"
	"fmt"
	"io/fs"
	"iter"
	"net/http"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"testing"

	"github.com/oliverhaas/djangogo/djangotest"
	"github.com/oliverhaas/djangogo/files"
	"github.com/oliverhaas/djangogo/orm"
	"github.com/oliverhaas/djangogo/urls"
)

// The tests in this file are the rest of Django's tests/test_utils: the
// query assertions, the database isolation of the test cases, the settings
// overrides and isolate_apps. The tests of the test case machinery that Go
// has no counterpart of are listed at the end.

// TestAssertNumQueriesIgnoresConnectionQueries checks that the statements
// that set up a connection are not counted.
//
// Go: Django mocks ensure_connection to run a statement when the connection
// opens. Here the driver runs the statements that set up a connection, such
// as SQLite's foreign_keys pragma, below the query hooks, so the first query
// on a database counts once.
//
// Ported from Django: tests/test_utils/tests.py::AssertNumQueriesUponConnectionTests.test_ignores_connection_configuration_queries
func TestAssertNumQueriesIgnoresConnectionQueries(t *testing.T) {
	djangotest.EachDB(t, utilsModels, func(t *testing.T, db *orm.DB) {
		djangotest.AssertNumQueries(t, db, 1, func() {
			if _, err := orm.Query[Car](db).All(context.Background()); err != nil {
				t.Fatal(err)
			}
		})
	})
}

// Go: the expected rows are those of a second queryset, run first.
//
// Ported from Django: tests/test_utils/tests.py::AssertQuerySetEqualTests.test_queryset
func TestAssertQuerySetEqualQuerySet(t *testing.T) {
	eachPersonDB(t, func(t *testing.T, db *orm.DB, _, _ Person) {
		want, err := orm.Query[Person](db).OrderBy("name").All(context.Background())
		if err != nil {
			t.Fatal(err)
		}
		djangotest.AssertQuerySetEqual(t, orm.Query[Person](db).OrderBy("name"), want, nil)
	})
}

// Go: Python's repr is the Go syntax of the value, %#v.
//
// Ported from Django: tests/test_utils/tests.py::AssertQuerySetEqualTests.test_repr_transform
func TestAssertQuerySetEqualReprTransform(t *testing.T) {
	eachPersonDB(t, func(t *testing.T, db *orm.DB, p1, p2 Person) {
		repr := func(p Person) string { return fmt.Sprintf("%#v", p) }
		djangotest.AssertQuerySetEqual(t, orm.Query[Person](db).OrderBy("name"), []string{repr(p1), repr(p2)}, repr)
	})
}

// Ported from Django: tests/test_utils/tests.py::AssertQuerySetEqualTests.test_undefined_order
// Go: Django raises ValueError; the assertion fails with its message.
func TestAssertQuerySetEqualUndefinedOrder(t *testing.T) {
	eachPersonDB(t, func(t *testing.T, db *orm.DB, p1, p2 Person) {
		msgs := failures(func(ft djangotest.TB) {
			djangotest.AssertQuerySetEqual(ft, orm.Query[Person](db), []Person{p1, p2}, nil)
		})
		djangotest.AssertEqual(t, msgs, []string{"Trying to compare non-ordered queryset against more than one ordered value."})
		// No error for one value.
		djangotest.AssertQuerySetEqual(t, orm.Query[Person](db).Filter("name", "p1"), []Person{p1}, nil)
	})
}

// TestAssertQuerySetEqualMaxDiff checks that the failure shows every value.
//
// Go: the message is never cut short, so there is no maxDiff to lift.
//
// Ported from Django: tests/test_utils/tests.py::AssertQuerySetEqualTests.test_maxdiff
func TestAssertQuerySetEqualMaxDiff(t *testing.T) {
	eachPersonDB(t, func(t *testing.T, db *orm.DB, _, _ Person) {
		names := make([]string, 0, 21)
		persons := make([]*Person, 0, 20)
		for i := range 20 {
			name := fmt.Sprintf("Joe Smith %d", i)
			names = append(names, name)
			persons = append(persons, &Person{Name: name})
		}
		if err := orm.Query[Person](db).BulkCreate(context.Background(), persons); err != nil {
			t.Fatal(err)
		}
		names = append(names, "Extra Person")

		msgs := failures(func(ft djangotest.TB) {
			djangotest.AssertQuerySetEqual(ft, orm.Query[Person](db).Filter("name__startswith", "Joe"), names,
				func(p Person) string { return p.Name }, djangotest.Unordered())
		})
		if len(msgs) == 0 {
			t.Fatal("assertion passed, want a failure")
		}
		msg := strings.Join(msgs, "; ")
		for _, name := range names {
			if !strings.Contains(msg, name) {
				t.Errorf("failure message %q does not contain %q", msg, name)
			}
		}
	})
}

// TestCaptureQueriesFailure checks that a panic in the captured code reaches
// the caller and that the deferred Stop ends the capture.
//
// Go: Django's TypeError raised in the block is a panic.
//
// Ported from Django: tests/test_utils/tests.py::CaptureQueriesContextManagerTests.test_failure
func TestCaptureQueriesFailure(t *testing.T) {
	djangotest.EachDB(t, utilsModels, func(t *testing.T, db *orm.DB) {
		errType := errors.New("type error")
		var captured *djangotest.QueryCapture
		func() {
			defer func() {
				if err, _ := recover().(error); !errors.Is(err, errType) {
					t.Errorf("recovered %v, want the panic of the block", err)
				}
			}()
			captured = djangotest.CaptureQueries(db)
			defer captured.Stop()
			panic(errType)
		}()
		countPersons(t, db)
		djangotest.AssertEqual(t, captured.Len(), 0)
	})
}

// Ported from Django: tests/test_utils/tests.py::CaptureQueriesContextManagerTests.test_with_client_nested
func TestCaptureQueriesWithClientNested(t *testing.T) {
	djangotest.EachDB(t, utilsModels, func(t *testing.T, db *orm.DB) {
		person := createPerson(t, db, "test")
		c := djangotest.NewClient(t, personHandler(db))

		captured := djangotest.CaptureQueries(db)
		countPersons(t, db)
		djangotest.CaptureQueries(db).Stop()
		c.Get(personURL(person))
		captured.Stop()

		djangotest.AssertEqual(t, captured.Len(), 2)
	})
}

// Ported from Django: tests/test_utils/tests.py::AssertNumQueriesContextManagerTests.test_with_client_nested
func TestAssertNumQueriesWithClientNested(t *testing.T) {
	djangotest.EachDB(t, utilsModels, func(t *testing.T, db *orm.DB) {
		person := createPerson(t, db, "test")
		c := djangotest.NewClient(t, personHandler(db))

		djangotest.AssertNumQueries(t, db, 2, func() {
			countPersons(t, db)
			djangotest.AssertNumQueries(t, db, 0, func() {})
			c.Get(personURL(person))
		})
	})
}

// otherReadRouter sends every read to the database "other".
type otherReadRouter struct{}

// DBForRead names the database "other".
func (otherReadRouter) DBForRead(*orm.Model, orm.Hints) string { return "other" }

// TestDisallowedDatabaseQueriesToOther checks that a test cannot reach a
// database it did not ask for.
//
// Go: a test reaches only the databases it builds, so Django's run-time
// guard is not needed. The handle of a database the test did not build does
// not exist: Using returns nil for its alias, and a queryset that a router
// sends there fails with Django's ConnectionDoesNotExist message.
//
// Ported from Django: tests/test_utils/test_testcase.py::TestTestCase.test_disallowed_database_connection
// Ported from Django: tests/test_utils/test_testcase.py::TestTestCase.test_disallowed_database_queries
// Ported from Django: tests/test_utils/test_transactiontestcase.py::DisallowedDatabaseQueriesTests.test_disallowed_database_queries
func TestDisallowedDatabaseQueriesToOther(t *testing.T) {
	db := djangotest.NewDB(t, append([]any{djangotest.Routers{otherReadRouter{}}}, utilsModels...)...)
	if other := db.Using("other"); other != nil {
		t.Errorf("Using(%q) = %v, want nil", "other", other)
	}
	_, err := orm.Query[Car](db.Routing()).Get(context.Background())
	var missing *orm.ConnectionDoesNotExistError
	if !errors.As(err, &missing) {
		t.Fatalf("Get = %v, want a ConnectionDoesNotExistError", err)
	}
	djangotest.AssertErrorContains(t, err, "The connection 'other' doesn't exist.")
}

// setupCar is SetupTestDataIsolationTests.setUpTestData. Each test builds
// its own database and car, so a test that changes the car leaves the car
// of the next test alone.
func setupCar(t *testing.T, db *orm.DB) Car {
	t.Helper()
	car := Car{Name: "Volkswagen Beetle"}
	if err := orm.Query[Car](db).Create(context.Background(), &car); err != nil {
		t.Fatal(err)
	}
	return car
}

// Ported from Django: tests/test_utils/test_testcase.py::SetupTestDataIsolationTests.test_book_name_deutsh
func TestSetupTestDataIsolationBookNameDeutsch(t *testing.T) {
	djangotest.EachDB(t, utilsModels, func(t *testing.T, db *orm.DB) {
		car := setupCar(t, db)
		djangotest.AssertEqual(t, car.Name, "Volkswagen Beetle")
		car.Name = "VW sKäfer"
		if err := orm.Query[Car](db).Save(context.Background(), &car); err != nil {
			t.Fatal(err)
		}
	})
}

// Ported from Django: tests/test_utils/test_testcase.py::SetupTestDataIsolationTests.test_book_name_french
func TestSetupTestDataIsolationBookNameFrench(t *testing.T) {
	djangotest.EachDB(t, utilsModels, func(t *testing.T, db *orm.DB) {
		car := setupCar(t, db)
		djangotest.AssertEqual(t, car.Name, "Volkswagen Beetle")
		car.Name = "Volkswagen Coccinelle"
		if err := orm.Query[Car](db).Save(context.Background(), &car); err != nil {
			t.Fatal(err)
		}
	})
}

// Go: Django's first() returns None on an empty table, First returns
// ErrDoesNotExist.
//
// Ported from Django: tests/test_utils/tests.py::AllowedDatabaseQueriesTests.test_allowed_database_queries
func TestAllowedDatabaseQueries(t *testing.T) {
	djangotest.EachDB(t, utilsModels, func(t *testing.T, db *orm.DB) {
		if _, err := orm.Query[Car](db).First(context.Background()); err != nil && !errors.Is(err, orm.ErrDoesNotExist) {
			t.Fatal(err)
		}
	})
}

// firstOfIterator is Django's next(Car.objects.iterator(), None).
func firstOfIterator(db *orm.DB) error {
	next, stop := iter.Pull2(orm.Query[Car](db).Iterator(context.Background(), 0))
	defer stop()
	_, err, _ := next()
	return err
}

// Ported from Django: tests/test_utils/tests.py::AllowedDatabaseQueriesTests.test_allowed_database_chunked_cursor_queries
func TestAllowedDatabaseChunkedCursorQueries(t *testing.T) {
	djangotest.EachDB(t, utilsModels, func(t *testing.T, db *orm.DB) {
		if err := firstOfIterator(db); err != nil {
			t.Fatal(err)
		}
	})
}

// Go: a goroutine shares the handle; there is no connection per thread to
// close afterwards.
//
// Ported from Django: tests/test_utils/tests.py::AllowedDatabaseQueriesTests.test_allowed_threaded_database_queries
func TestAllowedThreadedDatabaseQueries(t *testing.T) {
	djangotest.EachDB(t, utilsModels, func(t *testing.T, db *orm.DB) {
		var err error
		var wg sync.WaitGroup
		wg.Go(func() { err = firstOfIterator(db) })
		wg.Wait()
		if err != nil {
			t.Fatal(err)
		}
	})
}

// firstURLs is Django's FirstUrls.
func firstURLs() *urls.Router {
	return urls.NewRouter(urls.Path("first/", emptyResponse, "first"))
}

// secondURLs is Django's SecondUrls.
func secondURLs() *urls.Router {
	return urls.NewRouter(urls.Path("second/", emptyResponse, "second"))
}

// emptyResponse is Django's empty_response view.
var emptyResponse = http.HandlerFunc(func(http.ResponseWriter, *http.Request) {})

// reverseOK reverses name on router and fails the test on an error.
func reverseOK(t *testing.T, router *urls.Router, name string) string {
	t.Helper()
	u, err := router.Reverse(name)
	if err != nil {
		t.Fatalf("Reverse(%q): %v", name, err)
	}
	return u
}

// assertNoReverseMatch checks that router does not know name.
func assertNoReverseMatch(t *testing.T, router *urls.Router, name string) {
	t.Helper()
	if _, err := router.Reverse(name); !errors.Is(err, urls.ErrNoReverseMatch) {
		t.Errorf("Reverse(%q) = %v, want ErrNoReverseMatch", name, err)
	}
}

// Go: ROOT_URLCONF is the router a test builds; reverse is a method of it.
//
// Ported from Django: tests/test_utils/tests.py::OverrideSettingsTests.test_urlconf_first
func TestOverrideSettingsURLConfFirst(t *testing.T) {
	reverseOK(t, firstURLs(), "first")
}

// Ported from Django: tests/test_utils/tests.py::OverrideSettingsTests.test_urlconf_second
func TestOverrideSettingsURLConfSecond(t *testing.T) {
	reverseOK(t, secondURLs(), "second")
}

// TestOverrideSettingsURLConfCache checks that each URLconf reverses only
// its own names, however they are nested.
//
// Go: there is no global URLconf and so no cache of it to clear. The router
// of the test settings knows neither name; each override is a router of its
// own.
//
// Ported from Django: tests/test_utils/tests.py::OverrideSettingsTests.test_urlconf_cache
func TestOverrideSettingsURLConfCache(t *testing.T) {
	root := urls.NewRouter()
	assertNoReverseMatch(t, root, "first")
	assertNoReverseMatch(t, root, "second")

	first := firstURLs()
	firstClient := djangotest.NewClient(t, first)
	djangotest.AssertEqual(t, firstClient.Get(reverseOK(t, first, "first")).StatusCode, http.StatusOK)
	assertNoReverseMatch(t, first, "second")

	second := secondURLs()
	assertNoReverseMatch(t, second, "first")
	djangotest.AssertEqual(t, djangotest.NewClient(t, second).Get(reverseOK(t, second, "second")).StatusCode, http.StatusOK)

	djangotest.AssertEqual(t, firstClient.Get(reverseOK(t, first, "first")).StatusCode, http.StatusOK)
	assertNoReverseMatch(t, first, "second")

	assertNoReverseMatch(t, root, "first")
	assertNoReverseMatch(t, root, "second")
}

// defaultLocalStorage returns Django's default_storage, which keeps its
// files on the local disk.
func defaultLocalStorage(t *testing.T) files.LocalStorage {
	t.Helper()
	s, err := files.Default()
	if err != nil {
		t.Fatal(err)
	}
	local, ok := s.(files.LocalStorage)
	if !ok {
		t.Fatalf("the default storage %T keeps no local files", s)
	}
	return local
}

// overrideFiles changes the file settings for the rest of the test, Django's
// self.settings for them. The settings are global, so a test that calls it
// does not run in parallel.
func overrideFiles(t *testing.T, change func(*files.Config)) {
	t.Helper()
	cfg := files.CurrentConfig()
	change(&cfg)
	t.Cleanup(files.Configure(cfg))
}

// storagePath returns the path of the file name on s.
func storagePath(t *testing.T, s files.LocalStorage, name string) string {
	t.Helper()
	p, err := s.Path(name)
	if err != nil {
		t.Fatal(err)
	}
	return p
}

// absPath returns the absolute form of path.
func absPath(t *testing.T, path string) string {
	t.Helper()
	abs, err := filepath.Abs(path)
	if err != nil {
		t.Fatal(err)
	}
	return abs
}

// permissions returns the permission bits of the file at path.
func permissions(t *testing.T, path string) fs.FileMode {
	t.Helper()
	info, err := os.Stat(path)
	if err != nil {
		t.Fatal(err)
	}
	return info.Mode().Perm()
}

// TestOverrideMediaRoot checks that the default storage keeps its files in
// the MediaRoot of the current settings.
//
// Go: Django's base_location shows in the paths of the files. The empty
// MediaRoot is the current directory, as in Django.
//
// Ported from Django: tests/test_utils/tests.py::OverrideSettingsTests.test_override_media_root
func TestOverrideMediaRoot(t *testing.T) {
	storage := defaultLocalStorage(t)
	djangotest.AssertEqual(t, storagePath(t, storage, "file.txt"), absPath(t, "file.txt"))
	overrideFiles(t, func(c *files.Config) { c.MediaRoot = "test_value" })
	djangotest.AssertEqual(t, storagePath(t, storage, "file.txt"), absPath(t, filepath.Join("test_value", "file.txt")))
}

// Go: Django's base_url shows in the URLs of the files.
//
// Ported from Django: tests/test_utils/tests.py::OverrideSettingsTests.test_override_media_url
func TestOverrideMediaURL(t *testing.T) {
	storage := defaultLocalStorage(t)
	djangotest.AssertEqual(t, storagePath(t, storage, "file.txt"), absPath(t, "file.txt"))
	overrideFiles(t, func(c *files.Config) { c.MediaURL = "/test_value/" })
	u, err := storage.URL("file.txt")
	if err != nil {
		t.Fatal(err)
	}
	djangotest.AssertEqual(t, u, "/test_value/file.txt")
}

// Go: Django's file_permissions_mode shows in the mode of a saved file.
//
// Ported from Django: tests/test_utils/tests.py::OverrideSettingsTests.test_override_file_upload_permissions
func TestOverrideFileUploadPermissions(t *testing.T) {
	djangotest.AssertEqual(t, files.CurrentConfig().FileUploadPermissions, fs.FileMode(0o644))
	root := t.TempDir()
	overrideFiles(t, func(c *files.Config) {
		c.MediaRoot = root
		c.FileUploadPermissions = 0o777
	})
	name, err := defaultLocalStorage(t).Save("file.txt", strings.NewReader("content"), 0)
	if err != nil {
		t.Fatal(err)
	}
	djangotest.AssertEqual(t, permissions(t, filepath.Join(root, name)), fs.FileMode(0o777))
}

// Go: Django's None is the zero mode, and directory_permissions_mode shows
// in the mode of a directory that a save creates.
//
// Ported from Django: tests/test_utils/tests.py::OverrideSettingsTests.test_override_file_upload_directory_permissions
func TestOverrideFileUploadDirectoryPermissions(t *testing.T) {
	djangotest.AssertEqual(t, files.CurrentConfig().FileUploadDirectoryPermissions, fs.FileMode(0))
	root := t.TempDir()
	overrideFiles(t, func(c *files.Config) {
		c.MediaRoot = root
		c.FileUploadDirectoryPermissions = 0o777
	})
	if _, err := defaultLocalStorage(t).Save("sub/file.txt", strings.NewReader("content"), 0); err != nil {
		t.Fatal(err)
	}
	djangotest.AssertEqual(t, permissions(t, filepath.Join(root, "sub")), fs.FileMode(0o777))
}

// nullReadRouter leaves every read to the next router.
type nullReadRouter struct{}

// DBForRead names no database.
func (nullReadRouter) DBForRead(*orm.Model, orm.Hints) string { return "" }

// Go: DATABASE_ROUTERS are the Routers a test gives its database; Django's
// object() is a router with one method, as a router with none is an error.
//
// Ported from Django: tests/test_utils/tests.py::OverrideSettingsTests.test_override_database_routers
func TestOverrideDatabaseRouters(t *testing.T) {
	testRouters := []any{&nullReadRouter{}}
	db := djangotest.NewDB(t, append([]any{djangotest.Routers(testRouters)}, utilsModels...)...)
	djangotest.AssertEqual(t, db.Router().Routers(), testRouters)
}

// assertOwnRegistry checks that model is registered in own and in none of
// others, the counterpart of Django's check of model._meta.apps.
func assertOwnRegistry(t *testing.T, model any, own *orm.Registry, others ...*orm.Registry) {
	t.Helper()
	if _, ok := own.ModelOf(model); !ok {
		t.Errorf("%T is not registered in its own registry", model)
	}
	for _, reg := range others {
		if _, ok := reg.ModelOf(model); ok {
			t.Errorf("%T is registered in another registry", model)
		}
	}
}

// Go: Django's isolate_apps builds an app registry of the listed apps.
// NewRegistry builds a model registry of the models a test lists, and the
// apps of those models are all it has.
//
// Ported from Django: tests/test_utils/tests.py::IsolatedAppsTests.test_installed_apps
func TestIsolatedAppsInstalledApps(t *testing.T) {
	type IsolatedModel struct{ ID int64 }
	classApps := djangotest.NewRegistry(t, djangotest.App("test_utils", &IsolatedModel{}))
	models := classApps.Models()
	if len(models) == 0 {
		t.Fatal("the registry has no models")
	}
	for _, m := range models {
		djangotest.AssertEqual(t, m.App(), "test_utils")
	}
}

// Ported from Django: tests/test_utils/tests.py::IsolatedAppsTests.test_context_manager
func TestIsolatedAppsContextManager(t *testing.T) {
	type ContextManager struct{ ID int64 }
	contextApps := djangotest.NewRegistry(t, djangotest.App("test_utils", &ContextManager{}))
	assertOwnRegistry(t, &ContextManager{}, contextApps, djangotest.NewRegistry(t, utilsModels...))
}

// Ported from Django: tests/test_utils/tests.py::IsolatedAppsTests.test_nested
func TestIsolatedAppsNested(t *testing.T) {
	type MethodDecoration struct{ ID int64 }
	type ContextManager struct{ ID int64 }
	type NestedContextManager struct{ ID int64 }
	methodApps := djangotest.NewRegistry(t, djangotest.App("test_utils", &MethodDecoration{}))
	contextApps := djangotest.NewRegistry(t, djangotest.App("test_utils", &ContextManager{}))
	nestedContextApps := djangotest.NewRegistry(t, djangotest.App("test_utils", &NestedContextManager{}))

	assertOwnRegistry(t, &MethodDecoration{}, methodApps, contextApps, nestedContextApps)
	assertOwnRegistry(t, &ContextManager{}, contextApps, methodApps, nestedContextApps)
	assertOwnRegistry(t, &NestedContextManager{}, nestedContextApps, methodApps, contextApps)
}

// No Go counterpart: tests/test_utils/test_serializemixin.py::TestSerializeMixin.test_init_without_lockfile: SerializeMixin and its lockfile attribute; a Go test runs alone unless it calls t.Parallel.
// No Go counterpart: tests/test_utils/test_serializemixin.py::TestSerializeMixinUse.test_usage: same reason.

// No Go counterpart: tests/test_utils/test_simpletestcase.py::DebugInvocationTests.test_run_cleanup: unittest's run() and debug() with _pre_setup and _post_teardown; a Go test function has no such steps.
// No Go counterpart: tests/test_utils/test_simpletestcase.py::DebugInvocationTests.test_run_pre_setup_error: same reason.
// No Go counterpart: tests/test_utils/test_simpletestcase.py::DebugInvocationTests.test_run_post_teardown_error: same reason.
// No Go counterpart: tests/test_utils/test_simpletestcase.py::DebugInvocationTests.test_run_skipped_test_no_cleanup: same reason.
// No Go counterpart: tests/test_utils/test_simpletestcase.py::DebugInvocationTests.test_debug_cleanup: same reason.
// No Go counterpart: tests/test_utils/test_simpletestcase.py::DebugInvocationTests.test_debug_bubbles_error: same reason.
// No Go counterpart: tests/test_utils/test_simpletestcase.py::DebugInvocationTests.test_debug_bubbles_pre_setup_error: same reason.
// No Go counterpart: tests/test_utils/test_simpletestcase.py::DebugInvocationTests.test_debug_bubbles_post_teardown_error: same reason.
// No Go counterpart: tests/test_utils/test_simpletestcase.py::DebugInvocationTests.test_debug_skipped_test_no_cleanup: same reason.

// No Go counterpart: tests/test_utils/test_testcase.py::TestSimpleTestCase.test_is_picklable_with_non_picklable_properties: pickling of test cases for the parallel runner.
// No Go counterpart: tests/test_utils/test_testcase.py::TestSimpleTestCase.test_is_picklable_with_non_picklable_object: pickling.
// No Go counterpart: tests/test_utils/test_testcase.py::TestTestCase.test_fixture_teardown_checks_constraints: the deferred constraint check of _fixture_teardown; a test's transaction is rolled back, there is no fixture teardown that commits.
// No Go counterpart: tests/test_utils/test_testcase.py::TestTestCase.test_reset_sequences: the reset_sequences class attribute; each test builds a fresh database, whose sequences start at one.
// No Go counterpart: tests/test_utils/test_testcase.py::TestDataTests.test_class_attribute_equality: the TestData descriptor that deep-copies the class data of setUpTestData; a Go test builds its data in its own body.
// No Go counterpart: tests/test_utils/test_testcase.py::TestDataTests.test_class_attribute_identity: same reason.
// No Go counterpart: tests/test_utils/test_testcase.py::TestDataTests.test_binaryfield_data_type: same reason.
// No Go counterpart: tests/test_utils/test_testcase.py::TestDataTests.test_identity_preservation: same reason.
// No Go counterpart: tests/test_utils/test_testcase.py::TestDataTests.test_known_related_objects_identity_preservation: same reason.
// No Go counterpart: tests/test_utils/test_testcase.py::TestDataTests.test_repr: the repr of TestData.

// No Go counterpart: tests/test_utils/test_transactiontestcase.py::TransactionTestCaseDatabasesTests.test_queries_cleared: the queries_log of a connection that a test case clears; a QueryCapture starts empty.
// No Go counterpart: tests/test_utils/test_transactiontestcase.py::FixtureAvailableInSetUpClassTest.test_fixture_loaded_during_class_setup: setUpClass and the fixtures attribute; a test loads its data in its own body.

// No Go counterpart: tests/test_utils/tests.py::SkippingTestCase.test_skip_unless_db_feature: the skipUnlessDBFeature decorator; a Go test calls t.Skip when a field of db.Features() is not set, and the compiler rejects an unknown feature.
// No Go counterpart: tests/test_utils/tests.py::SkippingTestCase.test_skip_if_db_feature: the skipIfDBFeature decorator, same reason.
// No Go counterpart: tests/test_utils/tests.py::SkippingClassTestCase.test_skip_class_unless_db_feature: a decorator on a test class, same reason.
// No Go counterpart: tests/test_utils/tests.py::SkippingClassTestCase.test_missing_default_databases: the databases attribute that the feature decorators read.
// No Go counterpart: tests/test_utils/tests.py::JSONEqualTests.test_method_frames_ignored_by_unittest: unittest's __unittest frame marker; t.Helper is the counterpart and its effect on the reported line is not observable from a test.
// No Go counterpart: tests/test_utils/tests.py::SkippingExtraTests.test_fixtures_are_skipped: fixtures of a skipped test class; a test loads its data after its own t.Skip.
// No Go counterpart: tests/test_utils/tests.py::SetupTestEnvironmentTests.test_setup_test_environment_calling_more_than_once: setup_test_environment; there is no global test environment.
// No Go counterpart: tests/test_utils/tests.py::SetupTestEnvironmentTests.test_allowed_hosts: same reason.
// No Go counterpart: tests/test_utils/tests.py::OverrideSettingsTests.test_override_static_url: there are no global static settings; a test builds the staticfiles.Finder and storage it uses.
// No Go counterpart: tests/test_utils/tests.py::OverrideSettingsTests.test_override_static_root: same reason.
// No Go counterpart: tests/test_utils/tests.py::OverrideSettingsTests.test_override_staticfiles_storage: same reason.
// No Go counterpart: tests/test_utils/tests.py::OverrideSettingsTests.test_override_staticfiles_finders: same reason.
// No Go counterpart: tests/test_utils/tests.py::OverrideSettingsTests.test_override_staticfiles_dirs: same reason.
// No Go counterpart: tests/test_utils/tests.py::TestBadSetUpTestData.test_failure_in_setUpTestData_should_rollback_transaction: setUpClass and setUpTestData.
// No Go counterpart: tests/test_utils/tests.py::DisallowedDatabaseQueriesTests.test_disallowed_database_connections: the guard of SimpleTestCase on the global connections; a Go test has no database unless it builds one.
// No Go counterpart: tests/test_utils/tests.py::DisallowedDatabaseQueriesTests.test_disallowed_database_queries: same reason.
// No Go counterpart: tests/test_utils/tests.py::DisallowedDatabaseQueriesTests.test_disallowed_database_chunked_cursor_queries: same reason.
// No Go counterpart: tests/test_utils/tests.py::DisallowedDatabaseQueriesTests.test_disallowed_thread_database_connection: same reason.
// No Go counterpart: tests/test_utils/tests.py::AllowedDatabaseQueriesTests.test_allowed_database_copy_queries: connection.copy(); a handle of orm has no copy with a connection of its own.
// No Go counterpart: tests/test_utils/tests.py::DatabaseAliasTests.test_no_close_match: the databases attribute checked against settings.DATABASES; a Go test builds the databases it uses.
// No Go counterpart: tests/test_utils/tests.py::DatabaseAliasTests.test_close_match: same reason.
// No Go counterpart: tests/test_utils/tests.py::DatabaseAliasTests.test_match: same reason.
// No Go counterpart: tests/test_utils/tests.py::DatabaseAliasTests.test_all: same reason.
// No Go counterpart: tests/test_utils/tests.py::IsolatedAppsTests.test_class_decoration: isolate_apps as a class decorator; the registry is a value of the test.
// No Go counterpart: tests/test_utils/tests.py::IsolatedAppsTests.test_method_decoration: isolate_apps as a method decorator, same reason.
// No Go counterpart: tests/test_utils/tests.py::TestContextDecoratorTests.test_exception_in_setup: TestContextDecorator, the class machinery behind override_settings as a decorator.
// No Go counterpart: tests/test_utils/tests.py::TestContextDecoratorTests.test_cleanups_run_after_tearDown: same reason.
