package manage_test

import (
	"maps"
	"reflect"
	"testing"

	"github.com/oliverhaas/djangogo/manage"
)

// The tests in this file are ports of Django's
// tests/utils_tests/test_termcolors.py. django.utils.termcolors is part of
// package manage: Colorize, ParseColorSetting and the built-in palettes.
//
// Go: Django compares the palettes as dicts of dicts; a Palette maps the
// roles to ColorSpec values, and a role without a look is the zero
// ColorSpec. Django's None is the nil Palette.

// builtinPalette returns the built-in palette of that name with the looks of
// roles set over it, Django's dict(PALETTES[name], ROLE={...}).
func builtinPalette(t *testing.T, name string, roles manage.Palette) manage.Palette {
	t.Helper()
	p, ok := manage.BuiltinPalette(name)
	if !ok {
		t.Fatalf("BuiltinPalette(%q) reports no palette", name)
	}
	maps.Copy(p, roles)
	return p
}

// nocolorWith is the nocolor palette with the looks of roles.
func nocolorWith(t *testing.T, roles manage.Palette) manage.Palette {
	t.Helper()
	return builtinPalette(t, manage.NoColorPalette, roles)
}

// assertPalette fails the test when config does not parse to want.
func assertPalette(t *testing.T, config string, want manage.Palette) {
	t.Helper()
	if got := manage.ParseColorSetting(config); !reflect.DeepEqual(got, want) {
		t.Errorf("ParseColorSetting(%q) = %v, want %v", config, got, want)
	}
}

// Ported from Django: tests/utils_tests/test_termcolors.py::TermColorTests.test_empty_string
func TestTermColorsEmptyString(t *testing.T) {
	assertPalette(t, "", builtinPalette(t, manage.DefaultPalette, nil))
}

// Ported from Django: tests/utils_tests/test_termcolors.py::TermColorTests.test_simple_palette
func TestTermColorsSimplePalette(t *testing.T) {
	assertPalette(t, "light", builtinPalette(t, manage.LightPalette, nil))
	assertPalette(t, "dark", builtinPalette(t, manage.DarkPalette, nil))
	assertPalette(t, "nocolor", nil)
}

// Ported from Django: tests/utils_tests/test_termcolors.py::TermColorTests.test_fg
func TestTermColorsFg(t *testing.T) {
	assertPalette(t, "error=green", nocolorWith(t, manage.Palette{"ERROR": {Fg: "green"}}))
}

// Ported from Django: tests/utils_tests/test_termcolors.py::TermColorTests.test_fg_bg
func TestTermColorsFgBg(t *testing.T) {
	assertPalette(t, "error=green/blue", nocolorWith(t, manage.Palette{"ERROR": {Fg: "green", Bg: "blue"}}))
}

// Ported from Django: tests/utils_tests/test_termcolors.py::TermColorTests.test_fg_opts
func TestTermColorsFgOpts(t *testing.T) {
	assertPalette(t, "error=green,blink",
		nocolorWith(t, manage.Palette{"ERROR": {Fg: "green", Opts: []string{"blink"}}}))
	assertPalette(t, "error=green,bold,blink",
		nocolorWith(t, manage.Palette{"ERROR": {Fg: "green", Opts: []string{"blink", "bold"}}}))
}

// Ported from Django: tests/utils_tests/test_termcolors.py::TermColorTests.test_fg_bg_opts
func TestTermColorsFgBgOpts(t *testing.T) {
	assertPalette(t, "error=green/blue,blink",
		nocolorWith(t, manage.Palette{"ERROR": {Fg: "green", Bg: "blue", Opts: []string{"blink"}}}))
	assertPalette(t, "error=green/blue,bold,blink",
		nocolorWith(t, manage.Palette{"ERROR": {Fg: "green", Bg: "blue", Opts: []string{"blink", "bold"}}}))
}

// Ported from Django: tests/utils_tests/test_termcolors.py::TermColorTests.test_override_palette
func TestTermColorsOverridePalette(t *testing.T) {
	assertPalette(t, "light;error=green",
		builtinPalette(t, manage.LightPalette, manage.Palette{"ERROR": {Fg: "green"}}))
}

// Ported from Django: tests/utils_tests/test_termcolors.py::TermColorTests.test_override_nocolor
func TestTermColorsOverrideNocolor(t *testing.T) {
	assertPalette(t, "nocolor;error=green", nocolorWith(t, manage.Palette{"ERROR": {Fg: "green"}}))
}

// Ported from Django: tests/utils_tests/test_termcolors.py::TermColorTests.test_reverse_override
func TestTermColorsReverseOverride(t *testing.T) {
	assertPalette(t, "error=green;light", builtinPalette(t, manage.LightPalette, nil))
}

// Ported from Django: tests/utils_tests/test_termcolors.py::TermColorTests.test_multiple_roles
func TestTermColorsMultipleRoles(t *testing.T) {
	assertPalette(t, "error=green;sql_field=blue",
		nocolorWith(t, manage.Palette{"ERROR": {Fg: "green"}, "SQL_FIELD": {Fg: "blue"}}))
}

// Ported from Django: tests/utils_tests/test_termcolors.py::TermColorTests.test_override_with_multiple_roles
func TestTermColorsOverrideWithMultipleRoles(t *testing.T) {
	assertPalette(t, "light;error=green;sql_field=blue",
		builtinPalette(t, manage.LightPalette, manage.Palette{"ERROR": {Fg: "green"}, "SQL_FIELD": {Fg: "blue"}}))
}

// Ported from Django: tests/utils_tests/test_termcolors.py::TermColorTests.test_empty_definition
func TestTermColorsEmptyDefinition(t *testing.T) {
	assertPalette(t, ";", nil)
	assertPalette(t, "light;", builtinPalette(t, manage.LightPalette, nil))
	assertPalette(t, ";;;", nil)
}

// Ported from Django: tests/utils_tests/test_termcolors.py::TermColorTests.test_empty_options
func TestTermColorsEmptyOptions(t *testing.T) {
	assertPalette(t, "error=green,", nocolorWith(t, manage.Palette{"ERROR": {Fg: "green"}}))
	assertPalette(t, "error=green,,,", nocolorWith(t, manage.Palette{"ERROR": {Fg: "green"}}))
	assertPalette(t, "error=green,,blink,,",
		nocolorWith(t, manage.Palette{"ERROR": {Fg: "green", Opts: []string{"blink"}}}))
}

// Ported from Django: tests/utils_tests/test_termcolors.py::TermColorTests.test_bad_palette
func TestTermColorsBadPalette(t *testing.T) {
	assertPalette(t, "unknown", nil)
}

// Ported from Django: tests/utils_tests/test_termcolors.py::TermColorTests.test_bad_role
func TestTermColorsBadRole(t *testing.T) {
	assertPalette(t, "unknown=", nil)
	assertPalette(t, "unknown=green", nil)
	assertPalette(t, "unknown=green;sql_field=blue", nocolorWith(t, manage.Palette{"SQL_FIELD": {Fg: "blue"}}))
}

// Ported from Django: tests/utils_tests/test_termcolors.py::TermColorTests.test_bad_color
func TestTermColorsBadColor(t *testing.T) {
	assertPalette(t, "error=", nil)
	assertPalette(t, "error=;sql_field=blue", nocolorWith(t, manage.Palette{"SQL_FIELD": {Fg: "blue"}}))
	assertPalette(t, "error=unknown", nil)
	assertPalette(t, "error=unknown;sql_field=blue", nocolorWith(t, manage.Palette{"SQL_FIELD": {Fg: "blue"}}))
	assertPalette(t, "error=green/unknown", nocolorWith(t, manage.Palette{"ERROR": {Fg: "green"}}))
	assertPalette(t, "error=green/blue/something", nocolorWith(t, manage.Palette{"ERROR": {Fg: "green", Bg: "blue"}}))
	assertPalette(t, "error=green/blue/something,blink",
		nocolorWith(t, manage.Palette{"ERROR": {Fg: "green", Bg: "blue", Opts: []string{"blink"}}}))
}

// Ported from Django: tests/utils_tests/test_termcolors.py::TermColorTests.test_bad_option
func TestTermColorsBadOption(t *testing.T) {
	assertPalette(t, "error=green,unknown", nocolorWith(t, manage.Palette{"ERROR": {Fg: "green"}}))
	assertPalette(t, "error=green,unknown,blink",
		nocolorWith(t, manage.Palette{"ERROR": {Fg: "green", Opts: []string{"blink"}}}))
}

// Ported from Django: tests/utils_tests/test_termcolors.py::TermColorTests.test_role_case
func TestTermColorsRoleCase(t *testing.T) {
	assertPalette(t, "ERROR=green", nocolorWith(t, manage.Palette{"ERROR": {Fg: "green"}}))
	assertPalette(t, "eRrOr=green", nocolorWith(t, manage.Palette{"ERROR": {Fg: "green"}}))
}

// Ported from Django: tests/utils_tests/test_termcolors.py::TermColorTests.test_color_case
func TestTermColorsColorCase(t *testing.T) {
	assertPalette(t, "error=GREEN", nocolorWith(t, manage.Palette{"ERROR": {Fg: "green"}}))
	assertPalette(t, "error=GREEN/BLUE", nocolorWith(t, manage.Palette{"ERROR": {Fg: "green", Bg: "blue"}}))
	assertPalette(t, "error=gReEn", nocolorWith(t, manage.Palette{"ERROR": {Fg: "green"}}))
	assertPalette(t, "error=gReEn/bLuE", nocolorWith(t, manage.Palette{"ERROR": {Fg: "green", Bg: "blue"}}))
}

// Ported from Django: tests/utils_tests/test_termcolors.py::TermColorTests.test_opts_case
func TestTermColorsOptsCase(t *testing.T) {
	assertPalette(t, "error=green,BLINK", nocolorWith(t, manage.Palette{"ERROR": {Fg: "green", Opts: []string{"blink"}}}))
	assertPalette(t, "error=green,bLiNk", nocolorWith(t, manage.Palette{"ERROR": {Fg: "green", Opts: []string{"blink"}}}))
}

// Go: Colorize takes a string, so Django's text=None is the empty string.
//
// Ported from Django: tests/utils_tests/test_termcolors.py::TermColorTests.test_colorize_empty_text
func TestTermColorsColorizeEmptyText(t *testing.T) {
	assertEqual(t, manage.Colorize("", manage.ColorSpec{}), "\x1b[m\x1b[0m")
	assertEqual(t, manage.Colorize("", manage.ColorSpec{Opts: []string{"noreset"}}), "\x1b[m")
}

// Ported from Django: tests/utils_tests/test_termcolors.py::TermColorTests.test_colorize_reset
func TestTermColorsColorizeReset(t *testing.T) {
	assertEqual(t, manage.Colorize("", manage.ColorSpec{Opts: []string{"reset"}}), "\x1b[0m")
}

// Go: ColorSpec has no field for Django's ignored keyword argument other;
// the spec without colors stands in for it.
//
// Ported from Django: tests/utils_tests/test_termcolors.py::TermColorTests.test_colorize_fg_bg
func TestTermColorsColorizeFgBg(t *testing.T) {
	assertEqual(t, manage.Colorize("Test", manage.ColorSpec{Fg: "red"}), "\x1b[31mTest\x1b[0m")
	assertEqual(t, manage.Colorize("Test", manage.ColorSpec{Bg: "red"}), "\x1b[41mTest\x1b[0m")
	assertEqual(t, manage.Colorize("Test", manage.ColorSpec{}), "\x1b[mTest\x1b[0m")
}

// Ported from Django: tests/utils_tests/test_termcolors.py::TermColorTests.test_colorize_opts
func TestTermColorsColorizeOpts(t *testing.T) {
	assertEqual(t, manage.Colorize("Test", manage.ColorSpec{Opts: []string{"bold", "underscore"}}), "\x1b[1;4mTest\x1b[0m")
	assertEqual(t, manage.Colorize("Test", manage.ColorSpec{Opts: []string{"blink"}}), "\x1b[5mTest\x1b[0m")
	// Unknown options are ignored.
	assertEqual(t, manage.Colorize("Test", manage.ColorSpec{Opts: []string{"not_an_option"}}), "\x1b[mTest\x1b[0m")
}

// TestStyleRoleWithoutLook: a role that the palette gives no look still gets
// the codes around its text, and a nocolor definition styles nothing.
//
// No Django test exists: make_style builds the style function of every role
// from its look, an empty one included.
func TestStyleRoleWithoutLook(t *testing.T) {
	assertEqual(t, manage.MakeStyle("dark").HTTPSuccess("GET /"), "\x1b[mGET /\x1b[0m")
	assertEqual(t, manage.MakeStyle("dark").HTTPServerError("GET /"), "\x1b[35;1mGET /\x1b[0m")
	assertEqual(t, manage.MakeStyle("error=green").Notice("x"), "\x1b[mx\x1b[0m")
	assertEqual(t, manage.MakeStyle("nocolor").Error("x"), "x")
}
