package views_test

import (
	"context"
	"fmt"
	"net/http"
	"net/url"
	"slices"
	"strconv"
	"strings"
	"testing"
	"time"

	"github.com/oliverhaas/djangogo/djangotest"
	"github.com/oliverhaas/djangogo/orm"
	"github.com/oliverhaas/djangogo/timezone"
	"github.com/oliverhaas/djangogo/views"
)

// bookArchive is BookArchive of Django's tests/generic_views/views.py: an
// ArchiveIndexView with BookConfig, the books by "pubdate".
func bookArchive(t *testing.T, db *orm.DB) views.ArchiveIndexView[Book] {
	t.Helper()
	return views.ArchiveIndexView[Book]{DB: db, Engine: genericEngine(t), DateField: "pubdate"}
}

// bookYearArchive is BookYearArchive of Django's tests/generic_views/views.py.
func bookYearArchive(t *testing.T, db *orm.DB) views.YearArchiveView[Book] {
	t.Helper()
	return views.YearArchiveView[Book]{DB: db, Engine: genericEngine(t), DateField: "pubdate"}
}

// bookMonthArchive is BookMonthArchive of Django's
// tests/generic_views/views.py.
func bookMonthArchive(t *testing.T, db *orm.DB) views.MonthArchiveView[Book] {
	t.Helper()
	return views.MonthArchiveView[Book]{DB: db, Engine: genericEngine(t), DateField: "pubdate"}
}

// bookWeekArchive is BookWeekArchive of Django's tests/generic_views/views.py.
func bookWeekArchive(t *testing.T, db *orm.DB) views.WeekArchiveView[Book] {
	t.Helper()
	return views.WeekArchiveView[Book]{DB: db, Engine: genericEngine(t), DateField: "pubdate"}
}

// bookDayArchive is BookDayArchive of Django's tests/generic_views/views.py.
func bookDayArchive(t *testing.T, db *orm.DB) views.DayArchiveView[Book] {
	t.Helper()
	return views.DayArchiveView[Book]{DB: db, Engine: genericEngine(t), DateField: "pubdate"}
}

// bookTodayArchive is BookTodayArchive of Django's
// tests/generic_views/views.py.
func bookTodayArchive(t *testing.T, db *orm.DB) views.TodayArchiveView[Book] {
	t.Helper()
	return views.TodayArchiveView[Book]{DB: db, Engine: genericEngine(t), DateField: "pubdate"}
}

// bookDateDetail is BookDetail of Django's tests/generic_views/views.py, a
// DateDetailView with BookConfig.
func bookDateDetail(t *testing.T, db *orm.DB) views.DateDetailView[Book] {
	t.Helper()
	return views.DateDetailView[Book]{DB: db, Engine: genericEngine(t), DateField: "pubdate"}
}

// signingTemplates is get_template_names of Django's BookSigningConfig: the
// book templates, chosen by the template name suffix of the view.
func signingTemplates(suffix string) func(*http.Request) ([]string, error) {
	return func(*http.Request) ([]string, error) {
		return []string{"generic_views/book" + suffix + ".html"}, nil
	}
}

// signingArchive is BookSigningArchive of Django's
// tests/generic_views/views.py: the book signings by "event_date", a datetime
// field, rendered with the book templates.
func signingArchive(t *testing.T, db *orm.DB) views.ArchiveIndexView[BookSigning] {
	t.Helper()
	return views.ArchiveIndexView[BookSigning]{
		DB: db, Engine: genericEngine(t), DateField: "event_date", GetTemplateNames: signingTemplates("_archive"),
	}
}

// signingYearArchive is BookSigningYearArchive of Django's
// tests/generic_views/views.py.
func signingYearArchive(t *testing.T, db *orm.DB) views.YearArchiveView[BookSigning] {
	t.Helper()
	return views.YearArchiveView[BookSigning]{
		DB: db, Engine: genericEngine(t), DateField: "event_date", GetTemplateNames: signingTemplates("_archive_year"),
	}
}

// signingMonthArchive is BookSigningMonthArchive of Django's
// tests/generic_views/views.py.
func signingMonthArchive(t *testing.T, db *orm.DB) views.MonthArchiveView[BookSigning] {
	t.Helper()
	return views.MonthArchiveView[BookSigning]{
		DB: db, Engine: genericEngine(t), DateField: "event_date", GetTemplateNames: signingTemplates("_archive_month"),
	}
}

// signingWeekArchive is BookSigningWeekArchive of Django's
// tests/generic_views/views.py.
func signingWeekArchive(t *testing.T, db *orm.DB) views.WeekArchiveView[BookSigning] {
	t.Helper()
	return views.WeekArchiveView[BookSigning]{
		DB: db, Engine: genericEngine(t), DateField: "event_date", GetTemplateNames: signingTemplates("_archive_week"),
	}
}

// signingDayArchive is BookSigningDayArchive of Django's
// tests/generic_views/views.py.
func signingDayArchive(t *testing.T, db *orm.DB) views.DayArchiveView[BookSigning] {
	t.Helper()
	return views.DayArchiveView[BookSigning]{
		DB: db, Engine: genericEngine(t), DateField: "event_date", GetTemplateNames: signingTemplates("_archive_day"),
	}
}

// signingDateDetail is BookSigningDetail of Django's
// tests/generic_views/views.py.
func signingDateDetail(t *testing.T, db *orm.DB) views.DateDetailView[BookSigning] {
	t.Helper()
	return views.DateDetailView[BookSigning]{
		DB: db, Engine: genericEngine(t), DateField: "event_date",
		GetTemplateNames: func(*http.Request, BookSigning) ([]string, error) {
			return []string{"generic_views/book_detail.html"}, nil
		},
	}
}

// ymd returns the date, Django's datetime.date(year, month, day).
func ymd(year, month, day int) orm.Date { return orm.NewDate(year, time.Month(month), day) }

// shiftDays returns d moved by n days, Django's d + timedelta(days=n).
func shiftDays(d orm.Date, n int) orm.Date {
	y, m, day := d.Time().AddDate(0, 0, n).Date()
	return orm.NewDate(y, m, day)
}

// today returns the current date in the default time zone, the date the
// date views compare with and Django's datetime.date.today() under the test
// settings.
func today() orm.Date {
	y, m, d := timezone.Now().In(timezone.Default()).Date()
	return orm.NewDate(y, m, d)
}

// monthPath returns the year and the month of d as the date views read them
// by default ("2008/oct"), Django's d.strftime("%Y/%b").lower().
func monthPath(d orm.Date) string {
	return fmt.Sprintf("%04d/%s", d.Year, strings.ToLower(d.Month.String()[:3]))
}

// dayPath returns monthPath followed by the day ("2008/oct/01"), Django's
// d.strftime("%Y/%b/%d").lower().
func dayPath(d orm.Date) string { return fmt.Sprintf("%s/%02d", monthPath(d), d.Day) }

// sundayWeek returns the week number of d for weeks that start on Sunday,
// with the days before the first Sunday in week 0, Python's %U.
func sundayWeek(d orm.Date) int {
	t := d.Time()
	return (t.YearDay() - 1 + 7 - int(t.Weekday())) / 7
}

// nairobi applies Django's override_settings(USE_TZ=True,
// TIME_ZONE="Africa/Nairobi") for the rest of the test.
func nairobi(t *testing.T) {
	t.Helper()
	loc, err := time.LoadLocation("Africa/Nairobi")
	if err != nil {
		t.Skipf("no zone database: %v", err)
	}
	t.Cleanup(timezone.Configure(timezone.Config{Location: loc, UseTZ: true}))
}

// withoutTZ applies USE_TZ = False of Django's test settings for the rest of
// the test, the setting of the tests with naive datetimes. The time zone is
// UTC, which the ORM writes and reads times in without UseTZ.
func withoutTZ(t *testing.T) {
	t.Helper()
	t.Cleanup(timezone.Configure(timezone.Config{Location: time.UTC, UseTZ: false}))
}

// makeBooks creates n books dated base and the n-1 days before it, Django's
// _make_books.
func makeBooks(t *testing.T, db *orm.DB, n int, base orm.Date) {
	t.Helper()
	for i := range n {
		create(t, db, &Book{
			Name: fmt.Sprintf("Book %d", i), Slug: fmt.Sprintf("book-%d", i),
			Pages: 100 + i, Pubdate: shiftDays(base, -i),
		})
	}
}

// deleteBooks deletes all books, Django's Book.objects.all().delete().
func deleteBooks(t *testing.T, db *orm.DB) {
	t.Helper()
	if _, err := orm.Query[Book](db).Delete(context.Background()); err != nil {
		t.Fatalf("delete books: %v", err)
	}
}

// createSigning creates a book signing at the time, Django's
// BookSigning.objects.create(event_date=...).
func createSigning(t *testing.T, db *orm.DB, at time.Time) BookSigning {
	t.Helper()
	bs := BookSigning{EventDate: at}
	create(t, db, &bs)
	return bs
}

// saveSigning saves the changed book signing, Django's bs.save().
func saveSigning(t *testing.T, db *orm.DB, bs *BookSigning) {
	t.Helper()
	if err := orm.Query[BookSigning](db).Save(context.Background(), bs); err != nil {
		t.Fatalf("save book signing: %v", err)
	}
}

// booksWhere returns the books that match the lookups, Django's
// Book.objects.filter(...). Without ordering they are ordered by "-pubdate",
// the Meta.ordering of Django's Book.
func booksWhere(t *testing.T, db *orm.DB, lookups []any, ordering ...any) []Book {
	t.Helper()
	if len(ordering) == 0 {
		ordering = []any{"-pubdate"}
	}
	rows, err := orm.Query[Book](db).Filter(lookups...).OrderBy(ordering...).All(context.Background())
	if err != nil {
		t.Fatalf("load books: %v", err)
	}
	return rows
}

// bookDates returns Django's Book.objects.dates("pubdate", kind, order).
func bookDates(t *testing.T, db *orm.DB, kind, order string) []orm.Date {
	t.Helper()
	dates, err := orm.Query[Book](db).Dates(context.Background(), "pubdate", kind, order)
	if err != nil {
		t.Fatalf("book dates: %v", err)
	}
	return dates
}

// contextDates returns the "date_list" entry of a view on a date field.
func contextDates(t *testing.T, resp *djangotest.Response) []orm.Date {
	t.Helper()
	v := contextValue(t, resp, "date_list")
	dates, ok := v.([]orm.Date)
	if !ok {
		t.Fatalf("date_list is %T, want []orm.Date", v)
	}
	return dates
}

// assertContextDate asserts that the context entry is the date want.
func assertContextDate(t *testing.T, resp *djangotest.Response, key string, want orm.Date) {
	t.Helper()
	djangotest.AssertEqual(t, contextValue(t, resp, key), any(want))
}

// assertContextNone asserts that the context entry is there and nil,
// Django's assertIsNone(res.context[key]).
func assertContextNone(t *testing.T, resp *djangotest.Response, key string) {
	t.Helper()
	djangotest.AssertEqual(t, contextValue(t, resp, key), nil)
}

// assertNotFound asserts a 404 response.
func assertNotFound(t *testing.T, resp *djangotest.Response) {
	t.Helper()
	djangotest.AssertStatus(t, resp, http.StatusNotFound)
}

// assertOK asserts a 200 response.
func assertOK(t *testing.T, resp *djangotest.Response) {
	t.Helper()
	djangotest.AssertStatus(t, resp, http.StatusOK)
}

// signingAt is the time of the book signing of the datetime tests,
// datetime(2008, 4, 2, 12, 0) in Django.
var signingAt = time.Date(2008, time.April, 2, 12, 0, 0, 0, time.UTC)

// Ported from Django: tests/generic_views/test_dates.py::ArchiveIndexViewTests.test_archive_view
func TestArchiveIndexView(t *testing.T) {
	eachGenericDB(t, func(t *testing.T, db *orm.DB, _ genericData) {
		resp := mount(t, "/dates/books/{$}", bookArchive(t, db)).Get("/dates/books/")
		assertOK(t, resp)
		djangotest.AssertSequenceEqual(t, contextDates(t, resp), bookDates(t, db, "year", "DESC"))
		assertContextObjects(t, db, resp, "latest", allOf[Book](t, db, "-pubdate"))
		djangotest.AssertTemplateUsed(t, resp, "generic_views/book_archive.html")
	})
}

// Ported from Django: tests/generic_views/test_dates.py::ArchiveIndexViewTests.test_archive_view_context_object_name
func TestArchiveIndexViewContextObjectName(t *testing.T) {
	eachGenericDB(t, func(t *testing.T, db *orm.DB, _ genericData) {
		view := bookArchive(t, db)
		view.ContextObjectName = "thingies"
		resp := mount(t, "/dates/books/context_object_name/{$}", view).Get("/dates/books/context_object_name/")
		assertOK(t, resp)
		djangotest.AssertSequenceEqual(t, contextDates(t, resp), bookDates(t, db, "year", "DESC"))
		assertContextObjects(t, db, resp, "thingies", allOf[Book](t, db, "-pubdate"))
		assertNotInContext(t, resp, "latest")
		djangotest.AssertTemplateUsed(t, resp, "generic_views/book_archive.html")
	})
}

// Ported from Django: tests/generic_views/test_dates.py::ArchiveIndexViewTests.test_empty_archive_view
func TestArchiveIndexViewEmpty(t *testing.T) {
	eachGenericDB(t, func(t *testing.T, db *orm.DB, _ genericData) {
		deleteBooks(t, db)
		assertNotFound(t, mount(t, "/dates/books/{$}", bookArchive(t, db)).Get("/dates/books/"))
	})
}

// Ported from Django: tests/generic_views/test_dates.py::ArchiveIndexViewTests.test_allow_empty_archive_view
func TestArchiveIndexViewAllowEmpty(t *testing.T) {
	eachGenericDB(t, func(t *testing.T, db *orm.DB, _ genericData) {
		deleteBooks(t, db)
		view := bookArchive(t, db)
		view.AllowEmpty = true
		resp := mount(t, "/dates/books/allow_empty/{$}", view).Get("/dates/books/allow_empty/")
		assertOK(t, resp)
		djangotest.AssertSequenceEqual(t, contextDates(t, resp), []orm.Date{})
		djangotest.AssertTemplateUsed(t, resp, "generic_views/book_archive.html")
	})
}

// Ported from Django: tests/generic_views/test_dates.py::ArchiveIndexViewTests.test_archive_view_template
func TestArchiveIndexViewTemplate(t *testing.T) {
	eachGenericDB(t, func(t *testing.T, db *orm.DB, _ genericData) {
		view := bookArchive(t, db)
		view.TemplateName = "generic_views/list.html"
		resp := mount(t, "/dates/books/template_name/{$}", view).Get("/dates/books/template_name/")
		assertOK(t, resp)
		djangotest.AssertSequenceEqual(t, contextDates(t, resp), bookDates(t, db, "year", "DESC"))
		assertContextObjects(t, db, resp, "latest", allOf[Book](t, db, "-pubdate"))
		djangotest.AssertTemplateUsed(t, resp, "generic_views/list.html")
	})
}

// Ported from Django: tests/generic_views/test_dates.py::ArchiveIndexViewTests.test_archive_view_template_suffix
func TestArchiveIndexViewTemplateSuffix(t *testing.T) {
	eachGenericDB(t, func(t *testing.T, db *orm.DB, _ genericData) {
		view := bookArchive(t, db)
		view.TemplateNameSuffix = "_detail"
		resp := mount(t, "/dates/books/template_name_suffix/{$}", view).Get("/dates/books/template_name_suffix/")
		assertOK(t, resp)
		djangotest.AssertSequenceEqual(t, contextDates(t, resp), bookDates(t, db, "year", "DESC"))
		assertContextObjects(t, db, resp, "latest", allOf[Book](t, db, "-pubdate"))
		djangotest.AssertTemplateUsed(t, resp, "generic_views/book_detail.html")
	})
}

// Ported from Django: tests/generic_views/test_dates.py::ArchiveIndexViewTests.test_archive_view_invalid
//
// Go: Django clears the queryset of BookArchive, which has no model. The Go
// counterpart is a view without DB and Queryset. Django raises
// ImproperlyConfigured out of the test client, the Go view answers with the
// 500 page and logs the error, whose message names the view type.
func TestArchiveIndexViewInvalid(t *testing.T) {
	logs := captureLogs(t)
	c := mount(t, "/dates/books/invalid/{$}", views.ArchiveIndexView[Book]{Engine: genericEngine(t), DateField: "pubdate"})
	assertImproperlyConfigured(t, logs, c.Get("/dates/books/invalid/"),
		"ArchiveIndexView is missing a QuerySet. Define ArchiveIndexView.DB")
}

// Ported from Django: tests/generic_views/test_dates.py::ArchiveIndexViewTests.test_archive_view_by_month
func TestArchiveIndexViewByMonth(t *testing.T) {
	eachGenericDB(t, func(t *testing.T, db *orm.DB, _ genericData) {
		view := bookArchive(t, db)
		view.DateListPeriod = "month"
		resp := mount(t, "/dates/books/by_month/{$}", view).Get("/dates/books/by_month/")
		assertOK(t, resp)
		djangotest.AssertSequenceEqual(t, contextDates(t, resp), bookDates(t, db, "month", "DESC"))
	})
}

// Ported from Django: tests/generic_views/test_dates.py::ArchiveIndexViewTests.test_paginated_archive_view
func TestArchiveIndexViewPaginated(t *testing.T) {
	eachGenericDB(t, func(t *testing.T, db *orm.DB, _ genericData) {
		makeBooks(t, db, 20, today())
		view := bookArchive(t, db)
		view.PaginateBy = 10
		c := mount(t, "/dates/books/paginated/{$}", view)
		all := allOf[Book](t, db, "-pubdate")

		resp := c.Get("/dates/books/paginated/")
		assertOK(t, resp)
		djangotest.AssertSequenceEqual(t, contextDates(t, resp), bookDates(t, db, "year", "DESC"))
		assertContextObjects(t, db, resp, "latest", all[0:10])
		djangotest.AssertTemplateUsed(t, resp, "generic_views/book_archive.html")

		resp = c.Get("/dates/books/paginated/", djangotest.Query(url.Values{"page": {"2"}}))
		assertOK(t, resp)
		djangotest.AssertEqual(t, contextMap(t, resp, "page_obj")["number"], any(2))
		assertContextObjects(t, db, resp, "latest", all[10:20])
	})
}

// Ported from Django: tests/generic_views/test_dates.py::ArchiveIndexViewTests.test_paginated_archive_view_does_not_load_entire_table
func TestArchiveIndexViewPaginatedDoesNotLoadEntireTable(t *testing.T) {
	eachGenericDB(t, func(t *testing.T, db *orm.DB, _ genericData) {
		// Regression test for #18087.
		makeBooks(t, db, 20, today())
		paginated := bookArchive(t, db)
		paginated.PaginateBy = 10
		c := mount(t, "/dates/books/{$}", bookArchive(t, db), "/dates/books/paginated/{$}", paginated)
		// 1 query for years list + 1 query for books.
		djangotest.AssertNumQueries(t, db, 2, func() {
			assertOK(t, c.Get("/dates/books/"))
		})
		// Same as above + 1 query to test if books exist + 1 query to count
		// them.
		djangotest.AssertNumQueries(t, db, 4, func() {
			assertOK(t, c.Get("/dates/books/paginated/"))
		})
	})
}

// Ported from Django: tests/generic_views/test_dates.py::ArchiveIndexViewTests.test_no_duplicate_query
func TestArchiveIndexViewNoDuplicateQuery(t *testing.T) {
	eachGenericDB(t, func(t *testing.T, db *orm.DB, _ genericData) {
		// Regression test for #18354.
		view := bookArchive(t, db)
		view.Queryset = orm.Query[Book](db).OrderBy("pubdate")
		c := mount(t, "/dates/books/reverse/{$}", view)
		djangotest.AssertNumQueries(t, db, 2, func() {
			assertOK(t, c.Get("/dates/books/reverse/"))
		})
	})
}

// Ported from Django: tests/generic_views/test_dates.py::ArchiveIndexViewTests.test_datetime_archive_view
func TestArchiveIndexViewDatetime(t *testing.T) {
	withoutTZ(t)
	eachGenericDB(t, func(t *testing.T, db *orm.DB, _ genericData) {
		createSigning(t, db, signingAt)
		assertOK(t, mount(t, "/dates/booksignings/{$}", signingArchive(t, db)).Get("/dates/booksignings/"))
	})
}

// Ported from Django: tests/generic_views/test_dates.py::ArchiveIndexViewTests.test_aware_datetime_archive_view
func TestArchiveIndexViewAwareDatetime(t *testing.T) {
	nairobi(t)
	eachGenericDB(t, func(t *testing.T, db *orm.DB, _ genericData) {
		createSigning(t, db, signingAt)
		assertOK(t, mount(t, "/dates/booksignings/{$}", signingArchive(t, db)).Get("/dates/booksignings/"))
	})
}

// Ported from Django: tests/generic_views/test_dates.py::ArchiveIndexViewTests.test_date_list_order
func TestArchiveIndexViewDateListOrder(t *testing.T) {
	eachGenericDB(t, func(t *testing.T, db *orm.DB, _ genericData) {
		// date_list should be sorted descending in index.
		makeBooks(t, db, 5, ymd(2011, 12, 25))
		resp := mount(t, "/dates/books/{$}", bookArchive(t, db)).Get("/dates/books/")
		assertOK(t, resp)
		dates := contextDates(t, resp)
		if !slices.IsSortedFunc(dates, func(a, b orm.Date) int { return b.Compare(a) }) {
			t.Errorf("date_list %v is not sorted descending", dates)
		}
	})
}

// Ported from Django: tests/generic_views/test_dates.py::ArchiveIndexViewTests.test_archive_view_custom_sorting
func TestArchiveIndexViewCustomSorting(t *testing.T) {
	eachGenericDB(t, func(t *testing.T, db *orm.DB, _ genericData) {
		create(t, db, &Book{Name: "Zebras for Dummies", Pages: 600, Pubdate: ymd(2007, 5, 1)})
		view := bookArchive(t, db)
		view.Ordering = []string{"name"}
		resp := mount(t, "/dates/books/sortedbyname/{$}", view).Get("/dates/books/sortedbyname/")
		assertOK(t, resp)
		djangotest.AssertSequenceEqual(t, contextDates(t, resp), bookDates(t, db, "year", "DESC"))
		assertContextObjects(t, db, resp, "latest", allOf[Book](t, db, "name"))
		djangotest.AssertTemplateUsed(t, resp, "generic_views/book_archive.html")
	})
}

// Ported from Django: tests/generic_views/test_dates.py::ArchiveIndexViewTests.test_archive_view_custom_sorting_dec
func TestArchiveIndexViewCustomSortingDec(t *testing.T) {
	eachGenericDB(t, func(t *testing.T, db *orm.DB, _ genericData) {
		create(t, db, &Book{Name: "Zebras for Dummies", Pages: 600, Pubdate: ymd(2007, 5, 1)})
		view := bookArchive(t, db)
		view.Ordering = []string{"-name"}
		resp := mount(t, "/dates/books/sortedbynamedec/{$}", view).Get("/dates/books/sortedbynamedec/")
		assertOK(t, resp)
		djangotest.AssertSequenceEqual(t, contextDates(t, resp), bookDates(t, db, "year", "DESC"))
		assertContextObjects(t, db, resp, "latest", allOf[Book](t, db, "-name"))
		djangotest.AssertTemplateUsed(t, resp, "generic_views/book_archive.html")
	})
}

// Ported from Django: tests/generic_views/test_dates.py::ArchiveIndexViewTests.test_archive_view_without_date_field
//
// Go: the message names the view type, not Django's subclass
// BookArchiveWithoutDateField.
func TestArchiveIndexViewWithoutDateField(t *testing.T) {
	eachGenericDB(t, func(t *testing.T, db *orm.DB, _ genericData) {
		logs := captureLogs(t)
		c := mount(t, "/dates/books/without_date_field/{$}", views.ArchiveIndexView[Book]{DB: db, Engine: genericEngine(t)})
		assertImproperlyConfigured(t, logs, c.Get("/dates/books/without_date_field/"),
			"ArchiveIndexView.DateField is required.")
	})
}

// Ported from Django: tests/generic_views/test_dates.py::YearArchiveViewTests.test_year_view
func TestYearArchiveView(t *testing.T) {
	eachGenericDB(t, func(t *testing.T, db *orm.DB, _ genericData) {
		resp := mount(t, "/dates/books/{year}/{$}", bookYearArchive(t, db)).Get("/dates/books/2008/")
		assertOK(t, resp)
		djangotest.AssertSequenceEqual(t, contextDates(t, resp), []orm.Date{ymd(2008, 10, 1)})
		assertContextDate(t, resp, "year", ymd(2008, 1, 1))
		djangotest.AssertTemplateUsed(t, resp, "generic_views/book_archive_year.html")

		// Since allow_empty=False, next/prev years must be valid (#7164).
		assertContextNone(t, resp, "next_year")
		assertContextDate(t, resp, "previous_year", ymd(2006, 1, 1))
	})
}

// Ported from Django: tests/generic_views/test_dates.py::YearArchiveViewTests.test_year_view_make_object_list
func TestYearArchiveViewMakeObjectList(t *testing.T) {
	eachGenericDB(t, func(t *testing.T, db *orm.DB, _ genericData) {
		view := bookYearArchive(t, db)
		view.MakeObjectList = true
		resp := mount(t, "/dates/books/{year}/make_object_list/{$}", view).Get("/dates/books/2006/make_object_list/")
		assertOK(t, resp)
		djangotest.AssertSequenceEqual(t, contextDates(t, resp), []orm.Date{ymd(2006, 5, 1)})
		want := booksWhere(t, db, []any{"pubdate__year", 2006})
		assertContextObjects(t, db, resp, "book_list", want)
		assertContextObjects(t, db, resp, "object_list", want)
		djangotest.AssertTemplateUsed(t, resp, "generic_views/book_archive_year.html")
	})
}

// Ported from Django: tests/generic_views/test_dates.py::YearArchiveViewTests.test_year_view_empty
func TestYearArchiveViewEmpty(t *testing.T) {
	eachGenericDB(t, func(t *testing.T, db *orm.DB, _ genericData) {
		allowEmpty := bookYearArchive(t, db)
		allowEmpty.AllowEmpty = true
		c := mount(t, "/dates/books/{year}/{$}", bookYearArchive(t, db), "/dates/books/{year}/allow_empty/{$}", allowEmpty)
		assertNotFound(t, c.Get("/dates/books/1999/"))
		resp := c.Get("/dates/books/1999/allow_empty/")
		assertOK(t, resp)
		djangotest.AssertSequenceEqual(t, contextDates(t, resp), []orm.Date{})
		assertContextObjects(t, db, resp, "book_list", []Book{})

		// Since allow_empty=True, next/prev are allowed to be empty years
		// (#7164).
		assertContextDate(t, resp, "next_year", ymd(2000, 1, 1))
		assertContextDate(t, resp, "previous_year", ymd(1998, 1, 1))
	})
}

// Ported from Django: tests/generic_views/test_dates.py::YearArchiveViewTests.test_year_view_allow_future
func TestYearArchiveViewAllowFuture(t *testing.T) {
	eachGenericDB(t, func(t *testing.T, db *orm.DB, _ genericData) {
		// Create a new book in the future.
		year := today().Year + 1
		create(t, db, &Book{Name: "The New New Testement", Pages: 600, Pubdate: ymd(year, 1, 1)})
		allowEmpty := bookYearArchive(t, db)
		allowEmpty.AllowEmpty = true
		allowFuture := bookYearArchive(t, db)
		allowFuture.AllowFuture = true
		c := mount(t, "/dates/books/{year}/{$}", bookYearArchive(t, db),
			"/dates/books/{year}/allow_empty/{$}", allowEmpty,
			"/dates/books/{year}/allow_future/{$}", allowFuture)

		assertNotFound(t, c.Get(fmt.Sprintf("/dates/books/%d/", year)))

		resp := c.Get(fmt.Sprintf("/dates/books/%d/allow_empty/", year))
		assertOK(t, resp)
		assertContextObjects(t, db, resp, "book_list", []Book{})

		resp = c.Get(fmt.Sprintf("/dates/books/%d/allow_future/", year))
		assertOK(t, resp)
		djangotest.AssertSequenceEqual(t, contextDates(t, resp), []orm.Date{ymd(year, 1, 1)})
	})
}

// Ported from Django: tests/generic_views/test_dates.py::YearArchiveViewTests.test_year_view_paginated
func TestYearArchiveViewPaginated(t *testing.T) {
	eachGenericDB(t, func(t *testing.T, db *orm.DB, _ genericData) {
		view := bookYearArchive(t, db)
		view.MakeObjectList = true
		view.PaginateBy = 30
		resp := mount(t, "/dates/books/{year}/paginated/{$}", view).Get("/dates/books/2006/paginated/")
		assertOK(t, resp)
		want := booksWhere(t, db, []any{"pubdate__year", 2006})
		assertContextObjects(t, db, resp, "book_list", want)
		assertContextObjects(t, db, resp, "object_list", want)
		djangotest.AssertTemplateUsed(t, resp, "generic_views/book_archive_year.html")
	})
}

// Ported from Django: tests/generic_views/test_dates.py::YearArchiveViewTests.test_year_view_custom_sort_order
func TestYearArchiveViewCustomSortOrder(t *testing.T) {
	eachGenericDB(t, func(t *testing.T, db *orm.DB, _ genericData) {
		// Zebras comes after Dreaming by name, but before on '-pubdate' which
		// is the default sorting.
		create(t, db, &Book{Name: "Zebras for Dummies", Pages: 600, Pubdate: ymd(2006, 9, 1)})
		view := bookYearArchive(t, db)
		view.MakeObjectList = true
		view.Ordering = []string{"name"}
		resp := mount(t, "/dates/books/{year}/sortedbyname/{$}", view).Get("/dates/books/2006/sortedbyname/")
		assertOK(t, resp)
		djangotest.AssertSequenceEqual(t, contextDates(t, resp), []orm.Date{ymd(2006, 5, 1), ymd(2006, 9, 1)})
		want := booksWhere(t, db, []any{"pubdate__year", 2006}, "name")
		assertContextObjects(t, db, resp, "book_list", want)
		assertContextObjects(t, db, resp, "object_list", want)
		djangotest.AssertTemplateUsed(t, resp, "generic_views/book_archive_year.html")
	})
}

// Ported from Django: tests/generic_views/test_dates.py::YearArchiveViewTests.test_year_view_two_custom_sort_orders
func TestYearArchiveViewTwoCustomSortOrders(t *testing.T) {
	eachGenericDB(t, func(t *testing.T, db *orm.DB, _ genericData) {
		create(t, db, &Book{Name: "Zebras for Dummies", Pages: 300, Pubdate: ymd(2006, 9, 1)})
		create(t, db, &Book{Name: "Hunting Hippos", Pages: 400, Pubdate: ymd(2006, 3, 1)})
		view := bookYearArchive(t, db)
		view.MakeObjectList = true
		view.Ordering = []string{"pages", "-name"}
		resp := mount(t, "/dates/books/{year}/sortedbypageandnamedec/{$}", view).
			Get("/dates/books/2006/sortedbypageandnamedec/")
		assertOK(t, resp)
		djangotest.AssertSequenceEqual(t, contextDates(t, resp),
			[]orm.Date{ymd(2006, 3, 1), ymd(2006, 5, 1), ymd(2006, 9, 1)})
		want := booksWhere(t, db, []any{"pubdate__year", 2006}, "pages", "-name")
		assertContextObjects(t, db, resp, "book_list", want)
		assertContextObjects(t, db, resp, "object_list", want)
		djangotest.AssertTemplateUsed(t, resp, "generic_views/book_archive_year.html")
	})
}

// Ported from Django: tests/generic_views/test_dates.py::YearArchiveViewTests.test_year_view_invalid_pattern
func TestYearArchiveViewInvalidPattern(t *testing.T) {
	eachGenericDB(t, func(t *testing.T, db *orm.DB, _ genericData) {
		assertNotFound(t, mount(t, "/dates/books/no_year/{$}", bookYearArchive(t, db)).Get("/dates/books/no_year/"))
	})
}

// Ported from Django: tests/generic_views/test_dates.py::YearArchiveViewTests.test_no_duplicate_query
func TestYearArchiveViewNoDuplicateQuery(t *testing.T) {
	eachGenericDB(t, func(t *testing.T, db *orm.DB, _ genericData) {
		// Regression test for #18354.
		view := bookYearArchive(t, db)
		view.Queryset = orm.Query[Book](db).OrderBy("pubdate")
		c := mount(t, "/dates/books/{year}/reverse/{$}", view)
		djangotest.AssertNumQueries(t, db, 4, func() {
			assertOK(t, c.Get("/dates/books/2008/reverse/"))
		})
	})
}

// Ported from Django: tests/generic_views/test_dates.py::YearArchiveViewTests.test_datetime_year_view
func TestYearArchiveViewDatetime(t *testing.T) {
	withoutTZ(t)
	eachGenericDB(t, func(t *testing.T, db *orm.DB, _ genericData) {
		createSigning(t, db, signingAt)
		resp := mount(t, "/dates/booksignings/{year}/{$}", signingYearArchive(t, db)).Get("/dates/booksignings/2008/")
		assertOK(t, resp)
	})
}

// Ported from Django: tests/generic_views/test_dates.py::YearArchiveViewTests.test_aware_datetime_year_view
func TestYearArchiveViewAwareDatetime(t *testing.T) {
	nairobi(t)
	eachGenericDB(t, func(t *testing.T, db *orm.DB, _ genericData) {
		createSigning(t, db, signingAt)
		resp := mount(t, "/dates/booksignings/{year}/{$}", signingYearArchive(t, db)).Get("/dates/booksignings/2008/")
		assertOK(t, resp)
	})
}

// Ported from Django: tests/generic_views/test_dates.py::YearArchiveViewTests.test_date_list_order
func TestYearArchiveViewDateListOrder(t *testing.T) {
	eachGenericDB(t, func(t *testing.T, db *orm.DB, _ genericData) {
		// date_list should be sorted ascending in year view.
		makeBooks(t, db, 10, ymd(2011, 12, 25))
		resp := mount(t, "/dates/books/{year}/{$}", bookYearArchive(t, db)).Get("/dates/books/2011/")
		dates := contextDates(t, resp)
		if !slices.IsSortedFunc(dates, orm.Date.Compare) {
			t.Errorf("date_list %v is not sorted ascending", dates)
		}
	})
}

// Ported from Django: tests/generic_views/test_dates.py::YearArchiveViewTests.test_get_context_data_receives_extra_context
//
// Go: Django mocks MultipleObjectMixin.get_context_data and reads the
// arguments of the call. The Go view hands the same context to its
// GetContextData hook, which records it.
func TestYearArchiveViewGetContextDataReceivesExtraContext(t *testing.T) {
	withoutTZ(t)
	eachGenericDB(t, func(t *testing.T, db *orm.DB, _ genericData) {
		createSigning(t, db, signingAt)
		var got map[string]any
		view := signingYearArchive(t, db)
		view.GetContextData = func(_ *http.Request, ctx map[string]any) (map[string]any, error) {
			got = ctx
			return ctx, nil
		}
		assertOK(t, mount(t, "/dates/booksignings/{year}/{$}", view).Get("/dates/booksignings/2008/"))
		// These are context values from get_dated_items().
		for _, key := range []string{"year", "previous_year", "next_year"} {
			if _, ok := got[key]; !ok {
				t.Fatalf("GetContextData received no %q", key)
			}
		}
		djangotest.AssertEqual(t, got["year"], any(ymd(2008, 1, 1)))
		djangotest.AssertEqual(t, got["previous_year"], nil)
		djangotest.AssertEqual(t, got["next_year"], nil)
	})
}

// No Go counterpart: tests/generic_views/test_dates.py::YearArchiveViewTests.test_get_dated_items_not_implemented
// mounts Django's abstract BaseDateListView, which raises NotImplementedError
// without get_dated_items. Each Go date view is a concrete type that builds
// its own dated items, so there is no view without them.

// Ported from Django: tests/generic_views/test_dates.py::MonthArchiveViewTests.test_month_view
func TestMonthArchiveView(t *testing.T) {
	eachGenericDB(t, func(t *testing.T, db *orm.DB, _ genericData) {
		resp := mount(t, "/dates/books/{year}/{month}/{$}", bookMonthArchive(t, db)).Get("/dates/books/2008/oct/")
		assertOK(t, resp)
		djangotest.AssertTemplateUsed(t, resp, "generic_views/book_archive_month.html")
		djangotest.AssertSequenceEqual(t, contextDates(t, resp), []orm.Date{ymd(2008, 10, 1)})
		assertContextObjects(t, db, resp, "book_list", booksWhere(t, db, []any{"pubdate", ymd(2008, 10, 1)}))
		assertContextDate(t, resp, "month", ymd(2008, 10, 1))

		// Since allow_empty=False, next/prev months must be valid (#7164).
		assertContextNone(t, resp, "next_month")
		assertContextDate(t, resp, "previous_month", ymd(2006, 5, 1))
	})
}

// Ported from Django: tests/generic_views/test_dates.py::MonthArchiveViewTests.test_month_view_allow_empty
func TestMonthArchiveViewAllowEmpty(t *testing.T) {
	eachGenericDB(t, func(t *testing.T, db *orm.DB, _ genericData) {
		allowEmpty := bookMonthArchive(t, db)
		allowEmpty.AllowEmpty = true
		c := mount(t, "/dates/books/{year}/{month}/{$}", bookMonthArchive(t, db),
			"/dates/books/{year}/{month}/allow_empty/{$}", allowEmpty)

		// allow_empty = False, empty month.
		assertNotFound(t, c.Get("/dates/books/2000/jan/"))

		// allow_empty = True, empty month.
		resp := c.Get("/dates/books/2000/jan/allow_empty/")
		assertOK(t, resp)
		djangotest.AssertSequenceEqual(t, contextDates(t, resp), []orm.Date{})
		assertContextObjects(t, db, resp, "book_list", []Book{})
		assertContextDate(t, resp, "month", ymd(2000, 1, 1))

		// Since allow_empty=True, next/prev are allowed to be empty months
		// (#7164).
		assertContextDate(t, resp, "next_month", ymd(2000, 2, 1))
		assertContextDate(t, resp, "previous_month", ymd(1999, 12, 1))

		// allow_empty but not allow_future: next_month should be empty
		// (#7164).
		resp = c.Get("/dates/books/" + monthPath(today()) + "/allow_empty/")
		assertOK(t, resp)
		assertContextNone(t, resp, "next_month")
	})
}

// Ported from Django: tests/generic_views/test_dates.py::MonthArchiveViewTests.test_month_view_allow_future
func TestMonthArchiveViewAllowFuture(t *testing.T) {
	eachGenericDB(t, func(t *testing.T, db *orm.DB, _ genericData) {
		later := shiftDays(today(), 60)
		future := orm.NewDate(later.Year, later.Month, 1)
		urlbit := monthPath(future)
		b := Book{Name: "The New New Testement", Pages: 600, Pubdate: future}
		create(t, db, &b)
		allowFuture := bookMonthArchive(t, db)
		allowFuture.AllowFuture = true
		c := mount(t, "/dates/books/{year}/{month}/{$}", bookMonthArchive(t, db),
			"/dates/books/{year}/{month}/allow_future/{$}", allowFuture)

		// allow_future = False, future month.
		assertNotFound(t, c.Get("/dates/books/"+urlbit+"/"))

		// allow_future = True, valid future month.
		resp := c.Get("/dates/books/" + urlbit + "/allow_future/")
		assertOK(t, resp)
		dates := contextDates(t, resp)
		if len(dates) == 0 {
			t.Fatal("date_list is empty")
		}
		djangotest.AssertEqual(t, dates[0], b.Pubdate)
		assertContextObjects(t, db, resp, "book_list", []Book{b})
		assertContextDate(t, resp, "month", future)

		// Since allow_future = True but not allow_empty, next/prev are not
		// allowed to be empty months (#7164).
		assertContextNone(t, resp, "next_month")
		assertContextDate(t, resp, "previous_month", ymd(2008, 10, 1))

		// allow_future, but not allow_empty, with a current month. So next
		// should be in the future (yup, #7164, again).
		resp = c.Get("/dates/books/2008/oct/allow_future/")
		assertOK(t, resp)
		assertContextDate(t, resp, "next_month", future)
		assertContextDate(t, resp, "previous_month", ymd(2006, 5, 1))
	})
}

// Ported from Django: tests/generic_views/test_dates.py::MonthArchiveViewTests.test_month_view_paginated
func TestMonthArchiveViewPaginated(t *testing.T) {
	eachGenericDB(t, func(t *testing.T, db *orm.DB, _ genericData) {
		view := bookMonthArchive(t, db)
		view.PaginateBy = 30
		resp := mount(t, "/dates/books/{year}/{month}/paginated/{$}", view).Get("/dates/books/2008/oct/paginated/")
		assertOK(t, resp)
		want := booksWhere(t, db, []any{"pubdate__year", 2008, "pubdate__month", 10})
		assertContextObjects(t, db, resp, "book_list", want)
		assertContextObjects(t, db, resp, "object_list", want)
		djangotest.AssertTemplateUsed(t, resp, "generic_views/book_archive_month.html")
	})
}

// Ported from Django: tests/generic_views/test_dates.py::MonthArchiveViewTests.test_custom_month_format
func TestMonthArchiveViewCustomMonthFormat(t *testing.T) {
	eachGenericDB(t, func(t *testing.T, db *orm.DB, _ genericData) {
		view := bookMonthArchive(t, db)
		view.MonthFormat = "%m"
		assertOK(t, mount(t, "/dates/books/{year}/{month}/{$}", view).Get("/dates/books/2008/10/"))
	})
}

// Ported from Django: tests/generic_views/test_dates.py::MonthArchiveViewTests.test_month_view_invalid_pattern
func TestMonthArchiveViewInvalidPattern(t *testing.T) {
	eachGenericDB(t, func(t *testing.T, db *orm.DB, _ genericData) {
		c := mount(t, "/dates/books/{year}/no_month/{$}", bookMonthArchive(t, db))
		assertNotFound(t, c.Get("/dates/books/2007/no_month/"))
	})
}

// Ported from Django: tests/generic_views/test_dates.py::MonthArchiveViewTests.test_previous_month_without_content
func TestMonthArchiveViewPreviousMonthWithoutContent(t *testing.T) {
	eachGenericDB(t, func(t *testing.T, db *orm.DB, _ genericData) {
		// Content can exist on any day of the previous month. Refs #14711.
		for _, pubdate := range []orm.Date{ymd(2010, 9, 1), ymd(2010, 10, 2), ymd(2010, 11, 3)} {
			name := pubdate.String()
			create(t, db, &Book{Name: name, Slug: name, Pages: 100, Pubdate: pubdate})
		}
		allowEmpty := bookMonthArchive(t, db)
		allowEmpty.AllowEmpty = true
		c := mount(t, "/dates/books/{year}/{month}/{$}", bookMonthArchive(t, db),
			"/dates/books/{year}/{month}/allow_empty/{$}", allowEmpty)

		resp := c.Get("/dates/books/2010/nov/allow_empty/")
		assertOK(t, resp)
		assertContextDate(t, resp, "previous_month", ymd(2010, 10, 1))
		// The following test demonstrates the bug.
		resp = c.Get("/dates/books/2010/nov/")
		assertOK(t, resp)
		assertContextDate(t, resp, "previous_month", ymd(2010, 10, 1))
		// The bug does not occur here because a Book with pubdate of Sep 1
		// exists.
		resp = c.Get("/dates/books/2010/oct/")
		assertOK(t, resp)
		assertContextDate(t, resp, "previous_month", ymd(2010, 9, 1))
	})
}

// Ported from Django: tests/generic_views/test_dates.py::MonthArchiveViewTests.test_datetime_month_view
func TestMonthArchiveViewDatetime(t *testing.T) {
	withoutTZ(t)
	eachGenericDB(t, func(t *testing.T, db *orm.DB, _ genericData) {
		createSigning(t, db, time.Date(2008, time.February, 1, 12, 0, 0, 0, time.UTC))
		createSigning(t, db, signingAt)
		createSigning(t, db, time.Date(2008, time.June, 3, 12, 0, 0, 0, time.UTC))
		c := mount(t, "/dates/booksignings/{year}/{month}/{$}", signingMonthArchive(t, db))
		assertOK(t, c.Get("/dates/booksignings/2008/apr/"))
	})
}

// Ported from Django: tests/generic_views/test_dates.py::MonthArchiveViewTests.test_month_view_get_month_from_request
func TestMonthArchiveViewGetMonthFromRequest(t *testing.T) {
	eachGenericDB(t, func(t *testing.T, db *orm.DB, _ genericData) {
		oct1 := ymd(2008, 10, 1)
		c := mount(t, "/dates/books/without_month/{year}/{$}", bookMonthArchive(t, db))
		resp := c.Get("/dates/books/without_month/2008/", djangotest.Query(url.Values{"month": {"oct"}}))
		assertOK(t, resp)
		djangotest.AssertTemplateUsed(t, resp, "generic_views/book_archive_month.html")
		djangotest.AssertSequenceEqual(t, contextDates(t, resp), []orm.Date{oct1})
		assertContextObjects(t, db, resp, "book_list", booksWhere(t, db, []any{"pubdate", oct1}))
		assertContextDate(t, resp, "month", oct1)
	})
}

// Ported from Django: tests/generic_views/test_dates.py::MonthArchiveViewTests.test_month_view_without_month_in_url
func TestMonthArchiveViewWithoutMonthInURL(t *testing.T) {
	eachGenericDB(t, func(t *testing.T, db *orm.DB, _ genericData) {
		c := mount(t, "/dates/books/without_month/{year}/{$}", bookMonthArchive(t, db))
		resp := c.Get("/dates/books/without_month/2008/")
		assertNotFound(t, resp)
		djangotest.AssertEqual(t, contextValue(t, resp, "exception"), any("No month specified"))
	})
}

// Ported from Django: tests/generic_views/test_dates.py::MonthArchiveViewTests.test_aware_datetime_month_view
func TestMonthArchiveViewAwareDatetime(t *testing.T) {
	nairobi(t)
	eachGenericDB(t, func(t *testing.T, db *orm.DB, _ genericData) {
		createSigning(t, db, time.Date(2008, time.February, 1, 12, 0, 0, 0, time.UTC))
		createSigning(t, db, signingAt)
		createSigning(t, db, time.Date(2008, time.June, 3, 12, 0, 0, 0, time.UTC))
		c := mount(t, "/dates/booksignings/{year}/{month}/{$}", signingMonthArchive(t, db))
		assertOK(t, c.Get("/dates/booksignings/2008/apr/"))
	})
}

// Ported from Django: tests/generic_views/test_dates.py::MonthArchiveViewTests.test_date_list_order
func TestMonthArchiveViewDateListOrder(t *testing.T) {
	eachGenericDB(t, func(t *testing.T, db *orm.DB, _ genericData) {
		// date_list should be sorted ascending in month view.
		makeBooks(t, db, 10, ymd(2011, 12, 25))
		resp := mount(t, "/dates/books/{year}/{month}/{$}", bookMonthArchive(t, db)).Get("/dates/books/2011/dec/")
		dates := contextDates(t, resp)
		if !slices.IsSortedFunc(dates, orm.Date.Compare) {
			t.Errorf("date_list %v is not sorted ascending", dates)
		}
	})
}

// Ported from Django: tests/generic_views/test_dates.py::WeekArchiveViewTests.test_week_view
//
// Go: Django compares the first book of the week, the port the whole list,
// which holds this one book.
func TestWeekArchiveView(t *testing.T) {
	eachGenericDB(t, func(t *testing.T, db *orm.DB, d genericData) {
		resp := mount(t, "/dates/books/{year}/week/{week}/{$}", bookWeekArchive(t, db)).Get("/dates/books/2008/week/39/")
		assertOK(t, resp)
		djangotest.AssertTemplateUsed(t, resp, "generic_views/book_archive_week.html")
		assertContextObjects(t, db, resp, "book_list", []Book{d.book1})
		assertContextDate(t, resp, "week", ymd(2008, 9, 28))

		// Since allow_empty=False, next/prev weeks must be valid.
		assertContextNone(t, resp, "next_week")
		assertContextDate(t, resp, "previous_week", ymd(2006, 4, 30))
	})
}

// Ported from Django: tests/generic_views/test_dates.py::WeekArchiveViewTests.test_week_view_allow_empty
func TestWeekArchiveViewAllowEmpty(t *testing.T) {
	eachGenericDB(t, func(t *testing.T, db *orm.DB, _ genericData) {
		allowEmpty := bookWeekArchive(t, db)
		allowEmpty.AllowEmpty = true
		c := mount(t, "/dates/books/{year}/week/{week}/{$}", bookWeekArchive(t, db),
			"/dates/books/{year}/week/{week}/allow_empty/{$}", allowEmpty)

		// allow_empty = False, empty week.
		assertNotFound(t, c.Get("/dates/books/2008/week/12/"))

		// allow_empty = True, empty month.
		resp := c.Get("/dates/books/2008/week/12/allow_empty/")
		assertOK(t, resp)
		assertContextObjects(t, db, resp, "book_list", []Book{})
		assertContextDate(t, resp, "week", ymd(2008, 3, 23))

		// Since allow_empty=True, next/prev are allowed to be empty weeks.
		assertContextDate(t, resp, "next_week", ymd(2008, 3, 30))
		assertContextDate(t, resp, "previous_week", ymd(2008, 3, 16))

		// allow_empty but not allow_future: next_week should be empty.
		now := today()
		resp = c.Get(fmt.Sprintf("/dates/books/%04d/week/%02d/allow_empty/", now.Year, sundayWeek(now)))
		assertOK(t, resp)
		assertContextNone(t, resp, "next_week")
	})
}

// Ported from Django: tests/generic_views/test_dates.py::WeekArchiveViewTests.test_week_view_allow_future
func TestWeekArchiveViewAllowFuture(t *testing.T) {
	eachGenericDB(t, func(t *testing.T, db *orm.DB, _ genericData) {
		// January 7th always falls in week 1, given Python's definition of
		// week numbers.
		future := ymd(today().Year+1, 1, 7)
		futureSunday := shiftDays(future, -int(future.Time().Weekday()))
		b := Book{Name: "The New New Testement", Pages: 600, Pubdate: future}
		create(t, db, &b)
		allowFuture := bookWeekArchive(t, db)
		allowFuture.AllowFuture = true
		c := mount(t, "/dates/books/{year}/week/{week}/{$}", bookWeekArchive(t, db),
			"/dates/books/{year}/week/{week}/allow_future/{$}", allowFuture)

		assertNotFound(t, c.Get(fmt.Sprintf("/dates/books/%d/week/1/", future.Year)))

		resp := c.Get(fmt.Sprintf("/dates/books/%d/week/1/allow_future/", future.Year))
		assertOK(t, resp)
		assertContextObjects(t, db, resp, "book_list", []Book{b})
		assertContextDate(t, resp, "week", futureSunday)

		// Since allow_future = True but not allow_empty, next/prev are not
		// allowed to be empty weeks.
		assertContextNone(t, resp, "next_week")
		assertContextDate(t, resp, "previous_week", ymd(2008, 9, 28))

		// allow_future, but not allow_empty, with a current week. So next
		// should be in the future.
		resp = c.Get("/dates/books/2008/week/39/allow_future/")
		assertOK(t, resp)
		assertContextDate(t, resp, "next_week", futureSunday)
		assertContextDate(t, resp, "previous_week", ymd(2006, 4, 30))
	})
}

// Ported from Django: tests/generic_views/test_dates.py::WeekArchiveViewTests.test_week_view_paginated
func TestWeekArchiveViewPaginated(t *testing.T) {
	eachGenericDB(t, func(t *testing.T, db *orm.DB, _ genericData) {
		weekStart := ymd(2008, 9, 28)
		weekEnd := shiftDays(weekStart, 7)
		resp := mount(t, "/dates/books/{year}/week/{week}/{$}", bookWeekArchive(t, db)).Get("/dates/books/2008/week/39/")
		assertOK(t, resp)
		want := booksWhere(t, db, []any{"pubdate__gte", weekStart, "pubdate__lt", weekEnd})
		assertContextObjects(t, db, resp, "book_list", want)
		assertContextObjects(t, db, resp, "object_list", want)
		djangotest.AssertTemplateUsed(t, resp, "generic_views/book_archive_week.html")
	})
}

// Ported from Django: tests/generic_views/test_dates.py::WeekArchiveViewTests.test_week_view_invalid_pattern
func TestWeekArchiveViewInvalidPattern(t *testing.T) {
	eachGenericDB(t, func(t *testing.T, db *orm.DB, _ genericData) {
		c := mount(t, "/dates/books/{year}/week/no_week/{$}", bookWeekArchive(t, db))
		assertNotFound(t, c.Get("/dates/books/2007/week/no_week/"))
	})
}

// Ported from Django: tests/generic_views/test_dates.py::WeekArchiveViewTests.test_week_start_Monday
func TestWeekArchiveViewWeekStartMonday(t *testing.T) {
	eachGenericDB(t, func(t *testing.T, db *orm.DB, _ genericData) {
		// Regression for #14752.
		monday := bookWeekArchive(t, db)
		monday.WeekFormat = "%W"
		c := mount(t, "/dates/books/{year}/week/{week}/{$}", bookWeekArchive(t, db),
			"/dates/books/{year}/week/{week}/monday/{$}", monday)

		resp := c.Get("/dates/books/2008/week/39/")
		assertOK(t, resp)
		assertContextDate(t, resp, "week", ymd(2008, 9, 28))

		resp = c.Get("/dates/books/2008/week/39/monday/")
		assertOK(t, resp)
		assertContextDate(t, resp, "week", ymd(2008, 9, 29))
	})
}

// Ported from Django: tests/generic_views/test_dates.py::WeekArchiveViewTests.test_week_iso_format
func TestWeekArchiveViewISOFormat(t *testing.T) {
	eachGenericDB(t, func(t *testing.T, db *orm.DB, d genericData) {
		view := bookWeekArchive(t, db)
		view.YearFormat = "%G"
		view.WeekFormat = "%V"
		resp := mount(t, "/dates/books/{year}/week/{week}/iso_format/{$}", view).Get("/dates/books/2008/week/40/iso_format/")
		assertOK(t, resp)
		djangotest.AssertTemplateUsed(t, resp, "generic_views/book_archive_week.html")
		assertContextObjects(t, db, resp, "book_list", []Book{d.book1})
		assertContextDate(t, resp, "week", ymd(2008, 9, 29))
	})
}

// Ported from Django: tests/generic_views/test_dates.py::WeekArchiveViewTests.test_unknown_week_format
//
// Go: Django raises ValueError out of the test client. The Go view answers
// with the 500 page and logs the error as a configuration error.
func TestWeekArchiveViewUnknownWeekFormat(t *testing.T) {
	eachGenericDB(t, func(t *testing.T, db *orm.DB, _ genericData) {
		logs := captureLogs(t)
		view := bookWeekArchive(t, db)
		view.WeekFormat = "%T"
		c := mount(t, "/dates/books/{year}/week/{week}/unknown_week_format/{$}", view)
		assertImproperlyConfigured(t, logs, c.Get("/dates/books/2008/week/39/unknown_week_format/"),
			"Unknown week format '%T'. Choices are: %U, %V, %W")
	})
}

// Ported from Django: tests/generic_views/test_dates.py::WeekArchiveViewTests.test_incompatible_iso_week_format_view
//
// Go: Django raises ValueError out of the test client. The Go view answers
// with the 500 page and logs the error as a configuration error.
func TestWeekArchiveViewIncompatibleISOWeekFormat(t *testing.T) {
	eachGenericDB(t, func(t *testing.T, db *orm.DB, _ genericData) {
		logs := captureLogs(t)
		view := bookWeekArchive(t, db)
		view.WeekFormat = "%V"
		c := mount(t, "/dates/books/{year}/week/{week}/invalid_iso_week_year_format/{$}", view)
		assertImproperlyConfigured(t, logs, c.Get("/dates/books/2008/week/40/invalid_iso_week_year_format/"),
			"ISO week directive '%V' is incompatible with the year directive '%Y'. Use the ISO year '%G' instead.")
	})
}

// Ported from Django: tests/generic_views/test_dates.py::WeekArchiveViewTests.test_datetime_week_view
func TestWeekArchiveViewDatetime(t *testing.T) {
	withoutTZ(t)
	eachGenericDB(t, func(t *testing.T, db *orm.DB, _ genericData) {
		createSigning(t, db, signingAt)
		c := mount(t, "/dates/booksignings/{year}/week/{week}/{$}", signingWeekArchive(t, db))
		assertOK(t, c.Get("/dates/booksignings/2008/week/13/"))
	})
}

// Ported from Django: tests/generic_views/test_dates.py::WeekArchiveViewTests.test_aware_datetime_week_view
func TestWeekArchiveViewAwareDatetime(t *testing.T) {
	nairobi(t)
	eachGenericDB(t, func(t *testing.T, db *orm.DB, _ genericData) {
		createSigning(t, db, signingAt)
		c := mount(t, "/dates/booksignings/{year}/week/{week}/{$}", signingWeekArchive(t, db))
		assertOK(t, c.Get("/dates/booksignings/2008/week/13/"))
	})
}

// Ported from Django: tests/generic_views/test_dates.py::DayArchiveViewTests.test_day_view
func TestDayArchiveView(t *testing.T) {
	eachGenericDB(t, func(t *testing.T, db *orm.DB, _ genericData) {
		resp := mount(t, "/dates/books/{year}/{month}/{day}/{$}", bookDayArchive(t, db)).Get("/dates/books/2008/oct/01/")
		assertOK(t, resp)
		djangotest.AssertTemplateUsed(t, resp, "generic_views/book_archive_day.html")
		assertContextObjects(t, db, resp, "book_list", booksWhere(t, db, []any{"pubdate", ymd(2008, 10, 1)}))
		assertContextDate(t, resp, "day", ymd(2008, 10, 1))

		// Since allow_empty=False, next/prev days must be valid.
		assertContextNone(t, resp, "next_day")
		assertContextDate(t, resp, "previous_day", ymd(2006, 5, 1))
	})
}

// Ported from Django: tests/generic_views/test_dates.py::DayArchiveViewTests.test_day_view_allow_empty
func TestDayArchiveViewAllowEmpty(t *testing.T) {
	eachGenericDB(t, func(t *testing.T, db *orm.DB, _ genericData) {
		allowEmpty := bookDayArchive(t, db)
		allowEmpty.AllowEmpty = true
		c := mount(t, "/dates/books/{year}/{month}/{day}/{$}", bookDayArchive(t, db),
			"/dates/books/{year}/{month}/{day}/allow_empty/{$}", allowEmpty)

		// allow_empty = False, empty month.
		assertNotFound(t, c.Get("/dates/books/2000/jan/1/"))

		// allow_empty = True, empty month.
		resp := c.Get("/dates/books/2000/jan/1/allow_empty/")
		assertOK(t, resp)
		assertContextObjects(t, db, resp, "book_list", []Book{})
		assertContextDate(t, resp, "day", ymd(2000, 1, 1))

		// Since it's allow empty, next/prev are allowed to be empty months
		// (#7164).
		assertContextDate(t, resp, "next_day", ymd(2000, 1, 2))
		assertContextDate(t, resp, "previous_day", ymd(1999, 12, 31))

		// allow_empty but not allow_future: next_month should be empty
		// (#7164).
		resp = c.Get("/dates/books/" + dayPath(today()) + "/allow_empty/")
		assertOK(t, resp)
		assertContextNone(t, resp, "next_day")
	})
}

// Ported from Django: tests/generic_views/test_dates.py::DayArchiveViewTests.test_day_view_allow_future
func TestDayArchiveViewAllowFuture(t *testing.T) {
	eachGenericDB(t, func(t *testing.T, db *orm.DB, _ genericData) {
		now := today()
		future := shiftDays(now, 60)
		urlbit := dayPath(future)
		b := Book{Name: "The New New Testement", Pages: 600, Pubdate: future}
		create(t, db, &b)
		allowFuture := bookDayArchive(t, db)
		allowFuture.AllowFuture = true
		allowEmptyAndFuture := allowFuture
		allowEmptyAndFuture.AllowEmpty = true
		c := mount(t, "/dates/books/{year}/{month}/{day}/{$}", bookDayArchive(t, db),
			"/dates/books/{year}/{month}/{day}/allow_future/{$}", allowFuture,
			"/dates/books/{year}/{month}/{day}/allow_empty_and_future/{$}", allowEmptyAndFuture)

		// allow_future = False, future month.
		assertNotFound(t, c.Get("/dates/books/"+urlbit+"/"))

		// allow_future = True, valid future month.
		resp := c.Get("/dates/books/" + urlbit + "/allow_future/")
		assertOK(t, resp)
		assertContextObjects(t, db, resp, "book_list", []Book{b})
		assertContextDate(t, resp, "day", future)

		// allow_future but not allow_empty, next/prev must be valid.
		assertContextNone(t, resp, "next_day")
		assertContextDate(t, resp, "previous_day", ymd(2008, 10, 1))

		// allow_future, but not allow_empty, with a current month.
		resp = c.Get("/dates/books/2008/oct/01/allow_future/")
		assertOK(t, resp)
		assertContextDate(t, resp, "next_day", future)
		assertContextDate(t, resp, "previous_day", ymd(2006, 5, 1))

		// allow_future for yesterday, next_day is today (#17192).
		resp = c.Get("/dates/books/" + dayPath(shiftDays(now, -1)) + "/allow_empty_and_future/")
		assertContextDate(t, resp, "next_day", now)
	})
}

// Ported from Django: tests/generic_views/test_dates.py::DayArchiveViewTests.test_day_view_paginated
func TestDayArchiveViewPaginated(t *testing.T) {
	eachGenericDB(t, func(t *testing.T, db *orm.DB, _ genericData) {
		resp := mount(t, "/dates/books/{year}/{month}/{day}/{$}", bookDayArchive(t, db)).Get("/dates/books/2008/oct/1/")
		assertOK(t, resp)
		want := booksWhere(t, db, []any{"pubdate__year", 2008, "pubdate__month", 10, "pubdate__day", 1})
		assertContextObjects(t, db, resp, "book_list", want)
		assertContextObjects(t, db, resp, "object_list", want)
		djangotest.AssertTemplateUsed(t, resp, "generic_views/book_archive_day.html")
	})
}

// Ported from Django: tests/generic_views/test_dates.py::DayArchiveViewTests.test_next_prev_context
func TestDayArchiveViewNextPrevContext(t *testing.T) {
	eachGenericDB(t, func(t *testing.T, db *orm.DB, _ genericData) {
		resp := mount(t, "/dates/books/{year}/{month}/{day}/{$}", bookDayArchive(t, db)).Get("/dates/books/2008/oct/01/")
		djangotest.AssertEqual(t, resp.Content(), "Archive for Oct. 1, 2008. Previous day is May 1, 2006\n")
	})
}

// Ported from Django: tests/generic_views/test_dates.py::DayArchiveViewTests.test_custom_month_format
func TestDayArchiveViewCustomMonthFormat(t *testing.T) {
	eachGenericDB(t, func(t *testing.T, db *orm.DB, _ genericData) {
		view := bookDayArchive(t, db)
		view.MonthFormat = "%m"
		assertOK(t, mount(t, "/dates/books/{year}/{month}/{day}/{$}", view).Get("/dates/books/2008/10/01/"))
	})
}

// Ported from Django: tests/generic_views/test_dates.py::DayArchiveViewTests.test_day_view_invalid_pattern
func TestDayArchiveViewInvalidPattern(t *testing.T) {
	eachGenericDB(t, func(t *testing.T, db *orm.DB, _ genericData) {
		c := mount(t, "/dates/books/{year}/{month}/no_day/{$}", bookDayArchive(t, db))
		assertNotFound(t, c.Get("/dates/books/2007/oct/no_day/"))
	})
}

// Ported from Django: tests/generic_views/test_dates.py::DayArchiveViewTests.test_today_view
func TestDayArchiveViewToday(t *testing.T) {
	eachGenericDB(t, func(t *testing.T, db *orm.DB, _ genericData) {
		allowEmpty := bookTodayArchive(t, db)
		allowEmpty.AllowEmpty = true
		c := mount(t, "/dates/books/today/{$}", bookTodayArchive(t, db), "/dates/books/today/allow_empty/{$}", allowEmpty)
		assertNotFound(t, c.Get("/dates/books/today/"))
		resp := c.Get("/dates/books/today/allow_empty/")
		assertOK(t, resp)
		assertContextDate(t, resp, "day", today())
	})
}

// Ported from Django: tests/generic_views/test_dates.py::DayArchiveViewTests.test_datetime_day_view
func TestDayArchiveViewDatetime(t *testing.T) {
	withoutTZ(t)
	eachGenericDB(t, func(t *testing.T, db *orm.DB, _ genericData) {
		createSigning(t, db, signingAt)
		c := mount(t, "/dates/booksignings/{year}/{month}/{day}/{$}", signingDayArchive(t, db))
		assertOK(t, c.Get("/dates/booksignings/2008/apr/2/"))
	})
}

// Ported from Django: tests/generic_views/test_dates.py::DayArchiveViewTests.test_aware_datetime_day_view
func TestDayArchiveViewAwareDatetime(t *testing.T) {
	nairobi(t)
	eachGenericDB(t, func(t *testing.T, db *orm.DB, _ genericData) {
		bs := createSigning(t, db, signingAt)
		c := mount(t, "/dates/booksignings/{year}/{month}/{day}/{$}", signingDayArchive(t, db))
		assertOK(t, c.Get("/dates/booksignings/2008/apr/2/"))
		// 2008-04-02T00:00:00+03:00 (beginning of day) >
		// 2008-04-01T22:00:00+00:00 (book signing event date).
		bs.EventDate = time.Date(2008, time.April, 1, 22, 0, 0, 0, time.UTC)
		saveSigning(t, db, &bs)
		assertOK(t, c.Get("/dates/booksignings/2008/apr/2/"))
		// 2008-04-03T00:00:00+03:00 (end of day) > 2008-04-02T22:00:00+00:00
		// (book signing event date).
		bs.EventDate = time.Date(2008, time.April, 2, 22, 0, 0, 0, time.UTC)
		saveSigning(t, db, &bs)
		assertNotFound(t, c.Get("/dates/booksignings/2008/apr/2/"))
	})
}

// Ported from Django: tests/generic_views/test_dates.py::DateDetailViewTests.test_date_detail_by_pk
func TestDateDetailViewByPK(t *testing.T) {
	eachGenericDB(t, func(t *testing.T, db *orm.DB, d genericData) {
		c := mount(t, "/dates/books/{year}/{month}/{day}/{pk}/{$}", bookDateDetail(t, db))
		resp := c.Get(fmt.Sprintf("/dates/books/2008/oct/01/%d/", d.book1.ID))
		assertOK(t, resp)
		assertContextObject(t, db, resp, "object", d.book1)
		assertContextObject(t, db, resp, "book", d.book1)
		djangotest.AssertTemplateUsed(t, resp, "generic_views/book_detail.html")
	})
}

// Ported from Django: tests/generic_views/test_dates.py::DateDetailViewTests.test_date_detail_by_slug
func TestDateDetailViewBySlug(t *testing.T) {
	eachGenericDB(t, func(t *testing.T, db *orm.DB, d genericData) {
		c := mount(t, "/dates/books/{year}/{month}/{day}/byslug/{slug}/{$}", bookDateDetail(t, db))
		resp := c.Get("/dates/books/2006/may/01/byslug/dreaming-in-code/")
		assertOK(t, resp)
		assertContextObject(t, db, resp, "book", d.book2)
	})
}

// Ported from Django: tests/generic_views/test_dates.py::DateDetailViewTests.test_date_detail_custom_month_format
func TestDateDetailViewCustomMonthFormat(t *testing.T) {
	eachGenericDB(t, func(t *testing.T, db *orm.DB, d genericData) {
		view := bookDateDetail(t, db)
		view.MonthFormat = "%m"
		c := mount(t, "/dates/books/{year}/{month}/{day}/{pk}/{$}", view)
		resp := c.Get(fmt.Sprintf("/dates/books/2008/10/01/%d/", d.book1.ID))
		assertOK(t, resp)
		assertContextObject(t, db, resp, "book", d.book1)
	})
}

// Ported from Django: tests/generic_views/test_dates.py::DateDetailViewTests.test_date_detail_allow_future
//
// Go: Django's first request, by the slug "new-new" without "byslug/",
// matches no route of its URLconf, so its 404 does not come from the view.
// The port asks the view without AllowFuture for the book by pk, which
// answers with the future 404.
func TestDateDetailViewAllowFuture(t *testing.T) {
	eachGenericDB(t, func(t *testing.T, db *orm.DB, _ genericData) {
		urlbit := dayPath(shiftDays(today(), 60))
		b := Book{Name: "The New New Testement", Slug: "new-new", Pages: 600, Pubdate: shiftDays(today(), 60)}
		create(t, db, &b)
		allowFuture := bookDateDetail(t, db)
		allowFuture.AllowFuture = true
		c := mount(t, "/dates/books/{year}/{month}/{day}/{pk}/{$}", bookDateDetail(t, db),
			"/dates/books/{year}/{month}/{day}/{pk}/allow_future/{$}", allowFuture)

		resp := c.Get(fmt.Sprintf("/dates/books/%s/%d/", urlbit, b.ID))
		assertNotFound(t, resp)
		djangotest.AssertEqual(t, contextValue(t, resp, "exception"),
			any("Future books not available because DateDetailView.allow_future is False."))

		resp = c.Get(fmt.Sprintf("/dates/books/%s/%d/allow_future/", urlbit, b.ID))
		assertOK(t, resp)
		assertContextObject(t, db, resp, "book", b)
		djangotest.AssertTemplateUsed(t, resp, "generic_views/book_detail.html")
	})
}

// Ported from Django: tests/generic_views/test_dates.py::DateDetailViewTests.test_year_out_of_range
func TestDateDetailViewYearOutOfRange(t *testing.T) {
	eachGenericDB(t, func(t *testing.T, db *orm.DB, _ genericData) {
		byNumber := bookMonthArchive(t, db)
		byNumber.MonthFormat = "%m"
		c := mount(t, "/dates/books/{year}/{$}", bookYearArchive(t, db),
			"/dates/books/{year}/{month}/{$}", byNumber,
			"/dates/books/{year}/week/{week}/{$}", bookWeekArchive(t, db))
		for _, path := range []string{"/dates/books/9999/", "/dates/books/9999/12/", "/dates/books/9999/week/52/"} {
			t.Run(path, func(t *testing.T) {
				resp := c.Get(path)
				assertNotFound(t, resp)
				djangotest.AssertEqual(t, contextValue(t, resp, "exception"), any("Date out of range"))
			})
		}
	})
}

// Ported from Django: tests/generic_views/test_dates.py::DateDetailViewTests.test_invalid_url
//
// Go: Django raises AttributeError for a route without pk and slug. The Go
// view reports it as a configuration error.
func TestDateDetailViewInvalidURL(t *testing.T) {
	eachGenericDB(t, func(t *testing.T, db *orm.DB, _ genericData) {
		logs := captureLogs(t)
		c := mount(t, "/dates/books/{year}/{month}/{day}/nopk/{$}", bookDateDetail(t, db))
		assertImproperlyConfigured(t, logs, c.Get("/dates/books/2008/oct/01/nopk/"),
			"DateDetailView must be called with either an object pk or a slug in the route pattern")
	})
}

// bookDateDetailCustomQueryset is BookDetailGetObjectCustomQueryset of
// Django's tests/generic_views/views.py.
//
// Go: Django's get_object passes Book.objects.filter(pk=pk) to the get_object
// of DateDetailView. The Go view takes that queryset from GetQueryset and
// filters it by the date of the request, as Django does.
func bookDateDetailCustomQueryset(t *testing.T, db *orm.DB) views.DateDetailView[Book] {
	t.Helper()
	view := bookDateDetail(t, db)
	view.GetQueryset = func(r *http.Request) (*orm.QuerySet[Book], error) {
		pk, err := strconv.ParseInt(r.PathValue("pk"), 10, 64)
		if err != nil {
			return nil, err
		}
		return orm.Query[Book](db).Filter("id", pk), nil
	}
	return view
}

// Ported from Django: tests/generic_views/test_dates.py::DateDetailViewTests.test_get_object_custom_queryset
func TestDateDetailViewGetObjectCustomQueryset(t *testing.T) {
	eachGenericDB(t, func(t *testing.T, db *orm.DB, d genericData) {
		// Custom querysets are used when provided to
		// BaseDateDetailView.get_object().
		c := mount(t, "/dates/books/get_object_custom_queryset/{year}/{month}/{day}/{pk}/{$}",
			bookDateDetailCustomQueryset(t, db))
		resp := c.Get(fmt.Sprintf("/dates/books/get_object_custom_queryset/2006/may/01/%d/", d.book2.ID))
		assertOK(t, resp)
		assertContextObject(t, db, resp, "object", d.book2)
		assertContextObject(t, db, resp, "book", d.book2)
		djangotest.AssertTemplateUsed(t, resp, "generic_views/book_detail.html")

		assertNotFound(t, c.Get("/dates/books/get_object_custom_queryset/2008/oct/01/9999999/"))
	})
}

// Ported from Django: tests/generic_views/test_dates.py::DateDetailViewTests.test_get_object_custom_queryset_numqueries
func TestDateDetailViewGetObjectCustomQuerysetNumQueries(t *testing.T) {
	eachGenericDB(t, func(t *testing.T, db *orm.DB, d genericData) {
		c := mount(t, "/dates/books/get_object_custom_queryset/{year}/{month}/{day}/{pk}/{$}",
			bookDateDetailCustomQueryset(t, db))
		djangotest.AssertNumQueries(t, db, 1, func() {
			assertOK(t, c.Get(fmt.Sprintf("/dates/books/get_object_custom_queryset/2006/may/01/%d/", d.book2.ID)))
		})
	})
}

// Ported from Django: tests/generic_views/test_dates.py::DateDetailViewTests.test_datetime_date_detail
func TestDateDetailViewDatetime(t *testing.T) {
	withoutTZ(t)
	eachGenericDB(t, func(t *testing.T, db *orm.DB, _ genericData) {
		bs := createSigning(t, db, signingAt)
		c := mount(t, "/dates/booksignings/{year}/{month}/{day}/{pk}/{$}", signingDateDetail(t, db))
		assertOK(t, c.Get(fmt.Sprintf("/dates/booksignings/2008/apr/2/%d/", bs.ID)))
	})
}

// Ported from Django: tests/generic_views/test_dates.py::DateDetailViewTests.test_aware_datetime_date_detail
func TestDateDetailViewAwareDatetime(t *testing.T) {
	nairobi(t)
	eachGenericDB(t, func(t *testing.T, db *orm.DB, _ genericData) {
		bs := createSigning(t, db, signingAt)
		c := mount(t, "/dates/booksignings/{year}/{month}/{day}/{pk}/{$}", signingDateDetail(t, db))
		path := fmt.Sprintf("/dates/booksignings/2008/apr/2/%d/", bs.ID)
		assertOK(t, c.Get(path))
		// 2008-04-02T00:00:00+03:00 (beginning of day) >
		// 2008-04-01T22:00:00+00:00 (book signing event date).
		bs.EventDate = time.Date(2008, time.April, 1, 22, 0, 0, 0, time.UTC)
		saveSigning(t, db, &bs)
		assertOK(t, c.Get(path))
		// 2008-04-03T00:00:00+03:00 (end of day) > 2008-04-02T22:00:00+00:00
		// (book signing event date).
		bs.EventDate = time.Date(2008, time.April, 2, 22, 0, 0, 0, time.UTC)
		saveSigning(t, db, &bs)
		assertNotFound(t, c.Get(path))
	})
}
