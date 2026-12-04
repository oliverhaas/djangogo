package orm_test

import (
	"testing"

	"github.com/oliverhaas/djangogo/timezone"
)

// Django runs the tests of DateFunctionTests with USE_TZ = False, and again
// in DateFunctionWithTimeZoneTests, which inherits them, with USE_TZ = True
// in UTC. The ports in django_db_functions_datetime_test.go are the second
// run; the tests here run the same bodies without UseTZ. Without UseTZ the
// ORM writes and reads a datetime in UTC, so the UTC values of the bodies
// stay right.

// dtNaive switches UseTZ off for the rest of t, the settings of
// DateFunctionTests. The change is global, so the tests here do not run in
// parallel.
func dtNaive(t *testing.T) {
	t.Helper()
	t.Cleanup(timezone.Configure(timezone.Config{UseTZ: false}))
}

// Ported from Django: tests/db_functions/datetime/test_extract_trunc.py::DateFunctionTests.test_extract_year_exact_lookup
// Go: the body is TestDBFunctionsExtractYearExactLookup, run with UseTZ off.
func TestDBFunctionsNaiveExtractYearExactLookup(t *testing.T) {
	dtNaive(t)
	TestDBFunctionsExtractYearExactLookup(t)
}

// Ported from Django: tests/db_functions/datetime/test_extract_trunc.py::DateFunctionTests.test_extract_year_greaterthan_lookup
// Go: the body is TestDBFunctionsExtractYearGreaterThanLookup, run with UseTZ off.
func TestDBFunctionsNaiveExtractYearGreaterThanLookup(t *testing.T) {
	dtNaive(t)
	TestDBFunctionsExtractYearGreaterThanLookup(t)
}

// Ported from Django: tests/db_functions/datetime/test_extract_trunc.py::DateFunctionTests.test_extract_year_lessthan_lookup
// Go: the body is TestDBFunctionsExtractYearLessThanLookup, run with UseTZ off.
func TestDBFunctionsNaiveExtractYearLessThanLookup(t *testing.T) {
	dtNaive(t)
	TestDBFunctionsExtractYearLessThanLookup(t)
}

// Ported from Django: tests/db_functions/datetime/test_extract_trunc.py::DateFunctionTests.test_extract_lookup_name_sql_injection
// Go: the body is TestDBFunctionsExtractLookupNameSQLInjection, run with UseTZ off.
func TestDBFunctionsNaiveExtractLookupNameSQLInjection(t *testing.T) {
	dtNaive(t)
	TestDBFunctionsExtractLookupNameSQLInjection(t)
}

// Ported from Django: tests/db_functions/datetime/test_extract_trunc.py::DateFunctionTests.test_extract_func
// Go: the body is TestDBFunctionsExtractFunc, run with UseTZ off.
func TestDBFunctionsNaiveExtractFunc(t *testing.T) {
	dtNaive(t)
	TestDBFunctionsExtractFunc(t)
}

// Ported from Django: tests/db_functions/datetime/test_extract_trunc.py::DateFunctionTests.test_extract_none
// Go: the body is TestDBFunctionsExtractNone, run with UseTZ off.
func TestDBFunctionsNaiveExtractNone(t *testing.T) {
	dtNaive(t)
	TestDBFunctionsExtractNone(t)
}

// Ported from Django: tests/db_functions/datetime/test_extract_trunc.py::DateFunctionTests.test_extract_outerref_validation
// Go: the body is TestDBFunctionsExtractOuterrefValidation, run with UseTZ off.
func TestDBFunctionsNaiveExtractOuterrefValidation(t *testing.T) {
	dtNaive(t)
	TestDBFunctionsExtractOuterrefValidation(t)
}

// Ported from Django: tests/db_functions/datetime/test_extract_trunc.py::DateFunctionTests.test_extract_duration
// Go: the body is TestDBFunctionsExtractDuration, run with UseTZ off.
func TestDBFunctionsNaiveExtractDuration(t *testing.T) {
	dtNaive(t)
	TestDBFunctionsExtractDuration(t)
}

// Ported from Django: tests/db_functions/datetime/test_extract_trunc.py::DateFunctionTests.test_extract_duration_without_native_duration_field
// Go: the body is TestDBFunctionsExtractDurationWithoutNativeDurationField, run with UseTZ off.
func TestDBFunctionsNaiveExtractDurationWithoutNativeDurationField(t *testing.T) {
	dtNaive(t)
	TestDBFunctionsExtractDurationWithoutNativeDurationField(t)
}

// Ported from Django: tests/db_functions/datetime/test_extract_trunc.py::DateFunctionTests.test_extract_duration_unsupported_lookups
// Go: the body is TestDBFunctionsExtractDurationUnsupportedLookups, run with UseTZ off.
func TestDBFunctionsNaiveExtractDurationUnsupportedLookups(t *testing.T) {
	dtNaive(t)
	TestDBFunctionsExtractDurationUnsupportedLookups(t)
}

// Ported from Django: tests/db_functions/datetime/test_extract_trunc.py::DateFunctionTests.test_extract_year_func
// Go: the body is TestDBFunctionsExtractYearFunc, run with UseTZ off.
func TestDBFunctionsNaiveExtractYearFunc(t *testing.T) {
	dtNaive(t)
	TestDBFunctionsExtractYearFunc(t)
}

// Ported from Django: tests/db_functions/datetime/test_extract_trunc.py::DateFunctionTests.test_extract_iso_year_func
// Go: the body is TestDBFunctionsExtractIsoYearFunc, run with UseTZ off.
func TestDBFunctionsNaiveExtractIsoYearFunc(t *testing.T) {
	dtNaive(t)
	TestDBFunctionsExtractIsoYearFunc(t)
}

// Ported from Django: tests/db_functions/datetime/test_extract_trunc.py::DateFunctionTests.test_extract_iso_year_func_boundaries
// Go: the body is TestDBFunctionsExtractIsoYearFuncBoundaries, run with UseTZ off.
func TestDBFunctionsNaiveExtractIsoYearFuncBoundaries(t *testing.T) {
	dtNaive(t)
	TestDBFunctionsExtractIsoYearFuncBoundaries(t)
}

// Ported from Django: tests/db_functions/datetime/test_extract_trunc.py::DateFunctionTests.test_extract_month_func
// Go: the body is TestDBFunctionsExtractMonthFunc, run with UseTZ off.
func TestDBFunctionsNaiveExtractMonthFunc(t *testing.T) {
	dtNaive(t)
	TestDBFunctionsExtractMonthFunc(t)
}

// Ported from Django: tests/db_functions/datetime/test_extract_trunc.py::DateFunctionTests.test_extract_day_func
// Go: the body is TestDBFunctionsExtractDayFunc, run with UseTZ off.
func TestDBFunctionsNaiveExtractDayFunc(t *testing.T) {
	dtNaive(t)
	TestDBFunctionsExtractDayFunc(t)
}

// Ported from Django: tests/db_functions/datetime/test_extract_trunc.py::DateFunctionTests.test_extract_week_func
// Go: the body is TestDBFunctionsExtractWeekFunc, run with UseTZ off.
func TestDBFunctionsNaiveExtractWeekFunc(t *testing.T) {
	dtNaive(t)
	TestDBFunctionsExtractWeekFunc(t)
}

// Ported from Django: tests/db_functions/datetime/test_extract_trunc.py::DateFunctionTests.test_extract_quarter_func
// Go: the body is TestDBFunctionsExtractQuarterFunc, run with UseTZ off.
func TestDBFunctionsNaiveExtractQuarterFunc(t *testing.T) {
	dtNaive(t)
	TestDBFunctionsExtractQuarterFunc(t)
}

// Ported from Django: tests/db_functions/datetime/test_extract_trunc.py::DateFunctionTests.test_extract_quarter_func_boundaries
// Go: the body is TestDBFunctionsExtractQuarterFuncBoundaries, run with UseTZ off.
func TestDBFunctionsNaiveExtractQuarterFuncBoundaries(t *testing.T) {
	dtNaive(t)
	TestDBFunctionsExtractQuarterFuncBoundaries(t)
}

// Ported from Django: tests/db_functions/datetime/test_extract_trunc.py::DateFunctionTests.test_extract_week_func_boundaries
// Go: the body is TestDBFunctionsExtractWeekFuncBoundaries, run with UseTZ off.
func TestDBFunctionsNaiveExtractWeekFuncBoundaries(t *testing.T) {
	dtNaive(t)
	TestDBFunctionsExtractWeekFuncBoundaries(t)
}

// Ported from Django: tests/db_functions/datetime/test_extract_trunc.py::DateFunctionTests.test_extract_weekday_func
// Go: the body is TestDBFunctionsExtractWeekdayFunc, run with UseTZ off.
func TestDBFunctionsNaiveExtractWeekdayFunc(t *testing.T) {
	dtNaive(t)
	TestDBFunctionsExtractWeekdayFunc(t)
}

// Ported from Django: tests/db_functions/datetime/test_extract_trunc.py::DateFunctionTests.test_extract_iso_weekday_func
// Go: the body is TestDBFunctionsExtractIsoWeekdayFunc, run with UseTZ off.
func TestDBFunctionsNaiveExtractIsoWeekdayFunc(t *testing.T) {
	dtNaive(t)
	TestDBFunctionsExtractIsoWeekdayFunc(t)
}

// Ported from Django: tests/db_functions/datetime/test_extract_trunc.py::DateFunctionTests.test_extract_hour_func
// Go: the body is TestDBFunctionsExtractHourFunc, run with UseTZ off.
func TestDBFunctionsNaiveExtractHourFunc(t *testing.T) {
	dtNaive(t)
	TestDBFunctionsExtractHourFunc(t)
}

// Ported from Django: tests/db_functions/datetime/test_extract_trunc.py::DateFunctionTests.test_extract_minute_func
// Go: the body is TestDBFunctionsExtractMinuteFunc, run with UseTZ off.
func TestDBFunctionsNaiveExtractMinuteFunc(t *testing.T) {
	dtNaive(t)
	TestDBFunctionsExtractMinuteFunc(t)
}

// Ported from Django: tests/db_functions/datetime/test_extract_trunc.py::DateFunctionTests.test_extract_second_func
// Go: the body is TestDBFunctionsExtractSecondFunc, run with UseTZ off.
func TestDBFunctionsNaiveExtractSecondFunc(t *testing.T) {
	dtNaive(t)
	TestDBFunctionsExtractSecondFunc(t)
}

// Ported from Django: tests/db_functions/datetime/test_extract_trunc.py::DateFunctionTests.test_extract_second_func_no_fractional
// Go: the body is TestDBFunctionsExtractSecondFuncNoFractional, run with UseTZ off.
func TestDBFunctionsNaiveExtractSecondFuncNoFractional(t *testing.T) {
	dtNaive(t)
	TestDBFunctionsExtractSecondFuncNoFractional(t)
}

// Ported from Django: tests/db_functions/datetime/test_extract_trunc.py::DateFunctionTests.test_trunc_lookup_name_sql_injection
// Go: the body is TestDBFunctionsTruncLookupNameSQLInjection, run with UseTZ off.
func TestDBFunctionsNaiveTruncLookupNameSQLInjection(t *testing.T) {
	dtNaive(t)
	TestDBFunctionsTruncLookupNameSQLInjection(t)
}

// Ported from Django: tests/db_functions/datetime/test_extract_trunc.py::DateFunctionTests.test_trunc_func
// Go: the body is TestDBFunctionsTruncFunc, run with UseTZ off.
func TestDBFunctionsNaiveTruncFunc(t *testing.T) {
	dtNaive(t)
	TestDBFunctionsTruncFunc(t)
}

// Ported from Django: tests/db_functions/datetime/test_extract_trunc.py::DateFunctionTests.test_trunc_week
// Go: the body is TestDBFunctionsTruncWeek, run with UseTZ off.
func TestDBFunctionsNaiveTruncWeek(t *testing.T) {
	dtNaive(t)
	TestDBFunctionsTruncWeek(t)
}

// Ported from Django: tests/db_functions/datetime/test_extract_trunc.py::DateFunctionTests.test_trunc_week_before_1000
// Go: the body is TestDBFunctionsTruncWeekBefore1000, run with UseTZ off.
func TestDBFunctionsNaiveTruncWeekBefore1000(t *testing.T) {
	dtNaive(t)
	TestDBFunctionsTruncWeekBefore1000(t)
}

// Ported from Django: tests/db_functions/datetime/test_extract_trunc.py::DateFunctionTests.test_trunc_invalid_arguments
// Go: the body is TestDBFunctionsTruncInvalidArguments, run with UseTZ off.
func TestDBFunctionsNaiveTruncInvalidArguments(t *testing.T) {
	dtNaive(t)
	TestDBFunctionsTruncInvalidArguments(t)
}

// Ported from Django: tests/db_functions/datetime/test_extract_trunc.py::DateFunctionTests.test_trunc_none
// Go: the body is TestDBFunctionsTruncNone, run with UseTZ off.
func TestDBFunctionsNaiveTruncNone(t *testing.T) {
	dtNaive(t)
	TestDBFunctionsTruncNone(t)
}

// Ported from Django: tests/db_functions/datetime/test_extract_trunc.py::DateFunctionTests.test_trunc_year_func
// Go: the body is TestDBFunctionsTruncYearFunc, run with UseTZ off.
func TestDBFunctionsNaiveTruncYearFunc(t *testing.T) {
	dtNaive(t)
	TestDBFunctionsTruncYearFunc(t)
}

// Ported from Django: tests/db_functions/datetime/test_extract_trunc.py::DateFunctionTests.test_trunc_quarter_func
// Go: the body is TestDBFunctionsTruncQuarterFunc, run with UseTZ off.
func TestDBFunctionsNaiveTruncQuarterFunc(t *testing.T) {
	dtNaive(t)
	TestDBFunctionsTruncQuarterFunc(t)
}

// Ported from Django: tests/db_functions/datetime/test_extract_trunc.py::DateFunctionTests.test_trunc_month_func
// Go: the body is TestDBFunctionsTruncMonthFunc, run with UseTZ off.
func TestDBFunctionsNaiveTruncMonthFunc(t *testing.T) {
	dtNaive(t)
	TestDBFunctionsTruncMonthFunc(t)
}

// Ported from Django: tests/db_functions/datetime/test_extract_trunc.py::DateFunctionTests.test_trunc_week_func
// Go: the body is TestDBFunctionsTruncWeekFunc, run with UseTZ off.
func TestDBFunctionsNaiveTruncWeekFunc(t *testing.T) {
	dtNaive(t)
	TestDBFunctionsTruncWeekFunc(t)
}

// Ported from Django: tests/db_functions/datetime/test_extract_trunc.py::DateFunctionTests.test_trunc_date_func
// Go: the body is TestDBFunctionsTruncDateFunc, run with UseTZ off.
func TestDBFunctionsNaiveTruncDateFunc(t *testing.T) {
	dtNaive(t)
	TestDBFunctionsTruncDateFunc(t)
}

// Ported from Django: tests/db_functions/datetime/test_extract_trunc.py::DateFunctionTests.test_trunc_date_none
// Go: the body is TestDBFunctionsTruncDateNone, run with UseTZ off.
func TestDBFunctionsNaiveTruncDateNone(t *testing.T) {
	dtNaive(t)
	TestDBFunctionsTruncDateNone(t)
}

// Ported from Django: tests/db_functions/datetime/test_extract_trunc.py::DateFunctionTests.test_trunc_time_func
// Go: the body is TestDBFunctionsTruncTimeFunc, run with UseTZ off.
func TestDBFunctionsNaiveTruncTimeFunc(t *testing.T) {
	dtNaive(t)
	TestDBFunctionsTruncTimeFunc(t)
}

// Ported from Django: tests/db_functions/datetime/test_extract_trunc.py::DateFunctionTests.test_trunc_time_none
// Go: the body is TestDBFunctionsTruncTimeNone, run with UseTZ off.
func TestDBFunctionsNaiveTruncTimeNone(t *testing.T) {
	dtNaive(t)
	TestDBFunctionsTruncTimeNone(t)
}

// Ported from Django: tests/db_functions/datetime/test_extract_trunc.py::DateFunctionTests.test_trunc_time_comparison
// Go: the body is TestDBFunctionsTruncTimeComparison, run with UseTZ off.
func TestDBFunctionsNaiveTruncTimeComparison(t *testing.T) {
	dtNaive(t)
	TestDBFunctionsTruncTimeComparison(t)
}

// Ported from Django: tests/db_functions/datetime/test_extract_trunc.py::DateFunctionTests.test_trunc_day_func
// Go: the body is TestDBFunctionsTruncDayFunc, run with UseTZ off.
func TestDBFunctionsNaiveTruncDayFunc(t *testing.T) {
	dtNaive(t)
	TestDBFunctionsTruncDayFunc(t)
}

// Ported from Django: tests/db_functions/datetime/test_extract_trunc.py::DateFunctionTests.test_trunc_hour_func
// Go: the body is TestDBFunctionsTruncHourFunc, run with UseTZ off.
func TestDBFunctionsNaiveTruncHourFunc(t *testing.T) {
	dtNaive(t)
	TestDBFunctionsTruncHourFunc(t)
}

// Ported from Django: tests/db_functions/datetime/test_extract_trunc.py::DateFunctionTests.test_trunc_minute_func
// Go: the body is TestDBFunctionsTruncMinuteFunc, run with UseTZ off.
func TestDBFunctionsNaiveTruncMinuteFunc(t *testing.T) {
	dtNaive(t)
	TestDBFunctionsTruncMinuteFunc(t)
}

// Ported from Django: tests/db_functions/datetime/test_extract_trunc.py::DateFunctionTests.test_trunc_second_func
// Go: the body is TestDBFunctionsTruncSecondFunc, run with UseTZ off.
func TestDBFunctionsNaiveTruncSecondFunc(t *testing.T) {
	dtNaive(t)
	TestDBFunctionsTruncSecondFunc(t)
}

// Ported from Django: tests/db_functions/datetime/test_extract_trunc.py::DateFunctionTests.test_trunc_subquery_with_parameters
// Go: the body is TestDBFunctionsTruncSubqueryWithParameters, run with UseTZ off.
func TestDBFunctionsNaiveTruncSubqueryWithParameters(t *testing.T) {
	dtNaive(t)
	TestDBFunctionsTruncSubqueryWithParameters(t)
}

// Ported from Django: tests/db_functions/datetime/test_extract_trunc.py::DateFunctionTests.test_extract_outerref
// Go: the body is TestDBFunctionsExtractOuterref, run with UseTZ off.
func TestDBFunctionsNaiveExtractOuterref(t *testing.T) {
	dtNaive(t)
	TestDBFunctionsExtractOuterref(t)
}
