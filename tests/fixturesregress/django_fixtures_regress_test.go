package fixturesregress_test

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"path/filepath"
	"slices"
	"strings"
	"testing"

	"github.com/oliverhaas/djangogo"
	"github.com/oliverhaas/djangogo/apps"
	"github.com/oliverhaas/djangogo/conf"
	"github.com/oliverhaas/djangogo/contrib/auth"
	"github.com/oliverhaas/djangogo/contrib/contenttypes"
	"github.com/oliverhaas/djangogo/djangotest"
	"github.com/oliverhaas/djangogo/orm"
	"github.com/oliverhaas/djangogo/serializers"
)

// testdataDir returns the absolute path of the directory name in testdata.
func testdataDir(name string) string {
	dir, err := filepath.Abs(filepath.Join("testdata", name))
	if err != nil {
		panic(err)
	}
	return dir
}

var (
	// fixturesDir is the fixtures directory of the app, Django's
	// tests/fixtures_regress/fixtures.
	fixturesDir = testdataDir("fixtures")
	// fixtures1Dir is Django's tests/fixtures_regress/fixtures_1.
	fixtures1Dir = testdataDir("fixtures_1")
	// fixtures2Dir is Django's tests/fixtures_regress/fixtures_2.
	fixtures2Dir = testdataDir("fixtures_2")
)

// appConfigs returns the apps of the tests: contenttypes, auth and
// fixtures_regress.
func appConfigs() []apps.Config {
	return []apps.Config{contenttypes.App{}, auth.App{}, fixturesRegressApp{}}
}

// harness holds the application of a test, its database and its output.
type harness struct {
	t      *testing.T
	app    *djangogo.Application
	db     *orm.DB
	out    *bytes.Buffer
	errOut *bytes.Buffer
}

// eachApp runs fn on SQLite and PostgreSQL with an application of s and
// the apps of appConfigs, whose tables exist.
func eachApp(t *testing.T, s conf.Settings, fn func(t *testing.T, h *harness)) {
	t.Helper()
	models := []any{contenttypes.App{}, auth.App{}, fixturesRegressApp{}}
	djangotest.EachDB(t, models, func(t *testing.T, db *orm.DB) {
		t.Helper()
		s.SecretKey = "k"
		app, err := djangogo.New(s, appConfigs()...)
		if err != nil {
			t.Fatalf("New: %v", err)
		}
		h := &harness{t: t, app: app, db: db, out: &bytes.Buffer{}, errOut: &bytes.Buffer{}}
		app.Out = h.out
		app.Err = h.errOut
		app.DB = db
		app.Models = db.Registry()
		fn(t, h)
	})
}

// call runs the command of args and fails the test on an error. It returns
// the output of the command.
func (h *harness) call(args ...string) string {
	h.t.Helper()
	if err := h.callErr(args...); err != nil {
		h.t.Fatalf("%v: %v", args, err)
	}
	return h.out.String()
}

// callErr runs the command of args and returns its error.
func (h *harness) callErr(args ...string) error {
	h.t.Helper()
	h.out.Reset()
	h.errOut.Reset()
	return h.app.Execute(args)
}

// count returns the number of rows of T.
func count[T any](t *testing.T, db *orm.DB) int64 {
	t.Helper()
	n, err := orm.Query[T](db).Count(context.Background())
	if err != nil {
		t.Fatalf("count %T: %v", *new(T), err)
	}
	return n
}

// first returns the first row of qs.
func first[T any](t *testing.T, qs *orm.QuerySet[T]) T {
	t.Helper()
	row, err := qs.First(context.Background())
	if err != nil {
		t.Fatalf("first %T: %v", *new(T), err)
	}
	return row
}

// Ported from Django: tests/fixtures_regress/tests.py::TestFixtures.test_duplicate_pk
//
// This is a regression test for ticket #3790.
func TestFixturesDuplicatePK(t *testing.T) {
	eachApp(t, conf.Settings{}, func(t *testing.T, h *harness) {
		// Load a fixture that uses PK=1.
		h.call("loaddata", "sequence", "-v", "0")

		// Create a new animal. Without a sequence reset, this new object
		// will take a PK of 1 (on Postgres), and the save will fail.
		animal := &Animal{Name: "Platypus", LatinName: "Ornithorhynchus anatinus", Count: 2, Weight: 2.2}
		if err := specimens.Query(h.db).Create(context.Background(), animal); err != nil {
			t.Fatal(err)
		}
		if animal.ID <= 1 {
			t.Errorf("animal.ID = %d, want greater than 1", animal.ID)
		}
	})
}

// Ported from Django: tests/fixtures_regress/tests.py::TestFixtures.test_loaddata_not_found_fields_not_ignore
//
// Test for ticket #9279 -- Error is raised for entries in the serialized
// data for fields that have been removed from the database when not
// ignored.
func TestFixturesLoaddataNotFoundFieldsNotIgnore(t *testing.T) {
	eachApp(t, conf.Settings{}, func(t *testing.T, h *harness) {
		for _, fixtureFile := range []string{"sequence_extra", "sequence_extra_jsonl", "sequence_extra_yaml"} {
			t.Run(fixtureFile, func(t *testing.T) {
				err := h.callErr("loaddata", fixtureFile, "-v", "0")
				var de *serializers.DeserializationError
				if !errors.As(err, &de) {
					t.Errorf("loaddata %s: error %v, want a DeserializationError", fixtureFile, err)
				}
			})
		}
	})
}

// Ported from Django: tests/fixtures_regress/tests.py::TestFixtures.test_loaddata_not_found_fields_ignore
//
// Test for ticket #9279 -- Ignores entries in the serialized data for fields
// that have been removed from the database.
func TestFixturesLoaddataNotFoundFieldsIgnore(t *testing.T) {
	eachApp(t, conf.Settings{}, func(t *testing.T, h *harness) {
		h.call("loaddata", "sequence_extra", "--ignorenonexistent", "-v", "0")
		djangotest.AssertEqual(t, first(t, specimens.Query(h.db)).Name, "Lion")
	})
}

// Ported from Django: tests/fixtures_regress/tests.py::TestFixtures.test_loaddata_not_found_fields_ignore_xml
//
// Test for ticket #19998 -- Ignore entries in the XML serialized data for
// fields that have been removed from the model definition.
func TestFixturesLoaddataNotFoundFieldsIgnoreXML(t *testing.T) {
	eachApp(t, conf.Settings{}, func(t *testing.T, h *harness) {
		h.call("loaddata", "sequence_extra_xml", "--ignorenonexistent", "-v", "0")
		djangotest.AssertEqual(t, first(t, specimens.Query(h.db)).Name, "Wolf")
	})
}

// Ported from Django: tests/fixtures_regress/tests.py::TestFixtures.test_loaddata_not_found_fields_ignore_jsonl
func TestFixturesLoaddataNotFoundFieldsIgnoreJSONL(t *testing.T) {
	eachApp(t, conf.Settings{}, func(t *testing.T, h *harness) {
		h.call("loaddata", "sequence_extra_jsonl", "--ignorenonexistent", "-v", "0")
		djangotest.AssertEqual(t, first(t, specimens.Query(h.db)).Name, "Eagle")
	})
}

// Ported from Django: tests/fixtures_regress/tests.py::TestFixtures.test_loaddata_not_found_fields_ignore_yaml
func TestFixturesLoaddataNotFoundFieldsIgnoreYAML(t *testing.T) {
	eachApp(t, conf.Settings{}, func(t *testing.T, h *harness) {
		h.call("loaddata", "sequence_extra_yaml", "--ignorenonexistent", "-v", "0")
		djangotest.AssertEqual(t, first(t, specimens.Query(h.db)).Name, "Cat")
	})
}

// Ported from Django: tests/fixtures_regress/tests.py::TestFixtures.test_loaddata_empty_lines_jsonl
func TestFixturesLoaddataEmptyLinesJSONL(t *testing.T) {
	eachApp(t, conf.Settings{}, func(t *testing.T, h *harness) {
		h.call("loaddata", "sequence_empty_lines_jsonl.jsonl", "-v", "0")
		djangotest.AssertEqual(t, first(t, specimens.Query(h.db)).Name, "Eagle")
	})
}

// No Go counterpart: tests/fixtures_regress/tests.py::TestFixtures.test_pretty_print_xml_empty_strings:
// it runs only on a database that stores empty strings as NULL, and neither
// SQLite nor PostgreSQL does.

// Ported from Django: tests/fixtures_regress/tests.py::TestFixtures.test_pretty_print_xml
//
// Regression test for ticket #4558 -- pretty printing of XML fixtures doesn't
// affect parsing of None values.
func TestFixturesPrettyPrintXML(t *testing.T) {
	eachApp(t, conf.Settings{}, func(t *testing.T, h *harness) {
		// Load a pretty-printed XML fixture with Nulls.
		h.call("loaddata", "pretty.xml", "-v", "0")
		stuff := first(t, orm.Query[Stuff](h.db))
		if stuff.Name != nil {
			t.Errorf("Stuff.Name = %q, want nil", *stuff.Name)
		}
		if key := stuff.Owner.Key(); key != nil {
			t.Errorf("Stuff.Owner = %v, want nil", key)
		}
	})
}

// Ported from Django: tests/fixtures_regress/tests.py::TestFixtures.test_absolute_path
//
// Regression test for ticket #6436 -- os.path.join will throw away the
// initial parts of a path if it encounters an absolute path. This means that
// if a fixture is specified as an absolute path, we need to make sure we
// don't discover the absolute path in every fixture directory.
func TestFixturesAbsolutePath(t *testing.T) {
	eachApp(t, conf.Settings{}, func(t *testing.T, h *harness) {
		h.call("loaddata", filepath.Join(fixturesDir, "absolute.json"), "-v", "0")
		djangotest.AssertEqual(t, count[Absolute](t, h.db), 1)
	})
}

// relativePath loads the fixture of the relative path from the directory of
// the package, test_relative_path of Django.
func relativePath(t *testing.T, h *harness, path ...string) {
	t.Helper()
	t.Chdir(testdataDir("."))
	h.call("loaddata", filepath.Join(path...), "-v", "0")
	djangotest.AssertEqual(t, count[Absolute](t, h.db), 1)
}

// The fixture directories of Django's test are folders of the directory of
// the test module; here they are in testdata, so the test runs from there.
//
// Ported from Django: tests/fixtures_regress/tests.py::TestFixtures.test_relative_path
func TestFixturesRelativePath(t *testing.T) {
	eachApp(t, conf.Settings{}, func(t *testing.T, h *harness) {
		relativePath(t, h, "fixtures", "absolute.json")
	})
}

// Ported from Django: tests/fixtures_regress/tests.py::TestFixtures.test_relative_path_in_fixture_dirs
func TestFixturesRelativePathInFixtureDirs(t *testing.T) {
	eachApp(t, conf.Settings{FixtureDirs: []string{fixtures1Dir}}, func(t *testing.T, h *harness) {
		relativePath(t, h, "inner", "absolute.json")
	})
}

// Ported from Django: tests/fixtures_regress/tests.py::TestFixtures.test_path_containing_dots
func TestFixturesPathContainingDots(t *testing.T) {
	eachApp(t, conf.Settings{}, func(t *testing.T, h *harness) {
		h.call("loaddata", "path.containing.dots.json", "-v", "0")
		djangotest.AssertEqual(t, count[Absolute](t, h.db), 1)
	})
}

// assertErrorContains fails the test unless err holds want.
func assertErrorContains(t *testing.T, err error, want string) {
	t.Helper()
	if err == nil || !strings.Contains(err.Error(), want) {
		t.Errorf("error %v, want one that contains %q", err, want)
	}
}

// Ported from Django: tests/fixtures_regress/tests.py::TestFixtures.test_unknown_format
//
// Test for ticket #4371 -- Loading data of an unknown format should fail.
// Validate that error conditions are caught correctly.
func TestFixturesUnknownFormat(t *testing.T) {
	eachApp(t, conf.Settings{}, func(t *testing.T, h *harness) {
		err := h.callErr("loaddata", "bad_fix.ture1.unkn", "-v", "0")
		assertErrorContains(t, err, "Problem installing fixture 'bad_fix.ture1': unkn is not a known serialization format.")
	})
}

// No Go counterpart: tests/fixtures_regress/tests.py::TestFixtures.test_unimportable_serializer
// sets SERIALIZATION_MODULES to a module path that Python cannot import; Go
// registers serializers in code and imports nothing by name.

// noFixtureData is the warning of loaddata for a fixture without objects.
func noFixtureData(name string) string {
	return fmt.Sprintf("No fixture data found for '%s'. (File format may be invalid.)\n", name)
}

// Ported from Django: tests/fixtures_regress/tests.py::TestFixtures.test_invalid_data
//
// Test for ticket #4371 -- Loading a fixture file with invalid data using
// explicit filename. Test for ticket #18213 -- warning conditions are caught
// correctly.
func TestFixturesInvalidData(t *testing.T) {
	eachApp(t, conf.Settings{}, func(t *testing.T, h *harness) {
		h.call("loaddata", "bad_fixture2.xml", "-v", "0")
		djangotest.AssertEqual(t, h.errOut.String(), noFixtureData("bad_fixture2"))
	})
}

// Ported from Django: tests/fixtures_regress/tests.py::TestFixtures.test_invalid_data_no_ext
//
// Test for ticket #4371 -- Loading a fixture file with invalid data without
// file extension. Test for ticket #18213 -- warning conditions are caught
// correctly.
func TestFixturesInvalidDataNoExt(t *testing.T) {
	eachApp(t, conf.Settings{}, func(t *testing.T, h *harness) {
		h.call("loaddata", "bad_fixture2", "-v", "0")
		djangotest.AssertEqual(t, h.errOut.String(), noFixtureData("bad_fixture2"))
	})
}

// Ported from Django: tests/fixtures_regress/tests.py::TestFixtures.test_empty
//
// Test for ticket #18213 -- Loading a fixture file with no data output a
// warning. Previously empty fixture raises an error exception, see ticket
// #4371.
func TestFixturesEmpty(t *testing.T) {
	eachApp(t, conf.Settings{}, func(t *testing.T, h *harness) {
		h.call("loaddata", "empty", "-v", "0")
		djangotest.AssertEqual(t, h.errOut.String(), noFixtureData("empty"))
	})
}

// Ported from Django: tests/fixtures_regress/tests.py::TestFixtures.test_error_message
//
// Regression for #9011 - error message is correct. Change from error to
// warning for ticket #18213.
func TestFixturesErrorMessage(t *testing.T) {
	eachApp(t, conf.Settings{}, func(t *testing.T, h *harness) {
		h.call("loaddata", "bad_fixture2", "animal", "-v", "0")
		djangotest.AssertEqual(t, h.errOut.String(), noFixtureData("bad_fixture2"))
	})
}

// Ported from Django: tests/fixtures_regress/tests.py::TestFixtures.test_pg_sequence_resetting_checks
//
// Test for ticket #7565 -- PostgreSQL sequence resetting checks shouldn't
// ascend to parent models when inheritance is used (since they are treated
// individually).
func TestFixturesPgSequenceResettingChecks(t *testing.T) {
	eachApp(t, conf.Settings{}, func(t *testing.T, h *harness) {
		h.call("loaddata", "model-inheritance.json", "-v", "0")
		djangotest.AssertEqual(t, first(t, orm.Query[Parent](h.db)).ID, 1)
		djangotest.AssertEqual(t, first(t, orm.Query[Child](h.db)).ID, 1)
	})
}

// Ported from Django: tests/fixtures_regress/tests.py::TestFixtures.test_close_connection_after_loaddata
//
// Test for ticket #7572 -- MySQL has a problem if the same connection is used
// to create tables, load data, and then query over that data. To compensate,
// we close the connection after running loaddata. This ensures that a new
// connection is opened when test queries are issued.
func TestFixturesCloseConnectionAfterLoaddata(t *testing.T) {
	eachApp(t, conf.Settings{}, func(t *testing.T, h *harness) {
		h.call("loaddata", "big-fixture.json", "-v", "0")
		articles := orm.Query[Article](h.db).Exclude("id", 9)
		want := []int64{1, 2, 3, 4, 5, 6, 7, 8}
		djangotest.AssertQuerySetEqual(t, articles, want, func(a Article) int64 { return a.ID })
		// Just for good measure, run the same query again. Under the
		// influence of ticket #7572, this will give a different result to
		// the previous call.
		djangotest.AssertQuerySetEqual(t, articles, want, func(a Article) int64 { return a.ID })
	})
}

// Ported from Django: tests/fixtures_regress/tests.py::TestFixtures.test_field_value_coerce
//
// Test for tickets #8298, #9942 - Field values should be coerced into the
// correct type by the deserializer, not as part of the database write.
func TestFixturesFieldValueCoerce(t *testing.T) {
	eachApp(t, conf.Settings{}, func(t *testing.T, h *harness) {
		var preSaveChecks [][2]string
		cancel := orm.OnPreSave(func(_ context.Context, a *Animal) error {
			preSaveChecks = append(preSaveChecks, [2]string{
				fmt.Sprintf("Count = %v (%T)", a.Count, a.Count),
				fmt.Sprintf("Weight = %v (%T)", a.Weight, a.Weight),
			})
			return nil
		})
		defer cancel()
		h.call("loaddata", "animal.xml", "-v", "0")
		djangotest.AssertEqual(t, preSaveChecks, [][2]string{{"Count = 42 (int)", "Weight = 1.2 (float64)"}})
	})
}

// Ported from Django: tests/fixtures_regress/tests.py::TestFixtures.test_dumpdata_uses_default_manager
//
// Regression for #11286 Dumpdata honors the default manager. Dump the current
// contents of the database as a JSON fixture.
func TestFixturesDumpdataUsesDefaultManager(t *testing.T) {
	eachApp(t, conf.Settings{}, func(t *testing.T, h *harness) {
		h.call("loaddata", "animal.xml", "-v", "0")
		h.call("loaddata", "sequence.json", "-v", "0")
		animal := &Animal{Name: "Platypus", LatinName: "Ornithorhynchus anatinus", Count: 2, Weight: 2.2}
		if err := specimens.Query(h.db).Create(context.Background(), animal); err != nil {
			t.Fatal(err)
		}

		out := h.call("dumpdata", "fixtures_regress.animal", "--format", "json")

		// Output order isn't guaranteed, so check for parts.
		animalsData := []map[string]any{
			{"pk": 1, "model": "fixtures_regress.animal", "fields": map[string]any{
				"count": 3, "weight": 1.2, "name": "Lion", "latin_name": "Panthera leo",
			}},
			{"pk": 10, "model": "fixtures_regress.animal", "fields": map[string]any{
				"count": 42, "weight": 1.2, "name": "Emu", "latin_name": "Dromaius novaehollandiae",
			}},
			{"pk": animal.ID, "model": "fixtures_regress.animal", "fields": map[string]any{
				"count": 2, "weight": 2.2, "name": "Platypus", "latin_name": "Ornithorhynchus anatinus",
			}},
		}
		var data []map[string]any
		if err := json.Unmarshal([]byte(out), &data); err != nil {
			t.Fatalf("dumpdata output %q: %v", out, err)
		}
		slices.SortFunc(data, func(a, b map[string]any) int {
			return int(a["pk"].(float64) - b["pk"].(float64))
		})
		sorted, err := json.Marshal(data)
		if err != nil {
			t.Fatal(err)
		}
		djangotest.AssertJSONEqual(t, string(sorted), animalsData)
	})
}

// Ported from Django: tests/fixtures_regress/tests.py::TestFixtures.test_proxy_model_included
//
// Regression for #11428 - Proxy models aren't included when you dumpdata.
func TestFixturesProxyModelIncluded(t *testing.T) {
	eachApp(t, conf.Settings{}, func(t *testing.T, h *harness) {
		// Create an instance of the concrete class.
		widget := &Widget{Name: "grommet"}
		if err := orm.Query[Widget](h.db).Create(context.Background(), widget); err != nil {
			t.Fatal(err)
		}
		out := h.call("dumpdata", "fixtures_regress.widget", "fixtures_regress.widgetproxy", "--format", "json")
		djangotest.AssertJSONEqual(t, out, json.RawMessage(fmt.Sprintf(
			`[{"pk": %d, "model": "fixtures_regress.widget", "fields": {"name": "grommet"}}]`, widget.ID)))
	})
}

// assertBookAndPerson checks the first book and the first person that the
// fixtures with forward references load.
func assertBookAndPerson(t *testing.T, db *orm.DB) {
	t.Helper()
	djangotest.AssertEqual(t, first(t, orm.Query[Book](db)).ID, 1)
	djangotest.AssertEqual(t, first(t, orm.Query[Person](db)).ID, 4)
}

// Ported from Django: tests/fixtures_regress/tests.py::TestFixtures.test_loaddata_works_when_fixture_has_forward_refs
//
// Forward references cause fixtures not to load in MySQL (InnoDB).
func TestFixturesLoaddataWorksWhenFixtureHasForwardRefs(t *testing.T) {
	eachApp(t, conf.Settings{}, func(t *testing.T, h *harness) {
		h.call("loaddata", "forward_ref.json", "-v", "0")
		assertBookAndPerson(t, h.db)
	})
}

// Ported from Django: tests/fixtures_regress/tests.py::TestFixtures.test_loaddata_raises_error_when_fixture_has_invalid_foreign_key
//
// Data with nonexistent child key references raises error.
func TestFixturesLoaddataRaisesErrorWhenFixtureHasInvalidForeignKey(t *testing.T) {
	eachApp(t, conf.Settings{}, func(t *testing.T, h *harness) {
		err := h.callErr("loaddata", "forward_ref_bad_data.json", "-v", "0")
		djangotest.AssertErrorIs(t, err, orm.ErrIntegrity)
		assertErrorContains(t, err, "Problem installing fixture")
	})
}

// Ported from Django: tests/fixtures_regress/tests.py::TestFixtures.test_loaddata_forward_refs_split_fixtures
//
// Regression for #17530 - should be able to cope with forward references when
// the fixtures are not in the same files or directories.
func TestFixturesLoaddataForwardRefsSplitFixtures(t *testing.T) {
	s := conf.Settings{FixtureDirs: []string{fixtures1Dir, fixtures2Dir}}
	eachApp(t, s, func(t *testing.T, h *harness) {
		h.call("loaddata", "forward_ref_1.json", "forward_ref_2.json", "-v", "0")
		assertBookAndPerson(t, h.db)
	})
}

// Ported from Django: tests/fixtures_regress/tests.py::TestFixtures.test_loaddata_no_fixture_specified
//
// Error is quickly reported when no fixtures is provided in the command line.
func TestFixturesLoaddataNoFixtureSpecified(t *testing.T) {
	eachApp(t, conf.Settings{}, func(t *testing.T, h *harness) {
		err := h.callErr("loaddata", "-v", "0")
		assertErrorContains(t, err, "No database fixture specified. Please provide the path of at least one fixture in the command line.")
	})
}

// Ported from Django: tests/fixtures_regress/tests.py::TestFixtures.test_ticket_20820
//
// Regression for ticket #20820 -- loaddata on a model that inherits from a
// model with a M2M shouldn't blow up.
func TestFixturesTicket20820(t *testing.T) {
	eachApp(t, conf.Settings{}, func(_ *testing.T, h *harness) {
		h.call("loaddata", "special-article.json", "-v", "0")
	})
}

// Ported from Django: tests/fixtures_regress/tests.py::TestFixtures.test_ticket_22421
//
// Regression for ticket #22421 -- loaddata on a model that inherits from a
// grand-parent model with a M2M but via an abstract parent shouldn't blow
// up.
func TestFixturesTicket22421(t *testing.T) {
	eachApp(t, conf.Settings{}, func(_ *testing.T, h *harness) {
		h.call("loaddata", "feature.json", "-v", "0")
	})
}

// Ported from Django: tests/fixtures_regress/tests.py::TestFixtures.test_loaddata_with_m2m_to_self
//
// Regression test for ticket #17946.
func TestFixturesLoaddataWithM2MToSelf(t *testing.T) {
	eachApp(t, conf.Settings{}, func(_ *testing.T, h *harness) {
		h.call("loaddata", "m2mtoself.json", "-v", "0")
	})
}

// Ported from Django: tests/fixtures_regress/tests.py::TestFixtures.test_fixture_dirs_with_duplicates
//
// settings.FIXTURE_DIRS cannot contain duplicates in order to avoid repeated
// fixture loading.
func TestFixturesFixtureDirsWithDuplicates(t *testing.T) {
	s := conf.Settings{FixtureDirs: []string{fixtures1Dir, fixtures1Dir}}
	eachApp(t, s, func(t *testing.T, h *harness) {
		err := h.callErr("loaddata", "absolute.json", "-v", "0")
		var ic *conf.ImproperlyConfigured
		if !errors.As(err, &ic) {
			t.Fatalf("error %v, want ImproperlyConfigured", err)
		}
		assertErrorContains(t, err, "settings.FIXTURE_DIRS contains duplicates.")
	})
}

// No Go counterpart: tests/fixtures_regress/tests.py::TestFixtures.test_fixture_dirs_with_default_fixture_path
// and tests/fixtures_regress/tests.py::TestFixtures.test_fixture_dirs_with_default_fixture_path_as_pathlib list the
// fixtures directory of an app in FIXTURE_DIRS. An app gives its fixtures as
// an fs.FS, which has no directory that FixtureDirs could repeat.

// Ported from Django: tests/fixtures_regress/tests.py::TestFixtures.test_loaddata_with_valid_fixture_dirs
func TestFixturesLoaddataWithValidFixtureDirs(t *testing.T) {
	s := conf.Settings{FixtureDirs: []string{fixtures1Dir, fixtures2Dir}}
	eachApp(t, s, func(_ *testing.T, h *harness) {
		h.call("loaddata", "absolute.json", "-v", "0")
	})
}

// FixtureDirs holds strings; Go has no counterpart of a pathlib.Path.
//
// Ported from Django: tests/fixtures_regress/tests.py::TestFixtures.test_fixtures_dir_pathlib
func TestFixturesFixturesDirPathlib(t *testing.T) {
	eachApp(t, conf.Settings{FixtureDirs: []string{fixtures1Dir}}, func(t *testing.T, h *harness) {
		h.call("loaddata", "inner/absolute.json", "-v", "0")
		djangotest.AssertQuerySetEqual(t, orm.Query[Absolute](h.db), []int64{1},
			func(a Absolute) int64 { return a.ID })
	})
}

// Ported from Django: tests/fixtures_regress/tests.py::NaturalKeyFixtureTests.test_nk_deserialize
//
// Test for ticket #13030 - Python based parser version natural keys
// deserialize with fk to inheriting model.
func TestNaturalKeyFixtureNKDeserialize(t *testing.T) {
	eachApp(t, conf.Settings{}, func(t *testing.T, h *harness) {
		ctx := context.Background()
		h.call("loaddata", "model-inheritance.json", "-v", "0")
		h.call("loaddata", "nk-inheritance.json", "-v", "0")
		child, err := orm.Query[NKChild](h.db).Get(ctx, "pk", 1)
		if err != nil {
			t.Fatal(err)
		}
		djangotest.AssertEqual(t, child.Data, "apple")
		assertNKFkData(t, h.db, 1, "apple")
	})
}

// assertNKFkData checks the data of the child that the RefToNKChild of pk
// refers to.
func assertNKFkData(t *testing.T, db *orm.DB, pk int64, want string) {
	t.Helper()
	ctx := context.Background()
	ref, err := orm.Query[RefToNKChild](db).Get(ctx, "pk", pk)
	if err != nil {
		t.Fatal(err)
	}
	child, err := ref.NkFk.Fetch(ctx, db)
	if err != nil {
		t.Fatal(err)
	}
	djangotest.AssertEqual(t, child.Data, want)
}

// Ported from Django: tests/fixtures_regress/tests.py::NaturalKeyFixtureTests.test_nk_deserialize_xml
//
// Test for ticket #13030 - XML version natural keys deserialize with fk to
// inheriting model.
func TestNaturalKeyFixtureNKDeserializeXML(t *testing.T) {
	eachApp(t, conf.Settings{}, func(t *testing.T, h *harness) {
		ctx := context.Background()
		h.call("loaddata", "model-inheritance.json", "-v", "0")
		h.call("loaddata", "nk-inheritance.json", "-v", "0")
		h.call("loaddata", "nk-inheritance2.xml", "-v", "0")
		child, err := orm.Query[NKChild](h.db).Get(ctx, "pk", 2)
		if err != nil {
			t.Fatal(err)
		}
		djangotest.AssertEqual(t, child.Data, "banana")
		assertNKFkData(t, h.db, 2, "apple")
	})
}

// Ported from Django: tests/fixtures_regress/tests.py::NaturalKeyFixtureTests.test_nk_on_serialize
//
// Natural key requirements are taken into account when serializing models.
func TestNaturalKeyFixtureNKOnSerialize(t *testing.T) {
	eachApp(t, conf.Settings{}, func(t *testing.T, h *harness) {
		h.call("loaddata", "forward_ref_lookup.json", "-v", "0")
		out := h.call("dumpdata", "fixtures_regress.book", "fixtures_regress.person", "fixtures_regress.store",
			"-v", "0", "--format", "json", "--natural-foreign", "--natural-primary")
		djangotest.AssertJSONEqual(t, out, json.RawMessage(`
			[{"fields": {"main": null, "name": "Amazon"},
			"model": "fixtures_regress.store"},
			{"fields": {"main": null, "name": "Borders"},
			"model": "fixtures_regress.store"},
			{"fields": {"name": "Neal Stephenson"}, "model": "fixtures_regress.person"},
			{"pk": 1, "model": "fixtures_regress.book",
			"fields": {"stores": [["Amazon"], ["Borders"]],
			"name": "Cryptonomicon", "author": ["Neal Stephenson"]}}]`))
	})
}

// sortDependencies runs serializers.SortDependencies on the models of the
// app fixtures_regress and returns the names of the sorted models.
func sortDependencies(t *testing.T, models ...any) ([]string, error) {
	t.Helper()
	reg := djangotest.NewRegistry(t, contenttypes.App{}, auth.App{}, fixturesRegressApp{})
	list := make([]*orm.Model, len(models))
	for i, v := range models {
		m, ok := reg.ModelOf(v)
		if !ok {
			t.Fatalf("no model for %T", v)
		}
		list[i] = m
	}
	sorted, err := serializers.SortDependencies(reg, list)
	names := make([]string, len(sorted))
	for i, m := range sorted {
		names[i] = m.Name()
	}
	return names, err
}

// assertSortedDeps checks that the models sort to the names of want.
func assertSortedDeps(t *testing.T, want []string, models ...any) {
	t.Helper()
	got, err := sortDependencies(t, models...)
	if err != nil {
		t.Fatal(err)
	}
	djangotest.AssertEqual(t, got, want)
}

// assertSortDepsError checks that the models do not sort and that the
// error is msg.
func assertSortDepsError(t *testing.T, msg string, models ...any) {
	t.Helper()
	_, err := sortDependencies(t, models...)
	var se *serializers.SerializationError
	if !errors.As(err, &se) {
		t.Fatalf("error %v, want a SerializationError", err)
	}
	djangotest.AssertEqual(t, err.Error(), msg)
}

// Ported from Django: tests/fixtures_regress/tests.py::NaturalKeyFixtureTests.test_dependency_sorting
//
// It doesn't matter what order you mention the models, Store *must* be
// serialized before then Person, and both must be serialized before Book.
func TestNaturalKeyFixtureDependencySorting(t *testing.T) {
	assertSortedDeps(t, []string{"Store", "Person", "Book"}, &Book{}, &Person{}, &Store{})
}

// Ported from Django: tests/fixtures_regress/tests.py::NaturalKeyFixtureTests.test_dependency_sorting_2
func TestNaturalKeyFixtureDependencySorting2(t *testing.T) {
	assertSortedDeps(t, []string{"Store", "Person", "Book"}, &Book{}, &Store{}, &Person{})
}

// Ported from Django: tests/fixtures_regress/tests.py::NaturalKeyFixtureTests.test_dependency_sorting_3
func TestNaturalKeyFixtureDependencySorting3(t *testing.T) {
	assertSortedDeps(t, []string{"Store", "Person", "Book"}, &Store{}, &Book{}, &Person{})
}

// Ported from Django: tests/fixtures_regress/tests.py::NaturalKeyFixtureTests.test_dependency_sorting_4
func TestNaturalKeyFixtureDependencySorting4(t *testing.T) {
	assertSortedDeps(t, []string{"Store", "Person", "Book"}, &Store{}, &Person{}, &Book{})
}

// Ported from Django: tests/fixtures_regress/tests.py::NaturalKeyFixtureTests.test_dependency_sorting_5
func TestNaturalKeyFixtureDependencySorting5(t *testing.T) {
	assertSortedDeps(t, []string{"Store", "Person", "Book"}, &Person{}, &Book{}, &Store{})
}

// Ported from Django: tests/fixtures_regress/tests.py::NaturalKeyFixtureTests.test_dependency_sorting_6
func TestNaturalKeyFixtureDependencySorting6(t *testing.T) {
	assertSortedDeps(t, []string{"Store", "Person", "Book"}, &Person{}, &Store{}, &Book{})
}

// Ported from Django: tests/fixtures_regress/tests.py::NaturalKeyFixtureTests.test_dependency_sorting_dangling
func TestNaturalKeyFixtureDependencySortingDangling(t *testing.T) {
	assertSortedDeps(t, []string{"Circle1", "Store", "Person", "Book"}, &Person{}, &Circle1{}, &Store{}, &Book{})
}

// Ported from Django: tests/fixtures_regress/tests.py::NaturalKeyFixtureTests.test_dependency_sorting_tight_circular
func TestNaturalKeyFixtureDependencySortingTightCircular(t *testing.T) {
	assertSortDepsError(t,
		"Can't resolve dependencies for fixtures_regress.Circle1, fixtures_regress.Circle2 in serialized app list.",
		&Person{}, &Circle2{}, &Circle1{}, &Store{}, &Book{})
}

// Ported from Django: tests/fixtures_regress/tests.py::NaturalKeyFixtureTests.test_dependency_sorting_tight_circular_2
func TestNaturalKeyFixtureDependencySortingTightCircular2(t *testing.T) {
	assertSortDepsError(t,
		"Can't resolve dependencies for fixtures_regress.Circle1, fixtures_regress.Circle2 in serialized app list.",
		&Circle1{}, &Book{}, &Circle2{})
}

// Ported from Django: tests/fixtures_regress/tests.py::NaturalKeyFixtureTests.test_dependency_self_referential
func TestNaturalKeyFixtureDependencySelfReferential(t *testing.T) {
	assertSortDepsError(t,
		"Can't resolve dependencies for fixtures_regress.Circle3 in serialized app list.",
		&Book{}, &Circle3{})
}

// Ported from Django: tests/fixtures_regress/tests.py::NaturalKeyFixtureTests.test_dependency_sorting_long
func TestNaturalKeyFixtureDependencySortingLong(t *testing.T) {
	assertSortDepsError(t,
		"Can't resolve dependencies for fixtures_regress.Circle1, fixtures_regress.Circle2, "+
			"fixtures_regress.Circle3 in serialized app list.",
		&Person{}, &Circle2{}, &Circle1{}, &Circle3{}, &Store{}, &Book{})
}

// Ported from Django: tests/fixtures_regress/tests.py::NaturalKeyFixtureTests.test_dependency_sorting_normal
func TestNaturalKeyFixtureDependencySortingNormal(t *testing.T) {
	assertSortedDeps(t, []string{"Person", "Book", "ExternalDependency"}, &Person{}, &ExternalDependency{}, &Book{})
}

// Ported from Django: tests/fixtures_regress/tests.py::NaturalKeyFixtureTests.test_normal_pk
//
// Normal primary keys work on a model with natural key capabilities.
func TestNaturalKeyFixtureNormalPK(t *testing.T) {
	eachApp(t, conf.Settings{}, func(t *testing.T, h *harness) {
		ctx := context.Background()
		h.call("loaddata", "non_natural_1.json", "-v", "0")
		h.call("loaddata", "forward_ref_lookup.json", "-v", "0")
		h.call("loaddata", "non_natural_2.xml", "-v", "0")
		books, err := orm.Query[Book](h.db).All(ctx)
		if err != nil {
			t.Fatal(err)
		}
		reprs := make([]string, len(books))
		for i := range books {
			if reprs[i], err = books[i].repr(ctx, h.db); err != nil {
				t.Fatal(err)
			}
		}
		djangotest.AssertEqual(t, reprs, []string{
			"<Book: Cryptonomicon by Neal Stephenson (available at Amazon, Borders)>",
			"<Book: Ender's Game by Orson Scott Card (available at Collins Bookstore)>",
			"<Book: Permutation City by Greg Egan (available at Angus and Robertson)>",
		})
	})
}

// The databases default and other are SQLite databases in memory, as in the
// multiple database tests of the djangogo package.
//
// Ported from Django: tests/fixtures_regress/tests.py::NaturalKeyFixtureOnOtherDatabaseTests.test_natural_key_dependencies
//
// Natural keys with foreign keys in dependencies works in a multiple database
// setup.
func TestNaturalKeyFixtureOnOtherDatabaseNaturalKeyDependencies(t *testing.T) {
	ctx := context.Background()
	s := conf.Settings{
		SecretKey: "k",
		Databases: map[string]conf.Database{
			"default": {Driver: "sqlite", DSN: "file:" + t.Name() + "?mode=memory&cache=shared"},
			"other":   {Driver: "sqlite", DSN: "file:" + t.Name() + "_other?mode=memory&cache=shared"},
		},
	}
	prev := auth.CurrentConfig()
	t.Cleanup(func() { auth.Configure(prev) })
	app, err := djangogo.New(s, appConfigs()...)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = app.Close() })
	app.Out = &bytes.Buffer{}
	app.Err = app.Out
	other := app.Database("other")
	if err := other.CreateTables(ctx, app.Models.Models()...); err != nil {
		t.Fatal(err)
	}

	if err := app.Execute([]string{"loaddata", "nk_with_foreign_key.json", "--database", "other", "-v", "0"}); err != nil {
		t.Fatal(err)
	}
	obj, err := orm.Query[NaturalKeyWithFKDependency](other).Get(ctx)
	if err != nil {
		t.Fatal(err)
	}
	djangotest.AssertEqual(t, obj.Name, "The Lord of the Rings")
	author, err := obj.Author.Fetch(ctx, other)
	if err != nil {
		t.Fatal(err)
	}
	djangotest.AssertEqual(t, author.Name, "J.R.R. Tolkien")
}

// Ported from Django: tests/fixtures_regress/tests.py::M2MNaturalKeyFixtureTests.test_dependency_sorting_m2m_simple
//
// M2M relations without explicit through models SHOULD count as dependencies.
//
// Regression test for bugs that could be caused by flawed fixes to #14226,
// namely if M2M checks are removed from sort_dependencies altogether.
func TestM2MNaturalKeyFixtureDependencySortingM2MSimple(t *testing.T) {
	assertSortedDeps(t, []string{"M2MSimpleB", "M2MSimpleA"}, &M2MSimpleA{}, &M2MSimpleB{})
}

// Ported from Django: tests/fixtures_regress/tests.py::M2MNaturalKeyFixtureTests.test_dependency_sorting_m2m_simple_circular
//
// Resolving circular M2M relations without explicit through models should
// fail loudly.
func TestM2MNaturalKeyFixtureDependencySortingM2MSimpleCircular(t *testing.T) {
	assertSortDepsError(t,
		"Can't resolve dependencies for fixtures_regress.M2MSimpleCircularA, "+
			"fixtures_regress.M2MSimpleCircularB in serialized app list.",
		&M2MSimpleCircularA{}, &M2MSimpleCircularB{})
}

// Ported from Django: tests/fixtures_regress/tests.py::M2MNaturalKeyFixtureTests.test_dependency_sorting_m2m_complex
//
// M2M relations with explicit through models should NOT count as
// dependencies. The through model itself will have dependencies, though.
func TestM2MNaturalKeyFixtureDependencySortingM2MComplex(t *testing.T) {
	sorted, err := sortDependencies(t, &M2MComplexA{}, &M2MComplexB{}, &M2MThroughAB{})
	if err != nil {
		t.Fatal(err)
	}
	// Order between M2MComplexA and M2MComplexB doesn't matter. The through
	// model has dependencies to them though, so it should come last.
	djangotest.AssertEqual(t, sorted[len(sorted)-1], "M2MThroughAB")
}

// Ported from Django: tests/fixtures_regress/tests.py::M2MNaturalKeyFixtureTests.test_dependency_sorting_m2m_complex_circular_1
//
// Circular M2M relations with explicit through models should be
// serializable.
func TestM2MNaturalKeyFixtureDependencySortingM2MComplexCircular1(t *testing.T) {
	sorted, err := sortDependencies(t,
		&M2MComplexCircular1A{}, &M2MComplexCircular1B{}, &M2MComplexCircular1C{},
		&M2MCircular1ThroughAB{}, &M2MCircular1ThroughBC{}, &M2MCircular1ThroughCA{})
	if err != nil {
		t.Fatal(err)
	}
	// The dependency sorting should not result in an error, and the through
	// model should have dependencies to the other models and as such come
	// last in the list.
	djangotest.AssertEqual(t, sorted[:3], []string{"M2MComplexCircular1A", "M2MComplexCircular1B", "M2MComplexCircular1C"})
	djangotest.AssertEqual(t, sorted[3:], []string{"M2MCircular1ThroughAB", "M2MCircular1ThroughBC", "M2MCircular1ThroughCA"})
}

// Ported from Django: tests/fixtures_regress/tests.py::M2MNaturalKeyFixtureTests.test_dependency_sorting_m2m_complex_circular_2
//
// Circular M2M relations with explicit through models should be serializable
// This test tests the circularity with explicit natural_key.dependencies.
func TestM2MNaturalKeyFixtureDependencySortingM2MComplexCircular2(t *testing.T) {
	sorted, err := sortDependencies(t, &M2MComplexCircular2A{}, &M2MComplexCircular2B{}, &M2MCircular2ThroughAB{})
	if err != nil {
		t.Fatal(err)
	}
	djangotest.AssertEqual(t, sorted[:2], []string{"M2MComplexCircular2A", "M2MComplexCircular2B"})
	djangotest.AssertEqual(t, sorted[2:], []string{"M2MCircular2ThroughAB"})
}

// Ported from Django: tests/fixtures_regress/tests.py::M2MNaturalKeyFixtureTests.test_dump_and_load_m2m_simple
//
// Test serializing and deserializing back models with simple M2M relations.
func TestM2MNaturalKeyFixtureDumpAndLoadM2MSimple(t *testing.T) {
	eachApp(t, conf.Settings{}, func(t *testing.T, h *harness) {
		ctx := context.Background()
		a := &M2MSimpleA{BaseNKModel: BaseNKModel{Data: "a"}}
		if err := orm.Query[M2MSimpleA](h.db).Create(ctx, a); err != nil {
			t.Fatal(err)
		}
		b1 := &M2MSimpleB{BaseNKModel: BaseNKModel{Data: "b1"}}
		b2 := &M2MSimpleB{BaseNKModel: BaseNKModel{Data: "b2"}}
		for _, b := range []*M2MSimpleB{b1, b2} {
			if err := orm.Query[M2MSimpleB](h.db).Create(ctx, b); err != nil {
				t.Fatal(err)
			}
		}
		bSet := orm.Many[M2MSimpleB](h.db, a, "b_set")
		if err := bSet.Add(ctx, b1); err != nil {
			t.Fatal(err)
		}
		if err := bSet.Add(ctx, b2); err != nil {
			t.Fatal(err)
		}

		out := h.call("dumpdata", "fixtures_regress.M2MSimpleA", "fixtures_regress.M2MSimpleB", "--natural-foreign")

		if _, err := orm.Query[M2MSimpleA](h.db).Delete(ctx); err != nil {
			t.Fatal(err)
		}
		if _, err := orm.Query[M2MSimpleB](h.db).Delete(ctx); err != nil {
			t.Fatal(err)
		}

		for obj, err := range serializers.Deserialize(ctx, h.db, "json", strings.NewReader(out)) {
			if err != nil {
				t.Fatal(err)
			}
			if err := obj.Save(ctx, h.db); err != nil {
				t.Fatal(err)
			}
		}

		got, err := (&M2MSimpleA{}).GetByNaturalKey(ctx, h.db, "a")
		if err != nil {
			t.Fatal(err)
		}
		newA := got.(*M2MSimpleA)
		djangotest.AssertQuerySetEqual(t, orm.Many[M2MSimpleB](h.db, newA, "b_set").QuerySet(),
			[]int64{b1.ID, b2.ID}, func(b M2MSimpleB) int64 { return b.ID }, djangotest.Unordered())
	})
}

// Ported from Django: tests/fixtures_regress/tests.py::TestTicket11101.test_ticket_11101
//
// Fixtures can be rolled back (ticket #11101).
func TestTicket11101(t *testing.T) {
	eachApp(t, conf.Settings{}, func(t *testing.T, h *harness) {
		errRollback := errors.New("roll back")
		err := h.db.Atomic(context.Background(), func(ctx context.Context) error {
			if err := h.app.ExecuteContext(ctx, []string{"loaddata", "thingy.json", "-v", "0"}); err != nil {
				return err
			}
			n, err := orm.Query[Thingy](h.db).Count(ctx)
			if err != nil {
				return err
			}
			djangotest.AssertEqual(t, n, 1)
			return errRollback
		})
		djangotest.AssertErrorIs(t, err, errRollback)
		djangotest.AssertEqual(t, count[Thingy](t, h.db), 0)
	})
}

// Django loads the fixture from a path relative to the working directory,
// with "/" as the separator; the test runs from the directory of the
// package, so the path starts at testdata.
//
// Ported from Django: tests/fixtures_regress/tests.py::TestLoadFixtureFromOtherAppDirectory.test_fixtures_loaded
//
// #23612 -- fixtures path should be normalized to allow referencing relative
// paths on Windows.
func TestLoadFixtureFromOtherAppDirectoryFixturesLoaded(t *testing.T) {
	eachApp(t, conf.Settings{}, func(t *testing.T, h *harness) {
		h.call("loaddata", "testdata/fixtures/absolute.json", "-v", "0")
		if n := count[Absolute](t, h.db); n <= 0 {
			t.Errorf("Fixtures not loaded properly: count %d", n)
		}
	})
}
