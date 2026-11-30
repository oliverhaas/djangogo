package orm_test

import (
	"context"
	"math"
	"slices"
	"testing"
	"time"

	"github.com/oliverhaas/djangogo/djangotest"
	"github.com/oliverhaas/djangogo/orm"
)

// Models ported from Django's tests/field_defaults/models.py.

// fdArticle is tests/field_defaults/models.py::Article.
type fdArticle struct {
	ID       int64
	Headline string `orm:"max_length=100;default=Default headline"`
	PubDate  time.Time
}

// Meta sets the default of pub_date to the current time, Django's
// default=datetime.now.
func (fdArticle) Meta() orm.Meta {
	return orm.Meta{DefaultFunc: map[string]orm.ValueFunc{
		"pub_date": func(context.Context) (any, error) { return time.Now(), nil },
	}}
}

// fdDBArticle is tests/field_defaults/models.py::DBArticle.
type fdDBArticle struct {
	ID       int64
	Headline string `orm:"max_length=100;db_default=Default headline"`
	PubDate  time.Time
	Cost     orm.Decimal `orm:"max_digits=3;decimal_places=2;db_default=3.33"`
}

// Meta sets the database default of pub_date, Django's db_default=Now().
func (fdDBArticle) Meta() orm.Meta {
	return orm.Meta{DBDefault: map[string]orm.Expr{"pub_date": orm.Now()}}
}

// fdDBDefaults is tests/field_defaults/models.py::DBDefaults.
type fdDBDefaults struct {
	ID   int64
	Both int      `orm:"default=1;db_default=2"`
	Null *float64 `orm:"null;db_default=1.1"`
}

// fdDBDefaultsFunction is tests/field_defaults/models.py::DBDefaultsFunction.
type fdDBDefaultsFunction struct {
	ID                   int64
	Number               float64
	Year                 int
	Added                float64
	MultipleSubfunctions float64
	CaseWhen             int
}

// Meta sets the database defaults, which are expressions.
func (fdDBDefaultsFunction) Meta() orm.Meta {
	return orm.Meta{DBDefault: map[string]orm.Expr{
		"number":                orm.Pi(),
		"year":                  orm.ExtractYear(orm.Now()),
		"added":                 orm.Pi().Add(4.5),
		"multiple_subfunctions": orm.Coalesce(4.5, orm.Pi()),
		"case_when": orm.Case(orm.When{Cond: orm.Q(orm.GreaterThan(2, 1)), Then: 3}).
			Default(4),
	}}
}

// fdDBDefaultsPK is tests/field_defaults/models.py::DBDefaultsPK.
type fdDBDefaultsPK struct {
	LanguageCode string `orm:"pk;max_length=2;db_default=en"`
}

// fdDBDefaultsFK is tests/field_defaults/models.py::DBDefaultsFK.
type fdDBDefaultsFK struct {
	ID           int64
	LanguageCode orm.FK[fdDBDefaultsPK] `orm:"on_delete=cascade;db_default=fr"`
}

// fieldDefaultsModels is the registry of the ported field_defaults tests.
func fieldDefaultsModels() []any {
	return []any{djangotest.App("field_defaults",
		&fdArticle{}, &fdDBArticle{}, &fdDBDefaults{}, &fdDBDefaultsFunction{},
		&fdDBDefaultsPK{}, &fdDBDefaultsFK{},
	)}
}

// Ported from Django: tests/field_defaults/tests.py::DefaultTests.test_field_defaults
func TestFieldDefaultsFieldDefaults(t *testing.T) {
	djangotest.EachDB(t, fieldDefaultsModels(), func(t *testing.T, db *orm.DB) {
		ctx := context.Background()
		a := &fdArticle{}
		now := time.Now()
		if err := orm.Query[fdArticle](db).Create(ctx, a); err != nil {
			t.Fatalf("Create: %v", err)
		}
		if a.ID == 0 {
			t.Fatalf("ID = 0, want the primary key of the saved row")
		}
		djangotest.AssertEqual(t, a.Headline, "Default headline")
		if d := a.PubDate.Sub(now); d < 0 || d > 5*time.Second {
			t.Errorf("PubDate = %v, want within 5s after %v", a.PubDate, now)
		}
		got := mustGet(t, orm.Query[fdArticle](db), "pk", a.ID)
		if d := got.PubDate.Sub(a.PubDate); d < -time.Millisecond || d > time.Millisecond {
			t.Errorf("stored PubDate = %v, want %v", got.PubDate, a.PubDate)
		}
	})
}

// assertDBArticleDefaults checks that a holds the database defaults of
// fdDBArticle.
func assertDBArticleDefaults(t *testing.T, a *fdDBArticle) {
	t.Helper()
	if a.ID == 0 {
		t.Fatalf("ID = 0, want the primary key of the saved row")
	}
	djangotest.AssertEqual(t, a.Headline, "Default headline")
	if a.PubDate.IsZero() {
		t.Errorf("PubDate is zero, want the time of the insert")
	}
	djangotest.AssertEqual(t, a.Cost.String(), "3.33")
}

// Ported from Django: tests/field_defaults/tests.py::DefaultTests.test_field_db_defaults_returning
func TestFieldDefaultsFieldDBDefaultsReturning(t *testing.T) {
	djangotest.EachDB(t, fieldDefaultsModels(), func(t *testing.T, db *orm.DB) {
		a := &fdDBArticle{}
		must(t, orm.Query[fdDBArticle](db).Save(context.Background(), a))
		// Both databases return the defaults from the INSERT, so reading
		// them runs no query; a struct field never does.
		assertDBArticleDefaults(t, a)
	})
}

// Ported from Django: tests/field_defaults/tests.py::DefaultTests.test_field_db_defaults_refresh
func TestFieldDefaultsFieldDBDefaultsRefresh(t *testing.T) {
	djangotest.EachDB(t, fieldDefaultsModels(), func(t *testing.T, db *orm.DB) {
		a := &fdDBArticle{}
		must(t, orm.Query[fdDBArticle](db).Save(context.Background(), a))
		assertDBArticleDefaults(t, a)
	})
}

// Ported from Django: tests/field_defaults/tests.py::DefaultTests.test_null_db_default
//
// Go: the second half, create(null=None), is not ported. A nil pointer is
// the zero value, which stands for "not set", so it gets the database
// default.
func TestFieldDefaultsNullDBDefault(t *testing.T) {
	djangotest.EachDB(t, fieldDefaultsModels(), func(t *testing.T, db *orm.DB) {
		obj1 := create(t, db, &fdDBDefaults{})
		if obj1.Null == nil || *obj1.Null != 1.1 {
			t.Errorf("Null = %v, want 1.1", obj1.Null)
		}
	})
}

// Ported from Django: tests/field_defaults/tests.py::DefaultTests.test_db_default_function
func TestFieldDefaultsDBDefaultFunction(t *testing.T) {
	djangotest.EachDB(t, fieldDefaultsModels(), func(t *testing.T, db *orm.DB) {
		m := create(t, db, &fdDBDefaultsFunction{})
		assertAlmostEqual(t, m.Number, math.Pi)
		djangotest.AssertEqual(t, m.Year, time.Now().UTC().Year())
		assertAlmostEqual(t, m.Added, math.Pi+4.5)
		djangotest.AssertEqual(t, m.MultipleSubfunctions, 4.5)
	})
}

// assertAlmostEqual checks that got equals want to seven decimal places,
// Python's assertAlmostEqual.
func assertAlmostEqual(t *testing.T, got, want float64) {
	t.Helper()
	if math.Round((got-want)*1e7) != 0 {
		t.Errorf("got %v, want almost %v", got, want)
	}
}

// Ported from Django: tests/field_defaults/tests.py::DefaultTests.test_both_default
func TestFieldDefaultsBothDefault(t *testing.T) {
	djangotest.EachDB(t, fieldDefaultsModels(), func(t *testing.T, db *orm.DB) {
		ctx := context.Background()
		// Django's insert_test_table_with_defaults.
		insert := `INSERT INTO "field_defaults_fddbdefaults" DEFAULT VALUES`
		if db.Dialect().Name() == "sqlite" {
			insert = `INSERT INTO "field_defaults_fddbdefaults" ("null") VALUES (1)`
		}
		if _, err := db.SQL().ExecContext(ctx, insert); err != nil {
			t.Fatal(err)
		}
		obj1 := mustGet(t, orm.Query[fdDBDefaults](db))
		djangotest.AssertEqual(t, obj1.Both, 2)

		obj2 := create(t, db, &fdDBDefaults{})
		djangotest.AssertEqual(t, obj2.Both, 1)
	})
}

// Ported from Django: tests/field_defaults/tests.py::DefaultTests.test_pk_db_default
func TestFieldDefaultsPKDBDefault(t *testing.T) {
	djangotest.EachDB(t, fieldDefaultsModels(), func(t *testing.T, db *orm.DB) {
		obj1 := create(t, db, &fdDBDefaultsPK{})
		djangotest.AssertEqual(t, obj1.LanguageCode, "en")

		obj2 := create(t, db, &fdDBDefaultsPK{LanguageCode: "de"})
		djangotest.AssertEqual(t, obj2.LanguageCode, "de")
	})
}

// Ported from Django: tests/field_defaults/tests.py::DefaultTests.test_foreign_key_db_default
func TestFieldDefaultsForeignKeyDBDefault(t *testing.T) {
	djangotest.EachDB(t, fieldDefaultsModels(), func(t *testing.T, db *orm.DB) {
		parent1 := create(t, db, &fdDBDefaultsPK{LanguageCode: "fr"})
		child1 := create(t, db, &fdDBDefaultsFK{})
		djangotest.AssertEqual(t, child1.LanguageCode.Key(), any(parent1.LanguageCode))

		parent2 := create(t, db, &fdDBDefaultsPK{})
		child2 := create(t, db, &fdDBDefaultsFK{LanguageCode: fkOf(parent2)})
		djangotest.AssertEqual(t, child2.LanguageCode.Key(), any(parent2.LanguageCode))
	})
}

// Ported from Django: tests/field_defaults/tests.py::DefaultTests.test_case_when_db_default_returning
//
// Go: both databases return the defaults from the INSERT, so reading
// case_when runs no query; a struct field never does.
func TestFieldDefaultsCaseWhenDBDefaultReturning(t *testing.T) {
	djangotest.EachDB(t, fieldDefaultsModels(), func(t *testing.T, db *orm.DB) {
		m := create(t, db, &fdDBDefaultsFunction{})
		djangotest.AssertEqual(t, m.CaseWhen, 3)
	})
}

// Ported from Django: tests/field_defaults/tests.py::DefaultTests.test_case_when_db_default_no_returning
func TestFieldDefaultsCaseWhenDBDefaultNoReturning(t *testing.T) {
	djangotest.EachDB(t, fieldDefaultsModels(), func(t *testing.T, db *orm.DB) {
		m := create(t, db, &fdDBDefaultsFunction{})
		must(t, orm.Query[fdDBDefaultsFunction](db).RefreshFromDB(context.Background(), m))
		djangotest.AssertEqual(t, m.CaseWhen, 3)
	})
}

// dbArticleHeadlines returns the headlines of the fdDBArticle rows.
func dbArticleHeadlines(t *testing.T, db *orm.DB) []string {
	t.Helper()
	values, err := orm.Query[fdDBArticle](db).OrderBy("id").ValuesList("headline").Flat(context.Background())
	if err != nil {
		t.Fatal(err)
	}
	out := make([]string, len(values))
	for i, v := range values {
		out[i], _ = v.(string)
	}
	return out
}

// Ported from Django: tests/field_defaults/tests.py::DefaultTests.test_bulk_create_all_db_defaults
func TestFieldDefaultsBulkCreateAllDBDefaults(t *testing.T) {
	djangotest.EachDB(t, fieldDefaultsModels(), func(t *testing.T, db *orm.DB) {
		articles := []*fdDBArticle{{}, {}}
		must(t, orm.Query[fdDBArticle](db).BulkCreate(context.Background(), articles))
		djangotest.AssertEqual(t, dbArticleHeadlines(t, db), []string{"Default headline", "Default headline"})
	})
}

// Ported from Django: tests/field_defaults/tests.py::DefaultTests.test_bulk_create_all_db_defaults_one_field
func TestFieldDefaultsBulkCreateAllDBDefaultsOneField(t *testing.T) {
	djangotest.EachDB(t, fieldDefaultsModels(), func(t *testing.T, db *orm.DB) {
		pubDate := time.Now().UTC().Truncate(time.Microsecond)
		articles := []*fdDBArticle{{PubDate: pubDate}, {PubDate: pubDate}}
		must(t, orm.Query[fdDBArticle](db).BulkCreate(context.Background(), articles))
		rows, err := orm.Query[fdDBArticle](db).OrderBy("id").All(context.Background())
		if err != nil {
			t.Fatal(err)
		}
		if len(rows) != 2 {
			t.Fatalf("got %d rows, want 2", len(rows))
		}
		for _, r := range rows {
			djangotest.AssertEqual(t, r.Headline, "Default headline")
			if !r.PubDate.Equal(pubDate) {
				t.Errorf("PubDate = %v, want %v", r.PubDate, pubDate)
			}
			djangotest.AssertEqual(t, r.Cost.String(), "3.33")
		}
	})
}

// Ported from Django: tests/field_defaults/tests.py::DefaultTests.test_bulk_create_mixed_db_defaults
func TestFieldDefaultsBulkCreateMixedDBDefaults(t *testing.T) {
	djangotest.EachDB(t, fieldDefaultsModels(), func(t *testing.T, db *orm.DB) {
		articles := []*fdDBArticle{{}, {Headline: "Something else"}}
		must(t, orm.Query[fdDBArticle](db).BulkCreate(context.Background(), articles))
		headlines := dbArticleHeadlines(t, db)
		slices.Sort(headlines)
		djangotest.AssertEqual(t, headlines, []string{"Default headline", "Something else"})
	})
}

// Ported from Django: tests/field_defaults/tests.py::DefaultTests.test_bulk_create_mixed_db_defaults_function
func TestFieldDefaultsBulkCreateMixedDBDefaultsFunction(t *testing.T) {
	djangotest.EachDB(t, fieldDefaultsModels(), func(t *testing.T, db *orm.DB) {
		instances := []*fdDBDefaultsFunction{{}, {Year: 2000}}
		must(t, orm.Query[fdDBDefaultsFunction](db).BulkCreate(context.Background(), instances))
		years, err := orm.Query[fdDBDefaultsFunction](db).OrderBy("year").ValuesList("year").Flat(context.Background())
		if err != nil {
			t.Fatal(err)
		}
		djangotest.AssertEqual(t, years, []any{int64(2000), int64(time.Now().UTC().Year())})
	})
}

// Ported from Django: tests/field_defaults/tests.py::DefaultTests.test_full_clean
//
// Go: the last part, a headline of "" that fails validation, is not
// ported. The empty string is the zero value, which stands for "not set",
// so the database default applies and FullClean skips the field.
func TestFieldDefaultsFullClean(t *testing.T) {
	djangotest.EachDB(t, fieldDefaultsModels(), func(t *testing.T, db *orm.DB) {
		ctx := context.Background()
		m, ok := db.Registry().ModelOf(&fdDBArticle{})
		if !ok {
			t.Fatal("fdDBArticle is not registered")
		}
		qs := orm.Query[fdDBArticle](db)

		obj := &fdDBArticle{}
		must(t, m.FullClean(ctx, db, obj))
		must(t, qs.Save(ctx, obj))
		got := mustGet(t, qs, "pk", obj.ID)
		djangotest.AssertEqual(t, got.Headline, "Default headline")

		obj = &fdDBArticle{Headline: "Other title"}
		must(t, m.FullClean(ctx, db, obj))
		must(t, qs.Save(ctx, obj))
		got = mustGet(t, qs, "pk", obj.ID)
		djangotest.AssertEqual(t, got.Headline, "Other title")
	})
}

// Ported from Django: tests/field_defaults/tests.py::AllowedDefaultTests.test_allowed
//
// Go: Func("MAX", ...) stands for the Func subclass Max of the test.
// ExpressionList has no Go counterpart.
func TestFieldDefaultsAllowed(t *testing.T) {
	tests := map[string]orm.Expr{
		"Value(10)":                   orm.Value(10),
		"Max(1, 2)":                   orm.Func("MAX", 1, 2),
		"RawSQL(Now())":               orm.RawSQL("Now()"),
		"Value(10) + Value(7)":        orm.Value(10).Add(orm.Value(7)),
		"ExpressionWrapper(Value(1))": orm.ExpressionWrapper(orm.Value(1), orm.Field{Kind: orm.KindFloat}),
		"Case(When(GreaterThan(2, 1)))": orm.Case(orm.When{Cond: orm.Q(orm.GreaterThan(2, 1)), Then: 3}).
			Default(4),
	}
	for name, e := range tests {
		t.Run(name, func(t *testing.T) {
			if !e.AllowedDefault() {
				t.Errorf("AllowedDefault() = false, want true")
			}
		})
	}
}

// Ported from Django: tests/field_defaults/tests.py::AllowedDefaultTests.test_disallowed
//
// Go: Func("MAX", ...) stands for the Func subclass Max of the test.
// ExpressionList and OrderByList have no Go counterpart.
func TestFieldDefaultsDisallowed(t *testing.T) {
	tests := map[string]orm.Expr{
		"Expression()":                 {},
		"F(field)":                     orm.F("field"),
		"Max(F(count), 1)":             orm.Func("MAX", orm.F("count"), 1),
		"Value(10) + F(count)":         orm.Value(10).Add(orm.F("count")),
		"ExpressionWrapper(F(count))":  orm.ExpressionWrapper(orm.F("count"), orm.Field{Kind: orm.KindFloat}),
		"Collate(Value(John), nocase)": orm.Collate(orm.Value("John"), "nocase"),
	}
	for name, e := range tests {
		t.Run(name, func(t *testing.T) {
			if e.AllowedDefault() {
				t.Errorf("AllowedDefault() = true, want false")
			}
		})
	}
}

// TestFieldDefaultsAllowedGo checks AllowedDefault on the expressions of
// the models of the tests and on the kinds of expressions that the tests of
// Django do not list.
func TestFieldDefaultsAllowedGo(t *testing.T) {
	tests := []struct {
		name string
		e    orm.Expr
		want bool
	}{
		{"Now()", orm.Now(), true},
		{"Pi() + 4.5", orm.Pi().Add(4.5), true},
		{"Coalesce(4.5, Pi())", orm.Coalesce(4.5, orm.Pi()), true},
		{"ExtractYear(Now())", orm.ExtractYear(orm.Now()), true},
		{"Cast(Value(1), FloatField())", orm.Cast(orm.Value(1), orm.Field{Kind: orm.KindFloat}), true},
		{"Lower(field)", orm.Lower("field"), false},
		{"Sum(Value(1))", orm.Sum(orm.Value(1)), false},
		{"Case(When(Q(field=1)))", orm.Case(orm.When{Cond: orm.Q("field", 1), Then: orm.Value(1)}), false},
		{"Case(...).Default(F(field))", orm.Case(orm.When{Cond: orm.Q("field", 1), Then: 1}).Default(orm.F("field")), false},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			djangotest.AssertEqual(t, tt.e.AllowedDefault(), tt.want)
		})
	}
}
