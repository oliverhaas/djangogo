package forms_test

import (
	"context"
	"strings"
	"testing"
	"time"

	"github.com/oliverhaas/djangogo/djangotest"
	"github.com/oliverhaas/djangogo/forms"
	"github.com/oliverhaas/djangogo/orm"
	"github.com/oliverhaas/djangogo/timezone"
)

// Django runs tests/timezones/tests.py with TIME_ZONE "Africa/Nairobi" (EAT)
// and USE_TZ = True for NewFormsTests, and USE_TZ = False for
// LegacyFormsTests. A timezone.override is a context that timezone.Activate
// gives, which a form gets from SetContext.

var (
	// tzFormsEAT is Django's EAT, the fixed zone of Nairobi.
	tzFormsEAT = timezone.Fixed(3 * time.Hour)
	// tzFormsICT is Django's ICT, the fixed zone of Bangkok.
	tzFormsICT = timezone.Fixed(7 * time.Hour)
)

// tzFormsEvent is the Event model of tests/timezones.
type tzFormsEvent struct {
	ID int64
	Dt time.Time
}

// tzFormsNairobi sets TIME_ZONE "Africa/Nairobi" with USE_TZ for the test.
func tzFormsNairobi(t *testing.T) {
	t.Helper()
	loc, err := time.LoadLocation("Africa/Nairobi")
	if err != nil {
		t.Skipf("no zone database: %v", err)
	}
	t.Cleanup(timezone.Configure(timezone.Config{Location: loc, UseTZ: true}))
}

// tzFormsParis returns the zone of Europe/Paris.
func tzFormsParis(t *testing.T) *time.Location {
	t.Helper()
	loc, err := time.LoadLocation("Europe/Paris")
	if err != nil {
		t.Skipf("no zone database: %v", err)
	}
	return loc
}

// tzEventForm is EventForm.
func tzEventForm() *forms.Form {
	return forms.New(forms.F("dt", forms.NewDateTimeField()))
}

// tzEventSplitForm is EventSplitForm.
func tzEventSplitForm() *forms.Form {
	return forms.New(forms.F("dt", forms.NewSplitDateTimeField()))
}

// tzAssertCleanedDt checks that form is valid and cleans dt to want.
func tzAssertCleanedDt(t *testing.T, form *forms.Form, want time.Time) {
	t.Helper()
	if !form.IsValid() {
		t.Fatalf("form is not valid: %v", form.Errors())
	}
	got, ok := form.CleanedData()["dt"].(time.Time)
	if !ok || !got.Equal(want) {
		t.Errorf("dt = %v, want %v", form.CleanedData()["dt"], want)
	}
}

// Ported from Django: tests/timezones/tests.py::LegacyFormsTests.test_form
func TestTimezonesLegacyFormsForm(t *testing.T) {
	t.Cleanup(timezone.Configure(timezone.Config{Location: time.UTC, UseTZ: false}))
	form := tzEventForm().Bind(vals("dt", "2011-09-01 13:20:30"))
	tzAssertCleanedDt(t, form, time.Date(2011, 9, 1, 13, 20, 30, 0, time.UTC))
}

// Ported from Django: tests/timezones/tests.py::LegacyFormsTests.test_form_with_non_existent_time
func TestTimezonesLegacyFormsFormWithNonExistentTime(t *testing.T) {
	t.Cleanup(timezone.Configure(timezone.Config{Location: time.UTC, UseTZ: false}))
	form := tzEventForm().Bind(vals("dt", "2011-03-27 02:30:00"))
	form.SetContext(timezone.Activate(context.Background(), tzFormsParis(t)))
	// Without USE_TZ the clock time is kept as it is, in UTC here, where Django
	// keeps a naive datetime.
	tzAssertCleanedDt(t, form, time.Date(2011, 3, 27, 2, 30, 0, 0, time.UTC))
}

// Ported from Django: tests/timezones/tests.py::LegacyFormsTests.test_form_with_ambiguous_time
func TestTimezonesLegacyFormsFormWithAmbiguousTime(t *testing.T) {
	t.Cleanup(timezone.Configure(timezone.Config{Location: time.UTC, UseTZ: false}))
	form := tzEventForm().Bind(vals("dt", "2011-10-30 02:30:00"))
	form.SetContext(timezone.Activate(context.Background(), tzFormsParis(t)))
	tzAssertCleanedDt(t, form, time.Date(2011, 10, 30, 2, 30, 0, 0, time.UTC))
}

// Ported from Django: tests/timezones/tests.py::LegacyFormsTests.test_split_form
func TestTimezonesLegacyFormsSplitForm(t *testing.T) {
	t.Cleanup(timezone.Configure(timezone.Config{Location: time.UTC, UseTZ: false}))
	form := tzEventSplitForm().Bind(vals("dt_0", "2011-09-01", "dt_1", "13:20:30"))
	tzAssertCleanedDt(t, form, time.Date(2011, 9, 1, 13, 20, 30, 0, time.UTC))
}

// Ported from Django: tests/timezones/tests.py::LegacyFormsTests.test_model_form
func TestTimezonesLegacyFormsModelForm(t *testing.T) {
	t.Cleanup(timezone.Configure(timezone.Config{Location: time.UTC, UseTZ: false}))
	models := []any{djangotest.App("timezones", &tzFormsEvent{})}
	djangotest.EachDB(t, models, func(t *testing.T, db *orm.DB) {
		ctx := context.Background()
		form := forms.NewModelForm[tzFormsEvent](db).Bind(vals("dt", "2011-09-01 13:20:30"))
		if _, err := form.Save(ctx); err != nil {
			t.Fatal(err)
		}
		e, err := orm.Query[tzFormsEvent](db).Get(ctx)
		if err != nil {
			t.Fatal(err)
		}
		djangotest.AssertEqual(t, e.Dt.Equal(time.Date(2011, 9, 1, 13, 20, 30, 0, time.UTC)), true)
	})
}

// Ported from Django: tests/timezones/tests.py::NewFormsTests.test_form
func TestTimezonesNewFormsForm(t *testing.T) {
	tzFormsNairobi(t)
	form := tzEventForm().Bind(vals("dt", "2011-09-01 13:20:30"))
	tzAssertCleanedDt(t, form, time.Date(2011, 9, 1, 10, 20, 30, 0, time.UTC))
}

// Ported from Django: tests/timezones/tests.py::NewFormsTests.test_form_with_other_timezone
func TestTimezonesNewFormsFormWithOtherTimezone(t *testing.T) {
	tzFormsNairobi(t)
	form := tzEventForm().Bind(vals("dt", "2011-09-01 17:20:30"))
	form.SetContext(timezone.Activate(context.Background(), tzFormsICT))
	tzAssertCleanedDt(t, form, time.Date(2011, 9, 1, 10, 20, 30, 0, time.UTC))
}

// Ported from Django: tests/timezones/tests.py::NewFormsTests.test_form_with_non_existent_time
func TestTimezonesNewFormsFormWithNonExistentTime(t *testing.T) {
	tzFormsNairobi(t)
	form := tzEventForm().Bind(vals("dt", "2011-03-27 02:30:00"))
	form.SetContext(timezone.Activate(context.Background(), tzFormsParis(t)))
	djangotest.AssertEqual(t, form.IsValid(), false)
	equal(t, errorsOf(form, "dt"), []string{
		"2011-03-27 02:30:00 couldn’t be interpreted in time zone " +
			"Europe/Paris; it may be ambiguous or it may not exist.",
	})
}

// Ported from Django: tests/timezones/tests.py::NewFormsTests.test_form_with_ambiguous_time
func TestTimezonesNewFormsFormWithAmbiguousTime(t *testing.T) {
	tzFormsNairobi(t)
	form := tzEventForm().Bind(vals("dt", "2011-10-30 02:30:00"))
	form.SetContext(timezone.Activate(context.Background(), tzFormsParis(t)))
	djangotest.AssertEqual(t, form.IsValid(), false)
	equal(t, errorsOf(form, "dt"), []string{
		"2011-10-30 02:30:00 couldn’t be interpreted in time zone " +
			"Europe/Paris; it may be ambiguous or it may not exist.",
	})
}

// Ported from Django: tests/timezones/tests.py::NewFormsTests.test_split_form
func TestTimezonesNewFormsSplitForm(t *testing.T) {
	tzFormsNairobi(t)
	form := tzEventSplitForm().Bind(vals("dt_0", "2011-09-01", "dt_1", "13:20:30"))
	tzAssertCleanedDt(t, form, time.Date(2011, 9, 1, 10, 20, 30, 0, time.UTC))
}

// Ported from Django: tests/timezones/tests.py::NewFormsTests.test_localized_form
func TestTimezonesNewFormsLocalizedForm(t *testing.T) {
	tzFormsNairobi(t)
	// Forms have no localization; the default format of the input gives the
	// same text as the localized one of Django.
	form := tzEventForm()
	form.Initial = map[string]any{"dt": time.Date(2011, 9, 1, 13, 20, 30, 0, tzFormsEAT)}
	form.SetContext(timezone.Activate(context.Background(), tzFormsICT))
	if out := form.String(); !strings.Contains(out, "2011-09-01 17:20:30") {
		t.Errorf("form = %s, want 2011-09-01 17:20:30 in it", out)
	}
}

// Ported from Django: tests/timezones/tests.py::NewFormsTests.test_model_form
func TestTimezonesNewFormsModelForm(t *testing.T) {
	tzFormsNairobi(t)
	models := []any{djangotest.App("timezones", &tzFormsEvent{})}
	djangotest.EachDB(t, models, func(t *testing.T, db *orm.DB) {
		ctx := context.Background()
		form := forms.NewModelForm[tzFormsEvent](db).Bind(vals("dt", "2011-09-01 13:20:30"))
		if _, err := form.Save(ctx); err != nil {
			t.Fatal(err)
		}
		e, err := orm.Query[tzFormsEvent](db).Get(ctx)
		if err != nil {
			t.Fatal(err)
		}
		if want := time.Date(2011, 9, 1, 10, 20, 30, 0, time.UTC); !e.Dt.Equal(want) {
			t.Errorf("dt = %v, want %v", e.Dt, want)
		}
	})
}

// Ported from Django: tests/timezones/tests.py::NewFormsTests.test_localized_model_form
func TestTimezonesNewFormsLocalizedModelForm(t *testing.T) {
	tzFormsNairobi(t)
	models := []any{djangotest.App("timezones", &tzFormsEvent{})}
	djangotest.EachDB(t, models, func(t *testing.T, db *orm.DB) {
		form := forms.NewModelForm[tzFormsEvent](db).
			WithInstance(&tzFormsEvent{Dt: time.Date(2011, 9, 1, 13, 20, 30, 0, tzFormsEAT)})
		form.SetContext(timezone.Activate(context.Background(), tzFormsICT))
		if out := form.String(); !strings.Contains(out, "2011-09-01 17:20:30") {
			t.Errorf("form = %s, want 2011-09-01 17:20:30 in it", out)
		}
	})
}

// No Django test exists: a value whose input format reads an offset keeps it,
// as an aware datetime of strptime does in Django.
func TestTimezonesFormInputFormatWithOffset(t *testing.T) {
	tzFormsNairobi(t)
	form := forms.New(forms.F("dt", forms.NewDateTimeField(forms.InputFormats("%Y-%m-%d %H:%M:%S %z"))))
	form = form.Bind(vals("dt", "2011-09-01 13:20:30 +0200"))
	tzAssertCleanedDt(t, form, time.Date(2011, 9, 1, 11, 20, 30, 0, time.UTC))
}
